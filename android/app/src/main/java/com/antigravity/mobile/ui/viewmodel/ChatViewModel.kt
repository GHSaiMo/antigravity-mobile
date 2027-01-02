package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.util.Base64
import android.util.Log
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.ConnectionStatus
import com.antigravity.mobile.data.service.DocumentCacheManager
import com.antigravity.mobile.data.service.DraftSyncManager
import com.antigravity.mobile.data.service.LiveActivityNotificationManager
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.RemoteDraftUpdate
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.data.service.fetchGitHubActionsRuns
import com.antigravity.mobile.data.service.toggleGitHubActionsWatch
import com.antigravity.mobile.ui.components.ImageViewerData
import com.antigravity.mobile.ui.components.ImageViewerItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.delay
import java.io.ByteArrayOutputStream
import java.net.URLDecoder
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.UUID
import kotlin.math.roundToInt

data class AttachmentImage(
    val id: String = UUID.randomUUID().toString(),
    val uri: Uri,
    val bitmap: Bitmap? = null,
    val byteArray: ByteArray,
    val mimeType: String = "image/jpeg",
    val attachmentId: String? = null,
    val sha256: String = "",
    val filename: String = "",
    val gatewayPath: String = "",
    val sizeBytes: Long = byteArray.size.toLong(),
    val estimatedTokens: Int = 0,
    val isThumbOnly: Boolean = false
) {
    fun toPersistedMeta(): PersistedDraftImageMeta = PersistedDraftImageMeta(
        attachmentId = attachmentId,
        sha256 = sha256.ifBlank { if (byteArray.isNotEmpty()) DraftSyncHelpers.sha256Hex(byteArray) else "" },
        filename = filename,
        mimeType = mimeType,
        sizeBytes = sizeBytes.takeIf { it > 0L } ?: byteArray.size.toLong(),
        gatewayPath = gatewayPath,
        estimatedTokens = estimatedTokens,
        isThumbOnly = isThumbOnly
    )

    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (javaClass != other?.javaClass) return false
        other as AttachmentImage
        return id == other.id
    }

    override fun hashCode(): Int = id.hashCode()
}

data class PendingOptimisticQueueItem(
    val id: String,
    val text: String,
    val media: List<String>? = null,
    val imageUrls: List<String>? = null,
    val createdAt: Long = System.currentTimeMillis(),
    val enqueuedAfterMessageId: String? = null,
    /** 随消息发给网关的客户端 id，用来在服务端队列里精确认出这一条。 */
    val clientMessageId: String? = null
)

data class QueuedMessageTombstone(
    val id: String?,
    val text: String,
    val deletedAt: Long = System.currentTimeMillis(),
    val clientMessageId: String? = null
)

@androidx.compose.runtime.Immutable
enum class MessageDeliveryStatus {
    SENDING,
    DELIVERED,
    CONFIRMING
}

data class FailedDocumentDownload(
    val uri: String,
    val fileName: String,
    val displayTitle: String,
    val cascadeIdOverride: String? = null
)

