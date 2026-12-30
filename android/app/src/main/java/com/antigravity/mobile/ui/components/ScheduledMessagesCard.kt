package com.antigravity.mobile.ui.components

import android.util.Base64
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.AlarmOn
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.SubcomposeAsyncImage
import coil.request.ImageRequest
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ScheduledPromptItem
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

internal class BoundedExpandStateCache(private val maxEntries: Int = 64) {
    private val map = object : LinkedHashMap<String, Boolean>(maxEntries, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, Boolean>?): Boolean =
            size > maxEntries
    }

    @Synchronized
    fun get(key: String): Boolean? = map[key]

    @Synchronized
    fun put(key: String, value: Boolean) {
        map[key] = value
    }

    @Synchronized
    fun size(): Int = map.size
}

private val scheduledExpandStateByCascade = BoundedExpandStateCache(maxEntries = 64)
private val CARD_CLOCK_HHMM_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.US)
private val CARD_TEAL_DARK = Color(0xFF2DD4BF)
private val CARD_TEAL_LIGHT = Color(0xFF0D9488)

private fun formatClockHHMM(epochMs: Long, zoneId: ZoneId = ZoneId.systemDefault()): String {
    if (epochMs <= 0L) return "--:--"
    return runCatching {
        Instant.ofEpochMilli(epochMs).atZone(zoneId).format(CARD_CLOCK_HHMM_FMT)
    }.getOrDefault("--:--")
}

private fun triggerTagLabel(triggerKind: String): String? = when (triggerKind.trim().lowercase(Locale.US)) {
    ScheduledPromptItem.TRIGGER_QUOTA_RESET_5H -> "5h 重置".loc
    ScheduledPromptItem.TRIGGER_TOMORROW_MORNING -> "明早".loc
    else -> null
}

