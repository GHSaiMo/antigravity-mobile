package com.antigravity.mobile.ui.components

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Cancel
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.RemoveCircleOutline
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.CIJobItem
import com.antigravity.mobile.data.model.CIRunItem
import com.antigravity.mobile.data.model.CIStepItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Instant
import kotlin.math.max
import kotlin.math.roundToInt

private fun parseIsoMillis(raw: String?): Long? {
    val s = raw?.trim().orEmpty()
    if (s.isEmpty()) return null
    return runCatching { Instant.parse(s).toEpochMilli() }.getOrNull()
}

private fun formatCIElapsed(seconds: Int): String {
    val total = max(0, seconds)
    if (total < 60) {
        return "{n} 秒".loc.replace("{n}", total.toString())
    }
    val mins = total / 60
    val secs = total % 60
    if (mins < 60) {
        return if (secs > 0) {
            "{m} 分 {s} 秒".loc.replace("{m}", mins.toString()).replace("{s}", secs.toString())
        } else {
            "{m} 分".loc.replace("{m}", mins.toString())
        }
    }
    val hrs = mins / 60
    val remM = mins % 60
    return "{h} 小时 {m} 分".loc.replace("{h}", hrs.toString()).replace("{m}", remM.toString())
}

private fun formatStepShortDuration(step: CIStepItem): String? {
    if (step.status.equals("in_progress", ignoreCase = true)) {
        return "运行中".loc
    }
    val s = parseIsoMillis(step.startedAt) ?: return null
    val e = parseIsoMillis(step.completedAt) ?: return null
    if (e < s) return null
    val sec = max(0, ((e - s) / 1000.0).roundToInt())
    if (sec < 60) {
        return "{n} 秒".loc.replace("{n}", sec.toString())
    }
    val mins = sec / 60
    val remS = sec % 60
    return if (remS > 0) {
        "{m} 分 {s} 秒".loc.replace("{m}", mins.toString()).replace("{s}", remS.toString())
    } else {
        "{m} 分".loc.replace("{m}", mins.toString())
    }
}

private fun openExternalSafeUrl(context: android.content.Context, rawUrl: String) {
    val trimmed = rawUrl.trim()
    if (!trimmed.startsWith("https://", ignoreCase = true) && !trimmed.startsWith("http://", ignoreCase = true)) return
    runCatching {
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(trimmed)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
    }
}

@Composable
private fun CIRunStatusGlyph(
    status: String,
    conclusion: String?,
    size: Dp = 19.dp
) {
    val st = status.lowercase()
    val conc = (conclusion ?: "").lowercase()
    val orange = Color(0xFFEA580C)
    val green = Color(0xFF16A34A)
    val red = Color(0xFFDC2626)

    Box(
        modifier = Modifier.size(size + 2.dp),
        contentAlignment = Alignment.Center
    ) {
        when {
            st == "in_progress" -> {
                val infinite = rememberInfiniteTransition(label = "ci_spinner")
                val angle by infinite.animateFloat(
                    initialValue = 0f,
                    targetValue = 360f,
                    animationSpec = infiniteRepeatable(
                        animation = tween(durationMillis = 1350, easing = LinearEasing),
                        repeatMode = RepeatMode.Restart
                    ),
                    label = "ci_spinner_angle"
                )
                Canvas(modifier = Modifier.size(size)) {
                    val strokePx = 2.3.dp.toPx()
                    drawCircle(
                        color = orange.copy(alpha = 0.20f),
                        style = Stroke(width = strokePx)
                    )
                    drawArc(
                        color = orange,
                        startAngle = angle - 90f,
                        sweepAngle = 250f,
                        useCenter = false,
                        style = Stroke(width = strokePx, cap = StrokeCap.Round)
                    )
                }
            }
            st in setOf("queued", "waiting", "requested", "pending") -> {
                Canvas(modifier = Modifier.size(size)) {
                    drawCircle(
                        color = Color(0xFFD97706),
                        style = Stroke(width = 2.dp.toPx())
                    )
                }
            }
            conc == "success" -> {
                Icon(
                    imageVector = Icons.Filled.CheckCircle,
                    contentDescription = null,
                    tint = green,
                    modifier = Modifier.size(size)
                )
            }
            conc == "failure" || conc == "timed_out" -> {
                Icon(
                    imageVector = Icons.Filled.Cancel,
                    contentDescription = null,
                    tint = red,
                    modifier = Modifier.size(size)
                )
            }
            else -> {
                Icon(
                    imageVector = Icons.Outlined.RemoveCircleOutline,
                    contentDescription = null,
                    tint = AntigravityTheme.colors.textSecondary,
                    modifier = Modifier.size(size)
                )
            }
        }
    }
}

