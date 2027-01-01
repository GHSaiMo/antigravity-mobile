package com.antigravity.mobile.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import java.util.Locale
import kotlin.math.roundToInt

internal fun localizedFontSizeSummary(scaleKey: String): String {
    val step = PreferencesManager.fontScaleStep(scaleKey)
    return when (step.key) {
        "compact" -> "紧凑 (90%)".loc
        "standard" -> "标准 (100%)".loc
        "comfortable" -> "舒适 (115%)".loc
        "large" -> "大号 (130%)".loc
        else -> "${step.percent}%"
    }
}

private fun formatRoundedTenthSp(value: Float): String {
    val rounded = (value * 10f).roundToInt() / 10f
    return String.format(Locale.US, "%.1f", rounded)
}

@Composable
internal fun FontSizeSubpageContent(
    prefs: PreferencesManager
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val isRtl = LocalLayoutDirection.current == LayoutDirection.Rtl
    val currentLang by L10n.currentLangFlow.collectAsState()
    val currentScaleKey by prefs.fontSizeScaleFlow.collectAsState()

    val steps = PreferencesManager.FONT_SIZE_SCALE_STEPS
    val baselineIndex = PreferencesManager.FONT_SIZE_BASELINE_INDEX
    val currentStep = PreferencesManager.fontScaleStep(currentScaleKey)
    val selectedIndex = PreferencesManager.fontScaleIndex(currentScaleKey)

    val bodySpLabel = formatRoundedTenthSp(15.0f * currentStep.bodyScale)
    val codeSpLabel = formatRoundedTenthSp(12.0f * currentStep.codeScale)

    val userText = remember(currentLang) {
        "拖滑块或点刻度，实时预览不同字号在气泡里的换行与阅读观感。".loc
    }
    val agentText = remember(currentLang) {
        buildString {
            append("当前字号兼顾单行字数与阅读呼吸感，正文与代码块按比例同步微调。".loc)
            append("\n\n")
            append("- **平滑过渡**：在 `100%` 与 `115%` 之间细腻调节，避免一步放大后换行过密。".loc)
            append("\n")
            append("- **代码联动**：等宽字号按比例缩放，查看日志与 Diff 时仍保持紧凑清晰。".loc)
            append("\n\n")
            append("```kotlin\n")
            append("val bodySize = 15.0 * bodyScale\n")
            append("val codeSize = 12.0 * codeScale\n")
            append("```")
        }
    }

    val userMsg = remember(userText) {
        GatewayMessageItem(
            id = "font-preview-user",
            type = "user",
            role = "user",
            text = userText,
            content = userText
        )
    }
    val agentMsg = remember(agentText) {
        GatewayMessageItem(
            id = "font-preview-agent",
            type = "agent",
            role = "assistant",
            text = agentText,
            content = agentText
        )
    }

    val selectStepIndex: (Int) -> Unit = { targetIdx ->
        val clamped = targetIdx.coerceIn(0, steps.lastIndex)
        val nextKey = PreferencesManager.fontScaleKeyForIndex(clamped)
        if (nextKey != currentStep.key) {
            prefs.fontSizeScale = nextKey
            haptic.light()
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        HorizontalDivider(
            color = colors.separator.copy(alpha = 0.45f),
            thickness = 0.5.dp
        )

        // Real chat bubble live preview canvas
        CompositionLocalProvider(
            LocalMarkdownBodyScale provides currentStep.bodyScale,
            LocalMarkdownCodeScale provides currentStep.codeScale
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Text(
                    text = "实时预览 · 当前设备气泡行宽".loc,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    modifier = Modifier.align(Alignment.CenterHorizontally)
                )
                MessageBubble(message = userMsg)
                MessageBubble(message = agentMsg)
            }
        }

        HorizontalDivider(
            color = colors.separator.copy(alpha = 0.55f),
            thickness = 0.5.dp
        )

        // Bottom 11-step discrete slider dock; consumes horizontal drags so SettingsSheet swipe-back cannot steal gestures
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(colors.surface)
                .pointerInput(Unit) {
                    detectHorizontalDragGestures { change, _ ->
                        change.consume()
                    }
                }
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        text = "${currentStep.percent}%",
                        color = colors.textPrimary,
                        fontSize = 22.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1
                    )
                    if (currentStep.key != "standard") {
                        Box(
                            modifier = Modifier
                                .padding(start = 8.dp)
                                .widthIn(max = 180.dp)
                                .clip(CircleShape)
                                .background(colors.accentIndigo.copy(alpha = 0.14f))
                                .clickable {
                                    prefs.fontSizeScale = "standard"
                                    haptic.light()
                                }
                                .padding(horizontal = 12.dp, vertical = 5.dp)
                        ) {
                            Text(
                                text = "恢复默认".loc,
                                color = colors.accentIndigo,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
                Text(
                    text = "${"正文".loc} ${bodySpLabel}sp · ${"代码".loc} ${codeSpLabel}sp",
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 28.dp, height = 34.dp)
                        .clip(CircleShape)
                        .clickable(enabled = selectedIndex > 0) {
                            selectStepIndex(selectedIndex - 1)
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "A",
                        color = if (selectedIndex > 0) colors.textSecondary else colors.textSecondary.copy(alpha = 0.35f),
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                }

                AndroidSteppedFontSizeSlider(
                    stepCount = steps.size,
                    selectedIndex = selectedIndex,
                    baselineIndex = baselineIndex,
                    isRtl = isRtl,
                    accentColor = colors.accentIndigo,
                    inactiveTrackColor = colors.separator.copy(alpha = if (colors.isDark) 0.55f else 0.7f),
                    inactiveTickColor = colors.textSecondary.copy(alpha = 0.45f),
                    contentDesc = "字号缩放".loc,
                    stateDesc = "${currentStep.percent}%",
                    onSelectIndex = selectStepIndex,
                    modifier = Modifier.weight(1f)
                )

                Box(
                    modifier = Modifier
                        .size(width = 28.dp, height = 34.dp)
                        .clip(CircleShape)
                        .clickable(enabled = selectedIndex < steps.lastIndex) {
                            selectStepIndex(selectedIndex + 1)
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "A",
                        color = if (selectedIndex < steps.lastIndex) colors.textPrimary else colors.textSecondary.copy(alpha = 0.35f),
                        fontSize = 21.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }

            // Key tick anchors aligned under tick indices 0 (90%), 2 (100% standard), 5 (115%), 8 (130%), 10 (175%)
            BoxWithConstraints(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 36.dp)
                    .height(20.dp)
            ) {
                val thumbInset = 13.dp
                val usable = (maxWidth - thumbInset * 2).coerceAtLeast(1.dp)
                val maxStep = (steps.size - 1).coerceAtLeast(1).toFloat()
                val anchors = listOf(
                    0 to "90%",
                    baselineIndex to "标准".loc,
                    5 to "115%",
                    8 to "130%",
                    steps.lastIndex to "175%"
                )
                anchors.forEach { (idx, label) ->
                    val rawFrac = idx / maxStep
                    // Modifier.offset(x) is already layout-direction-aware (moves start -> end),
                    // so use logical rawFrac directly to avoid double-mirroring in RTL.
                    val centerX = thumbInset + usable * rawFrac
                    val boxW = if (idx == baselineIndex) 68.dp else 38.dp
                    val targetX = (centerX - boxW / 2).coerceIn(0.dp, (maxWidth - boxW).coerceAtLeast(0.dp))
                    Box(
                        modifier = Modifier
                            .offset(x = targetX)
                            .width(boxW)
                            .clickable { selectStepIndex(idx) },
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = label,
                            color = if (idx == baselineIndex) colors.accentIndigo else colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = if (idx == baselineIndex) FontWeight.SemiBold else FontWeight.Normal,
                            maxLines = 1,
                            softWrap = false,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun AndroidSteppedFontSizeSlider(
    stepCount: Int,
    selectedIndex: Int,
    baselineIndex: Int,
    isRtl: Boolean,
    accentColor: Color,
    inactiveTrackColor: Color,
    inactiveTickColor: Color,
    contentDesc: String,
    stateDesc: String,
    onSelectIndex: (Int) -> Unit,
    modifier: Modifier = Modifier
) {
    val maxStep = (stepCount - 1).coerceAtLeast(1)
    BoxWithConstraints(
        modifier = modifier
            .height(36.dp)
            .semantics {
                contentDescription = contentDesc
                stateDescription = stateDesc
            },
        contentAlignment = Alignment.CenterStart
    ) {
        val thumbSize = 26.dp
        val inset = thumbSize / 2
        val usableWidth = (maxWidth - thumbSize).coerceAtLeast(1.dp)
        val fraction = selectedIndex.toFloat() / maxStep.toFloat()

        fun snapFromX(xPx: Float, totalWidthPx: Float, insetPx: Float): Int {
            val trackLen = (totalWidthPx - insetPx * 2f).coerceAtLeast(1f)
            val rawRatio = ((xPx - insetPx) / trackLen).coerceIn(0f, 1f)
            val logicalRatio = if (isRtl) (1f - rawRatio) else rawRatio
            return (logicalRatio * maxStep.toFloat()).roundToInt().coerceIn(0, maxStep)
        }

        val interactiveModifier = Modifier
            .fillMaxSize()
            .pointerInput(stepCount, isRtl) {
                detectTapGestures { offset ->
                    val insetPx = inset.toPx()
                    onSelectIndex(snapFromX(offset.x, size.width.toFloat(), insetPx))
                }
            }
            .pointerInput(stepCount, isRtl) {
                detectHorizontalDragGestures(
                    onDragStart = { offset ->
                        val insetPx = inset.toPx()
                        onSelectIndex(snapFromX(offset.x, size.width.toFloat(), insetPx))
                    },
                    onHorizontalDrag = { change, _ ->
                        change.consume()
                        val insetPx = inset.toPx()
                        onSelectIndex(snapFromX(change.position.x, size.width.toFloat(), insetPx))
                    }
                )
            }

        Box(modifier = interactiveModifier) {
            Canvas(modifier = Modifier.fillMaxSize()) {
                val insetPx = inset.toPx()
                val trackLen = (size.width - insetPx * 2f).coerceAtLeast(1f)
                val centerY = size.height / 2f
                val activeStartX = if (isRtl) size.width - insetPx else insetPx
                val activeEndX = if (isRtl) {
                    size.width - insetPx - trackLen * fraction
                } else {
                    insetPx + trackLen * fraction
                }

                drawLine(
                    color = inactiveTrackColor,
                    start = Offset(insetPx, centerY),
                    end = Offset(size.width - insetPx, centerY),
                    strokeWidth = 4.dp.toPx(),
                    cap = StrokeCap.Round
                )

                drawLine(
                    color = accentColor,
                    start = Offset(activeStartX, centerY),
                    end = Offset(activeEndX, centerY),
                    strokeWidth = 4.dp.toPx(),
                    cap = StrokeCap.Round
                )

                for (i in 0 until stepCount) {
                    val idxFrac = i.toFloat() / maxStep.toFloat()
                    val tickVisFrac = if (isRtl) (1f - idxFrac) else idxFrac
                    val x = insetPx + trackLen * tickVisFrac
                    val isBase = (i == baselineIndex)
                    val isPassed = (i <= selectedIndex)
                    val halfH = (if (isBase) 7.dp else 4.5.dp).toPx()
                    drawLine(
                        color = when {
                            isBase -> accentColor.copy(alpha = 0.9f)
                            isPassed -> accentColor.copy(alpha = 0.55f)
                            else -> inactiveTickColor
                        },
                        start = Offset(x, centerY - halfH),
                        end = Offset(x, centerY + halfH),
                        strokeWidth = (if (isBase) 2.5.dp else 1.5.dp).toPx(),
                        cap = StrokeCap.Round
                    )
                }
            }

            // Alignment.CenterStart + Modifier.offset(x) are already layout-direction-aware:
            // in RTL, CenterStart is the right edge and positive x shifts leftward, matching the Canvas ticks.
            Box(
                modifier = Modifier
                    .align(Alignment.CenterStart)
                    .offset(x = usableWidth * fraction)
                    .size(thumbSize)
                    .shadow(elevation = 4.dp, shape = CircleShape)
                    .clip(CircleShape)
                    .background(Color.White)
                    .border(0.5.dp, Color.Black.copy(alpha = 0.10f), CircleShape)
            )
        }
    }
}
