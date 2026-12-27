package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.requestFocusSafely
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeoutOrNull
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import com.antigravity.mobile.ui.viewmodel.SendDeliveryOverride
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.CallSplit
import androidx.compose.material.icons.automirrored.filled.MenuOpen
import androidx.compose.material.icons.automirrored.filled.ViewSidebar
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.AttachFile
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.CallSplit
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.CloseFullscreen
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.Keyboard
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardHide
import androidx.compose.material.icons.filled.LinearScale
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.OpenInFull
import androidx.compose.material.icons.filled.Shield
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.ViewSidebar
import androidx.compose.material.icons.filled.Warning
import com.antigravity.mobile.data.model.ConversationTurnBuilder
import com.antigravity.mobile.data.model.hasBlockingTasks
import com.antigravity.mobile.ui.components.ConversationNavigatorSheet
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import android.net.Uri
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.util.DocumentScannerHelper
import com.google.mlkit.vision.documentscanner.GmsDocumentScannerOptions
import com.google.mlkit.vision.documentscanner.GmsDocumentScanning
import com.google.mlkit.vision.documentscanner.GmsDocumentScanningResult
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.layout.positionInWindow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import java.net.URLDecoder

import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.ui.components.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.viewmodel.ChatViewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import coil.compose.SubcomposeAsyncImage
import coil.request.ImageRequest
import com.antigravity.mobile.ui.viewmodel.addEditedImage
import com.antigravity.mobile.ui.viewmodel.addImagesFromUris
import com.antigravity.mobile.ui.viewmodel.replaceDraftImage
import com.antigravity.mobile.ui.viewmodel.cancelExecution
import com.antigravity.mobile.ui.viewmodel.clearSlashCommands
import com.antigravity.mobile.ui.viewmodel.removeSlashCommand
import com.antigravity.mobile.ui.viewmodel.stripTrailingSlashQuery
import com.antigravity.mobile.ui.viewmodel.appendWorkflowTemplate
import com.antigravity.mobile.ui.viewmodel.ensureSlashCommands
import com.antigravity.mobile.ui.viewmodel.selectSlashCommand
import com.antigravity.mobile.ui.viewmodel.closeChangesSheet
import com.antigravity.mobile.ui.viewmodel.closeGitSheet
import com.antigravity.mobile.ui.viewmodel.commitGit
import com.antigravity.mobile.ui.viewmodel.delegateCommitToAgent
import com.antigravity.mobile.ui.viewmodel.openChangesSheet
import com.antigravity.mobile.ui.viewmodel.loadMoreCascadeChanges
import com.antigravity.mobile.ui.viewmodel.openGitSheet
import com.antigravity.mobile.ui.viewmodel.refreshActionAvailability
import com.antigravity.mobile.ui.viewmodel.refreshChapterTitles
import com.antigravity.mobile.ui.viewmodel.refreshGitStatus
import com.antigravity.mobile.ui.viewmodel.retryGitPush
import com.antigravity.mobile.ui.viewmodel.confirmUndo
import com.antigravity.mobile.ui.viewmodel.deleteQueuedMessage
import com.antigravity.mobile.ui.viewmodel.downloadAndPreviewDocument
import androidx.compose.ui.zIndex
import com.antigravity.mobile.ui.viewmodel.editQueuedMessage
import com.antigravity.mobile.ui.viewmodel.setQueueDeliveryMode
import com.antigravity.mobile.ui.viewmodel.toggleQueueDeliveryMode
import com.antigravity.mobile.ui.viewmodel.initSession
import com.antigravity.mobile.ui.viewmodel.dismissCurrentAttention
import com.antigravity.mobile.ui.viewmodel.loadMessagesThrough
import com.antigravity.mobile.ui.viewmodel.loadOlderMessages
import com.antigravity.mobile.ui.viewmodel.openAttachmentImageViewer
import com.antigravity.mobile.ui.viewmodel.openMarkdownViewer
import com.antigravity.mobile.ui.viewmodel.proceedArtifact
import com.antigravity.mobile.ui.viewmodel.refresh
import com.antigravity.mobile.ui.viewmodel.retryLiveSync
import com.antigravity.mobile.ui.viewmodel.removeImage
import com.antigravity.mobile.ui.viewmodel.removeFile
import com.antigravity.mobile.ui.viewmodel.retryFileUpload
import com.antigravity.mobile.ui.viewmodel.addAttachmentsFromUris
import com.antigravity.mobile.ui.viewmodel.confirmCompressOversizedVideos
import com.antigravity.mobile.ui.viewmodel.consumeAttachmentNotice
import com.antigravity.mobile.ui.viewmodel.dismissOversizedVideos
import com.antigravity.mobile.ui.components.AttachmentPickerSheet
import com.antigravity.mobile.ui.components.AttachmentFileChip
import com.antigravity.mobile.ui.components.AudioRecordingCard
import com.antigravity.mobile.ui.components.ComposerContextAttachmentsBar
import com.antigravity.mobile.ui.components.ContextMentionPicker
import com.antigravity.mobile.ui.viewmodel.addQuote
import com.antigravity.mobile.ui.components.VoiceCallCard
import com.antigravity.mobile.ui.components.VoiceTroubleshootBubble
import com.antigravity.mobile.ui.util.AudioRecorderManager
import com.antigravity.mobile.ui.util.VoiceCallManager
import com.antigravity.mobile.ui.viewmodel.bindVoiceCascadeId
import com.antigravity.mobile.ui.viewmodel.refreshAfterVoiceCall
import com.antigravity.mobile.ui.viewmodel.ensureCascadeForVoiceCall
import com.antigravity.mobile.ui.viewmodel.requestUndo
import com.antigravity.mobile.ui.viewmodel.retryLoadMessages
import com.antigravity.mobile.ui.viewmodel.saveDraftFor
import com.antigravity.mobile.ui.viewmodel.sendAllQueuedMergedNow
import com.antigravity.mobile.ui.viewmodel.sendQueuedMessageNow
import com.antigravity.mobile.ui.viewmodel.deleteScheduledPrompt
import com.antigravity.mobile.ui.viewmodel.resolveScheduledMediaUrl
import com.antigravity.mobile.ui.viewmodel.sendScheduledPromptNow
import com.antigravity.mobile.ui.viewmodel.skipInteraction
import com.antigravity.mobile.ui.viewmodel.stopSubagent
import com.antigravity.mobile.ui.viewmodel.stopTask
import com.antigravity.mobile.ui.viewmodel.submitInteraction
import com.antigravity.mobile.ui.viewmodel.updateGlobalBackgroundTasks
import com.antigravity.mobile.ui.viewmodel.addContextMention
import com.antigravity.mobile.ui.viewmodel.closeMentionPicker
import com.antigravity.mobile.ui.viewmodel.forkConversationAt
import com.antigravity.mobile.ui.viewmodel.openMentionPicker
import com.antigravity.mobile.ui.viewmodel.prepareSession
import com.antigravity.mobile.ui.viewmodel.refreshPermissionSettings
import com.antigravity.mobile.ui.viewmodel.refreshProjectTrust
import com.antigravity.mobile.ui.viewmodel.removeContextMention
import com.antigravity.mobile.ui.viewmodel.searchContextMentions
import com.antigravity.mobile.ui.viewmodel.sendTaskToBackground
import com.antigravity.mobile.ui.viewmodel.trustCurrentProject
import com.antigravity.mobile.ui.viewmodel.checkFilesReadyForBtw
import com.antigravity.mobile.ui.viewmodel.consumeDraftForBtw
import com.antigravity.mobile.ui.viewmodel.restoreDraftForBtw
import com.antigravity.mobile.ui.viewmodel.startBtwAndOpen
import com.antigravity.mobile.ui.viewmodel.insertConclusionIntoParent
import com.antigravity.mobile.ui.viewmodel.promoteSideQuestionToStandalone
import com.antigravity.mobile.ui.viewmodel.setConversationPermissionMode
import com.antigravity.mobile.ui.viewmodel.setPermissionPreset
import com.antigravity.mobile.ui.components.BranchOriginBanner
import com.antigravity.mobile.ui.components.BranchForkDivider
import com.antigravity.mobile.ui.components.DraftConflictBanner
import com.antigravity.mobile.ui.components.SideQuestionInlineCardsSection


