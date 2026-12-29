package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import android.content.Intent
import android.graphics.BitmapFactory
import android.net.Uri
import android.widget.Toast
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.CallSplit
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.automirrored.filled.Undo
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.material.icons.filled.Alarm
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.CallSplit
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.FileDownload
import androidx.compose.material.icons.filled.FormatQuote
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Psychology
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.SelectAll
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Undo
import androidx.compose.material.icons.filled.UnfoldLess
import androidx.compose.material.icons.filled.SubdirectoryArrowLeft
import androidx.compose.material.icons.filled.SubdirectoryArrowRight
import androidx.compose.material.icons.filled.Translate
import androidx.compose.material.icons.filled.UnfoldMore
import androidx.compose.material.icons.filled.Videocam
import androidx.compose.material.icons.filled.VolumeUp
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import kotlinx.coroutines.launch
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ArtifactItem
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.QuotedTextItem
import com.antigravity.mobile.data.model.SubagentItem
import com.antigravity.mobile.ui.screen.AntigravityVoiceIcon
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.viewmodel.MessageDeliveryStatus

import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.material.icons.filled.ContentCopy
import coil.compose.AsyncImagePainter
import coil.compose.SubcomposeAsyncImage
import coil.compose.SubcomposeAsyncImageContent
import coil.request.ImageRequest
import com.antigravity.mobile.data.service.AIAssistCache
import com.antigravity.mobile.data.service.AIAssistTranslateItem
import com.antigravity.mobile.data.service.ApiClient
import android.graphics.Bitmap
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.rememberScrollState
import androidx.compose.ui.text.style.TextOverflow
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.service.FileIconResolver

private val ATTEMPT_COUNT_REGEX = Regex("""(?i)\(attempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?(?:\s*[·,]\s*[^)]*)?\)""")

