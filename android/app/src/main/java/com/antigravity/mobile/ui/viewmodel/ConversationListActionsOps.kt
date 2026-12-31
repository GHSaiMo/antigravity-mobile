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
import com.antigravity.mobile.data.service.ConversationBatchReadPolicy
import com.antigravity.mobile.data.service.ConversationEventsClient
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.SummariesDeltaEvent
import com.antigravity.mobile.data.service.fetchConversationOrder
import com.antigravity.mobile.data.service.markConversationsAsRead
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

internal fun ConversationListViewModel.upsertConversationImpl(item: ConversationItem) {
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

internal fun ConversationListViewModel.createLocalDraftSessionImpl(
    project: ProjectItem,
    draftText: String = "",
    draftSlashCommands: List<com.antigravity.mobile.data.model.SlashCommandOption> = emptyList()
): LocalDraftSession {
    return prefs.createLocalDraftSession(project, draftText, draftSlashCommands)
}

internal fun ConversationListViewModel.notifySessionFocusImpl(cascadeId: String) {
    if (cascadeId.startsWith("local_draft_")) return
    apiClient.notifySessionFocus(cascadeId)
}

internal fun ConversationListViewModel.markConversationAsReadImpl(cascadeId: String) {
    if (cascadeId.startsWith("local_draft_")) return
    val target = rawConversations.find { it.id == cascadeId }
    if (target?.isSideQuestion == true) {
        if (target.isUnread) {
            rawConversations = rawConversations.map { item ->
                if (item.id == cascadeId) item.copy(isUnread = false) else item
            }
            persistConversationsToCache(rawConversations)
            applyFilter()
        }
        return
    }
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

internal fun ConversationListViewModel.currentScopedConversations(): List<ConversationItem> {
    val activeFilter = _selectedWorkspaceFilter.value
    return when {
        activeFilter == null -> rawConversations.filter { !it.isArchived }
        activeFilter == WorkspaceFilter.Archived && serverArchivedCount != null -> archivedPageItems
        else -> rawConversations.filter { activeFilter.matches(it) }
    }
}

internal fun ConversationListViewModel.markablePendingUnreadConversationsImpl(
    items: List<ConversationItem>
): List<ConversationItem> = items.filter { ConversationBatchReadPolicy.isMarkableUnread(it) }

internal suspend fun ConversationListViewModel.markAllPendingUnreadAsReadImpl(
    items: List<ConversationItem>
): Int {
    if (_isMarkingAllRead.value) return 0
    val targets = markablePendingUnreadConversationsImpl(items)
    if (targets.isEmpty()) return 0

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _isMarkingAllRead.value = true
    try {
        val nowMs = System.currentTimeMillis()
        val deletedSnapshot = HashSet<String>(deletedCascadeIds.size + 4).apply {
            addAll(deletedCascadeIds)
            for (item in targets) {
                if (prefs.isDeletedConversation(item.id)) {
                    add(item.id)
                }
            }
        }
        val chunks = ConversationBatchReadPolicy.makeBatchPlan(
            items = targets,
            nowMs = nowMs,
            deletedIds = deletedSnapshot
        )
        if (chunks.isEmpty()) return 0

        val targetById = targets.associateBy { it.id }
        val targetIdSet = HashSet<String>(targets.size)
        for (chunk in chunks) {
            val chunkIsoMs = ConversationItem.parseIsoDate(chunk.viewDateIso)
            for (cid in chunk.cascadeIds) {
                targetIdSet.add(cid)
                val item = targetById[cid]
                val localViewMs = if (item != null) {
                    ConversationBatchReadPolicy.effectiveViewTimeMs(item, nowMs)
                } else if (chunkIsoMs > 0L) {
                    chunkIsoMs
                } else {
                    nowMs
                }
                prefs.setLastViewTime(cid, localViewMs)
            }
        }

        // Batch optimistic update in a single write so Compose refreshes once.
        var changed = false
        val updated = rawConversations.map { item ->
            if (item.id in targetIdSet && item.isUnread) {
                changed = true
                item.copy(isUnread = false)
            } else {
                item
            }
        }
        if (changed) {
            rawConversations = updated
            persistConversationsToCache(rawConversations)
            applyFilter()
        }
        for (cid in targetIdSet) {
            liveActivityManager?.dismissAlert(cid)
        }
        liveActivityManager?.syncWithConversations(rawConversations)

        if (!prefs.isPaired() && !prefs.isDemoMode && !DemoGateway.isEnabled) {
            return 0
        }

        var failedCount = 0
        for (chunk in chunks) {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                return 0
            }
            val res = apiClient.markConversationsAsRead(
                cascadeIds = chunk.cascadeIds,
                viewDateIso = chunk.viewDateIso
            )
            if (res.isFailure) {
                failedCount += chunk.cascadeIds.size
            }
        }
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
            return 0
        }
        conversationsListETag = null
        return failedCount
    } finally {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
            _isMarkingAllRead.value = false
        }
    }
}

