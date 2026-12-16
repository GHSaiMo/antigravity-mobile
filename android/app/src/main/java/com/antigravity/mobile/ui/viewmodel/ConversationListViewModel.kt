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
private const val EVENTS_SAFETY_POLL_MS = 60_000L

/** Cooldown window for background list reordering so concurrent running sessions don't swap rows rapidly. */
private const val REORDER_COOLDOWN_MS = 8_000L

/** Auto-refresh cooldown for Token History tab (15s, aligned with gateway incremental cache). */
private const val TOKEN_HISTORY_REFRESH_INTERVAL_MS = 15_000L

/** Auto-refresh interval for /gateway/models catalog (20s; gateway caches upstream models 5m so non-forced GET is instant and keeps cross-device model prefs synced). */
private const val MODEL_CATALOG_REFRESH_INTERVAL_MS = 20_000L

sealed interface ConversationListUiState {
    data object Loading : ConversationListUiState
    data class Success(val conversations: List<ConversationItem>) : ConversationListUiState
    data class Error(val message: String) : ConversationListUiState
}

sealed interface WorkspaceFilter {
    data object Chat : WorkspaceFilter
    data object Starred : WorkspaceFilter
    data class Workspace(val name: String) : WorkspaceFilter
    data object Archived : WorkspaceFilter

    val displayName: String
        get() = when (this) {
            is Chat -> "Chat"
            is Starred -> "已星标".loc
            is Workspace -> name
            is Archived -> "已归档".loc
        }

    val isPureChat: Boolean
        get() = this is Chat

    val isStarred: Boolean
        get() = this is Starred

    val isArchived: Boolean
        get() = this is Archived

    fun matches(item: ConversationItem): Boolean = when (this) {
        is Chat -> !item.isArchived && item.isPureChat
        is Starred -> !item.isArchived && item.isStarred
        is Workspace -> !item.isArchived && !item.isPureChat && item.workspaceName == name
        is Archived -> item.isArchived
    }
}

data class WorkspaceFilterOption(
    val filter: WorkspaceFilter,
    val count: Int,
    val latestModifiedMs: Long,
    val isScheduledTask: Boolean = false
)

data class BranchGroup(
    val root: ConversationItem,
    val branches: List<ConversationItem>
)

enum class StatusQuickFilter(val rawKey: String) {
    ALL("all"),
    RUNNING("running"),
    NEEDS_ACTION("needsAction"),
    ERROR("error"),
    COMPLETED("completed");

    val title: String
        get() = when (this) {
            ALL -> "全部".loc
            RUNNING -> "运行中".loc
            NEEDS_ACTION -> "待处理".loc
            ERROR -> "异常".loc
            COMPLETED -> "已完成".loc
        }

    fun matches(item: ConversationItem, @Suppress("UNUSED_PARAMETER") hasLocalDraft: Boolean = false): Boolean = when (this) {
        ALL -> true
        RUNNING -> !item.status.needsAction && item.isWorking
        NEEDS_ACTION -> item.status.needsAction || (!item.isWorking && !item.status.isError && item.isUnread)
        ERROR -> !item.status.needsAction && !item.isWorking && item.status.isError
        COMPLETED -> !item.status.needsAction && !item.isWorking && !item.status.isError && !item.isUnread
    }
}

data class StatusFilterCounts(
    val all: Int = 0,
    val running: Int = 0,
    val needsAction: Int = 0,
    val error: Int = 0,
    val completed: Int = 0
) {
    fun countFor(filter: StatusQuickFilter): Int = when (filter) {
        StatusQuickFilter.ALL -> all
        StatusQuickFilter.RUNNING -> running
        StatusQuickFilter.NEEDS_ACTION -> needsAction
        StatusQuickFilter.ERROR -> error
        StatusQuickFilter.COMPLETED -> completed
    }
}

data class WorkspaceSection(
    val folderId: String,
    val displayName: String,
    val subtitle: String? = null,
    val workspaceName: String,
    val workspaceUri: String? = null,
    val projectId: String? = null,
    val isPureChat: Boolean = false,
    val isScheduledTask: Boolean = false,
    val activeCount: Int = 0,
    val runningCount: Int = 0,
    val needsActionCount: Int = 0,
    val errorCount: Int = 0,
    val unreadCount: Int = 0,
    val draftCount: Int = 0,
    val totalCount: Int = 0,
    val groups: List<BranchGroup> = emptyList(),
    val visibleGroups: List<BranchGroup> = emptyList(),
    val hiddenGroups: List<BranchGroup> = emptyList(),
    val visibleItems: List<ConversationItem> = emptyList(),
    val hiddenOverflowCount: Int = 0,
    val isCollapsed: Boolean = false,
    val isExpandedOverflow: Boolean = false,
    val isPinned: Boolean = false,
    val hasCustomOrder: Boolean = false
) {
    val id: String get() = folderId
}

/**
 * Pure manual-order & workspace-grouping algorithms mirroring Desktop Web and iOS
 * (`ConversationManualOrder.swift` + `ConversationListViewModel.makeWorkspaceSections`).
 */
object WorkbenchGroupingEngine {
    const val DEFAULT_FOLDER_VISIBLE_CAP = 5
    const val FOLDER_OVERFLOW_THRESHOLD = 6

    private data class OrderBucket(
        val folderId: String,
        val isPinned: Boolean,
        val isArchived: Boolean,
        val isDraft: Boolean
    )

    fun overflowFolderKey(folderId: String, isArchivedScope: Boolean): String =
        if (isArchivedScope) "archived:$folderId" else folderId

    fun savedOrder(forItem: ConversationItem, ranks: Map<String, List<String>>): List<String> {
        ranks[forItem.manualFolderId]?.let { return it }
        forItem.workspaceUri?.takeIf { it.isNotBlank() }?.let { uri ->
            ranks["folder:$uri"]?.let { return it }
        }
        ranks["name:${forItem.workspaceName}"]?.let { return it }
        return ranks["__flat__"].orEmpty()
    }

    fun hasSavedOrder(
        folderId: String,
        sample: ConversationItem?,
        ranks: Map<String, List<String>>
    ): Boolean {
        if (!ranks[folderId].isNullOrEmpty()) return true
        if (sample == null) return false
        val direct = ranks[sample.manualFolderId]
            ?: sample.workspaceUri?.takeIf { it.isNotBlank() }?.let { ranks["folder:$it"] }
            ?: ranks["name:${sample.workspaceName}"]
        return !direct.isNullOrEmpty()
    }

    fun removingOrder(
        folderId: String,
        items: List<ConversationItem>,
        ranks: Map<String, List<String>>
    ): Map<String, List<String>> {
        val next = ranks.toMutableMap()
        next.remove(folderId)
        for (item in items) {
            if (item.manualFolderId != folderId) continue
            item.workspaceUri?.takeIf { it.isNotBlank() }?.let { next.remove("folder:$it") }
            if (!item.isPureChat && item.workspaceName.isNotBlank()) {
                next.remove("name:${item.workspaceName}")
            }
        }
        return next
    }

    fun merging(visibleOrder: List<String>, intoSavedOrder: List<String>): List<String> {
        val visible = visibleOrder.toHashSet()
        val pending = visibleOrder.iterator()
        val preserved = ArrayList<String>(intoSavedOrder.size + visibleOrder.size)
        for (id in intoSavedOrder) {
            if (visible.contains(id)) {
                if (pending.hasNext()) preserved.add(pending.next())
            } else {
                preserved.add(id)
            }
        }
        while (pending.hasNext()) {
            preserved.add(pending.next())
        }
        return preserved
    }

    fun <T> applyingOrderedIds(
        savedIds: List<String>,
        elements: List<T>,
        idSelector: (T) -> String
    ): List<T> {
        if (savedIds.isEmpty() || elements.size <= 1) return elements
        val rankById = HashMap<String, Int>(savedIds.size * 2)
        savedIds.forEachIndexed { idx, id ->
            if (!rankById.containsKey(id)) rankById[id] = idx
        }
        return elements.withIndex().sortedWith(
            compareBy<IndexedValue<T>> { rankById[idSelector(it.value)] ?: -1 }
                .thenBy { it.index }
        ).map { it.value }
    }

    fun applyingManualConversationOrder(
        ranks: Map<String, List<String>>,
        creationOrder: List<ConversationItem>
    ): List<ConversationItem> {
        if (ranks.isEmpty() || creationOrder.size <= 1) return creationOrder
        val slotsByBucket = LinkedHashMap<OrderBucket, MutableList<Int>>()
        creationOrder.forEachIndexed { idx, item ->
            val bucket = OrderBucket(
                folderId = item.manualFolderId,
                isPinned = item.isPinned,
                isArchived = item.isArchived,
                isDraft = item.isDraft
            )
            slotsByBucket.getOrPut(bucket) { mutableListOf() }.add(idx)
        }
        val result = creationOrder.toMutableList()
        for ((bucket, slots) in slotsByBucket) {
            if (bucket.isDraft || bucket.isPinned || slots.size <= 1) continue
            val saved = savedOrder(creationOrder[slots[0]], ranks)
            if (saved.isEmpty()) continue
            val rankById = HashMap<String, Int>(saved.size * 2)
            saved.forEachIndexed { idx, id ->
                if (!rankById.containsKey(id)) rankById[id] = idx
            }
            val orderedSlots = slots.sortedWith(
                compareBy<Int> { rankById[creationOrder[it].id] ?: -1 }
                    .thenBy { it }
            )
            for (i in slots.indices) {
                result[slots[i]] = creationOrder[orderedSlots[i]]
            }
        }
        return result
    }

    fun computeStatusFilterCounts(
        items: List<ConversationItem>,
        @Suppress("UNUSED_PARAMETER") hasLocalDraft: (String) -> Boolean
    ): StatusFilterCounts {
        var running = 0
        var needsAction = 0
        var error = 0
        var completed = 0
        for (item in items) {
            when {
                item.status.needsAction -> needsAction++
                item.isWorking -> running++
                item.status.isError -> error++
                item.isUnread -> needsAction++
                else -> completed++
            }
        }
        return StatusFilterCounts(
            all = items.size,
            running = running,
            needsAction = needsAction,
            error = error,
            completed = completed
        )
    }

    fun filterByStatus(
        items: List<ConversationItem>,
        filter: StatusQuickFilter,
        hasLocalDraft: (String) -> Boolean
    ): List<ConversationItem> {
        if (filter == StatusQuickFilter.ALL) return items
        return items.filter { item ->
            filter.matches(item, hasLocalDraft = item.isDraft || hasLocalDraft(item.id))
        }
    }

    private fun shortenedFolderPath(uri: String?, fallbackId: String): String? {
        if (!uri.isNullOrBlank()) {
            val rawPath = runCatching { URI(uri).path }.getOrNull()?.takeIf { it.isNotBlank() }
                ?: uri.removePrefix("file://")
            val components = rawPath.split('/').filter { it.isNotEmpty() }
            if (components.size >= 2) {
                return components.takeLast(2).joinToString("/")
            }
            if (rawPath.isNotBlank()) return rawPath
        }
        val suffix = fallbackId.substringAfterLast(':', "")
        return suffix.takeIf { it.isNotEmpty() }?.take(8)
    }

    fun buildWorkspaceSections(
        items: List<ConversationItem>,
        sortOrder: String,
        pinnedFolderIds: Set<String>,
        customFolderOrder: List<String>,
        collapsedFolderIds: Set<String>,
        expandedOverflowFolderKeys: Set<String>,
        manualConversationRanks: Map<String, List<String>>,
        isArchivedScope: Boolean = false,
        isSearchOrStatusFiltered: Boolean = false,
        forceExpandedAll: Boolean = false,
        hasLocalDraft: (String) -> Boolean = { false },
        visibleCap: Int = DEFAULT_FOLDER_VISIBLE_CAP
    ): List<WorkspaceSection> {
        val allGroups = ConversationListViewModel.groupConversationsWithBranches(items)
        if (allGroups.isEmpty()) return emptyList()

        class RawBucket(
            val folderId: String,
            val displayName: String,
            val workspaceName: String,
            var workspaceUri: String?,
            var projectId: String?,
            val isPureChat: Boolean,
            var isScheduledTask: Boolean,
            var latestActivityMs: Long,
            var earliestCreatedMs: Long,
            val groups: MutableList<BranchGroup> = mutableListOf()
        )

        val bucketOrder = ArrayList<String>()
        val buckets = LinkedHashMap<String, RawBucket>()

        for (group in allGroups) {
            val root = group.root
            val folderId = root.manualFolderId
            val isChat = folderId == ConversationItem.MANUAL_CHAT_FOLDER_ID || root.isPureChat
            val title = if (isChat) {
                "独立会话".loc
            } else {
                root.workspaceName.trim().ifEmpty { "工作区".loc }
            }
            val activityMs = maxOf(
                root.lastModifiedEpochMs,
                group.branches.maxOfOrNull { it.lastModifiedEpochMs } ?: 0L
            )
            val createdMs = root.createdAtEpochMs
            val existing = buckets[folderId]
            if (existing != null) {
                if (existing.workspaceUri.isNullOrBlank() && !root.workspaceUri.isNullOrBlank()) {
                    existing.workspaceUri = root.workspaceUri
                }
                if (existing.projectId.isNullOrBlank() && !root.projectId.isNullOrBlank()) {
                    existing.projectId = root.projectId
                }
                if (!isChat && root.isScheduledTask) {
                    existing.isScheduledTask = true
                }
                if (activityMs > existing.latestActivityMs) existing.latestActivityMs = activityMs
                if (createdMs in 1 until existing.earliestCreatedMs || existing.earliestCreatedMs <= 0L) {
                    if (createdMs > 0L) existing.earliestCreatedMs = createdMs
                }
                existing.groups.add(group)
            } else {
                bucketOrder.add(folderId)
                buckets[folderId] = RawBucket(
                    folderId = folderId,
                    displayName = title,
                    workspaceName = if (isChat) "Chat" else root.workspaceName,
                    workspaceUri = root.workspaceUri,
                    projectId = root.projectId,
                    isPureChat = isChat,
                    isScheduledTask = !isChat && root.isScheduledTask,
                    latestActivityMs = activityMs,
                    earliestCreatedMs = createdMs,
                    groups = mutableListOf(group)
                )
            }
        }

        val rawList = bucketOrder.mapNotNull { buckets[it] }
        val titleCounts = HashMap<String, Int>()
        for (b in rawList) {
            titleCounts[b.displayName] = (titleCounts[b.displayName] ?: 0) + 1
        }

        val savedFolderSet = customFolderOrder.toHashSet()
        val sortByCreation = sortOrder == PreferencesManager.SORT_ORDER_CREATED

        fun sortBaseline(list: List<RawBucket>): List<RawBucket> {
            return list.sortedWith { a, b ->
                val aBottomChat = a.isPureChat && !pinnedFolderIds.contains(a.folderId) && !savedFolderSet.contains(a.folderId)
                val bBottomChat = b.isPureChat && !pinnedFolderIds.contains(b.folderId) && !savedFolderSet.contains(b.folderId)
                if (aBottomChat != bBottomChat) return@sortedWith if (aBottomChat) 1 else -1
                val aTime = if (sortByCreation) a.earliestCreatedMs else a.latestActivityMs
                val bTime = if (sortByCreation) b.earliestCreatedMs else b.latestActivityMs
                if (aTime != bTime) return@sortedWith bTime.compareTo(aTime)
                val nameCmp = a.displayName.compareTo(b.displayName, ignoreCase = true)
                if (nameCmp != 0) return@sortedWith nameCmp
                a.folderId.compareTo(b.folderId)
            }
        }

        val pinnedBase = sortBaseline(rawList.filter { pinnedFolderIds.contains(it.folderId) })
        val pinnedOrdered = applyingOrderedIds(customFolderOrder, pinnedBase) { it.folderId }

        val unpinnedBase = sortBaseline(rawList.filter { !pinnedFolderIds.contains(it.folderId) })
        val chatAtBottom = unpinnedBase.filter { it.isPureChat && !savedFolderSet.contains(it.folderId) }
        val regularUnpinned = unpinnedBase.filter { !(it.isPureChat && !savedFolderSet.contains(it.folderId)) }
        val unpinnedOrdered = applyingOrderedIds(customFolderOrder, regularUnpinned) { it.folderId } + chatAtBottom

        val orderedBuckets = pinnedOrdered + unpinnedOrdered
        val overflowThreshold = visibleCap + 1

        return orderedBuckets.map { bucket ->
            val collapsed = if (forceExpandedAll) false else collapsedFolderIds.contains(bucket.folderId)
            val overflowKey = overflowFolderKey(bucket.folderId, isArchivedScope)
            val isOverflowExpandedRaw = expandedOverflowFolderKeys.contains(overflowKey)
            val exceedsCap = bucket.groups.size >= overflowThreshold
            val shouldTruncate = !isSearchOrStatusFiltered && !isOverflowExpandedRaw && exceedsCap
            val visibleGroups = if (shouldTruncate) bucket.groups.take(visibleCap) else bucket.groups
            val hiddenGroups = if (shouldTruncate) bucket.groups.drop(visibleCap) else emptyList()

            var runningCount = 0
            var needsActionCount = 0
            var errorCount = 0
            var unreadCount = 0
            var draftCount = 0
            var activeCount = 0
            for (g in bucket.groups) {
                val allInGroup = buildList(1 + g.branches.size) {
                    add(g.root)
                    addAll(g.branches)
                }
                for (c in allInGroup) {
                    if (c.isWorking) runningCount++
                    if (c.status.needsAction) needsActionCount++
                    if (c.status.isError) errorCount++
                    if (c.isUnread) unreadCount++
                    if (c.isDraft || hasLocalDraft(c.id)) draftCount++
                    if (c.isWorking || c.status.needsAction || c.status.isError) activeCount++
                }
            }

            val subtitle = if ((titleCounts[bucket.displayName] ?: 0) > 1) {
                shortenedFolderPath(bucket.workspaceUri, bucket.folderId)
            } else {
                null
            }
            val hasCustom = hasSavedOrder(
                folderId = bucket.folderId,
                sample = bucket.groups.firstOrNull()?.root,
                ranks = manualConversationRanks
            )

            WorkspaceSection(
                folderId = bucket.folderId,
                displayName = bucket.displayName,
                subtitle = subtitle,
                workspaceName = bucket.workspaceName,
                workspaceUri = bucket.workspaceUri,
                projectId = bucket.projectId,
                isPureChat = bucket.isPureChat,
                isScheduledTask = bucket.isScheduledTask,
                activeCount = activeCount,
                runningCount = runningCount,
                needsActionCount = needsActionCount,
                errorCount = errorCount,
                unreadCount = unreadCount,
                draftCount = draftCount,
                totalCount = bucket.groups.size,
                groups = bucket.groups,
                visibleGroups = visibleGroups,
                hiddenGroups = hiddenGroups,
                visibleItems = visibleGroups.map { it.root },
                hiddenOverflowCount = hiddenGroups.size,
                isCollapsed = collapsed,
                isExpandedOverflow = isOverflowExpandedRaw && exceedsCap,
                isPinned = pinnedFolderIds.contains(bucket.folderId),
                hasCustomOrder = hasCustom
            )
        }
    }
}

