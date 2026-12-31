package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.Layers
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.ShoppingBag
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.HomeBottomBarPolicy
import com.antigravity.mobile.data.service.HomeBottomCenterItem
import com.antigravity.mobile.data.service.HomeBottomPluginTarget
import com.antigravity.mobile.data.service.HomeBottomSideItem
import com.antigravity.mobile.data.service.HomeIconTheme
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PluginUIEntrypointStore
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.applyHomeBottomPreset
import com.antigravity.mobile.data.service.homeBottomCenter
import com.antigravity.mobile.data.service.homeBottomCenterFlow
import com.antigravity.mobile.data.service.homeBottomLeft
import com.antigravity.mobile.data.service.homeBottomLeftFlow
import com.antigravity.mobile.data.service.homeBottomLeftPluginTarget
import com.antigravity.mobile.data.service.homeBottomLeftPluginTargetFlow
import com.antigravity.mobile.data.service.homeBottomRight
import com.antigravity.mobile.data.service.homeBottomRightFlow
import com.antigravity.mobile.data.service.homeBottomRightPluginTarget
import com.antigravity.mobile.data.service.homeBottomRightPluginTargetFlow
import com.antigravity.mobile.data.service.homeIconThemeFlow
import com.antigravity.mobile.data.service.toHomeBottomPluginTarget
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.launch

private val TealBadgeColor = Color(0xFF14B8A6)

/**
 * Settings -> Interface & Layout -> Home Bottom Bar (`首页底栏`).
 * Clean standalone signature for `SettingsSheet.kt` Phase 3 integration:
 * pass `prefs`, `apiClient`, `pluginUIEntrypointStore` (defaults to [PluginUIEntrypointStore.shared]),
 * `onOpenQuickNewChatTarget`, and optional `onOpenPluginsManagement`.
 */
