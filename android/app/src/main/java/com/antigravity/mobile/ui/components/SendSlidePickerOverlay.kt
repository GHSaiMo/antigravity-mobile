package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.loc
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * 统一发送键长按上滑菜单动作（自上而下固定排布：立即发送 → 队列发送 → 定时发送）。
 */
enum class SendSlideAction {
    IMMEDIATE,
    QUEUE,
    SCHEDULE;

    fun localizedTitle(): String = when (this) {
        IMMEDIATE -> "立即发送".loc
        QUEUE -> "队列发送".loc
        SCHEDULE -> "定时发送".loc
    }

    fun iconVector(): ImageVector = when (this) {
        IMMEDIATE -> Icons.Default.Bolt
        QUEUE -> Icons.AutoMirrored.Filled.List
        SCHEDULE -> Icons.Default.Schedule
    }

    fun accentColor(colors: AppColors): Color = when (this) {
        IMMEDIATE -> colors.accentOrange
        QUEUE -> colors.accentIndigo
        SCHEDULE -> if (colors.isDark) Color(0xFF1FC7B3) else Color(0xFF0D9488)
    }
}

data class SendSlidePickerOptions(
    val canQueue: Boolean,
    val canSchedule: Boolean,
    val isImmediateDeliveryStrategy: Boolean
) {
    val defaultAction: SendSlideAction
        get() = if (canQueue && !isImmediateDeliveryStrategy) SendSlideAction.QUEUE else SendSlideAction.IMMEDIATE

    fun isEnabled(action: SendSlideAction): Boolean = when (action) {
        SendSlideAction.IMMEDIATE -> true
        SendSlideAction.QUEUE -> canQueue
        SendSlideAction.SCHEDULE -> canSchedule
    }

    fun disabledHint(action: SendSlideAction): String? {
        if (isEnabled(action)) return null
        return when (action) {
            SendSlideAction.IMMEDIATE -> null
            SendSlideAction.QUEUE -> "运行中可用".loc
            SendSlideAction.SCHEDULE -> "暂不可用".loc
        }
    }

    companion object {
        val IdleDefault = SendSlidePickerOptions(
            canQueue = false,
            canSchedule = true,
            isImmediateDeliveryStrategy = false
        )
    }
}

@Stable
class SendSlidePickerState {
    var isPresented by mutableStateOf(false)
    var isInteractiveTapMode by mutableStateOf(false)
    var anchorRect by mutableStateOf(Rect.Zero)
    var containerSize by mutableStateOf(IntSize.Zero)
    var hoveredAction by mutableStateOf<SendSlideAction?>(null)
    var hasEnteredMenu by mutableStateOf(false)
    var options by mutableStateOf(SendSlidePickerOptions.IdleDefault)

    object Layout {
        val rowHeight = 42.dp
        val rowSpacing = 4.dp
        val cardPadding = 6.dp
        val cardWidth = 212.dp
        val gapBetweenButtonAndMenu = 10.dp
        val horizontalMargin = 12.dp
        val topSafeMargin = 12.dp
    }

    val actions: List<SendSlideAction> = SendSlideAction.entries

    fun open(options: SendSlidePickerOptions, anchorRect: Rect) {
        this.options = options
        this.anchorRect = anchorRect
        this.hoveredAction = null
        this.hasEnteredMenu = false
        this.isInteractiveTapMode = false
        this.isPresented = true
    }

    fun dismiss() {
        isPresented = false
        isInteractiveTapMode = false
        hoveredAction = null
        hasEnteredMenu = false
    }

    fun cardRectPx(density: Density, isRtl: Boolean): Rect = with(density) {
        val count = actions.size
        val rowH = Layout.rowHeight.toPx()
        val rowS = Layout.rowSpacing.toPx()
        val pad = Layout.cardPadding.toPx()
        val height = count * rowH + (count - 1) * rowS + pad * 2f

        val containerW = containerSize.width.toFloat()
        val hMargin = Layout.horizontalMargin.toPx()
        val width = Layout.cardWidth.toPx()

        val maxLeftX = if (containerW > 0f) max(hMargin, containerW - width - hMargin) else hMargin
        // 右下角发送键：LTR 右对齐发送键右缘，RTL 左对齐发送键左缘
        val rawMinX = if (isRtl) anchorRect.left else (anchorRect.right - width)
        val minX = if (containerW > 0f) {
            min(max(hMargin, rawMinX), maxLeftX)
        } else {
            max(hMargin, rawMinX)
        }
        val topSafe = Layout.topSafeMargin.toPx()
        val btnGap = Layout.gapBetweenButtonAndMenu.toPx()
        val minY = max(topSafe, anchorRect.top - btnGap - height)
        Rect(minX, minY, minX + width, minY + height)
    }

    fun updateDrag(point: Offset, density: Density, isRtl: Boolean, haptic: HapticFeedback) {
        if (!isPresented) return
        val rect = cardRectPx(density, isRtl)
        with(density) {
            val pad = Layout.cardPadding.toPx()
            val step = Layout.rowHeight.toPx() + Layout.rowSpacing.toPx()
            val hitRect = Rect(
                left = rect.left - 28.dp.toPx(),
                top = rect.top - 24.dp.toPx(),
                right = rect.right + 28.dp.toPx(),
                bottom = rect.bottom + 14.dp.toPx()
            )
            if (hitRect.contains(point)) {
                hasEnteredMenu = true
                val localY = point.y - (rect.top + pad)
                val idx = floor(localY / step).toInt().coerceIn(0, actions.lastIndex)
                val candidate = actions[idx]
                if (options.isEnabled(candidate)) {
                    if (hoveredAction != candidate) {
                        hoveredAction = candidate
                        haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    }
                } else {
                    clearHover()
                }
                return
            }

            val anchorExpanded = anchorRect.inflate(16.dp.toPx())
            if (anchorExpanded.contains(point)) {
                clearHover()
                return
            }

            clearHover()
        }
    }

