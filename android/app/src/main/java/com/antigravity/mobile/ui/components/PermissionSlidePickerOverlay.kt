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
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Public
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.antigravity.mobile.data.model.PermissionStateResponse
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.loc
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

data class PermissionSlidePickerOption(
    val id: String, // "inherit" | "strict" | "default" | "auto" | "turbo"
    val title: String,
    val icon: ImageVector,
    val isGroupStart: Boolean = false
)

@Stable
class PermissionSlidePickerState {
    var isPresented by mutableStateOf(false)
    var isInteractiveTapMode by mutableStateOf(false)
    var anchorRect by mutableStateOf(Rect.Zero)
    var containerSize by mutableStateOf(IntSize.Zero)
    var options by mutableStateOf<List<PermissionSlidePickerOption>>(emptyList())
    var activeMode by mutableStateOf("strict")
    var isOverridden by mutableStateOf(false)
    var hoveredIndex by mutableStateOf<Int?>(null)
    var hasEnteredMenu by mutableStateOf(false)

    companion object {
        val cycleOrder = listOf("strict", "auto", "turbo")

        fun nextMode(after: String, consolidated: Boolean = true): String {
            val order = if (consolidated) listOf("strict", "auto", "turbo") else listOf("strict", "default", "auto", "turbo")
            val canonical = PermissionStateResponse.canonicalMode(after)
            val normalized = if (consolidated && canonical == "default") "strict" else canonical
            val idx = order.indexOf(normalized)
            return if (idx >= 0) order[(idx + 1) % order.size] else order.first()
        }

        fun iconForMode(mode: String): ImageVector = when (mode.trim().lowercase()) {
            "turbo" -> Icons.Default.Bolt
            "auto" -> Icons.Default.AutoAwesome
            "default" -> Icons.Default.Shield
            "inherit" -> Icons.Default.Public
            else -> Icons.Default.Lock
        }

        fun tintColor(mode: String, colors: AppColors): Color = when (mode.trim().lowercase()) {
            "turbo" -> colors.accentOrange
            "auto" -> colors.accentIndigo
            "default" -> Color(0xFF14B8A6)
            "inherit" -> colors.accentBlue
            else -> Color(0xFF64748B)
        }
    }

    object Layout {
        val rowHeight = 34.dp
        val rowSpacing = 3.dp
        val cardPadding = 5.dp
        val cardMinWidth = 236.dp
        val cardMaxWidth = 312.dp
        val gapBetweenButtonAndMenu = 8.dp
        val horizontalMargin = 12.dp
        val topSafeMargin = 12.dp
    }

    fun open(
        effectiveMode: String,
        isOverridden: Boolean,
        globalMode: String,
        consolidated: Boolean = true,
        showSandbox: Boolean = true
    ) {
        val normGlobal = PermissionStateResponse.canonicalMode(globalMode)
        val globalCompact = PermissionStateResponse.compactLabel(normGlobal, consolidated)
        val list = mutableListOf(
            PermissionSlidePickerOption(
                id = "inherit",
                title = "跟随全局默认 (%s)".loc(globalCompact),
                icon = iconForMode("inherit"),
                isGroupStart = false
            ),
            PermissionSlidePickerOption(
                id = "strict",
                title = PermissionStateResponse.localizedLabel("strict", consolidated, showSandbox),
                icon = iconForMode("strict"),
                isGroupStart = true
            )
        )
        if (!consolidated) {
            list.add(
                PermissionSlidePickerOption(
                    id = "default",
                    title = "默认沙箱".loc,
                    icon = iconForMode("default"),
                    isGroupStart = false
                )
            )
        }
        list.add(
            PermissionSlidePickerOption(
                id = "auto",
                title = PermissionStateResponse.localizedLabel("auto", consolidated, showSandbox),
                icon = iconForMode("auto"),
                isGroupStart = false
            )
        )
        list.add(
            PermissionSlidePickerOption(
                id = "turbo",
                title = PermissionStateResponse.localizedLabel("turbo", consolidated, showSandbox),
                icon = iconForMode("turbo"),
                isGroupStart = false
            )
        )
        this.options = list
        val canonEff = PermissionStateResponse.canonicalMode(effectiveMode)
        this.activeMode = if (consolidated && canonEff == "default") "strict" else canonEff
        this.isOverridden = isOverridden
        this.hoveredIndex = null
        this.hasEnteredMenu = false
        this.isInteractiveTapMode = false
        this.isPresented = true
    }

