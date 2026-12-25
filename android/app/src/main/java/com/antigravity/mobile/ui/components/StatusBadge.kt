package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import java.util.Locale

internal data class NeutralBadgeColors(
    val background: Color,
    val content: Color
)

/**
 * High-contrast neutral capsule/badge palette safe across all themes (including Default Light/Dark,
 * where [AppColors.border] is already translucent so `border.copy(alpha = 0.42f)` boosts opacity
 * into a mid-gray slab with near-zero contrast against [AppColors.textSecondary]).
 */
internal fun neutralBadgeColors(colors: AppColors): NeutralBadgeColors = NeutralBadgeColors(
    background = colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.07f),
    content = lerp(colors.textSecondary, colors.textPrimary, 0.45f)
)

internal enum class StatusBadgeKind {
    ACTION,
    ERROR,
    RUNNING_COMMAND,
    RUNNING,
    CANCELLED
}

internal data class StatusBadgeSpec(
    val kind: StatusBadgeKind,
    val label: String,
    val isTerminal: Boolean = false
)

private data class BadgeConfig(
    val bg: Color,
    val fg: Color,
    val label: String,
    val isTerminal: Boolean = false
)

internal fun runningCommandBadgeLabel(lang: L10n.AppLang = L10n.currentLang): String = when (lang) {
    L10n.AppLang.ZH -> "运行命令"
    L10n.AppLang.ZH_HANT -> "執行指令"
    L10n.AppLang.JA -> "コマンド実行中"
    L10n.AppLang.TR -> "Komut çalışıyor"
    L10n.AppLang.VI -> "Đang chạy lệnh"
    L10n.AppLang.KO -> "명령 실행 중"
    L10n.AppLang.PT_BR -> "Executando"
    L10n.AppLang.RU -> "Идёт команда"
    L10n.AppLang.ES -> "Ejecutando"
    L10n.AppLang.DE -> "Befehl läuft"
    L10n.AppLang.FR -> "Cmd en cours"
    L10n.AppLang.ID -> "Perintah aktif"
    L10n.AppLang.TH -> "กำลังรันคำสั่ง"
    L10n.AppLang.IT -> "Cmd attivo"
    L10n.AppLang.PL -> "Trwa polec."
    L10n.AppLang.AR -> "تنفيذ أمر"
    L10n.AppLang.UK -> "Вик. команди"
    L10n.AppLang.HE -> "מריץ פקודה"
    L10n.AppLang.MS -> "Menjalankan"
    L10n.AppLang.EN -> "Running cmd"
}

internal fun resolveStatusBadgeSpec(
    status: ConversationStatus,
    hasRunningTasks: Boolean = false,
    isWorking: Boolean = status.isRunning || hasRunningTasks,
    actionKind: String? = null
): StatusBadgeSpec? = when {
    status.needsAction -> StatusBadgeSpec(
        kind = StatusBadgeKind.ACTION,
        label = when (actionKind?.trim()?.lowercase(Locale.US)) {
            "approval" -> "待审批".loc
            "question" -> "待回答".loc
            "proceed" -> "待确认计划".loc
            else -> "待确认".loc
        }
    )
    status.isError -> StatusBadgeSpec(
        kind = StatusBadgeKind.ERROR,
        label = "异常".loc
    )
    hasRunningTasks -> StatusBadgeSpec(
        kind = StatusBadgeKind.RUNNING_COMMAND,
        label = runningCommandBadgeLabel(),
        isTerminal = true
    )
    status.isRunning || isWorking -> StatusBadgeSpec(
        kind = StatusBadgeKind.RUNNING,
        label = "运行中".loc
    )
    status.isCancelled -> StatusBadgeSpec(
        kind = StatusBadgeKind.CANCELLED,
        label = "已中止".loc
    )
    else -> null
}

/**
 * 原样复刻电脑端 (status-task-running) 终端执行指令动效图标
 * - 视口: 16x16
 * - 提示符: M3.7 5.2L6.7 8L3.7 10.8 (strokeWidth 1.4, round cap/join)
 * - 光标下划线: M8.3 10.8H12.3
 * - 动画: 1.05s 周期, 0~55% 完全显示, 56~100% 隐藏 (对齐桌面端 @keyframes agentStateCaret)
 */