class ConversationListViewModel(
    private val apiClient: ApiClient,
    val prefs: PreferencesManager,
    val cacheManager: CacheManager? = null,
    private val liveActivityManager: com.antigravity.mobile.data.service.LiveActivityNotificationManager? = null,
    val connectionManager: ConnectionManager? = null,
    private val draftSyncManager: com.antigravity.mobile.data.service.DraftSyncManager? = null
) : ViewModel() {

    val draftSyncRevision: StateFlow<Long> =
        draftSyncManager?.draftRevision ?: MutableStateFlow(0L).asStateFlow()

    private val _uiState = MutableStateFlow<ConversationListUiState>(ConversationListUiState.Loading)
    val uiState: StateFlow<ConversationListUiState> = _uiState.asStateFlow()

    private val _searchQuery = MutableStateFlow("")
    val searchQuery: StateFlow<String> = _searchQuery.asStateFlow()

    private val _expandedBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val expandedBranchParentIds: StateFlow<Set<String>> = _expandedBranchParentIds.asStateFlow()

    private val _searchCollapsedBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val searchCollapsedBranchParentIds: StateFlow<Set<String>> = _searchCollapsedBranchParentIds.asStateFlow()

    private val _manuallyCollapsedActionBranchParentIds = MutableStateFlow<Set<String>>(emptySet())
    val manuallyCollapsedActionBranchParentIds: StateFlow<Set<String>> = _manuallyCollapsedActionBranchParentIds.asStateFlow()

    private val _selectedWorkspaceFilter = MutableStateFlow<WorkspaceFilter?>(null)
    val selectedWorkspaceFilter: StateFlow<WorkspaceFilter?> = _selectedWorkspaceFilter.asStateFlow()

    private val _selectedStatusFilter = MutableStateFlow(StatusQuickFilter.ALL)
    val selectedStatusFilter: StateFlow<StatusQuickFilter> = _selectedStatusFilter.asStateFlow()

    private val _statusFilterCounts = MutableStateFlow(StatusFilterCounts())
    val statusFilterCounts: StateFlow<StatusFilterCounts> = _statusFilterCounts.asStateFlow()

    private val _isGroupedByWorkspace = MutableStateFlow(false)
    val isGroupedByWorkspace: StateFlow<Boolean> = _isGroupedByWorkspace.asStateFlow()

    private val _lastReturnedConversationId = MutableStateFlow<String?>(null)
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

    private val _workspaceSections = MutableStateFlow<List<WorkspaceSection>>(emptyList())
    val workspaceSections: StateFlow<List<WorkspaceSection>> = _workspaceSections.asStateFlow()

    private val _allWorkspaceSections = MutableStateFlow<List<WorkspaceSection>>(emptyList())
    val allWorkspaceSections: StateFlow<List<WorkspaceSection>> = _allWorkspaceSections.asStateFlow()

    private val _collapsedFolderIds = MutableStateFlow<Set<String>>(emptySet())
    val collapsedFolderIds: StateFlow<Set<String>> = _collapsedFolderIds.asStateFlow()

    private val _expandedOverflowFolderKeys = MutableStateFlow<Set<String>>(emptySet())
    val expandedOverflowFolderKeys: StateFlow<Set<String>> = _expandedOverflowFolderKeys.asStateFlow()

    data class SyncWarningLaunchState(
        val canLaunch: Boolean = false,
        val target: String? = null,
        val isLaunching: Boolean = false,
        val statusText: String? = null,
        val errorText: String? = null
    )

    private val _syncWarningMessage = MutableStateFlow<String?>(null)
    val syncWarningMessage: StateFlow<String?> = _syncWarningMessage.asStateFlow()

    /** Optional hook invoked immediately when a conversation is deleted from the list (e.g. to clear split detail). */
    var onConversationDeletedFromList: ((String) -> Unit)? = null

    private val _syncWarningLaunchState = MutableStateFlow(SyncWarningLaunchState())
    val syncWarningLaunchState: StateFlow<SyncWarningLaunchState> = _syncWarningLaunchState.asStateFlow()

    private var syncWarningLaunchProbeJob: kotlinx.coroutines.Job? = null
    private var syncWarningLaunchJob: kotlinx.coroutines.Job? = null

    private fun clearSyncWarningState() {
        syncWarningLaunchProbeJob?.cancel()
        syncWarningLaunchProbeJob = null
        syncWarningLaunchJob?.cancel()
        syncWarningLaunchJob = null
        _syncWarningMessage.value = null
        _syncWarningLaunchState.value = SyncWarningLaunchState()
    }

    private fun setSyncFailureWarning(rawError: String?, startEpoch: Long) {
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

    private val _workspaceFilterOptions = MutableStateFlow<List<WorkspaceFilterOption>>(emptyList())
    val workspaceFilterOptions: StateFlow<List<WorkspaceFilterOption>> = _workspaceFilterOptions.asStateFlow()

    private val _totalVisibleCount = MutableStateFlow(0)
    val totalVisibleCount: StateFlow<Int> = _totalVisibleCount.asStateFlow()

    private val _archivedCount = MutableStateFlow(0)
    val archivedCount: StateFlow<Int> = _archivedCount.asStateFlow()

    private val _archivedConversations = MutableStateFlow<List<ConversationItem>>(emptyList())
    val archivedConversations: StateFlow<List<ConversationItem>> = _archivedConversations.asStateFlow()

    private val _archivedProjects = MutableStateFlow<List<ProjectItem>>(emptyList())
    val archivedProjects: StateFlow<List<ProjectItem>> = _archivedProjects.asStateFlow()

    private val _isLoadingArchivedProjects = MutableStateFlow(false)
    val isLoadingArchivedProjects: StateFlow<Boolean> = _isLoadingArchivedProjects.asStateFlow()

    private val _archivedHasMore = MutableStateFlow(false)
    val archivedHasMore: StateFlow<Boolean> = _archivedHasMore.asStateFlow()

    private val _isLoadingArchivedPage = MutableStateFlow(false)
    val isLoadingArchivedPage: StateFlow<Boolean> = _isLoadingArchivedPage.asStateFlow()

    private val _usesServerArchivedPagination = MutableStateFlow(false)
    val usesServerArchivedPagination: StateFlow<Boolean> = _usesServerArchivedPagination.asStateFlow()

    private val _archivedCompletedQuery = MutableStateFlow("")
    val archivedCompletedQuery: StateFlow<String> = _archivedCompletedQuery.asStateFlow()

    private var serverArchivedCount: Int? = null
    private var archivedPageItems: List<ConversationItem> = emptyList()
    private var archivedNextOffset: Int = 0
    private var archivedLoadedQuery: String = ""
    private var archivedFetchJob: kotlinx.coroutines.Job? = null

    private val _workspaceTotalCount = MutableStateFlow(0)
    val workspaceTotalCount: StateFlow<Int> = _workspaceTotalCount.asStateFlow()

    private val _hiddenPendingApprovalCount = MutableStateFlow(0)
    val hiddenPendingApprovalCount: StateFlow<Int> = _hiddenPendingApprovalCount.asStateFlow()

    /** 会话「内容」命中（language_server SearchConversations），与按标题过滤并行存在。 */
    private val _contentResults = MutableStateFlow<List<ConversationSearchResult>>(emptyList())
    val contentResults: StateFlow<List<ConversationSearchResult>> = _contentResults.asStateFlow()

    private val _isSearchingContent = MutableStateFlow(false)
    val isSearchingContent: StateFlow<Boolean> = _isSearchingContent.asStateFlow()

    private var contentSearchJob: kotlinx.coroutines.Job? = null
    private var contentSearchSeq: Long = 0L

    private val _quotaData = MutableStateFlow<CockpitQuotaResponse?>(null)
    val quotaData: StateFlow<CockpitQuotaResponse?> = _quotaData.asStateFlow()

    private val _isRefreshingQuota = MutableStateFlow(false)
    val isRefreshingQuota: StateFlow<Boolean> = _isRefreshingQuota.asStateFlow()

    private val _switchingAccountId = MutableStateFlow<String?>(null)
    val switchingAccountId: StateFlow<String?> = _switchingAccountId.asStateFlow()

    private val _switchAccountError = MutableStateFlow<String?>(null)
    val switchAccountError: StateFlow<String?> = _switchAccountError.asStateFlow()

    fun clearSwitchAccountError() {
        _switchAccountError.value = null
    }

    private val _tokenHistory = MutableStateFlow<TokenHistoryResponse?>(null)
    val tokenHistory: StateFlow<TokenHistoryResponse?> = _tokenHistory.asStateFlow()

    private val _isLoadingTokenHistory = MutableStateFlow(false)
    val isLoadingTokenHistory: StateFlow<Boolean> = _isLoadingTokenHistory.asStateFlow()

    private var lastTokenHistoryFetchAtMs: Long = 0L
    private var lastTokenHistorySessionKey: String? = null
    private var lastModelCatalogFetchAtMs: Long = 0L
    private var lastModelCatalogBaseUrl: String? = null
    @Volatile private var isLoadingModelCatalog: Boolean = false
    @Volatile private var modelPrefsMutationGen: Long = 0L
    private var modelPrefsSyncJob: kotlinx.coroutines.Job? = null
    private var orchExecSyncJob: kotlinx.coroutines.Job? = null
    private var lastObservedAccountEmail: String? = null

    private val _projects = MutableStateFlow<List<ProjectItem>>(emptyList())
    val projects: StateFlow<List<ProjectItem>> = _projects.asStateFlow()

    private val _isLoadingProjects = MutableStateFlow(false)
    val isLoadingProjects: StateFlow<Boolean> = _isLoadingProjects.asStateFlow()

    private val _projectsError = MutableStateFlow<String?>(null)
    val projectsError: StateFlow<String?> = _projectsError.asStateFlow()

    private val _isRefreshing = MutableStateFlow(false)
    val isRefreshing: StateFlow<Boolean> = _isRefreshing.asStateFlow()

    private val _globalBackgroundTasks = MutableStateFlow<List<GlobalBackgroundTaskItem>>(emptyList())
    val globalBackgroundTasks: StateFlow<List<GlobalBackgroundTaskItem>> = _globalBackgroundTasks.asStateFlow()

    fun updateGlobalBackgroundTasks(tasks: List<GlobalBackgroundTaskItem>) {
        _globalBackgroundTasks.value = tasks
    }

    private val deletedCascadeIds = mutableSetOf<String>()
    private var rawConversations = emptyList<ConversationItem>()
    private var pollJob: kotlinx.coroutines.Job? = null
    private var eventsJob: kotlinx.coroutines.Job? = null
    private var summariesDeltaJob: kotlinx.coroutines.Job? = null
    private val activeTasksPrefetchJobs = java.util.concurrent.ConcurrentHashMap<String, kotlinx.coroutines.Job>()
    private val activeTasksPrefetchSem = kotlinx.coroutines.sync.Semaphore(permits = 2)
    private val lastActivePrefetchAtMs = java.util.concurrent.ConcurrentHashMap<String, Long>()
    private val lastActivePrefetchSig = java.util.concurrent.ConcurrentHashMap<String, String>()
    private var accountSwitchJob: kotlinx.coroutines.Job? = null
    private var quotaChangedJob: kotlinx.coroutines.Job? = null
    private var draftEventsJob: kotlinx.coroutines.Job? = null
    private var draftsRefreshJob: kotlinx.coroutines.Job? = null
    private var draftConnectJob: kotlinx.coroutines.Job? = null
    private var uiPrefsEventsJob: kotlinx.coroutines.Job? = null
    private var orderEventsJob: kotlinx.coroutines.Job? = null
    private var gatewaySwitchJob: kotlinx.coroutines.Job? = null
    private var quotaFetchJob: kotlinx.coroutines.Job? = null
    private var conversationsFetchJob: kotlinx.coroutines.Job? = null
    private var accountSwitchReloadJob: kotlinx.coroutines.Job? = null
    private var lastReorderAtMs: Long = 0L
    private var pendingReorderJob: kotlinx.coroutines.Job? = null

    @Volatile
    private var conversationsListETag: String? = null

    @Volatile
    private var suppressOrderSyncPush = false

    @Volatile
    private var lastRemoteOrderUpdatedAtMs: Long = 0L

    @Volatile
    private var gatewayOrderRev: Long = 0L

    private val orderPushMutex = kotlinx.coroutines.sync.Mutex()

    @Volatile
    private var activeOrderPushFields: Set<String> = emptySet()

    @Volatile
    private var gatewayFolderOrderAnchored: Boolean = false

    @Volatile
    private var gatewayCustomConvOrder: Map<String, List<String>> = emptyMap()

    @Volatile
    private var gatewayCustomFolderOrder: List<String> = emptyList()

    @Volatile
    private var gatewayPinnedFolderIds: List<String> = emptyList()

    @Volatile
    private var gatewayPinnedConvOrder: List<String> = emptyList()

    @Volatile
    private var gatewayExpandedFolderIds: List<String> = emptyList()

    @Volatile
    private var gatewayCollapsedFolderIds: List<String> = emptyList()

    @Volatile
    private var isLazyRefreshingQuota = false

    /** Gateway push hints for list changes; polling below is the fallback and a slow safety net. */
    private val eventsClient = ConversationEventsClient(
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

    @Volatile private var lastNotifiedRouteUrl: String? = null
    private val routeChangeListener: (String) -> Unit = { newUrl ->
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
                        val gatewayMode = if (newOrder == PreferencesManager.SORT_ORDER_CREATED) "creation" else "activity"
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
            prefs.groupConversationsByWorkspaceFlow.collect {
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
        } else {
            _uiState.value = ConversationListUiState.Success(emptyList())
        }
    }

    fun syncConversationOrderFromGateway() {
        if (!prefs.isPaired() || prefs.isDemoMode || com.antigravity.mobile.data.service.DemoGateway.isEnabled) return
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            prefs.syncUIPreferencesFromGateway()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            apiClient.fetchConversationOrder().onSuccess { remote ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                if (remote.updatedAtMs == 0L && remote.rev == 0L) {
                    val hasLocalCustomOrder =
                        prefs.conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED ||
                            gatewayFolderOrderAnchored ||
                            gatewayPinnedFolderIds.isNotEmpty() ||
                            gatewayCustomFolderOrder.isNotEmpty() ||
                            gatewayPinnedConvOrder.isNotEmpty() ||
                            _collapsedFolderIds.value.isNotEmpty() ||
                            gatewayCustomConvOrder.any { it.key != "__flat__" && it.value.isNotEmpty() }
                    if (hasLocalCustomOrder) {
                        val gatewayMode = if (prefs.conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED) "creation" else "activity"
                        val collapsedNow = _collapsedFolderIds.value.sorted()
                        val expandedNow = (_allWorkspaceSections.value.map { it.folderId } + _workspaceSections.value.map { it.folderId })
                            .distinct()
                            .filterNot { it in _collapsedFolderIds.value }
                            .sorted()
                        apiClient.updateConversationOrder(
                            orderMode = gatewayMode,
                            folderOrderAnchored = gatewayFolderOrderAnchored,
                            customConversationOrder = gatewayCustomConvOrder.filterKeys { it != "__flat__" }.takeIf { it.isNotEmpty() },
                            customFolderOrder = gatewayCustomFolderOrder.takeIf { it.isNotEmpty() },
                            pinnedFolderIds = gatewayPinnedFolderIds.takeIf { it.isNotEmpty() },
                            pinnedConversationOrder = gatewayPinnedConvOrder.takeIf { it.isNotEmpty() },
                            expandedFolderIds = expandedNow.takeIf { it.isNotEmpty() },
                            collapsedFolderIds = collapsedNow.takeIf { it.isNotEmpty() },
                            ifUnsetOnly = true
                        ).onSuccess { seeded ->
                            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                            recordOrderSnapshotMetadata(seeded)
                            // Reconcile against returned server snapshot so losing a first-seed race converges immediately.
                            applyRemoteConversationOrder(seeded)
                        }
                    }
                    return@onSuccess
                }
                val isNewerByRev = remote.rev > 0L && (
                    remote.rev > gatewayOrderRev ||
                        (remote.rev == gatewayOrderRev && remote.updatedAtMs > lastRemoteOrderUpdatedAtMs)
                    )
                val isNewerByTime = remote.rev == 0L && remote.updatedAtMs > lastRemoteOrderUpdatedAtMs
                if (!isNewerByRev && !isNewerByTime) return@onSuccess
                recordOrderSnapshotMetadata(remote)
                applyRemoteConversationOrder(remote, excludingFields = activeOrderPushFields)
            }
        }
    }

    private fun isOrderConflict(err: Throwable): Boolean {
        val status = (err as? com.antigravity.mobile.data.service.HttpStatusException)?.statusCode
        return status == 409 || err.message?.contains("HTTP 409") == true
    }

    private fun recordOrderSnapshotMetadata(remote: com.antigravity.mobile.data.model.ConversationOrderPrefs) {
        if (remote.rev > gatewayOrderRev) gatewayOrderRev = remote.rev
        if (remote.updatedAtMs > lastRemoteOrderUpdatedAtMs) lastRemoteOrderUpdatedAtMs = remote.updatedAtMs
    }

    private fun pushConversationOrderPatch(
        orderMode: String? = null,
        folderOrderAnchored: Boolean? = null,
        customConversationOrder: Map<String, List<String>>? = null,
        customFolderOrder: List<String>? = null,
        pinnedFolderIds: List<String>? = null,
        pinnedConversationOrder: List<String>? = null,
        expandedFolderIds: List<String>? = null,
        collapsedFolderIds: List<String>? = null,
        onReapplyLocalDelta: (() -> Unit)? = null
    ) {
        if (!prefs.isPaired() || prefs.isDemoMode || com.antigravity.mobile.data.service.DemoGateway.isEnabled) return
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val patchFields = buildSet {
            if (orderMode != null) add("orderMode")
            if (folderOrderAnchored != null) add("folderOrderAnchored")
            if (customConversationOrder != null) add("customConversationOrder")
            if (customFolderOrder != null) add("customFolderOrder")
            if (pinnedFolderIds != null) add("pinnedFolderIds")
            if (pinnedConversationOrder != null) add("pinnedConversationOrder")
            if (expandedFolderIds != null) add("expandedFolderIds")
            if (collapsedFolderIds != null) add("collapsedFolderIds")
        }
        viewModelScope.launch {
            orderPushMutex.withLock {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@withLock
                activeOrderPushFields = patchFields
                try {
                    suspend fun sendOnce(): Result<com.antigravity.mobile.data.model.ConversationOrderPrefs> =
                        apiClient.updateConversationOrder(
                            orderMode = orderMode,
                            folderOrderAnchored = folderOrderAnchored,
                            customConversationOrder = customConversationOrder,
                            customFolderOrder = customFolderOrder,
                            pinnedFolderIds = pinnedFolderIds,
                            pinnedConversationOrder = pinnedConversationOrder,
                            expandedFolderIds = expandedFolderIds,
                            collapsedFolderIds = collapsedFolderIds,
                            baseRev = gatewayOrderRev.takeIf { it > 0L }
                        )

                    val first = sendOnce()
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@withLock
                    first.onSuccess { updated ->
                        recordOrderSnapshotMetadata(updated)
                    }.onFailure { err ->
                        if (isOrderConflict(err)) {
                            apiClient.fetchConversationOrder().onSuccess { latest ->
                                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                                recordOrderSnapshotMetadata(latest)
                                applyRemoteConversationOrder(latest, excludingFields = patchFields)
                                onReapplyLocalDelta?.invoke()
                                sendOnce().onSuccess { retried ->
                                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                                    recordOrderSnapshotMetadata(retried)
                                    applyRemoteConversationOrder(retried, excludingFields = patchFields)
                                }
                            }
                        }
                    }
                } finally {
                    activeOrderPushFields = emptySet()
                }
            }
        }
    }

    private fun pushFolderCollapseState(knownFolderIds: Set<String> = emptySet()) {
        val collapsed = _collapsedFolderIds.value
        val allKnown = LinkedHashSet<String>()
        _allWorkspaceSections.value.forEach { allKnown.add(it.folderId) }
        _workspaceSections.value.forEach { allKnown.add(it.folderId) }
        allKnown.addAll(gatewayExpandedFolderIds)
        allKnown.addAll(gatewayCollapsedFolderIds)
        allKnown.addAll(knownFolderIds)
        allKnown.addAll(collapsed)
        val collapsedList = collapsed.sorted()
        val expandedList = allKnown.filterNot { it in collapsed }.sorted()
        gatewayCollapsedFolderIds = collapsedList
        gatewayExpandedFolderIds = expandedList
        pushConversationOrderPatch(
            expandedFolderIds = expandedList,
            collapsedFolderIds = collapsedList,
            onReapplyLocalDelta = {
                _collapsedFolderIds.value = collapsed
                gatewayCollapsedFolderIds = collapsedList
                gatewayExpandedFolderIds = expandedList
                applyFilter()
            }
        )
    }

    private fun applyRemoteConversationOrder(
        remote: com.antigravity.mobile.data.model.ConversationOrderPrefs,
        excludingFields: Set<String> = emptySet()
    ) {
        recordOrderSnapshotMetadata(remote)
        if ("folderOrderAnchored" !in excludingFields) {
            gatewayFolderOrderAnchored = remote.folderOrderAnchored
        }
        if ("customConversationOrder" !in excludingFields) {
            gatewayCustomConvOrder = remote.customConversationOrder
        }
        if ("customFolderOrder" !in excludingFields) {
            gatewayCustomFolderOrder = remote.customFolderOrder
        }
        if ("pinnedFolderIds" !in excludingFields) {
            gatewayPinnedFolderIds = remote.pinnedFolderIds
        }
        if ("pinnedConversationOrder" !in excludingFields) {
            gatewayPinnedConvOrder = remote.pinnedConversationOrder
        }
        val skipCollapse = "expandedFolderIds" in excludingFields || "collapsedFolderIds" in excludingFields
        if (!skipCollapse) {
            gatewayExpandedFolderIds = remote.expandedFolderIds
            gatewayCollapsedFolderIds = remote.collapsedFolderIds
            val remoteCollapsed = remote.collapsedFolderIds.map { it.trim() }.filter { it.isNotEmpty() }.toSet()
            val remoteExpanded = remote.expandedFolderIds.map { it.trim() }.filter { it.isNotEmpty() }.toSet()
            _collapsedFolderIds.value = remoteCollapsed - remoteExpanded
        }
        if ("orderMode" !in excludingFields) {
            val mappedOrder = if (remote.orderMode == "creation") {
                PreferencesManager.SORT_ORDER_CREATED
            } else {
                PreferencesManager.SORT_ORDER_RECENT
            }
            if (prefs.conversationSortOrder != mappedOrder) {
                suppressOrderSyncPush = true
                prefs.conversationSortOrder = mappedOrder
                suppressOrderSyncPush = false
            }
        }
        reapplyCurrentSortOrder()
    }

    fun moveConversationInManualOrder(folderKey: String, conversationId: String, delta: Int) {
        val currentMap = gatewayCustomConvOrder.toMutableMap()
        val key = folderKey.ifBlank { "__flat__" }
        val baseIds = currentMap[key]?.toMutableList()
            ?: rawConversations.filter { !it.isSideQuestion }.map { it.id }.toMutableList()
        val idx = baseIds.indexOf(conversationId)
        if (idx < 0) return
        val target = (idx + delta).coerceIn(0, baseIds.lastIndex)
        if (target == idx) return
        val item = baseIds.removeAt(idx)
        baseIds.add(target, item)
        currentMap[key] = baseIds
        gatewayCustomConvOrder = currentMap
        reapplyCurrentSortOrder()
        pushConversationOrderPatch(
            customConversationOrder = currentMap,
            onReapplyLocalDelta = {
                gatewayCustomConvOrder = currentMap
                reapplyCurrentSortOrder()
            }
        )
    }

    // region Workbench Mode (G2 / G3) — Status filter, workspace folders, overflow cap & reorder

    fun selectStatusFilter(filter: StatusQuickFilter) {
        if (_selectedStatusFilter.value == filter) return
        _selectedStatusFilter.value = filter
        applyFilter()
    }

    fun clearStatusFilter() {
        selectStatusFilter(StatusQuickFilter.ALL)
    }

    fun isFolderCollapsed(folderId: String): Boolean = _collapsedFolderIds.value.contains(folderId)

    fun toggleFolderCollapse(folderId: String) {
        val cur = _collapsedFolderIds.value
        _collapsedFolderIds.value = if (folderId in cur) cur - folderId else cur + folderId
        applyFilter()
        pushFolderCollapseState(setOf(folderId))
    }

    fun expandFolderIfCollapsed(folderId: String) {
        if (_collapsedFolderIds.value.contains(folderId)) {
            _collapsedFolderIds.value = _collapsedFolderIds.value - folderId
            applyFilter()
            pushFolderCollapseState(setOf(folderId))
        }
    }

    fun areAllFoldersCollapsed(sections: List<WorkspaceSection>): Boolean {
        if (sections.isEmpty()) return false
        return sections.all { it.isCollapsed }
    }

    fun toggleAllFoldersCollapse(sections: List<WorkspaceSection>) {
        if (sections.isEmpty()) return
        val allCollapsed = areAllFoldersCollapsed(sections)
        val ids = sections.mapTo(HashSet(sections.size)) { it.folderId }
        _collapsedFolderIds.value = if (allCollapsed) {
            _collapsedFolderIds.value - ids
        } else {
            _collapsedFolderIds.value + ids
        }
        applyFilter()
        pushFolderCollapseState(ids)
    }

    fun toggleFolderOverflow(
        folderId: String,
        isArchivedScope: Boolean = _selectedWorkspaceFilter.value == WorkspaceFilter.Archived
    ) {
        val key = WorkbenchGroupingEngine.overflowFolderKey(folderId, isArchivedScope)
        val cur = _expandedOverflowFolderKeys.value
        _expandedOverflowFolderKeys.value = if (key in cur) cur - key else cur + key
        applyFilter()
    }

    fun togglePinFolder(folderId: String) {
        val current = gatewayPinnedFolderIds
        val updated = if (folderId in current) {
            current.filter { it != folderId }
        } else {
            listOf(folderId) + current
        }
        gatewayPinnedFolderIds = updated
        applyFilter()
        pushConversationOrderPatch(
            pinnedFolderIds = updated,
            onReapplyLocalDelta = {
                gatewayPinnedFolderIds = updated
                applyFilter()
            }
        )
    }

    val hasCustomFolderOrder: Boolean
        get() = gatewayCustomFolderOrder.isNotEmpty()

    fun canMoveFolder(folderId: String, down: Boolean, sections: List<WorkspaceSection>): Boolean {
        val target = sections.firstOrNull { it.folderId == folderId } ?: return false
        val peers = sections.filter { it.isPinned == target.isPinned }
        val idx = peers.indexOfFirst { it.folderId == folderId }
        if (idx < 0) return false
        return (idx + if (down) 1 else -1) in peers.indices
    }

    fun moveFolder(folderId: String, down: Boolean, sections: List<WorkspaceSection>) {
        val target = sections.firstOrNull { it.folderId == folderId } ?: return
        val peers = sections.filter { it.isPinned == target.isPinned }.map { it.folderId }
        val from = peers.indexOf(folderId)
        val neighbor = from + if (down) 1 else -1
        if (from < 0 || neighbor !in peers.indices) return
        val reordered = peers.toMutableList()
        val moved = reordered.removeAt(from)
        reordered.add(neighbor, moved)
        if (reordered == peers) return
        gatewayCustomFolderOrder = WorkbenchGroupingEngine.merging(reordered, gatewayCustomFolderOrder)
        gatewayFolderOrderAnchored = true
        applyFilter()
        val orderToPush = gatewayCustomFolderOrder
        pushConversationOrderPatch(
            folderOrderAnchored = true,
            customFolderOrder = orderToPush,
            onReapplyLocalDelta = {
                gatewayCustomFolderOrder = orderToPush
                gatewayFolderOrderAnchored = true
                applyFilter()
            }
        )
    }

    fun moveFolderRelative(
        sourceFolderId: String,
        targetFolderId: String,
        after: Boolean,
        sections: List<WorkspaceSection>
    ): Boolean {
        if (sourceFolderId == targetFolderId) return false
        val source = sections.firstOrNull { it.folderId == sourceFolderId } ?: return false
        val target = sections.firstOrNull { it.folderId == targetFolderId } ?: return false
        if (source.isPinned != target.isPinned) return false
        val peers = sections.filter { it.isPinned == target.isPinned }.map { it.folderId }
        val from = peers.indexOf(sourceFolderId)
        val anchor = peers.indexOf(targetFolderId)
        if (from < 0 || anchor < 0) return false
        val reordered = moveListItem(peers, from, anchor + if (after) 1 else 0)
        if (reordered == peers) return false
        gatewayCustomFolderOrder = WorkbenchGroupingEngine.merging(reordered, gatewayCustomFolderOrder)
        gatewayFolderOrderAnchored = true
        applyFilter()
        val orderToPush = gatewayCustomFolderOrder
        pushConversationOrderPatch(
            folderOrderAnchored = true,
            customFolderOrder = orderToPush,
            onReapplyLocalDelta = {
                gatewayCustomFolderOrder = orderToPush
                gatewayFolderOrderAnchored = true
                applyFilter()
            }
        )
        return true
    }

    fun resetCustomFolderOrder() {
        val earliestByFolder = HashMap<String, Long>()
        val titleByFolder = HashMap<String, String>()
        for (item in rawConversations) {
            if (item.isSubagent || item.isSideQuestion || item.isArchived) continue
            val fid = item.manualFolderId
            if (fid == ConversationItem.MANUAL_CHAT_FOLDER_ID || item.isPureChat) continue
            val created = item.createdAtEpochMs
            val prev = earliestByFolder[fid]
            if (prev == null) {
                earliestByFolder[fid] = created
                titleByFolder[fid] = item.workspaceName
            } else if (created > 0L && (prev <= 0L || created < prev)) {
                earliestByFolder[fid] = created
            }
        }
        gatewayCustomFolderOrder = earliestByFolder.keys.sortedWith { a, b ->
            val ta = earliestByFolder[a] ?: 0L
            val tb = earliestByFolder[b] ?: 0L
            if (ta != tb) return@sortedWith tb.compareTo(ta)
            val cmp = (titleByFolder[a] ?: "").compareTo(titleByFolder[b] ?: "", ignoreCase = true)
            if (cmp != 0) cmp else a.compareTo(b)
        }
        gatewayFolderOrderAnchored = true
        applyFilter()
        val orderToPush = gatewayCustomFolderOrder
        pushConversationOrderPatch(
            folderOrderAnchored = true,
            customFolderOrder = orderToPush,
            onReapplyLocalDelta = {
                gatewayCustomFolderOrder = orderToPush
                gatewayFolderOrderAnchored = true
                applyFilter()
            }
        )
    }

    private fun anchorAndRegisterVisibleFolders(items: List<ConversationItem>) {
        if (items.isEmpty()) return
        val earliestByFolder = HashMap<String, Long>()
        val seenOrder = ArrayList<String>()
        for (item in items) {
            if (item.isSubagent || item.isSideQuestion || item.isArchived) continue
            val fid = item.manualFolderId
            if (fid == ConversationItem.MANUAL_CHAT_FOLDER_ID || item.isPureChat) continue
            val created = item.createdAtEpochMs
            val prev = earliestByFolder[fid]
            if (prev == null) {
                earliestByFolder[fid] = created
                seenOrder.add(fid)
            } else if (created > 0L && (prev <= 0L || created < prev)) {
                earliestByFolder[fid] = created
            }
        }
        if (seenOrder.isEmpty()) return
        val savedSet = gatewayCustomFolderOrder.toHashSet()
        val missing = seenOrder
            .filter { !savedSet.contains(it) }
            .sortedByDescending { earliestByFolder[it] ?: 0L }
        if (!gatewayFolderOrderAnchored) {
            gatewayCustomFolderOrder = gatewayCustomFolderOrder + missing
            gatewayFolderOrderAnchored = true
        } else if (missing.isNotEmpty()) {
            gatewayCustomFolderOrder = missing + gatewayCustomFolderOrder
        }
    }

    private fun reorderablePeersOf(item: ConversationItem): List<ConversationItem> {
        val visible = (uiState.value as? ConversationListUiState.Success)?.conversations.orEmpty()
        return groupConversationsWithBranches(visible)
            .map { it.root }
            .filter { !it.isDraft && it.manualFolderId == item.manualFolderId && it.isPinned == item.isPinned }
    }

    fun canMoveConversationInFolder(item: ConversationItem, down: Boolean): Boolean {
        if (item.isDraft || item.isSideQuestion || item.isArchived) return false
        if (_selectedStatusFilter.value != StatusQuickFilter.ALL || _searchQuery.value.isNotBlank()) return false
        if (_selectedWorkspaceFilter.value == WorkspaceFilter.Archived || _selectedWorkspaceFilter.value == WorkspaceFilter.Starred) return false
        val peers = reorderablePeersOf(item)
        val idx = peers.indexOfFirst { it.id == item.id }
        if (idx < 0) return false
        return (idx + if (down) 1 else -1) in peers.indices
    }

    fun moveConversationInFolder(item: ConversationItem, down: Boolean): Boolean {
        val peers = reorderablePeersOf(item)
        val idx = peers.indexOfFirst { it.id == item.id }
        val neighborIdx = idx + if (down) 1 else -1
        if (idx < 0 || neighborIdx !in peers.indices) return false
        return moveConversationRelative(item.id, peers[neighborIdx].id, after = down)
    }

    fun moveConversationRelative(sourceId: String, targetId: String, after: Boolean): Boolean {
        if (sourceId == targetId) return false
        val visible = (uiState.value as? ConversationListUiState.Success)?.conversations.orEmpty()
        val target = visible.firstOrNull { it.id == targetId } ?: return false
        if (target.isDraft || target.isSideQuestion) return false
        val original = reorderablePeersOf(target).map { it.id }
        val from = original.indexOf(sourceId)
        val anchor = original.indexOf(targetId)
        if (from < 0 || anchor < 0) return false
        val reordered = moveListItem(original, from, anchor + if (after) 1 else 0)
        if (reordered == original) return false

        if (target.isPinned) {
            val nextPinned = WorkbenchGroupingEngine.merging(reordered, gatewayPinnedConvOrder)
            gatewayPinnedConvOrder = nextPinned
            reapplyCurrentSortOrder()
            pushConversationOrderPatch(
                pinnedConversationOrder = nextPinned,
                onReapplyLocalDelta = {
                    gatewayPinnedConvOrder = nextPinned
                    reapplyCurrentSortOrder()
                }
            )
        } else {
            val folderKey = target.manualFolderId
            val nextMap = gatewayCustomConvOrder.toMutableMap()
            val savedForFolder = WorkbenchGroupingEngine.savedOrder(target, nextMap)
            nextMap[folderKey] = WorkbenchGroupingEngine.merging(reordered, savedForFolder)
            gatewayCustomConvOrder = nextMap
            if (prefs.conversationSortOrder != PreferencesManager.SORT_ORDER_CREATED) {
                suppressOrderSyncPush = true
                prefs.conversationSortOrder = PreferencesManager.SORT_ORDER_CREATED
                suppressOrderSyncPush = false
            }
            reapplyCurrentSortOrder()
            pushConversationOrderPatch(
                orderMode = "creation",
                customConversationOrder = nextMap,
                onReapplyLocalDelta = {
                    gatewayCustomConvOrder = nextMap
                    if (prefs.conversationSortOrder != PreferencesManager.SORT_ORDER_CREATED) {
                        suppressOrderSyncPush = true
                        prefs.conversationSortOrder = PreferencesManager.SORT_ORDER_CREATED
                        suppressOrderSyncPush = false
                    }
                    reapplyCurrentSortOrder()
                }
            )
        }
        return true
    }

    fun resetManualOrderForFolder(folderId: String) {
        val next = WorkbenchGroupingEngine.removingOrder(folderId, rawConversations, gatewayCustomConvOrder)
            .filterKeys { it != "__flat__" }
        gatewayCustomConvOrder = next
        reapplyCurrentSortOrder()
        pushConversationOrderPatch(
            customConversationOrder = next,
            onReapplyLocalDelta = {
                gatewayCustomConvOrder = next
                reapplyCurrentSortOrder()
            }
        )
    }

    fun resolveProjectForSection(section: WorkspaceSection): ProjectItem {
        if (section.isPureChat) return ProjectItem.PURE_CHAT
        val byProjectId = section.projectId?.takeIf { it.isNotBlank() }?.let { pid ->
            _projects.value.firstOrNull { !it.isPureChat && it.rawId == pid }
        }
        if (byProjectId != null) return byProjectId
        val byUri = section.workspaceUri?.takeIf { it.isNotBlank() }?.let { uri ->
            _projects.value.firstOrNull { !it.isPureChat && it.uri == uri }
        }
        if (byUri != null) return byUri
        val byName = _projects.value.firstOrNull {
            !it.isPureChat && (it.name == section.workspaceName || it.displayName == section.displayName)
        }
        if (byName != null) return byName
        val fromDraft = section.groups
            .asSequence()
            .mapNotNull { it.root.draftProject }
            .firstOrNull { !it.isPureChat }
        if (fromDraft != null) return fromDraft
        return ProjectItem(
            rawId = section.projectId,
            name = section.workspaceName,
            uri = section.workspaceUri.orEmpty(),
            path = section.workspaceUri?.removePrefix("file://").orEmpty(),
            isWorkspace = true
        )
    }

    private fun moveListItem(source: List<String>, fromIndex: Int, rawDestIndex: Int): List<String> {
        val list = source.toMutableList()
        val item = list.removeAt(fromIndex)
        val insertIndex = (if (fromIndex < rawDestIndex) rawDestIndex - 1 else rawDestIndex)
            .coerceIn(0, list.size)
        list.add(insertIndex, item)
        return list
    }

    // endregion

    private suspend fun probeAndDetectRouteChange(failedBaseUrl: String?): Boolean {
        val cm = connectionManager ?: return false
        val elected = cm.probeEndpoints(prefs) ?: return false
        return !ConnectionManager.isSameEndpoint(elected, failedBaseUrl)
    }

    fun reapplyCurrentSortOrder() {
        if (rawConversations.isEmpty()) return
        rawConversations = sortConversations(rawConversations)
        markReorderedNow()
        persistConversationsToCache(rawConversations)
        applyFilter()
    }

    private fun sortConversations(
        items: List<ConversationItem>,
        sortOrder: String = prefs.conversationSortOrder
    ): List<ConversationItem> {
        return sortConversationsWithBranches(
            items = items,
            sortOrder = sortOrder,
            pinnedOrder = gatewayPinnedConvOrder,
            manualRanks = if (sortOrder == PreferencesManager.SORT_ORDER_CREATED) gatewayCustomConvOrder else emptyMap()
        )
    }

    /** 将旁路快问分支稳定挂载到父会话正下方，若父会话不在当前筛选集合内仍作为独立行保留。 */
    private fun arrangeBranchTree(items: List<ConversationItem>): List<ConversationItem> {
        if (items.size <= 1) return items
        val allIds = items.mapTo(HashSet(items.size)) { it.id }
        val childrenByParent = LinkedHashMap<String, MutableList<ConversationItem>>()
        val roots = ArrayList<ConversationItem>(items.size)
        for (item in items) {
            val parentId = item.branchParentId?.trim().orEmpty()
            if (item.isSideQuestion && parentId.isNotEmpty() && parentId != item.id && allIds.contains(parentId)) {
                childrenByParent.getOrPut(parentId) { mutableListOf() }.add(item)
            } else {
                roots.add(item)
            }
        }
        if (childrenByParent.isEmpty()) return items
        val result = ArrayList<ConversationItem>(items.size)
        val emitted = HashSet<String>(items.size)
        fun appendWithChildren(node: ConversationItem) {
            if (!emitted.add(node.id)) return
            result.add(node)
            childrenByParent[node.id]?.forEach { appendWithChildren(it) }
        }
        roots.forEach { appendWithChildren(it) }
        if (result.size < items.size) {
            items.forEach { if (emitted.add(it.id)) result.add(it) }
        }
        return result
    }

    private fun markReorderedNow() {
        lastReorderAtMs = android.os.SystemClock.elapsedRealtime()
        pendingReorderJob?.cancel()
        pendingReorderJob = null
    }

    private fun applyReorderBuffer(
        sorted: List<ConversationItem>,
        forceReorder: Boolean
    ): List<ConversationItem> {
        val isCreatedSort = prefs.conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED
        if (isCreatedSort) {
            markReorderedNow()
            return sorted
        }
        val now = android.os.SystemClock.elapsedRealtime()
        val hasNewUrgent = hasNewUrgentConversationOrGroup(rawConversations, sorted)
        if (forceReorder || hasNewUrgent || rawConversations.isEmpty() || lastReorderAtMs == 0L || (now - lastReorderAtMs) >= REORDER_COOLDOWN_MS) {
            markReorderedNow()
            return sorted
        }

        val buffered = bufferGroupReorderDuringCooldown(rawConversations, sorted)

        val orderChanged = buffered.size == sorted.size &&
            buffered.indices.any { buffered[it].id != sorted[it].id }
        if (orderChanged) {
            if (pendingReorderJob?.isActive != true) {
                val remainingMs = (REORDER_COOLDOWN_MS - (now - lastReorderAtMs)).coerceAtLeast(50L)
                pendingReorderJob = viewModelScope.launch {
                    kotlinx.coroutines.delay(remainingMs)
                    flushPendingReorder()
                }
            }
        } else {
            pendingReorderJob?.cancel()
            pendingReorderJob = null
        }
        return buffered
    }

    private fun flushPendingReorder() {
        pendingReorderJob = null
        if (rawConversations.isEmpty()) return
        val sorted = sortConversations(rawConversations)
        lastReorderAtMs = android.os.SystemClock.elapsedRealtime()
        val orderChanged = sorted.size != rawConversations.size ||
            sorted.indices.any { sorted[it].id != rawConversations[it].id }
        if (orderChanged) {
            rawConversations = sorted
            persistConversationsToCache(rawConversations)
            applyFilter()
        }
    }

    private var reloadCacheJob: kotlinx.coroutines.Job? = null

    fun reloadFromCache() {
        prefs.purgeExpiredTombstones()
        val drafts = prefs.loadLocalDraftConversations()
        val hasInMemoryServerItems = rawConversations.any { !it.isDraft }
        val serverNonDrafts = if (hasInMemoryServerItems) {
            rawConversations.filter { !it.isDraft && !deletedCascadeIds.contains(it.id) && !prefs.isDeletedConversation(it.id) }
        } else {
            val cached = prefs.cachedConversationsJson
            if (!cached.isNullOrBlank()) {
                try {
                    val list = apiClient.json.decodeFromString<List<ConversationItem>>(cached)
                    list.filter { !it.isDraft && !it.isSubagent && !deletedCascadeIds.contains(it.id) && !prefs.isDeletedConversation(it.id) }
                } catch (e: Exception) {
                    emptyList()
                }
            } else {
                emptyList()
            }
        }
        val all = drafts + serverNonDrafts
        if (all.isNotEmpty() || rawConversations.any { it.isDraft }) {
            rawConversations = sortConversations(all)
            markReorderedNow()
            applyFilter()
            cacheManager?.prewarmSessions(rawConversations.take(15).map { it.id })
            liveActivityManager?.syncWithConversations(rawConversations)
        }
    }

    /**
     * Offloads draft disk checks and fallback JSON cache decoding to Dispatchers.IO so
     * pressing Back from ChatScreen never stalls the UI thread during popExitTransition.
     */
    fun reloadFromCacheAsync() {
        reloadCacheJob?.cancel()
        val needsDiskServerFallback = !rawConversations.any { !it.isDraft }
        reloadCacheJob = viewModelScope.launch {
            val (drafts, decodedFallback) = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                prefs.purgeExpiredTombstones()
                val loadedDrafts = prefs.loadLocalDraftConversations()
                val fallbackItems = if (needsDiskServerFallback) {
                    val cached = prefs.cachedConversationsJson
                    if (!cached.isNullOrBlank()) {
                        try {
                            apiClient.json.decodeFromString<List<ConversationItem>>(cached)
                                .filter { !it.isDraft && !it.isSubagent && !prefs.isDeletedConversation(it.id) }
                        } catch (_: Exception) {
                            emptyList()
                        }
                    } else {
                        emptyList()
                    }
                } else {
                    emptyList()
                }
                loadedDrafts to fallbackItems
            }
            val serverNonDrafts = if (rawConversations.any { !it.isDraft }) {
                rawConversations.filter { !it.isDraft && !deletedCascadeIds.contains(it.id) && !prefs.isDeletedConversation(it.id) }
            } else {
                decodedFallback.filter { !deletedCascadeIds.contains(it.id) }
            }
            val all = drafts + serverNonDrafts
            if (all.isNotEmpty() || rawConversations.any { it.isDraft }) {
                rawConversations = sortConversations(all)
                markReorderedNow()
                applyFilter()
                cacheManager?.prewarmSessions(rawConversations.take(15).map { it.id })
                liveActivityManager?.syncWithConversations(rawConversations)
            }
        }
    }

    fun onDemoModeEntered() {
        loadConversations()
        loadQuotas()
        loadProjects()
        refreshModelCatalogIfNeeded(force = true)
        prewarmMcpAndSkillsCache()
        startAutoRefresh()
    }

    fun startAutoRefresh() {
        if (!prefs.isPaired()) return
        if (pollJob?.isActive == true) return
        eventsClient.start()
        eventsJob = viewModelScope.launch {
            eventsClient.changes.collect { refreshConversationsFromServer() }
        }
        summariesDeltaJob = viewModelScope.launch {
            eventsClient.summariesDeltas.collect { delta ->
                applySummariesDelta(delta)
            }
        }
        accountSwitchJob = viewModelScope.launch {
            eventsClient.accountSwitches.collect {
                schedulePostAccountSwitchReload(com.antigravity.mobile.data.model.GatewayRuntimeState.epoch)
            }
        }
        quotaChangedJob = viewModelScope.launch {
            eventsClient.quotaChanges.collect {
                loadQuotas()
            }
        }
        draftEventsJob = viewModelScope.launch {
            eventsClient.draftChanges.collect { ev ->
                draftSyncManager?.onWSEvent(ev)
            }
        }
        draftsRefreshJob = viewModelScope.launch {
            eventsClient.draftsRefreshNeeded.collect {
                draftSyncManager?.pullAllOrIncremental()
            }
        }
        draftConnectJob = viewModelScope.launch {
            eventsClient.connected.collect { isConnected ->
                if (isConnected) {
                    draftSyncManager?.pullAllOrIncremental()
                }
            }
        }
        uiPrefsEventsJob = viewModelScope.launch {
            eventsClient.uiPreferencesChanges.collect {
                prefs.syncUIPreferencesFromGateway()
            }
        }
        orderEventsJob = viewModelScope.launch {
            eventsClient.conversationOrderChanges.collect {
                syncConversationOrderFromGateway()
            }
        }
        pollJob = viewModelScope.launch {
            while (true) {
                if (eventsClient.connected.value) {
                    // Pushed hints drive refreshes; poll slowly as a safety net, and drop back to
                    // fast polling the moment the event socket is lost.
                    kotlinx.coroutines.withTimeoutOrNull(EVENTS_SAFETY_POLL_MS) {
                        eventsClient.connected.first { !it }
                    }
                } else {
                    val hasRunning = rawConversations.any { it.status.isRunning || it.status.needsAction }
                    kotlinx.coroutines.delay(if (hasRunning) 4000L else 10000L)
                }
                if (!prefs.isPaired()) break
                refreshConversationsFromServer()
            }
        }
    }

    private fun handleConditionalConversationsSuccess(
        res: ConditionalConversationsResult,
        forceReorder: Boolean
    ) {
        if (res.notModified) {
            if (res.etag != null) conversationsListETag = res.etag
            res.archivedCount?.let {
                serverArchivedCount = it
                _usesServerArchivedPagination.value = true
                _archivedCount.value = it
            }
            clearSyncWarningState()
            return
        }
        conversationsListETag = res.etag
        if (res.archivedCount != null) {
            serverArchivedCount = res.archivedCount
            _usesServerArchivedPagination.value = true
            _archivedCount.value = res.archivedCount
        } else {
            // Full 200 payload without archivedCount means a legacy gateway (<= v1.3.2).
            serverArchivedCount = null
            _usesServerArchivedPagination.value = false
            _archivedHasMore.value = false
            _archivedCompletedQuery.value = ""
        }
        if (res.partialNodes.isNotEmpty()) {
            syncWarningLaunchProbeJob?.cancel()
            syncWarningLaunchProbeJob = null
            syncWarningLaunchJob?.cancel()
            syncWarningLaunchJob = null
            _syncWarningLaunchState.value = SyncWarningLaunchState()
            _syncWarningMessage.value = "部分节点响应超时（%s），列表可能不完整".loc(res.partialNodes.joinToString(", "))
        } else {
            clearSyncWarningState()
        }
        rawConversations = mergeWithLocalConversations(res.items, forceReorder = forceReorder)
        persistConversationsToCache(rawConversations)
        applyFilter()
        com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.updateActiveSummary(rawConversations)
        cacheManager?.prewarmSessions(rawConversations.take(15).map { it.id })
        liveActivityManager?.syncWithConversations(rawConversations)
        scheduleActiveTasksAutoPrefetch(rawConversations)
        if (_selectedWorkspaceFilter.value == WorkspaceFilter.Archived && serverArchivedCount != null) {
            loadArchivedConversationsPage(reset = true)
        }
    }

    private fun applySummariesDelta(delta: SummariesDeltaEvent) {
        delta.archivedCount?.let {
            serverArchivedCount = it
            _usesServerArchivedPagination.value = true
            _archivedCount.value = it
        }
        if (rawConversations.isEmpty()) {
            viewModelScope.launch { refreshConversationsFromServer() }
            return
        }
        val byId = LinkedHashMap<String, ConversationItem>(rawConversations.size + delta.upserted.size)
        for (item in rawConversations) {
            byId[item.id] = item
        }
        var mutated = false
        for (cid in delta.removed) {
            if (byId.remove(cid) != null) {
                mutated = true
            }
        }
        val localPinnedIds = prefs.getPinnedConversationIds()
        for ((cid, rawObj) in delta.upserted) {
            if (deletedCascadeIds.contains(cid) || prefs.isDeletedConversation(cid)) {
                continue
            }
            val summary = runCatching {
                apiClient.json.decodeFromJsonElement<TrajectorySummary>(rawObj)
            }.getOrNull() ?: continue
            if (summary.isSubagent) {
                if (byId.remove(cid) != null) mutated = true
                continue
            }
            val serverPinned = summary.annotations?.pinned == true
            val isPinned = if (summary.isSideQuestion == true) {
                false
            } else {
                if (serverPinned != localPinnedIds.contains(cid)) {
                    prefs.setPinned(cid, serverPinned)
                }
                serverPinned
            }
            val existing = byId[cid]
            val parsedItem = ConversationItem.fromSummary(
                id = cid,
                summary = summary,
                localTitle = existing?.title,
                localViewTime = prefs.getLastViewTime(cid),
                isPinned = isPinned
            )
            if (parsedItem.isSubagent) {
                if (byId.remove(cid) != null) mutated = true
                continue
            }
            var item = parsedItem.withFallbackOrderingMetadata(existing)
            val currentTitle = item.title.trim()
            if (currentTitle.isEmpty() || currentTitle == "未命名会话".loc) {
                val knownTitle = existing?.title?.trim().orEmpty()
                if (knownTitle.isNotEmpty() && knownTitle != "未命名会话".loc && knownTitle != "会话详情".loc) {
                    item = item.copy(title = knownTitle)
                } else {
                    val healed = cacheManager?.healConversationTitleIfNeeded(item)
                    if (healed != null && healed.title != item.title) {
                        item = healed
                    }
                }
            }
            byId[cid] = item
            mutated = true
        }
        if (!mutated) return
        conversationsListETag = delta.etag
        val drafts = prefs.loadLocalDraftConversations()
        val draftIds = drafts.mapTo(HashSet()) { it.id }
        val nonDraft = byId.values.filter {
            !it.isDraft &&
                !draftIds.contains(it.id) &&
                !it.isSubagent &&
                !deletedCascadeIds.contains(it.id) &&
                !prefs.isDeletedConversation(it.id)
        }
        anchorAndRegisterVisibleFolders(nonDraft)
        val sorted = sortConversations(drafts + nonDraft)
        rawConversations = applyReorderBuffer(sorted, forceReorder = false)
        persistConversationsToCache(rawConversations)
        applyFilter()
        com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()?.updateActiveSummary(rawConversations)
        liveActivityManager?.syncWithConversations(rawConversations)
        scheduleActiveTasksAutoPrefetch(rawConversations)
    }

    /**
     * Event-driven, rate-limited Top-10 active conversation background prefetch.
     * Pre-warms CacheManager (RAM + disk) via ETag-aware fetchMessages so tapping any active/unread
     * task opens immediately with fresh messages, while strictly skipping archived/draft/open chats.
     */
    private fun scheduleActiveTasksAutoPrefetch(items: List<ConversationItem>) {
        if (prefs.isDemoMode || !prefs.isPaired() || cacheManager == null) return
        val openCid = ChatViewModel.activeOpenCascadeId
        val candidates = items
            .asSequence()
            .filter { item ->
                !item.isArchived &&
                    !item.isDraft &&
                    !item.isSubagent &&
                    item.activeTier >= 0 &&
                    item.id != openCid &&
                    com.antigravity.mobile.data.service.CacheManager.isValidCascadeId(item.id)
            }
            .sortedWith(
                compareBy<ConversationItem>(
                    { it.activeTier },
                    { -it.lastModifiedEpochMs }
                )
            )
            .take(10)
            .toList()

        val now = System.currentTimeMillis()
        val toFetch = candidates.filter { item ->
            if (activeTasksPrefetchJobs.containsKey(item.id)) return@filter false
            val isHot = item.status.needsAction || item.isWorking
            val sig = "${item.status.name}|${item.stepCount}|${item.lastModifiedTime.orEmpty()}|${item.isUnread}|${item.queuedCount}"
            val lastAt = lastActivePrefetchAtMs[item.id] ?: 0L
            val lastSig = lastActivePrefetchSig[item.id]
            val cooldownMs = if (isHot) 3_500L else 5_000L
            // Only re-fetch when unchanged if actively running/waiting; never loop-fetch unchanged idle/unread chats.
            if (lastSig == sig) {
                if (!isHot) return@filter false
                if ((now - lastAt) < 25_000L) return@filter false
            }
            (now - lastAt) >= cooldownMs
        }
        if (toFetch.isEmpty()) return

        // Launch per-cascade independent prefetch jobs guarded by a 2-slot semaphore so high-frequency
        // events on one running chat NEVER cancel in-flight prefetches of the other Top-10 active chats.
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        for (item in toFetch) {
            if (activeTasksPrefetchJobs.containsKey(item.id)) continue
            val sig = "${item.status.name}|${item.stepCount}|${item.lastModifiedTime.orEmpty()}|${item.isUnread}|${item.queuedCount}"
            val job = viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                try {
                    activeTasksPrefetchSem.acquire()
                    try {
                        if (!kotlinx.coroutines.currentCoroutineContext().isActive) return@launch
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        if (ChatViewModel.activeOpenCascadeId == item.id) return@launch

                        val existingCached = cacheManager.getMemoryCachedSession(item.id)
                        val useIncremental = existingCached != null &&
                            !existingCached.hasMore &&
                            existingCached.messages.isNotEmpty() &&
                            !existingCached.historyEpoch.isNullOrBlank()

                        lastActivePrefetchAtMs[item.id] = System.currentTimeMillis()
                        lastActivePrefetchSig[item.id] = sig
                        apiClient.fetchMessages(
                            cascadeId = item.id,
                            limit = 15,
                            afterOffset = if (useIncremental) existingCached?.messages?.size else null,
                            knownEpoch = if (useIncremental) existingCached?.historyEpoch else null
                        ).onSuccess { payload ->
                            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                            val incoming = payload.messages.orEmpty()
                            val mergedMsgs = when {
                                payload.incremental && !payload.truncated && existingCached != null && existingCached.messages.isNotEmpty() -> {
                                    val combined = existingCached.messages.toMutableList()
                                    val idxById = HashMap<String, Int>(combined.size)
                                    combined.forEachIndexed { idx, m -> idxById[m.id] = idx }
                                    for (m in incoming) {
                                        val existingIdx = idxById[m.id]
                                        if (existingIdx != null) combined[existingIdx] = m else {
                                            idxById[m.id] = combined.size
                                            combined.add(m)
                                        }
                                    }
                                    combined
                                }
                                existingCached != null && !payload.truncated && existingCached.messages.size > incoming.size && incoming.isNotEmpty() -> {
                                    val combined = existingCached.messages.toMutableList()
                                    val idxById = HashMap<String, Int>(combined.size)
                                    combined.forEachIndexed { idx, m -> idxById[m.id] = idx }
                                    for (m in incoming) {
                                        val existingIdx = idxById[m.id]
                                        if (existingIdx != null) combined[existingIdx] = m else {
                                            idxById[m.id] = combined.size
                                            combined.add(m)
                                        }
                                    }
                                    combined
                                }
                                else -> incoming
                            }
                            if (mergedMsgs.isEmpty()) return@onSuccess
                            val keepPrefixMeta = existingCached != null && !payload.truncated && mergedMsgs.size > incoming.size
                            cacheManager.saveSession(
                                com.antigravity.mobile.data.model.CachedChatSession(
                                    cascadeId = item.id,
                                    status = payload.status.ifBlank { item.status.name },
                                    duration = payload.duration.orEmpty(),
                                    stepCount = payload.totalSteps.takeIf { it > 0 } ?: item.stepCount,
                                    totalTools = payload.totalTools,
                                    hasMore = if (keepPrefixMeta) existingCached!!.hasMore else payload.hasMore,
                                    nextOffset = if (keepPrefixMeta) existingCached!!.nextOffset else payload.nextOffset,
                                    messages = mergedMsgs,
                                    turnOutline = payload.turnOutline ?: existingCached?.turnOutline,
                                    title = item.title,
                                    workspaceName = item.workspaceName,
                                    cascadeConfigRaw = payload.cascadeConfigRaw ?: existingCached?.cascadeConfigRaw,
                                    canProceed = payload.canProceed,
                                    proceedArtifactUri = payload.proceedArtifactUri,
                                    pendingInteraction = payload.pendingInteraction,
                                    queuedMessages = payload.queuedMessages,
                                    runningTasks = payload.runningTasks,
                                    subagents = payload.subagents ?: existingCached?.subagents,
                                    contextMeter = payload.contextMeter ?: existingCached?.contextMeter,
                                    activeFocus = payload.activeFocus,
                                    activeFocusStartedAt = payload.activeFocusStartedAt,
                                    activePlan = payload.activePlan,
                                    swarmBrief = payload.swarm,
                                    hasGitChanges = existingCached?.hasGitChanges,
                                    hasUncommittedFiles = existingCached?.hasUncommittedFiles,
                                    gitChipLabel = existingCached?.gitChipLabel,
                                    hasSessionChanges = existingCached?.hasSessionChanges,
                                    activeModel = payload.activeModel ?: existingCached?.activeModel,
                                    activeModelName = payload.activeModelName ?: existingCached?.activeModelName,
                                    startedAt = payload.startedAt ?: existingCached?.startedAt,
                                    branchOrigin = payload.branchOrigin ?: if (payload.totalSteps > 0 || mergedMsgs.isNotEmpty()) null else existingCached?.branchOrigin,
                                    sideQuestions = payload.sideQuestions ?: existingCached?.sideQuestions,
                                    historyEpoch = payload.historyEpoch ?: existingCached?.historyEpoch
                                )
                            )
                        }
                    } finally {
                        activeTasksPrefetchSem.release()
                    }
                } finally {
                    activeTasksPrefetchJobs.remove(item.id)
                }
            }
            activeTasksPrefetchJobs[item.id] = job
        }
    }

    private suspend fun refreshConversationsFromServer() {
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val attemptedBase = apiClient.currentBaseUrl
        val etag = if (rawConversations.isEmpty()) null else conversationsListETag
        val firstResult = apiClient.fetchConversationsConditional(ifNoneMatch = etag)
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return
        val effectiveResult = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return
            conversationsListETag = null
            apiClient.fetchConversationsConditional(ifNoneMatch = null)
        } else {
            firstResult
        }
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return
        effectiveResult.onSuccess { res ->
            handleConditionalConversationsSuccess(res, forceReorder = false)
        }
        apiClient.fetchGlobalBackgroundTasks().onSuccess {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                _globalBackgroundTasks.value = it
            }
        }
        // Self-heal home quota bar if initial startup fetch failed before route migration completed.
        if (_quotaData.value == null) {
            apiClient.fetchCockpitQuotas().onSuccess {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _quotaData.value = it
                }
            }
        }
    }

    fun stopAutoRefresh() {
        pollJob?.cancel()
        pollJob = null
        eventsJob?.cancel()
        eventsJob = null
        summariesDeltaJob?.cancel()
        summariesDeltaJob = null
        accountSwitchJob?.cancel()
        accountSwitchJob = null
        quotaChangedJob?.cancel()
        quotaChangedJob = null
        draftEventsJob?.cancel()
        draftEventsJob = null
        draftsRefreshJob?.cancel()
        draftsRefreshJob = null
        draftConnectJob?.cancel()
        draftConnectJob = null
        uiPrefsEventsJob?.cancel()
        uiPrefsEventsJob = null
        orderEventsJob?.cancel()
        orderEventsJob = null
        pendingReorderJob?.cancel()
        pendingReorderJob = null
        eventsClient.stop()
    }

    fun resetForGatewaySwitch() {
        stopAutoRefresh()
        gatewaySwitchJob?.cancel()
        gatewaySwitchJob = null
        quotaFetchJob?.cancel()
        quotaFetchJob = null
        conversationsFetchJob?.cancel()
        conversationsFetchJob = null
        accountSwitchReloadJob?.cancel()
        accountSwitchReloadJob = null
        persistConversationsJob?.cancel()
        persistConversationsJob = null
        pendingCacheSnapshot = null
        com.antigravity.mobile.data.service.GatewayVersionGuard.resetForGatewaySwitch()
        contentSearchSeq++
        contentSearchJob?.cancel()
        contentSearchJob = null
        activeTasksPrefetchJobs.values.forEach { it.cancel() }
        activeTasksPrefetchJobs.clear()
        lastActivePrefetchAtMs.clear()
        lastActivePrefetchSig.clear()
        archivedFetchJob?.cancel()
        archivedFetchJob = null
        serverArchivedCount = null
        _usesServerArchivedPagination.value = false
        archivedPageItems = emptyList()
        _archivedConversations.value = emptyList()
        _archivedProjects.value = emptyList()
        _isLoadingArchivedProjects.value = false
        archivedNextOffset = 0
        archivedLoadedQuery = ""
        _archivedCompletedQuery.value = ""
        _archivedHasMore.value = false
        _isLoadingArchivedPage.value = false

        deletedCascadeIds.clear()
        rawConversations = emptyList()
        conversationsListETag = null
        clearSyncWarningState()
        _searchQuery.value = ""
        _contentResults.value = emptyList()
        _isSearchingContent.value = false
        _expandedBranchParentIds.value = emptySet()
        _searchCollapsedBranchParentIds.value = emptySet()
        _manuallyCollapsedActionBranchParentIds.value = emptySet()
        _selectedWorkspaceFilter.value = null
        _selectedStatusFilter.value = StatusQuickFilter.ALL
        _statusFilterCounts.value = StatusFilterCounts()
        _isGroupedByWorkspace.value = false
        _lastReturnedConversationId.value = null
        _workspaceSections.value = emptyList()
        _allWorkspaceSections.value = emptyList()
        _collapsedFolderIds.value = emptySet()
        _expandedOverflowFolderKeys.value = emptySet()
        _workspaceFilterOptions.value = emptyList()
        _totalVisibleCount.value = 0
        _archivedCount.value = 0
        _workspaceTotalCount.value = 0
        _hiddenPendingApprovalCount.value = 0
        _quotaData.value = null
        _tokenHistory.value = null
        com.antigravity.mobile.data.model.TokenHistoryCache.history.value = null
        _isLoadingTokenHistory.value = false
        _globalBackgroundTasks.value = emptyList()
        _projects.value = emptyList()
        _projectsError.value = null
        lastTokenHistoryFetchAtMs = 0L
        lastTokenHistorySessionKey = null
        lastModelCatalogFetchAtMs = 0L
        lastModelCatalogBaseUrl = null
        lastObservedAccountEmail = null
        modelPrefsSyncJob?.cancel()
        modelPrefsSyncJob = null
        orchExecSyncJob?.cancel()
        orchExecSyncJob = null
        lastReorderAtMs = 0L
        lastNotifiedRouteUrl = apiClient.currentBaseUrl
        lastRemoteOrderUpdatedAtMs = 0L
        gatewayOrderRev = 0L
        gatewayFolderOrderAnchored = false
        gatewayCustomConvOrder = emptyMap()
        gatewayCustomFolderOrder = emptyList()
        gatewayPinnedFolderIds = emptyList()
        gatewayPinnedConvOrder = emptyList()
        gatewayExpandedFolderIds = emptyList()
        gatewayCollapsedFolderIds = emptyList()

        val paired = prefs.isPaired()
        _uiState.value = if (paired) ConversationListUiState.Loading else ConversationListUiState.Success(emptyList())

        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val deletedSnapshot = deletedCascadeIds.toSet()
        val sortOrderSnapshot = prefs.conversationSortOrder
        gatewaySwitchJob = viewModelScope.launch {
            val probeDeferred = if (paired) {
                async { connectionManager?.probeEndpoints(prefs) }
            } else {
                null
            }
            // Hydrate cached projects and conversations off the Main Thread so switching hosts
            // never blocks UI touch/animation frames on large JSON disk reads or decoding.
            val cachedSnapshot = withContext(Dispatchers.IO) {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                    return@withContext null
                }
                val projects = decodeInitialProjectsOffMain()
                val convs = decodeInitialConversationsOffMain(deletedSnapshot, sortOrderSnapshot)
                projects to convs
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                probeDeferred?.cancel()
                return@launch
            }
            if (cachedSnapshot != null) {
                val (cachedProjects, cachedConvs) = cachedSnapshot
                if (_projects.value.isEmpty() && cachedProjects.isNotEmpty()) {
                    _projects.value = cachedProjects
                }
                if (rawConversations.isEmpty() && cachedConvs.isNotEmpty()) {
                    rawConversations = cachedConvs
                    markReorderedNow()
                    updateWorkspaceFilterStats(cachedConvs)
                    updateWorkbenchDerivedState(
                        scoped = cachedConvs.filter { !it.isArchived },
                        filtered = cachedConvs.filter { !it.isArchived }
                    )
                    _uiState.value = ConversationListUiState.Success(cachedConvs)
                    cacheManager?.prewarmSessions(cachedConvs.take(15).map { it.id })
                    liveActivityManager?.syncWithConversations(cachedConvs)
                }
            }
            if (paired) {
                startAutoRefresh()
                probeDeferred?.await()
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                loadConversations()
                draftSyncManager?.pullAllOrIncremental()
                syncConversationOrderFromGateway()
                loadQuotas()
                loadProjects()
                refreshModelCatalogIfNeeded(force = true)
                prewarmMcpAndSkillsCache()
            }
        }
    }

    private fun decodeInitialConversationsOffMain(
        deletedSnapshot: Set<String>,
        sortOrder: String
    ): List<ConversationItem> {
        prefs.purgeExpiredTombstones()
        val drafts = prefs.loadLocalDraftConversations()
        val cached = prefs.cachedConversationsJson
        val serverItems = if (!cached.isNullOrBlank()) {
            try {
                val list = apiClient.json.decodeFromString<List<ConversationItem>>(cached)
                list.filter {
                    !it.isDraft &&
                        !it.isSubagent &&
                        !deletedSnapshot.contains(it.id) &&
                        !prefs.isDeletedConversation(it.id)
                }
            } catch (e: Exception) {
                Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
                emptyList()
            }
        } else {
            emptyList()
        }
        return sortConversations(drafts + serverItems, sortOrder = sortOrder)
    }

    private fun decodeInitialProjectsOffMain(): List<ProjectItem> {
        val cached = prefs.cachedProjectsJson
        if (!cached.isNullOrBlank()) {
            try {
                return apiClient.json.decodeFromString<List<ProjectItem>>(cached)
            } catch (e: Exception) {
                Log.w("ConvListVM", "Failed to decode cached projects: ${e.message}")
            }
        }
        return emptyList()
    }


    private fun applyHydratedInitialConversations(sorted: List<ConversationItem>) {
        if (sorted.isEmpty()) return
        markReorderedNow()
        updateWorkspaceFilterStats(sorted)
        updateWorkbenchDerivedState(
            scoped = sorted.filter { !it.isArchived },
            filtered = sorted.filter { !it.isArchived }
        )
        _uiState.value = ConversationListUiState.Success(sorted)
        cacheManager?.prewarmSessions(sorted.take(15).map { it.id })
        liveActivityManager?.syncWithConversations(sorted)
    }

    private fun decodeAndApplyInitialConversations(cachedJson: String): List<ConversationItem> {
        prefs.purgeExpiredTombstones()
        val drafts = prefs.loadLocalDraftConversations()
        val serverItems = try {
            val list = apiClient.json.decodeFromString<List<ConversationItem>>(cachedJson)
            list.filter { !it.isDraft && !it.isSubagent && !deletedCascadeIds.contains(it.id) && !prefs.isDeletedConversation(it.id) }
        } catch (e: Exception) {
            Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
            emptyList()
        }
        val sorted = sortConversations(drafts + serverItems)
        applyHydratedInitialConversations(sorted)
        return sorted
    }

    private fun readInitialConversationsFromDisk(): List<ConversationItem> {
        prefs.purgeExpiredTombstones()
        val drafts = prefs.loadLocalDraftConversations()
        val cached = prefs.cachedConversationsJson
        val serverItems = if (!cached.isNullOrBlank()) {
            try {
                val list = apiClient.json.decodeFromString<List<ConversationItem>>(cached)
                list.filter { !it.isDraft && !it.isSubagent && !prefs.isDeletedConversation(it.id) }
            } catch (e: Exception) {
                Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
                emptyList()
            }
        } else {
            emptyList()
        }
        return sortConversations(drafts + serverItems)
    }

    private var persistConversationsJob: kotlinx.coroutines.Job? = null
    @Volatile private var pendingCacheSnapshot: List<ConversationItem>? = null

    private fun persistConversationsToCache(list: List<ConversationItem>, immediate: Boolean = false) {
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        pendingCacheSnapshot = list
        persistConversationsJob?.cancel()
        persistConversationsJob = viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            if (!immediate) {
                kotlinx.coroutines.delay(PERSIST_CONVERSATIONS_DEBOUNCE_MS)
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                return@launch
            }
            val snapshot = pendingCacheSnapshot ?: list
            pendingCacheSnapshot = null
            try {
                val nonDrafts = snapshot.filter { !it.isDraft && !prefs.isDeletedConversation(it.id) }
                val encoded = apiClient.json.encodeToString(nonDrafts)
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                    return@launch
                }
                prefs.cachedConversationsJson = encoded
            } catch (ce: kotlinx.coroutines.CancellationException) {
                throw ce
            } catch (e: Exception) {
                Log.w("ConvListVM", "Failed to cache conversations: ${e.message}")
            }
        }
    }

    fun flushPendingCacheWrites() {
        val snapshot = pendingCacheSnapshot ?: return
        persistConversationsToCache(snapshot, immediate = true)
    }

    private fun loadInitialProjects(): List<ProjectItem> {
        val cached = prefs.cachedProjectsJson
        if (!cached.isNullOrBlank()) {
            try {
                return apiClient.json.decodeFromString<List<ProjectItem>>(cached)
            } catch (e: Exception) {
                Log.w("ConvListVM", "Failed to decode cached projects: ${e.message}")
            }
        }
        return emptyList()
    }

    private fun mergeWithLocalConversations(
        serverList: List<ConversationItem>,
        forceReorder: Boolean = true
    ): List<ConversationItem> {
        prefs.purgeExpiredTombstones()
        val drafts = prefs.loadLocalDraftConversations()
        val serverFiltered = serverList.filter {
            !deletedCascadeIds.contains(it.id) &&
            !it.isSubagent &&
            !prefs.isDeletedConversation(it.id)
        }

        val existingMap = rawConversations.associateBy { it.id }

        // Enrich server items with known local titles/status/stepCount if server is lagging
        val enrichedServerItems = serverFiltered.map { serverItem ->
            val local = existingMap[serverItem.id]
            val healedLocal = if (local != null) {
                cacheManager?.healConversationTitleIfNeeded(local) ?: local
            } else {
                cacheManager?.healConversationTitleIfNeeded(serverItem) ?: serverItem
            }
            val resolvedTitle = if ((serverItem.title.isBlank() || serverItem.title == "未命名会话".loc) &&
                healedLocal.title.isNotBlank() && healedLocal.title != "未命名会话".loc && healedLocal.title != "会话详情".loc) {
                healedLocal.title
            } else {
                serverItem.title
            }
            val isRecentlyTriggeredLocally = local?.status == ConversationStatus.RUNNING &&
                (System.currentTimeMillis() - (local.lastModifiedEpochMs)) in 0..6000L
            val resolvedStatus = when {
                isRecentlyTriggeredLocally && serverItem.status == ConversationStatus.IDLE -> ConversationStatus.RUNNING
                serverItem.status != ConversationStatus.UNKNOWN -> serverItem.status
                else -> local?.status ?: ConversationStatus.IDLE
            }
            val resolvedSteps = maxOf(serverItem.stepCount, local?.stepCount ?: 0)
            val useLocalWorkspace = serverItem.workspaceName == "Chat" && local?.workspaceName != "Chat" && !local?.workspaceName.isNullOrBlank()
            val resolvedWorkspace = if (useLocalWorkspace) {
                local!!.workspaceName
            } else {
                serverItem.workspaceName
            }
            val resolvedScheduled = if (useLocalWorkspace) {
                local!!.isScheduledTask
            } else {
                serverItem.isScheduledTask
            }
            serverItem.withFallbackOrderingMetadata(local).copy(
                title = resolvedTitle,
                status = resolvedStatus,
                stepCount = resolvedSteps,
                workspaceName = resolvedWorkspace,
                isScheduledTask = resolvedScheduled,
                isCloud = serverItem.isCloud || (local?.isCloud == true)
            )
        }

        // Server list is authoritative for server conversations.
        // Any conversation deleted on computer is immediately removed.
        anchorAndRegisterVisibleFolders(enrichedServerItems)
        val sorted = sortConversations(drafts + enrichedServerItems)
        return applyReorderBuffer(sorted, forceReorder)
    }

    suspend fun loadInitialData(): Boolean {
        if (!prefs.isPaired()) return false
        var success = false
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        try {
            val convResult = apiClient.fetchConversationsConditional(ifNoneMatch = null)
            convResult.onSuccess { res ->
                handleConditionalConversationsSuccess(res, forceReorder = true)
                success = true
            }.onFailure { err ->
                if (rawConversations.isNotEmpty()) {
                    setSyncFailureWarning(err.message, startEpoch)
                    applyFilter()
                    success = true
                } else {
                    _uiState.value = ConversationListUiState.Success(emptyList())
                }
            }
            apiClient.fetchCockpitQuotas().onSuccess {
                _quotaData.value = it
            }
            apiClient.fetchProjects().onSuccess { list ->
                _projects.value = list
                _projectsError.value = null
                if (list.isNotEmpty()) {
                    try {
                        prefs.cachedProjectsJson = apiClient.json.encodeToString(list)
                    } catch (_: Exception) {}
                }
            }
            loadModelCatalog(force = false)
            prewarmMcpAndSkillsCache()
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Exception) {
            Log.w("ConvListVM", "loadInitialData failed: ${e.message}")
        }
        return success
    }

    private fun prewarmMcpAndSkillsCache() {
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            try {
                apiClient.fetchMcpServerStates().onSuccess { prefs.saveCachedMcpServers(it) }
                apiClient.fetchAllSkills().onSuccess { prefs.saveCachedSkills(it) }
            } catch (_: Exception) {}
        }
    }

    fun refresh(onComplete: (() -> Unit)? = null) {
        if (!prefs.isPaired()) {
            _uiState.value = ConversationListUiState.Success(emptyList())
            onComplete?.invoke()
            return
        }
        viewModelScope.launch {
            _isRefreshing.value = true
            try {
                val cm = connectionManager
                if (cm != null) {
                    val isLinkUnhealthy = !eventsClient.snapshot.value.connected
                    val switchedToLan = cm.probeLanFastIfNeeded(prefs, force = isLinkUnhealthy)
                    if (switchedToLan) {
                        lastNotifiedRouteUrl = apiClient.currentBaseUrl
                        eventsClient.reconnect()
                    } else if (isLinkUnhealthy) {
                        val before = apiClient.currentBaseUrl
                        val elected = cm.probeEndpoints(prefs)
                        if (elected != null && !ConnectionManager.isSameEndpoint(before, elected)) {
                            lastNotifiedRouteUrl = elected
                            eventsClient.reconnect()
                        } else {
                            eventsClient.reconnectIfStale()
                        }
                    } else {
                        eventsClient.reconnectIfStale()
                    }
                } else {
                    eventsClient.reconnectIfStale()
                }

                val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
                val attemptedBase = apiClient.currentBaseUrl
                // Manual pull-to-refresh always bypasses ETag so the user gets a guaranteed fresh snapshot.
                conversationsListETag = null
                val firstConvResult = apiClient.fetchConversationsConditional(ifNoneMatch = null)
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                val convResult = if (firstConvResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                    lastNotifiedRouteUrl = apiClient.currentBaseUrl
                    eventsClient.reconnect()
                    apiClient.fetchConversationsConditional(ifNoneMatch = null)
                } else {
                    firstConvResult
                }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                convResult.onSuccess { res ->
                    handleConditionalConversationsSuccess(res, forceReorder = true)
                }.onFailure { err ->
                    if (rawConversations.isEmpty()) {
                        _uiState.value = ConversationListUiState.Error(err.message ?: "无法获取会话列表".loc)
                    } else {
                        setSyncFailureWarning(err.message, startEpoch)
                    }
                }

                // Refresh secondary data concurrently in background so pull-to-refresh retracts promptly once the list updates.
                if (convResult.isSuccess) {
                    viewModelScope.launch {
                        val quotaAttemptBase = apiClient.currentBaseUrl
                        val firstQuota = apiClient.fetchCockpitQuotas()
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        val quotaResult = if (firstQuota.isFailure && probeAndDetectRouteChange(quotaAttemptBase)) {
                            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                            apiClient.fetchCockpitQuotas()
                        } else {
                            firstQuota
                        }
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        quotaResult.onSuccess {
                            _quotaData.value = it
                        }
                    }
                    viewModelScope.launch {
                        val bgResult = apiClient.fetchGlobalBackgroundTasks()
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        bgResult.onSuccess {
                            _globalBackgroundTasks.value = it
                        }
                    }
                    viewModelScope.launch {
                        val projResult = apiClient.fetchProjects()
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        projResult.onSuccess { list ->
                            _projects.value = list
                            _projectsError.value = null
                            if (list.isNotEmpty()) {
                                try {
                                    prefs.cachedProjectsJson = apiClient.json.encodeToString(list)
                                } catch (_: Exception) {}
                            }
                        }
                    }
                    loadModelCatalog(force = true)
                }
            } finally {
                _isRefreshing.value = false
                onComplete?.invoke()
            }
        }
    }

    fun loadConversations(force: Boolean = false) {
        if (!prefs.isPaired()) {
            _uiState.value = ConversationListUiState.Success(emptyList())
            return
        }
        if (!force && conversationsFetchJob?.isActive == true) {
            return
        }
        if (force) {
            conversationsListETag = null
            conversationsFetchJob?.cancel()
        }
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        // 升级自检结果随列表一起刷新（一次很小的 GET），失败时保持上一次结果
        viewModelScope.launch { apiClient.refreshGatewayCompat() }
        refreshModelCatalogIfNeeded(force = false)
        viewModelScope.launch {
            apiClient.fetchGlobalBackgroundTasks().onSuccess {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _globalBackgroundTasks.value = it
                }
            }
        }
        conversationsFetchJob = viewModelScope.launch {
            val attemptedBase = apiClient.currentBaseUrl
            val etag = if (force || rawConversations.isEmpty()) null else conversationsListETag
            val firstResult = apiClient.fetchConversationsConditional(ifNoneMatch = etag)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                conversationsListETag = null
                apiClient.fetchConversationsConditional(ifNoneMatch = null)
            } else {
                firstResult
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            result.onSuccess { res ->
                handleConditionalConversationsSuccess(res, forceReorder = true)
                if (_quotaData.value == null) {
                    loadQuotas()
                }
            }.onFailure { err ->
                if (rawConversations.isEmpty()) {
                    _uiState.value = ConversationListUiState.Error(err.message ?: "无法获取会话列表".loc)
                } else {
                    setSyncFailureWarning(err.message, startEpoch)
                }
            }
        }
    }

    fun loadQuotas() {
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        quotaFetchJob?.cancel()
        quotaFetchJob = viewModelScope.launch {
            val attemptedBase = apiClient.currentBaseUrl
            val firstResult = apiClient.fetchCockpitQuotas()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                apiClient.fetchCockpitQuotas()
            } else {
                firstResult
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            result.onSuccess {
                _quotaData.value = it
            }
        }
    }

    private fun schedulePostAccountSwitchReload(startEpoch: Long) {
        accountSwitchReloadJob?.cancel()
        accountSwitchReloadJob = viewModelScope.launch {
            // Coalesce simultaneous triggers from HTTP switch response and WS `account_switched` frame.
            kotlinx.coroutines.delay(150L)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            conversationsListETag = null
            apiClient.resetCompatRefreshThrottle()
            loadQuotas()
            loadConversations(force = true)
            loadModelCatalog(force = true)
            apiClient.refreshGatewayCompat(force = true)
            kotlinx.coroutines.delay(900L)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            apiClient.refreshGatewayCompat(force = true)
        }
    }

    fun refreshQuotas(lazy: Boolean = false) {
        if (!prefs.isPaired()) return
        if (lazy) {
            if (isLazyRefreshingQuota) return
            isLazyRefreshingQuota = true
        } else {
            _isRefreshingQuota.value = true
        }
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val initialUpdatedAt = _quotaData.value?.updatedAt ?: 0L
        viewModelScope.launch {
            try {
                val attemptedBase = apiClient.currentBaseUrl
                val firstResult = apiClient.refreshCockpitQuotas(lazy = lazy)
                val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                    apiClient.refreshCockpitQuotas(lazy = lazy)
                } else {
                    firstResult
                }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                val resp = result.getOrNull() ?: return@launch
                _quotaData.value = resp

                // Only poll briefly when gateway explicitly indicates background backup refresh is still running.
                if (resp.refreshStatus == "in_flight") {
                    val baseline = maxOf(initialUpdatedAt, resp.updatedAt)
                    val deadline = System.currentTimeMillis() + if (lazy) 30_000L else 45_000L
                    while (System.currentTimeMillis() < deadline) {
                        kotlinx.coroutines.delay(2_000L)
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                        val polled = apiClient.fetchCockpitQuotas().getOrNull() ?: continue
                        _quotaData.value = polled
                        if (polled.updatedAt > baseline) break
                    }
                }
            } finally {
                if (lazy) {
                    isLazyRefreshingQuota = false
                } else {
                    _isRefreshingQuota.value = false
                }
            }
        }
    }

    fun loadTokenHistory(force: Boolean = false) {
        if (!prefs.isPaired()) return
        if (_isLoadingTokenHistory.value) return
        val sessionKey = prefs.deviceToken.orEmpty()
        val nowMs = System.currentTimeMillis()
        if (!force && _tokenHistory.value != null && lastTokenHistorySessionKey == sessionKey) {
            val elapsedMs = nowMs - lastTokenHistoryFetchAtMs
            if (elapsedMs in 0L until TOKEN_HISTORY_REFRESH_INTERVAL_MS) return
        }
        _isLoadingTokenHistory.value = true
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            try {
                // Hydrate cached snapshot on cold start so numbers appear immediately and roll once fresh data arrives.
                var didHydrateFromCache = false
                if (_tokenHistory.value == null && !prefs.isDemoMode) {
                    val cached = com.antigravity.mobile.data.model.TokenHistoryCache.history.value
                        ?: withContext(Dispatchers.IO) { cacheManager?.loadTokenHistory() }
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                    if (cached != null) {
                        _tokenHistory.value = cached
                        com.antigravity.mobile.data.model.TokenHistoryCache.history.value = cached
                        didHydrateFromCache = true
                    }
                }
                if (didHydrateFromCache) {
                    delay(60L)
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                }
                val attemptedBase = apiClient.currentBaseUrl
                val firstResult = apiClient.fetchTokenHistory(force = force)
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                    apiClient.fetchTokenHistory(force = force)
                } else {
                    firstResult
                }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                result.onSuccess {
                    _tokenHistory.value = it
                    com.antigravity.mobile.data.model.TokenHistoryCache.history.value = it
                    if (!prefs.isDemoMode) {
                        cacheManager?.saveTokenHistory(it)
                    }
                    lastTokenHistoryFetchAtMs = System.currentTimeMillis()
                    lastTokenHistorySessionKey = sessionKey
                }
            } finally {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _isLoadingTokenHistory.value = false
                }
            }
        }
    }

    fun switchCockpitAccount(accountId: String) {
        if (_switchingAccountId.value != null) return
        _switchingAccountId.value = accountId
        _switchAccountError.value = null
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            try {
                apiClient.switchCockpitAccount(accountId)
                    .onSuccess {
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                        schedulePostAccountSwitchReload(startEpoch)
                    }
                    .onFailure { err ->
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
                        Log.e("ConvListVM", "Failed to switch cockpit account: ${err.message}", err)
                        _switchAccountError.value = err.message
                            ?.takeIf { it.isNotBlank() }
                            ?: "发生了未知异常，请稍后重试。".loc
                    }
            } finally {
                if (_switchingAccountId.value == accountId) {
                    _switchingAccountId.value = null
                }
            }
        }
    }

    suspend fun claimBankedQuotaReset(
        resetId: String,
        requestId: String
    ): Result<CockpitQuotaResponse> {
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val result = apiClient.claimBankedQuotaReset(resetId, requestId)
        result.onSuccess { updated ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                _quotaData.value = updated
                viewModelScope.launch { loadModelCatalog(force = true) }
            }
        }
        return result
    }

    fun loadProjects() {
        if (!prefs.isPaired()) {
            if (_projects.value.isEmpty()) {
                _projectsError.value = "请先配对电脑终端".loc
            }
            return
        }

        _isLoadingProjects.value = true
        _projectsError.value = null
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            apiClient.refreshGatewayCompat(force = true)
        }
        viewModelScope.launch {
            try {
                val result = apiClient.fetchProjects()
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                result.onSuccess { list ->
                    _projects.value = list
                    _projectsError.value = null
                    if (list.isNotEmpty()) {
                        try {
                            prefs.cachedProjectsJson = apiClient.json.encodeToString(list)
                        } catch (_: Exception) {}
                    }
                }.onFailure { err ->
                    Log.e("ConvListVM", "Failed to load projects: ${err.message}", err)
                    if (_projects.value.isEmpty()) {
                        _projectsError.value = "拉取工作区失败: %s".loc(err.message ?: "网络或网关异常".loc)
                    }
                }
            } finally {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _isLoadingProjects.value = false
                }
            }
        }
    }

    fun upsertConversation(item: ConversationItem) {
        if (item.isSubagent || deletedCascadeIds.contains(item.id)) return

        val existingIndex = rawConversations.indexOfFirst { it.id == item.id }
        val updatedList = if (existingIndex >= 0) {
            val old = rawConversations[existingIndex]
            val merged = mergeUpsertedConversation(old, item)
            if (merged == old) return
            val list = rawConversations.toMutableList()
            list[existingIndex] = merged
            list
        } else {
            listOf(normalizeUpsertedConversation(item)) + rawConversations
        }
        val sorted = sortConversations(updatedList)
        rawConversations = sorted
        markReorderedNow()
        persistConversationsToCache(sorted)
        applyFilter()
    }

    fun createLocalDraftSession(
        project: ProjectItem,
        draftText: String = "",
        draftSlashCommands: List<com.antigravity.mobile.data.model.SlashCommandOption> = emptyList()
    ): LocalDraftSession {
        return prefs.createLocalDraftSession(project, draftText, draftSlashCommands)
    }

    fun notifySessionFocus(cascadeId: String) {
        if (cascadeId.startsWith("local_draft_")) return
        apiClient.notifySessionFocus(cascadeId)
    }

    fun markConversationAsRead(cascadeId: String) {
        if (cascadeId.startsWith("local_draft_")) return
        val target = rawConversations.find { it.id == cascadeId }
        val modTime = target?.lastModifiedTime?.let { ConversationItem.parseIsoDate(it) } ?: 0L
        val viewTime = maxOf(System.currentTimeMillis(), modTime + 1000L)
        prefs.setLastViewTime(cascadeId, viewTime)

        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(isUnread = false) else item
        }
        persistConversationsToCache(rawConversations)
        applyFilter()

        viewModelScope.launch {
            apiClient.markConversationAsRead(cascadeId, viewTime)
        }
    }

    fun setConversationUnread(cascadeId: String, unread: Boolean) {
        if (cascadeId.startsWith("local_draft_")) return
        if (!unread) {
            markConversationAsRead(cascadeId)
            return
        }
        prefs.clearLastViewTime(cascadeId)
        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(isUnread = true) else item
        }
        persistConversationsToCache(rawConversations)
        applyFilter()
        viewModelScope.launch {
            apiClient.setConversationUnread(cascadeId, true)
        }
    }

    fun deleteConversation(cascadeId: String) {
        onConversationDeletedFromList?.invoke(cascadeId)
        clearReturnedConversation(cascadeId)
        liveActivityManager?.cancelActivity(cascadeId)
        deletedCascadeIds.add(cascadeId)
        prefs.recordDeletedConversation(cascadeId)
        cacheManager?.deleteSession(cascadeId)
        if (cascadeId.startsWith("local_draft_")) {
            draftSyncManager?.deleteDraftRemotely(cascadeId, reason = "deleted", force = true)
            prefs.deleteLocalDraftSession(cascadeId)
            rawConversations = rawConversations.filter { it.id != cascadeId }
            persistConversationsToCache(rawConversations)
            applyFilter()
            return
        }
        rawConversations = rawConversations.filter { it.id != cascadeId }
        persistConversationsToCache(rawConversations)
        applyFilter()

        viewModelScope.launch {
            apiClient.deleteConversation(cascadeId).onSuccess {
                loadConversations()
            }
        }
    }

    fun isConversationDeleted(cascadeId: String): Boolean {
        return cascadeId.isNotBlank() && deletedCascadeIds.contains(cascadeId)
    }

    fun removeConversationLocally(cascadeId: String) {
        if (cascadeId.isBlank()) return
        clearReturnedConversation(cascadeId)
        liveActivityManager?.cancelActivity(cascadeId)
        deletedCascadeIds.add(cascadeId)
        prefs.recordDeletedConversation(cascadeId)
        cacheManager?.deleteSession(cascadeId)
        rawConversations = rawConversations.filter { it.id != cascadeId }
        persistConversationsToCache(rawConversations)
        applyFilter()
        viewModelScope.launch {
            loadConversations()
        }
    }

    fun togglePinConversation(cascadeId: String) {
        val current = rawConversations.find { it.id == cascadeId }
        if (current?.isSideQuestion == true) return
        val willPin = prefs.togglePin(cascadeId)
        val nextPinnedOrder = gatewayPinnedConvOrder.filter { it != cascadeId }.toMutableList()
        if (willPin) {
            nextPinnedOrder.add(0, cascadeId)
        }
        gatewayPinnedConvOrder = nextPinnedOrder
        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(isPinned = willPin) else item
        }
        rawConversations = sortConversations(rawConversations)
        markReorderedNow()
        persistConversationsToCache(rawConversations)
        applyFilter()

        viewModelScope.launch {
            apiClient.setConversationPinned(cascadeId, willPin)
        }
        pushConversationOrderPatch(
            pinnedConversationOrder = nextPinnedOrder,
            onReapplyLocalDelta = {
                gatewayPinnedConvOrder = nextPinnedOrder
                reapplyCurrentSortOrder()
            }
        )
    }

    fun toggleMuteConversation(cascadeId: String) {
        val current = rawConversations.find { it.id == cascadeId } ?: return
        if (current.isDraft || current.isSideQuestion) return
        val willMute = !current.isMuted
        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(isMuted = willMute) else item
        }
        persistConversationsToCache(rawConversations)
        applyFilter()

        if (!prefs.isPaired()) return
        viewModelScope.launch {
            apiClient.setCascadeMuted(cascadeId, willMute).onFailure {
                rawConversations = rawConversations.map { item ->
                    if (item.id == cascadeId) item.copy(isMuted = !willMute) else item
                }
                persistConversationsToCache(rawConversations)
                applyFilter()
            }
        }
    }

    fun toggleStarConversation(cascadeId: String) {
        val current = rawConversations.find { it.id == cascadeId } ?: return
        if (current.isDraft) return
        val willStar = !current.isStarred
        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(isStarred = willStar) else item
        }
        if (!willStar && _selectedWorkspaceFilter.value == WorkspaceFilter.Starred && rawConversations.none { !it.isSubagent && !it.isArchived && it.isStarred }) {
            _selectedWorkspaceFilter.value = null
        }
        persistConversationsToCache(rawConversations)
        applyFilter()

        viewModelScope.launch {
            apiClient.setCascadeStarred(cascadeId, willStar).onFailure {
                rawConversations = rawConversations.map { item ->
                    if (item.id == cascadeId) item.copy(isStarred = !willStar) else item
                }
                persistConversationsToCache(rawConversations)
                applyFilter()
            }
        }
    }

    fun toggleArchiveConversation(cascadeId: String) {
        val inRaw = rawConversations.find { it.id == cascadeId }
        val inArchived = if (inRaw == null) archivedPageItems.find { it.id == cascadeId } else null
        val current = inRaw ?: inArchived ?: return
        if (current.isDraft || current.isSideQuestion) return
        clearReturnedConversation(cascadeId)
        val willArchive = !current.isArchived
        val prevRaw = rawConversations
        val prevArchivedPage = archivedPageItems
        val prevServerArchivedCount = serverArchivedCount

        if (inRaw != null) {
            rawConversations = rawConversations.map { item ->
                if (item.id == cascadeId) item.copy(isArchived = willArchive, isUnread = if (willArchive) false else item.isUnread) else item
            }
        } else if (!willArchive && inArchived != null) {
            rawConversations = listOf(inArchived.copy(isArchived = false)) + rawConversations
        }

        if (willArchive) {
            serverArchivedCount?.let {
                serverArchivedCount = it + 1
                _archivedCount.value = it + 1
            }
        } else {
            archivedPageItems = archivedPageItems.filterNot { it.id == cascadeId }
            _archivedConversations.value = archivedPageItems
            serverArchivedCount?.let {
                val nextCnt = maxOf(0, it - 1)
                serverArchivedCount = nextCnt
                _archivedCount.value = nextCnt
            }
        }

        if (!willArchive && _selectedWorkspaceFilter.value == WorkspaceFilter.Archived && archivedPageItems.isEmpty() && rawConversations.none { !it.isSubagent && it.isArchived }) {
            _selectedWorkspaceFilter.value = null
        }
        rawConversations = sortConversations(rawConversations)
        markReorderedNow()
        persistConversationsToCache(rawConversations)
        applyFilter()

        viewModelScope.launch {
            apiClient.setConversationArchived(cascadeId, willArchive).onFailure {
                rawConversations = prevRaw
                archivedPageItems = prevArchivedPage
                _archivedConversations.value = archivedPageItems
                serverArchivedCount = prevServerArchivedCount
                prevServerArchivedCount?.let { _archivedCount.value = it }
                rawConversations = sortConversations(rawConversations)
                persistConversationsToCache(rawConversations)
                applyFilter()
            }
        }
    }

    fun renameConversation(cascadeId: String, newTitle: String) {
        val trimmed = newTitle.trim()
        if (trimmed.isBlank()) return

        val originalItem = rawConversations.find { it.id == cascadeId }
        if (originalItem?.isDraft == true || originalItem?.isSideQuestion == true) return
        val originalTitle = originalItem?.title ?: ""
        if (trimmed == originalTitle) return

        // 1. Optimistic UI and local cache update (off Main thread)
        viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
            cacheManager?.updateSessionTitle(cascadeId, trimmed)
        }
        rawConversations = rawConversations.map { item ->
            if (item.id == cascadeId) item.copy(title = trimmed) else item
        }
        persistConversationsToCache(rawConversations)
        applyFilter()
        liveActivityManager?.syncWithConversations(rawConversations)

        // 2. Upstream remote synchronization
        viewModelScope.launch {
            apiClient.renameConversation(cascadeId, trimmed).onSuccess {
                loadConversations()
            }.onFailure { err ->
                Log.e("ConvListVM", "Failed to rename conversation $cascadeId: ${err.message}")
                if (originalItem != null) {
                    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                        cacheManager?.updateSessionTitle(cascadeId, originalTitle)
                    }
                    rawConversations = rawConversations.map { item ->
                        if (item.id == cascadeId) item.copy(title = originalTitle) else item
                    }
                    persistConversationsToCache(rawConversations)
                    applyFilter()
                    liveActivityManager?.syncWithConversations(rawConversations)
                }
            }
        }
    }

    fun updateProjectAlias(project: ProjectItem, newAlias: String) {
        val trimmed = newAlias.trim()
        val targetPath = project.aliasKey
        val updatedAlias = trimmed.ifEmpty { null }

        // 1. Optimistic update in-memory projects state flow
        val currentList = _projects.value
        val updatedList = currentList.map { item ->
            val itemPath = item.aliasKey
            if ((targetPath.isNotEmpty() && itemPath == targetPath) || (item.id.isNotBlank() && item.id == project.id)) {
                item.copy(alias = updatedAlias)
            } else {
                item
            }
        }
        _projects.value = updatedList

        // 2. Persist to local cache for instant cold starts
        try {
            prefs.cachedProjectsJson = apiClient.json.encodeToString(updatedList)
        } catch (e: Exception) {
            Log.w("ConvListVM", "Failed to cache updated projects: ${e.message}")
        }

        // 3. Asynchronously sync to gateway host
        if (targetPath.isNotEmpty()) {
            viewModelScope.launch {
                apiClient.updateProjectAlias(targetPath, trimmed).onFailure { err ->
                    Log.e("ConvListVM", "Failed to sync project alias to gateway: ${err.message}")
                }
            }
        }
    }

    fun loadArchivedProjects() {
        if (!prefs.isPaired()) return
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        _isLoadingArchivedProjects.value = true
        viewModelScope.launch {
            try {
                apiClient.fetchArchivedProjects().onSuccess { list ->
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                    _archivedProjects.value = list
                }.onFailure { err ->
                    Log.w("ConvListVM", "Failed to load archived projects: ${err.message}")
                }
            } finally {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _isLoadingArchivedProjects.value = false
                }
            }
        }
    }

    fun setProjectArchived(projectId: String, archived: Boolean, onResult: ((Boolean) -> Unit)? = null) {
        val cleanId = projectId.trim()
        if (cleanId.isEmpty() || !prefs.isPaired()) {
            onResult?.invoke(false)
            return
        }
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            val res = apiClient.setProjectArchived(cleanId, archived)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            if (res.isSuccess) {
                if (archived) {
                    val moved = _projects.value.firstOrNull { (it.rawId ?: it.id) == cleanId }
                    _projects.value = _projects.value.filterNot { (it.rawId ?: it.id) == cleanId }
                    if (moved != null && _archivedProjects.value.none { (it.rawId ?: it.id) == cleanId }) {
                        _archivedProjects.value = listOf(moved.copy(archived = true)) + _archivedProjects.value
                    }
                } else {
                    _archivedProjects.value = _archivedProjects.value.filterNot { (it.rawId ?: it.id) == cleanId }
                }
                loadProjects()
                loadArchivedProjects()
                refresh()
                onResult?.invoke(true)
            } else {
                Log.w("ConvListVM", "setProjectArchived($cleanId, $archived) failed: ${res.exceptionOrNull()?.message}")
                onResult?.invoke(false)
            }
        }
    }

    fun moveConversationToProject(item: ConversationItem, targetProjectId: String, onResult: ((Boolean) -> Unit)? = null) {
        if (item.isDraft || !prefs.isPaired()) {
            onResult?.invoke(false)
            return
        }
        val cleanPid = targetProjectId.trim().ifEmpty { "outside-of-project" }
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        viewModelScope.launch {
            val res = apiClient.moveConversationToProject(item.id, cleanPid)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            if (res.isSuccess) {
                refresh()
                loadProjects()
                onResult?.invoke(true)
            } else {
                Log.w("ConvListVM", "moveConversationToProject(${item.id}, $cleanPid) failed: ${res.exceptionOrNull()?.message}")
                onResult?.invoke(false)
            }
        }
    }

    /** 按 3 分钟节流或主机/路由变更自动静默刷新模型目录，对齐 iOS ModelCatalogStore.refreshIfNeeded。 */
    fun refreshModelCatalogIfNeeded(force: Boolean = false) {
        if (!prefs.isPaired() || isLoadingModelCatalog) return
        val currentBase = apiClient.currentBaseUrl
        val nowMs = System.currentTimeMillis()
        val sameBase = ConnectionManager.isSameEndpoint(lastModelCatalogBaseUrl, currentBase)
        if (!force && sameBase && prefs.cachedModelCatalog?.live == true) {
            val elapsedMs = nowMs - lastModelCatalogFetchAtMs
            if (elapsedMs in 0L until MODEL_CATALOG_REFRESH_INTERVAL_MS) return
        }
        viewModelScope.launch {
            loadModelCatalog(force = force)
        }
    }

    /** 用户在设置页主动修改首选/次选模型：立即更新本地并按 Last-Write-Wins 通过网关按当前账号持久化保存。 */
    fun saveFavoriteModels(favorite1: String, favorite2: String) {
        val fav1 = favorite1.trim()
        val fav2 = favorite2.trim()
        if (fav1.isNotEmpty()) prefs.favoriteModel1 = fav1
        if (fav2.isNotEmpty()) prefs.favoriteModel2 = fav2
        val gen = ++modelPrefsMutationGen
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val targetFav1 = prefs.favoriteModel1
        val targetFav2 = prefs.favoriteModel2
        modelPrefsSyncJob?.cancel()
        modelPrefsSyncJob = viewModelScope.launch {
            apiClient.saveModelPreferences(
                favoriteModel1 = targetFav1,
                favoriteModel2 = targetFav2,
                ifUnset = false
            ).onSuccess { saved ->
                if (modelPrefsMutationGen != gen ||
                    com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch
                ) return@onSuccess
                val cur = prefs.modelCatalogFlow.value ?: prefs.cachedModelCatalog
                if (cur != null) {
                    prefs.updateModelCatalog(
                        cur.copy(
                            accountEmail = saved.account.ifBlank { cur.accountEmail },
                            modelPreferences = saved,
                            orchestratorExecutorModel = saved.orchestratorExecutorModel.ifBlank { null }
                        ),
                        allowAdoptRemote = false
                    )
                }
            }
        }
    }

    /** 用户在设置页主动修改 Orchestrator 全局执行模型（空字符串 = 自动/默认）：
     *  立即乐观更新本地缓存，并通过网关原子写回 ~/.gemini/config/config.json 与刷新 orchSpecs。 */
    fun saveOrchestratorExecutorModel(modelId: String) {
        val clean = modelId.trim()
        prefs.updateOrchestratorExecutorModel(clean)
        val gen = ++modelPrefsMutationGen
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        orchExecSyncJob?.cancel()
        orchExecSyncJob = viewModelScope.launch {
            apiClient.saveOrchestratorExecutorModel(clean).onSuccess { saved ->
                if (modelPrefsMutationGen != gen ||
                    com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch
                ) return@onSuccess
                prefs.updateOrchestratorExecutorModel(saved.orchestratorExecutorModel)
            }
        }
    }

    /** 设置页「默认模型」、下拉刷新与切号刷新用：向网关取可选模型目录并同步跨端账号偏好。 */
    suspend fun loadModelCatalog(force: Boolean = false): Result<com.antigravity.mobile.data.model.ModelsResponse> {
        isLoadingModelCatalog = true
        val startGen = modelPrefsMutationGen
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        return try {
            val attemptedBase = apiClient.currentBaseUrl
            val firstResult = apiClient.getModels(refresh = force)
            val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                apiClient.getModels(refresh = force)
            } else {
                firstResult
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                return result
            }
            result.onSuccess { catalog ->
                val allowAdopt = (startGen == modelPrefsMutationGen)
                prefs.updateModelCatalog(catalog, allowAdoptRemote = allowAdopt)
                lastModelCatalogFetchAtMs = System.currentTimeMillis()
                lastModelCatalogBaseUrl = apiClient.currentBaseUrl
                if (allowAdopt && prefs.shouldSeedModelPreferencesToGateway(catalog)) {
                    val seedFav1 = prefs.favoriteModel1
                    val seedFav2 = prefs.favoriteModel2
                    viewModelScope.launch {
                        apiClient.saveModelPreferences(
                            favoriteModel1 = seedFav1,
                            favoriteModel2 = seedFav2,
                            ifUnset = true
                        )
                    }
                }
            }
        } finally {
            isLoadingModelCatalog = false
        }
    }

    fun onSearchQueryChanged(query: String) {
        if (_searchQuery.value != query) {
            _searchCollapsedBranchParentIds.value = emptySet()
        }
        _searchQuery.value = query
        applyFilter()
        searchContent(query.trim())
    }

    fun toggleBranchGroup(parentId: String, hasAction: Boolean) {
        val isSearching = _searchQuery.value.trim().isNotEmpty()
        if (isSearching) {
            val cur = _searchCollapsedBranchParentIds.value
            _searchCollapsedBranchParentIds.value = if (parentId in cur) cur - parentId else cur + parentId
            return
        }
        val currentlyExpanded = if (hasAction) {
            parentId !in _manuallyCollapsedActionBranchParentIds.value
        } else {
            parentId in _expandedBranchParentIds.value
        }
        if (currentlyExpanded) {
            _expandedBranchParentIds.value = _expandedBranchParentIds.value - parentId
            if (hasAction) {
                _manuallyCollapsedActionBranchParentIds.value = _manuallyCollapsedActionBranchParentIds.value + parentId
            }
        } else {
            _manuallyCollapsedActionBranchParentIds.value = _manuallyCollapsedActionBranchParentIds.value - parentId
            _expandedBranchParentIds.value = _expandedBranchParentIds.value + parentId
        }
    }

    companion object {
        private const val PERSIST_CONVERSATIONS_DEBOUNCE_MS = 2_500L

        internal fun isActivelyWorking(item: ConversationItem): Boolean =
            !item.status.needsAction && !item.status.isError && item.isWorking

        private fun groupForSorting(items: List<ConversationItem>): List<BranchGroup> {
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
            val pinnedRankMap = pinnedOrder.withIndex().associate { (i, id) -> id to i }

            val branchComparator = if (isCreatedSort) {
                compareByDescending<ConversationItem> { it.createdAtEpochMs }
                    .thenByDescending { it.lastModifiedEpochMs }
                    .thenBy { it.id }
            } else {
                compareByDescending<ConversationItem> { it.status.needsAction }
                    .thenByDescending { isActivelyWorking(it) }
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
                var latestMs = g.root.lastModifiedEpochMs
                for (b in sortedBranches) {
                    if (b.lastModifiedEpochMs > latestMs) latestMs = b.lastModifiedEpochMs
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

    fun toggleWorkspaceFilter(item: ConversationItem) {
        val target = if (item.isPureChat) WorkspaceFilter.Chat else WorkspaceFilter.Workspace(item.workspaceName)
        _selectedWorkspaceFilter.value = if (_selectedWorkspaceFilter.value == target) null else target
        applyFilter()
        if (_searchQuery.value.isNotBlank()) {
            searchContent(_searchQuery.value.trim())
        }
    }

    fun loadArchivedConversationsPage(reset: Boolean = false, queryOverride: String? = null) {
        if (!prefs.isPaired()) return
        // Legacy gateways (<= v1.3.2) do not support X-Exclude-Archived or /gateway/conversations/archived;
        // archived chats are already present locally in rawConversations.
        if (serverArchivedCount == null) {
            _archivedHasMore.value = false
            _isLoadingArchivedPage.value = false
            return
        }
        val query = (queryOverride ?: _searchQuery.value).trim()
        val sortParam = if (prefs.conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED) "created" else "activity"
        val shouldReset = reset || query != archivedLoadedQuery
        if (!shouldReset && (_isLoadingArchivedPage.value || !_archivedHasMore.value)) return
        archivedFetchJob?.cancel()
        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        val offset = if (shouldReset) 0 else archivedNextOffset
        _isLoadingArchivedPage.value = true
        if (shouldReset) {
            archivedLoadedQuery = query
            archivedNextOffset = 0
        }
        archivedFetchJob = viewModelScope.launch {
            try {
                apiClient.fetchArchivedConversations(limit = 50, offset = offset, query = query, sort = sortParam)
                    .onSuccess { page ->
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                        archivedPageItems = if (shouldReset) page.items else (archivedPageItems + page.items).distinctBy { it.id }
                        _archivedConversations.value = archivedPageItems
                        archivedNextOffset = page.nextOffset
                        _archivedHasMore.value = page.hasMore
                        _archivedCompletedQuery.value = query
                        _usesServerArchivedPagination.value = true
                        if (query.isEmpty()) {
                            serverArchivedCount = page.total
                            _archivedCount.value = page.total
                        }
                        applyFilter()
                    }
                    .onFailure { err ->
                        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
                        if (err is ApiClient.ArchivedEndpointUnsupportedException) {
                            serverArchivedCount = null
                            _usesServerArchivedPagination.value = false
                            archivedPageItems = emptyList()
                            archivedNextOffset = 0
                            archivedLoadedQuery = ""
                            _archivedCompletedQuery.value = ""
                            _archivedHasMore.value = false
                            applyFilter()
                        }
                    }
            } finally {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    _isLoadingArchivedPage.value = false
                }
            }
        }
    }

    fun selectWorkspaceFilter(filter: WorkspaceFilter) {
        if (_selectedWorkspaceFilter.value == filter) return
        _selectedWorkspaceFilter.value = filter
        if (filter == WorkspaceFilter.Archived && serverArchivedCount != null) {
            loadArchivedConversationsPage(reset = true)
        }
        applyFilter()
        if (_searchQuery.value.isNotBlank()) {
            searchContent(_searchQuery.value.trim())
        }
    }

    fun clearWorkspaceFilter() {
        if (_selectedWorkspaceFilter.value == null) return
        _selectedWorkspaceFilter.value = null
        applyFilter()
        if (_searchQuery.value.isNotBlank()) {
            searchContent(_searchQuery.value.trim())
        }
    }

    fun resolveProjectForFilter(filter: WorkspaceFilter): ProjectItem? {
        return when (filter) {
            is WorkspaceFilter.Chat -> ProjectItem.PURE_CHAT
            is WorkspaceFilter.Starred -> null
            is WorkspaceFilter.Archived -> null
            is WorkspaceFilter.Workspace -> {
                _projects.value.firstOrNull { !it.isPureChat && (it.name == filter.name || it.displayName == filter.name) }
                    ?: rawConversations
                        .asSequence()
                        .filter { filter.matches(it) }
                        .mapNotNull { it.draftProject }
                        .firstOrNull { !it.isPureChat }
            }
        }
    }

    private fun updateWorkspaceFilterStats(source: List<ConversationItem>) {
        val visible = source.filter { !it.isSubagent && !it.isArchived }
        val archived = source.filter { !it.isSubagent && it.isArchived }
        _totalVisibleCount.value = visible.size
        _archivedCount.value = serverArchivedCount ?: archived.size
        if (serverArchivedCount == null) {
            _archivedConversations.value = archived
        } else if (archivedPageItems.isNotEmpty()) {
            _archivedConversations.value = archivedPageItems
        }

        var chatCount = 0
        var chatLatest = 0L
        val workspaces = LinkedHashMap<String, Triple<Int, Long, Boolean>>()

        for (item in visible) {
            val modified = item.lastModifiedEpochMs
            if (item.isPureChat) {
                chatCount += 1
                if (modified > chatLatest) chatLatest = modified
            } else {
                val existing = workspaces[item.workspaceName]
                if (existing != null) {
                    workspaces[item.workspaceName] = Triple(
                        existing.first + 1,
                        maxOf(existing.second, modified),
                        existing.third || item.isScheduledTask
                    )
                } else {
                    workspaces[item.workspaceName] = Triple(1, modified, item.isScheduledTask)
                }
            }
        }

        val options = mutableListOf<WorkspaceFilterOption>()
        if (chatCount > 0) {
            options.add(WorkspaceFilterOption(WorkspaceFilter.Chat, chatCount, chatLatest))
        }
        val sortedProjects = workspaces
            .map { (name, stats) ->
                WorkspaceFilterOption(
                    filter = WorkspaceFilter.Workspace(name),
                    count = stats.first,
                    latestModifiedMs = stats.second,
                    isScheduledTask = stats.third
                )
            }
            .sortedWith(
                compareByDescending<WorkspaceFilterOption> { it.latestModifiedMs }
                    .thenBy { it.filter.displayName.lowercase(Locale.getDefault()) }
            )
        options.addAll(sortedProjects)
        if (archived.isNotEmpty()) {
            val latestArchived = archived.maxOfOrNull { it.lastModifiedEpochMs } ?: 0L
            options.add(WorkspaceFilterOption(WorkspaceFilter.Archived, archived.size, latestArchived))
        }
        _workspaceFilterOptions.value = options

        val activeFilter = _selectedWorkspaceFilter.value
        _workspaceTotalCount.value = when (activeFilter) {
            null -> visible.size
            is WorkspaceFilter.Archived -> archived.size
            else -> visible.count { activeFilter.matches(it) }
        }
        _hiddenPendingApprovalCount.value = if (activeFilter == null) {
            0
        } else {
            visible.count { it.status == ConversationStatus.ACTION && !activeFilter.matches(it) }
        }
    }

    /** 输入停顿 350ms 后再查；少于 2 个字符不查（单字命中太泛）。 */
    private fun searchContent(query: String) {
        val seq = ++contentSearchSeq
        contentSearchJob?.cancel()
        contentSearchJob = null
        // 当前 Antigravity 没有 SearchConversations 时只保留按标题过滤，不再发必然失败的请求
        if (!GatewayCompatStore.isAvailable(GatewayFeature.SEARCH) || query.codePointCount(0, query.length) < 2) {
            _contentResults.value = emptyList()
            _isSearchingContent.value = false
            return
        }
        _isSearchingContent.value = true
        contentSearchJob = viewModelScope.launch {
            kotlinx.coroutines.delay(350)
            if (seq != contentSearchSeq) return@launch
            val result = apiClient.searchConversations(query)
            if (seq != contentSearchSeq) return@launch
            result
                .onSuccess { results ->
                    _contentResults.value = sanitizeContentSearchResults(
                        results = results,
                        rawConversations = rawConversations,
                        activeFilter = _selectedWorkspaceFilter.value
                    )
                }
                .onFailure {
                    Log.w("ConvListVM", "Content search failed: ${it.message}")
                    _contentResults.value = emptyList()
                }
            if (seq == contentSearchSeq) {
                _isSearchingContent.value = false
            }
        }
    }

    private fun updateWorkbenchDerivedState(
        scoped: List<ConversationItem>,
        filtered: List<ConversationItem>
    ) {
        val activeFilter = _selectedWorkspaceFilter.value
        val query = _searchQuery.value.trim()
        val hasLocalDraft: (String) -> Boolean = { id -> prefs.hasDraft(id) }
        val counts = WorkbenchGroupingEngine.computeStatusFilterCounts(scoped, hasLocalDraft)
        _statusFilterCounts.value = counts

        val grouped = activeFilter == null && prefs.groupConversationsByWorkspace && query.isEmpty()
        _isGroupedByWorkspace.value = grouped
        if (grouped) {
            _lastReturnedConversationId.value = null
        }

        val isArchivedScope = activeFilter == WorkspaceFilter.Archived
        val statusFilterActive = _selectedStatusFilter.value != StatusQuickFilter.ALL
        val pinnedSet = gatewayPinnedFolderIds.toHashSet()
        val collapsedSet = _collapsedFolderIds.value
        val expandedOverflowSet = _expandedOverflowFolderKeys.value

        if (grouped) {
            val sections = WorkbenchGroupingEngine.buildWorkspaceSections(
                items = filtered,
                sortOrder = prefs.conversationSortOrder,
                pinnedFolderIds = pinnedSet,
                customFolderOrder = gatewayCustomFolderOrder,
                collapsedFolderIds = collapsedSet,
                expandedOverflowFolderKeys = expandedOverflowSet,
                manualConversationRanks = gatewayCustomConvOrder,
                isArchivedScope = isArchivedScope,
                isSearchOrStatusFiltered = statusFilterActive,
                forceExpandedAll = statusFilterActive,
                hasLocalDraft = hasLocalDraft
            )
            _workspaceSections.value = sections
            _allWorkspaceSections.value = if (statusFilterActive) {
                WorkbenchGroupingEngine.buildWorkspaceSections(
                    items = arrangeBranchTree(scoped),
                    sortOrder = prefs.conversationSortOrder,
                    pinnedFolderIds = pinnedSet,
                    customFolderOrder = gatewayCustomFolderOrder,
                    collapsedFolderIds = collapsedSet,
                    expandedOverflowFolderKeys = expandedOverflowSet,
                    manualConversationRanks = gatewayCustomConvOrder,
                    isArchivedScope = isArchivedScope,
                    isSearchOrStatusFiltered = false,
                    forceExpandedAll = false,
                    hasLocalDraft = hasLocalDraft
                )
            } else {
                sections
            }
        } else {
            _workspaceSections.value = emptyList()
            _allWorkspaceSections.value = if (prefs.groupConversationsByWorkspace && scoped.isNotEmpty() && !isArchivedScope) {
                WorkbenchGroupingEngine.buildWorkspaceSections(
                    items = arrangeBranchTree(rawConversations.filter { !it.isArchived }),
                    sortOrder = prefs.conversationSortOrder,
                    pinnedFolderIds = pinnedSet,
                    customFolderOrder = gatewayCustomFolderOrder,
                    collapsedFolderIds = collapsedSet,
                    expandedOverflowFolderKeys = expandedOverflowSet,
                    manualConversationRanks = gatewayCustomConvOrder,
                    isArchivedScope = false,
                    isSearchOrStatusFiltered = false,
                    forceExpandedAll = false,
                    hasLocalDraft = hasLocalDraft
                )
            } else {
                emptyList()
            }
        }
    }

    private fun applyFilter() {
        updateWorkspaceFilterStats(rawConversations)
        val activeFilter = _selectedWorkspaceFilter.value
        val scoped = if (activeFilter == null) {
            rawConversations.filter { !it.isArchived }
        } else if (activeFilter == WorkspaceFilter.Archived && serverArchivedCount != null) {
            archivedPageItems
        } else {
            rawConversations.filter { activeFilter.matches(it) }
        }
        val effectiveStatusFilter = if (prefs.showHomeStatusFilterBar) {
            _selectedStatusFilter.value
        } else {
            StatusQuickFilter.ALL
        }
        val statusScoped = WorkbenchGroupingEngine.filterByStatus(scoped, effectiveStatusFilter) { id ->
            prefs.hasDraft(id)
        }
        val query = _searchQuery.value.trim().lowercase()
        val filtered = if (query.isEmpty()) {
            arrangeBranchTree(statusScoped)
        } else {
            arrangeBranchTree(
                statusScoped.filter {
                    it.title.lowercase().contains(query) ||
                        it.workspaceName.lowercase().contains(query) ||
                        (it.branchParentTitle?.lowercase()?.contains(query) == true) ||
                        it.id.lowercase().contains(query)
                }
            )
        }
        updateWorkbenchDerivedState(scoped = scoped, filtered = filtered)
        _uiState.value = ConversationListUiState.Success(filtered)
    }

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
    fun unpairActiveGateway(onAllRemoved: () -> Unit = {}) {
        if (prefs.isDemoMode) {
            stopAutoRefresh()
            persistConversationsJob?.cancel()
            persistConversationsJob = null
            pendingCacheSnapshot = null
            contentSearchSeq++
            contentSearchJob?.cancel()
            contentSearchJob = null
            _searchQuery.value = ""
            _contentResults.value = emptyList()
            _isSearchingContent.value = false
            prefs.exitDemoMode()
            cacheManager?.clearAllSessions()
            _uiState.value = ConversationListUiState.Success(emptyList())
            rawConversations = emptyList()
            conversationsListETag = null
            clearSyncWarningState()
            _selectedStatusFilter.value = StatusQuickFilter.ALL
            _statusFilterCounts.value = StatusFilterCounts()
            _isGroupedByWorkspace.value = false
            _workspaceSections.value = emptyList()
            _allWorkspaceSections.value = emptyList()
            _collapsedFolderIds.value = emptySet()
            _expandedOverflowFolderKeys.value = emptySet()
            _expandedBranchParentIds.value = emptySet()
            _searchCollapsedBranchParentIds.value = emptySet()
            _manuallyCollapsedActionBranchParentIds.value = emptySet()
            _selectedWorkspaceFilter.value = null
            _workspaceFilterOptions.value = emptyList()
            _totalVisibleCount.value = 0
            _workspaceTotalCount.value = 0
            lastReorderAtMs = 0L
            _projects.value = emptyList()
            _projectsError.value = null
            _quotaData.value = null
            _tokenHistory.value = null
            com.antigravity.mobile.data.model.TokenHistoryCache.history.value = null
            lastTokenHistoryFetchAtMs = 0L
            lastTokenHistorySessionKey = null
            lastModelCatalogFetchAtMs = 0L
            lastModelCatalogBaseUrl = null
            lastObservedAccountEmail = null
            modelPrefsSyncJob?.cancel()
            modelPrefsSyncJob = null
            onAllRemoved()
            return
        }
        val store = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
        val activeId = store?.activeProfileId
        if (store != null && activeId != null) {
            val (_, nextActive) = store.removeProfile(activeId)
            if (nextActive != null) {
                com.antigravity.mobile.data.service.GatewaySwitcher.switchTo(
                    profileId = nextActive.id,
                    showToast = true,
                    force = true,
                    snapshotCurrent = false
                )
                return
            }
            stopAutoRefresh()
            persistConversationsJob?.cancel()
            persistConversationsJob = null
            pendingCacheSnapshot = null
            contentSearchSeq++
            contentSearchJob?.cancel()
            contentSearchJob = null
            _searchQuery.value = ""
            _contentResults.value = emptyList()
            _isSearchingContent.value = false
            prefs.clearActiveGatewayEndpointsOnly()
            cacheManager?.clearAllSessions()
            _uiState.value = ConversationListUiState.Success(emptyList())
            rawConversations = emptyList()
            conversationsListETag = null
            clearSyncWarningState()
            _selectedStatusFilter.value = StatusQuickFilter.ALL
            _statusFilterCounts.value = StatusFilterCounts()
            _isGroupedByWorkspace.value = false
            _workspaceSections.value = emptyList()
            _allWorkspaceSections.value = emptyList()
            _collapsedFolderIds.value = emptySet()
            _expandedOverflowFolderKeys.value = emptySet()
            _expandedBranchParentIds.value = emptySet()
            _searchCollapsedBranchParentIds.value = emptySet()
            _manuallyCollapsedActionBranchParentIds.value = emptySet()
            _selectedWorkspaceFilter.value = null
            _workspaceFilterOptions.value = emptyList()
            _totalVisibleCount.value = 0
            _workspaceTotalCount.value = 0
            lastReorderAtMs = 0L
            _projects.value = emptyList()
            _projectsError.value = null
            _quotaData.value = null
            _tokenHistory.value = null
        com.antigravity.mobile.data.model.TokenHistoryCache.history.value = null
            lastTokenHistoryFetchAtMs = 0L
            lastTokenHistorySessionKey = null
            lastModelCatalogFetchAtMs = 0L
            lastModelCatalogBaseUrl = null
            lastObservedAccountEmail = null
            modelPrefsSyncJob?.cancel()
            modelPrefsSyncJob = null
            onAllRemoved()
            return
        }
        unpair(onComplete = onAllRemoved)
    }

    fun unpair(onComplete: () -> Unit = {}) {
        val client = apiClient
        viewModelScope.launch {
            try {
                withTimeoutOrNull(3000) {
                    client.unpair()
                }
            } catch (e: Exception) {
                Log.w("ConversationListVM", "Gateway unpair failed: ${e.message}")
            }
        }
        stopAutoRefresh()
        persistConversationsJob?.cancel()
        persistConversationsJob = null
        pendingCacheSnapshot = null
        contentSearchSeq++
        contentSearchJob?.cancel()
        contentSearchJob = null
        _searchQuery.value = ""
        _contentResults.value = emptyList()
        _isSearchingContent.value = false
        cacheManager?.clearAllSessions()
        prefs.clear()
        _uiState.value = ConversationListUiState.Success(emptyList())
        rawConversations = emptyList()
        conversationsListETag = null
        clearSyncWarningState()
        _selectedStatusFilter.value = StatusQuickFilter.ALL
        _statusFilterCounts.value = StatusFilterCounts()
        _isGroupedByWorkspace.value = false
        _lastReturnedConversationId.value = null
        _workspaceSections.value = emptyList()
        _allWorkspaceSections.value = emptyList()
        _collapsedFolderIds.value = emptySet()
        _expandedOverflowFolderKeys.value = emptySet()
        _expandedBranchParentIds.value = emptySet()
        _searchCollapsedBranchParentIds.value = emptySet()
        _manuallyCollapsedActionBranchParentIds.value = emptySet()
        _selectedWorkspaceFilter.value = null
        _workspaceFilterOptions.value = emptyList()
        _totalVisibleCount.value = 0
        _workspaceTotalCount.value = 0
        lastReorderAtMs = 0L
        _projects.value = emptyList()
        _projectsError.value = null
        _quotaData.value = null
        _tokenHistory.value = null
        com.antigravity.mobile.data.model.TokenHistoryCache.history.value = null
        lastTokenHistoryFetchAtMs = 0L
        lastTokenHistorySessionKey = null
        lastModelCatalogFetchAtMs = 0L
        lastModelCatalogBaseUrl = null
        lastObservedAccountEmail = null
        modelPrefsSyncJob?.cancel()
        modelPrefsSyncJob = null
        orchExecSyncJob?.cancel()
        orchExecSyncJob = null
        onComplete()
    }

    fun smartProbeAndReload() {
        viewModelScope.launch {
            connectionManager?.probeEndpoints(prefs)
            loadConversations()
        }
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

    suspend fun copyFieldDiagnosticLogs(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogCopyResult {
        return com.antigravity.mobile.data.service.DiagnosticLogStore.copyFieldLogsToClipboard(
            context = context,
            prefs = prefs,
            connectionManager = connectionManager,
            apiClient = apiClient
        )
    }

    suspend fun exportFieldDiagnosticMarkdown(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogExportResult {
        return com.antigravity.mobile.data.service.DiagnosticLogStore.exportFieldDiagnosticMarkdownFile(
            context = context,
            prefs = prefs,
            connectionManager = connectionManager,
            apiClient = apiClient
        )
    }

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

internal fun normalizeUpsertedConversation(item: ConversationItem): ConversationItem {
    val sanitizedSwarmWorking = item.swarmWorkingCount.coerceAtLeast(0)
    val sanitizedSwarmTotal = item.swarmTotalMembers.coerceAtLeast(0)
    val hasActiveWork = item.hasRunningTasks || item.hasRunningSubagents || sanitizedSwarmWorking > 0
    val normalizedStatus = when {
        item.status.needsAction -> item.status
        hasActiveWork -> ConversationStatus.RUNNING
        else -> item.status
    }
    val normalizedActionKind = if (normalizedStatus.needsAction) {
        item.actionKind?.trim()?.takeIf { it.isNotEmpty() }
    } else {
        null
    }
    return if (
        sanitizedSwarmWorking == item.swarmWorkingCount &&
        sanitizedSwarmTotal == item.swarmTotalMembers &&
        normalizedStatus == item.status &&
        normalizedActionKind == item.actionKind
    ) {
        item
    } else {
        item.copy(
            status = normalizedStatus,
            swarmWorkingCount = sanitizedSwarmWorking,
            swarmTotalMembers = sanitizedSwarmTotal,
            actionKind = normalizedActionKind
        )
    }
}

internal fun mergeUpsertedConversation(old: ConversationItem, item: ConversationItem): ConversationItem {
    val hasAuthoritativeStatus = item.status != ConversationStatus.UNKNOWN
    val mergedHasRunningTasks = if (hasAuthoritativeStatus) item.hasRunningTasks else old.hasRunningTasks
    val mergedHasRunningSubagents = if (hasAuthoritativeStatus) item.hasRunningSubagents else old.hasRunningSubagents
    val mergedHasSwarm = item.hasSwarm || old.hasSwarm
    val itemSwarmWorking = item.swarmWorkingCount.coerceAtLeast(0)
    val mergedSwarmWorkingCount = when {
        item.hasSwarm || itemSwarmWorking > 0 -> itemSwarmWorking
        !hasAuthoritativeStatus || item.status == ConversationStatus.RUNNING -> old.swarmWorkingCount
        else -> 0
    }
    val mergedSwarmTotalMembers = if (item.hasSwarm) item.swarmTotalMembers.coerceAtLeast(0) else old.swarmTotalMembers
    val rawStatus = if (hasAuthoritativeStatus) item.status else old.status
    val mergedHasActiveWork = mergedHasRunningTasks || mergedHasRunningSubagents || mergedSwarmWorkingCount > 0
    val mergedStatus = when {
        rawStatus.needsAction -> rawStatus
        mergedHasActiveWork -> ConversationStatus.RUNNING
        else -> rawStatus
    }
    val mergedActionKind = when {
        !mergedStatus.needsAction -> null
        !item.actionKind.isNullOrBlank() -> item.actionKind.trim()
        else -> old.actionKind
    }
    val hasExplicitStandaloneOrigin = !item.isSideQuestion &&
        (item.forkStepIndex == -1 || !item.branchParentId.isNullOrBlank())
    val mergedIsSideQuestion = when {
        item.isSideQuestion -> true
        hasExplicitStandaloneOrigin -> false
        else -> old.isSideQuestion
    }
    val mergedForkStepIndex = if (hasExplicitStandaloneOrigin) {
        item.forkStepIndex ?: -1
    } else {
        item.forkStepIndex ?: old.forkStepIndex
    }
    return old.copy(
        title = if (item.title.isNotBlank() && item.title != "未命名会话".loc && item.title != "会话详情".loc) item.title else old.title,
        status = mergedStatus,
        stepCount = maxOf(old.stepCount, item.stepCount),
        workspaceName = if (item.workspaceName.isNotBlank() && item.workspaceName != "Chat") item.workspaceName else old.workspaceName,
        isScheduledTask = if (item.workspaceName.isNotBlank() && item.workspaceName != "Chat") (item.isScheduledTask || (item.workspaceName == old.workspaceName && old.isScheduledTask)) else old.isScheduledTask,
        lastModifiedTime = old.lastModifiedTime,
        isUnread = item.isUnread,
        hasRunningTasks = mergedHasRunningTasks,
        hasRunningSubagents = mergedHasRunningSubagents,
        hasSwarm = mergedHasSwarm,
        swarmWorkingCount = mergedSwarmWorkingCount,
        swarmTotalMembers = mergedSwarmTotalMembers,
        isSideQuestion = mergedIsSideQuestion,
        branchParentId = item.branchParentId?.takeIf { it.isNotBlank() } ?: old.branchParentId,
        branchParentTitle = item.branchParentTitle?.takeIf { it.isNotBlank() } ?: old.branchParentTitle,
        forkStepIndex = mergedForkStepIndex,
        actionKind = mergedActionKind,
        isCloud = old.isCloud || item.isCloud
    )
}
