package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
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
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.filled.MergeType
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ChevronLeft
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.QueuedMessageItem
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.viewmodel.MessageDeliveryStatus

private val queueExpandStateByCascade = mutableMapOf<String, Boolean>()

@Composable
fun QueuedMessagesCard(
    items: List<QueuedMessageItem>,
    onSendNow: (QueuedMessageItem) -> Unit,
    onEdit: (QueuedMessageItem) -> Unit,
    onDelete: (QueuedMessageItem) -> Unit,
    hasActiveBackgroundWork: Boolean = false,
    blockingWorkNames: List<String> = emptyList(),
    inFlightClientIds: Set<String> = emptySet(),
    deliveredClientIds: Set<String> = emptySet(),
    confirmingClientIds: Set<String> = emptySet(),
    queueMode: String = "merge",
    isInputFocused: Boolean = false,
    onSelectQueueMode: ((String) -> Unit)? = null,
    onToggleQueueMode: (() -> Unit)? = null,
    onSendAllMergedNow: (() -> Unit)? = null,
    cascadeId: String = "",
    onToggleExpand: ((Boolean) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return

    var isExpanded by remember(cascadeId) {
        mutableStateOf(if (cascadeId.isNotEmpty()) queueExpandStateByCascade[cascadeId] ?: true else true)
    }
    var previewItemId by remember(cascadeId) { mutableStateOf<String?>(null) }
    LaunchedEffect(items) {
        val openId = previewItemId
        if (openId != null && items.none { it.id == openId }) {
            previewItemId = null
        }
    }

    val isMergeMode = queueMode != "sequential"
    val aggregateDeliveryStatus = remember(items, inFlightClientIds, confirmingClientIds, deliveredClientIds) {
        var sawConfirming = false
        var sawDelivered = false
        for (it in items) {
            val cid = it.clientMessageId?.trim().orEmpty()
            if (cid.isEmpty()) continue
            if (inFlightClientIds.contains(cid)) return@remember MessageDeliveryStatus.SENDING
            if (confirmingClientIds.contains(cid)) sawConfirming = true
            if (deliveredClientIds.contains(cid)) sawDelivered = true
        }
        when {
            sawConfirming -> MessageDeliveryStatus.CONFIRMING
            sawDelivered -> MessageDeliveryStatus.DELIVERED
            else -> null
        }
    }

    val colors = AntigravityTheme.colors
    val bodyScale = LocalMarkdownBodyScale.current
    val currentLang = com.antigravity.mobile.ui.util.L10n.currentLang
    val statusSubtitle = remember(hasActiveBackgroundWork, blockingWorkNames, currentLang) {
        if (!hasActiveBackgroundWork) {
            "当前任务完成后自动发送".loc
        } else {
            val cleaned = blockingWorkNames.map { it.trim() }.filter { it.isNotEmpty() }
            val sep = if (currentLang == com.antigravity.mobile.ui.util.L10n.AppLang.ZH ||
                currentLang == com.antigravity.mobile.ui.util.L10n.AppLang.ZH_HANT ||
                currentLang == com.antigravity.mobile.ui.util.L10n.AppLang.JA
            ) "、" else ", "
            when {
                cleaned.isEmpty() -> "后台任务运行中，完成后出列".loc
                cleaned.size > 2 -> "等待 %1\$s 等 %2\$d 项完成后出列".loc(cleaned.take(2).joinToString(sep), cleaned.size)
                else -> "等待 %s 完成后出列".loc(cleaned.joinToString(sep))
            }
        }
    }

    val modeExplanation = if (isMergeMode) {
        "合并发送：当前回复结束后，将以下消息按编号与附图合并为一条发出".loc
    } else {
        "逐个发送：当前回复结束后，按队列顺序逐条依次发出".loc
    }

    val arrowRotation by animateFloatAsState(
        targetValue = if (isExpanded) 0f else 180f,
        animationSpec = spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
        label = "queuedArrowRotation"
    )

    val selectMode: (String) -> Unit = { target ->
        if (onSelectQueueMode != null) {
            onSelectQueueMode(target)
        } else if ((target == "sequential") == isMergeMode) {
            onToggleQueueMode?.invoke()
        }
    }

    val triggerSendAllMerged: () -> Unit = {
        if (onSendAllMergedNow != null) {
            onSendAllMergedNow()
        } else if (items.isNotEmpty()) {
            onSendNow(items.first())
        }
    }
    val canSwitchMode = onSelectQueueMode != null || onToggleQueueMode != null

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
        border = CardDefaults.outlinedCardBorder().copy(brush = androidx.compose.ui.graphics.SolidColor(colors.border))
    ) {
        Column(modifier = Modifier.padding(horizontal = if (isInputFocused) 10.dp else 12.dp, vertical = if (isInputFocused) 8.dp else 12.dp)) {
            // Expandable panel ABOVE the stationary bottom header so expand/collapse target never jumps.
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
                    // 1. Top waiting status banner (compressed to 1 line / hidden when idle in keyboard-compact mode)
                    if (!isInputFocused || hasActiveBackgroundWork) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(
                                    if (hasActiveBackgroundWork) Color(0xFFFF9800).copy(alpha = 0.10f)
                                    else colors.surfaceVariant.copy(alpha = 0.65f)
                                )
                                .padding(horizontal = 8.dp, vertical = if (isInputFocused) 3.5.dp else 6.dp)
                        ) {
                            if (hasActiveBackgroundWork) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(Color(0xFFFF9800))
                                )
                            }
                            Text(
                                text = statusSubtitle,
                                color = if (hasActiveBackgroundWork) Color(0xFFFF9800) else colors.textSecondary,
                                fontSize = if (isInputFocused) 11.sp else 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = if (isInputFocused) 1 else 2,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // 2. Unmistakable 2-segment active mode selector + live explanation (hidden while typing;
                    // compact tappable mode pill on footer bar handles switching without crowding queue text!)
                    if (!isInputFocused && canSwitchMode) {
                        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(colors.surfaceVariant.copy(alpha = 0.85f))
                                    .padding(3.dp),
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                QueueModeSegment(
                                    label = "合并发送".loc,
                                    icon = Icons.AutoMirrored.Filled.MergeType,
                                    selected = isMergeMode,
                                    colors = colors,
                                    onClick = { selectMode("merge") },
                                    modifier = Modifier.weight(1f)
                                )
                                QueueModeSegment(
                                    label = "逐个发送".loc,
                                    icon = Icons.AutoMirrored.Filled.List,
                                    selected = !isMergeMode,
                                    colors = colors,
                                    onClick = { selectMode("sequential") },
                                    modifier = Modifier.weight(1f)
                                )
                            }
                            Text(
                                text = modeExplanation,
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                lineHeight = 15.sp,
                                modifier = Modifier.padding(horizontal = 2.dp)
                            )
                        }
                    }

                    // 3. Bounded scrollable queue list (keeps text visible even while soft keyboard is open)
                    val listScrollState = rememberScrollState()
                    val listMaxHeight = if (isInputFocused) 148.dp else 220.dp
                    if (isMergeMode) {
                        // Merge Mode: grouped bundle with left accent rail + NO per-row send buttons
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 46.dp, max = listMaxHeight)
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceVariant.copy(alpha = 0.48f))
                                .border(0.7.dp, colors.accentIndigo.copy(alpha = 0.28f), RoundedCornerShape(10.dp))
                        ) {
                            Box(
                                modifier = Modifier
                                    .width(3.dp)
                                    .fillMaxHeight()
                                    .background(colors.accentIndigo.copy(alpha = 0.85f))
                            )
                            Column(
                                modifier = Modifier
                                    .weight(1f)
                                    .verticalScroll(listScrollState)
                                    .padding(horizontal = 8.dp, vertical = if (isInputFocused) 5.dp else 8.dp),
                                verticalArrangement = Arrangement.spacedBy(if (isInputFocused) 4.dp else 6.dp)
                            ) {
                                items.forEachIndexed { index, item ->
                                    QueueItemRow(
                                        index = index,
                                        item = item,
                                        isMergeMode = true,
                                        isNextInSequence = false,
                                        inFlightClientIds = inFlightClientIds,
                                        confirmingClientIds = confirmingClientIds,
                                        deliveredClientIds = deliveredClientIds,
                                        bodyScale = bodyScale,
                                        colors = colors,
                                        onPreview = { previewItemId = item.id },
                                        onSendNow = null,
                                        onEdit = { onEdit(item) },
                                        onDelete = { onDelete(item) }
                                    )
                                }
                            }
                        }

                        // ONE unified action button for Merge Mode (moves inline onto footer bar when keyboard active)
                        if (!isInputFocused) {
                            Button(
                                onClick = triggerSendAllMerged,
                                shape = RoundedCornerShape(10.dp),
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = colors.accentIndigo,
                                    contentColor = Color.White
                                ),
                                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 9.dp),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.MergeType,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp)
                                )
                                Spacer(modifier = Modifier.width(6.dp))
                                Text(
                                    text = if (items.size > 1) {
                                        "合并并立即发送 (%d)".loc(items.size)
                                    } else {
                                        "立即发送".loc
                                    },
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }
                    } else {
                        // Sequential Mode: numbered queue with #1 Next badge & per-row Send/Edit/Delete
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 46.dp, max = listMaxHeight)
                                .verticalScroll(listScrollState),
                            verticalArrangement = Arrangement.spacedBy(if (isInputFocused) 5.dp else 7.dp)
                        ) {
                            items.forEachIndexed { index, item ->
                                QueueItemRow(
                                    index = index,
                                    item = item,
                                    isMergeMode = false,
                                    isNextInSequence = index == 0,
                                    inFlightClientIds = inFlightClientIds,
                                    confirmingClientIds = confirmingClientIds,
                                    deliveredClientIds = deliveredClientIds,
                                    bodyScale = bodyScale,
                                    colors = colors,
                                    onPreview = { previewItemId = item.id },
                                    onSendNow = { onSendNow(item) },
                                    onEdit = { onEdit(item) },
                                    onDelete = { onDelete(item) }
                                )
                            }
                        }
                    }
                }
            }

            // 4. Stationary Bottom Bar: in compact keyboard mode, exposes tappable mode pill & inline send pill
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(8.dp))
                    .clickable {
                        val next = !isExpanded
                        onToggleExpand?.invoke(next)
                        isExpanded = next
                        if (cascadeId.isNotEmpty()) {
                            queueExpandStateByCascade[cascadeId] = isExpanded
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
                    Text(
                        text = "队列".loc,
                        color = colors.textPrimary,
                        fontSize = if (isInputFocused) 13.sp else 14.sp,
                        fontWeight = FontWeight.SemiBold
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

                    val showInteractiveModePill = isExpanded && isInputFocused && canSwitchMode
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp),
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(
                                if (isMergeMode) colors.accentIndigo.copy(alpha = 0.14f)
                                else colors.surfaceVariant
                            )
                            .then(
                                if (showInteractiveModePill) {
                                    Modifier.clickable { selectMode(if (isMergeMode) "sequential" else "merge") }
                                } else {
                                    Modifier
                                }
                            )
                            .padding(horizontal = 7.dp, vertical = if (showInteractiveModePill) 3.dp else 2.5.dp)
                    ) {
                        Icon(
                            imageVector = if (isMergeMode) Icons.AutoMirrored.Filled.MergeType else Icons.AutoMirrored.Filled.List,
                            contentDescription = null,
                            tint = if (isMergeMode) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(11.dp)
                        )
                        Text(
                            text = if (showInteractiveModePill) {
                                if (isMergeMode) "合并".loc else "逐个".loc
                            } else {
                                if (isMergeMode) "合并模式".loc else "逐个模式".loc
                            },
                            color = if (isMergeMode) colors.accentIndigo else colors.textSecondary,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1
                        )
                    }

                    if (!isExpanded && aggregateDeliveryStatus != null) {
                        QueuedDeliveryGlyph(status = aggregateDeliveryStatus, colors = colors)
                    }

                    if (!isExpanded && hasActiveBackgroundWork) {
                        Box(
                            modifier = Modifier
                                .size(6.dp)
                                .clip(CircleShape)
                                .background(Color(0xFFFF9800))
                        )
                    }
                }

                if (isExpanded && isInputFocused && isMergeMode) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp),
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.accentIndigo)
                            .clickable(onClick = triggerSendAllMerged)
                            .padding(horizontal = 8.dp, vertical = 4.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.MergeType,
                            contentDescription = null,
                            tint = Color.White,
                            modifier = Modifier.size(12.dp)
                        )
                        Text(
                            text = "立即发送".loc,
                            color = Color.White,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1
                        )
                    }
                }

                // Clear right-side Expand/Collapse capsule button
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
                        contentDescription = if (isExpanded) "折叠队列".loc else "展开队列".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier
                            .size(16.dp)
                            .graphicsLayer(rotationZ = arrowRotation)
                    )
                }
            }
        }
    }

    // Preview Dialog with Previous / Next prompt switcher
    val openIdx = previewItemId?.let { id -> items.indexOfFirst { it.id == id } }?.takeIf { it >= 0 }
    if (openIdx != null) {
        val item = items[openIdx]
        val (previewBody, previewFiles) = remember(item.text) { AttachmentRules.parseBlock(item.text) }
        val cleanImgUrls = remember(item.imageUrls) { item.filteredImageUrls }
        val imgCount = maxOf(item.media?.size ?: 0, cleanImgUrls.size)
        val hasPrev = openIdx > 0
        val hasNext = openIdx < items.lastIndex

        AlertDialog(
            onDismissRequest = { previewItemId = null },
            containerColor = colors.surface,
            title = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = "队列消息预览".loc,
                            color = colors.textPrimary,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                        if (items.size > 1) {
                            Text(
                                text = "${openIdx + 1} / ${items.size}",
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                    if (items.size > 1) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            TextButton(
                                enabled = hasPrev,
                                onClick = { if (hasPrev) previewItemId = items[openIdx - 1].id },
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                            ) {
                                Icon(Icons.Default.ChevronLeft, contentDescription = null, modifier = Modifier.size(16.dp))
                                Text("上一条".loc, fontSize = 12.5.sp)
                            }
                            TextButton(
                                enabled = hasNext,
                                onClick = { if (hasNext) previewItemId = items[openIdx + 1].id },
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                            ) {
                                Text("下一条".loc, fontSize = 12.5.sp)
                                Icon(Icons.Default.ChevronRight, contentDescription = null, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 340.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (imgCount > 0) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.surfaceVariant)
                                .padding(horizontal = 10.dp, vertical = 6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Image,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(15.dp)
                            )
                            Text(
                                text = "附图 %d 张".loc(imgCount),
                                color = colors.textPrimary,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                    if (previewFiles.isNotEmpty()) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            previewFiles.forEach { pf ->
                                val isVid = AttachmentRules.isVideoName(pf.name)
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(colors.surfaceVariant)
                                        .padding(horizontal = 10.dp, vertical = 7.dp)
                                ) {
                                    Icon(
                                        imageVector = if (isVid) Icons.Default.Videocam else Icons.Default.AttachFile,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = pf.name,
                                            color = colors.textPrimary,
                                            fontSize = 13.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (pf.sizeLabel.isNotBlank()) {
                                            Text(
                                                text = pf.sizeLabel,
                                                color = colors.textSecondary,
                                                fontSize = 11.sp
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                    val cleanBody = previewBody.trim()
                    if (cleanBody.isNotEmpty()) {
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
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    TextButton(onClick = {
                        previewItemId = null
                        onDelete(item)
                    }) {
                        Text("删除".loc, color = colors.accentRed)
                    }
                    TextButton(onClick = {
                        previewItemId = null
                        onEdit(item)
                    }) {
                        Text("编辑".loc, color = colors.textSecondary)
                    }
                    if (!isMergeMode) {
                        TextButton(onClick = {
                            previewItemId = null
                            onSendNow(item)
                        }) {
                            Text("立即发送".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                        }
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
private fun QueueModeSegment(
    label: String,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    selected: Boolean,
    colors: com.antigravity.mobile.ui.theme.AntigravityColors,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(7.dp))
            .background(if (selected) colors.surface else Color.Transparent)
            .border(
                width = if (selected) 0.7.dp else 0.dp,
                color = if (selected) colors.accentIndigo.copy(alpha = 0.35f) else Color.Transparent,
                shape = RoundedCornerShape(7.dp)
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (selected) colors.accentIndigo else colors.textSecondary,
            modifier = Modifier.size(13.dp)
        )
        Spacer(modifier = Modifier.width(4.dp))
        Text(
            text = label,
            color = if (selected) colors.textPrimary else colors.textSecondary,
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1
        )
    }
}

@Composable
private fun QueueItemRow(
    index: Int,
    item: QueuedMessageItem,
    isMergeMode: Boolean,
    isNextInSequence: Boolean,
    inFlightClientIds: Set<String>,
    confirmingClientIds: Set<String>,
    deliveredClientIds: Set<String>,
    bodyScale: Float,
    colors: com.antigravity.mobile.ui.theme.AntigravityColors,
    onPreview: () -> Unit,
    onSendNow: (() -> Unit)?,
    onEdit: () -> Unit,
    onDelete: () -> Unit
) {
    val (parsedBody, parsedFiles) = remember(item.text) { AttachmentRules.parseBlock(item.text) }
    val cleanBody = parsedBody.trim()
    val hasVideoFile = parsedFiles.any { AttachmentRules.isVideoName(it.name) }
    val imgCount = maxOf(item.media?.size ?: 0, item.filteredImageUrls.size)
    val displayLabel = when {
        cleanBody.isNotEmpty() -> cleanBody
        hasVideoFile -> "视频".loc
        parsedFiles.isNotEmpty() -> parsedFiles.first().name
        imgCount > 0 -> "图片".loc
        else -> item.text.ifBlank { "图片".loc }
    }
    val itemDeliveryStatus = item.clientMessageId?.trim()?.takeIf { it.isNotEmpty() }?.let { cid ->
        when {
            inFlightClientIds.contains(cid) -> MessageDeliveryStatus.SENDING
            confirmingClientIds.contains(cid) -> MessageDeliveryStatus.CONFIRMING
            deliveredClientIds.contains(cid) -> MessageDeliveryStatus.DELIVERED
            else -> null
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(9.dp))
            .background(if (isMergeMode) colors.surface.copy(alpha = 0.85f) else colors.surfaceVariant.copy(alpha = 0.6f))
            .border(0.5.dp, colors.border.copy(alpha = 0.5f), RoundedCornerShape(9.dp))
            .clickable(onClick = onPreview)
            .padding(horizontal = 9.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Column(
            modifier = Modifier
                .weight(1f)
                .padding(end = 6.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Text(
                    text = if (isMergeMode) "[${index + 1}]" else "#${index + 1}",
                    color = if (isMergeMode || isNextInSequence) colors.accentIndigo else colors.textSecondary,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold
                )
                if (isNextInSequence) {
                    Text(
                        text = "下一条".loc,
                        color = colors.accentIndigo,
                        fontSize = 10.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.accentIndigo.copy(alpha = 0.14f))
                            .padding(horizontal = 5.dp, vertical = 1.dp)
                    )
                }
                Text(
                    text = displayLabel,
                    color = colors.textPrimary,
                    fontSize = (13f * bodyScale).sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
            }
            if (imgCount > 0 || parsedFiles.isNotEmpty() || itemDeliveryStatus != null) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (imgCount > 0) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Image,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = "$imgCount",
                                color = colors.textSecondary,
                                fontSize = 10.5.sp
                            )
                        }
                    }
                    if (parsedFiles.isNotEmpty()) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Icon(
                                imageVector = if (hasVideoFile) Icons.Default.Videocam else Icons.Default.AttachFile,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = "${parsedFiles.size}",
                                color = colors.textSecondary,
                                fontSize = 10.5.sp
                            )
                        }
                    }
                    if (itemDeliveryStatus != null) {
                        QueuedDeliveryGlyph(status = itemDeliveryStatus, colors = colors)
                    }
                }
            }
        }

        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            if (onSendNow != null) {
                IconButton(onClick = onSendNow, modifier = Modifier.size(28.dp)) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                        contentDescription = "立即发送".loc,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
            IconButton(onClick = onEdit, modifier = Modifier.size(28.dp)) {
                Icon(
                    imageVector = Icons.Default.Edit,
                    contentDescription = "编辑".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(15.dp)
                )
            }
            IconButton(onClick = onDelete, modifier = Modifier.size(28.dp)) {
                Icon(
                    imageVector = Icons.Default.Delete,
                    contentDescription = "删除".loc,
                    tint = colors.accentRed,
                    modifier = Modifier.size(15.dp)
                )
            }
        }
    }
}

@Composable
private fun QueuedDeliveryGlyph(
    status: MessageDeliveryStatus,
    colors: com.antigravity.mobile.ui.theme.AntigravityColors
) {
    Box(
        modifier = Modifier.size(12.dp),
        contentAlignment = Alignment.Center
    ) {
        when (status) {
            MessageDeliveryStatus.SENDING -> {
                CircularProgressIndicator(
                    modifier = Modifier.size(9.dp),
                    strokeWidth = 1.4.dp,
                    color = colors.textSecondary
                )
            }
            MessageDeliveryStatus.DELIVERED -> {
                Icon(
                    imageVector = Icons.Default.CheckCircle,
                    contentDescription = "已送达".loc,
                    tint = colors.accentGreen,
                    modifier = Modifier.size(11.dp)
                )
            }
            MessageDeliveryStatus.CONFIRMING -> {
                Icon(
                    imageVector = Icons.Default.Schedule,
                    contentDescription = "等待服务端确认".loc,
                    tint = colors.textSecondary.copy(alpha = 0.68f),
                    modifier = Modifier.size(10.5.dp)
                )
            }
        }
    }
}