internal fun ConversationListViewModel.setConversationUnreadImpl(cascadeId: String, unread: Boolean) {
    if (cascadeId.startsWith("local_draft_")) return
    val target = rawConversations.find { it.id == cascadeId }
    if (target?.isSideQuestion == true) return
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

private fun ConversationListViewModel.pruneArchivedStateForDeletedConversation(cascadeId: String) {
    val wasInArchivedPage = archivedPageItems.any { it.id == cascadeId }
    val wasArchivedInRaw = rawConversations.any { it.id == cascadeId && it.isArchived }
    if (!wasInArchivedPage && !wasArchivedInRaw) return
    if (wasInArchivedPage) {
        archivedPageItems = archivedPageItems.filterNot { it.id == cascadeId }
        _archivedConversations.value = archivedPageItems
    }
    serverArchivedCount?.let { cnt ->
        val nextCnt = maxOf(0, cnt - 1)
        serverArchivedCount = nextCnt
        _archivedCount.value = nextCnt
    }
    if (_selectedWorkspaceFilter.value == WorkspaceFilter.Archived &&
        archivedPageItems.isEmpty() &&
        rawConversations.none { !it.isSubagent && it.isArchived && it.id != cascadeId }
    ) {
        _selectedWorkspaceFilter.value = null
    }
}

internal fun ConversationListViewModel.deleteCascadeImpactImpl(cascadeId: String): ConversationDeleteCascadeImpact {
    return computeConversationDeleteCascadeImpactForItems(cascadeId, rawConversations)
}

internal fun ConversationListViewModel.deleteConversationImpl(cascadeId: String) {
    if (cascadeId.startsWith("local_draft_")) {
        onConversationDeletedFromList?.invoke(cascadeId)
        clearReturnedConversation(cascadeId)
        liveActivityManager?.cancelActivity(cascadeId)
        deletedCascadeIds.add(cascadeId)
        prefs.recordDeletedConversation(cascadeId)
        cacheManager?.deleteSession(cascadeId)
        draftSyncManager?.deleteDraftRemotely(cascadeId, reason = "deleted", force = true)
        prefs.deleteLocalDraftSession(cascadeId)
        rawConversations = rawConversations.filter { it.id != cascadeId }
        persistConversationsToCache(rawConversations)
        applyFilter()
        return
    }
    val descendantIds = deleteCascadeImpactImpl(cascadeId).descendantIds
    val removedIds = buildList(1 + descendantIds.size) {
        add(cascadeId)
        addAll(descendantIds)
    }
    val removedSet = removedIds.toSet()
    for (id in removedIds) {
        onConversationDeletedFromList?.invoke(id)
        clearReturnedConversation(id)
        liveActivityManager?.cancelActivity(id)
        deletedCascadeIds.add(id)
        prefs.recordDeletedConversation(id)
        cacheManager?.deleteSession(id)
    }
    pruneArchivedStateForDeletedConversation(cascadeId)
    rawConversations = rawConversations.filter { it.id !in removedSet }
    persistConversationsToCache(rawConversations)
    applyFilter()

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        apiClient.deleteConversation(cascadeId).onSuccess {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                loadConversations()
            }
        }
    }
}

