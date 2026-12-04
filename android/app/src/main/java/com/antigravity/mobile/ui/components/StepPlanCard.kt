package com.antigravity.mobile.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.HelpOutline
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CheckCircleOutline
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.PauseCircleOutline
import androidx.compose.material.icons.filled.Psychology
import androidx.compose.material.icons.filled.RadioButtonUnchecked
import androidx.compose.material.icons.filled.Translate
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.AnsweredQuestionItem
import com.antigravity.mobile.data.model.StepPlanItem
import com.antigravity.mobile.data.model.StepPlanItemEntry
import com.antigravity.mobile.data.model.ThinkingBlockItem
import com.antigravity.mobile.data.model.ToolCallItem
import com.antigravity.mobile.data.model.ToolDetailItem
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.ToolLocalization
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import java.time.Instant
import java.time.OffsetDateTime
import kotlin.math.PI
import kotlin.math.cos

/**
 * 2×2 pulsing 4-dot grid spinner matching Antigravity desktop `$vc`.
 */
@Composable
fun StepPlanDotSpinner(
    color: Color,
    size: Dp = 15.dp,
    modifier: Modifier = Modifier
) {
    val infiniteTransition = rememberInfiniteTransition(label = "stepPlanDots")
    val phase by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1400, easing = LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "stepPlanDotPhase"
    )
    val dotSize = 3.5.dp
    val gap = 2.dp
    val offsets = remember { floatArrayOf(0f, 0.2f / 1.4f, 0.4f / 1.4f, 0.6f / 1.4f) }

    fun dotAlpha(idx: Int): Float {
        val shifted = ((phase - offsets[idx]) % 1f + 1f) % 1f
        val wave = (0.5 - 0.5 * cos(shifted * 2.0 * PI)).toFloat()
        return 0.26f + 0.62f * wave
    }

    Box(modifier = modifier.size(size), contentAlignment = Alignment.Center) {
        Column(verticalArrangement = Arrangement.spacedBy(gap)) {
            Row(horizontalArrangement = Arrangement.spacedBy(gap)) {
                Box(
                    modifier = Modifier
                        .size(dotSize)
                        .clip(CircleShape)
                        .background(color.copy(alpha = dotAlpha(0)))
                )
                Box(
                    modifier = Modifier
                        .size(dotSize)
                        .clip(CircleShape)
                        .background(color.copy(alpha = dotAlpha(1)))
                )
            }
            Row(horizontalArrangement = Arrangement.spacedBy(gap)) {
                Box(
                    modifier = Modifier
                        .size(dotSize)
                        .clip(CircleShape)
                        .background(color.copy(alpha = dotAlpha(2)))
                )
                Box(
                    modifier = Modifier
                        .size(dotSize)
                        .clip(CircleShape)
                        .background(color.copy(alpha = dotAlpha(3)))
                )
            }
        }
    }
}

/**
 * Circular progress ring matching Antigravity desktop `lSc`.
 */
@Composable
fun StepPlanProgressRing(
    done: Int,
    total: Int,
    color: Color,
    size: Dp = 13.dp,
    modifier: Modifier = Modifier
) {
    val ratio = if (total > 0) (done.toFloat() / total.toFloat()).coerceIn(0f, 1f) else 0f
    Canvas(modifier = modifier.size(size)) {
        val strokeWidth = 1.8.dp.toPx()
        drawCircle(
            color = color.copy(alpha = 0.25f),
            style = Stroke(width = strokeWidth)
        )
        if (ratio > 0f) {
            drawArc(
                color = color,
                startAngle = -90f,
                sweepAngle = 360f * ratio,
                useCenter = false,
                style = Stroke(width = strokeWidth, cap = StrokeCap.Round)
            )
        }
    }
}

/**
 * Answered ask_question summary card (Desktop Antigravity parity).
 */