data class ChatUiState(
    val cascadeId: String = "",
    val title: String = "会话详情".loc,
    val workspaceName: String = "",
    val workspaceFolder: String? = null,
    val draftProject: ProjectItem? = null,
    val messages: List<GatewayMessageItem> = emptyList(),
    val runningTasks: List<RunningTaskItem> = emptyList(),
    val globalBackgroundTasks: List<GlobalBackgroundTaskItem> = emptyList(),
    /** 本会话派发的子代理（来自 stream，不入缓存）。 */
    val subagents: List<SubagentItem> = emptyList(),
    /** 网关汇总的活跃子代理标记（包含嵌套后代/工作流子代理）。 */
    val hasRunningSubagents: Boolean = false,
    /** 本会话关联的 Swarm 蜂群状态（来自 stream）。 */
    val swarmBrief: SwarmBrief? = null,
    /** 当前会话的受限访客外链分享状态（Refined Variant A + B1-B5）。 */
    val activeGuestShare: GuestShareState? = null,
    val isGuestShareBusy: Boolean = false,
    val guestShareCreatePrompt: GuestShareCreatePrompt? = null,
    val guestShareRiskPrompt: GuestShareElevatedRiskPrompt? = null,
    /** 非空说明当前会话本身就是子代理，界面只读。 */
    val parentConversationId: String? = null,
    val subagentRole: String? = null,
    val subagentModel: String? = null,
    val queuedMessages: List<QueuedMessageItem> = emptyList(),
    val scheduledMessages: List<ScheduledPromptItem> = emptyList(),
    val scheduledGraceWindowSec: Int = 1200,
    val queueDeliveryMode: String = "merge",
    val managedQueueEnabled: Boolean = false,
    val deliveryStrategy: String = "queue",
    val isLoading: Boolean = false,
    val isNewConversation: Boolean = false,
    val isRunning: Boolean = false,
    val isAwaitingResponse: Boolean = false,
    val isPostSendStopGuarded: Boolean = false,
    val selectedImages: List<AttachmentImage> = emptyList(),
    val selectedFiles: List<AttachmentFile> = emptyList(),
    val attachmentNotice: String? = null,
    val pendingOversizedVideos: List<PendingOversizedVideo> = emptyList(),
    val canProceed: Boolean = false,
    val proceedArtifactUri: String? = null,
    val pendingInteraction: PendingInteraction? = null,
    val activeModel: String = ModelDefaults.FALLBACK_GEMINI,
    /** 网关给出的模型完整展示名；为空时界面回退到由 id 推断的名称。 */
    val activeModelName: String? = null,
    /** 会话发起时间（ISO-8601），用于长图分享等场景。 */
    val startedAt: String? = null,
    val connectionStatus: ConnectionStatus = ConnectionStatus.DISCONNECTED,
    val errorMessage: String? = null,
    val trajectoryErrorSourceMessage: String? = null,
    val trajectoryErrorKind: String? = null,
    val isLatestMessageError: Boolean = false,
    val markdownViewerData: MarkdownFileViewerData? = null,
    val imageViewerData: ImageViewerData? = null,
    val isDownloadingDocument: Boolean = false,
    val downloadingDocumentName: String = "",
    val downloadProgress: Float = 0f,
    val failedDocumentDownload: FailedDocumentDownload? = null,
    val previewDocumentFile: java.io.File? = null,
    val previewDocumentTitle: String = "",
    val weChatArchiveItem: WeChatArchiveSessionItem? = null,
    val hasMore: Boolean = false,
    val nextOffset: Int = 0,
    val historyEpoch: String? = null,
    val isLoadingOlder: Boolean = false,
    val turnOutline: List<TurnOutlineItem> = emptyList(),
    val stepCount: Int = 0,
    val totalTools: Int = 0,
    val duration: String = "",
    val cascadeConfigRaw: String? = null,
    val revertPreview: RevertPreviewResponse? = null,
    val activeUndoMessage: GatewayMessageItem? = null,
    val showConfirmUndoSheet: Boolean = false,
    val isReverting: Boolean = false,
    val isLoadingRevertPreview: Boolean = false,
    val undoErrorMessage: String? = null,
    val slashCommands: List<SlashCommandOption> = emptyList(),
    val isLoadingSlashCommands: Boolean = false,
    /** 输入框里已选中的斜杠命令列表（按选择顺序排在快捷栏），发送时随消息一起带上。 */
    val selectedSlashCommands: List<SlashCommandOption> = emptyList(),
    val changesSheet: ChangesSheetState? = null,
    val gitSheet: GitSheetState? = null,
    /** Commit / Changes 快捷按钮的动态可见性：会话没有 Git 工作区、或没有文件变动及 PR 时不显示。 */
    val hasGitChanges: Boolean = false,
    val hasUncommittedFiles: Boolean = false,
    val gitBranch: String? = null,
    val uncommittedFileCount: Int = 0,
    val gitChipLabel: String = "Commit",
    val hasSessionChanges: Boolean = false,
    /** Antigravity 2.30.0 GetChapterTitles 生成的章节标题缓存（key: "start:end" 或 "start:s"）。 */
    val chapterTitles: Map<String, String> = emptyMap(),
    val isLoadingChapterTitles: Boolean = false,
    val focusInputTrigger: Int = 0,
    val contextMeter: ContextMeterItem? = null,
    val suggestedResponses: List<String> = emptyList(),
    val suggestedResponseSource: String = "",
    val dismissedPredictedSuggestion: String? = null,
    val activeFocus: String? = null,
    val activeFocusStartedAt: String? = null,
    val activePlan: StepPlanItem? = null,
    val selectedContextItems: List<ContextMentionItem> = emptyList(),
    val mentionCandidates: List<ContextMentionItem> = emptyList(),
    val mentionQuery: String = "",
    val isLoadingMentions: Boolean = false,
    val showMentionPicker: Boolean = false,
    val permissionState: PermissionStateResponse = PermissionStateResponse(),
    val localDraftPermissionMode: String? = null,
    val trustStatus: ProjectTrustStatusResponse? = null,
    val isUpdatingTrust: Boolean = false,
    val branchOrigin: SideQuestionOrigin? = null,
    val sideQuestions: List<SideQuestionCardItem> = emptyList(),
    val ciRuns: List<CIRunItem> = emptyList(),
    val hiddenCIRunKeys: Set<String> = emptySet(),
    val isStartingBtw: Boolean = false,
    val isPromotingSideQuestion: Boolean = false,
    val isScheduledTask: Boolean = false,
    val loadingProgressPercent: Int = 0,
    val loadingStageLabel: String = "",
    val loadingStepDetail: String = "",
    val isShowingCachedMessages: Boolean = false,
    val isEntryCacheKnownStale: Boolean = false,
    val isSyncingLive: Boolean = false,
    val syncFailureWhileCached: String? = null,
    val isRetryingSync: Boolean = false,
    val showJustSyncedPill: Boolean = false,
    val errorDismissed: Boolean = false,
    val interactionDismissed: Boolean = false,
    val proceedDismissed: Boolean = false,
    val messageDeliveryStates: Map<String, MessageDeliveryStatus> = emptyMap(),
    val inFlightQueueClientIds: Set<String> = emptySet(),
    val recentlyDeliveredQueueClientIds: Set<String> = emptySet(),
    val confirmingQueueClientIds: Set<String> = emptySet()
) {
    val isActiveErrorFromTrajectory: Boolean
        get() = !errorMessage.isNullOrBlank() &&
            !trajectoryErrorSourceMessage.isNullOrBlank() &&
            errorMessage == trajectoryErrorSourceMessage

    val hasActiveSendDelivery: Boolean
        get() = messageDeliveryStates.isNotEmpty() ||
            inFlightQueueClientIds.isNotEmpty() ||
            confirmingQueueClientIds.isNotEmpty() ||
            recentlyDeliveredQueueClientIds.isNotEmpty()

    fun deliveryStatusFor(msg: GatewayMessageItem): MessageDeliveryStatus? {
        if (!msg.isUser) return null
        messageDeliveryStates[msg.id]?.let { return it }
        val cid = msg.clientMessageId?.trim().orEmpty()
        if (cid.isNotEmpty()) {
            messageDeliveryStates["cid:$cid"]?.let { return it }
        }
        return null
    }
    val isPredictedSuggestion: Boolean
        get() = suggestedResponseSource == "predicted"

    val isPermissionDraftSession: Boolean
        get() = cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")

    val effectiveConversationPermissionMode: String
        get() = if (isPermissionDraftSession && !localDraftPermissionMode.isNullOrBlank()) {
            PermissionStateResponse.canonicalMode(localDraftPermissionMode)
        } else {
            permissionState.effectiveMode
        }

    val isConversationPermissionOverridden: Boolean
        get() = if (isPermissionDraftSession && !localDraftPermissionMode.isNullOrBlank()) {
            true
        } else {
            permissionState.hasConversationOverride
        }

    val conversationPermissionCompactLabel: String
        get() = PermissionStateResponse.compactLabel(effectiveConversationPermissionMode)

    fun isScheduledTaskPromptMessage(msg: GatewayMessageItem): Boolean {
        if (!msg.isUser) return false
        if (msg.isScheduledTask) return true
        if (!isScheduledTask || hasMore || !parentConversationId.isNullOrBlank()) return false
        val origin = branchOrigin
        if (origin != null && origin.isSideQuestion) {
            val stepIdx = msg.effectiveStepIndex
            if (stepIdx != null && stepIdx >= origin.forkStepIndex) return false
        }
        if (!msg.clientMessageId.isNullOrBlank()) return false
        return messages.firstOrNull { it.isUser }?.id == msg.id
    }
}