@OptIn(ExperimentalFoundationApi::class, ExperimentalLayoutApi::class)
@Composable
fun MessageBubble(
    message: GatewayMessageItem,
    modifier: Modifier = Modifier,
    isActiveToolBatch: Boolean = false,
    isActivePlan: Boolean = false,
    isStreaming: Boolean = false,
    isScheduledTaskPrompt: Boolean = false,
    deliveryStatus: MessageDeliveryStatus? = null,
    onPlanClick: ((uri: String, title: String) -> Unit)? = null,
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((url: String?, bitmap: Bitmap?) -> Unit)? = null,
    onImageGroupClick: ((items: List<ImageViewerItem>, initialIndex: Int) -> Unit)? = null,
    onUndoClick: ((GatewayMessageItem) -> Unit)? = null,
    onExportMarkdownClick: ((String) -> Unit)? = null,
    onSubagentClick: ((SubagentItem) -> Unit)? = null,
    onCompactClick: (() -> Unit)? = null,
    onStartNewSessionClick: (() -> Unit)? = null,
    shareContextProvider: ((GatewayMessageItem) -> ShareCardContext)? = null,
    onStopWorkflow: (() -> Unit)? = null,
    onSelectWorkflowSubagent: ((SubagentItem) -> Unit)? = null,
    onForkClick: ((GatewayMessageItem) -> Unit)? = null,
    onNarrateClick: ((String) -> Unit)? = null,
    onAskBtwClick: ((Int?, String) -> Unit)? = null,
    onQuoteClick: ((String) -> Unit)? = null,
    onSideQuestionQuoteClick: ((Int?, String) -> Unit)? = null,
    onInsertToParentClick: ((String) -> Unit)? = null,
    onPromoteToStandaloneClick: (() -> Unit)? = null,
    isPromoteDisabled: Boolean = false,
    isPromotingSideQuestion: Boolean = false,
    onShareFromHereClick: ((GatewayMessageItem) -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val focusManager = LocalFocusManager.current

    // 子代理卡片：内联在「调用子代理」的位置（对齐桌面端）
    message.subagent?.takeIf { message.isSubagent }?.let { sa ->
        SubagentInlineCard(item = sa, onClick = onSubagentClick, modifier = modifier)
        return
    }

    // 动态多智能体工作流卡片 (Antigravity 2.32+)
    message.workflow?.takeIf { message.isWorkflow }?.let { wf ->
        WorkflowStageCard(
            workflow = wf,
            modifier = modifier,
            onStopWorkflow = onStopWorkflow,
            onSelectSubagent = onSelectWorkflowSubagent
        )
        return
    }

    // 实时步骤清单卡片 (update_steps，对齐桌面端 Plan 卡片与自动折叠胶囊)
    message.stepPlan?.takeIf { message.isStepPlan }?.let { plan ->
        StepPlanCard(
            plan = plan,
            isActivePlan = isActivePlan,
            modifier = modifier
        )
        return
    }

    // 已完成问答记录卡片 (ask_question，对齐桌面端问答卡片)
    message.answeredQuestion?.takeIf { message.isAnsweredQuestion && it.items.isNotEmpty() }?.let { qa ->
        AnsweredQuestionCard(
            card = qa,
            modifier = modifier
        )
        return
    }

    // Standalone tool or thinking section (Desktop-aligned borderless header + timeline)
    if (message.isTools) {
        val resolvedToolNames = message.toolNames.orEmpty().ifEmpty {
            val count = message.toolCount ?: 0
            if (count > 0 && message.toolCalls.isNullOrEmpty() && message.toolDetails.isNullOrEmpty()) {
                List(count) { "tool_call" }
            } else {
                emptyList()
            }
        }
        if (isActiveToolBatch) {
            val liveFocus = message.focusText?.trim().orEmpty().ifEmpty { "Working" }
            ActiveFocusToolRow(
                focusText = liveFocus,
                startedAt = message.startedAt,
                thinkingText = message.thinking,
                thinkingDuration = message.thinkingDuration,
                thinkingBlocks = message.thinkingBlocks,
                toolDetails = message.toolDetails,
                toolCalls = message.toolCalls.orEmpty(),
                toolNames = resolvedToolNames,
                isExpandable = true,
                onFileClick = onPlanClick,
                modifier = modifier
            )
            return
        }
        ToolStepCollapseCard(
            toolCalls = message.toolCalls.orEmpty(),
            thinkingText = message.thinking,
            thinkingDuration = message.thinkingDuration,
            thinkingBlocks = message.thinkingBlocks,
            toolDetails = message.toolDetails,
            toolNames = resolvedToolNames,
            toolCount = message.toolCount ?: 0,
            onFileClick = onPlanClick,
            modifier = modifier.fillMaxWidth().padding(vertical = 2.dp)
        )
        return
    }

    // Error card for execution errors
    if (message.isError) {
        val errText = message.effectiveText.ifBlank { "执行遇到错误".loc }
        val isOverflowErr = message.isOverflow ||
            message.errorKind == "context_overflow" ||
            errText.contains("context window", ignoreCase = true) ||
            errText.contains("context length", ignoreCase = true) ||
            errText.contains("prompt is too long", ignoreCase = true)
        if (isOverflowErr) {
            RescueBubbleCard(
                errorText = errText,
                onCompactClick = onCompactClick,
                onStartNewSessionClick = onStartNewSessionClick,
                modifier = modifier
            )
            return
        }
        val attemptInfo = remember(errText, message.attemptCount, message.maxAttempts) {
            val cur = message.attemptCount
            val max = message.maxAttempts
            if (cur != null && max != null && max > 0) {
                Pair(cur, max)
            } else if (cur != null && cur > 0) {
                Pair(cur, if (cur <= 9) 9 else cur)
            } else {
                val match = ATTEMPT_COUNT_REGEX.find(errText)
                if (match != null) {
                    val c = match.groupValues[1].toIntOrNull() ?: 1
                    val m = match.groupValues.getOrNull(2)?.toIntOrNull() ?: if (c <= 9) 9 else c
                    Pair(c, m)
                } else null
            }
        }
        val badgeText = when {
            attemptInfo != null -> "ERROR · 尝试 %1\$d/%2\$d".loc(attemptInfo.first, attemptInfo.second)
            else -> "ERROR"
        }
        val guidedBubble = remember(message.errorKind, errText) {
            com.antigravity.mobile.data.service.ErrorDiagnostics.diagnoseChatBubbleError(message.errorKind, errText)
        }
        if (guidedBubble != null) {
            GuidedBubbleErrorCard(
                guide = guidedBubble,
                badgeText = badgeText,
                rawContent = errText,
                onStartNewSessionClick = onStartNewSessionClick,
                modifier = modifier
            )
            return
        }
        val titleText = when {
            attemptInfo != null && attemptInfo.first > 1 -> "执行遇到错误 (已重试 %d 次)".loc(attemptInfo.first)
            else -> "执行遇到错误".loc
        }

        Box(
            modifier = modifier
                .fillMaxWidth()
                .padding(vertical = 4.dp),
            contentAlignment = Alignment.CenterStart
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth(0.95f)
                    .clip(RoundedCornerShape(14.dp))
                    .background(colors.accentRed.copy(alpha = if (colors.isDark) 0.12f else 0.08f))
                    .border(1.dp, colors.accentRed.copy(alpha = 0.25f), RoundedCornerShape(14.dp))
                    .padding(12.dp),
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(colors.accentRed.copy(alpha = 0.15f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Warning,
                        contentDescription = "错误".loc,
                        tint = colors.accentRed,
                        modifier = Modifier.size(15.dp)
                    )
                }

                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentRed.copy(alpha = 0.18f))
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = com.antigravity.mobile.ui.util.L10n.uppercaseUi(badgeText),
                                color = colors.accentRed,
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Bold,
                                fontFamily = FontFamily.Monospace
                            )
                        }

                        Text(
                            text = titleText,
                            color = colors.accentRed,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold
                        )
                    }

                    Text(
                        text = errText,
                        color = colors.textPrimary.copy(alpha = 0.9f),
                        fontSize = 13.sp,
                        fontFamily = FontFamily.Monospace,
                        lineHeight = 18.sp
                    )
                }
            }
        }
        return
    }

    val isUser = message.isUser
    val bodyScale = if (LocalShareExport.current) 1.0f else LocalMarkdownBodyScale.current
    val clipboard = LocalClipboardManager.current
    val haptic = LocalHapticFeedback.current
    var copiedHintVisible by remember { mutableStateOf(false) }
    fun copyAll(text: String) {
        clipboard.setText(AnnotatedString(text))
        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
        copiedHintVisible = true
    }
    CopiedHint(visible = copiedHintVisible, onHidden = { copiedHintVisible = false })

    // 分享长图：弹窗所需的内容快照（点击菜单时写入）
    var shareCardRequest by remember { mutableStateOf<ShareCardRequest?>(null) }
    shareCardRequest?.let { request ->
        MessageShareCardSheet(
            content = request.content,
            isUserMessage = request.isUser,
            images = request.images,
            shareContext = shareContextProvider?.invoke(message) ?: ShareCardContext(),
            urlResolver = urlResolver,
            isScheduledTask = request.isScheduledTask,
            onDismiss = { shareCardRequest = null }
        )
    }

    // 选择文本：锤子大爆炸分词 + 自由选区双模式弹窗（对齐 iOS TextSelectionSheet）
    var textSelectionRequest by remember { mutableStateOf<BubbleTextSelectionRequest?>(null) }
    textSelectionRequest?.let { req ->
        TextSelectionSheet(
            content = req.content,
            markdownContent = req.markdownContent,
            stepIndex = req.stepIndex,
            onQuote = if (req.canQuote) onQuoteClick else null,
            onSideQuestion = if (req.canSideQuestion) onSideQuestionQuoteClick else null,
            onDismiss = { textSelectionRequest = null }
        )
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        horizontalAlignment = if (isUser) Alignment.End else Alignment.Start
    ) {
        // Render folded tools / thinking capsule (simplified in Knowledge Mode)
        if (!message.toolCalls.isNullOrEmpty() || !message.thinking.isNullOrBlank()) {
            if (LocalKnowledgeModeEnabled.current) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth(0.95f)
                        .padding(bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.AutoAwesome,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(12.dp)
                    )
                    Text(
                        text = if (!message.toolCalls.isNullOrEmpty()) "已完成 %d 项检索与命令操作".loc(message.toolCalls.size) else "已完成深度思考".loc,
                        color = colors.textSecondary,
                        fontSize = 11.5.sp
                    )
                }
            } else {
                ToolStepCollapseCard(
                    toolCalls = message.toolCalls.orEmpty(),
                    thinkingText = message.thinking,
                    thinkingDuration = message.thinkingDuration,
                    thinkingBlocks = message.thinkingBlocks,
                    toolDetails = message.toolDetails,
                    toolNames = message.toolNames.orEmpty(),
                    toolCount = message.toolCount ?: 0,
                    onFileClick = onPlanClick,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 4.dp)
                )
            }
        }

        // Render Reasoning / Thinking section if present
        message.reasoningContent?.takeIf { it.isNotBlank() }?.let { reasoning ->
            CollapsibleThinkingBlock(
                thinkingText = reasoning.trim(),
                initiallyExpanded = false,
                modifier = Modifier
                    .fillMaxWidth(0.95f)
                    .padding(bottom = 6.dp)
            )
        }

        // Render Message Content
        val displayText = message.effectiveText
        if (isUser) {
            Row(
                verticalAlignment = Alignment.Bottom,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                if (deliveryStatus != null && !LocalShareExport.current) {
                    Box(
                        modifier = Modifier
                            .padding(bottom = 4.dp)
                            .size(13.dp),
                        contentAlignment = Alignment.Center
                    ) {
                        when (deliveryStatus) {
                            MessageDeliveryStatus.SENDING -> {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(10.dp),
                                    strokeWidth = 1.5.dp,
                                    color = colors.textSecondary
                                )
                            }
                            MessageDeliveryStatus.DELIVERED -> {
                                Icon(
                                    imageVector = Icons.Default.CheckCircle,
                                    contentDescription = "已送达".loc,
                                    tint = colors.accentGreen,
                                    modifier = Modifier.size(12.dp)
                                )
                            }
                            MessageDeliveryStatus.CONFIRMING -> {
                                Icon(
                                    imageVector = Icons.Default.Schedule,
                                    contentDescription = "等待服务端确认".loc,
                                    tint = colors.textSecondary.copy(alpha = 0.68f),
                                    modifier = Modifier.size(11.5.dp)
                                )
                            }
                        }
                    }
                }
                Column(horizontalAlignment = Alignment.End) {
            // Consolidated attached user images (aligning with iOS / Web: use imageUrls as primary with bytes as thumbnail, fallback to bytes)
            val allUserImages = remember(message.imageUrls, message.media, message.imageDataList, urlResolver) {
                val imageBytesList = message.effectiveImageDataList
                val validImageUrls = message.imageUrls?.filter { FileIconResolver.isImage(it) }
                if (!validImageUrls.isNullOrEmpty()) {
                    val list = validImageUrls.mapIndexed { idx, rawUrl ->
                        val resolvedUrl = urlResolver?.invoke(rawUrl) ?: rawUrl
                        val bytes = imageBytesList.getOrNull(idx)
                        ImageViewerItem(url = resolvedUrl, bytes = bytes)
                    }.toMutableList()
                    if (imageBytesList.size > validImageUrls.size) {
                        for (i in validImageUrls.size until imageBytesList.size) {
                            list.add(ImageViewerItem(bytes = imageBytesList[i]))
                        }
                    }
                    list
                } else {
                    imageBytesList.map { bytes -> ImageViewerItem(bytes = bytes) }
                }
            }

            if (allUserImages.isNotEmpty()) {
                Row(
                    modifier = Modifier
                        .padding(bottom = 6.dp)
                        .horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    allUserImages.forEachIndexed { index, item ->
                        var showImageMenu by remember { mutableStateOf(false) }
                        val openImage = {
                            if (onImageGroupClick != null) {
                                onImageGroupClick(allUserImages, index)
                            } else {
                                val fallbackBmp = item.bitmap ?: com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                                    bytes = item.bytes,
                                    maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
                                )
                                onImageClick?.invoke(item.url, fallbackBmp)
                            }
                        }
                        Box(
                            modifier = Modifier
                                .size(72.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                .combinedClickable(
                                    onClick = { openImage() },
                                    onLongClick = { showImageMenu = true }
                                )
                        ) {
                            ImageActionMenu(
                                expanded = showImageMenu,
                                onDismiss = { showImageMenu = false },
                                item = item,
                                onOpen = { openImage() }
                            )
                            if (item.bitmap != null) {
                                Image(
                                    bitmap = item.bitmap.asImageBitmap(),
                                    contentDescription = "附件图片".loc,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize()
                                )
                            } else if (!item.url.isNullOrBlank()) {
                                val bubbleUrl = remember(item.url) {
                                    ApiClient.withImagePreview(item.url, ApiClient.IMAGE_PREVIEW_THUMB)
                                }
                                val bubbleKey = remember(bubbleUrl) { ApiClient.mediaCacheKey(bubbleUrl) }
                                val fallbackThumb by androidx.compose.runtime.produceState<android.graphics.Bitmap?>(
                                    initialValue = null,
                                    key1 = item.bytes
                                ) {
                                    val b = item.bytes
                                    value = if (b != null && b.isNotEmpty()) {
                                        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
                                            com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                                                bytes = b,
                                                maxDimension = 256
                                            )
                                        }
                                    } else {
                                        null
                                    }
                                }
                                SubcomposeAsyncImage(
                                    model = ImageRequest.Builder(context)
                                        .data(bubbleUrl)
                                        .diskCacheKey(bubbleKey)
                                        .memoryCacheKey(bubbleKey)
                                        .crossfade(fallbackThumb == null)
                                        .build(),
                                    contentDescription = "附件图片".loc,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize()
                                ) {
                                    when (painter.state) {
                                        is AsyncImagePainter.State.Success -> SubcomposeAsyncImageContent()
                                        else -> {
                                            val thumb = fallbackThumb
                                            if (thumb != null) {
                                                Image(
                                                    bitmap = thumb.asImageBitmap(),
                                                    contentDescription = "附件图片".loc,
                                                    contentScale = ContentScale.Crop,
                                                    modifier = Modifier.fillMaxSize()
                                                )
                                            }
                                        }
                                    }
                                }
                            } else if (item.bytes != null) {
                                SubcomposeAsyncImage(
                                    model = ImageRequest.Builder(context)
                                        .data(item.bytes)
                                        .size(256)
                                        .crossfade(true)
                                        .build(),
                                    contentDescription = "附件图片".loc,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize()
                                )
                            }
                        }
                    }
                }
            }

            // Files the user attached: the gateway appends an attachment block to the message text.
            val (userBodyText, attachedFiles) = remember(displayText) { AttachmentRules.parseBlock(displayText) }
            val isVoiceMessage = remember(userBodyText, attachedFiles, message.voiceChat) {
                message.voiceChat != null || VoiceTranscriptCleaner.isVoiceMessage(userBodyText, attachedFiles)
            }
            val isScheduledTaskMessage = !isVoiceMessage && (isScheduledTaskPrompt || message.isScheduledTask) && userBodyText.isNotBlank()

            if (attachedFiles.isNotEmpty() && !isVoiceMessage) {
                val attachedVideos = remember(attachedFiles) { attachedFiles.filter { isVideoFileName(it.name) } }
                val attachedDocs = remember(attachedFiles) { attachedFiles.filter { !isVideoFileName(it.name) } }
                if (attachedVideos.isNotEmpty()) {
                    var bubbleVideoPreview by remember { mutableStateOf<Pair<String, String>?>(null) }
                    bubbleVideoPreview?.let { (src, title) ->
                        VideoPreviewDialog(source = src, title = title, onDismiss = { bubbleVideoPreview = null })
                    }
                    Row(
                        modifier = Modifier.padding(bottom = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        val cardSize = if (attachedVideos.size == 1) 132.dp else 92.dp
                        attachedVideos.forEach { vf ->
                            val resolvedVideoUrl = urlResolver?.invoke(vf.path) ?: vf.path
                            Box(
                                modifier = Modifier
                                    .size(cardSize)
                                    .clip(RoundedCornerShape(16.dp))
                                    .background(Color(0xFF1E1E24))
                                    .border(0.8.dp, colors.border, RoundedCornerShape(16.dp))
                                    .clickable {
                                        if (resolvedVideoUrl.isNotBlank()) {
                                            bubbleVideoPreview = resolvedVideoUrl to vf.name
                                        } else {
                                            onPlanClick?.invoke(vf.path, vf.name)
                                        }
                                    },
                                contentAlignment = Alignment.Center
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .background(Color.Black.copy(alpha = 0.55f)),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = androidx.compose.material.icons.Icons.Default.PlayArrow,
                                        contentDescription = "预览视频".loc,
                                        tint = Color.White,
                                        modifier = Modifier.size(20.dp)
                                    )
                                }
                                Row(
                                    modifier = Modifier
                                        .align(Alignment.BottomStart)
                                        .fillMaxWidth()
                                        .background(Color.Black.copy(alpha = 0.60f))
                                        .padding(horizontal = 7.dp, vertical = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                                ) {
                                    Icon(
                                        imageVector = androidx.compose.material.icons.Icons.Default.Videocam,
                                        contentDescription = null,
                                        tint = Color.White,
                                        modifier = Modifier.size(11.dp)
                                    )
                                    Text(
                                        text = vf.sizeLabel,
                                        color = Color.White,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1
                                    )
                                }
                            }
                        }
                    }
                }
                if (attachedDocs.isNotEmpty()) {
                    Column(
                        modifier = Modifier.padding(bottom = 6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        horizontalAlignment = Alignment.End
                    ) {
                        attachedDocs.forEach { f ->
                            Row(
                                modifier = Modifier
                                    .widthIn(max = 280.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(colors.surface)
                                    .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                    .clickable(role = Role.Button) { onPlanClick?.invoke(f.path, f.name) }
                                    .padding(horizontal = 10.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                FileTypeBadge(f.name, 36.dp)
                                Column {
                                    Text(
                                        text = f.name,
                                        color = colors.textPrimary,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    val typeLabel = if (FileIconResolver.isWeChatChatArchive(f.name)) "微信聊天记录".loc else f.ext.uppercase()
                                    Text(
                                        text = "$typeLabel · ${f.sizeLabel}",
                                        color = colors.textMuted,
                                        fontSize = 11.sp
                                    )
                                }
                            }
                        }
                    }
                }
            }

            if (isVoiceMessage) {
                VoicePlanABubble(
                    bodyText = userBodyText,
                    voiceChat = message.voiceChat,
                    isLive = false,
                    bodyScale = bodyScale,
                    onCopy = { txt -> copyAll(txt) },
                    onUndo = if (onUndoClick != null) { { onUndoClick(message) } } else null
                )
            } else if (isScheduledTaskMessage) {
                var showContextMenu by remember { mutableStateOf(false) }
                var isScheduledExpanded by remember(message.id) { mutableStateOf(false) }
                val tapHaptic = rememberHaptic()
                val (userAnnotatedText, inlineContentMap) = remember(
                    userBodyText,
                    message.slashCommands,
                    colors.userBubbleText,
                    bodyScale
                ) {
                    SlashCommandTextRenderer.buildInlineText(
                        text = userBodyText,
                        mentions = message.slashCommands.orEmpty(),
                        iconColor = colors.userBubbleText.copy(alpha = 0.85f),
                        scale = bodyScale
                    )
                }

                Box(
                    modifier = Modifier
                        .shadow(
                            elevation = 1.5.dp,
                            shape = RoundedCornerShape(18.dp),
                            ambientColor = Color.Black.copy(alpha = 0.04f),
                            spotColor = Color.Black.copy(alpha = 0.10f)
                        )
                        .clip(RoundedCornerShape(18.dp))
                        .background(colors.userBubbleBg)
                        .then(
                            colors.userBubbleBorder?.let { borderColor ->
                                Modifier.border(0.6.dp, borderColor, RoundedCornerShape(18.dp))
                            } ?: Modifier
                        )
                        .animateContentSize()
                        .then(
                            if (!isScheduledExpanded) {
                                Modifier.combinedClickable(
                                    role = Role.Button,
                                    onClickLabel = "展开".loc,
                                    onLongClickLabel = "更多操作".loc,
                                    onClick = {
                                        focusManager.clearFocus()
                                        tapHaptic.light()
                                        isScheduledExpanded = true
                                    },
                                    onLongClick = {
                                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                        showContextMenu = true
                                    }
                                )
                            } else {
                                Modifier.pointerInput(Unit) {
                                    detectTapGestures(
                                        onTap = {
                                            focusManager.clearFocus()
                                            tapHaptic.light()
                                            isScheduledExpanded = false
                                        },
                                        onLongPress = {
                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            showContextMenu = true
                                        }
                                    )
                                }
                            }
                        )
                        .padding(horizontal = 14.dp, vertical = 10.dp)
                ) {
                    if (!isScheduledExpanded) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Alarm,
                                contentDescription = null,
                                tint = colors.userBubbleText,
                                modifier = Modifier.size((17f * bodyScale).dp)
                            )
                            Text(
                                text = "定时任务".loc,
                                color = colors.userBubbleText,
                                fontSize = (14f * bodyScale).sp,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    } else {
                        Column(
                            modifier = Modifier.widthIn(max = 320.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .combinedClickable(
                                        interactionSource = remember { MutableInteractionSource() },
                                        indication = null,
                                        role = Role.Button,
                                        onClickLabel = "收起".loc,
                                        onLongClickLabel = "更多操作".loc,
                                        onClick = {
                                            focusManager.clearFocus()
                                            tapHaptic.light()
                                            isScheduledExpanded = false
                                        },
                                        onLongClick = {
                                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                            showContextMenu = true
                                        }
                                    ),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Alarm,
                                    contentDescription = null,
                                    tint = colors.userBubbleText.copy(alpha = 0.85f),
                                    modifier = Modifier.size((15f * bodyScale).dp)
                                )
                                Text(
                                    text = "定时任务".loc,
                                    color = colors.userBubbleText.copy(alpha = 0.85f),
                                    fontSize = (12f * bodyScale).sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                            Text(
                                text = userAnnotatedText,
                                inlineContent = inlineContentMap,
                                color = colors.userBubbleText,
                                fontSize = (14.5f * bodyScale).sp,
                                lineHeight = (20f * bodyScale).sp,
                                modifier = Modifier.semantics {
                                    customActions = listOf(
                                        CustomAccessibilityAction("更多操作".loc) {
                                            showContextMenu = true
                                            true
                                        }
                                    )
                                }
                            )
                        }
                    }

                    DropdownMenu(
                        expanded = showContextMenu,
                        onDismissRequest = { showContextMenu = false },
                        containerColor = colors.surface
                    ) {
                        DropdownMenuItem(
                            text = { Text(if (isScheduledExpanded) "折叠提示词".loc else "展开提示词".loc) },
                            leadingIcon = {
                                Icon(
                                    if (isScheduledExpanded) Icons.Default.UnfoldLess else Icons.Default.UnfoldMore,
                                    contentDescription = null
                                )
                            },
                            onClick = {
                                showContextMenu = false
                                isScheduledExpanded = !isScheduledExpanded
                            }
                        )
                        DropdownMenuItem(
                            text = { Text("复制全文".loc) },
                            leadingIcon = { Icon(Icons.Default.ContentCopy, contentDescription = "复制全文".loc) },
                            onClick = {
                                showContextMenu = false
                                copyAll(userBodyText)
                            }
                        )
                        if (onExportMarkdownClick != null && userBodyText.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("导出MD".loc) },
                                leadingIcon = { Icon(Icons.Default.FileDownload, contentDescription = "导出MD".loc) },
                                onClick = {
                                    showContextMenu = false
                                    onExportMarkdownClick(userBodyText)
                                }
                            )
                        }
                        DropdownMenuItem(
                            text = { Text("分享长图".loc) },
                            leadingIcon = { Icon(Icons.Default.Share, contentDescription = "分享长图".loc) },
                            onClick = {
                                showContextMenu = false
                                shareCardRequest = ShareCardRequest(userBodyText, true, allUserImages, isScheduledTask = true)
                            }
                        )
                        if (onShareFromHereClick != null) {
                            DropdownMenuItem(
                                text = { Text("从此处分享对话".loc) },
                                leadingIcon = {
                                    Icon(
                                        Icons.Default.Link,
                                        contentDescription = "从此处分享对话".loc,
                                        tint = colors.accentIndigo
                                    )
                                },
                                onClick = {
                                    showContextMenu = false
                                    onShareFromHereClick(message)
                                }
                            )
                        }
                        if (onAskBtwClick != null && message.stepIndex != null) {
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            DropdownMenuItem(
                                text = { Text("旁路提问".loc) },
                                leadingIcon = { Icon(Icons.AutoMirrored.Outlined.LiveHelp, contentDescription = "旁路提问".loc) },
                                onClick = {
                                    showContextMenu = false
                                    onAskBtwClick(message.stepIndex, userBodyText)
                                }
                            )
                        }
                        if (onUndoClick != null) {
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            DropdownMenuItem(
                                text = { Text("撤回".loc) },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.Undo,
                                        contentDescription = "撤回".loc
                                    )
                                },
                                onClick = {
                                    showContextMenu = false
                                    onUndoClick(message)
                                }
                            )
                        }
                    }
                }
            } else if (userBodyText.isNotBlank() || !message.quotes.isNullOrEmpty()) {
                var showContextMenu by remember { mutableStateOf(false) }
                val messageQuotes = message.quotes.orEmpty()
                val isUserBubbleExport = LocalShareExport.current
                val longPromptMeta = remember(userBodyText) { LongUserPromptPolicy.analyze(userBodyText) }
                val isCollapsibleLongPrompt = !isUserBubbleExport && longPromptMeta.shouldCollapse
                var isLongPromptExpanded by remember(message.id) { mutableStateOf(false) }
                val userHaptic = rememberHaptic()
                val toggleLongPrompt: () -> Unit = {
                    focusManager.clearFocus()
                    userHaptic.light()
                    isLongPromptExpanded = !isLongPromptExpanded
                }
                val stickyTracker = LocalChatStickyCollapseTracker.current
                val stickyKey = remember(message.id) { "user_long_prompt_${message.id}" }
                val density = LocalDensity.current
                val currentLang = com.antigravity.mobile.ui.util.L10n.currentLang
                val stickyTitle = remember(longPromptMeta.stickyTitle, currentLang) {
                    longPromptMeta.stickyTitle.ifBlank { "长提示词".loc }
                }

                DisposableEffect(stickyTracker, stickyKey, isCollapsibleLongPrompt, isLongPromptExpanded) {
                    if (!isCollapsibleLongPrompt || !isLongPromptExpanded) {
                        stickyTracker?.remove(stickyKey)
                    }
                    onDispose { stickyTracker?.remove(stickyKey) }
                }

                // User Bubble: themed preset background, adaptive text, 18.dp continuous corner radius
                Box(
                    modifier = Modifier
                        .widthIn(max = 320.dp)
                        .shadow(
                            elevation = 1.5.dp,
                            shape = RoundedCornerShape(18.dp),
                            ambientColor = Color.Black.copy(alpha = 0.04f),
                            spotColor = Color.Black.copy(alpha = 0.10f)
                        )
                        .clip(RoundedCornerShape(18.dp))
                        .background(colors.userBubbleBg)
                        .then(
                            colors.userBubbleBorder?.let { borderColor ->
                                Modifier.border(0.6.dp, borderColor, RoundedCornerShape(18.dp))
                            } ?: Modifier
                        )
                        .then(
                            if (isCollapsibleLongPrompt) {
                                Modifier.animateContentSize(
                                    animationSpec = tween(durationMillis = 180, easing = FastOutSlowInEasing)
                                )
                            } else {
                                Modifier
                            }
                        )
                        .then(
                            if (isCollapsibleLongPrompt && isLongPromptExpanded && stickyTracker != null) {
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
                                        onCollapse = { isLongPromptExpanded = false }
                                    )
                                }
                            } else {
                                Modifier
                            }
                        )
                        .pointerInput(isCollapsibleLongPrompt) {
                            detectTapGestures(
                                onTap = {
                                    if (isCollapsibleLongPrompt) {
                                        toggleLongPrompt()
                                    } else {
                                        focusManager.clearFocus()
                                    }
                                },
                                onLongPress = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    showContextMenu = true
                                }
                            )
                        }
                        .then(
                            if (isCollapsibleLongPrompt) {
                                Modifier
                            } else {
                                Modifier.padding(horizontal = 14.dp, vertical = 10.dp)
                            }
                        )
                ) {
                    val displayedUserBodyText = remember(userBodyText, isCollapsibleLongPrompt, isLongPromptExpanded) {
                        if (isCollapsibleLongPrompt && !isLongPromptExpanded) {
                            LongUserPromptPolicy.collapsedPreviewText(userBodyText)
                        } else {
                            userBodyText
                        }
                    }
                    val (userAnnotatedText, inlineContentMap) = remember(
                        displayedUserBodyText,
                        message.slashCommands,
                        colors.userBubbleText,
                        bodyScale
                    ) {
                        SlashCommandTextRenderer.buildInlineText(
                            text = displayedUserBodyText,
                            mentions = message.slashCommands.orEmpty(),
                            iconColor = colors.userBubbleText.copy(alpha = 0.85f),
                            scale = bodyScale
                        )
                    }
                    val hasPlanClick = onPlanClick != null
                    val latestOnPlanClick by rememberUpdatedState(onPlanClick)
                    var userTextLayoutResult by remember { mutableStateOf<TextLayoutResult?>(null) }
                    val latestUserTextCallbacks by rememberUpdatedState(LocalTextInteractionCallbacks.current)
                    val userActionableLinks = remember(userAnnotatedText, hasPlanClick, isUserBubbleExport) {
                        if (isUserBubbleExport) {
                            emptyList()
                        } else {
                            extractActionableUserBubbleLinks(
                                annotatedString = userAnnotatedText,
                                hasPlanClick = hasPlanClick
                            )
                        }
                    }
                    var showUserLinkPickerDialog by remember(userActionableLinks) { mutableStateOf(false) }

                    fun openUserBubbleLink(link: RichTextAccessibleLink) {
                        if (link.isExternalWeb) {
                            val canonicalUrl = canonicalWebUrlString(link.url)
                            if (isExternalWebUrl(canonicalUrl) && isSafeExternalHttpUrl(canonicalUrl)) {
                                val onExternalTap = latestUserTextCallbacks.onExternalLinkTapped
                                if (onExternalTap != null) {
                                    userHaptic.light()
                                    onExternalTap(PendingExternalLinkAction(url = canonicalUrl, label = null))
                                } else {
                                    try {
                                        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(canonicalUrl)).apply {
                                            flags = Intent.FLAG_ACTIVITY_NEW_TASK
                                        }
                                        context.startActivity(intent)
                                    } catch (_: Exception) {}
                                }
                            } else if (isSafeExternalHttpUrl(canonicalUrl)) {
                                try {
                                    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(canonicalUrl)).apply {
                                        flags = Intent.FLAG_ACTIVITY_NEW_TASK
                                    }
                                    context.startActivity(intent)
                                } catch (_: Exception) {}
                            }
                        } else {
                            latestOnPlanClick?.invoke(link.url, link.decodedTitle)
                        }
                    }

                    val userTextLinkModifier = if (userActionableLinks.isNotEmpty()) {
                        Modifier.pointerInput(userAnnotatedText, hasPlanClick, isCollapsibleLongPrompt) {
                            detectTapGestures(
                                onTap = { pos ->
                                    val layout = userTextLayoutResult
                                    if (layout != null) {
                                        val offset = layout.getOffsetForPosition(pos)
                                        val tappedLink = resolveUserBubbleLinkAtOffset(
                                            annotatedString = userAnnotatedText,
                                            offset = offset,
                                            hasPlanClick = latestOnPlanClick != null
                                        )
                                        if (tappedLink != null) {
                                            openUserBubbleLink(tappedLink)
                                            return@detectTapGestures
                                        }
                                    }
                                    if (isCollapsibleLongPrompt) {
                                        toggleLongPrompt()
                                    } else {
                                        focusManager.clearFocus()
                                    }
                                },
                                onLongPress = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    showContextMenu = true
                                }
                            )
                        }
                    } else {
                        Modifier
                    }

                    val openUserContextMenu: () -> Unit = { showContextMenu = true }
                    val userMenuActionModifier = if (isUserBubbleExport) {
                        Modifier
                    } else {
                        Modifier.semantics {
                            customActions = listOf(
                                CustomAccessibilityAction("更多操作".loc) {
                                    openUserContextMenu()
                                    true
                                }
                            )
                        }
                    }
                    val userTextSemanticsModifier = if (isUserBubbleExport) {
                        Modifier
                    } else {
                        val menuLabel = "更多操作".loc
                        val openPrefix = if (userActionableLinks.isNotEmpty()) "打开".loc else ""
                        val openLinkLabel = if (userActionableLinks.isNotEmpty()) "打开链接".loc else ""
                        val linkActionEntries = if (userActionableLinks.size > 1) {
                            buildAccessibleLinkCustomActionEntries(
                                links = userActionableLinks,
                                openPrefix = openPrefix,
                                fallbackOpenLinkLabel = openLinkLabel,
                                reservedLabels = setOf(menuLabel)
                            )
                        } else {
                            emptyList()
                        }
                        Modifier.semantics {
                            if (userActionableLinks.size == 1) {
                                val singleLink = userActionableLinks[0]
                                onClick(
                                    label = formatRichTextLinkActionLabel(
                                        openPrefix = openPrefix,
                                        fallbackOpenLinkLabel = openLinkLabel,
                                        displayLabel = singleLink.displayLabel
                                    )
                                ) {
                                    openUserBubbleLink(singleLink)
                                    true
                                }
                            } else if (userActionableLinks.size > 1) {
                                onClick(label = openLinkLabel) {
                                    showUserLinkPickerDialog = true
                                    true
                                }
                            }
                            customActions = buildList {
                                linkActionEntries.forEach { entry ->
                                    add(
                                        CustomAccessibilityAction(entry.label) {
                                            openUserBubbleLink(entry.link)
                                            true
                                        }
                                    )
                                }
                                add(
                                    CustomAccessibilityAction(menuLabel) {
                                        openUserContextMenu()
                                        true
                                    }
                                )
                            }
                        }
                    }
                    if (isCollapsibleLongPrompt) {
                        Column(modifier = Modifier.fillMaxWidth()) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(
                                        start = 14.dp,
                                        end = 14.dp,
                                        top = 10.dp,
                                        bottom = if (isLongPromptExpanded) 10.dp else 4.dp
                                    ),
                                verticalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                if (messageQuotes.isNotEmpty()) {
                                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                        messageQuotes.forEach { q ->
                                            UserBubbleQuotedTextCard(
                                                quote = q,
                                                textColor = colors.userBubbleText,
                                                bodyScale = bodyScale,
                                                onOpenMessageMenu = openUserContextMenu
                                            )
                                        }
                                    }
                                }
                                if (userBodyText.isNotBlank()) {
                                    if (isLongPromptExpanded) {
                                        Text(
                                            text = userAnnotatedText,
                                            inlineContent = inlineContentMap,
                                            color = colors.userBubbleText,
                                            fontSize = (15.5f * bodyScale).sp,
                                            lineHeight = (21f * bodyScale).sp,
                                            onTextLayout = { userTextLayoutResult = it },
                                            modifier = userTextLinkModifier.then(userTextSemanticsModifier)
                                        )
                                    } else {
                                        // 折叠态仅排版 O(1) 截断预览 + maxLines 限流，避免超长文本全量排版卡顿
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .heightIn(max = (136f * bodyScale).dp)
                                                .clipToBounds()
                                        ) {
                                            Text(
                                                text = userAnnotatedText,
                                                inlineContent = inlineContentMap,
                                                color = colors.userBubbleText,
                                                fontSize = (15.5f * bodyScale).sp,
                                                lineHeight = (21f * bodyScale).sp,
                                                maxLines = 9,
                                                onTextLayout = { userTextLayoutResult = it },
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .then(userTextLinkModifier)
                                                    .then(userTextSemanticsModifier)
                                            )
                                            Box(
                                                modifier = Modifier
                                                    .align(Alignment.BottomCenter)
                                                    .fillMaxWidth()
                                                    .height((44f * bodyScale).dp)
                                                    .background(
                                                        Brush.verticalGradient(
                                                            0.0f to Color.Transparent,
                                                            0.58f to colors.userBubbleBg.copy(alpha = 0.72f),
                                                            1.0f to colors.userBubbleBg
                                                        )
                                                    )
                                            )
                                        }
                                    }
                                }
                            }

                            HorizontalDivider(
                                modifier = Modifier.padding(horizontal = 14.dp),
                                thickness = 0.5.dp,
                                color = colors.userBubbleText.copy(alpha = 0.16f)
                            )

                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .then(userMenuActionModifier)
                                    .clickable(role = Role.Button) {
                                        toggleLongPrompt()
                                    }
                                    .padding(horizontal = 14.dp, vertical = 8.5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Text(
                                    text = "%1\$d 行 · %2\$s 字".loc(
                                        longPromptMeta.lineCount,
                                        longPromptMeta.formattedCharCount
                                    ),
                                    color = colors.userBubbleText.copy(alpha = 0.76f),
                                    fontSize = (11.5f * bodyScale).sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Row(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .background(colors.userBubbleText.copy(alpha = 0.18f))
                                        .padding(horizontal = 9.dp, vertical = 3.5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    Text(
                                        text = if (isLongPromptExpanded) "收起".loc else "展开全文".loc,
                                        color = colors.userBubbleText,
                                        fontSize = (12f * bodyScale).sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1
                                    )
                                    Icon(
                                        imageVector = if (isLongPromptExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                                        contentDescription = null,
                                        tint = colors.userBubbleText,
                                        modifier = Modifier.size((14f * bodyScale).dp)
                                    )
                                }
                            }
                        }
                    } else {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            if (messageQuotes.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    messageQuotes.forEach { q ->
                                        UserBubbleQuotedTextCard(
                                            quote = q,
                                            textColor = colors.userBubbleText,
                                            bodyScale = bodyScale,
                                            onOpenMessageMenu = openUserContextMenu
                                        )
                                    }
                                }
                            }
                            if (userBodyText.isNotBlank()) {
                                Text(
                                    text = userAnnotatedText,
                                    inlineContent = inlineContentMap,
                                    color = colors.userBubbleText,
                                    fontSize = (15.5f * bodyScale).sp,
                                    lineHeight = (21f * bodyScale).sp,
                                    onTextLayout = { userTextLayoutResult = it },
                                    modifier = userTextLinkModifier.then(userTextSemanticsModifier)
                                )
                            }
                        }
                    }

                    if (showUserLinkPickerDialog && userActionableLinks.size > 1) {
                        AccessibleLinkPickerDialog(
                            links = userActionableLinks,
                            colors = colors,
                            onSelect = { openUserBubbleLink(it) },
                            onDismiss = { showUserLinkPickerDialog = false }
                        )
                    }

                    DropdownMenu(
                        expanded = showContextMenu,
                        onDismissRequest = { showContextMenu = false },
                        containerColor = colors.surface
                    ) {
                        if (isCollapsibleLongPrompt) {
                            DropdownMenuItem(
                                text = { Text(if (isLongPromptExpanded) "折叠提示词".loc else "展开提示词".loc) },
                                leadingIcon = {
                                    Icon(
                                        if (isLongPromptExpanded) Icons.Default.UnfoldLess else Icons.Default.UnfoldMore,
                                        contentDescription = null
                                    )
                                },
                                onClick = {
                                    showContextMenu = false
                                    isLongPromptExpanded = !isLongPromptExpanded
                                }
                            )
                        }
                        if (userBodyText.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("选择文本".loc) },
                                leadingIcon = { Icon(Icons.Default.SelectAll, contentDescription = "选择文本".loc) },
                                onClick = {
                                    showContextMenu = false
                                    textSelectionRequest = BubbleTextSelectionRequest(
                                        content = userBodyText,
                                        markdownContent = null,
                                        stepIndex = message.effectiveStepIndex,
                                        canQuote = onQuoteClick != null,
                                        canSideQuestion = onSideQuestionQuoteClick != null && message.effectiveStepIndex != null
                                    )
                                }
                            )
                            DropdownMenuItem(
                                text = { Text("复制全文".loc) },
                                leadingIcon = { Icon(Icons.Default.ContentCopy, contentDescription = "复制全文".loc) },
                                onClick = {
                                    showContextMenu = false
                                    copyAll(userBodyText)
                                }
                            )
                        }
                        if (onExportMarkdownClick != null && userBodyText.isNotBlank()) {
                            DropdownMenuItem(
                                text = { Text("导出MD".loc) },
                                leadingIcon = { Icon(Icons.Default.FileDownload, contentDescription = "导出MD".loc) },
                                onClick = {
                                    showContextMenu = false
                                    onExportMarkdownClick(userBodyText)
                                }
                            )
                        }
                        DropdownMenuItem(
                            text = { Text("分享长图".loc) },
                            leadingIcon = { Icon(Icons.Default.Share, contentDescription = "分享长图".loc) },
                            onClick = {
                                showContextMenu = false
                                shareCardRequest = ShareCardRequest(userBodyText, true, allUserImages)
                            }
                        )
                        if (onShareFromHereClick != null) {
                            DropdownMenuItem(
                                text = { Text("从此处分享对话".loc) },
                                leadingIcon = {
                                    Icon(
                                        Icons.Default.Link,
                                        contentDescription = "从此处分享对话".loc,
                                        tint = colors.accentIndigo
                                    )
                                },
                                onClick = {
                                    showContextMenu = false
                                    onShareFromHereClick(message)
                                }
                            )
                        }
                        if (onAskBtwClick != null && message.stepIndex != null) {
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            DropdownMenuItem(
                                text = { Text("旁路提问".loc) },
                                leadingIcon = { Icon(Icons.AutoMirrored.Outlined.LiveHelp, contentDescription = "旁路提问".loc) },
                                onClick = {
                                    showContextMenu = false
                                    onAskBtwClick(message.stepIndex, userBodyText)
                                }
                            )
                        }
                        // 当前 Antigravity 不支持撤回接口时，调用方传 null，菜单里就不显示这一项
                        if (onUndoClick != null) {
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            DropdownMenuItem(
                                text = { Text("撤回".loc) },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.Undo,
                                        contentDescription = "撤回".loc
                                    )
                                },
                                onClick = {
                                    showContextMenu = false
                                    onUndoClick(message)
                                }
                            )
                        }
                    }
                }
            }
                }
            }
        } else {
            val hasArtifacts = !message.artifacts.isNullOrEmpty()
            val standaloneAgentImages = remember(message.imageUrls, displayText, urlResolver) {
                val raw = message.imageUrls?.filter { it.isNotBlank() && FileIconResolver.isImage(it) }.orEmpty()
                if (raw.isEmpty()) emptyList()
                else raw.filter { u ->
                    val fname = u.substringAfterLast('/').substringBefore('?')
                    !displayText.contains(u) && (fname.isBlank() || !displayText.contains(fname))
                }.map { u -> ImageViewerItem(url = urlResolver?.invoke(u) ?: u) }
            }
            if (displayText.isNotBlank() || hasArtifacts || standaloneAgentImages.isNotEmpty()) {
                val effectiveAgentText = displayText

                // Agent Bubble: Card background, textPrimary, 18.dp radius with subtle soft shadow
                // 非流式状态下：长按文字直接原位选字；长按气泡边缘或文字行尾空白处弹出菜单（菜单内仍保留「选择文本」兜底）
                var showAgentMenu by remember { mutableStateOf(false) }
                val hasAgentMenu = hasAgentBubbleContextMenu(displayText) && !LocalShareExport.current
                val allowDirectSelection = !isStreaming && !LocalShareExport.current
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .shadow(
                            elevation = 1.5.dp,
                            shape = RoundedCornerShape(18.dp),
                            ambientColor = Color.Black.copy(alpha = 0.04f),
                            spotColor = Color.Black.copy(alpha = 0.08f)
                        )
                        .clip(RoundedCornerShape(18.dp))
                        .background(colors.agentBubbleBg)
                        .border(0.5.dp, colors.border, RoundedCornerShape(18.dp))
                        .pointerInput(hasAgentMenu) {
                            detectTapGestures(
                                onTap = { focusManager.clearFocus() },
                                onLongPress = if (hasAgentMenu) {
                                    {
                                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                        showAgentMenu = true
                                    }
                                } else {
                                    null
                                }
                            )
                        }
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (displayText.isNotBlank()) {
                        val detailsOwnerId = "${LocalCurrentCascadeId.current.orEmpty()}|${message.id}"
                        CompositionLocalProvider(LocalMarkdownDetailsOwnerId provides detailsOwnerId) {
                            if (allowDirectSelection) {
                                val effectiveStepIdx = message.effectiveStepIndex
                                val bubbleSideQuestionSelection = remember(onSideQuestionQuoteClick, effectiveStepIdx) {
                                    if (onSideQuestionQuoteClick != null && effectiveStepIdx != null) {
                                        { snippet: String -> onSideQuestionQuoteClick(effectiveStepIdx, snippet) }
                                    } else null
                                }
                                BlankLongPressHost(onBlankLongPress = {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    showAgentMenu = true
                                }) {
                                    MarkdownContentView(
                                        content = effectiveAgentText,
                                        onPlanClick = onPlanClick,
                                        urlResolver = urlResolver,
                                        onImageClick = { url -> onImageClick?.invoke(url, null) },
                                        selectable = true,
                                        onLongPress = null,
                                        isStreaming = isStreaming,
                                        onQuoteSelection = onQuoteClick,
                                        onSideQuestionSelection = bubbleSideQuestionSelection,
                                        onOpenMessageMenu = { showAgentMenu = true }
                                    )
                                }
                            } else {
                                MarkdownContentView(
                                    content = effectiveAgentText,
                                    onPlanClick = onPlanClick,
                                    urlResolver = urlResolver,
                                    onImageClick = { url -> onImageClick?.invoke(url, null) },
                                    selectable = false,
                                    onLongPress = { showAgentMenu = true },
                                    isStreaming = isStreaming,
                                    onOpenMessageMenu = { showAgentMenu = true }
                                )
                            }
                        }
                        if (!isStreaming) {
                            InlineGitHubPRPillsSection(
                                content = displayText,
                                onOpenPR = { prUrl -> onPlanClick?.invoke(prUrl, "Pull Request") }
                            )
                        }
                    }

                    if (standaloneAgentImages.isNotEmpty()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            standaloneAgentImages.forEachIndexed { idx, imgItem ->
                                val rawUrl = imgItem.url.orEmpty()
                                val previewUrl = remember(rawUrl) {
                                    ApiClient.withImagePreview(rawUrl, ApiClient.IMAGE_PREVIEW_THUMB)
                                }
                                val cacheKey = remember(previewUrl) { ApiClient.mediaCacheKey(previewUrl) }
                                val imageRequest = remember(context, previewUrl, cacheKey) {
                                    ImageRequest.Builder(context)
                                        .data(previewUrl)
                                        .diskCacheKey(cacheKey)
                                        .memoryCacheKey(cacheKey)
                                        .crossfade(true)
                                        .build()
                                }
                                Box(
                                    modifier = Modifier
                                        .size(width = 148.dp, height = 112.dp)
                                        .clip(RoundedCornerShape(12.dp))
                                        .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                        .clickable {
                                            if (onImageGroupClick != null) {
                                                onImageGroupClick(standaloneAgentImages, idx)
                                            } else {
                                                onImageClick?.invoke(imgItem.url, null)
                                            }
                                        }
                                ) {
                                    SubcomposeAsyncImage(
                                        model = imageRequest,
                                        contentDescription = "Agent 图片".loc,
                                        contentScale = ContentScale.Crop,
                                        modifier = Modifier.fillMaxSize()
                                    )
                                }
                            }
                        }
                    }

                    DropdownMenu(
                        expanded = showAgentMenu,
                        onDismissRequest = { showAgentMenu = false },
                        containerColor = colors.surface
                    ) {
                        if (displayText.isNotBlank()) {
                            if (onInsertToParentClick != null || onPromoteToStandaloneClick != null) {
                                if (onInsertToParentClick != null) {
                                    DropdownMenuItem(
                                        text = { Text("插入主对话".loc) },
                                        leadingIcon = {
                                            val isRtlInsert = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
                                            Icon(
                                                if (isRtlInsert) Icons.Default.SubdirectoryArrowRight else Icons.Default.SubdirectoryArrowLeft,
                                                contentDescription = "插入主对话".loc
                                            )
                                        },
                                        onClick = {
                                            showAgentMenu = false
                                            val plain = MarkdownPlainText.convert(effectiveAgentText)
                                            onInsertToParentClick(plain.ifEmpty { effectiveAgentText })
                                        }
                                    )
                                }
                                if (onPromoteToStandaloneClick != null) {
                                    DropdownMenuItem(
                                        text = { Text(if (isPromotingSideQuestion) "转换中…".loc else "转为独立对话".loc) },
                                        leadingIcon = {
                                            Icon(
                                                Icons.AutoMirrored.Filled.OpenInNew,
                                                contentDescription = "转为独立对话".loc
                                            )
                                        },
                                        enabled = !isPromoteDisabled,
                                        onClick = {
                                            showAgentMenu = false
                                            onPromoteToStandaloneClick()
                                        }
                                    )
                                }
                                HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            }
                            val hasGroup1 = onNarrateClick != null
                            val hasGroup2 = onForkClick != null || onAskBtwClick != null

                            if (hasGroup1) {
                                DropdownMenuItem(
                                    text = { Text("语音播报".loc) },
                                    leadingIcon = { Icon(Icons.AutoMirrored.Filled.VolumeUp, contentDescription = "语音播报".loc) },
                                    onClick = {
                                        showAgentMenu = false
                                        val plain = MarkdownPlainText.convert(effectiveAgentText)
                                        onNarrateClick?.invoke(plain.ifEmpty { effectiveAgentText })
                                    }
                                )
                                HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            }

                            if (hasGroup2) {
                                if (onForkClick != null) {
                                    DropdownMenuItem(
                                        text = { Text("分叉会话".loc) },
                                        leadingIcon = { Icon(Icons.AutoMirrored.Filled.CallSplit, contentDescription = "分叉会话".loc) },
                                        onClick = {
                                            showAgentMenu = false
                                            onForkClick(message)
                                        }
                                    )
                                }
                                if (onAskBtwClick != null) {
                                    DropdownMenuItem(
                                        text = { Text("旁路提问".loc) },
                                        leadingIcon = { Icon(Icons.AutoMirrored.Outlined.LiveHelp, contentDescription = "旁路提问".loc) },
                                        onClick = {
                                            showAgentMenu = false
                                            val plain = MarkdownPlainText.convert(effectiveAgentText)
                                            onAskBtwClick(message.stepIndex, plain.ifEmpty { effectiveAgentText })
                                        }
                                    )
                                }
                                HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            }

                            DropdownMenuItem(
                                text = { Text("选择文本".loc) },
                                leadingIcon = { Icon(Icons.Default.SelectAll, contentDescription = "选择文本".loc) },
                                onClick = {
                                    showAgentMenu = false
                                    val plain = MarkdownPlainText.convert(effectiveAgentText)
                                    textSelectionRequest = BubbleTextSelectionRequest(
                                        content = plain.ifEmpty { effectiveAgentText },
                                        markdownContent = effectiveAgentText,
                                        stepIndex = message.effectiveStepIndex,
                                        canQuote = onQuoteClick != null,
                                        canSideQuestion = onSideQuestionQuoteClick != null && message.effectiveStepIndex != null
                                    )
                                }
                            )
                            DropdownMenuItem(
                                text = { Text("复制全文".loc) },
                                leadingIcon = { Icon(Icons.Default.ContentCopy, contentDescription = "复制全文".loc) },
                                onClick = {
                                    showAgentMenu = false
                                    val plain = MarkdownPlainText.convert(effectiveAgentText)
                                    copyAll(plain.ifEmpty { effectiveAgentText })
                                }
                            )
                            if (onExportMarkdownClick != null) {
                                DropdownMenuItem(
                                    text = { Text("导出MD".loc) },
                                    leadingIcon = { Icon(Icons.Default.FileDownload, contentDescription = "导出MD".loc) },
                                    onClick = {
                                        showAgentMenu = false
                                        onExportMarkdownClick(effectiveAgentText)
                                    }
                                )
                            }
                            DropdownMenuItem(
                                text = { Text("分享长图".loc) },
                                leadingIcon = { Icon(Icons.Default.Share, contentDescription = "分享长图".loc) },
                                onClick = {
                                    showAgentMenu = false
                                    shareCardRequest = ShareCardRequest(effectiveAgentText, false, emptyList())
                                }
                            )
                        }
                    }

                    if (hasArtifacts) {
                        val artifactMenuModifier = if (hasAgentMenu) {
                            val artifactMenuLabel = "更多操作".loc
                            Modifier.semantics {
                                customActions = listOf(
                                    CustomAccessibilityAction(artifactMenuLabel) {
                                        showAgentMenu = true
                                        true
                                    }
                                )
                            }
                        } else {
                            Modifier
                        }
                        message.artifacts!!.forEach { artifact ->
                            ArtifactPreviewCard(
                                artifact = artifact,
                                onClick = {
                                    onPlanClick?.invoke(artifact.uri, artifact.title)
                                },
                                modifier = artifactMenuModifier
                            )
                        }
                    }

                    if ((onInsertToParentClick != null || onPromoteToStandaloneClick != null) && displayText.isNotBlank()) {
                        val promoteHaptic = rememberHaptic()
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (onInsertToParentClick != null) {
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.10f))
                                        .clickable {
                                            val plain = MarkdownPlainText.convert(effectiveAgentText)
                                            onInsertToParentClick(plain.ifEmpty { effectiveAgentText })
                                        }
                                        .padding(horizontal = 10.dp, vertical = 5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    val isRtlInsertBtn = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
                                    Icon(
                                        imageVector = if (isRtlInsertBtn) Icons.Default.SubdirectoryArrowRight else Icons.Default.SubdirectoryArrowLeft,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(13.dp)
                                    )
                                    Text(
                                        text = "插入主对话".loc,
                                        color = colors.accentIndigo,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                            if (onPromoteToStandaloneClick != null) {
                                Row(
                                    modifier = Modifier
                                        .alpha(if (isPromoteDisabled) 0.45f else 1f)
                                        .clip(RoundedCornerShape(999.dp))
                                        .background(colors.accentIndigo)
                                        .clickable(enabled = !isPromoteDisabled) {
                                            promoteHaptic.medium()
                                            onPromoteToStandaloneClick()
                                        }
                                        .padding(horizontal = 10.dp, vertical = 5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    if (isPromotingSideQuestion) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(11.dp),
                                            strokeWidth = 1.6.dp,
                                            color = Color.White
                                        )
                                    } else {
                                        Icon(
                                            imageVector = Icons.AutoMirrored.Filled.OpenInNew,
                                            contentDescription = null,
                                            tint = Color.White,
                                            modifier = Modifier.size(12.dp)
                                        )
                                    }
                                    Text(
                                        text = if (isPromotingSideQuestion) "转换中…".loc else "转为独立对话".loc,
                                        color = Color.White,
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * Interactive card for Markdown documents & artifacts in chat messages.
 */
@Composable
fun ArtifactPreviewCard(
    artifact: ArtifactItem,
    onClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val contentTranslateActive = AIAssistCache.isStepDetailTranslateActive(aiAssistStatus)
    val currentCascadeId = LocalCurrentCascadeId.current
    val isVideo = com.antigravity.mobile.data.service.FileIconResolver.isVideo(artifact.title) ||
        com.antigravity.mobile.data.service.FileIconResolver.isVideo(artifact.uri)

    val rawTitle = artifact.title.trim()
    val rawSummary = artifact.summary?.trim().orEmpty()
    var translatedTitle by remember(artifact.uri, rawTitle, contentTranslateActive) {
        mutableStateOf(
            if (contentTranslateActive && rawTitle.isNotEmpty()) {
                AIAssistCache.cachedStepDetailTranslation("artifact", rawTitle)
            } else null
        )
    }
    var translatedSummary by remember(artifact.uri, rawSummary, contentTranslateActive) {
        mutableStateOf(
            if (contentTranslateActive && rawSummary.isNotEmpty()) {
                AIAssistCache.cachedStepDetailTranslation("artifact", rawSummary)
            } else null
        )
    }

    LaunchedEffect(artifact.uri, rawTitle, rawSummary, contentTranslateActive, currentCascadeId) {
        if (!contentTranslateActive) return@LaunchedEffect
        val reqItems = buildList {
            if (rawTitle.isNotEmpty() && AIAssistCache.needsStepDetailTranslation(rawTitle)) {
                add(AIAssistTranslateItem(id = "title", kind = "artifact", text = rawTitle))
            }
            if (rawSummary.isNotEmpty() && AIAssistCache.needsStepDetailTranslation(rawSummary)) {
                add(AIAssistTranslateItem(id = "summary", kind = "artifact", text = rawSummary))
            }
        }
        if (reqItems.isEmpty()) return@LaunchedEffect
        val map = AIAssistCache.translateStepDetailsOnDemand(
            items = reqItems,
            sourceModule = "android.artifact_card",
            cascadeId = currentCascadeId
        )
        map["title"]?.takeIf { it.isNotBlank() }?.let { translatedTitle = it }
        map["summary"]?.takeIf { it.isNotBlank() }?.let { translatedSummary = it }
    }

    val resolvedTitle = when {
        rawTitle.isEmpty() -> if (isVideo) "MP4 视频".loc else "文档详情".loc
        contentTranslateActive -> translatedTitle ?: AIAssistCache.cachedStepDetailTranslation("artifact", rawTitle) ?: rawTitle
        else -> rawTitle
    }
    val resolvedSummary = when {
        rawSummary.isEmpty() -> null
        contentTranslateActive -> translatedSummary ?: AIAssistCache.cachedStepDetailTranslation("artifact", rawSummary) ?: rawSummary
        else -> rawSummary
    }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.85f))
            .border(0.8.dp, colors.border.copy(alpha = 0.5f), RoundedCornerShape(12.dp))
            .clickable(role = Role.Button) {
                haptic.medium()
                onClick()
            }
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        // Document icon + title
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = if (isVideo) "🎬" else "📄",
                fontSize = 15.sp
            )
            Text(
                text = resolvedTitle,
                color = colors.textPrimary,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (isVideo) {
                Surface(
                    shape = RoundedCornerShape(4.dp),
                    color = colors.accentIndigo.copy(alpha = 0.15f)
                ) {
                    Text(
                        text = "MP4 视频".loc,
                        color = colors.accentIndigo,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                    )
                }
            }
        }

        // Summary text if present
        if (!resolvedSummary.isNullOrBlank()) {
            Text(
                text = resolvedSummary,
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                lineHeight = 17.5.sp
            )
        }
    }
}

/**
 * Native Markdown renderer for chat bubbles delegating to full-fidelity MarkdownContentView.
 */
@Composable
fun SimpleMarkdownContent(
    text: String,
    modifier: Modifier = Modifier,
    onPlanClick: ((uri: String, title: String) -> Unit)? = null,
    urlResolver: ((String) -> String)? = null,
    onImageClick: ((url: String) -> Unit)? = null
) {
    MarkdownContentView(
        content = text,
        modifier = modifier,
        onPlanClick = onPlanClick,
        urlResolver = urlResolver,
        onImageClick = onImageClick
    )
}


internal fun hasAgentBubbleContextMenu(displayText: String): Boolean {
    return displayText.isNotBlank()
}

private fun resolveUserWebUrlAnnotation(
    annotatedString: AnnotatedString,
    ann: AnnotatedString.Range<String>
): RichTextAccessibleLink? {
    val canonicalUrl = canonicalWebUrlString(ann.item.trim())
    if (!isSafeExternalHttpUrl(canonicalUrl)) return null
    val labelText = annotatedString.text
        .substring(ann.start.coerceIn(0, annotatedString.length), ann.end.coerceIn(0, annotatedString.length))
        .trim()
        .ifEmpty { extractDisplayHost(canonicalUrl) }
    return RichTextAccessibleLink(
        url = canonicalUrl,
        label = null,
        decodedTitle = labelText,
        displayLabel = labelText,
        isExternalWeb = true,
        start = ann.start,
        end = ann.end
    )
}

private fun resolveUserSkillDefAnnotation(
    ann: AnnotatedString.Range<String>
): RichTextAccessibleLink? {
    val parts = ann.item.split("\n", limit = 2)
    val defPath = parts.getOrNull(0).orEmpty().trim()
    val skillName = parts.getOrNull(1).orEmpty().ifBlank { "SKILL.md" }
    if (defPath.isBlank()) return null
    val title = "$skillName · SKILL.md"
    return RichTextAccessibleLink(
        url = defPath,
        label = title,
        decodedTitle = title,
        displayLabel = title,
        isExternalWeb = false,
        start = ann.start,
        end = ann.end
    )
}

internal fun resolveUserBubbleLinkAtOffset(
    annotatedString: AnnotatedString,
    offset: Int,
    hasPlanClick: Boolean
): RichTextAccessibleLink? {
    if (annotatedString.isEmpty()) return null
    val safeOffset = offset.coerceIn(0, annotatedString.length)
    annotatedString.getStringAnnotations(
        tag = SlashCommandTextRenderer.WEB_URL_ANNOTATION_TAG,
        start = safeOffset,
        end = safeOffset
    ).firstOrNull()?.let { ann ->
        resolveUserWebUrlAnnotation(annotatedString, ann)?.let { return it }
    }
    if (hasPlanClick) {
        annotatedString.getStringAnnotations(
            tag = SlashCommandTextRenderer.SKILL_DEF_ANNOTATION_TAG,
            start = safeOffset,
            end = safeOffset
        ).firstOrNull()?.let { ann ->
            resolveUserSkillDefAnnotation(ann)?.let { return it }
        }
    }
    return null
}

internal fun extractActionableUserBubbleLinks(
    annotatedString: AnnotatedString,
    hasPlanClick: Boolean
): List<RichTextAccessibleLink> {
    if (annotatedString.isEmpty()) return emptyList()
    val candidates = ArrayList<RichTextAccessibleLink>()

    annotatedString.getStringAnnotations(
        tag = SlashCommandTextRenderer.WEB_URL_ANNOTATION_TAG,
        start = 0,
        end = annotatedString.length
    ).forEach { ann ->
        resolveUserWebUrlAnnotation(annotatedString, ann)?.let { candidates.add(it) }
    }

    if (hasPlanClick) {
        annotatedString.getStringAnnotations(
            tag = SlashCommandTextRenderer.SKILL_DEF_ANNOTATION_TAG,
            start = 0,
            end = annotatedString.length
        ).forEach { ann ->
            resolveUserSkillDefAnnotation(ann)?.let { candidates.add(it) }
        }
    }

    if (candidates.size <= 1) return candidates
    val seen = HashSet<String>(candidates.size)
    return candidates
        .sortedBy { it.start }
        .filter { seen.add(it.url) }
}

private data class ShareCardRequest(
    val content: String,
    val isUser: Boolean,
    val images: List<ImageViewerItem>,
    val isScheduledTask: Boolean = false
)

/**
 * 清洗语音交互中的协议标签（<talker_agent_context>、<voice_instructions> 等）、时间戳与说明性文本，
 * 仅提取纯净的用户与智能体多轮语音对话。
 */
object VoiceTranscriptCleaner {
    private val instructionsBlockRegex = Regex(
        """<(?:voice_instructions|instructions)>[\s\S]*?(?:</(?:voice_instructions|instructions)>|(?=<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>)|$)""",
        RegexOption.IGNORE_CASE
    )
    private val contextBlockRegex = Regex(
        """<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>([\s\S]*?)(?:</(?:talker_agent_context|voice_call_context|voice_barge_in_context)>|$)""",
        RegexOption.IGNORE_CASE
    )
    private val tagRegex = Regex(
        """</?(?:voice_instructions|instructions|talker_agent_context|voice_call_context|voice_barge_in_context)>""",
        RegexOption.IGNORE_CASE
    )
    private val timestampRegex = Regex(
        """^\[\d{4}[-/]\d{2}[-/]\d{2}[ T][^\]]+\]\s*|^\[\d{2}:\d{2}(?::\d{2})?\]\s*"""
    )
    private val roleRegex = Regex(
        """^(user|human|me|用户|我|talker|voice|agent|assistant|ai|智能体|助手|语音)\s*[:：]\s*""",
        RegexOption.IGNORE_CASE
    )

    fun isCJK(codePoint: Int): Boolean {
        return (codePoint in 0x4E00..0x9FFF) ||
               (codePoint in 0x3400..0x4DBF) ||
               (codePoint in 0x3040..0x309F) ||
               (codePoint in 0x30A0..0x30FF) ||
               (codePoint in 0xAC00..0xD7AF) ||
               (codePoint in 0x3000..0x303F) ||
               (codePoint in 0xFF01..0xFF60)
    }

    /**
     * 规范化中日韩（CJK）语音识别转文字的字间空格。
     * 语音听写流式吐字时经常在汉字/假名间携带临时空格（如 "我 想 问 一 下" -> "我想问一下"），
     * 本方法剔除 CJK 字符以及全角标点之间的冗余空格，同时完整保留英文单词及数字间的正常空格。
     */
    fun normalizeCJKSpacing(text: String): String {
        if (text.isEmpty()) return text
        val sb = StringBuilder(text.length)
        var i = 0
        val n = text.length
        while (i < n) {
            val c = text[i]
            if (c.isWhitespace()) {
                val prevCp = if (sb.isNotEmpty()) sb.codePointBefore(sb.length) else -1
                var j = i + 1
                while (j < n && text[j].isWhitespace()) {
                    j++
                }
                val nextCp = if (j < n) text.codePointAt(j) else -1
                if (prevCp != -1 && isCJK(prevCp) && nextCp != -1 && isCJK(nextCp)) {
                    i = j
                    continue
                } else {
                    sb.append(' ')
                    i = j
                    continue
                }
            } else {
                sb.append(c)
                i++
            }
        }
        return sb.toString().trim()
    }

    fun isVoiceMessage(body: String, files: List<AttachmentRules.ParsedFile> = emptyList()): Boolean {
        val trimmed = body.trim()
        return trimmed.contains("<talker_agent_context>") ||
               trimmed.contains("</talker_agent_context>") ||
               trimmed.contains("<voice_call_context>") ||
               trimmed.contains("</voice_call_context>") ||
               trimmed.contains("<voice_barge_in_context>") ||
               trimmed.contains("</voice_barge_in_context>") ||
               trimmed.contains("<voice_instructions>") ||
               trimmed.contains("</voice_instructions>") ||
               ((trimmed.contains("talker:") || trimmed.contains("voice:")) && (trimmed.contains("user:") || trimmed.contains("[202"))) ||
               (files.isNotEmpty() && files.all { it.ext.lowercase() in listOf("wav", "m4a", "aac", "mp3", "caf", "opus") } && trimmed.isBlank())
    }

    fun clean(raw: String): String {
        if (raw.isBlank()) return ""

        val contextMatch = contextBlockRegex.find(raw)
        val textToProcess = if (contextMatch != null && contextMatch.groupValues[1].isNotBlank()) {
            contextMatch.groupValues[1]
        } else {
            val withoutInstructions = instructionsBlockRegex.replace(raw, "")
            tagRegex.replace(withoutInstructions, "")
        }

        val cleaned = mutableListOf<String>()
        var currentRole: String? = null
        val currentLines = mutableListOf<String>()
        var quoteOpen = false

        fun finishCurrent() {
            if (currentRole != null && currentLines.isNotEmpty()) {
                var text = currentLines.joinToString("\n").trim()
                if (text.startsWith("\"") && text.endsWith("\"") && text.length >= 2) {
                    text = text.substring(1, text.length - 1).trim()
                } else if (text.startsWith("\"")) {
                    text = text.substring(1).trim()
                } else if (text.endsWith("\"")) {
                    text = text.substring(0, text.length - 1).trim()
                }
                if (text.isNotEmpty()) {
                    val normalizedText = normalizeCJKSpacing(text)
                    val formatted = "$currentRole$normalizedText"
                    if (cleaned.isEmpty() || cleaned.last() != formatted) {
                        cleaned.add(formatted)
                    }
                }
            }
            currentRole = null
            currentLines.clear()
            quoteOpen = false
        }

        for (rawLine in textToProcess.lines()) {
            val line = rawLine.trim()
            if (line.isEmpty()) continue

            val content = timestampRegex.replace(line, "").trim()
            val roleMatch = roleRegex.find(content)

            if (roleMatch != null) {
                finishCurrent()
                val matched = roleMatch.groupValues[1].lowercase()
                currentRole = if (matched in listOf("user", "human", "me", "用户", "我")) {
                    "用户: ".loc
                } else {
                    "智能体: ".loc
                }
                val rem = content.substring(roleMatch.range.last + 1).trim()
                val quoteCount = rem.count { it == '"' }
                quoteOpen = (quoteCount % 2 == 1)
                currentLines.add(rem)
            } else if (quoteOpen && currentRole != null) {
                val quoteCount = content.count { it == '"' }
                if (quoteCount % 2 == 1) {
                    quoteOpen = false
                }
                currentLines.add(content)
            } else if (contextMatch != null && currentRole != null && !quoteOpen) {
                currentLines.add(content)
            }
        }

        finishCurrent()
        return cleaned.joinToString("\n\n")
    }
}

private fun formatVoiceDurationLabel(
    sec: Int,
    lang: com.antigravity.mobile.ui.util.L10n.AppLang = com.antigravity.mobile.ui.util.L10n.currentLang
): String? {
    if (sec <= 0) return null
    val mins = sec / 60
    val rem = sec % 60
    val padRem = String.format(java.util.Locale.US, "%02d", rem)
    return if (mins > 0) {
        when (lang) {
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH,
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH_HANT,
            com.antigravity.mobile.ui.util.L10n.AppLang.JA -> "${mins}分${padRem}秒"
            com.antigravity.mobile.ui.util.L10n.AppLang.KO -> "${mins}분 ${padRem}초"
            com.antigravity.mobile.ui.util.L10n.AppLang.RU,
            com.antigravity.mobile.ui.util.L10n.AppLang.UK -> "${mins}м ${padRem}с"
            com.antigravity.mobile.ui.util.L10n.AppLang.TR -> "${mins}dk ${padRem}sn"
            com.antigravity.mobile.ui.util.L10n.AppLang.TH -> "${mins}น. ${padRem}วิ."
            com.antigravity.mobile.ui.util.L10n.AppLang.AR -> "${mins}د ${padRem}ث"
            com.antigravity.mobile.ui.util.L10n.AppLang.HE -> "${mins}ד׳ ${padRem}שנ׳"
            else -> "${mins}m ${padRem}s"
        }
    } else {
        when (lang) {
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH,
            com.antigravity.mobile.ui.util.L10n.AppLang.ZH_HANT,
            com.antigravity.mobile.ui.util.L10n.AppLang.JA -> "${rem}秒"
            com.antigravity.mobile.ui.util.L10n.AppLang.KO -> "${rem}초"
            com.antigravity.mobile.ui.util.L10n.AppLang.RU,
            com.antigravity.mobile.ui.util.L10n.AppLang.UK -> "${rem}с"
            com.antigravity.mobile.ui.util.L10n.AppLang.TR -> "${rem}sn"
            com.antigravity.mobile.ui.util.L10n.AppLang.TH -> "${rem}วิ."
            com.antigravity.mobile.ui.util.L10n.AppLang.AR -> "${rem}ث"
            com.antigravity.mobile.ui.util.L10n.AppLang.HE -> "${rem}שנ׳"
            else -> "${rem}s"
        }
    }
}

private val voiceClockFormatterCache = java.util.concurrent.ConcurrentHashMap<String, java.time.format.DateTimeFormatter>()

internal fun formatVoiceClockHHMM(isoRaw: String?): String? {
    val trimmed = isoRaw?.trim().orEmpty()
    if (trimmed.isEmpty()) return null
    val epochMs = com.antigravity.mobile.data.model.ConversationItem.parseIsoDate(trimmed)
    if (epochMs <= 0L) return null
    val locale = com.antigravity.mobile.ui.util.L10n.numberLocale()
    val fmt = voiceClockFormatterCache.computeIfAbsent(locale.toLanguageTag()) {
        java.time.format.DateTimeFormatter.ofPattern("HH:mm", locale)
    }
    return runCatching {
        java.time.Instant.ofEpochMilli(epochMs)
            .atZone(java.time.ZoneId.systemDefault())
            .format(fmt)
    }.getOrNull()
}

/**
 * 方案 A 语音通话用户气泡：默认紧凑展示图标、时长与单行摘要预览，点击原地展开完整摘要与多轮语音转录。
 */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun VoicePlanABubble(
    bodyText: String,
    voiceChat: com.antigravity.mobile.data.model.VoiceChatItem? = null,
    isLive: Boolean = false,
    bodyScale: Float = 1f,
    onCopy: (String) -> Unit = {},
    onUndo: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val haptic = LocalHapticFeedback.current
    var showContextMenu by remember { mutableStateOf(false) }
    var isVoiceExpanded by remember { mutableStateOf(false) }
    val aiAssistStatus by AIAssistCache.statusFlow.collectAsState()
    val currentCascadeId = LocalCurrentCascadeId.current
    val localeKey = androidx.compose.ui.platform.LocalConfiguration.current.locales.toLanguageTags()
    val targetLangTag = remember(com.antigravity.mobile.ui.util.L10n.getLanguagePreference(), localeKey) {
        com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current().bcp47Tag
    }
    val voiceSummaryTranslateActive = remember(aiAssistStatus, targetLangTag) {
        AIAssistCache.isVoiceSummaryTranslateActive(aiAssistStatus)
    }
    var voiceTranslationRevision by remember { mutableStateOf(0) }

    val structuredLines = remember(voiceChat) {
        voiceChat?.lines.orEmpty().mapNotNull { ln ->
            val t = VoiceTranscriptCleaner.normalizeCJKSpacing(ln.text)
            if (t.isBlank()) null else ln.copy(text = t)
        }
    }
    val summaryLead = remember(voiceChat) { voiceChat?.summary?.trim()?.takeIf { it.isNotEmpty() } }
    val summaryPoints = remember(voiceChat) {
        voiceChat?.summaryPoints.orEmpty().map { it.trim() }.filter { it.isNotEmpty() }
    }
    val isSummaryPending = voiceChat?.summaryPending == true && summaryLead == null && summaryPoints.isEmpty()

    LaunchedEffect(
        isVoiceExpanded,
        isSummaryPending,
        voiceSummaryTranslateActive,
        targetLangTag,
        summaryLead,
        summaryPoints,
        currentCascadeId
    ) {
        if (!isVoiceExpanded || isSummaryPending || !voiceSummaryTranslateActive) return@LaunchedEffect
        if (summaryLead == null && summaryPoints.isEmpty()) return@LaunchedEffect

        val leadPending = summaryLead != null &&
            AIAssistCache.cachedVoiceSummaryTranslation(summaryLead, aiAssistStatus) == null &&
            AIAssistCache.needsStepDetailTranslation(summaryLead)
        val pointsPending = summaryPoints.any { pt ->
            AIAssistCache.cachedVoiceSummaryTranslation(pt, aiAssistStatus) == null &&
                AIAssistCache.needsStepDetailTranslation(pt)
        }
        if (!leadPending && !pointsPending) return@LaunchedEffect

        val (trLead, trPoints) = AIAssistCache.translateVoiceSummaryOnDemand(
            lead = summaryLead,
            points = summaryPoints,
            sourceModule = "android.voice_summary_expand",
            cascadeId = currentCascadeId
        )
        if (!trLead.isNullOrBlank() || trPoints.isNotEmpty()) {
            voiceTranslationRevision++
        }
    }

    val displayedSummaryLead = remember(summaryLead, voiceSummaryTranslateActive, targetLangTag, voiceTranslationRevision) {
        when {
            summaryLead == null -> null
            voiceSummaryTranslateActive -> AIAssistCache.cachedVoiceSummaryTranslation(summaryLead, aiAssistStatus) ?: summaryLead
            else -> summaryLead
        }
    }
    val displayedSummaryPoints = remember(summaryPoints, voiceSummaryTranslateActive, targetLangTag, voiceTranslationRevision) {
        if (!voiceSummaryTranslateActive) {
            summaryPoints
        } else {
            summaryPoints.map { pt ->
                AIAssistCache.cachedVoiceSummaryTranslation(pt, aiAssistStatus) ?: pt
            }
        }
    }

    val cleanedVoiceText = remember(bodyText, structuredLines) {
        if (structuredLines.isNotEmpty()) {
            structuredLines.joinToString("\n\n") { ln ->
                if (ln.role == "work") "[${ln.text}]"
                else "${if (ln.role == "user") "用户: ".loc else "智能体: ".loc}${ln.text}"
            }
        } else {
            VoiceTranscriptCleaner.clean(bodyText)
        }
    }
    val canExpand = structuredLines.isNotEmpty() || summaryLead != null || summaryPoints.isNotEmpty() || cleanedVoiceText.isNotBlank()
    val copyableText = cleanedVoiceText.ifBlank { displayedSummaryLead ?: bodyText }

    val activeUiLang = com.antigravity.mobile.ui.util.L10n.currentLang
    val durLabel = remember(voiceChat?.durationSec, activeUiLang) {
        formatVoiceDurationLabel(voiceChat?.durationSec ?: 0, activeUiLang)
    }
    val startClock = remember(voiceChat?.startedAt) { formatVoiceClockHHMM(voiceChat?.startedAt) }

    val collapsedHeader = when {
        isLive && durLabel != null -> "${"语音通话中".loc} · $durLabel"
        isLive -> "语音通话中".loc
        durLabel != null -> "${"语音通话".loc} · $durLabel"
        voiceChat != null -> "语音通话".loc
        else -> "语音交互".loc
    }
    val expandedHeader = buildList {
        add(if (isLive) "语音通话中".loc else if (voiceChat != null) "语音通话".loc else "语音交互".loc)
        if (startClock != null) add(startClock)
        if (durLabel != null) add(durLabel)
    }.joinToString(" · ")

    val collapsedPreview: String? = remember(displayedSummaryLead, isLive, isSummaryPending, structuredLines) {
        when {
            displayedSummaryLead != null -> displayedSummaryLead
            isLive -> structuredLines.lastOrNull { it.role == "user" || it.role == "ai" }?.let {
                "${if (it.role == "user") "我".loc else "AI"}：${it.text}"
            }
            isSummaryPending -> structuredLines.firstOrNull { it.role == "user" }?.text ?: "正在生成通话摘要…".loc
            else -> structuredLines.firstOrNull { it.role == "user" }?.text
                ?: structuredLines.firstOrNull { it.role == "ai" }?.text
        }
    }

    val hasContextMenu = hasVoiceBubbleContextMenu(canExpand = canExpand, hasUndo = onUndo != null)

    Box(
        modifier = Modifier
            .shadow(
                elevation = 1.5.dp,
                shape = RoundedCornerShape(18.dp),
                ambientColor = Color.Black.copy(alpha = 0.04f),
                spotColor = Color.Black.copy(alpha = 0.10f)
            )
            .clip(RoundedCornerShape(18.dp))
            .background(colors.userBubbleBg)
            .then(
                colors.userBubbleBorder?.let { borderColor ->
                    Modifier.border(0.6.dp, borderColor, RoundedCornerShape(18.dp))
                } ?: Modifier
            )
            .animateContentSize()
            .then(
                when {
                    !isVoiceExpanded && canExpand -> {
                        Modifier.combinedClickable(
                            role = Role.Button,
                            onClickLabel = "展开".loc,
                            onLongClickLabel = "更多操作".loc,
                            onClick = { isVoiceExpanded = true },
                            onLongClick = {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                showContextMenu = true
                            }
                        )
                    }
                    !isVoiceExpanded && hasContextMenu -> {
                        Modifier
                            .semantics(mergeDescendants = true) {
                                customActions = listOf(
                                    CustomAccessibilityAction("更多操作".loc) {
                                        showContextMenu = true
                                        true
                                    }
                                )
                            }
                            .pointerInput(Unit) {
                                detectTapGestures(
                                    onLongPress = {
                                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                        showContextMenu = true
                                    }
                                )
                            }
                    }
                    !isVoiceExpanded -> {
                        Modifier.semantics(mergeDescendants = true) {}
                    }
                    else -> {
                        Modifier.pointerInput(canExpand, hasContextMenu) {
                            detectTapGestures(
                                onTap = {
                                    if (canExpand) {
                                        isVoiceExpanded = false
                                    }
                                },
                                onLongPress = if (hasContextMenu) {
                                    {
                                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                        showContextMenu = true
                                    }
                                } else null
                            )
                        }
                    }
                }
            )
            .padding(horizontal = 14.dp, vertical = if (isVoiceExpanded) 12.dp else 10.dp)
    ) {
        val voiceBodyMenuModifier = if (hasContextMenu) {
            Modifier.semantics {
                customActions = listOf(
                    CustomAccessibilityAction("更多操作".loc) {
                        showContextMenu = true
                        true
                    }
                )
            }
        } else {
            Modifier
        }
        if (!isVoiceExpanded) {
            Column(
                modifier = if (collapsedPreview != null) Modifier.widthIn(max = 276.dp) else Modifier,
                verticalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    AntigravityVoiceIcon(
                        modifier = Modifier.size((17f * bodyScale).dp),
                        tint = colors.userBubbleText
                    )
                    Text(
                        text = collapsedHeader,
                        color = colors.userBubbleText,
                        fontSize = (14f * bodyScale).sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = if (collapsedPreview != null) Modifier.weight(1f, fill = false) else Modifier
                    )
                    if (canExpand) {
                        Icon(
                            imageVector = Icons.Default.ExpandMore,
                            contentDescription = null,
                            tint = colors.userBubbleText.copy(alpha = 0.75f),
                            modifier = Modifier.size((16f * bodyScale).dp)
                        )
                    }
                }
                if (!collapsedPreview.isNullOrBlank()) {
                    Text(
                        text = collapsedPreview,
                        color = colors.userBubbleText.copy(alpha = 0.84f),
                        fontSize = (12.5f * bodyScale).sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        } else {
            Column(
                modifier = Modifier.widthIn(max = 336.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .combinedClickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = Role.Button,
                            onClickLabel = "收起".loc,
                            onLongClickLabel = if (hasContextMenu) "更多操作".loc else null,
                            onClick = {
                                if (canExpand) {
                                    isVoiceExpanded = false
                                }
                            },
                            onLongClick = if (hasContextMenu) {
                                {
                                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                    showContextMenu = true
                                }
                            } else null
                        ),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    AntigravityVoiceIcon(
                        modifier = Modifier.size((16f * bodyScale).dp),
                        tint = colors.userBubbleText.copy(alpha = 0.92f)
                    )
                    Text(
                        text = expandedHeader,
                        color = colors.userBubbleText.copy(alpha = 0.92f),
                        fontSize = (12.5f * bodyScale).sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f)
                    )
                    Icon(
                        imageVector = Icons.Default.ExpandLess,
                        contentDescription = null,
                        tint = colors.userBubbleText.copy(alpha = 0.75f),
                        modifier = Modifier.size((16f * bodyScale).dp)
                    )
                }

                if (summaryLead != null || summaryPoints.isNotEmpty() || isSummaryPending) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.userBubbleText.copy(alpha = 0.14f))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Text(
                            text = "通话摘要".loc,
                            color = colors.userBubbleText.copy(alpha = 0.75f),
                            fontSize = (11f * bodyScale).sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = voiceBodyMenuModifier
                        )
                        if (displayedSummaryLead != null) {
                            Text(
                                text = displayedSummaryLead,
                                color = colors.userBubbleText,
                                fontSize = (13f * bodyScale).sp,
                                fontWeight = FontWeight.Medium,
                                lineHeight = (18.5f * bodyScale).sp,
                                modifier = voiceBodyMenuModifier
                            )
                        } else if (isSummaryPending) {
                            Text(
                                text = "正在生成通话摘要…".loc,
                                color = colors.userBubbleText.copy(alpha = 0.82f),
                                fontSize = (12.5f * bodyScale).sp,
                                modifier = voiceBodyMenuModifier
                            )
                        }
                        displayedSummaryPoints.forEach { pt ->
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.Top
                            ) {
                                Box(
                                    modifier = Modifier
                                        .padding(top = 7.dp)
                                        .size(4.dp)
                                        .clip(CircleShape)
                                        .background(colors.userBubbleText.copy(alpha = 0.72f))
                                )
                                Text(
                                    text = pt,
                                    color = colors.userBubbleText.copy(alpha = 0.90f),
                                    fontSize = (12.5f * bodyScale).sp,
                                    lineHeight = (17.5f * bodyScale).sp,
                                    modifier = voiceBodyMenuModifier
                                )
                            }
                        }
                    }
                }

                if (structuredLines.isNotEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(9.dp)) {
                        structuredLines.forEach { line ->
                            if (line.role == "work") {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(vertical = 1.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    HorizontalDivider(
                                        modifier = Modifier.weight(1f),
                                        thickness = 0.5.dp,
                                        color = colors.userBubbleText.copy(alpha = 0.25f)
                                    )
                                    Text(
                                        text = line.text,
                                        color = colors.userBubbleText.copy(alpha = 0.78f),
                                        fontSize = (11f * bodyScale).sp,
                                        fontWeight = FontWeight.Medium,
                                        modifier = voiceBodyMenuModifier
                                    )
                                    HorizontalDivider(
                                        modifier = Modifier.weight(1f),
                                        thickness = 0.5.dp,
                                        color = colors.userBubbleText.copy(alpha = 0.25f)
                                    )
                                }
                            } else {
                                Column(verticalArrangement = Arrangement.spacedBy(2.5.dp)) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                                    ) {
                                        val isUserLine = line.role == "user"
                                        val isLightSurfaceBubble = colors.userBubbleText != Color.White
                                        val pillBg = when {
                                            isLightSurfaceBubble && isUserLine -> colors.userBubbleText.copy(alpha = 0.14f)
                                            isLightSurfaceBubble -> colors.userBubbleText.copy(alpha = 0.08f)
                                            isUserLine -> colors.userBubbleText.copy(alpha = 0.92f)
                                            else -> colors.userBubbleText.copy(alpha = 0.22f)
                                        }
                                        val pillFg = when {
                                            isLightSurfaceBubble -> colors.userBubbleText
                                            isUserLine -> colors.userBubbleBg
                                            else -> colors.userBubbleText
                                        }
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(999.dp))
                                                .background(pillBg)
                                                .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                        ) {
                                            Text(
                                                text = if (isUserLine) "我".loc else "AI",
                                                color = pillFg,
                                                fontSize = (10.5f * bodyScale).sp,
                                                fontWeight = FontWeight.Bold
                                            )
                                        }
                                        val clk = formatVoiceClockHHMM(line.time)
                                        if (clk != null) {
                                            Text(
                                                text = clk,
                                                color = colors.userBubbleText.copy(alpha = 0.65f),
                                                fontSize = (10.5f * bodyScale).sp,
                                                fontFamily = FontFamily.Monospace
                                            )
                                        }
                                    }
                                    Text(
                                        text = line.text,
                                        color = colors.userBubbleText,
                                        fontSize = (13.5f * bodyScale).sp,
                                        lineHeight = (19f * bodyScale).sp,
                                        modifier = voiceBodyMenuModifier
                                    )
                                }
                            }
                        }
                    }
                } else if (cleanedVoiceText.isNotBlank()) {
                    Text(
                        text = cleanedVoiceText,
                        color = colors.userBubbleText,
                        fontSize = (14f * bodyScale).sp,
                        lineHeight = (20f * bodyScale).sp,
                        modifier = voiceBodyMenuModifier
                    )
                }
            }
        }

        if (hasContextMenu) {
            DropdownMenu(
                expanded = showContextMenu,
                onDismissRequest = { showContextMenu = false },
                containerColor = colors.surface
            ) {
                if (canExpand) {
                    DropdownMenuItem(
                        text = { Text(if (isVoiceExpanded) "折叠语音".loc else "展开详情".loc) },
                        leadingIcon = {
                            Icon(
                                if (isVoiceExpanded) Icons.Default.UnfoldLess else Icons.Default.UnfoldMore,
                                contentDescription = null
                            )
                        },
                        onClick = {
                            showContextMenu = false
                            isVoiceExpanded = !isVoiceExpanded
                        }
                    )
                    if (copyableText.isNotBlank()) {
                        DropdownMenuItem(
                            text = { Text("复制语音内容".loc) },
                            leadingIcon = { Icon(Icons.Default.ContentCopy, contentDescription = "复制语音内容".loc) },
                            onClick = {
                                showContextMenu = false
                                onCopy(copyableText)
                            }
                        )
                    }
                }
                if (onUndo != null) {
                    DropdownMenuItem(
                        text = { Text("撤回至此步骤".loc, color = colors.accentRed) },
                        leadingIcon = { Icon(Icons.AutoMirrored.Filled.Undo, contentDescription = "撤回至此步骤".loc, tint = colors.accentRed) },
                        onClick = {
                            showContextMenu = false
                            onUndo()
                        }
                    )
                }
            }
        }
    }
}

