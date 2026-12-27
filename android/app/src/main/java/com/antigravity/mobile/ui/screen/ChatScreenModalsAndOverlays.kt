package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.requestFocusSafely
import com.antigravity.mobile.ui.viewmodel.SendDeliveryOverride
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
import androidx.compose.foundation.ExperimentalFoundationApi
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
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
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
import com.antigravity.mobile.ui.components.GuestShareCreateDialog
import com.antigravity.mobile.ui.components.GuestShareRiskConfirmDialog
import com.antigravity.mobile.ui.components.SideQuestionInlineCardsSection
import com.antigravity.mobile.ui.viewmodel.cancelOrFallbackGuestShareElevatedRisk
import com.antigravity.mobile.ui.viewmodel.confirmGuestShareElevatedRisk
import com.antigravity.mobile.ui.viewmodel.createGuestShareFromPrompt
import com.antigravity.mobile.ui.viewmodel.dismissGuestShareCreatePrompt
import com.antigravity.mobile.ui.viewmodel.dismissGuestShareElevatedRiskOnly
import com.antigravity.mobile.ui.viewmodel.resolveNextQuotaReset5h
import com.antigravity.mobile.ui.viewmodel.schedulePrompt
import com.antigravity.mobile.ui.viewmodel.updateScheduledPrompt


