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
import com.antigravity.mobile.ui.viewmodel.cancelStaleFetchOnRoutePopIfEmpty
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
import com.antigravity.mobile.ui.viewmodel.refreshGuestShare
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


import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.MutableIntState
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.service.HomeScreenQuickAction
import androidx.compose.runtime.MutableState

internal sealed interface EntryScrollTarget {
    data object Bottom : EntryScrollTarget
    data class UnreadAgentStart(val messageId: String) : EntryScrollTarget
    data class Bookmark(val messageId: String, val scrollOffsetPx: Int) : EntryScrollTarget
}


internal class ChatScreenEffectsHost(
    val cascadeId: String,
    val initialTitle: String,
    val viewModel: ChatViewModel,
    val isNewConversation: Boolean,
    val isUnreadOnEntry: Boolean,
    val initialStatus: ConversationStatus?,
    val initialLaunchAction: HomeScreenQuickAction.ChatLaunchAction?,
    val onConsumeInitialLaunchAction: () -> Unit,
    val isSplitDetail: Boolean,
    val isSidebarVisible: Boolean,
    val onToggleSidebar: (() -> Unit)?,
    val context: android.content.Context,
    val haptic: com.antigravity.mobile.ui.util.HapticManager,
    val focusRequester: FocusRequester,
    val composerState: ChatComposerState,
    val keyboardController: androidx.compose.ui.platform.SoftwareKeyboardController?,
    val textToolbar: androidx.compose.ui.platform.TextToolbar,
    val dismissKeyboard: () -> Unit,
    val rawUiState: com.antigravity.mobile.ui.viewmodel.ChatUiState,
    val saveScrollBookmarkRef: Array<(() -> Unit)?>,
    hasNavigatedBackState: MutableState<Boolean>,
    preserveScrollOnReturnState: MutableState<Boolean>,
    savedReturnWasNearBottomState: MutableState<Boolean>,
    savedReturnAnchorMessageIdState: MutableState<String?>,
    savedReturnAnchorOffsetPxState: MutableIntState,
    savedScrollIndexState: MutableIntState,
    savedScrollOffsetState: MutableIntState,
    hasConsumedUnreadEntryState: MutableState<Boolean>,
    isLeavingToChildState: MutableState<Boolean>,
    val effectiveCascadeId: String,
    val effectiveIsNewConversation: Boolean,
    val isSessionMismatched: Boolean,
    val uiState: com.antigravity.mobile.ui.viewmodel.ChatUiState,
    val latestEffectiveCascadeId: String,
    val latestEffectiveIsNewConversation: Boolean,
    val latestIsSessionMismatched: Boolean,
    val latestIsLeavingToChild: Boolean,
    val latestHasNavigatedBack: Boolean,
    val latestOwnedUiState: com.antigravity.mobile.ui.viewmodel.ChatUiState,
    val handleBackNavigation: () -> Unit,
    val scrollToBottomTrigger: Int,
    val entryLoadCompletedTick: Int,
    val listState: LazyListState,
    val colors: com.antigravity.mobile.ui.theme.AntigravityColors,
    val shouldShowThinkingBubble: Boolean,
    val coroutineScope: kotlinx.coroutines.CoroutineScope,
    val adaptiveScrollJob: Job?,
    val viewportShrinkScrollJob: Job?,
    val lastImeIncreaseAtMs: LongArray,
    val programmaticScrollGuard: ProgrammaticScrollGuard,
    val isProgrammaticScrolling: Boolean,
    isInputFocusedState: MutableState<Boolean>,
    val isImeVisible: Boolean,
    showMcpSkillsSheetState: MutableState<Boolean>,
    mcpSkillsInitialTabOverrideState: MutableState<com.antigravity.mobile.ui.components.McpSkillsTab?>,
    showSwarmSheetState: MutableState<Boolean>,
    isInputExpandedState: MutableState<Boolean>,
    hasInitiallyAlignedState: MutableState<Boolean>,
    hasUserInteractedState: MutableState<Boolean>,
    hasUserManuallyScrolledThisVisitState: MutableState<Boolean>,
    userDragTickState: MutableIntState,
    val entryBookmark: com.antigravity.mobile.ui.viewmodel.ChatScrollBookmark?,
    val entryIsUnread: Boolean,
    isAwaitingEntryRevealState: MutableState<Boolean>,
    hasAppliedEntryBookmarkState: MutableState<Boolean>,
    lastAppliedEntryAnchorIdState: MutableState<String?>,
    wasUserScrollingDownState: MutableState<Boolean>,
    previousMessageCountState: MutableIntState,
    lastTriggerState: MutableIntState,
    val bookmarkBottomTolerancePx: Float,
    val isNearBottom: Boolean,
    val latestInputFocused: Boolean,
    val latestIsImeVisible: Boolean,
    val latestHasInitiallyAligned: Boolean,
    val latestHasUserInteracted: Boolean,
    val latestHasUserManuallyScrolled: Boolean,
    val latestIsNearBottom: Boolean,
    val needsBottomAnchorAction: () -> Boolean,
    val performAdaptiveCardScrollAction: (Boolean) -> Unit,
    showAttachmentSheetState: MutableState<Boolean>,
    focusInputAfterCaptureDismissState: MutableState<Boolean>,
    val scheduleFocusAfterCaptureDismiss: () -> Unit,
    val launchCamera: () -> Unit,
    val cameraPermissionLauncher: androidx.activity.compose.ManagedActivityResultLauncher<String, Boolean>,
    val isDocumentScannerSupported: Boolean,
    val launchDocumentScanner: () -> Unit,
    val isAlwaysMicCardActive: Boolean,
    val isDictationHoldLocked: Boolean,
    val requestStartLockedDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource) -> Boolean,
    val onStopLockedDictationToEdit: () -> Unit,
    val useGlassAttachmentPopover: Boolean,
    isOverviewHubExpandedState: MutableState<Boolean>,
    showSharedBranchContextState: MutableState<Boolean>,
    selectedGitHubPRUrlState: MutableState<String?>,
    pendingExternalLinkState: MutableState<PendingExternalLinkAction?>,
    pendingExternalLinkFromModalState: MutableState<Boolean>,
    textCopiedHintVisibleState: MutableState<Boolean>,
    val lifecycleOwner: androidx.lifecycle.LifecycleOwner,
    hasAutoFocusedForSessionState: MutableState<Boolean>,
    initialKeyboardLatchState: MutableState<Boolean>,
) {
    var hasNavigatedBack: Boolean by hasNavigatedBackState
    var preserveScrollOnReturn: Boolean by preserveScrollOnReturnState
    var savedReturnWasNearBottom: Boolean by savedReturnWasNearBottomState
    var savedReturnAnchorMessageId: String? by savedReturnAnchorMessageIdState
    var savedReturnAnchorOffsetPx: Int by savedReturnAnchorOffsetPxState
    var savedScrollIndex: Int by savedScrollIndexState
    var savedScrollOffset: Int by savedScrollOffsetState
    var hasConsumedUnreadEntry: Boolean by hasConsumedUnreadEntryState
    var isLeavingToChild: Boolean by isLeavingToChildState
    var isInputFocused: Boolean by isInputFocusedState
    var showMcpSkillsSheet: Boolean by showMcpSkillsSheetState
    var mcpSkillsInitialTabOverride: com.antigravity.mobile.ui.components.McpSkillsTab? by mcpSkillsInitialTabOverrideState
    var showSwarmSheet: Boolean by showSwarmSheetState
    var isInputExpanded: Boolean by isInputExpandedState
    var hasInitiallyAligned: Boolean by hasInitiallyAlignedState
    var hasUserInteracted: Boolean by hasUserInteractedState
    var hasUserManuallyScrolledThisVisit: Boolean by hasUserManuallyScrolledThisVisitState
    var userDragTick: Int by userDragTickState
    var isAwaitingEntryReveal: Boolean by isAwaitingEntryRevealState
    var hasAppliedEntryBookmark: Boolean by hasAppliedEntryBookmarkState
    var lastAppliedEntryAnchorId: String? by lastAppliedEntryAnchorIdState
    var wasUserScrollingDown: Boolean by wasUserScrollingDownState
    var previousMessageCount: Int by previousMessageCountState
    var lastTrigger: Int by lastTriggerState
    var showAttachmentSheet: Boolean by showAttachmentSheetState
    var focusInputAfterCaptureDismiss: Boolean by focusInputAfterCaptureDismissState
    var isOverviewHubExpanded: Boolean by isOverviewHubExpandedState
    var showSharedBranchContext: Boolean by showSharedBranchContextState
    var selectedGitHubPRUrl: String? by selectedGitHubPRUrlState
    var pendingExternalLink: PendingExternalLinkAction? by pendingExternalLinkState
    var pendingExternalLinkFromModal: Boolean by pendingExternalLinkFromModalState
    var textCopiedHintVisible: Boolean by textCopiedHintVisibleState
    var hasAutoFocusedForSession: Boolean by hasAutoFocusedForSessionState
    var initialKeyboardLatch: Boolean by initialKeyboardLatchState

    fun needsBottomAnchor(): Boolean = needsBottomAnchorAction()
    fun performAdaptiveCardScroll(resetUserInteraction: Boolean = false) = performAdaptiveCardScrollAction(resetUserInteraction)
}