internal fun ConversationListViewModel.isConversationDeletedImpl(cascadeId: String): Boolean {
    return cascadeId.isNotBlank() && deletedCascadeIds.contains(cascadeId)
}

internal fun ConversationListViewModel.removeConversationLocallyImpl(cascadeId: String) {
    if (cascadeId.isBlank()) return
    clearReturnedConversation(cascadeId)
    liveActivityManager?.cancelActivity(cascadeId)
    deletedCascadeIds.add(cascadeId)
    prefs.recordDeletedConversation(cascadeId)
    cacheManager?.deleteSession(cascadeId)
    pruneArchivedStateForDeletedConversation(cascadeId)
    rawConversations = rawConversations.filter { it.id != cascadeId }
    persistConversationsToCache(rawConversations)
    applyFilter()
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
            loadConversations()
        }
    }
}

internal fun ConversationListViewModel.togglePinConversationImpl(cascadeId: String) {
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

internal fun ConversationListViewModel.toggleMuteConversationImpl(cascadeId: String) {
    val current = rawConversations.find { it.id == cascadeId } ?: return
    if (current.isDraft || current.isSideQuestion) return
    val willMute = !current.isMuted
    rawConversations = rawConversations.map { item ->
        if (item.id == cascadeId) item.copy(isMuted = willMute) else item
    }
    persistConversationsToCache(rawConversations)
    applyFilter()

    if (!prefs.isPaired()) return
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        apiClient.setCascadeMuted(cascadeId, willMute).onFailure {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
            rawConversations = rawConversations.map { item ->
                if (item.id == cascadeId) item.copy(isMuted = !willMute) else item
            }
            persistConversationsToCache(rawConversations)
            applyFilter()
        }
    }
}

internal fun ConversationListViewModel.toggleStarConversationImpl(cascadeId: String) {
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

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        apiClient.setCascadeStarred(cascadeId, willStar).onFailure {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
            rawConversations = rawConversations.map { item ->
                if (item.id == cascadeId) item.copy(isStarred = !willStar) else item
            }
            persistConversationsToCache(rawConversations)
            applyFilter()
        }
    }
}

