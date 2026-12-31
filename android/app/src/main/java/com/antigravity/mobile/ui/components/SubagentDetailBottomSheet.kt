package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Memory
import androidx.compose.material.icons.filled.Send
import androidx.compose.material.icons.filled.StopCircle
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import com.antigravity.mobile.data.model.BrowserSubagentResponse
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.fetchBrowserSubagent
import com.antigravity.mobile.data.service.sendSubagentMessage
import com.antigravity.mobile.data.service.skipBrowserSubagent
import com.antigravity.mobile.data.service.whitelistBrowserUrl
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 工作流子智能体原位详情半屏抽屉 (SubagentDetailBottomSheet)。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SubagentDetailBottomSheet(
    subagent: SubagentItem,
    onDismissRequest: () -> Unit,
    rootConversationId: String? = null,
    confirmBeforeStop: Boolean = false,
    onStopSubagent: (suspend (SubagentItem) -> Unit)? = null,
    onAskBtw: ((String) -> Unit)? = null
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = false)
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    var isStopping by remember { mutableStateOf(false) }
    var showStopConfirm by remember { mutableStateOf(false) }
    var didCopySessionId by remember { mutableStateOf(false) }
    var copyResetJob by remember { mutableStateOf<Job?>(null) }
    val isRunning = subagent.isRunning
    val isBrowser = (subagent.typeName ?: "").contains("browser", ignoreCase = true)
    var messageInput by remember { mutableStateOf("") }
    var actionNotice by remember { mutableStateOf<String?>(null) }
    var browserState by remember { mutableStateOf<BrowserSubagentResponse?>(null) }
    var showBrowserViewer by remember { mutableStateOf(false) }

    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isSubagentTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    var translatedTexts by remember(subagent.conversationId, subagent.displayName, subagent.prompt) {
        mutableStateOf<Map<String, String>>(emptyMap())
    }

    LaunchedEffect(
        subagent.conversationId,
        subagent.displayName,
        subagent.prompt,
        contentTranslateActive,
        rootConversationId,
        currentCascadeId
    ) {
        if (!contentTranslateActive) return@LaunchedEffect
        val candidates = buildList {
            subagent.displayName.trim().takeIf { it.isNotEmpty() }?.let { add("name" to it) }
            subagent.prompt?.trim()?.takeIf { it.isNotEmpty() }?.let { add("prompt" to it) }
        }
        val reqItems = candidates.mapNotNull { (id, raw) ->
            if (AIAssistCache.needsStepDetailTranslation(raw) &&
                translatedTexts[raw] == null &&
                AIAssistCache.cachedStepDetailTranslation("subagent", raw) == null
            ) {
                AIAssistTranslateItem(id = id, kind = "subagent", text = raw)
            } else {
                null
            }
        }
        if (reqItems.isEmpty()) return@LaunchedEffect
        val res = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.subagent_detail",
            cascadeId = rootConversationId?.takeIf { it.isNotBlank() } ?: currentCascadeId,
            allowAnyContentGate = true
        )
        if (res.isNotEmpty()) {
            val next = translatedTexts.toMutableMap()
            reqItems.forEach { item ->
                res[item.id]?.takeIf { it.isNotBlank() }?.let { next[item.text] = it }
            }
            translatedTexts = next
        }
    }

    fun resolvedSubagentText(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty() || !contentTranslateActive) return raw
        return translatedTexts[trimmed]
            ?: AIAssistCache.cachedStepDetailTranslation("subagent", trimmed)
            ?: raw
    }

    val resolvedDisplayName = resolvedSubagentText(subagent.displayName)

    LaunchedEffect(subagent.conversationId, isBrowser) {
        if (isBrowser && subagent.conversationId.isNotBlank()) {
            ApiClient.defaultInstance?.fetchBrowserSubagent(subagent.conversationId)?.onSuccess {
                browserState = it
            }
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismissRequest,
        sheetState = sheetState,
        containerColor = colors.surface
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .imePadding()
                .padding(horizontal = 16.dp)
                .padding(bottom = 32.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // Header
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = 0.18f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Memory,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(24.dp)
                    )
                }

                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = resolvedDisplayName,
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                        color = colors.textPrimary
                    )

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        subagent.modelBadgeText?.takeIf { it.isNotBlank() }?.let { badge ->
                            val rawLower = (subagent.runtimeModel ?: subagent.modelTier ?: "").lowercase()
                            val isHighTier = rawLower.contains("pro") || rawLower.contains("neon") || rawLower.contains("opus") || rawLower.contains("carbon")
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = if (isHighTier) colors.accentIndigo else colors.accentBlue,
                                modifier = Modifier.weight(1f, fill = false)
                            ) {
                                Text(
                                    text = badge,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 9.sp,
                                        fontWeight = FontWeight.Bold,
                                        fontFamily = FontFamily.Monospace
                                    ),
                                    color = Color.White,
                                    maxLines = 1,
                                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis
                                )
                            }
                        }

                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(6.dp)
                                    .clip(CircleShape)
                                    .background(if (isRunning) colors.accentGreen else colors.textMuted)
                            )
                            Text(
                                text = if (isRunning) "执行中".loc else "已完成".loc,
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.textSecondary,
                                maxLines = 1,
                                softWrap = false
                            )
                        }

                        if ((subagent.stepCount ?: 0) > 0) {
                            Text(
                                text = "• %d 步".loc(subagent.stepCount ?: 0),
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.textSecondary,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }

            // Prompt Section
            subagent.prompt?.takeIf { it.isNotBlank() }?.let { prompt ->
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "分配指令".loc,
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                        )
                        if (onAskBtw != null) {
                            OutlinedButton(
                                onClick = {
                                    onDismissRequest()
                                    onAskBtw(prompt)
                                },
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                                    contentDescription = null,
                                    tint = colors.accentIndigo,
                                    modifier = Modifier.size(13.dp)
                                )
                                Spacer(modifier = Modifier.width(4.dp))
                                Text("旁路提问".loc, fontSize = 11.sp, color = colors.accentIndigo, maxLines = 1, softWrap = false)
                            }
                        }
                    }

                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = colors.surfaceVariant.copy(alpha = 0.6f),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(
                            text = resolvedSubagentText(prompt),
                            modifier = Modifier.padding(10.dp),
                            style = MaterialTheme.typography.bodyMedium,
                            color = colors.textPrimary
                        )
                    }
                }
            }

            // Metadata info
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "运行时元数据".loc,
                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                    color = colors.textSecondary
                )

                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = colors.surfaceVariant.copy(alpha = 0.5f),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(
                        modifier = Modifier.padding(10.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text("智能体类型".loc, style = MaterialTheme.typography.bodySmall, color = colors.textSecondary, modifier = Modifier.padding(end = 8.dp))
                            Text(
                                text = subagent.typeName ?: "self",
                                style = MaterialTheme.typography.bodySmall,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                        }
                        subagent.runtimeModel?.trim()?.takeIf { it.isNotEmpty() }?.let { rt ->
                            HorizontalDivider(color = colors.border.copy(alpha = 0.3f))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text("实际模型".loc, style = MaterialTheme.typography.bodySmall, color = colors.textSecondary, modifier = Modifier.padding(end = 8.dp))
                                val suffix = subagent.requestedTierDisplay?.let { " (${"请求".loc}: $it)" } ?: ""
                                Text(
                                    text = "$rt$suffix",
                                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                                    color = colors.textPrimary,
                                    maxLines = 1,
                                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                            }
                        }
                        HorizontalDivider(color = colors.border.copy(alpha = 0.3f))
                        val trimmedConvId = subagent.conversationId.trim()
                        if (trimmedConvId.isEmpty()) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text("会话 ID".loc, style = MaterialTheme.typography.bodySmall, color = colors.textSecondary, modifier = Modifier.padding(end = 8.dp))
                                Text(
                                    text = "未生成".loc,
                                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                                    color = colors.textSecondary,
                                    maxLines = 1,
                                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false)
                                )
                            }
                        } else {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(6.dp))
                                    .clickable {
                                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Conversation ID", trimmedConvId))
                                        haptic.light()
                                        didCopySessionId = true
                                        copyResetJob?.cancel()
                                        copyResetJob = scope.launch {
                                            delay(1500L)
                                            didCopySessionId = false
                                        }
                                    }
                                    .padding(vertical = 2.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text("会话 ID".loc, style = MaterialTheme.typography.bodySmall, color = colors.textSecondary, modifier = Modifier.padding(end = 8.dp))
                                Row(
                                    modifier = Modifier.weight(1f, fill = false),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(
                                        text = trimmedConvId,
                                        style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    Icon(
                                        imageVector = if (didCopySessionId) Icons.Default.Check else Icons.Default.ContentCopy,
                                        contentDescription = "复制会话 ID".loc,
                                        tint = if (didCopySessionId) colors.accentGreen else colors.textSecondary,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // Browser Subagent Live View / Takeover / Skip / Whitelist
            if (isBrowser) {
                val b = browserState
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "浏览器实时画布".loc,
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f).padding(end = 8.dp)
                        )
                        FilledTonalButton(
                            onClick = { showBrowserViewer = true },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            modifier = Modifier.heightIn(min = 30.dp)
                        ) {
                            Text("实时接管浏览器".loc, fontSize = 11.5.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
                        }
                    }
                    b?.url?.takeIf { it.isNotBlank() }?.let { url ->
                        Text(
                            text = url,
                            style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                            color = colors.accentBlue
                        )
                    }
                    b?.imageBase64?.takeIf { it.isNotBlank() }?.let { b64 ->
                        val bmp by produceState<androidx.compose.ui.graphics.ImageBitmap?>(
                            initialValue = null,
                            key1 = b64
                        ) {
                            value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                                try {
                                    val pure = if (b64.contains(",")) b64.substringAfter(",") else b64
                                    val bytes = Base64.decode(pure, Base64.DEFAULT)
                                    com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                                        bytes = bytes,
                                        maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                                    )?.asImageBitmap()
                                } catch (_: Exception) {
                                    null
                                }
                            }
                        }
                        val decodedBmp = bmp
                        if (decodedBmp != null) {
                            Image(
                                bitmap = decodedBmp,
                                contentDescription = "浏览器截图".loc,
                                contentScale = ContentScale.FillWidth,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(10.dp))
                            )
                        }
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        b?.url?.takeIf { it.isNotBlank() }?.let { url ->
                            OutlinedButton(onClick = {
                                scope.launch {
                                    ApiClient.defaultInstance?.whitelistBrowserUrl(url)?.onSuccess {
                                        actionNotice = "已添加到浏览器允许名单".loc
                                    }
                                }
                            }) {
                                Text("加白名单".loc, fontSize = 12.sp)
                            }
                        }
                        OutlinedButton(onClick = {
                            scope.launch {
                                ApiClient.defaultInstance?.skipBrowserSubagent(subagent.conversationId)?.onSuccess {
                                    actionNotice = "已请求跳过此步骤".loc
                                }
                            }
                        }) {
                            val bypassA11yDesc = resolveBypassStepAccessibilityDescription()
                            Box(
                                modifier = Modifier.clearAndSetSemantics {
                                    contentDescription = bypassA11yDesc
                                }
                            ) {
                                Text("跳过此步".loc, color = colors.accentOrange, fontSize = 12.sp)
                            }
                        }
                    }
                }
            }

            // Mid-run SendAgentMessage box
            if (subagent.conversationId.isNotBlank()) {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        text = "向子智能体发送指示".loc,
                        style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                        color = colors.textSecondary
                    )
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        OutlinedTextField(
                            value = messageInput,
                            onValueChange = { messageInput = it },
                            placeholder = { Text("中途插话 / 补充要求…".loc, fontSize = 13.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1f)
                        )
                        IconButton(
                            onClick = {
                                val txt = messageInput.trim()
                                if (txt.isNotEmpty()) {
                                    messageInput = ""
                                    scope.launch {
                                        ApiClient.defaultInstance?.sendSubagentMessage(subagent.conversationId, txt)
                                            ?.onSuccess { actionNotice = "指示已送达子智能体".loc }
                                            ?.onFailure { actionNotice = "发送失败: %s".loc(it.message.orEmpty()) }
                                    }
                                }
                            }
                        ) {
                            Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "发送".loc, tint = colors.accentBlue)
                        }
                    }
                    actionNotice?.let { note ->
                        Text(note, style = MaterialTheme.typography.bodySmall, color = colors.accentGreen)
                    }
                }
            }

            // Stop Subagent Button (if running)
            if (isRunning && onStopSubagent != null) {
                Button(
                    onClick = {
                        haptic.heavy()
                        if (confirmBeforeStop) {
                            showStopConfirm = true
                        } else {
                            scope.launch {
                                isStopping = true
                                try {
                                    onStopSubagent(subagent)
                                } finally {
                                    isStopping = false
                                }
                                onDismissRequest()
                            }
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(10.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed),
                    enabled = !isStopping
                ) {
                    if (isStopping) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            color = Color.White,
                            strokeWidth = 2.dp
                        )
                        Spacer(modifier = Modifier.width(6.dp))
                    }
                    Icon(
                        imageVector = Icons.Default.StopCircle,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text("终止该子智能体".loc, style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Bold))
                }
            }
        }
    }

    if (showStopConfirm && onStopSubagent != null) {
        AlertDialog(
            onDismissRequest = { showStopConfirm = false },
            containerColor = colors.surface,
            title = { Text("关停子智能体？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "「%s」正在进行的工作会被中断，已完成的内容会保留。".loc(resolvedDisplayName),
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showStopConfirm = false
                        scope.launch {
                            isStopping = true
                            try {
                                onStopSubagent(subagent)
                            } finally {
                                isStopping = false
                            }
                            onDismissRequest()
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("确认停止".loc) }
            },
            dismissButton = {
                TextButton(onClick = { showStopConfirm = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showBrowserViewer) {
        BrowserViewerDialog(
            cascadeId = rootConversationId ?: subagent.conversationId,
            initialUrl = browserState?.url,
            onDismiss = { showBrowserViewer = false }
        )
    }
}