private fun triggerFullLabel(triggerKind: String): String = when (triggerKind.trim().lowercase(Locale.US)) {
    ScheduledPromptItem.TRIGGER_PRESET_15M -> "15 分钟后".loc
    ScheduledPromptItem.TRIGGER_PRESET_1H -> "1 小时后".loc
    ScheduledPromptItem.TRIGGER_PRESET_3H -> "3 小时后".loc
    ScheduledPromptItem.TRIGGER_QUOTA_RESET_5H -> "下次 5h 重置 +1m".loc
    ScheduledPromptItem.TRIGGER_TOMORROW_MORNING -> "明早 09:00".loc
    else -> "自定义".loc
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ScheduledMessagesCard(
    items: List<ScheduledPromptItem>,
    onSendNow: (ScheduledPromptItem) -> Unit,
    onEdit: (ScheduledPromptItem) -> Unit,
    onDelete: (ScheduledPromptItem) -> Unit,
    resolveImageUrl: (String) -> String? = { it },
    hasActiveQueuedMessages: Boolean = false,
    graceWindowSec: Int = 1200,
    isInputFocused: Boolean = false,
    cascadeId: String = "",
    onToggleExpand: ((Boolean) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return

    val colors = AntigravityTheme.colors
    val tealAccent = if (colors.isDark) CARD_TEAL_DARK else CARD_TEAL_LIGHT
    val bodyScale = LocalMarkdownBodyScale.current
    val zoneId = remember { ZoneId.systemDefault() }

    val missedCount = remember(items) { items.count { it.isMissed } }
    val failedCount = remember(items) { items.count { it.isFailed } }
    val errorCount = missedCount + failedCount
    val hasError = errorCount > 0
    val hasFailed = failedCount > 0
    val primaryErrorItem = remember(items) {
        items.firstOrNull { it.isFailed } ?: items.firstOrNull { it.isMissed }
    }
    val nextScheduledItem = remember(items) {
        items.filter { !it.isError && it.deliverAtMs > 0L }.minByOrNull { it.deliverAtMs }
    }
    val graceMinutes = (graceWindowSec / 60).coerceAtLeast(1)

    var isExpanded by remember(cascadeId) {
        val defaultOpen = when {
            hasError -> true
            hasActiveQueuedMessages -> false
            cascadeId.isNotEmpty() -> scheduledExpandStateByCascade.get(cascadeId) ?: true
            else -> true
        }
        mutableStateOf(defaultOpen)
    }

    // Auto-expand whenever any item is missed or failed.
    LaunchedEffect(hasError) {
        if (hasError && !isExpanded) {
            isExpanded = true
        }
    }

    // Auto-collapse to 1 line when coexisting with active QueuedMessagesCard (unless error exists).
    LaunchedEffect(hasActiveQueuedMessages, hasError) {
        if (hasActiveQueuedMessages && !hasError && isExpanded) {
            isExpanded = false
        }
    }

    var previewItemId by remember(cascadeId) { mutableStateOf<String?>(null) }
    LaunchedEffect(items) {
        val openId = previewItemId
        if (openId != null && items.none { it.id == openId }) {
            previewItemId = null
        }
    }

    val arrowRotation by animateFloatAsState(
        targetValue = if (isExpanded) 0f else 180f,
        animationSpec = spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
        label = "scheduledArrowRotation"
    )

    val cardBorderColor = when {
        hasFailed -> colors.accentRed.copy(alpha = if (colors.isDark) 0.48f else 0.36f)
        hasError -> colors.accentOrange.copy(alpha = if (colors.isDark) 0.50f else 0.38f)
        else -> colors.border
    }

    Card(
        modifier = modifier
            .fillMaxWidth()
            .shadow(
                elevation = 2.dp,
                shape = RoundedCornerShape(if (isInputFocused) 12.dp else 14.dp),
                ambientColor = Color.Black.copy(alpha = 0.04f),
                spotColor = Color.Black.copy(alpha = 0.08f)
            ),
        shape = RoundedCornerShape(if (isInputFocused) 12.dp else 14.dp),
        colors = CardDefaults.cardColors(containerColor = colors.surface),
        border = CardDefaults.outlinedCardBorder().copy(brush = SolidColor(cardBorderColor))
    ) {
        Column(
            modifier = Modifier.padding(
                horizontal = if (isInputFocused) 10.dp else 12.dp,
                vertical = if (isInputFocused) 8.dp else 11.dp
            )
        ) {
            // Expandable panel ABOVE the stationary bottom header row so the tap target never jumps.
            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(
                    expandFrom = Alignment.Bottom,
                    animationSpec = spring(dampingRatio = 0.88f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeIn(animationSpec = spring(dampingRatio = 0.88f)),
                exit = shrinkVertically(
                    shrinkTowards = Alignment.Bottom,
                    animationSpec = spring(dampingRatio = 0.88f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeOut(animationSpec = spring(dampingRatio = 0.88f))
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = if (isInputFocused) 6.dp else 10.dp),
                    verticalArrangement = Arrangement.spacedBy(if (isInputFocused) 5.dp else 8.dp)
                ) {
                    // 1. Top status banner (red/amber when missed/failed, calm clock otherwise)
                    if (!isInputFocused || hasError) {
                        val bannerAccent = when {
                            hasFailed -> colors.accentRed
                            hasError -> colors.accentOrange
                            else -> colors.textSecondary
                        }
                        val bannerBg = when {
                            hasFailed -> colors.accentRed.copy(alpha = if (colors.isDark) 0.14f else 0.09f)
                            hasError -> colors.accentOrange.copy(alpha = if (colors.isDark) 0.15f else 0.10f)
                            else -> colors.surfaceVariant.copy(alpha = 0.65f)
                        }
                        val bannerText = when {
                            hasError -> primaryErrorItem?.lastError?.trim()?.takeIf { it.isNotEmpty() }
                                ?: "有 %d 条定时发送需处理".loc(errorCount)
                            else -> "到点将自动发送（电脑休眠宽限 %d 分钟）".loc(graceMinutes)
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(bannerBg)
                                .padding(horizontal = 8.dp, vertical = if (isInputFocused) 4.dp else 6.dp)
                        ) {
                            Icon(
                                imageVector = if (hasError) Icons.Default.Warning else Icons.Default.Schedule,
                                contentDescription = null,
                                tint = bannerAccent,
                                modifier = Modifier.size(13.5.dp)
                            )
                            Text(
                                text = bannerText,
                                color = bannerAccent,
                                fontSize = if (isInputFocused) 11.sp else 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = if (isInputFocused) 1 else 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // 2. Bounded scrollable scheduled items list
                    val listScrollState = rememberScrollState()
                    val listMaxHeight = if (isInputFocused) 148.dp else 230.dp
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 46.dp, max = listMaxHeight)
                            .verticalScroll(listScrollState),
                        verticalArrangement = Arrangement.spacedBy(if (isInputFocused) 5.dp else 7.dp)
                    ) {
                        var scheduledOrd = 0
                        items.forEach { item ->
                            val badgeNumber = if (item.isError || item.isDispatching) null else ++scheduledOrd
                            ScheduledPromptRow(
                                item = item,
                                badgeNumber = badgeNumber,
                                resolveImageUrl = resolveImageUrl,
                                tealAccent = tealAccent,
                                bodyScale = bodyScale,
                                zoneId = zoneId,
                                onPreview = { previewItemId = item.id },
                                onSendNow = { onSendNow(item) },
                                onEdit = { onEdit(item) },
                                onDelete = { onDelete(item) }
                            )
                        }
                    }
                }
            }

            // 3. Stationary Bottom Header Row
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(8.dp))
                    .clickable {
                        val next = !isExpanded
                        onToggleExpand?.invoke(next)
                        isExpanded = next
                        if (cascadeId.isNotEmpty()) {
                            scheduledExpandStateByCascade.put(cascadeId, isExpanded)
                        }
                    }
                    .padding(vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    Icon(
                        imageVector = if (hasError) Icons.Default.Warning else Icons.Default.AlarmOn,
                        contentDescription = null,
                        tint = when {
                            hasFailed -> colors.accentRed
                            hasError -> colors.accentOrange
                            else -> colors.accentIndigo
                        },
                        modifier = Modifier.size(15.dp)
                    )

                    Text(
                        text = "定时发送".loc,
                        color = colors.textPrimary,
                        fontSize = if (isInputFocused) 13.sp else 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )

                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.surfaceVariant)
                            .padding(horizontal = 6.5.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "${items.size}",
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Bold
                        )
                    }

                    if (missedCount > 0) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentOrange.copy(alpha = 0.16f))
                                .padding(horizontal = 6.5.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "%d 已错过".loc(missedCount),
                                color = colors.accentOrange,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1
                            )
                        }
                    }

                    if (failedCount > 0) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentRed.copy(alpha = 0.16f))
                                .padding(horizontal = 6.5.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "%d 失败".loc(failedCount),
                                color = colors.accentRed,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1
                            )
                        }
                    }

                    if (!hasError && nextScheduledItem != null) {
                        Text(
                            text = "下次 %s".loc(formatClockHHMM(nextScheduledItem.deliverAtMs, zoneId)),
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                // Expand / Collapse capsule button (matches QueuedMessagesCard)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp),
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.surfaceVariant.copy(alpha = 0.9f))
                        .border(0.6.dp, colors.border.copy(alpha = 0.7f), CircleShape)
                        .padding(horizontal = 8.5.dp, vertical = if (isInputFocused) 3.5.dp else 4.dp)
                ) {
                    Text(
                        text = if (isExpanded) "收起".loc else "展开".loc,
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = if (isExpanded) "折叠定时发送".loc else "展开定时发送".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier
                            .size(16.dp)
                            .graphicsLayer(rotationZ = arrowRotation)
                    )
                }
            }
        }
    }

    // Detail Preview Dialog
    val previewItem = previewItemId?.let { id -> items.firstOrNull { it.id == id } }
    if (previewItem != null) {
        val (previewBody, previewFiles) = remember(previewItem.text) {
            AttachmentRules.parseBlock(previewItem.text)
        }
        val cleanBody = previewBody.trim()
        val clockLabel = formatScheduleDateTimeShort(previewItem.deliverAtMs, zoneId = zoneId)
        val modelLabel = previewItem.targetModelName?.takeIf { it.isNotBlank() }
            ?: previewItem.targetModel?.takeIf { it.isNotBlank() }?.let { ModelDefaults.displayName(it) }
            ?: "默认模型".loc

        AlertDialog(
            onDismissRequest = { previewItemId = null },
            containerColor = colors.surface,
            title = {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = if (previewItem.isError) Icons.Default.ErrorOutline else Icons.Default.AlarmOn,
                        contentDescription = null,
                        tint = when {
                            previewItem.isFailed -> colors.accentRed
                            previewItem.isMissed -> colors.accentOrange
                            else -> colors.accentIndigo
                        },
                        modifier = Modifier.size(19.dp)
                    )
                    Text(
                        text = "定时发送详情".loc,
                        color = colors.textPrimary,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f)
                    )
                }
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    // Metadata summary box
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.surfaceVariant.copy(alpha = 0.65f))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        DetailMetaRow(
                            label = "发送时间".loc,
                            value = if (previewItem.isMissed) {
                                "已错过 · 原定 %s".loc(formatClockHHMM(previewItem.deliverAtMs, zoneId))
                            } else {
                                clockLabel
                            },
                            valueColor = when {
                                previewItem.isFailed -> colors.accentRed
                                previewItem.isMissed -> colors.accentOrange
                                else -> colors.accentIndigo
                            }
                        )
                        DetailMetaRow(label = "触发方式".loc, value = triggerFullLabel(previewItem.triggerKind))
                        DetailMetaRow(label = "目标模型".loc, value = modelLabel)
                        if (previewItem.effectiveAttachmentCount > 0) {
                            DetailMetaRow(
                                label = "附件".loc,
                                value = "附件 %d".loc(previewItem.effectiveAttachmentCount)
                            )
                        }
                    }

                    if (previewItem.isError && !previewItem.lastError.isNullOrBlank()) {
                        val errColor = if (previewItem.isFailed) colors.accentRed else colors.accentOrange
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(errColor.copy(alpha = 0.11f))
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "错误原因".loc,
                                color = errColor,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = previewItem.lastError,
                                color = errColor,
                                fontSize = 12.5.sp,
                                lineHeight = 18.sp
                            )
                        }
                    }

                    if (previewFiles.isNotEmpty()) {
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            previewFiles.forEach { pf ->
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(colors.surfaceVariant)
                                        .padding(horizontal = 8.dp, vertical = 6.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.AttachFile,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(14.dp)
                                    )
                                    Text(
                                        text = pf.name,
                                        color = colors.textPrimary,
                                        fontSize = 12.5.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f)
                                    )
                                }
                            }
                        }
                    }

                    if (cleanBody.isNotEmpty()) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.45f))
                        SelectionContainer {
                            Text(
                                text = cleanBody,
                                color = colors.textPrimary,
                                fontSize = (14f * bodyScale).sp,
                                lineHeight = (20f * bodyScale).sp
                            )
                        }
                    }
                }
            },
            confirmButton = {
                Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                    TextButton(
                        enabled = !previewItem.isDispatching,
                        onClick = {
                            previewItemId = null
                            onDelete(previewItem)
                        }
                    ) {
                        Text("删除".loc, color = colors.accentRed)
                    }
                    TextButton(
                        enabled = !previewItem.isDispatching,
                        onClick = {
                            previewItemId = null
                            onEdit(previewItem)
                        }
                    ) {
                        Text("编辑与重排".loc, color = colors.textSecondary)
                    }
                    TextButton(
                        enabled = !previewItem.isDispatching,
                        onClick = {
                            previewItemId = null
                            onSendNow(previewItem)
                        }
                    ) {
                        Text("立即发送".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                    }
                }
            },
            dismissButton = {
                TextButton(onClick = { previewItemId = null }) {
                    Text("关闭".loc, color = colors.textSecondary)
                }
            }
        )
    }
}