@Composable
fun TerminalRunningIndicator(
    modifier: Modifier = Modifier,
    size: Dp = 12.dp,
    color: Color = AntigravityTheme.colors.accentGreen
) {
    val infiniteTransition = rememberInfiniteTransition(label = "TerminalCaretBlink")
    val caretAlphaState = infiniteTransition.animateFloat(
        initialValue = 1f,
        targetValue = 0f,
        animationSpec = infiniteRepeatable(
            animation = keyframes {
                durationMillis = 1050
                1f at 0
                1f at 577   // 55% 持续完全可见
                0f at 578   // 阶跃清脆跳动熄灭
                0f at 1050
            },
            repeatMode = RepeatMode.Restart
        ),
        label = "CaretAlpha"
    )
    val promptPath = androidx.compose.runtime.remember { Path() }

    Canvas(modifier = modifier.size(size)) {
        val scale = this.size.width / 16f
        val stroke = Stroke(
            width = 1.4f * scale,
            cap = StrokeCap.Round,
            join = StrokeJoin.Round
        )

        // 1. 终端提示符 >
        promptPath.reset()
        promptPath.moveTo(3.7f * scale, 5.2f * scale)
        promptPath.lineTo(6.7f * scale, 8.0f * scale)
        promptPath.lineTo(3.7f * scale, 10.8f * scale)
        drawPath(promptPath, color = color, style = stroke)

        // 2. 闪烁下划线光标 _
        val caretAlpha = caretAlphaState.value
        if (caretAlpha > 0.05f) {
            drawLine(
                color = color.copy(alpha = caretAlpha),
                start = Offset(8.3f * scale, 10.8f * scale),
                end = Offset(12.3f * scale, 10.8f * scale),
                strokeWidth = stroke.width,
                cap = StrokeCap.Round
            )
        }
    }
}

private val BadgeCompactTextStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false)
)

@Composable
fun StatusBadge(
    status: ConversationStatus,
    hasRunningTasks: Boolean = false,
    isWorking: Boolean = status.isRunning || hasRunningTasks,
    actionKind: String? = null,
    modifier: Modifier = Modifier
) {
    val spec = resolveStatusBadgeSpec(
        status = status,
        hasRunningTasks = hasRunningTasks,
        isWorking = isWorking,
        actionKind = actionKind
    ) ?: return

    val colors = AntigravityTheme.colors
    val config = when (spec.kind) {
        StatusBadgeKind.ACTION -> BadgeConfig(
            bg = colors.accentBlue.copy(alpha = 0.15f),
            fg = colors.accentBlue,
            label = spec.label
        )
        StatusBadgeKind.ERROR -> BadgeConfig(
            bg = colors.accentRed.copy(alpha = 0.15f),
            fg = colors.accentRed,
            label = spec.label
        )
        StatusBadgeKind.RUNNING_COMMAND -> BadgeConfig(
            bg = colors.accentGreen.copy(alpha = 0.15f),
            fg = colors.accentGreen,
            label = spec.label,
            isTerminal = true
        )
        StatusBadgeKind.RUNNING -> BadgeConfig(
            bg = colors.accentGreen.copy(alpha = 0.15f),
            fg = colors.accentGreen,
            label = spec.label
        )
        StatusBadgeKind.CANCELLED -> {
            val neutral = neutralBadgeColors(colors)
            BadgeConfig(
                bg = neutral.background,
                fg = neutral.content,
                label = spec.label
            )
        }
    }

    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.25f) {
        Box(
            modifier = modifier
                .clip(RoundedCornerShape(6.dp))
                .background(config.bg)
                .padding(horizontal = 7.dp, vertical = 2.5.dp),
            contentAlignment = Alignment.Center
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (config.isTerminal) {
                    TerminalRunningIndicator(
                        size = 11.5.dp,
                        color = config.fg
                    )
                }
                Text(
                    text = config.label,
                    color = config.fg,
                    fontSize = 11.sp,
                    lineHeight = 14.sp,
                    style = BadgeCompactTextStyle,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }
    }
}

@Composable
fun DraftBadge(modifier: Modifier = Modifier) {
    val colors = AntigravityTheme.colors
    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.25f) {
        Box(
            modifier = modifier
                .clip(RoundedCornerShape(6.dp))
                .background(colors.accentYellow.copy(alpha = 0.15f))
                .padding(horizontal = 7.dp, vertical = 2.5.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = "草稿".loc,
                color = colors.accentYellow,
                fontSize = 11.sp,
                lineHeight = 14.sp,
                style = BadgeCompactTextStyle,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                softWrap = false
            )
        }
    }
}

@Composable
fun UnreadDot(modifier: Modifier = Modifier) {
    val colors = AntigravityTheme.colors
    val accentBlue = colors.accentBlue
    val infiniteTransition = rememberInfiniteTransition(label = "UnreadPulseTransition")

    val pulseScaleState = infiniteTransition.animateFloat(
        initialValue = 1.0f,
        targetValue = 1.55f,
        animationSpec = infiniteRepeatable(
            animation = tween(1400, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "PulseScale"
    )

    val pulseAlphaState = infiniteTransition.animateFloat(
        initialValue = 0.35f,
        targetValue = 0.02f,
        animationSpec = infiniteRepeatable(
            animation = tween(1400, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "PulseAlpha"
    )

    Canvas(modifier = modifier.size(16.dp)) {
        // Pulsing breathing outer aura
        drawCircle(
            color = accentBlue.copy(alpha = pulseAlphaState.value),
            radius = 7.dp.toPx() * pulseScaleState.value
        )
        // Static soft base halo
        drawCircle(
            color = accentBlue.copy(alpha = 0.18f),
            radius = 6.dp.toPx()
        )
        // Core crisp dot
        drawCircle(
            color = accentBlue,
            radius = 3.dp.toPx()
        )
    }
}