internal fun hasVoiceBubbleContextMenu(canExpand: Boolean, hasUndo: Boolean): Boolean =
    canExpand || hasUndo

private data class BubbleTextSelectionRequest(
    val content: String,
    val markdownContent: String?,
    val stepIndex: Int?,
    val canQuote: Boolean,
    val canSideQuestion: Boolean
)

@Composable
private fun UserBubbleQuotedTextCard(
    quote: QuotedTextItem,
    textColor: Color,
    bodyScale: Float,
    onOpenMessageMenu: (() -> Unit)? = null
) {
    var expanded by remember(quote.content) { mutableStateOf(false) }
    val preview = quote.content.trim().ifEmpty { quote.content }
    val isLong = preview.length > 120 || preview.contains('\n')
    val labelText = quote.displayLabel?.takeIf { it.isNotBlank() } ?: "引用回复".loc
    val menuActionLabel = "更多操作".loc
    val menuActionModifier = if (onOpenMessageMenu != null) {
        Modifier.semantics {
            customActions = listOf(
                CustomAccessibilityAction(menuActionLabel) {
                    onOpenMessageMenu()
                    true
                }
            )
        }
    } else {
        Modifier
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(textColor.copy(alpha = if (textColor == Color.White) 0.14f else 0.08f))
            .then(
                if (isLong) {
                    Modifier
                        .then(menuActionModifier)
                        .clickable(
                            role = Role.Button,
                            onClickLabel = if (expanded) "收起".loc else "展开".loc
                        ) { expanded = !expanded }
                } else {
                    Modifier
                        .semantics(mergeDescendants = true) {}
                        .then(menuActionModifier)
                }
            )
            .padding(horizontal = 9.dp, vertical = 7.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.Top
    ) {
        Box(
            modifier = Modifier
                .width(2.5.dp)
                .heightIn(min = 24.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(textColor.copy(alpha = 0.78f))
        )
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.FormatQuote,
                        contentDescription = null,
                        tint = textColor.copy(alpha = 0.78f),
                        modifier = Modifier.size((11f * bodyScale).dp)
                    )
                    Text(
                        text = labelText,
                        color = textColor.copy(alpha = 0.78f),
                        fontSize = (11f * bodyScale).sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
                if (isLong) {
                    Icon(
                        imageVector = if (expanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                        contentDescription = null,
                        tint = textColor.copy(alpha = 0.65f),
                        modifier = Modifier.size(13.dp)
                    )
                }
            }
            Text(
                text = preview,
                color = textColor.copy(alpha = 0.92f),
                fontSize = (13f * bodyScale).sp,
                lineHeight = (18f * bodyScale).sp,
                maxLines = if (expanded) Int.MAX_VALUE else 3,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}


