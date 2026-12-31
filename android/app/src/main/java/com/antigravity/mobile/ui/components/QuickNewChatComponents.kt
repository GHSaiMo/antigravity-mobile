package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Forum
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.floor
import kotlin.math.roundToInt

sealed class QuickNewChatPickerAction {
    data class Project(val project: ProjectItem) : QuickNewChatPickerAction()
    data object PureChat : QuickNewChatPickerAction()
    data object OpenAllPicker : QuickNewChatPickerAction()
}

data class QuickNewChatPickerOption(
    val id: String,
    val title: String,
    val subtitle: String? = null,
    val icon: ImageVector,
    val accentColor: Color,
    val isDefault: Boolean = false,
    val isGroupStart: Boolean = false,
    val action: QuickNewChatPickerAction
)

@Stable
class QuickNewChatSlidePickerState {
    var isPresented by mutableStateOf(false)
        private set
    var isInteractiveTapMode by mutableStateOf(false)
        private set
    var options by mutableStateOf<List<QuickNewChatPickerOption>>(emptyList())
        private set
    var hoveredIndex by mutableStateOf<Int?>(null)
        private set
    var hasEnteredMenu by mutableStateOf(false)
        private set
    var anchorRectInRoot by mutableStateOf(Rect.Zero)
    var containerRectInRoot by mutableStateOf(Rect.Zero)

    internal val rowHeightDp = 40f
    internal val rowSpacingDp = 3f
    internal val cardPaddingDp = 6f
    internal val gapDp = 10f
    internal val horizontalMarginDp = 14f

    fun open(items: List<QuickNewChatPickerOption>) {
        if (items.isEmpty()) return
        options = items
        hoveredIndex = null
        hasEnteredMenu = false
        isInteractiveTapMode = false
        isPresented = true
    }

    fun dismiss() {
        isPresented = false
        isInteractiveTapMode = false
        hoveredIndex = null
        hasEnteredMenu = false
    }

    internal fun computeCardRectInRoot(density: Density): Rect {
        val count = options.size.coerceAtLeast(1)
        val rowHeightPx = with(density) { rowHeightDp.dp.toPx() }
        val rowSpacingPx = with(density) { rowSpacingDp.dp.toPx() }
        val padPx = with(density) { cardPaddingDp.dp.toPx() }
        val gapPx = with(density) { gapDp.dp.toPx() }
        val marginPx = with(density) { horizontalMarginDp.dp.toPx() }

        val cardHeightPx = count * rowHeightPx + (count - 1).coerceAtLeast(0) * rowSpacingPx + padPx * 2f
        val colRect = if (containerRectInRoot.width > 120f) containerRectInRoot else Rect(0f, 0f, with(density) { 390.dp.toPx() }, with(density) { 800.dp.toPx() })
        val minW = with(density) { 228.dp.toPx() }
        val maxW = with(density) { 296.dp.toPx() }
        val maxRoom = (colRect.width - marginPx * 2f).coerceAtLeast(with(density) { 190.dp.toPx() })
        val upperW = minOf(maxW, maxRoom)
        val preferredW = colRect.width * 0.68f
        val cardWidthPx = preferredW.coerceIn(minOf(minW, upperW), upperW)

        val anchor = anchorRectInRoot
        val onLeft = colRect.width > 0f && anchor.center.x < (colRect.left + colRect.width / 2f)
        val minAllowedX = colRect.left + marginPx
        val maxLeftX = (colRect.right - cardWidthPx - marginPx).coerceAtLeast(minAllowedX)
        val alignedX = if (onLeft) anchor.left else (anchor.right - cardWidthPx)
        val clampedX = alignedX.coerceIn(minAllowedX, maxLeftX)

        val topLimit = colRect.top + with(density) { 56.dp.toPx() }
        val bottomLimit = (colRect.bottom - with(density) { 24.dp.toPx() }).coerceAtLeast(topLimit + 120f)

        // Prefer opening directly above the floating button (natural thumb-up motion)
        val aboveTop = anchor.top - gapPx - cardHeightPx
        if (aboveTop >= topLimit) {
            return Rect(clampedX, aboveTop, clampedX + cardWidthPx, aboveTop + cardHeightPx)
        }

        // Next prefer beside the button toward center
        val sideX = if (onLeft) anchor.right + gapPx else anchor.left - gapPx - cardWidthPx
        val canPlaceBeside = if (onLeft) {
            sideX + cardWidthPx <= colRect.right - marginPx
        } else {
            sideX >= minAllowedX
        }
        if (canPlaceBeside) {
            val rawTop = anchor.center.y - cardHeightPx / 2f
            val maxTop = (bottomLimit - cardHeightPx).coerceAtLeast(topLimit)
            val clampedTop = rawTop.coerceIn(topLimit, maxTop)
            return Rect(sideX, clampedTop, sideX + cardWidthPx, clampedTop + cardHeightPx)
        }

        // Fallback below button or clamped to top limit
        val belowTop = anchor.bottom + gapPx
        if (belowTop + cardHeightPx <= bottomLimit) {
            return Rect(clampedX, belowTop, clampedX + cardWidthPx, belowTop + cardHeightPx)
        }
        val clampedTop = aboveTop.coerceAtLeast(topLimit)
        return Rect(clampedX, clampedTop, clampedX + cardWidthPx, clampedTop + cardHeightPx)
    }

