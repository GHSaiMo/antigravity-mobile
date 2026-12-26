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

internal suspend fun ConversationListViewModel.probeAndDetectRouteChange(failedBaseUrl: String?): Boolean {
    val cm = connectionManager ?: return false
    val elected = cm.probeEndpoints(prefs) ?: return false
    return !ConnectionManager.isSameEndpoint(elected, failedBaseUrl)
}

internal fun ConversationListViewModel.reapplyCurrentSortOrderImpl() {
    if (rawConversations.isEmpty()) return
    rawConversations = sortConversations(rawConversations)
    markReorderedNow()
    persistConversationsToCache(rawConversations)
    applyFilter()
}

internal fun ConversationListViewModel.sortConversations(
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
internal fun ConversationListViewModel.arrangeBranchTree(items: List<ConversationItem>): List<ConversationItem> {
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

internal fun ConversationListViewModel.markReorderedNow() {
    lastReorderAtMs = android.os.SystemClock.elapsedRealtime()
    pendingReorderJob?.cancel()
    pendingReorderJob = null
}

internal fun ConversationListViewModel.applyReorderBuffer(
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

internal fun ConversationListViewModel.flushPendingReorder() {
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

internal fun ConversationListViewModel.reloadFromCacheImpl() {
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
                    .map { if (it.isSideQuestion && it.isUnread) it.copy(isUnread = false) else it }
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

internal fun ConversationListViewModel.reloadFromCacheAsyncImpl() {
    reloadCacheJob?.cancel()
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val needsDiskServerFallback = !rawConversations.any { !it.isDraft }
    reloadCacheJob = viewModelScope.launch {
        val (drafts, decodedFallback) = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                return@withContext emptyList<ConversationItem>() to emptyList<ConversationItem>()
            }
            prefs.purgeExpiredTombstones()
            val loadedDrafts = prefs.loadLocalDraftConversations()
            val fallbackItems = if (needsDiskServerFallback) {
                val cached = prefs.cachedConversationsJson
                if (!cached.isNullOrBlank()) {
                    try {
                        apiClient.json.decodeFromString<List<ConversationItem>>(cached)
                            .filter { !it.isDraft && !it.isSubagent && !prefs.isDeletedConversation(it.id) }
                            .map { if (it.isSideQuestion && it.isUnread) it.copy(isUnread = false) else it }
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
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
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

internal fun ConversationListViewModel.onDemoModeEnteredImpl() {
    loadConversations()
    loadQuotas()
    loadProjects()
    refreshModelCatalogIfNeeded(force = true)
    prewarmMcpAndSkillsCache()
    startAutoRefresh()
}

internal fun ConversationListViewModel.startAutoRefreshImpl() {
    if (!prefs.isPaired()) return
    if (pollJob?.isActive == true) return
    // Ensure no stale collector jobs survive if a prior pollJob exited without calling stopAutoRefresh().
    eventsJob?.cancel()
    summariesDeltaJob?.cancel()
    accountSwitchJob?.cancel()
    quotaChangedJob?.cancel()
    draftEventsJob?.cancel()
    draftsRefreshJob?.cancel()
    draftConnectJob?.cancel()
    uiPrefsEventsJob?.cancel()
    orderEventsJob?.cancel()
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
        eventsClient.accountSwitches.collect { ev ->
            rebaselineQuotaEpochIfRegressed(ev.epoch)
            schedulePostAccountSwitchReload(com.antigravity.mobile.data.model.GatewayRuntimeState.epoch)
        }
    }
    quotaChangedJob = viewModelScope.launch {
        eventsClient.quotaChanges.collect { ev ->
            rebaselineQuotaEpochIfRegressed(ev.epoch)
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
            if (!prefs.isPaired()) {
                stopAutoRefresh()
                break
            }
            refreshConversationsFromServer()
        }
    }
}

internal fun ConversationListViewModel.handleConditionalConversationsSuccess(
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
        if (rawConversations.isNotEmpty()) {
            liveActivityManager?.syncWithConversations(rawConversations)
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

internal fun ConversationListViewModel.applySummariesDelta(delta: SummariesDeltaEvent) {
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
internal fun ConversationListViewModel.scheduleActiveTasksAutoPrefetch(items: List<ConversationItem>) {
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
        if (activeTasksPrefetchJobs[item.id]?.isActive == true) return@filter false
        val isHot = item.status.needsAction || item.isWorking
        val sig = "${item.status.name}|${item.stepCount}|${item.lastModifiedTime.orEmpty()}|${item.isUnread}|${item.queuedCount}"
        val lastAt = lastActivePrefetchAtMs[item.id] ?: 0L
        val lastSig = lastActivePrefetchSig[item.id]
        val existingCached = cacheManager.getMemoryCachedSession(item.id)
        val isCacheKnownStale = existingCached != null && com.antigravity.mobile.ui.screen.isCachedSnapshotKnownStale(
            expectedStepCount = item.stepCount,
            cachedStepCount = existingCached.stepCount,
            expectedIsRunning = item.isWorking,
            cachedIsRunning = com.antigravity.mobile.data.service.LiveActivityStatusHelper.isStatusRunning(existingCached.status)
        )
        val cooldownMs = com.antigravity.mobile.ui.screen.effectiveActivePrefetchCooldownMs(
            isHot = isHot,
            isCacheKnownStale = isCacheKnownStale
        )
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
        if (activeTasksPrefetchJobs[item.id]?.isActive == true) continue
        val sig = "${item.status.name}|${item.stepCount}|${item.lastModifiedTime.orEmpty()}|${item.isUnread}|${item.queuedCount}"
        lateinit var job: kotlinx.coroutines.Job
        job = viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO, start = kotlinx.coroutines.CoroutineStart.LAZY) {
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
                activeTasksPrefetchJobs.remove(item.id, job)
            }
        }
        activeTasksPrefetchJobs[item.id] = job
        job.start()
    }
}

internal suspend fun ConversationListViewModel.refreshConversationsFromServer() {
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
    // Self-heal home quota bar if initial startup fetch failed or returned an empty transient snapshot.
    if (_quotaData.value?.hasDisplayableCurrentAccountQuota != true) {
        val reqApplySeq = quotaStateApplySeq
        apiClient.fetchCockpitQuotas().onSuccess {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                applyIncomingQuotaResponse(it, allowEpochReset = reqApplySeq >= quotaStateApplySeq)
            }
        }
    }
}

internal fun ConversationListViewModel.stopAutoRefreshImpl() {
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

internal fun ConversationListViewModel.resetForGatewaySwitchImpl() {
    stopAutoRefresh()
    gatewaySwitchJob?.cancel()
    gatewaySwitchJob = null
    quotaFetchJob?.cancel()
    quotaFetchJob = null
    conversationsFetchJob?.cancel()
    conversationsFetchJob = null
    reloadCacheJob?.cancel()
    reloadCacheJob = null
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
    quotaStateApplySeq = 0L
    _isRefreshingQuota.value = false
    _switchingAccountId.value = null
    _switchAccountError.value = null
    _tokenHistory.value = null
    com.antigravity.mobile.data.model.TokenHistoryCache.history.value = null
    _isLoadingTokenHistory.value = false
    _globalBackgroundTasks.value = emptyList()
    projectsFetchJob?.cancel()
    projectsFetchJob = null
    _projects.value = emptyList()
    _isLoadingProjects.value = false
    _projectsError.value = null
    isLoadingModelCatalog = false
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

internal fun ConversationListViewModel.decodeInitialConversationsOffMain(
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
            }.map { if (it.isSideQuestion && it.isUnread) it.copy(isUnread = false) else it }
        } catch (e: Exception) {
            Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
            emptyList()
        }
    } else {
        emptyList()
    }
    return sortConversations(drafts + serverItems, sortOrder = sortOrder)
}

internal fun ConversationListViewModel.decodeInitialProjectsOffMain(): List<ProjectItem> {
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

internal fun ConversationListViewModel.applyHydratedInitialConversations(sorted: List<ConversationItem>) {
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

internal fun ConversationListViewModel.decodeAndApplyInitialConversations(cachedJson: String): List<ConversationItem> {
    prefs.purgeExpiredTombstones()
    val drafts = prefs.loadLocalDraftConversations()
    val serverItems = try {
        val list = apiClient.json.decodeFromString<List<ConversationItem>>(cachedJson)
        list.filter { !it.isDraft && !it.isSubagent && !deletedCascadeIds.contains(it.id) && !prefs.isDeletedConversation(it.id) }
            .map { if (it.isSideQuestion && it.isUnread) it.copy(isUnread = false) else it }
    } catch (e: Exception) {
        Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
        emptyList()
    }
    val sorted = sortConversations(drafts + serverItems)
    applyHydratedInitialConversations(sorted)
    return sorted
}

internal fun ConversationListViewModel.readInitialConversationsFromDisk(): List<ConversationItem> {
    prefs.purgeExpiredTombstones()
    val drafts = prefs.loadLocalDraftConversations()
    val cached = prefs.cachedConversationsJson
    val serverItems = if (!cached.isNullOrBlank()) {
        try {
            val list = apiClient.json.decodeFromString<List<ConversationItem>>(cached)
            list.filter { !it.isDraft && !it.isSubagent && !prefs.isDeletedConversation(it.id) }
                .map { if (it.isSideQuestion && it.isUnread) it.copy(isUnread = false) else it }
        } catch (e: Exception) {
            Log.w("ConvListVM", "Failed to decode cached conversations: ${e.message}")
            emptyList()
        }
    } else {
        emptyList()
    }
    return sortConversations(drafts + serverItems)
}

internal fun ConversationListViewModel.persistConversationsToCache(list: List<ConversationItem>, immediate: Boolean = false) {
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
            com.antigravity.mobile.widget.WidgetUpdater.onConversationsSynced(prefs.appContext, nonDrafts)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Exception) {
            Log.w("ConvListVM", "Failed to cache conversations: ${e.message}")
        }
    }
}

internal fun ConversationListViewModel.flushPendingCacheWritesImpl() {
    val snapshot = pendingCacheSnapshot ?: return
    persistConversationsToCache(snapshot, immediate = true)
}

internal fun ConversationListViewModel.loadInitialProjects(): List<ProjectItem> {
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

internal fun ConversationListViewModel.mergeWithLocalConversations(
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
            isCloud = serverItem.isCloud || (local?.isCloud == true),
            remoteControlHost = serverItem.normalizedRemoteControlHost ?: local?.normalizedRemoteControlHost
        )
    }

    // Server list is authoritative for server conversations.
    // Any conversation deleted on computer is immediately removed.
    anchorAndRegisterVisibleFolders(enrichedServerItems)
    val sorted = sortConversations(drafts + enrichedServerItems)
    return applyReorderBuffer(sorted, forceReorder)
}

internal fun ConversationListViewModel.persistProjectsCacheOffMain(
    list: List<ProjectItem>,
    startEpoch: Long
) {
    if (list.isEmpty()) return
    viewModelScope.launch(Dispatchers.IO) {
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
        try {
            val encoded = apiClient.json.encodeToString(list)
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                prefs.cachedProjectsJson = encoded
            }
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (_: Exception) {}
    }
}

internal suspend fun ConversationListViewModel.loadInitialDataImpl(): Boolean {
    if (!prefs.isPaired()) return false
    var success = false
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    try {
        val convResult = apiClient.fetchConversationsConditional(ifNoneMatch = null)
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return false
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
        val initialQuotaApplySeq = quotaStateApplySeq
        apiClient.fetchCockpitQuotas().onSuccess {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                applyIncomingQuotaResponse(it, allowEpochReset = initialQuotaApplySeq >= quotaStateApplySeq)
            }
        }
        apiClient.fetchProjects().onSuccess { list ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                _projects.value = list
                _projectsError.value = null
                persistProjectsCacheOffMain(list, startEpoch)
            }
        }
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
            loadModelCatalog(force = false)
            prewarmMcpAndSkillsCache()
        }
    } catch (ce: kotlinx.coroutines.CancellationException) {
        throw ce
    } catch (e: Exception) {
        Log.w("ConvListVM", "loadInitialData failed: ${e.message}")
    }
    return success
}

internal fun ConversationListViewModel.prewarmMcpAndSkillsCache() {
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
        try {
            apiClient.fetchMcpServerStates().onSuccess {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    prefs.saveCachedMcpServers(it)
                }
            }
            apiClient.fetchAllSkills().onSuccess {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    prefs.saveCachedSkills(it)
                }
            }
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (_: Exception) {}
    }
}