@Composable
fun HomeBottomBarSettingsSubpage(
    prefs: PreferencesManager,
    apiClient: ApiClient? = ApiClient.defaultInstance,
    pluginUIEntrypointStore: PluginUIEntrypointStore = PluginUIEntrypointStore.shared,
    onOpenQuickNewChatTarget: () -> Unit = {},
    onOpenPluginsManagement: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()

    val left by prefs.homeBottomLeftFlow.collectAsState()
    val center by prefs.homeBottomCenterFlow.collectAsState()
    val right by prefs.homeBottomRightFlow.collectAsState()
    val leftTarget by prefs.homeBottomLeftPluginTargetFlow.collectAsState()
    val rightTarget by prefs.homeBottomRightPluginTargetFlow.collectAsState()
    val homeIconTheme by prefs.homeIconThemeFlow.collectAsState()
    val quickNewChatTargetVersion by prefs.quickNewChatTargetVersionFlow.collectAsState()
    val globalEntrypoints by pluginUIEntrypointStore.globalEntrypoints.collectAsState()
    val hasLoadedEntrypoints by pluginUIEntrypointStore.hasLoaded.collectAsState()

    val effectiveRight = if (left == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else right
    val rightOptions = remember(center, left) {
        HomeBottomBarPolicy.rightOptions(center = center, left = left)
    }

    val cachedProjects = remember(quickNewChatTargetVersion) {
        prefs.cachedProjectsJson?.let { raw ->
            runCatching { JsonConfig.instance.decodeFromString<List<ProjectItem>>(raw) }.getOrNull()
        }.orEmpty()
    }
    val targetSummaryText = remember(quickNewChatTargetVersion, cachedProjects) {
        prefs.quickNewChatTargetSummary(cachedProjects)
    }

    var pluginPickerSlotIsRight by remember { mutableStateOf<Boolean?>(null) }
    var showLocalPluginsSheet by remember { mutableStateOf(false) }

    LaunchedEffect(apiClient, prefs.isDemoMode) {
        if (apiClient != null) {
            pluginUIEntrypointStore.refreshIfNeeded(apiClient, isDemoMode = prefs.isDemoMode)
        }
    }

    fun resolvedSymbol(item: HomeBottomSideItem, isRight: Boolean): String {
        if (item == HomeBottomSideItem.CUSTOM_PLUGIN) {
            return (if (isRight) rightTarget?.symbolName else leftTarget?.symbolName)
                ?: item.defaultSymbolName
        }
        return item.defaultSymbolName
    }

    val centerGeometryHint = when {
        left == HomeBottomSideItem.NONE -> "全宽居中".loc
        effectiveRight == HomeBottomSideItem.NONE -> "自动延伸至最右".loc
        else -> "等宽三元对称".loc
    }

    val slotFooterText = when {
        left == HomeBottomSideItem.NONE ->
            "左侧已关闭：中间主按钮将全宽居中铺满，右侧槽位已锁定关闭。".loc
        effectiveRight == HomeBottomSideItem.NONE ->
            "右侧未配置按钮：中间「%s」将自动向右延伸至最右边。".loc(center.localizedTitle)
        else ->
            "支持绑定技能、已归档（直出归档页）以及声明了 global 全局入口的自定义插件；左右槽可绑定不同插件，仅 aux_pane 插件需在对话内打开。".loc
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 14.dp)
            .navigationBarsPadding(),
        verticalArrangement = Arrangement.spacedBy(20.dp)
    ) {
        // 1. Live 3-slot preview + 6 presets card
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(colors.surface)
                .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Text(
                text = "底栏实时预览".loc,
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold
            )

            HomeBottom3SlotMiniPreview(
                left = left,
                leftSymbol = resolvedSymbol(left, isRight = false),
                center = center,
                right = effectiveRight,
                rightSymbol = resolvedSymbol(effectiveRight, isRight = true),
                targetSummary = targetSummaryText,
                iconColor = homeIconTheme.resolveColor(colors)
            )

            Column(verticalArrangement = Arrangement.spacedBy(7.dp)) {
                Text(
                    text = "常用布局预设".loc,
                    color = colors.textSecondary,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.SemiBold
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    HomeBottomBarPolicy.presets.forEach { preset ->
                        val isSelected =
                            left == preset.left &&
                                center == preset.center &&
                                effectiveRight == preset.right
                        Column(
                            modifier = Modifier
                                .clip(RoundedCornerShape(10.dp))
                                .background(
                                    if (isSelected) {
                                        colors.accentIndigo
                                    } else {
                                        colors.textPrimary.copy(alpha = if (colors.isDark) 0.08f else 0.05f)
                                    }
                                )
                                .clickable {
                                    haptic.light()
                                    if (preset.left == HomeBottomSideItem.CUSTOM_PLUGIN) {
                                        prefs.prepareCustomPluginSlotTarget(
                                            isRight = false,
                                            globalEntrypoints = globalEntrypoints,
                                            oppositeSlotWillBeCustomPlugin = preset.right == HomeBottomSideItem.CUSTOM_PLUGIN
                                        )
                                    }
                                    if (preset.left != HomeBottomSideItem.NONE && preset.right == HomeBottomSideItem.CUSTOM_PLUGIN) {
                                        prefs.prepareCustomPluginSlotTarget(
                                            isRight = true,
                                            globalEntrypoints = globalEntrypoints,
                                            oppositeSlotWillBeCustomPlugin = preset.left == HomeBottomSideItem.CUSTOM_PLUGIN
                                        )
                                    }
                                    prefs.applyHomeBottomPreset(preset)
                                }
                                .padding(horizontal = 11.dp, vertical = 7.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = preset.localizedTitle,
                                color = if (isSelected) Color.White else colors.textPrimary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                softWrap = false
                            )
                            Text(
                                text = preset.localizedSubtitle,
                                color = if (isSelected) Color.White.copy(alpha = 0.85f) else colors.textSecondary,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }
        }

        // 2. Three-slot customization
        SettingsSection(
            title = "三槽位自定义（最多 3 项）".loc,
            footer = slotFooterText
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
            ) {
                // Center primary slot (segmented)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "中间主按钮（大）".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                        )
                        Text(
                            text = centerGeometryHint,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(colors.surfaceVariant)
                            .padding(3.dp),
                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        listOf(
                            HomeBottomCenterItem.SEARCH_BAR,
                            HomeBottomCenterItem.NEW_CHAT
                        ).forEach { item ->
                            val selected = center == item
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(7.dp))
                                    .background(if (selected) colors.surface else Color.Transparent)
                                    .clickable {
                                        if (!selected) {
                                            haptic.light()
                                            prefs.homeBottomCenter = item
                                        }
                                    }
                                    .padding(vertical = 7.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = item.localizedTitle,
                                    color = if (selected) colors.textPrimary else colors.textSecondary,
                                    fontSize = 13.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }

                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )

                // Left slot picker
                var leftMenuExpanded by remember { mutableStateOf(false) }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            haptic.light()
                            leftMenuExpanded = true
                        }
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = "左侧小按钮".loc,
                            color = colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = "关闭后中间主按钮全宽居中".loc,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Box {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            val activeTint = if (left == HomeBottomSideItem.NONE) colors.textSecondary else colors.accentIndigo
                            Icon(
                                imageVector = mapPluginSymbolToImageVector(resolvedSymbol(left, isRight = false)),
                                contentDescription = null,
                                tint = activeTint,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = left.localizedTitle,
                                color = activeTint,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1
                            )
                            Icon(
                                imageVector = Icons.Default.UnfoldMore,
                                contentDescription = null,
                                tint = colors.textMuted,
                                modifier = Modifier.size(15.dp)
                            )
                        }
                        DropdownMenu(
                            expanded = leftMenuExpanded,
                            onDismissRequest = { leftMenuExpanded = false },
                            containerColor = colors.surface
                        ) {
                            HomeBottomBarPolicy.leftOptions.forEach { option ->
                                val selected = left == option
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = option.localizedTitle,
                                            color = if (selected) colors.accentIndigo else colors.textPrimary,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            fontSize = 14.sp
                                        )
                                    },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = if (selected) Icons.Default.Check else option.iconVector(),
                                            contentDescription = null,
                                            tint = if (selected) colors.accentIndigo else colors.textSecondary,
                                            modifier = Modifier.size(17.dp)
                                        )
                                    },
                                    onClick = {
                                        haptic.light()
                                        leftMenuExpanded = false
                                        if (option == HomeBottomSideItem.CUSTOM_PLUGIN) {
                                            prefs.prepareCustomPluginSlotTarget(
                                                isRight = false,
                                                globalEntrypoints = globalEntrypoints
                                            )
                                        }
                                        prefs.homeBottomLeft = option
                                    }
                                )
                            }
                        }
                    }
                }

                if (left == HomeBottomSideItem.CUSTOM_PLUGIN) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CustomPluginBindingRow(
                        target = leftTarget,
                        label = "左侧已绑定插件".loc,
                        isUnavailable = leftTarget?.let { hasLoadedEntrypoints && !pluginUIEntrypointStore.isTargetAvailable(it.id) } == true,
                        onClick = {
                            haptic.light()
                            pluginPickerSlotIsRight = false
                        }
                    )
                }

                HorizontalDivider(
                    color = colors.separator.copy(alpha = 0.35f),
                    thickness = 0.5.dp,
                    modifier = Modifier.padding(start = 16.dp)
                )

                // Right slot picker
                val rightLocked = left == HomeBottomSideItem.NONE
                var rightMenuExpanded by remember { mutableStateOf(false) }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !rightLocked) {
                            haptic.light()
                            rightMenuExpanded = true
                        }
                        .padding(horizontal = 16.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Column(
                        modifier = Modifier.weight(1f),
                        verticalArrangement = Arrangement.spacedBy(2.dp)
                    ) {
                        Text(
                            text = "右侧小按钮".loc,
                            color = if (rightLocked) colors.textSecondary else colors.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium
                        )
                        Text(
                            text = if (rightLocked) "需先开启左侧小按钮".loc else "关闭时中间主按钮自动右延".loc,
                            color = if (rightLocked) colors.textMuted else colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (rightLocked) {
                        Text(
                            text = "已锁定关闭".loc,
                            color = colors.textMuted,
                            fontSize = 13.5.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                    } else {
                        Box {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                val activeTint = if (effectiveRight == HomeBottomSideItem.NONE) colors.textSecondary else colors.accentIndigo
                                Icon(
                                    imageVector = mapPluginSymbolToImageVector(resolvedSymbol(effectiveRight, isRight = true)),
                                    contentDescription = null,
                                    tint = activeTint,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = effectiveRight.localizedTitle,
                                    color = activeTint,
                                    fontSize = 13.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1
                                )
                                Icon(
                                    imageVector = Icons.Default.UnfoldMore,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                            DropdownMenu(
                                expanded = rightMenuExpanded,
                                onDismissRequest = { rightMenuExpanded = false },
                                containerColor = colors.surface
                            ) {
                                rightOptions.forEach { option ->
                                    val selected = effectiveRight == option
                                    DropdownMenuItem(
                                        text = {
                                            Text(
                                                text = option.localizedTitle,
                                                color = if (selected) colors.accentIndigo else colors.textPrimary,
                                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                                fontSize = 14.sp
                                            )
                                        },
                                        leadingIcon = {
                                            Icon(
                                                imageVector = if (selected) Icons.Default.Check else option.iconVector(),
                                                contentDescription = null,
                                                tint = if (selected) colors.accentIndigo else colors.textSecondary,
                                                modifier = Modifier.size(17.dp)
                                            )
                                        },
                                        onClick = {
                                            haptic.light()
                                            rightMenuExpanded = false
                                            if (option == HomeBottomSideItem.CUSTOM_PLUGIN) {
                                                prefs.prepareCustomPluginSlotTarget(
                                                    isRight = true,
                                                    globalEntrypoints = globalEntrypoints
                                                )
                                            }
                                            prefs.homeBottomRight = option
                                        }
                                    )
                                }
                            }
                        }
                    }
                }

                if (!rightLocked && effectiveRight == HomeBottomSideItem.CUSTOM_PLUGIN) {
                    HorizontalDivider(
                        color = colors.separator.copy(alpha = 0.35f),
                        thickness = 0.5.dp,
                        modifier = Modifier.padding(start = 16.dp)
                    )
                    CustomPluginBindingRow(
                        target = rightTarget,
                        label = "右侧已绑定插件".loc,
                        isUnavailable = rightTarget?.let { hasLoadedEntrypoints && !pluginUIEntrypointStore.isTargetAvailable(it.id) } == true,
                        onClick = {
                            haptic.light()
                            pluginPickerSlotIsRight = true
                        }
                    )
                }
            }
        }

        // 3. Quick New Chat Default Target
        SettingsSection(title = "快捷新建目标".loc) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    .clickable {
                        haptic.light()
                        onOpenQuickNewChatTarget()
                    }
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = "默认新建目标".loc,
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                Text(
                    text = targetSummaryText,
                    color = colors.textSecondary,
                    fontSize = 13.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 180.dp)
                )
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }

        Spacer(modifier = Modifier.height(16.dp))
    }

    pluginPickerSlotIsRight?.let { isRight ->
        HomeBottomPluginEntrypointPickerSheet(
            isRightSlot = isRight,
            prefs = prefs,
            apiClient = apiClient,
            pluginUIEntrypointStore = pluginUIEntrypointStore,
            onOpenPluginsManagement = {
                pluginPickerSlotIsRight = null
                if (onOpenPluginsManagement != null) {
                    onOpenPluginsManagement()
                } else {
                    showLocalPluginsSheet = true
                }
            },
            onDismiss = { pluginPickerSlotIsRight = null }
        )
    }

    if (showLocalPluginsSheet) {
        McpSkillsSheet(
            initialTab = McpSkillsTab.PLUGINS,
            entrypointStore = pluginUIEntrypointStore,
            onDismiss = { showLocalPluginsSheet = false }
        )
    }
}