@Composable
private fun CISegmentedStepBar(
    steps: List<CIStepItem>,
    isDark: Boolean
) {
    val visible = if (steps.size > 28) steps.take(28) else steps
    val spacing = if (visible.size > 16) 3.5.dp else 4.5.dp
    val successColor = if (isDark) Color(0xFF22C55E) else Color(0xFF16A34A)
    val runningColor = if (isDark) Color(0xFFF97316) else Color(0xFFEA580C)
    val failureColor = if (isDark) Color(0xFFEF4444) else Color(0xFFDC2626)
    val skippedColor = if (isDark) Color.White.copy(alpha = 0.22f) else Color.Black.copy(alpha = 0.16f)
    val pendingColor = if (isDark) Color.White.copy(alpha = 0.13f) else Color.Black.copy(alpha = 0.09f)

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(spacing)
    ) {
        visible.forEach { step ->
            val st = step.status.lowercase()
            val conc = (step.conclusion ?: "").lowercase()
            val segColor = when {
                st == "in_progress" -> runningColor
                st == "completed" && conc == "success" -> successColor
                st == "completed" && (conc == "failure" || conc == "timed_out") -> failureColor
                st == "completed" -> skippedColor
                else -> pendingColor
            }
            Box(
                modifier = Modifier
                    .weight(1f)
                    .height(4.5.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(segColor)
            )
        }
    }
}

