package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.util.Log
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.TokenHistoryResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationSearchResult
import com.antigravity.mobile.data.model.GatewayCompatStore
import com.antigravity.mobile.data.model.GatewayFeature
import com.antigravity.mobile.data.model.GlobalBackgroundTaskItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.LocalDraftSession
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.TrajectorySummary
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.CacheManager
import com.antigravity.mobile.data.service.ConditionalConversationsResult
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.ConversationEventsClient
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.SummariesDeltaEvent
import com.antigravity.mobile.data.service.fetchConversationOrder
import com.antigravity.mobile.data.service.setCascadeMuted
import com.antigravity.mobile.data.service.setCascadeStarred
import com.antigravity.mobile.data.service.updateConversationOrder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.decodeFromJsonElement
import java.net.URI
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

/** While the gateway event socket is up, pushed hints drive refreshes and polling only runs this slowly. */
internal const val EVENTS_SAFETY_POLL_MS = 60_000L

/** Cooldown window for background list reordering so concurrent running sessions don't swap rows rapidly. */
internal const val REORDER_COOLDOWN_MS = 8_000L

/** Auto-refresh cooldown for Token History tab (15s, aligned with gateway incremental cache). */
internal const val TOKEN_HISTORY_REFRESH_INTERVAL_MS = 15_000L

/** Auto-refresh interval for /gateway/models catalog (20s; gateway caches upstream models 5m so non-forced GET is instant and keeps cross-device model prefs synced). */
internal const val MODEL_CATALOG_REFRESH_INTERVAL_MS = 20_000L