@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun BoxScope.ChatScreenModalsAndOverlays(host: ChatScreenUiHost) {
    with(host) {
    // 对话导轨与大纲导航抽屉 (Antigravity 2.30.0 对齐) — chapters computed lazily only while sheet is open.
    if (showNavigatorSheet) {
        val chapters = remember(turns, uiState.chapterTitles) {
            ConversationTurnBuilder.buildChapters(turns, aiTitles = uiState.chapterTitles)
        }
        LaunchedEffect(Unit) {
            viewModel.refreshChapterTitles(chapters)
        }
        ConversationNavigatorSheet(
            turns = turns,
            chapters = chapters,
            currentTurnIndex = currentTurnIndex,
            isLoadingChapterTitles = uiState.isLoadingChapterTitles,
            onSelectTurn = { turn ->
                showNavigatorSheet = false
                jumpToTurn(turn)
            },
            onSelectMessage = { turn, messageId ->
                showNavigatorSheet = false
                jumpToMessage(turn, messageId)
            },
            onJumpToTop = {
                showNavigatorSheet = false
                val firstTurn = turns.firstOrNull()
                if (firstTurn != null) {
                    jumpToTurn(firstTurn)
                } else {
                    lockedTurnIndex = 1
                    coroutineScope.launch {
                        programmaticScrollGuard.run(settleDelayMs = 40L) {
                            listState.animateScrollToItem(0)
                        }
                    }
                }
            },
            onJumpToBottom = {
                showNavigatorSheet = false
                activeTurnJumpJob?.cancel()
                lockedTurnIndex = null
                coroutineScope.launch {
                    val total = listState.layoutInfo.totalItemsCount
                    if (total > 0) {
                        programmaticScrollGuard.run(settleDelayMs = 40L) {
                            listState.animateScrollToItem(total - 1)
                        }
                    }
                }
            },
            onDismiss = { showNavigatorSheet = false }
        )
    }

    if (showContextAuditSheet) {
        uiState.contextMeter?.let { meter ->
            ContextAuditSheet(
                meter = meter,
                configuredModelName = uiState.activeModelName,
                isRunning = isSessionRunning,
                hasPendingInteraction = hasPendingApproval,
                canCompact = !uiState.cascadeId.startsWith("local_draft_") && uiState.parentConversationId.isNullOrBlank(),
                onCompact = { viewModel.sendCompactCommand() },
                onStartNewSession = onStartNewSession,
                onJumpToMessage = { targetMsgId ->
                    showContextAuditSheet = false
                    activeTurnJumpJob?.cancel()
                    hasUserInteracted = true
                    activeTurnJumpJob = coroutineScope.launch {
                        programmaticScrollGuard.run(settleDelayMs = 50L) {
                            val currentState = viewModel.uiState.value
                            val existingIdx = currentState.messages.indexOfFirst { it.id == targetMsgId }
                            if (existingIdx >= 0) {
                                val hasHeader = if (currentState.hasMore) 1 else 0
                                val scrollIdx = existingIdx + hasHeader
                                listState.animateScrollToItem(scrollIdx)
                                highlightedTurnMessageId = targetMsgId
                            } else {
                                viewModel.loadMessagesThrough(targetMsgId, 0)
                                val updatedState = viewModel.uiState.value
                                val targetIdx = updatedState.messages.indexOfFirst { it.id == targetMsgId }
                                if (targetIdx >= 0) {
                                    val hasHeader = if (updatedState.hasMore) 1 else 0
                                    delay(40L)
                                    listState.scrollToItem(targetIdx + hasHeader)
                                    highlightedTurnMessageId = targetMsgId
                                }
                            }
                        }
                    }
                },
                onDismiss = { showContextAuditSheet = false }
            )
        }
    }

    val rootBrowserCascadeId = uiState.parentConversationId?.takeIf { it.isNotBlank() } ?: uiState.cascadeId

    // MCP 工具与技能看板 / 全局后台任务中心
    if (showMcpSkillsSheet) {
        val hasAnyBgTasks = uiState.runningTasks.isNotEmpty() || uiState.globalBackgroundTasks.isNotEmpty()
        McpSkillsSheet(
            initialTab = mcpSkillsInitialTabOverride ?: if (hasAnyBgTasks) McpSkillsTab.TASKS else McpSkillsTab.MCP,
            currentConversationId = uiState.cascadeId,
            rootConversationId = rootBrowserCascadeId,
            hasActiveSwarm = uiState.swarmBrief?.active == true,
            onSelectConversation = { targetId, targetTitle ->
                openSubagent(
                    com.antigravity.mobile.data.model.SubagentItem(
                        conversationId = targetId,
                        title = targetTitle,
                        status = "running"
                    )
                )
            },
            onTasksChanged = { viewModel.updateGlobalBackgroundTasks(it) },
            onOpenSwarm = { showSwarmSheet = true },
            onCreateAutomationWithPrompt = {
                showMcpSkillsSheet = false
                mcpSkillsInitialTabOverride = null
                onCreateAutomationWithPrompt()
            },
            onAddElementQuote = { snippet ->
                viewModel.addQuote(snippet)
            },
            onDismiss = {
                showMcpSkillsSheet = false
                mcpSkillsInitialTabOverride = null
            }
        )
    }

    // Swarm 蜂群协同看板
    if (showSwarmSheet) {
        SwarmSheet(
            cascadeId = uiState.cascadeId,
            apiClient = viewModel.apiClient,
            onSelectConversation = { targetId ->
                showSwarmSheet = false
                openSubagent(
                    com.antigravity.mobile.data.model.SubagentItem(
                        conversationId = targetId,
                        status = "running"
                    )
                )
            },
            onDismiss = { showSwarmSheet = false }
        )
    }

    val canScheduleInCurrentChat = uiState.cascadeId.isNotBlank() &&
        !uiState.cascadeId.startsWith("local_draft_") &&
        !uiState.cascadeId.startsWith("draft_") &&
        uiState.parentConversationId.isNullOrBlank()

    // "+" attachment panel (camera, recent photos & videos, add file, scheduled prompt) — classic sheet when Glass Popover is OFF
    if (showAttachmentSheet && !useGlassAttachmentPopover) {
        AttachmentPickerSheet(
            remainingImageSlots = (ChatViewModel.MAX_DRAFT_IMAGES - uiState.selectedImages.size).coerceAtLeast(0),
            remainingFileSlots = (com.antigravity.mobile.data.service.AttachmentRules.MAX_FILES_PER_MESSAGE - uiState.selectedFiles.size).coerceAtLeast(0),
            onDismiss = { showAttachmentSheet = false },
            onPhotosPicked = { uris ->
                showAttachmentSheet = false
                viewModel.addAttachmentsFromUris(context, uris)
            },
            onEditedImagePicked = { editedBitmap ->
                showAttachmentSheet = false
                viewModel.addEditedImage(editedBitmap)
            },
            isDocumentScannerSupported = isDocumentScannerSupported,
            onScanDocument = launchDocumentScanner,
            onRecordAudio = launchAudioRecording,
            onOpenCamera = {
                if (androidx.core.content.ContextCompat.checkSelfPermission(
                        context, android.Manifest.permission.CAMERA
                    ) == android.content.pm.PackageManager.PERMISSION_GRANTED
                ) {
                    launchCamera()
                } else {
                    cameraPermissionLauncher.launch(android.Manifest.permission.CAMERA)
                }
            },
            onPickFiles = { filePickerLauncher.launch(arrayOf("*/*")) },
            canSchedulePrompt = canScheduleInCurrentChat,
            scheduledPromptCount = uiState.scheduledMessages.size,
            onOpenSchedulePrompt = {
                dismissKeyboard()
                isInputExpanded = false
                editingScheduledPrompt = null
                showSchedulePromptDialog = true
            }
        )
    }

    // Markdown File Viewer Sheet
    uiState.markdownViewerData?.let { viewerData ->
        val viewerCascadeId = uiState.cascadeId.ifBlank { cascadeId }
        MarkdownViewerSheet(
            data = viewerData,
            onProceed = { viewModel.proceedFromViewer() },
            onDismiss = { viewModel.closeMarkdownViewer() },
            cascadeId = viewerCascadeId,
            urlResolver = { raw -> viewModel.resolveMediaUrl(raw, cascadeIdOverride = viewerCascadeId) },
            onImageClick = { url ->
                if (com.antigravity.mobile.data.service.FileIconResolver.isVideo(url)) {
                    handleFileOrLinkClick(url, "")
                } else {
                    viewModel.openImageViewer(url = url)
                }
            },
            onFileLinkClick = { uri, title ->
                handleFileOrLinkClick(uri, title)
            }
        )
    }

    // Fullscreen Image Viewer Sheet
    uiState.imageViewerData?.let { viewerData ->
        ImageViewerSheet(
            data = viewerData,
            onDismiss = { viewModel.closeImageViewer() },
            onReplaceImage = if (viewerData.isEditableDraft) {
                { index, editedBitmap ->
                    viewModel.replaceDraftImage(index, editedBitmap)
                }
            } else null
        )
    }

    // Document Preview Sheet (PDF, HTML, Office, Text, Jupyter Notebook)
    uiState.previewDocumentFile?.let { docFile ->
        if (docFile.name.endsWith(".ipynb", ignoreCase = true)) {
            val notebookContent by produceState<String?>(initialValue = null, key1 = docFile) {
                value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    try {
                        if (docFile.length() > com.antigravity.mobile.ui.util.WebViewSafety.MAX_INLINE_HTML_PREVIEW_BYTES) {
                            ""
                        } else {
                            docFile.readText(Charsets.UTF_8)
                        }
                    } catch (ce: kotlinx.coroutines.CancellationException) {
                        throw ce
                    } catch (_: Throwable) {
                        ""
                    }
                }
            }
            notebookContent?.let { content ->
                NotebookPreviewDialog(
                    jsonContent = content,
                    fileName = uiState.previewDocumentTitle.ifBlank { docFile.name },
                    onDismiss = { viewModel.closeDocumentPreview() }
                )
            }
        } else {
            DocumentPreviewSheet(
                file = docFile,
                title = uiState.previewDocumentTitle,
                onDismiss = { viewModel.closeDocumentPreview() }
            )
        }
    }

    // WeChat Chat Archive Sheet
    uiState.weChatArchiveItem?.let { archiveItem ->
        WeChatChatArchiveSheet(
            item = archiveItem,
            apiClient = viewModel.apiClient,
            cascadeId = uiState.cascadeId,
            onFallbackToDocumentPreview = {
                viewModel.downloadAndPreviewDocument(archiveItem.uri, archiveItem.fileName)
            },
            onDismiss = { viewModel.closeWeChatArchive() }
        )
    }

    // 会话切换、Agent 运行状态翻转（跑完了）、提交/改动面板关闭后重新探测 Commit / Changes 是否该显示
    val changesSupported = compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.CHANGES)
    LaunchedEffect(uiState.cascadeId, uiState.isRunning, uiState.gitSheet == null, changesSupported, isSessionMismatched) {
        if (!isSessionMismatched) {
            viewModel.refreshActionAvailability(changesSupported)
        }
    }

    // 本会话改动（累计 diff）+ 工作区代码/文件检索
    uiState.changesSheet?.let { sheet ->
        CascadeChangesSheet(
            state = sheet,
            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
            onLoadMore = { viewModel.loadMoreCascadeChanges() },
            onDismiss = { viewModel.closeChangesSheet() }
        )
    }

    // Git 直接提交
    uiState.gitSheet?.let { sheet ->
        GitCommitSheet(
            state = sheet,
            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
            onRefreshGit = { viewModel.openGitSheet() },
            onCommit = { message, paths, push -> viewModel.commitGit(message, paths, push) },
            onRetryPush = { viewModel.retryGitPush() },
            onDelegateToAgent = { viewModel.delegateCommitToAgent() },
            onDismiss = { viewModel.closeGitSheet() }
        )
    }

    if (pendingTurboModeConfirm) {
        AlertDialog(
            onDismissRequest = { pendingTurboModeConfirm = false },
            containerColor = colors.surface,
            title = { Text("开启全自动 (无沙箱)？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "开启后当前对话中的 Agent 将自动执行终端命令并访问工作区外文件（仅作用于当前对话，不影响其他会话）。".loc,
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingTurboModeConfirm = false
                        viewModel.setConversationPermissionMode("turbo") { msg -> phase3Notice = msg }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("确认开启".loc) }
            },
            dismissButton = {
                TextButton(onClick = { pendingTurboModeConfirm = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showStopTaskConfirmDialog) {
        AlertDialog(
            onDismissRequest = { showStopTaskConfirmDialog = false },
            containerColor = colors.surface,
            title = { Text("停止当前任务？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "确定要终止当前正在执行的 Agent 任务吗？".loc,
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        showStopTaskConfirmDialog = false
                        viewModel.cancelExecution()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("确认停止".loc) }
            },
            dismissButton = {
                TextButton(onClick = { showStopTaskConfirmDialog = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showErrorTroubleshootSheet && uiState.errorMessage != null) {
        ErrorTroubleshootSheet(
            rawError = uiState.errorMessage.orEmpty(),
            onDismiss = { showErrorTroubleshootSheet = false },
            onRetry = {
                if (uiState.failedDocumentDownload != null) {
                    showErrorTroubleshootSheet = false
                    viewModel.retryFailedDocumentDownload()
                } else {
                    viewModel.clearError()
                    viewModel.retryLoadMessages()
                }
            },
            onStartNewSession = {
                viewModel.clearError()
                onStartNewSession()
            },
            onRunLinkProbe = { viewModel.runLinkProbe() },
            onProbeUpstreamLaunch = { viewModel.probeUpstreamLaunchCapability() },
            onLaunchUpstream = { targetHint, onStatus ->
                viewModel.launchUpstreamAndWait(targetHint, onStatus)
            }
        )
    }

    // Confirm Undo Bottom Sheet
    if (uiState.showConfirmUndoSheet) {
        ConfirmUndoBottomSheet(
            message = uiState.activeUndoMessage,
            preview = uiState.revertPreview,
            isLoadingPreview = uiState.isLoadingRevertPreview,
            isReverting = uiState.isReverting,
            errorMessage = uiState.undoErrorMessage,
            onConfirm = { conversationOnly, editedResendText ->
                viewModel.confirmUndo(
                    conversationOnly = conversationOnly,
                    editedResendText = editedResendText
                )
            },
            onDismiss = { viewModel.dismissConfirmUndo() }
        )
    }

    // Downloading Document Progress Dialog
    if (uiState.isDownloadingDocument) {
        val downloadProgress by viewModel.documentDownloadProgress.collectAsState()
        androidx.compose.ui.window.Dialog(onDismissRequest = { viewModel.cancelDocumentDownload() }) {
            Surface(
                shape = RoundedCornerShape(14.dp),
                color = colors.surface,
                tonalElevation = 6.dp,
                modifier = Modifier.padding(24.dp)
            ) {
                Column(
                    modifier = Modifier.padding(20.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    if (downloadProgress > 0f) {
                        val animatedProgress by animateFloatAsState(
                            targetValue = downloadProgress.coerceIn(0f, 1f),
                            animationSpec = tween(durationMillis = 120, easing = FastOutSlowInEasing),
                            label = "documentDownloadProgress"
                        )
                        LinearProgressIndicator(
                            progress = { animatedProgress },
                            color = colors.accentIndigo,
                            modifier = Modifier.fillMaxWidth()
                        )
                    } else {
                        LinearProgressIndicator(
                            color = colors.accentIndigo,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                    Text(
                        text = "正在下载 %s...".loc(uiState.downloadingDocumentName.orEmpty()),
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center
                    )
                    TextButton(onClick = { viewModel.cancelDocumentDownload() }) {
                        Text("取消".loc, color = colors.textMuted)
                    }
                }
            }
        }
    }

    // Confirm send queued message now while background work is active
    if (showSendQueuedNowConfirmDialog) {
        AlertDialog(
            onDismissRequest = {
                showSendQueuedNowConfirmDialog = false
                queuedItemToSendNow = null
                pendingSendAllMergedConfirm = false
                pendingForceImmediateDraftConfirm = false
            },
            title = {
                Text(
                    text = "后台任务正在执行".loc,
                    fontWeight = FontWeight.Bold,
                    fontSize = 17.sp,
                    color = colors.textPrimary
                )
            },
            text = {
                Text(
                    text = "当前有正在运行的后台命令或子代理。立即发送将提前触发下一轮对话，可能会导致后台任务被中断或产生冲突。确定仍要立即发送吗？".loc,
                    fontSize = 14.sp,
                    color = colors.textSecondary,
                    lineHeight = 20.sp
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val forceDraft = pendingForceImmediateDraftConfirm
                        val sendAll = pendingSendAllMergedConfirm
                        val item = queuedItemToSendNow
                        showSendQueuedNowConfirmDialog = false
                        queuedItemToSendNow = null
                        pendingSendAllMergedConfirm = false
                        pendingForceImmediateDraftConfirm = false
                        if (forceDraft) {
                            dismissKeyboard()
                            isInputExpanded = false
                            viewModel.sendCurrentMessage(deliveryOverride = SendDeliveryOverride.IMMEDIATE)
                        } else if (sendAll) {
                            viewModel.sendAllQueuedMergedNow()
                        } else if (item != null) {
                            viewModel.sendQueuedMessageNow(item)
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.accentRed)
                ) {
                    Text("仍要立即发送".loc, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = {
                        showSendQueuedNowConfirmDialog = false
                        queuedItemToSendNow = null
                        pendingSendAllMergedConfirm = false
                        pendingForceImmediateDraftConfirm = false
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface,
            shape = RoundedCornerShape(16.dp)
        )
    }

    // 动态多智能体工作流预设模板选择抽屉 (WorkflowTemplateSheet)
    LaunchedEffect(showWorkflowTemplateSheet) {
        if (showWorkflowTemplateSheet) {
            viewModel.ensureSlashCommands()
        }
    }
    if (showWorkflowTemplateSheet) {
        WorkflowTemplateSheet(
            onDismissRequest = {
                showWorkflowTemplateSheet = false
                workflowSheetStartEditing = false
            },
            onSelectTemplate = { prompt ->
                showWorkflowTemplateSheet = false
                workflowSheetStartEditing = false
                applyWorkflowTemplate(prompt)
            },
            initialEditing = workflowSheetStartEditing,
            slashCommands = uiState.slashCommands,
            onTemplatesChanged = { workflowTemplates = it }
        )
    }

    // 工作流子智能体原位详情半屏抽屉 (SubagentDetailBottomSheet)
    selectedWorkflowSubagent?.let { sa ->
        SubagentDetailBottomSheet(
            subagent = sa,
            onDismissRequest = { selectedWorkflowSubagent = null },
            rootConversationId = rootBrowserCascadeId,
            confirmBeforeStop = confirmBeforeStop,
            onStopSubagent = { item ->
                viewModel.stopSubagent(item.conversationId)
            },
            onAskBtw = { quote ->
                btwAnchorStepIndex = null
                btwAnchorPreview = null
                btwSelectedQuote = quote
                showBtwSheet = true
            }
        )
    }

    selectedGitHubPRUrl?.let { prUrl ->
        GitHubPRDetailBottomSheet(
            prUrl = prUrl,
            onDismiss = { selectedGitHubPRUrl = null },
            onOpenInBrowser = { targetUrl ->
                com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, targetUrl)
            }
        )
    }

    hostBrowserTakeoverUrl?.let { targetUrl ->
        BrowserViewerDialog(
            cascadeId = rootBrowserCascadeId,
            initialUrl = targetUrl,
            onDismiss = { hostBrowserTakeoverUrl = null }
        )
    }

    pendingExternalLink?.let { pending ->
        ExternalLinkActionSheet(
            action = pending,
            onOpenLink = { confirmed ->
                // ExternalLinkActionSheet already triggered haptic.light() on row tap.
                dismissKeyboard()
                val clean = confirmed.url.trim()
                if (DevPreviewUrlHelper.isLocalhostDevUrl(clean)) {
                    handleFileOrLinkClick(clean, confirmed.label ?: clean)
                } else if (isExternalWebUrl(clean) && isSafeExternalHttpUrl(clean)) {
                    if (GitHubPRLinkExtractor.parseUrl(clean) != null) {
                        selectedGitHubPRUrl = clean
                    } else {
                        com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, clean)
                    }
                } else {
                    handleFileOrLinkClick(confirmed.url, confirmed.label ?: confirmed.url)
                }
            },
            onPreviewLocalhost = { confirmed ->
                dismissKeyboard()
                handleFileOrLinkClick(confirmed.url.trim(), confirmed.label ?: confirmed.url.trim())
            },
            onTakeoverInHostBrowser = { confirmed ->
                dismissKeyboard()
                hostBrowserTakeoverUrl = confirmed.url.trim()
            },
            onCopied = { msg ->
                if (pendingExternalLinkFromModal) {
                    android.widget.Toast.makeText(context, msg, android.widget.Toast.LENGTH_SHORT).show()
                } else {
                    textCopiedHintMessage = msg
                    textCopiedHintNonce += 1
                    textCopiedHintVisible = true
                }
            },
            onDismiss = {
                pendingExternalLink = null
                pendingExternalLinkFromModal = false
            }
        )
    }

    CopiedHint(
        visible = textCopiedHintVisible,
        message = textCopiedHintMessage,
        nonce = textCopiedHintNonce,
        onHidden = { textCopiedHintVisible = false }
    )

    pendingForkStepIndex?.let { forkStep ->
        val runFork: (Boolean) -> Unit = { createWorktree ->
            pendingForkStepIndex = null
            showPromoteSideQuestionDialog = false
            val snapshot = uiState
            viewModel.forkConversationAt(forkStep, createWorktree) { newId ->
                viewModel.prepareSession(
                    cascadeId = newId,
                    initialTitle = "%s (分支)".loc(snapshot.title),
                    isNewConversation = false,
                    workspaceName = snapshot.workspaceName
                )
            }
        }
        AlertDialog(
            onDismissRequest = { pendingForkStepIndex = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "从此处分叉对话".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        text = "选择在当前文件夹继续分叉，或创建独立 Git Worktree 隔离修改。".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary
                    )
                    Button(
                        onClick = { runFork(false) },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("在当前文件夹中分叉".loc)
                    }
                    OutlinedButton(
                        onClick = { runFork(true) },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text("在新 Git Worktree 中分叉".loc)
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { pendingForkStepIndex = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showPromoteSideQuestionDialog) {
        val canPromoteWithWorktree = !uiState.workspaceFolder.isNullOrBlank() ||
            !uiState.gitBranch.isNullOrBlank() ||
            (uiState.workspaceName.isNotBlank() && uiState.workspaceName != "Chat")
        val runPromote: (Boolean) -> Unit = { createWorktree ->
            showPromoteSideQuestionDialog = false
            viewModel.promoteSideQuestionToStandalone(createWorktree) { newId, resolvedTitle ->
                onOpenConversation(newId, resolvedTitle)
            }
        }
        AlertDialog(
            onDismissRequest = { showPromoteSideQuestionDialog = false },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "转为独立对话".loc,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        text = "保留当前旁路上下文与全部回复并创建独立会话，原旁路记录将自动清理。".loc,
                        fontSize = 13.sp,
                        color = colors.textSecondary
                    )
                    Button(
                        onClick = { runPromote(false) },
                        modifier = Modifier.fillMaxWidth(),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = colors.accentIndigo,
                            contentColor = Color.White
                        )
                    ) {
                        Text("在当前工作区继续".loc)
                    }
                    if (canPromoteWithWorktree) {
                        OutlinedButton(
                            onClick = { runPromote(true) },
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text("在新建 Git Worktree 中继续".loc)
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { showPromoteSideQuestionDialog = false }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    if (showBtwSheet) {
        BtwSideQuestionBottomSheet(
            parentCascadeId = uiState.cascadeId,
            parentTitle = uiState.title,
            parentModelId = uiState.activeModel,
            availableModels = modelCatalog?.models.orEmpty(),
            anchorStepIndex = btwAnchorStepIndex,
            anchorPreview = btwAnchorPreview,
            selectedQuote = btwSelectedQuote,
            existingBranches = uiState.sideQuestions,
            onOpenBranch = { targetId, targetTitle ->
                openChildConversation(targetId, targetTitle)
            },
            onStartBranch = { question, stepIdx, quote, model ->
                viewModel.startBtwAndOpen(question = question, stepIndex = stepIdx, quote = quote, model = model) { newId, newTitle ->
                    openChildConversation(newId, newTitle)
                }
            },
            onDismiss = {
                showBtwSheet = false
                btwAnchorStepIndex = null
                btwAnchorPreview = null
                btwSelectedQuote = null
            }
        )
    }

    uiState.guestShareCreatePrompt?.let { sharePrompt ->
        GuestShareCreateDialog(
            prompt = sharePrompt,
            isBusy = uiState.isGuestShareBusy,
            onDismiss = { viewModel.dismissGuestShareCreatePrompt() },
            onConfirm = { ttlSeconds ->
                haptic.light()
                viewModel.createGuestShareFromPrompt(context = context, ttlSeconds = ttlSeconds) { msg ->
                    phase3Notice = msg
                }
            }
        )
    }

    uiState.guestShareRiskPrompt?.let { riskPrompt ->
        GuestShareRiskConfirmDialog(
            prompt = riskPrompt,
            isBusy = uiState.isGuestShareBusy,
            onDismiss = { viewModel.dismissGuestShareElevatedRiskOnly() },
            onFallbackOrCancel = {
                haptic.light()
                viewModel.cancelOrFallbackGuestShareElevatedRisk { msg ->
                    phase3Notice = msg
                }
            },
            onConfirmProceed = {
                haptic.light()
                viewModel.confirmGuestShareElevatedRisk { msg ->
                    phase3Notice = msg
                }
            }
        )
    }

    // iOS 对齐的模型上拉右滑二级选择器
    com.antigravity.mobile.ui.components.ModelSlidePickerOverlay(
        state = modelSlidePickerState,
        onSelectModel = { viewModel.selectModel(it) },
        isRunning = uiState.isRunning
    )

    // 当前对话权限长按上滑快速选择器
    com.antigravity.mobile.ui.components.PermissionSlidePickerOverlay(
        state = permissionSlidePickerState,
        isRunning = uiState.isRunning,
        onSelectMode = { chosen ->
            showToolsPermissionTip = false
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(context)
            viewModel.setConversationPermissionMode(chosen) { msg -> phase3Notice = msg }
        }
    )

    // Workflow 长按上滑快捷模板菜单
    com.antigravity.mobile.ui.components.WorkflowSlidePickerOverlay(
        state = workflowSlidePickerState,
        onSelectTemplate = { prompt ->
            applyWorkflowTemplate(prompt)
        },
        onOpenSetup = {
            dismissKeyboard()
            workflowSheetStartEditing = true
            showWorkflowTemplateSheet = true
        }
    )

    // Commit / PR 长按上滑快捷提交命令菜单
    com.antigravity.mobile.ui.components.CommitSlidePickerOverlay(
        state = commitSlidePickerState,
        onSelect = { cmd ->
            viewModel.onInputTextChanged(cmd)
        }
    )

    // 非破坏性长文本编辑浮层（叠加在 Scaffold 之上，不卸载 LazyColumn、保留滚动位置与审批卡）
    if (isInputExpanded) {
        ChatScopedBoundary {
        val inputText by viewModel.inputText.collectAsStateWithLifecycle()
        val inputFieldValue = composerState.fieldValue
        val activeSlashMatch = composerState.activeSlashMatch
        val overlayActivelyRunning = uiState.isRunning
            || uiState.isAwaitingResponse
            || uiState.runningTasks.hasBlockingTasks
            || uiState.subagents.any { it.isRunning }
            || uiState.queuedMessages.isNotEmpty()
        val overlayHasSendable = inputText.isNotBlank() ||
            uiState.selectedImages.isNotEmpty() ||
            uiState.selectedFiles.isNotEmpty() ||
            uiState.selectedSlashCommands.isNotEmpty() ||
            uiState.selectedContextItems.isNotEmpty()
        val overlayHasUnuploaded = uiState.selectedFiles.any { !it.isUploaded }
        val overlaySendEnabled = overlayHasSendable && !overlayHasUnuploaded
        val overlaySlashQuery = activeSlashMatch?.query?.takeIf { !composerState.isSlashPickerDismissed }

        LaunchedEffect(Unit) {
            delay(40L)
            if (expandedFocusRequester.requestFocusSafely()) {
                keyboardController?.show()
            }
        }

        fun insertOverlayTrigger(symbol: String) {
            val currentFv = composerState.fieldValue
            if (currentFv.composition != null) return
            val cur = currentFv.text
            val pos = if (currentFv.selection.collapsed) {
                currentFv.selection.start.coerceIn(0, cur.length)
            } else {
                currentFv.selection.end.coerceIn(0, cur.length)
            }
            val prefix = cur.substring(0, pos)
            val suffix = cur.substring(pos)
            var toInsert = symbol
            val prev = prefix.lastOrNull()
            if (prev != null) {
                val needsSpace = if (symbol == "@") {
                    (prev.code < 128 && prev.isLetterOrDigit()) || prev == '@' || prev == '.' || prev == '_' || prev == '-'
                } else {
                    (prev.code < 128 && prev.isLetterOrDigit()) || prev == '/' || prev == ':' || prev == '.' || prev == '_' || prev == '-'
                }
                if (needsSpace) toInsert = " $symbol"
            }
            val updated = prefix + toInsert + suffix
            val nextPos = (prefix + toInsert).length
            composerState.pendingSlashCursor = nextPos
            composerState.fieldValue = TextFieldValue(text = updated, selection = TextRange(nextPos))
            viewModel.onInputTextChanged(updated)
            if (expandedFocusRequester.requestFocusSafely()) {
                keyboardController?.show()
            }
        }

        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.34f))
                .clickable(
                    interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                    indication = null
                ) {
                    dismissKeyboard()
                    isInputExpanded = false
                }
        ) {
            Surface(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .padding(top = 12.dp)
                    .imePadding()
                    .navigationBarsPadding()
                    .clickable(
                        interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                        indication = null
                    ) {},
                shape = RoundedCornerShape(topStart = 20.dp, topEnd = 20.dp),
                color = colors.background,
                shadowElevation = 12.dp
            ) {
                Column(modifier = Modifier.fillMaxSize()) {
                    // 极简顶栏
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            modifier = Modifier.weight(1f).padding(end = 8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = "长文本编辑".loc,
                                color = colors.textPrimary,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            Spacer(modifier = Modifier.width(8.dp))
                            Box(
                                modifier = Modifier
                                    .size(28.dp)
                                    .clip(CircleShape)
                                    .background(colors.surfaceVariant)
                                    .clickable {
                                        haptic.light()
                                        dismissKeyboard()
                                        if (useGlassAttachmentPopover) {
                                            showAttachmentSheet = !showAttachmentSheet
                                        } else {
                                            showAttachmentSheet = true
                                        }
                                    },
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.AttachFile,
                                    contentDescription = "添加附件".loc,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                        }
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo.copy(alpha = 0.12f))
                                .clickable {
                                    haptic.light()
                                    isInputExpanded = false
                                }
                                .padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.CloseFullscreen,
                                contentDescription = "收起全屏编辑".loc,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = "收起".loc,
                                color = colors.accentIndigo,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.4f), thickness = 0.5.dp)

                    // 紧凑附件汇总条（含图片缩略图、附件与上下文引用）
                    if (uiState.selectedImages.isNotEmpty() || uiState.selectedContextItems.isNotEmpty() || uiState.selectedFiles.isNotEmpty()) {
                        val expVideoFiles = remember(uiState.selectedFiles) { uiState.selectedFiles.filter { it.isVideo } }
                        val expDocFiles = remember(uiState.selectedFiles) { uiState.selectedFiles.filter { !it.isVideo } }
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 6.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (uiState.selectedImages.isNotEmpty() || expVideoFiles.isNotEmpty()) {
                                LazyRow(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 16.dp),
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    itemsIndexed(uiState.selectedImages, key = { _, img -> "exp_${img.id}" }) { index, img ->
                                        Box(modifier = Modifier.padding(top = 8.dp, end = 8.dp)) {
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
                                    items(expVideoFiles, key = { "exp_vid_${it.id}" }) { vid ->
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
                            if (uiState.selectedContextItems.isNotEmpty()) {
                                ComposerContextAttachmentsBar(
                                    items = uiState.selectedContextItems,
                                    onRemove = { viewModel.removeContextMention(it) },
                                    horizontalPadding = 16.dp
                                )
                            }
                            if (expDocFiles.isNotEmpty()) {
                                LazyRow(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 16.dp),
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    items(expDocFiles, key = { it.id }) { file ->
                                        AttachmentFileChip(
                                            file = file,
                                            onRemove = { viewModel.removeFile(file.id) },
                                            onRetry = { viewModel.retryFileUpload(file.id) }
                                        )
                                    }
                                }
                            }
                        }
                        HorizontalDivider(color = colors.separator.copy(alpha = 0.3f), thickness = 0.5.dp)
                    }

                    // Cross-device Roaming Draft non-blocking conflict banner in full-screen editor
                    ChatDraftConflictBannerSlot(viewModel = viewModel)

                    // 全高编辑区 + 悬浮 `/` 与 `@` 弹窗
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                    ) {
                        val editorScrollState = rememberScrollState()
                        BasicTextField(
                            value = inputFieldValue,
                            onValueChange = { newValue ->
                                composerState.fieldValue = newValue
                                if (newValue.text != inputText) {
                                    viewModel.onInputTextChanged(newValue.text)
                                }
                            },
                            modifier = Modifier
                                .fillMaxSize()
                                .focusRequester(expandedFocusRequester)
                                .onFocusChanged { focusState ->
                                    if (focusState.isFocused != isExpandedInputFocused) {
                                        isExpandedInputFocused = focusState.isFocused
                                    }
                                }
                                .verticalScroll(editorScrollState)
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            textStyle = TextStyle(
                                color = colors.textPrimary,
                                fontSize = 16.5.sp,
                                lineHeight = 24.sp
                            ),
                            cursorBrush = SolidColor(colors.accentIndigo),
                            decorationBox = { innerTextField ->
                                Box(modifier = Modifier.fillMaxSize()) {
                                    if (inputText.isEmpty()) {
                                        Text(
                                            text = if (overlayActivelyRunning && !isImmediateDeliveryStrategy) "向队列添加指令...".loc else "输入较长指令，支持 @ 引用上下文或 / 调用命令...".loc,
                                            color = colors.textMuted,
                                            fontSize = 16.sp,
                                            lineHeight = 24.sp
                                        )
                                    }
                                    innerTextField()
                                }
                            }
                        )

                        if (overlaySlashQuery != null && !uiState.showMentionPicker) {
                            SlashCommandPicker(
                                commands = com.antigravity.mobile.data.model.SlashCommandFilter.filter(uiState.slashCommands, overlaySlashQuery),
                                selectedNames = uiState.selectedSlashCommands.map { it.name }.toSet(),
                                isLoading = uiState.isLoadingSlashCommands,
                                onSelect = {
                                    composerState.isSlashPickerDismissed = false
                                    val cursorForStrip = activeSlashMatch?.endIndex ?: inputFieldValue.selection.start
                                    if (it.name.equals("workflow", ignoreCase = true)) {
                                        val nextCursor = viewModel.stripTrailingSlashQuery(cursorForStrip)
                                        composerState.pendingSlashCursor = nextCursor
                                        isInputExpanded = false
                                        showWorkflowTemplateSheet = true
                                    } else {
                                        com.antigravity.mobile.ui.components.SlashUsageLocalStore.record(context, it.name)
                                        val nextCursor = viewModel.selectSlashCommand(it, cursorForStrip)
                                        composerState.pendingSlashCursor = nextCursor
                                    }
                                },
                                onDismiss = { composerState.isSlashPickerDismissed = true },
                                modifier = Modifier
                                    .align(Alignment.BottomCenter)
                                    .padding(horizontal = 8.dp, vertical = 6.dp)
                            )
                        }

                        if (uiState.showMentionPicker) {
                            ContextMentionPicker(
                                candidates = uiState.mentionCandidates,
                                selectedItems = uiState.selectedContextItems,
                                query = uiState.mentionQuery,
                                isLoading = uiState.isLoadingMentions,
                                maxHeight = 260.dp,
                                onQueryChange = { viewModel.searchContextMentions(it) },
                                onSelect = { item ->
                                    val cursor = if (inputFieldValue.selection.collapsed) inputFieldValue.selection.start else inputText.length
                                    val (stripped, nextCursor) = com.antigravity.mobile.data.model.SlashCommandFilter.stripActiveAtMention(inputText, cursor)
                                    if (stripped != inputText) {
                                        composerState.pendingSlashCursor = nextCursor
                                        viewModel.onInputTextChanged(stripped)
                                    }
                                    viewModel.addContextMention(item)
                                },
                                onDismiss = { viewModel.closeMentionPicker(userDismissed = true) },
                                modifier = Modifier
                                    .align(Alignment.BottomCenter)
                                    .padding(horizontal = 8.dp, vertical = 6.dp)
                            )
                        }
                    }

                    HorizontalDivider(color = colors.separator.copy(alpha = 0.35f), thickness = 0.5.dp)

                    // 克制底栏：@ 引用 / 命令 + 字数 + 收起键盘 + 发送/保护态/停止
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.surfaceVariant)
                                .clickable {
                                    haptic.light()
                                    viewModel.isMentionPickerDismissedForCurrentAt = false
                                    insertOverlayTrigger("@")
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Text("@", color = colors.accentIndigo, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
                            Text("引用".loc, color = colors.textSecondary, fontSize = 11.5.sp, fontWeight = FontWeight.Medium, maxLines = 1, softWrap = false)
                        }

                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.surfaceVariant)
                                .clickable {
                                    haptic.light()
                                    composerState.isSlashPickerDismissed = false
                                    insertOverlayTrigger("/")
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Text("/", color = colors.accentIndigo, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
                            Text("命令".loc, color = colors.textSecondary, fontSize = 11.5.sp, fontWeight = FontWeight.Medium, maxLines = 1, softWrap = false)
                        }

                        Spacer(modifier = Modifier.weight(1f))

                        if (inputText.isNotEmpty()) {
                            Text(
                                text = "%d 字".loc(inputText.length),
                                color = colors.textSecondary,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                                softWrap = false
                            )
                        }

                        if (isImeVisible) {
                            Box(
                                modifier = Modifier
                                    .size(28.dp)
                                    .clip(CircleShape)
                                    .background(colors.surfaceVariant)
                                    .clickable { dismissKeyboard() },
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.KeyboardHide,
                                    contentDescription = "收起键盘".loc,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(15.dp)
                                )
                            }
                        }

                        if (enableVoiceMode && !isInVoiceCall) {
                            val expandedMicActive = isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC
                            Box(
                                modifier = Modifier
                                    .size(30.dp)
                                    .clip(CircleShape)
                                    .background(if (expandedMicActive) colors.accentIndigo else colors.surfaceVariant)
                                    .clickable {
                                        haptic.light()
                                        if (isDictating) {
                                            dictationManager.stop()
                                        } else {
                                            requestStartDictation(
                                                com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC,
                                                false
                                            )
                                        }
                                    },
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Mic,
                                    contentDescription = "语音输入".loc,
                                    tint = if (expandedMicActive) Color.White else colors.textSecondary,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                        }

                        when {
                            overlayHasSendable || !overlayActivelyRunning -> {
                                val overlayIsBtw = run {
                                    val slashCmds = uiState.selectedSlashCommands
                                    (slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)) ||
                                        (slashCmds.isEmpty() && com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(inputText.trim()) != null)
                                }
                                val overlayIsDraftCid = uiState.cascadeId.isBlank() || uiState.cascadeId.startsWith("local_draft_") || uiState.cascadeId.startsWith("draft_")
                                val overlayBusyOrQueued = overlayActivelyRunning || uiState.queuedMessages.isNotEmpty()
                                val overlayCanAlternate = overlaySendEnabled && overlayBusyOrQueued && !overlayIsDraftCid && !overlayIsBtw
                                val overlayAltTargetsImmediate = !isImmediateDeliveryStrategy
                                val triggerExpandedSend: (SendDeliveryOverride) -> Unit = { deliveryOverride ->
                                    val trimmedSend = inputText.trim()
                                    val slashCmds = uiState.selectedSlashCommands
                                    val isSlashBtw = slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)
                                    val parsedTypedBtw = if (slashCmds.isEmpty()) com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(trimmedSend) else null
                                    if (isSlashBtw || parsedTypedBtw != null) {
                                        haptic.light()
                                        dismissKeyboard()
                                        isInputExpanded = false
                                        val q = if (isSlashBtw) trimmedSend else (parsedTypedBtw ?: "")
                                        val hasExtras = uiState.selectedImages.isNotEmpty() || uiState.selectedFiles.isNotEmpty() || uiState.selectedContextItems.isNotEmpty()
                                        val cid = uiState.cascadeId
                                        val isDraftCid = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
                                        if (!viewModel.checkFilesReadyForBtw()) {
                                            // attachmentNotice already updated; keep draft intact
                                        } else if ((q.isNotEmpty() || hasExtras) && !isDraftCid) {
                                            val snap = viewModel.consumeDraftForBtw(inputText)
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
                                        if (deliveryOverride == SendDeliveryOverride.IMMEDIATE && hasActiveBgWork && !overlayIsDraftCid) {
                                            queuedItemToSendNow = null
                                            pendingSendAllMergedConfirm = false
                                            pendingForceImmediateDraftConfirm = true
                                            showSendQueuedNowConfirmDialog = true
                                        } else {
                                            haptic.light()
                                            dismissKeyboard()
                                            isInputExpanded = false
                                            viewModel.sendCurrentMessage(deliveryOverride = deliveryOverride)
                                        }
                                    }
                                }
                                SendHoldCircleButton(
                                    diameter = 36.dp,
                                    iconSize = 17.dp,
                                    isEnabled = overlaySendEnabled,
                                    canAlternateSend = overlayCanAlternate,
                                    alternateTargetsImmediate = overlayAltTargetsImmediate,
                                    colors = colors,
                                    onTapSend = {
                                        triggerExpandedSend(SendDeliveryOverride.AUTO)
                                    },
                                    onLongPressAlternateSend = {
                                        haptic.medium()
                                        triggerExpandedSend(
                                            if (overlayAltTargetsImmediate) SendDeliveryOverride.IMMEDIATE
                                            else SendDeliveryOverride.QUEUE
                                        )
                                    },
                                    showShadow = false
                                )
                            }
                            uiState.isPostSendStopGuarded -> {
                                Box(
                                    modifier = Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .background(colors.surfaceVariant),
                                    contentAlignment = Alignment.Center
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(13.dp)
                                            .clip(RoundedCornerShape(3.dp))
                                            .background(colors.textSecondary.copy(alpha = 0.35f))
                                    )
                                }
                            }
                            else -> {
                                Box(
                                    modifier = Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .background(colors.surfaceVariant)
                                        .clickable {
                                            dismissKeyboard()
                                            requestCancelExecution()
                                        },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(13.dp)
                                            .clip(RoundedCornerShape(3.dp))
                                            .background(colors.accentRed)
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

    // Workbench Module 5: Lightweight Glass Attachment Popover (轻量气泡附件菜单)
    ChatAttachmentGlassPopover(
        visible = showAttachmentSheet && useGlassAttachmentPopover,
        remainingImageSlots = (ChatViewModel.MAX_DRAFT_IMAGES - uiState.selectedImages.size).coerceAtLeast(0),
        remainingFileSlots = (com.antigravity.mobile.data.service.AttachmentRules.MAX_FILES_PER_MESSAGE - uiState.selectedFiles.size).coerceAtLeast(0),
        isDocumentScannerSupported = isDocumentScannerSupported,
        plusButtonOffsetInRoot = plusButtonOffsetInRoot,
        rootContainerSize = rootBoxSize,
        isExpandedComposer = isInputExpanded,
        onDismiss = { showAttachmentSheet = false },
        onOpenCamera = {
            if (androidx.core.content.ContextCompat.checkSelfPermission(
                    context, android.Manifest.permission.CAMERA
                ) == android.content.pm.PackageManager.PERMISSION_GRANTED
            ) {
                launchCamera()
            } else {
                cameraPermissionLauncher.launch(android.Manifest.permission.CAMERA)
            }
        },
        onOpenDocumentScanner = launchDocumentScanner,
        onPickVisualMedia = launchGlassVisualMediaPicker,
        onPickDocuments = { filePickerLauncher.launch(GlassAttachmentMimeTypes.DOCUMENTS) },
        onPickCodeAndMedia = { filePickerLauncher.launch(GlassAttachmentMimeTypes.CODE_AND_MEDIA) },
        onOpenAudioRecorder = launchAudioRecording,
        onPickAllFiles = { filePickerLauncher.launch(GlassAttachmentMimeTypes.ALL_FILES) },
        onOpenContextMention = {
            dismissKeyboard()
            viewModel.openMentionPicker("", manual = true)
        },
        canSchedulePrompt = canScheduleInCurrentChat,
        scheduledPromptCount = uiState.scheduledMessages.size,
        onOpenSchedulePrompt = {
            dismissKeyboard()
            isInputExpanded = false
            editingScheduledPrompt = null
            showSchedulePromptDialog = true
        }
    )

    // Full-screen Scheduled Prompt creation / edit modal
    if (showSchedulePromptDialog) {
        val editing = editingScheduledPrompt
        val draftAttachmentCount = uiState.selectedImages.size +
            uiState.selectedFiles.size +
            uiState.selectedContextItems.size +
            uiState.selectedSlashCommands.size
        SchedulePromptDialog(
            initialText = viewModel.inputText.value,
            initialModelId = uiState.activeModel,
            availableModels = modelCatalog?.models.orEmpty(),
            editingItem = editing,
            lockedAttachmentCount = if (editing != null) editing.effectiveAttachmentCount else draftAttachmentCount,
            existingSchedules = uiState.scheduledMessages,
            graceWindowSec = uiState.scheduledGraceWindowSec,
            resolveQuotaReset5h = { mid -> viewModel.resolveNextQuotaReset5h(mid) },
            onDismiss = {
                showSchedulePromptDialog = false
                editingScheduledPrompt = null
            },
            onSubmit = { text, deliverAtMs, triggerKind, modelId, modelName ->
                if (editing != null) {
                    viewModel.updateScheduledPrompt(
                        item = editing,
                        text = text,
                        deliverAtMs = deliverAtMs,
                        triggerKind = triggerKind,
                        model = modelId,
                        targetModelName = modelName
                    ).onSuccess {
                        phase3Notice = "已更新定时发送".loc
                    }
                } else {
                    viewModel.schedulePrompt(
                        text = text,
                        deliverAtMs = deliverAtMs,
                        triggerKind = triggerKind,
                        model = modelId,
                        targetModelName = modelName,
                        consumeComposerDraft = true
                    ).onSuccess {
                        phase3Notice = "已预约定时发送".loc
                    }
                }
            }
        )
    }
    }
}