/**
 * Resolves null or same-ID collision for a `CUSTOM_PLUGIN` slot BEFORE setting the slot enum to
 * [HomeBottomSideItem.CUSTOM_PLUGIN], preventing `HomeBottomBarPolicy.reconcile` from silently
 * resetting the right slot to [HomeBottomSideItem.NONE] when a dormant target matches the opposite
 * active custom-plugin slot.
 */
internal fun PreferencesManager.prepareCustomPluginSlotTarget(
    isRight: Boolean,
    globalEntrypoints: List<PluginUIEntrypointItem>,
    oppositeSlotWillBeCustomPlugin: Boolean = if (isRight) {
        homeBottomLeft == HomeBottomSideItem.CUSTOM_PLUGIN
    } else {
        (if (homeBottomLeft == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else homeBottomRight) == HomeBottomSideItem.CUSTOM_PLUGIN
    }
) {
    val current = if (isRight) homeBottomRightPluginTarget else homeBottomLeftPluginTarget
    val oppositeId = if (isRight) homeBottomLeftPluginTarget?.id else homeBottomRightPluginTarget?.id
    val collidesWithOpposite = oppositeSlotWillBeCustomPlugin &&
        current != null &&
        oppositeId != null &&
        current.id == oppositeId

    if (current != null && !collidesWithOpposite) return

    val candidate = globalEntrypoints.firstOrNull { ep ->
        ep.hasGlobal && ep.id.isNotBlank() && (!oppositeSlotWillBeCustomPlugin || ep.id != oppositeId)
    }?.toHomeBottomPluginTarget()

    if (isRight) {
        homeBottomRightPluginTarget = candidate
    } else {
        homeBottomLeftPluginTarget = candidate
    }
}

@Composable
private fun CustomPluginBindingRow(
    target: HomeBottomPluginTarget?,
    label: String,
    isUnavailable: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val accent = if (isUnavailable) colors.accentOrange else colors.accentIndigo
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Box(
            modifier = Modifier
                .size(28.dp)
                .clip(RoundedCornerShape(7.dp))
                .background(accent.copy(alpha = 0.14f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = mapPluginSymbolToImageVector(target?.symbolName ?: "macwindow"),
                contentDescription = null,
                tint = accent,
                modifier = Modifier.size(15.dp)
            )
        }
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Text(
                text = label,
                color = colors.textSecondary,
                fontSize = 11.5.sp
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = target?.title ?: "请选择全局插件".loc,
                    color = if (target == null) colors.textSecondary else colors.textPrimary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (isUnavailable) {
                    Text(
                        text = "当前主机未启用".loc,
                        color = colors.accentOrange,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.accentOrange.copy(alpha = 0.14f))
                            .padding(horizontal = 6.dp, vertical = 1.5.dp)
                    )
                } else if (target != null) {
                    Text(
                        text = if (target.kind == HomeBottomPluginTarget.Kind.SIDECAR_WEB_UI) "Web UI" else "global",
                        color = TealBadgeColor,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(TealBadgeColor.copy(alpha = 0.14f))
                            .padding(horizontal = 6.dp, vertical = 1.5.dp)
                    )
                }
            }
        }
        Icon(
            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(18.dp)
        )
    }
}