    fun endDrag(onSelect: (SendSlideAction) -> Unit) {
        if (!isPresented) return
        val chosen = hoveredAction
        if (chosen != null && options.isEnabled(chosen)) {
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

    private fun clearHover() {
        if (hoveredAction != null) {
            hoveredAction = null
        }
    }
}

@Composable
fun SendSlidePickerOverlay(
    state: SendSlidePickerState,
    onSelect: (SendSlideAction) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val layoutDirection = LocalLayoutDirection.current
    val isRtl = layoutDirection == LayoutDirection.Rtl

    AnimatedVisibility(
        visible = state.isPresented,
        enter = fadeIn(spring(stiffness = Spring.StiffnessMedium)),
        exit = fadeOut(spring(stiffness = Spring.StiffnessMedium)),
        modifier = modifier
            .fillMaxSize()
            .zIndex(520f)
    ) {
        val rect = state.cardRectPx(density, isRtl)
        val shape = RoundedCornerShape(14.dp)

        Box(modifier = Modifier.fillMaxSize()) {
            com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.2f) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(Color.Black.copy(alpha = if (state.isInteractiveTapMode) 0.10f else 0.04f))
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null
                        ) { state.dismiss() }
                )

                Surface(
                    modifier = Modifier
                        .offset { IntOffset(rect.left.roundToInt(), rect.top.roundToInt()) }
                        .animateEnterExit(
                            enter = scaleIn(
                                initialScale = 0.92f,
                                transformOrigin = TransformOrigin(if (isRtl) 0f else 1f, 1f)
                            )
                        )
                        .width(with(density) { rect.width.toDp() })
                        .height(with(density) { rect.height.toDp() })
                        .border(1.dp, colors.border, shape),
                    shape = shape,
                    color = colors.surface.copy(alpha = 0.97f),
                    shadowElevation = 12.dp,
                    tonalElevation = 0.dp
                ) {
                    Column(
                        modifier = Modifier.padding(SendSlidePickerState.Layout.cardPadding),
                        verticalArrangement = Arrangement.spacedBy(SendSlidePickerState.Layout.rowSpacing)
                    ) {
                        state.actions.forEach { action ->
                            val enabled = state.options.isEnabled(action)
                            val isHovered = enabled && state.hoveredAction == action
                            val isDefault = enabled && state.options.defaultAction == action
                            val accent = action.accentColor(colors)
                            val disabledHint = state.options.disabledHint(action)
                            val rowShape = RoundedCornerShape(9.dp)

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(SendSlidePickerState.Layout.rowHeight)
                                    .clip(rowShape)
                                    .background(
                                        if (isHovered) {
                                            accent.copy(alpha = if (colors.isDark) 0.20f else 0.13f)
                                        } else {
                                            Color.Transparent
                                        }
                                    )
                                    .border(
                                        width = if (isHovered) 1.dp else 0.dp,
                                        color = if (isHovered) accent.copy(alpha = 0.45f) else Color.Transparent,
                                        shape = rowShape
                                    )
                                    .then(
                                        if (enabled) {
                                            Modifier.clickable {
                                                state.dismiss()
                                                onSelect(action)
                                            }
                                        } else {
                                            Modifier
                                        }
                                    )
                                    .alpha(if (enabled) 1f else 0.50f)
                                    .padding(horizontal = 9.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(26.dp)
                                        .clip(RoundedCornerShape(7.dp))
                                        .background(
                                            if (enabled) {
                                                accent.copy(alpha = if (isHovered) 0.22f else 0.14f)
                                            } else {
                                                colors.textSecondary.copy(alpha = 0.10f)
                                            }
                                        ),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = action.iconVector(),
                                        contentDescription = null,
                                        tint = if (enabled) accent else colors.textSecondary,
                                        modifier = Modifier.size(15.dp)
                                    )
                                }

                                Spacer(modifier = Modifier.width(9.dp))

                                Text(
                                    text = action.localizedTitle(),
                                    fontSize = 13.5.sp,
                                    fontWeight = if (isHovered) FontWeight.SemiBold else FontWeight.Medium,
                                    color = if (enabled) colors.textPrimary else colors.textSecondary,
                                    maxLines = 1,
                                    softWrap = false,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )

                                Spacer(modifier = Modifier.weight(1f))

                                if (disabledHint != null) {
                                    Spacer(modifier = Modifier.width(4.dp))
                                    Text(
                                        text = disabledHint,
                                        fontSize = 10.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textSecondary,
                                        maxLines = 1,
                                        softWrap = false,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                } else if (isDefault) {
                                    Spacer(modifier = Modifier.width(4.dp))
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(999.dp))
                                            .background(
                                                colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.06f)
                                            )
                                            .padding(horizontal = 6.dp, vertical = 2.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Text(
                                            text = "默认".loc,
                                            fontSize = 10.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.textSecondary,
                                            maxLines = 1,
                                            softWrap = false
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
