package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.data.service.isWeChatHoldToTalkEnabled
import com.antigravity.mobile.data.service.voiceDictationModeFlow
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
    val composerState = remember(cascadeId) { ChatComposerState(viewModel.inputText.value) }
    val dismissKeyboard: () -> Unit = {
        composerState.cancelPendingInlineInputFocus()
        focusManager.clearFocus()
        keyboardController?.hide()
    }
    val rawUiState by viewModel.uiState.collectAsStateWithLifecycle()
    // 升级自检：当前 Antigravity 缺少某接口时，对应功能的入口直接不显示
    val compat by com.antigravity.mobile.data.model.GatewayCompatStore.state.collectAsStateWithLifecycle()
    val saveScrollBookmarkRef = remember(cascadeId) { arrayOf<(() -> Unit)?>(null) }
    val hasNavigatedBackState = remember(cascadeId) { mutableStateOf(false) }
    var hasNavigatedBack by hasNavigatedBackState
    val preserveScrollOnReturnState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var preserveScrollOnReturn by preserveScrollOnReturnState
    val savedReturnWasNearBottomState = rememberSaveable(cascadeId) { mutableStateOf(true) }
    var savedReturnWasNearBottom by savedReturnWasNearBottomState
    val savedReturnAnchorMessageIdState = rememberSaveable(cascadeId) { mutableStateOf<String?>(null) }
    var savedReturnAnchorMessageId by savedReturnAnchorMessageIdState
    val savedReturnAnchorOffsetPxState = rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var savedReturnAnchorOffsetPx by savedReturnAnchorOffsetPxState
    val savedScrollIndexState = rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var savedScrollIndex by savedScrollIndexState
    val savedScrollOffsetState = rememberSaveable(cascadeId) { mutableIntStateOf(0) }
    var savedScrollOffset by savedScrollOffsetState
    val hasConsumedUnreadEntryState = rememberSaveable(cascadeId) { mutableStateOf(false) }
    var hasConsumedUnreadEntry by hasConsumedUnreadEntryState
    val isLeavingToChildState = remember(cascadeId) { mutableStateOf(false) }
    var isLeavingToChild by isLeavingToChildState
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
    val swarmBannerVisVersionState = remember { mutableIntStateOf(0) }
    LaunchedEffect(uiState.cascadeId, uiState.swarmBrief) {
        val cid = uiState.cascadeId.ifBlank { cascadeId }
        val cleared = com.antigravity.mobile.data.service.SwarmBannerVisibilityStore
            .shared(context)
            .clearIfAutoWoken(cid, uiState.swarmBrief)
        if (cleared) {
            swarmBannerVisVersionState.intValue += 1
        }
    }
    var activeSidecarLaunch by remember { mutableStateOf<SidecarPanelLaunch?>(null) }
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
    val pendingForceImmediateDraftConfirmState = remember { mutableStateOf(false) }
    var pendingForceImmediateDraftConfirm by pendingForceImmediateDraftConfirmState
    val showWorkflowTemplateSheetState = remember { mutableStateOf(false) }
    var showWorkflowTemplateSheet by showWorkflowTemplateSheetState
    val workflowSheetStartEditingState = remember { mutableStateOf(false) }
    var workflowSheetStartEditing by workflowSheetStartEditingState
    val modelSlidePickerState = remember { com.antigravity.mobile.ui.components.ModelSlidePickerState() }
    val permissionSlidePickerState = remember { com.antigravity.mobile.ui.components.PermissionSlidePickerState() }
    val workflowSlidePickerState = remember { com.antigravity.mobile.ui.components.WorkflowSlidePickerState() }
    val commitSlidePickerState = remember { com.antigravity.mobile.ui.components.CommitSlidePickerState() }
    val sendSlidePickerState = remember { com.antigravity.mobile.ui.components.SendSlidePickerState() }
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
            if (sendSlidePickerState.isPresented) sendSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(permissionSlidePickerState.isPresented) {
        if (permissionSlidePickerState.isPresented) {
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
            if (sendSlidePickerState.isPresented) sendSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(workflowSlidePickerState.isPresented) {
        if (workflowSlidePickerState.isPresented) {
            viewModel.ensureSlashCommands()
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
            if (sendSlidePickerState.isPresented) sendSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(commitSlidePickerState.isPresented) {
        if (commitSlidePickerState.isPresented) {
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
            if (sendSlidePickerState.isPresented) sendSlidePickerState.dismiss()
        }
    }
    LaunchedEffect(sendSlidePickerState.isPresented) {
        if (sendSlidePickerState.isPresented) {
            if (modelSlidePickerState.isPresented) modelSlidePickerState.dismiss()
            if (permissionSlidePickerState.isPresented) permissionSlidePickerState.dismiss()
            if (workflowSlidePickerState.isPresented) workflowSlidePickerState.dismiss()
            if (commitSlidePickerState.isPresented) commitSlidePickerState.dismiss()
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
    val userDragTickState = remember(cascadeId) { mutableIntStateOf(0) }
    var userDragTick by userDragTickState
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
    val isAwaitingEntryRevealState = remember(cascadeId) {
        val initialStale = !isSessionMismatched &&
            uiState.isEntryCacheKnownStale &&
            uiState.messages.isNotEmpty() &&
            !preserveScrollOnReturn
        val initialAnchorWait = !isSessionMismatched &&
            !preserveScrollOnReturn &&
            !hasInitiallyAligned &&
            uiState.messages.isNotEmpty() &&
            (entryIsUnread || entryBookmark != null)
        mutableStateOf(initialStale || initialAnchorWait)
    }
    var isAwaitingEntryReveal by isAwaitingEntryRevealState
    val isSyncingCachedChat = uiState.messages.isNotEmpty() &&
        uiState.isShowingCachedMessages &&
        uiState.isSyncingLive &&
        uiState.syncFailureWhileCached == null &&
        !uiState.hasActiveSendDelivery
    var showDelayedCachedDim by remember(cascadeId) { mutableStateOf(false) }
    LaunchedEffect(isSyncingCachedChat, isAwaitingEntryReveal) {
        if (!isSyncingCachedChat || isAwaitingEntryReveal) {
            showDelayedCachedDim = false
            return@LaunchedEffect
        }
        delay(CACHED_SYNC_DIM_DELAY_MS)
        showDelayedCachedDim = true
    }
    LaunchedEffect(uiState.isEntryCacheKnownStale, isSessionMismatched) {
        if (!isSessionMismatched &&
            uiState.isEntryCacheKnownStale &&
            !hasInitiallyAligned &&
            !preserveScrollOnReturn &&
            uiState.messages.isNotEmpty()
        ) {
            isAwaitingEntryReveal = true
        }
    }
    LaunchedEffect(isAwaitingEntryReveal, uiState.isEntryCacheKnownStale) {
        if (!isAwaitingEntryReveal) return@LaunchedEffect
        val graceMs = if (uiState.isEntryCacheKnownStale) STALE_ENTRY_REVEAL_GRACE_MS else ANCHOR_ENTRY_REVEAL_GRACE_MS
        delay(graceMs)
        isAwaitingEntryReveal = false
    }
    val dimAlphaState = androidx.compose.animation.core.animateFloatAsState(
        targetValue = when {
            jumpTransitionDimmed -> 0.35f
            showDelayedCachedDim -> 0.62f
            else -> 1.0f
        },
        animationSpec = androidx.compose.animation.core.tween(durationMillis = 180),
        label = "listJumpDimAlpha"
    )
    val listJumpAlphaState = remember {
        derivedStateOf {
            if (isAwaitingEntryReveal) 0f else dimAlphaState.value
        }
    }
    val hasAppliedEntryBookmarkState = remember(cascadeId) { mutableStateOf(false) }
    var hasAppliedEntryBookmark by hasAppliedEntryBookmarkState
    val lastAppliedEntryAnchorIdState = remember(cascadeId) { mutableStateOf<String?>(null) }
    var lastAppliedEntryAnchorId by lastAppliedEntryAnchorIdState
    val wasUserScrollingDownState = remember(cascadeId) { mutableStateOf(false) }
    var wasUserScrollingDown by wasUserScrollingDownState
    val previousMessageCountState = remember(cascadeId) { mutableIntStateOf(uiState.messages.size) }
    var previousMessageCount by previousMessageCountState
    val lastTriggerState = remember(cascadeId) { mutableIntStateOf(scrollToBottomTrigger) }
    var lastTrigger by lastTriggerState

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
    LaunchedEffect(sendSlidePickerState.isPresented) {
        if (sendSlidePickerState.isPresented && showAttachmentSheet) {
            showAttachmentSheet = false
        }
    }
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
    val focusInputAfterCaptureDismissState = remember(cascadeId) { mutableStateOf(false) }
    var focusInputAfterCaptureDismiss by focusInputAfterCaptureDismissState
    val scheduleFocusAfterCaptureDismiss: () -> Unit = {
        if (focusInputAfterCaptureDismiss) {
            focusInputAfterCaptureDismiss = false
            coroutineScope.launch {
                delay(220)
                if (!latestIsSessionMismatched && latestOwnedUiState.pendingInteraction == null) {
                    composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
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
            } catch (ce: CancellationException) {
                throw ce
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

    // 语音通话期间保持屏幕常亮、按当前音频模式动态绑定音量键流（通话/媒体），并在切回前台时恢复路由
    val currentLocalView = LocalView.current
    val voiceLifecycleOwner = LocalLifecycleOwner.current
    val preferredVoiceVolumeStream by voiceCall.preferredVolumeControlStream.collectAsState()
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
            hostActivity?.volumeControlStream = voiceCall.preferredVolumeControlStream.value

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
    LaunchedEffect(isInVoiceCall, preferredVoiceVolumeStream) {
        if (isInVoiceCall) {
            var ctx: android.content.Context? = context
            while (ctx is android.content.ContextWrapper && ctx !is android.app.Activity) {
                ctx = ctx.baseContext
            }
            (ctx as? android.app.Activity)?.volumeControlStream = preferredVoiceVolumeStream
        }
    }
    val enableVoiceMode by voicePrefs.enableVoiceModeFlow.collectAsState()
    val voiceDictationMode by voicePrefs.voiceDictationModeFlow.collectAsState()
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
    LaunchedEffect(modelCatalog) {
        viewModel.revalidateActiveModelAgainstCatalog(modelCatalog)
    }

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
    val isDictationHoldLocked by dictationManager.isHoldLocked.collectAsState()
    val isAlwaysMicCardActive by dictationManager.isAlwaysMicCardActiveFlow.collectAsState()
    var pendingDictationSource by remember { mutableStateOf(com.antigravity.mobile.ui.util.DictationTriggerSource.VOICE_BUTTON) }
    var pendingDictationHold by remember { mutableStateOf(false) }
    var pendingDictationStartLocked by remember { mutableStateOf(false) }
    val showPermissionMenuState = remember { mutableStateOf(false) }
    var showPermissionMenu by showPermissionMenuState
    val pendingTurboModeConfirmState = remember { mutableStateOf(false) }
    var pendingTurboModeConfirm by pendingTurboModeConfirmState
    val showBtwSheetState = remember { mutableStateOf(false) }
    var showBtwSheet by showBtwSheetState
    val showSchedulePromptDialogState = remember { mutableStateOf(false) }
    var showSchedulePromptDialog by showSchedulePromptDialogState
    val editingScheduledPromptState = remember { mutableStateOf<com.antigravity.mobile.data.model.ScheduledPromptItem?>(null) }
    var editingScheduledPrompt by editingScheduledPromptState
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

    fun jumpToMessage(
        turn: com.antigravity.mobile.data.model.ConversationTurn,
        messageId: String?
    ) {
        if (messageId.isNullOrBlank()) {
            jumpToTurn(turn)
            return
        }
        val snapshot = viewModel.uiState.value
        if (snapshot.messages.none { it.id == messageId }) {
            jumpToTurn(turn)
            return
        }
        activeTurnJumpJob?.cancel()
        adaptiveScrollJob?.cancel()
        viewportShrinkScrollJob?.cancel()
        lockedTurnIndex = turn.turnIndex
        hasUserInteracted = true
        hasUserManuallyScrolledThisVisit = true
        activeTurnJumpJob = coroutineScope.launch {
            programmaticScrollGuard.run(settleDelayMs = 50L) {
                jumpTransitionDimmed = false
                jumpingToTurnIndex = null
                val currentState = viewModel.uiState.value
                var effectiveShowShared = showSharedBranchContext
                var renderedLayout = buildChatRenderedLayout(
                    messages = currentState.messages,
                    branchOrigin = currentState.branchOrigin,
                    showSharedBranchContext = effectiveShowShared,
                    hasMore = currentState.hasMore,
                    isRunning = currentState.isRunning,
                    isAwaitingResponse = currentState.isAwaitingResponse
                )
                if (!effectiveShowShared &&
                    currentState.branchOrigin?.isSideQuestion == true &&
                    renderedLayout.sharedPrefixMessages.any { it.id == messageId }
                ) {
                    showSharedBranchContext = true
                    effectiveShowShared = true
                    renderedLayout = buildChatRenderedLayout(
                        messages = currentState.messages,
                        branchOrigin = currentState.branchOrigin,
                        showSharedBranchContext = true,
                        hasMore = currentState.hasMore,
                        isRunning = currentState.isRunning,
                        isAwaitingResponse = currentState.isAwaitingResponse
                    )
                    androidx.compose.runtime.withFrameNanos { }
                }
                val scrollIdx = renderedLayout.resolveItemIndex(
                    targetMessageId = messageId,
                    branchOrigin = currentState.branchOrigin,
                    showSharedBranchContext = effectiveShowShared
                )
                if (scrollIdx >= 0) {
                    val distance = kotlin.math.abs(listState.firstVisibleItemIndex - scrollIdx)
                    if (distance > 30) {
                        listState.scrollToItem(scrollIdx)
                    } else {
                        listState.animateScrollToItem(scrollIdx)
                    }
                    highlightedTurnMessageId = renderedLayout.absorbedToHeadId[messageId] ?: messageId
                } else {
                    jumpToTurn(turn)
                }
            }
        }
    }
    val showPromoteSideQuestionDialogState = remember(cascadeId) { mutableStateOf(false) }
    var showPromoteSideQuestionDialog by showPromoteSideQuestionDialogState
    val selectedGitHubPRUrlState = remember { mutableStateOf<String?>(null) }
    var selectedGitHubPRUrl by selectedGitHubPRUrlState
    val hostBrowserTakeoverUrlState = remember { mutableStateOf<String?>(null) }
    var hostBrowserTakeoverUrl by hostBrowserTakeoverUrlState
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
            showSchedulePromptDialog = false
            editingScheduledPrompt = null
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

    val startDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean, Boolean) -> Unit = { source, isHold, startLocked ->
        if (source == com.antigravity.mobile.ui.util.DictationTriggerSource.ALWAYS_MIC) {
            dismissKeyboard()
        }
        dictationManager.start(
            cascadeId = uiState.cascadeId.ifBlank { cascadeId },
            initialText = viewModel.inputText.value,
            triggerSource = source,
            isHoldToTalk = isHold,
            startLocked = startLocked,
            readCurrentText = { viewModel.inputText.value },
            onTranscriptUpdate = { fullText ->
                viewModel.onInputTextChanged(fullText)
            },
            onError = { err -> phase3Notice = err }
        )
    }
    val dictationPermissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        val shouldAutoStart = granted && (!pendingDictationHold || pendingDictationStartLocked)
        val source = pendingDictationSource
        val startLocked = pendingDictationStartLocked
        pendingDictationHold = false
        pendingDictationStartLocked = false
        if (shouldAutoStart) {
            if (isInVoiceCall) voiceCall.endCall()
            startDictation(source, false, startLocked)
        } else if (!granted) {
            phase3Notice = "需要麦克风权限以开启流式听写".loc
        }
    }
    val requestStartDictationInternal: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean, Boolean) -> Boolean = { source, isHold, startLocked ->
        if (voicePrefs.isDemoMode) {
            phase3Notice = "演示模式暂不支持语音转文字，配对网关后即可使用".loc
            false
        } else if (androidx.core.content.ContextCompat.checkSelfPermission(
                context, android.Manifest.permission.RECORD_AUDIO
            ) == android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            if (isInVoiceCall) voiceCall.endCall()
            startDictation(source, isHold, startLocked)
            true
        } else {
            pendingDictationSource = source
            pendingDictationHold = isHold
            pendingDictationStartLocked = startLocked
            dictationPermissionLauncher.launch(android.Manifest.permission.RECORD_AUDIO)
            false
        }
    }
    val requestStartDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean) -> Boolean = { source, isHold ->
        requestStartDictationInternal(source, isHold, false)
    }
    val requestStartLockedDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource) -> Boolean = { source ->
        requestStartDictationInternal(source, false, true)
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
        val directMB = com.antigravity.mobile.data.service.AttachmentRules.configuredMaxUploadMB
        val channelHint = if (first.isRelay && directMB > capMB.toInt()) {
            "当前通过中继连接，单文件上限 %1\$dMB（局域网直连最高支持 %2\$dMB）。".loc(capMB, directMB)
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
    val hasAutoFocusedForSessionState = remember(cascadeId) { mutableStateOf(false) }
    val initialKeyboardLatchState = remember(cascadeId) {
        val suppressForVoiceBar = voicePrefs.isWeChatHoldToTalkEnabled &&
            voicePrefs.wechatVoiceBarActive
        mutableStateOf(effectiveIsNewConversation && initialLaunchAction == null && !suppressForVoiceBar)
    }

    val effectsHost = ChatScreenEffectsHost(
        cascadeId = cascadeId,
        initialTitle = initialTitle,
        viewModel = viewModel,
        isNewConversation = isNewConversation,
        isUnreadOnEntry = isUnreadOnEntry,
        initialStatus = initialStatus,
        initialLaunchAction = initialLaunchAction,
        onConsumeInitialLaunchAction = onConsumeInitialLaunchAction,
        isSplitDetail = isSplitDetail,
        isSidebarVisible = isSidebarVisible,
        onToggleSidebar = onToggleSidebar,
        context = context,
        haptic = haptic,
        focusRequester = focusRequester,
        composerState = composerState,
        keyboardController = keyboardController,
        textToolbar = textToolbar,
        dismissKeyboard = dismissKeyboard,
        rawUiState = rawUiState,
        saveScrollBookmarkRef = saveScrollBookmarkRef,
        hasNavigatedBackState = hasNavigatedBackState,
        preserveScrollOnReturnState = preserveScrollOnReturnState,
        savedReturnWasNearBottomState = savedReturnWasNearBottomState,
        savedReturnAnchorMessageIdState = savedReturnAnchorMessageIdState,
        savedReturnAnchorOffsetPxState = savedReturnAnchorOffsetPxState,
        savedScrollIndexState = savedScrollIndexState,
        savedScrollOffsetState = savedScrollOffsetState,
        hasConsumedUnreadEntryState = hasConsumedUnreadEntryState,
        isLeavingToChildState = isLeavingToChildState,
        effectiveCascadeId = effectiveCascadeId,
        effectiveIsNewConversation = effectiveIsNewConversation,
        isSessionMismatched = isSessionMismatched,
        uiState = uiState,
        latestEffectiveCascadeId = latestEffectiveCascadeId,
        latestEffectiveIsNewConversation = latestEffectiveIsNewConversation,
        latestIsSessionMismatched = latestIsSessionMismatched,
        latestIsLeavingToChild = latestIsLeavingToChild,
        latestHasNavigatedBack = latestHasNavigatedBack,
        latestOwnedUiState = latestOwnedUiState,
        handleBackNavigation = handleBackNavigation,
        scrollToBottomTrigger = scrollToBottomTrigger,
        entryLoadCompletedTick = entryLoadCompletedTick,
        listState = listState,
        colors = colors,
        shouldShowThinkingBubble = shouldShowThinkingBubble,
        coroutineScope = coroutineScope,
        adaptiveScrollJob = adaptiveScrollJob,
        viewportShrinkScrollJob = viewportShrinkScrollJob,
        lastImeIncreaseAtMs = lastImeIncreaseAtMs,
        programmaticScrollGuard = programmaticScrollGuard,
        isProgrammaticScrolling = isProgrammaticScrolling,
        isInputFocusedState = isInputFocusedState,
        isImeVisible = isImeVisible,
        showMcpSkillsSheetState = showMcpSkillsSheetState,
        mcpSkillsInitialTabOverrideState = mcpSkillsInitialTabOverrideState,
        showSwarmSheetState = showSwarmSheetState,
        isInputExpandedState = isInputExpandedState,
        hasInitiallyAlignedState = hasInitiallyAlignedState,
        hasUserInteractedState = hasUserInteractedState,
        hasUserManuallyScrolledThisVisitState = hasUserManuallyScrolledThisVisitState,
        userDragTickState = userDragTickState,
        entryBookmark = entryBookmark,
        entryIsUnread = entryIsUnread,
        isAwaitingEntryRevealState = isAwaitingEntryRevealState,
        hasAppliedEntryBookmarkState = hasAppliedEntryBookmarkState,
        lastAppliedEntryAnchorIdState = lastAppliedEntryAnchorIdState,
        wasUserScrollingDownState = wasUserScrollingDownState,
        previousMessageCountState = previousMessageCountState,
        lastTriggerState = lastTriggerState,
        bookmarkBottomTolerancePx = bookmarkBottomTolerancePx,
        isNearBottom = isNearBottom,
        latestInputFocused = latestInputFocused,
        latestIsImeVisible = latestIsImeVisible,
        latestHasInitiallyAligned = latestHasInitiallyAligned,
        latestHasUserInteracted = latestHasUserInteracted,
        latestHasUserManuallyScrolled = latestHasUserManuallyScrolled,
        latestIsNearBottom = latestIsNearBottom,
        needsBottomAnchorAction = ::needsBottomAnchor,
        performAdaptiveCardScrollAction = ::performAdaptiveCardScroll,
        showAttachmentSheetState = showAttachmentSheetState,
        focusInputAfterCaptureDismissState = focusInputAfterCaptureDismissState,
        scheduleFocusAfterCaptureDismiss = scheduleFocusAfterCaptureDismiss,
        launchCamera = launchCamera,
        cameraPermissionLauncher = cameraPermissionLauncher,
        isDocumentScannerSupported = isDocumentScannerSupported,
        launchDocumentScanner = launchDocumentScanner,
        isAlwaysMicCardActive = isAlwaysMicCardActive,
        isDictationHoldLocked = isDictationHoldLocked,
        requestStartLockedDictation = requestStartLockedDictation,
        onStopLockedDictationToEdit = {
            dictationManager.setHoldLocked(false)
            dictationManager.stop()
            composerState.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
        },
        useGlassAttachmentPopover = useGlassAttachmentPopover,
        isOverviewHubExpandedState = isOverviewHubExpandedState,
        showSharedBranchContextState = showSharedBranchContextState,
        selectedGitHubPRUrlState = selectedGitHubPRUrlState,
        pendingExternalLinkState = pendingExternalLinkState,
        pendingExternalLinkFromModalState = pendingExternalLinkFromModalState,
        textCopiedHintVisibleState = textCopiedHintVisibleState,
        lifecycleOwner = lifecycleOwner,
        hasAutoFocusedForSessionState = hasAutoFocusedForSessionState,
        initialKeyboardLatchState = initialKeyboardLatchState,
    )
    effectsHost.ChatScreenLifecycleAndScrollEffects()

    val handleFileOrLinkClickWithCascade: (String, String, String?) -> Unit = { uri, title, cascadeIdOverride ->
        dismissKeyboard()
        val clean = uri.trim()
        val lower = clean.lowercase()

        // 0. Native in-app conversation links (conversation://<cascadeId>)
        if (lower.startsWith("conversation://")) {
            val targetId = clean.substring("conversation://".length)
                .trimStart('/')
                .substringBefore('/')
                .substringBefore('?')
                .substringBefore('#')
                .trim()
            if (com.antigravity.mobile.data.service.CacheManager.isValidCascadeId(targetId)) {
                haptic.light()
                if (uiState.markdownViewerData != null) {
                    viewModel.closeMarkdownViewer()
                }
                if (targetId != effectiveCascadeId) {
                    onOpenConversation(targetId, title.ifBlank { "会话".loc })
                }
            }
        } else if (lower.startsWith("sidecar://")) {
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
                if (base.isNotEmpty()) {
                    val launch = SidecarUrlHelper.buildLaunch(
                        rawSidecarUrl = clean,
                        title = title.takeIf { it.isNotBlank() },
                        cascadeId = effectiveCascadeId,
                        isDraft = isDraftCascadeId(effectiveCascadeId),
                        isDarkTheme = colors.isDark
                    )
                    if (launch != null) {
                        haptic.light()
                        activeSidecarLaunch = launch
                    }
                }
            }
        } else if (DevPreviewUrlHelper.isLocalhostDevUrl(clean)) {
            val launch = DevPreviewUrlHelper.buildLaunch(clean, title.takeIf { it.isNotBlank() })
            if (launch != null) {
                haptic.light()
                activeSidecarLaunch = launch
            }
        } else if (isExternalWebUrl(clean) && isSafeExternalHttpUrl(clean)) {
            if (GitHubPRLinkExtractor.parseUrl(clean) != null) {
                haptic.light()
                selectedGitHubPRUrl = clean
            } else {
                haptic.light()
                com.antigravity.mobile.ui.util.InAppBrowserUtils.openUrl(context, clean)
            }
        } else {
            when (val route = com.antigravity.mobile.data.service.LocalFileLinkRouter.route(clean, title)) {
                is com.antigravity.mobile.data.service.LocalFileLinkRoute.WeChatArchive -> {
                    haptic.medium()
                    viewModel.openWeChatArchive(route.uri, route.fileName)
                }
                is com.antigravity.mobile.data.service.LocalFileLinkRoute.DownloadAndPreview -> {
                    haptic.medium()
                    viewModel.downloadAndPreviewDocument(
                        route.uri,
                        route.fileName,
                        route.displayTitle,
                        cascadeIdOverride = cascadeIdOverride
                    )
                }
                is com.antigravity.mobile.data.service.LocalFileLinkRoute.MarkdownViewer -> {
                    viewModel.openMarkdownViewer(
                        route.uri,
                        route.title,
                        cascadeIdOverride = cascadeIdOverride
                    )
                }
                com.antigravity.mobile.data.service.LocalFileLinkRoute.BlockedOrIgnored -> Unit
            }
        }
    }
    val handleFileOrLinkClick: (String, String) -> Unit = { uri, title ->
        handleFileOrLinkClickWithCascade(uri, title, null)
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
        sendSlidePickerState = sendSlidePickerState,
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
        jumpToMessage = ::jumpToMessage,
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
        voiceDictationMode = voiceDictationMode,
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
        isDictationHoldLocked = isDictationHoldLocked,
        isAlwaysMicCardActive = isAlwaysMicCardActive,
        requestStartDictation = requestStartDictation,
        requestStartLockedDictation = requestStartLockedDictation,
        toggleDictation = toggleDictation,
        handleFileOrLinkClick = handleFileOrLinkClick,
        handleFileOrLinkClickWithCascade = handleFileOrLinkClickWithCascade,
        preserveScrollOnReturnState = preserveScrollOnReturnState,
        viewportShrinkScrollJobState = viewportShrinkScrollJobState,
        isInputFocusedState = isInputFocusedState,
        isExpandedInputFocusedState = isExpandedInputFocusedState,
        showNavigatorSheetState = showNavigatorSheetState,
        showMcpSkillsSheetState = showMcpSkillsSheetState,
        mcpSkillsInitialTabOverrideState = mcpSkillsInitialTabOverrideState,
        showSwarmSheetState = showSwarmSheetState,
        swarmBannerVisVersionState = swarmBannerVisVersionState,
        showContextAuditSheetState = showContextAuditSheetState,
        showErrorTroubleshootSheetState = showErrorTroubleshootSheetState,
        showSendQueuedNowConfirmDialogState = showSendQueuedNowConfirmDialogState,
        queuedItemToSendNowState = queuedItemToSendNowState,
        pendingSendAllMergedConfirmState = pendingSendAllMergedConfirmState,
        pendingForceImmediateDraftConfirmState = pendingForceImmediateDraftConfirmState,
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
        showSchedulePromptDialogState = showSchedulePromptDialogState,
        editingScheduledPromptState = editingScheduledPromptState,
        btwAnchorStepIndexState = btwAnchorStepIndexState,
        btwAnchorPreviewState = btwAnchorPreviewState,
        btwSelectedQuoteState = btwSelectedQuoteState,
        pendingForkStepIndexState = pendingForkStepIndexState,
        showSharedBranchContextState = showSharedBranchContextState,
        showPromoteSideQuestionDialogState = showPromoteSideQuestionDialogState,
        selectedGitHubPRUrlState = selectedGitHubPRUrlState,
        hostBrowserTakeoverUrlState = hostBrowserTakeoverUrlState,
        pendingExternalLinkState = pendingExternalLinkState,
        pendingExternalLinkFromModalState = pendingExternalLinkFromModalState,
        textCopiedHintVisibleState = textCopiedHintVisibleState,
        textCopiedHintMessageState = textCopiedHintMessageState,
        textCopiedHintNonceState = textCopiedHintNonceState,
        hasAutoFocusedForSessionState = hasAutoFocusedForSessionState,
        initialKeyboardLatchState = initialKeyboardLatchState
    )

    val keyboardCoordinator = com.antigravity.mobile.ui.util.LocalHardwareKeyboardCoordinator.current
    val latestUiHost by rememberUpdatedState(uiHost)
    DisposableEffect(keyboardCoordinator, cascadeId) {
        if (keyboardCoordinator == null) {
            onDispose {}
        } else {
            val escapeHandler: () -> Boolean = { latestUiHost.handleChatInWindowEscape() }
            val hasDismissibleTarget: () -> Boolean = { latestUiHost.hasDismissibleChatEscapeTarget() }
            val overlayBlockingProvider: () -> Boolean = { latestUiHost.isChatInWindowOverlayBlockingGlobalShortcuts() }
            val composingProvider: (Long) -> Boolean = { now -> latestUiHost.composerState.isComposingOrRecentlyEnded(now) }
            keyboardCoordinator.chatEscapeHandler = escapeHandler
            keyboardCoordinator.chatHasDismissibleEscapeTarget = hasDismissibleTarget
            keyboardCoordinator.chatOverlayBlockingProvider = overlayBlockingProvider
            keyboardCoordinator.chatComposingOrGraceProvider = composingProvider
            onDispose {
                if (keyboardCoordinator.chatEscapeHandler === escapeHandler) {
                    keyboardCoordinator.chatEscapeHandler = null
                }
                if (keyboardCoordinator.chatHasDismissibleEscapeTarget === hasDismissibleTarget) {
                    keyboardCoordinator.chatHasDismissibleEscapeTarget = null
                }
                if (keyboardCoordinator.chatOverlayBlockingProvider === overlayBlockingProvider) {
                    keyboardCoordinator.chatOverlayBlockingProvider = null
                }
                if (keyboardCoordinator.chatComposingOrGraceProvider === composingProvider) {
                    keyboardCoordinator.chatComposingOrGraceProvider = null
                }
            }
        }
    }

    CompositionLocalProvider(
        com.antigravity.mobile.ui.components.LocalMarkdownBodyScale provides com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor(fontSizeScaleSetting),
        com.antigravity.mobile.ui.components.LocalMarkdownCodeScale provides com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor(fontSizeScaleSetting),
        com.antigravity.mobile.ui.components.LocalCurrentCascadeId provides uiState.cascadeId,
        com.antigravity.mobile.ui.components.LocalRootBrowserCascadeId provides (uiState.parentConversationId?.takeIf { it.isNotBlank() } ?: uiState.cascadeId),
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
                sendSlidePickerState.containerSize = it.size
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
    activeSidecarLaunch?.let { launch ->
        SidecarBrowserDialog(
            launch = launch,
            apiClient = viewModel.apiClient,
            onDismiss = { activeSidecarLaunch = null },
            onAddElementQuote = { snippet ->
                viewModel.addQuote(snippet)
            }
        )
    }
    }
    }
}

