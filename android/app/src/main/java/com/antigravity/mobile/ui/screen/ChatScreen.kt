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

internal val BracketPlaceholderRegex = Regex("\\[[^\\[\\]\\n]+\\]")
internal val LINE_RANGE_SUFFIX_REGEX = Regex(""":l?\d+(?:[:-]l?\d+)?$""")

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
    val preserveScrollOnReturnState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var preserveScrollOnReturn by preserveScrollOnReturnState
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
    val viewportShrinkScrollJobState = remember(cascadeId) { mutableStateOf<Job?>(null) }
    var viewportShrinkScrollJob by viewportShrinkScrollJobState
    val lastImeIncreaseAtMs = remember(cascadeId) { longArrayOf(0L) }
    val programmaticScrollGuard = remember(cascadeId) { ProgrammaticScrollGuard() }
    val isProgrammaticScrolling = programmaticScrollGuard.isActive
    val isInputFocusedState = remember { mutableStateOf(false) }
    var isInputFocused by isInputFocusedState
    val isExpandedInputFocusedState = remember { mutableStateOf(false) }
    var isExpandedInputFocused by isExpandedInputFocusedState
    val isImeVisible = WindowInsets.isImeVisible
    LaunchedEffect(isInputFocused, isExpandedInputFocused) {
        viewModel.onComposerFocusChanged(isInputFocused || isExpandedInputFocused)
    }

    // 对话导轨与章节大纲状态 (Antigravity 2.28.1 对齐)
    val showNavigatorSheetState = remember { mutableStateOf(false) }
    var showNavigatorSheet by showNavigatorSheetState
    val showMcpSkillsSheetState = remember { mutableStateOf(false) }
    var showMcpSkillsSheet by showMcpSkillsSheetState
    val mcpSkillsInitialTabOverrideState = remember { mutableStateOf<McpSkillsTab?>(null) }
    var mcpSkillsInitialTabOverride by mcpSkillsInitialTabOverrideState
    val showSwarmSheetState = remember { mutableStateOf(false) }
    var showSwarmSheet by showSwarmSheetState
    val showContextAuditSheetState = remember { mutableStateOf(false) }
    var showContextAuditSheet by showContextAuditSheetState
    val showErrorTroubleshootSheetState = remember { mutableStateOf(false) }
    var showErrorTroubleshootSheet by showErrorTroubleshootSheetState
    val showSendQueuedNowConfirmDialogState = remember { mutableStateOf(false) }
    var showSendQueuedNowConfirmDialog by showSendQueuedNowConfirmDialogState
    val queuedItemToSendNowState = remember { mutableStateOf<com.antigravity.mobile.data.model.QueuedMessageItem?>(null) }
    var queuedItemToSendNow by queuedItemToSendNowState
    val pendingSendAllMergedConfirmState = remember { mutableStateOf(false) }
    var pendingSendAllMergedConfirm by pendingSendAllMergedConfirmState
    val showWorkflowTemplateSheetState = remember { mutableStateOf(false) }
    var showWorkflowTemplateSheet by showWorkflowTemplateSheetState
    val workflowSheetStartEditingState = remember { mutableStateOf(false) }
    var workflowSheetStartEditing by workflowSheetStartEditingState
    val composerState = remember(cascadeId) { ChatComposerState(viewModel.inputText.value) }
    val modelSlidePickerState = remember { com.antigravity.mobile.ui.components.ModelSlidePickerState() }
    val permissionSlidePickerState = remember { com.antigravity.mobile.ui.components.PermissionSlidePickerState() }
    val workflowSlidePickerState = remember { com.antigravity.mobile.ui.components.WorkflowSlidePickerState() }
    val commitSlidePickerState = remember { com.antigravity.mobile.ui.components.CommitSlidePickerState() }
    val workflowTemplatesState = remember { mutableStateOf(com.antigravity.mobile.ui.components.WorkflowTemplateLocalCache.cachedOrDefaults()) }
    var workflowTemplates by workflowTemplatesState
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
    val isInputExpandedState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var isInputExpanded by isInputExpandedState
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
    val selectedWorkflowSubagentState = remember { mutableStateOf<com.antigravity.mobile.data.model.SubagentItem?>(null) }
    var selectedWorkflowSubagent by selectedWorkflowSubagentState
    val lockedTurnIndexState = remember { mutableStateOf<Int?>(null) }
    var lockedTurnIndex by lockedTurnIndexState
    val jumpingToTurnIndexState = remember { mutableStateOf<Int?>(null) }
    var jumpingToTurnIndex by jumpingToTurnIndexState
    var jumpTransitionDimmed by remember { mutableStateOf(false) }
    val highlightedTurnMessageIdState = remember { mutableStateOf<String?>(null) }
    var highlightedTurnMessageId by highlightedTurnMessageIdState
    val activeTurnJumpJobState = remember { mutableStateOf<kotlinx.coroutines.Job?>(null) }
    var activeTurnJumpJob by activeTurnJumpJobState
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
    val activeVideoPreviewState = remember { mutableStateOf<Pair<String, String>?>(null) }
    var activeVideoPreview by activeVideoPreviewState
    activeVideoPreview?.let { (src, title) ->
        com.antigravity.mobile.ui.components.VideoPreviewDialog(
            source = src,
            title = title,
            onDismiss = { activeVideoPreview = null }
        )
    }

    val shownModelTipThisVisitState = remember(cascadeId) { mutableStateOf(false) }
    var shownModelTipThisVisit by shownModelTipThisVisitState
    val showToolsPermissionTipState = remember(cascadeId) { mutableStateOf(false) }
    var showToolsPermissionTip by showToolsPermissionTipState
    val toolsButtonBoundsInRootState = remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
    var toolsButtonBoundsInRoot by toolsButtonBoundsInRootState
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
    val hasInitiallyAlignedState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var hasInitiallyAligned by hasInitiallyAlignedState
    val hasUserInteractedState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var hasUserInteracted by hasUserInteractedState
    val hasUserManuallyScrolledThisVisitState = remember(cascadeId) { mutableStateOf(false) }
    var hasUserManuallyScrolledThisVisit by hasUserManuallyScrolledThisVisitState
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
    val wasUserScrollingDownState = remember(cascadeId) { mutableStateOf(false) }
    var wasUserScrollingDown by wasUserScrollingDownState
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

    val stepperAlphaTargetState = remember { mutableFloatStateOf(0f) }
    var stepperAlphaTarget by stepperAlphaTargetState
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
    val refreshTriggerTokenState = remember { mutableIntStateOf(0) }
    var refreshTriggerToken by refreshTriggerTokenState



    // "+" panel state, system file picker (SAF), Play-safe Photo Picker, and camera capture
    val showAttachmentSheetState = remember { mutableStateOf(false) }
    var showAttachmentSheet by showAttachmentSheetState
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
    val showVoiceTroubleshootBubbleState = remember { mutableStateOf(false) }
    var showVoiceTroubleshootBubble by showVoiceTroubleshootBubbleState

    val phase3NoticeState = remember { mutableStateOf<String?>(null) }
    var phase3Notice by phase3NoticeState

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
    val isOverviewHubExpandedState = remember(cascadeId) { mutableStateOf(false) }
    var isOverviewHubExpanded by isOverviewHubExpandedState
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
    val rootBoxTopLeftInRootState = remember { mutableStateOf(Offset.Zero) }
    var rootBoxTopLeftInRoot by rootBoxTopLeftInRootState
    val rootBoxSizeState = remember { mutableStateOf(IntSize.Zero) }
    var rootBoxSize by rootBoxSizeState
    val plusButtonOffsetInRootState = remember { mutableStateOf<Offset?>(null) }
    var plusButtonOffsetInRoot by plusButtonOffsetInRootState
    val showStopTaskConfirmDialogState = remember { mutableStateOf(false) }
    var showStopTaskConfirmDialog by showStopTaskConfirmDialogState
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
    val showPermissionMenuState = remember { mutableStateOf(false) }
    var showPermissionMenu by showPermissionMenuState
    val pendingTurboModeConfirmState = remember { mutableStateOf(false) }
    var pendingTurboModeConfirm by pendingTurboModeConfirmState
    val showBtwSheetState = remember { mutableStateOf(false) }
    var showBtwSheet by showBtwSheetState
    val btwAnchorStepIndexState = remember { mutableStateOf<Int?>(null) }
    var btwAnchorStepIndex by btwAnchorStepIndexState
    val btwAnchorPreviewState = remember { mutableStateOf<String?>(null) }
    var btwAnchorPreview by btwAnchorPreviewState
    val btwSelectedQuoteState = remember { mutableStateOf<String?>(null) }
    var btwSelectedQuote by btwSelectedQuoteState
    val pendingForkStepIndexState = remember { mutableStateOf<Int?>(null) }
    var pendingForkStepIndex by pendingForkStepIndexState
    val showSharedBranchContextState = remember(cascadeId) { mutableStateOf(false) }
    var showSharedBranchContext by showSharedBranchContextState
    val showPromoteSideQuestionDialogState = remember(cascadeId) { mutableStateOf(false) }
    var showPromoteSideQuestionDialog by showPromoteSideQuestionDialogState
    val selectedGitHubPRUrlState = remember { mutableStateOf<String?>(null) }
    var selectedGitHubPRUrl by selectedGitHubPRUrlState
    val pendingExternalLinkState = remember(cascadeId, effectiveCascadeId) { mutableStateOf<PendingExternalLinkAction?>(null) }
    var pendingExternalLink by pendingExternalLinkState
    val pendingExternalLinkFromModalState = remember(cascadeId, effectiveCascadeId) { mutableStateOf(false) }
    var pendingExternalLinkFromModal by pendingExternalLinkFromModalState
    val textCopiedHintVisibleState = remember(cascadeId, effectiveCascadeId) { mutableStateOf(false) }
    var textCopiedHintVisible by textCopiedHintVisibleState
    val textCopiedHintMessageState = remember(cascadeId, effectiveCascadeId) { mutableStateOf("") }
    var textCopiedHintMessage by textCopiedHintMessageState
    val textCopiedHintNonceState = remember(cascadeId, effectiveCascadeId) { mutableIntStateOf(0) }
    var textCopiedHintNonce by textCopiedHintNonceState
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

    val hasAutoFocusedForSessionState = remember(cascadeId) { mutableStateOf(false) }
    var hasAutoFocusedForSession by hasAutoFocusedForSessionState
    val initialKeyboardLatchState = remember(cascadeId) { mutableStateOf(effectiveIsNewConversation && initialLaunchAction == null) }
    var initialKeyboardLatch by initialKeyboardLatchState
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

    val uiHost = ChatScreenUiHost(
        cascadeId = cascadeId,
        initialTitle = initialTitle,
        viewModel = viewModel,
        onNavigateBack = onNavigateBack,
        isNewConversation = isNewConversation,
        onOpenSubagent = onOpenSubagent,
        onOpenConversation = onOpenConversation,
        onStartNewSession = onStartNewSession,
        onCreateAutomationWithPrompt = onCreateAutomationWithPrompt,
        onOpenAccountQuota = onOpenAccountQuota,
        onSwitchDraftWorkspace = onSwitchDraftWorkspace,
        onOpenSettings = onOpenSettings,
        onPrefetchTokenHistory = onPrefetchTokenHistory,
        isSplitDetail = isSplitDetail,
        isSidebarVisible = isSidebarVisible,
        onToggleSidebar = onToggleSidebar,
        context = context,
        haptic = haptic,
        focusRequester = focusRequester,
        focusManager = focusManager,
        keyboardController = keyboardController,
        dismissKeyboard = dismissKeyboard,
        compat = compat,
        effectiveCascadeId = effectiveCascadeId,
        isSessionMismatched = isSessionMismatched,
        lastOwnedUiState = lastOwnedUiState,
        uiState = uiState,
        latestIsSessionMismatched = latestIsSessionMismatched,
        handleBackNavigation = handleBackNavigation,
        listState = listState,
        colors = colors,
        isStreamingOrRunning = isStreamingOrRunning,
        lastMsg = lastMsg,
        shouldShowThinkingBubble = shouldShowThinkingBubble,
        activePlanId = activePlanId,
        coroutineScope = coroutineScope,
        lastImeIncreaseAtMs = lastImeIncreaseAtMs,
        programmaticScrollGuard = programmaticScrollGuard,
        isImeVisible = isImeVisible,
        composerState = composerState,
        modelSlidePickerState = modelSlidePickerState,
        permissionSlidePickerState = permissionSlidePickerState,
        workflowSlidePickerState = workflowSlidePickerState,
        commitSlidePickerState = commitSlidePickerState,
        expandedFocusRequester = expandedFocusRequester,
        applyWorkflowTemplate = applyWorkflowTemplate,
        listJumpAlphaState = listJumpAlphaState,
        chatStickyCollapseState = chatStickyCollapseState,
        turns = turns,
        animatedStepperAlphaState = animatedStepperAlphaState,
        latestMessagesEmpty = latestMessagesEmpty,
        latestInputFocused = latestInputFocused,
        latestStepperNearBottom = latestStepperNearBottom,
        userScrollInterruptConnection = userScrollInterruptConnection,
        currentTurnIndex = currentTurnIndex,
        openSubagent = openSubagent,
        openChildConversation = openChildConversation,
        jumpToTurn = ::jumpToTurn,
        handleFloatingCardToggle = ::handleFloatingCardToggle,
        isRefreshing = isRefreshing,
        pullRefreshState = pullRefreshState,
        filePickerLauncher = filePickerLauncher,
        launchGlassVisualMediaPicker = launchGlassVisualMediaPicker,
        launchCamera = launchCamera,
        cameraPermissionLauncher = cameraPermissionLauncher,
        isDocumentScannerSupported = isDocumentScannerSupported,
        launchDocumentScanner = launchDocumentScanner,
        voicePrefs = voicePrefs,
        audioRecorder = audioRecorder,
        isRecordingAudio = isRecordingAudio,
        voiceCall = voiceCall,
        isInVoiceCall = isInVoiceCall,
        enableVoiceMode = enableVoiceMode,
        fontSizeScaleSetting = fontSizeScaleSetting,
        newChatLaunchpadEnabled = newChatLaunchpadEnabled,
        showInputBarPermissionChip = showInputBarPermissionChip,
        confirmBeforeStop = confirmBeforeStop,
        useFloatingOverviewHub = useFloatingOverviewHub,
        showFloatingActivityPill = showFloatingActivityPill,
        useTopBarTaskBadge = useTopBarTaskBadge,
        useGlassAttachmentPopover = useGlassAttachmentPopover,
        useFloatingComposer = useFloatingComposer,
        managedQueueMergeEnabled = managedQueueMergeEnabled,
        isImmediateDeliveryStrategy = isImmediateDeliveryStrategy,
        requestCancelExecution = requestCancelExecution,
        modelCatalog = modelCatalog,
        isSessionRunning = isSessionRunning,
        hasPendingApproval = hasPendingApproval,
        shouldShowRealtimeContext = shouldShowRealtimeContext,
        pendingVoiceBubble = pendingVoiceBubble,
        launchVoiceCall = launchVoiceCall,
        launchAudioRecording = launchAudioRecording,
        narrationPlayer = narrationPlayer,
        dictationManager = dictationManager,
        isDictating = isDictating,
        isDictationFinalizing = isDictationFinalizing,
        dictationTriggerSource = dictationTriggerSource,
        isDictationHoldActive = isDictationHoldActive,
        isDictationCancelling = isDictationCancelling,
        requestStartDictation = requestStartDictation,
        toggleDictation = toggleDictation,
        handleFileOrLinkClick = handleFileOrLinkClick,
        preserveScrollOnReturnState = preserveScrollOnReturnState,
        viewportShrinkScrollJobState = viewportShrinkScrollJobState,
        isInputFocusedState = isInputFocusedState,
        isExpandedInputFocusedState = isExpandedInputFocusedState,
        showNavigatorSheetState = showNavigatorSheetState,
        showMcpSkillsSheetState = showMcpSkillsSheetState,
        mcpSkillsInitialTabOverrideState = mcpSkillsInitialTabOverrideState,
        showSwarmSheetState = showSwarmSheetState,
        showContextAuditSheetState = showContextAuditSheetState,
        showErrorTroubleshootSheetState = showErrorTroubleshootSheetState,
        showSendQueuedNowConfirmDialogState = showSendQueuedNowConfirmDialogState,
        queuedItemToSendNowState = queuedItemToSendNowState,
        pendingSendAllMergedConfirmState = pendingSendAllMergedConfirmState,
        showWorkflowTemplateSheetState = showWorkflowTemplateSheetState,
        workflowSheetStartEditingState = workflowSheetStartEditingState,
        workflowTemplatesState = workflowTemplatesState,
        isInputExpandedState = isInputExpandedState,
        selectedWorkflowSubagentState = selectedWorkflowSubagentState,
        lockedTurnIndexState = lockedTurnIndexState,
        jumpingToTurnIndexState = jumpingToTurnIndexState,
        highlightedTurnMessageIdState = highlightedTurnMessageIdState,
        activeTurnJumpJobState = activeTurnJumpJobState,
        activeVideoPreviewState = activeVideoPreviewState,
        shownModelTipThisVisitState = shownModelTipThisVisitState,
        showToolsPermissionTipState = showToolsPermissionTipState,
        toolsButtonBoundsInRootState = toolsButtonBoundsInRootState,
        hasInitiallyAlignedState = hasInitiallyAlignedState,
        hasUserInteractedState = hasUserInteractedState,
        hasUserManuallyScrolledThisVisitState = hasUserManuallyScrolledThisVisitState,
        wasUserScrollingDownState = wasUserScrollingDownState,
        stepperAlphaTargetState = stepperAlphaTargetState,
        refreshTriggerTokenState = refreshTriggerTokenState,
        showAttachmentSheetState = showAttachmentSheetState,
        showVoiceTroubleshootBubbleState = showVoiceTroubleshootBubbleState,
        phase3NoticeState = phase3NoticeState,
        isOverviewHubExpandedState = isOverviewHubExpandedState,
        rootBoxTopLeftInRootState = rootBoxTopLeftInRootState,
        rootBoxSizeState = rootBoxSizeState,
        plusButtonOffsetInRootState = plusButtonOffsetInRootState,
        showStopTaskConfirmDialogState = showStopTaskConfirmDialogState,
        showPermissionMenuState = showPermissionMenuState,
        pendingTurboModeConfirmState = pendingTurboModeConfirmState,
        showBtwSheetState = showBtwSheetState,
        btwAnchorStepIndexState = btwAnchorStepIndexState,
        btwAnchorPreviewState = btwAnchorPreviewState,
        btwSelectedQuoteState = btwSelectedQuoteState,
        pendingForkStepIndexState = pendingForkStepIndexState,
        showSharedBranchContextState = showSharedBranchContextState,
        showPromoteSideQuestionDialogState = showPromoteSideQuestionDialogState,
        selectedGitHubPRUrlState = selectedGitHubPRUrlState,
        pendingExternalLinkState = pendingExternalLinkState,
        pendingExternalLinkFromModalState = pendingExternalLinkFromModalState,
        textCopiedHintVisibleState = textCopiedHintVisibleState,
        textCopiedHintMessageState = textCopiedHintMessageState,
        textCopiedHintNonceState = textCopiedHintNonceState,
        hasAutoFocusedForSessionState = hasAutoFocusedForSessionState,
        initialKeyboardLatchState = initialKeyboardLatchState
    )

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
            uiHost.ChatScreenTopBar()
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
            ChatScreenMessageArea(uiHost)
            ChatScreenBottomControls(uiHost, density = density, chatScaffoldBodyHeight = chatScaffoldBodyHeight)
        }
    }
    }

    ChatScreenModalsAndOverlays(uiHost)
    }
    }
}