@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun ColumnScope.ChatScreenBottomControls(
    host: ChatScreenUiHost,
    density: androidx.compose.ui.unit.Density,
    chatScaffoldBodyHeight: Dp?
) {
    with(host) {
            // Floating Cards (RunningTasksCard, QueuedMessagesCard, InteractionCard, AudioRecordingCard) 对齐 iOS floatingCards
            // 底部只放仍在运行的子代理（方便随时关停）；已结束的留在消息流里的内联卡片中，不占底部位置
            val runningSubagents = uiState.subagents.filter { it.isRunning }
            val showBottomTasksCard = !useFloatingOverviewHub && uiState.runningTasks.isNotEmpty()
            val showBottomSubagentsCard = !useFloatingOverviewHub && runningSubagents.isNotEmpty()
            val isActivelyRunningForCards = uiState.isRunning || uiState.isAwaitingResponse || uiState.runningTasks.hasBlockingTasks
            val hasInlineError = uiState.errorMessage != null && (uiState.messages.isNotEmpty() || uiState.isNewConversation)
            val hasFloatingCards = hasInlineError ||
                    showBottomTasksCard ||
                    showBottomSubagentsCard ||
                    uiState.scheduledMessages.isNotEmpty() ||
                    uiState.queuedMessages.isNotEmpty() ||
                    uiState.pendingInteraction != null ||
                    isRecordingAudio ||
                    isInVoiceCall ||
                    showVoiceTroubleshootBubble

            if (hasFloatingCards) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp)
                        .padding(bottom = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    val inlineErr = uiState.errorMessage
                    if (inlineErr != null && (uiState.messages.isNotEmpty() || uiState.isNewConversation)) {
                        ChatErrorBanner(
                            rawError = inlineErr,
                            onTapTroubleshoot = { showErrorTroubleshootSheet = true },
                            onDismiss = { viewModel.clearError() },
                            onRetry = if (uiState.failedDocumentDownload != null) {
                                { viewModel.retryFailedDocumentDownload() }
                            } else null,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (showVoiceTroubleshootBubble && !isInVoiceCall) {
                        VoiceTroubleshootBubble(
                            onRetry = { showVoiceTroubleshootBubble = false },
                            onTroubleshoot = {
                                showVoiceTroubleshootBubble = false
                                viewModel.sendPresetMessage(VoiceCallManager.TROUBLESHOOT_PROMPT)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (isInVoiceCall) {
                        VoiceCallCard(
                            voiceCall = voiceCall,
                            isAgentRunning = isActivelyRunningForCards,
                            onStopAgentTask = {
                                dismissKeyboard()
                                requestCancelExecution()
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (isRecordingAudio) {
                        AudioRecordingCard(
                            recorder = audioRecorder,
                            onCancel = {
                                audioRecorder.cancelRecording()
                            },
                            onDone = {
                                coroutineScope.launch {
                                    val uri = audioRecorder.stopRecordingAsync()
                                    if (uri != null) {
                                        viewModel.addAttachmentsFromUris(context, listOf(uri))
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (showBottomTasksCard) {
                        RunningTasksCard(
                            tasks = uiState.runningTasks,
                            onStopTask = { viewModel.stopTask(it) },
                            onSendToBackground = { task ->
                                viewModel.sendTaskToBackground(task.stepIndex) { msg -> phase3Notice = msg }
                            },
                            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
                            compactMode = false,
                            confirmBeforeStop = confirmBeforeStop,
                            onToggleExpand = { isExpanded ->
                                handleFloatingCardToggle(isExpanded)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (showBottomSubagentsCard) {
                        SubagentsCard(
                            items = runningSubagents,
                            canStop = compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.SUBAGENTS),
                            onOpen = openSubagent,
                            onStop = { viewModel.stopSubagent(it.conversationId) },
                            onToggleExpand = { isExpanded ->
                                handleFloatingCardToggle(isExpanded)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (uiState.scheduledMessages.isNotEmpty()) {
                        ScheduledMessagesCard(
                            items = uiState.scheduledMessages,
                            onSendNow = { item ->
                                dismissKeyboard()
                                viewModel.sendScheduledPromptNow(item) { msg -> phase3Notice = msg }
                            },
                            onEdit = { item ->
                                dismissKeyboard()
                                editingScheduledPrompt = item
                                showSchedulePromptDialog = true
                            },
                            onDelete = { item ->
                                viewModel.deleteScheduledPrompt(item) { msg -> phase3Notice = msg }
                            },
                            resolveImageUrl = { raw -> viewModel.resolveScheduledMediaUrl(raw, thumb = true) },
                            hasActiveQueuedMessages = uiState.queuedMessages.isNotEmpty(),
                            graceWindowSec = uiState.scheduledGraceWindowSec,
                            isInputFocused = isInputFocused || isImeVisible,
                            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
                            onToggleExpand = { isExpanded ->
                                handleFloatingCardToggle(isExpanded)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    if (uiState.queuedMessages.isNotEmpty()) {
                        val nonDaemonTasks = uiState.runningTasks.filter { !it.isDaemon }
                        val effectiveTasks = nonDaemonTasks.ifEmpty { uiState.runningTasks }
                        val hasActiveBackgroundWork = isActivelyRunningForCards ||
                                effectiveTasks.isNotEmpty() ||
                                runningSubagents.isNotEmpty()
                        val blockingWorkNames = remember(runningSubagents, effectiveTasks) {
                            buildList {
                                runningSubagents.forEach { sa ->
                                    val label = (sa.role?.takeIf { it.isNotBlank() } ?: sa.typeName).orEmpty().trim()
                                    if (label.isNotEmpty()) add(label)
                                }
                                effectiveTasks.forEach { task ->
                                    val localizedTool = when (task.toolName?.lowercase()) {
                                        "run_command" -> "运行命令".loc
                                        "browser" -> "浏览器任务".loc
                                        "research" -> "代码检索".loc
                                        "search_web" -> "网页搜索".loc
                                        else -> task.toolName.orEmpty()
                                    }
                                    val raw = task.toolSummary?.takeIf { it.isNotBlank() }
                                        ?: task.commandLine.takeIf { it.isNotBlank() }
                                        ?: localizedTool
                                    val clean = raw.trim()
                                    if (clean.isNotEmpty()) {
                                        add(if (clean.length > 18) clean.take(18) + "…" else clean)
                                    }
                                }
                            }
                        }
                        QueuedMessagesCard(
                            items = uiState.queuedMessages,
                            hasActiveBackgroundWork = hasActiveBackgroundWork,
                            blockingWorkNames = blockingWorkNames,
                            inFlightClientIds = uiState.inFlightQueueClientIds,
                            deliveredClientIds = uiState.recentlyDeliveredQueueClientIds,
                            confirmingClientIds = uiState.confirmingQueueClientIds,
                            queueMode = uiState.queueDeliveryMode,
                            managedQueueEnabled = managedQueueMergeEnabled || uiState.managedQueueEnabled,
                            isInputFocused = isInputFocused || isImeVisible,
                            onSelectQueueMode = { mode -> viewModel.setQueueDeliveryMode(mode) },
                            onToggleQueueMode = { viewModel.toggleQueueDeliveryMode() },
                            onSendAllMergedNow = {
                                if (hasActiveBackgroundWork) {
                                    dismissKeyboard()
                                    queuedItemToSendNow = null
                                    pendingSendAllMergedConfirm = true
                                    showSendQueuedNowConfirmDialog = true
                                } else {
                                    viewModel.sendAllQueuedMergedNow()
                                }
                            },
                            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
                            onSendNow = { item ->
                                if (hasActiveBackgroundWork) {
                                    dismissKeyboard()
                                    pendingSendAllMergedConfirm = false
                                    queuedItemToSendNow = item
                                    showSendQueuedNowConfirmDialog = true
                                } else {
                                    viewModel.sendQueuedMessageNow(item)
                                }
                            },
                            onEdit = { viewModel.editQueuedMessage(it) },
                            onDelete = { viewModel.deleteQueuedMessage(it) },
                            onToggleExpand = { isExpanded ->
                                handleFloatingCardToggle(isExpanded)
                            },
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    uiState.pendingInteraction?.let { interaction ->
                        val bannerReserve = (if (uiState.swarmBrief?.active == true) 52.dp else 0.dp) +
                            (if (uiState.activeGuestShare?.isRevoked == false) 52.dp else 0.dp)
                        val interactionMaxAvailableHeight = chatScaffoldBodyHeight?.let { bodyH ->
                            (bodyH - 124.dp - bannerReserve).coerceAtLeast(220.dp)
                        }
                        InteractionCard(
                            interaction = interaction,
                            onSubmit = { optId, writeIn, qResponses ->
                                dismissKeyboard()
                                viewModel.submitInteraction(
                                    optionId = optId,
                                    writeInText = writeIn,
                                    questionResponses = qResponses
                                )
                            },
                            onSkip = { qResponses ->
                                dismissKeyboard()
                                viewModel.skipInteraction(questionResponses = qResponses)
                            },
                            onIgnore = if (useFloatingComposer) {
                                {
                                    dismissKeyboard()
                                    viewModel.dismissCurrentAttention("interaction")
                                }
                            } else {
                                null
                            },
                            onToggleExpand = { isExpanded ->
                                handleFloatingCardToggle(isExpanded)
                            },
                            maxAvailableHeight = interactionMaxAvailableHeight,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                }
            }

            // Bottom Control Area: Divider + Chips + Attached Images + Input Bar
            val isSubagentSession = !uiState.parentConversationId.isNullOrBlank()
            if (isSubagentSession) {
                val effectiveSubModel = uiState.subagentModel?.takeIf { it.isNotBlank() }
                    ?: uiState.contextMeter?.modelName?.takeIf { it.isNotBlank() }
                    ?: uiState.activeModelName?.takeIf { it.isNotBlank() }
                SubagentReadOnlyBar(
                    role = uiState.subagentRole,
                    modelName = effectiveSubModel,
                    isRunning = uiState.isRunning,
                    canStop = compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.SUBAGENTS),
                    onStop = { viewModel.stopSubagent(cascadeId) }
                )
            } else {
            val isFloatingCard = useFloatingComposer
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .then(
                        if (isFloatingCard) {
                            Modifier
                                .navigationBarsPadding()
                                .padding(horizontal = 12.dp, vertical = 6.dp)
                        } else {
                            Modifier
                        }
                    )
            ) {
            Surface(
                color = colors.surface,
                shape = if (isFloatingCard) RoundedCornerShape(24.dp) else androidx.compose.ui.graphics.RectangleShape,
                shadowElevation = if (isFloatingCard) 8.dp else 4.dp,
                border = if (isFloatingCard) androidx.compose.foundation.BorderStroke(0.8.dp, colors.border) else null,
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .then(if (isFloatingCard) Modifier else Modifier.navigationBarsPadding())
                ) {
                    if (!isFloatingCard) {
                        HorizontalDivider(
                            color = colors.separator.copy(alpha = 0.5f),
                            thickness = 0.5.dp
                        )
                    }

                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = if (isFloatingCard) 8.dp else 4.dp, bottom = if (isFloatingCard) 10.dp else 12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        // Quick Action Chips (including inline multi-line Suggested Reply bubble: tap to fill, hold 1.2s to send)
                        // Scoped to a 1-bit isInputBlank flow so typing characters does not recompose the chips row.
                        ChatScopedBoundary {
                            val isInputBlankForSuggestions by remember(viewModel) {
                                viewModel.inputText.map { it.isBlank() }.distinctUntilChanged()
                            }.collectAsStateWithLifecycle(initialValue = viewModel.inputText.value.isBlank())
                            val isActivelyRunningForSuggestions = uiState.isRunning || uiState.isAwaitingResponse || uiState.runningTasks.hasBlockingTasks
                            val visibleSuggestions = if (
                                uiState.suggestedResponses.isNotEmpty() &&
                                isInputBlankForSuggestions &&
                                !isActivelyRunningForSuggestions &&
                                !uiState.showMentionPicker &&
                                !uiState.canProceed &&
                                !uiState.isLatestMessageError &&
                                uiState.pendingInteraction == null &&
                                uiState.selectedImages.isEmpty() &&
                                uiState.selectedFiles.isEmpty() &&
                                uiState.selectedSlashCommands.isEmpty() &&
                                uiState.selectedContextItems.isEmpty()
                            ) {
                                uiState.suggestedResponses.filter { s ->
                                    s.isNotBlank() && s != uiState.dismissedPredictedSuggestion
                                }
                            } else {
                                emptyList()
                            }
                            val suggestedReplyTapToSend by (
                                viewModel.prefs?.suggestedReplyTapToSendFlow
                                    ?: remember { kotlinx.coroutines.flow.MutableStateFlow(false) }
                            ).collectAsState()
                            QuickActionChips(
                                activeModel = uiState.activeModel,
                                isAnimatingModelChip = uiState.isRunning || uiState.isAwaitingResponse,
                                onToggleModel = {
                                    permissionSlidePickerState.dismiss()
                                    workflowSlidePickerState.dismiss()
                                    commitSlidePickerState.dismiss()
                                    viewModel.toggleModel()
                                },
                                onSelectModel = { viewModel.selectModel(it) },
                                modelCatalog = modelCatalog,
                                modelSlidePickerState = modelSlidePickerState,
                                onAddImage = {
                                    dismissKeyboard()
                                    if (useGlassAttachmentPopover) {
                                        showAttachmentSheet = !showAttachmentSheet
                                    } else {
                                        showAttachmentSheet = true
                                    }
                                },
                                onAddImageLongClick = {
                                    dismissKeyboard()
                                    viewModel.openMentionPicker("", manual = true)
                                },
                                suggestedResponses = visibleSuggestions,
                                isPredictedSuggestion = uiState.isPredictedSuggestion,
                                suggestedReplyTapToSend = suggestedReplyTapToSend,
                                onSelectSuggestion = { chosen ->
                                    viewModel.dismissPredictedSuggestion(chosen)
                                    viewModel.onInputTextChanged(chosen)
                                    composerState.requestInlineInputFocus(
                                        showKeyboard = true,
                                        revealTextEditor = true
                                    )
                                },
                                onSendSuggestion = { chosen ->
                                    dismissKeyboard()
                                    viewModel.sendPresetMessage(chosen)
                                },
                                onDismissSuggestion = { chosen ->
                                    viewModel.dismissPredictedSuggestion(chosen)
                                },
                                selectedSlashCommands = uiState.selectedSlashCommands,
                                onRemoveSlashCommand = { viewModel.removeSlashCommand(it) },
                                onCommitAndPush = {
                                    dismissKeyboard()
                                    viewModel.openGitSheet()
                                },
                                commitLabel = uiState.gitChipLabel,
                                showCommit = uiState.hasGitChanges,
                                canCommit = uiState.hasUncommittedFiles,
                                commitSlidePickerState = commitSlidePickerState,
                                onSelectCommitAction = { cmd ->
                                    viewModel.onInputTextChanged(cmd)
                                },
                                onShowChanges = {
                                    dismissKeyboard()
                                    viewModel.openChangesSheet()
                                },
                                onShowWorkflowTemplates = {
                                    dismissKeyboard()
                                    modelSlidePickerState.dismiss()
                                    permissionSlidePickerState.dismiss()
                                    workflowSlidePickerState.dismiss()
                                    commitSlidePickerState.dismiss()
                                    workflowSheetStartEditing = false
                                    showWorkflowTemplateSheet = true
                                },
                                workflowSlidePickerState = workflowSlidePickerState,
                                workflowTemplates = workflowTemplates,
                                onSelectWorkflowPrompt = { prompt ->
                                    applyWorkflowTemplate(prompt)
                                },
                                onOpenWorkflowSetup = {
                                    dismissKeyboard()
                                    modelSlidePickerState.dismiss()
                                    permissionSlidePickerState.dismiss()
                                    workflowSlidePickerState.dismiss()
                                    commitSlidePickerState.dismiss()
                                    workflowSheetStartEditing = true
                                    showWorkflowTemplateSheet = true
                                },
                                showChanges = uiState.hasSessionChanges,
                                showContinue = uiState.isLatestMessageError,
                                onContinue = {
                                    dismissKeyboard()
                                    viewModel.handleContinue()
                                },
                                onDismissContinue = if (useFloatingComposer) {
                                    { viewModel.dismissCurrentAttention("error") }
                                } else {
                                    null
                                },
                                showProceed = uiState.canProceed,
                                onProceed = {
                                    dismissKeyboard()
                                    viewModel.proceedArtifact()
                                },
                                onDismissProceed = if (useFloatingComposer) {
                                    { viewModel.dismissCurrentAttention("proceed") }
                                } else {
                                    null
                                },
                                showPermissionChip = showInputBarPermissionChip,
                                effectivePermissionMode = uiState.effectiveConversationPermissionMode,
                                isPermissionOverridden = uiState.isConversationPermissionOverridden,
                                globalPermissionMode = uiState.permissionState.effectiveGlobalMode,
                                showPermissionSandboxLabels = uiState.permissionState.showSandboxLabels,
                                permissionSlidePickerState = permissionSlidePickerState,
                                onSelectPermissionMode = { chosen ->
                                    showToolsPermissionTip = false
                                    com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(context)
                                    viewModel.setConversationPermissionMode(chosen) { msg -> phase3Notice = msg }
                                },
                                allowModelLongPressTip = uiState.pendingInteraction == null &&
                                    !showAttachmentSheet &&
                                    !isOverviewHubExpanded &&
                                    !showPermissionMenu &&
                                    !showMcpSkillsSheet &&
                                    !isInputExpanded,
                                onLongPressTipShown = {
                                    shownModelTipThisVisit = true
                                },
                                allowFavoriteModelsTip = uiState.parentConversationId.isNullOrBlank() &&
                                    !voicePrefs.isDemoMode &&
                                    uiState.pendingInteraction == null &&
                                    !showAttachmentSheet &&
                                    !isOverviewHubExpanded &&
                                    !showPermissionMenu &&
                                    !showMcpSkillsSheet &&
                                    !isInputExpanded,
                                shownModelTipThisVisit = shownModelTipThisVisit,
                                onFavoriteModelsTipShown = {
                                    shownModelTipThisVisit = true
                                },
                                onOpenFavoriteModelSettings = onOpenSettings?.let { open ->
                                    {
                                        dismissKeyboard()
                                        open()
                                    }
                                },
                                modifier = Modifier.onGloballyPositioned { coords ->
                                    val pos = coords.positionInRoot()
                                    val padStartPx = with(density) { 16.dp.toPx() }
                                    val padTopPx = with(density) { 8.dp.toPx() }
                                    val next = Offset(
                                        x = pos.x - rootBoxTopLeftInRoot.x + padStartPx,
                                        y = pos.y - rootBoxTopLeftInRoot.y + padTopPx
                                    )
                                    val prev = plusButtonOffsetInRoot
                                    if (prev == null || kotlin.math.abs(prev.x - next.x) > 1f || kotlin.math.abs(prev.y - next.y) > 1f) {
                                        plusButtonOffsetInRoot = next
                                    }
                                }
                            )
                        }

                        // Phase 3: Transient notice pill
                        phase3Notice?.let { noticeText ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(colors.accentIndigo.copy(alpha = 0.12f))
                                    .padding(horizontal = 12.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = noticeText,
                                    fontSize = 12.5.sp,
                                    color = colors.accentIndigo,
                                    modifier = Modifier.weight(1f)
                                )
                            }
                        }

                        // Phase 3: Voice Narration playback bar (isolated so statusLabel ticks don't recompose ChatScreen)
                        ChatScopedBoundary {
                            val isNarrating by narrationPlayer.isPlaying.collectAsState()
                            val narrationLabel by narrationPlayer.statusLabel.collectAsState()
                            if (isNarrating) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 16.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surfaceVariant)
                                        .padding(horizontal = 12.dp, vertical = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.GraphicEq,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Text(
                                        text = narrationLabel.ifBlank { "语音播报中...".loc },
                                        fontSize = 12.5.sp,
                                        color = colors.textPrimary,
                                        modifier = Modifier.weight(1f),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    TextButton(
                                        onClick = { narrationPlayer.stop() },
                                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                                    ) {
                                        Text("停止".loc, fontSize = 12.sp, color = colors.accentRed)
                                    }
                                }
                            }
                        }

                        // Phase 3 & Native Quote: Style A Quote Strips + Selected @ Context Mention chips
                        if (uiState.selectedContextItems.isNotEmpty()) {
                            ComposerContextAttachmentsBar(
                                items = uiState.selectedContextItems,
                                onRemove = { viewModel.removeContextMention(it) },
                                horizontalPadding = 16.dp,
                                modifier = Modifier.padding(vertical = 2.dp)
                            )
                        }

                        // Cross-device Roaming Draft non-blocking conflict banner (above composer)
                        ChatDraftConflictBannerSlot(viewModel = viewModel)

                        // Unified Media Previews Strip (images + videos share the same thumbnail component)
                        val draftVideoFiles = remember(uiState.selectedFiles) { uiState.selectedFiles.filter { it.isVideo } }
                        val draftDocFiles = remember(uiState.selectedFiles) { uiState.selectedFiles.filter { !it.isVideo } }
                        if (uiState.selectedImages.isNotEmpty() || draftVideoFiles.isNotEmpty()) {
                            LazyRow(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp, vertical = 2.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                itemsIndexed(uiState.selectedImages, key = { _, img -> img.id }) { index, img ->
                                    Box(
                                        modifier = Modifier.padding(top = 8.dp, end = 8.dp)
                                    ) {
                                        if (img.bitmap != null) {
                                            Image(
                                                bitmap = img.bitmap.asImageBitmap(),
                                                contentDescription = "附件预览".loc,
                                                contentScale = ContentScale.Crop,
                                                modifier = Modifier
                                                    .size(52.dp)
                                                    .clip(RoundedCornerShape(10.dp))
                                                    .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                                                    .clickable { viewModel.openAttachmentImageViewer(img) }
                                            )
                                        } else {
                                            val previewData: Any? = if (img.byteArray.isNotEmpty()) {
                                                img.byteArray
                                            } else {
                                                img.attachmentId?.let { viewModel.attachmentPreviewUrl(it, previewThumb = true) }
                                            }
                                            SubcomposeAsyncImage(
                                                model = ImageRequest.Builder(context)
                                                    .data(previewData)
                                                    .crossfade(true)
                                                    .build(),
                                                contentDescription = "附件预览".loc,
                                                contentScale = ContentScale.Crop,
                                                modifier = Modifier
                                                    .size(52.dp)
                                                    .clip(RoundedCornerShape(10.dp))
                                                    .border(1.dp, colors.border, RoundedCornerShape(10.dp))
                                                    .clickable { viewModel.openAttachmentImageViewer(img) }
                                            )
                                        }

                                        Box(
                                            modifier = Modifier
                                                .size(20.dp)
                                                .align(Alignment.TopEnd)
                                                .offset(x = 6.dp, y = (-6).dp)
                                                .clip(CircleShape)
                                                .background(Color.Black.copy(alpha = 0.65f))
                                                .clickable { viewModel.removeImage(index) },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.Close,
                                                contentDescription = "移除".loc,
                                                tint = Color.White,
                                                modifier = Modifier.size(12.dp)
                                            )
                                        }
                                    }
                                }
                                items(draftVideoFiles, key = { "vid_${it.id}" }) { vid ->
                                    com.antigravity.mobile.ui.components.DraftVideoThumbnailTile(
                                        file = vid,
                                        remotePreviewUrl = vid.attachmentId?.let { viewModel.attachmentPreviewUrl(it, previewThumb = false) },
                                        onPreview = { src, title ->
                                            dismissKeyboard()
                                            activeVideoPreview = src to title
                                        },
                                        onRemove = { viewModel.removeFile(vid.id) },
                                        onRetry = { viewModel.retryFileUpload(vid.id) }
                                    )
                                }
                            }
                        }

                        // Attached non-video file chips (documents / archives / source files)
                        if (draftDocFiles.isNotEmpty()) {
                            LazyRow(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp, vertical = 2.dp),
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                items(draftDocFiles, key = { it.id }) { file ->
                                    AttachmentFileChip(
                                        file = file,
                                        onRemove = { viewModel.removeFile(file.id) },
                                        onRetry = { viewModel.retryFileUpload(file.id) }
                                    )
                                }
                            }
                        }

                        // Active dictation bar / live transcript preview card (scoped so interim updates don't recompose LazyColumn)
                        ChatScopedBoundary {
                            val enableWeChatHoldToTalkBar by voicePrefs.enableWeChatHoldToTalkFlow.collectAsState()
                            val dictationHoldToTalkAutoSendBar by voicePrefs.dictationHoldToTalkAutoSendFlow.collectAsState()
                            val wechatVoiceBarActiveBar by voicePrefs.wechatVoiceBarActiveFlow.collectAsState()
                            val liveCommittedText by dictationManager.liveCommittedText.collectAsState()
                            val liveInterimText by dictationManager.liveInterimText.collectAsState()
                            val dictationSoundLevels by dictationManager.soundLevels.collectAsState()
                            val isWeChatHoldOverlay = enableVoiceMode &&
                                enableWeChatHoldToTalkBar &&
                                wechatVoiceBarActiveBar &&
                                dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX
                            val shouldShowDictationBar = isDictating ||
                                (isWeChatHoldOverlay && dictationHoldToTalkAutoSendBar && isDictationFinalizing)
                            val isFinalizingOnly = !isDictating && isDictationFinalizing
                            val hasLivePreviewText = liveCommittedText.isNotEmpty() || liveInterimText.isNotEmpty()
                            val shouldShowTranscriptCard = isWeChatHoldOverlay && hasLivePreviewText
                            val holdPromptText = if (isWeChatHoldOverlay && dictationHoldToTalkAutoSendBar) {
                                "松手发送 · 上滑取消".loc
                            } else {
                                "正在转文字，松手完成 · 上滑取消".loc
                            }

                            if (shouldShowDictationBar) {
                                if (shouldShowTranscriptCard) {
                                    val transcriptScrollState = rememberScrollState()
                                    LaunchedEffect(liveCommittedText, liveInterimText) {
                                        transcriptScrollState.scrollTo(transcriptScrollState.maxValue)
                                    }
                                    val committedColor = if (isDictationCancelling) {
                                        colors.textPrimary.copy(alpha = 0.45f)
                                    } else {
                                        colors.textPrimary
                                    }
                                    val interimColor = if (isDictationCancelling) {
                                        colors.textPrimary.copy(alpha = 0.40f)
                                    } else if (liveCommittedText.isEmpty()) {
                                        colors.textPrimary.copy(alpha = 0.84f)
                                    } else {
                                        colors.textPrimary.copy(alpha = 0.66f)
                                    }
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 16.dp)
                                            .clip(RoundedCornerShape(14.dp))
                                            .background(
                                                if (isDictationCancelling) colors.accentRed.copy(alpha = 0.11f)
                                                else colors.surface
                                            )
                                            .border(
                                                width = 0.75.dp,
                                                color = if (isDictationCancelling) colors.accentRed.copy(alpha = 0.38f)
                                                else colors.accentIndigo.copy(alpha = 0.24f),
                                                shape = RoundedCornerShape(14.dp)
                                            )
                                            .padding(horizontal = 13.dp, vertical = 10.dp),
                                        verticalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .heightIn(max = 112.dp)
                                                .verticalScroll(transcriptScrollState)
                                        ) {
                                            Text(
                                                text = buildAnnotatedString {
                                                    if (liveCommittedText.isNotEmpty()) {
                                                        withStyle(SpanStyle(color = committedColor)) {
                                                            append(liveCommittedText)
                                                        }
                                                    }
                                                    if (liveInterimText.isNotEmpty()) {
                                                        withStyle(SpanStyle(color = interimColor)) {
                                                            append(liveInterimText)
                                                        }
                                                    }
                                                },
                                                fontSize = 15.sp,
                                                lineHeight = 21.sp,
                                                modifier = Modifier.fillMaxWidth()
                                            )
                                        }
                                        HorizontalDivider(
                                            thickness = 0.5.dp,
                                            color = colors.separator.copy(alpha = 0.45f)
                                        )
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .heightIn(min = 18.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                                        ) {
                                            when {
                                                isDictationCancelling -> {
                                                    Icon(
                                                        imageVector = Icons.Default.Close,
                                                        contentDescription = null,
                                                        tint = colors.accentRed,
                                                        modifier = Modifier.size(14.dp)
                                                    )
                                                    Text(
                                                        text = "松手取消本次语音".loc,
                                                        color = colors.accentRed,
                                                        fontSize = 12.sp,
                                                        fontWeight = FontWeight.SemiBold,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        modifier = Modifier.weight(1f)
                                                    )
                                                }
                                                isFinalizingOnly -> {
                                                    CircularProgressIndicator(
                                                        color = colors.accentIndigo,
                                                        strokeWidth = 1.8.dp,
                                                        modifier = Modifier.size(13.dp)
                                                    )
                                                    Text(
                                                        text = "正在定稿发送…".loc,
                                                        color = colors.textSecondary,
                                                        fontSize = 12.sp,
                                                        fontWeight = FontWeight.Medium,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        modifier = Modifier.weight(1f)
                                                    )
                                                }
                                                else -> {
                                                    DictationWaveformBars(
                                                        levels = dictationSoundLevels,
                                                        color = colors.accentIndigo
                                                    )
                                                    Text(
                                                        text = holdPromptText,
                                                        color = colors.textSecondary,
                                                        fontSize = 12.sp,
                                                        fontWeight = FontWeight.Medium,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        modifier = Modifier.weight(1f)
                                                    )
                                                }
                                            }
                                        }
                                    }
                                } else {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 16.dp)
                                            .clip(RoundedCornerShape(11.dp))
                                            .background(
                                                if (isDictationCancelling) colors.accentRed.copy(alpha = 0.14f)
                                                else colors.accentIndigo.copy(alpha = 0.09f)
                                            )
                                            .border(
                                                width = 0.75.dp,
                                                color = if (isDictationCancelling) colors.accentRed.copy(alpha = 0.30f)
                                                else colors.accentIndigo.copy(alpha = 0.20f),
                                                shape = RoundedCornerShape(11.dp)
                                            )
                                            .padding(horizontal = 12.dp, vertical = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        when {
                                            isDictationCancelling -> {
                                                Icon(
                                                    imageVector = Icons.Default.Close,
                                                    contentDescription = null,
                                                    tint = colors.accentRed,
                                                    modifier = Modifier.size(14.dp)
                                                )
                                            }
                                            isFinalizingOnly -> {
                                                CircularProgressIndicator(
                                                    color = colors.accentIndigo,
                                                    strokeWidth = 1.8.dp,
                                                    modifier = Modifier.size(13.dp)
                                                )
                                            }
                                            isDictationHoldActive -> {
                                                DictationWaveformBars(
                                                    levels = dictationSoundLevels,
                                                    color = colors.accentIndigo
                                                )
                                            }
                                            else -> {
                                                DictationWaveformBars(
                                                    levels = dictationSoundLevels,
                                                    color = colors.accentRed
                                                )
                                            }
                                        }
                                        Text(
                                            text = when {
                                                isDictationCancelling -> "松手取消本次语音".loc
                                                isFinalizingOnly -> "正在定稿发送…".loc
                                                isDictationHoldActive -> holdPromptText
                                                else -> "按住流式听写中，松开结束...".loc
                                            },
                                            color = if (isDictationCancelling) colors.accentRed else colors.textPrimary,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Medium,
                                            modifier = Modifier.weight(1f),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (!isDictationCancelling && !isFinalizingOnly && !isDictationHoldActive) {
                                            Text(
                                                text = "完成".loc,
                                                color = colors.accentIndigo,
                                                fontSize = 12.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(6.dp))
                                                    .clickable {
                                                        haptic.light()
                                                        dictationManager.stop()
                                                    }
                                                    .padding(horizontal = 4.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        // Input Field & iOS Circular Action Button (1:1 iOS Alignment & Style)
                        // Isolated in ChatScopedBoundary so typing recomposes only the input bar, never LazyColumn/MessageBubble.
                        ChatScopedBoundary {
                            val inputText by viewModel.inputText.collectAsStateWithLifecycle()
                            val enableWeChatHoldToTalk by voicePrefs.enableWeChatHoldToTalkFlow.collectAsState()
                            val dictationHoldToTalkAutoSend by voicePrefs.dictationHoldToTalkAutoSendFlow.collectAsState()
                            val wechatVoiceBarActive by voicePrefs.wechatVoiceBarActiveFlow.collectAsState()
                            val inputFieldValue = composerState.fieldValue
                            var isInputBoxHoldingLocal by remember { mutableStateOf(false) }
                            var inlineInputLineCount by remember(cascadeId) { mutableStateOf(1) }
                            val holdDensity = LocalDensity.current
                            val cancelDragThresholdPx = with(holdDensity) { 44.dp.toPx() }
                            val slopMoveThresholdPx = with(holdDensity) { 16.dp.toPx() }
                            val isWeChatFeatureEnabled = enableVoiceMode && enableWeChatHoldToTalk
                            val suppressDraftTextBox = composerState.suppressDraftTextBox
                            val stayInTextEditor = composerState.stayInTextEditor
                            val isWeChatVoiceBarVisible = remember(
                                isWeChatFeatureEnabled,
                                isInVoiceCall,
                                wechatVoiceBarActive,
                                isDictating,
                                isDictationFinalizing,
                                dictationTriggerSource,
                                dictationHoldToTalkAutoSend,
                                suppressDraftTextBox,
                                stayInTextEditor,
                                inputText
                            ) {
                                shouldShowWeChatVoiceBar(
                                    isWeChatFeatureEnabled = isWeChatFeatureEnabled,
                                    isInVoiceCall = isInVoiceCall,
                                    wechatVoiceBarActive = wechatVoiceBarActive,
                                    isDictatingFromInputBox = isDictating &&
                                        dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX,
                                    isDictationFinalizing = isDictationFinalizing,
                                    dictationHoldToTalkAutoSend = dictationHoldToTalkAutoSend,
                                    suppressDraftTextBox = suppressDraftTextBox,
                                    stayInTextEditor = stayInTextEditor,
                                    inputText = inputText
                                )
                            }
                            LaunchedEffect(inputText) {
                                if (inputText.isEmpty() && composerState.suppressDraftTextBox) {
                                    composerState.suppressDraftTextBox = false
                                }
                            }
                            LaunchedEffect(uiState.isAwaitingResponse) {
                                if (uiState.isAwaitingResponse) {
                                    composerState.stayInTextEditor = false
                                    composerState.suppressDraftTextBox = false
                                }
                            }
                            val isHoldVoiceReady = !isInputFocused && inputText.isEmpty() && enableVoiceMode && !isWeChatFeatureEnabled && !isInVoiceCall
                            val isHoldingInputBox = isInputBoxHoldingLocal || (isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX)
                            val showInlineMic = enableVoiceMode && !isWeChatFeatureEnabled && !isInVoiceCall && !isHoldingInputBox && (isInputFocused || inputText.isNotEmpty() || dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC)
                            val isInlineMicActive = isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp),
                                verticalAlignment = Alignment.Bottom,
                                horizontalArrangement = Arrangement.spacedBy(if (isWeChatFeatureEnabled) 8.dp else 10.dp)
                            ) {
                                if (isWeChatFeatureEnabled) {
                                    Box(
                                        modifier = Modifier
                                            .padding(bottom = 3.dp)
                                            .size(38.dp)
                                            .clip(CircleShape)
                                            .background(colors.surfaceVariant)
                                            .border(0.8.dp, colors.border.copy(alpha = 0.7f), CircleShape)
                                            .clickable(enabled = !isInVoiceCall) {
                                                haptic.light()
                                                if (isWeChatVoiceBarVisible) {
                                                    composerState.suppressDraftTextBox = false
                                                    composerState.stayInTextEditor = false
                                                    voicePrefs.wechatVoiceBarActive = false
                                                    composerState.requestInlineInputFocus(showKeyboard = true)
                                                } else {
                                                    dismissKeyboard()
                                                    composerState.stayInTextEditor = false
                                                    voicePrefs.wechatVoiceBarActive = true
                                                    composerState.suppressDraftTextBox = inputText.isNotEmpty()
                                                }
                                            },
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (isWeChatVoiceBarVisible) Icons.Default.Keyboard else Icons.Default.Mic,
                                            contentDescription = if (isInVoiceCall) "语音通话中".loc else if (isWeChatVoiceBarVisible) "切换为键盘输入".loc else "切换为按住说话".loc,
                                            tint = if (isInVoiceCall) colors.textMuted.copy(alpha = 0.5f) else colors.textPrimary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    }
                                }

                                if (isWeChatVoiceBarVisible) {
                                    val barRecording = isHoldingInputBox && !isDictationCancelling
                                    val barCancelling = isHoldingInputBox && isDictationCancelling
                                    val barFinalizing = !isHoldingInputBox && isDictationFinalizing
                                    val barBg = when {
                                        barCancelling -> colors.accentRed.copy(alpha = 0.16f)
                                        barRecording -> colors.accentIndigo.copy(alpha = 0.18f)
                                        barFinalizing -> colors.accentIndigo.copy(alpha = 0.10f)
                                        else -> colors.surfaceVariant
                                    }
                                    val barBorder = when {
                                        barCancelling -> colors.accentRed.copy(alpha = 0.55f)
                                        barRecording -> colors.accentIndigo.copy(alpha = 0.45f)
                                        barFinalizing -> colors.accentIndigo.copy(alpha = 0.30f)
                                        else -> colors.border.copy(alpha = 0.7f)
                                    }
                                    val barFg = when {
                                        barCancelling -> colors.accentRed
                                        barRecording || barFinalizing -> colors.accentIndigo
                                        else -> colors.textPrimary
                                    }
                                    val barLabel = when {
                                        barCancelling -> "松开手指，取消发送".loc
                                        barRecording -> if (dictationHoldToTalkAutoSend) "松开 发送 · 上滑取消".loc else "松开 转文字 · 上滑取消".loc
                                        barFinalizing -> "正在整理语音…".loc
                                        else -> "按住 说话".loc
                                    }
                                    val currentAutoSend by rememberUpdatedState(dictationHoldToTalkAutoSend)
                                    val currentFinalizing by rememberUpdatedState(isDictationFinalizing)
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .height(44.dp)
                                            .clip(RoundedCornerShape(22.dp))
                                            .background(barBg)
                                            .border(if (barRecording || barCancelling) 1.2.dp else 0.8.dp, barBorder, RoundedCornerShape(22.dp))
                                            .pointerInput(enableVoiceMode, isInVoiceCall, cascadeId) {
                                                awaitEachGesture {
                                                    val down = awaitFirstDown(requireUnconsumed = false)
                                                    if (currentFinalizing) return@awaitEachGesture
                                                    down.consume()
                                                    dismissKeyboard()
                                                    dictationManager.setCancellingHold(false)
                                                    val started = requestStartDictation(
                                                        com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX,
                                                        true
                                                    )
                                                    if (!started) return@awaitEachGesture
                                                    isInputBoxHoldingLocal = true
                                                    haptic.medium()
                                                    var endedNormally = false
                                                    var shouldCancel = false
                                                    try {
                                                        while (true) {
                                                            val event = awaitPointerEvent()
                                                            val change = event.changes.firstOrNull { it.id == down.id } ?: event.changes.firstOrNull()
                                                            if (change == null) {
                                                                shouldCancel = true
                                                                break
                                                            }
                                                            if (!change.pressed) {
                                                                val dy = change.position.y - down.position.y
                                                                shouldCancel = shouldCancel || (dy < -cancelDragThresholdPx)
                                                                endedNormally = true
                                                                break
                                                            }
                                                            change.consume()
                                                            val dy = change.position.y - down.position.y
                                                            val nextCancel = dy < -cancelDragThresholdPx
                                                            if (shouldCancel != nextCancel) {
                                                                shouldCancel = nextCancel
                                                                dictationManager.setCancellingHold(nextCancel)
                                                                if (nextCancel) haptic.heavy() else haptic.light()
                                                            }
                                                        }
                                                    } finally {
                                                        isInputBoxHoldingLocal = false
                                                        dictationManager.setCancellingHold(false)
                                                        val cancelFinal = !endedNormally || shouldCancel
                                                        if (cancelFinal) {
                                                            dictationManager.cancel()
                                                        } else {
                                                            haptic.medium()
                                                            if (currentAutoSend) {
                                                                coroutineScope.launch {
                                                                    val result = dictationManager.stopAndFlushResult(timeoutMs = 15_000L)
                                                                    val trimmed = result.text.trim()
                                                                    if (result.canAutoSend) {
                                                                        viewModel.onInputTextChanged(trimmed)
                                                                        composerState.suppressDraftTextBox = false
                                                                        composerState.stayInTextEditor = false
                                                                        viewModel.sendCurrentMessage()
                                                                    } else if (trimmed.isNotEmpty() || viewModel.inputText.value.trim().isNotEmpty()) {
                                                                        // Transport drop / timeout / error / manual edit: fall back to text editor for review.
                                                                        composerState.suppressDraftTextBox = false
                                                                        composerState.stayInTextEditor = true
                                                                    }
                                                                }
                                                            } else {
                                                                composerState.suppressDraftTextBox = false
                                                                composerState.stayInTextEditor = true
                                                                dictationManager.stop()
                                                            }
                                                        }
                                                    }
                                                }
                                            },
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(7.dp),
                                            modifier = Modifier.padding(horizontal = 12.dp)
                                        ) {
                                            if (barFinalizing) {
                                                CircularProgressIndicator(
                                                    color = barFg,
                                                    strokeWidth = 2.dp,
                                                    modifier = Modifier.size(15.dp)
                                                )
                                            } else {
                                                Icon(
                                                    imageVector = when {
                                                        barCancelling -> Icons.Default.Close
                                                        barRecording -> Icons.Default.GraphicEq
                                                        else -> Icons.Default.Mic
                                                    },
                                                    contentDescription = null,
                                                    tint = barFg,
                                                    modifier = Modifier.size(16.dp)
                                                )
                                            }
                                            Text(
                                                text = barLabel,
                                                color = barFg,
                                                fontSize = when {
                                                    barLabel.length > 26 -> 12.5.sp
                                                    barLabel.length > 18 -> 13.5.sp
                                                    else -> 15.sp
                                                },
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                } else {
                                DisposableEffect(focusRequester) {
                                    composerState.isInlineInputMounted = true
                                    onDispose {
                                        composerState.isInlineInputMounted = false
                                    }
                                }
                                BasicTextField(
                                    value = inputFieldValue,
                                    onValueChange = { newValue ->
                                        val expandedValue = if (newValue.text == inputFieldValue.text && newValue.selection.collapsed) {
                                            val pos = newValue.selection.start
                                            val matched = BracketPlaceholderRegex.findAll(newValue.text).firstOrNull { match ->
                                                pos in match.range.first..(match.range.last + 1)
                                            }
                                            if (matched != null) {
                                                newValue.copy(selection = TextRange(matched.range.first, matched.range.last + 1))
                                            } else {
                                                newValue
                                            }
                                        } else {
                                            newValue
                                        }
                                        composerState.fieldValue = expandedValue
                                        if (expandedValue.text != inputText) {
                                            viewModel.onInputTextChanged(expandedValue.text)
                                        }
                                    },
                                    modifier = Modifier
                                        .weight(1f)
                                        .focusRequester(focusRequester)
                                        .onFocusChanged { focusState ->
                                            if (focusState.isFocused != isInputFocused) {
                                                isInputFocused = focusState.isFocused
                                            }
                                        }
                                        .heightIn(min = 44.dp),
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 16.sp,
                                        lineHeight = 22.sp
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    maxLines = 5,
                                    onTextLayout = { layoutResult ->
                                        if (inlineInputLineCount != layoutResult.lineCount) {
                                            inlineInputLineCount = layoutResult.lineCount
                                        }
                                    },
                                    keyboardActions = KeyboardActions(
                                        onSend = {
                                            if (inputText.isNotBlank() || uiState.selectedImages.isNotEmpty() || uiState.selectedFiles.isNotEmpty() || uiState.selectedSlashCommands.isNotEmpty() || uiState.selectedContextItems.isNotEmpty()) {
                                                dismissKeyboard()
                                                viewModel.sendCurrentMessage()
                                            }
                                        }
                                    ),
                                    decorationBox = { innerTextField ->
                                        val shouldShowInlineExpand = !isInputExpanded && inputText.isNotEmpty() && (
                                            inlineInputLineCount >= 3 || inputText.count { it == '\n' } >= 2
                                        )
                                        val capsuleBg = when {
                                            isHoldingInputBox && isDictationCancelling -> colors.accentRed.copy(alpha = 0.12f)
                                            isHoldingInputBox -> colors.accentIndigo.copy(alpha = 0.11f)
                                            else -> colors.surfaceVariant
                                        }
                                        val capsuleBorder = when {
                                            isHoldingInputBox && isDictationCancelling -> colors.accentRed.copy(alpha = 0.50f)
                                            isHoldingInputBox -> colors.accentIndigo.copy(alpha = 0.42f)
                                            else -> Color.Transparent
                                        }
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .heightIn(min = 44.dp)
                                                .clip(RoundedCornerShape(22.dp))
                                                .background(capsuleBg)
                                                .then(
                                                    if (isHoldingInputBox) {
                                                        Modifier.border(1.2.dp, capsuleBorder, RoundedCornerShape(22.dp))
                                                    } else {
                                                        Modifier
                                                    }
                                                )
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .heightIn(min = 44.dp)
                                                    .padding(
                                                        start = 16.dp,
                                                        top = 8.dp,
                                                        end = if (shouldShowInlineExpand || showInlineMic) 40.dp else 16.dp,
                                                        bottom = 8.dp
                                                    ),
                                                contentAlignment = if (isHoldVoiceReady) Alignment.Center else Alignment.CenterStart
                                            ) {
                                                val shouldQueueNow = !isImmediateDeliveryStrategy && (
                                                    uiState.isRunning
                                                        || uiState.isAwaitingResponse
                                                        || uiState.runningTasks.hasBlockingTasks
                                                        || uiState.subagents.any { it.isRunning }
                                                        || uiState.queuedMessages.isNotEmpty()
                                                    )
                                                if (inputText.isEmpty()) {
                                                    val placeholderText = when {
                                                        isHoldVoiceReady -> "可按住 转文字".loc
                                                        uiState.selectedSlashCommands.any { it.name.equals("btw", ignoreCase = true) } -> "输入旁路提问（不打断主对话）...".loc
                                                        shouldQueueNow -> "向队列添加指令...".loc
                                                        else -> "发送对 Agent 的指令...".loc
                                                    }
                                                    Text(
                                                        text = placeholderText,
                                                        color = colors.textMuted,
                                                        fontSize = 16.sp,
                                                        lineHeight = 22.sp,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis,
                                                        textAlign = if (isHoldVoiceReady) TextAlign.Center else TextAlign.Start,
                                                        modifier = if (isHoldVoiceReady) Modifier.fillMaxWidth() else Modifier
                                                    )
                                                }
                                                innerTextField()
                                            }
                                            if (isHoldVoiceReady || isHoldingInputBox) {
                                                Box(
                                                    modifier = Modifier
                                                        .matchParentSize()
                                                        .pointerInput(enableVoiceMode, isInVoiceCall) {
                                                            awaitEachGesture {
                                                                val down = awaitFirstDown(requireUnconsumed = false)
                                                                var triggeredHold = false
                                                                var movedBeforeTrigger = false
                                                                var endedCleanly = false
                                                                val holdJob = coroutineScope.launch {
                                                                    kotlinx.coroutines.delay(280L)
                                                                    if (!movedBeforeTrigger) {
                                                                        val started = requestStartDictation(
                                                                            com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX,
                                                                            true
                                                                        )
                                                                        if (started) {
                                                                            triggeredHold = true
                                                                            isInputBoxHoldingLocal = true
                                                                            haptic.heavy()
                                                                        }
                                                                    }
                                                                }
                                                                try {
                                                                    while (true) {
                                                                        val event = awaitPointerEvent()
                                                                        val change = event.changes.firstOrNull { it.id == down.id } ?: event.changes.firstOrNull()
                                                                        if (change == null || !change.pressed) {
                                                                            endedCleanly = true
                                                                            break
                                                                        }
                                                                        val dx = change.position.x - down.position.x
                                                                        val dy = change.position.y - down.position.y
                                                                        if (!triggeredHold) {
                                                                            if (kotlin.math.hypot(dx.toDouble(), dy.toDouble()) > slopMoveThresholdPx) {
                                                                                movedBeforeTrigger = true
                                                                                holdJob.cancel()
                                                                            }
                                                                        } else {
                                                                            change.consume()
                                                                            val shouldCancel = dy < -cancelDragThresholdPx
                                                                            if (dictationManager.isCancellingHold.value != shouldCancel) {
                                                                                haptic.light()
                                                                                dictationManager.setCancellingHold(shouldCancel)
                                                                            }
                                                                        }
                                                                    }
                                                                } finally {
                                                                    holdJob.cancel()
                                                                    isInputBoxHoldingLocal = false
                                                                    if (triggeredHold || (dictationManager.isDictating.value && dictationManager.triggerSource.value == com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX)) {
                                                                        haptic.medium()
                                                                        if (dictationManager.isCancellingHold.value) {
                                                                            dictationManager.cancel()
                                                                        } else {
                                                                            dictationManager.stop()
                                                                        }
                                                                    } else if (endedCleanly && !movedBeforeTrigger) {
                                                                        if (composerState.isInlineInputMounted && focusRequester.requestFocusSafely()) {
                                                                            keyboardController?.show()
                                                                        }
                                                                    }
                                                                }
                                                            }
                                                        }
                                                )
                                            }
                                            if (shouldShowInlineExpand) {
                                                Box(
                                                    modifier = Modifier
                                                        .align(Alignment.TopEnd)
                                                        .padding(top = 7.dp, end = 7.dp)
                                                        .size(24.dp)
                                                        .clip(CircleShape)
                                                        .background(colors.textSecondary.copy(alpha = 0.14f))
                                                        .clickable(role = Role.Button) {
                                                            haptic.light()
                                                            isInputExpanded = true
                                                        },
                                                    contentAlignment = Alignment.Center
                                                ) {
                                                    Icon(
                                                        imageVector = Icons.Default.OpenInFull,
                                                        contentDescription = "展开全屏编辑".loc,
                                                        tint = colors.textSecondary,
                                                        modifier = Modifier.size(13.dp)
                                                    )
                                                }
                                            }
                                            if (showInlineMic) {
                                                val micCancelling = isInlineMicActive && isDictationCancelling
                                                val inlineMicLabel = resolveInlineMicAccessibilityLabel(isDictating)
                                                Box(
                                                    modifier = Modifier
                                                        .align(Alignment.BottomEnd)
                                                        .padding(bottom = 7.dp, end = 7.dp)
                                                        .size(30.dp)
                                                        .clip(CircleShape)
                                                        .background(
                                                            when {
                                                                micCancelling -> colors.accentRed
                                                                isInlineMicActive -> colors.accentIndigo
                                                                else -> Color.Transparent
                                                            }
                                                        )
                                                        .semantics(mergeDescendants = true) {
                                                            role = Role.Button
                                                            contentDescription = inlineMicLabel
                                                            onClick(label = null) {
                                                                haptic.light()
                                                                if (dictationManager.isDictating.value) {
                                                                    dictationManager.stop()
                                                                } else {
                                                                    requestStartDictation(
                                                                        com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC,
                                                                        false
                                                                    )
                                                                }
                                                                true
                                                            }
                                                        }
                                                        .pointerInput(enableVoiceMode, isInVoiceCall) {
                                                            awaitEachGesture {
                                                                val down = awaitFirstDown(requireUnconsumed = false)
                                                                var triggeredHold = false
                                                                val wasAlreadyDictating = dictationManager.isDictating.value
                                                                val holdJob = if (!wasAlreadyDictating) {
                                                                    coroutineScope.launch {
                                                                        kotlinx.coroutines.delay(280L)
                                                                        val started = requestStartDictation(
                                                                            com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC,
                                                                            true
                                                                        )
                                                                        if (started) {
                                                                            triggeredHold = true
                                                                            haptic.heavy()
                                                                        }
                                                                    }
                                                                } else null
                                                                try {
                                                                    while (true) {
                                                                        val event = awaitPointerEvent()
                                                                        val change = event.changes.firstOrNull { it.id == down.id } ?: event.changes.firstOrNull()
                                                                        if (change == null || !change.pressed) break
                                                                        if (triggeredHold) {
                                                                            change.consume()
                                                                            val dy = change.position.y - down.position.y
                                                                            val shouldCancel = dy < -cancelDragThresholdPx
                                                                            if (dictationManager.isCancellingHold.value != shouldCancel) {
                                                                                haptic.light()
                                                                                dictationManager.setCancellingHold(shouldCancel)
                                                                            }
                                                                        }
                                                                    }
                                                                } finally {
                                                                    holdJob?.cancel()
                                                                    if (triggeredHold) {
                                                                        haptic.medium()
                                                                        if (dictationManager.isCancellingHold.value) {
                                                                            dictationManager.cancel()
                                                                        } else {
                                                                            dictationManager.stop()
                                                                        }
                                                                    } else {
                                                                        haptic.light()
                                                                        if (wasAlreadyDictating || dictationManager.isDictating.value) {
                                                                            dictationManager.stop()
                                                                        } else {
                                                                            requestStartDictation(
                                                                                com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC,
                                                                                false
                                                                            )
                                                                        }
                                                                    }
                                                                }
                                                            }
                                                        },
                                                    contentAlignment = Alignment.Center
                                                ) {
                                                    Icon(
                                                        imageVector = if (micCancelling) Icons.Default.Close else Icons.Default.Mic,
                                                        contentDescription = null,
                                                        tint = if (isInlineMicActive) Color.White else colors.textSecondary,
                                                        modifier = Modifier.size(if (isInlineMicActive) 16.dp else 18.dp)
                                                    )
                                                }
                                            }
                                        }
                                    }
                                )
                                }

                                val isActivelyRunning = uiState.isRunning || uiState.isAwaitingResponse || uiState.runningTasks.hasBlockingTasks
                                val isInputBlank = inputText.isBlank()
                                val hasAttachments = uiState.selectedImages.isNotEmpty() || uiState.selectedFiles.isNotEmpty() || uiState.selectedSlashCommands.isNotEmpty() || uiState.selectedContextItems.isNotEmpty()
                                val hasSendableDraft = !isInputBlank || hasAttachments
                                val hasUnuploadedFiles = uiState.selectedFiles.any { !it.isUploaded }

                                when {
                                    isInVoiceCall && !hasSendableDraft -> {
                                        // Hang-up button during active voice call when draft is empty
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .shadow(
                                                    elevation = 3.dp,
                                                    shape = CircleShape,
                                                    ambientColor = Color.Black.copy(alpha = 0.08f),
                                                    spotColor = colors.accentRed.copy(alpha = 0.35f)
                                                )
                                                .clip(CircleShape)
                                                .background(colors.accentRed)
                                                .clickable(role = Role.Button) {
                                                    haptic.medium()
                                                    voiceCall.endCall()
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.CallEnd,
                                                contentDescription = "挂断实时语音通话".loc,
                                                tint = Color.White,
                                                modifier = Modifier.size(19.dp)
                                            )
                                        }
                                    }
                                    isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.VOICE_BUTTON -> {
                                        // Dictation active: red stop button always accessible even after partial transcript populates the input box
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .shadow(
                                                    elevation = 3.dp,
                                                    shape = CircleShape,
                                                    ambientColor = Color.Black.copy(alpha = 0.08f),
                                                    spotColor = colors.accentRed.copy(alpha = 0.35f)
                                                )
                                                .clip(CircleShape)
                                                .background(colors.accentRed)
                                                .semantics {
                                                    contentDescription = "停止语音听写".loc
                                                }
                                                .clickable(role = Role.Button) {
                                                    haptic.medium()
                                                    dismissKeyboard()
                                                    dictationManager.stop()
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(14.dp)
                                                    .clip(RoundedCornerShape(3.dp))
                                                    .background(Color.White)
                                            )
                                        }
                                    }
                                    hasSendableDraft || (!isActivelyRunning && !enableVoiceMode) -> {
                                        // Send button: 44.dp circle, short tap follows default strategy,
                                        // long-press (~380ms) sends with opposite strategy when busy/queued.
                                        val isEnabled = hasSendableDraft && !hasUnuploadedFiles
                                        val isBtwDraft = run {
                                            val slashCmds = uiState.selectedSlashCommands
                                            (slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)) ||
                                                (slashCmds.isEmpty() && com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(inputText.trim()) != null)
                                        }
                                        val isBusyOrQueued = isActivelyRunning || uiState.queuedMessages.isNotEmpty()
                                        val isDraftCid = uiState.cascadeId.isBlank() || uiState.cascadeId.startsWith("local_draft_") || uiState.cascadeId.startsWith("draft_")
                                        val canAlternateSend = isEnabled && isBusyOrQueued && !isDraftCid && !isBtwDraft
                                        val alternateTargetsImmediate = !isImmediateDeliveryStrategy
                                        val triggerSendWithOverride: (SendDeliveryOverride) -> Unit = { deliveryOverride ->
                                            val performSend: (String) -> Unit = { effectiveText ->
                                                val trimmedSend = effectiveText.trim()
                                                val slashCmds = uiState.selectedSlashCommands
                                                val isSlashBtw = slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)
                                                val parsedTypedBtw = if (slashCmds.isEmpty()) com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(trimmedSend) else null
                                                if (isSlashBtw || parsedTypedBtw != null) {
                                                    val q = if (isSlashBtw) trimmedSend else (parsedTypedBtw ?: "")
                                                    val hasExtras = uiState.selectedImages.isNotEmpty() || uiState.selectedFiles.isNotEmpty() || uiState.selectedContextItems.isNotEmpty()
                                                    val cid = uiState.cascadeId
                                                    val isDraftCidNow = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
                                                    if (!viewModel.checkFilesReadyForBtw()) {
                                                        // attachmentNotice already updated; keep draft intact
                                                    } else if ((q.isNotEmpty() || hasExtras) && !isDraftCidNow) {
                                                        dismissKeyboard()
                                                        composerState.stayInTextEditor = false
                                                        composerState.suppressDraftTextBox = false
                                                        val snap = viewModel.consumeDraftForBtw(effectiveText)
                                                        coroutineScope.launch {
                                                            val ok = viewModel.startBtwAndOpen(
                                                                question = q,
                                                                images = snap.images,
                                                                files = snap.files,
                                                                contextItems = snap.contextItems
                                                            ) { newId, newTitle ->
                                                                openChildConversation(newId, newTitle)
                                                            }
                                                            if (!ok) viewModel.restoreDraftForBtw(snap)
                                                        }
                                                    } else {
                                                        dismissKeyboard()
                                                        composerState.stayInTextEditor = false
                                                        composerState.suppressDraftTextBox = false
                                                        if (!hasExtras) {
                                                            viewModel.onInputTextChanged("")
                                                            viewModel.clearSlashCommands()
                                                        }
                                                        btwAnchorStepIndex = null
                                                        btwAnchorPreview = null
                                                        btwSelectedQuote = null
                                                        showBtwSheet = true
                                                    }
                                                } else {
                                                    val hasActiveBgWork = uiState.runningTasks.hasBlockingTasks || uiState.subagents.any { it.isRunning }
                                                    if (deliveryOverride == SendDeliveryOverride.IMMEDIATE && hasActiveBgWork && !isDraftCid) {
                                                        queuedItemToSendNow = null
                                                        pendingSendAllMergedConfirm = false
                                                        pendingForceImmediateDraftConfirm = true
                                                        showSendQueuedNowConfirmDialog = true
                                                    } else {
                                                        dismissKeyboard()
                                                        composerState.stayInTextEditor = false
                                                        composerState.suppressDraftTextBox = false
                                                        viewModel.sendCurrentMessage(deliveryOverride = deliveryOverride)
                                                    }
                                                }
                                            }
                                            if (isDictating || isDictationFinalizing) {
                                                coroutineScope.launch {
                                                    val result = dictationManager.stopAndFlushResult(timeoutMs = 15_000L)
                                                    val currentDraft = viewModel.inputText.value
                                                    val finalDraft = if (result.userEditedManually) {
                                                        currentDraft
                                                    } else {
                                                        result.text.ifBlank { currentDraft }
                                                    }
                                                    if (finalDraft != currentDraft) {
                                                        viewModel.onInputTextChanged(finalDraft)
                                                    }
                                                    performSend(finalDraft)
                                                }
                                            } else {
                                                performSend(inputText)
                                            }
                                        }
                                        SendHoldCircleButton(
                                            diameter = 44.dp,
                                            iconSize = 19.dp,
                                            isEnabled = isEnabled,
                                            canAlternateSend = canAlternateSend,
                                            alternateTargetsImmediate = alternateTargetsImmediate,
                                            colors = colors,
                                            onTapSend = {
                                                triggerSendWithOverride(SendDeliveryOverride.AUTO)
                                            },
                                            onLongPressAlternateSend = {
                                                haptic.medium()
                                                triggerSendWithOverride(
                                                    if (alternateTargetsImmediate) SendDeliveryOverride.IMMEDIATE
                                                    else SendDeliveryOverride.QUEUE
                                                )
                                            }
                                        )
                                    }
                                    isActivelyRunning && uiState.isPostSendStopGuarded -> {
                                        // 发送后 0.65s 防误触保护态：防止手指连点把刚发送的任务点成停止
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .clip(CircleShape)
                                                .background(colors.surfaceVariant)
                                                .border(0.8.dp, colors.border.copy(alpha = 0.6f), CircleShape)
                                                .semantics {
                                                    role = Role.Button
                                                    contentDescription = "停止".loc
                                                    disabled()
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(15.dp)
                                                    .clip(RoundedCornerShape(3.dp))
                                                    .background(colors.textSecondary.copy(alpha = 0.35f))
                                            )
                                        }
                                    }
                                    isActivelyRunning -> {
                                        // Stop button: 44.dp circle, matches iOS stop button (gray circle with red stop square)
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .shadow(
                                                    elevation = 2.dp,
                                                    shape = CircleShape,
                                                    ambientColor = Color.Black.copy(alpha = 0.05f),
                                                    spotColor = colors.accentRed.copy(alpha = 0.25f)
                                                )
                                                .clip(CircleShape)
                                                .background(colors.surfaceVariant)
                                                .border(0.8.dp, colors.border, CircleShape)
                                                .semantics {
                                                    contentDescription = "停止".loc
                                                }
                                                .clickable(role = Role.Button) {
                                                    dismissKeyboard()
                                                    requestCancelExecution()
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(15.dp)
                                                    .clip(RoundedCornerShape(3.dp))
                                                    .background(colors.accentRed)
                                            )
                                        }
                                    }
                                    else -> {
                                        // Voice Mode button: soft translucent Indigo surface aligned with active theme (incl. Nord)
                                        val voiceBg = colors.accentIndigo.copy(
                                            alpha = if (colors.isDark) (if (colors.useNord) 0.22f else 0.20f) else 0.12f
                                        )
                                        val voiceBorder = colors.accentIndigo.copy(
                                            alpha = if (colors.isDark) (if (colors.useNord) 0.34f else 0.30f) else 0.18f
                                        )
                                        val voiceTint = if (colors.isDark) {
                                            androidx.compose.ui.graphics.lerp(colors.accentIndigo, Color.White, 0.44f)
                                        } else {
                                            colors.accentIndigo
                                        }
                                        val voiceBtnDesc = resolveVoiceModeAccessibilityLabel(isDictating)
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .clip(CircleShape)
                                                .background(voiceBg)
                                                .border(0.8.dp, voiceBorder, CircleShape)
                                                .semantics {
                                                    contentDescription = voiceBtnDesc
                                                }
                                                .combinedClickable(
                                                    role = Role.Button,
                                                    onLongClickLabel = if (!isDictating) "开始语音听写".loc else null,
                                                    onClick = {
                                                        haptic.medium()
                                                        dismissKeyboard()
                                                        if (isDictating) {
                                                            dictationManager.stop()
                                                        } else {
                                                            launchVoiceCall()
                                                        }
                                                    },
                                                    onLongClick = if (!isDictating) {
                                                        {
                                                            haptic.heavy()
                                                            dismissKeyboard()
                                                            toggleDictation()
                                                        }
                                                    } else null
                                                ),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            AntigravityVoiceIcon(
                                                modifier = Modifier.size(22.dp),
                                                tint = voiceTint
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
            }
    }
}

internal fun resolveInlineMicAccessibilityLabel(isDictating: Boolean): String =
    if (isDictating) "停止语音听写".loc else "语音输入".loc

internal fun resolveVoiceModeAccessibilityLabel(isDictating: Boolean): String =
    if (isDictating) "停止语音听写".loc else "实时语音对话".loc

internal fun resolveSendPrimaryAccessibilityLabel(
    canAlternateSend: Boolean,
    alternateTargetsImmediate: Boolean
): String = when {
    canAlternateSend && alternateTargetsImmediate -> "加入队列".loc
    canAlternateSend -> "立即发送".loc
    else -> "发送".loc
}

internal fun resolveSendAlternateAccessibilityLabel(alternateTargetsImmediate: Boolean): String =
    if (alternateTargetsImmediate) "立即发送".loc else "加入队列".loc

@Composable
internal fun SendHoldCircleButton(
    diameter: androidx.compose.ui.unit.Dp,
    iconSize: androidx.compose.ui.unit.Dp,
    isEnabled: Boolean,
    canAlternateSend: Boolean,
    alternateTargetsImmediate: Boolean,
    colors: com.antigravity.mobile.ui.theme.AppColors,
    onTapSend: () -> Unit,
    onLongPressAlternateSend: () -> Unit,
    showShadow: Boolean = true
) {
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    var isPressing by remember { mutableStateOf(false) }
    var isCharging by remember { mutableStateOf(false) }
    val chargeProgress = remember { Animatable(0f) }
    val latestEnabled by rememberUpdatedState(isEnabled)
    val latestCanAlternate by rememberUpdatedState(canAlternateSend)
    val latestOnTap by rememberUpdatedState(onTapSend)
    val latestOnAlternate by rememberUpdatedState(onLongPressAlternateSend)

    LaunchedEffect(canAlternateSend, isEnabled) {
        if (!canAlternateSend || !isEnabled) {
            isPressing = false
            isCharging = false
            chargeProgress.snapTo(0f)
        }
    }

    val chargeAccent = if (alternateTargetsImmediate) colors.accentOrange else colors.accentIndigo
    val fillColor = when {
        !isEnabled -> colors.surfaceVariant
        isCharging -> chargeAccent
        else -> colors.accentIndigo
    }
    val activeIcon = when {
        isCharging && alternateTargetsImmediate -> Icons.Default.Bolt
        isCharging -> Icons.AutoMirrored.Filled.List
        else -> Icons.Default.ArrowUpward
    }
    val scaleFactor by animateFloatAsState(
        targetValue = when {
            isCharging -> 0.92f
            isPressing -> 0.96f
            else -> 1f
        },
        animationSpec = tween(durationMillis = 120),
        label = "send_btn_scale"
    )
    val accessibilityDesc = resolveSendPrimaryAccessibilityLabel(
        canAlternateSend = canAlternateSend,
        alternateTargetsImmediate = alternateTargetsImmediate
    )
    val alternateActionLabel = resolveSendAlternateAccessibilityLabel(alternateTargetsImmediate)
    val ringMarginPx = with(density) { 18.dp.toPx() }
    val ringStrokePx = with(density) { 2.5.dp.toPx() }

    Box(
        modifier = Modifier
            .size(diameter)
            .semantics(mergeDescendants = true) {
                role = Role.Button
                contentDescription = accessibilityDesc
                if (!isEnabled) {
                    disabled()
                } else {
                    onClick(label = null) {
                        latestOnTap()
                        true
                    }
                    if (canAlternateSend) {
                        onLongClick(label = alternateActionLabel) {
                            latestOnAlternate()
                            true
                        }
                    }
                }
            }
            .pointerInput(Unit) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    if (!latestEnabled) return@awaitEachGesture
                    isPressing = true
                    var alternateFired = false
                    var draggedOut = false
                    var chargeJob: Job? = null

                    if (latestCanAlternate) {
                        chargeJob = scope.launch {
                            delay(110L)
                            if (!latestEnabled || !latestCanAlternate) return@launch
                            isCharging = true
                            chargeProgress.snapTo(0f)
                            chargeProgress.animateTo(
                                targetValue = 1f,
                                animationSpec = tween(durationMillis = 270, easing = LinearEasing)
                            )
                            if (!latestEnabled || !latestCanAlternate) return@launch
                            alternateFired = true
                            isPressing = false
                            isCharging = false
                            chargeProgress.snapTo(0f)
                            latestOnAlternate()
                        }
                    }

                    val maxW = size.width.toFloat()
                    val maxH = size.height.toFloat()
                    while (true) {
                        val event = awaitPointerEvent()
                        val change = event.changes.firstOrNull { it.id == down.id } ?: event.changes.firstOrNull()
                        if (change == null || !change.pressed) {
                            val insideOnUp = change != null &&
                                change.position.x >= -ringMarginPx && change.position.x <= maxW + ringMarginPx &&
                                change.position.y >= -ringMarginPx && change.position.y <= maxH + ringMarginPx
                            chargeJob?.cancel()
                            isPressing = false
                            isCharging = false
                            scope.launch { chargeProgress.snapTo(0f) }
                            if (!alternateFired && !draggedOut && insideOnUp && latestEnabled) {
                                change?.consume()
                                latestOnTap()
                            }
                            break
                        }
                        val pos = change.position
                        val inside = pos.x >= -ringMarginPx && pos.x <= maxW + ringMarginPx &&
                            pos.y >= -ringMarginPx && pos.y <= maxH + ringMarginPx
                        if (!inside && !alternateFired) {
                            draggedOut = true
                            chargeJob?.cancel()
                            isPressing = false
                            isCharging = false
                            scope.launch { chargeProgress.snapTo(0f) }
                        }
                    }
                }
            },
        contentAlignment = Alignment.Center
    ) {
        if (isCharging) {
            Canvas(modifier = Modifier.size(diameter + 6.dp)) {
                drawArc(
                    color = chargeAccent,
                    startAngle = -90f,
                    sweepAngle = 360f * chargeProgress.value,
                    useCenter = false,
                    style = Stroke(width = ringStrokePx, cap = StrokeCap.Round)
                )
            }
        }
        Box(
            modifier = Modifier
                .size(diameter)
                .scale(scaleFactor)
                .then(
                    if (showShadow && isEnabled) {
                        Modifier.shadow(
                            elevation = 3.dp,
                            shape = CircleShape,
                            ambientColor = Color.Black.copy(alpha = 0.05f),
                            spotColor = fillColor.copy(alpha = 0.35f)
                        )
                    } else {
                        Modifier
                    }
                )
                .clip(CircleShape)
                .background(fillColor)
                .then(
                    if (!isEnabled) Modifier.border(0.8.dp, colors.border, CircleShape)
                    else Modifier
                ),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = activeIcon,
                contentDescription = null,
                tint = if (isEnabled) Color.White else colors.textSecondary.copy(alpha = 0.5f),
                modifier = Modifier.size(if (isCharging) (iconSize - 1.dp) else iconSize)
            )
        }
    }
}

@Composable
internal fun DictationWaveformBars(
    levels: List<Float>,
    color: Color,
    modifier: Modifier = Modifier,
    barCount: Int = 12,
    maxBarHeight: Dp = 14.dp,
    minBarHeight: Dp = 3.dp
) {
    val sampled = remember(levels, barCount) {
        if (levels.isEmpty()) {
            List(barCount) { 0f }
        } else if (levels.size >= barCount) {
            levels.takeLast(barCount)
        } else {
            List(barCount - levels.size) { 0f } + levels
        }
    }
    Row(
        modifier = modifier.height(maxBarHeight),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(1.5.dp)
    ) {
        sampled.forEachIndexed { idx, rawLevel ->
            val clamped = rawLevel.coerceIn(0f, 1f)
            val animatedLevel by animateFloatAsState(
                targetValue = clamped,
                animationSpec = tween(durationMillis = 80, easing = FastOutSlowInEasing),
                label = "dictationBar_$idx"
            )
            val barHeight = minBarHeight + (maxBarHeight - minBarHeight) * animatedLevel
            Box(
                modifier = Modifier
                    .width(2.dp)
                    .height(barHeight)
                    .clip(RoundedCornerShape(1.dp))
                    .background(color.copy(alpha = 0.45f + 0.55f * animatedLevel))
            )
        }
    }
}