/**
 * Reusable ModalBottomSheet for binding a global UI plugin entrypoint & selecting one of 10 icons
 * for the Left or Right Home Bottom Bar slot (used both from [HomeBottomBarSettingsSubpage] and
 * directly from the Home bottom bar long-press / unavailable-host prompt).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeBottomPluginEntrypointPickerSheet(
    isRightSlot: Boolean,
    prefs: PreferencesManager,
    apiClient: ApiClient? = ApiClient.defaultInstance,
    pluginUIEntrypointStore: PluginUIEntrypointStore = PluginUIEntrypointStore.shared,
    onOpenPluginsManagement: () -> Unit,
    onDismiss: () -> Unit
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()

    val left by prefs.homeBottomLeftFlow.collectAsState()
    val right by prefs.homeBottomRightFlow.collectAsState()
    val leftTarget by prefs.homeBottomLeftPluginTargetFlow.collectAsState()
    val rightTarget by prefs.homeBottomRightPluginTargetFlow.collectAsState()
    val globalEntrypoints by pluginUIEntrypointStore.globalEntrypoints.collectAsState()
    val auxPaneOnlyEntrypoints by pluginUIEntrypointStore.auxPaneOnlyEntrypoints.collectAsState()
    val isLoading by pluginUIEntrypointStore.isLoading.collectAsState()

    val effectiveRight = if (left == HomeBottomSideItem.NONE) HomeBottomSideItem.NONE else right
    val selectedTarget = if (isRightSlot) rightTarget else leftTarget
    val otherSlotTargetId = when {
        isRightSlot && left == HomeBottomSideItem.CUSTOM_PLUGIN -> leftTarget?.id
        !isRightSlot && effectiveRight == HomeBottomSideItem.CUSTOM_PLUGIN -> rightTarget?.id
        else -> null
    }
    val slotTitle = if (isRightSlot) "右侧槽位".loc else "左侧槽位".loc

    LaunchedEffect(apiClient, prefs.isDemoMode) {
        if (apiClient != null) {
            pluginUIEntrypointStore.refresh(apiClient, isDemoMode = prefs.isDemoMode)
        }
    }

    fun bindTarget(target: HomeBottomPluginTarget) {
        haptic.light()
        if (isRightSlot) {
            prefs.homeBottomRightPluginTarget = target
        } else {
            prefs.homeBottomLeftPluginTarget = target
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = colors.background,
        dragHandle = null
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
        ) {
            // Header
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                IconButton(onClick = onDismiss, modifier = Modifier.size(34.dp)) {
                    Icon(Icons.Default.Close, contentDescription = "关闭".loc, tint = colors.textSecondary, modifier = Modifier.size(20.dp))
                }
                Text(
                    text = "选择自定义插件入口".loc,
                    color = colors.textPrimary,
                    fontSize = 16.5.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f).padding(horizontal = 8.dp),
                    textAlign = TextAlign.Center
                )
                IconButton(
                    onClick = {
                        haptic.light()
                        if (apiClient != null && !isLoading) {
                            scope.launch {
                                pluginUIEntrypointStore.refresh(apiClient, isDemoMode = prefs.isDemoMode)
                            }
                        }
                    },
                    enabled = !isLoading,
                    modifier = Modifier.size(34.dp)
                ) {
                    if (isLoading) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                    } else {
                        Icon(Icons.Default.Refresh, contentDescription = "刷新".loc, tint = colors.accentIndigo, modifier = Modifier.size(20.dp))
                    }
                }
            }
            HorizontalDivider(thickness = 0.5.dp, color = colors.border)

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(20.dp)
            ) {
                // 10-icon picker when bound
                if (selectedTarget != null) {
                    SettingsSection(
                        title = "底栏图标样式（%s）".loc(slotTitle),
                        footer = "底栏采用极简统一图标风格，可为不同插件挑选易区分图标；切主机或插件停用时仅降级提醒，不清空配置。".loc
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                .horizontalScroll(rememberScrollState())
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            HomeBottomPluginTarget.selectableSymbols.forEach { sym ->
                                val active = selectedTarget.symbolName == sym
                                Box(
                                    modifier = Modifier
                                        .size(40.dp)
                                        .clip(CircleShape)
                                        .background(
                                            if (active) {
                                                colors.accentIndigo
                                            } else {
                                                colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.06f)
                                            }
                                        )
                                        .clickable {
                                            bindTarget(selectedTarget.copy(symbolName = sym))
                                        },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = mapPluginSymbolToImageVector(sym),
                                        contentDescription = sym,
                                        tint = if (active) Color.White else colors.textPrimary,
                                        modifier = Modifier.size(18.dp)
                                    )
                                }
                            }
                        }
                    }
                }

                // Global entrypoints section
                SettingsSection(
                    title = "可绑定至首页底栏 · 全局入口 (global)".loc,
                    footer = if (globalEntrypoints.isEmpty()) {
                        "当前连接主机尚未启用声明 global 入口的 MCP App 或全局 Web UI 插件。".loc
                    } else {
                        "仅支持声明了 global 全局入口的 MCP App 或独立 Web UI 插件；点击直接无会话全屏打开，长按可刷新或快速换绑。".loc
                    }
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                    ) {
                        if (globalEntrypoints.isEmpty() && !isLoading) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp, vertical = 18.dp),
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Extension,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(28.dp)
                                )
                                Text(
                                    text = "当前主机暂无全局入口插件".loc,
                                    color = colors.textPrimary,
                                    fontSize = 14.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    textAlign = TextAlign.Center
                                )
                                Text(
                                    text = "仅声明了 _meta.entrypoints.global 的 MCP App 或全局 Web UI 插件可绑定到首页底栏。".loc,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    textAlign = TextAlign.Center,
                                    lineHeight = 16.5.sp
                                )
                                Button(
                                    onClick = {
                                        haptic.light()
                                        onOpenPluginsManagement()
                                    },
                                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo),
                                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                                    shape = RoundedCornerShape(10.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.ShoppingBag,
                                        contentDescription = null,
                                        modifier = Modifier.size(15.dp)
                                    )
                                    Spacer(modifier = Modifier.size(6.dp))
                                    Text(
                                        text = "前往插件管理与市场".loc,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                            }
                        } else if (globalEntrypoints.isEmpty() && isLoading) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 24.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(20.dp),
                                    strokeWidth = 2.dp,
                                    color = colors.accentIndigo
                                )
                            }
                        } else {
                            globalEntrypoints.forEachIndexed { idx, item ->
                                if (idx > 0) {
                                    HorizontalDivider(
                                        color = colors.separator.copy(alpha = 0.35f),
                                        thickness = 0.5.dp,
                                        modifier = Modifier.padding(start = 60.dp)
                                    )
                                }
                                val isSelected = selectedTarget?.id == item.id
                                val usedOnOther = otherSlotTargetId == item.id
                                val kind = if (item.isSidecarWebUi) {
                                    HomeBottomPluginTarget.Kind.SIDECAR_WEB_UI
                                } else {
                                    HomeBottomPluginTarget.Kind.MCP_APP_GLOBAL
                                }
                                val displaySym = if (isSelected) {
                                    selectedTarget.symbolName
                                } else {
                                    HomeBottomPluginTarget.suggestedSymbol(item.pluginId, item.displayTitle, kind)
                                }
                                val resolvedSubtitle = item.description.ifBlank {
                                    if (item.isSidecarWebUi) "Web UI" else item.pluginName.ifBlank { item.serverName }
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable(enabled = !usedOnOther) {
                                            val keepSym = selectedTarget?.takeIf { it.id == item.id }?.symbolName
                                            item.toHomeBottomPluginTarget(preservingSymbol = keepSym)?.let { bindTarget(it) }
                                        }
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(34.dp)
                                            .clip(RoundedCornerShape(9.dp))
                                            .background(
                                                when {
                                                    isSelected -> colors.accentIndigo
                                                    usedOnOther -> colors.textPrimary.copy(alpha = 0.06f)
                                                    else -> colors.accentIndigo.copy(alpha = 0.14f)
                                                }
                                            ),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = mapPluginSymbolToImageVector(displaySym),
                                            contentDescription = null,
                                            tint = when {
                                                isSelected -> Color.White
                                                usedOnOther -> colors.textSecondary
                                                else -> colors.accentIndigo
                                            },
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                    Column(
                                        modifier = Modifier.weight(1f),
                                        verticalArrangement = Arrangement.spacedBy(3.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = item.displayTitle,
                                                color = if (usedOnOther) colors.textSecondary else colors.textPrimary,
                                                fontSize = 14.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f, fill = false)
                                            )
                                            Text(
                                                text = if (item.isSidecarWebUi) "Web UI" else "global",
                                                color = TealBadgeColor,
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = FontFamily.Monospace,
                                                maxLines = 1,
                                                softWrap = false,
                                                modifier = Modifier
                                                    .clip(CircleShape)
                                                    .background(TealBadgeColor.copy(alpha = 0.14f))
                                                    .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                            )
                                            if (item.hasAuxPane && !item.isSidecarWebUi) {
                                                Text(
                                                    text = "aux_pane",
                                                    color = colors.textSecondary,
                                                    fontSize = 10.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    fontFamily = FontFamily.Monospace,
                                                    maxLines = 1,
                                                    softWrap = false,
                                                    modifier = Modifier
                                                        .clip(CircleShape)
                                                        .background(colors.textPrimary.copy(alpha = 0.07f))
                                                        .padding(horizontal = 5.dp, vertical = 1.5.dp)
                                                )
                                            }
                                        }
                                        Text(
                                            text = if (usedOnOther) "已绑定至另一侧槽位（防重复）".loc else resolvedSubtitle,
                                            color = if (usedOnOther) colors.accentOrange else colors.textSecondary,
                                            fontSize = 12.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    if (isSelected) {
                                        Icon(
                                            imageVector = Icons.Default.CheckCircle,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(19.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                // aux_pane-only read-only section
                if (auxPaneOnlyEntrypoints.isNotEmpty()) {
                    SettingsSection(
                        title = "仅会话辅助栏可用 (aux_pane) · 不可绑首页".loc,
                        footer = "根据 Antigravity MCP App 规范，仅声明 aux_pane 的插件强依赖对话上下文（发消息 / 注入上下文），会在对话调用该工具时自动侧开，或在对话顶部「+」辅助栏中打开。".loc
                    ) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        ) {
                            auxPaneOnlyEntrypoints.forEachIndexed { idx, item ->
                                if (idx > 0) {
                                    HorizontalDivider(
                                        color = colors.separator.copy(alpha = 0.35f),
                                        thickness = 0.5.dp,
                                        modifier = Modifier.padding(start = 60.dp)
                                    )
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(34.dp)
                                            .clip(RoundedCornerShape(9.dp))
                                            .background(colors.textPrimary.copy(alpha = 0.06f)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.Layers,
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                    Column(
                                        modifier = Modifier.weight(1f),
                                        verticalArrangement = Arrangement.spacedBy(3.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = item.auxPaneTitle.ifBlank { item.displayTitle },
                                                color = colors.textSecondary,
                                                fontSize = 14.sp,
                                                fontWeight = FontWeight.Medium,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f, fill = false)
                                            )
                                            Text(
                                                text = "仅会话内".loc,
                                                color = colors.accentOrange,
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                softWrap = false,
                                                modifier = Modifier
                                                    .clip(CircleShape)
                                                    .background(colors.accentOrange.copy(alpha = 0.13f))
                                                    .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                            )
                                        }
                                        Text(
                                            text = item.description.ifBlank { "依赖当前对话上下文，请在对话辅助栏打开".loc },
                                            color = colors.textMuted,
                                            fontSize = 12.sp,
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.height(12.dp))
            }
        }
    }
}

@Composable
private fun HomeBottom3SlotMiniPreview(
    left: HomeBottomSideItem,
    leftSymbol: String,
    center: HomeBottomCenterItem,
    right: HomeBottomSideItem,
    rightSymbol: String,
    targetSummary: String,
    iconColor: Color
) {
    val colors = AntigravityTheme.colors
    val pillFill = if (colors.isDark) Color.White.copy(alpha = 0.11f) else Color.Black.copy(alpha = 0.06f)
    val pillStroke = if (colors.isDark) Color.White.copy(alpha = 0.16f) else Color.Black.copy(alpha = 0.09f)

    @Composable
    fun MiniCircle(item: HomeBottomSideItem, symbol: String) {
        Box(
            modifier = Modifier
                .size(36.dp)
                .clip(CircleShape)
                .background(pillFill)
                .border(0.8.dp, pillStroke, CircleShape),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = mapPluginSymbolToImageVector(symbol),
                contentDescription = null,
                tint = iconColor,
                modifier = Modifier.size(15.dp)
            )
            if (item == HomeBottomSideItem.HOST_NETWORK) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(top = 6.dp, end = 6.dp)
                        .size(6.5.dp)
                        .clip(CircleShape)
                        .background(colors.accentGreen)
                )
            } else if (item == HomeBottomSideItem.NOTIFICATION_CENTER) {
                Box(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(top = 6.dp, end = 6.dp)
                        .size(6.5.dp)
                        .clip(CircleShape)
                        .background(colors.accentRed)
                )
            }
        }
    }

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(54.dp)
            .clip(RoundedCornerShape(15.dp))
            .background(if (colors.isDark) Color.Black.copy(alpha = 0.62f) else colors.background)
            .border(0.7.dp, colors.textPrimary.copy(alpha = 0.07f), RoundedCornerShape(15.dp))
            .padding(horizontal = 12.dp),
        contentAlignment = Alignment.Center
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            if (left != HomeBottomSideItem.NONE) {
                MiniCircle(left, leftSymbol)
            }
            if (center == HomeBottomCenterItem.SEARCH_BAR) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .height(36.dp)
                        .clip(CircleShape)
                        .background(pillFill)
                        .border(0.8.dp, pillStroke, CircleShape)
                        .padding(horizontal = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Search,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = "搜索会话或工作区...".loc,
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            } else {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(36.dp)
                        .clip(CircleShape)
                        .background(pillFill)
                        .border(0.8.dp, pillStroke, CircleShape)
                        .padding(horizontal = 12.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Edit,
                            contentDescription = null,
                            tint = iconColor,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = "新对话".loc,
                            color = colors.textPrimary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                        if (targetSummary.isNotBlank()) {
                            Text(
                                text = "·",
                                color = colors.textMuted,
                                fontSize = 11.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                            Text(
                                text = targetSummary,
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                        }
                    }
                }
            }
            if (left != HomeBottomSideItem.NONE && right != HomeBottomSideItem.NONE) {
                MiniCircle(right, rightSymbol)
            }
        }
    }
}
