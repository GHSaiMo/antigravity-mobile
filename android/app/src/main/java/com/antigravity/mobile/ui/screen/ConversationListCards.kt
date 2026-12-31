package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animate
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
import androidx.compose.ui.layout.Layout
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
import androidx.compose.ui.draw.drawWithCache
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

@Stable
internal class SwipedConversationCoordinator {
    var openConversationId by mutableStateOf<String?>(null)
        private set

    val hasOpenCard: Boolean
        get() = openConversationId != null

    fun setOpen(id: String) {
        if (openConversationId != id) {
            openConversationId = id
        }
    }

    fun closeIfMatching(id: String) {
        if (openConversationId == id) {
            openConversationId = null
        }
    }

    fun closeOtherThan(id: String) {
        if (openConversationId != null && openConversationId != id) {
            openConversationId = null
        }
    }

    fun closeAll() {
        if (openConversationId != null) {
            openConversationId = null
        }
    }
}

private class SwipeCardAnimHolder {
    var animJob: kotlinx.coroutines.Job? = null
    var activeTarget: Float? = null
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)

@Composable
internal fun BranchGroupDrawer(
    branches: List<ConversationItem>,
    isExpanded: Boolean,
    aggregateStatus: BranchAggregateStatus,
    hasDraftFor: (String) -> Boolean,
    lastReturnedConversationId: String? = null,
    selectedConversationId: String? = null,
    swipeCoordinator: SwipedConversationCoordinator,
    onSwipeOpenedHint: (() -> Unit)? = null,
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
            .drawWithCache {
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
                val borderStroke = Stroke(width = strokePx, cap = StrokeCap.Butt, join = StrokeJoin.Round)
                onDrawWithContent {
                    drawContent()
                    drawPath(
                        path = borderPath,
                        color = borderColor,
                        style = borderStroke
                    )
                }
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
                                .drawWithCache {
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
                                    val elbowStroke = Stroke(width = strokePx, cap = StrokeCap.Round, join = StrokeJoin.Round)
                                    val spineStart = androidx.compose.ui.geometry.Offset(spineX, -0.5f)
                                    val spineEnd = androidx.compose.ui.geometry.Offset(spineX, size.height + 0.5f)
                                    onDrawBehind {
                                        if (!isLast) {
                                            drawLine(
                                                color = connectorColor,
                                                start = spineStart,
                                                end = spineEnd,
                                                strokeWidth = strokePx,
                                                cap = StrokeCap.Butt
                                            )
                                        }
                                        drawPath(
                                            path = elbowPath,
                                            color = connectorColor,
                                            style = elbowStroke
                                        )
                                    }
                                }
                                .padding(start = 28.dp, end = 8.dp, bottom = bottomPad)
                        ) {
                            SwipeableConversationCard(
                                conversation = child,
                                hasDraft = childHasDraft,
                                isEmbeddedBranchChild = true,
                                isRecentlyReturned = (lastReturnedConversationId == child.id),
                                isSelectedInSplit = (selectedConversationId != null && selectedConversationId == child.id),
                                swipeCoordinator = swipeCoordinator,
                                onSwipeOpenedHint = onSwipeOpenedHint,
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
private fun BoxScope.SwipeCardBackgroundActions(
    offsetPxState: FloatState,
    canPin: Boolean,
    canArchive: Boolean,
    isPinned: Boolean,
    isArchived: Boolean,
    isEmbeddedBranchChild: Boolean,
    leadingWidthDp: Dp,
    trailingWidthDp: Dp,
    actionCircleSize: Dp,
    actionIconSize: Dp,
    onTriggerPin: () -> Unit,
    onTriggerArchive: () -> Unit,
    onTriggerDelete: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val showLeftAction by remember(canPin) {
        derivedStateOf { canPin && offsetPxState.floatValue > 0.5f }
    }
    val showRightActions by remember {
        derivedStateOf { offsetPxState.floatValue < -0.5f }
    }

    // Background Left: iOS-style circular orange pin button (isolated so toggling never recomposes foreground card)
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
                        .background(if (isPinned) colors.textMuted else colors.accentOrange)
                        .clickable(onClick = onTriggerPin),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.PushPin,
                        contentDescription = if (isPinned) "取消置顶".loc else "置顶".loc,
                        tint = Color.White,
                        modifier = Modifier.size(actionIconSize)
                    )
                }
            }
        }
    }

    // Background Right: archive + delete circular buttons (isolated so toggling never recomposes foreground card)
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
                            .background(if (isArchived) colors.accentIndigo else Color(0xFF64748B))
                            .clickable(onClick = onTriggerArchive),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = if (isArchived) Icons.Default.Unarchive else Icons.Default.Archive,
                            contentDescription = if (isArchived) "取消归档".loc else "归档".loc,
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
                        .clickable(onClick = onTriggerDelete),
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
}

