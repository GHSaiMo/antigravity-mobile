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

import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.SyncWarningLaunchState
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.PERSIST_CONVERSATIONS_DEBOUNCE_MS
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.isActivelyWorking
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.groupForSorting
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.sortConversationsWithBranches
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.hasNewUrgentConversationOrGroup
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.bufferGroupReorderDuringCooldown
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.groupConversationsWithBranches
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel.Companion.sanitizeContentSearchResults

internal fun ConversationListViewModel.syncConversationOrderFromGatewayImpl() {
    if (!prefs.isPaired() || prefs.isDemoMode || com.antigravity.mobile.data.service.DemoGateway.isEnabled) return
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        prefs.syncUIPreferencesFromGateway()
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
        apiClient.fetchConversationOrder().onSuccess { remote ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onSuccess
            if (remote.updatedAtMs == 0L && remote.rev == 0L) {
                val hasLocalCustomOrder =
                    prefs.conversationSortOrder != PreferencesManager.SORT_ORDER_RECENT ||
                        gatewayFolderOrderAnchored ||
                        gatewayPinnedFolderIds.isNotEmpty() ||
                        gatewayCustomFolderOrder.isNotEmpty() ||
                        gatewayPinnedConvOrder.isNotEmpty() ||
                        _collapsedFolderIds.value.isNotEmpty() ||
                        gatewayCustomConvOrder.any { it.key != "__flat__" && it.value.isNotEmpty() }
                if (hasLocalCustomOrder) {
                    val gatewayMode = when (prefs.conversationSortOrder) {
                        PreferencesManager.SORT_ORDER_CREATED -> "creation"
                        PreferencesManager.SORT_ORDER_LAST_PROMPT -> "last_prompt"
                        else -> "activity"
                    }
                    val collapsedNow = _collapsedFolderIds.value
                        .filterNot { isLocalOnlySectionId(it) }
                        .sorted()
                    val expandedNow = (_allWorkspaceSections.value.map { it.folderId } + _workspaceSections.value.map { it.folderId })
                        .distinct()
                        .filterNot { isLocalOnlySectionId(it) || it in _collapsedFolderIds.value }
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

internal fun ConversationListViewModel.isOrderConflict(err: Throwable): Boolean {
    val status = (err as? com.antigravity.mobile.data.service.HttpStatusException)?.statusCode
    return status == 409 || err.message?.contains("HTTP 409") == true
}

internal fun ConversationListViewModel.recordOrderSnapshotMetadata(remote: com.antigravity.mobile.data.model.ConversationOrderPrefs) {
    if (remote.rev > gatewayOrderRev) gatewayOrderRev = remote.rev
    if (remote.updatedAtMs > lastRemoteOrderUpdatedAtMs) lastRemoteOrderUpdatedAtMs = remote.updatedAtMs
}

internal fun ConversationListViewModel.pushConversationOrderPatch(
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

internal fun isLocalOnlySectionId(folderId: String): Boolean =
    folderId == WorkbenchGroupingEngine.PINNED_CONVERSATIONS_SECTION_ID

internal fun ConversationListViewModel.pushFolderCollapseState(knownFolderIds: Set<String> = emptySet()) {
    val collapsed = _collapsedFolderIds.value.filterNot { isLocalOnlySectionId(it) }.toSet()
    val allKnown = LinkedHashSet<String>()
    _allWorkspaceSections.value.forEach { if (!isLocalOnlySectionId(it.folderId)) allKnown.add(it.folderId) }
    _workspaceSections.value.forEach { if (!isLocalOnlySectionId(it.folderId)) allKnown.add(it.folderId) }
    allKnown.addAll(gatewayExpandedFolderIds.filterNot { isLocalOnlySectionId(it) })
    allKnown.addAll(gatewayCollapsedFolderIds.filterNot { isLocalOnlySectionId(it) })
    allKnown.addAll(knownFolderIds.filterNot { isLocalOnlySectionId(it) })
    allKnown.addAll(collapsed)
    val collapsedList = collapsed.sorted()
    val expandedList = allKnown.filterNot { it in collapsed }.sorted()
    gatewayCollapsedFolderIds = collapsedList
    gatewayExpandedFolderIds = expandedList
    pushConversationOrderPatch(
        expandedFolderIds = expandedList,
        collapsedFolderIds = collapsedList,
        onReapplyLocalDelta = {
            val localOnlyCollapsed = _collapsedFolderIds.value.filter { isLocalOnlySectionId(it) }.toSet()
            _collapsedFolderIds.value = collapsed + localOnlyCollapsed
            gatewayCollapsedFolderIds = collapsedList
            gatewayExpandedFolderIds = expandedList
            applyFilter()
        }
    )
}

internal fun ConversationListViewModel.applyRemoteConversationOrder(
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
        val remoteCollapsed = remote.collapsedFolderIds.map { it.trim() }.filter { it.isNotEmpty() && !isLocalOnlySectionId(it) }.toSet()
        val remoteExpanded = remote.expandedFolderIds.map { it.trim() }.filter { it.isNotEmpty() && !isLocalOnlySectionId(it) }.toSet()
        val localOnlyCollapsed = _collapsedFolderIds.value.filter { isLocalOnlySectionId(it) }.toSet()
        _collapsedFolderIds.value = (remoteCollapsed - remoteExpanded) + localOnlyCollapsed
    }
    if ("orderMode" !in excludingFields) {
        val mappedOrder = when (remote.orderMode.trim().lowercase()) {
            "creation", "manual", "created", "creation_time", "custom" -> PreferencesManager.SORT_ORDER_CREATED
            "last_prompt", "last_user_prompt", "lastprompt", "prompt" -> PreferencesManager.SORT_ORDER_LAST_PROMPT
            else -> PreferencesManager.SORT_ORDER_RECENT
        }
        if (prefs.conversationSortOrder != mappedOrder) {
            suppressOrderSyncPush = true
            prefs.conversationSortOrder = mappedOrder
            suppressOrderSyncPush = false
        }
    }
    reapplyCurrentSortOrder()
}

internal fun ConversationListViewModel.moveConversationInManualOrderImpl(folderKey: String, conversationId: String, delta: Int) {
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

internal fun ConversationListViewModel.selectStatusFilterImpl(filter: StatusQuickFilter) {
    if (_selectedStatusFilter.value == filter) return
    _selectedStatusFilter.value = filter
    applyFilter()
}

internal fun ConversationListViewModel.clearStatusFilterImpl() {
    selectStatusFilter(StatusQuickFilter.ALL)
}

internal fun ConversationListViewModel.isFolderCollapsedImpl(folderId: String): Boolean = _collapsedFolderIds.value.contains(folderId)

internal fun ConversationListViewModel.toggleFolderCollapseImpl(folderId: String) {
    val cur = _collapsedFolderIds.value
    _collapsedFolderIds.value = if (folderId in cur) cur - folderId else cur + folderId
    applyFilter()
    if (!isLocalOnlySectionId(folderId)) {
        pushFolderCollapseState(setOf(folderId))
    }
}

internal fun ConversationListViewModel.expandFolderIfCollapsedImpl(folderId: String) {
    if (_collapsedFolderIds.value.contains(folderId)) {
        _collapsedFolderIds.value = _collapsedFolderIds.value - folderId
        applyFilter()
        if (!isLocalOnlySectionId(folderId)) {
            pushFolderCollapseState(setOf(folderId))
        }
    }
}

internal fun ConversationListViewModel.areAllFoldersCollapsedImpl(sections: List<WorkspaceSection>): Boolean {
    if (sections.isEmpty()) return false
    return sections.all { it.isCollapsed }
}

internal fun ConversationListViewModel.toggleAllFoldersCollapseImpl(sections: List<WorkspaceSection>) {
    if (sections.isEmpty()) return
    val allCollapsed = areAllFoldersCollapsed(sections)
    val ids = sections.mapTo(HashSet(sections.size)) { it.folderId }
    _collapsedFolderIds.value = if (allCollapsed) {
        _collapsedFolderIds.value - ids
    } else {
        _collapsedFolderIds.value + ids
    }
    applyFilter()
    val syncIds = ids.filterNotTo(HashSet()) { isLocalOnlySectionId(it) }
    if (syncIds.isNotEmpty()) {
        pushFolderCollapseState(syncIds)
    }
}

internal fun ConversationListViewModel.toggleFolderOverflowImpl(
    folderId: String,
    isArchivedScope: Boolean = _selectedWorkspaceFilter.value == WorkspaceFilter.Archived
) {
    val key = WorkbenchGroupingEngine.overflowFolderKey(folderId, isArchivedScope)
    val cur = _expandedOverflowFolderKeys.value
    _expandedOverflowFolderKeys.value = if (key in cur) cur - key else cur + key
    applyFilter()
}

internal fun ConversationListViewModel.togglePinFolderImpl(folderId: String) {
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

internal fun ConversationListViewModel.canMoveFolderImpl(folderId: String, down: Boolean, sections: List<WorkspaceSection>): Boolean {
    val target = sections.firstOrNull { it.folderId == folderId } ?: return false
    if (!target.supportsProjectActions) return false
    val peers = sections.filter { it.supportsProjectActions && it.isPinned == target.isPinned }
    val idx = peers.indexOfFirst { it.folderId == folderId }
    if (idx < 0) return false
    return (idx + if (down) 1 else -1) in peers.indices
}

internal fun ConversationListViewModel.moveFolderImpl(folderId: String, down: Boolean, sections: List<WorkspaceSection>) {
    val target = sections.firstOrNull { it.folderId == folderId } ?: return
    if (!target.supportsProjectActions) return
    val peers = sections.filter { it.supportsProjectActions && it.isPinned == target.isPinned }.map { it.folderId }
    val from = peers.indexOf(folderId)
    val neighbor = from + if (down) 1 else -1
    if (from < 0 || neighbor !in peers.indices) return
    val reordered = peers.toMutableList()
    val moved = reordered.removeAt(from)
    reordered.add(neighbor, moved)
    if (reordered == peers) return
    if (prefs.sortProjectFoldersByRecentActivity) {
        prefs.sortProjectFoldersByRecentActivity = false
    }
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

internal fun ConversationListViewModel.moveFolderRelativeImpl(
    sourceFolderId: String,
    targetFolderId: String,
    after: Boolean,
    sections: List<WorkspaceSection>
): Boolean {
    if (sourceFolderId == targetFolderId) return false
    val source = sections.firstOrNull { it.folderId == sourceFolderId } ?: return false
    val target = sections.firstOrNull { it.folderId == targetFolderId } ?: return false
    if (!source.supportsProjectActions || !target.supportsProjectActions) return false
    if (source.isPinned != target.isPinned) return false
    val peers = sections.filter { it.supportsProjectActions && it.isPinned == target.isPinned }.map { it.folderId }
    val from = peers.indexOf(sourceFolderId)
    val anchor = peers.indexOf(targetFolderId)
    if (from < 0 || anchor < 0) return false
    val reordered = moveListItem(peers, from, anchor + if (after) 1 else 0)
    if (reordered == peers) return false
    if (prefs.sortProjectFoldersByRecentActivity) {
        prefs.sortProjectFoldersByRecentActivity = false
    }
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

internal fun ConversationListViewModel.resetCustomFolderOrderImpl() {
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

internal fun ConversationListViewModel.anchorAndRegisterVisibleFolders(items: List<ConversationItem>) {
    if (items.isEmpty()) return
    // Never anchor Demo Mode workspaces or auto-re-anchor when custom folder order is off;
    // otherwise switching Desktop/Web back to automatic sort would lose its unanchored state.
    if (prefs.isDemoMode || com.antigravity.mobile.data.service.DemoGateway.isEnabled) return
    if (!gatewayFolderOrderAnchored) return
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
    if (missing.isNotEmpty()) {
        gatewayCustomFolderOrder = missing + gatewayCustomFolderOrder
    }
}

internal fun ConversationListViewModel.reorderablePeersOf(item: ConversationItem): List<ConversationItem> {
    val visible = (uiState.value as? ConversationListUiState.Success)?.conversations.orEmpty()
    return groupConversationsWithBranches(visible)
        .map { it.root }
        .filter { !it.isDraft && !it.isArchived && it.isPinned == item.isPinned && (item.isPinned || it.manualFolderId == item.manualFolderId) }
}

internal fun ConversationListViewModel.canMoveConversationInFolderImpl(item: ConversationItem, down: Boolean): Boolean {
    if (item.isDraft || item.isSideQuestion || item.isArchived) return false
    if (_selectedStatusFilter.value != StatusQuickFilter.ALL || _searchQuery.value.isNotBlank()) return false
    if (_selectedWorkspaceFilter.value == WorkspaceFilter.Archived || _selectedWorkspaceFilter.value == WorkspaceFilter.Starred) return false
    val peers = reorderablePeersOf(item)
    val idx = peers.indexOfFirst { it.id == item.id }
    if (idx < 0) return false
    return (idx + if (down) 1 else -1) in peers.indices
}

internal fun ConversationListViewModel.moveConversationInFolderImpl(item: ConversationItem, down: Boolean): Boolean {
    val peers = reorderablePeersOf(item)
    val idx = peers.indexOfFirst { it.id == item.id }
    val neighborIdx = idx + if (down) 1 else -1
    if (idx < 0 || neighborIdx !in peers.indices) return false
    return moveConversationRelative(item.id, peers[neighborIdx].id, after = down)
}

internal fun ConversationListViewModel.moveConversationRelativeImpl(sourceId: String, targetId: String, after: Boolean): Boolean {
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

internal fun ConversationListViewModel.resetManualOrderForFolderImpl(folderId: String) {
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

internal fun ConversationListViewModel.resolveProjectForSectionImpl(section: WorkspaceSection): ProjectItem {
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

internal fun ConversationListViewModel.moveListItem(source: List<String>, fromIndex: Int, rawDestIndex: Int): List<String> {
    val list = source.toMutableList()
    val item = list.removeAt(fromIndex)
    val insertIndex = (if (fromIndex < rawDestIndex) rawDestIndex - 1 else rawDestIndex)
        .coerceIn(0, list.size)
    list.add(insertIndex, item)
    return list
}

internal fun ConversationListViewModel.toggleWorkspaceFilterImpl(item: ConversationItem) {
    val target = if (item.isPureChat) WorkspaceFilter.Chat else WorkspaceFilter.Workspace(item.workspaceName)
    _selectedWorkspaceFilter.value = if (_selectedWorkspaceFilter.value == target) null else target
    applyFilter()
    if (_searchQuery.value.isNotBlank()) {
        searchContent(_searchQuery.value.trim())
    }
}

internal fun ConversationListViewModel.loadArchivedConversationsPageImpl(reset: Boolean = false, queryOverride: String? = null) {
    if (!prefs.isPaired()) return
    // Legacy gateways (<= v1.3.2) do not support X-Exclude-Archived or /gateway/conversations/archived;
    // archived chats are already present locally in rawConversations.
    if (serverArchivedCount == null) {
        _archivedHasMore.value = false
        _isLoadingArchivedPage.value = false
        return
    }
    val query = (queryOverride ?: _searchQuery.value).trim()
    val sortParam = when (prefs.conversationSortOrder) {
        PreferencesManager.SORT_ORDER_CREATED -> "created"
        PreferencesManager.SORT_ORDER_LAST_PROMPT -> "last_prompt"
        else -> "activity"
    }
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
                    val livePageItems = page.items.filterNot { deletedCascadeIds.contains(it.id) }
                    val filteredOutCount = page.items.size - livePageItems.size
                    archivedPageItems = if (shouldReset) livePageItems else (archivedPageItems + livePageItems).distinctBy { it.id }
                    _archivedConversations.value = archivedPageItems
                    archivedNextOffset = page.nextOffset
                    _archivedHasMore.value = page.hasMore
                    _archivedCompletedQuery.value = query
                    _usesServerArchivedPagination.value = true
                    if (query.isEmpty()) {
                        val adjustedTotal = maxOf(archivedPageItems.size, page.total - filteredOutCount)
                        serverArchivedCount = adjustedTotal
                        _archivedCount.value = adjustedTotal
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

internal fun ConversationListViewModel.selectWorkspaceFilterImpl(filter: WorkspaceFilter) {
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

internal fun ConversationListViewModel.clearWorkspaceFilterImpl() {
    if (_selectedWorkspaceFilter.value == null) return
    _selectedWorkspaceFilter.value = null
    applyFilter()
    if (_searchQuery.value.isNotBlank()) {
        searchContent(_searchQuery.value.trim())
    }
}

internal fun ConversationListViewModel.resolveProjectForFilterImpl(filter: WorkspaceFilter): ProjectItem? {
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

internal fun ConversationListViewModel.updateWorkspaceFilterStats(source: List<ConversationItem>) {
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
internal fun ConversationListViewModel.searchContent(query: String) {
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

internal fun ConversationListViewModel.updateWorkbenchDerivedState(
    scoped: List<ConversationItem>,
    filtered: List<ConversationItem>
) {
    val activeFilter = _selectedWorkspaceFilter.value
    val query = _searchQuery.value.trim()
    val hasLocalDraft: (String) -> Boolean = { id -> prefs.hasDraft(id) }
    val counts = WorkbenchGroupingEngine.computeStatusFilterCounts(scoped, hasLocalDraft)
    _statusFilterCounts.value = counts

    val groupBy = prefs.conversationGroupBy
    val sortProjectsByRecent = prefs.sortProjectFoldersByRecentActivity
    val grouped = activeFilter == null && groupBy != com.antigravity.mobile.data.service.ConversationGroupBy.NONE && query.isEmpty()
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
            pinnedConversationOrder = gatewayPinnedConvOrder,
            groupBy = groupBy,
            sortProjectFoldersByRecentActivity = sortProjectsByRecent,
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
                pinnedConversationOrder = gatewayPinnedConvOrder,
                groupBy = groupBy,
                sortProjectFoldersByRecentActivity = sortProjectsByRecent,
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
        _allWorkspaceSections.value = if (groupBy != com.antigravity.mobile.data.service.ConversationGroupBy.NONE && scoped.isNotEmpty() && !isArchivedScope) {
            WorkbenchGroupingEngine.buildWorkspaceSections(
                items = arrangeBranchTree(rawConversations.filter { !it.isArchived }),
                sortOrder = prefs.conversationSortOrder,
                pinnedFolderIds = pinnedSet,
                customFolderOrder = gatewayCustomFolderOrder,
                collapsedFolderIds = collapsedSet,
                expandedOverflowFolderKeys = expandedOverflowSet,
                manualConversationRanks = gatewayCustomConvOrder,
                pinnedConversationOrder = gatewayPinnedConvOrder,
                groupBy = groupBy,
                sortProjectFoldersByRecentActivity = sortProjectsByRecent,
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

internal fun ConversationListViewModel.applyFilter() {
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