    fun updateDrag(rootPoint: Offset, density: Density, haptic: HapticFeedback) {
        if (!isPresented || options.isEmpty()) return
        val rect = computeCardRectInRoot(density)
        val slopX = with(density) { 28.dp.toPx() }
        val slopTop = with(density) { 24.dp.toPx() }
        val slopBottom = with(density) { 10.dp.toPx() }
        val hitRect = Rect(
            left = rect.left - slopX,
            top = rect.top - slopTop,
            right = rect.right + slopX,
            bottom = rect.bottom + slopBottom
        )
        if (hitRect.contains(rootPoint)) {
            hasEnteredMenu = true
            val padPx = with(density) { cardPaddingDp.dp.toPx() }
            val stepPx = with(density) { (rowHeightDp + rowSpacingDp).dp.toPx() }
            val localY = rootPoint.y - (rect.top + padPx)
            val idx = floor(localY / stepPx).toInt().coerceIn(0, options.lastIndex)
            if (hoveredIndex != idx) {
                hoveredIndex = idx
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            }
        } else if (hoveredIndex != null) {
            hoveredIndex = null
        }
    }

    fun endDrag(onSelect: (QuickNewChatPickerOption) -> Unit) {
        if (!isPresented) return
        val idx = hoveredIndex
        if (idx != null && idx in options.indices) {
            val chosen = options[idx]
            dismiss()
            onSelect(chosen)
            return
        }
        if (!hasEnteredMenu) {
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }
}

@Composable
fun FloatingQuickNewChatButton(
    pickerState: QuickNewChatSlidePickerState,
    verticalRatio: Float,
    onLeadingEdge: Boolean,
    accessibilityTargetName: String,
    bottomAvoidanceDp: Float = 86f,
    topAvoidanceDp: Float = 72f,
    onPositionCommitted: (newRatio: Float, snapLeading: Boolean) -> Unit,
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

    val latestBuildOptions by rememberUpdatedState(buildOptions)
    val latestOnTap by rememberUpdatedState(onTap)
    val latestOnSelectOption by rememberUpdatedState(onSelectOption)
    val latestOnPositionCommitted by rememberUpdatedState(onPositionCommitted)
    val latestVerticalRatio by rememberUpdatedState(verticalRatio)
    val latestOnLeadingEdge by rememberUpdatedState(onLeadingEdge)

    var isPressing by remember { mutableStateOf(false) }
    var isDragging by remember { mutableStateOf(false) }
    var dragDeltaX by remember { mutableFloatStateOf(0f) }
    var dragDeltaY by remember { mutableFloatStateOf(0f) }

    val scale by animateFloatAsState(
        targetValue = when {
            isDragging -> 1.07f
            isPressing -> 0.92f
            else -> 1f
        },
        animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium),
        label = "quick_new_chat_fab_scale"
    )

    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
        BoxWithConstraints(
            modifier = modifier
                .fillMaxSize()
                .onGloballyPositioned { coords ->
                    pickerState.containerRectInRoot = coords.boundsInRoot()
                }
        ) {
            val containerWidthPx = with(density) { maxWidth.toPx() }
            val containerHeightPx = with(density) { maxHeight.toPx() }
            val buttonSizeDp = 50.dp
            val buttonSizePx = with(density) { buttonSizeDp.toPx() }
            val halfPx = buttonSizePx / 2f
            val edgeMarginPx = with(density) { 14.dp.toPx() }
            val minCenterX = edgeMarginPx + halfPx
            val maxCenterX = (containerWidthPx - edgeMarginPx - halfPx).coerceAtLeast(minCenterX)
            val minCenterY = with(density) { topAvoidanceDp.dp.toPx() }.coerceAtLeast(halfPx + edgeMarginPx)
            val maxCenterY = (containerHeightPx - with(density) { bottomAvoidanceDp.dp.toPx() } - halfPx).coerceAtLeast(minCenterY)

            val restCenterX = if (onLeadingEdge) minCenterX else maxCenterX
            val restCenterY = (containerHeightPx * verticalRatio).coerceIn(minCenterY, maxCenterY)
            val liveCenterX = (restCenterX + dragDeltaX).coerceIn(minCenterX, maxCenterX)
            val liveCenterY = (restCenterY + dragDeltaY).coerceIn(minCenterY, maxCenterY)

            val latestRestCenterX by rememberUpdatedState(restCenterX)
            val latestRestCenterY by rememberUpdatedState(restCenterY)
            val latestContainerW by rememberUpdatedState(containerWidthPx)
            val latestContainerH by rememberUpdatedState(containerHeightPx)
            val latestMinX by rememberUpdatedState(minCenterX)
            val latestMaxX by rememberUpdatedState(maxCenterX)
            val latestMinY by rememberUpdatedState(minCenterY)
            val latestMaxY by rememberUpdatedState(maxCenterY)

            Box(
                modifier = Modifier
                    .offset {
                        IntOffset(
                            x = (liveCenterX - halfPx).roundToInt(),
                            y = (liveCenterY - halfPx).roundToInt()
                        )
                    }
                    .size(buttonSizeDp)
                    .graphicsLayer {
                        scaleX = scale
                        scaleY = scale
                    }
                    .onGloballyPositioned { coords ->
                        pickerState.anchorRectInRoot = coords.boundsInRoot()
                    }
                    .shadow(
                        elevation = if (isDragging) 12.dp else 7.dp,
                        shape = CircleShape,
                        ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.36f else 0.16f),
                        spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.36f else 0.16f)
                    )
                    .clip(CircleShape)
                    .background(
                        if (colors.isDark) {
                            colors.surfaceVariant
                        } else {
                            colors.surface
                        }
                    )
                    .border(
                        width = 1.dp,
                        color = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.42f else 0.28f),
                        shape = CircleShape
                    )
                    .semantics {
                        role = Role.Button
                        contentDescription = "快捷新建会话（默认：%s）".loc(accessibilityTargetName)
                    }
                    .pointerInput(pickerState) {
                        val touchSlop = viewConfiguration.touchSlop
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false)
                            val downLocal = down.position
                            var mode = 0 // 0=pending, 1=reposition_drag, 2=slide_picker
                            var totalDx = 0f
                            var totalDy = 0f
                            isPressing = true

                            val holdJob = scope.launch {
                                delay(260L)
                                if (mode == 0) {
                                    mode = 2
                                    isPressing = false
                                    haptic.medium()
                                    val opts = latestBuildOptions()
                                    if (opts.isNotEmpty()) {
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
                                            if (dist > touchSlop) {
                                                holdJob.cancel()
                                                mode = 1
                                                isPressing = false
                                                isDragging = true
                                                if (pickerState.isPresented) pickerState.dismiss()
                                                dragDeltaX = totalDx
                                                dragDeltaY = totalDy
                                                change.consume()
                                            }
                                        }
                                        1 -> {
                                            dragDeltaX = totalDx
                                            dragDeltaY = totalDy
                                            change.consume()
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
                                1 -> {
                                    val finalX = (latestRestCenterX + dragDeltaX).coerceIn(latestMinX, latestMaxX)
                                    val finalY = (latestRestCenterY + dragDeltaY).coerceIn(latestMinY, latestMaxY)
                                    val snapLeading = if (latestContainerW > 0f) finalX < latestContainerW / 2f else latestOnLeadingEdge
                                    val nextRatio = if (latestContainerH > 0f) {
                                        (finalY / latestContainerH).coerceIn(0.12f, 0.88f)
                                    } else {
                                        latestVerticalRatio
                                    }
                                    dragDeltaX = 0f
                                    dragDeltaY = 0f
                                    isDragging = false
                                    haptic.light()
                                    latestOnPositionCommitted(nextRatio, snapLeading)
                                }
                                2 -> {
                                    pickerState.endDrag(onSelect = { chosen ->
                                        haptic.light()
                                        latestOnSelectOption(chosen)
                                    })
                                }
                            }
                        }
                    },
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(colors.accentIndigo.copy(alpha = if (colors.isDark) 0.16f else 0.08f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Add,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(22.dp)
                    )
                }
            }
        }
    }
}