internal fun ConversationListViewModel.toggleArchiveConversationImpl(cascadeId: String) {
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

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        apiClient.setConversationArchived(cascadeId, willArchive).onFailure {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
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

internal fun ConversationListViewModel.renameConversationImpl(cascadeId: String, newTitle: String) {
    val trimmed = newTitle.trim()
    if (trimmed.isBlank()) return

    val originalItem = rawConversations.find { it.id == cascadeId }
    if (originalItem?.isDraft == true || originalItem?.isSideQuestion == true) return
    val originalTitle = originalItem?.title ?: ""
    if (trimmed == originalTitle) return

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    // 1. Optimistic UI and local cache update (off Main thread)
    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
            cacheManager?.updateSessionTitle(cascadeId, trimmed)
        }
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
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                loadConversations()
            }
        }.onFailure { err ->
            Log.e("ConvListVM", "Failed to rename conversation $cascadeId: ${err.message}")
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
            if (originalItem != null) {
                viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                        cacheManager?.updateSessionTitle(cascadeId, originalTitle)
                    }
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

internal fun ConversationListViewModel.updateProjectAliasImpl(project: ProjectItem, newAlias: String) {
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

internal fun ConversationListViewModel.loadArchivedProjectsImpl() {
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

internal fun ConversationListViewModel.setProjectArchivedImpl(projectId: String, archived: Boolean, onResult: ((Boolean) -> Unit)? = null) {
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

internal fun ConversationListViewModel.moveConversationToProjectImpl(item: ConversationItem, targetProjectId: String, onResult: ((Boolean) -> Unit)? = null) {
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

internal fun ConversationListViewModel.refreshModelCatalogIfNeededImpl(force: Boolean = false) {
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

internal fun ConversationListViewModel.saveFavoriteModelsImpl(favorite1: String, favorite2: String) {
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

internal fun ConversationListViewModel.saveOrchestratorExecutorModelImpl(modelId: String) {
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

internal suspend fun ConversationListViewModel.loadModelCatalogImpl(force: Boolean = false): Result<com.antigravity.mobile.data.model.ModelsResponse> {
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

internal fun ConversationListViewModel.onSearchQueryChangedImpl(query: String) {
    if (_searchQuery.value != query) {
        _searchCollapsedBranchParentIds.value = emptySet()
    }
    _searchQuery.value = query
    applyFilter()
    searchContent(query.trim())
}

internal fun ConversationListViewModel.toggleBranchGroupImpl(parentId: String, hasAction: Boolean) {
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

internal fun ConversationListViewModel.unpairActiveGatewayImpl(onAllRemoved: () -> Unit = {}) {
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
        quotaStateApplySeq = 0L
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
        quotaStateApplySeq = 0L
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

internal fun ConversationListViewModel.unpairImpl(onComplete: () -> Unit = {}) {
    val client = apiClient
    // Snapshot endpoint/credentials BEFORE prefs.clear() wipes them synchronously below,
    // and dispatch on bounded appScope so the server-side unpair survives ViewModel teardown.
    val store = com.antigravity.mobile.data.service.GatewayProfileStore.sharedOrNull()
    val unpairCtx = store?.activeProfileId?.let { store.requestContext(it) }
    val snapBaseUrl = client.currentBaseUrl?.trim()?.trimEnd('/')
    val snapToken = prefs.deviceToken
    com.antigravity.mobile.MultigravityApplication.appScope.launch {
        try {
            withTimeoutOrNull(3000) {
                if (unpairCtx != null) {
                    client.unpairContext(unpairCtx)
                } else {
                    client.unpair(baseUrlOverride = snapBaseUrl, tokenOverride = snapToken)
                }
            }
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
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
    quotaStateApplySeq = 0L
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

internal fun ConversationListViewModel.smartProbeAndReloadImpl() {
    viewModelScope.launch {
        connectionManager?.probeEndpoints(prefs)
        loadConversations()
    }
}

internal suspend fun ConversationListViewModel.runLinkProbeImpl(): List<com.antigravity.mobile.data.service.DiagnosticHopResult> {
    return apiClient.runLinkDiagnosticProbe()
}

internal suspend fun ConversationListViewModel.probeUpstreamLaunchCapabilityImpl(): com.antigravity.mobile.data.service.UpstreamLaunchCapability {
    return apiClient.probeUpstreamLaunchCapability()
}

internal suspend fun ConversationListViewModel.launchUpstreamAndWaitImpl(
    targetHint: String?,
    onStatusUpdate: (String) -> Unit
): com.antigravity.mobile.data.service.UpstreamLaunchOutcome {
    return apiClient.launchUpstreamAndWait(targetHint, onStatusUpdate)
}

internal suspend fun ConversationListViewModel.copyFieldDiagnosticLogsImpl(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogCopyResult {
    return com.antigravity.mobile.data.service.DiagnosticLogStore.copyFieldLogsToClipboard(
        context = context,
        prefs = prefs,
        connectionManager = connectionManager,
        apiClient = apiClient
    )
}

internal suspend fun ConversationListViewModel.exportFieldDiagnosticMarkdownImpl(context: android.content.Context): com.antigravity.mobile.data.service.FieldLogExportResult {
    return com.antigravity.mobile.data.service.DiagnosticLogStore.exportFieldDiagnosticMarkdownFile(
        context = context,
        prefs = prefs,
        connectionManager = connectionManager,
        apiClient = apiClient
    )
}