class ConversationListViewModel(
    internal val apiClient: ApiClient,
    val prefs: PreferencesManager,
    val cacheManager: CacheManager? = null,
    internal val liveActivityManager: com.antigravity.mobile.data.service.LiveActivityNotificationManager? = null,
    val connectionManager: ConnectionManager? = null,
    internal val draftSyncManager: com.antigravity.mobile.data.service.DraftSyncManager? = null,
    val pluginUIEntrypointStore: com.antigravity.mobile.data.service.PluginUIEntrypointStore =
        com.antigravity.mobile.data.service.PluginUIEntrypointStore.shared
) : ViewModel() {

    val draftSyncRevision: StateFlow<Long> =
        draftSyncManager?.draftRevision ?: MutableStateFlow(0L).asStateFlow()

    internal val _uiState = MutableStateFlow<ConversationListUiState>(ConversationListUiState.Loading)
    val uiState: StateFlow<ConversationListUiState> = _uiState.asStateFlow()

    internal val _searchQuery = MutableStateFlow("")
    val searchQuery: StateFlow<String> = _searchQuery.asStateFlow()

    internal val _expandedBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val expandedBranchParentIds: StateFlow<Set<String>> = _expandedBranchParentIds.asStateFlow()

    internal val _searchCollapsedBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val searchCollapsedBranchParentIds: StateFlow<Set<String>> = _searchCollapsedBranchParentIds.asStateFlow()

    internal val _manuallyCollapsedActionBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val manuallyCollapsedActionBranchParentIds: StateFlow<Set<String>> = _manuallyCollapsedActionBranchParentIds.asStateFlow()

    internal val _selectedWorkspaceFilter = MutableStateFlow<WorkspaceFilter?>(null)
    val selectedWorkspaceFilter: StateFlow<WorkspaceFilter?> = _selectedWorkspaceFilter.asStateFlow()

    internal val _selectedStatusFilter = MutableStateFlow(StatusQuickFilter.ALL)
    val selectedStatusFilter: StateFlow<StatusQuickFilter> = _selectedStatusFilter.asStateFlow()

    internal val _statusFilterCounts = MutableStateFlow(StatusFilterCounts())
    val statusFilterCounts: StateFlow<StatusFilterCounts> = _statusFilterCounts.asStateFlow()

    internal val _isGroupedByWorkspace = MutableStateFlow(false)
    val isGroupedByWorkspace: StateFlow<Boolean> = _isGroupedByWorkspace.asStateFlow()

    internal val _lastReturnedConversationId = MutableStateFlow<String?>(null)
    val lastReturnedConversationId: StateFlow<String?> = _lastReturnedConversationId.asStateFlow()

    fun markReturnedFromConversation(cascadeId: String?) {
        val trimmed = cascadeId?.trim().orEmpty()
        _lastReturnedConversationId.value = if (trimmed.isNotEmpty() && !_isGroupedByWorkspace.value) trimmed else null
    }

    fun clearReturnedConversation(matchingId: String? = null) {
        if (matchingId == null || _lastReturnedConversationId.value == matchingId) {
            _lastReturnedConversationId.value = null
        }
    }

    internal val _workspaceSections = MutableStateFlow<List<WorkspaceSection>>(emptyList())
    val workspaceSections: StateFlow<List<WorkspaceSection>> = _workspaceSections.asStateFlow()

    internal val _allWorkspaceSections = MutableStateFlow<List<WorkspaceSection>>(emptyList())
    val allWorkspaceSections: StateFlow<List<WorkspaceSection>> = _allWorkspaceSections.asStateFlow()

    internal val _collapsedFolderIds = MutableStateFlow<Set<String>>(emptySet())
    val collapsedFolderIds: StateFlow<Set<String>> = _collapsedFolderIds.asStateFlow()

    internal val _expandedOverflowFolderKeys = MutableStateFlow<Set<String>>(emptySet())
    val expandedOverflowFolderKeys: StateFlow<Set<String>> = _expandedOverflowFolderKeys.asStateFlow()

    data class SyncWarningLaunchState(
        val canLaunch: Boolean = false,
        val target: String? = null,
        val isLaunching: Boolean = false,
        val statusText: String? = null,
        val errorText: String? = null
    )

    internal val _syncWarningMessage = MutableStateFlow<String?>(null)
    val syncWarningMessage: StateFlow<String?> = _syncWarningMessage.asStateFlow()

    /** Optional hook invoked immediately when a conversation is deleted from the list (e.g. to clear split detail). */
    var onConversationDeletedFromList: ((String) -> Unit)? = null

    internal val _syncWarningLaunchState = MutableStateFlow(SyncWarningLaunchState())
    val syncWarningLaunchState: StateFlow<SyncWarningLaunchState> = _syncWarningLaunchState.asStateFlow()

    internal var syncWarningLaunchProbeJob: kotlinx.coroutines.Job? = null
    internal var syncWarningLaunchJob: kotlinx.coroutines.Job? = null

    internal fun clearSyncWarningState() {
        syncWarningLaunchProbeJob?.cancel()
        syncWarningLaunchProbeJob = null
        syncWarningLaunchJob?.cancel()
        syncWarningLaunchJob = null
        _syncWarningMessage.value = null
        _syncWarningLaunchState.value = SyncWarningLaunchState()
    }

    internal fun setSyncFailureWarning(rawError: String?, startEpoch: Long) {
        val raw = rawError.orEmpty()
        _syncWarningMessage.value = "列表同步失败，当前显示本地缓存：%s".loc(raw.ifBlank { "网络异常".loc })
        if (prefs.isDemoMode || !prefs.isPaired()) {
            syncWarningLaunchProbeJob?.cancel()
            syncWarningLaunchProbeJob = null
            if (!_syncWarningLaunchState.value.isLaunching) {
                _syncWarningLaunchState.value = SyncWarningLaunchState()
            }
            return
        }
        val guide = com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(
            message = raw,
            action = "fetchConversations"
        )
        val isLaunchableReason =
            guide.category == com.antigravity.mobile.data.service.ErrorCategory.UPSTREAM_NOT_CONNECTED &&
                (guide.upstreamReason == null || guide.upstreamReason == "antigravity_not_running")
        if (!isLaunchableReason) {
            syncWarningLaunchProbeJob?.cancel()
            syncWarningLaunchProbeJob = null
            if (!_syncWarningLaunchState.value.isLaunching) {
                _syncWarningLaunchState.value = SyncWarningLaunchState()
            }
            return
        }
        if (guide.canLaunchUpstream) {
            syncWarningLaunchProbeJob?.cancel()
            syncWarningLaunchProbeJob = null
            val current = _syncWarningLaunchState.value
            _syncWarningLaunchState.value = current.copy(
                canLaunch = true,
                target = guide.launchTarget ?: current.target
            )
            return
        }
        if (_syncWarningLaunchState.value.isLaunching) return
        syncWarningLaunchProbeJob?.cancel()
        syncWarningLaunchProbeJob = viewModelScope.launch {
            val cap = apiClient.probeUpstreamLaunchCapability()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            if (_syncWarningMessage.value == null) return@launch
            if (cap.alreadyConnected) {
                clearSyncWarningState()
                loadConversations(force = true)
            } else if (cap.canLaunch) {
                val cur = _syncWarningLaunchState.value
                _syncWarningLaunchState.value = cur.copy(
                    canLaunch = true,
                    target = cap.target ?: cur.target
                )
            } else if (!_syncWarningLaunchState.value.isLaunching) {
                _syncWarningLaunchState.value = SyncWarningLaunchState()
            }
        }
    }

    fun dismissSyncWarning() {
        clearSyncWarningState()
    }

    fun launchUpstreamFromSyncWarning() {
        val current = _syncWarningLaunchState.value
        if (current.isLaunching) return
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val targetHint = current.target
        syncWarningLaunchProbeJob?.cancel()
        syncWarningLaunchProbeJob = null
        _syncWarningLaunchState.value = current.copy(
            canLaunch = true,
            isLaunching = true,
            statusText = null,
            errorText = null
        )
        syncWarningLaunchJob?.cancel()
        syncWarningLaunchJob = viewModelScope.launch {
            val outcome = apiClient.launchUpstreamAndWait(targetHint) { msg ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _syncWarningLaunchState.value = _syncWarningLaunchState.value.copy(statusText = msg)
                }
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            when (outcome) {
                is com.antigravity.mobile.data.service.UpstreamLaunchOutcome.Connected -> {
                    clearSyncWarningState()
                    reconnectEvents()
                    loadConversations(force = true)
                }
                is com.antigravity.mobile.data.service.UpstreamLaunchOutcome.Failed -> {
                    _syncWarningLaunchState.value = _syncWarningLaunchState.value.copy(
                        isLaunching = false,
                        statusText = null,
                        errorText = outcome.message
                    )
                }
                is com.antigravity.mobile.data.service.UpstreamLaunchOutcome.TimedOut -> {
                    _syncWarningLaunchState.value = _syncWarningLaunchState.value.copy(
                        isLaunching = false,
                        statusText = null,
                        errorText = outcome.message
                    )
                }
            }
        }
    }

    internal val _workspaceFilterOptions = MutableStateFlow<List<WorkspaceFilterOption>>(emptyList())
    val workspaceFilterOptions: StateFlow<List<WorkspaceFilterOption>> = _workspaceFilterOptions.asStateFlow()

    internal val _totalVisibleCount = MutableStateFlow(0)
    val totalVisibleCount: StateFlow<Int> = _totalVisibleCount.asStateFlow()

    internal val _archivedCount = MutableStateFlow(0)
    val archivedCount: StateFlow<Int> = _archivedCount.asStateFlow()

    internal val _archivedConversations = MutableStateFlow<List<ConversationItem>>(emptyList())
    val archivedConversations: StateFlow<List<ConversationItem>> = _archivedConversations.asStateFlow()

    internal val _archivedProjects = MutableStateFlow<List<ProjectItem>>(emptyList())
    val archivedProjects: StateFlow<List<ProjectItem>> = _archivedProjects.asStateFlow()

    internal val _isLoadingArchivedProjects = MutableStateFlow(false)
    val isLoadingArchivedProjects: StateFlow<Boolean> = _isLoadingArchivedProjects.asStateFlow()

    internal val _archivedHasMore = MutableStateFlow(false)
    val archivedHasMore: StateFlow<Boolean> = _archivedHasMore.asStateFlow()

    internal val _isLoadingArchivedPage = MutableStateFlow(false)
    val isLoadingArchivedPage: StateFlow<Boolean> = _isLoadingArchivedPage.asStateFlow()

    internal val _usesServerArchivedPagination = MutableStateFlow(false)
    val usesServerArchivedPagination: StateFlow<Boolean> = _usesServerArchivedPagination.asStateFlow()

    internal val _archivedCompletedQuery = MutableStateFlow("")
    val archivedCompletedQuery: StateFlow<String> = _archivedCompletedQuery.asStateFlow()

    internal var serverArchivedCount: Int? = null
    internal var archivedPageItems: List<ConversationItem> = emptyList()
    internal var archivedNextOffset: Int = 0
    internal var archivedLoadedQuery: String = ""
    internal var archivedFetchJob: kotlinx.coroutines.Job? = null

    internal val _workspaceTotalCount = MutableStateFlow(0)
    val workspaceTotalCount: StateFlow<Int> = _workspaceTotalCount.asStateFlow()

    internal val _hiddenPendingApprovalCount = MutableStateFlow(0)
    val hiddenPendingApprovalCount: StateFlow<Int> = _hiddenPendingApprovalCount.asStateFlow()

    /** 会话「内容」命中（language_server SearchConversations），与按标题过滤并行存在。 */
    internal val _contentResults = MutableStateFlow<List<ConversationSearchResult>>(emptyList())
    val contentResults: StateFlow<List<ConversationSearchResult>> = _contentResults.asStateFlow()

    internal val _isSearchingContent = MutableStateFlow(false)
    val isSearchingContent: StateFlow<Boolean> = _isSearchingContent.asStateFlow()

    internal var contentSearchJob: kotlinx.coroutines.Job? = null
    internal var contentSearchSeq: Long = 0L

    internal val _quotaData = MutableStateFlow<CockpitQuotaResponse?>(null)
    val quotaData: StateFlow<CockpitQuotaResponse?> = _quotaData.asStateFlow()
    internal var quotaStateApplySeq: Long = 0L

    internal val _isRefreshingQuota = MutableStateFlow(false)
    val isRefreshingQuota: StateFlow<Boolean> = _isRefreshingQuota.asStateFlow()

    internal val _switchingAccountId = MutableStateFlow<String?>(null)
    val switchingAccountId: StateFlow<String?> = _switchingAccountId.asStateFlow()

    internal val _switchAccountError = MutableStateFlow<String?>(null)
    val switchAccountError: StateFlow<String?> = _switchAccountError.asStateFlow()

    fun clearSwitchAccountError() {
        _switchAccountError.value = null
    }

    internal val _tokenHistory = MutableStateFlow<TokenHistoryResponse?>(null)
    val tokenHistory: StateFlow<TokenHistoryResponse?> = _tokenHistory.asStateFlow()

    internal val _isLoadingTokenHistory = MutableStateFlow(false)
    val isLoadingTokenHistory: StateFlow<Boolean> = _isLoadingTokenHistory.asStateFlow()

    internal var lastTokenHistoryFetchAtMs: Long = 0L
    internal var lastTokenHistorySessionKey: String? = null
    internal var lastModelCatalogFetchAtMs: Long = 0L
    internal var lastModelCatalogBaseUrl: String? = null
    @Volatile internal var isLoadingModelCatalog: Boolean = false
    @Volatile internal var modelPrefsMutationGen: Long = 0L
    internal var modelPrefsSyncJob: kotlinx.coroutines.Job? = null
    internal var orchExecSyncJob: kotlinx.coroutines.Job? = null
    internal var lastObservedAccountEmail: String? = null

    internal val _projects = MutableStateFlow<List<ProjectItem>>(emptyList())
    val projects: StateFlow<List<ProjectItem>> = _projects.asStateFlow()

    internal val _isLoadingProjects = MutableStateFlow(false)
    val isLoadingProjects: StateFlow<Boolean> = _isLoadingProjects.asStateFlow()
    internal var projectsFetchJob: kotlinx.coroutines.Job? = null

    internal val _projectsError = MutableStateFlow<String?>(null)
    val projectsError: StateFlow<String?> = _projectsError.asStateFlow()

    internal val _isRefreshing = MutableStateFlow(false)
    val isRefreshing: StateFlow<Boolean> = _isRefreshing.asStateFlow()

    internal val _isMarkingAllRead = MutableStateFlow(false)
    val isMarkingAllRead: StateFlow<Boolean> = _isMarkingAllRead.asStateFlow()

    internal val _globalBackgroundTasks = MutableStateFlow<List<GlobalBackgroundTaskItem>>(emptyList())
    val globalBackgroundTasks: StateFlow<List<GlobalBackgroundTaskItem>> = _globalBackgroundTasks.asStateFlow()

    fun updateGlobalBackgroundTasks(tasks: List<GlobalBackgroundTaskItem>) {
        _globalBackgroundTasks.value = tasks
    }

    internal val deletedCascadeIds = mutableSetOf<String>()
    internal var rawConversations = emptyList<ConversationItem>()
    internal var pollJob: kotlinx.coroutines.Job? = null
    internal var eventsJob: kotlinx.coroutines.Job? = null
    internal var summariesDeltaJob: kotlinx.coroutines.Job? = null
    internal val activeTasksPrefetchJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    internal val activeTasksPrefetchSem = kotlinx.coroutines.sync.Semaphore(permits = 2)
    internal val lastActivePrefetchAtMs = java.util.concurrent.ConcurrentHashMap<String, Long>()
    internal val lastActivePrefetchSig = java.util.concurrent.ConcurrentHashMap<String, String>()
    internal var accountSwitchJob: kotlinx.coroutines.Job? = null
    internal var quotaChangedJob: kotlinx.coroutines.Job? = null
    internal var draftEventsJob: kotlinx.coroutines.Job? = null
    internal var draftsRefreshJob: kotlinx.coroutines.Job? = null
    internal var draftConnectJob: kotlinx.coroutines.Job? = null
    internal var uiPrefsEventsJob: kotlinx.coroutines.Job? = null
    internal var orderEventsJob: kotlinx.coroutines.Job? = null
    internal var gatewaySwitchJob: kotlinx.coroutines.Job? = null
    internal var quotaFetchJob: kotlinx.coroutines.Job? = null
    internal var conversationsFetchJob: kotlinx.coroutines.Job? = null
    internal var accountSwitchReloadJob: kotlinx.coroutines.Job? = null
    internal var lastReorderAtMs: Long = 0L
    internal var pendingReorderJob: kotlinx.coroutines.Job? = null

    @Volatile
    internal var conversationsListETag: String? = null

    @Volatile
    internal var suppressOrderSyncPush = false

    @Volatile
    internal var lastRemoteOrderUpdatedAtMs: Long = 0L

    @Volatile
    internal var gatewayOrderRev: Long = 0L

    internal val orderPushMutex = kotlinx.coroutines.sync.Mutex()

    @Volatile
    internal var activeOrderPushFields: Set<String> = emptySet()

    @Volatile
    internal var gatewayFolderOrderAnchored: Boolean = false

    @Volatile
    internal var gatewayCustomConvOrder: Map<String, List<String>> = emptyMap()

    @Volatile
    internal var gatewayCustomFolderOrder: List<String> = emptyList()

    @Volatile
    internal var gatewayPinnedFolderIds: List<String> = emptyList()

    @Volatile
    internal var gatewayPinnedConvOrder: List<String> = emptyList()

    @Volatile
    internal var gatewayExpandedFolderIds: List<String> = emptyList()

    @Volatile
    internal var gatewayCollapsedFolderIds: List<String> = emptyList()

    @Volatile
    internal var isLazyRefreshingQuota = false

    /** Gateway push hints for list changes; polling below is the fallback and a slow safety net. */
    internal val eventsClient = ConversationEventsClient(
        prefs = prefs,
        baseUrlProvider = { apiClient.currentBaseUrl },
        onRelayUnavailable = {
            if (prefs.isPaired()) {
                viewModelScope.launch {
                    connectionManager?.probeEndpoints(prefs)
                }
            }
        }
    )
    /** Heartbeat facts backing the connection dot in the home quota bar. */
    val linkSnapshot: kotlinx.coroutines.flow.StateFlow<com.antigravity.mobile.data.service.LinkSnapshot> = eventsClient.snapshot
    fun reconnectEvents() = eventsClient.reconnect()
    fun reconnectEventsIfStale() = eventsClient.reconnectIfStale()

    @Volatile internal var lastNotifiedRouteUrl: String? = null
    internal val routeChangeListener: (String) -> Unit = { newUrl ->
        viewModelScope.launch {
            if (prefs.isPaired() && !ConnectionManager.isSameEndpoint(lastNotifiedRouteUrl, newUrl)) {
                lastNotifiedRouteUrl = newUrl
                conversationsListETag = null
                Log.d("ConvListVM", "Route changed to $newUrl; reconnecting events and refreshing list/quota")
                eventsClient.reconnect()
                loadConversations(force = true)
                draftSyncManager?.pullAllOrIncremental()
                loadQuotas()
                refreshModelCatalogIfNeeded(force = false)
            }
        }
    }

    init {
        draftSyncManager?.let { mgr ->
            viewModelScope.launch {
                mgr.draftListChanges.collect {
                    reloadFromCacheAsync()
                }
            }
        }
        viewModelScope.launch {
            _quotaData.collect { resp ->
                com.antigravity.mobile.data.service.ModelPickerQuotaCache.account.value = resp?.currentAccount
                if (resp != null) {
                    com.antigravity.mobile.widget.WidgetUpdater.onQuotaSynced(prefs.appContext, resp)
                }
                val email = resp?.currentAccount?.email?.trim()?.lowercase().orEmpty()
                if (email.isNotEmpty()) {
                    val prev = lastObservedAccountEmail
                    lastObservedAccountEmail = email
                    if (prev != null && prev != email) {
                        loadModelCatalog(force = true)
                    }
                }
            }
        }
        viewModelScope.launch {
            var initialized = false
            prefs.conversationSortOrderFlow.collect { newOrder ->
                if (initialized) {
                    reapplyCurrentSortOrder()
                    if (prefs.isPaired() && !suppressOrderSyncPush) {
                        val gatewayMode = when (newOrder) {
                            PreferencesManager.SORT_ORDER_CREATED -> "creation"
                            PreferencesManager.SORT_ORDER_LAST_PROMPT -> "last_prompt"
                            else -> "activity"
                        }
                        pushConversationOrderPatch(
                            orderMode = gatewayMode,
                            onReapplyLocalDelta = {
                                if (prefs.conversationSortOrder != newOrder) {
                                    suppressOrderSyncPush = true
                                    prefs.conversationSortOrder = newOrder
                                    suppressOrderSyncPush = false
                                }
                                reapplyCurrentSortOrder()
                            }
                        )
                    }
                } else {
                    initialized = true
                }
            }
        }
        viewModelScope.launch {
            var initialized = false
            prefs.conversationGroupByFlow.collect {
                if (initialized) {
                    applyFilter()
                } else {
                    initialized = true
                }
            }
        }
        viewModelScope.launch {
            var initialized = false
            prefs.sortProjectFoldersByRecentActivityFlow.collect {
                if (initialized) {
                    applyFilter()
                } else {
                    initialized = true
                }
            }
        }
        viewModelScope.launch {
            var initialized = false
            prefs.showHomeStatusFilterBarFlow.collect { enabled ->
                if (initialized) {
                    if (!enabled && _selectedStatusFilter.value != StatusQuickFilter.ALL) {
                        _selectedStatusFilter.value = StatusQuickFilter.ALL
                    }
                    applyFilter()
                } else {
                    initialized = true
                }
            }
        }
        val initEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val warmCachedJson = prefs.peekCachedConversationsJson()
        if (!warmCachedJson.isNullOrBlank()) {
            rawConversations = decodeAndApplyInitialConversations(warmCachedJson)
        } else {
            // Hydrate CacheManager disk JSON off the main thread so cold-start Activity.onCreate
            // never blocks UI rendering on file I/O (eliminating StrictMode DiskReadViolation).
            viewModelScope.launch {
                val cachedList = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    readInitialConversationsFromDisk()
                }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != initEpoch) return@launch
                if (cachedList.isNotEmpty() && rawConversations.isEmpty()) {
                    val filtered = cachedList.filter { !deletedCascadeIds.contains(it.id) }
                    if (filtered.isNotEmpty()) {
                        rawConversations = filtered
                        applyHydratedInitialConversations(filtered)
                    }
                }
            }
        }
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            val cachedProjects = loadInitialProjects()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != initEpoch) return@launch
            if (cachedProjects.isNotEmpty() && _projects.value.isEmpty()) {
                _projects.value = cachedProjects
            }
        }
        connectionManager?.addOnRouteChangedListener(routeChangeListener)
        if (prefs.isPaired()) {
            loadConversations()
            draftSyncManager?.pullAllOrIncremental()
            syncConversationOrderFromGateway()
            loadQuotas()
            loadProjects()
            refreshModelCatalogIfNeeded(force = false)
            prewarmMcpAndSkillsCache()
            refreshPluginUIEntrypoints()
        } else {
            _uiState.value = ConversationListUiState.Success(emptyList())
        }
    }

    fun syncConversationOrderFromGateway() = syncConversationOrderFromGatewayImpl()







    fun moveConversationInManualOrder(folderKey: String, conversationId: String, delta: Int) = moveConversationInManualOrderImpl(folderKey, conversationId, delta)


    // region Workbench Mode (G2 / G3) — Status filter, workspace folders, overflow cap & reorder

    fun selectStatusFilter(filter: StatusQuickFilter) = selectStatusFilterImpl(filter)


    fun clearStatusFilter() = clearStatusFilterImpl()


    fun isFolderCollapsed(folderId: String): Boolean = isFolderCollapsedImpl(folderId)


    fun toggleFolderCollapse(folderId: String) = toggleFolderCollapseImpl(folderId)


    fun expandFolderIfCollapsed(folderId: String) = expandFolderIfCollapsedImpl(folderId)


    fun areAllFoldersCollapsed(sections: List<WorkspaceSection>): Boolean = areAllFoldersCollapsedImpl(sections)


    fun toggleAllFoldersCollapse(sections: List<WorkspaceSection>) = toggleAllFoldersCollapseImpl(sections)


    fun toggleFolderOverflow(
        folderId: String,
        isArchivedScope: Boolean = _selectedWorkspaceFilter.value == WorkspaceFilter.Archived
    ) = toggleFolderOverflowImpl(folderId, isArchivedScope)


    fun togglePinFolder(folderId: String) = togglePinFolderImpl(folderId)


    val hasCustomFolderOrder: Boolean
        get() = gatewayCustomFolderOrder.isNotEmpty()

    fun canMoveFolder(folderId: String, down: Boolean, sections: List<WorkspaceSection>): Boolean = canMoveFolderImpl(folderId, down, sections)


    fun moveFolder(folderId: String, down: Boolean, sections: List<WorkspaceSection>) = moveFolderImpl(folderId, down, sections)


    fun moveFolderRelative(
        sourceFolderId: String,
        targetFolderId: String,
        after: Boolean,
        sections: List<WorkspaceSection>
    ): Boolean = moveFolderRelativeImpl(sourceFolderId, targetFolderId, after, sections)


    fun resetCustomFolderOrder() = resetCustomFolderOrderImpl()




    fun canMoveConversationInFolder(item: ConversationItem, down: Boolean): Boolean = canMoveConversationInFolderImpl(item, down)


    fun moveConversationInFolder(item: ConversationItem, down: Boolean): Boolean = moveConversationInFolderImpl(item, down)


    fun moveConversationRelative(sourceId: String, targetId: String, after: Boolean): Boolean = moveConversationRelativeImpl(sourceId, targetId, after)


    fun resetManualOrderForFolder(folderId: String) = resetManualOrderForFolderImpl(folderId)


    fun resolveProjectForSection(section: WorkspaceSection): ProjectItem = resolveProjectForSectionImpl(section)



    // endregion


    fun reapplyCurrentSortOrder() = reapplyCurrentSortOrderImpl()







    internal var reloadCacheJob: kotlinx.coroutines.Job? = null

    fun reloadFromCache() = reloadFromCacheImpl()


    /**
     * Offloads draft disk checks and fallback JSON cache decoding to Dispatchers.IO so
     * pressing Back from ChatScreen never stalls the UI thread during popExitTransition.
     */
    fun reloadFromCacheAsync() = reloadFromCacheAsyncImpl()


    fun onDemoModeEntered() {
        onDemoModeEnteredImpl()
        refreshPluginUIEntrypoints(force = true)
    }


    fun startAutoRefresh() = startAutoRefreshImpl()






    fun stopAutoRefresh() = stopAutoRefreshImpl()


    fun resetForGatewaySwitch() {
        _isMarkingAllRead.value = false
        pluginUIEntrypointStore.resetForGatewaySwitch()
        resetForGatewaySwitchImpl()
        if (prefs.isPaired() || prefs.isDemoMode) {
            refreshPluginUIEntrypoints(force = true)
        }
    }








    internal var persistConversationsJob: kotlinx.coroutines.Job? = null
    @Volatile internal var pendingCacheSnapshot: List<ConversationItem>? = null


    fun flushPendingCacheWrites() = flushPendingCacheWritesImpl()




    suspend fun loadInitialData(): Boolean = loadInitialDataImpl()



    fun refresh(onComplete: (() -> Unit)? = null) {
        refreshPluginUIEntrypoints(force = true)
        refreshImpl(onComplete)
    }

    fun refreshPluginUIEntrypoints(force: Boolean = false) {
        if (!prefs.isPaired() && !prefs.isDemoMode) return
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            if (force) {
                pluginUIEntrypointStore.refresh(apiClient, isDemoMode = prefs.isDemoMode)
            } else {
                pluginUIEntrypointStore.refreshIfNeeded(apiClient, isDemoMode = prefs.isDemoMode)
            }
        }
    }


    fun loadConversations(force: Boolean = false) = loadConversationsImpl(force)


    fun loadQuotas() = loadQuotasImpl()



    fun refreshQuotas(lazy: Boolean = false) = refreshQuotasImpl(lazy)


    fun loadTokenHistory(force: Boolean = false) = loadTokenHistoryImpl(force)


    fun switchCockpitAccount(accountId: String) = switchCockpitAccountImpl(accountId)


    suspend fun claimBankedQuotaReset(
        resetId: String,
        requestId: String
    ): Result<CockpitQuotaResponse> = claimBankedQuotaResetImpl(resetId, requestId)


    fun loadProjects() = loadProjectsImpl()


    fun upsertConversation(item: ConversationItem) = upsertConversationImpl(item)


    fun createLocalDraftSession(
        project: ProjectItem,
        draftText: String = "",
        draftSlashCommands: List<com.antigravity.mobile.data.model.SlashCommandOption> = emptyList()
    ): LocalDraftSession = createLocalDraftSessionImpl(project, draftText, draftSlashCommands)


    fun notifySessionFocus(cascadeId: String) = notifySessionFocusImpl(cascadeId)


    fun markConversationAsRead(cascadeId: String) = markConversationAsReadImpl(cascadeId)


    fun markablePendingUnreadConversations(
        items: List<ConversationItem> = currentScopedConversations()
    ): List<ConversationItem> = markablePendingUnreadConversationsImpl(items)


    suspend fun markAllPendingUnreadAsRead(
        items: List<ConversationItem> = markablePendingUnreadConversations()
    ): Int = markAllPendingUnreadAsReadImpl(items)


    fun setConversationUnread(cascadeId: String, unread: Boolean) = setConversationUnreadImpl(cascadeId, unread)


    fun deleteCascadeImpact(cascadeId: String): ConversationDeleteCascadeImpact = deleteCascadeImpactImpl(cascadeId)


    fun deleteConversation(cascadeId: String) = deleteConversationImpl(cascadeId)


    fun isConversationDeleted(cascadeId: String): Boolean = isConversationDeletedImpl(cascadeId)


    fun removeConversationLocally(cascadeId: String) = removeConversationLocallyImpl(cascadeId)


    fun togglePinConversation(cascadeId: String) = togglePinConversationImpl(cascadeId)


    fun toggleMuteConversation(cascadeId: String) = toggleMuteConversationImpl(cascadeId)


    fun toggleStarConversation(cascadeId: String) = toggleStarConversationImpl(cascadeId)


    fun toggleArchiveConversation(cascadeId: String) = toggleArchiveConversationImpl(cascadeId)


    fun renameConversation(cascadeId: String, newTitle: String) = renameConversationImpl(cascadeId, newTitle)


    fun updateProjectAlias(project: ProjectItem, newAlias: String) = updateProjectAliasImpl(project, newAlias)


    fun loadArchivedProjects() = loadArchivedProjectsImpl()


    fun setProjectArchived(projectId: String, archived: Boolean, onResult: ((Boolean) -> Unit)? = null) = setProjectArchivedImpl(projectId, archived, onResult)


    fun moveConversationToProject(item: ConversationItem, targetProjectId: String, onResult: ((Boolean) -> Unit)? = null) = moveConversationToProjectImpl(item, targetProjectId, onResult)


    /** 按 3 分钟节流或主机/路由变更自动静默刷新模型目录，对齐 iOS ModelCatalogStore.refreshIfNeeded。 */
    fun refreshModelCatalogIfNeeded(force: Boolean = false) = refreshModelCatalogIfNeededImpl(force)


    /** 用户在设置页主动修改首选/次选模型：立即更新本地并按 Last-Write-Wins 通过网关按当前账号持久化保存。 */
    fun saveFavoriteModels(favorite1: String, favorite2: String) = saveFavoriteModelsImpl(favorite1, favorite2)


    /** 用户在设置页主动修改 Orchestrator 全局执行模型（空字符串 = 自动/默认）：
     *  立即乐观更新本地缓存，并通过网关原子写回 ~/.gemini/config/config.json 与刷新 orchSpecs。 */
    fun saveOrchestratorExecutorModel(modelId: String) = saveOrchestratorExecutorModelImpl(modelId)


    /** 设置页「默认模型」、下拉刷新与切号刷新用：向网关取可选模型目录并同步跨端账号偏好。 */
    suspend fun loadModelCatalog(force: Boolean = false): Result<com.antigravity.mobile.data.model.ModelsResponse> = loadModelCatalogImpl(force)


    fun onSearchQueryChanged(query: String) = onSearchQueryChangedImpl(query)


    fun toggleBranchGroup(parentId: String, hasAction: Boolean) = toggleBranchGroupImpl(parentId, hasAction)


    companion object {
        internal const val PERSIST_CONVERSATIONS_DEBOUNCE_MS = 2_500L

        internal fun isActivelyWorking(item: ConversationItem): Boolean =
            !item.status.needsAction && !item.status.isError && item.isWorking

        internal fun groupForSorting(items: List<ConversationItem>): List<BranchGroup> {
            if (items.isEmpty()) return emptyList()
            val byId = HashMap<String, ConversationItem>(items.size)
            val uniqueItems = ArrayList<ConversationItem>(items.size)
            for (item in items) {
                if (item.id.isBlank()) continue
                if (!byId.containsKey(item.id)) {
                    byId[item.id] = item
                    uniqueItems.add(item)
                }
            }
            if (uniqueItems.isEmpty()) return emptyList()
            val branchesByRoot = LinkedHashMap<String, MutableList<ConversationItem>>()
            val roots = ArrayList<ConversationItem>(uniqueItems.size)

            fun resolveSortingRootId(item: ConversationItem): String? {
                if (!item.isSideQuestion) return null
                var currentParentId = item.branchParentId?.trim()
                var highestVisibleAncestor: String? = null
                val visited = HashSet<String>()
                visited.add(item.id)
                while (!currentParentId.isNullOrEmpty() && visited.add(currentParentId)) {
                    val parent = byId[currentParentId] ?: break
                    // Do not attach a non-archived side branch onto an archived parent during global sort.
                    if (!item.isArchived && parent.isArchived) break
                    highestVisibleAncestor = parent.id
                    if (!parent.isSideQuestion) break
                    currentParentId = parent.branchParentId?.trim()
                }
                return highestVisibleAncestor
            }

            for (item in uniqueItems) {
                val rootId = resolveSortingRootId(item)
                if (rootId != null) {
                    branchesByRoot.getOrPut(rootId) { mutableListOf() }.add(item)
                } else {
                    roots.add(item)
                }
            }
            val groups = roots.mapTo(ArrayList(roots.size)) { root ->
                BranchGroup(root = root, branches = branchesByRoot[root.id].orEmpty())
            }
            val emitted = HashSet<String>(uniqueItems.size)
            for (group in groups) {
                emitted.add(group.root.id)
                for (b in group.branches) emitted.add(b.id)
            }
            if (emitted.size < uniqueItems.size) {
                for (item in uniqueItems) {
                    if (emitted.add(item.id)) {
                        groups.add(BranchGroup(root = item, branches = emptyList()))
                    }
                }
            }
            return groups
        }

        /**
         * Group-aware conversation sorting:
         * - In Recent Activity mode, a parent conversation inherits pending-action (`ACTION`),
         *   actively-working (`RUNNING` / `hasRunningTasks`), and latest activity timestamp
         *   from its attached `/btw` side-question branches (including nested branches) so active
         *   side branches bubble their parent group to the top instead of staying buried below.
         * - Within each parent group, attached branches are ordered with ACTION/working first so
         *   the collapsed drawer preview highlights the active branch.
         * - In Creation Time mode, preserves stable creation + manual ordering without status bubbling.
         */
        internal fun sortConversationsWithBranches(
            items: List<ConversationItem>,
            sortOrder: String,
            pinnedOrder: List<String> = emptyList(),
            manualRanks: Map<String, List<String>> = emptyMap()
        ): List<ConversationItem> {
            if (items.size <= 1) return items
            val groups = groupForSorting(items)
            val isCreatedSort = sortOrder == PreferencesManager.SORT_ORDER_CREATED
            val isLastPromptSort = sortOrder == PreferencesManager.SORT_ORDER_LAST_PROMPT
            val pinnedRankMap = pinnedOrder.withIndex().associate { (i, id) -> id to i }
            fun activityEpochMs(item: ConversationItem): Long =
                if (isLastPromptSort) item.lastUserInputEpochMs else item.lastModifiedEpochMs

            val branchComparator = if (isCreatedSort) {
                compareByDescending<ConversationItem> { it.createdAtEpochMs }
                    .thenByDescending { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            } else {
                compareByDescending<ConversationItem> { it.status.needsAction }
                    .thenByDescending { isActivelyWorking(it) }
                    .thenByDescending { activityEpochMs(it) }
                    .thenByDescending { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            }

            class SortableGroup(
                val root: ConversationItem,
                val branches: List<ConversationItem>,
                val hasAction: Boolean,
                val isWorking: Boolean,
                val latestActivityMs: Long
            )

            val sortableGroups = groups.map { g ->
                val sortedBranches = if (g.branches.size > 1) {
                    g.branches.sortedWith(branchComparator)
                } else {
                    g.branches
                }
                val hasAction = g.root.status.needsAction || sortedBranches.any { it.status.needsAction }
                val isWorking = isActivelyWorking(g.root) || sortedBranches.any { isActivelyWorking(it) }
                var latestMs = activityEpochMs(g.root)
                for (b in sortedBranches) {
                    val bms = activityEpochMs(b)
                    if (bms > latestMs) latestMs = bms
                }
                SortableGroup(
                    root = g.root,
                    branches = sortedBranches,
                    hasAction = hasAction,
                    isWorking = isWorking,
                    latestActivityMs = latestMs
                )
            }

            val orderedGroups = if (isCreatedSort) {
                val base = sortableGroups.sortedWith(
                    compareByDescending<SortableGroup> { it.root.isPinned }
                        .thenBy { if (it.root.isPinned) (pinnedRankMap[it.root.id] ?: -1) else 0 }
                        .thenByDescending { it.root.isDraft }
                        .thenByDescending { it.root.createdAtEpochMs }
                        .thenByDescending { it.root.lastModifiedEpochMs }
                        .thenBy { it.root.id }
                )
                if (manualRanks.isNotEmpty()) {
                    val byRootId = base.associateBy { it.root.id }
                    val orderedRoots = WorkbenchGroupingEngine.applyingManualConversationOrder(
                        manualRanks,
                        base.map { it.root }
                    )
                    orderedRoots.mapNotNull { byRootId[it.id] }
                } else {
                    base
                }
            } else {
                sortableGroups.sortedWith(
                    compareByDescending<SortableGroup> { it.root.isPinned }
                        .thenBy { if (it.root.isPinned) (pinnedRankMap[it.root.id] ?: -1) else 0 }
                        .thenByDescending { it.hasAction }
                        .thenByDescending { it.isWorking }
                        .thenByDescending { it.latestActivityMs }
                        .thenByDescending { it.root.lastModifiedEpochMs }
                        .thenBy { it.root.id }
                )
            }

            val result = ArrayList<ConversationItem>(items.size)
            for (g in orderedGroups) {
                result.add(g.root)
                result.addAll(g.branches)
            }
            return result
        }

        internal fun hasNewUrgentConversationOrGroup(
            previous: List<ConversationItem>,
            sorted: List<ConversationItem>
        ): Boolean {
            val prevActionIds = previous.filter { it.status.needsAction }.mapTo(HashSet()) { it.id }
            if (sorted.any { it.status.needsAction && !prevActionIds.contains(it.id) }) return true

            val prevWorkingIds = previous.filter { isActivelyWorking(it) }.mapTo(HashSet()) { it.id }
            if (sorted.any { isActivelyWorking(it) && !prevWorkingIds.contains(it.id) }) return true

            val prevGroups = groupForSorting(previous)
            val prevActionRoots = prevGroups
                .filter { g -> g.root.status.needsAction || g.branches.any { it.status.needsAction } }
                .mapTo(HashSet()) { it.root.id }
            val prevWorkingRoots = prevGroups
                .filter { g -> isActivelyWorking(g.root) || g.branches.any { isActivelyWorking(it) } }
                .mapTo(HashSet()) { it.root.id }

            val sortedGroups = groupForSorting(sorted)
            return sortedGroups.any { g ->
                val hasAction = g.root.status.needsAction || g.branches.any { it.status.needsAction }
                val isWorking = isActivelyWorking(g.root) || g.branches.any { isActivelyWorking(it) }
                (hasAction && !prevActionRoots.contains(g.root.id)) ||
                    (isWorking && !prevWorkingRoots.contains(g.root.id))
            }
        }

        internal fun bufferGroupReorderDuringCooldown(
            previous: List<ConversationItem>,
            sorted: List<ConversationItem>
        ): List<ConversationItem> {
            val sortedGroups = groupForSorting(sorted)
            val sortedByRootId = sortedGroups.associateBy { it.root.id }
            val prevRootIds = groupForSorting(previous).map { it.root.id }
            val prevRootIdSet = prevRootIds.toHashSet()
            val preserved = prevRootIds.mapNotNull { sortedByRootId[it] }
            val added = sortedGroups.filter { !prevRootIdSet.contains(it.root.id) }

            fun groupHasAction(g: BranchGroup): Boolean =
                g.root.status.needsAction || g.branches.any { it.status.needsAction }

            fun groupIsWorking(g: BranchGroup): Boolean =
                !groupHasAction(g) && (isActivelyWorking(g.root) || g.branches.any { isActivelyWorking(it) })

            val orderedGroups =
                (added.filter { it.root.isPinned } + preserved.filter { it.root.isPinned }) +
                (added.filter { !it.root.isPinned && groupHasAction(it) } + preserved.filter { !it.root.isPinned && groupHasAction(it) }) +
                (added.filter { !it.root.isPinned && groupIsWorking(it) } + preserved.filter { !it.root.isPinned && groupIsWorking(it) }) +
                (added.filter { !it.root.isPinned && !groupHasAction(it) && !groupIsWorking(it) } +
                    preserved.filter { !it.root.isPinned && !groupHasAction(it) && !groupIsWorking(it) })

            val result = ArrayList<ConversationItem>(sorted.size)
            for (g in orderedGroups) {
                result.add(g.root)
                result.addAll(g.branches)
            }
            return result
        }

        /** 将有序会话列表归组为顶层节点及其拍平后的附属旁路列表（支持多层旁路拍平，避免套娃折叠）。 */
        fun groupConversationsWithBranches(items: List<ConversationItem>): List<BranchGroup> {
            if (items.isEmpty()) return emptyList()
            val byId = HashMap<String, ConversationItem>(items.size)
            val uniqueItems = ArrayList<ConversationItem>(items.size)
            for (item in items) {
                if (item.id.isBlank()) continue
                if (!byId.containsKey(item.id)) {
                    byId[item.id] = item
                    uniqueItems.add(item)
                }
            }
            if (uniqueItems.isEmpty()) return emptyList()
            val branchesByRoot = LinkedHashMap<String, MutableList<ConversationItem>>()
            val roots = ArrayList<ConversationItem>(uniqueItems.size)

            fun resolveVisibleRootId(item: ConversationItem): String? {
                if (!item.isSideQuestion) return null
                var currentParentId = item.branchParentId?.trim()
                var highestVisibleAncestor: String? = null
                val visited = HashSet<String>()
                visited.add(item.id)
                while (!currentParentId.isNullOrEmpty() && visited.add(currentParentId)) {
                    val parent = byId[currentParentId] ?: break
                    highestVisibleAncestor = parent.id
                    if (!parent.isSideQuestion) break
                    currentParentId = parent.branchParentId?.trim()
                }
                return highestVisibleAncestor
            }

            for (item in uniqueItems) {
                val rootId = resolveVisibleRootId(item)
                if (rootId != null) {
                    branchesByRoot.getOrPut(rootId) { mutableListOf() }.add(item)
                } else {
                    roots.add(item)
                }
            }
            val groups = roots.mapTo(ArrayList(roots.size)) { root ->
                BranchGroup(root = root, branches = branchesByRoot[root.id].orEmpty())
            }
            // 防御性兜底：极端环引用情况下不丢失任何会话
            val emitted = HashSet<String>(uniqueItems.size)
            for (group in groups) {
                emitted.add(group.root.id)
                for (b in group.branches) emitted.add(b.id)
            }
            if (emitted.size < uniqueItems.size) {
                for (item in uniqueItems) {
                    if (emitted.add(item.id)) {
                        groups.add(BranchGroup(root = item, branches = emptyList()))
                    }
                }
            }
            return groups
        }

        /**
         * 清洗并去重 SearchConversations 返回的全文命中：
         * - SQLite FTS5 按 chunk 索引，同一会话的多个分段命中会返回重复的 cascadeId；
         *   必须在进入 LazyColumn 前按 cascadeId 去重并过滤空 ID，防止 `hit_<cascadeId>` 键冲突闪退。
         * - 保留服务端排序最靠前的命中，若首条摘要为空则用后续同会话命中补全 snippet。
         * - 排除子代理会话，并遵守当前工作区筛选（含父会话在作用域内的 `/btw` 旁路会话）。
         */
        internal fun sanitizeContentSearchResults(
            results: List<ConversationSearchResult>,
            rawConversations: List<ConversationItem>,
            activeFilter: WorkspaceFilter?
        ): List<ConversationSearchResult> {
            if (results.isEmpty()) return emptyList()
            val scopedIds = rawConversations
                .asSequence()
                .filter { !it.isSubagent && (activeFilter?.matches(it) ?: true) }
                .map { it.id }
                .toHashSet()

            val deduped = LinkedHashMap<String, ConversationSearchResult>(results.size)
            for (hit in results) {
                val cid = hit.cascadeId.trim()
                if (cid.isEmpty()) continue
                val parentId = hit.parentConversationId?.trim().orEmpty()
                val allowed = if (activeFilter != null) {
                    cid in scopedIds || (hit.isSideQuestion && parentId.isNotEmpty() && parentId in scopedIds)
                } else {
                    scopedIds.isEmpty() || cid in scopedIds || (hit.isSideQuestion && parentId.isNotEmpty() && parentId in scopedIds)
                }
                if (!allowed) continue

                val normalized = if (cid == hit.cascadeId) hit else hit.copy(cascadeId = cid)
                val existing = deduped[cid]
                if (existing == null) {
                    deduped[cid] = normalized
                } else if (existing.snippet.isBlank() && normalized.snippet.isNotBlank()) {
                    deduped[cid] = existing.copy(
                        snippet = normalized.snippet,
                        snippetMatchRanges = normalized.snippetMatchRanges
                    )
                }
            }
            return deduped.values.toList()
        }
    }

    fun toggleWorkspaceFilter(item: ConversationItem) = toggleWorkspaceFilterImpl(item)


    fun loadArchivedConversationsPage(reset: Boolean = false, queryOverride: String? = null) = loadArchivedConversationsPageImpl(reset, queryOverride)


    fun selectWorkspaceFilter(filter: WorkspaceFilter) = selectWorkspaceFilterImpl(filter)


    fun clearWorkspaceFilter() = clearWorkspaceFilterImpl()


    fun resolveProjectForFilter(filter: WorkspaceFilter): ProjectItem? = resolveProjectForFilterImpl(filter)






    /** Unfiltered (ignores the search box) list of top-level conversations, for share-target pickers. */
    fun allConversations(): List<ConversationItem> = rawConversations.filter { !it.isSubagent }

    fun getConversation(cascadeId: String): ConversationItem? {
        return rawConversations.find { it.id == cascadeId }
            ?: archivedPageItems.find { it.id == cascadeId }
    }

    fun getWorkspaceName(cascadeId: String): String? {
        return rawConversations.find { it.id == cascadeId }?.workspaceName
            ?: prefs.getLocalDraftSession(cascadeId)?.let { if (it.project.isPureChat) "Chat" else it.project.name }
    }

    fun getDraftProject(cascadeId: String): ProjectItem? {
        return rawConversations.find { it.id == cascadeId }?.draftProject
            ?: prefs.getLocalDraftSession(cascadeId)?.project
    }

    /**
     * Unpairs only the currently active gateway profile.
     * If another paired host remains, switches smoothly to it; otherwise clears state and invokes [onAllRemoved].
     */
    fun unpairActiveGateway(onAllRemoved: () -> Unit = {}) = unpairActiveGatewayImpl(onAllRemoved)


    fun unpair(onComplete: () -> Unit = {}) = unpairImpl(onComplete)


    fun smartProbeAndReload() = smartProbeAndReloadImpl()


    suspend fun runLinkProbe(): List<com.antigravity.mobile.data.service.DiagnosticHopResult> = runLinkProbeImpl()


    suspend fun probeUpstreamLaunchCapability(): com.antigravity.mobile.data.service.UpstreamLaunchCapability = probeUpstreamLaunchCapabilityImpl()


    suspend fun launchUpstreamAndWait(
        targetHint: String?,
        onStatusUpdate: (String) -> Unit
    ): com.antigravity.mobile.data.service.UpstreamLaunchOutcome = launchUpstreamAndWaitImpl(targetHint, onStatusUpdate)


    suspend fun copyFieldDiagnosticLogs(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogCopyResult = copyFieldDiagnosticLogsImpl(context)


    suspend fun exportFieldDiagnosticMarkdown(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogExportResult = exportFieldDiagnosticMarkdownImpl(context)


    internal fun isEventsScopeActiveForTest(): Boolean = eventsClient.isScopeActiveForTest()

    override fun onCleared() {
        connectionManager?.removeOnRouteChangedListener(routeChangeListener)
        contentSearchSeq++
        contentSearchJob?.cancel()
        contentSearchJob = null
        stopAutoRefresh()
        eventsClient.close()
        super.onCleared()
    }
}