@Composable
internal fun SwipeableConversationCard(
    conversation: ConversationItem,
    hasDraft: Boolean,
    isEmbeddedBranchChild: Boolean = false,
    isInWorkspaceFolder: Boolean = false,
    isRecentlyReturned: Boolean = false,
    isSelectedInSplit: Boolean = false,
    showConversationBranchBadge: Boolean = false,
    conversationSortOrder: String = PreferencesManager.SORT_ORDER_RECENT,
    swipeCoordinator: SwipedConversationCoordinator,
    onSwipeOpenedHint: (() -> Unit)? = null,
    onClick: () -> Unit,
    onWorkspaceTap: (() -> Unit)? = null,
    onWorkspaceIconBoundsChanged: ((Rect) -> Unit)? = null,
    onLongClick: () -> Unit,
    onDelete: () -> Unit,
    onPin: () -> Unit = {},
    onArchive: () -> Unit = {},
    modifier: Modifier = Modifier
) {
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
    val offsetPxState = remember { mutableFloatStateOf(0f) }
    val animHolder = remember { SwipeCardAnimHolder() }
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()
    val latestOnSwipeOpenedHint by rememberUpdatedState(onSwipeOpenedHint)

    fun animateOffsetTo(target: Float) {
        if (animHolder.activeTarget == target && animHolder.animJob?.isActive == true) {
            return
        }
        animHolder.animJob?.cancel()
        animHolder.activeTarget = target
        animHolder.animJob = coroutineScope.launch {
            try {
                animate(
                    initialValue = offsetPxState.floatValue,
                    targetValue = target,
                    animationSpec = spring(stiffness = Spring.StiffnessMediumLow)
                ) { value, _ ->
                    offsetPxState.floatValue = value
                }
            } finally {
                if (animHolder.activeTarget == target) {
                    animHolder.activeTarget = null
                }
            }
        }
    }

    LaunchedEffect(swipeCoordinator, conversation.id) {
        snapshotFlow { swipeCoordinator.openConversationId == conversation.id }
            .distinctUntilChanged()
            .collect { isOpen ->
                if (!isOpen && offsetPxState.floatValue != 0f) {
                    animateOffsetTo(0f)
                }
            }
    }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .clip(clipShape),
        contentAlignment = Alignment.Center
    ) {
        SwipeCardBackgroundActions(
            offsetPxState = offsetPxState,
            canPin = canPin,
            canArchive = canArchive,
            isPinned = conversation.isPinned,
            isArchived = conversation.isArchived,
            isEmbeddedBranchChild = isEmbeddedBranchChild,
            leadingWidthDp = leadingWidthDp,
            trailingWidthDp = trailingWidthDp,
            actionCircleSize = actionCircleSize,
            actionIconSize = actionIconSize,
            onTriggerPin = {
                haptic.medium()
                swipeCoordinator.closeIfMatching(conversation.id)
                animateOffsetTo(0f)
                onPin()
            },
            onTriggerArchive = {
                haptic.medium()
                swipeCoordinator.closeIfMatching(conversation.id)
                animateOffsetTo(0f)
                onArchive()
            },
            onTriggerDelete = {
                haptic.medium()
                swipeCoordinator.closeIfMatching(conversation.id)
                animateOffsetTo(0f)
                onDelete()
            }
        )

        // Foreground Card: pure GPU graphicsLayer translationX avoids per-frame Layout/Placement
        // and eliminates onGloballyPositioned SnapshotState writes during horizontal drag.
        val swipeIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
        val swipeDirSign = if (swipeIsRtl) -1f else 1f
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    translationX = offsetPxState.floatValue * swipeDirSign
                }
                .pointerInput(conversation.id, canPin, maxLeftRevealPx, maxRightRevealPx, swipeIsRtl) {
                    fun PointerInputChange.containerPosition(): Offset =
                        Offset(position.x + offsetPxState.floatValue * swipeDirSign, position.y)

                    val horizontalSlopPx = computeSwipeHorizontalSlopPx(viewConfiguration.touchSlop, density.density)
                    val verticalSlopPx = viewConfiguration.touchSlop

                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false)
                        val downPos = down.containerPosition()
                        val startOffsetPx = offsetPxState.floatValue
                        val (minOffsetPx, maxOffsetPx) = resolveConversationSwipeDragBounds(
                            startOffsetPx = startOffsetPx,
                            canPin = canPin,
                            maxLeftRevealPx = maxLeftRevealPx,
                            maxRightRevealPx = maxRightRevealPx
                        )
                        val velocityTracker = VelocityTracker()
                        velocityTracker.addPosition(down.uptimeMillis, downPos)

                        var locked = false
                        var lockOriginX = downPos.x
                        var initialClamped = startOffsetPx

                        while (true) {
                            val event = awaitPointerEvent(PointerEventPass.Main)
                            val change = event.changes.firstOrNull { it.id == down.id } ?: return@awaitEachGesture
                            if (!change.pressed || change.isConsumed) {
                                return@awaitEachGesture
                            }
                            val curPos = change.containerPosition()
                            velocityTracker.addPosition(change.uptimeMillis, curPos)
                            val totalDx = (curPos.x - downPos.x) * swipeDirSign
                            val totalDy = curPos.y - downPos.y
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
                                    val rawDx = curPos.x - downPos.x
                                    lockOriginX = downPos.x + sign(rawDx) * horizontalSlopPx
                                    initialClamped = (startOffsetPx + (curPos.x - lockOriginX) * swipeDirSign)
                                        .coerceIn(minOffsetPx, maxOffsetPx)
                                    change.consume()
                                    break
                                }
                                SwipeDirectionLock.YIELD_VERTICAL -> return@awaitEachGesture
                                SwipeDirectionLock.UNDECIDED -> Unit
                            }
                        }

                        if (!locked) return@awaitEachGesture

                        animHolder.animJob?.cancel()
                        animHolder.activeTarget = null
                        swipeCoordinator.closeOtherThan(conversation.id)
                        var latestTargetOffset = initialClamped
                        offsetPxState.floatValue = initialClamped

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
                                val curPos = change.containerPosition()
                                velocityTracker.addPosition(change.uptimeMillis, curPos)
                                val clamped = (startOffsetPx + (curPos.x - lockOriginX) * swipeDirSign)
                                    .coerceIn(minOffsetPx, maxOffsetPx)
                                latestTargetOffset = clamped
                                change.consume()
                                offsetPxState.floatValue = clamped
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
                            if (targetOffset != 0f) {
                                if (wasClosed) {
                                    haptic.light()
                                }
                                latestOnSwipeOpenedHint?.invoke()
                                swipeCoordinator.setOpen(conversation.id)
                            } else {
                                swipeCoordinator.closeIfMatching(conversation.id)
                            }
                            animateOffsetTo(targetOffset)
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
                    if (offsetPxState.floatValue != 0f) {
                        swipeCoordinator.closeIfMatching(conversation.id)
                        animateOffsetTo(0f)
                    } else {
                        onClick()
                    }
                },
                onWorkspaceTap = onWorkspaceTap?.let { tap ->
                    {
                        if (offsetPxState.floatValue != 0f) {
                            swipeCoordinator.closeIfMatching(conversation.id)
                            animateOffsetTo(0f)
                        } else {
                            tap()
                        }
                    }
                },
                onWorkspaceIconBoundsChanged = onWorkspaceIconBoundsChanged,
                onLongClick = {
                    if (offsetPxState.floatValue != 0f) {
                        swipeCoordinator.closeIfMatching(conversation.id)
                        animateOffsetTo(0f)
                    } else if (!conversation.isDraft) {
                        haptic.longPress()
                        onLongClick()
                    }
                }
            )
        }
    }
}

