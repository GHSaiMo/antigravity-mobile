package com.antigravity.mobile.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.CallSplit
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AddCircle
import androidx.compose.material.icons.filled.Alarm
import androidx.compose.material.icons.filled.CallSplit
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CheckCircleOutline
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Cloud
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.LaptopMac
import androidx.compose.material.icons.filled.MarkChatUnread
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.SwapVert
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.filled.UnfoldLess
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import com.antigravity.mobile.data.service.ConversationGroupBy
import com.antigravity.mobile.ui.theme.AntigravityColors
import androidx.compose.ui.layout.SubcomposeLayout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.viewmodel.BranchGroup
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.StatusFilterCounts
import com.antigravity.mobile.ui.viewmodel.StatusQuickFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceSection

/**
 * Dismissible warning banner surfaced when a multi-node hub responds with partial nodes
 * (`X-Hub-Partial-Nodes` / `X-MGY-Partial-Nodes`) or when sync falls back to local cache.
 */
@Composable
fun SyncWarningBanner(
    message: String,
    onRetry: () -> Unit,
    onDismiss: () -> Unit,
    launchState: ConversationListViewModel.SyncWarningLaunchState = ConversationListViewModel.SyncWarningLaunchState(),
    onLaunchUpstream: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val showLaunchAction = onLaunchUpstream != null && (launchState.canLaunch || launchState.isLaunching)
    val launchLabel = when {
        launchState.isLaunching -> launchState.statusText
            ?: if (launchState.target == "cli") "正在唤醒电脑端 Antigravity CLI...".loc else "正在启动电脑端 Antigravity...".loc
        launchState.target == "cli" -> "启动电脑端 Antigravity CLI".loc
        else -> "启动电脑端 Antigravity".loc
    }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.16f else 0.12f))
            .border(0.8.dp, colors.accentOrange.copy(alpha = 0.30f), RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Warning,
                contentDescription = null,
                tint = colors.accentOrange,
                modifier = Modifier.size(15.dp)
            )
            Text(
                text = message,
                color = colors.textPrimary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.Medium,
                lineHeight = 16.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (!showLaunchAction) {
                Text(
                    text = "重试".loc,
                    color = colors.accentIndigo,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(onClick = onRetry)
                        .padding(horizontal = 6.dp, vertical = 3.dp)
                )
            }
            Icon(
                imageVector = Icons.Default.Close,
                contentDescription = "关闭".loc,
                tint = colors.textSecondary,
                modifier = Modifier
                    .size(20.dp)
                    .clip(CircleShape)
                    .clickable(onClick = onDismiss)
                    .padding(3.dp)
            )
        }

        if (showLaunchAction) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f, fill = false)
                        .clip(RoundedCornerShape(8.dp))
                        .background(
                            colors.accentIndigo.copy(
                                alpha = if (launchState.isLaunching) 0.72f else 1f
                            )
                        )
                        .clickable(enabled = !launchState.isLaunching) {
                            onLaunchUpstream?.invoke()
                        }
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (launchState.isLaunching) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(12.dp),
                            strokeWidth = 1.8.dp,
                            color = Color.White
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Default.PlayArrow,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                    Text(
                        text = launchLabel,
                        color = Color.White,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                Text(
                    text = "重试".loc,
                    color = if (launchState.isLaunching) colors.textMuted else colors.accentIndigo,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(enabled = !launchState.isLaunching, onClick = onRetry)
                        .padding(horizontal = 6.dp, vertical = 4.dp)
                )
            }

            if (!launchState.errorText.isNullOrBlank()) {
                Text(
                    text = launchState.errorText,
                    color = colors.accentOrange,
                    fontSize = 11.5.sp,
                    lineHeight = 15.sp,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

/**
 * Compact background-tasks indicator pill used alongside the Workbench toolbar.
 */
@Composable
fun CompactBackgroundTasksPill(
    count: Int,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    compact: Boolean = false,
    fixedHeight: Dp? = null
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = modifier
            .then(if (fixedHeight != null) Modifier.height(fixedHeight) else Modifier)
            .clip(CircleShape)
            .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.11f))
            .border(0.7.dp, colors.accentIndigo.copy(alpha = 0.28f), CircleShape)
            .clickable(onClick = onClick)
            .padding(
                horizontal = if (compact) 8.dp else 9.dp,
                vertical = if (fixedHeight != null) 0.dp else 5.dp
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        TerminalRunningIndicator(size = 11.dp, color = colors.accentIndigo)
        Text(
            text = if (compact) "$count" else "%d 后台".loc(count),
            color = colors.accentIndigo,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            softWrap = false
        )
    }
}