    fun dismiss() {
        isPresented = false
        isInteractiveTapMode = false
        hoveredIndex = null
        hasEnteredMenu = false
    }

    fun isSelectedOption(optionId: String): Boolean =
        if (optionId == "inherit") !isOverridden else (isOverridden && activeMode == optionId)

    fun cardRectPx(density: Density): Rect = with(density) {
        val count = max(options.size, 1)
        val rowH = Layout.rowHeight.toPx()
        val rowS = Layout.rowSpacing.toPx()
        val pad = Layout.cardPadding.toPx()
        val height = count * rowH + max(0, count - 1) * rowS + pad * 2f

        val containerW = containerSize.width.toFloat()
        val hMargin = Layout.horizontalMargin.toPx()
        val minW = Layout.cardMinWidth.toPx()
        val maxW = Layout.cardMaxWidth.toPx()
        val maxRoom = if (containerW > 0f) containerW - hMargin * 2f else maxW
        val upperW = min(maxW, maxRoom)
        val lowerW = min(minW, upperW)
        val preferredW = if (containerW > 0f) containerW * 0.76f else lowerW
        val width = min(upperW, max(lowerW, preferredW))

        val maxLeftX = max(hMargin, containerW - width - hMargin)
        val minX = if (containerW > 0f) {
            min(max(hMargin, anchorRect.left), maxLeftX)
        } else {
            max(hMargin, anchorRect.left)
        }
        val topSafe = Layout.topSafeMargin.toPx()
        val btnGap = Layout.gapBetweenButtonAndMenu.toPx()
        val minY = max(topSafe, anchorRect.top - btnGap - height)
        Rect(minX, minY, minX + width, minY + height)
    }

