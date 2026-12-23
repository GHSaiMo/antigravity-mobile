package com.antigravity.mobile.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import kotlin.math.roundToInt

enum class TooltipArrowEdge {
    TOP,
    BOTTOM
}

private val TooltipSurfaceColor = Color(0xFF202227)

/**
 * 轻量一次性引导气泡（非模态，不拦截外部点击，风格与模型胶囊长按提示一致）。
 */
@Composable
fun DiscoveryTooltipBubble(
    anchorBoundsInRoot: Rect,
    icon: ImageVector,
    text: String,
    arrowEdge: TooltipArrowEdge,
    showTrailingChevron: Boolean = false,
    onDismiss: () -> Unit
) {
    if (anchorBoundsInRoot.width <= 0f || anchorBoundsInRoot.height <= 0f) return
    val density = LocalDensity.current
    val gapPx = with(density) { 6.dp.roundToPx() }
    val edgePaddingPx = with(density) { 12.dp.roundToPx() }
    val arrowWidthPx = with(density) { 10.dp.roundToPx() }
    val minArrowInsetPx = with(density) { 12.dp.roundToPx() }
    var arrowCenterOffsetPx by remember { mutableIntStateOf(minArrowInsetPx) }

    val positionProvider = remember(anchorBoundsInRoot, arrowEdge, gapPx, edgePaddingPx) {
        object : PopupPositionProvider {
            override fun calculatePosition(
                anchorBounds: IntRect,
                windowSize: IntSize,
                layoutDirection: LayoutDirection,
                popupContentSize: IntSize
            ): IntOffset {
                val targetCenterX = anchorBoundsInRoot.center.x.roundToInt()
                val desiredX = targetCenterX - popupContentSize.width / 2
                val maxX = (windowSize.width - popupContentSize.width - edgePaddingPx)
                    .coerceAtLeast(edgePaddingPx)
                val x = desiredX.coerceIn(edgePaddingPx, maxX)
                val y = when (arrowEdge) {
                    TooltipArrowEdge.TOP -> (anchorBoundsInRoot.bottom.roundToInt() + gapPx)
                        .coerceAtMost((windowSize.height - popupContentSize.height - edgePaddingPx).coerceAtLeast(edgePaddingPx))
                    TooltipArrowEdge.BOTTOM -> (anchorBoundsInRoot.top.roundToInt() - popupContentSize.height - gapPx)
                        .coerceAtLeast(edgePaddingPx)
                }
                val physicalLeftOffset = targetCenterX - x
                val logicalStartOffset = if (layoutDirection == LayoutDirection.Rtl) {
                    popupContentSize.width - physicalLeftOffset
                } else {
                    physicalLeftOffset
                }
                val maxArrowCenter = (popupContentSize.width - minArrowInsetPx).coerceAtLeast(minArrowInsetPx)
                arrowCenterOffsetPx = logicalStartOffset.coerceIn(minArrowInsetPx, maxArrowCenter)
                return IntOffset(x, y)
            }
        }
    }

    Popup(
        popupPositionProvider = positionProvider,
        properties = PopupProperties(
            focusable = false,
            dismissOnBackPress = false,
            dismissOnClickOutside = false
        )
    ) {
        val arrowStartDp = with(density) { (arrowCenterOffsetPx - arrowWidthPx / 2).coerceAtLeast(8).toDp() }
        Column(
            modifier = Modifier.clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onDismiss
            )
        ) {
            if (arrowEdge == TooltipArrowEdge.TOP) {
                Canvas(
                    modifier = Modifier
                        .padding(start = arrowStartDp)
                        .size(width = 10.dp, height = 5.dp)
                ) {
                    val path = Path().apply {
                        moveTo(size.width / 2f, 0f)
                        lineTo(size.width, size.height)
                        lineTo(0f, size.height)
                        close()
                    }
                    drawPath(path = path, color = TooltipSurfaceColor)
                }
            }

            val maxBubbleWidth = (LocalConfiguration.current.screenWidthDp.dp - 24.dp).coerceAtLeast(180.dp)
            Box(
                modifier = Modifier
                    .widthIn(max = maxBubbleWidth)
                    .shadow(6.dp, RoundedCornerShape(8.dp))
                    .clip(RoundedCornerShape(8.dp))
                    .background(TooltipSurfaceColor)
                    .border(0.75.dp, Color.White.copy(alpha = 0.18f), RoundedCornerShape(8.dp))
                    .padding(horizontal = 10.dp, vertical = 6.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Icon(
                        imageVector = icon,
                        contentDescription = null,
                        tint = Color.White,
                        modifier = Modifier.size(12.5.dp)
                    )
                    Text(
                        text = text,
                        color = Color.White,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                    if (showTrailingChevron) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                            contentDescription = null,
                            tint = Color.White.copy(alpha = 0.72f),
                            modifier = Modifier.size(13.dp)
                        )
                    }
                }
            }

            if (arrowEdge == TooltipArrowEdge.BOTTOM) {
                Canvas(
                    modifier = Modifier
                        .padding(start = arrowStartDp)
                        .size(width = 10.dp, height = 5.dp)
                ) {
                    val path = Path().apply {
                        moveTo(0f, 0f)
                        lineTo(size.width, 0f)
                        lineTo(size.width / 2f, size.height)
                        close()
                    }
                    drawPath(path = path, color = TooltipSurfaceColor)
                }
            }
        }
    }
}