/**
 * G3: Horizontal scrollable quick status filter capsule bar (`全部`, `运行中`, `待处理`, `异常`, `已完成`).
 * Supports long-pressing the `待处理` pill when plain unread items are markable to trigger "全部标为已读 (N)".
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun StatusQuickFilterBar(
    selectedFilter: StatusQuickFilter,
    counts: StatusFilterCounts,
    onSelectFilter: (StatusQuickFilter) -> Unit,
    modifier: Modifier = Modifier,
    pendingUnreadCount: Int = 0,
    onRequestMarkAllPendingRead: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val visibleFilters = StatusQuickFilter.entries
    var pendingMenuExpanded by remember { mutableStateOf(false) }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState())
            .padding(vertical = 1.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        visibleFilters.forEach { filter ->
            val isSelected = selectedFilter == filter
            val count = counts.countFor(filter)
            val bgColor = if (isSelected) colors.accentIndigo else colors.surface
            val borderColor = if (isSelected) {
                Color.White.copy(alpha = 0.16f)
            } else {
                colors.border.copy(alpha = 0.8f)
            }
            val fgColor = if (isSelected) Color.White else colors.textPrimary.copy(alpha = 0.82f)
            val hasPendingContextMenu =
                filter == StatusQuickFilter.NEEDS_ACTION &&
                    pendingUnreadCount > 0 &&
                    onRequestMarkAllPendingRead != null

            Box {
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(bgColor)
                        .border(0.7.dp, borderColor, CircleShape)
                        .then(
                            if (hasPendingContextMenu) {
                                Modifier.combinedClickable(
                                    onClick = {
                                        val next = if (isSelected && filter != StatusQuickFilter.ALL) {
                                            StatusQuickFilter.ALL
                                        } else {
                                            filter
                                        }
                                        onSelectFilter(next)
                                    },
                                    onLongClick = {
                                        haptic.medium()
                                        pendingMenuExpanded = true
                                    }
                                )
                            } else {
                                Modifier.clickable {
                                    val next = if (isSelected && filter != StatusQuickFilter.ALL) {
                                        StatusQuickFilter.ALL
                                    } else {
                                        filter
                                    }
                                    onSelectFilter(next)
                                }
                            }
                        )
                        .padding(horizontal = 10.dp, vertical = 5.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.5.dp)
                ) {
                    if (filter == StatusQuickFilter.RUNNING && count > 0) {
                        Box(
                            modifier = Modifier
                                .size(5.5.dp)
                                .clip(CircleShape)
                                .background(if (isSelected) Color.White else colors.accentGreen)
                        )
                    } else if (filter == StatusQuickFilter.NEEDS_ACTION && count > 0) {
                        Box(
                            modifier = Modifier
                                .size(5.5.dp)
                                .clip(CircleShape)
                                .background(if (isSelected) Color.White else colors.accentBlue)
                        )
                    } else if (filter == StatusQuickFilter.ERROR && count > 0) {
                        Box(
                            modifier = Modifier
                                .size(5.5.dp)
                                .clip(CircleShape)
                                .background(if (isSelected) Color.White else colors.accentRed)
                        )
                    }
                    Text(
                        text = filter.title,
                        color = fgColor,
                        fontSize = 12.sp,
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                        maxLines = 1,
                        softWrap = false
                    )
                    if (count > 0 || filter == StatusQuickFilter.ALL) {
                        Text(
                            text = count.toString(),
                            color = fgColor.copy(alpha = if (isSelected) 0.92f else 0.58f),
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }

                if (hasPendingContextMenu) {
                    DropdownMenu(
                        expanded = pendingMenuExpanded,
                        onDismissRequest = { pendingMenuExpanded = false },
                        containerColor = colors.surface,
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "全部标为已读 (%d)".loc(pendingUnreadCount),
                                    color = colors.textPrimary,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium
                                )
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = Icons.Default.CheckCircleOutline,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(18.dp)
                                )
                            },
                            onClick = {
                                pendingMenuExpanded = false
                                onRequestMarkAllPendingRead?.invoke()
                            }
                        )
                    }
                }
            }
        }
    }
}

/**
 * M2: Inline "Mark All Read" action bar displayed directly below [StatusQuickFilterBar]
 * when `selectedStatusFilter == NEEDS_ACTION && searchQuery.isBlank() && unreadCount > 0`.
 */
