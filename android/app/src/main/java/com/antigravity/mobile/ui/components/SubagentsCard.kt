package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.HelpOutline
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.CheckCircleOutline
import androidx.compose.material.icons.filled.HelpOutline
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.SUBAGENT_INITIAL_PAGE_SIZE
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.data.model.nextSubagentVisibleLimit
import com.antigravity.mobile.data.model.partitionSubagents
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.rememberHaptic

internal fun localizeSubagentTypeBadge(rawType: String?, displayName: String): String? {
    val raw = rawType?.trim()?.takeIf { it.isNotEmpty() } ?: return null
    if (raw == displayName) return null
    if (L10n.currentLang == L10n.AppLang.EN) return raw
    return when (raw.lowercase()) {
        "browser" -> "浏览器".loc
        "research" -> "调研".loc
        "self" -> "通用".loc
        "image-generator", "image_generator" -> "图像".loc
        else -> raw
    }
}

/** 当前会话派发的子代理：点一行进入子会话（只读），运行中的可单独关停。 */
@Composable
fun SubagentsCard(
    items: List<SubagentItem>,
    canStop: Boolean,
    onOpen: (SubagentItem) -> Unit,
    onStop: (SubagentItem) -> Unit,
    onToggleExpand: ((Boolean) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return

    val runningCount = items.count { it.isRunning }
    val waitingCount = items.count { it.isWaiting }
    var isExpanded by remember { mutableStateOf(runningCount > 0 || waitingCount > 0) }
    var userToggled by remember { mutableStateOf(false) }
    var pendingStop by remember { mutableStateOf<SubagentItem?>(null) }
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    LaunchedEffect(runningCount > 0 || waitingCount > 0) {
        if (!userToggled) {
            isExpanded = runningCount > 0 || waitingCount > 0
        }
    }

    val orderedItems = remember(items) {
        val part = partitionSubagents(items)
        part.running + part.finished
    }
    var visibleLimit by remember { mutableStateOf(SUBAGENT_INITIAL_PAGE_SIZE) }
    val visibleItems = remember(orderedItems, visibleLimit) {
        orderedItems.take(visibleLimit.coerceAtLeast(1))
    }

    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isSubagentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedTexts by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    val translateTargetItems = remember(isExpanded, visibleItems, orderedItems) {
        if (isExpanded) visibleItems else orderedItems.take(1)
    }
    val itemsSignature = remember(translateTargetItems) {
        translateTargetItems.joinToString("\u001F") { "${it.conversationId}:${it.displayName}:${it.prompt.orEmpty()}" }
    }

    LaunchedEffect(itemsSignature, contentTranslateActive, currentCascadeId) {
        if (!contentTranslateActive || translateTargetItems.isEmpty()) return@LaunchedEffect
        val reqItems = buildList {
            for (item in translateTargetItems) {
                val rawName = item.displayName.trim()
                if (rawName.isNotEmpty() && AIAssistCache.needsStepDetailTranslation(rawName)) {
                    add(AIAssistTranslateItem(id = "n:${item.conversationId}", kind = "subagent", text = rawName))
                }
                val rawPrompt = item.prompt?.trim().orEmpty()
                if (rawPrompt.isNotEmpty() && AIAssistCache.needsStepDetailTranslation(rawPrompt)) {
                    add(AIAssistTranslateItem(id = "p:${item.conversationId}", kind = "subagent", text = rawPrompt))
                }
            }
        }
        if (reqItems.isEmpty()) return@LaunchedEffect
        val map = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.subagents_card",
            cascadeId = currentCascadeId,
            allowAnyContentGate = true
        )
        if (map.isNotEmpty()) {
            translatedTexts = translatedTexts + map
        }
    }

    fun resolvedDisplayName(item: SubagentItem): String {
        if (!contentTranslateActive) return item.displayName
        return translatedTexts["n:${item.conversationId}"]
            ?: AIAssistCache.cachedStepDetailTranslation("subagent", item.displayName)
            ?: item.displayName
    }

    fun resolvedPrompt(item: SubagentItem): String? {
        val p = item.prompt?.takeIf { it.isNotBlank() } ?: return null
        if (!contentTranslateActive) return p
        return translatedTexts["p:${item.conversationId}"]
            ?: AIAssistCache.cachedStepDetailTranslation("subagent", p)
            ?: p
    }

    Card(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = colors.surface),
        border = CardDefaults.outlinedCardBorder().copy(brush = SolidColor(colors.border.copy(alpha = 0.5f)))
    ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
            val singleOpenable = items.singleOrNull()?.takeIf { !it.isGone }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clickable {
                            if (singleOpenable != null) {
                                haptic.light()
                                onOpen(singleOpenable)
                            } else {
                                userToggled = true
                                isExpanded = !isExpanded
                                onToggleExpand?.invoke(isExpanded)
                            }
                        },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (runningCount > 0) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo,
                            trackColor = colors.accentIndigo.copy(alpha = 0.2f)
                        )
                    }
                    Text(
                        text = when {
                            singleOpenable != null -> "%s · 点按查看".loc(resolvedDisplayName(singleOpenable))
                            runningCount > 0 -> "$runningCount 个子代理运行中".loc
                            else -> "${items.size} 个子代理".loc
                        },
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    if (singleOpenable == null) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.surfaceVariant)
                                .padding(horizontal = 7.dp, vertical = 2.5.dp)
                        ) {
                            Text(text = "${items.size}", color = colors.textSecondary, fontSize = 11.sp, fontWeight = FontWeight.Bold)
                        }
                    }
                }
                IconButton(
                    onClick = {
                        userToggled = true
                        isExpanded = !isExpanded
                        onToggleExpand?.invoke(isExpanded)
                    },
                    modifier = Modifier.size(28.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = if (isExpanded) "折叠子代理".loc else "展开子代理".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(20.dp).rotate(if (isExpanded) 0f else 180f)
                    )
                }
            }

            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically() + fadeIn(),
                exit = shrinkVertically() + fadeOut()
            ) {
                val remaining = (orderedItems.size - visibleItems.size).coerceAtLeast(0)
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 200.dp)
                        .padding(top = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    itemsIndexed(
                        items = visibleItems,
                        key = { index, item -> "${item.conversationId}#$index" }
                    ) { index, item ->
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .weight(1f)
                                    .then(if (item.isGone) Modifier else Modifier.clickable { onOpen(item) }),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                SubagentInfo(
                                    item = item,
                                    displayName = resolvedDisplayName(item),
                                    prompt = resolvedPrompt(item)
                                )
                                if (!item.isGone) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                            if (item.isRunning && canStop) {
                                Box(
                                    modifier = Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .clickable {
                                            haptic.medium()
                                            pendingStop = item
                                        },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(22.dp)
                                            .clip(CircleShape)
                                            .background(colors.accentRed.copy(alpha = 0.9f)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .size(7.5.dp)
                                                .clip(RoundedCornerShape(1.5.dp))
                                                .background(colors.surface)
                                        )
                                    }
                                }
                            }
                        }
                        if (index < visibleItems.lastIndex) {
                            HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.4f))
                        }
                    }
                    if (remaining > 0) {
                        item(key = "__load_more__") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(top = 4.dp, bottom = 2.dp),
                                contentAlignment = Alignment.CenterStart
                            ) {
                                Text(
                                    text = "${"加载更多".loc} ($remaining)",
                                    color = colors.accentIndigo,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.11f))
                                        .clickable {
                                            haptic.light()
                                            visibleLimit = nextSubagentVisibleLimit(visibleLimit, orderedItems.size)
                                        }
                                        .padding(horizontal = 10.dp, vertical = 5.dp)
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    pendingStop?.let { target ->
        ConfirmStopSubagentDialog(
            name = resolvedDisplayName(target),
            onConfirm = {
                pendingStop = null
                onStop(target)
            },
            onDismiss = { pendingStop = null }
        )
    }
}