@Composable
internal fun ChatScreenEffectsHost.ChatScreenLifecycleAndScrollEffects() {
    BackHandler(enabled = !isSplitDetail) {
        handleBackNavigation()
    }
    BackHandler(enabled = isSplitDetail && !isSidebarVisible && onToggleSidebar != null) {
        onToggleSidebar?.invoke()
    }
    BackHandler(enabled = isInputExpanded && !hasNavigatedBack) {
        isInputExpanded = false
    }
    BackHandler(enabled = isOverviewHubExpanded && !hasNavigatedBack) {
        isOverviewHubExpanded = false
    }
    BackHandler(enabled = showAttachmentSheet && useGlassAttachmentPopover && !hasNavigatedBack) {
        showAttachmentSheet = false
    }
    BackHandler(enabled = isAlwaysMicCardActive && isDictationHoldLocked && !hasNavigatedBack) {
        onStopLockedDictationToEdit()
    }

    fun saveCurrentScrollBookmarkAndReadState() {
        val state = viewModel.uiState.value
        val activeId = state.cascadeId
        val targetId = latestEffectiveCascadeId
        if (!latestHasInitiallyAligned || activeId.isBlank() || activeId != targetId) return
        if (isDraftCascadeId(activeId) || state.messages.isEmpty()) return

        val layoutInfo = listState.layoutInfo
        val visibleItems = layoutInfo.visibleItemsInfo
        val total = layoutInfo.totalItemsCount
        if (visibleItems.isEmpty() || total == 0) return

        val lastVisible = visibleItems.last()
        val distFromBottomPx = if (lastVisible.index < total - 1) {
            Float.MAX_VALUE
        } else {
            val lastItemBottom = lastVisible.offset + lastVisible.size
            val viewportEnd = layoutInfo.viewportEndOffset - layoutInfo.afterContentPadding
            maxOf(0f, (lastItemBottom - viewportEnd).toFloat())
        }
        val isAtBottomNow = latestIsNearBottom || !listState.canScrollForward || distFromBottomPx <= bookmarkBottomTolerancePx

        if (!state.isRunning && !state.isAwaitingResponse) {
            viewModel.markLocallyViewedNow(activeId)
        }

        // 铁律：仅在用户本次亲手手动滑动/跳轮打断跟底时才写入书签；
        // 自动跟底态绝不因布局测高/异步图片/网络追加误存“幽灵书签”。
        if (!latestHasUserInteracted || !latestHasUserManuallyScrolled) {
            if (isAtBottomNow && !latestHasUserInteracted) {
                com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(activeId)
            }
            return
        }

        if (isAtBottomNow) {
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(activeId)
            return
        }

        val keyToMessageId = buildMessageRenderKeyLookup(state.messages)
        val anchor = captureTopVisibleMessageAnchor(
            visibleItems = visibleItems.map { item ->
                VisibleChatItemSnapshot(
                    key = item.key as? String,
                    offsetPx = item.offset,
                    sizePx = item.size
                )
            },
            keyToMessageId = keyToMessageId
        )
        if (anchor != null) {
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.save(
                activeId,
                com.antigravity.mobile.ui.viewmodel.ChatScrollBookmark(
                    anchorMessageId = anchor.messageId,
                    anchorScrollOffsetPx = anchor.scrollOffsetPx
                )
            )
        }
    }
    saveScrollBookmarkRef[0] = ::saveCurrentScrollBookmarkAndReadState

    DisposableEffect(lifecycleOwner, cascadeId) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_RESUME -> {
                    val state = viewModel.uiState.value
                    val activeId = latestEffectiveCascadeId
                    if (activeId.isNotBlank() && !state.isRunning && !state.isAwaitingResponse) {
                        viewModel.markLocallyViewedNow(activeId)
                    }
                }
                Lifecycle.Event.ON_PAUSE -> {
                    saveCurrentScrollBookmarkAndReadState()
                    textToolbar.hide()
                    if (viewModel.uiState.value.cascadeId == latestEffectiveCascadeId) {
                        viewModel.saveDraft(flushRemote = true)
                    }
                }
                Lifecycle.Event.ON_STOP -> {
                    textToolbar.hide()
                    if (viewModel.uiState.value.cascadeId == latestEffectiveCascadeId) {
                        viewModel.saveDraft(flushRemote = true)
                    }
                }
                else -> {}
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            viewModel.onComposerFocusChanged(false)
            lifecycleOwner.lifecycle.removeObserver(observer)
            if (!hasNavigatedBack) {
                saveCurrentScrollBookmarkAndReadState()
                runCatching { textToolbar.hide() }
                if (viewModel.uiState.value.cascadeId == latestEffectiveCascadeId) {
                    viewModel.saveDraft(flushRemote = true)
                    if (!latestIsLeavingToChild) {
                        viewModel.cancelStaleFetchOnRoutePopIfEmpty(latestEffectiveCascadeId)
                    }
                }
            }
        }
    }

    // 共享的 ChatViewModel 同一时刻只装载一个会话：子代理会话压栈后，返回时必须把本会话重新装回来
    // （并按进入前「贴底自动跟底态 vs 历史阅读锚点态」精确还原滚动位置）。
    // 使用单飞 sessionEntryJob 消除首次进入与 RESUMED 兜底并发重入及 isSessionMismatched 自取消竞态。
    var sessionEntryJob by remember(cascadeId) { mutableStateOf<Job?>(null) }
    var hasCompletedInitialEnter by remember(cascadeId) { mutableStateOf(false) }

    suspend fun enterSession() {
        val targetCascadeId = latestEffectiveCascadeId
        val targetIsNew = latestEffectiveIsNewConversation
        val returningFromChild = preserveScrollOnReturn
        val restoreToBottom = savedReturnWasNearBottom
        val anchorMsgId = savedReturnAnchorMessageId
        val anchorOffsetPx = savedReturnAnchorOffsetPx
        val fallbackIndex = savedScrollIndex
        val fallbackOffset = savedScrollOffset
        if (!returningFromChild) {
            hasInitiallyAligned = false
            hasUserInteracted = (entryBookmark != null && !entryIsUnread)
            hasUserManuallyScrolledThisVisit = false
            hasAppliedEntryBookmark = false
            lastAppliedEntryAnchorId = null
            previousMessageCount = 0
        } else if (restoreToBottom) {
            hasUserInteracted = false
            wasUserScrollingDown = false
            hasUserManuallyScrolledThisVisit = false
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(targetCascadeId)
        } else {
            hasUserInteracted = true
            wasUserScrollingDown = false
            hasUserManuallyScrolledThisVisit = true
        }
        lastTrigger = scrollToBottomTrigger
        viewModel.initSession(
            cascadeId = targetCascadeId,
            initialTitle = initialTitle,
            isNewConversation = targetIsNew,
            isUnread = if (returningFromChild || hasConsumedUnreadEntry) false else isUnreadOnEntry,
            conversationStatus = initialStatus
        )
        viewModel.refreshPermissionSettings()
        viewModel.refreshGuestShare()
        viewModel.refreshProjectTrust()
        if (returningFromChild) {
            val dragTickAtStart = userDragTick
            var restored = false
            try {
                val ready = withTimeoutOrNull(4000L) {
                    snapshotFlow {
                        val raw = rawUiState
                        if (raw.cascadeId != targetCascadeId || raw.messages.isEmpty()) {
                            false
                        } else {
                            val layout = buildChatRenderedLayout(
                                messages = raw.messages,
                                branchOrigin = raw.branchOrigin,
                                showSharedBranchContext = showSharedBranchContext,
                                hasMore = raw.hasMore,
                                isRunning = raw.isRunning,
                                isAwaitingResponse = raw.isAwaitingResponse
                            )
                            isReturnLayoutReady(
                                currentUiCascadeId = raw.cascadeId,
                                targetCascadeId = targetCascadeId,
                                messageCount = raw.messages.size,
                                expectedLazyItemCount = layout.totalLazyItemCount,
                                measuredTotalItemsCount = listState.layoutInfo.totalItemsCount
                            )
                        }
                    }.first { it }
                } == true

                if (ready) {
                    // 等待 LazyColumn 完成本会话首帧排版后再执行 scrollToItem，避免作用到旧子代理布局或未就绪列表
                    androidx.compose.runtime.withFrameNanos { }
                    val currentRaw = viewModel.uiState.value
                    if (currentRaw.cascadeId == targetCascadeId &&
                        currentRaw.messages.isNotEmpty() &&
                        userDragTick == dragTickAtStart
                    ) {
                        val total = listState.layoutInfo.totalItemsCount
                        if (total > 0) {
                            val renderedLayout = buildChatRenderedLayout(
                                messages = currentRaw.messages,
                                branchOrigin = currentRaw.branchOrigin,
                                showSharedBranchContext = showSharedBranchContext,
                                hasMore = currentRaw.hasMore,
                                isRunning = currentRaw.isRunning,
                                isAwaitingResponse = currentRaw.isAwaitingResponse
                            )
                            val resolvedAnchorIdx = if (restoreToBottom) {
                                -1
                            } else {
                                renderedLayout.resolveItemIndex(
                                    targetMessageId = anchorMsgId,
                                    branchOrigin = currentRaw.branchOrigin,
                                    showSharedBranchContext = showSharedBranchContext
                                )
                            }
                            val plan = resolveReturnScrollPlan(
                                wasNearBottom = restoreToBottom,
                                resolvedAnchorIndex = resolvedAnchorIdx,
                                anchorScrollOffsetPx = anchorOffsetPx,
                                fallbackIndex = fallbackIndex,
                                fallbackScrollOffsetPx = fallbackOffset,
                                totalItemsCount = total
                            )
                            var alignedMsgCount = currentRaw.messages.size
                            programmaticScrollGuard.run(settleDelayMs = 50L) {
                                when (plan) {
                                    ReturnScrollPlan.Bottom -> {
                                        listState.scrollToItem(total - 1, 0)
                                        androidx.compose.runtime.withFrameNanos { }
                                        val settledRaw = viewModel.uiState.value
                                        if (settledRaw.cascadeId == targetCascadeId &&
                                            userDragTick == dragTickAtStart &&
                                            !hasUserInteracted
                                        ) {
                                            val settledTotal = listState.layoutInfo.totalItemsCount
                                            if (settledTotal > 0 && (listState.canScrollForward || needsBottomAnchor())) {
                                                listState.scrollToItem(settledTotal - 1, 0)
                                                alignedMsgCount = settledRaw.messages.size
                                            }
                                        }
                                    }
                                    is ReturnScrollPlan.Item -> {
                                        listState.scrollToItem(plan.index, plan.scrollOffsetPx)
                                        androidx.compose.runtime.withFrameNanos { }
                                        val settledRaw = viewModel.uiState.value
                                        if (settledRaw.cascadeId == targetCascadeId &&
                                            userDragTick == dragTickAtStart &&
                                            !listState.isScrollInProgress
                                        ) {
                                            val settledTotal = listState.layoutInfo.totalItemsCount
                                            if (settledTotal > 0) {
                                                val settledLayout = buildChatRenderedLayout(
                                                    messages = settledRaw.messages,
                                                    branchOrigin = settledRaw.branchOrigin,
                                                    showSharedBranchContext = showSharedBranchContext,
                                                    hasMore = settledRaw.hasMore,
                                                    isRunning = settledRaw.isRunning,
                                                    isAwaitingResponse = settledRaw.isAwaitingResponse
                                                )
                                                val settledAnchorIdx = settledLayout.resolveItemIndex(
                                                    targetMessageId = anchorMsgId,
                                                    branchOrigin = settledRaw.branchOrigin,
                                                    showSharedBranchContext = showSharedBranchContext
                                                )
                                                val settledPlan = resolveReturnScrollPlan(
                                                    wasNearBottom = false,
                                                    resolvedAnchorIndex = settledAnchorIdx,
                                                    anchorScrollOffsetPx = anchorOffsetPx,
                                                    fallbackIndex = fallbackIndex,
                                                    fallbackScrollOffsetPx = fallbackOffset,
                                                    totalItemsCount = settledTotal
                                                )
                                                if (settledPlan is ReturnScrollPlan.Item) {
                                                    val indexOff = listState.firstVisibleItemIndex != settledPlan.index &&
                                                        (listState.firstVisibleItemIndex > settledPlan.index || listState.canScrollForward)
                                                    val offsetOff = listState.firstVisibleItemIndex == settledPlan.index &&
                                                        kotlin.math.abs(listState.firstVisibleItemScrollOffset - settledPlan.scrollOffsetPx) > 8
                                                    if (indexOff || offsetOff) {
                                                        listState.scrollToItem(settledPlan.index, settledPlan.scrollOffsetPx)
                                                    }
                                                }
                                                alignedMsgCount = settledRaw.messages.size
                                            }
                                        }
                                    }
                                }
                            }
                            previousMessageCount = alignedMsgCount
                            hasInitiallyAligned = true
                            hasConsumedUnreadEntry = true
                            restored = true
                        }
                    }
                }
            } finally {
                if (!latestIsLeavingToChild && viewModel.uiState.value.cascadeId == targetCascadeId) {
                    if (!restored && restoreToBottom && userDragTick == dragTickAtStart) {
                        hasInitiallyAligned = false
                    }
                    preserveScrollOnReturn = false
                    savedReturnAnchorMessageId = null
                    savedReturnAnchorOffsetPx = 0
                }
            }
        }
    }

    fun requestSessionEntry(): Job {
        sessionEntryJob?.takeIf { it.isActive }?.let { return it }
        val job = coroutineScope.launch {
            enterSession()
            hasCompletedInitialEnter = true
        }
        sessionEntryJob = job
        return job
    }

    var hasConsumedInitialLaunchAction by remember(cascadeId) { mutableStateOf(false) }
    val latestOnConsumeInitialLaunchAction by rememberUpdatedState(onConsumeInitialLaunchAction)

    LaunchedEffect(isImeVisible, isInputFocused) {
        if (isImeVisible || isInputFocused) {
            initialKeyboardLatch = false
        }
    }

    LaunchedEffect(cascadeId, isNewConversation) {
        requestSessionEntry().join()
        // Brand-new empty conversations immediately focus input & pop up keyboard without flicker,
        // unless a one-shot capture launch action (camera / document scanner) is taking over entry.
        if (initialLaunchAction == null && latestEffectiveIsNewConversation && !latestIsSessionMismatched && latestOwnedUiState.pendingInteraction == null && !hasAutoFocusedForSession) {
            hasAutoFocusedForSession = true
            delay(50)
            if (initialKeyboardLatch && !latestIsSessionMismatched && latestOwnedUiState.messages.isEmpty() && latestOwnedUiState.pendingInteraction == null) {
                if (composerState.isInlineInputMounted && focusRequester.requestFocusSafely()) {
                    keyboardController?.show()
                }
                delay(650)
                initialKeyboardLatch = false
            }
        }
    }

    LaunchedEffect(cascadeId, initialLaunchAction) {
        val action = initialLaunchAction ?: return@LaunchedEffect
        if (hasConsumedInitialLaunchAction) return@LaunchedEffect
        hasAutoFocusedForSession = true
        initialKeyboardLatch = false
        requestSessionEntry().join()
        delay(220)
        if (hasConsumedInitialLaunchAction) return@LaunchedEffect
        hasConsumedInitialLaunchAction = true
        when (action) {
            com.antigravity.mobile.data.service.HomeScreenQuickAction.ChatLaunchAction.CAMERA -> {
                if (com.antigravity.mobile.ui.components.isCameraUnavailableOrRestricted(context)) {
                    android.widget.Toast.makeText(context, "无法打开相机".loc, android.widget.Toast.LENGTH_SHORT).show()
                    focusInputAfterCaptureDismiss = true
                    scheduleFocusAfterCaptureDismiss()
                } else {
                    focusInputAfterCaptureDismiss = true
                    val hasCameraPermission = androidx.core.content.ContextCompat.checkSelfPermission(
                        context,
                        android.Manifest.permission.CAMERA
                    ) == android.content.pm.PackageManager.PERMISSION_GRANTED
                    if (hasCameraPermission) {
                        launchCamera()
                    } else {
                        cameraPermissionLauncher.launch(android.Manifest.permission.CAMERA)
                    }
                }
            }
            com.antigravity.mobile.data.service.HomeScreenQuickAction.ChatLaunchAction.DOCUMENT_SCANNER -> {
                if (isDocumentScannerSupported) {
                    focusInputAfterCaptureDismiss = true
                    launchDocumentScanner()
                } else {
                    android.widget.Toast.makeText(context, "当前设备暂不支持原生文档扫描".loc, android.widget.Toast.LENGTH_SHORT).show()
                    focusInputAfterCaptureDismiss = true
                    scheduleFocusAfterCaptureDismiss()
                }
            }
            com.antigravity.mobile.data.service.HomeScreenQuickAction.ChatLaunchAction.DICTATE -> {
                dismissKeyboard()
                requestStartLockedDictation(com.antigravity.mobile.ui.util.DictationTriggerSource.ALWAYS_MIC)
            }
        }
        latestOnConsumeInitialLaunchAction()
    }

    // 兜底：本页回到前台（RESUMED）时，若共享 ViewModel 装载的仍是别的会话（典型：快速推栈/退栈未触发销毁重组），
    // 通过单飞 requestSessionEntry() 恢复本会话；LaunchedEffect 仅以 isScreenResumed 为 key，
    // 绝不因 initSession 修正 isSessionMismatched 而自取消滚动恢复。
    val lifecycleState by lifecycleOwner.lifecycle.currentStateFlow.collectAsState()
    val isScreenResumed = lifecycleState == Lifecycle.State.RESUMED
    LaunchedEffect(isScreenResumed) {
        if (!isScreenResumed) {
            isLeavingToChild = false
            return@LaunchedEffect
        }
        if (hasCompletedInitialEnter && !latestIsSessionMismatched) {
            viewModel.refreshPermissionSettings()
            viewModel.refreshGuestShare()
        }
        snapshotFlow { latestIsSessionMismatched to latestIsLeavingToChild }.collect { (mismatched, leaving) ->
            if (shouldTriggerResumedSessionRecovery(
                    isScreenResumed = true,
                    isSessionMismatched = mismatched,
                    isLeavingToChild = leaving,
                    hasNavigatedBack = latestHasNavigatedBack,
                    effectiveCascadeId = latestEffectiveCascadeId,
                    effectiveIsNewConversation = latestEffectiveIsNewConversation,
                    isSessionEntryInFlight = sessionEntryJob?.isActive == true
                )
            ) {
                requestSessionEntry()
            }
        }
    }

    LaunchedEffect(uiState.focusInputTrigger) {
        if (!isSessionMismatched && uiState.focusInputTrigger > 0) {
            delay(150)
            composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
        }
    }

    fun resolveRenderedMessagesAndItemIndex(targetMessageId: String?): Pair<List<com.antigravity.mobile.data.model.GatewayMessageItem>, Int> {
        val state = viewModel.uiState.value
        val layout = buildChatRenderedLayout(
            messages = state.messages,
            branchOrigin = state.branchOrigin,
            showSharedBranchContext = showSharedBranchContext,
            hasMore = state.hasMore,
            isRunning = state.isRunning,
            isAwaitingResponse = state.isAwaitingResponse
        )
        val resolvedIdx = layout.resolveItemIndex(
            targetMessageId = targetMessageId,
            branchOrigin = state.branchOrigin,
            showSharedBranchContext = showSharedBranchContext
        )
        return layout.renderedMessages to resolvedIdx
    }

    /**
     * 统一进场目标解析（三档极简确定性规则，与 iOS / Web 完全对齐）：
     * 0. 运行中 / 流式输出 → 最底部；
     * 1. 有新未读对话且第一次点进来 → 最新一轮 Agent 回复开头（优先于旧书签）；
     * 2. 上次手动滑动停留在非底部位置（书签）且锚点仍在当前渲染列表内 → 恢复该书签高度；
     * 3. 默认兜底 → 最底部。
     */
    fun resolveEntryTarget(): EntryScrollTarget {
        val state = viewModel.uiState.value
        val (renderedMessages, _) = resolveRenderedMessagesAndItemIndex(null)
        if (renderedMessages.isEmpty()) return EntryScrollTarget.Bottom

        val isActivelyRunning = state.isRunning
            || state.isAwaitingResponse
            || state.runningTasks.hasBlockingTasks
            || (initialStatus?.isRunning == true)
        if (isActivelyRunning) return EntryScrollTarget.Bottom

        if (entryIsUnread && renderedMessages.lastOrNull()?.isUser != true) {
            val lastUserIdx = renderedMessages.indexOfLast { it.isUser }
            val agentId = if (lastUserIdx >= 0) {
                renderedMessages.subList(lastUserIdx + 1, renderedMessages.size)
                    .firstOrNull { it.isAgent }?.id
            } else {
                renderedMessages.lastOrNull { it.isAgent }?.id
            }
            if (agentId != null) {
                val (_, idx) = resolveRenderedMessagesAndItemIndex(agentId)
                if (idx >= 0) return EntryScrollTarget.UnreadAgentStart(agentId)
            }
        }

        val bookmark = entryBookmark
        if (bookmark != null) {
            val (_, idx) = resolveRenderedMessagesAndItemIndex(bookmark.anchorMessageId)
            if (idx >= 0) {
                return EntryScrollTarget.Bookmark(bookmark.anchorMessageId, bookmark.anchorScrollOffsetPx.coerceAtLeast(0))
            }
        }
        return EntryScrollTarget.Bottom
    }

    suspend fun performInitialAlignment(isPostNetworkRefresh: Boolean = false) {
        val state = viewModel.uiState.value
        val activeCascadeId = latestEffectiveCascadeId
        if (state.cascadeId != activeCascadeId || state.messages.isEmpty() || preserveScrollOnReturn || hasUserManuallyScrolledThisVisit) {
            return
        }

        val rawTarget = resolveEntryTarget()
        val target = if (!isPostNetworkRefresh &&
            (state.isEntryCacheKnownStale || state.syncFailureWhileCached != null) &&
            rawTarget is EntryScrollTarget.UnreadAgentStart
        ) {
            EntryScrollTarget.Bottom
        } else {
            rawTarget
        }
        if (isPostNetworkRefresh) {
            when (target) {
                is EntryScrollTarget.UnreadAgentStart -> {
                    if (hasAppliedEntryBookmark && lastAppliedEntryAnchorId == target.messageId) return
                }
                is EntryScrollTarget.Bookmark -> {
                    if (hasAppliedEntryBookmark) return
                }
                is EntryScrollTarget.Bottom -> {
                    if (hasAppliedEntryBookmark && hasUserInteracted) return
                }
            }
        }

        val totalCount = listState.layoutInfo.totalItemsCount
        val (renderedMessages, _) = resolveRenderedMessagesAndItemIndex(null)
        val fallbackLastIndex = maxOf(0, renderedMessages.size + (if (state.hasMore) 1 else 0) + (if (state.branchOrigin != null) 1 else 0))
        val defaultBottomIndex = if (totalCount > 0) totalCount - 1 else fallbackLastIndex

        programmaticScrollGuard.run(settleDelayMs = 50L) {
            when (target) {
                is EntryScrollTarget.Bottom -> {
                    if (entryBookmark != null && isPostNetworkRefresh) {
                        // 服务端最新快照中仍无旧书签锚点：清理失效书签，安全落底
                        com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(activeCascadeId)
                    }
                    hasUserInteracted = false
                    if (defaultBottomIndex >= 0) {
                        if (!isPostNetworkRefresh || needsBottomAnchor()) {
                            listState.scrollToItem(defaultBottomIndex, 0)
                        }
                    }
                }
                is EntryScrollTarget.UnreadAgentStart -> {
                    // 新未读回复优先生效，清理过时旧书签
                    com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(activeCascadeId)
                    val (_, idx) = resolveRenderedMessagesAndItemIndex(target.messageId)
                    if (idx >= 0) {
                        listState.scrollToItem(idx, 0)
                        hasAppliedEntryBookmark = true
                        lastAppliedEntryAnchorId = target.messageId
                        androidx.compose.runtime.withFrameNanos { }
                        // 若未读 Agent 回复较短、对齐后已自然触底，直接保持自动跟底态，不弹回底按钮
                        hasUserInteracted = listState.canScrollForward && !isNearBottom
                    } else if (defaultBottomIndex >= 0) {
                        hasUserInteracted = false
                        listState.scrollToItem(defaultBottomIndex, 0)
                    }
                }
                is EntryScrollTarget.Bookmark -> {
                    val (_, idx) = resolveRenderedMessagesAndItemIndex(target.messageId)
                    if (idx >= 0) {
                        hasUserInteracted = true
                        listState.scrollToItem(idx, target.scrollOffsetPx.coerceAtLeast(0))
                        hasAppliedEntryBookmark = true
                        lastAppliedEntryAnchorId = target.messageId
                    } else if (defaultBottomIndex >= 0) {
                        hasUserInteracted = false
                        listState.scrollToItem(defaultBottomIndex, 0)
                    }
                }
            }
        }
    }

    // Phase 1: 单次确定性进场对齐（等待本会话消息与 LazyColumn 条目就绪后一次性落位，杜绝多阶段定时器连跳）
    LaunchedEffect(
        rawUiState.cascadeId,
        uiState.messages.isNotEmpty(),
        effectiveCascadeId,
        hasInitiallyAligned,
        preserveScrollOnReturn,
        uiState.isEntryCacheKnownStale,
        isAwaitingEntryReveal
    ) {
        if (!isSessionMismatched && uiState.messages.isNotEmpty() && !hasInitiallyAligned && !preserveScrollOnReturn) {
            // Known-stale cached snapshot is held invisible until first live WS/HTTP frame lands
            // (or the 420ms offline fallback clears isAwaitingEntryReveal); skip locking stale unread anchors.
            if (uiState.isEntryCacheKnownStale && isAwaitingEntryReveal) {
                return@LaunchedEffect
            }
            withTimeoutOrNull(600) {
                snapshotFlow { listState.layoutInfo.totalItemsCount }.first { it > 0 }
            }
            if (!latestIsSessionMismatched && !hasUserManuallyScrolledThisVisit && !preserveScrollOnReturn) {
                performInitialAlignment(isPostNetworkRefresh = false)
                // 仅当目标为底部且首帧末条超长气泡测高后仍未触底时，单帧补齐到末尾 chat_bottom_spacer
                if (!latestIsSessionMismatched && !hasAppliedEntryBookmark && !hasUserManuallyScrolledThisVisit && !preserveScrollOnReturn) {
                    androidx.compose.runtime.withFrameNanos { }
                    if (!latestIsSessionMismatched && !hasUserManuallyScrolledThisVisit && !hasUserInteracted && listState.canScrollForward) {
                        val total = listState.layoutInfo.totalItemsCount
                        if (total > 0) {
                            programmaticScrollGuard.run(settleDelayMs = 50L) {
                                listState.scrollToItem(total - 1, 0)
                            }
                        }
                    }
                }
            }
            if (!latestIsSessionMismatched) {
                previousMessageCount = viewModel.uiState.value.messages.size
                hasInitiallyAligned = true
                hasConsumedUnreadEntry = true
                if (isAwaitingEntryReveal && !viewModel.uiState.value.isEntryCacheKnownStale) {
                    isAwaitingEntryReveal = false
                }
            }
        }
    }

    // Phase 2: 网络首包返回后的单次补齐（新未读回复更新、书签未命中缓存、或底部新增内容时补齐；已精准落位则零跳动）
    LaunchedEffect(entryLoadCompletedTick) {
        if (entryLoadCompletedTick > 0
            && !isSessionMismatched
            && uiState.messages.isNotEmpty()
            && !preserveScrollOnReturn
            && !hasUserManuallyScrolledThisVisit
        ) {
            performInitialAlignment(isPostNetworkRefresh = true)
            if (!latestIsSessionMismatched && !hasAppliedEntryBookmark && !hasUserManuallyScrolledThisVisit && !hasUserInteracted && listState.canScrollForward) {
                androidx.compose.runtime.withFrameNanos { }
                if (!latestIsSessionMismatched && !hasUserManuallyScrolledThisVisit && !hasUserInteracted && listState.canScrollForward) {
                    val total = listState.layoutInfo.totalItemsCount
                    if (total > 0) {
                        programmaticScrollGuard.run(settleDelayMs = 50L) {
                            listState.scrollToItem(total - 1, 0)
                        }
                    }
                }
            }
            if (!latestIsSessionMismatched) {
                hasInitiallyAligned = true
                hasConsumedUnreadEntry = true
                if (isAwaitingEntryReveal && !viewModel.uiState.value.isEntryCacheKnownStale) {
                    isAwaitingEntryReveal = false
                }
            }
        }
    }

    // Phase 2b: 后台同步完成（缓存 -> 实时）后统一走单次无动画进场收口（严禁绕过未读/书签锚点或启动动画扫屏）
    var wasSyncingLive by remember(cascadeId) { mutableStateOf(false) }
    LaunchedEffect(uiState.isSyncingLive, uiState.syncFailureWhileCached, uiState.messages.size, isSessionMismatched) {
        if (isSessionMismatched) return@LaunchedEffect
        val nowSyncing = uiState.isSyncingLive
        if (shouldReconcileEntryAfterLiveSync(
                wasSyncingLive = wasSyncingLive,
                nowSyncingLive = nowSyncing,
                hasSyncFailure = uiState.syncFailureWhileCached != null,
                hasMessages = uiState.messages.isNotEmpty(),
                hasUserManuallyScrolledThisVisit = hasUserManuallyScrolledThisVisit,
                preserveScrollOnReturn = preserveScrollOnReturn
            )
        ) {
            performInitialAlignment(isPostNetworkRefresh = true)
            if (!latestIsSessionMismatched && !hasAppliedEntryBookmark && !hasUserManuallyScrolledThisVisit && !hasUserInteracted && needsBottomAnchor()) {
                androidx.compose.runtime.withFrameNanos { }
                if (!latestIsSessionMismatched && !hasUserManuallyScrolledThisVisit && !hasUserInteracted && needsBottomAnchor()) {
                    val total = listState.layoutInfo.totalItemsCount
                    if (total > 0) {
                        programmaticScrollGuard.run(settleDelayMs = 50L) {
                            listState.scrollToItem(total - 1, 0)
                        }
                    }
                }
            }
            if (!latestIsSessionMismatched && isAwaitingEntryReveal && !viewModel.uiState.value.isEntryCacheKnownStale) {
                isAwaitingEntryReveal = false
            }
        }
        wasSyncingLive = nowSyncing
    }

    // Phase 3: In-session incremental scrolling (sending new message, thinking bubble, or explicit triggers)
    LaunchedEffect(uiState.messages.size, shouldShowThinkingBubble, scrollToBottomTrigger, isSessionMismatched, preserveScrollOnReturn) {
        if (isSessionMismatched) {
            lastTrigger = scrollToBottomTrigger
            return@LaunchedEffect
        }
        val isExplicitTrigger = scrollToBottomTrigger != lastTrigger
        lastTrigger = scrollToBottomTrigger

        if (!hasInitiallyAligned || preserveScrollOnReturn) {
            // Guard: Initial alignment / child-return restoration handles positioning without swallowing message count deltas
            return@LaunchedEffect
        }

        val msgSizeChanged = uiState.messages.size != previousMessageCount
        previousMessageCount = uiState.messages.size

        if (isExplicitTrigger) {
            hasUserManuallyScrolledThisVisit = true
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(effectiveCascadeId)
            performAdaptiveCardScroll(resetUserInteraction = true)
            return@LaunchedEffect
        }

        if (msgSizeChanged || shouldShowThinkingBubble) {
            if (!hasUserInteracted) {
                delay(20)
                if (hasUserInteracted || latestIsSessionMismatched) return@LaunchedEffect
                val total = listState.layoutInfo.totalItemsCount
                if (total > 0 && needsBottomAnchor()) {
                    programmaticScrollGuard.run(settleDelayMs = 50L) {
                        // 运行/流式期间使用无动画贴底，避免多阶段卡片（tools / step_plan / agent）与 rememberPacedMessage 生长跟随冲突抖动
                        if (uiState.isRunning || uiState.isAwaitingResponse) {
                            listState.scrollToItem(total - 1, 0)
                        } else {
                            listState.animateScrollToItem(total - 1)
                        }
                    }
                }
            }
        }
    }

    // Phase 4: 对齐 iOS：任务或队列列表数量变化时触发自适应吸附滚动（仅在自动跟底态下执行）
    LaunchedEffect(uiState.runningTasks.size, uiState.queuedMessages.size, isSessionMismatched) {
        if (!isSessionMismatched && hasInitiallyAligned && !preserveScrollOnReturn && !hasUserInteracted) {
            performAdaptiveCardScroll(resetUserInteraction = false)
        }
    }

    // Phase 5: 将 WindowInsets.ime.getBottom 移入 snapshotFlow，避免键盘动画期间每帧触发 ChatScreen 根重组；
    // 同时对上推 (delta > 0) 与收起回落 (delta < 0) 均做对称贴底/校准，且不与 isInputFocused 强耦合。
    val imeInsets = WindowInsets.ime
    val imeDensity = LocalDensity.current
    LaunchedEffect(cascadeId) {
        var lastImeBottomPx = imeInsets.getBottom(imeDensity)
        var shrinkSettleJob: Job? = null
        snapshotFlow { imeInsets.getBottom(imeDensity) }.collect { imeBottomPx ->
            val delta = imeBottomPx - lastImeBottomPx
            lastImeBottomPx = imeBottomPx
            if (delta == 0) return@collect
            if (latestIsSessionMismatched || !hasInitiallyAligned || preserveScrollOnReturn || hasUserInteracted) return@collect
            if (delta > 0) {
                lastImeIncreaseAtMs[0] = android.os.SystemClock.uptimeMillis()
                shrinkSettleJob?.cancel()
                viewportShrinkScrollJob?.cancel()
                if (!listState.isScrollInProgress) {
                    val total = listState.layoutInfo.totalItemsCount
                    if (total > 0) {
                        programmaticScrollGuard.run {
                            listState.scrollToItem(total - 1, 0)
                        }
                    }
                }
            } else {
                shrinkSettleJob?.cancel()
                shrinkSettleJob = launch {
                    delay(if (imeBottomPx == 0) 140L else 220L)
                    if (!latestIsSessionMismatched && hasInitiallyAligned && !preserveScrollOnReturn && !hasUserInteracted && !listState.isScrollInProgress && needsBottomAnchor()) {
                        performAdaptiveCardScroll(resetUserInteraction = false)
                    }
                }
            }
        }
    }

    // Phase 5: 对齐 iOS isInputFocused：仅在输入框新获焦或键盘新弹出时做贴底校准；
    // 发送后调用 dismissKeyboard() 清除焦点（此时键盘尚未完全收起）不反向重触发滚动，
    // 键盘收起后的留白校准统一由上方 WindowInsets.ime delta < 0 的 shrinkSettleJob 单点收敛，避免双重竞争滚动。
    var wasInputFocused by remember(cascadeId) { mutableStateOf(isInputFocused) }
    var wasImeVisible by remember(cascadeId) { mutableStateOf(isImeVisible) }
    LaunchedEffect(isInputFocused, isImeVisible) {
        val prevInputFocused = wasInputFocused
        val prevImeVisible = wasImeVisible
        wasInputFocused = isInputFocused
        wasImeVisible = isImeVisible
        if (!isSessionMismatched &&
            !preserveScrollOnReturn &&
            !hasUserInteracted &&
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = prevInputFocused,
                isInputFocused = isInputFocused,
                prevImeVisible = prevImeVisible,
                isImeVisible = isImeVisible
            ) &&
            needsBottomAnchor()
        ) {
            performAdaptiveCardScroll(resetUserInteraction = false)
        }
    }

    // 在新选项卡片出现时默认收起旧的底部软键盘；按交互稳定标识去重，避免流式/轮询刷新误关自定义回答键盘
    val pendingInteractionKey = uiState.pendingInteraction?.let {
        "${it.trajectoryId}:${it.stepIndex}:${it.type}:${it.title.hashCode()}"
    }
    LaunchedEffect(pendingInteractionKey) {
        if (!isSessionMismatched && pendingInteractionKey != null) {
            dismissKeyboard()
        }
    }

    // Auto-dismiss keyboard ONLY on genuine user touch drags (DragInteraction.Start).
    // Never dismiss from generic listState.isScrollInProgress, which can fire during programmatic
    // scrolls or IME/viewport relayout animations and collapse the keyboard mid-typing.
    LaunchedEffect(listState.interactionSource) {
        listState.interactionSource.interactions.collect { interaction ->
            if (interaction is androidx.compose.foundation.interaction.DragInteraction.Start) {
                hasUserManuallyScrolledThisVisit = true
                userDragTick += 1
                adaptiveScrollJob?.cancel()
                viewportShrinkScrollJob?.cancel()
                // 仅在软键盘显示或输入框聚焦时收起软键盘，绝不在此处清除全局焦点，确保选中的文字选框 (SelectionContainer) 在移动屏幕时稳稳保留
                if (shouldDismissKeyboardOnListDrag(
                        isUserDragStart = true,
                        isImeVisible = latestIsImeVisible,
                        isInputFocused = latestInputFocused
                    )
                ) {
                    keyboardController?.hide()
                }
            }
        }
    }

    LaunchedEffect(listState.isScrollInProgress) {
        if (!isSessionMismatched && !preserveScrollOnReturn && listState.isScrollInProgress && !isProgrammaticScrolling) {
            if (hasInitiallyAligned && hasUserManuallyScrolledThisVisit && !isNearBottom) {
                hasUserInteracted = true
            }
        }
    }

    // 仅当用户主动向下手动滑回真正最底端（<= 24dp）时，才恢复自动跟底并清除历史阅读锚点
    LaunchedEffect(isNearBottom, wasUserScrollingDown, listState.isScrollInProgress) {
        if (!isSessionMismatched && !preserveScrollOnReturn && hasInitiallyAligned && hasUserInteracted && isNearBottom && wasUserScrollingDown && !isProgrammaticScrolling) {
            hasUserInteracted = false
            wasUserScrollingDown = false
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clear(effectiveCascadeId)
        }
    }

    // 滚动停稳时实时采集/清除阅读书签（仅在真实用户手动滚动后触发，绝不因异步测高伪造用户打断）
    LaunchedEffect(listState.isScrollInProgress, hasInitiallyAligned) {
        if (!isSessionMismatched && hasInitiallyAligned && !listState.isScrollInProgress && !isProgrammaticScrolling && !preserveScrollOnReturn) {
            if (hasUserManuallyScrolledThisVisit) {
                saveCurrentScrollBookmarkAndReadState()
            }
        }
    }

}