class ChatViewModel(
    internal val apiClient: ApiClient,
    internal val wsClient: StreamWebSocketClient,
    internal val prefs: PreferencesManager? = null,
    internal val documentCacheManager: DocumentCacheManager? = null,
    internal val liveActivityManager: LiveActivityNotificationManager? = null,
    internal val cacheManager: CacheManager? = null,
    internal val draftSyncManager: DraftSyncManager? = null
) : ViewModel() {

    internal val _uiState = MutableStateFlow(ChatUiState())
    val uiState: StateFlow<ChatUiState> = _uiState.asStateFlow()

    internal val _activeDraftConflict = MutableStateFlow<DraftConflictState?>(null)
    val activeDraftConflict: StateFlow<DraftConflictState?> = _activeDraftConflict.asStateFlow()

    internal var coldSessionLoadJob: kotlinx.coroutines.Job? = null
    internal var loadOlderJob: kotlinx.coroutines.Job? = null
    internal var refreshMessagesJob: kotlinx.coroutines.Job? = null
    internal var justSyncedDismissJob: kotlinx.coroutines.Job? = null
    internal var deferredCachedPillJob: kotlinx.coroutines.Job? = null
    internal val deliveryClearJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    internal val queueDeliveryClearJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()

    internal fun cancelTransientSessionJobs() {
        coldSessionLoadJob?.cancel()
        coldSessionLoadJob = null
        loadOlderJob?.cancel()
        loadOlderJob = null
        refreshMessagesJob?.cancel()
        refreshMessagesJob = null
        justSyncedDismissJob?.cancel()
        justSyncedDismissJob = null
        deferredCachedPillJob?.cancel()
        deferredCachedPillJob = null
        postSendStopGuardJob?.cancel()
        postSendStopGuardJob = null
        mentionSearchJob?.cancel()
        mentionSearchJob = null
        deliveryClearJobs.values.forEach { it.cancel() }
        deliveryClearJobs.clear()
        queueDeliveryClearJobs.values.forEach { it.cancel() }
        queueDeliveryClearJobs.clear()
        inFlightSendingQueueIds.clear()
        inFlightScheduledActionIds.clear()
        isDispatchingMergedQueue = false
    }

    internal fun deliveryKeysFor(msg: GatewayMessageItem): List<String> {
        val keys = mutableListOf<String>()
        if (msg.id.isNotBlank()) keys.add(msg.id)
        val cid = msg.clientMessageId?.trim().orEmpty()
        if (cid.isNotEmpty()) keys.add("cid:$cid")
        return keys
    }

    internal fun setMessageDeliveryStatus(
        status: MessageDeliveryStatus?,
        keys: List<String>,
        autoClearAfterMs: Long? = null
    ) {
        val cleanKeys = keys.filter { it.isNotBlank() }
        if (cleanKeys.isEmpty()) return
        val expectedGen = sessionGeneration
        for (key in cleanKeys) {
            deliveryClearJobs.remove(key)?.cancel()
            if (status != null && autoClearAfterMs != null && autoClearAfterMs > 0L) {
                deliveryClearJobs[key] = viewModelScope.launch {
                    kotlinx.coroutines.delay(autoClearAfterMs)
                    deliveryClearJobs.remove(key)
                    if (sessionGeneration != expectedGen) return@launch
                    _uiState.update { state ->
                        if (!state.messageDeliveryStates.containsKey(key)) state
                        else state.copy(messageDeliveryStates = state.messageDeliveryStates - key)
                    }
                }
            }
        }
        _uiState.update { state ->
            val updated = state.messageDeliveryStates.toMutableMap()
            for (key in cleanKeys) {
                if (status != null) {
                    updated[key] = status
                } else {
                    updated.remove(key)
                }
            }
            state.copy(messageDeliveryStates = updated)
        }
    }

    internal fun markQueueItemInFlight(clientMessageId: String, inFlight: Boolean) {
        val cid = clientMessageId.trim()
        if (cid.isEmpty()) return
        _uiState.update { state ->
            val cur = state.inFlightQueueClientIds
            val next = if (inFlight) cur + cid else cur - cid
            if (next == cur) state else state.copy(inFlightQueueClientIds = next)
        }
    }

    internal fun markQueueItemConfirming(clientMessageId: String) {
        val cid = clientMessageId.trim()
        if (cid.isEmpty()) return
        _uiState.update { state ->
            state.copy(
                inFlightQueueClientIds = state.inFlightQueueClientIds - cid,
                confirmingQueueClientIds = state.confirmingQueueClientIds + cid
            )
        }
    }

    internal fun markQueueItemDelivered(clientMessageId: String, holdMs: Long = 3500L) {
        val cid = clientMessageId.trim()
        if (cid.isEmpty()) return
        val expectedGen = sessionGeneration
        queueDeliveryClearJobs.remove(cid)?.cancel()
        _uiState.update { state ->
            state.copy(
                inFlightQueueClientIds = state.inFlightQueueClientIds - cid,
                confirmingQueueClientIds = state.confirmingQueueClientIds - cid,
                recentlyDeliveredQueueClientIds = state.recentlyDeliveredQueueClientIds + cid
            )
        }
        queueDeliveryClearJobs[cid] = viewModelScope.launch {
            kotlinx.coroutines.delay(holdMs)
            queueDeliveryClearJobs.remove(cid)
            if (sessionGeneration != expectedGen) return@launch
            _uiState.update { state ->
                if (!state.recentlyDeliveredQueueClientIds.contains(cid)) state
                else state.copy(recentlyDeliveredQueueClientIds = state.recentlyDeliveredQueueClientIds - cid)
            }
        }
    }

    internal fun triggerJustSyncedPillIfNeeded(wasVisible: Boolean) {
        deferredCachedPillJob?.cancel()
        deferredCachedPillJob = null
        if (!wasVisible || _uiState.value.messages.isEmpty() || _uiState.value.hasActiveSendDelivery) return
        val expectedGen = sessionGeneration
        justSyncedDismissJob?.cancel()
        _uiState.update { it.copy(showJustSyncedPill = true) }
        justSyncedDismissJob = viewModelScope.launch {
            kotlinx.coroutines.delay(550L)
            if (sessionGeneration != expectedGen) return@launch
            _uiState.update { it.copy(showJustSyncedPill = false) }
        }
    }

    internal fun isCancellationThrowable(error: Throwable): Boolean {
        if (error is kotlinx.coroutines.CancellationException) return true
        val msg = error.message?.lowercase(java.util.Locale.ROOT).orEmpty()
        return msg.contains("canceled") ||
            msg.contains("cancelled") ||
            msg.contains("已取消") ||
            msg.contains("キャンセル") ||
            msg.contains("iptal") ||
            msg.contains("đã hủy") ||
            msg.contains("bị hủy") ||
            msg.contains("취소됨") ||
            msg.contains("취소되었") ||
            msg.contains("취소됐") ||
            msg.contains("cancelad")
    }

    internal fun refreshActiveDraftConflict() {
        val mgr = draftSyncManager
        val cid = _uiState.value.cascadeId
        if (mgr == null || cid.isBlank()) {
            _activeDraftConflict.value = null
            return
        }
        val sk = mgr.scopeKeyFor(cid)
        _activeDraftConflict.value = if (sk != null) mgr.conflicts.value[sk] else null
    }

    fun onComposerFocusChanged(focused: Boolean) {
        draftSyncManager?.setComposerFocused(focused)
    }

    fun resolveDraftConflictUseRemote() {
        val cid = _uiState.value.cascadeId
        val sk = draftSyncManager?.scopeKeyFor(cid) ?: return
        draftSyncManager.resolveConflictUseRemote(sk)
    }

    fun resolveDraftConflictKeepLocal() {
        val cid = _uiState.value.cascadeId
        val sk = draftSyncManager?.scopeKeyFor(cid) ?: return
        draftSyncManager.resolveConflictKeepLocal(sk)
    }

    fun resolveDraftConflictMergeBoth() {
        val cid = _uiState.value.cascadeId
        val sk = draftSyncManager?.scopeKeyFor(cid) ?: return
        draftSyncManager.resolveConflictMergeBoth(sk)
    }

    fun attachmentPreviewUrl(attachmentId: String, previewThumb: Boolean = true): String? =
        apiClient.attachmentPreviewUrl(attachmentId, previewThumb)

    fun dismissPredictedSuggestion(text: String) {
        val current = _uiState.value
        val updatedSuggestions = if (current.suggestedResponses.size > 1) {
            current.suggestedResponses.filter { it != text }
        } else {
            current.suggestedResponses
        }
        _uiState.value = current.copy(
            suggestedResponses = updatedSuggestions,
            dismissedPredictedSuggestion = text
        )
    }

    internal val _inputText = MutableStateFlow("")
    val inputText: StateFlow<String> = _inputText.asStateFlow()

    internal val _scrollToBottomTrigger = MutableStateFlow(0)
    val scrollToBottomTrigger: StateFlow<Int> = _scrollToBottomTrigger.asStateFlow()

    internal val _entryLoadCompletedTick = MutableStateFlow(0)
    val entryLoadCompletedTick: StateFlow<Int> = _entryLoadCompletedTick.asStateFlow()

    /**
     * Dedicated monotonic flow for active document download progress (0f..1f).
     * Kept separate from [_uiState] so concurrent Main/IO UI state updates can never
     * clobber or roll back the progress bar.
     */
    internal val _documentDownloadProgress = MutableStateFlow(0f)
    val documentDownloadProgress: StateFlow<Float> = _documentDownloadProgress.asStateFlow()

    @Volatile
    internal var documentDownloadSessionId: Long = 0L

    var isUnreadOnEntry: Boolean = false
        internal set

    var initialConversationStatus: ConversationStatus? = null
        internal set

    internal var expectedStepCountOnEntry: Int = 0
    internal var hasDeliveredFirstLiveSyncTick: Boolean = false

    var hasVisitedLocallyOnEntry: Boolean = false
        internal set

    var localViewTimeOnEntry: Long = 0L
        internal set

    var initialBookmarkOnEntry: ChatScrollBookmark? = null
        internal set

    var currentDraftProject: ProjectItem? = null
        internal set

    internal val _draftSwitchProjects = MutableStateFlow<List<ProjectItem>>(emptyList())
    val draftSwitchProjects: StateFlow<List<ProjectItem>> = _draftSwitchProjects.asStateFlow()

    internal val _isLoadingDraftSwitchProjects = MutableStateFlow(false)
    val isLoadingDraftSwitchProjects: StateFlow<Boolean> = _isLoadingDraftSwitchProjects.asStateFlow()

    internal var draftSwitchProjectsFetchJob: Job? = null
    internal var lastDraftSwitchProjectsFetchAtMs: Long = 0L
    internal var lastDraftSwitchProjectsFetchEpoch: Long = -1L

    /** 草稿转正式会话后保留真实工作区身份，避免「在此工作区新开会话」丢失工作区归属。 */
    var materializedProject: ProjectItem? = null
        internal set

    val activeWorkspaceProject: ProjectItem?
        get() = currentDraftProject ?: materializedProject

    internal var lastAttentionRev: Long = 0L
    internal var attentionDismissInFlightCount: Int = 0

    internal data class ResolvedAttentionFlags(
        val errorDismissed: Boolean,
        val interactionDismissed: Boolean,
        val proceedDismissed: Boolean
    )

    internal fun resolveIncomingAttentionFlags(
        incomingErrorDismissed: Boolean,
        incomingInteractionDismissed: Boolean,
        incomingProceedDismissed: Boolean,
        incomingRev: Long
    ): ResolvedAttentionFlags {
        val cur = _uiState.value
        val staleRev = (incomingRev > 0L && incomingRev < lastAttentionRev) ||
            (incomingRev <= 0L && lastAttentionRev > 0L)
        if (staleRev || attentionDismissInFlightCount > 0) {
            return ResolvedAttentionFlags(
                errorDismissed = cur.errorDismissed || incomingErrorDismissed,
                interactionDismissed = cur.interactionDismissed || incomingInteractionDismissed,
                proceedDismissed = cur.proceedDismissed || incomingProceedDismissed
            )
        }
        if (incomingRev > lastAttentionRev) {
            lastAttentionRev = incomingRev
        }
        return ResolvedAttentionFlags(
            errorDismissed = incomingErrorDismissed,
            interactionDismissed = incomingInteractionDismissed,
            proceedDismissed = incomingProceedDismissed
        )
    }

    internal var slashCommandsLoadedScopeKey: String = ""
    internal var slashCommandsInFlightScopeKey: String = ""

    internal var permissionRequestGen: Int = 0
    internal var lastConfirmedPermissionState: PermissionStateResponse? = null
    internal var postSendStopGuardJob: Job? = null
    internal var isMentionPickerManual: Boolean = false
    internal var isMentionPickerDismissedForCurrentAt: Boolean = false

    fun armPostSendStopGuard(durationMs: Long = 650L) {
        postSendStopGuardJob?.cancel()
        val expectedGen = sessionGeneration
        _uiState.update { it.copy(isPostSendStopGuarded = true) }
        postSendStopGuardJob = viewModelScope.launch {
            delay(durationMs)
            if (sessionGeneration != expectedGen) return@launch
            _uiState.update { it.copy(isPostSendStopGuarded = false) }
        }
    }

    fun clearPostSendStopGuard() {
        postSendStopGuardJob?.cancel()
        postSendStopGuardJob = null
        _uiState.update { if (it.isPostSendStopGuarded) it.copy(isPostSendStopGuarded = false) else it }
    }

    /**
     * 后台新回复进入时的阅读起点锚点（规则 3 + 边界 3）：
     * 1. 若最新一轮中存在用户刚刚发送的消息且其后已有新回复/结果，定位到该用户消息顶部；
     * 2. 若最新一轮消息超过默认尾窗（15 条）导致用户消息不在当前列表，绝不回退到窗口第一条，
     *    改为降级定位到本轮最后一条 Agent 文本结论开头；若仍无则返回 null（由调用方安全落最底部）。
     */
    fun turnStartAnchorMessageId(visibleMessages: List<GatewayMessageItem>): String? {
        if (visibleMessages.isEmpty()) return null
        if (visibleMessages.lastOrNull()?.isUser == true) return null
        val lastUserIdx = visibleMessages.indexOfLast { it.isUser }
        if (lastUserIdx >= 0) {
            return if (lastUserIdx < visibleMessages.size - 1) {
                visibleMessages[lastUserIdx].id
            } else {
                null
            }
        }
        return visibleMessages.lastOrNull { it.isAgent }?.id
    }

    val confirmedMaxStepIndex: Int
        get() = maxStepIndexOf(_uiState.value.messages)

    val lastConfirmedMessageId: String?
        get() = _uiState.value.messages.lastOrNull {
            !it.id.startsWith("opt_") && !it.id.startsWith("optimistic-")
        }?.id

    private var lastUpstreamReadCascadeId: String? = null
    private var lastUpstreamReadModTime: String? = null
    private var lastUpstreamReadAtMs: Long = 0L

    fun markLocallyViewedNow(cascadeId: String, forceUpstream: Boolean = false) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
        if (_uiState.value.cascadeId == cascadeId && _uiState.value.branchOrigin?.isSideQuestion == true) return
        val modStr = currentLastModifiedTime
        val modTime = modStr?.let { ConversationItem.parseIsoDate(it) } ?: 0L
        val nowMs = System.currentTimeMillis()
        val viewTime = maxOf(nowMs, modTime + 1000L)
        prefs?.setLastViewTime(cascadeId, viewTime)
        val sameRecent = !forceUpstream &&
            lastUpstreamReadCascadeId == cascadeId &&
            lastUpstreamReadModTime == modStr &&
            (nowMs - lastUpstreamReadAtMs) < 2000L
        if (!sameRecent) {
            lastUpstreamReadCascadeId = cascadeId
            lastUpstreamReadModTime = modStr
            lastUpstreamReadAtMs = nowMs
            viewModelScope.launch {
                apiClient.markConversationAsRead(cascadeId, viewTime)
            }
        }
    }

    val latestAgentMessageId: String?
        get() {
            val msgs = _uiState.value.messages
            val lastUserIdx = msgs.indexOfLast { it.isUser }
            if (lastUserIdx >= 0) {
                val subsequent = msgs.subList(lastUserIdx + 1, msgs.size)
                return subsequent.firstOrNull { it.isAgent }?.id
            }
            return msgs.lastOrNull { it.isAgent }?.id
        }

    val latestTurnStartMessageId: String?
        get() = turnStartAnchorMessageId(_uiState.value.messages)

    val shouldScrollToTurnStartOnEntry: Boolean
        get() {
            val state = _uiState.value
            val isActivelyRunning = state.isRunning || state.isAwaitingResponse || state.runningTasks.hasBlockingTasks || (initialConversationStatus?.isRunning == true)
            if (isActivelyRunning) return false
            if (!hasVisitedLocallyOnEntry) return false
            if (state.messages.lastOrNull()?.isUser == true) return false
            if (turnStartAnchorMessageId(state.messages) == null) return false
            val hasErrorState = state.isLatestMessageError || (initialConversationStatus?.isError == true)
            val hasActionState = state.canProceed || state.pendingInteraction != null || (initialConversationStatus?.needsAction == true)
            return isUnreadOnEntry || hasErrorState || hasActionState
        }

    internal val _isRefreshing = MutableStateFlow(false)
    val isRefreshing: StateFlow<Boolean> = _isRefreshing.asStateFlow()

    var onConversationUpdated: ((ConversationItem) -> Unit)? = null
    var onConversationDeleted: ((String) -> Unit)? = null

    @Volatile internal var wsJob: Job? = null
    @Volatile internal var fetchJob: Job? = null
    @Volatile internal var refreshJob: Job? = null
    @Volatile internal var foregroundResumeJob: Job? = null
    @Volatile internal var runningFallbackPollJob: Job? = null
    @Volatile internal var backgroundDisconnectJob: Job? = null
    @Volatile internal var isAppInBackground: Boolean = false
    @Volatile internal var isStreamDetached: Boolean = false
    @Volatile internal var sessionGeneration: Long = 0L
    /** Injectable delay used by background grace timer so unit tests can drive expiry deterministically. */
    internal var backgroundGraceDelay: suspend (Long) -> Unit = { delayMs -> delay(delayMs) }
    internal var mentionSearchJob: Job? = null
    internal var undoPreviewJob: Job? = null
    internal var pendingOptimisticMessageId: String? = null
    internal var knownServerMessageIds: Set<String> = emptySet()
    internal var preSendMaxStepIndex: Int = -1
    internal var lastLocalSendAtMs: Long = 0L
    internal var awaitingStartedAtMs: Long = 0L
    internal var revertedStepFloor: Int? = null
    internal var revertedStepFloorUntilMs: Long = 0L

    internal fun filterActiveRevertFloor(list: List<GatewayMessageItem>): List<GatewayMessageItem> {
        val floor = revertedStepFloor ?: return list
        if (System.currentTimeMillis() >= revertedStepFloorUntilMs) {
            revertedStepFloor = null
            revertedStepFloorUntilMs = 0L
            return list
        }
        return list.filter { msg ->
            val idx = msg.stepIndex ?: extractStepIndex(msg.id)
            idx == null || idx < floor
        }
    }

    internal fun maxStepIndexOf(messages: List<GatewayMessageItem>): Int {
        return messages
            .filterNot { it.id.startsWith("opt_") || it.id.startsWith("optimistic-") }
            .mapNotNull { it.stepIndex ?: extractStepIndex(it.id) }
            .maxOrNull() ?: -1
    }

    internal fun shouldIgnoreStaleStepRegression(
        incomingMaxStep: Int,
        clientMaxStep: Int,
        allowExplicitReset: Boolean = false
    ): Boolean {
        if (incomingMaxStep >= clientMaxStep) return false
        val recentlySent = lastLocalSendAtMs > 0L && (System.currentTimeMillis() - lastLocalSendAtMs) < 8_000L
        if (allowExplicitReset && pendingOptimisticMessageId == null && !recentlySent) {
            return false
        }
        return pendingOptimisticMessageId != null || _uiState.value.isAwaitingResponse || recentlySent
    }
    internal var hasObservedServerRunningForAwaiting: Boolean = false
    internal var currentLastModifiedTime: String? = null
    internal val pendingOptimisticQueueItems = mutableListOf<PendingOptimisticQueueItem>()
    internal val deletedQueueTombstones = mutableListOf<QueuedMessageTombstone>()
    internal val inFlightDeletingQueueIds = mutableSetOf<String>()
    internal val inFlightSendingQueueIds = mutableSetOf<String>()
    internal val inFlightScheduledActionIds: MutableSet<String> = java.util.Collections.synchronizedSet(mutableSetOf())
    internal var cachedQuotaSnapshotForSchedule: Pair<Long, CockpitQuotaResponse>? = null
    internal var isDispatchingMergedQueue: Boolean = false
    internal val inFlightQueueUploadJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    internal val cancelledQueueClientIds: MutableSet<String> = java.util.Collections.synchronizedSet(mutableSetOf<String>())
    internal val stoppedTaskKeys = java.util.Collections.synchronizedSet(mutableSetOf<String>())
    internal val fileUploadJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    internal var documentDownloadJob: Job? = null

    var hasUserManuallySelectedModel: Boolean = false
        internal set

    var hasResolvedSessionModel: Boolean = false
        internal set

    init {
        // 新会话首选「设置 › 常用模型」中的常用模型 1
        val defaultModel = prefs?.favoriteModel1 ?: favoriteModel1
        _uiState.value = _uiState.value.copy(activeModel = defaultModel)

        draftSyncManager?.let { mgr ->
            viewModelScope.launch {
                mgr.conflicts.collect { map ->
                    val cid = _uiState.value.cascadeId
                    val sk = if (cid.isNotBlank()) mgr.scopeKeyFor(cid) else null
                    _activeDraftConflict.value = if (sk != null) map[sk] else null
                }
            }
            viewModelScope.launch {
                mgr.activeDraftUpdates.collect { update ->
                    val currentCid = _uiState.value.cascadeId
                    when (update) {
                        is RemoteDraftUpdate.Adopted -> {
                            if (currentCid == update.localCascadeId && draftSyncManager?.isInRestoreGrace(update.localCascadeId) != true) {
                                _inputText.value = update.text
                                val existingByAttId = _uiState.value.selectedImages
                                    .mapNotNull { img -> img.attachmentId?.lowercase()?.let { id -> id to img } }
                                    .toMap()
                                val mappedImages = update.images.mapIndexed { idx, h ->
                                    val attId = h.meta.attachmentId?.trim()?.lowercase()
                                    val reused = attId?.let { existingByAttId[it] }
                                    AttachmentImage(
                                        id = reused?.id ?: (attId?.let { "remote_$it" } ?: "remote_img_$idx"),
                                        uri = reused?.uri ?: Uri.EMPTY,
                                        bitmap = if (reused != null && reused.byteArray.contentEquals(h.bytes)) reused.bitmap else null,
                                        byteArray = h.bytes,
                                        mimeType = h.meta.mimeType.ifBlank { "image/jpeg" },
                                        attachmentId = attId,
                                        sha256 = h.meta.sha256,
                                        filename = h.meta.filename,
                                        gatewayPath = h.meta.gatewayPath,
                                        sizeBytes = h.meta.sizeBytes,
                                        estimatedTokens = h.meta.estimatedTokens,
                                        isThumbOnly = h.meta.isThumbOnly
                                    )
                                }
                                val adoptedIds = update.files.map { it.id }.toSet()
                                val adoptedAttIds = update.files.mapNotNull { it.attachmentId?.trim()?.lowercase() }.toSet()
                                _uiState.update { cur ->
                                    val preservedInFlight = cur.selectedFiles.filter { f ->
                                        val inFlight = f.state == UploadState.COMPRESSING || f.state == UploadState.PENDING || f.state == UploadState.UPLOADING
                                        inFlight && f.id !in adoptedIds && (f.attachmentId.isNullOrBlank() || f.attachmentId.trim().lowercase() !in adoptedAttIds)
                                    }
                                    cur.copy(
                                        selectedImages = mappedImages,
                                        selectedFiles = update.files + preservedInFlight
                                    )
                                }
                            }
                        }
                        is RemoteDraftUpdate.Cleared -> {
                            if (currentCid == update.localCascadeId && draftSyncManager?.isInRestoreGrace(update.localCascadeId) != true) {
                                _inputText.value = ""
                                _uiState.value = _uiState.value.copy(
                                    selectedImages = emptyList(),
                                    selectedFiles = emptyList()
                                )
                            }
                        }
                        is RemoteDraftUpdate.ImageUploaded -> {
                            if (currentCid == update.localCascadeId) {
                                val updatedList = _uiState.value.selectedImages.map { img ->
                                    val imgSha = img.sha256.ifBlank {
                                        if (img.byteArray.isNotEmpty()) DraftSyncHelpers.sha256Hex(img.byteArray) else ""
                                    }
                                    if (img.attachmentId.isNullOrBlank() && imgSha.equals(update.sha256, ignoreCase = true)) {
                                        img.copy(
                                            attachmentId = update.uploaded.id,
                                            sha256 = update.uploaded.sha256.ifBlank { imgSha },
                                            filename = update.uploaded.name.ifBlank { img.filename },
                                            mimeType = update.uploaded.mime.ifBlank { img.mimeType },
                                            sizeBytes = update.uploaded.size.takeIf { it > 0L } ?: img.sizeBytes,
                                            gatewayPath = update.uploaded.path,
                                            estimatedTokens = update.uploaded.estimatedTokens.toInt(),
                                            isThumbOnly = false
                                        )
                                    } else {
                                        img
                                    }
                                }
                                _uiState.value = _uiState.value.copy(selectedImages = updatedList)
                            }
                        }
                    }
                }
            }
        }
    }

    internal fun cancelInFlightQueueUpload(clientMessageId: String?) {
        val cid = clientMessageId?.trim().orEmpty()
        if (cid.isEmpty()) return
        synchronized(cancelledQueueClientIds) {
            if (cancelledQueueClientIds.size > 128) {
                cancelledQueueClientIds.clear()
            }
            cancelledQueueClientIds.add(cid)
        }
        inFlightQueueUploadJobs.remove(cid)?.cancel()
        queueDeliveryClearJobs.remove(cid)?.cancel()
        _uiState.value = _uiState.value.copy(
            inFlightQueueClientIds = _uiState.value.inFlightQueueClientIds - cid,
            confirmingQueueClientIds = _uiState.value.confirmingQueueClientIds - cid,
            recentlyDeliveredQueueClientIds = _uiState.value.recentlyDeliveredQueueClientIds - cid
        )
    }

    fun onInputTextChanged(text: String) {
        _inputText.value = text
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank()) {
            prefs?.setDraftText(cid, text)
            draftSyncManager?.onLocalTextEdited(cid)
        }
    }

    fun clearImages() {
        val removedIds = _uiState.value.selectedImages.mapNotNull { it.attachmentId }
        _uiState.value = _uiState.value.copy(selectedImages = emptyList())
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank()) {
            prefs?.clearDraftImages(cid)
            if (removedIds.isEmpty()) {
                draftSyncManager?.onLocalAttachmentChanged(cid)
            } else {
                removedIds.forEach { attId ->
                    draftSyncManager?.onLocalAttachmentChanged(cid, removedAttachmentId = attId)
                }
            }
        }
    }

    /** 单击胶囊在「设置 › 常用模型」的两个常用模型间快速切换；若当前是第 3 个模型则切回常用模型 1。 */
    fun toggleModel() {
        hasUserManuallySelectedModel = true
        val nextModel = ModelDefaults.toggleFavoriteTarget(
            current = _uiState.value.activeModel,
            favorite1 = favoriteModel1,
            favorite2 = favoriteModel2
        )
        _uiState.value = _uiState.value.copy(activeModel = nextModel, activeModelName = null)
    }

    /** 手动选择具体模型（如长按选择全部模型大类或思考强度）。 */
    fun selectModel(modelId: String) {
        if (_uiState.value.activeModel == modelId) return
        hasUserManuallySelectedModel = true
        _uiState.value = _uiState.value.copy(activeModel = modelId, activeModelName = null)
    }

    internal val currentModelCatalog: com.antigravity.mobile.data.model.ModelsResponse?
        get() = prefs?.modelCatalogFlow?.value ?: prefs?.cachedModelCatalog

    fun syncModel(model: String) {
        if (hasUserManuallySelectedModel) return
        val resolved = ModelDefaults.resolveActive(
            raw = model,
            current = _uiState.value.activeModel,
            geminiDefault = favoriteModel1,
            claudeDefault = favoriteModel2,
            catalog = currentModelCatalog
        )
        val downgraded = !resolved.equals(model.trim(), ignoreCase = true)
        _uiState.value = _uiState.value.copy(
            activeModel = resolved,
            activeModelName = if (downgraded) null else _uiState.value.activeModelName
        )
    }

    /**
     * 实时模型目录刷新后（如切号或同账号 Pro 降级 Free）重新校验当前已打开会话的选中模型，
     * 若已不在可用目录内则自动平滑回落，避免老会话沿用过期高级模型持续报错。
     */
    fun revalidateActiveModelAgainstCatalog(
        catalog: com.antigravity.mobile.data.model.ModelsResponse? = currentModelCatalog
    ) {
        if (catalog == null || !catalog.live) return
        val cur = _uiState.value.activeModel
        val validated = ModelDefaults.validatedActive(
            model = cur,
            favorite1 = favoriteModel1,
            catalog = catalog
        )
        if (!validated.equals(cur, ignoreCase = true)) {
            hasUserManuallySelectedModel = false
            _uiState.value = _uiState.value.copy(
                activeModel = validated,
                activeModelName = null
            )
        }
    }

    internal val favoriteModel1: String
        get() = prefs?.favoriteModel1 ?: ModelDefaults.FALLBACK_GEMINI

    internal val favoriteModel2: String
        get() = prefs?.favoriteModel2 ?: ModelDefaults.FALLBACK_CLAUDE

    fun insertCommitAndPush() {
        val cmd = "Commit and Push"
        val current = _inputText.value.trim()
        onInputTextChanged(if (current.isEmpty()) cmd else "$current\n$cmd")
    }

    fun handleContinue() {
        sendMessage("Continue")
    }

    /** 直接发送一条预设消息到当前会话（如语音连接失败后的一键排查提示词）。 */
    fun sendPresetMessage(text: String) {
        sendMessage(text)
    }

    fun sendCompactCommand() {
        val compactOption = _uiState.value.slashCommands.firstOrNull {
            it.name.equals("compact", ignoreCase = true)
        } ?: SlashCommandOption(
            name = "compact",
            title = "compact",
            description = "",
            icon = "collapse_all",
            kind = "system"
        )
        sendMessage(
            text = "",
            slashCommands = listOf(compactOption.name),
            slashOptions = listOf(compactOption),
            consumeDraftContextItems = false
        )
    }

    fun sendCurrentMessage(deliveryOverride: SendDeliveryOverride = SendDeliveryOverride.AUTO) {
        val text = _inputText.value.trim()
        val images = _uiState.value.selectedImages
        val files = _uiState.value.selectedFiles
        if (text.isEmpty() && images.isEmpty() && files.isEmpty() && _uiState.value.selectedSlashCommands.isEmpty() && _uiState.value.selectedContextItems.isEmpty()) return
        if (files.any { it.state == UploadState.FAILED }) {
            _uiState.value = _uiState.value.copy(attachmentNotice = "有文件上传失败，请重试或移除后再发送".loc)
            return
        }
        if (files.any { !it.isUploaded }) {
            _uiState.value = _uiState.value.copy(attachmentNotice = "文件仍在上传，请稍候".loc)
            return
        }
        val cid = _uiState.value.cascadeId
        val sendingScopeKey = draftSyncManager?.scopeKeyFor(cid)
        val submittedAttIds = buildSet {
            images.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
            files.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
            prefs?.loadDraftImageMetas(cid)
                ?.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                ?.forEach { add(it) }
        }
        if (!cid.startsWith("local_draft_")) {
            prefs?.clearDraftText(cid)
            prefs?.clearDraftImages(cid)
            prefs?.clearDraftFiles(cid)
            draftSyncManager?.onLocalDraftSent(
                sendingScopeKey,
                newCascadeId = cid,
                submittedText = text,
                submittedAttachmentIds = submittedAttIds
            )
        } else {
            draftSyncManager?.onLocalDraftSent(
                sendingScopeKey,
                submittedText = text,
                submittedAttachmentIds = submittedAttIds
            )
        }
        val slashes = _uiState.value.selectedSlashCommands
        armPostSendStopGuard(650L)
        _inputText.value = ""
        _uiState.value = _uiState.value.copy(selectedImages = emptyList(), selectedFiles = emptyList(), selectedSlashCommands = emptyList())
        sendMessage(
            text = text,
            attachments = images,
            deliveryOverride = deliveryOverride,
            files = files,
            slashCommands = slashes.map { it.name },
            slashOptions = slashes,
            draftScopeKey = sendingScopeKey
        )
    }

    fun deleteLocalDraftSession(cascadeId: String) {
        draftSyncManager?.deleteDraftRemotely(cascadeId, reason = "deleted", force = false)
        // PreferencesManager.deleteLocalDraftSession already clears text, images, and files.
        prefs?.deleteLocalDraftSession(cascadeId)
        if (_uiState.value.cascadeId == cascadeId) {
            currentDraftProject = null
        }
    }

    fun hasDraftImages(cascadeId: String): Boolean {
        return prefs?.hasDraftImages(cascadeId) == true
    }

    fun handleBack(cascadeId: String, inputText: String) {
        val effectiveCid = _uiState.value.cascadeId.ifBlank { cascadeId }
        val hasAttachments = _uiState.value.selectedImages.isNotEmpty() || _uiState.value.selectedFiles.isNotEmpty() ||
            (prefs?.hasDraftImages(effectiveCid) == true) || (prefs?.hasDraftFiles(effectiveCid) == true)
        if (effectiveCid.startsWith("local_draft_") && inputText.isBlank() && !hasAttachments) {
            deleteLocalDraftSession(effectiveCid)
        } else {
            saveDraftFor(
                targetCid = effectiveCid,
                text = inputText,
                imageBytes = _uiState.value.selectedImages.map { it.byteArray },
                imageMetas = _uiState.value.selectedImages.map { it.toPersistedMeta() },
                flushRemote = true
            )
        }
        draftSyncManager?.setActiveComposer(null)
        detachActiveStreamForRouteExit(effectiveCid)
    }

    fun saveDraft(flushRemote: Boolean = false) {
        val cid = _uiState.value.cascadeId
        if (cid.isBlank()) return
        saveDraftFor(
            targetCid = cid,
            text = _inputText.value,
            imageBytes = _uiState.value.selectedImages.map { it.byteArray },
            imageMetas = _uiState.value.selectedImages.map { it.toPersistedMeta() },
            flushRemote = flushRemote
        )
    }

    fun approveInteraction() {
        val interaction = _uiState.value.pendingInteraction ?: return
        val defaultOpt = interaction.defaultOptionId ?: interaction.options.firstOrNull()?.id ?: "1"
        submitInteraction(optionId = defaultOpt)
    }

    fun rejectInteraction() {
        val interaction = _uiState.value.pendingInteraction ?: return
        val denyOpt = interaction.options.firstOrNull { it.isDeny }?.id ?: "5"
        submitInteraction(optionId = denyOpt)
    }

    fun closeMarkdownViewer() {
        _uiState.value = _uiState.value.copy(markdownViewerData = null)
    }

    fun proceedFromViewer() {
        closeMarkdownViewer()
        proceedArtifact()
    }

    fun openImageViewer(
        items: List<ImageViewerItem>,
        initialIndex: Int = 0,
        isEditableDraft: Boolean = false
    ) {
        val activeCid = _uiState.value.cascadeId.ifBlank { ApiClient.currentCascadeId.orEmpty() }
        val resolvedItems = items.map { item ->
            val resolvedUrl = item.url?.let { apiClient.resolveMediaURL(it, cascadeId = activeCid) } ?: item.url
            item.copy(url = resolvedUrl)
        }
        _uiState.value = _uiState.value.copy(
            imageViewerData = ImageViewerData(
                items = resolvedItems,
                initialIndex = initialIndex,
                isEditableDraft = isEditableDraft
            )
        )
    }

    fun openImageViewer(bitmap: Bitmap? = null, url: String? = null, title: String? = null) {
        openImageViewer(
            items = listOf(ImageViewerItem(bitmap = bitmap, url = url, title = title)),
            initialIndex = 0
        )
    }

    fun closeImageViewer() {
        _uiState.value = _uiState.value.copy(imageViewerData = null)
    }

    fun resolveMediaUrl(raw: String, cascadeIdOverride: String? = null): String {
        val activeCid = cascadeIdOverride?.trim().takeUnless { it.isNullOrBlank() }
            ?: _uiState.value.cascadeId.ifBlank { ApiClient.currentCascadeId.orEmpty() }
        return apiClient.resolveMediaURL(raw, cascadeId = activeCid)
    }

    fun closeDocumentPreview() {
        _uiState.value = _uiState.value.copy(previewDocumentFile = null)
    }

    fun openWeChatArchive(uri: String, fileName: String) {
        _uiState.value = _uiState.value.copy(
            weChatArchiveItem = WeChatArchiveSessionItem(uri = uri, fileName = fileName)
        )
    }

    fun closeWeChatArchive() {
        _uiState.value = _uiState.value.copy(weChatArchiveItem = null)
    }

    fun cancelDocumentDownload() {
        documentDownloadSessionId++
        documentDownloadJob?.cancel()
        documentDownloadJob = null
        _documentDownloadProgress.value = 0f
        _uiState.value = _uiState.value.copy(
            isDownloadingDocument = false,
            downloadProgress = 0f,
            failedDocumentDownload = null
        )
    }

    fun retryFailedDocumentDownload() {
        val failed = _uiState.value.failedDocumentDownload ?: return
        _uiState.value = _uiState.value.copy(
            errorMessage = null,
            failedDocumentDownload = null
        )
        downloadAndPreviewDocument(
            uri = failed.uri,
            fileName = failed.fileName,
            displayTitle = failed.displayTitle,
            cascadeIdOverride = failed.cascadeIdOverride
        )
    }

    // MARK: - Revert / Undo Operations

    fun dismissConfirmUndo() {
        undoPreviewJob?.cancel()
        undoPreviewJob = null
        if (!_uiState.value.isReverting) {
            _uiState.value = _uiState.value.copy(
                showConfirmUndoSheet = false,
                activeUndoMessage = null,
                revertPreview = null,
                isLoadingRevertPreview = false,
                undoErrorMessage = null
            )
        } else {
            _uiState.value = _uiState.value.copy(isLoadingRevertPreview = false)
        }
    }

    fun reconnectWebSocketIfDisconnected() {
        val cid = _uiState.value.cascadeId
        if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
        if (wsClient.connectionStatus.value != ConnectionStatus.CONNECTED) {
            wsClient.connect(cid)
        }
        ensureWebSocketObserving()
    }

    fun clearError() {
        _uiState.value = _uiState.value.copy(
            errorMessage = null,
            trajectoryErrorSourceMessage = null,
            trajectoryErrorKind = null,
            failedDocumentDownload = null
        )
    }

    suspend fun runLinkProbe(): List<com.antigravity.mobile.data.service.DiagnosticHopResult> {
        return apiClient.runLinkDiagnosticProbe()
    }

    suspend fun probeUpstreamLaunchCapability(): com.antigravity.mobile.data.service.UpstreamLaunchCapability {
        return apiClient.probeUpstreamLaunchCapability()
    }

    suspend fun launchUpstreamAndWait(
        targetHint: String?,
        onStatusUpdate: (String) -> Unit
    ): com.antigravity.mobile.data.service.UpstreamLaunchOutcome {
        return apiClient.launchUpstreamAndWait(targetHint, onStatusUpdate)
    }

    suspend fun refreshCIRun(run: CIRunItem) {
        val cid = _uiState.value.cascadeId
        if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
        val urls = run.url.takeIf { it.isNotBlank() }?.let { listOf(it) } ?: emptyList()
        apiClient.fetchGitHubActionsRuns(cascadeId = cid, urls = urls, refresh = true).onSuccess { runs ->
            if (_uiState.value.cascadeId != cid || runs.isEmpty()) return@onSuccess
            _uiState.update { state ->
                val byKey = runs.associateBy { it.stableKey }
                val existingKeys = state.ciRuns.map { it.stableKey }.toSet()
                val merged = state.ciRuns.map { existing -> byKey[existing.stableKey] ?: existing } +
                    runs.filter { it.stableKey !in existingKeys }
                state.copy(ciRuns = merged)
            }
        }
    }

    suspend fun toggleCIWatch(run: CIRunItem, enabled: Boolean? = null, autoWatchRepo: Boolean? = null) {
        val cid = _uiState.value.cascadeId
        if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
        apiClient.toggleGitHubActionsWatch(
            run = run,
            cascadeId = cid,
            enabled = enabled,
            autoWatchRepo = autoWatchRepo
        ).onSuccess { resp ->
            if (_uiState.value.cascadeId != cid) return@onSuccess
            _uiState.update { state ->
                val updated = state.ciRuns.map { item ->
                    var next = item
                    if (item.stableKey == run.stableKey && resp.watching != null) {
                        next = next.copy(watching = resp.watching)
                    }
                    if (resp.autoWatchRepo != null &&
                        item.normalizedHost == run.normalizedHost &&
                        item.owner.equals(run.owner, ignoreCase = true) &&
                        item.repo.equals(run.repo, ignoreCase = true)
                    ) {
                        next = next.copy(autoWatchRepo = resp.autoWatchRepo)
                    }
                    next
                }
                state.copy(ciRuns = updated)
            }
        }
    }

    fun hideCIRun(run: CIRunItem) {
        _uiState.update { state ->
            state.copy(hiddenCIRunKeys = state.hiddenCIRunKeys + run.stableKey)
        }
    }

    override fun onCleared() {
        // Do NOT call liveActivityManager?.cancelActivity() here: ongoing background tasks must keep
        // their notifications/foreground service alive after the Activity finishes.
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank() && activeOpenCascadeId == cid) {
            activeOpenCascadeId = null
        }
        onConversationUpdated = null
        onConversationDeleted = null
        runningFallbackPollJob?.cancel()
        runningFallbackPollJob = null
        backgroundDisconnectJob?.cancel()
        backgroundDisconnectJob = null
        foregroundResumeJob?.cancel()
        foregroundResumeJob = null
        isAppInBackground = false
        isStreamDetached = true
        wsJob?.cancel()
        wsJob = null
        fetchJob?.cancel()
        fetchJob = null
        refreshJob?.cancel()
        refreshJob = null
        _isRefreshing.value = false
        cancelTransientSessionJobs()
        wsClient.disconnect(intentional = true)
        super.onCleared()
    }

    companion object {
        const val MAX_DRAFT_IMAGES = 10
        @Volatile
        var activeOpenCascadeId: String? = null
    }
}