    fun updateDrag(point: Offset, density: Density, haptic: HapticFeedback) {
        if (!isPresented || options.isEmpty()) return
        val rect = cardRectPx(density)
        with(density) {
            val pad = Layout.cardPadding.toPx()
            val step = Layout.rowHeight.toPx() + Layout.rowSpacing.toPx()
            val hitRect = Rect(
                left = rect.left - 28.dp.toPx(),
                top = rect.top - 24.dp.toPx(),
                right = rect.right + 28.dp.toPx(),
                bottom = rect.bottom + 6.dp.toPx()
            )
            if (hitRect.contains(point)) {
                hasEnteredMenu = true
                val localY = point.y - (rect.top + pad)
                val idx = floor(localY / step).toInt().coerceIn(0, options.lastIndex)
                if (hoveredIndex != idx) {
                    hoveredIndex = idx
                    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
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

    fun endDrag(onSelectMode: (String) -> Unit) {
        if (!isPresented) return
        val idx = hoveredIndex
        if (idx != null && idx in options.indices) {
            val chosen = options[idx]
            if (!isSelectedOption(chosen.id)) {
                onSelectMode(chosen.id)
            }
            dismiss()
            return
        }

        if (!hasEnteredMenu) {
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }

    private fun clearHover() {
        if (hoveredIndex != null) {
            hoveredIndex = null
        }
    }
}

@Composable
fun PermissionSlidePickerOverlay(
    state: PermissionSlidePickerState,
    isRunning: Boolean = false,
    onSelectMode: (String) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val haptic = LocalHapticFeedback.current

    AnimatedVisibility(
        visible = state.isPresented,
        enter = fadeIn(spring(stiffness = Spring.StiffnessMedium)),
        exit = fadeOut(spring(stiffness = Spring.StiffnessMedium)),
        modifier = modifier
            .fillMaxSize()
            .zIndex(500f)
    ) {
        val rect = state.cardRectPx(density)
        val shape = RoundedCornerShape(12.dp)

        Box(modifier = Modifier.fillMaxSize()) {
            com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.2f) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = if (state.isInteractiveTapMode) 0.08f else 0.03f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { state.dismiss() }
            )

            if (isRunning) {
                val hMarginPx = with(density) { PermissionSlidePickerState.Layout.horizontalMargin.roundToPx() }
                val containerW = state.containerSize.width
                val maxPillWidthDp = if (containerW > 0) {
                    with(density) { (containerW - hMarginPx * 2).coerceAtLeast(160).toDp() }
                } else {
                    280.dp
                }
                var measuredPillWidthPx by remember { mutableIntStateOf(0) }
                val pillTopPx = (rect.top - with(density) { 30.dp.toPx() })
                    .coerceAtLeast(with(density) { 12.dp.toPx() })
                val pillLeftPx = if (containerW > 0 && measuredPillWidthPx > 0) {
                    val maxLeft = (containerW - measuredPillWidthPx - hMarginPx).coerceAtLeast(hMarginPx)
                    rect.left.roundToInt().coerceIn(hMarginPx, maxLeft)
                } else {
                    rect.left.roundToInt().coerceAtLeast(hMarginPx)
                }
                Row(
                    modifier = Modifier
                        .offset { IntOffset(pillLeftPx, pillTopPx.roundToInt()) }
                        .widthIn(max = maxPillWidthDp)
                        .onSizeChanged { measuredPillWidthPx = it.width }
                        .clip(RoundedCornerShape(999.dp))
                        .background(colors.surface)
                        .border(0.8.dp, colors.accentOrange.copy(alpha = 0.35f), RoundedCornerShape(999.dp))
                        .padding(horizontal = 10.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = "运行中 · 切换下轮生效".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.accentOrange,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }

            Surface(
                modifier = Modifier
                    .offset { IntOffset(rect.left.roundToInt(), rect.top.roundToInt()) }
                    .animateEnterExit(
                        enter = scaleIn(
                            initialScale = 0.94f,
                            transformOrigin = TransformOrigin(0f, 1f)
                        )
                    )
                    .width(with(density) { rect.width.toDp() })
                    .heightIn(max = with(density) { rect.height.toDp() })
                    .border(1.dp, colors.border, shape),
                shape = shape,
                color = colors.surface.copy(alpha = 0.96f),
                shadowElevation = 10.dp,
                tonalElevation = 0.dp
            ) {
                Column(
                    modifier = Modifier.padding(PermissionSlidePickerState.Layout.cardPadding),
                    verticalArrangement = Arrangement.spacedBy(PermissionSlidePickerState.Layout.rowSpacing)
                ) {
                    state.options.forEachIndexed { index, option ->
                        val isHovered = state.hoveredIndex == index
                        val isSelected = state.isSelectedOption(option.id)
                        val rowColor = PermissionSlidePickerState.tintColor(option.id, colors)
                        val bgColor = when {
                            isHovered -> rowColor.copy(alpha = 0.18f)
                            isSelected -> rowColor.copy(alpha = 0.08f)
                            else -> Color.Transparent
                        }
                        val borderColor = when {
                            isHovered -> rowColor.copy(alpha = 0.55f)
                            isSelected -> rowColor.copy(alpha = 0.28f)
                            else -> Color.Transparent
                        }
                        val rowShape = RoundedCornerShape(8.dp)

                        Box(modifier = Modifier.fillMaxWidth()) {
                            if (option.isGroupStart) {
                                HorizontalDivider(
                                    modifier = Modifier
                                        .align(Alignment.TopCenter)
                                        .offset(y = -(PermissionSlidePickerState.Layout.rowSpacing / 2))
                                        .padding(horizontal = 6.dp),
                                    thickness = 0.75.dp,
                                    color = colors.textPrimary.copy(alpha = 0.09f)
                                )
                            }

                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(PermissionSlidePickerState.Layout.rowHeight)
                                    .clip(rowShape)
                                    .background(bgColor)
                                    .then(
                                        if (borderColor != Color.Transparent) {
                                            Modifier.border(if (isHovered) 1.25.dp else 1.dp, borderColor, rowShape)
                                        } else {
                                            Modifier
                                        }
                                    )
                                    .clickable {
                                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                        if (!isSelected) {
                                            onSelectMode(option.id)
                                        }
                                        state.dismiss()
                                    }
                                    .padding(horizontal = 10.dp),
                                contentAlignment = Alignment.CenterStart
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(22.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .background(rowColor.copy(alpha = 0.15f)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = option.icon,
                                            contentDescription = null,
                                            tint = rowColor,
                                            modifier = Modifier.size(13.dp)
                                        )
                                    }
                                    Text(
                                        text = option.title,
                                        fontSize = 13.5.sp,
                                        fontWeight = if (isHovered || isSelected) FontWeight.SemiBold else FontWeight.Medium,
                                        color = if (option.id == "turbo" && (isHovered || isSelected)) colors.accentOrange else colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    if (isSelected) {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = rowColor,
                                            modifier = Modifier.size(13.dp)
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
