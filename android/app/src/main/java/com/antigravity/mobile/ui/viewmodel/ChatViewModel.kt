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
import com.antigravity.mobile.data.service.LiveActivityNotificationManager
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.StreamWebSocketClient
import com.antigravity.mobile.ui.components.ImageViewerData
import com.antigravity.mobile.ui.components.ImageViewerItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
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
    val mimeType: String = "image/jpeg"
) {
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
    val deletedAt: Long = System.currentTimeMillis()
)

@androidx.compose.runtime.Immutable
data class ChatUiState(
    val cascadeId: String = "",
    val title: String = "会话详情".loc,
    val workspaceName: String = "",
    val workspaceFolder: String? = null,
    val messages: List<GatewayMessageItem> = emptyList(),
    val runningTasks: List<RunningTaskItem> = emptyList(),
    val globalBackgroundTasks: List<GlobalBackgroundTaskItem> = emptyList(),
    /** 本会话派发的子代理（来自 stream，不入缓存）。 */
    val subagents: List<SubagentItem> = emptyList(),
    /** 本会话关联的 Swarm 蜂群状态（来自 stream）。 */
    val swarmBrief: SwarmBrief? = null,
    /** 非空说明当前会话本身就是子代理，界面只读。 */
    val parentConversationId: String? = null,
    val subagentRole: String? = null,
    val queuedMessages: List<QueuedMessageItem> = emptyList(),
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
    val isLatestMessageError: Boolean = false,
    val markdownViewerData: MarkdownFileViewerData? = null,
    val imageViewerData: ImageViewerData? = null,
    val isDownloadingDocument: Boolean = false,
    val downloadingDocumentName: String = "",
    val downloadProgress: Float = 0f,
    val previewDocumentFile: java.io.File? = null,
    val previewDocumentTitle: String = "",
    val weChatArchiveItem: WeChatArchiveSessionItem? = null,
    val hasMore: Boolean = false,
    val nextOffset: Int = 0,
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
    val isStartingBtw: Boolean = false,
    val isScheduledTask: Boolean = false
) {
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
    internal val cacheManager: CacheManager? = null
) : ViewModel() {

    internal val _uiState = MutableStateFlow(ChatUiState())
    val uiState: StateFlow<ChatUiState> = _uiState.asStateFlow()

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

    init {
        // 新会话首选「设置 › 常用模型」中的常用模型 1
        val defaultModel = prefs?.favoriteModel1 ?: favoriteModel1
        _uiState.value = _uiState.value.copy(activeModel = defaultModel)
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

    var hasVisitedLocallyOnEntry: Boolean = false
        internal set

    var localViewTimeOnEntry: Long = 0L
        internal set

    var initialBookmarkOnEntry: ChatScrollBookmark? = null
        internal set

    var currentDraftProject: ProjectItem? = null
        internal set

    internal var permissionRequestGen: Int = 0
    internal var lastConfirmedPermissionState: PermissionStateResponse? = null
    internal var postSendStopGuardJob: Job? = null
    internal var isMentionPickerManual: Boolean = false
    internal var isMentionPickerDismissedForCurrentAt: Boolean = false

    fun armPostSendStopGuard(durationMs: Long = 650L) {
        postSendStopGuardJob?.cancel()
        _uiState.value = _uiState.value.copy(isPostSendStopGuarded = true)
        postSendStopGuardJob = viewModelScope.launch {
            delay(durationMs)
            _uiState.value = _uiState.value.copy(isPostSendStopGuarded = false)
        }
    }

    fun clearPostSendStopGuard() {
        postSendStopGuardJob?.cancel()
        postSendStopGuardJob = null
        if (_uiState.value.isPostSendStopGuarded) {
            _uiState.value = _uiState.value.copy(isPostSendStopGuarded = false)
        }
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

    fun markLocallyViewedNow(cascadeId: String) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
        val modTime = currentLastModifiedTime?.let { ConversationItem.parseIsoDate(it) } ?: 0L
        val viewTime = maxOf(System.currentTimeMillis(), modTime + 1000L)
        prefs?.setLastViewTime(cascadeId, viewTime)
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

    internal var wsJob: Job? = null
    internal var fetchJob: Job? = null
    internal var runningFallbackPollJob: Job? = null
    internal var backgroundDisconnectJob: Job? = null
    internal var isAppInBackground: Boolean = false
    internal var mentionSearchJob: Job? = null
    internal var undoPreviewJob: Job? = null
    internal var pendingOptimisticMessageId: String? = null
    internal var knownServerMessageIds: Set<String> = emptySet()
    internal var preSendMaxStepIndex: Int = -1
    internal var lastLocalSendAtMs: Long = 0L
    internal var awaitingStartedAtMs: Long = 0L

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
    internal val inFlightQueueUploadJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    internal val cancelledQueueClientIds: MutableSet<String> = java.util.Collections.synchronizedSet(mutableSetOf<String>())
    internal val stoppedTaskKeys = java.util.Collections.synchronizedSet(mutableSetOf<String>())
    internal val fileUploadJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()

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
    }

    fun onInputTextChanged(text: String) {
        _inputText.value = text
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank()) {
            prefs?.setDraftText(cid, text)
        }
    }

    fun clearImages() {
        _uiState.value = _uiState.value.copy(selectedImages = emptyList())
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank()) {
            prefs?.clearDraftImages(cid)
        }
    }

    var hasUserManuallySelectedModel: Boolean = false
        internal set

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

    fun syncModel(model: String) {
        if (hasUserManuallySelectedModel) return
        _uiState.value = _uiState.value.copy(
            activeModel = ModelDefaults.resolveActive(
                raw = model,
                current = _uiState.value.activeModel,
                geminiDefault = favoriteModel1,
                claudeDefault = favoriteModel2
            )
        )
    }

    internal val favoriteModel1: String
        get() = prefs?.favoriteModel1 ?: ModelDefaults.FALLBACK_GEMINI

    internal val favoriteModel2: String
        get() = prefs?.favoriteModel2 ?: ModelDefaults.FALLBACK_CLAUDE

    fun insertCommitAndPush() {
        val cmd = "Commit and Push"
        val current = _inputText.value.trim()
        _inputText.value = if (current.isEmpty()) cmd else "$current\n$cmd"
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

    fun sendCurrentMessage() {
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
        if (!cid.startsWith("local_draft_")) {
            prefs?.clearDraftText(cid)
            prefs?.clearDraftImages(cid)
            prefs?.clearDraftFiles(cid)
        }
        val slashes = _uiState.value.selectedSlashCommands
        armPostSendStopGuard(650L)
        _inputText.value = ""
        _uiState.value = _uiState.value.copy(selectedImages = emptyList(), selectedFiles = emptyList(), selectedSlashCommands = emptyList())
        sendMessage(text, images, files = files, slashCommands = slashes.map { it.name }, slashOptions = slashes)
    }

    fun deleteLocalDraftSession(cascadeId: String) {
        prefs?.deleteLocalDraftSession(cascadeId)
        prefs?.clearDraftText(cascadeId)
        prefs?.clearDraftImages(cascadeId)
        prefs?.clearDraftFiles(cascadeId)
        if (_uiState.value.cascadeId == cascadeId) {
            currentDraftProject = null
        }
    }

    fun hasDraftImages(cascadeId: String): Boolean {
        return prefs?.hasDraftImages(cascadeId) == true
    }

    fun handleBack(cascadeId: String, inputText: String) {
        val hasImages = _uiState.value.selectedImages.isNotEmpty() || _uiState.value.selectedFiles.isNotEmpty() ||
            (prefs?.hasDraftImages(cascadeId) == true) || (prefs?.hasDraftFiles(cascadeId) == true)
        if (cascadeId.startsWith("local_draft_") && inputText.isBlank() && !hasImages) {
            deleteLocalDraftSession(cascadeId)
        } else {
            saveDraftFor(cascadeId, inputText, _uiState.value.selectedImages.map { it.byteArray })
        }
    }

    fun saveDraft() {
        val cid = _uiState.value.cascadeId
        if (cid.isBlank()) return
        saveDraftFor(cid, _inputText.value, _uiState.value.selectedImages.map { it.byteArray })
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

    fun openImageViewer(items: List<ImageViewerItem>, initialIndex: Int = 0) {
        val resolvedItems = items.map { item ->
            val resolvedUrl = item.url?.let { apiClient.resolveMediaURL(it) } ?: item.url
            item.copy(url = resolvedUrl)
        }
        _uiState.value = _uiState.value.copy(
            imageViewerData = ImageViewerData(items = resolvedItems, initialIndex = initialIndex)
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

    fun resolveMediaUrl(raw: String): String {
        return apiClient.resolveMediaURL(raw)
    }

    internal var documentDownloadJob: Job? = null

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
        _uiState.value = _uiState.value.copy(isDownloadingDocument = false, downloadProgress = 0f)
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
        _uiState.value = _uiState.value.copy(errorMessage = null)
    }

    suspend fun runLinkProbe(): List<com.antigravity.mobile.data.service.DiagnosticHopResult> {
        return apiClient.runLinkDiagnosticProbe()
    }

    override fun onCleared() {
        super.onCleared()
        liveActivityManager?.cancelActivity()
        runningFallbackPollJob?.cancel()
        wsJob?.cancel()
        fetchJob?.cancel()
        wsClient.disconnect()
    }

    companion object {
        const val MAX_DRAFT_IMAGES = 10
    }
}

/**
 * 内存级会话阅读位置书签（仅在本次 App 运行期间有效；切换网关或重启 App 后清空）。
 */
data class ChatScrollBookmark(
    val wasAtBottom: Boolean,
    val anchorMessageId: String? = null,
    val anchorScrollOffsetPx: Int = 0,
    val lastSeenMaxStep: Int = -1,
    val lastSeenMessageCount: Int = 0,
    val lastSeenLastMessageId: String? = null
)

object ChatScrollBookmarkStore {
    private val bookmarks = java.util.concurrent.ConcurrentHashMap<String, ChatScrollBookmark>()

    fun get(cascadeId: String): ChatScrollBookmark? {
        if (cascadeId.isBlank()) return null
        return bookmarks[cascadeId]
    }

    fun save(cascadeId: String, bookmark: ChatScrollBookmark) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
        bookmarks[cascadeId] = bookmark
    }

    fun markAtBottom(
        cascadeId: String,
        maxStep: Int = -1,
        messageCount: Int = 0,
        lastMessageId: String? = null
    ) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
        val existing = bookmarks[cascadeId]
        bookmarks[cascadeId] = ChatScrollBookmark(
            wasAtBottom = true,
            anchorMessageId = null,
            anchorScrollOffsetPx = 0,
            lastSeenMaxStep = maxOf(maxStep, existing?.lastSeenMaxStep ?: -1),
            lastSeenMessageCount = maxOf(messageCount, existing?.lastSeenMessageCount ?: 0),
            lastSeenLastMessageId = lastMessageId ?: existing?.lastSeenLastMessageId
        )
    }

    fun clearAll() {
        bookmarks.clear()
    }
}