@Composable
fun AnsweredQuestionCard(
    card: AnsweredQuestionItem,
    modifier: Modifier = Modifier
) {
    if (card.items.isEmpty()) return
    val colors = AntigravityTheme.colors
    val headerLabel = if (card.items.size == 1) {
        "1 个问题".loc
    } else {
        "%d 个问题".loc(card.items.size)
    }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface.copy(alpha = if (colors.isDark) 0.85f else 0.92f))
            .border(0.9.dp, colors.border, RoundedCornerShape(12.dp))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(
                imageVector = Icons.AutoMirrored.Filled.HelpOutline,
                contentDescription = null,
                tint = colors.textSecondary,
                modifier = Modifier.size(14.dp)
            )
            Text(
                text = headerLabel,
                color = colors.textSecondary,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium
            )
        }

        HorizontalDivider(thickness = 0.6.dp, color = colors.border.copy(alpha = 0.7f))

        SelectionContainer {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 11.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                card.items.forEachIndexed { idx, entry ->
                    if (idx > 0) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.5f))
                    }
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        if (entry.question.isNotBlank()) {
                            Text(
                                text = entry.question,
                                color = colors.textPrimary,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                lineHeight = 19.sp
                            )
                        }
                        entry.answers.forEach { ans ->
                            if (ans.isNotBlank()) {
                                Text(
                                    text = ans,
                                    color = colors.textSecondary,
                                    fontSize = 13.sp,
                                    lineHeight = 18.5.sp
                                )
                            }
                        }
                        if (entry.writeIn.isNotBlank()) {
                            Text(
                                text = entry.writeIn,
                                color = colors.textSecondary,
                                fontSize = 13.sp,
                                lineHeight = 18.5.sp
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * Scheme A native StepPlan card:
 * - While running (`isActivePlan == true`): shows the full rounded checklist card.
 * - Once completed (`isActivePlan == false`): auto-collapses into a compact progress chip
 *   (`4/4 步`) that expands smoothly on tap.
 */
@Composable
fun StepPlanCard(
    plan: StepPlanItem,
    isActivePlan: Boolean,
    modifier: Modifier = Modifier
) {
    if (plan.items.isEmpty()) return

    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var isManuallyExpanded by remember(plan.anchorStepIndex) { mutableStateOf(false) }
    var isManuallyCollapsedWhenActive by remember(plan.anchorStepIndex) { mutableStateOf(false) }
    val isCardExpanded = (isActivePlan && !isManuallyCollapsedWhenActive) || (!isActivePlan && isManuallyExpanded)

    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isAnyContentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedTitles by remember(plan.anchorStepIndex) { mutableStateOf<Map<String, String>>(emptyMap()) }
    val itemsSignature = remember(plan.items) { plan.items.joinToString("\u001F") { "${it.key}:${it.title}" } }

    LaunchedEffect(plan.anchorStepIndex, isActivePlan, isManuallyExpanded, isManuallyCollapsedWhenActive, itemsSignature, contentTranslateActive, currentCascadeId) {
        if (!isCardExpanded || !contentTranslateActive) return@LaunchedEffect
        val reqItems = plan.items.mapNotNull { item ->
            val raw = item.title.trim()
            if (raw.isEmpty() || !AIAssistCache.needsStepDetailTranslation(raw)) return@mapNotNull null
            AIAssistTranslateItem(id = item.key, kind = "step_plan", text = raw)
        }
        if (reqItems.isEmpty()) return@LaunchedEffect
        val map = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.step_plan",
            cascadeId = currentCascadeId,
            allowAnyContentGate = true
        )
        if (map.isNotEmpty()) {
            translatedTitles = translatedTitles + map
        }
    }

    val resolveTitle: (StepPlanItemEntry) -> String = { item ->
        if (!contentTranslateActive) {
            item.title
        } else {
            translatedTitles[item.key]
                ?: AIAssistCache.cachedStepDetailTranslation("step_plan", item.title)
                ?: item.title
        }
    }

    LaunchedEffect(isActivePlan) {
        if (!isActivePlan) {
            isManuallyExpanded = false
            isManuallyCollapsedWhenActive = false
        } else {
            isManuallyCollapsedWhenActive = false
        }
    }

    val done = plan.effectiveDoneCount
    val total = plan.effectiveTotalCount
    val failed = plan.effectiveFailedCount
    val skipped = plan.effectiveSkippedCount

    val currentLang = com.antigravity.mobile.ui.util.L10n.currentLang
    val chipLabel = remember(done, total, failed, skipped, currentLang) {
        buildList {
            if (total > 0) add("$done/$total 步".loc)
            if (failed > 0) add("$failed 失败".loc)
            if (skipped > 0) add("$skipped 跳过".loc)
        }.joinToString(" · ")
    }

    val chevronAngle by animateFloatAsState(
        targetValue = if (isManuallyExpanded) 90f else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "stepPlanChevron"
    )

    val stickyTracker = LocalChatStickyCollapseTracker.current
    val stickyKey = remember(plan.anchorStepIndex) { "step_plan_${plan.anchorStepIndex}" }
    val density = LocalDensity.current
    val stickyTitle = remember(plan.items, chipLabel, translatedTitles, contentTranslateActive) {
        val active = plan.items.firstOrNull { it.status == "in_progress" }
        val activeTitle = active?.let { resolveTitle(it) }?.takeIf { it.isNotBlank() }
        if (activeTitle != null) "$chipLabel · $activeTitle" else chipLabel
    }
    DisposableEffect(stickyTracker, stickyKey, isCardExpanded) {
        if (!isCardExpanded) stickyTracker?.remove(stickyKey)
        onDispose { stickyTracker?.remove(stickyKey) }
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .then(
                if (isCardExpanded && stickyTracker != null) {
                    Modifier.onGloballyPositioned { coords ->
                        val minY = coords.positionInWindow().y - stickyTracker.viewportTopY
                        val height = coords.size.height.toFloat()
                        stickyTracker.update(
                            id = stickyKey,
                            title = stickyTitle,
                            depth = 0,
                            minY = minY,
                            height = height,
                            densityPx = density.density,
                            onCollapse = {
                                if (isActivePlan) {
                                    isManuallyCollapsedWhenActive = true
                                } else {
                                    isManuallyExpanded = false
                                }
                            }
                        )
                    }
                } else Modifier
            ),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        if (isActivePlan && !isManuallyCollapsedWhenActive) {
            StepPlanChecklistBox(plan = plan, isRunning = true, resolveTitle = resolveTitle)
        } else {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(9.dp))
                    .background(colors.surfaceVariant)
                    .border(0.7.dp, colors.border, RoundedCornerShape(9.dp))
                    .clickable {
                        haptic.light()
                        if (isActivePlan) {
                            isManuallyCollapsedWhenActive = false
                        } else {
                            isManuallyExpanded = !isManuallyExpanded
                        }
                    }
                    .padding(horizontal = 10.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (isActivePlan) {
                    StepPlanDotSpinner(color = colors.textPrimary, size = 13.dp)
                } else {
                    StepPlanProgressRing(
                        done = done,
                        total = total,
                        color = colors.textSecondary
                    )
                }
                Text(
                    text = chipLabel,
                    color = if (isManuallyExpanded) colors.textPrimary else colors.textSecondary,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.Medium,
                    style = androidx.compose.ui.text.TextStyle(fontFeatureSettings = "tnum")
                )
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = if (isManuallyExpanded) "Collapse" else "Expand",
                    tint = colors.textSecondary.copy(alpha = 0.7f),
                    modifier = Modifier
                        .size(14.dp)
                        .rotate(chevronAngle)
                )
            }

            AnimatedVisibility(
                visible = isManuallyExpanded,
                enter = expandVertically(
                    animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeIn(),
                exit = shrinkVertically(
                    animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeOut()
            ) {
                StepPlanChecklistBox(plan = plan, isRunning = false, resolveTitle = resolveTitle)
            }
        }
    }
}

/**
 * Top-leading pinned active Step Plan floating overlay, opposite the top-trailing Overview Hub.
 * Coordinates mutual exclusion with other expanded overlays and collapses on outside tap.
 */
@Composable
fun PinnedStepPlanFloatingOverlay(
    plan: StepPlanItem,
    isRunning: Boolean,
    isExpanded: Boolean,
    onExpandedChange: (Boolean) -> Unit,
    isDimmedForOtherOverlay: Boolean = false,
    maxAvailableHeight: Dp = 460.dp,
    modifier: Modifier = Modifier
) {
    if (plan.items.isEmpty()) return

    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isAnyContentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedTitles by remember(plan.anchorStepIndex) { mutableStateOf<Map<String, String>>(emptyMap()) }
    val itemsSignature = remember(plan.items) { plan.items.joinToString("\u001F") { "${it.key}:${it.title}" } }

    LaunchedEffect(plan.anchorStepIndex, isExpanded, itemsSignature, contentTranslateActive, currentCascadeId) {
        if (!isExpanded || !contentTranslateActive) return@LaunchedEffect
        val reqItems = plan.items.mapNotNull { item ->
            val raw = item.title.trim()
            if (raw.isEmpty() || !AIAssistCache.needsStepDetailTranslation(raw)) return@mapNotNull null
            AIAssistTranslateItem(id = item.key, kind = "step_plan", text = raw)
        }
        if (reqItems.isEmpty()) return@LaunchedEffect
        val map = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.step_plan",
            cascadeId = currentCascadeId,
            allowAnyContentGate = true
        )
        if (map.isNotEmpty()) {
            translatedTitles = translatedTitles + map
        }
    }

    val resolveTitle: (StepPlanItemEntry) -> String = { item ->
        if (!contentTranslateActive) item.title
        else translatedTitles[item.key]
            ?: AIAssistCache.cachedStepDetailTranslation("step_plan", item.title)
            ?: item.title
    }

    val done = plan.effectiveDoneCount
    val total = plan.effectiveTotalCount
    val failed = plan.effectiveFailedCount
    val hasInProgress = remember(plan.items) { plan.items.any { it.status == "in_progress" } }
    val currentLang = com.antigravity.mobile.ui.util.L10n.currentLang
    val chipLabel = remember(done, total, failed, currentLang) {
        buildList {
            if (total > 0) add("$done/$total 步".loc)
            if (failed > 0) add("$failed 失败".loc)
        }.joinToString(" · ")
    }
    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) 180f else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "pinnedStepPlanChevron"
    )

    Box(
        modifier = if (isExpanded) modifier.fillMaxSize() else modifier,
        contentAlignment = Alignment.TopStart
    ) {
        if (isExpanded) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { onExpandedChange(false) }
            )
        }

        Column(
            modifier = Modifier
                .padding(top = 8.dp, start = 12.dp, end = 12.dp)
                .alpha(if (isDimmedForOtherOverlay && !isExpanded) 0.35f else 1f),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Row(
                modifier = Modifier
                    .shadow(elevation = 4.dp, shape = CircleShape)
                    .clip(CircleShape)
                    .background(colors.surface.copy(alpha = 0.94f))
                    .border(
                        width = 0.8.dp,
                        color = if (isExpanded) colors.accentIndigo.copy(alpha = 0.35f) else colors.border,
                        shape = CircleShape
                    )
                    .clickable(enabled = !(isDimmedForOtherOverlay && !isExpanded)) {
                        haptic.light()
                        onExpandedChange(!isExpanded)
                    }
                    .padding(horizontal = 11.dp, vertical = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (isRunning && hasInProgress) {
                    StepPlanDotSpinner(color = colors.textPrimary, size = 13.dp)
                } else {
                    StepPlanProgressRing(done = done, total = total, color = colors.textSecondary, size = 13.dp)
                }
                Text(
                    text = chipLabel,
                    color = colors.textPrimary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    style = androidx.compose.ui.text.TextStyle(fontFeatureSettings = "tnum")
                )
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = if (isExpanded) "收起".loc else "展开".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier
                        .size(14.dp)
                        .rotate(chevronAngle)
                )
            }

            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(animationSpec = spring(dampingRatio = 0.86f, stiffness = Spring.StiffnessMediumLow)) + fadeIn(),
                exit = shrinkVertically(animationSpec = spring(dampingRatio = 0.86f, stiffness = Spring.StiffnessMediumLow)) + fadeOut()
            ) {
                val maxCardHeight = (maxAvailableHeight * 0.45f).coerceIn(130.dp, 260.dp)
                Column(
                    modifier = Modifier
                        .widthIn(max = 330.dp)
                        .fillMaxWidth()
                        .heightIn(max = maxCardHeight)
                        .shadow(elevation = 10.dp, shape = RoundedCornerShape(14.dp))
                        .clip(RoundedCornerShape(14.dp))
                        .background(colors.surface.copy(alpha = 0.96f))
                        .border(0.9.dp, colors.border, RoundedCornerShape(14.dp))
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(9.dp)
                ) {
                    plan.items.forEach { item ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.Top,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Box(
                                modifier = Modifier.size(width = 16.dp, height = 19.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                when (item.status) {
                                    "done" -> Icon(
                                        imageVector = Icons.Default.CheckCircle,
                                        contentDescription = "Done",
                                        tint = colors.accentGreen,
                                        modifier = Modifier.size(15.dp)
                                    )
                                    "failed" -> Icon(
                                        imageVector = Icons.Default.ErrorOutline,
                                        contentDescription = "Failed",
                                        tint = colors.accentRed,
                                        modifier = Modifier.size(15.dp)
                                    )
                                    "in_progress" -> if (isRunning) {
                                        StepPlanDotSpinner(color = colors.textPrimary, size = 14.dp)
                                    } else {
                                        Icon(
                                            imageVector = Icons.Default.PauseCircleOutline,
                                            contentDescription = "Paused",
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(15.dp)
                                        )
                                    }
                                    else -> Icon(
                                        imageVector = Icons.Default.RadioButtonUnchecked,
                                        contentDescription = "Pending",
                                        tint = colors.textSecondary.copy(alpha = 0.75f),
                                        modifier = Modifier.size(15.dp)
                                    )
                                }
                            }
                            Text(
                                text = resolveTitle(item),
                                color = when (item.status) {
                                    "done", "skipped" -> colors.textSecondary
                                    else -> colors.textPrimary
                                },
                                fontSize = 13.sp,
                                fontWeight = if (item.status == "in_progress") FontWeight.SemiBold else FontWeight.Normal,
                                textDecoration = if (item.status == "skipped") TextDecoration.LineThrough else TextDecoration.None,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun StepPlanChecklistBox(
    plan: StepPlanItem,
    isRunning: Boolean,
    resolveTitle: (StepPlanItemEntry) -> String = { it.title }
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface.copy(alpha = if (colors.isDark) 0.85f else 0.92f))
            .border(0.9.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalArrangement = Arrangement.spacedBy(9.dp)
    ) {
        plan.items.forEach { item ->
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 16.dp, height = 19.dp),
                    contentAlignment = Alignment.Center
                ) {
                    when (item.status) {
                        "done" -> Icon(
                            imageVector = Icons.Default.CheckCircleOutline,
                            contentDescription = "Done",
                            tint = colors.textSecondary,
                            modifier = Modifier.size(15.dp)
                        )
                        "failed" -> Icon(
                            imageVector = Icons.Default.ErrorOutline,
                            contentDescription = "Failed",
                            tint = colors.accentRed,
                            modifier = Modifier.size(15.dp)
                        )
                        "in_progress" -> if (isRunning) {
                            StepPlanDotSpinner(color = colors.textPrimary, size = 14.dp)
                        } else {
                            Icon(
                                imageVector = Icons.Default.PauseCircleOutline,
                                contentDescription = "Paused",
                                tint = colors.textSecondary,
                                modifier = Modifier.size(15.dp)
                            )
                        }
                        "skipped" -> {
                            val skippedColor = colors.textSecondary.copy(alpha = 0.6f)
                            Canvas(
                                modifier = Modifier
                                    .size(13.5.dp)
                                    .semantics { contentDescription = "Skipped" }
                            ) {
                                val strokePx = 1.4.dp.toPx()
                                drawCircle(
                                    color = skippedColor,
                                    radius = (size.minDimension - strokePx) / 2f,
                                    style = Stroke(
                                        width = strokePx,
                                        cap = StrokeCap.Round,
                                        pathEffect = PathEffect.dashPathEffect(
                                            floatArrayOf(2.4.dp.toPx(), 2.2.dp.toPx()),
                                            0f
                                        )
                                    )
                                )
                            }
                        }
                        else -> Icon(
                            imageVector = Icons.Default.RadioButtonUnchecked,
                            contentDescription = "Pending",
                            tint = colors.textSecondary.copy(alpha = 0.75f),
                            modifier = Modifier.size(15.dp)
                        )
                    }
                }

                val textColor = when (item.status) {
                    "done", "skipped" -> colors.textSecondary
                    "pending" -> colors.textPrimary.copy(alpha = 0.85f)
                    else -> colors.textPrimary
                }
                Text(
                    text = resolveTitle(item),
                    color = textColor,
                    fontSize = 13.5.sp,
                    lineHeight = 19.sp,
                    fontWeight = if (item.status == "in_progress") FontWeight.Medium else FontWeight.Normal,
                    textDecoration = if (item.status == "skipped") TextDecoration.LineThrough else TextDecoration.None,
                    modifier = Modifier.weight(1f)
                )
            }
        }
    }
}

internal fun parseIsoTimestampMs(raw: String?): Long? {
    val trimmed = raw?.trim()?.takeIf { it.isNotEmpty() } ?: return null
    return try {
        Instant.parse(trimmed).toEpochMilli()
    } catch (_: Exception) {
        try {
            OffsetDateTime.parse(trimmed).toInstant().toEpochMilli()
        } catch (_: Exception) {
            null
        }
    }
}

internal fun formatElapsedDuration(elapsedMs: Long): String {
    val secs = maxOf(0L, elapsedMs / 1000L)
    val h = secs / 3600L
    val m = (secs % 3600L) / 60L
    val s = secs % 60L
    return when {
        h > 0L -> "${h}h ${m}m ${s}s"
        m > 0L -> "${m}m ${s}s"
        else -> "${s}s"
    }
}

/**
 * Level-2 collapsible thinking process block used inside ActiveFocusToolRow,
 * ToolStepCollapseCard, and standalone reasoning sections.
 */
@Composable
fun CollapsibleThinkingBlock(
    thinkingText: String,
    initiallyExpanded: Boolean = false,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var isExpanded by remember { mutableStateOf(initiallyExpanded) }
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isAnyContentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedThinking by remember(thinkingText, contentTranslateActive) {
        mutableStateOf(
            if (contentTranslateActive && thinkingText.isNotBlank()) {
                AIAssistCache.cachedMarkdownProseTranslation(
                    raw = thinkingText,
                    sourceModule = "android.agent_inline_thought",
                    cascadeId = currentCascadeId,
                    kind = "thought"
                )
            } else null
        )
    }
    var showOriginalThinking by remember(thinkingText) { mutableStateOf(false) }

    LaunchedEffect(isExpanded, thinkingText, contentTranslateActive, currentCascadeId) {
        if (!isExpanded || !contentTranslateActive || thinkingText.isBlank()) return@LaunchedEffect
        val cached = AIAssistCache.cachedMarkdownProseTranslation(
            raw = thinkingText,
            sourceModule = "android.agent_inline_thought",
            cascadeId = currentCascadeId,
            kind = "thought"
        )
        if (!cached.isNullOrBlank()) {
            translatedThinking = cached
        }
        val tr = AIAssistCache.translateMarkdownProseOnDemand(
            raw = thinkingText,
            sourceModule = "android.agent_inline_thought",
            cascadeId = currentCascadeId,
            kind = "thought"
        )
        if (!tr.isNullOrBlank()) {
            translatedThinking = tr
        }
    }

    val hasTranslatedThinking = contentTranslateActive && !translatedThinking.isNullOrBlank()
    val displayedThinking = if (hasTranslatedThinking && !showOriginalThinking) translatedThinking!! else thinkingText

    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) 90f else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "thinkingChevron"
    )

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(colors.accentIndigo.copy(alpha = 0.08f))
            .border(0.5.dp, colors.accentIndigo.copy(alpha = 0.16f), RoundedCornerShape(8.dp))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable {
                    haptic.light()
                    isExpanded = !isExpanded
                }
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Psychology,
                contentDescription = "Thinking",
                tint = colors.accentIndigo,
                modifier = Modifier.size(13.dp)
            )
            Text(
                text = "思考过程".loc,
                color = colors.accentIndigo,
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f)
            )
            if (isExpanded && hasTranslatedThinking) {
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                        .clickable {
                            haptic.light()
                            showOriginalThinking = !showOriginalThinking
                        }
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Translate,
                        contentDescription = if (showOriginalThinking) "查看译文".loc else "查看原文".loc,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(11.dp)
                    )
                    Text(
                        text = if (showOriginalThinking) "译文".loc else "原文".loc,
                        color = colors.accentIndigo,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = if (isExpanded) "Collapse" else "Expand",
                tint = colors.accentIndigo.copy(alpha = 0.7f),
                modifier = Modifier
                    .size(14.dp)
                    .rotate(chevronAngle)
            )
        }

        AnimatedVisibility(
            visible = isExpanded,
            enter = expandVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeIn(),
            exit = shrinkVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeOut()
        ) {
            SelectionContainer {
                Text(
                    text = displayedThinking,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    lineHeight = 16.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 12.dp, end = 12.dp, top = 2.dp, bottom = 8.dp)
                )
            }
        }
    }
}