@Composable
fun CIWorkflowCard(
    run: CIRunItem,
    onRefresh: suspend () -> Unit,
    onToggleWatch: suspend (Boolean) -> Unit,
    onToggleAutoWatchRepo: suspend (Boolean) -> Unit,
    onHide: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var selectedJobIndex by remember(run.stableKey) {
        mutableIntStateOf(run.primaryJobIndex.coerceIn(0, (run.jobs.size - 1).coerceAtLeast(0)))
    }
    var userSelectedJob by remember(run.stableKey) { mutableStateOf(false) }
    var isExpanded by remember(run.stableKey) { mutableStateOf(false) }
    var isRefreshing by remember(run.stableKey) { mutableStateOf(false) }
    var menuExpanded by remember(run.stableKey) { mutableStateOf(false) }

    LaunchedEffect(run.primaryJobIndex, run.jobs.size) {
        if (!userSelectedJob && run.jobs.isNotEmpty()) {
            selectedJobIndex = run.primaryJobIndex.coerceIn(0, run.jobs.lastIndex)
        }
    }

    var nowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(run.stableKey, run.isActive) {
        while (run.isActive) {
            delay(1000L)
            nowMs = System.currentTimeMillis()
        }
    }

    val activeJob: CIJobItem? = run.jobs.getOrNull(selectedJobIndex.coerceIn(0, (run.jobs.size - 1).coerceAtLeast(0)))
    val cardBg = if (colors.isDark) colors.surface else Color.White
    val cardBorder = if (colors.isDark) Color.White.copy(alpha = 0.11f) else Color.Black.copy(alpha = 0.08f)

    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = cardBg,
        border = BorderStroke(0.9.dp, cardBorder),
        shadowElevation = if (colors.isDark) 2.dp else 1.5.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 14.dp)
        ) {
            // 1. Header Row
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.Top
            ) {
                Box(modifier = Modifier.padding(top = 2.dp)) {
                    CIRunStatusGlyph(status = run.status, conclusion = run.conclusion, size = 19.dp)
                }
                Spacer(modifier = Modifier.width(10.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = run.workflowName.ifBlank { "GitHub Actions" },
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (run.url.isNotBlank()) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Outlined.OpenInNew,
                                contentDescription = "在 GitHub 打开".loc,
                                tint = colors.textSecondary.copy(alpha = 0.8f),
                                modifier = Modifier
                                    .size(15.dp)
                                    .clickable { openExternalSafeUrl(context, run.url) }
                            )
                        }
                    }
                    Spacer(modifier = Modifier.height(2.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        val repoSlug = "${run.owner}/${run.repo}"
                        val branchText = run.headBranch
                        Text(
                            text = if (L10n.isRtl) "\u2066$repoSlug\u2069" else repoSlug,
                            fontSize = 13.sp,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Text(text = "·", fontSize = 13.sp, color = colors.textSecondary)
                        Text(
                            text = if (L10n.isRtl) "\u2066$branchText\u2069" else branchText,
                            fontSize = 13.sp,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (run.totalJobs > 1) {
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.055f))
                                    .padding(horizontal = 6.dp, vertical = 1.5.dp)
                            ) {
                                val jobsCount = "${run.completedJobs}/${run.totalJobs}"
                                Text(
                                    text = if (L10n.isRtl) "\u2066$jobsCount\u2069" else jobsCount,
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
                Spacer(modifier = Modifier.width(6.dp))
                Box {
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .clickable { menuExpanded = true },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Settings,
                            contentDescription = "CI 设置".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                    DropdownMenu(
                        expanded = menuExpanded,
                        onDismissRequest = { menuExpanded = false }
                    ) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = (if (run.autoWatchRepo) "✓ " else "") + "本仓库新 CI 自动通知".loc,
                                    fontSize = 13.sp
                                )
                            },
                            onClick = {
                                menuExpanded = false
                                scope.launch { onToggleAutoWatchRepo(!run.autoWatchRepo) }
                            }
                        )
                        if (run.url.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("在 GitHub 打开".loc, fontSize = 13.sp) },
                                onClick = {
                                    menuExpanded = false
                                    openExternalSafeUrl(context, run.url)
                                }
                            )
                        }
                        DropdownMenuItem(
                            text = { Text("隐藏此卡片".loc, fontSize = 13.sp, color = Color(0xFFDC2626)) },
                            onClick = {
                                menuExpanded = false
                                onHide()
                            }
                        )
                        if (run.jobs.size > 1) {
                            HorizontalDivider()
                            run.jobs.forEachIndexed { idx, job ->
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = "${if (idx == selectedJobIndex) "✓ " else ""}${job.name} (${job.completedSteps}/${job.totalSteps})",
                                            fontSize = 13.sp
                                        )
                                    },
                                    onClick = {
                                        userSelectedJob = true
                                        selectedJobIndex = idx
                                        menuExpanded = false
                                    }
                                )
                            }
                        }
                    }
                }
            }

            // 2. Segmented Step Progress Bar
            if (activeJob != null && activeJob.steps.isNotEmpty()) {
                Spacer(modifier = Modifier.height(13.dp))
                CISegmentedStepBar(steps = activeJob.steps, isDark = colors.isDark)
                Spacer(modifier = Modifier.height(10.dp))
            } else {
                Spacer(modifier = Modifier.height(10.dp))
            }

            // 3. Step Summary & Expand Row
            if (activeJob != null) {
                val (statusLabel, statusColor) = when {
                    activeJob.status.equals("in_progress", true) -> "运行中".loc to colors.textSecondary
                    activeJob.status.lowercase() in setOf("queued", "waiting", "requested", "pending") -> "排队中".loc to colors.textSecondary
                    activeJob.conclusion.equals("success", true) -> "已通过".loc to Color(0xFF16A34A)
                    activeJob.conclusion.equals("failure", true) || activeJob.conclusion.equals("timed_out", true) -> "失败".loc to Color(0xFFDC2626)
                    activeJob.conclusion.equals("cancelled", true) -> "已取消".loc to colors.textSecondary
                    else -> "已结束".loc to colors.textSecondary
                }
                val startMs = parseIsoMillis(activeJob.startedAt) ?: parseIsoMillis(run.startedAt)
                val endMs = if (run.isActive) nowMs else (parseIsoMillis(activeJob.completedAt) ?: parseIsoMillis(run.updatedAt) ?: nowMs)
                val elapsedStr = if (startMs != null && endMs >= startMs) {
                    formatCIElapsed(((endMs - startMs) / 1000L).toInt())
                } else null
                val stepPrefix = "已结束 {done}/{total} 个步骤".loc
                    .replace("{done}", activeJob.completedSteps.toString())
                    .replace("{total}", activeJob.totalSteps.toString())

                val stepSummaryText = if (elapsedStr != null) "$stepPrefix · $elapsedStr" else stepPrefix
                val leftSummary = buildAnnotatedString {
                    withStyle(SpanStyle(color = colors.textSecondary)) {
                        append("${activeJob.name} · ")
                    }
                    withStyle(SpanStyle(color = statusColor, fontWeight = if (statusColor != colors.textSecondary) FontWeight.Medium else FontWeight.Normal)) {
                        append(statusLabel)
                    }
                    val curStep = activeJob.currentStep?.trim().orEmpty()
                    if (curStep.isNotEmpty()) {
                        withStyle(SpanStyle(color = colors.textSecondary)) {
                            append(" · $curStep")
                        }
                    }
                }

                BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                    val containerMaxWidth = maxWidth
                    val stackSummary = containerMaxWidth < 330.dp || stepSummaryText.length > 26
                    if (stackSummary) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Text(
                                text = leftSummary,
                                fontSize = 12.5.sp,
                                lineHeight = 17.sp,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.fillMaxWidth()
                            )
                            Row(
                                modifier = Modifier
                                    .align(Alignment.End)
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { isExpanded = !isExpanded }
                                    .padding(vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Text(
                                    text = stepSummaryText,
                                    fontSize = 12.sp,
                                    color = colors.textSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Icon(
                                    imageVector = if (isExpanded) Icons.Filled.KeyboardArrowUp else Icons.Filled.KeyboardArrowDown,
                                    contentDescription = null,
                                    tint = colors.textSecondary.copy(alpha = 0.8f),
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                    } else {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = leftSummary,
                                fontSize = 12.5.sp,
                                lineHeight = 17.sp,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Row(
                                modifier = Modifier
                                    .widthIn(max = containerMaxWidth * 0.52f)
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable { isExpanded = !isExpanded }
                                    .padding(vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Text(
                                    text = stepSummaryText,
                                    fontSize = 12.sp,
                                    color = colors.textSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                                Icon(
                                    imageVector = if (isExpanded) Icons.Filled.KeyboardArrowUp else Icons.Filled.KeyboardArrowDown,
                                    contentDescription = null,
                                    tint = colors.textSecondary.copy(alpha = 0.8f),
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }
                    }
                }
            }

            // 4. Expandable Multi-Job + Step Details Drawer
            AnimatedVisibility(
                visible = isExpanded && activeJob != null,
                enter = expandVertically() + fadeIn(),
                exit = shrinkVertically() + fadeOut()
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 11.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    HorizontalDivider(color = colors.border.copy(alpha = 0.5f))

                    if (run.jobs.size > 1) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            run.jobs.forEachIndexed { idx, job ->
                                val selected = idx == selectedJobIndex
                                val dotColor = when {
                                    job.status.equals("in_progress", true) -> Color(0xFFEA580C)
                                    job.status.equals("completed", true) && job.conclusion.equals("success", true) -> Color(0xFF16A34A)
                                    job.status.equals("completed", true) && (job.conclusion.equals("failure", true) || job.conclusion.equals("timed_out", true)) -> Color(0xFFDC2626)
                                    else -> colors.textSecondary.copy(alpha = 0.5f)
                                }
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(
                                            if (selected) colors.textPrimary.copy(alpha = if (colors.isDark) 0.13f else 0.07f)
                                            else Color.Transparent
                                        )
                                        .border(
                                            0.8.dp,
                                            if (selected) colors.textPrimary.copy(alpha = if (colors.isDark) 0.22f else 0.14f)
                                            else colors.border.copy(alpha = 0.5f),
                                            RoundedCornerShape(999.dp)
                                        )
                                        .clickable {
                                            userSelectedJob = true
                                            selectedJobIndex = idx
                                        }
                                        .padding(horizontal = 9.dp, vertical = 5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(7.dp)
                                            .clip(CircleShape)
                                            .background(dotColor)
                                    )
                                    Text(
                                        text = job.name,
                                        fontSize = 12.sp,
                                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                        color = if (selected) colors.textPrimary else colors.textSecondary
                                    )
                                    Text(
                                        text = "${job.completedSteps}/${job.totalSteps}",
                                        fontSize = 11.sp,
                                        color = colors.textSecondary
                                    )
                                }
                            }
                        }
                    }

                    if (activeJob != null && activeJob.steps.isNotEmpty()) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(11.dp))
                                .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.045f else 0.03f))
                                .padding(horizontal = 10.dp, vertical = 9.dp),
                            verticalArrangement = Arrangement.spacedBy(6.5.dp)
                        ) {
                            activeJob.steps.forEach { step ->
                                val isStepRunning = step.status.equals("in_progress", true)
                                val isStepFail = step.conclusion.equals("failure", true) || step.conclusion.equals("timed_out", true)
                                val titleColor = when {
                                    isStepFail -> Color(0xFFDC2626)
                                    isStepRunning -> colors.textPrimary
                                    step.status.equals("completed", true) -> colors.textSecondary
                                    else -> colors.textSecondary.copy(alpha = 0.65f)
                                }
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    CIRunStatusGlyph(status = step.status, conclusion = step.conclusion, size = 12.dp)
                                    Text(
                                        text = step.name,
                                        fontSize = 12.5.sp,
                                        fontWeight = if (isStepRunning || isStepFail) FontWeight.Medium else FontWeight.Normal,
                                        color = titleColor,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                    formatStepShortDuration(step)?.let { dur ->
                                        Text(
                                            text = dur,
                                            fontSize = 11.5.sp,
                                            color = if (isStepRunning) Color(0xFFEA580C) else colors.textSecondary
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 5. Bottom Action Row
            Spacer(modifier = Modifier.height(13.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                val spinAngle = if (isRefreshing) {
                    val spinInfinite = rememberInfiniteTransition(label = "ci_refresh_spin")
                    spinInfinite.animateFloat(
                        initialValue = 0f,
                        targetValue = 360f,
                        animationSpec = infiniteRepeatable(
                            animation = tween(650, easing = LinearEasing),
                            repeatMode = RepeatMode.Restart
                        ),
                        label = "ci_refresh_angle"
                    ).value
                } else {
                    0f
                }
                Box(
                    modifier = Modifier
                        .size(36.dp)
                        .clip(CircleShape)
                        .background(colors.textPrimary.copy(alpha = if (colors.isDark) 0.09f else 0.055f))
                        .clickable(enabled = !isRefreshing) {
                            isRefreshing = true
                            scope.launch {
                                try {
                                    onRefresh()
                                } finally {
                                    isRefreshing = false
                                }
                            }
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Refresh,
                        contentDescription = "刷新".loc,
                        tint = colors.textPrimary.copy(alpha = 0.85f),
                        modifier = Modifier
                            .size(18.dp)
                            .rotate(spinAngle)
                    )
                }

                Spacer(modifier = Modifier.width(10.dp))

                Box(
                    modifier = Modifier.weight(1f),
                    contentAlignment = Alignment.CenterEnd
                ) {
                if (!run.isActive) {
                    val ctaBg = if (run.isFailed) {
                        Color(0xFFDC2626).copy(alpha = if (colors.isDark) 0.18f else 0.10f)
                    } else {
                        colors.textPrimary.copy(alpha = if (colors.isDark) 0.11f else 0.065f)
                    }
                    val ctaFg = if (run.isFailed) Color(0xFFEF4444) else colors.textPrimary
                    Row(
                        modifier = Modifier
                            .heightIn(min = 36.dp)
                            .clip(RoundedCornerShape(999.dp))
                            .background(ctaBg)
                            .clickable { openExternalSafeUrl(context, run.url) }
                            .padding(horizontal = 16.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = if (run.isFailed) Icons.Outlined.Description else Icons.AutoMirrored.Outlined.OpenInNew,
                            contentDescription = null,
                            tint = ctaFg,
                            modifier = Modifier.size(15.dp)
                        )
                        Text(
                            text = if (run.isFailed) "查看失败日志".loc else "查看详情".loc,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = ctaFg,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                    }
                } else {
                    val watching = run.watching
                    val bg = when {
                        watching -> colors.accentIndigo.copy(alpha = if (colors.isDark) 0.24f else 0.12f)
                        colors.isDark -> Color.White.copy(alpha = 0.93f)
                        else -> Color(0xFF141417)
                    }
                    val fg = when {
                        watching -> if (colors.isDark) Color(0xFF8F9EFF) else Color(0xFF4F46E5)
                        colors.isDark -> Color(0xFF141417)
                        else -> Color.White
                    }
                    Row(
                        modifier = Modifier
                            .heightIn(min = 36.dp)
                            .clip(RoundedCornerShape(999.dp))
                            .background(bg)
                            .then(
                                if (watching) Modifier.border(1.dp, colors.accentIndigo.copy(alpha = 0.35f), RoundedCornerShape(999.dp))
                                else Modifier
                            )
                            .clickable {
                                scope.launch { onToggleWatch(!watching) }
                            }
                            .padding(horizontal = 18.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = if (watching) Icons.Filled.NotificationsActive else Icons.Outlined.Notifications,
                            contentDescription = null,
                            tint = fg,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = if (watching) "已开启通知".loc else "开启通知".loc,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = fg,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                    }
                }
                }
            }
        }
    }
}
