package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.KeyboardDoubleArrowDown
import androidx.compose.material.icons.filled.KeyboardDoubleArrowUp
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import com.antigravity.mobile.ui.theme.AntigravityTheme

/**
 * 垂直纵向快速定位导航条 (Prompt Jump Stepper)
 * - 浏览长会话时：提供「上一轮」「下一轮（非末轮时）」与独立「快速到底部」圆钮；
 * - 输入态且未在底部时：收拢为单枚轻量「快速到底部」圆钮，悬浮于输入框右上方。
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun PromptJumpStepper(
    currentTurn: Int,
    totalTurns: Int,
    isAtTop: Boolean,
    isAtLastTurn: Boolean,
    compactBottomOnly: Boolean = false,
    canJumpTop: Boolean = !isAtTop,
    onForceJumpTop: (() -> Unit)? = null,
    onJumpPrevious: () -> Unit,
    onJumpNextOrBottom: () -> Unit,
    onForceJumpBottom: () -> Unit,
    modifier: Modifier = Modifier
) {
    val haptic = LocalHapticFeedback.current
    val colors = AntigravityTheme.colors
    val buttonSize = if (compactBottomOnly) 38.dp else 40.dp

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(7.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        if (!compactBottomOnly && onForceJumpTop != null && canJumpTop) {
            Box(
                modifier = Modifier
                    .size(buttonSize)
                    .shadow(elevation = 4.dp, shape = CircleShape)
                    .clip(CircleShape)
                    .background(colors.surfaceVariant.copy(alpha = 0.88f))
                    .border(width = 0.5.dp, color = colors.border.copy(alpha = 0.18f), shape = CircleShape)
                    .combinedClickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        role = Role.Button,
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onForceJumpTop()
                        }
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.KeyboardDoubleArrowUp,
                    contentDescription = "回到顶部".loc,
                    modifier = Modifier.size(19.dp),
                    tint = colors.textPrimary
                )
            }
        }
        if (!compactBottomOnly && totalTurns >= 2) {
            // 上一轮提问
            Box(
                modifier = Modifier
                    .size(buttonSize)
                    .shadow(elevation = 4.dp, shape = CircleShape)
                    .clip(CircleShape)
                    .background(colors.surfaceVariant.copy(alpha = 0.88f))
                    .border(width = 0.5.dp, color = colors.border.copy(alpha = 0.18f), shape = CircleShape)
                    .combinedClickable(
                        enabled = !isAtTop,
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        role = Role.Button,
                        onClick = {
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onJumpPrevious()
                        }
                    ),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.KeyboardArrowUp,
                    contentDescription = "上一轮提问".loc,
                    modifier = Modifier
                        .size(19.dp)
                        .alpha(if (isAtTop) 0.25f else 1.0f),
                    tint = colors.textPrimary
                )
            }

            // 下一轮提问（非最后一轮时展示，避免与下方独立快速到底部重复）
            if (!isAtLastTurn) {
                Box(
                    modifier = Modifier
                        .size(buttonSize)
                        .shadow(elevation = 4.dp, shape = CircleShape)
                        .clip(CircleShape)
                        .background(colors.surfaceVariant.copy(alpha = 0.88f))
                        .border(width = 0.5.dp, color = colors.border.copy(alpha = 0.18f), shape = CircleShape)
                        .combinedClickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = Role.Button,
                            onClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                onJumpNextOrBottom()
                            }
                        ),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = "下一轮提问".loc,
                        modifier = Modifier.size(19.dp),
                        tint = colors.textPrimary
                    )
                }
            }
        }

        // 独立「快速到底部」圆钮：任意轮次与输入态均可一键直达底部
        Box(
            modifier = Modifier
                .size(buttonSize)
                .shadow(elevation = 4.dp, shape = CircleShape)
                .clip(CircleShape)
                .background(colors.surfaceVariant.copy(alpha = 0.90f))
                .border(width = 0.7.dp, color = colors.accentIndigo.copy(alpha = 0.28f), shape = CircleShape)
                .combinedClickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    role = Role.Button,
                    onClick = {
                        haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        onForceJumpBottom()
                    }
                ),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.KeyboardDoubleArrowDown,
                contentDescription = "直达最新消息".loc,
                modifier = Modifier.size(19.dp),
                tint = colors.accentIndigo
            )
        }
    }
}