@Composable
fun QuickNewChatSlidePickerOverlay(
    state: QuickNewChatSlidePickerState,
    onSelect: (QuickNewChatPickerOption) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val haptic = rememberHaptic()
    val originalDirection = LocalLayoutDirection.current

    AnimatedVisibility(
        visible = state.isPresented,
        enter = fadeIn() + scaleIn(
            initialScale = 0.94f,
            transformOrigin = TransformOrigin(0.5f, 1f)
        ),
        exit = fadeOut() + scaleOut(targetScale = 0.95f),
        modifier = modifier
            .fillMaxSize()
            .zIndex(540f)
    ) {
        val cardRectInRoot = state.computeCardRectInRoot(density)
        val originOffsetX = cardRectInRoot.left - state.containerRectInRoot.left
        val originOffsetY = cardRectInRoot.top - state.containerRectInRoot.top
        val cardWidthDp = with(density) { cardRectInRoot.width.toDp() }

        CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = if (state.isInteractiveTapMode) 0.14f else 0.05f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) {
                        state.dismiss()
                    }
            ) {
                Surface(
                    modifier = Modifier
                        .offset { IntOffset(originOffsetX.roundToInt(), originOffsetY.roundToInt()) }
                        .width(cardWidthDp)
                        .shadow(
                            elevation = 14.dp,
                            shape = RoundedCornerShape(14.dp),
                            ambientColor = Color.Black.copy(alpha = if (colors.isDark) 0.35f else 0.16f),
                            spotColor = Color.Black.copy(alpha = if (colors.isDark) 0.35f else 0.16f)
                        ),
                    shape = RoundedCornerShape(14.dp),
                    color = colors.surface.copy(alpha = if (colors.isDark) 0.96f else 0.99f),
                    border = androidx.compose.foundation.BorderStroke(
                        width = 1.dp,
                        color = colors.border.copy(alpha = if (colors.isDark) 0.85f else 0.65f)
                    )
                ) {
                    CompositionLocalProvider(LocalLayoutDirection provides originalDirection) {
                        Column(
                            modifier = Modifier.padding(state.cardPaddingDp.dp),
                            verticalArrangement = Arrangement.spacedBy(state.rowSpacingDp.dp)
                        ) {
                            state.options.forEachIndexed { index, option ->
                                if (option.isGroupStart && index > 0) {
                                    HorizontalDivider(
                                        thickness = 0.6.dp,
                                        color = colors.separator.copy(alpha = 0.45f),
                                        modifier = Modifier.padding(horizontal = 6.dp)
                                    )
                                }
                                val isHovered = state.hoveredIndex == index
                                val rowBg = when {
                                    isHovered -> option.accentColor.copy(alpha = if (colors.isDark) 0.24f else 0.16f)
                                    option.isDefault -> option.accentColor.copy(alpha = if (colors.isDark) 0.12f else 0.08f)
                                    else -> Color.Transparent
                                }
                                val rowBorder = when {
                                    isHovered -> option.accentColor.copy(alpha = 0.55f)
                                    option.isDefault -> option.accentColor.copy(alpha = 0.24f)
                                    else -> Color.Transparent
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(state.rowHeightDp.dp)
                                        .clip(RoundedCornerShape(9.dp))
                                        .background(rowBg)
                                        .border(
                                            width = if (isHovered) 1.2.dp else 0.8.dp,
                                            color = rowBorder,
                                            shape = RoundedCornerShape(9.dp)
                                        )
                                        .then(
                                            if (state.isInteractiveTapMode) {
                                                Modifier.clickable {
                                                    haptic.light()
                                                    state.dismiss()
                                                    onSelect(option)
                                                }
                                            } else {
                                                Modifier
                                            }
                                        )
                                        .padding(horizontal = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(9.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(24.dp)
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(option.accentColor.copy(alpha = if (colors.isDark) 0.22f else 0.14f)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = option.icon,
                                            contentDescription = null,
                                            tint = option.accentColor,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                                    Text(
                                        text = option.title,
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontWeight = if (isHovered || option.isDefault) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    val sub = option.subtitle?.takeIf { it.isNotBlank() }
                                    if (sub != null) {
                                        Box(
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(
                                                    if (option.isDefault) option.accentColor.copy(alpha = 0.14f)
                                                    else colors.surfaceVariant
                                                )
                                                .padding(horizontal = 6.dp, vertical = 2.dp)
                                        ) {
                                            Text(
                                                text = sub,
                                                color = if (option.isDefault) option.accentColor else colors.textSecondary,
                                                fontSize = 10.5.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1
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
    }
}

internal fun buildQuickNewChatPickerOptions(
    projects: List<ProjectItem>,
    sectionWorkspaceKeys: List<Triple<String?, String?, String>>,
    prefs: com.antigravity.mobile.data.service.PreferencesManager,
    colors: com.antigravity.mobile.ui.theme.AntigravityColors
): List<QuickNewChatPickerOption> {
    val workspaceOnly = projects.filter { !it.isPureChat && !it.isCloud && !it.archived }
    val resolvedDefault = prefs.resolveQuickNewChatProject(workspaceOnly)
    val defaultWsId = resolvedDefault?.takeIf { !it.isPureChat }?.id
    val mode = prefs.quickNewChatTargetMode

    val ordered = mutableListOf<ProjectItem>()
    val seenIds = mutableSetOf<String>()
    fun appendCandidate(p: ProjectItem) {
        if (p.isPureChat || p.isCloud || p.archived) return
        if (seenIds.add(p.id)) ordered.add(p)
    }

    if (resolvedDefault != null && !resolvedDefault.isPureChat) {
        appendCandidate(resolvedDefault)
    }
    for ((secPid, secUri, secName) in sectionWorkspaceKeys) {
        if (ordered.size >= 5) break
        val matched = workspaceOnly.firstOrNull { proj ->
            (!secPid.isNullOrBlank() && proj.rawId == secPid) ||
                (!secUri.isNullOrBlank() && proj.uri == secUri) ||
                proj.name == secName ||
                proj.displayName == secName
        }
        if (matched != null) appendCandidate(matched)
    }
    if (ordered.size < 5) {
        for (proj in workspaceOnly) {
            appendCandidate(proj)
            if (ordered.size >= 5) break
        }
    }

    val options = mutableListOf<QuickNewChatPickerOption>()
    ordered.forEachIndexed { idx, proj ->
        val isDef = (defaultWsId == proj.id) &&
            (mode == com.antigravity.mobile.data.service.QuickNewChatTargetMode.WORKSPACE ||
                mode == com.antigravity.mobile.data.service.QuickNewChatTargetMode.LAST_USED)
        options.add(
            QuickNewChatPickerOption(
                id = "ws:${proj.id}",
                title = proj.displayName,
                subtitle = if (isDef) "默认".loc else null,
                icon = Icons.Default.Folder,
                accentColor = when {
                    isDef -> colors.accentIndigo
                    idx == 0 -> colors.accentBlue
                    else -> Color(0xFF14B8A6)
                },
                isDefault = isDef,
                isGroupStart = false,
                action = QuickNewChatPickerAction.Project(proj)
            )
        )
    }
    val hasWs = options.isNotEmpty()
    val pureDefault = mode == com.antigravity.mobile.data.service.QuickNewChatTargetMode.PURE_CHAT
    options.add(
        QuickNewChatPickerOption(
            id = "action:pure-chat",
            title = "独立对话".loc,
            subtitle = if (pureDefault) "默认".loc else null,
            icon = Icons.Default.Forum,
            accentColor = colors.accentIndigo,
            isDefault = pureDefault,
            isGroupStart = hasWs,
            action = QuickNewChatPickerAction.PureChat
        )
    )
    options.add(
        QuickNewChatPickerOption(
            id = "action:all-workspaces",
            title = "全部工作区…".loc,
            subtitle = null,
            icon = Icons.Default.GridView,
            accentColor = colors.textSecondary,
            isDefault = false,
            isGroupStart = false,
            action = QuickNewChatPickerAction.OpenAllPicker
        )
    )
    return options
}
