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


import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.MutableFloatState
import androidx.compose.runtime.MutableIntState
import androidx.compose.runtime.MutableState

@OptIn(ExperimentalMaterial3Api::class)
internal class ChatScreenUiHost(
    val cascadeId: String,
    val initialTitle: String,
    val viewModel: ChatViewModel,
    val onNavigateBack: () -> Unit,
    val isNewConversation: Boolean,
    val onOpenSubagent: (com.antigravity.mobile.data.model.SubagentItem) -> Unit,
    val onOpenConversation: (cascadeId: String, title: String) -> Unit,
    val onStartNewSession: () -> Unit,
    val onCreateAutomationWithPrompt: () -> Unit,
    val onOpenAccountQuota: (Int) -> Unit,
    val onSwitchDraftWorkspace: () -> Unit,
    val onOpenSettings: (() -> Unit)?,
    val onPrefetchTokenHistory: () -> Unit,
    val isSplitDetail: Boolean,
    val isSidebarVisible: Boolean,
    val onToggleSidebar: (() -> Unit)?,
    val context: android.content.Context,
    val haptic: com.antigravity.mobile.ui.util.HapticManager,
    val focusRequester: FocusRequester,
    val focusManager: androidx.compose.ui.focus.FocusManager,
    val keyboardController: androidx.compose.ui.platform.SoftwareKeyboardController?,
    val dismissKeyboard: () -> Unit,
    val compat: com.antigravity.mobile.data.model.GatewayCompat,
    val effectiveCascadeId: String,
    val isSessionMismatched: Boolean,
    val lastOwnedUiState: com.antigravity.mobile.ui.viewmodel.ChatUiState?,
    val uiState: com.antigravity.mobile.ui.viewmodel.ChatUiState,
    val latestIsSessionMismatched: Boolean,
    val handleBackNavigation: () -> Unit,
    val listState: LazyListState,
    val colors: com.antigravity.mobile.ui.theme.AppColors,
    val isStreamingOrRunning: Boolean,
    val lastMsg: com.antigravity.mobile.data.model.GatewayMessageItem?,
    val shouldShowThinkingBubble: Boolean,
    val activePlanId: String?,
    val coroutineScope: kotlinx.coroutines.CoroutineScope,
    val lastImeIncreaseAtMs: LongArray,
    val programmaticScrollGuard: ProgrammaticScrollGuard,
    val isImeVisible: Boolean,
    val composerState: ChatComposerState,
    val modelSlidePickerState: com.antigravity.mobile.ui.components.ModelSlidePickerState,
    val permissionSlidePickerState: com.antigravity.mobile.ui.components.PermissionSlidePickerState,
    val workflowSlidePickerState: com.antigravity.mobile.ui.components.WorkflowSlidePickerState,
    val commitSlidePickerState: com.antigravity.mobile.ui.components.CommitSlidePickerState,
    val sendSlidePickerState: com.antigravity.mobile.ui.components.SendSlidePickerState,
    val expandedFocusRequester: FocusRequester,
    val applyWorkflowTemplate: (String) -> Unit,
    val listJumpAlphaState: androidx.compose.runtime.State<Float>,
    val chatStickyCollapseState: com.antigravity.mobile.ui.components.ChatStickyCollapseState,
    val turns: List<com.antigravity.mobile.data.model.ConversationTurn>,
    val animatedStepperAlphaState: androidx.compose.runtime.State<Float>,
    val latestMessagesEmpty: Boolean,
    val latestInputFocused: Boolean,
    val latestStepperNearBottom: Boolean,
    val userScrollInterruptConnection: androidx.compose.ui.input.nestedscroll.NestedScrollConnection,
    val currentTurnIndex: Int,
    val openSubagent: (com.antigravity.mobile.data.model.SubagentItem) -> Unit,
    val openChildConversation: (String, String) -> Unit,
    val jumpToTurn: (com.antigravity.mobile.data.model.ConversationTurn) -> Unit,
    val jumpToMessage: (com.antigravity.mobile.data.model.ConversationTurn, String?) -> Unit,
    val handleFloatingCardToggle: (Boolean) -> Unit,
    val isRefreshing: Boolean,
    val pullRefreshState: androidx.compose.material3.pulltorefresh.PullToRefreshState,
    val filePickerLauncher: androidx.activity.compose.ManagedActivityResultLauncher<Array<String>, List<android.net.Uri>>,
    val launchGlassVisualMediaPicker: () -> Unit,
    val launchCamera: () -> Unit,
    val cameraPermissionLauncher: androidx.activity.compose.ManagedActivityResultLauncher<String, Boolean>,
    val isDocumentScannerSupported: Boolean,
    val launchDocumentScanner: () -> Unit,
    val voicePrefs: com.antigravity.mobile.data.service.PreferencesManager,
    val audioRecorder: com.antigravity.mobile.ui.util.AudioRecorderManager,
    val isRecordingAudio: Boolean,
    val voiceCall: VoiceCallManager,
    val isInVoiceCall: Boolean,
    val enableVoiceMode: Boolean,
    val voiceDictationMode: com.antigravity.mobile.data.service.VoiceDictationMode,
    val fontSizeScaleSetting: String,
    val newChatLaunchpadEnabled: Boolean,
    val showInputBarPermissionChip: Boolean,
    val confirmBeforeStop: Boolean,
    val useFloatingOverviewHub: Boolean,
    val showFloatingActivityPill: Boolean,
    val useTopBarTaskBadge: Boolean,
    val useGlassAttachmentPopover: Boolean,
    val useFloatingComposer: Boolean,
    val managedQueueMergeEnabled: Boolean,
    val isImmediateDeliveryStrategy: Boolean,
    val requestCancelExecution: () -> Unit,
    val modelCatalog: com.antigravity.mobile.data.model.ModelsResponse?,
    val isSessionRunning: Boolean,
    val hasPendingApproval: Boolean,
    val shouldShowRealtimeContext: Boolean,
    val pendingVoiceBubble: Pair<com.antigravity.mobile.data.model.VoiceChatItem, Boolean>?,
    val launchVoiceCall: () -> Unit,
    val launchAudioRecording: () -> Unit,
    val narrationPlayer: com.antigravity.mobile.ui.util.NarrationAudioPlayer,
    val dictationManager: com.antigravity.mobile.ui.util.AudioDictationManager,
    val isDictating: Boolean,
    val isDictationFinalizing: Boolean,
    val dictationTriggerSource: com.antigravity.mobile.ui.util.DictationTriggerSource,
    val isDictationHoldActive: Boolean,
    val isDictationCancelling: Boolean,
    val isDictationHoldLocked: Boolean,
    val isAlwaysMicCardActive: Boolean,
    val requestStartDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource, Boolean) -> Boolean,
    val requestStartLockedDictation: (com.antigravity.mobile.ui.util.DictationTriggerSource) -> Boolean,
    val toggleDictation: () -> Unit,
    val handleFileOrLinkClick: (String, String) -> Unit,
    val handleFileOrLinkClickWithCascade: (String, String, String?) -> Unit,
    val preserveScrollOnReturnState: MutableState<Boolean>,
    val viewportShrinkScrollJobState: MutableState<kotlinx.coroutines.Job?>,
    val isInputFocusedState: MutableState<Boolean>,
    val isExpandedInputFocusedState: MutableState<Boolean>,
    val showNavigatorSheetState: MutableState<Boolean>,
    val showMcpSkillsSheetState: MutableState<Boolean>,
    val mcpSkillsInitialTabOverrideState: MutableState<McpSkillsTab?>,
    val showSwarmSheetState: MutableState<Boolean>,
    val swarmBannerVisVersionState: MutableIntState,
    val showContextAuditSheetState: MutableState<Boolean>,
    val showErrorTroubleshootSheetState: MutableState<Boolean>,
    val showSendQueuedNowConfirmDialogState: MutableState<Boolean>,
    val queuedItemToSendNowState: MutableState<com.antigravity.mobile.data.model.QueuedMessageItem?>,
    val pendingSendAllMergedConfirmState: MutableState<Boolean>,
    val pendingForceImmediateDraftConfirmState: MutableState<Boolean>,
    val showWorkflowTemplateSheetState: MutableState<Boolean>,
    val workflowSheetStartEditingState: MutableState<Boolean>,
    val workflowTemplatesState: MutableState<List<com.antigravity.mobile.data.model.WorkflowTemplateRecord>>,
    val isInputExpandedState: MutableState<Boolean>,
    val selectedWorkflowSubagentState: MutableState<com.antigravity.mobile.data.model.SubagentItem?>,
    val lockedTurnIndexState: MutableState<Int?>,
    val jumpingToTurnIndexState: MutableState<Int?>,
    val highlightedTurnMessageIdState: MutableState<String?>,
    val activeTurnJumpJobState: MutableState<kotlinx.coroutines.Job?>,
    val activeVideoPreviewState: MutableState<Pair<String, String>?>,
    val shownModelTipThisVisitState: MutableState<Boolean>,
    val showToolsPermissionTipState: MutableState<Boolean>,
    val toolsButtonBoundsInRootState: MutableState<androidx.compose.ui.geometry.Rect>,
    val hasInitiallyAlignedState: MutableState<Boolean>,
    val hasUserInteractedState: MutableState<Boolean>,
    val hasUserManuallyScrolledThisVisitState: MutableState<Boolean>,
    val wasUserScrollingDownState: MutableState<Boolean>,
    val stepperAlphaTargetState: MutableFloatState,
    val refreshTriggerTokenState: MutableIntState,
    val showAttachmentSheetState: MutableState<Boolean>,
    val showVoiceTroubleshootBubbleState: MutableState<Boolean>,
    val phase3NoticeState: MutableState<String?>,
    val isOverviewHubExpandedState: MutableState<Boolean>,
    val rootBoxTopLeftInRootState: MutableState<androidx.compose.ui.geometry.Offset>,
    val rootBoxSizeState: MutableState<androidx.compose.ui.unit.IntSize>,
    val plusButtonOffsetInRootState: MutableState<androidx.compose.ui.geometry.Offset?>,
    val showStopTaskConfirmDialogState: MutableState<Boolean>,
    val showPermissionMenuState: MutableState<Boolean>,
    val pendingTurboModeConfirmState: MutableState<Boolean>,
    val showBtwSheetState: MutableState<Boolean>,
    val showSchedulePromptDialogState: MutableState<Boolean>,
    val editingScheduledPromptState: MutableState<com.antigravity.mobile.data.model.ScheduledPromptItem?>,
    val btwAnchorStepIndexState: MutableState<Int?>,
    val btwAnchorPreviewState: MutableState<String?>,
    val btwSelectedQuoteState: MutableState<String?>,
    val pendingForkStepIndexState: MutableState<Int?>,
    val showSharedBranchContextState: MutableState<Boolean>,
    val showPromoteSideQuestionDialogState: MutableState<Boolean>,
    val selectedGitHubPRUrlState: MutableState<String?>,
    val hostBrowserTakeoverUrlState: MutableState<String?>,
    val pendingExternalLinkState: MutableState<com.antigravity.mobile.ui.components.PendingExternalLinkAction?>,
    val pendingExternalLinkFromModalState: MutableState<Boolean>,
    val textCopiedHintVisibleState: MutableState<Boolean>,
    val textCopiedHintMessageState: MutableState<String>,
    val textCopiedHintNonceState: MutableIntState,
    val hasAutoFocusedForSessionState: MutableState<Boolean>,
    val initialKeyboardLatchState: MutableState<Boolean>
) {
    var preserveScrollOnReturn by preserveScrollOnReturnState
    var viewportShrinkScrollJob by viewportShrinkScrollJobState
    var isInputFocused by isInputFocusedState
    var isExpandedInputFocused by isExpandedInputFocusedState
    var showNavigatorSheet by showNavigatorSheetState
    var showMcpSkillsSheet by showMcpSkillsSheetState
    var mcpSkillsInitialTabOverride by mcpSkillsInitialTabOverrideState
    var showSwarmSheet by showSwarmSheetState
    var swarmBannerVisVersion by swarmBannerVisVersionState
    var showContextAuditSheet by showContextAuditSheetState
    var showErrorTroubleshootSheet by showErrorTroubleshootSheetState
    var showSendQueuedNowConfirmDialog by showSendQueuedNowConfirmDialogState
    var queuedItemToSendNow by queuedItemToSendNowState
    var pendingSendAllMergedConfirm by pendingSendAllMergedConfirmState
    var pendingForceImmediateDraftConfirm by pendingForceImmediateDraftConfirmState
    var showWorkflowTemplateSheet by showWorkflowTemplateSheetState
    var workflowSheetStartEditing by workflowSheetStartEditingState
    var workflowTemplates by workflowTemplatesState
    var isInputExpanded by isInputExpandedState
    var selectedWorkflowSubagent by selectedWorkflowSubagentState
    var lockedTurnIndex by lockedTurnIndexState
    var jumpingToTurnIndex by jumpingToTurnIndexState
    var highlightedTurnMessageId by highlightedTurnMessageIdState
    var activeTurnJumpJob by activeTurnJumpJobState
    var activeVideoPreview by activeVideoPreviewState
    var shownModelTipThisVisit by shownModelTipThisVisitState
    var showToolsPermissionTip by showToolsPermissionTipState
    var toolsButtonBoundsInRoot by toolsButtonBoundsInRootState
    var hasInitiallyAligned by hasInitiallyAlignedState
    var hasUserInteracted by hasUserInteractedState
    var hasUserManuallyScrolledThisVisit by hasUserManuallyScrolledThisVisitState
    var wasUserScrollingDown by wasUserScrollingDownState
    var stepperAlphaTarget by stepperAlphaTargetState
    var refreshTriggerToken by refreshTriggerTokenState
    var showAttachmentSheet by showAttachmentSheetState
    var showVoiceTroubleshootBubble by showVoiceTroubleshootBubbleState
    var phase3Notice by phase3NoticeState
    var isOverviewHubExpanded by isOverviewHubExpandedState
    var rootBoxTopLeftInRoot by rootBoxTopLeftInRootState
    var rootBoxSize by rootBoxSizeState
    var plusButtonOffsetInRoot by plusButtonOffsetInRootState
    var showStopTaskConfirmDialog by showStopTaskConfirmDialogState
    var showPermissionMenu by showPermissionMenuState
    var pendingTurboModeConfirm by pendingTurboModeConfirmState
    var showBtwSheet by showBtwSheetState
    var showSchedulePromptDialog by showSchedulePromptDialogState
    var editingScheduledPrompt by editingScheduledPromptState
    var btwAnchorStepIndex by btwAnchorStepIndexState
    var btwAnchorPreview by btwAnchorPreviewState
    var btwSelectedQuote by btwSelectedQuoteState
    var pendingForkStepIndex by pendingForkStepIndexState
    var showSharedBranchContext by showSharedBranchContextState
    var showPromoteSideQuestionDialog by showPromoteSideQuestionDialogState
    var selectedGitHubPRUrl by selectedGitHubPRUrlState
    var hostBrowserTakeoverUrl by hostBrowserTakeoverUrlState
    var pendingExternalLink by pendingExternalLinkState
    var pendingExternalLinkFromModal by pendingExternalLinkFromModalState
    var textCopiedHintVisible by textCopiedHintVisibleState
    var textCopiedHintMessage by textCopiedHintMessageState
    var textCopiedHintNonce by textCopiedHintNonceState
    var hasAutoFocusedForSession by hasAutoFocusedForSessionState
    var initialKeyboardLatch by initialKeyboardLatchState

    val effectiveSwarmCascadeId: String
        get() = uiState.cascadeId.ifBlank { cascadeId }

    val isSwarmBannerHidden: Boolean
        get() {
            val unusedVersion = swarmBannerVisVersion
            if (unusedVersion < 0) return false
            val brief = uiState.swarmBrief ?: return false
            if (!brief.active) return false
            return com.antigravity.mobile.data.service.SwarmBannerVisibilityStore
                .shared(context)
                .peekHidden(effectiveSwarmCascadeId, brief)
        }

    val isShowingSwarmBanner: Boolean
        get() {
            val brief = uiState.swarmBrief ?: return false
            return brief.active && !isSwarmBannerHidden
        }

    fun toggleSwarmBannerVisibility(showToastOnHide: Boolean) {
        val brief = uiState.swarmBrief ?: return
        if (!brief.active) return
        val store = com.antigravity.mobile.data.service.SwarmBannerVisibilityStore.shared(context)
        val cid = effectiveSwarmCascadeId
        val shouldShow = !isShowingSwarmBanner
        if (shouldShow) {
            store.show(cid)
        } else {
            store.hide(cid, brief)
            if (showToastOnHide) {
                phase3Notice = "已隐藏蜂群横幅 · 可在右上角重新打开".loc
            }
        }
        swarmBannerVisVersion += 1
    }
}