internal val ConversationCardCompactTextStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false)
)

internal fun recentlyReturnedCardSurface(base: Color, isDark: Boolean): Color =
    if (isDark) lerp(base, Color.White, 0.075f) else lerp(base, Color.Black, 0.075f)

internal fun recentlyReturnedCardBorder(isDark: Boolean): Color =
    if (isDark) Color.White.copy(alpha = 0.16f) else Color.Black.copy(alpha = 0.14f)

internal fun splitSelectedCardSurface(base: Color, accent: Color, isDark: Boolean): Color =
    lerp(base, accent, if (isDark) 0.18f else 0.10f)

internal fun splitSelectedCardBorder(accent: Color, isDark: Boolean): Color =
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
                    val hasPrimarySide = conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled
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
                    val hasPrimarySideStandalone = conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled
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
                    } else if (conversation.isPureChat) {
                        "独立对话".loc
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
                        conversation.normalizedRemoteControlHost?.let { host ->
                            RemoteControlHostBadgePill(hostName = host, compact = true)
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
                        conversation.normalizedRemoteControlHost?.let { host ->
                            RemoteControlHostBadgePill(hostName = host, compact = true)
                        }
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
                        ConversationCardLeadingMetaLayout {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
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
                                            val layoutW = layoutSize.coerceAtMost(constraints.maxWidth)
                                            layout(layoutW, layoutSize) {
                                                placeable.placeRelative(
                                                    x = (layoutW - placeable.width) / 2,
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
                                    text = if (conversation.isPureChat) "独立对话".loc else conversation.workspaceName,
                                    color = colors.textSecondary,
                                    fontSize = 12.sp,
                                    lineHeight = 17.sp,
                                    style = ConversationCardCompactTextStyle,
                                    fontFamily = if (conversation.isPureChat) FontFamily.Default else FontFamily.Monospace,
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
                            conversation.normalizedRemoteControlHost?.let { host ->
                                RemoteControlHostBadgePill(hostName = host, compact = true)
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
                    if (conversation.scheduledCount > 0 && conversation.scheduledErrorCount == 0) {
                        Text(
                            text = "定时 %d".loc(conversation.scheduledCount),
                            color = colors.accentIndigo,
                            fontSize = 10.5.sp,
                            lineHeight = 14.sp,
                            style = ConversationCardCompactTextStyle,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.11f))
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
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

            if (conversation.scheduledErrorCount > 0 && !conversation.scheduledErrorMessage.isNullOrBlank()) {
                val isFailedSchedule = conversation.scheduledErrorKind.equals("failed", ignoreCase = true)
                val schedAccent = if (isFailedSchedule) colors.accentRed else colors.accentOrange
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(schedAccent.copy(alpha = if (colors.isDark) 0.14f else 0.09f))
                        .padding(horizontal = 8.dp, vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Warning,
                        contentDescription = null,
                        tint = schedAccent,
                        modifier = Modifier.size(12.5.dp)
                    )
                    Text(
                        text = conversation.scheduledErrorMessage,
                        color = schedAccent,
                        fontSize = 11.5.sp,
                        lineHeight = 15.sp,
                        style = ConversationCardCompactTextStyle,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                }
            }
        }
    }
}

/**
 * Single-line leading metadata layout for conversation cards (`[workspace, optionalHostBadge, optionalBranch/PR]`).
 * Keeps full natural widths when everything fits, and under narrow tablet/foldable sidebars guarantees
 * a readable minimum width for the workspace folder + name so badges never collide with the folder icon.
 */
@Composable
private fun ConversationCardLeadingMetaLayout(
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit
) {
    Layout(
        content = content,
        modifier = modifier
    ) { measurables, constraints ->
        if (measurables.isEmpty()) {
            return@Layout layout(0, 0) {}
        }
        val gapPx = 5.dp.roundToPx()
        val minWorkspacePx = 56.dp.roundToPx()
        val minBadgePx = 38.dp.roundToPx()
        val maxW = constraints.maxWidth
        val childBaseConstraints = constraints.copy(minWidth = 0, minHeight = 0)

        if (!constraints.hasBoundedWidth || measurables.size == 1) {
            val placeables = measurables.map { it.measure(childBaseConstraints) }
            val totalW = placeables.sumOf { it.width } + gapPx * (placeables.size - 1).coerceAtLeast(0)
            val totalH = placeables.maxOfOrNull { it.height } ?: 0
            return@Layout layout(totalW.coerceAtMost(maxW), totalH) {
                var x = 0
                for (p in placeables) {
                    p.placeRelative(x, (totalH - p.height) / 2)
                    x += p.width + gapPx
                }
            }
        }

        val probeH = if (constraints.hasBoundedHeight) constraints.maxHeight else 48.dp.roundToPx()
        val naturalWidths = measurables.map { it.maxIntrinsicWidth(probeH).coerceAtLeast(0) }
        val totalNatural = naturalWidths.sum() + gapPx * (measurables.size - 1)

        val placed = ArrayList<androidx.compose.ui.layout.Placeable>(measurables.size)
        if (totalNatural <= maxW) {
            var remaining = maxW
            for ((idx, m) in measurables.withIndex()) {
                val cap = remaining.coerceAtLeast(0)
                val p = m.measure(childBaseConstraints.copy(maxWidth = cap))
                placed.add(p)
                remaining = (remaining - p.width - if (idx < measurables.lastIndex) gapPx else 0).coerceAtLeast(0)
            }
        } else {
            val wsFloor = minWorkspacePx.coerceAtMost(maxW)
            val wsTarget = maxOf(wsFloor, (maxW * 0.46f).toInt())
            val wsCap = naturalWidths[0].coerceAtMost(wsTarget).coerceAtMost(maxW)
            val wsPlaceable = measurables[0].measure(childBaseConstraints.copy(maxWidth = wsCap))
            placed.add(wsPlaceable)

            var remaining = (maxW - wsPlaceable.width).coerceAtLeast(0)
            val badgeCount = measurables.size - 1
            for (bIdx in 0 until badgeCount) {
                val m = measurables[bIdx + 1]
                val avail = remaining - gapPx
                if (avail < minBadgePx) break
                val hasMoreBadges = bIdx < badgeCount - 1
                val cap = if (hasMoreBadges && avail >= minBadgePx * 2 + gapPx) {
                    naturalWidths[bIdx + 1].coerceAtMost(((avail - gapPx) * 0.52f).toInt().coerceAtLeast(minBadgePx))
                } else {
                    avail
                }.coerceAtMost(avail)
                val p = m.measure(childBaseConstraints.copy(maxWidth = cap))
                if (p.width > 0) {
                    placed.add(p)
                    remaining = (remaining - gapPx - p.width).coerceAtLeast(0)
                }
            }
        }

        val totalW = (placed.sumOf { it.width } + gapPx * (placed.size - 1).coerceAtLeast(0)).coerceAtMost(maxW)
        val totalH = placed.maxOfOrNull { it.height } ?: 0
        layout(totalW, totalH) {
            var x = 0
            for (p in placed) {
                p.placeRelative(x, (totalH - p.height) / 2)
                x += p.width + gapPx
            }
        }
    }
}

