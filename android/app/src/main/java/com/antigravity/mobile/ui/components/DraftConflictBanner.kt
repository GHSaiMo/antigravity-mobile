package com.antigravity.mobile.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Devices
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.DraftConflictState
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc

/**
 * Clean Material 3 non-blocking cross-device draft conflict banner displayed directly above the
 * chat composer whenever a remote update collides with focused dirty edits or returns HTTP 409.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun DraftConflictBanner(
    conflict: DraftConflictState,
    onUseRemote: () -> Unit,
    onKeepLocal: () -> Unit,
    onMergeBoth: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val deviceLabel = conflict.sourceDeviceLabel.ifBlank { "其他设备".loc }
    val isRemoteCleared = conflict.serverDraft.deleted
    val remoteSnippet = if (isRemoteCleared) "" else conflict.serverDraft.text
        .replace('\n', ' ')
        .trim()
        .let { if (it.length > 72) it.take(72) + "…" else it }
    val remoteAttCount = if (isRemoteCleared) 0 else conflict.serverDraft.attachments.size

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 4.dp),
        shape = RoundedCornerShape(12.dp),
        color = colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f),
        border = androidx.compose.foundation.BorderStroke(
            width = 0.8.dp,
            color = colors.accentOrange.copy(alpha = if (colors.isDark) 0.38f else 0.32f)
        )
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 9.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Devices,
                    contentDescription = null,
                    tint = colors.accentOrange,
                    modifier = Modifier.size(15.dp)
                )
                Text(
                    text = if (isRemoteCleared) {
                        "%s 已清空草稿".loc(deviceLabel)
                    } else {
                        "检测到来自 %s 的草稿更新".loc(deviceLabel)
                    },
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
            }

            if (remoteSnippet.isNotEmpty() || remoteAttCount > 0) {
                val preview = buildString {
                    if (remoteSnippet.isNotEmpty()) append(remoteSnippet)
                    if (remoteAttCount > 0) {
                        if (isNotEmpty()) append(" · ")
                        append("%d 个附件".loc(remoteAttCount))
                    }
                }
                Text(
                    text = preview,
                    fontSize = 11.5.sp,
                    color = colors.textSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            FlowRow(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                ConflictActionChip(
                    label = "使用远端版本".loc,
                    containerColor = colors.surface,
                    contentColor = colors.textPrimary,
                    borderColor = colors.border,
                    onClick = onUseRemote
                )
                ConflictActionChip(
                    label = "保留当前并覆盖".loc,
                    containerColor = colors.surface,
                    contentColor = colors.textPrimary,
                    borderColor = colors.border,
                    onClick = onKeepLocal
                )
                if (!isRemoteCleared) {
                    ConflictActionChip(
                        label = "合并两版".loc,
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White,
                        borderColor = colors.accentIndigo,
                        onClick = onMergeBoth
                    )
                }
            }
        }
    }
}

@Composable
private fun ConflictActionChip(
    label: String,
    containerColor: Color,
    contentColor: Color,
    borderColor: Color,
    onClick: () -> Unit
) {
    val shape = RoundedCornerShape(999.dp)
    Text(
        text = label,
        fontSize = 12.sp,
        fontWeight = FontWeight.Medium,
        color = contentColor,
        maxLines = 1,
        softWrap = false,
        modifier = Modifier
            .clip(shape)
            .background(containerColor)
            .border(0.8.dp, borderColor, shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 5.dp)
    )
}
