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
            is Chat -> "独立对话".loc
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
    val groupBy: com.antigravity.mobile.data.service.ConversationGroupBy = com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT,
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
    val isPinnedSection: Boolean = false,
    val hasCustomOrder: Boolean = false
) {
    val id: String get() = folderId
    val supportsProjectActions: Boolean
        get() = groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT && !isPinnedSection
}

/**
 * Pure manual-order & workspace-grouping algorithms mirroring Desktop Web and iOS
 * (`ConversationManualOrder.swift` + `ConversationListViewModel.makeWorkspaceSections`).
 */
object WorkbenchGroupingEngine {
    const val DEFAULT_FOLDER_VISIBLE_CAP = 5
    const val FOLDER_OVERFLOW_THRESHOLD = 6
    const val PINNED_CONVERSATIONS_SECTION_ID = "pinned:conversations"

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
        pinnedConversationOrder: List<String> = emptyList(),
        groupBy: com.antigravity.mobile.data.service.ConversationGroupBy = com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT,
        sortProjectFoldersByRecentActivity: Boolean = false,
        isArchivedScope: Boolean = false,
        isSearchOrStatusFiltered: Boolean = false,
        forceExpandedAll: Boolean = false,
        hasLocalDraft: (String) -> Boolean = { false },
        visibleCap: Int = DEFAULT_FOLDER_VISIBLE_CAP
    ): List<WorkspaceSection> {
        if (groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.NONE) return emptyList()
        val allGroups = ConversationListViewModel.groupConversationsWithBranches(items)
        if (allGroups.isEmpty()) return emptyList()

        // In Project grouping (outside Archived scope), extract pinned root conversations
        // into a dedicated top "Pinned" section matching Desktop Antigravity & iOS.
        val extractPinnedSection =
            groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT && !isArchivedScope
        val pinnedGroupsRaw = ArrayList<BranchGroup>()
        val bucketInputGroups = if (extractPinnedSection) {
            val regular = ArrayList<BranchGroup>(allGroups.size)
            for (group in allGroups) {
                if (group.root.isPinned && !group.root.isDraft && !group.root.isArchived) {
                    pinnedGroupsRaw.add(group)
                } else {
                    regular.add(group)
                }
            }
            regular
        } else {
            allGroups
        }

        class RawBucket(
            val folderId: String,
            val displayName: String,
            val workspaceName: String,
            var workspaceUri: String?,
            var projectId: String?,
            val sortRank: Int,
            val isPureChat: Boolean,
            var isScheduledTask: Boolean,
            var latestActivityMs: Long,
            var earliestCreatedMs: Long,
            val groups: MutableList<BranchGroup> = mutableListOf()
        )

        val bucketOrder = ArrayList<String>()
        val buckets = LinkedHashMap<String, RawBucket>()

        for (group in bucketInputGroups) {
            val root = group.root
            val groupNeedsAction = root.status.needsAction || group.branches.any { it.status.needsAction }
            val folderId: String
            val title: String
            val wsName: String
            val sortRank: Int
            val isChat: Boolean

            when (groupBy) {
                com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT -> {
                    folderId = root.manualFolderId
                    isChat = folderId == ConversationItem.MANUAL_CHAT_FOLDER_ID || root.isPureChat
                    title = if (isChat) "独立对话".loc else root.workspaceName.trim().ifEmpty { "工作区".loc }
                    wsName = if (isChat) "Chat" else root.workspaceName
                    sortRank = if (isChat) 1 else 0
                }
                com.antigravity.mobile.data.service.ConversationGroupBy.REPO -> {
                    val b = root.resolvedRepoBucket
                    folderId = b.id
                    title = b.title
                    wsName = b.title
                    sortRank = b.sortRank
                    isChat = b.id == "repo:__none__"
                }
                com.antigravity.mobile.data.service.ConversationGroupBy.ENVIRONMENT -> {
                    val b = root.resolvedEnvironmentBucket
                    folderId = b.id
                    title = b.title
                    wsName = b.title
                    sortRank = b.sortRank
                    isChat = false
                }
                com.antigravity.mobile.data.service.ConversationGroupBy.STATUS -> {
                    val b = if (groupNeedsAction) {
                        ConversationItem.GroupingBucket(id = "status:action", title = "待处理".loc, sortRank = 0)
                    } else {
                        root.resolvedStatusBucket
                    }
                    folderId = b.id
                    title = b.title
                    wsName = b.title
                    sortRank = b.sortRank
                    isChat = false
                }
                com.antigravity.mobile.data.service.ConversationGroupBy.NONE -> continue
            }

            val isLastPromptSort = sortOrder == PreferencesManager.SORT_ORDER_LAST_PROMPT
            val activityMs = maxOf(
                if (isLastPromptSort) root.lastUserInputEpochMs else root.lastModifiedEpochMs,
                group.branches.maxOfOrNull { if (isLastPromptSort) it.lastUserInputEpochMs else it.lastModifiedEpochMs } ?: 0L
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
                if (groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT && !isChat && root.isScheduledTask) {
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
                    workspaceName = wsName,
                    workspaceUri = root.workspaceUri,
                    projectId = root.projectId,
                    sortRank = sortRank,
                    isPureChat = isChat,
                    isScheduledTask = groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT && !isChat && root.isScheduledTask,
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

        val isProjectGroup = groupBy == com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT
        val sortByCreation = sortOrder == PreferencesManager.SORT_ORDER_CREATED
        val effectivePinnedSet = if (isProjectGroup) pinnedFolderIds else emptySet()
        val applyCustomProjectOrder = isProjectGroup && !(!sortByCreation && sortProjectFoldersByRecentActivity)
        val effectiveCustomOrder = if (applyCustomProjectOrder) customFolderOrder else emptyList()
        val savedFolderSet = effectiveCustomOrder.toHashSet()

        val orderedBuckets: List<RawBucket> = if (isProjectGroup) {
            fun sortBaseline(list: List<RawBucket>): List<RawBucket> {
                return list.sortedWith { a, b ->
                    val aBottomChat = a.isPureChat && !effectivePinnedSet.contains(a.folderId) && !savedFolderSet.contains(a.folderId)
                    val bBottomChat = b.isPureChat && !effectivePinnedSet.contains(b.folderId) && !savedFolderSet.contains(b.folderId)
                    if (aBottomChat != bBottomChat) return@sortedWith if (aBottomChat) 1 else -1
                    val aTime = if (sortByCreation) a.earliestCreatedMs else a.latestActivityMs
                    val bTime = if (sortByCreation) b.earliestCreatedMs else b.latestActivityMs
                    if (aTime != bTime) return@sortedWith bTime.compareTo(aTime)
                    val nameCmp = a.displayName.compareTo(b.displayName, ignoreCase = true)
                    if (nameCmp != 0) return@sortedWith nameCmp
                    a.folderId.compareTo(b.folderId)
                }
            }

            val pinnedBase = sortBaseline(rawList.filter { effectivePinnedSet.contains(it.folderId) })
            val pinnedOrdered = applyingOrderedIds(effectiveCustomOrder, pinnedBase) { it.folderId }

            val unpinnedBase = sortBaseline(rawList.filter { !effectivePinnedSet.contains(it.folderId) })
            val chatAtBottom = unpinnedBase.filter { it.isPureChat && !savedFolderSet.contains(it.folderId) }
            val regularUnpinned = unpinnedBase.filter { !(it.isPureChat && !savedFolderSet.contains(it.folderId)) }
            val unpinnedOrdered = applyingOrderedIds(effectiveCustomOrder, regularUnpinned) { it.folderId } + chatAtBottom

            pinnedOrdered + unpinnedOrdered
        } else {
            rawList.sortedWith { a, b ->
                if (a.sortRank != b.sortRank) return@sortedWith a.sortRank.compareTo(b.sortRank)
                val aTime = if (sortByCreation) a.earliestCreatedMs else a.latestActivityMs
                val bTime = if (sortByCreation) b.earliestCreatedMs else b.latestActivityMs
                if (aTime != bTime) return@sortedWith bTime.compareTo(aTime)
                val nameCmp = a.displayName.compareTo(b.displayName, ignoreCase = true)
                if (nameCmp != 0) return@sortedWith nameCmp
                a.folderId.compareTo(b.folderId)
            }
        }
        val overflowThreshold = visibleCap + 1
        val resultSections = ArrayList<WorkspaceSection>(orderedBuckets.size + if (pinnedGroupsRaw.isNotEmpty()) 1 else 0)

        if (pinnedGroupsRaw.isNotEmpty()) {
            val orderedPinned = applyingOrderedIds(pinnedConversationOrder, pinnedGroupsRaw) { it.root.id }
            val pinnedId = PINNED_CONVERSATIONS_SECTION_ID
            val collapsed = if (forceExpandedAll) false else collapsedFolderIds.contains(pinnedId)
            val overflowKey = overflowFolderKey(pinnedId, isArchivedScope)
            val isOverflowExpandedRaw = expandedOverflowFolderKeys.contains(overflowKey)
            val exceedsCap = orderedPinned.size >= overflowThreshold
            val shouldTruncate = !isSearchOrStatusFiltered && !isOverflowExpandedRaw && exceedsCap
            val visibleGroups = if (shouldTruncate) orderedPinned.take(visibleCap) else orderedPinned
            val hiddenGroups = if (shouldTruncate) orderedPinned.drop(visibleCap) else emptyList()

            var runningCount = 0
            var needsActionCount = 0
            var errorCount = 0
            var unreadCount = 0
            var draftCount = 0
            var activeCount = 0
            for (g in orderedPinned) {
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
            val pinnedTitle = "已固定".loc
            resultSections.add(
                WorkspaceSection(
                    folderId = pinnedId,
                    displayName = pinnedTitle,
                    subtitle = null,
                    workspaceName = pinnedTitle,
                    workspaceUri = null,
                    projectId = null,
                    groupBy = groupBy,
                    isPureChat = false,
                    isScheduledTask = false,
                    activeCount = activeCount,
                    runningCount = runningCount,
                    needsActionCount = needsActionCount,
                    errorCount = errorCount,
                    unreadCount = unreadCount,
                    draftCount = draftCount,
                    totalCount = orderedPinned.size,
                    groups = orderedPinned,
                    visibleGroups = visibleGroups,
                    hiddenGroups = hiddenGroups,
                    visibleItems = visibleGroups.map { it.root },
                    hiddenOverflowCount = hiddenGroups.size,
                    isCollapsed = collapsed,
                    isExpandedOverflow = isOverflowExpandedRaw && exceedsCap,
                    isPinned = false,
                    isPinnedSection = true,
                    hasCustomOrder = false
                )
            )
        }

        orderedBuckets.mapTo(resultSections) { bucket ->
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

            val subtitle = if (isProjectGroup && (titleCounts[bucket.displayName] ?: 0) > 1) {
                shortenedFolderPath(bucket.workspaceUri, bucket.folderId)
            } else {
                null
            }
            val hasCustom = isProjectGroup && hasSavedOrder(
                folderId = bucket.folderId,
                sample = bucket.groups.firstOrNull()?.root,
                ranks = manualConversationRanks
            )

            WorkspaceSection(
                folderId = bucket.folderId,
                displayName = bucket.displayName,
                subtitle = subtitle,
                workspaceName = bucket.workspaceName,
                workspaceUri = if (isProjectGroup) bucket.workspaceUri else null,
                projectId = if (isProjectGroup) bucket.projectId else null,
                groupBy = groupBy,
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
                isPinned = effectivePinnedSet.contains(bucket.folderId),
                isPinnedSection = false,
                hasCustomOrder = hasCustom
            )
        }
        return resultSections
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
        isUnread = if (mergedIsSideQuestion) false else item.isUnread,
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
        scheduledCount = if (hasAuthoritativeStatus) item.scheduledCount else old.scheduledCount,
        scheduledNextAtMs = if (hasAuthoritativeStatus) item.scheduledNextAtMs else old.scheduledNextAtMs,
        scheduledErrorCount = if (hasAuthoritativeStatus) item.scheduledErrorCount else old.scheduledErrorCount,
        scheduledErrorKind = if (hasAuthoritativeStatus) item.scheduledErrorKind else old.scheduledErrorKind,
        scheduledErrorMessage = if (hasAuthoritativeStatus) item.scheduledErrorMessage else old.scheduledErrorMessage,
        isCloud = old.isCloud || item.isCloud,
        remoteControlHost = item.normalizedRemoteControlHost ?: old.normalizedRemoteControlHost
    )
}
