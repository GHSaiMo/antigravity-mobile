package com.antigravity.mobile.ui.components

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Alarm
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.filled.UnfoldLess
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.WorkspaceSection
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/**
 * G2: Left slide-out Workspace Quick Drawer.
 * Respects system bar insets cleanly with zero clipping outline/border stroke (matching iOS `4098b3ab`).
 */
@Composable
fun WorkspaceQuickDrawerOverlay(
    isOpen: Boolean,
    sections: List<WorkspaceSection>,
    totalVisibleCount: Int,
    isGroupedByWorkspace: Boolean,
    allCollapsed: Boolean,
    onClose: () -> Unit,
    onSelectAllWorkspaces: () -> Unit,
    onToggleAllCollapse: () -> Unit,
    onJumpToFolder: (WorkspaceSection) -> Unit,
    onStartNewConversation: (WorkspaceSection) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val scope = rememberCoroutineScope()
    val progress = remember { Animatable(0f) }
    var isMounted by remember { mutableStateOf(isOpen) }

    LaunchedEffect(isOpen) {
        if (isOpen) {
            isMounted = true
            progress.animateTo(
                targetValue = 1f,
                animationSpec = spring(
                    dampingRatio = 0.88f,
                    stiffness = Spring.StiffnessMediumLow
                )
            )
        } else if (isMounted) {
            progress.animateTo(
                targetValue = 0f,
                animationSpec = tween(durationMillis = 200, easing = FastOutSlowInEasing)
            )
            isMounted = false
        }
    }

    BackHandler(enabled = isOpen) {
        onClose()
    }

    if (!isMounted) return

    BoxWithConstraints(modifier = modifier.fillMaxSize()) {
        val density = LocalDensity.current
        val drawerWidthDp = (maxWidth * 0.78f).coerceIn(248.dp, 304.dp)
        val drawerWidthPx = with(density) { drawerWidthDp.toPx() }.coerceAtLeast(1f)
        val p = progress.value.coerceIn(0f, 1f)
        val slideOffsetPx = (-drawerWidthPx * (1f - p)).roundToInt()

        // Scrim
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = (if (colors.isDark) 0.50f else 0.30f) * p))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = onClose
                )
        )

        val drawerShape = RoundedCornerShape(
            topStart = 0.dp,
            bottomStart = 0.dp,
            topEnd = 24.dp,
            bottomEnd = 24.dp
        )
        val panelBg = if (colors.isDark) {
            Color(0xFF14161D)
        } else {
            colors.background
        }

        // Drawer panel — edge-to-edge vertically, clean surface without clipping border stroke
        val drawerIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
        Surface(
            modifier = Modifier
                .align(Alignment.CenterStart)
                .width(drawerWidthDp)
                .fillMaxHeight()
                .offset { IntOffset(slideOffsetPx, 0) }
                .draggable(
                    orientation = Orientation.Horizontal,
                    reverseDirection = drawerIsRtl,
                    state = rememberDraggableState { delta ->
                        scope.launch {
                            val next = (progress.value + delta / drawerWidthPx).coerceIn(0f, 1f)
                            progress.snapTo(next)
                        }
                    },
                    onDragStopped = { velocity ->
                        val shouldClose = progress.value < 0.78f || velocity < -600f
                        if (shouldClose) {
                            onClose()
                        } else {
                            scope.launch {
                                progress.animateTo(
                                    targetValue = 1f,
                                    animationSpec = spring(
                                        dampingRatio = 0.88f,
                                        stiffness = Spring.StiffnessMediumLow
                                    )
                                )
                            }
                        }
                    }
                ),
            shape = drawerShape,
            color = panelBg,
            shadowElevation = (16 * p).dp
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
            ) {
                val drawerIsProject = sections.firstOrNull()?.supportsProjectActions != false
                // Header
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 16.dp, end = 14.dp, top = 16.dp, bottom = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = if (drawerIsProject) "工作区".loc else "分组".loc,
                        color = colors.textPrimary,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1
                    )
                    val drawerCount = if (drawerIsProject) {
                        val projectsOnly = sections.count { !it.isPinnedSection }
                        if (projectsOnly > 0) projectsOnly else sections.size
                    } else {
                        sections.size
                    }
                    Text(
                        text = drawerCount.toString(),
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.textPrimary.copy(alpha = 0.08f))
                            .padding(horizontal = 7.dp, vertical = 2.dp)
                    )
                    Spacer(modifier = Modifier.weight(1f))
                    if (sections.size > 1 && isGroupedByWorkspace) {
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.textPrimary.copy(alpha = 0.07f))
                                .clickable(onClick = onToggleAllCollapse)
                                .padding(horizontal = 9.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = if (allCollapsed) Icons.Default.UnfoldMore else Icons.Default.UnfoldLess,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(12.dp)
                            )
                            Text(
                                text = if (allCollapsed) "展开".loc else "收起".loc,
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1
                            )
                        }
                    }
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(colors.textPrimary.copy(alpha = 0.08f))
                            .clickable(onClick = onClose),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "关闭工作区抽屉".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                }

                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(start = 12.dp, end = 12.dp, bottom = 18.dp),
                    verticalArrangement = Arrangement.spacedBy(7.dp)
                ) {
                    // Top "All Workspaces" row
                    item(key = "drawer_all_workspaces") {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
                                .clickable(onClick = onSelectAllWorkspaces)
                                .padding(horizontal = 10.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(30.dp)
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.22f else 0.15f)),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Inbox,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                            Text(
                                text = if (drawerIsProject) "全部工作区".loc else "全部分组".loc,
                                color = colors.textPrimary,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Text(
                                text = totalVisibleCount.toString(),
                                color = colors.accentIndigo,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(colors.accentIndigo.copy(alpha = 0.14f))
                                    .padding(horizontal = 7.dp, vertical = 2.dp)
                            )
                        }
                    }

                    items(sections, key = { "drawer_${it.folderId}" }) { section ->
                        val summary = remember(
                            section.needsActionCount,
                            section.errorCount,
                            section.runningCount,
                            section.draftCount,
                            section.unreadCount
                        ) {
                            summarizeWorkspaceSection(section)
                        }
                        val rowBg = if (section.isCollapsed) {
                            colors.textPrimary.copy(alpha = if (colors.isDark) 0.04f else 0.035f)
                        } else {
                            colors.surface
                        }

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(rowBg)
                                .padding(end = 9.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .clickable { onJumpToFolder(section) }
                                    .padding(start = 10.dp, top = 9.dp, bottom = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(30.dp)
                                        .clip(RoundedCornerShape(9.dp))
                                        .background(
                                            if (section.isPinned || section.isPinnedSection) {
                                                colors.accentOrange.copy(alpha = 0.16f)
                                            } else {
                                                colors.textPrimary.copy(alpha = if (colors.isDark) 0.08f else 0.06f)
                                            }
                                        ),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = sectionGroupIcon(section),
                                        contentDescription = null,
                                        tint = sectionGroupTint(section, colors),
                                        modifier = Modifier.size(15.dp)
                                    )
                                }

                                Column(
                                    modifier = Modifier.weight(1f),
                                    verticalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        if (section.isPinned && section.supportsProjectActions) {
                                            Icon(
                                                imageVector = Icons.Default.PushPin,
                                                contentDescription = null,
                                                tint = colors.accentOrange,
                                                modifier = Modifier.size(10.dp)
                                            )
                                        }
                                        val useDrawerMono = (section.groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT && !section.isPureChat && !section.isPinnedSection) ||
                                            (section.groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.REPO && section.folderId != "repo:none")
                                        Text(
                                            text = section.displayName,
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            fontFamily = if (useDrawerMono) FontFamily.Monospace else FontFamily.Default,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.weight(1f, fill = false)
                                        )
                                        if (section.isScheduledTask) {
                                            Icon(
                                                imageVector = Icons.Default.Alarm,
                                                contentDescription = null,
                                                tint = colors.textSecondary,
                                                modifier = Modifier.size(11.dp)
                                            )
                                        }
                                    }
                                    if (!section.subtitle.isNullOrBlank()) {
                                        Text(
                                            text = section.subtitle,
                                            color = colors.textSecondary,
                                            fontSize = 10.5.sp,
                                            fontFamily = FontFamily.Monospace,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }

                                if (summary.kind != FolderAggregateKind.NONE) {
                                    FolderAggregateStatusPill(
                                        summary = summary,
                                        compactDotForWorking = true
                                    )
                                }

                                Text(
                                    text = section.totalCount.toString(),
                                    color = colors.textSecondary,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(colors.textPrimary.copy(alpha = 0.07f))
                                        .padding(horizontal = 6.5.dp, vertical = 2.dp)
                                )
                            }

                            if (section.supportsProjectActions) {
                                Box(
                                    modifier = Modifier
                                        .size(27.dp)
                                        .clip(CircleShape)
                                        .background(colors.textPrimary.copy(alpha = 0.07f))
                                        .clickable { onStartNewConversation(section) },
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
                }
            }
        }
    }
}