/**
 * 内存级会话阅读位置书签（仅在本次 App 运行期间有效；切换网关或重启 App 后清空）。
 * 仅在用户主动离开底部停留时存储；处于底部、回底或发送消息后直接移除（无书签即默认落底）。
 */
data class ChatScrollBookmark(
    val anchorMessageId: String,
    val anchorScrollOffsetPx: Int = 0
)

object ChatScrollBookmarkStore {
    internal const val MAX_ENTRIES = 256
    private val lock = Any()
    private val bookmarks = object : LinkedHashMap<String, ChatScrollBookmark>(32, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ChatScrollBookmark>?): Boolean =
            size > MAX_ENTRIES
    }

    fun get(cascadeId: String): ChatScrollBookmark? {
        if (cascadeId.isBlank()) return null
        return synchronized(lock) { bookmarks[cascadeId] }
    }

    fun save(cascadeId: String, bookmark: ChatScrollBookmark) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
        synchronized(lock) { bookmarks[cascadeId] = bookmark }
    }

    fun clear(cascadeId: String) {
        if (cascadeId.isBlank()) return
        synchronized(lock) { bookmarks.remove(cascadeId) }
    }

    fun clearAll() {
        synchronized(lock) { bookmarks.clear() }
    }

    internal fun size(): Int = synchronized(lock) { bookmarks.size }
}
