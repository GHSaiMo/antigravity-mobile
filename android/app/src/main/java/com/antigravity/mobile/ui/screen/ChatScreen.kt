package com.antigravity.mobile.ui.screen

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
import com.antigravity.mobile.ui.components.DraftConflictBanner
import com.antigravity.mobile.ui.components.SideQuestionInlineCardsSection

private val BracketPlaceholderRegex = Regex("\\[[^\\[\\]\\n]+\\]")
private val LINE_RANGE_SUFFIX_REGEX = Regex(""":l?\d+(?:[:-]l?\d+)?$""")

private sealed interface EntryScrollTarget {
    data object Bottom : EntryScrollTarget
    data class UnreadAgentStart(val messageId: String) : EntryScrollTarget
    data class Bookmark(val messageId: String, val scrollOffsetPx: Int) : EntryScrollTarget
}

internal fun resolveEffectiveChatCascadeId(
    cascadeId: String,
    promotedCascadeId: String?,
    initialPromotedCascadeId: String?,
    isDraftPromotion: Boolean,
    liveCascadeId: String
): String {
    val resolvedPromoted = promotedCascadeId?.trim()?.takeIf { it.isNotEmpty() }
        ?: initialPromotedCascadeId?.trim()?.takeIf { it.isNotEmpty() }
    return when {
        resolvedPromoted != null -> resolvedPromoted
        isDraftPromotion && liveCascadeId.isNotBlank() -> liveCascadeId
        else -> cascadeId
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class, ExperimentalFoundationApi::class)
@Composable
fun ChatScreen(
    cascadeId: String,
    initialTitle: String,
    viewModel: ChatViewModel,
    onNavigateBack: () -> Unit,
    modifier: Modifier = Modifier,
    isNewConversation: Boolean = false,
    isUnreadOnEntry: Boolean = false,
    initialStatus: com.antigravity.mobile.data.model.ConversationStatus? = null,
    onOpenSubagent: (com.antigravity.mobile.data.model.SubagentItem) -> Unit = {},
    onOpenConversation: (cascadeId: String, title: String) -> Unit = { _, _ -> },
    onStartNewSession: () -> Unit = {},
    onCreateAutomationWithPrompt: () -> Unit = {},
    onOpenAccountQuota: (Int) -> Unit = {},
    onSwitchDraftWorkspace: () -> Unit = {},
    onOpenSettings: (() -> Unit)? = null,
    onPrefetchTokenHistory: () -> Unit = {},
    dismissModalsTrigger: Int = 0,
    initialLaunchAction: com.antigravity.mobile.data.service.HomeScreenQuickAction.ChatLaunchAction? = null,
    onConsumeInitialLaunchAction: () -> Unit = {},
    isSplitDetail: Boolean = false,
    isSidebarVisible: Boolean = true,
    onToggleSidebar: (() -> Unit)? = null,
    initialPromotedCascadeId: String? = null,
    onCascadeIdPromoted: ((oldId: String, newId: String, title: String) -> Unit)? = null
) {
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val focusRequester = remember { FocusRequester() }
    val focusManager = LocalFocusManager.current
    val keyboardController = LocalSoftwareKeyboardController.current
    val textToolbar = LocalTextToolbar.current
    val dismissKeyboard: () -> Unit = {
        focusManager.clearFocus()
        keyboardController?.hide()
    }
    val rawUiState by viewModel.uiState.collectAsStateWithLifecycle()
    // 升级自检：当前 Antigravity 缺少某接口时，对应功能的入口直接不显示
    val compat by com.antigravity.mobile.data.model.GatewayCompatStore.state.collectAsStateWithLifecycle()
    val saveScrollBookmarkRef = remember(cascadeId) { arrayOf<(() -> Unit)?>(null) }
    var hasNavigatedBack by remember(cascadeId) { mutableStateOf(false) }
    var preserveScrollOnReturn by rememberSaveable(cascadeId) { mutableStateOf(false) }
    var savedReturnWasNearBottom by rememberSaveable(cascadeId) { mutableStateOf(true) }
    var savedReturnAnchorMessageId by rememberSaveable(cascadeId) { mutableStateOf<String?>(null) }
    var savedReturnAnchorOffsetPx by rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var savedScrollIndex by rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var savedScrollOffset by rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var hasConsumedUnreadEntry by rememberSaveable(cascadeId) { mutableStateOf(false) }
    var isLeavingToChild by remember(cascadeId) { mutableStateOf(false) }
    val normalizedInitialPromoted = initialPromotedCascadeId?.trim()?.takeIf { it.isNotEmpty() }
    var promotedCascadeId by rememberSaveable(cascadeId) { mutableStateOf(normalizedInitialPromoted) }
    val resolvedPromotedCascadeId = promotedCascadeId ?: normalizedInitialPromoted
    val lastOwnedUiStateRef = remember(cascadeId) { arrayOf<com.antigravity.mobile.ui.viewmodel.ChatUiState?>(null) }
    val lastOwnedSnapshot = lastOwnedUiStateRef[0]
    val isDraftPromotion = resolvedPromotedCascadeId == null &&
        isDraftCascadeId(cascadeId) &&
        lastOwnedSnapshot?.cascadeId == cascadeId &&
        rawUiState.cascadeId.isNotBlank() &&
        !isDraftCascadeId(rawUiState.cascadeId) &&
        rawUiState.parentConversationId.isNullOrBlank() &&
        !hasNavigatedBack &&
        !preserveScrollOnReturn
    val effectiveCascadeId = resolveEffectiveChatCascadeId(
        cascadeId = cascadeId,
        promotedCascadeId = promotedCascadeId,
        initialPromotedCascadeId = normalizedInitialPromoted,
        isDraftPromotion = isDraftPromotion,
        liveCascadeId = rawUiState.cascadeId
    )
    val effectiveIsNewConversation = isNewConversation && resolvedPromotedCascadeId == null && !isDraftPromotion
    if (promotedCascadeId == null && normalizedInitialPromoted != null) {
        SideEffect {
            if (promotedCascadeId == null) {
                promotedCascadeId = normalizedInitialPromoted
            }
        }
    }
    if (isDraftPromotion) {
        SideEffect {
            if (promotedCascadeId == null) {
                val nextId = rawUiState.cascadeId
                promotedCascadeId = nextId
                onCascadeIdPromoted?.invoke(cascadeId, nextId, rawUiState.title)
            }
        }
    }
    val isSessionMismatched = rawUiState.cascadeId != effectiveCascadeId
    if (!isSessionMismatched) {
        lastOwnedUiStateRef[0] = rawUiState
    }
    val lastOwnedUiState = lastOwnedUiStateRef[0]
    val uiState = if (!isSessionMismatched) {
        rawUiState
    } else {
        lastOwnedUiState ?: com.antigravity.mobile.ui.viewmodel.ChatUiState(
            cascadeId = effectiveCascadeId,
            title = initialTitle.ifBlank { "会话详情".loc },
            isLoading = !effectiveIsNewConversation && !isDraftCascadeId(effectiveCascadeId),
            isNewConversation = effectiveIsNewConversation
        )
    }
    val latestEffectiveCascadeId by rememberUpdatedState(effectiveCascadeId)
    val latestEffectiveIsNewConversation by rememberUpdatedState(effectiveIsNewConversation)
    val latestIsSessionMismatched by rememberUpdatedState(isSessionMismatched)
    val latestIsLeavingToChild by rememberUpdatedState(isLeavingToChild)
    val latestHasNavigatedBack by rememberUpdatedState(hasNavigatedBack)
    val latestOwnedUiState by rememberUpdatedState(uiState)
    val handleBackNavigation: () -> Unit = {
        if (!hasNavigatedBack) {
            hasNavigatedBack = true
            saveScrollBookmarkRef[0]?.invoke()
            runCatching { textToolbar.hide() }
            runCatching { focusManager.clearFocus() }
            keyboardController?.hide()
            viewModel.handleBack(uiState.cascadeId.ifBlank { effectiveCascadeId }, viewModel.inputText.value)
            onNavigateBack()
        }
    }
    val scrollToBottomTrigger by viewModel.scrollToBottomTrigger.collectAsStateWithLifecycle()
    val entryLoadCompletedTick by viewModel.entryLoadCompletedTick.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()
    val colors = AntigravityTheme.colors
    val isStreamingOrRunning = uiState.isAwaitingResponse || uiState.isRunning
    val lastMsg = uiState.messages.lastOrNull()
    val hasActiveToolTail = isStreamingOrRunning && lastMsg?.isTools == true
    val shouldShowThinkingBubble = isStreamingOrRunning && !hasActiveToolTail
    // Default-expand the LAST step_plan on entry (running or completed) unless explicitly collapsed.
    val activePlanId = remember(uiState.messages) {
        uiState.messages.lastOrNull { it.isStepPlan }?.id
    }
    val coroutineScope = rememberCoroutineScope()
    var adaptiveScrollJob by remember(cascadeId) { mutableStateOf<Job?>(null) }
    var viewportShrinkScrollJob by remember(cascadeId) { mutableStateOf<Job?>(null) }
    val lastImeIncreaseAtMs = remember(cascadeId) { longArrayOf(0L) }
    val programmaticScrollGuard = remember(cascadeId) { ProgrammaticScrollGuard() }
    val isProgrammaticScrolling = programmaticScrollGuard.isActive
    var isInputFocused by remember { mutableStateOf(false) }
    var isExpandedInputFocused by remember { mutableStateOf(false) }
    val isImeVisible = WindowInsets.isImeVisible
    LaunchedEffect(isInputFocused, isExpandedInputFocused) {
        viewModel.onComposerFocusChanged(isInputFocused || isExpandedInputFocused)
    }

    // 对话导轨与章节大纲状态 (Antigravity 2.28.1 对齐)
    var showNavigatorSheet by remember { mutableStateOf(false) }
    var showMcpSkillsSheet by remember { mutableStateOf(false) }
    var mcpSkillsInitialTabOverride by remember { mutableStateOf<McpSkillsTab?>(null) }
    var showSwarmSheet by remember { mutableStateOf(false) }
    var showContextAuditSheet by remember { mutableStateOf(false) }
    var showErrorTroubleshootSheet by remember { mutableStateOf(false) }
    var showSendQueuedNowConfirmDialog by remember { mutableStateOf(false) }
    var queuedItemToSendNow by remember { mutableStateOf<com.antigravity.mobile.data.model.QueuedMessageItem?>(null) }
    var pendingSendAllMergedConfirm by remember { mutableStateOf(false) }
    var showWorkflowTemplateSheet by remember { mutableStateOf(false) }
    var workflowSheetStartEditing by remember { mutableStateOf(false) }
    val composerState = remember(cascadeId) { ChatComposerState(viewModel.inputText.value) }
    val modelSlidePickerState = remember { com.antigravity.mobile.ui.components.ModelSlidePickerState() }
    val permissionSlidePickerState = remember { com.antigravity.mobile.ui.components.PermissionSlidePickerState() }
    val workflowSlidePickerState = remember { com.antigravity.mobile.ui.components.WorkflowSlidePickerState() }
    val commitSlidePickerState = remember { com.antigravity.mobile.ui.components.CommitSlidePickerState() }
    var workflowTemplates by remember { mutableStateOf(com.antigravity.mobile.ui.components.WorkflowTemplateLocalCache.cachedOrDefaults()) }
    LaunchedEffect(Unit) {
        val cached = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            com.antigravity.mobile.ui.components.WorkflowTemplateLocalCache.load(context)
        }
        workflowTemplates = cached
        val apiClient = com.antigravity.mobile.data.service.ApiClient.defaultInstance
            ?: com.antigravity.mobile.data.service.ApiClient(
                context.applicationContext,
                com.antigravity.mobile.data.service.PreferencesManager.shared(context.applicationContext)
            )
        apiClient.fetchWorkflowTemplates().onSuccess { resp ->
            val partitioned = com.antigravity.mobile.data.model.WorkflowTemplateDefaults.partition(resp.templates)
            workflowTemplates = partitioned
            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                com.antigravity.mobile.ui.components.WorkflowTemplateLocalCache.save(context, partitioned)
            }
        }
    }
    LaunchedEffect(modelSlidePickerState.isPresented) {
        if (modelSlidePickerState.isPresented) {
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(permissionSlidePickerState.isPresented) {
        if (permissionSlidePickerState.isPresented) {
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(workflowSlidePickerState.isPresented) {
        if (workflowSlidePickerState.isPresented) {
            viewModel.ensureSlashCommands()
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(commitSlidePickerState.isPresented) {
        if (commitSlidePickerState.isPresented) {
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
        }
    }
    var isInputExpanded by rememberSaveable(cascadeId) { mutableStateOf(false) }
    val expandedFocusRequester = remember { FocusRequester() }
    LaunchedEffect(uiState.pendingInteraction != null) {
        if (uiState.pendingInteraction != null && isInputExpanded) {
            isInputExpanded = false
        }
    }
    LaunchedEffect(cascadeId) {
        com.antigravity.mobile.data.service.DiagnosticLogStore.setCurrentScreen("Chat")
    }
    // Isolated composer sync child: absorbs keystroke/cursor/slash/@mention updates so ChatScreen
    // root, LazyColumn, rendered layout, and visible MessageBubbles do zero work per keystroke.
    ChatComposerStateSync(
        viewModel = viewModel,
        composerState = composerState,
        compat = compat,
        showMentionPicker = uiState.showMentionPicker,
        focusRequester = focusRequester,
        keyboardController = keyboardController
    )
    val applyWorkflowTemplate: (String) -> Unit = { prompt ->
        val insertedStart = viewModel.appendWorkflowTemplate(prompt)
        composerState.pendingSlashCursor = null
        if (insertedStart != null) {
            composerState.pendingPlaceholderSearchStart = insertedStart
            composerState.pendingSelectFirstPlaceholder = true
        }
    }
    var selectedWorkflowSubagent by remember { mutableStateOf<com.antigravity.mobile.data.model.SubagentItem?>(null) }
    var lockedTurnIndex by remember { mutableStateOf<Int?>(null) }
    var jumpingToTurnIndex by remember { mutableStateOf<Int?>(null) }
    var jumpTransitionDimmed by remember { mutableStateOf(false) }
    var highlightedTurnMessageId by remember { mutableStateOf<String?>(null) }
    var activeTurnJumpJob by remember { mutableStateOf<kotlinx.coroutines.Job?>(null) }
    val isSyncingCachedChat = uiState.messages.isNotEmpty() &&
        uiState.isShowingCachedMessages &&
        uiState.isSyncingLive &&
        uiState.syncFailureWhileCached == null &&
        !uiState.hasActiveSendDelivery
    val listJumpAlphaState = androidx.compose.animation.core.animateFloatAsState(
        targetValue = when {
            jumpTransitionDimmed -> 0.35f
            isSyncingCachedChat -> 0.62f
            else -> 1.0f
        },
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 220),
        label = "listJumpAlpha"
    )
    val chatStickyCollapseState = remember(cascadeId) { com.antigravity.mobile.ui.components.ChatStickyCollapseState() }
    LaunchedEffect(highlightedTurnMessageId) {
        val currentId = highlightedTurnMessageId ?: return@LaunchedEffect
        delay(1800L)
        if (highlightedTurnMessageId == currentId) {
            highlightedTurnMessageId = null
        }
    }
    var activeVideoPreview by remember { mutableStateOf<Pair<String, String>?>(null) }
    activeVideoPreview?.let { (src, title) ->
        com.antigravity.mobile.ui.components.VideoPreviewDialog(
            source = src,
            title = title,
            onDismiss = { activeVideoPreview = null }
        )
    }

    var shownModelTipThisVisit by remember(cascadeId) { mutableStateOf(false) }
    var showToolsPermissionTip by remember(cascadeId) { mutableStateOf(false) }
    var toolsButtonBoundsInRoot by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
    // Offload turn-outline construction off Main Thread and debounce during active streaming so
    // high-rate token updates don't stall frame layout; chapters are built lazily only when Navigator opens.
    val turns by produceState(
        initialValue = emptyList<com.antigravity.mobile.data.model.ConversationTurn>(),
        uiState.messages,
        uiState.turnOutline,
        uiState.isRunning,
        uiState.isAwaitingResponse
    ) {
        val msgs = uiState.messages
        val outline = uiState.turnOutline.takeIf { it.isNotEmpty() }
        val running = uiState.isRunning
        val awaiting = uiState.isAwaitingResponse
        if (msgs.isEmpty() && outline == null) {
            value = emptyList()
            return@produceState
        }
        if ((running || awaiting) && value.isNotEmpty()) {
            delay(250L)
        }
        value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.Default) {
            ConversationTurnBuilder.buildTurns(msgs, outline, running, awaiting)
        }
    }

    // Scroll state tracking: distinguish initial logical entry alignment vs in-session incremental scroll
    // 对齐 iOS preserveScrollOnReturn：压入子页面（如子代理会话）后返回，保持原滚动位置，不重新对齐到底部。
    // 这些状态用 rememberSaveable，才能在页面离开组合后随回退栈条目恢复。
    var hasInitiallyAligned by rememberSaveable(cascadeId) { mutableStateOf(false) }
    var hasUserInteracted by rememberSaveable(cascadeId) { mutableStateOf(false) }
    var hasUserManuallyScrolledThisVisit by remember(cascadeId) { mutableStateOf(false) }
    var userDragTick by remember(cascadeId) { mutableIntStateOf(0) }
    val entryBookmark = remember(cascadeId) {
        val cid = effectiveCascadeId
        if (isDraftCascadeId(cid) || preserveScrollOnReturn) {
            null
        } else {
            com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.get(cid)
        }
    }
    val entryIsUnread = remember(cascadeId) {
        !effectiveIsNewConversation
            && !isDraftCascadeId(effectiveCascadeId)
            && !preserveScrollOnReturn
            && !hasInitiallyAligned
            && !hasConsumedUnreadEntry
            && initialStatus?.isRunning != true
            && isUnreadOnEntry
    }
    var hasAppliedEntryBookmark by remember(cascadeId) { mutableStateOf(false) }
    var lastAppliedEntryAnchorId by remember(cascadeId) { mutableStateOf<String?>(null) }
    var wasUserScrollingDown by remember(cascadeId) { mutableStateOf(false) }
    var previousMessageCount by remember(cascadeId) { mutableIntStateOf(uiState.messages.size) }
    var lastTrigger by remember(cascadeId) { mutableIntStateOf(scrollToBottomTrigger) }

    // 基于真实像素距底判定是否处于最底端，避免单条几千字超长回复时仅靠 item index 误判为“贴底”
    val bottomTolerancePx = with(LocalDensity.current) { 24.dp.toPx() }
    val bookmarkBottomTolerancePx = with(LocalDensity.current) { 48.dp.toPx() }
    val isNearBottom by remember(bottomTolerancePx) {
        derivedStateOf {
            val layoutInfo = listState.layoutInfo
            val visibleItems = layoutInfo.visibleItemsInfo
            val total = layoutInfo.totalItemsCount
            if (visibleItems.isEmpty() || total == 0) {
                true
            } else {
                val lastVisible = visibleItems.last()
                val lastItemBottom = lastVisible.offset + lastVisible.size
                val viewportEnd = layoutInfo.viewportEndOffset - layoutInfo.afterContentPadding
                lastVisible.index >= total - 1 && (lastItemBottom - viewportEnd) <= bottomTolerancePx
            }
        }
    }

    LaunchedEffect(listState.isScrollInProgress, isProgrammaticScrolling) {
        if (listState.isScrollInProgress && !isProgrammaticScrolling && lockedTurnIndex != null) {
            lockedTurnIndex = null
        }
    }

    var stepperAlphaTarget by remember { mutableFloatStateOf(0f) }
    val animatedStepperAlphaState = androidx.compose.animation.core.animateFloatAsState(
        targetValue = stepperAlphaTarget,
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 250),
        label = "stepperAlpha"
    )

    val latestMessagesEmpty by rememberUpdatedState(uiState.messages.isEmpty())
    val latestInputFocused by rememberUpdatedState(isInputFocused)
    val latestStepperNearBottom by rememberUpdatedState(isNearBottom)
    val latestIsImeVisible by rememberUpdatedState(isImeVisible)
    // 毫秒级捕获用户手指滑动方向：一旦向上翻看前文（手指向下拉内容 available.y > 4），立即中断自动跟底
    val userScrollInterruptConnection = remember(cascadeId) {
        object : androidx.compose.ui.input.nestedscroll.NestedScrollConnection {
            override fun onPreScroll(
                available: androidx.compose.ui.geometry.Offset,
                source: androidx.compose.ui.input.nestedscroll.NestedScrollSource
            ): androidx.compose.ui.geometry.Offset {
                if (source == androidx.compose.ui.input.nestedscroll.NestedScrollSource.UserInput) {
                    if (kotlin.math.abs(available.y) > 4f) {
                        hasUserManuallyScrolledThisVisit = true
                        userDragTick += 1
                    }
                    if (available.y > 4f) {
                        hasUserInteracted = true
                        wasUserScrollingDown = false
                        adaptiveScrollJob?.cancel()
                        viewportShrinkScrollJob?.cancel()
                        if (!latestMessagesEmpty) {
                            stepperAlphaTarget = if (latestInputFocused) 0.92f else 1.0f
                        }
                    } else if (available.y < -4f) {
                        wasUserScrollingDown = true
                    }
                }
                return androidx.compose.ui.geometry.Offset.Zero
            }
        }
    }

    LaunchedEffect(listState) {
        var fadeJob: kotlinx.coroutines.Job? = null
        var lastIndex = 0
        var lastOffset = 0
        snapshotFlow {
            val nearBottom = latestStepperNearBottom
            val empty = latestMessagesEmpty
            val focused = latestInputFocused
            if (nearBottom || empty) {
                Triple(0, 0, 0)
            } else if (focused) {
                Triple(1, 0, 0)
            } else {
                Triple(2, listState.firstVisibleItemIndex, listState.firstVisibleItemScrollOffset)
            }
        }.distinctUntilChanged().collect { (mode, currentIndex, currentOffset) ->
            fadeJob?.cancel()
            fadeJob = null
            if (mode == 0) {
                stepperAlphaTarget = 0f
                return@collect
            }
            if (mode == 1) {
                stepperAlphaTarget = 0.92f
                fadeJob = launch {
                    kotlinx.coroutines.delay(3000L)
                    stepperAlphaTarget = 0.58f
                }
                return@collect
            }

            val isScrollingDown = when {
                currentIndex > lastIndex -> true
                currentIndex < lastIndex -> false
                else -> currentOffset > lastOffset + 4
            }
            val isScrollingUp = when {
                currentIndex < lastIndex -> true
                currentIndex > lastIndex -> false
                else -> currentOffset < lastOffset - 4
            }

            lastIndex = currentIndex
            lastOffset = currentOffset

            if (isScrollingUp) {
                stepperAlphaTarget = 1.0f
                fadeJob = launch {
                    kotlinx.coroutines.delay(3000L)
                    stepperAlphaTarget = 0.3f
                    kotlinx.coroutines.delay(7000L)
                    stepperAlphaTarget = 0f
                }
            } else if (isScrollingDown) {
                stepperAlphaTarget = 0.3f
                fadeJob = launch {
                    kotlinx.coroutines.delay(10000L)
                    stepperAlphaTarget = 0f
                }
            }
        }
    }

    val turnIndexByMessageId = remember(turns) {
        buildMap<String, Int> {
            for (t in turns) {
                for (m in t.messages) {
                    if (m.id.isNotBlank()) {
                        put(m.id, t.turnIndex)
                    }
                }
            }
        }
    }
    val validTurnIndices = remember(turns) {
        turns.mapTo(HashSet(turns.size)) { it.turnIndex }
    }

    val currentTurnIndex by remember(turns, turnIndexByMessageId, validTurnIndices) {
        derivedStateOf {
            if (turns.isEmpty()) {
                1
            } else if (lockedTurnIndex != null && validTurnIndices.contains(lockedTurnIndex)) {
                lockedTurnIndex!!
            } else if (!hasInitiallyAligned || isNearBottom || !listState.canScrollForward) {
                turns.lastOrNull()?.turnIndex ?: 1
            } else if (!listState.canScrollBackward) {
                val firstMsgId = uiState.messages.firstOrNull()?.id
                val firstLoadedTurn = firstMsgId?.let { turnIndexByMessageId[it] }
                firstLoadedTurn ?: turns.firstOrNull()?.turnIndex ?: 1
            } else {
                val layoutInfo = listState.layoutInfo
                val anchorY = (layoutInfo.viewportEndOffset * 0.45f).toInt()
                val messageItems = layoutInfo.visibleItemsInfo.filter { item ->
                    val k = item.key as? String
                    k != null && turnIndexByMessageId.containsKey(k)
                }
                val bestItem = messageItems.minByOrNull { item ->
                    val top = item.offset
                    val bottom = item.offset + item.size
                    if (anchorY in top..bottom) 0 else minOf(kotlin.math.abs(top - anchorY), kotlin.math.abs(bottom - anchorY))
                }
                val targetId = bestItem?.key as? String
                if (targetId != null) {
                    turnIndexByMessageId[targetId] ?: turns.lastOrNull()?.turnIndex ?: 1
                } else {
                    turns.lastOrNull()?.turnIndex ?: 1
                }
            }
        }
    }

    val latestOnOpenSubagent by rememberUpdatedState(onOpenSubagent)
    val latestOnOpenConversation by rememberUpdatedState(onOpenConversation)
    val latestHasInitiallyAligned by rememberUpdatedState(hasInitiallyAligned)
    val latestHasUserInteracted by rememberUpdatedState(hasUserInteracted)
    val latestHasUserManuallyScrolled by rememberUpdatedState(hasUserManuallyScrolledThisVisit)
    val latestIsNearBottom by rememberUpdatedState(isNearBottom)
    val captureReturnScrollSnapshot: () -> Unit = {
        saveScrollBookmarkRef[0]?.invoke()
        if (latestHasInitiallyAligned && !latestIsSessionMismatched) {
            val layoutInfo = listState.layoutInfo
            val visibleItems = layoutInfo.visibleItemsInfo
            val total = layoutInfo.totalItemsCount
            val distFromBottomPx = if (visibleItems.isEmpty() || total == 0) {
                0f
            } else {
                val lastVisible = visibleItems.last()
                if (lastVisible.index < total - 1) {
                    Float.MAX_VALUE
                } else {
                    val lastItemBottom = lastVisible.offset + lastVisible.size
                    val viewportEnd = layoutInfo.viewportEndOffset - layoutInfo.afterContentPadding
                    maxOf(0f, (lastItemBottom - viewportEnd).toFloat())
                }
            }
            val restoreToBottom = shouldRestoreReturnToBottom(
                hasUserInteracted = latestHasUserInteracted,
                isNearBottom = latestIsNearBottom,
                canScrollForward = listState.canScrollForward,
                distFromBottomPx = distFromBottomPx,
                bottomTolerancePx = bookmarkBottomTolerancePx
            )
            savedReturnWasNearBottom = restoreToBottom
            if (restoreToBottom) {
                savedReturnAnchorMessageId = null
                savedReturnAnchorOffsetPx = 0
            } else {
                val keyToMessageId = buildMessageRenderKeyLookup(latestOwnedUiState.messages)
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
                savedReturnAnchorMessageId = anchor?.messageId
                savedReturnAnchorOffsetPx = anchor?.scrollOffsetPx ?: 0
            }
            savedScrollIndex = listState.firstVisibleItemIndex
            savedScrollOffset = listState.firstVisibleItemScrollOffset
            preserveScrollOnReturn = true
        } else {
            preserveScrollOnReturn = false
        }
        isLeavingToChild = true
    }
    val latestCaptureReturnScrollSnapshot by rememberUpdatedState(captureReturnScrollSnapshot)
    LaunchedEffect(isLeavingToChild) {
        if (isLeavingToChild) {
            delay(1200L)
            isLeavingToChild = false
        }
    }
    val openSubagent: (com.antigravity.mobile.data.model.SubagentItem) -> Unit = remember(listState) {
        { sub ->
            if (sub.conversationId.trim().isNotEmpty()) {
                latestCaptureReturnScrollSnapshot()
                latestOnOpenSubagent(sub)
            }
        }
    }
    val openChildConversation: (String, String) -> Unit = remember(listState) {
        { targetId, targetTitle ->
            val cleanId = targetId.trim()
            if (cleanId.isNotEmpty() && cleanId != latestEffectiveCascadeId) {
                latestCaptureReturnScrollSnapshot()
                latestOnOpenConversation(cleanId, targetTitle)
            }
        }
    }

    fun jumpToTurn(turn: com.antigravity.mobile.data.model.ConversationTurn) {
        activeTurnJumpJob?.cancel()
        adaptiveScrollJob?.cancel()
        viewportShrinkScrollJob?.cancel()
        lockedTurnIndex = turn.turnIndex
        hasUserInteracted = true
        hasUserManuallyScrolledThisVisit = true
        activeTurnJumpJob = coroutineScope.launch {
            programmaticScrollGuard.run(settleDelayMs = 50L) {
                try {
                    val currentState = viewModel.uiState.value
                    val branchPrefix = if (currentState.branchOrigin != null) 1 else 0
                    val existingIdx = currentState.messages.indexOfFirst { it.id == turn.firstMessageId }
                    if (existingIdx >= 0) {
                        jumpTransitionDimmed = false
                        jumpingToTurnIndex = null
                        val hasHeader = if (currentState.hasMore) 1 else 0
                        val scrollIdx = existingIdx + hasHeader + branchPrefix
                        val distance = kotlin.math.abs(listState.firstVisibleItemIndex - scrollIdx)
                        if (distance > 30) {
                            listState.scrollToItem(scrollIdx)
                        } else {
                            listState.animateScrollToItem(scrollIdx)
                        }
                        highlightedTurnMessageId = turn.firstMessageId
                        return@run
                    }

                    jumpingToTurnIndex = turn.turnIndex
                    jumpTransitionDimmed = true
                    viewModel.loadMessagesThrough(turn.firstMessageId, turn.messageOffset)
                    val updatedState = viewModel.uiState.value
                    val updatedMsgs = updatedState.messages
                    if (updatedMsgs.isNotEmpty()) {
                        val targetIdx = updatedMsgs.indexOfFirst { it.id == turn.firstMessageId }
                            .takeIf { it >= 0 }
                            ?: turn.startStepIndex?.let { s -> updatedMsgs.indexOfFirst { it.stepIndex == s } }?.takeIf { it >= 0 }
                            ?: 0
                        val hasHeader = if (updatedState.hasMore) 1 else 0
                        val updatedBranchPrefix = if (updatedState.branchOrigin != null) 1 else 0
                        val scrollIdx = targetIdx + hasHeader + updatedBranchPrefix
                        for (delayMs in longArrayOf(40L, 100L, 180L)) {
                            delay(delayMs)
                            if (listState.isScrollInProgress) break
                            listState.scrollToItem(scrollIdx, 0)
                        }
                        highlightedTurnMessageId = updatedMsgs.getOrNull(targetIdx)?.id ?: turn.firstMessageId
                    }
                } finally {
                    jumpTransitionDimmed = false
                    jumpingToTurnIndex = null
                }
            }
        }
    }

    fun needsBottomAnchor(): Boolean {
        val layoutInfo = listState.layoutInfo
        val total = layoutInfo.totalItemsCount
        if (total <= 0) return false
        val visibleItems = layoutInfo.visibleItemsInfo
        if (visibleItems.isEmpty()) return false
        val lastVisible = visibleItems.last()
        val lastItemBottom = lastVisible.offset + lastVisible.size
        val viewportEnd = layoutInfo.viewportEndOffset - layoutInfo.afterContentPadding
        return needsChatBottomAnchor(
            canScrollForward = listState.canScrollForward || lastVisible.index < total - 1,
            canScrollBackward = listState.canScrollBackward,
            lastItemBottomPx = lastItemBottom.toFloat(),
            viewportEndPx = viewportEnd.toFloat()
        )
    }

    // 对齐 iOS performAdaptiveCardScroll：多阶段弹性阻尼自适应滚动与贴边回弹
    fun performAdaptiveCardScroll(resetUserInteraction: Boolean = false) {
        if (resetUserInteraction) {
            hasUserInteracted = false
            wasUserScrollingDown = false
        } else if (hasUserInteracted) {
            return
        }
        adaptiveScrollJob?.cancel()
        viewportShrinkScrollJob?.cancel()
        adaptiveScrollJob = coroutineScope.launch {
            programmaticScrollGuard.run(settleDelayMs = 50L) {
                val total = listState.layoutInfo.totalItemsCount
                if (total <= 0) return@run

                // 阶段 1: 立即使用弹性动画启动滚动，卡片展开向上弹起，卡片折叠直接贴着卡片边缘回弹
                try {
                    if (!hasUserInteracted && (resetUserInteraction || needsBottomAnchor())) {
                        listState.animateScrollToItem(total - 1)
                    }
                } catch (ce: CancellationException) {
                    if (!isActive) throw ce
                } catch (_: Exception) {}

                // 阶段 2: 80ms 连续多阶段布局微调吸附（仅在仍有未触底或底端留白时补齐，避免流式期间空跑动画）
                delay(80)
                if (hasUserInteracted) return@run
                try {
                    val t1 = listState.layoutInfo.totalItemsCount
                    if (t1 > 0 && needsBottomAnchor()) listState.animateScrollToItem(t1 - 1)
                } catch (ce: CancellationException) {
                    if (!isActive) throw ce
                } catch (_: Exception) {}

                // 阶段 3: 200ms (80 + 120ms) 布局中间态贴边
                delay(120)
                if (hasUserInteracted) return@run
                try {
                    val t2 = listState.layoutInfo.totalItemsCount
                    if (t2 > 0 && needsBottomAnchor()) listState.animateScrollToItem(t2 - 1)
                } catch (ce: CancellationException) {
                    if (!isActive) throw ce
                } catch (_: Exception) {}

                // 阶段 4: 360ms (200 + 160ms) 接近终态吸附
                delay(160)
                if (hasUserInteracted) return@run
                try {
                    val t3 = listState.layoutInfo.totalItemsCount
                    if (t3 > 0 && needsBottomAnchor()) listState.animateScrollToItem(t3 - 1)
                } catch (ce: CancellationException) {
                    if (!isActive) throw ce
                } catch (_: Exception) {}

                // 阶段 5: 480ms (360 + 120ms) 消除折叠卡片后的悬空留白，终态贴边回弹
                delay(120)
                if (hasUserInteracted) return@run
                try {
                    val t4 = listState.layoutInfo.totalItemsCount
                    if (t4 > 0 && needsBottomAnchor()) listState.scrollToItem(t4 - 1, 0)
                } catch (ce: CancellationException) {
                    if (!isActive) throw ce
                } catch (_: Exception) {}
            }
        }
    }

    fun handleFloatingCardToggle(isExpanded: Boolean) {
        if (!hasUserInteracted || (!isExpanded && isNearBottom)) {
            performAdaptiveCardScroll(resetUserInteraction = false)
        }
    }

    val isRefreshing by viewModel.isRefreshing.collectAsStateWithLifecycle()
    val pullRefreshState = rememberPullToRefreshState()
    var refreshTriggerToken by remember { mutableIntStateOf(0) }



    // "+" panel state, system file picker (SAF), Play-safe Photo Picker, and camera capture
    var showAttachmentSheet by remember { mutableStateOf(false) }
    val filePickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isNotEmpty()) {
            showAttachmentSheet = false
            viewModel.addAttachmentsFromUris(context, uris)
        }
    }
    val glassMaxVisualPickItems = (ChatViewModel.MAX_DRAFT_IMAGES +
        com.antigravity.mobile.data.service.AttachmentRules.MAX_FILES_PER_MESSAGE).coerceAtLeast(2)
    val glassMultiVisualMediaLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.PickMultipleVisualMedia(glassMaxVisualPickItems)
    ) { uris ->
        if (uris.isNotEmpty()) {
            showAttachmentSheet = false
            val st = viewModel.uiState.value
            val allowedSlots = ((ChatViewModel.MAX_DRAFT_IMAGES - st.selectedImages.size).coerceAtLeast(0) +
                (com.antigravity.mobile.data.service.AttachmentRules.MAX_FILES_PER_MESSAGE - st.selectedFiles.size).coerceAtLeast(0))
                .coerceAtLeast(1)
            viewModel.addAttachmentsFromUris(context, uris.take(allowedSlots))
        }
    }
    val glassSingleVisualMediaLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.PickVisualMedia()
    ) { uri ->
        if (uri != null) {
            showAttachmentSheet = false
            viewModel.addAttachmentsFromUris(context, listOf(uri))
        }
    }
    val launchGlassVisualMediaPicker: () -> Unit = {
        val st = viewModel.uiState.value
        val remainingSlots = (ChatViewModel.MAX_DRAFT_IMAGES - st.selectedImages.size).coerceAtLeast(0) +
            (com.antigravity.mobile.data.service.AttachmentRules.MAX_FILES_PER_MESSAGE - st.selectedFiles.size).coerceAtLeast(0)
        val request = PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)
        if (remainingSlots <= 1) {
            glassSingleVisualMediaLauncher.launch(request)
        } else {
            glassMultiVisualMediaLauncher.launch(request)
        }
    }
    var focusInputAfterCaptureDismiss by remember(cascadeId) { mutableStateOf(false) }
    val scheduleFocusAfterCaptureDismiss: () -> Unit = {
        if (focusInputAfterCaptureDismiss) {
            focusInputAfterCaptureDismiss = false
            coroutineScope.launch {
                delay(220)
                if (!latestIsSessionMismatched && latestOwnedUiState.pendingInteraction == null) {
                    try {
                        focusRequester.requestFocus()
                        keyboardController?.show()
                    } catch (_: Exception) {}
                }
            }
        }
    }
    var pendingCameraUri by remember { mutableStateOf<android.net.Uri?>(null) }
    val cameraLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.TakePicture()
    ) { success ->
        val captured = pendingCameraUri
        pendingCameraUri = null
        if (success && captured != null) {
            showAttachmentSheet = false
            viewModel.addImagesFromUris(context, listOf(captured))
        }
        scheduleFocusAfterCaptureDismiss()
    }
    val launchCamera: () -> Unit = {
        coroutineScope.launch {
            try {
                val uri = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    val dir = java.io.File(context.applicationContext.cacheDir, "camera").apply { mkdirs() }
                    val photo = java.io.File(dir, "capture_${System.currentTimeMillis()}.jpg")
                    androidx.core.content.FileProvider.getUriForFile(
                        context.applicationContext, "${context.packageName}.fileprovider", photo
                    )
                }
                pendingCameraUri = uri
                cameraLauncher.launch(uri)
            } catch (e: Exception) {
                android.widget.Toast.makeText(context, "无法打开相机".loc, android.widget.Toast.LENGTH_SHORT).show()
                scheduleFocusAfterCaptureDismiss()
            }
        }
    }
    // The manifest declares CAMERA, so the system camera intent requires the permission to be granted.
    val cameraPermissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            launchCamera()
        } else {
            scheduleFocusAfterCaptureDismiss()
        }
    }

    val isDocumentScannerSupported = remember(context) { DocumentScannerHelper.isSupported(context) }
    val documentScannerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartIntentSenderForResult()
    ) { activityResult ->
        try {
            if (activityResult.resultCode == android.app.Activity.RESULT_OK) {
                val result = GmsDocumentScanningResult.fromActivityResultIntent(activityResult.data)
                val pageUris = result?.pages?.mapNotNull { it.imageUri } ?: emptyList()
                if (pageUris.isNotEmpty()) {
                    showAttachmentSheet = false
                    viewModel.addImagesFromUris(context, pageUris)
                }
            }
        } catch (t: Throwable) {
            android.util.Log.e("ChatScreen", "解析文档扫描结果异常".loc, t)
        } finally {
            scheduleFocusAfterCaptureDismiss()
        }
    }
    val launchDocumentScanner: () -> Unit = {
        try {
            val activity = DocumentScannerHelper.findActivity(context)
            if (activity != null) {
                val remainingSlots = (ChatViewModel.MAX_DRAFT_IMAGES - uiState.selectedImages.size).coerceIn(1, ChatViewModel.MAX_DRAFT_IMAGES)
                val options = GmsDocumentScannerOptions.Builder()
                    .setGalleryImportAllowed(false)
                    .setPageLimit(remainingSlots)
                    .setResultFormats(GmsDocumentScannerOptions.RESULT_FORMAT_JPEG)
                    .setScannerMode(GmsDocumentScannerOptions.SCANNER_MODE_FULL)
                    .build()
                val scanner = GmsDocumentScanning.getClient(options)
                scanner.getStartScanIntent(activity)
                    .addOnSuccessListener { intentSender ->
                        try {
                            val request = IntentSenderRequest.Builder(intentSender).build()
                            documentScannerLauncher.launch(request)
                        } catch (e: Exception) {
                            android.widget.Toast.makeText(context, "无法启动文档扫描".loc, android.widget.Toast.LENGTH_SHORT).show()
                            scheduleFocusAfterCaptureDismiss()
                        }
                    }
                    .addOnFailureListener { e ->
                        android.widget.Toast.makeText(context, "启动文档扫描失败: %s".loc(e.localizedMessage ?: "服务不可用".loc), android.widget.Toast.LENGTH_SHORT).show()
                        scheduleFocusAfterCaptureDismiss()
                    }
            } else {
                android.widget.Toast.makeText(context, "无法获取界面上下文".loc, android.widget.Toast.LENGTH_SHORT).show()
                scheduleFocusAfterCaptureDismiss()
            }
        } catch (t: Throwable) {
            android.util.Log.e("ChatScreen", "初始化文档扫描异常".loc, t)
            android.widget.Toast.makeText(context, "当前设备暂不支持原生文档扫描".loc, android.widget.Toast.LENGTH_SHORT).show()
            scheduleFocusAfterCaptureDismiss()
        }
    }

    val voicePrefs = remember { viewModel.prefs ?: com.antigravity.mobile.data.service.PreferencesManager.shared(context.applicationContext) }
    val audioRecorder = remember { AudioRecorderManager(context.applicationContext) }
    val isRecordingAudio by audioRecorder.isRecording.collectAsState()
    val voiceCall = remember { VoiceCallManager.getInstance(context) }
    val isInVoiceCall by voiceCall.isInCall.collectAsState()
    var showVoiceTroubleshootBubble by remember { mutableStateOf(false) }

    var phase3Notice by remember { mutableStateOf<String?>(null) }

    // 语音明确失败（此时通话已被自动挂断）后弹出排查气泡；后端禁用实时语音时直接提示替代方案而不弹桌面排查气泡
    LaunchedEffect(voiceCall) {
        voiceCall.failureEvents.collect { event ->
            if (event.reasonCode == VoiceCallManager.FAILURE_REASON_RELAY_DISABLED) {
                phase3Notice = "当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。".loc
                return@collect
            }
            if (!voicePrefs.hasShownVoiceTroubleshootBubble) {
                voicePrefs.hasShownVoiceTroubleshootBubble = true
                showVoiceTroubleshootBubble = true
            }
        }
    }
    LaunchedEffect(isInVoiceCall) {
        if (isInVoiceCall) showVoiceTroubleshootBubble = false
    }
    LaunchedEffect(isInVoiceCall, isRecordingAudio) {
        if ((isInVoiceCall || isRecordingAudio) && isInputExpanded) {
            isInputExpanded = false
        }
    }

    // 语音通话期间保持屏幕常亮、绑定通话音量键流，并在切回前台时自动恢复音频焦点与扬声器/耳机路由
    val currentLocalView = LocalView.current
    val voiceLifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(isInVoiceCall, voiceLifecycleOwner) {
        if (isInVoiceCall) {
            val previousKeepScreenOn = currentLocalView.keepScreenOn
            currentLocalView.keepScreenOn = true
            var ctx: android.content.Context? = context
            while (ctx is android.content.ContextWrapper && ctx !is android.app.Activity) {
                ctx = ctx.baseContext
            }
            val hostActivity = ctx as? android.app.Activity
            val previousVolumeStream = hostActivity?.volumeControlStream
                ?: android.media.AudioManager.USE_DEFAULT_STREAM_TYPE
            hostActivity?.volumeControlStream = android.media.AudioManager.STREAM_VOICE_CALL

            var pausedDuringCall = false
            val observer = LifecycleEventObserver { _, event ->
                when (event) {
                    Lifecycle.Event.ON_PAUSE -> pausedDuringCall = true
                    Lifecycle.Event.ON_RESUME -> {
                        if (pausedDuringCall) {
                            pausedDuringCall = false
                            voiceCall.onForegroundResumed()
                        }
                    }
                    else -> {}
                }
            }
            voiceLifecycleOwner.lifecycle.addObserver(observer)
            onDispose {
                voiceLifecycleOwner.lifecycle.removeObserver(observer)
                currentLocalView.keepScreenOn = previousKeepScreenOn
                hostActivity?.volumeControlStream = previousVolumeStream
            }
        } else {
            onDispose {}
        }
    }
    val enableVoiceMode by voicePrefs.enableVoiceModeFlow.collectAsState()
    val fontSizeScaleSetting by voicePrefs.fontSizeScaleFlow.collectAsState()
    val showToolDetails by voicePrefs.showToolDetailsFlow.collectAsState()
    val showAlwaysContextMeter by voicePrefs.showAlwaysContextMeterFlow.collectAsState()
    val newChatLaunchpadEnabled by voicePrefs.newChatLaunchpadEnabledFlow.collectAsState()
    val showInputBarPermissionChip by voicePrefs.showInputBarPermissionChipFlow.collectAsState()
    val confirmBeforeStop by voicePrefs.confirmBeforeStopFlow.collectAsState()
    val taskAssistMode by voicePrefs.taskAssistModeFlow.collectAsState()
    val useFloatingOverviewHub = taskAssistMode.usesOverviewHub
    val showFloatingActivityPill = taskAssistMode == com.antigravity.mobile.data.service.TaskAssistMode.FLOATING_PILL
    val useTopBarTaskBadge = taskAssistMode == com.antigravity.mobile.data.service.TaskAssistMode.TOP_BAR
    val useGlassAttachmentPopover by voicePrefs.useGlassAttachmentPopoverFlow.collectAsState()
    val useFloatingComposer by voicePrefs.useFloatingComposerFlow.collectAsState()
    val managedQueueMergeEnabled by voicePrefs.managedQueueMergeEnabledFlow.collectAsState()
    val messageDeliveryStrategy by voicePrefs.messageDeliveryStrategyFlow.collectAsState()
    val isImmediateDeliveryStrategy = messageDeliveryStrategy == "immediate"
    var isOverviewHubExpanded by remember(cascadeId) { mutableStateOf(false) }
    DisposableEffect(cascadeId, uiState.cascadeId) {
        val activeId = uiState.cascadeId.ifBlank { cascadeId }
        ChatViewModel.activeOpenCascadeId = activeId.takeIf { it.isNotBlank() }
        onDispose {
            if (ChatViewModel.activeOpenCascadeId == activeId) {
                ChatViewModel.activeOpenCascadeId = null
            }
        }
    }
    LaunchedEffect(useFloatingOverviewHub) {
        if (!useFloatingOverviewHub) {
            isOverviewHubExpanded = false
        }
    }
    LaunchedEffect(isInputExpanded) {
        if (isInputExpanded) {
            isOverviewHubExpanded = false
        }
    }
    var rootBoxTopLeftInRoot by remember { mutableStateOf(Offset.Zero) }
    var rootBoxSize by remember { mutableStateOf(IntSize.Zero) }
    var plusButtonOffsetInRoot by remember { mutableStateOf<Offset?>(null) }
    var showStopTaskConfirmDialog by remember { mutableStateOf(false) }
    val requestCancelExecution: () -> Unit = {
        if (confirmBeforeStop) {
            showStopTaskConfirmDialog = true
        } else {
            viewModel.cancelExecution()
        }
    }
    val selectedQuotaBucket by voicePrefs.selectedQuotaBucketFlow.collectAsState()
    val modelCatalog by voicePrefs.modelCatalogFlow.collectAsState()

    val shouldCollapseTools = !showToolDetails
    val isSessionRunning = uiState.isRunning || uiState.isAwaitingResponse
    var prevSessionRunningForReadSync by remember(cascadeId) { mutableStateOf(false) }
    LaunchedEffect(effectiveCascadeId, isSessionRunning) {
        if (prevSessionRunningForReadSync && !isSessionRunning && effectiveCascadeId.isNotBlank()) {
            viewModel.markLocallyViewedNow(effectiveCascadeId, forceUpstream = true)
        }
        prevSessionRunningForReadSync = isSessionRunning
    }
    val hasPendingApproval = uiState.pendingInteraction != null || uiState.canProceed
    val shouldShowRealtimeContext = uiState.contextMeter?.let { meter ->
        showAlwaysContextMeter ||
            meter.isOverflow == true ||
            meter.percentage >= 70.0 ||
            meter.hasCacheWarning(isRunning = isSessionRunning, hasPendingInteraction = hasPendingApproval)
    } ?: false

    LaunchedEffect(enableVoiceMode) {
        if (!enableVoiceMode && isInVoiceCall) {
            voiceCall.endCall()
        }
    }

    val voiceLiveLines by voiceCall.liveSessionLines.collectAsState()
    val voiceDurationSec by voiceCall.durationSeconds.collectAsState()
    val voiceActiveCid by voiceCall.activeCallCascadeId.collectAsState()
    val voiceLastEndedCid by voiceCall.lastEndedCascadeId.collectAsState()
    val voiceLastEndedChat by voiceCall.lastEndedVoiceChat.collectAsState()
    val pendingVoiceBubble = remember(
        isInVoiceCall,
        voiceLiveLines,
        voiceDurationSec,
        voiceActiveCid,
        voiceLastEndedCid,
        voiceLastEndedChat,
        uiState.cascadeId,
        uiState.messages
    ) {
        voiceCall.pendingVoiceBubbleItem(uiState.cascadeId, uiState.messages)
    }
    var wasInVoiceCall by remember(cascadeId) { mutableStateOf(false) }
    LaunchedEffect(isInVoiceCall) {
        if (wasInVoiceCall && !isInVoiceCall) {
            viewModel.refreshAfterVoiceCall()
        }
        wasInVoiceCall = isInVoiceCall
    }

    val startVoiceCallInternal: () -> Unit = {
        if (isRecordingAudio) {
            audioRecorder.cancelRecording()
        }
        voiceCall.onCascadeBound = { newCascadeId ->
            if (newCascadeId.isNotBlank() && newCascadeId != effectiveCascadeId) {
                promotedCascadeId = newCascadeId
                onCascadeIdPromoted?.invoke(cascadeId, newCascadeId, uiState.title)
            }
            viewModel.bindVoiceCascadeId(newCascadeId)
        }
        viewModel.ensureCascadeForVoiceCall { readyCascadeId, baseUrl, token ->
            if (readyCascadeId.isNotBlank() && readyCascadeId != effectiveCascadeId) {
                promotedCascadeId = readyCascadeId
                onCascadeIdPromoted?.invoke(cascadeId, readyCascadeId, uiState.title)
            }
            val ok = voiceCall.startCall(
                cascadeId = readyCascadeId,
                modelIdOrEnum = uiState.activeModel,
                baseUrl = baseUrl,
                deviceToken = token
            )
            if (!ok) {
                android.widget.Toast.makeText(context, "无法启动实时语音通话".loc, android.widget.Toast.LENGTH_SHORT).show()
            }
        }
    }

    val voiceCallPermissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            startVoiceCallInternal()
        } else {
            android.widget.Toast.makeText(context, "需要麦克风权限以开启实时语音对话".loc, android.widget.Toast.LENGTH_SHORT).show()
        }
    }

    val launchVoiceCall: () -> Unit = {
        if (!com.antigravity.mobile.data.model.GatewayCompatStore.isAvailable(
                com.antigravity.mobile.data.model.GatewayFeature.VOICE_CALL
            )
        ) {
            phase3Notice = "当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。".loc
        } else if (androidx.core.content.ContextCompat.checkSelfPermission(
                context, android.Manifest.permission.RECORD_AUDIO
            ) == android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            startVoiceCallInternal()
        } else {
            voiceCallPermissionLauncher.launch(android.Manifest.permission.RECORD_AUDIO)
        }
    }

    LaunchedEffect(uiState.activeModel, isInVoiceCall) {
        if (isInVoiceCall) {
            voiceCall.updatePlanModel(uiState.activeModel)
        }
    }

    val audioPermissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            showAttachmentSheet = false
            if (isInVoiceCall) {
                voiceCall.endCall()
            }
            coroutineScope.launch {
                val success = audioRecorder.startRecordingAsync()
                if (!success) {
                    android.widget.Toast.makeText(context, "无法启动录音".loc, android.widget.Toast.LENGTH_SHORT).show()
                }
            }
        } else {
            android.widget.Toast.makeText(context, "需要麦克风权限以录制音频".loc, android.widget.Toast.LENGTH_SHORT).show()
        }
    }
    val launchAudioRecording: () -> Unit = {
        if (androidx.core.content.ContextCompat.checkSelfPermission(
                context, android.Manifest.permission.RECORD_AUDIO
            ) == android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            showAttachmentSheet = false
            if (isInVoiceCall) {
                voiceCall.endCall()
            }
            coroutineScope.launch {
                val success = audioRecorder.startRecordingAsync()
                if (!success) {
                    android.widget.Toast.makeText(context, "无法启动录音".loc, android.widget.Toast.LENGTH_SHORT).show()
                }
            }
        } else {
            audioPermissionLauncher.launch(android.Manifest.permission.RECORD_AUDIO)
        }
    }

    val narrationPlayer = remember(context) {
        val client = com.antigravity.mobile.data.service.ApiClient.defaultInstance
            ?: com.antigravity.mobile.data.service.ApiClient(context.applicationContext, voicePrefs)
        com.antigravity.mobile.ui.util.NarrationAudioPlayer(context.applicationContext, client)
    }
    val dictationManager = remember(context) {
        val client = com.antigravity.mobile.data.service.ApiClient.defaultInstance
            ?: com.antigravity.mobile.data.service.ApiClient(context.applicationContext, voicePrefs)
        com.antigravity.mobile.ui.util.AudioDictationManager(client)
    }
    val isDictating by dictationManager.isDictating.collectAsState()
    val isDictationFinalizing by dictationManager.isFinalizing.collectAsState()
    val dictationTriggerSource by dictationManager.triggerSource.collectAsState()
    val isDictationHoldActive by dictationManager.isHoldToTalkActive.collectAsState()
    val isDictationCancelling by dictationManager.isCancellingHold.collectAsState()
    var pendingDictationSource by remember { mutableStateOf(com.antigravity.mobile.ui.util.DictationTriggerSource.VOICE_BUTTON) }
    var pendingDictationHold by remember { mutableStateOf(false) }
    var showPermissionMenu by remember { mutableStateOf(false) }
    var pendingTurboModeConfirm by remember { mutableStateOf(false) }
    var showBtwSheet by remember { mutableStateOf(false) }
    var btwAnchorStepIndex by remember { mutableStateOf<Int?>(null) }
    var btwAnchorPreview by remember { mutableStateOf<String?>(null) }
    var btwSelectedQuote by remember { mutableStateOf<String?>(null) }
    var pendingForkStepIndex by remember { mutableStateOf<Int?>(null) }
    var showSharedBranchContext by remember(cascadeId) { mutableStateOf(false) }
    var showPromoteSideQuestionDialog by remember(cascadeId) { mutableStateOf(false) }
    var selectedGitHubPRUrl by remember { mutableStateOf<String?>(null) }
    var pendingExternalLink by remember(cascadeId, effectiveCascadeId) { mutableStateOf<PendingExternalLinkAction?>(null) }
    var pendingExternalLinkFromModal by remember(cascadeId, effectiveCascadeId) { mutableStateOf(false) }
    var textCopiedHintVisible by remember(cascadeId, effectiveCascadeId) { mutableStateOf(false) }
    var textCopiedHintMessage by remember(cascadeId, effectiveCascadeId) { mutableStateOf("") }
    var textCopiedHintNonce by remember(cascadeId, effectiveCascadeId) { mutableIntStateOf(0) }
    var dictationBaseText by remember { mutableStateOf("") }

    var lastSeenDismissTrigger by remember { mutableIntStateOf(dismissModalsTrigger) }
    LaunchedEffect(dismissModalsTrigger) {
        if (dismissModalsTrigger != lastSeenDismissTrigger) {
            lastSeenDismissTrigger = dismissModalsTrigger
            showNavigatorSheet = false
            showMcpSkillsSheet = false
            mcpSkillsInitialTabOverride = null
            showSwarmSheet = false
            showContextAuditSheet = false
            showSendQueuedNowConfirmDialog = false
            queuedItemToSendNow = null
            showWorkflowTemplateSheet = false
            workflowSheetStartEditing = false
            showAttachmentSheet = false
            isOverviewHubExpanded = false
            showVoiceTroubleshootBubble = false
            showPermissionMenu = false
            pendingTurboModeConfirm = false
            showBtwSheet = false
            btwAnchorStepIndex = null
            pendingForkStepIndex = null
            showPromoteSideQuestionDialog = false
            btwAnchorPreview = null
            btwSelectedQuote = null
            selectedWorkflowSubagent = null
            selectedGitHubPRUrl = null
            pendingExternalLink = null
            pendingExternalLinkFromModal = false
            textCopiedHintVisible = false
            viewModel.closeMarkdownViewer()
            viewModel.closeImageViewer()
            viewModel.closeDocumentPreview()
            viewModel.closeWeChatArchive()
            viewModel.closeChangesSheet()
            viewModel.closeGitSheet()
            viewModel.dismissConfirmUndo()
        }
    }

    val startDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean) -> Unit = { source, isHold ->
        dictationManager.start(
            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
            initialText = viewModel.inputText.value,
            triggerSource = source,
            isHoldToTalk = isHold,
            onTranscriptUpdate = { fullText ->
                viewModel.onInputTextChanged(fullText)
            },
            onError = { err -> phase3Notice = err }
        )
    }
    val dictationPermissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) startDictation(pendingDictationSource, false)
        else phase3Notice = "需要麦克风权限以开启流式听写".loc
    }
    val requestStartDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean) -> Boolean = { source, isHold ->
        if (androidx.core.content.ContextCompat.checkSelfPermission(
                context, android.Manifest.permission.RECORD_AUDIO
            ) == android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            if (isInVoiceCall) voiceCall.endCall()
            startDictation(source, isHold)
            true
        } else {
            pendingDictationSource = source
            pendingDictationHold = isHold
            dictationPermissionLauncher.launch(android.Manifest.permission.RECORD_AUDIO)
            false
        }
    }
    val toggleDictation: () -> Unit = {
        if (isDictating) {
            dictationManager.stop()
        } else {
            requestStartDictation(com.antigravity.mobile.ui.util.DictationTriggerSource.VOICE_BUTTON, false)
        }
    }

    LaunchedEffect(phase3Notice) {
        val msg = phase3Notice
        if (msg != null) {
            kotlinx.coroutines.delay(if (msg.length > 24) 4500L else 2600L)
            phase3Notice = null
        }
    }

    DisposableEffect(Unit) {
        onDispose {
            audioRecorder.dispose()
            voiceCall.endCall()
            voiceCall.onCascadeBound = null
            dictationManager.dispose()
            narrationPlayer.dispose()
        }
    }

    LaunchedEffect(uiState.attachmentNotice) {
        uiState.attachmentNotice?.let {
            android.widget.Toast.makeText(context, it, android.widget.Toast.LENGTH_LONG).show()
            viewModel.consumeAttachmentNotice()
        }
    }

    if (uiState.pendingOversizedVideos.isNotEmpty()) {
        val pendingVideos = uiState.pendingOversizedVideos
        val first = pendingVideos.first()
        val capMB = (first.maxBytes / (1024L * 1024L)).coerceAtLeast(1L)
        val channelHint = if (first.isRelay) {
            "当前通过中继连接，单文件上限 %dMB（局域网直连最高支持 200MB）。".loc(capMB)
        } else {
            "当前单文件上限 %dMB。".loc(capMB)
        }
        val detailText = if (pendingVideos.size == 1) {
            val sizeStr = String.format(java.util.Locale.US, "%.1f MB", first.sizeBytes / (1024.0 * 1024.0))
            val promptBody = "「%1\$s」(%2\$s) 超出上限，是否自动压缩为 MP4 后上传？".loc(first.name, sizeStr)
            "$channelHint\n\n$promptBody"
        } else {
            val promptBody = "已选的 %d 个视频超出上限，是否自动压缩为 MP4 后上传？".loc(pendingVideos.size)
            "$channelHint\n\n$promptBody"
        }
        AlertDialog(
            onDismissRequest = { viewModel.dismissOversizedVideos() },
            containerColor = colors.surface,
            titleContentColor = colors.textPrimary,
            textContentColor = colors.textSecondary,
            title = {
                Text(
                    text = "视频超过上传上限".loc,
                    fontWeight = FontWeight.SemiBold,
                    fontSize = 17.sp
                )
            },
            text = {
                Text(
                    text = detailText,
                    fontSize = 14.sp,
                    lineHeight = 20.sp
                )
            },
            confirmButton = {
                TextButton(
                    onClick = { viewModel.confirmCompressOversizedVideos(context) }
                ) {
                    Text(
                        text = "压缩并上传".loc,
                        color = colors.accentIndigo,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { viewModel.dismissOversizedVideos() }
                ) {
                    Text(
                        text = "取消".loc,
                        color = colors.textSecondary
                    )
                }
            }
        )
    }

    val lifecycleOwner = LocalLifecycleOwner.current

    // Order matters: OnBackPressedDispatcher is LIFO, so register the chat-exit BackHandler first
    // (staying enabled during popExitTransition so duplicate back presses are swallowed instead of
    // exiting MainActivity) and the expanded-input collapse handler after it so it takes priority.
    // In tablet split root mode, do not hijack root back to pop the detail pane; instead, restore a
    // collapsed sidebar on Back before falling through to normal Activity back behavior.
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

    var hasAutoFocusedForSession by remember(cascadeId) { mutableStateOf(false) }
    var initialKeyboardLatch by remember(cascadeId) { mutableStateOf(effectiveIsNewConversation && initialLaunchAction == null) }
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
                try {
                    focusRequester.requestFocus()
                    keyboardController?.show()
                } catch (_: Exception) {}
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
            try {
                focusRequester.requestFocus()
                keyboardController?.show()
            } catch (_: Exception) {}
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

        val target = resolveEntryTarget()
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
    LaunchedEffect(rawUiState.cascadeId, uiState.messages.isNotEmpty(), effectiveCascadeId, hasInitiallyAligned, preserveScrollOnReturn) {
        if (!isSessionMismatched && uiState.messages.isNotEmpty() && !hasInitiallyAligned && !preserveScrollOnReturn) {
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

    val handleFileOrLinkClick: (String, String) -> Unit = { uri, title ->
        dismissKeyboard()
        val clean = uri.trim()
        val lower = clean.lowercase()
        val pathLower = lower.substringBefore('#').substringBefore('?').replace(LINE_RANGE_SUFFIX_REGEX, "")
        val uriFileName = com.antigravity.mobile.data.service.FileIconResolver.extractFileNameFromUri(clean)
        val decodedTitle = try {
            URLDecoder.decode(title.replace("+", "%2B"), "UTF-8")
        } catch (_: Exception) {
            title
        }.trim()
        val displayTitle = decodedTitle.ifBlank { uriFileName }
        val effectiveFileName = uriFileName.ifBlank { displayTitle }

        // 0. Native Sidecar UI links (sidecar://<id>/...)
        if (lower.startsWith("sidecar://")) {
            val rest = clean.substring("sidecar://".length).trimStart('/')
            val sidecarId = rest.substringBefore('/').substringBefore('?').substringBefore('#').trim()
            if (sidecarId.equals("swarm", ignoreCase = true) || sidecarId.equals("swarm_board", ignoreCase = true)) {
                haptic.light()
                showSwarmSheet = true
            } else if (sidecarId.lowercase() in setOf("dashboard", "automations", "sidecars", "schedule", "schedules")) {
                haptic.light()
                mcpSkillsInitialTabOverride = McpSkillsTab.AUTOMATIONS
                showMcpSkillsSheet = true
            } else if (rest.isNotEmpty()) {
                val base = viewModel.apiClient.currentBaseUrl?.trimEnd('/').orEmpty()
                val mgyCascade = effectiveCascadeId.trim().takeIf { it.isNotEmpty() && !isDraftCascadeId(it) }
                val mgyTheme = if (colors.isDark) "dark" else "light"
                val safeUnauthed = com.antigravity.mobile.ui.components.buildSafeSidecarGatewayUrl(
                    base,
                    clean,
                    mgyCascade = mgyCascade,
                    mgyTheme = mgyTheme
                )
                if (safeUnauthed != null) {
                    haptic.light()
                    coroutineScope.launch {
                        val ticket = viewModel.apiClient.getWsTicket().getOrNull()
                        val authedUrl = com.antigravity.mobile.ui.components.buildSafeSidecarGatewayUrl(
                            base,
                            clean,
                            ticket = ticket,
                            mgyCascade = mgyCascade,
                            mgyTheme = mgyTheme
                        ) ?: safeUnauthed
                        com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, authedUrl)
                    }
                }
            }
        } else if (isExternalWebUrl(clean) && isSafeExternalHttpUrl(clean)) {
            if (GitHubPRLinkExtractor.parseUrl(clean) != null) {
                haptic.light()
                selectedGitHubPRUrl = clean
            } else {
                haptic.light()
                com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, clean)
            }
        } else if (!com.antigravity.mobile.data.service.FileIconResolver.isScriptFile(clean) &&
            (uriFileName.isNotEmpty() || !com.antigravity.mobile.data.service.FileIconResolver.isScriptFile(displayTitle))
        ) {
            val isZipFile = lower.endsWith(".zip") || effectiveFileName.lowercase().endsWith(".zip") ||
                lower.contains(".zip?") || lower.contains(".zip#")
            if (isZipFile) {
                haptic.medium()
                if (com.antigravity.mobile.data.service.FileIconResolver.isWeChatChatArchive(effectiveFileName) ||
                    com.antigravity.mobile.data.service.FileIconResolver.isWeChatChatArchive(clean)
                ) {
                    viewModel.openWeChatArchive(clean, effectiveFileName)
                } else {
                    viewModel.downloadAndPreviewDocument(clean, effectiveFileName, displayTitle)
                }
            } else if (com.antigravity.mobile.data.service.FileIconResolver.isPreviewableDocument(clean) ||
                com.antigravity.mobile.data.service.FileIconResolver.isPreviewableDocument(effectiveFileName)
            ) {
                haptic.medium()
                viewModel.downloadAndPreviewDocument(clean, effectiveFileName, displayTitle)
            } else if (com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(clean) ||
                com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(effectiveFileName) ||
                com.antigravity.mobile.data.service.LaTeXDocumentConverter.isLatexDocumentPath(clean) ||
                com.antigravity.mobile.data.service.LaTeXDocumentConverter.isLatexDocumentPath(effectiveFileName) ||
                lower.contains("/brain/") || lower.contains("/static/artifacts/") ||
                lower.contains("implementation_plan") || lower.contains("walkthrough")
            ) {
                // 2. Markdown, LaTeX & Plan Artifacts
                val docTitle = when {
                    title.isNotBlank() && !com.antigravity.mobile.data.service.FileIconResolver.isMarkdownDocument(title) -> title
                    lower.contains("walkthrough") -> "Walkthrough"
                    lower.contains("implementation_plan") -> "Implementation Plan"
                    title.isNotBlank() -> title
                    else -> effectiveFileName
                }
                viewModel.openMarkdownViewer(clean, docTitle)
            } else if ((clean.startsWith("http://") || clean.startsWith("https://")) &&
                GitHubPRLinkExtractor.parseUrl(clean) != null
            ) {
                haptic.light()
                selectedGitHubPRUrl = clean
            } else if (clean.startsWith("http://") || clean.startsWith("https://")) {
                // 3. External Web links (Open in immersive in-app Chrome Custom Tabs)
                haptic.light()
                com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, clean)
            }
        }
    }

    DisposableEffect(cascadeId, effectiveCascadeId) {
        onDispose {
            pendingExternalLink = null
            pendingExternalLinkFromModal = false
            textCopiedHintVisible = false
        }
    }
    val mainTextInteractionCallbacks = remember(cascadeId, effectiveCascadeId) {
        TextInteractionCallbacks(
            onInlineHighlightCopied = { msg ->
                textCopiedHintMessage = msg
                textCopiedHintNonce += 1
                textCopiedHintVisible = true
            },
            onExternalLinkTapped = { action ->
                pendingExternalLinkFromModal = false
                pendingExternalLink = action
            }
        )
    }
    val modalTextInteractionCallbacks = remember(cascadeId, effectiveCascadeId, context) {
        TextInteractionCallbacks(
            onInlineHighlightCopied = { msg ->
                android.widget.Toast.makeText(context, msg, android.widget.Toast.LENGTH_SHORT).show()
            },
            onExternalLinkTapped = { action ->
                pendingExternalLinkFromModal = true
                pendingExternalLink = action
            }
        )
    }

    CompositionLocalProvider(
        com.antigravity.mobile.ui.components.LocalMarkdownBodyScale provides com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor(fontSizeScaleSetting),
        com.antigravity.mobile.ui.components.LocalMarkdownCodeScale provides com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor(fontSizeScaleSetting),
        com.antigravity.mobile.ui.components.LocalCurrentCascadeId provides uiState.cascadeId,
        com.antigravity.mobile.ui.components.LocalAddQuoteFromEmbed provides { snippet ->
            viewModel.addQuote(snippet)
        },
        com.antigravity.mobile.ui.components.LocalKnowledgeModeEnabled provides shouldCollapseTools,
        com.antigravity.mobile.ui.components.LocalTextInteractionCallbacks provides modalTextInteractionCallbacks
    ) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .onGloballyPositioned {
                rootBoxTopLeftInRoot = it.positionInRoot()
                rootBoxSize = it.size
                modelSlidePickerState.containerSize = it.size
                permissionSlidePickerState.containerSize = it.size
                workflowSlidePickerState.containerSize = it.size
                commitSlidePickerState.containerSize = it.size
            }
    ) {
    CompositionLocalProvider(
        com.antigravity.mobile.ui.components.LocalTextInteractionCallbacks provides mainTextInteractionCallbacks
    ) {
    Scaffold(
        modifier = modifier.fillMaxSize(),
        // Bottom insets are applied inside the input surface so its background reaches the screen
        // bottom (no empty strip above the gesture bar).
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            Surface(
                color = colors.background,
                contentColor = colors.textPrimary,
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable(
                        interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                        indication = null
                    ) { focusManager.clearFocus() }
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .statusBarsPadding()
                        .heightIn(min = 64.dp)
                        .padding(horizontal = 4.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (isSplitDetail && onToggleSidebar != null) {
                        IconButton(onClick = {
                            haptic.light()
                            onToggleSidebar()
                        }) {
                            Icon(
                                imageVector = if (isSidebarVisible) {
                                    Icons.AutoMirrored.Filled.MenuOpen
                                } else {
                                    Icons.Default.Menu
                                },
                                contentDescription = if (isSidebarVisible) "收起侧边栏".loc else "展开侧边栏".loc,
                                tint = colors.accentIndigo
                            )
                        }
                    } else {
                        IconButton(onClick = handleBackNavigation) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                                contentDescription = "返回".loc,
                                tint = colors.accentIndigo
                            )
                        }
                    }

                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .padding(horizontal = 4.dp),
                        contentAlignment = Alignment.CenterStart
                    ) {
                        val branchOrigin = uiState.branchOrigin
                        if (branchOrigin != null && branchOrigin.isSideQuestion) {
                            val isSide = branchOrigin.isSideQuestion
                            Column {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 15.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                Spacer(modifier = Modifier.height(2.dp))
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(colors.accentIndigo.copy(alpha = 0.11f))
                                                .clickable {
                                                    if (branchOrigin.parentCascadeId.isNotBlank()) {
                                                        haptic.light()
                                                        onOpenConversation(branchOrigin.parentCascadeId, branchOrigin.parentTitle.orEmpty())
                                                    }
                                                }
                                                .padding(horizontal = 7.dp, vertical = 1.5.dp)
                                        ) {
                                            Icon(
                                                imageVector = if (isSide) Icons.AutoMirrored.Outlined.LiveHelp else Icons.AutoMirrored.Filled.CallSplit,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(11.dp)
                                            )
                                            val parentTitleText = branchOrigin.parentTitle?.trim().orEmpty()
                                            Text(
                                                text = when {
                                                    isSide && parentTitleText.isNotEmpty() -> "主对话 · %s".loc(parentTitleText)
                                                    isSide -> "旁路提问 · 回主会话".loc
                                                    parentTitleText.isNotEmpty() -> "分叉自 · %s".loc(parentTitleText)
                                                    else -> "返回原会话".loc
                                                },
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.accentIndigo,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                }
                            }
                        } else if (turns.size >= 2) {
                            Column(
                                modifier = Modifier.clickable(
                                    interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                                    indication = null
                                ) {
                                    haptic.light()
                                    showNavigatorSheet = true
                                }
                            ) {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 15.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                Spacer(modifier = Modifier.height(2.dp))
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(10.dp))
                                                .background(colors.accentIndigo.copy(alpha = 0.09f))
                                                .padding(horizontal = 6.dp, vertical = 1.5.dp)
                                        ) {
                                            Text(
                                                text = "第 %1\$d/%2\$d 轮".loc(currentTurnIndex, turns.size),
                                                fontSize = 10.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                color = colors.accentIndigo,
                                                maxLines = 1,
                                                softWrap = false
                                            )
                                            Spacer(modifier = Modifier.width(2.dp))
                                            Icon(
                                                imageVector = Icons.Default.KeyboardArrowDown,
                                                contentDescription = null,
                                                tint = colors.accentIndigo,
                                                modifier = Modifier.size(11.dp)
                                            )
                                        }
                                        if (shouldShowRealtimeContext) {
                                            ContextRingCapsule(
                                                meter = uiState.contextMeter,
                                                isRunning = isSessionRunning,
                                                hasPendingInteraction = hasPendingApproval,
                                                onClick = {
                                                    haptic.light()
                                                    showContextAuditSheet = true
                                                }
                                            )
                                        }
                                    }
                                }
                            }
                        } else {
                            Column {
                                Text(
                                    text = uiState.title,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 16.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    color = colors.textPrimary
                                )
                                if (shouldShowRealtimeContext && uiState.contextMeter != null) {
                                    Spacer(modifier = Modifier.height(2.dp))
                                    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.3f) {
                                        ContextRingCapsule(
                                            meter = uiState.contextMeter,
                                            isRunning = isSessionRunning,
                                            hasPendingInteraction = hasPendingApproval,
                                            onClick = {
                                                haptic.light()
                                                showContextAuditSheet = true
                                            }
                                        )
                                    }
                                }
                            }
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.End
                    ) {
                        val hasAnyBgTasks = uiState.runningTasks.isNotEmpty() || uiState.globalBackgroundTasks.isNotEmpty()
                        val isReadOnlySubagent = !uiState.parentConversationId.isNullOrBlank()
                    LaunchedEffect(
                        cascadeId,
                        isReadOnlySubagent,
                        shownModelTipThisVisit,
                        toolsButtonBoundsInRoot.width > 0f,
                        showPermissionMenu,
                        showMcpSkillsSheet,
                        showAttachmentSheet,
                        isOverviewHubExpanded,
                        isInputExpanded,
                        uiState.pendingInteraction != null
                    ) {
                        if (showPermissionMenu || showMcpSkillsSheet || showAttachmentSheet || isOverviewHubExpanded || isInputExpanded || uiState.pendingInteraction != null || isReadOnlySubagent) {
                            showToolsPermissionTip = false
                            return@LaunchedEffect
                        }
                        if (toolsButtonBoundsInRoot.width <= 0f) return@LaunchedEffect
                        val canShowInitially = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                                context = context,
                                shownModelTipThisVisit = shownModelTipThisVisit
                            )
                        }
                        if (!canShowInitially) {
                            return@LaunchedEffect
                        }
                        kotlinx.coroutines.delay(1100L)
                        if (showPermissionMenu || showMcpSkillsSheet || showAttachmentSheet || isOverviewHubExpanded || isInputExpanded || uiState.pendingInteraction != null || isReadOnlySubagent) {
                            return@LaunchedEffect
                        }
                        val canShowNow = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                            com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowChatToolsPermissionTip(
                                context = context,
                                shownModelTipThisVisit = shownModelTipThisVisit
                            )
                        }
                        if (canShowNow) {
                            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(
                                    context = context,
                                    markSessionShown = true
                                )
                            }
                            showToolsPermissionTip = true
                            kotlinx.coroutines.delay(5500L)
                            showToolsPermissionTip = false
                        }
                    }
                    val activeTasksCount = uiState.runningTasks.size
                    val activeSubagentsCount = uiState.subagents.count { it.isRunning }
                    val totalActiveTasksAndSubs = activeTasksCount + activeSubagentsCount
                    val showCompactTopBarBadge = useTopBarTaskBadge && !isOverviewHubExpanded && totalActiveTasksAndSubs > 0
                    val topBarBadgeDescription = when {
                        activeTasksCount > 0 && activeSubagentsCount > 0 ->
                            "终端 %1\$d · 子智能体 %2\$d".loc(activeTasksCount, activeSubagentsCount)
                        activeTasksCount > 0 ->
                            "终端运行 %d".loc(activeTasksCount)
                        activeSubagentsCount > 0 ->
                            "子智能体 %d".loc(activeSubagentsCount)
                        else -> "打开会话概览".loc
                    }
                    Box {
                        Box(
                            modifier = Modifier
                                .heightIn(min = 40.dp)
                                .widthIn(min = 40.dp)
                                .padding(end = if (showCompactTopBarBadge) 4.dp else 0.dp)
                                .animateContentSize()
                                .onGloballyPositioned { coords ->
                                    val rect = coords.boundsInRoot()
                                    if (rect.width > 0f && (kotlin.math.abs(toolsButtonBoundsInRoot.left - rect.left) > 1f || kotlin.math.abs(toolsButtonBoundsInRoot.top - rect.top) > 1f)) {
                                        toolsButtonBoundsInRoot = rect
                                    }
                                }
                                .clip(CircleShape)
                                .combinedClickable(
                                    onClick = {
                                        showToolsPermissionTip = false
                                        haptic.light()
                                        if (useFloatingOverviewHub) {
                                            dismissKeyboard()
                                            isOverviewHubExpanded = !isOverviewHubExpanded
                                        } else {
                                            showMcpSkillsSheet = true
                                        }
                                    },
                                    onLongClick = {
                                        showToolsPermissionTip = false
                                        com.antigravity.mobile.data.service.DiscoveryTooltipManager.markChatToolsPermissionTipSeen(context)
                                        haptic.medium()
                                        showPermissionMenu = true
                                    }
                                ),
                            contentAlignment = Alignment.Center
                        ) {
                            if (useFloatingOverviewHub) {
                                val isSessionTurbo = uiState.effectiveConversationPermissionMode == "turbo"
                                val hasLiveHubActivity = totalActiveTasksAndSubs > 0 ||
                                    uiState.swarmBrief?.active == true
                                if (showCompactTopBarBadge) {
                                    val pulseTransition = rememberInfiniteTransition(label = "topBarTaskBadgeDot")
                                    val dotAlpha by pulseTransition.animateFloat(
                                        initialValue = 0.42f,
                                        targetValue = 1.0f,
                                        animationSpec = infiniteRepeatable(
                                            animation = tween(900, easing = FastOutSlowInEasing),
                                            repeatMode = RepeatMode.Reverse
                                        ),
                                        label = "topBarTaskBadgeDotAlpha"
                                    )
                                    val badgeTint = if (isSessionTurbo) colors.accentOrange else colors.accentGreen
                                    val badgeContentColor = if (isSessionTurbo) colors.accentOrange else colors.textPrimary
                                    com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.15f) {
                                        Row(
                                            modifier = Modifier
                                                .height(28.dp)
                                                .clip(CircleShape)
                                                .background(badgeTint.copy(alpha = if (isSessionTurbo) 0.14f else 0.13f))
                                                .border(
                                                    width = 0.8.dp,
                                                    color = badgeTint.copy(alpha = if (isSessionTurbo) 0.44f else 0.36f),
                                                    shape = CircleShape
                                                )
                                                .padding(horizontal = 8.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.5.dp)
                                                    .alpha(dotAlpha)
                                                    .clip(CircleShape)
                                                    .background(colors.accentGreen)
                                            )
                                            Icon(
                                                imageVector = if (activeTasksCount > 0) Icons.Default.Terminal else Icons.Default.Hub,
                                                contentDescription = topBarBadgeDescription,
                                                tint = badgeContentColor,
                                                modifier = Modifier.size(13.dp)
                                            )
                                            Text(
                                                text = totalActiveTasksAndSubs.toString(),
                                                color = badgeContentColor,
                                                fontSize = 11.5.sp,
                                                fontWeight = FontWeight.Bold,
                                                maxLines = 1,
                                                softWrap = false,
                                                style = TextStyle(fontFeatureSettings = "tnum")
                                            )
                                        }
                                    }
                                } else {
                                    Box(
                                        modifier = Modifier.size(28.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = if (isSessionTurbo && !isOverviewHubExpanded) Icons.Default.Bolt else Icons.AutoMirrored.Filled.ViewSidebar,
                                            contentDescription = "打开会话概览".loc,
                                            tint = when {
                                                isOverviewHubExpanded -> colors.accentIndigo
                                                isSessionTurbo -> colors.accentOrange
                                                else -> colors.textPrimary
                                            },
                                            modifier = Modifier.size(20.dp)
                                        )
                                        if (hasLiveHubActivity && !isOverviewHubExpanded) {
                                            Box(
                                                modifier = Modifier
                                                    .align(Alignment.TopEnd)
                                                    .offset(x = 1.dp, y = 1.dp)
                                                    .size(8.dp)
                                                    .clip(CircleShape)
                                                    .background(colors.accentGreen)
                                                    .border(1.4.dp, colors.background, CircleShape)
                                            )
                                        }
                                    }
                                }
                            } else if (hasAnyBgTasks) {
                                com.antigravity.mobile.ui.theme.ProvideCappedFontScale(1.05f) {
                                    Box(
                                        modifier = Modifier
                                            .size(26.dp)
                                            .clip(RoundedCornerShape(6.dp))
                                            .border(1.5.dp, colors.accentBlue, RoundedCornerShape(6.dp)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        androidx.compose.runtime.CompositionLocalProvider(
                                            androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr
                                        ) {
                                            Text(
                                                text = ">_",
                                                fontSize = 11.sp,
                                                lineHeight = 12.sp,
                                                fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace,
                                                fontWeight = FontWeight.Bold,
                                                color = colors.accentBlue,
                                                maxLines = 1,
                                                softWrap = false,
                                                style = TextStyle(platformStyle = androidx.compose.ui.text.PlatformTextStyle(includeFontPadding = false))
                                            )
                                        }
                                    }
                                }
                            } else {
                                val isSessionTurbo = uiState.effectiveConversationPermissionMode == "turbo"
                                Icon(
                                    imageVector = if (isSessionTurbo) Icons.Default.Bolt else Icons.Default.Build,
                                    contentDescription = "MCP 工具与技能看板".loc,
                                    tint = if (isSessionTurbo) colors.accentOrange else colors.accentBlue
                                )
                            }
                        }

                        if (showToolsPermissionTip &&
                            toolsButtonBoundsInRoot.width > 0f &&
                            !showPermissionMenu &&
                            !showAttachmentSheet &&
                            !isOverviewHubExpanded &&
                            !isInputExpanded
                        ) {
                            com.antigravity.mobile.ui.components.DiscoveryTooltipBubble(
                                anchorBoundsInRoot = toolsButtonBoundsInRoot,
                                icon = Icons.Default.Shield,
                                text = "长按可快切 Agent 权限".loc,
                                arrowEdge = com.antigravity.mobile.ui.components.TooltipArrowEdge.TOP,
                                onDismiss = { showToolsPermissionTip = false }
                            )
                        }

                        DropdownMenu(
                            expanded = showPermissionMenu,
                            onDismissRequest = { showPermissionMenu = false },
                            containerColor = colors.surface
                        ) {
                            DropdownMenuItem(
                                text = { Text("旁路提问".loc) },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                                        contentDescription = "旁路提问".loc,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(18.dp)
                                    )
                                },
                                onClick = {
                                    showPermissionMenu = false
            pendingTurboModeConfirm = false
                                    btwAnchorStepIndex = null
                                    btwAnchorPreview = null
                                    btwSelectedQuote = null
                                    showBtwSheet = true
                                }
                            )
                            val effectiveCascadeId = uiState.cascadeId.ifBlank { cascadeId }.trim()
                            val isCopyableSession = effectiveCascadeId.isNotEmpty() &&
                                !effectiveCascadeId.startsWith("local_draft_") &&
                                !effectiveCascadeId.startsWith("draft_")
                            if (isCopyableSession) {
                                DropdownMenuItem(
                                    text = { Text("复制会话 ID".loc) },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.ContentCopy,
                                            contentDescription = "复制会话 ID".loc,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Conversation ID", effectiveCascadeId))
                                        haptic.light()
                                        phase3Notice = "已复制会话 ID".loc
                                    }
                                )
                            }
                            if (useFloatingOverviewHub) {
                                DropdownMenuItem(
                                    text = { Text("打开插件与任务中心".loc) },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = Icons.Default.Extension,
                                            contentDescription = "打开插件与任务中心".loc,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    },
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        isOverviewHubExpanded = false
                                        showMcpSkillsSheet = true
                                    }
                                )
                            }
                            HorizontalDivider(color = colors.border.copy(alpha = 0.4f))
                            val curSessionMode = uiState.effectiveConversationPermissionMode
                            val hasSessionOverride = uiState.isConversationPermissionOverridden
                            DropdownMenuItem(
                                text = {
                                    val suffix = if (uiState.isRunning) " · 下轮生效".loc else ""
                                    Text(
                                        text = "当前对话审核模式".loc + suffix,
                                        fontSize = 11.5.sp,
                                        color = if (uiState.isRunning) colors.accentOrange else colors.textMuted,
                                        fontWeight = FontWeight.Medium
                                    )
                                },
                                enabled = false,
                                onClick = {}
                            )
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = "跟随全局默认 (%s)".loc(
                                            com.antigravity.mobile.data.model.PermissionStateResponse.compactLabel(
                                                uiState.permissionState.effectiveGlobalMode
                                            )
                                        ),
                                        fontWeight = if (!hasSessionOverride) FontWeight.SemiBold else FontWeight.Normal,
                                        color = colors.textPrimary
                                    )
                                },
                                trailingIcon = if (!hasSessionOverride) {
                                    {
                                        Icon(
                                            imageVector = Icons.Default.Check,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                } else null,
                                onClick = {
                                    showPermissionMenu = false
                                    pendingTurboModeConfirm = false
                                    viewModel.setConversationPermissionMode("inherit") { msg -> phase3Notice = msg }
                                }
                            )
                            val normalizedSessionMode = if (curSessionMode == "default") "strict" else curSessionMode
                            listOf(
                                "strict" to "请求审批 (沙箱)".loc,
                                "auto" to "智能自动 (沙箱)".loc,
                                "turbo" to "全自动 (无沙箱)".loc
                            ).forEach { (mode, label) ->
                                val selected = hasSessionOverride && normalizedSessionMode == mode
                                val selectedTint = when (mode) {
                                    "strict" -> colors.accentIndigo
                                    "turbo" -> colors.accentOrange
                                    else -> colors.accentIndigo
                                }
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = label,
                                            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                            color = if (selected && mode == "turbo") colors.accentOrange else colors.textPrimary
                                        )
                                    },
                                    trailingIcon = if (selected) {
                                        {
                                            Icon(
                                                imageVector = Icons.Default.Check,
                                                contentDescription = null,
                                                tint = selectedTint,
                                                modifier = Modifier.size(16.dp)
                                            )
                                        }
                                    } else null,
                                    onClick = {
                                        showPermissionMenu = false
                                        pendingTurboModeConfirm = false
                                        if (mode == "turbo" && !(hasSessionOverride && normalizedSessionMode == "turbo")) {
                                            pendingTurboModeConfirm = true
                                        } else {
                                            viewModel.setConversationPermissionMode(mode) { msg -> phase3Notice = msg }
                                        }
                                    }
                                )
                            }
                        }
                    }
                    }
                }
            }
        },
        containerColor = colors.background
    ) { padding ->
        val density = LocalDensity.current
        var chatScaffoldBodyHeight by remember { mutableStateOf<Dp?>(null) }
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .consumeWindowInsets(padding)
                .imePadding()
                .onSizeChanged { size ->
                    if (size.height > 0) {
                        val nextHeight = with(density) { size.height.toDp() }
                        if (chatScaffoldBodyHeight != nextHeight) {
                            chatScaffoldBodyHeight = nextHeight
                        }
                    }
                }
        ) {
            val swarm = uiState.swarmBrief
            if (swarm != null && swarm.active) {
                SwarmBanner(
                    brief = swarm,
                    onClick = { showSwarmSheet = true },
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
                                    }
                                    try {
                                        focusRequester.requestFocus()
                                        keyboardController?.show()
                                    } catch (_: Exception) {}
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
                                        try {
                                            focusRequester.requestFocus()
                                            keyboardController?.show()
                                        } catch (_: Exception) {}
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
                                        try {
                                            focusRequester.requestFocus()
                                            keyboardController?.show()
                                        } catch (_: Exception) {}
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
                            ChatEmptyStateView(title = uiState.title)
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
                                    val msgIdx = branchOnlyMessages.indexOfFirst {
                                        it.stableRenderKey == anchorKey || it.id == anchorKey
                                    }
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
                                    items(
                                        sharedPrefixMessages,
                                        key = { "shared_${if (it.id.isNotBlank()) it.id else "${it.timestamp}_${it.role}_${it.stepIndex ?: 0}"}" },
                                        contentType = { msg ->
                                            when {
                                                msg.isUser -> "msg_user"
                                                msg.isAgent -> "msg_agent"
                                                else -> "msg_${msg.type}"
                                            }
                                        }
                                    ) { sharedMsg ->
                                        val sharedTS = sharedTSMap[sharedMsg.id]
                                        Column(modifier = Modifier.fillMaxWidth().alpha(0.82f)) {
                                            sharedTS?.divider?.let { divText ->
                                                MessageTimeDividerPill(text = divText)
                                            }
                                            MessageTimestampSwipeRow(
                                                revealPxProvider = { tsRevealPxState.floatValue },
                                                maxRevealPx = tsMaxRevealPx,
                                                timeText = sharedTS?.railTime,
                                                durationText = sharedTS?.railDuration
                                            ) {
                                                MessageBubble(
                                                    message = sharedMsg,
                                                    isActiveToolBatch = false,
                                                    isActivePlan = false,
                                                    isScheduledTaskPrompt = uiState.isScheduledTaskPromptMessage(sharedMsg),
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
                                                    onCompactClick = stableOnCompactClick,
                                                    onStartNewSessionClick = onStartNewSession,
                                                    onUndoClick = null,
                                                    onExportMarkdownClick = stableOnExportMarkdownClick,
                                                    shareContextProvider = stableShareContextProvider
                                                )
                                            }
                                        }
                                    }
                                    item(key = "branch_fork_divider", contentType = "branch_fork_divider") {
                                        BranchForkDivider(onCollapse = { showSharedBranchContext = false })
                                    }
                                }

                                val subagentGroupByHeadId = renderedLayout.subagentGroupByHeadId
                                val displayBranchMessages = renderedLayout.displayBranchMessages

                                items(
                                    displayBranchMessages,
                                    key = { it.stableRenderKey },
                                    contentType = { rawMsg ->
                                        when {
                                            subagentGroupByHeadId.containsKey(rawMsg.id) -> "subagent_group"
                                            rawMsg.isUser -> "msg_user"
                                            rawMsg.isAgent -> "msg_agent"
                                            else -> "msg_${rawMsg.type}"
                                        }
                                    }
                                ) { rawMsg ->
                                    val groupedSubagents = subagentGroupByHeadId[rawMsg.id]
                                    if (groupedSubagents != null) {
                                        MessageTimestampSwipeRow(
                                            revealPxProvider = { tsRevealPxState.floatValue },
                                            maxRevealPx = tsMaxRevealPx,
                                            timeText = null,
                                            durationText = null
                                        ) {
                                            SubagentGroupInlineCard(
                                                items = groupedSubagents,
                                                onClick = openSubagent
                                            )
                                        }
                                        return@items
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
                                        tsInfo?.divider?.let { divText ->
                                            MessageTimeDividerPill(text = divText)
                                        }
                                        MessageTimestampSwipeRow(
                                            revealPxProvider = { tsRevealPxState.floatValue },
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
                                                onCompactClick = stableOnCompactClick,
                                                onStartNewSessionClick = onStartNewSession,
                                                onUndoClick = stableOnUndoClick,
                                                onExportMarkdownClick = stableOnExportMarkdownClick,
                                                shareContextProvider = stableShareContextProvider
                                            )
                                        }
                                        if (attachedSides.isNotEmpty()) {
                                            MessageTimestampSwipeRow(
                                                revealPxProvider = { tsRevealPxState.floatValue },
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
                                            revealPxProvider = { tsRevealPxState.floatValue },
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
                androidx.compose.animation.AnimatedVisibility(
                    visible = uiState.messages.isNotEmpty() && !hideGenericSyncForSend && (uiState.isSyncingLive || uiState.syncFailureWhileCached != null || uiState.showJustSyncedPill),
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
                            if (slashQuery != null) viewModel.ensureSlashCommands()
                        }
                        if (slashQuery != null && !uiState.showMentionPicker && !isInputExpanded) {
                            SlashCommandPicker(
                                commands = com.antigravity.mobile.data.model.SlashCommandFilter.filter(uiState.slashCommands, slashQuery),
                                selectedNames = uiState.selectedSlashCommands.map { it.name }.toSet(),
                                isLoading = uiState.isLoadingSlashCommands,
                                onSelect = {
                                    composerState.isSlashPickerDismissed = false
                                    val cursorForStrip = activeSlashMatch.endIndex
                                    if (it.name.equals("workflow", ignoreCase = true)) {
                                        val nextCursor = viewModel.stripTrailingSlashQuery(cursorForStrip)
                                        composerState.pendingSlashCursor = nextCursor
                                        showWorkflowTemplateSheet = true
                                    } else {
                                        com.antigravity.mobile.ui.components.SlashUsageLocalStore.record(context, it.name)
                                        val nextCursor = viewModel.selectSlashCommand(it, cursorForStrip)
                                        composerState.pendingSlashCursor = nextCursor
                                    }
                                },
                                onDismiss = {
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
                val isStepperVisible by remember {
                    derivedStateOf {
                        !latestStepperNearBottom && (
                            (latestInputFocused && !latestMessagesEmpty) ||
                                animatedStepperAlphaState.value > 0.01f
                            )
                    }
                }
                if (isStepperVisible) {
                    val canJumpTop by remember {
                        derivedStateOf {
                            currentTurnIndex > 1 ||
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
                if (uiState.showMentionPicker && !isInputExpanded) {
                    ContextMentionPicker(
                        candidates = uiState.mentionCandidates,
                        selectedItems = uiState.selectedContextItems,
                        query = uiState.mentionQuery,
                        isLoading = uiState.isLoadingMentions,
                        maxHeight = floatingPopupMaxHeight,
                        onQueryChange = { viewModel.searchContextMentions(it) },
                        onSelect = { item ->
                            val curInput = viewModel.inputText.value
                            val fv = composerState.fieldValue
                            val cursor = if (fv.selection.collapsed) fv.selection.start else curInput.length
                            val (stripped, nextCursor) = com.antigravity.mobile.data.model.SlashCommandFilter.stripActiveAtMention(curInput, cursor)
                            if (stripped != curInput) {
                                composerState.pendingSlashCursor = nextCursor
                                viewModel.onInputTextChanged(stripped)
                            }
                            viewModel.addContextMention(item)
                        },
                        onDismiss = { viewModel.closeMentionPicker(userDismissed = true) },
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
                        isSwarmActive = uiState.swarmBrief?.active == true,
                        swarmWorkingCount = uiState.swarmBrief?.workingCount ?: 0,
                        swarmTotalCount = uiState.swarmBrief?.totalMembers ?: 0,
                        permissionCompactLabel = uiState.conversationPermissionCompactLabel,
                        effectivePermissionMode = uiState.effectiveConversationPermissionMode,
                        isPermissionOverridden = uiState.isConversationPermissionOverridden,
                        globalPermissionMode = uiState.permissionState.effectiveGlobalMode,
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
                                pendingTurboModeConfirm = true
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
                        val bannerReserve = if (uiState.swarmBrief?.active == true) 52.dp else 0.dp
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
                            QuickActionChips(
                                activeModel = uiState.activeModel,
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
                                onSelectSuggestion = { chosen ->
                                    viewModel.dismissPredictedSuggestion(chosen)
                                    viewModel.onInputTextChanged(chosen)
                                    focusRequester.requestFocus()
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
                                                contentDescription = "Attachment preview",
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
                                                contentDescription = "Attachment preview",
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
                                                contentDescription = "Remove image",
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

                        // Active dictation status bar (hold-to-talk / slide-up cancel / tap-to-dictate)
                        if (isDictating) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(
                                        colors.accentRed.copy(alpha = if (isDictationCancelling) 0.16f else 0.10f)
                                    )
                                    .padding(horizontal = 12.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                if (isDictationCancelling) {
                                    Icon(
                                        imageVector = Icons.Default.Close,
                                        contentDescription = null,
                                        tint = colors.accentRed,
                                        modifier = Modifier.size(14.dp)
                                    )
                                } else {
                                    Box(
                                        modifier = Modifier
                                            .size(8.dp)
                                            .clip(CircleShape)
                                            .background(colors.accentRed)
                                    )
                                }
                                Text(
                                    text = when {
                                        isDictationCancelling -> "松手取消本次语音".loc
                                        isDictationHoldActive -> "正在转文字，松手完成 · 上滑取消".loc
                                        else -> "按住流式听写中，松开结束...".loc
                                    },
                                    color = if (isDictationCancelling) colors.accentRed else colors.textPrimary,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    modifier = Modifier.weight(1f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                if (!isDictationCancelling) {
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

                        // Input Field & iOS Circular Action Button (1:1 iOS Alignment & Style)
                        // Isolated in ChatScopedBoundary so typing recomposes only the input bar, never LazyColumn/MessageBubble.
                        ChatScopedBoundary {
                            val inputText by viewModel.inputText.collectAsStateWithLifecycle()
                            val inputFieldValue = composerState.fieldValue
                            var isInputBoxHoldingLocal by remember { mutableStateOf(false) }
                            var inlineInputLineCount by remember(cascadeId) { mutableStateOf(1) }
                            val holdDensity = LocalDensity.current
                            val cancelDragThresholdPx = with(holdDensity) { 44.dp.toPx() }
                            val slopMoveThresholdPx = with(holdDensity) { 16.dp.toPx() }
                            val isHoldVoiceReady = !isInputFocused && inputText.isEmpty() && enableVoiceMode && !isInVoiceCall
                            val isHoldingInputBox = isInputBoxHoldingLocal || (isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INPUT_BOX)
                            val showInlineMic = enableVoiceMode && !isInVoiceCall && !isHoldingInputBox && (isInputFocused || inputText.isNotEmpty() || dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC)
                            val isInlineMicActive = isDictating && dictationTriggerSource == com.antigravity.mobile.ui.util.DictationTriggerSource.INLINE_MIC
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp),
                                verticalAlignment = Alignment.Bottom,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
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
                                                                        focusRequester.requestFocus()
                                                                        keyboardController?.show()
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
                                                        .clickable {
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
                                                        contentDescription = "语音输入".loc,
                                                        tint = if (isInlineMicActive) Color.White else colors.textSecondary,
                                                        modifier = Modifier.size(if (isInlineMicActive) 16.dp else 18.dp)
                                                    )
                                                }
                                            }
                                        }
                                    }
                                )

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
                                                .clickable {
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
                                                .clickable {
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
                                        // Send button: 44.dp circle, Apple Indigo with white up arrow
                                        val isEnabled = hasSendableDraft && !hasUnuploadedFiles
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .shadow(
                                                    elevation = if (isEnabled) 3.dp else 0.dp,
                                                    shape = CircleShape,
                                                    ambientColor = Color.Black.copy(alpha = 0.05f),
                                                    spotColor = colors.accentIndigo.copy(alpha = 0.35f)
                                                )
                                                .clip(CircleShape)
                                                .background(if (isEnabled) colors.accentIndigo else colors.surfaceVariant)
                                                .then(
                                                    if (!isEnabled) Modifier.border(0.8.dp, colors.border, CircleShape)
                                                    else Modifier
                                                )
                                                .clickable(enabled = isEnabled) {
                                                    dismissKeyboard()
                                                    val performSend: (String) -> Unit = { effectiveText ->
                                                        val trimmedSend = effectiveText.trim()
                                                        val slashCmds = uiState.selectedSlashCommands
                                                        val isSlashBtw = slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)
                                                        val parsedTypedBtw = if (slashCmds.isEmpty()) com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(trimmedSend) else null
                                                        if (isSlashBtw || parsedTypedBtw != null) {
                                                            val q = if (isSlashBtw) trimmedSend else (parsedTypedBtw ?: "")
                                                            val hasExtras = uiState.selectedImages.isNotEmpty() || uiState.selectedFiles.isNotEmpty() || uiState.selectedContextItems.isNotEmpty()
                                                            val cid = uiState.cascadeId
                                                            val isDraftCid = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
                                                            if (!viewModel.checkFilesReadyForBtw()) {
                                                                // attachmentNotice already updated; keep draft intact
                                                            } else if ((q.isNotEmpty() || hasExtras) && !isDraftCid) {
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
                                                            viewModel.sendCurrentMessage()
                                                        }
                                                    }
                                                    if (isDictating || isDictationFinalizing) {
                                                        coroutineScope.launch {
                                                            val flushed = dictationManager.stopAndFlush()
                                                            val finalDraft = flushed.ifBlank { inputText }
                                                            if (finalDraft != inputText) {
                                                                viewModel.onInputTextChanged(finalDraft)
                                                            }
                                                            performSend(finalDraft)
                                                        }
                                                    } else {
                                                        performSend(inputText)
                                                    }
                                                },
                                            contentAlignment = Alignment.Center
                                        ) {
                                            Icon(
                                                imageVector = Icons.Default.ArrowUpward,
                                                contentDescription = "发送".loc,
                                                tint = if (isEnabled) Color.White else colors.textSecondary.copy(alpha = 0.5f),
                                                modifier = Modifier.size(19.dp)
                                            )
                                        }
                                    }
                                    isActivelyRunning && uiState.isPostSendStopGuarded -> {
                                        // 发送后 0.65s 防误触保护态：防止手指连点把刚发送的任务点成停止
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .clip(CircleShape)
                                                .background(colors.surfaceVariant)
                                                .border(0.8.dp, colors.border.copy(alpha = 0.6f), CircleShape),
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
                                                .clickable {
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
                                        Box(
                                            modifier = Modifier
                                                .size(44.dp)
                                                .clip(CircleShape)
                                                .background(voiceBg)
                                                .border(0.8.dp, voiceBorder, CircleShape)
                                                .combinedClickable(
                                                    onClick = {
                                                        haptic.medium()
                                                        dismissKeyboard()
                                                        if (isDictating) {
                                                            dictationManager.stop()
                                                        } else {
                                                            launchVoiceCall()
                                                        }
                                                    },
                                                    onLongClick = {
                                                        haptic.heavy()
                                                        dismissKeyboard()
                                                        toggleDictation()
                                                    }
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
    }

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

    // MCP 工具与技能看板 / 全局后台任务中心
    if (showMcpSkillsSheet) {
        val hasAnyBgTasks = uiState.runningTasks.isNotEmpty() || uiState.globalBackgroundTasks.isNotEmpty()
        McpSkillsSheet(
            initialTab = mcpSkillsInitialTabOverride ?: if (hasAnyBgTasks) McpSkillsTab.TASKS else McpSkillsTab.MCP,
            currentConversationId = uiState.cascadeId,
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

    // "+" attachment panel (camera, recent photos & videos, add file) — classic sheet when Glass Popover is OFF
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
            onPickFiles = { filePickerLauncher.launch(arrayOf("*/*")) }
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
                viewModel.clearError()
                viewModel.retryLoadMessages()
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
                        val sendAll = pendingSendAllMergedConfirm
                        val item = queuedItemToSendNow
                        showSendQueuedNowConfirmDialog = false
                        queuedItemToSendNow = null
                        pendingSendAllMergedConfirm = false
                        if (sendAll) {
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

    pendingExternalLink?.let { pending ->
        ExternalLinkActionSheet(
            action = pending,
            onOpenLink = { confirmed ->
                // ExternalLinkActionSheet already triggered haptic.light() on row tap.
                dismissKeyboard()
                val clean = confirmed.url.trim()
                if (isExternalWebUrl(clean) && isSafeExternalHttpUrl(clean)) {
                    if (GitHubPRLinkExtractor.parseUrl(clean) != null) {
                        selectedGitHubPRUrl = clean
                    } else {
                        com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, clean)
                    }
                } else {
                    handleFileOrLinkClick(confirmed.url, confirmed.label ?: confirmed.url)
                }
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
            try {
                expandedFocusRequester.requestFocus()
                keyboardController?.show()
            } catch (_: Exception) {}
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
            try {
                expandedFocusRequester.requestFocus()
                keyboardController?.show()
            } catch (_: Exception) {}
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
                                                    contentDescription = "Attachment preview",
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
                                                    contentDescription = "Attachment preview",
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
                                                    contentDescription = "Remove image",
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
                                Box(
                                    modifier = Modifier
                                        .size(36.dp)
                                        .clip(CircleShape)
                                        .background(if (overlaySendEnabled) colors.accentIndigo else colors.surfaceVariant)
                                        .clickable(enabled = overlaySendEnabled) {
                                            haptic.light()
                                            dismissKeyboard()
                                            isInputExpanded = false
                                            val trimmedSend = inputText.trim()
                                            val slashCmds = uiState.selectedSlashCommands
                                            val isSlashBtw = slashCmds.size == 1 && slashCmds[0].name.equals("btw", ignoreCase = true)
                                            val parsedTypedBtw = if (slashCmds.isEmpty()) com.antigravity.mobile.data.model.SlashCommandFilter.parseTypedBtw(trimmedSend) else null
                                            if (isSlashBtw || parsedTypedBtw != null) {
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
                                                viewModel.sendCurrentMessage()
                                            }
                                        },
                                    contentAlignment = Alignment.Center
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.ArrowUpward,
                                        contentDescription = "发送".loc,
                                        tint = if (overlaySendEnabled) Color.White else colors.textSecondary.copy(alpha = 0.5f),
                                        modifier = Modifier.size(17.dp)
                                    )
                                }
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
        }
    )
    }
    }
}

@Composable
private fun ChatLoadingStateView(
    progressPercent: Int = 0,
    stageLabel: String = "",
    stepDetail: String = ""
) {
    val colors = AntigravityTheme.colors
    val animatedProgress by animateFloatAsState(
        targetValue = (progressPercent.coerceIn(0, 100) / 100f),
        animationSpec = tween(durationMillis = 220),
        label = "chatLoadingProgress"
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 36.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        if (progressPercent > 0) {
            LinearProgressIndicator(
                progress = { animatedProgress },
                modifier = Modifier
                    .width(200.dp)
                    .height(5.dp)
                    .clip(CircleShape),
                color = colors.accentIndigo,
                trackColor = colors.border.copy(alpha = 0.55f)
            )
            Spacer(modifier = Modifier.height(12.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = stageLabel.ifBlank { "正在同步会话历史与步骤...".loc },
                    color = colors.textSecondary,
                    fontSize = 13.5.sp,
                    textAlign = TextAlign.Center
                )
                Text(
                    text = "$progressPercent%",
                    color = colors.accentIndigo,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }
            if (stepDetail.isNotBlank()) {
                Spacer(modifier = Modifier.height(4.dp))
                Text(
                    text = stepDetail,
                    color = colors.textMuted,
                    fontSize = 11.5.sp
                )
            }
        } else {
            CircularProgressIndicator(
                color = colors.accentIndigo,
                strokeWidth = 3.dp,
                modifier = Modifier.size(34.dp)
            )

            Spacer(modifier = Modifier.height(14.dp))

            Text(
                text = stageLabel.ifBlank { "正在同步会话历史与步骤...".loc },
                color = colors.textSecondary,
                fontSize = 13.5.sp,
                textAlign = TextAlign.Center
            )
        }
    }
}

@Composable
private fun ChatErrorStateView(
    errorMessage: String,
    onRetry: () -> Unit,
    onStartNewSession: (() -> Unit)? = null,
    onRunLinkProbe: (suspend () -> List<com.antigravity.mobile.data.service.DiagnosticHopResult>)? = null,
    onProbeUpstreamLaunch: (suspend () -> com.antigravity.mobile.data.service.UpstreamLaunchCapability)? = null,
    onLaunchUpstream: (suspend (targetHint: String?, onStatusUpdate: (String) -> Unit) -> com.antigravity.mobile.data.service.UpstreamLaunchOutcome)? = null
) {
    ErrorDiagnosticStateView(
        rawError = errorMessage,
        actionContext = "loadMessages",
        onRetry = onRetry,
        onStartNewSession = onStartNewSession,
        onRunLinkProbe = onRunLinkProbe,
        onProbeUpstreamLaunch = onProbeUpstreamLaunch,
        onLaunchUpstream = onLaunchUpstream
    )
}

@Composable
private fun ChatEmptyStateView(title: String) {
    val colors = AntigravityTheme.colors

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Box(
            modifier = Modifier
                .size(58.dp)
                .clip(CircleShape)
                .background(colors.accentIndigo.copy(alpha = 0.12f)),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.AutoAwesome,
                contentDescription = "Sparkles",
                tint = colors.accentIndigo,
                modifier = Modifier.size(26.dp)
            )
        }

        Spacer(modifier = Modifier.height(16.dp))

        Text(
            text = title,
            color = colors.textPrimary,
            fontSize = 17.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        Spacer(modifier = Modifier.height(6.dp))

        Text(
            text = if (title == "新对话".loc) "新对话模式，在下方输入指令开启对话".loc else "已连接工作区，在下方输入指令开启对话".loc,
            color = colors.textSecondary,
            fontSize = 13.sp,
            textAlign = TextAlign.Center
        )
    }
}

@Composable
private fun AgentThinkingBubble(
    focusText: String? = null,
    startedAt: String? = null
) {
    val resolvedFocus = focusText?.trim().orEmpty().ifEmpty { "工作中".loc }
    ActiveFocusToolRow(
        focusText = resolvedFocus,
        startedAt = startedAt,
        isExpandable = false
    )
}

/**
 * 1:1 对齐 Antigravity 桌面端（main.js tuc() 组件）的 3 波形条 + 4 芒星矢量图标
 */
@Composable
fun AntigravityVoiceIcon(
    modifier: Modifier = Modifier,
    tint: Color = Color.White
) {
    androidx.compose.foundation.Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height

        val r1 = CornerRadius(w * 0.04271f, w * 0.04271f)
        // Bar 1
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.21021f, h * 0.35083f),
            size = Size(w * 0.08542f, h * 0.36458f),
            cornerRadius = r1
        )

        // Bar 2
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.41021f, h * 0.25969f),
            size = Size(w * 0.08542f, h * 0.54688f),
            cornerRadius = r1
        )

        // Bar 3
        drawRoundRect(
            color = tint,
            topLeft = Offset(w * 0.61021f, h * 0.41594f),
            size = Size(w * 0.08542f, h * 0.23438f),
            cornerRadius = r1
        )

        // Sparkle 4-point star
        val star = Path().apply {
            moveTo(w * 0.78958f, h * 0.37400f)
            quadraticBezierTo(w * 0.78358f, h * 0.37400f, w * 0.78158f, h * 0.36800f)
            quadraticBezierTo(w * 0.76635f, h * 0.30969f, w * 0.72416f, h * 0.26750f)
            quadraticBezierTo(w * 0.68197f, h * 0.22531f, w * 0.62366f, h * 0.21008f)
            quadraticBezierTo(w * 0.61766f, h * 0.20808f, w * 0.61766f, h * 0.20208f)
            quadraticBezierTo(w * 0.61766f, h * 0.19508f, w * 0.62366f, h * 0.19408f)
            quadraticBezierTo(w * 0.68197f, h * 0.17885f, w * 0.72416f, h * 0.13666f)
            quadraticBezierTo(w * 0.76635f, h * 0.09447f, w * 0.78158f, h * 0.03616f)
            quadraticBezierTo(w * 0.78358f, h * 0.03016f, w * 0.78958f, h * 0.03016f)
            quadraticBezierTo(w * 0.79658f, h * 0.03016f, w * 0.79758f, h * 0.03616f)
            quadraticBezierTo(w * 0.81343f, h * 0.09447f, w * 0.85538f, h * 0.13669f)
            quadraticBezierTo(w * 0.89733f, h * 0.17891f, w * 0.95550f, h * 0.19409f)
            quadraticBezierTo(w * 0.96150f, h * 0.19509f, w * 0.96150f, h * 0.20209f)
            quadraticBezierTo(w * 0.96150f, h * 0.20809f, w * 0.95550f, h * 0.21009f)
            quadraticBezierTo(w * 0.89719f, h * 0.22532f, w * 0.85500f, h * 0.26751f)
            quadraticBezierTo(w * 0.81281f, h * 0.30970f, w * 0.79758f, h * 0.36801f)
            quadraticBezierTo(w * 0.79658f, h * 0.37401f, w * 0.78958f, h * 0.37401f)
            close()
        }
        drawPath(star, tint)
    }
}

private data class MessageTimestampDecoration(
    val divider: String?,
    val prevTimestamp: String?,
    val railTime: String?,
    val railDuration: String?
)

private class TimestampDecorationsMemo {
    private var lastMessages: List<com.antigravity.mobile.data.model.GatewayMessageItem> = emptyList()
    private var lastLocaleKey: String = ""
    private var lastMap: Map<String, MessageTimestampDecoration> = emptyMap()

    fun getOrCompute(
        messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>,
        localeKey: String
    ): Map<String, MessageTimestampDecoration> {
        if (localeKey == lastLocaleKey && hasMatchingTimestampSignature(lastMessages, messages)) {
            return lastMap
        }
        val computed = buildMessageTimestampDecorations(messages)
        lastMessages = messages
        lastLocaleKey = localeKey
        lastMap = computed
        return computed
    }
}

internal fun hasMatchingTimestampSignature(
    a: List<com.antigravity.mobile.data.model.GatewayMessageItem>,
    b: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Boolean {
    if (a === b) return true
    if (a.size != b.size) return false
    for (i in a.indices) {
        val ma = a[i]
        val mb = b[i]
        if (ma === mb) continue
        if (ma.id != mb.id ||
            ma.timestamp != mb.timestamp ||
            ma.durationMs != mb.durationMs ||
            ma.isUser != mb.isUser ||
            ma.isAgent != mb.isAgent
        ) {
            return false
        }
    }
    return true
}

@Composable
private fun rememberTimestampDecorations(
    messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Map<String, MessageTimestampDecoration> {
    val memo = remember { TimestampDecorationsMemo() }
    val localeKey = com.antigravity.mobile.ui.util.L10n.getLanguagePreference() + "|" + java.util.TimeZone.getDefault().id
    return memo.getOrCompute(messages, localeKey)
}

private fun buildMessageTimestampDecorations(
    messages: List<com.antigravity.mobile.data.model.GatewayMessageItem>
): Map<String, MessageTimestampDecoration> {
    if (messages.isEmpty()) return emptyMap()
    val result = HashMap<String, MessageTimestampDecoration>(messages.size)
    val now = java.time.ZonedDateTime.now()
    var prevZoned: java.time.ZonedDateTime? = null
    var prevIso: String? = null
    for (msg in messages) {
        if (!msg.isUser && !msg.isAgent) continue
        val zoned = com.antigravity.mobile.data.model.MessageTimestampFormatter.parseZoned(msg.timestamp)
        val divider = zoned?.let {
            com.antigravity.mobile.data.model.MessageTimestampFormatter.dividerLabel(it, prevZoned, now)
        }
        val railTime = com.antigravity.mobile.data.model.MessageTimestampFormatter.railTimeLabelFromParsed(zoned)
        val railDuration = if (msg.isAgent) {
            com.antigravity.mobile.data.model.MessageTimestampFormatter.durationLabelFromParsed(
                msg.durationMs,
                zoned,
                prevZoned
            )
        } else null
        result[msg.id] = MessageTimestampDecoration(
            divider = divider,
            prevTimestamp = prevIso,
            railTime = railTime,
            railDuration = railDuration
        )
        if (zoned != null) {
            prevZoned = zoned
            prevIso = msg.timestamp
        }
    }
    return result
}

@Composable
private fun MessageTimeDividerPill(text: String) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 14.dp, bottom = 14.dp),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = text,
            fontSize = 12.sp,
            fontWeight = FontWeight.Normal,
            color = colors.textSecondary.copy(alpha = 0.82f),
            style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
        )
    }
}

/**
 * Pure-GPU left-swipe timestamp reveal wrapper: reads [revealPxProvider] ONLY inside `graphicsLayer`,
 * keeping 120Hz drags and spring returns completely free of Compose recomposition.
 * Always translates [content] (including Todolist StepPlan cards, tool batches, subagents, workflows,
 * and thinking indicators) so the entire conversation stream moves cohesively; renders the compact
 * trailing timestamp rail only when [timeText] is present.
 */
@Composable
private fun MessageTimestampSwipeRow(
    revealPxProvider: () -> Float,
    maxRevealPx: Float,
    offsetFactor: Float = 1f,
    timeText: String?,
    durationText: String?,
    content: @Composable () -> Unit
) {
    // Keep a single stable outer+inner Box topology whether timeText is present or not,
    // so late-arriving timestamps on optimistic/streaming messages never dispose MessageBubble state.
    val tsDirSign = if (androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl) -1f else 1f
    Box(modifier = Modifier.fillMaxWidth()) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    translationX = -tsDirSign * revealPxProvider() * offsetFactor
                }
        ) {
            content()
        }
        if (!timeText.isNullOrBlank()) {
            val colors = AntigravityTheme.colors
            val density = LocalDensity.current
            val slideInPx = remember(density) { with(density) { 14.dp.toPx() } }
            val railEdgeShiftPx = remember(density) { with(density) { 6.dp.toPx() } }
            val fadeStartPx = remember(density) { with(density) { 8.dp.toPx() } }
            val fadeSpanPx = remember(density, maxRevealPx) { (maxRevealPx - fadeStartPx - with(density) { 10.dp.toPx() }).coerceAtLeast(1f) }
            val railFontScaleFactor = if (density.fontScale > 1.15f) 1.15f / density.fontScale else 1f
            Column(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(bottom = 8.dp)
                    .width(56.dp)
                    .graphicsLayer {
                        val drag = revealPxProvider()
                        val progress = ((drag - fadeStartPx) / fadeSpanPx).coerceIn(0f, 1f)
                        alpha = progress
                        translationX = tsDirSign * (railEdgeShiftPx + (1f - progress) * slideInPx)
                    },
                horizontalAlignment = Alignment.End
            ) {
                Text(
                    text = timeText,
                    fontSize = (10.5f * railFontScaleFactor).sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.textSecondary,
                    maxLines = 1,
                    softWrap = false,
                    overflow = TextOverflow.Ellipsis,
                    style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                )
                if (!durationText.isNullOrBlank()) {
                    Text(
                        text = durationText,
                        fontSize = (9.5f * railFontScaleFactor).sp,
                        color = colors.textSecondary.copy(alpha = 0.78f),
                        maxLines = 1,
                        softWrap = false,
                        overflow = TextOverflow.Ellipsis,
                        style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                    )
                }
            }
        }
    }
}

/**
 * Stable state holder isolating composer text/cursor/slash-command state from [ChatScreen] root so
 * per-keystroke updates never invalidate the message list, layout builders, or visible bubbles.
 */
@Stable
private class ChatComposerState(initialText: String) {
    var fieldValue by mutableStateOf(TextFieldValue(initialText))
    var pendingSlashCursor by mutableStateOf<Int?>(null)
    var pendingSelectFirstPlaceholder by mutableStateOf(false)
    var pendingPlaceholderSearchStart by mutableIntStateOf(0)
    var isSlashPickerDismissed by mutableStateOf(false)
    var activeSlashMatch by mutableStateOf<com.antigravity.mobile.data.model.SlashQueryMatch?>(null)
}

/**
 * Non-inline restartable recomposition boundary used to isolate narrow state slices (composer
 * text, draft conflicts, voice narration ticks, slash picker) from [ChatScreen] root.
 */
@Composable
private fun ChatScopedBoundary(content: @Composable () -> Unit) {
    content()
}

@Composable
private fun ChatDraftConflictBannerSlot(
    viewModel: ChatViewModel
) {
    val activeDraftConflict by viewModel.activeDraftConflict.collectAsStateWithLifecycle()
    activeDraftConflict?.let { conflict ->
        DraftConflictBanner(
            conflict = conflict,
            onUseRemote = { viewModel.resolveDraftConflictUseRemote() },
            onKeepLocal = { viewModel.resolveDraftConflictKeepLocal() },
            onMergeBoth = { viewModel.resolveDraftConflictMergeBoth() }
        )
    }
}

@Composable
private fun ChatComposerStateSync(
    viewModel: ChatViewModel,
    composerState: ChatComposerState,
    compat: com.antigravity.mobile.data.model.GatewayCompat,
    showMentionPicker: Boolean,
    focusRequester: FocusRequester,
    keyboardController: androidx.compose.ui.platform.SoftwareKeyboardController?
) {
    val inputText by viewModel.inputText.collectAsStateWithLifecycle()
    val fieldValue = composerState.fieldValue
    val pendingSelect = composerState.pendingSelectFirstPlaceholder

    LaunchedEffect(inputText) {
        val latestModelText = viewModel.inputText.value
        if (composerState.fieldValue.text != latestModelText) {
            val targetCursor = (composerState.pendingSlashCursor ?: latestModelText.length).coerceIn(0, latestModelText.length)
            composerState.pendingSlashCursor = null
            composerState.fieldValue = TextFieldValue(
                text = latestModelText,
                selection = TextRange(targetCursor)
            )
        }
    }

    LaunchedEffect(pendingSelect, inputText) {
        if (composerState.pendingSelectFirstPlaceholder) {
            composerState.pendingSelectFirstPlaceholder = false
            val searchStart = composerState.pendingPlaceholderSearchStart.coerceIn(0, inputText.length)
            composerState.pendingPlaceholderSearchStart = 0
            val firstMatch = BracketPlaceholderRegex.find(inputText, startIndex = searchStart)
            if (firstMatch != null) {
                kotlinx.coroutines.delay(80)
                composerState.fieldValue = TextFieldValue(
                    text = inputText,
                    selection = TextRange(firstMatch.range.first, firstMatch.range.last + 1)
                )
                focusRequester.requestFocus()
                keyboardController?.show()
            } else {
                composerState.fieldValue = TextFieldValue(
                    text = inputText,
                    selection = TextRange(inputText.length)
                )
                focusRequester.requestFocus()
                keyboardController?.show()
            }
        }
    }

    var previousSlashStartForReset by remember { mutableStateOf<Int?>(null) }
    var previousInputLenForSlash by remember { mutableIntStateOf(inputText.length) }
    val computedSlashMatch = remember(fieldValue, inputText, compat) {
        if (!compat.isAvailable(com.antigravity.mobile.data.model.GatewayFeature.SLASH)) {
            null
        } else if (fieldValue.text == inputText && fieldValue.selection.collapsed && fieldValue.composition == null) {
            com.antigravity.mobile.data.model.SlashCommandFilter.match(
                fieldValue.text,
                fieldValue.selection.start
            )
        } else {
            null
        }
    }
    LaunchedEffect(computedSlashMatch, fieldValue.text, fieldValue.selection.start) {
        if (composerState.activeSlashMatch != computedSlashMatch) {
            composerState.activeSlashMatch = computedSlashMatch
        }
        val len = fieldValue.text.length
        val cursor = fieldValue.selection.start
        val typedSlashAtCursor = len > previousInputLenForSlash &&
            cursor > 0 &&
            cursor <= len &&
            fieldValue.text[cursor - 1] == '/'
        if (computedSlashMatch == null) {
            composerState.isSlashPickerDismissed = false
            previousSlashStartForReset = null
        } else if (typedSlashAtCursor || previousSlashStartForReset != computedSlashMatch.slashIndex) {
            composerState.isSlashPickerDismissed = false
            previousSlashStartForReset = computedSlashMatch.slashIndex
        }
        previousInputLenForSlash = len
    }

    var previousInputLenForMention by remember { mutableIntStateOf(inputText.length) }
    val latestShowMentionPicker by rememberUpdatedState(showMentionPicker)
    LaunchedEffect(fieldValue, inputText) {
        if (fieldValue.text != inputText) return@LaunchedEffect
        val len = fieldValue.text.length
        if (!fieldValue.selection.collapsed) {
            if (latestShowMentionPicker && !viewModel.isMentionPickerManual) {
                viewModel.closeMentionPicker(userDismissed = false)
            }
            previousInputLenForMention = len
            return@LaunchedEffect
        }
        if (fieldValue.composition != null) {
            previousInputLenForMention = len
            return@LaunchedEffect
        }
        val cursor = fieldValue.selection.start
        val query = com.antigravity.mobile.data.model.SlashCommandFilter.atMentionQuery(fieldValue.text, cursor)
        if (query != null) {
            if (query.isEmpty() && len > previousInputLenForMention) {
                viewModel.isMentionPickerDismissedForCurrentAt = false
            }
            if (!viewModel.isMentionPickerDismissedForCurrentAt) {
                if (!latestShowMentionPicker) {
                    viewModel.openMentionPicker(query, manual = false)
                } else if (!viewModel.isMentionPickerManual) {
                    viewModel.searchContextMentions(query)
                }
            }
        } else {
            viewModel.isMentionPickerDismissedForCurrentAt = false
            if (latestShowMentionPicker && !viewModel.isMentionPickerManual) {
                viewModel.closeMentionPicker(userDismissed = false)
            }
        }
        previousInputLenForMention = len
    }
}