@Composable
private fun SubagentInfo(
    item: SubagentItem,
    displayName: String = item.displayName,
    prompt: String? = item.prompt
) {
    val colors = AntigravityTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Box(
                modifier = Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(
                        when {
                            item.isWaiting -> colors.accentOrange
                            item.isRunning -> colors.accentGreen
                            else -> colors.textMuted.copy(alpha = 0.6f)
                        }
                    )
            )
            Text(
                text = displayName,
                color = if (item.isGone) colors.textSecondary else colors.textPrimary,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (item.isWaiting) {
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.accentOrange.copy(alpha = 0.16f))
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = "待确认".loc,
                        color = colors.accentOrange,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                }
            }
            localizeSubagentTypeBadge(item.typeName, displayName)?.let { type ->
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.surfaceVariant)
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(text = type, color = colors.textSecondary, fontSize = 10.sp, fontWeight = FontWeight.Medium, maxLines = 1)
                }
            }
        }
        val modelBadge = item.modelBadgeText?.takeIf { it.isNotBlank() }
        val restMeta = buildString {
            append(item.statusText)
            item.stepCount?.takeIf { it > 0 }?.let { if (isNotEmpty()) append(" · "); append("$it 步".loc) }
        }
        if (modelBadge != null || restMeta.isNotEmpty()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (modelBadge != null) {
                    Text(
                        text = modelBadge,
                        color = colors.accentIndigo,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                }
                if (modelBadge != null && restMeta.isNotEmpty()) {
                    Text(text = "·", color = colors.textSecondary, fontSize = 11.sp)
                }
                if (restMeta.isNotEmpty()) {
                    Text(text = restMeta, color = colors.textSecondary, fontSize = 11.sp, maxLines = 1)
                }
            }
        }
        prompt?.takeIf { it.isNotBlank() }?.let {
            Text(text = it, color = colors.textSecondary, fontSize = 12.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun ConfirmStopSubagentDialog(name: String, onConfirm: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = AntigravityTheme.colors.surface,
        title = { Text("关停子代理？".loc) },
        text = { Text("「%s」正在进行的工作会被中断，已完成的内容会保留。".loc(name)) },
        confirmButton = {
            TextButton(onClick = onConfirm) { Text("关停".loc, color = AntigravityTheme.colors.accentRed) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("取消".loc) } }
    )
}

/** 子代理会话底部的只读提示条（替代输入栏）。 */
@Composable
fun SubagentReadOnlyBar(
    role: String?,
    modelName: String? = null,
    isRunning: Boolean,
    canStop: Boolean,
    onStop: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    var confirm by remember { mutableStateOf(false) }
    val compactModelBadge = remember(modelName) {
        val raw = modelName?.trim()?.takeIf { it.isNotEmpty() } ?: return@remember null
        val compact = ModelDefaults.formatFullNameToCompact(raw)
            .replace("· Orchestrator", "· Orch")
        compact.ifEmpty { raw }
    }
    Surface(color = colors.surface, shadowElevation = 4.dp, modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        "子代理会话 · 只读".loc,
                        color = colors.textPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1
                    )
                    compactModelBadge?.let { badge ->
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentIndigo.copy(alpha = 0.13f))
                                .padding(horizontal = 6.dp, vertical = 1.5.dp)
                        ) {
                            Text(
                                text = badge,
                                color = colors.accentIndigo,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.SemiBold,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
                role?.takeIf { it.isNotBlank() }?.let {
                    Text(it, color = colors.textSecondary, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            if (isRunning && canStop) {
                TextButton(onClick = { confirm = true }) {
                    Text("关停".loc, color = colors.accentRed, fontWeight = FontWeight.SemiBold)
                }
            }
        }
    }
    if (confirm) {
        ConfirmStopSubagentDialog(
            name = role?.takeIf { it.isNotBlank() } ?: "子代理".loc,
            onConfirm = { confirm = false; onStop() },
            onDismiss = { confirm = false }
        )
    }
}

/** 消息流里内联的子代理卡片（对齐桌面端）：角色、类型、状态，点一下进入子会话（只读）。 */
@Composable
fun SubagentInlineCard(
    item: SubagentItem,
    onClick: ((SubagentItem) -> Unit)?,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val clickable = onClick != null && !item.isGone
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isSubagentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedDisplayName by remember(item.conversationId, item.displayName, contentTranslateActive) {
        mutableStateOf(
            if (contentTranslateActive && item.displayName.isNotBlank()) {
                AIAssistCache.cachedStepDetailTranslation("subagent", item.displayName)
            } else null
        )
    }

    LaunchedEffect(item.conversationId, item.displayName, contentTranslateActive, currentCascadeId) {
        val raw = item.displayName.trim()
        if (!contentTranslateActive || raw.isEmpty() || !AIAssistCache.needsStepDetailTranslation(raw)) return@LaunchedEffect
        val hit = AIAssistCache.cachedStepDetailTranslation("subagent", raw)
        if (!hit.isNullOrBlank()) {
            translatedDisplayName = hit
            return@LaunchedEffect
        }
        val res = AIAssistCache.translateStepDetailsOnDemand(
            items = listOf(AIAssistTranslateItem(id = "sa", kind = "subagent", text = raw)),
            sourceModule = "android.subagent_inline",
            cascadeId = currentCascadeId,
            allowAnyContentGate = true
        )
        res["sa"]?.takeIf { it.isNotBlank() }?.let { translatedDisplayName = it }
    }

    val resolvedDisplayName = if (contentTranslateActive) {
        translatedDisplayName ?: AIAssistCache.cachedStepDetailTranslation("subagent", item.displayName) ?: item.displayName
    } else {
        item.displayName
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(0.8.dp, colors.border.copy(alpha = 0.6f), RoundedCornerShape(12.dp))
            .then(if (clickable) Modifier.clickable { onClick?.invoke(item) } else Modifier)
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        when {
            item.isRunning -> CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                strokeWidth = 2.dp,
                color = colors.accentIndigo,
                trackColor = colors.accentIndigo.copy(alpha = 0.2f)
            )
            item.isGone -> Icon(Icons.AutoMirrored.Filled.HelpOutline, null, tint = colors.textMuted, modifier = Modifier.size(18.dp))
            else -> Icon(Icons.Default.CheckCircleOutline, null, tint = colors.textMuted, modifier = Modifier.size(18.dp))
        }
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = resolvedDisplayName,
                color = if (item.isGone) colors.textSecondary else colors.textPrimary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            val meta = buildList {
                localizeSubagentTypeBadge(item.typeName, resolvedDisplayName)?.let { add(it) }
                item.modelBadgeText?.takeIf { it.isNotBlank() }?.let { add(it) }
                if (item.status != "done") item.statusText.takeIf { it.isNotEmpty() }?.let { add(it) }
                if (item.isRunning) item.stepCount?.takeIf { it > 0 }?.let { add("$it 步".loc) }
            }.joinToString(" · ")
            if (meta.isNotEmpty()) {
                Text(text = meta, color = colors.textSecondary, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (clickable) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, tint = colors.textMuted, modifier = Modifier.size(16.dp))
        }
    }
}

/** Antigravity 2.35 parity: collapses consecutive parallel subagent launches into a single expandable row. */
@Composable
fun SubagentGroupInlineCard(
    items: List<SubagentItem>,
    onClick: ((SubagentItem) -> Unit)?,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return
    val colors = AntigravityTheme.colors
    var isExpanded by remember(items.first().conversationId) { mutableStateOf(false) }
    val runningCount = items.count { it.isRunning }
    val doneCount = items.count { !it.isRunning && !it.isGone }
    val baseStatusSummary = when {
        runningCount > 0 && doneCount > 0 -> "%1\$d 运行中 · %2\$d 已完成".loc(runningCount, doneCount)
        runningCount > 0 -> "%d 运行中".loc(runningCount)
        else -> "全部已完成".loc
    }
    val modelSummary = remember(items) {
        val seen = LinkedHashSet<String>()
        items.forEach { sa ->
            sa.modelBadgeText?.takeIf { it.isNotBlank() }?.let { seen.add(it) }
        }
        val list = seen.toList()
        when {
            list.isEmpty() -> null
            list.size <= 2 -> list.joinToString(" / ")
            else -> "${list[0]} +${list.size - 1}"
        }
    }
    val statusSummary = if (modelSummary != null) "$baseStatusSummary · $modelSummary" else baseStatusSummary

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(colors.surface)
                .border(0.8.dp, colors.border.copy(alpha = 0.6f), RoundedCornerShape(12.dp))
                .clickable { isExpanded = !isExpanded }
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            if (runningCount > 0) {
                CircularProgressIndicator(
                    modifier = Modifier.size(16.dp),
                    strokeWidth = 2.dp,
                    color = colors.accentIndigo,
                    trackColor = colors.accentIndigo.copy(alpha = 0.2f)
                )
            } else {
                Icon(Icons.Default.CheckCircleOutline, null, tint = colors.textMuted, modifier = Modifier.size(18.dp))
            }
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = "并行启动 %d 个子代理".loc(items.size),
                    color = colors.textPrimary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = statusSummary,
                    color = colors.textSecondary,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Icon(
                imageVector = if (isExpanded) Icons.Default.KeyboardArrowDown else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp)
            )
        }

        AnimatedVisibility(visible = isExpanded) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 10.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                items.forEach { sub ->
                    SubagentInlineCard(item = sub, onClick = onClick)
                }
            }
        }
    }
}