@Composable
fun PendingUnreadActionBar(
    unreadCount: Int,
    isMarkingAllRead: Boolean,
    onMarkAllRead: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 2.dp, vertical = 1.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Row(
            modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(colors.accentBlue)
            )
            Text(
                text = "%d 条未读".loc(unreadCount),
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.Medium,
                style = TextStyle(fontFeatureSettings = "tnum"),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        Row(
            modifier = Modifier
                .clip(CircleShape)
                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.10f))
                .border(0.7.dp, colors.accentIndigo.copy(alpha = 0.24f), CircleShape)
                .clickable(enabled = !isMarkingAllRead, onClick = onMarkAllRead)
                .semantics {
                    role = Role.Button
                    contentDescription = "将当前待处理列表中的 %d 条未读会话全部标为已读".loc(unreadCount)
                }
                .padding(horizontal = 10.dp, vertical = 4.5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            if (isMarkingAllRead) {
                CircularProgressIndicator(
                    modifier = Modifier.size(12.dp),
                    strokeWidth = 1.6.dp,
                    color = colors.accentIndigo
                )
            } else {
                Icon(
                    imageVector = Icons.Default.CheckCircleOutline,
                    contentDescription = null,
                    tint = colors.accentIndigo,
                    modifier = Modifier.size(13.dp)
                )
            }
            Text(
                text = "全部已读".loc,
                color = colors.accentIndigo,
                fontSize = 12.5.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

internal enum class CollapseButtonMode {
    FULL,
    SHORT,
    ICON_ONLY
}

/**
 * Short sort-order label aligned 1:1 with iOS `Localizable.xcstrings` (`sort.short.*`) across all 20
 * locales, avoiding collisions with existing verb/noun keys ("更新" / "提问") in `assets/i18n/<lang>.json`.
 */
internal fun sortOrderShortLabel(
    sortOrder: String,
    lang: L10n.AppLang = L10n.currentLang
): String = when (sortOrder) {
    PreferencesManager.SORT_ORDER_CREATED -> when (lang) {
        L10n.AppLang.ZH -> "手动"
        L10n.AppLang.ZH_HANT -> "手動"
        L10n.AppLang.EN -> "Manual"
        L10n.AppLang.JA -> "手動"
        L10n.AppLang.TR -> "Manuel"
        L10n.AppLang.VI -> "Thủ công"
        L10n.AppLang.KO -> "수동"
        L10n.AppLang.PT_BR -> "Manual"
        L10n.AppLang.RU -> "Вручную"
        L10n.AppLang.ES -> "Manual"
        L10n.AppLang.DE -> "Manuell"
        L10n.AppLang.FR -> "Manuel"
        L10n.AppLang.ID -> "Manual"
        L10n.AppLang.TH -> "ด้วยตนเอง"
        L10n.AppLang.IT -> "Manuale"
        L10n.AppLang.PL -> "Ręcznie"
        L10n.AppLang.AR -> "يدوي"
        L10n.AppLang.UK -> "Вручну"
        L10n.AppLang.HE -> "ידני"
        L10n.AppLang.MS -> "Manual"
    }
    PreferencesManager.SORT_ORDER_LAST_PROMPT -> when (lang) {
        L10n.AppLang.ZH -> "提问"
        L10n.AppLang.ZH_HANT -> "提問"
        L10n.AppLang.EN -> "Prompt"
        L10n.AppLang.JA -> "プロンプト"
        L10n.AppLang.TR -> "İstem"
        L10n.AppLang.VI -> "Prompt"
        L10n.AppLang.KO -> "프롬프트"
        L10n.AppLang.PT_BR -> "Prompt"
        L10n.AppLang.RU -> "Запрос"
        L10n.AppLang.ES -> "Prompt"
        L10n.AppLang.DE -> "Prompt"
        L10n.AppLang.FR -> "Prompt"
        L10n.AppLang.ID -> "Prompt"
        L10n.AppLang.TH -> "พรอมต์"
        L10n.AppLang.IT -> "Prompt"
        L10n.AppLang.PL -> "Prompt"
        L10n.AppLang.AR -> "موجّه"
        L10n.AppLang.UK -> "Запит"
        L10n.AppLang.HE -> "הנחיה"
        L10n.AppLang.MS -> "Prompt"
    }
    else -> when (lang) {
        L10n.AppLang.ZH -> "更新"
        L10n.AppLang.ZH_HANT -> "更新"
        L10n.AppLang.EN -> "Updated"
        L10n.AppLang.JA -> "更新"
        L10n.AppLang.TR -> "Güncel"
        L10n.AppLang.VI -> "Cập nhật"
        L10n.AppLang.KO -> "업데이트"
        L10n.AppLang.PT_BR -> "Atualizado"
        L10n.AppLang.RU -> "Обновл."
        L10n.AppLang.ES -> "Actualiz."
        L10n.AppLang.DE -> "Aktual."
        L10n.AppLang.FR -> "Mis à jour"
        L10n.AppLang.ID -> "Diperbarui"
        L10n.AppLang.TH -> "อัปเดต"
        L10n.AppLang.IT -> "Aggiorn."
        L10n.AppLang.PL -> "Aktual."
        L10n.AppLang.AR -> "محدّث"
        L10n.AppLang.UK -> "Оновл."
        L10n.AppLang.HE -> "עודכן"
        L10n.AppLang.MS -> "Dikemas kini"
    }
}

/**
 * G2: Top workbench toolbar with leading-aligned sequential pills:
 * `[workspace drawer] → [3-state elastic collapse] → [adaptive split/merged group + sort] → [trailing bg tasks]`.
 * Zero horizontal scrolling; every capsule locks to a single font-scale-aware height measured once per pass.
 */
@Composable
fun WorkspaceSectionsToolbar(
    sectionCount: Int,
    isGroupedByWorkspace: Boolean,
    allCollapsed: Boolean,
    conversationSortOrder: String,
    showCollapseToggle: Boolean,
    backgroundTaskCount: Int,
    onOpenDrawer: () -> Unit,
    onBackgroundTasksTap: () -> Unit,
    onToggleAllCollapse: () -> Unit,
    onSelectSortOrder: (String) -> Unit,
    onToggleGrouping: () -> Unit,
    conversationGroupBy: ConversationGroupBy = if (isGroupedByWorkspace) ConversationGroupBy.PROJECT else ConversationGroupBy.NONE,
    sortProjectFoldersByRecentActivity: Boolean = true,
    hasMultipleSections: Boolean = sectionCount > 1,
    onSelectGroupBy: ((ConversationGroupBy) -> Unit)? = null,
    onToggleSortProjectsByRecentActivity: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val isCreation = conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED
    val isLastPrompt = conversationSortOrder == PreferencesManager.SORT_ORDER_LAST_PROMPT
    val isRecent = !isCreation && !isLastPrompt
    var groupMenuExpanded by remember { mutableStateOf(false) }
    var sortMenuExpanded by remember { mutableStateOf(false) }
    var mergedMenuExpanded by remember { mutableStateOf(false) }

    val countLabel = if (conversationGroupBy == ConversationGroupBy.PROJECT) {
        if (sectionCount == 0) "已固定".loc else "%d 个工作区".loc(sectionCount)
    } else {
        "%d 个分组".loc(sectionCount)
    }
    val groupLabel = if (conversationGroupBy == ConversationGroupBy.REPO && L10n.isRtl) {
        "\u2066${conversationGroupBy.displayName}\u2069"
    } else {
        conversationGroupBy.displayName
    }
    val sortFullLabel = when {
        isCreation -> "手动排序".loc
        isLastPrompt -> "最近提问".loc
        else -> "最近更新".loc
    }
    val sortShortLabel = sortOrderShortLabel(conversationSortOrder)
    val sortIcon = when {
        isCreation -> Icons.Default.SwapVert
        isLastPrompt -> Icons.Default.ChatBubbleOutline
        else -> Icons.Default.Schedule
    }
    val canSplitMenus = onSelectGroupBy != null

    @Composable
    fun GroupByDropdownItems(onDismiss: () -> Unit) {
        if (onSelectGroupBy != null) {
            DropdownMenuItem(
                text = {
                    Text(
                        text = "分组依据".loc,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                },
                enabled = false,
                onClick = {}
            )
            ConversationGroupBy.entries.forEach { mode ->
                val selected = conversationGroupBy == mode
                DropdownMenuItem(
                    text = {
                        Text(
                            text = mode.displayName,
                            color = if (selected) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = if (selected) Icons.Default.Check else groupByIcon(mode),
                            contentDescription = null,
                            tint = if (selected) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(17.dp)
                        )
                    },
                    onClick = {
                        onDismiss()
                        onSelectGroupBy(mode)
                    }
                )
            }
        } else {
            DropdownMenuItem(
                text = {
                    Text(
                        text = "按工作区折叠分组".loc,
                        color = if (isGroupedByWorkspace) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (isGroupedByWorkspace) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (isGroupedByWorkspace) Icons.Default.Check else Icons.Default.Folder,
                        contentDescription = null,
                        tint = if (isGroupedByWorkspace) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    onDismiss()
                    onToggleGrouping()
                }
            )
        }
    }

    @Composable
    fun SortOrderDropdownItems(onDismiss: () -> Unit) {
        DropdownMenuItem(
            text = {
                Text(
                    text = "排序方式".loc,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textSecondary
                )
            },
            enabled = false,
            onClick = {}
        )
        DropdownMenuItem(
            text = {
                Text(
                    text = "最近更新".loc,
                    color = if (isRecent) colors.accentIndigo else colors.textPrimary,
                    fontWeight = if (isRecent) FontWeight.SemiBold else FontWeight.Normal,
                    fontSize = 14.sp
                )
            },
            leadingIcon = {
                Icon(
                    imageVector = if (isRecent) Icons.Default.Check else Icons.Default.Schedule,
                    contentDescription = null,
                    tint = if (isRecent) colors.accentIndigo else colors.textSecondary,
                    modifier = Modifier.size(17.dp)
                )
            },
            onClick = {
                onDismiss()
                onSelectSortOrder(PreferencesManager.SORT_ORDER_RECENT)
            }
        )
        DropdownMenuItem(
            text = {
                Text(
                    text = "最近提问".loc,
                    color = if (isLastPrompt) colors.accentIndigo else colors.textPrimary,
                    fontWeight = if (isLastPrompt) FontWeight.SemiBold else FontWeight.Normal,
                    fontSize = 14.sp
                )
            },
            leadingIcon = {
                Icon(
                    imageVector = if (isLastPrompt) Icons.Default.Check else Icons.Default.ChatBubbleOutline,
                    contentDescription = null,
                    tint = if (isLastPrompt) colors.accentIndigo else colors.textSecondary,
                    modifier = Modifier.size(17.dp)
                )
            },
            onClick = {
                onDismiss()
                onSelectSortOrder(PreferencesManager.SORT_ORDER_LAST_PROMPT)
            }
        )
        DropdownMenuItem(
            text = {
                Text(
                    text = "手动排序".loc,
                    color = if (isCreation) colors.accentIndigo else colors.textPrimary,
                    fontWeight = if (isCreation) FontWeight.SemiBold else FontWeight.Normal,
                    fontSize = 14.sp
                )
            },
            leadingIcon = {
                Icon(
                    imageVector = if (isCreation) Icons.Default.Check else Icons.Default.SwapVert,
                    contentDescription = null,
                    tint = if (isCreation) colors.accentIndigo else colors.textSecondary,
                    modifier = Modifier.size(17.dp)
                )
            },
            onClick = {
                onDismiss()
                onSelectSortOrder(PreferencesManager.SORT_ORDER_CREATED)
            }
        )
        if (conversationGroupBy == ConversationGroupBy.PROJECT && !isCreation && onToggleSortProjectsByRecentActivity != null) {
            DropdownMenuItem(
                text = {
                    Text(
                        text = "项目按最近活动排序".loc,
                        color = if (sortProjectFoldersByRecentActivity) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (sortProjectFoldersByRecentActivity) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (sortProjectFoldersByRecentActivity) Icons.Default.Check else Icons.Default.Schedule,
                        contentDescription = null,
                        tint = if (sortProjectFoldersByRecentActivity) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    onDismiss()
                    onToggleSortProjectsByRecentActivity()
                }
            )
        }
    }

    @Composable
    fun ToolbarRow(
        pillHeight: Dp,
        collapseMode: CollapseButtonMode,
        splitMenus: Boolean,
        shortSplitSort: Boolean,
        compactDrawer: Boolean,
        compactBg: Boolean,
        compactMerged: Boolean,
        allowSortEllipsis: Boolean,
        itemGap: Dp,
        attachMenu: Boolean
    ) {
        Row(
            modifier = Modifier.padding(vertical = 1.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(itemGap)
        ) {
            // 1. Workspace / group count drawer trigger (or plain summary for single section)
            if (isGroupedByWorkspace && hasMultipleSections) {
                Row(
                    modifier = Modifier
                        .height(pillHeight)
                        .clip(CircleShape)
                        .background(colors.surface)
                        .border(0.7.dp, colors.border.copy(alpha = 0.8f), CircleShape)
                        .clickable(onClick = onOpenDrawer)
                        .padding(horizontal = if (compactDrawer) 8.dp else 9.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.5.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Menu,
                        contentDescription = countLabel,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = if (compactDrawer) "$sectionCount" else countLabel,
                        color = colors.textPrimary.copy(alpha = 0.9f),
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            } else {
                Row(
                    modifier = Modifier.height(pillHeight),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Icon(
                        imageVector = groupByIcon(conversationGroupBy),
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(13.dp)
                    )
                    Text(
                        text = if (isGroupedByWorkspace) countLabel else "全部会话".loc,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }

            // 2. 3-state elastic Collapse/Expand-All toggle (height locked across all 3 states)
            if (showCollapseToggle) {
                val isIconOnly = collapseMode == CollapseButtonMode.ICON_ONLY
                val collapseText = when (collapseMode) {
                    CollapseButtonMode.FULL -> if (allCollapsed) "全部展开".loc else "全部收起".loc
                    CollapseButtonMode.SHORT -> if (allCollapsed) "展开".loc else "收起".loc
                    CollapseButtonMode.ICON_ONLY -> ""
                }
                Row(
                    modifier = Modifier
                        .height(pillHeight)
                        .then(if (isIconOnly) Modifier.widthIn(min = pillHeight) else Modifier)
                        .clip(CircleShape)
                        .background(colors.surface)
                        .border(0.7.dp, colors.border.copy(alpha = 0.8f), CircleShape)
                        .clickable(onClick = onToggleAllCollapse)
                        .padding(horizontal = if (isIconOnly) 6.dp else 8.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = if (isIconOnly) Arrangement.Center else Arrangement.spacedBy(3.5.dp)
                ) {
                    Icon(
                        imageVector = if (allCollapsed) Icons.Default.UnfoldMore else Icons.Default.UnfoldLess,
                        contentDescription = if (allCollapsed) "全部展开".loc else "全部收起".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(if (isIconOnly) 14.dp else 12.dp)
                    )
                    if (!isIconOnly) {
                        Text(
                            text = collapseText,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }

            // 3. Adaptive Split ([Group ▾] [Sort ▾]) or Merged ([Group · ShortSort ▾]) menus
            if (splitMenus && canSplitMenus) {
                Box {
                    Row(
                        modifier = Modifier
                            .height(pillHeight)
                            .clip(CircleShape)
                            .background(colors.surface)
                            .border(0.7.dp, colors.border.copy(alpha = 0.8f), CircleShape)
                            .clickable { groupMenuExpanded = true }
                            .padding(horizontal = 8.5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = groupByIcon(conversationGroupBy),
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(12.dp)
                        )
                        Text(
                            text = groupLabel,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(13.dp)
                        )
                    }
                    if (attachMenu) {
                        DropdownMenu(
                            expanded = groupMenuExpanded,
                            onDismissRequest = { groupMenuExpanded = false },
                            containerColor = colors.surface
                        ) {
                            GroupByDropdownItems(onDismiss = { groupMenuExpanded = false })
                        }
                    }
                }

                Box {
                    Row(
                        modifier = Modifier
                            .height(pillHeight)
                            .clip(CircleShape)
                            .background(colors.surface)
                            .border(0.7.dp, colors.border.copy(alpha = 0.8f), CircleShape)
                            .clickable { sortMenuExpanded = true }
                            .padding(horizontal = 8.5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = sortIcon,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(12.dp)
                        )
                        Text(
                            text = if (shortSplitSort) sortShortLabel else sortFullLabel,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(13.dp)
                        )
                    }
                    if (attachMenu) {
                        DropdownMenu(
                            expanded = sortMenuExpanded,
                            onDismissRequest = { sortMenuExpanded = false },
                            containerColor = colors.surface
                        ) {
                            SortOrderDropdownItems(onDismiss = { sortMenuExpanded = false })
                        }
                    }
                }
            } else {
                val mergedModifier = if (allowSortEllipsis) Modifier.weight(1f, fill = false) else Modifier
                Box(modifier = mergedModifier) {
                    Row(
                        modifier = Modifier
                            .height(pillHeight)
                            .clip(CircleShape)
                            .background(colors.surface)
                            .border(0.7.dp, colors.border.copy(alpha = 0.8f), CircleShape)
                            .clickable { mergedMenuExpanded = true }
                            .padding(horizontal = if (compactMerged) 7.5.dp else 8.5.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(if (compactMerged) 3.5.dp else 4.dp)
                    ) {
                        Icon(
                            imageVector = groupByIcon(conversationGroupBy),
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(if (compactMerged) 11.5.dp else 12.dp)
                        )
                        Text(
                            text = "$groupLabel · $sortShortLabel",
                            color = colors.textSecondary,
                            fontSize = if (compactMerged) 11.sp else 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            overflow = if (allowSortEllipsis) TextOverflow.Ellipsis else TextOverflow.Clip,
                            modifier = if (allowSortEllipsis) Modifier.weight(1f, fill = false) else Modifier
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(if (compactMerged) 12.dp else 13.dp)
                        )
                    }

                    if (attachMenu) {
                        DropdownMenu(
                            expanded = mergedMenuExpanded,
                            onDismissRequest = { mergedMenuExpanded = false },
                            containerColor = colors.surface
                        ) {
                            SortOrderDropdownItems(onDismiss = { mergedMenuExpanded = false })
                            HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                            GroupByDropdownItems(onDismiss = { mergedMenuExpanded = false })
                        }
                    }
                }
            }

            // 4. Trailing background tasks pill (height locked to `pillHeight` in both full & compact modes)
            if (backgroundTaskCount > 0) {
                CompactBackgroundTasksPill(
                    count = backgroundTaskCount,
                    onClick = onBackgroundTasksTap,
                    compact = compactBg,
                    fixedHeight = pillHeight
                )
            }
        }
    }

    // 9-tier left-aligned adaptive ladder (strictly zero horizontal scroll):
    // T0: Full collapse + Split full sort        -> T1: Short collapse + Split full sort
    // T2: Short collapse + Split short sort      -> T3: Full collapse + Merged
    // T4: Short collapse + Merged                -> T5: Icon-only collapse + Merged
    // T6: Icon-only collapse + Merged + compact bg -> T7: Icon-only + compact Merged + compact bg
    // T8: Count-only drawer + Icon-only + compact Ellipsis Merged + compact bg (final guard).
    SubcomposeLayout(modifier = modifier.fillMaxWidth()) { constraints ->
        val maxW = constraints.maxWidth
        val unbounded = Constraints(
            minWidth = 0,
            maxWidth = Constraints.Infinity,
            minHeight = constraints.minHeight,
            maxHeight = constraints.maxHeight
        )
        // Measure canonical text capsule height once per layout pass so icon-only & compact pills
        // maintain exact 0px height parity across all font scales (85%-200%) and 20 locales.
        val canonicalHeightPx = maxOf(
            28.dp.roundToPx(),
            subcompose("height_ref") {
                Row(
                    modifier = Modifier.padding(vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "$countLabel $sortFullLabel",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }.first().measure(unbounded).height
        )
        val pillHeightDp = canonicalHeightPx.toDp()

        data class Tier(
            val id: Int,
            val collapseMode: CollapseButtonMode,
            val splitMenus: Boolean,
            val shortSplitSort: Boolean,
            val compactDrawer: Boolean,
            val compactBg: Boolean,
            val compactMerged: Boolean,
            val itemGap: Dp
        )
        val candidates = buildList {
            if (canSplitMenus) {
                add(Tier(0, CollapseButtonMode.FULL, true, false, false, false, false, 6.dp))
                if (showCollapseToggle) {
                    add(Tier(1, CollapseButtonMode.SHORT, true, false, false, false, false, 6.dp))
                }
                if (sortShortLabel != sortFullLabel) {
                    add(Tier(2, if (showCollapseToggle) CollapseButtonMode.SHORT else CollapseButtonMode.FULL, true, true, false, false, false, 6.dp))
                }
            }
            add(Tier(3, CollapseButtonMode.FULL, false, false, false, false, false, 6.dp))
            if (showCollapseToggle) {
                add(Tier(4, CollapseButtonMode.SHORT, false, false, false, false, false, 6.dp))
                add(Tier(5, CollapseButtonMode.ICON_ONLY, false, false, false, false, false, 5.dp))
            }
            if (backgroundTaskCount > 0) {
                add(Tier(6, if (showCollapseToggle) CollapseButtonMode.ICON_ONLY else CollapseButtonMode.FULL, false, false, false, true, false, 5.dp))
            }
            add(Tier(7, if (showCollapseToggle) CollapseButtonMode.ICON_ONLY else CollapseButtonMode.FULL, false, false, false, backgroundTaskCount > 0, true, 5.dp))
            if (isGroupedByWorkspace && hasMultipleSections) {
                add(Tier(8, if (showCollapseToggle) CollapseButtonMode.ICON_ONLY else CollapseButtonMode.FULL, false, false, true, backgroundTaskCount > 0, true, 4.dp))
            }
        }
        var chosen: Tier? = null
        for (tier in candidates) {
            val probe = subcompose("probe_${tier.id}") {
                ToolbarRow(
                    pillHeight = pillHeightDp,
                    collapseMode = tier.collapseMode,
                    splitMenus = tier.splitMenus,
                    shortSplitSort = tier.shortSplitSort,
                    compactDrawer = tier.compactDrawer,
                    compactBg = tier.compactBg,
                    compactMerged = tier.compactMerged,
                    allowSortEllipsis = false,
                    itemGap = tier.itemGap,
                    attachMenu = false
                )
            }.first().measure(unbounded)
            if (probe.width <= maxW) {
                chosen = tier
                break
            }
        }
        val finalTier = chosen ?: candidates.last()
        val allowEllipsis = chosen == null
        val placeable = subcompose("active") {
            ToolbarRow(
                pillHeight = pillHeightDp,
                collapseMode = finalTier.collapseMode,
                splitMenus = finalTier.splitMenus,
                shortSplitSort = finalTier.shortSplitSort,
                compactDrawer = finalTier.compactDrawer,
                compactBg = finalTier.compactBg,
                compactMerged = finalTier.compactMerged,
                allowSortEllipsis = allowEllipsis,
                itemGap = finalTier.itemGap,
                attachMenu = true
            )
        }.first().measure(constraints.copy(minWidth = maxW, maxWidth = maxW))
        layout(placeable.width, placeable.height) {
            placeable.placeRelative(0, 0)
        }
    }
}

internal enum class FolderAggregateKind {
    ACTION, ERROR, WORKING, DRAFT, UNREAD, NONE
}

internal data class FolderAggregateSummary(
    val kind: FolderAggregateKind,
    val workingCount: Int = 0,
    val unreadCount: Int = 0
)

internal fun summarizeFolderGroups(
    groups: List<BranchGroup>,
    hasLocalDraft: (String) -> Boolean
): FolderAggregateSummary {
    var hasAction = false
    var hasError = false
    var workingCount = 0
    var hasDraft = false
    var unreadCount = 0
    for (g in groups) {
        val all = buildList(1 + g.branches.size) {
            add(g.root)
            addAll(g.branches)
        }
        for (c in all) {
            if (c.status.needsAction) hasAction = true
            if (c.status.isError) hasError = true
            if (c.isWorking) workingCount++
            if (c.isDraft || hasLocalDraft(c.id)) hasDraft = true
            if (c.isUnread) unreadCount++
        }
    }
    val kind = when {
        hasAction -> FolderAggregateKind.ACTION
        hasError -> FolderAggregateKind.ERROR
        workingCount > 0 -> FolderAggregateKind.WORKING
        hasDraft -> FolderAggregateKind.DRAFT
        unreadCount > 0 -> FolderAggregateKind.UNREAD
        else -> FolderAggregateKind.NONE
    }
    return FolderAggregateSummary(kind = kind, workingCount = workingCount, unreadCount = unreadCount)
}

internal fun summarizeWorkspaceSection(section: WorkspaceSection): FolderAggregateSummary {
    val kind = when {
        section.needsActionCount > 0 -> FolderAggregateKind.ACTION
        section.errorCount > 0 -> FolderAggregateKind.ERROR
        section.runningCount > 0 -> FolderAggregateKind.WORKING
        section.draftCount > 0 -> FolderAggregateKind.DRAFT
        section.unreadCount > 0 -> FolderAggregateKind.UNREAD
        else -> FolderAggregateKind.NONE
    }
    return FolderAggregateSummary(
        kind = kind,
        workingCount = section.runningCount,
        unreadCount = section.unreadCount
    )
}

@Composable
internal fun FolderAggregateStatusPill(
    summary: FolderAggregateSummary,
    compactDotForWorking: Boolean = false,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    when (summary.kind) {
        FolderAggregateKind.ACTION -> {
            Text(
                text = "待审批".loc,
                color = colors.accentBlue,
                fontSize = 10.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                softWrap = false,
                modifier = modifier
                    .clip(CircleShape)
                    .background(colors.accentBlue.copy(alpha = 0.15f))
                    .padding(horizontal = 6.dp, vertical = 2.dp)
            )
        }
        FolderAggregateKind.ERROR -> {
            Text(
                text = "错误".loc,
                color = colors.accentRed,
                fontSize = 10.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                softWrap = false,
                modifier = modifier
                    .clip(CircleShape)
                    .background(colors.accentRed.copy(alpha = 0.15f))
                    .padding(horizontal = 6.dp, vertical = 2.dp)
            )
        }
        FolderAggregateKind.WORKING -> {
            if (compactDotForWorking) {
                Row(
                    modifier = modifier
                        .clip(CircleShape)
                        .background(
                            if (summary.workingCount > 1) colors.accentGreen.copy(alpha = 0.14f) else Color.Transparent
                        )
                        .padding(horizontal = if (summary.workingCount > 1) 5.5.dp else 3.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(5.5.dp)
                            .clip(CircleShape)
                            .background(colors.accentGreen)
                    )
                    if (summary.workingCount > 1) {
                        Text(
                            text = summary.workingCount.toString(),
                            color = colors.accentGreen,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            } else {
                Row(
                    modifier = modifier
                        .clip(CircleShape)
                        .background(colors.accentGreen.copy(alpha = 0.15f))
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                ) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(9.dp),
                        strokeWidth = 1.4.dp,
                        color = colors.accentGreen
                    )
                    Text(
                        text = if (summary.workingCount > 1) summary.workingCount.toString() else "工作中".loc,
                        color = colors.accentGreen,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }
        FolderAggregateKind.DRAFT -> {
            Text(
                text = "草稿".loc,
                color = colors.accentOrange,
                fontSize = 9.5.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                softWrap = false,
                modifier = modifier
                    .clip(CircleShape)
                    .background(colors.accentOrange.copy(alpha = 0.15f))
                    .padding(horizontal = 5.5.dp, vertical = 2.dp)
            )
        }
        FolderAggregateKind.UNREAD -> {
            Row(
                modifier = modifier
                    .clip(CircleShape)
                    .background(
                        if (summary.unreadCount > 1) colors.accentBlue.copy(alpha = 0.12f) else Color.Transparent
                    )
                    .padding(horizontal = if (summary.unreadCount > 1) 5.5.dp else 3.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(colors.accentBlue)
                )
                if (summary.unreadCount > 1) {
                    Text(
                        text = summary.unreadCount.toString(),
                        color = colors.accentBlue,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }
        FolderAggregateKind.NONE -> Unit
    }
}

/**
 * G2: Collapsible workspace folder section header (tap to fold/unfold, long-press for folder menu,
 * trailing `+` to create a new conversation in that workspace).
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun WorkspaceFolderHeaderRow(
    section: WorkspaceSection,
    isHighlighted: Boolean,
    onToggleCollapse: () -> Unit,
    onLongPress: () -> Unit,
    onNewConversation: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val folderIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
    val chevronRotation by animateFloatAsState(
        targetValue = if (section.isCollapsed) 0f else (if (folderIsRtl) -90f else 90f),
        animationSpec = tween(durationMillis = 220, easing = FastOutSlowInEasing),
        label = "FolderChevronRotation"
    )
    val baseBg = when {
        isHighlighted -> colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.14f)
        section.isCollapsed -> colors.surface.copy(alpha = 0.92f)
        else -> colors.textPrimary.copy(alpha = if (colors.isDark) 0.045f else 0.035f)
    }
    val animatedBg by animateColorAsState(
        targetValue = baseBg,
        animationSpec = tween(durationMillis = 260),
        label = "FolderHeaderBg"
    )
    val borderColor by animateColorAsState(
        targetValue = if (isHighlighted) {
            colors.accentIndigo.copy(alpha = 0.65f)
        } else if (section.isCollapsed) {
            colors.border.copy(alpha = 0.7f)
        } else {
            Color.Transparent
        },
        animationSpec = tween(durationMillis = 260),
        label = "FolderHeaderBorder"
    )
    val summary = remember(
        section.needsActionCount,
        section.errorCount,
        section.runningCount,
        section.draftCount,
        section.unreadCount
    ) {
        summarizeWorkspaceSection(section)
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(11.dp))
            .background(animatedBg)
            .border(if (isHighlighted) 1.2.dp else 0.6.dp, borderColor, RoundedCornerShape(11.dp))
            .combinedClickable(
                onClick = onToggleCollapse,
                onLongClick = onLongPress
            )
            .padding(horizontal = 10.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Icon(
            imageVector = Icons.AutoMirrored.Filled.NavigateNext,
            contentDescription = null,
            tint = colors.textSecondary,
            modifier = Modifier
                .size(15.dp)
                .graphicsLayer { rotationZ = chevronRotation }
        )

        Icon(
            imageVector = sectionGroupIcon(section),
            contentDescription = null,
            tint = sectionGroupTint(section, colors),
            modifier = Modifier.size(14.5.dp)
        )

        if (section.isPinned && section.supportsProjectActions) {
            Icon(
                imageVector = Icons.Default.PushPin,
                contentDescription = "已置顶".loc,
                tint = colors.accentOrange,
                modifier = Modifier.size(11.dp)
            )
        }

        Row(
            modifier = Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            val useMonospace = (section.groupBy == ConversationGroupBy.PROJECT && !section.isPureChat && !section.isPinnedSection) ||
                (section.groupBy == ConversationGroupBy.REPO && section.folderId != "repo:none")
            Text(
                text = section.displayName,
                color = colors.textPrimary,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = if (useMonospace) FontFamily.Monospace else FontFamily.Default,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )

            if (!section.subtitle.isNullOrBlank()) {
                Text(
                    text = section.subtitle,
                    color = colors.textSecondary,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            if (section.isScheduledTask) {
                Icon(
                    imageVector = Icons.Default.Alarm,
                    contentDescription = "定时任务".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(12.dp)
                )
            }

            Text(
                text = section.totalCount.toString(),
                color = colors.textSecondary,
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clip(CircleShape)
                    .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.07f))
                    .padding(horizontal = 6.dp, vertical = 1.5.dp)
            )
        }

        if (section.isCollapsed && summary.kind != FolderAggregateKind.NONE) {
            FolderAggregateStatusPill(summary = summary)
        } else if (!section.isCollapsed && section.runningCount > 0) {
            Box(
                modifier = Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(colors.accentGreen)
            )
        }

        if (section.supportsProjectActions) {
            Box(
                modifier = Modifier
                    .size(26.dp)
                    .clip(CircleShape)
                    .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.07f))
                    .clickable(onClick = onNewConversation),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Add,
                    contentDescription = "在 %s 新建会话".loc(section.displayName),
                    tint = colors.textSecondary,
                    modifier = Modifier.size(14.dp)
                )
            }
        }
    }
}

internal fun groupByIcon(groupBy: ConversationGroupBy): ImageVector = when (groupBy) {
    ConversationGroupBy.PROJECT -> Icons.Default.Folder
    ConversationGroupBy.REPO -> Icons.AutoMirrored.Filled.CallSplit
    ConversationGroupBy.ENVIRONMENT -> Icons.Default.LaptopMac
    ConversationGroupBy.STATUS -> Icons.Default.Tune
    ConversationGroupBy.NONE -> Icons.Default.Menu
}

internal fun sectionGroupIcon(section: WorkspaceSection): ImageVector {
    if (section.isPinnedSection) return Icons.Default.PushPin
    return when (section.groupBy) {
        ConversationGroupBy.PROJECT -> if (section.isPureChat) Icons.Default.ChatBubbleOutline else Icons.Default.Folder
        ConversationGroupBy.REPO -> if (section.folderId == "repo:none") Icons.Default.ChatBubbleOutline else Icons.AutoMirrored.Filled.CallSplit
        ConversationGroupBy.ENVIRONMENT -> if (section.folderId.startsWith("env:cloud")) Icons.Default.Cloud else Icons.Default.LaptopMac
        ConversationGroupBy.STATUS -> when (section.folderId) {
            "status:action" -> Icons.Default.NotificationsActive
            "status:running" -> Icons.Default.PlayArrow
            "status:error" -> Icons.Default.Warning
            "status:unread" -> Icons.Default.MarkChatUnread
            else -> Icons.Default.CheckCircle
        }
        ConversationGroupBy.NONE -> Icons.Default.Folder
    }
}

internal fun sectionGroupTint(section: WorkspaceSection, colors: AntigravityColors): Color {
    if (section.isPinnedSection) return colors.accentOrange
    return when (section.groupBy) {
        ConversationGroupBy.PROJECT -> if (section.isPinned) colors.accentOrange else colors.accentIndigo
        ConversationGroupBy.REPO -> if (section.folderId == "repo:none") colors.textSecondary else colors.accentIndigo
        ConversationGroupBy.ENVIRONMENT -> if (section.folderId.startsWith("env:cloud")) colors.accentBlue else colors.accentIndigo
        ConversationGroupBy.STATUS -> when (section.folderId) {
            "status:action" -> colors.accentBlue
            "status:running" -> colors.accentGreen
            "status:error" -> colors.accentRed
            "status:unread" -> colors.accentBlue
            else -> colors.textSecondary
        }
        ConversationGroupBy.NONE -> colors.accentIndigo
    }
}

/**
 * G2: 5-item folder cap overflow expand/collapse button.
 */
@Composable
fun WorkspaceOverflowRow(
    section: WorkspaceSection,
    hasLocalDraft: (String) -> Boolean,
    onToggleOverflow: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val isExpanded = section.isExpandedOverflow
    val hiddenSummary = remember(section.hiddenGroups) {
        if (isExpanded) FolderAggregateSummary(FolderAggregateKind.NONE)
        else summarizeFolderGroups(section.hiddenGroups, hasLocalDraft)
    }

    if (isExpanded) {
        Row(
            modifier = modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .background(colors.surface.copy(alpha = 0.72f))
                .border(0.7.dp, colors.border.copy(alpha = 0.8f), RoundedCornerShape(10.dp))
                .clickable(onClick = onToggleOverflow)
                .padding(horizontal = 13.dp, vertical = 8.5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(
                imageVector = Icons.Default.KeyboardArrowUp,
                contentDescription = null,
                tint = colors.textSecondary,
                modifier = Modifier.size(14.dp)
            )
            Text(
                text = "收起较早会话（默认显示前 5 条）".loc,
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
        }
        return
    }

    val topDrawerShape = RoundedCornerShape(topStart = 0.dp, topEnd = 0.dp, bottomStart = 11.dp, bottomEnd = 11.dp)
    val stackPeekShape = RoundedCornerShape(topStart = 0.dp, topEnd = 0.dp, bottomStart = 9.dp, bottomEnd = 9.dp)
    val drawerBg = if (colors.isDark) colors.surfaceVariant.copy(alpha = 0.88f) else colors.surface.copy(alpha = 0.90f)
    val stackPeekBg = if (colors.isDark) colors.surfaceVariant.copy(alpha = 0.48f) else colors.surface.copy(alpha = 0.54f)
    val hairline = colors.border.copy(alpha = if (colors.isDark) 0.9f else 0.75f)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp)
            .clickable(onClick = onToggleOverflow),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(topDrawerShape)
                .background(drawerBg)
                .border(0.75.dp, hairline, topDrawerShape)
                .padding(horizontal = 13.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(7.dp)
        ) {
            Icon(
                imageVector = Icons.Default.UnfoldMore,
                contentDescription = null,
                tint = colors.textSecondary,
                modifier = Modifier.size(13.5.dp)
            )
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp)
            ) {
                Text(
                    text = "展开其余 %d 个会话".loc(section.hiddenOverflowCount),
                    color = colors.textPrimary.copy(alpha = 0.78f),
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )

                if (hiddenSummary.kind != FolderAggregateKind.NONE) {
                    FolderAggregateStatusPill(summary = hiddenSummary)
                }
            }
            Icon(
                imageVector = Icons.Default.KeyboardArrowDown,
                contentDescription = null,
                tint = colors.textSecondary.copy(alpha = 0.8f),
                modifier = Modifier.size(14.dp)
            )
        }

        if (section.hiddenOverflowCount >= 2) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 10.dp)
                    .height(5.dp)
                    .clip(stackPeekShape)
                    .background(stackPeekBg)
                    .border(0.65.dp, hairline.copy(alpha = 0.75f), stackPeekShape)
            )
        }
    }
}

/**
 * G4: Compact Git branch badge pill displayed in conversation card footers when no PR badge is shown.
 */
@Composable
fun ConversationBranchBadgePill(
    branchName: String,
    compact: Boolean = false,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val tintBg = if (colors.isDark) {
        colors.accentIndigo.copy(alpha = 0.14f)
    } else {
        Color(0xFF64748B).copy(alpha = 0.10f)
    }
    val tintFg = if (colors.isDark) {
        Color(0xFFCBD5E1)
    } else {
        Color(0xFF475569)
    }

    Row(
        modifier = modifier
            .widthIn(max = if (compact) 128.dp else 172.dp)
            .clip(CircleShape)
            .background(tintBg)
            .padding(
                horizontal = if (compact) 5.5.dp else 6.5.dp,
                vertical = if (compact) 1.5.dp else 2.dp
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(2.5.dp)
    ) {
        Icon(
            imageVector = Icons.AutoMirrored.Filled.CallSplit,
            contentDescription = null,
            tint = tintFg.copy(alpha = 0.85f),
            modifier = Modifier.size(if (compact) 9.5.dp else 10.5.dp)
        )
        Text(
            text = branchName,
            color = tintFg,
            fontSize = if (compact) 10.5.sp else 11.sp,
            fontWeight = FontWeight.Medium,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
    }
}

/**
 * Neutral gray capsule showing the Remote Control peer machine name (e.g. "Googlebook")
 * alongside the workspace folder name so cross-machine sessions are identifiable at a glance.
 */
@Composable
fun RemoteControlHostBadgePill(
    hostName: String,
    compact: Boolean = true,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val tintBg = colors.textPrimary.copy(alpha = if (colors.isDark) 0.11f else 0.065f)
    val tintFg = colors.textSecondary

    Row(
        modifier = modifier
            .widthIn(max = 116.dp)
            .clip(CircleShape)
            .background(tintBg)
            .padding(
                horizontal = if (compact) 6.dp else 6.5.dp,
                vertical = if (compact) 1.5.dp else 2.dp
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Icon(
            imageVector = Icons.Default.LaptopMac,
            contentDescription = null,
            tint = tintFg.copy(alpha = 0.85f),
            modifier = Modifier.size(if (compact) 9.5.dp else 10.5.dp)
        )
        Text(
            text = hostName,
            color = tintFg,
            fontSize = if (compact) 10.5.sp else 11.sp,
            lineHeight = 14.sp,
            style = TextStyle(platformStyle = PlatformTextStyle(includeFontPadding = false)),
            fontWeight = FontWeight.Medium,
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
    }
}
