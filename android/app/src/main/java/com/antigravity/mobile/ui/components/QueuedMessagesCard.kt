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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.MergeType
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
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.model.QueuedMessageItem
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
    onToggleQueueMode: (() -> Unit)? = null,
    cascadeId: String = "",
    onToggleExpand: ((Boolean) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    if (items.isEmpty()) return

    var isExpanded by remember(cascadeId) {
        mutableStateOf(if (cascadeId.isNotEmpty()) queueExpandStateByCascade[cascadeId] ?: true else true)
    }
    var previewItem by remember(cascadeId) { mutableStateOf<QueuedMessageItem?>(null) }
    LaunchedEffect(items) {
        val openId = previewItem?.id
        if (openId != null && items.none { it.id == openId }) {
            previewItem = null
        }
    }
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
            val sep = if (currentLang == com.antigravity.mobile.ui.util.L10n.AppLang.EN || currentLang == com.antigravity.mobile.ui.util.L10n.AppLang.TR) ", " else "、"
            when {
                cleaned.isEmpty() -> "后台任务运行中，完成后出列".loc
                cleaned.size > 2 -> "等待 %1\$s 等 %2\$d 项完成后出列".loc(cleaned.take(2).joinToString(sep), cleaned.size)
                else -> "等待 %s 完成后出列".loc(cleaned.joinToString(sep))
            }
        }
    }

    // iOS 对齐：展开时箭头朝下(0度)，折叠时箭头朝上(180度)，弹性动画旋转
    val arrowRotation by animateFloatAsState(
        targetValue = if (isExpanded) 0f else 180f,
        animationSpec = spring(
            dampingRatio = 0.82f,
            stiffness = Spring.StiffnessMediumLow
        ),
        label = "queuedArrowRotation"
    )

    Card(
        modifier = modifier
            .fillMaxWidth()
            .shadow(
                elevation = 2.dp,
                shape = RoundedCornerShape(14.dp),
                ambientColor = Color.Black.copy(alpha = 0.04f),
                spotColor = Color.Black.copy(alpha = 0.08f)
            ),
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(containerColor = colors.surface),
        border = CardDefaults.outlinedCardBorder().copy(brush = androidx.compose.ui.graphics.SolidColor(colors.border))
    ) {
        Column(modifier = Modifier.padding(12.dp)) {
            // Expandable items list ABOVE stationary bottom header so expand/collapse toggle never shifts!
            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(
                    expandFrom = Alignment.Bottom,
                    animationSpec = spring(
                        dampingRatio = 0.86f,
                        stiffness = Spring.StiffnessMediumLow
                    )
                ) + fadeIn(
                    animationSpec = spring(dampingRatio = 0.86f)
                ),
                exit = shrinkVertically(
                    shrinkTowards = Alignment.Bottom,
                    animationSpec = spring(
                        dampingRatio = 0.86f,
                        stiffness = Spring.StiffnessMediumLow
                    )
                ) + fadeOut(
                    animationSpec = spring(dampingRatio = 0.86f)
                )
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    items.forEachIndexed { index, item ->
                        val (parsedBody, parsedFiles) = remember(item.text) { AttachmentRules.parseBlock(item.text) }
                        val cleanBody = parsedBody.trim()
                        val hasVideoFile = parsedFiles.any { AttachmentRules.isVideoName(it.name) }
                        val displayLabel = when {
                            cleanBody.isNotEmpty() -> "${index + 1}. $cleanBody"
                            hasVideoFile -> "${index + 1}. ${"视频".loc}"
                            parsedFiles.isNotEmpty() -> "${index + 1}. ${parsedFiles.first().name}"
                            else -> "${index + 1}. ${item.text.ifBlank { "图片".loc }}"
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
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.surfaceVariant.copy(alpha = 0.6f))
                                .border(0.5.dp, colors.border.copy(alpha = 0.5f), RoundedCornerShape(10.dp))
                                .clickable { previewItem = item }
                                .padding(10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(
                                modifier = Modifier.weight(1f).padding(end = 8.dp),
                                verticalArrangement = Arrangement.spacedBy(3.dp)
                            ) {
                                Text(
                                    text = displayLabel,
                                    color = colors.textPrimary,
                                    fontSize = (13f * bodyScale).sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis
                                )
                                if (parsedFiles.isNotEmpty() || itemDeliveryStatus != null) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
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
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                // Send now
                                IconButton(
                                    onClick = { onSendNow(item) },
                                    modifier = Modifier.size(28.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                                        contentDescription = "立即发送".loc,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }

                                // Edit
                                IconButton(
                                    onClick = { onEdit(item) },
                                    modifier = Modifier.size(28.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Edit,
                                        contentDescription = "编辑".loc,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }

                                // Delete
                                IconButton(
                                    onClick = { onDelete(item) },
                                    modifier = Modifier.size(28.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Delete,
                                        contentDescription = "删除".loc,
                                        tint = colors.accentRed,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // Stationary Bottom Header Row (full row clickable; mode chip toggles merge/sequential independently)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable {
                        val next = !isExpanded
                        onToggleExpand?.invoke(next)
                        isExpanded = next
                        if (cascadeId.isNotEmpty()) {
                            queueExpandStateByCascade[cascadeId] = isExpanded
                        }
                    },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp),
                    modifier = Modifier.weight(1f)
                ) {
                    Text(
                        text = "队列".loc,
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold
                    )

                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(colors.surfaceVariant)
                            .padding(horizontal = 7.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "${items.size}",
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Bold
                        )
                    }

                    if (!isExpanded && aggregateDeliveryStatus != null) {
                        QueuedDeliveryGlyph(status = aggregateDeliveryStatus, colors = colors)
                    }

                    if (hasActiveBackgroundWork) {
                        Box(
                            modifier = Modifier
                                .size(6.dp)
                                .clip(CircleShape)
                                .background(Color(0xFFFF9800))
                        )
                        Text(
                            text = statusSubtitle,
                            color = Color(0xFFFF9800),
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    } else {
                        Text(
                            text = statusSubtitle,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (onToggleQueueMode != null) {
                        val isMerge = queueMode != "sequential"
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.surfaceVariant)
                                .clickable { onToggleQueueMode() }
                                .padding(horizontal = 7.dp, vertical = 3.dp)
                        ) {
                            Icon(
                                imageVector = if (isMerge) Icons.Default.MergeType else Icons.AutoMirrored.Filled.List,
                                contentDescription = if (isMerge) "合并发送".loc else "逐个发送".loc,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(11.dp)
                            )
                            Text(
                                text = if (isMerge) "合并".loc else "逐个".loc,
                                color = colors.textSecondary,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }

                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = if (isExpanded) "折叠队列".loc else "展开队列".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier
                            .size(20.dp)
                            .graphicsLayer(rotationZ = arrowRotation)
                    )
                }
            }
        }
    }

    previewItem?.let { item ->
        val (previewBody, previewFiles) = remember(item.text) { AttachmentRules.parseBlock(item.text) }
        AlertDialog(
            onDismissRequest = { previewItem = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "队列消息预览".loc,
                    color = colors.textPrimary,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold
                )
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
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
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    TextButton(onClick = {
                        previewItem = null
                        onDelete(item)
                    }) {
                        Text("删除".loc, color = colors.accentRed)
                    }
                    TextButton(onClick = {
                        previewItem = null
                        onEdit(item)
                    }) {
                        Text("编辑".loc, color = colors.textSecondary)
                    }
                    TextButton(onClick = {
                        previewItem = null
                        onSendNow(item)
                    }) {
                        Text("立即发送".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                    }
                }
            },
            dismissButton = {
                TextButton(onClick = { previewItem = null }) {
                    Text("关闭".loc, color = colors.textSecondary)
                }
            }
        )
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
                    tint = colors.textSecondary,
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