@Composable
private fun DetailMetaRow(
    label: String,
    value: String,
    valueColor: Color = AntigravityTheme.colors.textPrimary
) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(
            text = label,
            color = colors.textSecondary,
            fontSize = 12.sp
        )
        Spacer(modifier = Modifier.width(12.dp))
        Text(
            text = value,
            color = valueColor,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ScheduledPromptRow(
    item: ScheduledPromptItem,
    badgeNumber: Int?,
    resolveImageUrl: (String) -> String?,
    tealAccent: Color,
    bodyScale: Float,
    zoneId: ZoneId,
    onPreview: () -> Unit,
    onSendNow: () -> Unit,
    onEdit: () -> Unit,
    onDelete: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val (parsedBody, parsedFiles) = remember(item.text) { AttachmentRules.parseBlock(item.text) }
    val cleanBody = parsedBody.trim()
    val firstInlineRaw = item.media?.firstOrNull()
    val firstInlineBytes by produceState<ByteArray?>(initialValue = null, key1 = firstInlineRaw) {
        val raw = firstInlineRaw
        value = if (raw.isNullOrBlank()) {
            null
        } else {
            withContext(Dispatchers.Default) {
                runCatching {
                    val cleaned = if (raw.contains(",")) raw.substringAfter(",") else raw
                    Base64.decode(cleaned, Base64.DEFAULT).takeIf { it.isNotEmpty() }
                }.getOrNull()
            }
        }
    }
    val firstRemoteUrl = remember(item.imageUrls) {
        item.filteredImageUrls.firstOrNull()?.let { resolveImageUrl(it) }
    }
    val hasThumbnail = !firstInlineRaw.isNullOrBlank() || !firstRemoteUrl.isNullOrBlank()
    val previewLabel = when {
        cleanBody.isNotEmpty() -> cleanBody
        parsedFiles.isNotEmpty() -> parsedFiles.first().name
        hasThumbnail -> "图片".loc
        else -> "附件".loc
    }
    val rowBg = when {
        item.isFailed -> colors.accentRed.copy(alpha = if (colors.isDark) 0.11f else 0.06f)
        item.isMissed -> colors.accentOrange.copy(alpha = if (colors.isDark) 0.11f else 0.07f)
        else -> colors.surfaceVariant.copy(alpha = 0.60f)
    }
    val rowBorder = when {
        item.isFailed -> colors.accentRed.copy(alpha = 0.32f)
        item.isMissed -> colors.accentOrange.copy(alpha = 0.34f)
        else -> colors.border.copy(alpha = 0.50f)
    }

    val timePillText = when {
        item.isMissed -> "已错过 · 原定 %s".loc(formatClockHHMM(item.deliverAtMs, zoneId))
        item.isFailed -> "发送失败".loc
        item.isDispatching -> "发送中…".loc
        else -> formatScheduleDateTimeShort(item.deliverAtMs, zoneId = zoneId)
    }
    val timePillColor = when {
        item.isFailed -> colors.accentRed
        item.isMissed -> colors.accentOrange
        else -> colors.accentIndigo
    }
    val triggerTag = remember(item.triggerKind) { triggerTagLabel(item.triggerKind) }
    val attCount = item.effectiveAttachmentCount

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(rowBg)
            .border(0.6.dp, rowBorder, RoundedCornerShape(10.dp))
            .clickable(onClick = onPreview)
            .padding(horizontal = 8.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // Left Badge: ! for missed/failed, spinner for dispatching, 1/2/3 for scheduled
        Box(
            modifier = Modifier
                .size(22.dp)
                .clip(CircleShape)
                .background(
                    when {
                        item.isFailed -> colors.accentRed.copy(alpha = 0.18f)
                        item.isMissed -> colors.accentOrange.copy(alpha = 0.20f)
                        else -> colors.accentIndigo.copy(alpha = 0.15f)
                    }
                ),
            contentAlignment = Alignment.Center
        ) {
            when {
                item.isDispatching -> {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        strokeWidth = 1.6.dp,
                        modifier = Modifier.size(12.dp)
                    )
                }
                item.isError -> {
                    Text(
                        text = "!",
                        color = if (item.isFailed) colors.accentRed else colors.accentOrange,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.ExtraBold
                    )
                }
                else -> {
                    Text(
                        text = "${badgeNumber ?: 1}",
                        color = colors.accentIndigo,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Bold
                    )
                }
            }
        }

        // Optional Thumbnail
        if (hasThumbnail) {
            val dataModel: Any? = firstInlineBytes ?: firstRemoteUrl
            if (dataModel != null) {
                SubcomposeAsyncImage(
                    model = ImageRequest.Builder(context)
                        .data(dataModel)
                        .size(96)
                        .crossfade(true)
                        .build(),
                    contentDescription = "附件预览".loc,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .size(36.dp)
                        .clip(RoundedCornerShape(7.dp))
                        .border(0.5.dp, colors.border, RoundedCornerShape(7.dp))
                )
            } else {
                Box(
                    modifier = Modifier
                        .size(36.dp)
                        .clip(RoundedCornerShape(7.dp))
                        .background(colors.surfaceVariant)
                        .border(0.5.dp, colors.border, RoundedCornerShape(7.dp))
                )
            }
        }

        // Middle Content: 2-line preview + time/trigger/attachment pills + error hint
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(3.5.dp)
        ) {
            Text(
                text = previewLabel,
                color = colors.textPrimary,
                fontSize = (13f * bodyScale).sp,
                lineHeight = (17.5f * bodyScale).sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )

            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                verticalArrangement = Arrangement.spacedBy(3.dp)
            ) {
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(timePillColor.copy(alpha = 0.13f))
                        .padding(horizontal = 6.dp, vertical = 1.5.dp)
                ) {
                    Text(
                        text = timePillText,
                        color = timePillColor,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                }

                if (triggerTag != null) {
                    val isResetTag = item.triggerKind.equals(ScheduledPromptItem.TRIGGER_QUOTA_RESET_5H, ignoreCase = true)
                    val tagColor = if (isResetTag) tealAccent else colors.textSecondary
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(
                                if (isResetTag) tealAccent.copy(alpha = 0.14f)
                                else colors.surface.copy(alpha = 0.8f)
                            )
                            .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                    ) {
                        Text(
                            text = triggerTag,
                            color = tagColor,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1
                        )
                    }
                }

                if (attCount > 0) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(2.dp),
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.surface.copy(alpha = 0.75f))
                            .padding(horizontal = 5.dp, vertical = 1.5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.AttachFile,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(10.dp)
                        )
                        Text(
                            text = "$attCount",
                            color = colors.textSecondary,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }
                }
            }

            if (item.isError && !item.lastError.isNullOrBlank()) {
                Text(
                    text = item.lastError,
                    color = if (item.isFailed) colors.accentRed else colors.accentOrange,
                    fontSize = 11.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        // Right Action Buttons: Send Now / Edit & Reschedule / Delete
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(1.dp)
        ) {
            IconButton(
                enabled = !item.isDispatching,
                onClick = onSendNow,
                modifier = Modifier.size(28.dp)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                    contentDescription = "立即发送".loc,
                    tint = if (item.isDispatching) colors.textMuted else colors.accentIndigo,
                    modifier = Modifier.size(16.dp)
                )
            }
            IconButton(
                enabled = !item.isDispatching,
                onClick = onEdit,
                modifier = Modifier.size(28.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Edit,
                    contentDescription = "编辑与重排".loc,
                    tint = if (item.isDispatching) colors.textMuted else colors.textSecondary,
                    modifier = Modifier.size(15.dp)
                )
            }
            IconButton(
                enabled = !item.isDispatching,
                onClick = onDelete,
                modifier = Modifier.size(28.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Delete,
                    contentDescription = "删除".loc,
                    tint = if (item.isDispatching) colors.textMuted else colors.accentRed,
                    modifier = Modifier.size(15.dp)
                )
            }
        }
    }
}