/**
 * Live focus status line + 1-second elapsed timer + expandable tool details,
 * matching Antigravity desktop `tSc` + `rSc` right underneath the StepPlan card.
 */
@Composable
fun ActiveFocusToolRow(
    focusText: String,
    startedAt: String? = null,
    thinkingText: String? = null,
    thinkingDuration: String? = null,
    thinkingBlocks: List<ThinkingBlockItem>? = null,
    toolDetails: List<ToolDetailItem>? = null,
    toolCalls: List<ToolCallItem> = emptyList(),
    toolNames: List<String> = emptyList(),
    isExpandable: Boolean = true,
    onFileClick: ((uri: String, title: String) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var isExpanded by remember { mutableStateOf(false) }

    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isAnyContentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedFocus by remember(focusText, contentTranslateActive) {
        mutableStateOf(
            if (contentTranslateActive && focusText.isNotBlank()) {
                AIAssistCache.cachedStepDetailTranslation("focus", focusText)
            } else null
        )
    }
    LaunchedEffect(focusText, contentTranslateActive, currentCascadeId) {
        val clean = focusText.trim()
        if (!contentTranslateActive || clean.isEmpty() || !AIAssistCache.needsStepDetailTranslation(clean)) return@LaunchedEffect
        val res = AIAssistCache.translateStepDetailsOnDemand(
            items = listOf(AIAssistTranslateItem(id = "focus", kind = "focus", text = clean)),
            sourceModule = "android.active_focus",
            cascadeId = currentCascadeId,
            allowAnyContentGate = true
        )
        res["focus"]?.takeIf { it.isNotBlank() }?.let { translatedFocus = it }
    }
    val resolvedFocusText = if (contentTranslateActive) {
        translatedFocus ?: AIAssistCache.cachedStepDetailTranslation("focus", focusText) ?: focusText
    } else {
        focusText
    }

    val hasTools = !toolDetails.isNullOrEmpty() || toolCalls.isNotEmpty() || toolNames.isNotEmpty()
    val hasDetails = isExpandable && (!thinkingText.isNullOrBlank() || !thinkingBlocks.isNullOrEmpty() || hasTools)

    val startMs = remember(startedAt) { parseIsoTimestampMs(startedAt) }
    var nowMs by remember(startMs) { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(startMs) {
        if (startMs == null) return@LaunchedEffect
        while (true) {
            nowMs = System.currentTimeMillis()
            delay(1000L)
        }
    }

    val infiniteTransition = rememberInfiniteTransition(label = "focusBreath")
    val textAlpha by infiniteTransition.animateFloat(
        initialValue = 0.62f,
        targetValue = 1.0f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1200, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "focusBreathAlpha"
    )

    val chevronAngle by animateFloatAsState(
        targetValue = if (isExpanded) 90f else 0f,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMedium),
        label = "focusChevron"
    )

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(8.dp))
                .then(
                    if (hasDetails) {
                        Modifier.clickable {
                            haptic.light()
                            isExpanded = !isExpanded
                        }
                    } else {
                        Modifier
                    }
                )
                .padding(horizontal = 4.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = resolvedFocusText,
                color = colors.textSecondary.copy(alpha = textAlpha),
                fontSize = 13.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (startMs != null) {
                Text(
                    text = formatElapsedDuration(nowMs - startMs),
                    color = colors.textSecondary.copy(alpha = 0.85f),
                    fontSize = 12.5.sp,
                    style = androidx.compose.ui.text.TextStyle(fontFeatureSettings = "tnum")
                )
            }
            if (hasDetails) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                    contentDescription = if (isExpanded) "Collapse" else "Expand",
                    tint = colors.textSecondary.copy(alpha = 0.65f),
                    modifier = Modifier
                        .size(14.dp)
                        .rotate(chevronAngle)
                )
            }
        }

        AnimatedVisibility(
            visible = isExpanded && hasDetails,
            enter = expandVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeIn(),
            exit = shrinkVertically(
                animationSpec = spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)
            ) + fadeOut()
        ) {
            DesktopToolTimelineList(
                thinkingText = thinkingText,
                thinkingDuration = thinkingDuration,
                thinkingBlocks = thinkingBlocks,
                toolDetails = toolDetails,
                toolCalls = toolCalls,
                toolNames = toolNames,
                onFileClick = onFileClick
            )
        }
    }
}
