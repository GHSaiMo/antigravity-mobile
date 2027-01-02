package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.viewmodel.refreshDraftSwitchProjects
import com.antigravity.mobile.ui.viewmodel.switchDraftProject
import com.antigravity.mobile.ui.viewmodel.syncDraftSwitchProjectsFromCache
import com.antigravity.mobile.ui.util.loc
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
import com.antigravity.mobile.ui.components.CIWorkflowCard
import com.antigravity.mobile.ui.components.DraftConflictBanner
import com.antigravity.mobile.ui.components.GuestShareControlBar
import com.antigravity.mobile.ui.components.GuestShareStartDivider
import com.antigravity.mobile.ui.components.SideQuestionInlineCardsSection
import com.antigravity.mobile.ui.viewmodel.canShareFromMessage
import com.antigravity.mobile.ui.viewmodel.copyActiveGuestShareUrl
import com.antigravity.mobile.ui.viewmodel.presentGuestShareCreatePrompt
import com.antigravity.mobile.ui.viewmodel.renewGuestShare
import com.antigravity.mobile.ui.viewmodel.revokeGuestShare
import com.antigravity.mobile.ui.viewmodel.switchGuestShareMode


@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun ColumnScope.ChatScreenMessageArea(host: ChatScreenUiHost) {
    with(host) {
            uiState.activeGuestShare?.takeIf { !it.isRevoked }?.let { activeShare ->
                GuestShareControlBar(
                    share = activeShare,
                    isBusy = uiState.isGuestShareBusy,
                    onSwitchMode = { targetMode ->
                        haptic.light()
                        viewModel.switchGuestShareMode(targetMode) { msg -> phase3Notice = msg }
                    },
                    onCopyLink = {
                        haptic.light()
                        viewModel.copyActiveGuestShareUrl(context) { msg -> phase3Notice = msg }
                    },
                    onRenew = {
                        haptic.light()
                        viewModel.renewGuestShare { msg -> phase3Notice = msg }
                    },
                    onRevoke = {
                        haptic.light()
                        viewModel.revokeGuestShare { msg -> phase3Notice = msg }
                    },
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                    effectiveGlobalPermissionMode = uiState.permissionState.effectiveGlobalMode,
                    isPermissionOverridden = uiState.isConversationPermissionOverridden,
                    showPermissionSandboxLabels = uiState.permissionState.showSandboxLabels,
                    isTurnRunning = uiState.isRunning,
                    onSelectPermissionMode = { mode ->
                        haptic.light()
                        viewModel.setConversationPermissionMode(mode) { msg -> phase3Notice = msg }
                    }
                )
            }

            val swarm = uiState.swarmBrief
            if (isShowingSwarmBanner && swarm != null) {
                SwarmBanner(
                    brief = swarm,
                    onClick = { showSwarmSheet = true },
                    onDismiss = {
                        haptic.light()
                        toggleSwarmBannerVisibility(showToastOnHide = true)
                    },
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp)
                )
            }

            uiState.trustStatus?.takeIf { !it.isProjectTrusted }?.let { trust ->
                WorkspaceTrustBanner(
                    status = trust,
                    isUpdating = uiState.isUpdatingTrust,
                    onTrust = {
                        viewModel.trustCurrentProject { msg -> phase3Notice = msg }
                    }
                )
            }

            // Content Area (Loading / Error / Empty / Messages)
            BoxWithConstraints(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
            ) {
                val floatingPopupMaxHeight = (maxHeight - 12.dp).coerceIn(240.dp, 500.dp)
                when {
                    isSessionMismatched && lastOwnedUiState == null -> {
                        // 等待共享 ViewModel 切回本会话期间不挂载 LazyColumn，避免用子代理短列表裁剪父会话 listState
                        Box(modifier = Modifier.fillMaxSize())
                    }
                    uiState.isLoading && uiState.messages.isEmpty() && !uiState.isNewConversation -> {
                        ChatLoadingStateView(
                            progressPercent = uiState.loadingProgressPercent,
                            stageLabel = uiState.loadingStageLabel,
                            stepDetail = uiState.loadingStepDetail
                        )
                    }
                    uiState.errorMessage != null && uiState.messages.isEmpty() && !uiState.isNewConversation -> {
                        ChatErrorStateView(
                            errorMessage = uiState.errorMessage ?: "同步会话历史失败".loc,
                            isTrajectoryError = uiState.isActiveErrorFromTrajectory,
                            trajectoryErrorKind = if (uiState.isActiveErrorFromTrajectory) uiState.trajectoryErrorKind else null,
                            onRetry = { viewModel.retryLoadMessages() },
                            onStartNewSession = onStartNewSession,
                            onRunLinkProbe = { viewModel.runLinkProbe() },
                            onProbeUpstreamLaunch = { viewModel.probeUpstreamLaunchCapability() },
                            onLaunchUpstream = { targetHint, onStatus ->
                                viewModel.launchUpstreamAndWait(targetHint, onStatus)
                            }
                        )
                    }
                    uiState.messages.isEmpty() && !shouldShowThinkingBubble && pendingVoiceBubble == null -> {
                        if (newChatLaunchpadEnabled && uiState.branchOrigin == null) {
                            val isDraft = uiState.cascadeId.isBlank() || uiState.cascadeId.startsWith("local_draft_")
                            val isPure = uiState.workspaceName.isBlank() || uiState.workspaceName == "Chat"
                            NewChatLaunchpadView(
                                cascadeId = uiState.cascadeId,
                                title = uiState.title,
                                workspaceName = uiState.workspaceName,
                                isPureChat = isPure,
                                isDraftConversation = isDraft,
                                gitBranch = uiState.gitBranch,
                                uncommittedFileCount = uiState.uncommittedFileCount,
                                workflowTemplates = workflowTemplates,
                                slashCommands = uiState.slashCommands,
                                isImeVisible = isImeVisible,
                                isInputFocused = isInputFocused,
                                isAwaitingInitialAutoFocus = initialKeyboardLatch && uiState.pendingInteraction == null,
                                onFillPrompt = { prompt ->
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    viewModel.onInputTextChanged(prompt)
                                    if (prompt.contains("[") && prompt.contains("]")) {
                                        composerState.pendingPlaceholderSearchStart = 0
                                        composerState.pendingSelectFirstPlaceholder = true
                                    } else {
                                        composerState.requestInlineInputFocus(
                                            showKeyboard = true,
                                            revealTextEditor = true
                                        )
                                    }
                                },
                                onSelectWorkflowTemplate = { prompt ->
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    applyWorkflowTemplate(prompt)
                                },
                                onSelectSlashCommand = { cmd ->
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    if (cmd.name.equals("workflow", ignoreCase = true) && cmd.definitionPath.isNullOrBlank()) {
                                        dismissKeyboard()
                                        showWorkflowTemplateSheet = true
                                    } else {
                                        viewModel.selectSlashCommand(cmd)
                                        composerState.requestInlineInputFocus(
                                            showKeyboard = true,
                                            revealTextEditor = true
                                        )
                                    }
                                },
                                onSwitchWorkspace = {
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    dismissKeyboard()
                                    onSwitchDraftWorkspace()
                                },
                                onTapDirtyFiles = {
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    if (!isDraft) {
                                        dismissKeyboard()
                                        viewModel.openGitSheet()
                                    } else {
                                        viewModel.onInputTextChanged("请先检查当前未提交的改动，指出潜在风险并给出优化建议".loc)
                                        composerState.requestInlineInputFocus(
                                            showKeyboard = true,
                                            revealTextEditor = true
                                        )
                                    }
                                },
                                onDismissKeyboard = {
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    dismissKeyboard()
                                },
                                onOpenWorkflowTemplates = {
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    dismissKeyboard()
                                    showWorkflowTemplateSheet = true
                                },
                                onPrefetchSlashCommands = { viewModel.ensureSlashCommands() }
                            )
                        } else {
                            val isDraft = uiState.cascadeId.isBlank() ||
                                uiState.cascadeId.startsWith("local_draft_") ||
                                uiState.cascadeId.startsWith("draft_")
                            val canSwitchDraftWorkspace = isDraft && uiState.branchOrigin == null
                            val draftSwitchProjects by viewModel.draftSwitchProjects.collectAsState()
                            val isLoadingDraftSwitchProjects by viewModel.isLoadingDraftSwitchProjects.collectAsState()

                            LaunchedEffect(uiState.cascadeId, canSwitchDraftWorkspace) {
                                if (canSwitchDraftWorkspace) {
                                    viewModel.refreshDraftSwitchProjects(force = false, delayMs = 250L)
                                }
                            }
                            LaunchedEffect(uiState.draftProject) {
                                if (canSwitchDraftWorkspace) {
                                    viewModel.syncDraftSwitchProjectsFromCache()
                                }
                            }

                            ChatEmptyStateView(
                                title = uiState.title,
                                workspaceName = uiState.workspaceName,
                                draftProject = uiState.draftProject,
                                canSwitchDraftWorkspace = canSwitchDraftWorkspace,
                                availableProjects = draftSwitchProjects,
                                isLoadingProjects = isLoadingDraftSwitchProjects,
                                onMenuExpand = {
                                    viewModel.syncDraftSwitchProjectsFromCache()
                                    viewModel.refreshDraftSwitchProjects(force = false)
                                },
                                onSelectProject = { project ->
                                    viewModel.switchDraftProject(project)
                                },
                                onOpenAllWorkspaces = {
                                    hasAutoFocusedForSession = true
                                    initialKeyboardLatch = false
                                    dismissKeyboard()
                                    onSwitchDraftWorkspace()
                                }
                            )
                        }
                    }
                    else -> {
                        androidx.compose.runtime.CompositionLocalProvider(
                            com.antigravity.mobile.ui.components.LocalChatStickyCollapseTracker provides chatStickyCollapseState
                        ) {
                        var lastMeasuredViewportHeightPx by remember(cascadeId) { mutableIntStateOf(0) }
                        PullToRefreshBox(
                            isRefreshing = isRefreshing,
                            onRefresh = {
                                refreshTriggerToken++
                                viewModel.refresh()
                            },
                            modifier = Modifier
                                .fillMaxSize()
                                .clipToBounds()
                                .onGloballyPositioned { coords ->
                                    chatStickyCollapseState.viewportTopY = coords.positionInWindow().y
                                    val newHeightPx = coords.size.height
                                    val nowUptimeMs = android.os.SystemClock.uptimeMillis()
                                    if (shouldTriggerViewportShrinkScroll(
                                            lastMeasuredHeightPx = lastMeasuredViewportHeightPx,
                                            newHeightPx = newHeightPx,
                                            nowUptimeMs = nowUptimeMs,
                                            lastImeIncreaseUptimeMs = lastImeIncreaseAtMs[0]
                                        )
                                    ) {
                                        if (!latestIsSessionMismatched && hasInitiallyAligned && !preserveScrollOnReturn && !hasUserInteracted && !listState.isScrollInProgress) {
                                            val total = listState.layoutInfo.totalItemsCount
                                            if (total > 0) {
                                                viewportShrinkScrollJob?.cancel()
                                                viewportShrinkScrollJob = coroutineScope.launch {
                                                    programmaticScrollGuard.run(settleDelayMs = 40L) {
                                                        try {
                                                            if (!latestIsSessionMismatched && !hasUserInteracted) {
                                                                listState.scrollToItem(total - 1, 0)
                                                            }
                                                        } catch (ce: CancellationException) {
                                                            throw ce
                                                        } catch (_: Exception) {
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                    if (newHeightPx > 0) {
                                        lastMeasuredViewportHeightPx = newHeightPx
                                    }
                                },
                            state = pullRefreshState,
                            indicator = {
                                MgyPullToRefreshIndicator(
                                    state = pullRefreshState,
                                    isRefreshing = isRefreshing,
                                    refreshTriggerToken = refreshTriggerToken,
                                    modifier = Modifier.align(Alignment.TopCenter),
                                    containerColor = colors.surface,
                                    color = colors.accentIndigo
                                )
                            }
                        ) {
                            val lastFollowScrollAtMs = remember { longArrayOf(0L) }
                            val latestUiState by rememberUpdatedState(uiState)
                            val latestViewModel by rememberUpdatedState(viewModel)
                            val latestHandleFileOrLinkClick by rememberUpdatedState(handleFileOrLinkClick)
                            val latestHandleFileOrLinkClickWithCascade by rememberUpdatedState(handleFileOrLinkClickWithCascade)
                            val latestNarrationPlayer by rememberUpdatedState(narrationPlayer)
                            val latestContext by rememberUpdatedState(context)
                            val latestRequestCancelExecution by rememberUpdatedState(requestCancelExecution)

                            val stableOnPlanClick = remember<((String, String) -> Unit)> {
                                { uri, title -> latestHandleFileOrLinkClick(uri, title) }
                            }
                            val stableUrlResolver = remember<((String) -> String)> {
                                { raw -> latestViewModel.resolveMediaUrl(raw) }
                            }
                            val stableOnImageClick = remember<((String?, android.graphics.Bitmap?) -> Unit)> {
                                { url, bitmap ->
                                    if (!url.isNullOrEmpty() && com.antigravity.mobile.data.service.FileIconResolver.isVideo(url)) {
                                        latestHandleFileOrLinkClick(url, "")
                                    } else {
                                        latestViewModel.openImageViewer(bitmap = bitmap, url = url)
                                    }
                                }
                            }
                            val stableOnImageGroupClick = remember<((List<ImageViewerItem>, Int) -> Unit)> {
                                { items, index -> latestViewModel.openImageViewer(items = items, initialIndex = index) }
                            }
                            val stableOnStopWorkflow = remember<(() -> Unit)> {
                                { latestRequestCancelExecution() }
                            }
                            val stableOnSelectWorkflowSubagent = remember<((com.antigravity.mobile.data.model.SubagentItem) -> Unit)> {
                                { sa -> selectedWorkflowSubagent = sa }
                            }
                            val stableOnForkClick = remember<((com.antigravity.mobile.data.model.GatewayMessageItem) -> Unit)> {
                                { target ->
                                    pendingForkStepIndex = target.stepIndex ?: 0
                                }
                            }
                            val stableOnNarrateClick = remember<((String) -> Unit)> {
                                { text -> latestNarrationPlayer.play(text) }
                            }
                            val stableOnAskBtwClick = remember<((Int?, String) -> Unit)> {
                                { stepIdx, preview ->
                                    btwAnchorStepIndex = stepIdx
                                    btwAnchorPreview = preview
                                    btwSelectedQuote = null
                                    showBtwSheet = true
                                }
                            }
                            val stableOnQuoteClick = remember<((String) -> Unit)> {
                                { snippet ->
                                    latestViewModel.addQuote(snippet)
                                }
                            }
                            val stableOnSideQuestionQuoteClick = remember<((Int?, String) -> Unit)> {
                                { stepIdx, snippet ->
                                    btwAnchorStepIndex = stepIdx
                                    btwAnchorPreview = null
                                    btwSelectedQuote = snippet
                                    showBtwSheet = true
                                }
                            }
                            val stableOnOpenBranch = openChildConversation
                            val stableOnInsertToParent = remember<((String) -> Unit)> {
                                { text ->
                                    latestViewModel.insertConclusionIntoParent(text) { parentId, parentTitle ->
                                        onOpenConversation(parentId, parentTitle)
                                    }
                                }
                            }
                            val stableOnCompactClick = remember<(() -> Unit)> {
                                { latestViewModel.sendCompactCommand() }
                            }
                            val canRevert = compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.REVERT)
                            val stableOnUndoClick = remember<((com.antigravity.mobile.data.model.GatewayMessageItem) -> Unit)?>(canRevert) {
                                if (canRevert) {
                                    { target -> latestViewModel.requestUndo(target) }
                                } else null
                            }
                            val canGuestShare = uiState.canShareFromMessage
                            val stableOnShareFromHereClick = remember<((com.antigravity.mobile.data.model.GatewayMessageItem) -> Unit)?>(canGuestShare) {
                                if (canGuestShare) {
                                    { target -> latestViewModel.presentGuestShareCreatePrompt(target) }
                                } else null
                            }
                            val stableOnExportMarkdownClick = remember<((String) -> Unit)>(coroutineScope) {
                                { rawMarkdown ->
                                    val prepared = com.antigravity.mobile.ui.util.MarkdownExportUtils.prepareMessageMarkdown(rawMarkdown)
                                    if (prepared.isNotEmpty()) {
                                        val exportTitle = com.antigravity.mobile.ui.util.MarkdownExportUtils.preferredTitle(
                                            latestUiState.title,
                                            prepared
                                        )
                                        coroutineScope.launch {
                                            com.antigravity.mobile.ui.util.MarkdownExportUtils.shareMarkdown(latestContext, exportTitle, prepared)
                                        }
                                    }
                                }
                            }
                            val stableShareContextProvider = remember<((com.antigravity.mobile.data.model.GatewayMessageItem) -> ShareCardContext)> {
                                { pacedTarget ->
                                    val snapshot = latestUiState
                                    val list = snapshot.messages
                                    // 播放中的消息是副本，按 id 还原回原始消息再取上下文
                                    val target = list.firstOrNull { it.id.isNotBlank() && it.id == pacedTarget.id } ?: pacedTarget
                                    val idx = list.indexOfFirst { it === target }.takeIf { it >= 0 } ?: list.size
                                    val question = list.take(idx).lastOrNull { it.isUser }
                                    val badge = ShareCardContext.resolveModel(
                                        target = target,
                                        messages = list,
                                        activeModel = snapshot.activeModel,
                                        activeModelName = snapshot.activeModelName
                                    )
                                    ShareCardContext(
                                        sessionTitle = snapshot.title,
                                        modelName = badge.first,
                                        modelIsClaude = badge.second,
                                        startedAtIso = snapshot.startedAt,
                                        previousMessage = question
                                    )
                                }
                            }

                            val branchOrigin = uiState.branchOrigin
                            val renderedLayout = remember(
                                uiState.messages,
                                branchOrigin,
                                showSharedBranchContext,
                                uiState.hasMore,
                                uiState.isRunning,
                                uiState.isAwaitingResponse
                            ) {
                                buildChatRenderedLayout(
                                    messages = uiState.messages,
                                    branchOrigin = branchOrigin,
                                    showSharedBranchContext = showSharedBranchContext,
                                    hasMore = uiState.hasMore,
                                    isRunning = uiState.isRunning,
                                    isAwaitingResponse = uiState.isAwaitingResponse
                                )
                            }
                            val sharedPrefixMessages = renderedLayout.sharedPrefixMessages
                            val branchOnlyMessages = renderedLayout.branchOnlyMessages
                            val lastBranchAgentMessageId = remember(branchOrigin?.isSideQuestion, branchOnlyMessages) {
                                if (branchOrigin?.isSideQuestion == true) {
                                    branchOnlyMessages.lastOrNull { msg ->
                                        msg.isAgent && msg.content.isNotBlank()
                                    }?.id
                                } else null
                            }
                            val isSidePromoteDisabled = uiState.isRunning || uiState.isAwaitingResponse || uiState.isPromotingSideQuestion
                            val stableOnPromoteSideQuestion = remember {
                                { showPromoteSideQuestionDialog = true }
                            }
                            val sideQuestionsByMessageId = remember(uiState.sideQuestions, uiState.messages) {
                                if (uiState.sideQuestions.isEmpty() || uiState.messages.isEmpty()) emptyMap()
                                else {
                                    val loadedIds = uiState.messages.mapTo(HashSet(uiState.messages.size)) { it.id }
                                    val firstLoadedStep = uiState.messages.mapNotNull { it.effectiveStepIndex }.minOrNull() ?: 0
                                    val map = LinkedHashMap<String, MutableList<com.antigravity.mobile.data.model.SideQuestionCardItem>>()
                                    for (card in uiState.sideQuestions) {
                                        val anchorId = card.anchorMessageId
                                        if (!anchorId.isNullOrBlank() && loadedIds.contains(anchorId)) {
                                            map.getOrPut(anchorId) { mutableListOf() }.add(card)
                                            continue
                                        }
                                        val forkStep = card.forkStepIndex
                                        if (forkStep != null && forkStep >= firstLoadedStep) {
                                            val match = uiState.messages.lastOrNull { m ->
                                                val si = m.effectiveStepIndex
                                                si != null && si <= forkStep && (m.isAgent || m.isUser)
                                            } ?: uiState.messages.lastOrNull { (it.effectiveStepIndex ?: Int.MAX_VALUE) <= forkStep }
                                            if (match != null) {
                                                map.getOrPut(match.id) { mutableListOf() }.add(card)
                                                continue
                                            }
                                        }
                                        if (forkStep == null) {
                                            uiState.messages.lastOrNull()?.id?.let { lastId ->
                                                map.getOrPut(lastId) { mutableListOf() }.add(card)
                                            }
                                        }
                                    }
                                    map
                                }
                            }
                            val firstSeenCIRunAnchorByKey = remember(cascadeId) { LinkedHashMap<String, String>() }
                            val ciRunsTimeline = remember(
                                uiState.ciRuns,
                                uiState.hiddenCIRunKeys,
                                uiState.messages,
                                uiState.hasMore,
                                renderedLayout.absorbedToHeadId
                            ) {
                                val visibleRuns = uiState.ciRuns.filter { it.stableKey !in uiState.hiddenCIRunKeys }
                                if (visibleRuns.isEmpty() || uiState.messages.isEmpty()) {
                                    emptyList<com.antigravity.mobile.data.model.CIRunItem>() to emptyMap<String, List<com.antigravity.mobile.data.model.CIRunItem>>()
                                } else {
                                    fun parseMillis(raw: String?): Long? {
                                        return com.antigravity.mobile.data.model.MessageTimestampFormatter
                                            .parseZoned(raw)?.toInstant()?.toEpochMilli()
                                    }
                                    fun msgTimelineMillis(m: com.antigravity.mobile.data.model.GatewayMessageItem): Long? {
                                        val raw = if (m.isTools) (m.startedAt ?: m.timestamp) else (m.timestamp ?: m.startedAt)
                                        return parseMillis(raw)
                                    }
                                    val resolveVisible: (String) -> String = { id ->
                                        renderedLayout.absorbedToHeadId[id] ?: id
                                    }
                                    val loadedIds = uiState.messages.mapTo(HashSet(uiState.messages.size)) { it.id }
                                    val messageSteps = uiState.messages.map { it.effectiveStepIndex }
                                    val firstLoadedStep = messageSteps.filterNotNull().minOrNull() ?: 0
                                    val messageTimes = uiState.messages.map { msgTimelineMillis(it) }
                                    val hasAnyMsgTime = messageTimes.any { it != null }

                                    val leading = mutableListOf<com.antigravity.mobile.data.model.CIRunItem>()
                                    val byMsg = LinkedHashMap<String, MutableList<com.antigravity.mobile.data.model.CIRunItem>>()

                                    for (run in visibleRuns) {
                                        val anchorId = run.anchorMessageId
                                        if (!anchorId.isNullOrBlank() && loadedIds.contains(anchorId)) {
                                            byMsg.getOrPut(resolveVisible(anchorId)) { mutableListOf() }.add(run)
                                            continue
                                        }
                                        val anchorStep = run.anchorStepIndex
                                        if (anchorStep != null) {
                                            if (anchorStep >= firstLoadedStep) {
                                                var matchedId: String? = null
                                                for (i in uiState.messages.indices) {
                                                    val m = uiState.messages[i]
                                                    if (m.effectiveStepIndex == anchorStep ||
                                                        m.toolDetails?.any { it.stepIndex == anchorStep } == true
                                                    ) {
                                                        matchedId = m.id
                                                        break
                                                    }
                                                    val ms = messageSteps[i]
                                                    if (ms != null && ms <= anchorStep) {
                                                        matchedId = m.id
                                                    }
                                                }
                                                if (matchedId != null) {
                                                    byMsg.getOrPut(resolveVisible(matchedId)) { mutableListOf() }.add(run)
                                                    continue
                                                }
                                            } else {
                                                if (!uiState.hasMore || run.isActive) {
                                                    leading.add(run)
                                                }
                                                continue
                                            }
                                        }
                                        val runMillis = parseMillis(run.startedAt ?: run.updatedAt)
                                        if (hasAnyMsgTime && runMillis != null) {
                                            var matchedId: String? = null
                                            for (i in messageTimes.indices) {
                                                val mt = messageTimes[i]
                                                if (mt != null && mt <= runMillis) {
                                                    matchedId = uiState.messages[i].id
                                                }
                                            }
                                            if (matchedId != null) {
                                                byMsg.getOrPut(resolveVisible(matchedId)) { mutableListOf() }.add(run)
                                                continue
                                            }
                                            if (!uiState.hasMore || run.isActive) {
                                                leading.add(run)
                                            }
                                            continue
                                        }
                                        val stickyId = firstSeenCIRunAnchorByKey[run.stableKey]
                                        if (!stickyId.isNullOrBlank() && loadedIds.contains(stickyId)) {
                                            byMsg.getOrPut(resolveVisible(stickyId)) { mutableListOf() }.add(run)
                                        } else {
                                            uiState.messages.lastOrNull()?.id?.let { lastId ->
                                                firstSeenCIRunAnchorByKey[run.stableKey] = lastId
                                                byMsg.getOrPut(resolveVisible(lastId)) { mutableListOf() }.add(run)
                                            }
                                        }
                                    }

                                    val ciComparator = Comparator<com.antigravity.mobile.data.model.CIRunItem> { a, b ->
                                        val ta = parseMillis(a.startedAt ?: a.updatedAt)
                                        val tb = parseMillis(b.startedAt ?: b.updatedAt)
                                        if (ta != null && tb != null && ta != tb) ta.compareTo(tb)
                                        else a.runId.compareTo(b.runId)
                                    }
                                    leading.sortWith(ciComparator)
                                    byMsg.values.forEach { it.sortWith(ciComparator) }
                                    leading.toList() to byMsg.mapValues { it.value.toList() }
                                }
                            }
                            val leadingCIRuns = ciRunsTimeline.first
                            val ciRunsByMessageId = ciRunsTimeline.second
                            val leadingCIAnchorMessageId = remember(
                                leadingCIRuns,
                                branchOrigin,
                                showSharedBranchContext,
                                sharedPrefixMessages,
                                renderedLayout.displayBranchMessages
                            ) {
                                if (leadingCIRuns.isEmpty()) null
                                else if (branchOrigin != null && branchOrigin.isSideQuestion && showSharedBranchContext && sharedPrefixMessages.isNotEmpty()) {
                                    sharedPrefixMessages.firstOrNull()?.id
                                } else if (branchOrigin != null && branchOrigin.isSideQuestion && !showSharedBranchContext) {
                                    null
                                } else {
                                    renderedLayout.displayBranchMessages.firstOrNull()?.id
                                }
                            }

                            // Reverse infinite scroll: automatically load older messages near top while strictly preserving scroll anchor (zero jump!)
                            var pendingPrependAnchorKey by remember(cascadeId) { mutableStateOf<String?>(null) }
                            var pendingPrependAnchorOffset by remember(cascadeId) { mutableIntStateOf(0) }
                            val triggerLoadOlderAnchored: () -> Unit = {
                                if (!uiState.isLoadingOlder && uiState.hasMore) {
                                    val firstMsgItem = listState.layoutInfo.visibleItemsInfo.firstOrNull { info ->
                                        val k = info.key as? String
                                        k != null && k != "load_older_messages" && k != "branch_origin_banner" && k != "branch_fork_divider"
                                    }
                                    pendingPrependAnchorKey = firstMsgItem?.key as? String ?: uiState.messages.firstOrNull()?.id
                                    pendingPrependAnchorOffset = firstMsgItem?.offset?.let { -it } ?: listState.firstVisibleItemScrollOffset
                                    hasUserInteracted = true
                                    hasUserManuallyScrolledThisVisit = true
                                    viewModel.loadOlderMessages()
                                }
                            }
                            LaunchedEffect(cascadeId, uiState.hasMore, uiState.isLoadingOlder, hasInitiallyAligned, branchOrigin, showSharedBranchContext, isSessionMismatched, preserveScrollOnReturn) {
                                if (isSessionMismatched || preserveScrollOnReturn || !hasInitiallyAligned || !uiState.hasMore || uiState.isLoadingOlder) return@LaunchedEffect
                                if (branchOrigin != null && branchOrigin.isSideQuestion && !showSharedBranchContext) return@LaunchedEffect
                                snapshotFlow {
                                    listState.firstVisibleItemIndex to listState.canScrollBackward
                                }.collect { (firstIdx, canBack) ->
                                    if (!latestIsSessionMismatched && !preserveScrollOnReturn && hasUserInteracted && firstIdx <= 2 && canBack && !latestUiState.isLoadingOlder && latestUiState.hasMore) {
                                        triggerLoadOlderAnchored()
                                    }
                                }
                            }
                            LaunchedEffect(uiState.messages.firstOrNull()?.id, uiState.isLoadingOlder) {
                                val anchorKey = pendingPrependAnchorKey
                                if (anchorKey != null && !uiState.isLoadingOlder) {
                                    // Locate anchor message in the updated LazyColumn items
                                    val collapsesPrefix = branchOrigin != null && branchOrigin.isSideQuestion && branchOrigin.forkStepIndex >= 0
                                    val prefixCount = (if (branchOrigin != null) 1 else 0) +
                                        (if (renderedLayout.showOlderButton) 1 else 0) +
                                        (if (collapsesPrefix && showSharedBranchContext && sharedPrefixMessages.isNotEmpty()) sharedPrefixMessages.size + 1 else 0)
                                    val msgIdx = renderedLayout.displayBranchMessages.indices.firstOrNull { idx ->
                                        val msg = renderedLayout.displayBranchMessages[idx]
                                        renderedLayout.displayBranchRenderKeys.getOrNull(idx) == anchorKey ||
                                            msg.stableRenderKey == anchorKey ||
                                            msg.id == anchorKey
                                    } ?: -1
                                    if (msgIdx >= 0) {
                                        programmaticScrollGuard.run(settleDelayMs = 40L) {
                                            listState.scrollToItem(prefixCount + msgIdx, pendingPrependAnchorOffset.coerceAtLeast(0))
                                        }
                                    }
                                    pendingPrependAnchorKey = null
                                }
                            }

                            val showsCollapsedFloatingActivityPill = showFloatingActivityPill &&
                                !isInputExpanded &&
                                !(showVoiceTroubleshootBubble && !isInVoiceCall) &&
                                (uiState.runningTasks.isNotEmpty() || uiState.subagents.any { it.isRunning })
                            val topFloatingClearance = if (showsCollapsedFloatingActivityPill) 46.dp else 8.dp
                            val tsDensity = LocalDensity.current
                            val tsMaxRevealPx = remember(tsDensity) { with(tsDensity) { 58.dp.toPx() } }
                            val tsOverscrollCapPx = remember(tsDensity) { with(tsDensity) { 6.dp.toPx() } }
                            val tsOverscrollDecayPx = remember(tsDensity) { with(tsDensity) { 28.dp.toPx() } }
                            val tsLeftEdgeGuardPx = remember(tsDensity) { with(tsDensity) { 44.dp.toPx() } }
                            val tsRightEdgeGuardPx = remember(tsDensity) { with(tsDensity) { 36.dp.toPx() } }
                            val tsTouchSlopPx = remember(tsDensity) { with(tsDensity) { 10.dp.toPx() } }
                            val tsRevealPxState = remember { mutableFloatStateOf(0f) }
                            val stableTsRevealPxProvider = remember(tsRevealPxState) { { tsRevealPxState.floatValue } }
                            var tsSpringJob by remember { mutableStateOf<Job?>(null) }
                            LaunchedEffect(cascadeId) {
                                tsSpringJob?.cancel()
                                tsSpringJob = null
                                tsRevealPxState.floatValue = 0f
                            }
                            val sharedTSMap = rememberTimestampDecorations(sharedPrefixMessages)
                            val branchTSMap = rememberTimestampDecorations(branchOnlyMessages)
                            val tsIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
                            val tsDirSign = if (tsIsRtl) -1f else 1f
                            LazyColumn(
                                state = listState,
                                modifier = Modifier
                                    .fillMaxSize()
                                    .pointerInput(cascadeId, tsMaxRevealPx, tsLeftEdgeGuardPx, tsRightEdgeGuardPx, tsIsRtl) {
                                        awaitEachGesture {
                                            val down = awaitFirstDown(requireUnconsumed = false)
                                            // Protect both left and right system Predictive Back edges and active vertical flings.
                                            if (down.position.x < tsLeftEdgeGuardPx ||
                                                down.position.x > (size.width - tsRightEdgeGuardPx) ||
                                                listState.isScrollInProgress
                                            ) {
                                                return@awaitEachGesture
                                            }
                                            var totalDx = 0f
                                            var totalDy = 0f
                                            var axisDecided = 0 // 0=none, 1=horizontal-reveal, -1=other
                                            try {
                                                while (true) {
                                                    // Before locking horizontal drag, inspect Main pass so child horizontal
                                                    // scrollers (code blocks, tables) & vertical scroll claim first; once locked,
                                                    // intercept on Initial pass so vertical LazyColumn jitter cannot bleed through.
                                                    val pass = if (axisDecided == 1) {
                                                        androidx.compose.ui.input.pointer.PointerEventPass.Initial
                                                    } else {
                                                        androidx.compose.ui.input.pointer.PointerEventPass.Main
                                                    }
                                                    val event = awaitPointerEvent(pass)
                                                    val change = event.changes.firstOrNull { it.id == down.id }
                                                        ?: event.changes.firstOrNull()
                                                        ?: break
                                                    if (!change.pressed) {
                                                        break
                                                    }
                                                    if (axisDecided != 1 && (change.isConsumed || listState.isScrollInProgress)) {
                                                        axisDecided = -1
                                                        break
                                                    }
                                                    val delta = change.positionChange()
                                                    totalDx += delta.x * tsDirSign
                                                    totalDy += delta.y
                                                    if (axisDecided == 0) {
                                                        val absX = kotlin.math.abs(totalDx)
                                                        val absY = kotlin.math.abs(totalDy)
                                                        if (absX > tsTouchSlopPx || absY > tsTouchSlopPx) {
                                                            if (totalDx < -tsTouchSlopPx && absX > absY * 1.4f) {
                                                                axisDecided = 1
                                                                tsSpringJob?.cancel()
                                                            } else {
                                                                axisDecided = -1
                                                                break
                                                            }
                                                        }
                                                    }
                                                    if (axisDecided == 1) {
                                                        change.consume()
                                                        val raw = (-totalDx).coerceAtLeast(0f)
                                                        tsRevealPxState.floatValue = if (raw <= tsMaxRevealPx) {
                                                            raw
                                                        } else {
                                                            tsMaxRevealPx + tsOverscrollCapPx * (1f - kotlin.math.exp(-((raw - tsMaxRevealPx) / tsOverscrollDecayPx).toDouble()).toFloat())
                                                        }
                                                    }
                                                }
                                            } finally {
                                                if (axisDecided == 1 && tsRevealPxState.floatValue > 0.5f) {
                                                    val startVal = tsRevealPxState.floatValue
                                                    tsSpringJob?.cancel()
                                                    tsSpringJob = coroutineScope.launch {
                                                        Animatable(startVal).animateTo(
                                                            targetValue = 0f,
                                                            animationSpec = spring(
                                                                dampingRatio = 0.85f,
                                                                stiffness = Spring.StiffnessMediumLow
                                                            )
                                                        ) {
                                                            tsRevealPxState.floatValue = value
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                    .nestedScroll(userScrollInterruptConnection)
                                    .graphicsLayer { alpha = listJumpAlphaState.value },
                                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = topFloatingClearance, bottom = 8.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                if (branchOrigin != null) {
                                    item(key = "branch_origin_banner", contentType = "branch_origin_banner") {
                                        BranchOriginBanner(
                                            origin = branchOrigin,
                                            isExpanded = showSharedBranchContext,
                                            isRunning = uiState.isRunning || uiState.isAwaitingResponse,
                                            isPromoting = uiState.isPromotingSideQuestion,
                                            onToggleExpand = { showSharedBranchContext = !showSharedBranchContext },
                                            onReturnToParent = {
                                                if (branchOrigin.parentCascadeId.isNotBlank()) {
                                                    onOpenConversation(branchOrigin.parentCascadeId, branchOrigin.parentTitle.orEmpty())
                                                }
                                            },
                                            onPromoteToStandalone = if (branchOrigin.isSideQuestion) {
                                                { showPromoteSideQuestionDialog = true }
                                            } else null
                                        )
                                    }
                                }

                                val showOlderBtn = renderedLayout.showOlderButton
                                if (showOlderBtn) {
                                    item(key = "load_older_messages", contentType = "load_older_messages") {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .padding(vertical = 4.dp),
                                            contentAlignment = Alignment.Center
                                        ) {
                                            if (uiState.isLoadingOlder) {
                                                Row(
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                                ) {
                                                    CircularProgressIndicator(
                                                        modifier = Modifier.size(16.dp),
                                                        strokeWidth = 2.dp,
                                                        color = MaterialTheme.colorScheme.primary
                                                    )
                                                    Text(
                                                        text = "正在加载更早的消息…".loc,
                                                        style = MaterialTheme.typography.labelMedium,
                                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                                    )
                                                }
                                            } else {
                                                Surface(
                                                    onClick = {
                                                        triggerLoadOlderAnchored()
                                                    },
                                                    shape = RoundedCornerShape(16.dp),
                                                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f)
                                                ) {
                                                    Row(
                                                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 7.dp),
                                                        verticalAlignment = Alignment.CenterVertically,
                                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                                    ) {
                                                        Icon(
                                                            imageVector = Icons.Default.ArrowUpward,
                                                            contentDescription = "查看更早的消息".loc,
                                                            modifier = Modifier.size(14.dp),
                                                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                                                        )
                                                        Text(
                                                            text = "查看更早的消息".loc,
                                                            style = MaterialTheme.typography.labelMedium,
                                                            color = MaterialTheme.colorScheme.onSurfaceVariant
                                                        )
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }

                                if (branchOrigin != null && branchOrigin.isSideQuestion && showSharedBranchContext && sharedPrefixMessages.isNotEmpty()) {
                                    val sharedParentCascadeId = branchOrigin.parentCascadeId.trim().takeIf { it.isNotEmpty() }
                                    itemsIndexed(
                                        sharedPrefixMessages,
                                        key = { idx, _ -> renderedLayout.sharedPrefixRenderKeys[idx] },
                                        contentType = { _, msg ->
                                            when {
                                                msg.isUser -> "msg_user"
                                                msg.isAgent -> "msg_agent"
                                                else -> "msg_${msg.type}"
                                            }
                                        }
                                    ) { _, sharedMsg ->
                                        val sharedOnPlanClick = remember(sharedParentCascadeId) {
                                            { uri: String, title: String ->
                                                latestHandleFileOrLinkClickWithCascade(uri, title, sharedParentCascadeId)
                                            }
                                        }
                                        val sharedUrlResolver = remember(sharedParentCascadeId) {
                                            { raw: String ->
                                                latestViewModel.resolveMediaUrl(raw, cascadeIdOverride = sharedParentCascadeId)
                                            }
                                        }
                                        val sharedTS = sharedTSMap[sharedMsg.id]
                                        val sharedLeadingCIs = if (sharedMsg.id == leadingCIAnchorMessageId) leadingCIRuns else emptyList()
                                        val sharedAttachedCIs = ciRunsByMessageId[sharedMsg.id].orEmpty()
                                        Column(modifier = Modifier.fillMaxWidth().alpha(0.82f)) {
                                            if (sharedLeadingCIs.isNotEmpty()) {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .padding(top = 4.dp, bottom = 6.dp),
                                                    verticalArrangement = Arrangement.spacedBy(10.dp)
                                                ) {
                                                    sharedLeadingCIs.forEach { ciRun ->
                                                        MessageTimestampSwipeRow(
                                                            revealPxProvider = stableTsRevealPxProvider,
                                                            maxRevealPx = tsMaxRevealPx,
                                                            timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                            durationText = null
                                                        ) {
                                                            CIWorkflowCard(
                                                                run = ciRun,
                                                                onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                                onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                                onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                                onHide = { viewModel.hideCIRun(ciRun) }
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                            sharedTS?.divider?.let { divText ->
                                                MessageTimeDividerPill(text = divText)
                                            }
                                            MessageTimestampSwipeRow(
                                                revealPxProvider = stableTsRevealPxProvider,
                                                maxRevealPx = tsMaxRevealPx,
                                                timeText = sharedTS?.railTime,
                                                durationText = sharedTS?.railDuration
                                            ) {
                                                MessageBubble(
                                                    message = sharedMsg,
                                                    isActiveToolBatch = false,
                                                    isActivePlan = false,
                                                    isScheduledTaskPrompt = uiState.isScheduledTaskPromptMessage(sharedMsg),
                                                    onPlanClick = sharedOnPlanClick,
                                                    urlResolver = sharedUrlResolver,
                                                    onImageClick = stableOnImageClick,
                                                    onImageGroupClick = stableOnImageGroupClick,
                                                    onSubagentClick = openSubagent,
                                                    onStopWorkflow = stableOnStopWorkflow,
                                                    onSelectWorkflowSubagent = stableOnSelectWorkflowSubagent,
                                                    onForkClick = stableOnForkClick,
                                                    onNarrateClick = stableOnNarrateClick,
                                                    onAskBtwClick = stableOnAskBtwClick,
                                                    onQuoteClick = stableOnQuoteClick,
                                                    onSideQuestionQuoteClick = stableOnSideQuestionQuoteClick,
                                                    onCompactClick = stableOnCompactClick,
                                                    onStartNewSessionClick = onStartNewSession,
                                                    onUndoClick = null,
                                                    onExportMarkdownClick = stableOnExportMarkdownClick,
                                                    shareContextProvider = stableShareContextProvider
                                                )
                                            }
                                            if (sharedAttachedCIs.isNotEmpty()) {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .padding(top = 6.dp, bottom = 2.dp),
                                                    verticalArrangement = Arrangement.spacedBy(10.dp)
                                                ) {
                                                    sharedAttachedCIs.forEach { ciRun ->
                                                        MessageTimestampSwipeRow(
                                                            revealPxProvider = stableTsRevealPxProvider,
                                                            maxRevealPx = tsMaxRevealPx,
                                                            timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                            durationText = null
                                                        ) {
                                                            CIWorkflowCard(
                                                                run = ciRun,
                                                                onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                                onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                                onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                                onHide = { viewModel.hideCIRun(ciRun) }
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                    item(key = "branch_fork_divider", contentType = "branch_fork_divider") {
                                        BranchForkDivider(onCollapse = { showSharedBranchContext = false })
                                    }
                                }

                                val subagentGroupByHeadId = renderedLayout.subagentGroupByHeadId
                                val displayBranchMessages = renderedLayout.displayBranchMessages
                                val displayBranchRenderKeys = renderedLayout.displayBranchRenderKeys

                                itemsIndexed(
                                    displayBranchMessages,
                                    key = { idx, _ -> displayBranchRenderKeys[idx] },
                                    contentType = { _, rawMsg ->
                                        when {
                                            subagentGroupByHeadId.containsKey(rawMsg.id) -> "subagent_group"
                                            rawMsg.isUser -> "msg_user"
                                            rawMsg.isAgent -> "msg_agent"
                                            else -> "msg_${rawMsg.type}"
                                        }
                                    }
                                ) { _, rawMsg ->
                                    val groupedSubagents = subagentGroupByHeadId[rawMsg.id]
                                    val leadingCIsForRow = if (rawMsg.id == leadingCIAnchorMessageId) leadingCIRuns else emptyList()
                                    val attachedCIsForRow = ciRunsByMessageId[rawMsg.id].orEmpty()
                                    if (groupedSubagents != null) {
                                        Column(modifier = Modifier.fillMaxWidth()) {
                                            if (leadingCIsForRow.isNotEmpty()) {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .padding(top = 4.dp, bottom = 6.dp),
                                                    verticalArrangement = Arrangement.spacedBy(10.dp)
                                                ) {
                                                    leadingCIsForRow.forEach { ciRun ->
                                                        MessageTimestampSwipeRow(
                                                            revealPxProvider = stableTsRevealPxProvider,
                                                            maxRevealPx = tsMaxRevealPx,
                                                            timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                            durationText = null
                                                        ) {
                                                            CIWorkflowCard(
                                                                run = ciRun,
                                                                onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                                onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                                onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                                onHide = { viewModel.hideCIRun(ciRun) }
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                            MessageTimestampSwipeRow(
                                                revealPxProvider = stableTsRevealPxProvider,
                                                maxRevealPx = tsMaxRevealPx,
                                                timeText = null,
                                                durationText = null
                                            ) {
                                                SubagentGroupInlineCard(
                                                    items = groupedSubagents,
                                                    onClick = openSubagent
                                                )
                                            }
                                            if (attachedCIsForRow.isNotEmpty()) {
                                                Column(
                                                    modifier = Modifier
                                                        .fillMaxWidth()
                                                        .padding(top = 6.dp, bottom = 2.dp),
                                                    verticalArrangement = Arrangement.spacedBy(10.dp)
                                                ) {
                                                    attachedCIsForRow.forEach { ciRun ->
                                                        MessageTimestampSwipeRow(
                                                            revealPxProvider = stableTsRevealPxProvider,
                                                            maxRevealPx = tsMaxRevealPx,
                                                            timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                            durationText = null
                                                        ) {
                                                            CIWorkflowCard(
                                                                run = ciRun,
                                                                onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                                onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                                onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                                onHide = { viewModel.hideCIRun(ciRun) }
                                                            )
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                        return@itemsIndexed
                                    }
                                    val isLastAgentStreaming = uiState.isRunning && rawMsg.isAgent && rawMsg.id == uiState.messages.lastOrNull()?.id
                                    val msg = com.antigravity.mobile.ui.util.rememberPacedMessage(
                                        message = rawMsg,
                                        onGrow = if (isLastAgentStreaming) {
                                            {
                                                if (!latestIsSessionMismatched && hasInitiallyAligned && !preserveScrollOnReturn && !listState.isScrollInProgress && !hasUserInteracted) {
                                                    val now = android.os.SystemClock.uptimeMillis()
                                                    if (now - lastFollowScrollAtMs[0] >= 60L) {
                                                        lastFollowScrollAtMs[0] = now
                                                        coroutineScope.launch {
                                                            if (latestIsSessionMismatched || hasUserInteracted || listState.isScrollInProgress) return@launch
                                                            val total = listState.layoutInfo.totalItemsCount
                                                            if (total > 0) {
                                                                programmaticScrollGuard.run(settleDelayMs = 30L) {
                                                                    if (!latestIsSessionMismatched && !hasUserInteracted) {
                                                                        listState.scrollToItem(total - 1)
                                                                    }
                                                                }
                                                            }
                                                        }
                                                    }
                                                }
                                            }
                                        } else null
                                    )
                                    val isHighlighted = highlightedTurnMessageId != null && rawMsg.id == highlightedTurnMessageId
                                    val highlightBorderColor = if (isHighlighted) {
                                        androidx.compose.animation.animateColorAsState(
                                            targetValue = colors.accentIndigo,
                                            animationSpec = androidx.compose.animation.core.tween(durationMillis = 280),
                                            label = "turnHighlightBorder"
                                        ).value
                                    } else {
                                        Color.Transparent
                                    }
                                    val attachedSides = sideQuestionsByMessageId[rawMsg.id].orEmpty()
                                    val allowInsertParent = branchOrigin != null && branchOrigin.isSideQuestion && branchOrigin.parentCascadeId.isNotBlank() && rawMsg.isAgent
                                    val allowPromoteStandalone = lastBranchAgentMessageId != null && rawMsg.id == lastBranchAgentMessageId
                                    val tsInfo = branchTSMap[rawMsg.id]
                                    val railTime = tsInfo?.railTime
                                    val railDuration = if (!isLastAgentStreaming) tsInfo?.railDuration else null
                                    // Do NOT attach Modifier.animateItem(...) on streaming chat rows:
                                    // under Compose Foundation 1.7.0, programmatic scrollToItem/animateScrollToItem
                                    // resets LazyLayoutItemAnimator and replays fadeInSpec from alpha=0f on every
                                    // scroll tick (b/348660669), strobing the entire conversation black while
                                    // default placementSpec spring fights streaming line-wrap growth.
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .then(
                                                if (highlightBorderColor.alpha > 0.01f) {
                                                    Modifier.border(
                                                        width = 1.8.dp,
                                                        color = highlightBorderColor,
                                                        shape = RoundedCornerShape(18.dp)
                                                    )
                                                } else {
                                                    Modifier
                                                }
                                            )
                                    ) {
                                        if (leadingCIsForRow.isNotEmpty()) {
                                            Column(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .padding(top = 4.dp, bottom = 6.dp),
                                                verticalArrangement = Arrangement.spacedBy(10.dp)
                                            ) {
                                                leadingCIsForRow.forEach { ciRun ->
                                                    MessageTimestampSwipeRow(
                                                        revealPxProvider = stableTsRevealPxProvider,
                                                        maxRevealPx = tsMaxRevealPx,
                                                        timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                        durationText = null
                                                    ) {
                                                        CIWorkflowCard(
                                                            run = ciRun,
                                                            onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                            onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                            onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                            onHide = { viewModel.hideCIRun(ciRun) }
                                                        )
                                                    }
                                                }
                                            }
                                        }
                                        tsInfo?.divider?.let { divText ->
                                            MessageTimeDividerPill(text = divText)
                                        }
                                        val shareForDivider = uiState.activeGuestShare
                                        if (shareForDivider != null &&
                                            !shareForDivider.isRevoked &&
                                            rawMsg.isUser &&
                                            rawMsg.effectiveStepIndex == shareForDivider.fromStepIndex
                                        ) {
                                            GuestShareStartDivider(share = shareForDivider)
                                        }
                                        MessageTimestampSwipeRow(
                                            revealPxProvider = stableTsRevealPxProvider,
                                            maxRevealPx = tsMaxRevealPx,
                                            timeText = railTime,
                                            durationText = railDuration
                                        ) {
                                            MessageBubble(
                                                message = msg,
                                                isActiveToolBatch = isStreamingOrRunning && rawMsg.id == lastMsg?.id,
                                                isActivePlan = rawMsg.id == activePlanId,
                                                isStreaming = isLastAgentStreaming,
                                                isScheduledTaskPrompt = uiState.isScheduledTaskPromptMessage(rawMsg),
                                                deliveryStatus = uiState.deliveryStatusFor(rawMsg),
                                                onPlanClick = stableOnPlanClick,
                                                urlResolver = stableUrlResolver,
                                                onImageClick = stableOnImageClick,
                                                onImageGroupClick = stableOnImageGroupClick,
                                                onSubagentClick = openSubagent,
                                                onStopWorkflow = stableOnStopWorkflow,
                                                onSelectWorkflowSubagent = stableOnSelectWorkflowSubagent,
                                                onForkClick = stableOnForkClick,
                                                onNarrateClick = stableOnNarrateClick,
                                                onAskBtwClick = stableOnAskBtwClick,
                                                onQuoteClick = stableOnQuoteClick,
                                                onSideQuestionQuoteClick = stableOnSideQuestionQuoteClick,
                                                onInsertToParentClick = if (allowInsertParent) stableOnInsertToParent else null,
                                                onPromoteToStandaloneClick = if (allowPromoteStandalone) stableOnPromoteSideQuestion else null,
                                                isPromoteDisabled = allowPromoteStandalone && isSidePromoteDisabled,
                                                isPromotingSideQuestion = allowPromoteStandalone && uiState.isPromotingSideQuestion,
                                                onCompactClick = stableOnCompactClick,
                                                onStartNewSessionClick = onStartNewSession,
                                                onUndoClick = stableOnUndoClick,
                                                onShareFromHereClick = if (rawMsg.isUser) stableOnShareFromHereClick else null,
                                                onExportMarkdownClick = stableOnExportMarkdownClick,
                                                shareContextProvider = stableShareContextProvider
                                            )
                                        }
                                        if (attachedCIsForRow.isNotEmpty()) {
                                            Column(
                                                modifier = Modifier
                                                    .fillMaxWidth()
                                                    .padding(top = 6.dp, bottom = 2.dp),
                                                verticalArrangement = Arrangement.spacedBy(10.dp)
                                            ) {
                                                attachedCIsForRow.forEach { ciRun ->
                                                    MessageTimestampSwipeRow(
                                                        revealPxProvider = stableTsRevealPxProvider,
                                                        maxRevealPx = tsMaxRevealPx,
                                                        timeText = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabel(ciRun.startedAt ?: ciRun.updatedAt),
                                                        durationText = null
                                                    ) {
                                                        CIWorkflowCard(
                                                            run = ciRun,
                                                            onRefresh = { viewModel.refreshCIRun(ciRun) },
                                                            onToggleWatch = { enabled -> viewModel.toggleCIWatch(ciRun, enabled = enabled) },
                                                            onToggleAutoWatchRepo = { autoWatch -> viewModel.toggleCIWatch(ciRun, autoWatchRepo = autoWatch) },
                                                            onHide = { viewModel.hideCIRun(ciRun) }
                                                        )
                                                    }
                                                }
                                            }
                                        }
                                        if (attachedSides.isNotEmpty()) {
                                            MessageTimestampSwipeRow(
                                                revealPxProvider = stableTsRevealPxProvider,
                                                maxRevealPx = tsMaxRevealPx,
                                                timeText = null,
                                                durationText = null
                                            ) {
                                                SideQuestionInlineCardsSection(
                                                    items = attachedSides,
                                                    onOpen = stableOnOpenBranch
                                                )
                                            }
                                        }
                                    }
                                }

                                // Live / recently-ended voice call Plan A bubble (seamless bridge before /voice/chats lands)
                                if (pendingVoiceBubble != null) {
                                    item(key = "live_voice_call_bubble", contentType = "live_voice_call_bubble") {
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .padding(vertical = 4.dp),
                                            horizontalArrangement = Arrangement.End
                                        ) {
                                            VoicePlanABubble(
                                                bodyText = "",
                                                voiceChat = pendingVoiceBubble.first,
                                                isLive = pendingVoiceBubble.second,
                                                bodyScale = com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor(fontSizeScaleSetting)
                                            )
                                        }
                                    }
                                }

                                // Active Thinking Animation Card
                                if (shouldShowThinkingBubble) {
                                    item(key = "agent_thinking_bubble", contentType = "agent_thinking_bubble") {
                                        MessageTimestampSwipeRow(
                                            revealPxProvider = stableTsRevealPxProvider,
                                            maxRevealPx = tsMaxRevealPx,
                                            offsetFactor = 28f / 58f,
                                            timeText = null,
                                            durationText = null
                                        ) {
                                            AgentThinkingBubble(
                                                focusText = uiState.activeFocus,
                                                startedAt = uiState.activeFocusStartedAt
                                            )
                                        }
                                    }
                                }

                                // Bottom breathing room spacer ensuring bubble is fully clear of input bar
                                item(key = "chat_bottom_spacer", contentType = "chat_bottom_spacer") {
                                    Spacer(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(10.dp)
                                            .clickable(
                                                interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                                                indication = null
                                            ) { focusManager.clearFocus() }
                                    )
                                }
                            }

                        }
                        }
                    }
                }

                // Floating sticky top collapse pill when scrolled down inside an expanded tool batch / step plan
                val hasTopFloatingChip = showFloatingActivityPill &&
                    !isInputExpanded &&
                    !(showVoiceTroubleshootBubble && !isInVoiceCall) &&
                    (uiState.runningTasks.isNotEmpty() || uiState.subagents.any { it.isRunning })
                if (!isOverviewHubExpanded && !isInputExpanded) {
                    com.antigravity.mobile.ui.components.ChatStickyCollapseBar(
                        state = chatStickyCollapseState,
                        modifier = Modifier
                            .align(Alignment.TopCenter)
                            .padding(top = if (hasTopFloatingChip) 50.dp else 8.dp, start = 14.dp, end = 14.dp)
                    )
                }

                // Subtle dynamic live-sync / cached / green synced status pill directly above input bar
                val hideGenericSyncForSend = uiState.hasActiveSendDelivery && uiState.syncFailureWhileCached == null
                val hideSyncDuringEntryReveal = listJumpAlphaState.value <= 0.01f
                androidx.compose.animation.AnimatedVisibility(
                    visible = uiState.messages.isNotEmpty() && !hideGenericSyncForSend && !hideSyncDuringEntryReveal && (uiState.isSyncingLive || uiState.syncFailureWhileCached != null || uiState.showJustSyncedPill),
                    enter = slideInVertically { it } + fadeIn(),
                    exit = slideOutVertically { it } + fadeOut(),
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .padding(bottom = 10.dp)
                ) {
                    val hasCachedNotice = uiState.syncFailureWhileCached != null
                    val isJustSynced = !uiState.isSyncingLive && !hasCachedNotice && uiState.showJustSyncedPill
                    if (hasCachedNotice) {
                        Surface(
                            shape = CircleShape,
                            color = colors.surface.copy(alpha = 0.94f),
                            shadowElevation = 4.dp
                        ) {
                            Row(
                                modifier = Modifier
                                    .border(0.8.dp, colors.border.copy(alpha = 0.85f), CircleShape)
                                    .padding(horizontal = 11.dp, vertical = 5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.CloudDownload,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(13.dp)
                                )
                                Text(
                                    text = "已显示缓存".loc,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary
                                )
                                Text(
                                    text = if (uiState.isRetryingSync) "更新中…".loc else "刷新".loc,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.accentIndigo,
                                    modifier = Modifier
                                        .clickable(enabled = !uiState.isRetryingSync) {
                                            haptic.light()
                                            viewModel.retryLiveSync()
                                        }
                                        .padding(horizontal = 3.dp)
                                )
                            }
                        }
                    } else if (uiState.isSyncingLive || isJustSynced) {
                        Surface(
                            shape = CircleShape,
                            color = colors.surface.copy(alpha = 0.92f),
                            shadowElevation = 3.dp
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(26.dp)
                                    .border(
                                        0.7.dp,
                                        colors.border.copy(alpha = 0.5f),
                                        CircleShape
                                    ),
                                contentAlignment = Alignment.Center
                            ) {
                                if (uiState.isSyncingLive) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(12.dp),
                                        strokeWidth = 1.6.dp,
                                        color = colors.textSecondary
                                    )
                                } else {
                                    Icon(
                                        imageVector = Icons.Default.CheckCircle,
                                        contentDescription = "已同步".loc,
                                        tint = colors.accentGreen,
                                        modifier = Modifier.size(14.dp)
                                    )
                                }
                            }
                        }
                    }
                }

                // 斜杠命令悬浮气泡：完全浮在输入栏横线上方的会话区域底部（支持光标在句首或任意位置键入 "/"）
                Box(modifier = Modifier.align(Alignment.BottomCenter)) {
                    ChatScopedBoundary {
                        val activeSlashMatch = composerState.activeSlashMatch
                        val slashQuery = activeSlashMatch?.query?.takeIf { !composerState.isSlashPickerDismissed }
                        LaunchedEffect(slashQuery != null) {
                            if (slashQuery != null) {
                                viewModel.ensureSlashCommands()
                            } else {
                                composerState.slashHighlightedIndex = null
                            }
                        }
                        if (slashQuery != null && !uiState.showMentionPicker && !isInputExpanded) {
                            val filteredSlash = com.antigravity.mobile.data.model.SlashCommandFilter.filter(uiState.slashCommands, slashQuery)
                            LaunchedEffect(filteredSlash.size, slashQuery) {
                                composerState.slashHighlightedIndex = com.antigravity.mobile.data.service.PickerKeyboardNavigator.clampAfterListChange(
                                    composerState.slashHighlightedIndex,
                                    filteredSlash.size
                                )
                            }
                            SlashCommandPicker(
                                commands = filteredSlash,
                                selectedNames = uiState.selectedSlashCommands.map { it.name }.toSet(),
                                isLoading = uiState.isLoadingSlashCommands,
                                highlightedIndex = composerState.slashHighlightedIndex,
                                onSelect = {
                                    selectSlashOptionFromComposer(
                                        option = it,
                                        cursorForStrip = activeSlashMatch.endIndex,
                                        fromExpandedOverlay = false
                                    )
                                },
                                onDismiss = {
                                    composerState.slashHighlightedIndex = null
                                    composerState.isSlashPickerDismissed = true
                                },
                                modifier = Modifier.padding(top = 8.dp, bottom = 8.dp)
                            )
                        }
                    }
                }

                // 定位未加载早期轮次时的轻量过渡胶囊提示
                jumpingToTurnIndex?.let { jumpIdx ->
                    Surface(
                        shape = RoundedCornerShape(999.dp),
                        color = colors.surface.copy(alpha = 0.94f),
                        tonalElevation = 4.dp,
                        shadowElevation = 6.dp,
                        modifier = Modifier.align(Alignment.Center)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 2.dp,
                                color = colors.accentIndigo
                            )
                            Text(
                                text = "第 $jumpIdx 轮".loc,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary
                            )
                        }
                    }
                }

                // 浮动快速定位导航条 (Prompt Jump Stepper)
                val latestStepperNearBottomState = rememberUpdatedState(latestStepperNearBottom)
                val latestInputFocusedState = rememberUpdatedState(latestInputFocused)
                val latestMessagesEmptyState = rememberUpdatedState(latestMessagesEmpty)
                val currentTurnIndexState = rememberUpdatedState(currentTurnIndex)
                val isStepperVisible by remember {
                    derivedStateOf {
                        !latestStepperNearBottomState.value && (
                            (latestInputFocusedState.value && !latestMessagesEmptyState.value) ||
                                animatedStepperAlphaState.value > 0.01f
                            )
                    }
                }
                if (isStepperVisible) {
                    val canJumpTop by remember {
                        derivedStateOf {
                            currentTurnIndexState.value > 1 ||
                                listState.firstVisibleItemIndex > 0 ||
                                listState.firstVisibleItemScrollOffset > 480
                        }
                    }
                    com.antigravity.mobile.ui.components.PromptJumpStepper(
                        currentTurn = currentTurnIndex,
                        totalTurns = turns.size,
                        isAtTop = currentTurnIndex <= 1,
                        isAtLastTurn = currentTurnIndex >= turns.size,
                        compactBottomOnly = isInputFocused,
                        canJumpTop = canJumpTop,
                        onForceJumpTop = {
                            stepperAlphaTarget = 1.0f
                            val firstTurn = turns.firstOrNull()
                            if (firstTurn != null) {
                                jumpToTurn(firstTurn)
                            } else {
                                activeTurnJumpJob?.cancel()
                                lockedTurnIndex = null
                                hasUserInteracted = true
                                hasUserManuallyScrolledThisVisit = true
                                coroutineScope.launch {
                                    programmaticScrollGuard.run(settleDelayMs = 40L) {
                                        listState.animateScrollToItem(0)
                                    }
                                }
                            }
                        },
                        onJumpPrevious = {
                            stepperAlphaTarget = 1.0f
                            val targetTurn = (currentTurnIndex - 1).coerceAtLeast(1)
                            val matchTurn = turns.firstOrNull { it.turnIndex == targetTurn }
                            if (matchTurn != null) {
                                jumpToTurn(matchTurn)
                            }
                        },
                        onJumpNextOrBottom = {
                            stepperAlphaTarget = 1.0f
                            if (currentTurnIndex < turns.size) {
                                val targetTurn = currentTurnIndex + 1
                                val matchTurn = turns.firstOrNull { it.turnIndex == targetTurn }
                                if (matchTurn != null) {
                                    jumpToTurn(matchTurn)
                                }
                            } else {
                                activeTurnJumpJob?.cancel()
                                lockedTurnIndex = null
                                hasUserInteracted = false
                                hasUserManuallyScrolledThisVisit = true
                                wasUserScrollingDown = false
                                com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(effectiveCascadeId)
                                coroutineScope.launch {
                                    val total = listState.layoutInfo.totalItemsCount
                                    if (total > 0) {
                                        programmaticScrollGuard.run(settleDelayMs = 40L) {
                                            listState.animateScrollToItem(total - 1)
                                        }
                                    }
                                }
                            }
                        },
                        onForceJumpBottom = {
                            stepperAlphaTarget = 1.0f
                            activeTurnJumpJob?.cancel()
                            lockedTurnIndex = null
                            hasUserInteracted = false
                            hasUserManuallyScrolledThisVisit = true
                            wasUserScrollingDown = false
                            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(effectiveCascadeId)
                            coroutineScope.launch {
                                val total = listState.layoutInfo.totalItemsCount
                                if (total > 0) {
                                    programmaticScrollGuard.run(settleDelayMs = 40L) {
                                        listState.animateScrollToItem(total - 1)
                                    }
                                }
                            }
                        },
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(end = 14.dp, bottom = 12.dp)
                            .graphicsLayer {
                                val raw = animatedStepperAlphaState.value
                                alpha = if (latestInputFocused && !latestStepperNearBottom && !latestMessagesEmpty) {
                                    maxOf(raw, 0.58f)
                                } else {
                                    raw
                                }
                            }
                    )
                }

                // @ 上下文引用悬浮弹窗：悬浮在会话区域底部，避免挤占输入栏高度
                LaunchedEffect(uiState.showMentionPicker) {
                    if (!uiState.showMentionPicker) {
                        composerState.mentionHighlightedIndex = null
                    }
                }
                if (uiState.showMentionPicker && !isInputExpanded) {
                    LaunchedEffect(uiState.mentionCandidates.size, uiState.mentionQuery) {
                        composerState.mentionHighlightedIndex = com.antigravity.mobile.data.service.PickerKeyboardNavigator.clampAfterListChange(
                            composerState.mentionHighlightedIndex,
                            uiState.mentionCandidates.size
                        )
                    }
                    ContextMentionPicker(
                        candidates = uiState.mentionCandidates,
                        selectedItems = uiState.selectedContextItems,
                        query = uiState.mentionQuery,
                        isLoading = uiState.isLoadingMentions,
                        maxHeight = floatingPopupMaxHeight,
                        highlightedIndex = composerState.mentionHighlightedIndex,
                        onMoveHighlightPrev = {
                            composerState.mentionHighlightedIndex = com.antigravity.mobile.data.service.PickerKeyboardNavigator.movePrevious(
                                composerState.mentionHighlightedIndex,
                                uiState.mentionCandidates.size
                            )
                        },
                        onMoveHighlightNext = {
                            composerState.mentionHighlightedIndex = com.antigravity.mobile.data.service.PickerKeyboardNavigator.moveNext(
                                composerState.mentionHighlightedIndex,
                                uiState.mentionCandidates.size
                            )
                        },
                        onConfirmHighlighted = {
                            val idx = com.antigravity.mobile.data.service.PickerKeyboardNavigator.resolvedConfirmIndex(
                                composerState.mentionHighlightedIndex,
                                uiState.mentionCandidates.size
                            )
                            if (idx != null) {
                                haptic.light()
                                selectMentionItemFromComposer(uiState.mentionCandidates[idx])
                                true
                            } else {
                                false
                            }
                        },
                        onQueryChange = { viewModel.searchContextMentions(it) },
                        onSelect = { item ->
                            selectMentionItemFromComposer(item)
                        },
                        onDismiss = {
                            composerState.mentionHighlightedIndex = null
                            viewModel.closeMentionPicker(userDismissed = true)
                        },
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .padding(top = 8.dp, bottom = 8.dp)
                    )
                }

                // Workbench Module 4: Top-Right Collapsible Floating Overview Hub (概览)
                if (useFloatingOverviewHub && !(showVoiceTroubleshootBubble && !isInVoiceCall) && !isInputExpanded) {
                    val effectiveCid = uiState.cascadeId.ifBlank { cascadeId }
                    val isDraftHub = effectiveCid.isBlank() || effectiveCid.startsWith("local_draft_") || effectiveCid.startsWith("draft_")
                    val overviewDeliverables = remember(uiState.messages, isOverviewHubExpanded) {
                        if (isOverviewHubExpanded) extractOverviewDeliverables(uiState.messages) else emptyList()
                    }
                    val overviewSidecarLinks = remember(uiState.messages, isOverviewHubExpanded) {
                        if (isOverviewHubExpanded) SidecarUrlHelper.extractOverviewSidecarLinks(uiState.messages) else emptyList()
                    }
                    val overviewDevPreviewLinks = remember(uiState.messages, uiState.runningTasks, isOverviewHubExpanded) {
                        if (isOverviewHubExpanded) DevPreviewUrlHelper.extractOverviewDevPreviewLinks(uiState.messages, uiState.runningTasks) else emptyList()
                    }
                    ChatActivityFloatingHub(
                        isExpanded = isOverviewHubExpanded,
                        onExpandedChange = { expanded ->
                            if (expanded) dismissKeyboard()
                            isOverviewHubExpanded = expanded
                        },
                        showCollapsedPill = showFloatingActivityPill,
                        cascadeId = effectiveCid,
                        isDraftConversation = isDraftHub,
                        runningTasks = uiState.runningTasks,
                        globalBackgroundTasksCount = uiState.globalBackgroundTasks.size,
                        subagents = uiState.subagents,
                        sideQuestions = uiState.sideQuestions,
                        pendingInteraction = uiState.pendingInteraction,
                        deliverables = overviewDeliverables,
                        sidecarLinks = overviewSidecarLinks,
                        onOpenSidecarLink = { item ->
                            isOverviewHubExpanded = false
                            handleFileOrLinkClick(item.url, item.label)
                        },
                        devPreviewLinks = overviewDevPreviewLinks,
                        onOpenDevPreview = { item ->
                            isOverviewHubExpanded = false
                            handleFileOrLinkClick(item.url, item.title)
                        },
                        isSwarmActive = uiState.swarmBrief?.active == true,
                        swarmWorkingCount = uiState.swarmBrief?.workingCount ?: 0,
                        swarmTotalCount = uiState.swarmBrief?.totalMembers ?: 0,
                        swarmAttentionCount = uiState.swarmBrief?.attentionCount ?: 0,
                        isSwarmBannerVisible = isShowingSwarmBanner,
                        onToggleSwarmBanner = {
                            toggleSwarmBannerVisibility(showToastOnHide = false)
                            isOverviewHubExpanded = false
                        },
                        permissionCompactLabel = uiState.conversationPermissionCompactLabel,
                        effectivePermissionMode = uiState.effectiveConversationPermissionMode,
                        isPermissionOverridden = uiState.isConversationPermissionOverridden,
                        globalPermissionMode = uiState.permissionState.effectiveGlobalMode,
                        showPermissionSandboxLabels = uiState.permissionState.showSandboxLabels,
                        cachedChangesData = uiState.changesSheet?.data,
                        messageCount = uiState.messages.size,
                        canStopSubagents = compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.SUBAGENTS),
                        confirmBeforeStop = confirmBeforeStop,
                        maxAvailableHeight = maxHeight,
                        onOpenReview = {
                            isOverviewHubExpanded = false
                            viewModel.openChangesSheet()
                        },
                        onOpenWorkspaceFiles = {
                            isOverviewHubExpanded = false
                            viewModel.openChangesSheet()
                        },
                        onOpenGitCommit = {
                            isOverviewHubExpanded = false
                            viewModel.openGitSheet()
                        },
                        onOpenPluginsCenter = {
                            isOverviewHubExpanded = false
                            mcpSkillsInitialTabOverride = McpSkillsTab.MCP
                            showMcpSkillsSheet = true
                        },
                        onOpenBackgroundTasksCenter = {
                            isOverviewHubExpanded = false
                            mcpSkillsInitialTabOverride = McpSkillsTab.TASKS
                            showMcpSkillsSheet = true
                        },
                        onOpenSwarm = {
                            isOverviewHubExpanded = false
                            showSwarmSheet = true
                        },
                        onStartSideQuestion = {
                            isOverviewHubExpanded = false
                            btwAnchorStepIndex = null
                            btwAnchorPreview = null
                            btwSelectedQuote = null
                            showBtwSheet = true
                        },
                        onOpenSideQuestion = { targetId, targetTitle ->
                            isOverviewHubExpanded = false
                            openChildConversation(targetId, targetTitle)
                        },
                        onOpenSubagentDetail = { sub ->
                            isOverviewHubExpanded = false
                            selectedWorkflowSubagent = sub
                        },
                        onOpenDeliverable = { uri, title ->
                            isOverviewHubExpanded = false
                            handleFileOrLinkClick(uri, title)
                        },
                        onJumpPendingInteraction = {
                            isOverviewHubExpanded = false
                            dismissKeyboard()
                        },
                        onSelectPermissionMode = { chosen ->
                            showToolsPermissionTip = false
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(context)
                            if (chosen == "turbo" && !(uiState.isConversationPermissionOverridden && uiState.effectiveConversationPermissionMode == "turbo")) {
                                isOverviewHubExpanded = false
                                if (uiState.activeGuestShare?.isActive == true) {
                                    viewModel.setConversationPermissionMode("turbo") { msg -> phase3Notice = msg }
                                } else {
                                    pendingTurboModeConfirm = true
                                }
                            } else {
                                viewModel.setConversationPermissionMode(chosen) { msg -> phase3Notice = msg }
                            }
                        },
                        onStopTask = { task -> viewModel.stopTask(task) },
                        onSendTaskToBackground = { task ->
                            viewModel.sendTaskToBackground(task.stepIndex) { msg -> phase3Notice = msg }
                        },
                        onStopSubagent = { sub -> viewModel.stopSubagent(sub.conversationId) },
                        modifier = Modifier.align(Alignment.TopEnd)
                    )
                }
            }
    }
}