internal fun ConversationListViewModel.refreshImpl(onComplete: (() -> Unit)? = null) {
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
                    val reqApplySeq = quotaStateApplySeq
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
                        applyIncomingQuotaResponse(it, allowEpochReset = reqApplySeq >= quotaStateApplySeq)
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
                        persistProjectsCacheOffMain(list, startEpoch)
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

internal fun ConversationListViewModel.loadConversationsImpl(force: Boolean = false) {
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
            if (_quotaData.value?.hasDisplayableCurrentAccountQuota != true) {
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

internal fun ConversationListViewModel.rebaselineQuotaEpochIfRegressed(incomingEpoch: Long) {
    if (incomingEpoch <= 0L) return
    val existing = _quotaData.value ?: return
    val existingEpoch = existing.accountEpoch ?: 0L
    if (existingEpoch > 0L && incomingEpoch < existingEpoch) {
        _quotaData.value = existing.copy(accountEpoch = incomingEpoch)
        quotaStateApplySeq++
    }
}

internal fun ConversationListViewModel.applyIncomingQuotaResponse(
    incoming: CockpitQuotaResponse,
    allowEpochReset: Boolean = false
): CockpitQuotaResponse {
    val previousEpoch = _quotaData.value?.accountEpoch
    val outcome = CockpitQuotaResponse.mergeIncoming(
        existing = _quotaData.value,
        incoming = incoming,
        allowEpochReset = allowEpochReset
    )
    if (outcome.accepted) {
        _quotaData.value = outcome.response
        if (!outcome.preservedExistingCurrentAccount || outcome.response.accountEpoch != previousEpoch) {
            quotaStateApplySeq++
        }
    }
    return outcome.response
}

internal fun ConversationListViewModel.loadQuotasImpl() {
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    quotaFetchJob?.cancel()
    quotaFetchJob = viewModelScope.launch {
        val attemptedBase = apiClient.currentBaseUrl
        val reqApplySeq = quotaStateApplySeq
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
            applyIncomingQuotaResponse(it, allowEpochReset = reqApplySeq >= quotaStateApplySeq)
        }
    }
}

internal fun ConversationListViewModel.schedulePostAccountSwitchReload(startEpoch: Long) {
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

internal fun ConversationListViewModel.refreshQuotasImpl(lazy: Boolean = false) {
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
            val reqApplySeq = quotaStateApplySeq
            val firstResult = apiClient.refreshCockpitQuotas(lazy = lazy)
            val result = if (firstResult.isFailure && probeAndDetectRouteChange(attemptedBase)) {
                apiClient.refreshCockpitQuotas(lazy = lazy)
            } else {
                firstResult
            }
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            val resp = result.getOrNull() ?: return@launch
            val applied = applyIncomingQuotaResponse(resp, allowEpochReset = reqApplySeq >= quotaStateApplySeq)

            // Only poll briefly when gateway explicitly indicates background backup refresh is still running.
            if (applied.refreshStatus == "in_flight") {
                val baseline = maxOf(initialUpdatedAt, applied.updatedAt)
                val deadline = System.currentTimeMillis() + if (lazy) 30_000L else 45_000L
                while (System.currentTimeMillis() < deadline) {
                    kotlinx.coroutines.delay(2_000L)
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                    val pollApplySeq = quotaStateApplySeq
                    val polled = apiClient.fetchCockpitQuotas().getOrNull() ?: continue
                    val mergedPolled = applyIncomingQuotaResponse(polled, allowEpochReset = pollApplySeq >= quotaStateApplySeq)
                    if (polled.updatedAt > baseline &&
                        (polled.hasDisplayableCurrentAccountQuota || !mergedPolled.hasDisplayableCurrentAccountQuota)
                    ) {
                        break
                    }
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

internal fun ConversationListViewModel.loadTokenHistoryImpl(force: Boolean = false) {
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

internal fun ConversationListViewModel.switchCockpitAccountImpl(accountId: String) {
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

internal suspend fun ConversationListViewModel.claimBankedQuotaResetImpl(
    resetId: String,
    requestId: String
): Result<CockpitQuotaResponse> {
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val reqApplySeq = quotaStateApplySeq
    val result = apiClient.claimBankedQuotaReset(resetId, requestId)
    return result.map { updated ->
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
            val applied = applyIncomingQuotaResponse(updated, allowEpochReset = reqApplySeq >= quotaStateApplySeq)
            viewModelScope.launch { loadModelCatalog(force = true) }
            applied
        } else {
            updated
        }
    }
}

internal fun ConversationListViewModel.loadProjectsImpl() {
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
    projectsFetchJob?.cancel()
    projectsFetchJob = viewModelScope.launch {
        try {
            val result = apiClient.fetchProjects()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            result.onSuccess { list ->
                _projects.value = list
                _projectsError.value = null
                persistProjectsCacheOffMain(list, startEpoch)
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
