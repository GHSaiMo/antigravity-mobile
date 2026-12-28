package com.antigravity.mobile.data.service

import android.os.Build
import android.util.Log
import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.data.model.DraftChangeEvent
import com.antigravity.mobile.data.model.DraftConflictState
import com.antigravity.mobile.data.model.DraftPutRequest
import com.antigravity.mobile.data.model.DraftSyncHelpers
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.LocalDraftSession
import com.antigravity.mobile.data.model.PersistedDraftImageMeta
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.RoamingDraft
import com.antigravity.mobile.data.model.RoamingDraftAttachment
import com.antigravity.mobile.data.model.RoamingDraftRichText
import com.antigravity.mobile.data.model.UploadState
import com.antigravity.mobile.data.model.UploadedAttachment
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

data class HydratedDraftImage(
    val bytes: ByteArray,
    val meta: PersistedDraftImageMeta
)

sealed interface RemoteDraftUpdate {
    data class Adopted(
        val scopeKey: String,
        val localCascadeId: String,
        val text: String,
        val images: List<HydratedDraftImage>,
        val files: List<AttachmentFile>
    ) : RemoteDraftUpdate

    data class Cleared(
        val scopeKey: String,
        val localCascadeId: String,
        val reason: String
    ) : RemoteDraftUpdate

    data class ImageUploaded(
        val localCascadeId: String,
        val sha256: String,
        val uploaded: UploadedAttachment
    ) : RemoteDraftUpdate
}

/**
 * Orchestrates cross-device Roaming Drafts synchronization against Gateway `/gateway/drafts`
 * and `/api/v1/attachments/{id}` with:
 * - Persistent `deviceId` (UUID) & `deviceLabel` (`Build.MODEL` / `"Android"`)
 * - Scope mapping (`conv:<cascadeId>`, `session:<session.id>`, `new:home`, remote `session:*` / `new:project:*`)
 * - 800ms coroutine debounce on text changes + immediate flush on switch/attachment/pause
 * - Eager draft image uploads & remote image thumbnail hydration (`?preview=thumb`)
 * - 4-Rule Conflict Resolution & Focus Protection (never clobbering focused dirty input/cursor)
 */
class DraftSyncManager(
    private val apiClient: ApiClient,
    private val prefs: PreferencesManager
) {
    companion object {
        private const val TAG = "DraftSyncManager"
        private const val TEXT_DEBOUNCE_MS = 800L
        private const val MAX_REMOVED_IDS = 64
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val stateLock = Any()
    private val pullMutex = Mutex()
    private val scopeMutexes = ConcurrentHashMap<String, Mutex>()
    private val debounceJobs = ConcurrentHashMap<String, Job>()
    private val dirtyScopes = ConcurrentHashMap.newKeySet<String>()
    private val localDirtyStartedAtMs = ConcurrentHashMap<String, Long>()
    private val shareProtectedScopes = ConcurrentHashMap.newKeySet<String>()
    @Volatile private var serverClockOffsetMs: Long = 0L
    @Volatile private var hasServerClockOffset: Boolean = false
    private val localIdToScopeKey = ConcurrentHashMap<String, String>()
    private val scopeKeyToLocalId = ConcurrentHashMap<String, String>()
    private val inFlightImageUploads = ConcurrentHashMap<String, Deferred<UploadedAttachment?>>()

    val deviceId: String
        get() = prefs.draftSyncDeviceId

    val deviceLabel: String =
        Build.MODEL?.trim()?.takeIf { it.isNotEmpty() } ?: "Android"

    private var globalRev: Long = 0L
    private val scopeRevs = HashMap<String, Long>()
    private val removedAttachmentIds = HashMap<String, MutableList<String>>()
    private val knownActiveServerScopes = HashSet<String>()
    private val richTextByScope = HashMap<String, RoamingDraftRichText>()
    private data class SubmittedDraftSnapshot(
        val textHash: String,
        val attachmentIds: Set<String>,
        val submittedAtMs: Long
    )

    private val undoRestoreGraceUntilByScope = ConcurrentHashMap<String, Long>()
    private val pendingForcePushCounts = ConcurrentHashMap<String, AtomicInteger>()
    private val postSendGuardUntilByScope = ConcurrentHashMap<String, Long>()
    private val lastSubmittedSnapshotByScope = ConcurrentHashMap<String, SubmittedDraftSnapshot>()
    private val serverSyncedTextHashByScope = ConcurrentHashMap<String, String>()
    private val serverSyncedAttIdsByScope = ConcurrentHashMap<String, Set<String>>()
    @Volatile var supportsCloudDraftSend: Boolean = false
        private set
    @Volatile var supportsBtwMediaAttachmentIds: Boolean = false
        private set

    data class CloudDraftSendDescriptor(val scopeKey: String, val rev: Long)

    suspend fun awaitInFlightImageUpload(sha256: String, timeoutMs: Long = 12_000L): String? {
        val clean = sha256.trim().lowercase()
        if (clean.isEmpty()) return null
        val key = "${GatewayRuntimeState.epoch}:$clean"
        val deferred = inFlightImageUploads[key] ?: return null
        return try {
            kotlinx.coroutines.withTimeoutOrNull(timeoutMs) { deferred.await() }
                ?.id?.trim()?.lowercase()?.takeIf { it.isNotEmpty() }
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {
            null
        }
    }

    fun evictStaleAttachmentIds(
        localId: String,
        staleIds: Set<String>,
        localShas: Set<String> = emptySet()
    ) {
        val normIds = staleIds.map { it.trim().lowercase() }.filter { it.isNotEmpty() }.toSet()
        val normShas = localShas.map { it.trim().lowercase() }.filter { it.isNotEmpty() }.toSet()
        if (localId.isNotBlank()) {
            scopeKeyFor(localId)?.let { sk ->
                serverSyncedTextHashByScope.remove(sk)
                serverSyncedAttIdsByScope.remove(sk)
            }
            val metas = prefs.loadDraftImageMetas(localId)
            if (metas.isNotEmpty()) {
                var changed = false
                val updated = metas.map { meta ->
                    val mid = meta.attachmentId?.trim()?.lowercase().orEmpty()
                    val msha = meta.sha256.trim().lowercase()
                    if ((mid.isNotEmpty() && normIds.contains(mid)) || (msha.isNotEmpty() && normShas.contains(msha))) {
                        changed = true
                        meta.copy(attachmentId = null, gatewayPath = "", isThumbOnly = false)
                    } else {
                        meta
                    }
                }
                if (changed) {
                    prefs.saveDraftImageMetas(localId, updated)
                }
            }
        }
    }

    fun resolveCloudDraftSend(
        scopeKey: String?,
        text: String,
        mediaAttachmentIds: List<String>,
        attachmentIds: List<String>,
        hasInlineImages: Boolean,
        allFilesUploaded: Boolean
    ): CloudDraftSendDescriptor? {
        if (!supportsCloudDraftSend || hasInlineImages || !allFilesUploaded) return null
        val sk = scopeKey?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        if (dirtyScopes.contains(sk) || debounceJobs.containsKey(sk) || _conflicts.value.containsKey(sk)) return null
        val rev = synchronized(stateLock) { scopeRevs[sk] ?: 0L }
        if (rev <= 0L) return null
        val syncedHash = serverSyncedTextHashByScope[sk] ?: return null
        val expectedHash = DraftSyncHelpers.textHash(text.trim())
        if (!syncedHash.equals(expectedHash, ignoreCase = true)) return null
        val syncedAtts = serverSyncedAttIdsByScope[sk] ?: return null
        val sendingAtts = buildSet {
            mediaAttachmentIds.map { it.trim().lowercase() }.filter { it.isNotEmpty() }.forEach { add(it) }
            attachmentIds.map { it.trim().lowercase() }.filter { it.isNotEmpty() }.forEach { add(it) }
        }
        if (syncedAtts != sendingAtts) return null
        return CloudDraftSendDescriptor(scopeKey = sk, rev = rev)
    }

    private fun recordSyncedServerDraftState(draft: RoamingDraft) {
        if (draft.deleted) {
            serverSyncedTextHashByScope.remove(draft.scopeKey)
            serverSyncedAttIdsByScope.remove(draft.scopeKey)
        } else {
            serverSyncedTextHashByScope[draft.scopeKey] = DraftSyncHelpers.textHash(draft.text.trim())
            serverSyncedAttIdsByScope[draft.scopeKey] = draft.attachments
                .map { it.attachmentId.trim().lowercase() }
                .filter { it.isNotEmpty() }
                .toSet()
        }
    }

    @Volatile private var activeLocalId: String? = null
    @Volatile private var activeScopeKey: String? = null
    @Volatile private var isComposerFocused: Boolean = false

    private val _conflicts = MutableStateFlow<Map<String, DraftConflictState>>(emptyMap())
    val conflicts: StateFlow<Map<String, DraftConflictState>> = _conflicts.asStateFlow()

    private val _draftRevision = MutableStateFlow(0L)
    val draftRevision: StateFlow<Long> = _draftRevision.asStateFlow()

    private val _activeDraftUpdates = MutableSharedFlow<RemoteDraftUpdate>(
        extraBufferCapacity = 32,
        onBufferOverflow = BufferOverflow.DROP_OLDEST
    )
    val activeDraftUpdates: SharedFlow<RemoteDraftUpdate> = _activeDraftUpdates.asSharedFlow()

    private val _draftListChanges = MutableSharedFlow<Unit>(
        extraBufferCapacity = 8,
        onBufferOverflow = BufferOverflow.DROP_OLDEST
    )
    val draftListChanges: SharedFlow<Unit> = _draftListChanges.asSharedFlow()

    init {
        reloadPersistedStateForActiveNamespace()
    }

    private fun mutexFor(scopeKey: String): Mutex =
        scopeMutexes.computeIfAbsent(scopeKey) { Mutex() }

    private fun reloadPersistedStateForActiveNamespace() {
        val persistedKnownScopes = prefs.loadDraftKnownActiveScopes()
        val persistedRichText = prefs.loadDraftRichTextByScope()
        localIdToScopeKey.clear()
        scopeKeyToLocalId.clear()
        prefs.getLocalDraftSessions().forEach { session ->
            val sk = DraftSyncHelpers.scopeKeyForLocalId(session.id, session.remoteScopeKey)
            if (sk != null) {
                localIdToScopeKey[session.id] = sk
                scopeKeyToLocalId[sk] = session.id
            }
        }
        synchronized(stateLock) {
            globalRev = prefs.draftSyncGlobalRev
            scopeRevs.clear()
            scopeRevs.putAll(prefs.loadDraftScopeRevs())
            removedAttachmentIds.clear()
            prefs.loadDraftRemovedAttachmentIds().forEach { (k, v) ->
                if (v.isNotEmpty()) {
                    removedAttachmentIds[k] = v.toMutableList()
                }
            }
            richTextByScope.clear()
            richTextByScope.putAll(persistedRichText)
            knownActiveServerScopes.clear()
            if (persistedKnownScopes != null) {
                knownActiveServerScopes.addAll(persistedKnownScopes)
            } else {
                // Upgrade migration: seed knownActiveServerScopes from previously synced scopes that have local content.
                for (sk in scopeRevs.keys) {
                    val lid = scopeKeyToLocalId[sk] ?: DraftSyncHelpers.localIdForScopeKey(sk)
                    if (lid != null && hasAnyLocalDraftContent(lid)) {
                        knownActiveServerScopes.add(sk)
                    }
                }
            }
        }
    }

    private fun hasAnyLocalDraftContent(localId: String): Boolean {
        if (prefs.getDraftText(localId).isNotBlank()) return true
        if (prefs.hasDraftImages(localId)) return true
        if (prefs.hasDraftFiles(localId)) return true
        if (localId.startsWith("local_draft_") && prefs.getLocalDraftSession(localId) != null) return true
        return false
    }

    private fun bumpDraftRevision() {
        _draftRevision.update { it + 1L }
    }

    private fun getGlobalRev(): Long = synchronized(stateLock) { globalRev }

    private fun advanceGlobalRev(rev: Long) {
        if (rev <= 0L) return
        val changed = synchronized(stateLock) {
            if (rev > globalRev) {
                globalRev = rev
                true
            } else {
                false
            }
        }
        if (changed) {
            prefs.draftSyncGlobalRev = rev
        }
    }

    private fun resetWatermarksForServerStoreReset() {
        synchronized(stateLock) {
            globalRev = 0L
            scopeRevs.clear()
        }
        prefs.draftSyncGlobalRev = 0L
        prefs.saveDraftScopeRevs(emptyMap())
    }

    private fun getKnownActiveServerScopes(): Set<String> = synchronized(stateLock) {
        knownActiveServerScopes.toSet()
    }

    private fun markScopeKnownActive(scopeKey: String) {
        val snapshot = synchronized(stateLock) {
            if (!knownActiveServerScopes.add(scopeKey)) return
            knownActiveServerScopes.toSet()
        }
        prefs.saveDraftKnownActiveScopes(snapshot)
    }

    private fun unmarkScopeKnownActive(scopeKey: String) {
        val snapshot = synchronized(stateLock) {
            if (!knownActiveServerScopes.remove(scopeKey)) return
            knownActiveServerScopes.toSet()
        }
        prefs.saveDraftKnownActiveScopes(snapshot)
    }

    private fun getScopeRichText(scopeKey: String): RoamingDraftRichText? = synchronized(stateLock) {
        richTextByScope[scopeKey]
    }

    private fun setScopeRichText(scopeKey: String, richText: RoamingDraftRichText?) {
        val snapshot = synchronized(stateLock) {
            val prev = richTextByScope[scopeKey]
            if (prev == richText) return
            if (richText == null) {
                richTextByScope.remove(scopeKey)
            } else {
                richTextByScope[scopeKey] = richText
            }
            HashMap(richTextByScope)
        }
        prefs.saveDraftRichTextByScope(snapshot)
    }

    fun getScopeRev(scopeKey: String): Long = synchronized(stateLock) {
        scopeRevs[scopeKey] ?: 0L
    }

    private fun setScopeRev(scopeKey: String, rev: Long) {
        val snapshot = synchronized(stateLock) {
            val prev = scopeRevs[scopeKey] ?: 0L
            if (rev < prev) return
            scopeRevs[scopeKey] = rev
            HashMap(scopeRevs)
        }
        prefs.saveDraftScopeRevs(snapshot)
    }

    private fun recordRemovedAttachmentLocked(scopeKey: String, attachmentId: String) {
        val clean = attachmentId.trim().lowercase()
        if (clean.isEmpty()) return
        val snapshot = synchronized(stateLock) {
            val list = removedAttachmentIds.getOrPut(scopeKey) { mutableListOf() }
            if (!list.contains(clean)) {
                list.add(clean)
                if (list.size > MAX_REMOVED_IDS) {
                    list.removeAt(0)
                }
            }
            removedAttachmentIds.mapValues { it.value.toList() }
        }
        prefs.saveDraftRemovedAttachmentIds(snapshot)
    }

    private fun getRemovedAttachmentIds(scopeKey: String): List<String> = synchronized(stateLock) {
        removedAttachmentIds[scopeKey]?.toList().orEmpty()
    }

    private fun clearRemovedAttachmentIds(scopeKey: String) {
        val snapshot = synchronized(stateLock) {
            if (removedAttachmentIds.remove(scopeKey) == null) return
            removedAttachmentIds.mapValues { it.value.toList() }
        }
        prefs.saveDraftRemovedAttachmentIds(snapshot)
    }

    private fun dismissConflict(scopeKey: String) {
        _conflicts.update { current ->
            if (!current.containsKey(scopeKey)) current else current - scopeKey
        }
    }

    private fun putConflict(conflict: DraftConflictState) {
        _conflicts.update { it + (conflict.scopeKey to conflict) }
    }

    fun scopeKeyFor(localId: String): String? {
        val id = localId.trim()
        if (id.isEmpty()) return null
        localIdToScopeKey[id]?.let { return it }
        val remoteHint = if (id.startsWith("local_draft_") || id.startsWith("draft_")) {
            prefs.getLocalDraftSession(id)?.remoteScopeKey
        } else {
            null
        }
        val resolved = DraftSyncHelpers.scopeKeyForLocalId(id, remoteHint) ?: return null
        localIdToScopeKey[id] = resolved
        scopeKeyToLocalId[resolved] = id
        return resolved
    }

    private fun resolveOrBindLocalId(scopeKey: String): String? {
        scopeKeyToLocalId[scopeKey]?.let { return it }
        // Check existing LocalDraftSessions with explicit matching remoteScopeKey
        prefs.getLocalDraftSessions().firstOrNull { it.remoteScopeKey == scopeKey }?.let { existing ->
            localIdToScopeKey[existing.id] = scopeKey
            scopeKeyToLocalId[scopeKey] = existing.id
            return existing.id
        }
        val mapped = DraftSyncHelpers.localIdForScopeKey(scopeKey) ?: return null
        localIdToScopeKey[mapped] = scopeKey
        scopeKeyToLocalId[scopeKey] = mapped
        return mapped
    }

    /**
     * Tracks the currently active ChatScreen composer scope and flushes the previous dirty scope
     * immediately on conversation switch.
     */
    fun setActiveComposer(localId: String?) {
        val prevLocal = activeLocalId
        val prevScope = activeScopeKey
        val nextClean = localId?.trim()?.takeIf { it.isNotEmpty() }
        val nextScope = nextClean?.let { scopeKeyFor(it) }

        if (prevLocal != null && prevScope != null && prevScope != nextScope) {
            if (dirtyScopes.contains(prevScope) || debounceJobs.containsKey(prevScope)) {
                flushScopeNow(prevLocal)
            }
        }
        activeLocalId = nextClean
        activeScopeKey = nextScope
        if (nextClean == null || prevScope != nextScope) {
            isComposerFocused = false
        }
    }

    fun setComposerFocused(focused: Boolean) {
        isComposerFocused = focused
    }

    private fun updateServerClockOffset(serverTimeMs: Long) {
        if (serverTimeMs <= 0L) return
        serverClockOffsetMs = serverTimeMs - System.currentTimeMillis()
        hasServerClockOffset = true
    }

    private fun recordDirtyStartIfNeeded(scopeKey: String, forceRefresh: Boolean = false) {
        if (forceRefresh || !dirtyScopes.contains(scopeKey) || !localDirtyStartedAtMs.containsKey(scopeKey)) {
            localDirtyStartedAtMs[scopeKey] = System.currentTimeMillis()
        }
    }

    private fun clearLocalDirtyTracking(scopeKey: String) {
        dirtyScopes.remove(scopeKey)
        localDirtyStartedAtMs.remove(scopeKey)
        shareProtectedScopes.remove(scopeKey)
    }

    private fun localAttachmentIdsFor(localId: String): Set<String> = buildSet {
        prefs.loadDraftImageMetas(localId)
            .mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
            .forEach { add(it) }
        prefs.loadDraftFiles(localId)
            .mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
            .forEach { add(it) }
    }

    private fun localMatchesFingerprint(
        localText: String,
        localAttIds: Set<String>,
        targetTextHash: String,
        targetAttIds: Set<String>
    ): Boolean {
        val trimmed = localText.trim()
        val allAttsInTarget = localAttIds.all { it in targetAttIds }
        if (trimmed.isNotEmpty()) {
            if (!allAttsInTarget) return false
            val normTarget = targetTextHash.trim().lowercase()
            if (normTarget.isEmpty()) return false
            return DraftSyncHelpers.textHash(trimmed).equals(normTarget, ignoreCase = true) ||
                DraftSyncHelpers.textHash(localText).equals(normTarget, ignoreCase = true)
        }
        if (localAttIds.isNotEmpty()) {
            return targetAttIds.isNotEmpty() && allAttsInTarget
        }
        return false
    }

    private fun matchesSentTombstone(localText: String, localAttIds: Set<String>, tombstone: RoamingDraft): Boolean {
        val tHash = tombstone.sentTextHash.trim().lowercase()
        val tAtts = tombstone.sentAttachmentIds
            .map { it.trim().lowercase() }
            .filter { it.isNotEmpty() }
            .toSet()
        if (tHash.isEmpty() && tAtts.isEmpty()) return false
        return localMatchesFingerprint(localText, localAttIds, tHash, tAtts)
    }

    private fun matchesLastSubmittedSnapshot(scopeKey: String, localText: String, localAttIds: Set<String>): Boolean {
        val sub = lastSubmittedSnapshotByScope[scopeKey] ?: return false
        if (System.currentTimeMillis() - sub.submittedAtMs > 60_000L) {
            lastSubmittedSnapshotByScope.remove(scopeKey, sub)
            return false
        }
        return localMatchesFingerprint(localText, localAttIds, sub.textHash, sub.attachmentIds)
    }

    private fun divergesFromLastSyncedState(scopeKey: String, localText: String, localAttIds: Set<String>): Boolean {
        val syncedHash = serverSyncedTextHashByScope[scopeKey] ?: return true
        val syncedAtts = serverSyncedAttIdsByScope[scopeKey] ?: return true
        val localHash = DraftSyncHelpers.textHash(localText.trim())
        return !localHash.equals(syncedHash, ignoreCase = true) || localAttIds != syncedAtts
    }

    private fun shouldPreserveActivelyTypedDraftAgainstSent(
        tombstone: RoamingDraft,
        scopeKey: String,
        localId: String
    ): Boolean {
        if (isInUndoRestoreGrace(scopeKey)) return true
        val localText = prefs.getDraftText(localId)
        val localFiles = prefs.loadDraftFiles(localId)
        val localImgMetas = prefs.loadDraftImageMetas(localId)
        val hasLocalContent = localText.isNotBlank() || localFiles.isNotEmpty() || localImgMetas.isNotEmpty() || prefs.hasDraftImages(localId)
        if (!hasLocalContent) return false
        val localAttIds = buildSet {
            localImgMetas.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
            localFiles.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
        }
        if (matchesLastSubmittedSnapshot(scopeKey, localText, localAttIds)) return false
        val hasTombFingerprint = tombstone.sentTextHash.isNotBlank() || tombstone.sentAttachmentIds.isNotEmpty()
        if (hasTombFingerprint && matchesSentTombstone(localText, localAttIds, tombstone)) return false
        if (hasNewLocalEditsSinceSend(scopeKey, localId)) return true
        if (shouldPreserveLocalDraftOverStaleTombstone(tombstone, scopeKey)) return true
        // Never resurrect a clean synced draft sent on another device.
        if (!dirtyScopes.contains(scopeKey)) return false
        if (!(activeScopeKey == scopeKey && isComposerFocused)) return false
        return if (hasTombFingerprint) true else divergesFromLastSyncedState(scopeKey, localText, localAttIds)
    }

    private fun shouldPreserveLocalDraftOverStaleTombstone(remote: RoamingDraft, scopeKey: String): Boolean {
        if (!dirtyScopes.contains(scopeKey) && !shareProtectedScopes.contains(scopeKey)) {
            return false
        }
        val localStartMs = localDirtyStartedAtMs[scopeKey]
        if (shareProtectedScopes.contains(scopeKey)) {
            if (hasServerClockOffset && localStartMs != null && remote.updatedAtMs > 0L) {
                val serverAlignedStartMs = localStartMs + serverClockOffsetMs
                return remote.updatedAtMs <= serverAlignedStartMs + 2_000L
            }
            return true
        }
        if (hasServerClockOffset && localStartMs != null && remote.updatedAtMs > 0L) {
            val serverAlignedStartMs = localStartMs + serverClockOffsetMs
            return remote.updatedAtMs + 3_000L < serverAlignedStartMs
        }
        return false
    }

    /**
     * Protects an explicit external share delivery (`ShareInbox`) against older server tombstones
     * (e.g. a past `sent` tombstone whose `rev` wasn't cached locally yet when the user opened this chat).
     */
    fun onLocalShareDelivery(localId: String) {
        val scopeKey = scopeKeyFor(localId) ?: return
        recordDirtyStartIfNeeded(scopeKey, forceRefresh = true)
        dirtyScopes.add(scopeKey)
        shareProtectedScopes.add(scopeKey)
    }

    /**
     * Marks a scope dirty immediately when local file uploads begin (before upload completion triggers
     * [onLocalAttachmentChanged]), so concurrent remote pulls never drop in-flight attachments.
     */
    fun onLocalFilesPendingUpload(localId: String) {
        val scopeKey = scopeKeyFor(localId) ?: return
        recordDirtyStartIfNeeded(scopeKey)
        dirtyScopes.add(scopeKey)
    }

    /** Called on every text edit in the composer; debounces remote PUT by 800ms. */
    fun onLocalTextEdited(localId: String) {
        val scopeKey = scopeKeyFor(localId) ?: return
        recordDirtyStartIfNeeded(scopeKey)
        dirtyScopes.add(scopeKey)
        bumpDraftRevision()
        if (!prefs.isPaired()) return
        if (_conflicts.value.containsKey(scopeKey)) return

        debounceJobs.remove(scopeKey)?.cancel()
        val startEpoch = GatewayRuntimeState.epoch
        debounceJobs[scopeKey] = scope.launch {
            val selfJob = coroutineContext[Job]
            delay(TEXT_DEBOUNCE_MS)
            if (GatewayRuntimeState.epoch != startEpoch) return@launch
            if (selfJob != null) {
                debounceJobs.remove(scopeKey, selfJob)
            }
            pushScopeInternal(localId, scopeKey, force = false)
        }
    }

    /** Called on attachment add/upload/remove or workspace change; flushes immediately. */
    fun onLocalAttachmentChanged(localId: String, removedAttachmentId: String? = null) {
        val scopeKey = scopeKeyFor(localId) ?: return
        if (!removedAttachmentId.isNullOrBlank()) {
            recordRemovedAttachmentLocked(scopeKey, removedAttachmentId)
        }
        recordDirtyStartIfNeeded(scopeKey)
        dirtyScopes.add(scopeKey)
        bumpDraftRevision()
        if (!prefs.isPaired()) return
        if (_conflicts.value.containsKey(scopeKey)) return
        flushScopeNow(localId)
    }

    /**
     * Eagerly uploads a newly attached draft image via `POST /api/v1/attachments`, persists its
     * `PersistedDraftImageMeta`, notifies `ChatViewModel`, and immediately syncs `/gateway/drafts`.
     */
    fun uploadDraftImageEagerly(
        localId: String,
        bytes: ByteArray,
        mimeType: String = "image/jpeg",
        filename: String? = null
    ) {
        if (localId.isBlank() || bytes.isEmpty() || !prefs.isPaired()) return
        val scopeKey = scopeKeyFor(localId) ?: return
        recordDirtyStartIfNeeded(scopeKey)
        dirtyScopes.add(scopeKey)
        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            val sha = DraftSyncHelpers.sha256Hex(bytes)
            val ext = when {
                mimeType.contains("png", ignoreCase = true) -> "png"
                mimeType.contains("webp", ignoreCase = true) -> "webp"
                mimeType.contains("avif", ignoreCase = true) -> "avif"
                mimeType.contains("gif", ignoreCase = true) -> "gif"
                else -> "jpg"
            }
            val resolvedName = filename?.takeIf { it.isNotBlank() } ?: "image_${sha.take(10)}.$ext"
            val uploaded = uploadImageBytesDedup(bytes, sha, mimeType, resolvedName) ?: return@launch
            if (GatewayRuntimeState.epoch != startEpoch) return@launch

            // Persist metadata aligned with saved draft images
            val diskImages = prefs.loadDraftImages(localId)
            val existingMetas = prefs.loadDraftImageMetas(localId)
            if (diskImages.isNotEmpty()) {
                val updatedMetas = diskImages.mapIndexed { idx, imgBytes ->
                    val existing = existingMetas.getOrNull(idx)
                    val imgSha = existing?.sha256?.takeIf { it.isNotBlank() } ?: DraftSyncHelpers.sha256Hex(imgBytes)
                    if (imgSha.equals(sha, ignoreCase = true)) {
                        PersistedDraftImageMeta(
                            attachmentId = uploaded.id,
                            sha256 = uploaded.sha256.ifBlank { sha },
                            filename = uploaded.name.ifBlank { resolvedName },
                            mimeType = uploaded.mime.ifBlank { mimeType },
                            sizeBytes = uploaded.size.takeIf { it > 0L } ?: imgBytes.size.toLong(),
                            gatewayPath = uploaded.path,
                            estimatedTokens = uploaded.estimatedTokens.toInt(),
                            isThumbOnly = existing?.isThumbOnly ?: false
                        )
                    } else {
                        existing ?: PersistedDraftImageMeta(
                            sha256 = imgSha,
                            mimeType = "image/jpeg",
                            sizeBytes = imgBytes.size.toLong()
                        )
                    }
                }
                prefs.saveDraftImageMetas(localId, updatedMetas)
            }

            _activeDraftUpdates.tryEmit(
                RemoteDraftUpdate.ImageUploaded(
                    localCascadeId = localId,
                    sha256 = sha,
                    uploaded = uploaded
                )
            )
            if (!_conflicts.value.containsKey(scopeKey)) {
                flushScopeNow(localId)
            }
        }
    }

    fun isInRestoreGrace(localId: String): Boolean {
        val scopeKey = scopeKeyFor(localId) ?: return false
        return isInUndoRestoreGrace(scopeKey)
    }

    private fun isInUndoRestoreGrace(scopeKey: String): Boolean {
        val until = undoRestoreGraceUntilByScope[scopeKey] ?: return false
        if (System.currentTimeMillis() < until) return true
        undoRestoreGraceUntilByScope.remove(scopeKey, until)
        return false
    }

    private fun hasLocalSyncedContent(localId: String): Boolean {
        if (prefs.getDraftText(localId).isNotBlank()) return true
        if (prefs.hasDraftImages(localId)) return true
        if (prefs.loadDraftFiles(localId).isNotEmpty()) return true
        if (prefs.loadDraftImageMetas(localId).isNotEmpty()) return true
        return false
    }

    private fun hasNewLocalEditsSinceSend(scopeKey: String, localId: String): Boolean {
        val until = postSendGuardUntilByScope[scopeKey] ?: return false
        if (System.currentTimeMillis() >= until) {
            postSendGuardUntilByScope.remove(scopeKey, until)
            return false
        }
        val localText = prefs.getDraftText(localId)
        val hasContent = localText.isNotBlank() ||
            prefs.loadDraftFiles(localId).isNotEmpty() ||
            prefs.loadDraftImageMetas(localId).isNotEmpty() ||
            prefs.hasDraftImages(localId)
        if (!hasContent) return false
        if (matchesLastSubmittedSnapshot(scopeKey, localText, localAttachmentIdsFor(localId))) return false
        return dirtyScopes.contains(scopeKey) || (activeScopeKey == scopeKey && isComposerFocused)
    }

    /**
     * Marks a scope as freshly restored by Undo/Revert or Edit Queued Message so stale `"sent"`
     * tombstones (including matching `sentTextHash` / `lastSubmittedSnapshot`) cannot wipe the restored prompt.
     */
    fun markRestoredFromUndo(localId: String) {
        val scopeKey = scopeKeyFor(localId) ?: return
        undoRestoreGraceUntilByScope[scopeKey] = System.currentTimeMillis() + 8_000L
        lastSubmittedSnapshotByScope.remove(scopeKey)
        debounceJobs.remove(scopeKey)?.cancel()
        recordDirtyStartIfNeeded(scopeKey, forceRefresh = true)
        dirtyScopes.add(scopeKey)
        dismissConflict(scopeKey)
    }

    /** Immediately force-pushes a prompt restored by Undo/Edit Queue so the gateway clears any prior `"sent"` tombstone. */
    fun forcePushRestoredDraft(localId: String) {
        val scopeKey = scopeKeyFor(localId) ?: return
        undoRestoreGraceUntilByScope[scopeKey] = System.currentTimeMillis() + 8_000L
        lastSubmittedSnapshotByScope.remove(scopeKey)
        recordDirtyStartIfNeeded(scopeKey, forceRefresh = true)
        dirtyScopes.add(scopeKey)
        dismissConflict(scopeKey)
        // Avoid pushing a destructive `clear = true` PUT when only local slash/context chips were restored.
        if (!hasLocalSyncedContent(localId)) return
        flushScopeNow(localId, force = true)
    }

    fun flushScopeNow(localId: String, force: Boolean = false) {
        val scopeKey = scopeKeyFor(localId) ?: return
        debounceJobs.remove(scopeKey)?.cancel()
        if (!prefs.isPaired()) return
        val effectiveForce = force || isInUndoRestoreGrace(scopeKey)
        if (!effectiveForce && _conflicts.value.containsKey(scopeKey)) return
        if (effectiveForce && !hasLocalSyncedContent(localId) && !force) return
        val startEpoch = GatewayRuntimeState.epoch
        val counter = if (effectiveForce) {
            pendingForcePushCounts.computeIfAbsent(scopeKey) { AtomicInteger(0) }.also { it.incrementAndGet() }
        } else {
            null
        }
        scope.launch {
            try {
                if (GatewayRuntimeState.epoch != startEpoch) return@launch
                pushScopeInternal(localId, scopeKey, force = effectiveForce)
            } finally {
                counter?.decrementAndGet()
            }
        }
    }

    fun flushAllDirtyNow() {
        if (!prefs.isPaired()) return
        val pendingKeys = (dirtyScopes.toSet() + debounceJobs.keys.toSet())
        for (sk in pendingKeys) {
            if (_conflicts.value.containsKey(sk)) continue
            val lid = resolveOrBindLocalId(sk) ?: continue
            flushScopeNow(lid)
        }
    }

    /**
     * Cancels pending debounce pushes when a message is sent. For plain-text `createCascade` sends
     * (which bypass `SendUserCascadeMessage`), pass `sendRemoteTombstone = true` so the Gateway
     * records an authoritative `"sent"` tombstone for the draft session.
     */
    fun onLocalDraftSent(
        scopeKey: String?,
        newCascadeId: String? = null,
        sendRemoteTombstone: Boolean = false,
        submittedText: String? = null,
        submittedAttachmentIds: Set<String>? = null
    ) {
        val keys = buildList {
            scopeKey?.trim()?.takeIf { it.isNotEmpty() }?.let { add(it) }
            newCascadeId?.trim()?.takeIf { it.isNotEmpty() && !it.startsWith("local_draft_") }?.let {
                add("conv:$it")
            }
        }
        keys.forEach { sk ->
            val lid = resolveOrBindLocalId(sk)
            val snapText = (submittedText ?: lid?.let { prefs.getDraftText(it) }.orEmpty()).trim()
            val snapAtts = (submittedAttachmentIds ?: lid?.let { localAttachmentIdsFor(it) }.orEmpty())
                .map { it.trim().lowercase() }
                .filter { it.isNotEmpty() }
                .toSet()
            if (snapText.isNotEmpty() || snapAtts.isNotEmpty()) {
                lastSubmittedSnapshotByScope[sk] = SubmittedDraftSnapshot(
                    textHash = if (snapText.isNotEmpty()) DraftSyncHelpers.textHash(snapText) else "",
                    attachmentIds = snapAtts,
                    submittedAtMs = System.currentTimeMillis()
                )
            } else {
                lastSubmittedSnapshotByScope.remove(sk)
            }
            serverSyncedTextHashByScope.remove(sk)
            serverSyncedAttIdsByScope.remove(sk)
            undoRestoreGraceUntilByScope.remove(sk)
            postSendGuardUntilByScope[sk] = System.currentTimeMillis() + 30_000L
            if (lid != null && hasNewLocalEditsSinceSend(sk, lid)) {
                return@forEach
            }
            debounceJobs.remove(sk)?.cancel()
            clearLocalDirtyTracking(sk)
            unmarkScopeKnownActive(sk)
            setScopeRichText(sk, null)
            clearRemovedAttachmentIds(sk)
            dismissConflict(sk)
        }
        bumpDraftRevision()
        _draftListChanges.tryEmit(Unit)

        if (sendRemoteTombstone && !scopeKey.isNullOrBlank() && prefs.isPaired()) {
            val startEpoch = GatewayRuntimeState.epoch
            scope.launch {
                mutexFor(scopeKey).withLock {
                    apiClient.deleteDraft(
                        scopeKey = scopeKey,
                        reason = "sent",
                        deviceId = deviceId,
                        deviceLabel = deviceLabel,
                        force = true
                    ).onSuccess { resp ->
                        if (GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                        resp.draft?.let { setScopeRev(scopeKey, it.rev) }
                    }
                }
            }
        }
    }

    /**
     * Deletes/clears a draft remotely (`DELETE /gateway/drafts`).
     */
    fun deleteDraftRemotely(
        localId: String,
        reason: String = "deleted",
        force: Boolean = true
    ) {
        val scopeKey = scopeKeyFor(localId) ?: return
        debounceJobs.remove(scopeKey)?.cancel()
        clearLocalDirtyTracking(scopeKey)
        unmarkScopeKnownActive(scopeKey)
        setScopeRichText(scopeKey, null)
        clearRemovedAttachmentIds(scopeKey)
        dismissConflict(scopeKey)
        bumpDraftRevision()
        _draftListChanges.tryEmit(Unit)

        if (!prefs.isPaired()) return
        val knownRev = getScopeRev(scopeKey)
        if (!force && knownRev == 0L) return

        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            mutexFor(scopeKey).withLock {
                apiClient.deleteDraft(
                    scopeKey = scopeKey,
                    reason = reason,
                    deviceId = deviceId,
                    deviceLabel = deviceLabel,
                    baseRev = knownRev.takeIf { it > 0L },
                    force = force
                ).onSuccess { resp ->
                    if (GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                    if (resp.isConflict && resp.serverDraft != null) {
                        applyRemoteDraftLocked(resp.serverDraft)
                    } else {
                        resp.draft?.let { setScopeRev(scopeKey, it.rev) }
                    }
                }
            }
        }
    }

    /**
     * Handles real-time `type == "drafts_changed"` frames from `/gateway/events` WebSocket.
     */
    fun onWSEvent(event: DraftChangeEvent) {
        val sk = event.scopeKey.trim()
        if (sk.isEmpty() || !prefs.isPaired()) return

        // If server globalRev regressed below our local watermark, Gateway store may have been reset;
        // verify & recover via pull before dropping lower-rev WS frames.
        val localGlobal = getGlobalRev()
        if (event.globalRev > 0L && localGlobal > 0L && event.globalRev < localGlobal) {
            pullAllOrIncremental(forceFull = false)
            return
        }

        val knownRev = getScopeRev(sk)
        if (event.updatedByDeviceId == deviceId && event.rev <= knownRev) {
            return
        }

        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            mutexFor(sk).withLock {
                if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                if (event.rev > 0L && event.rev <= getScopeRev(sk)) {
                    return@withLock
                }
                val isOwnEcho = event.updatedByDeviceId.isNotBlank() && event.updatedByDeviceId == deviceId
                val isSentTombstone = event.deleted && event.deletedReason == "sent"
                if (event.deleted && isOwnEcho && !isSentTombstone) {
                    if (event.rev > getScopeRev(sk)) {
                        setScopeRev(sk, event.rev)
                    }
                    unmarkScopeKnownActive(sk)
                    return@withLock
                }
                if (event.deleted) {
                    val tombstone = RoamingDraft(
                        scopeKey = sk,
                        rev = event.rev,
                        globalRev = event.globalRev,
                        updatedAtMs = event.updatedAtMs,
                        updatedByDeviceId = event.updatedByDeviceId,
                        updatedByDeviceLabel = event.updatedByDeviceLabel,
                        deleted = true,
                        deletedReason = event.deletedReason,
                        sentTextHash = event.sentTextHash,
                        sentAttachmentIds = event.sentAttachmentIds
                    )
                    applyRemoteDraftLocked(tombstone)
                    return@withLock
                }
                apiClient.fetchDraft(sk).onSuccess { resp ->
                    if (GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                    if (resp.cloudDraftSend) {
                        supportsCloudDraftSend = true
                    }
                    if (resp.btwMediaAttachmentIds) {
                        supportsBtwMediaAttachmentIds = true
                    }
                    updateServerClockOffset(resp.serverTimeMs)
                    resp.draft?.let { applyRemoteDraftLocked(it) }
                }.onFailure { err ->
                    Log.d(TAG, "fetchDraft($sk) failed after WS event: ${err.message}")
                }
            }
        }
    }

    /**
     * Initial full pull (when `globalRev == 0`) or incremental `?sinceRev=` pull on reconnect / resume.
     */
    fun pullAllOrIncremental(forceFull: Boolean = false) {
        if (!prefs.isPaired()) return
        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            pullMutex.withLock {
                if (GatewayRuntimeState.epoch != startEpoch || !prefs.isPaired()) return@withLock
                var effectiveSince = if (forceFull) null else getGlobalRev().takeIf { it > 0L }
                var res = apiClient.fetchDrafts(sinceRev = effectiveSince)
                if (res.isSuccess) {
                    if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                    val initialResp = res.getOrThrow()
                    if (effectiveSince != null && initialResp.globalRev < effectiveSince) {
                        Log.i(
                            TAG,
                            "Gateway globalRev regressed (${initialResp.globalRev} < $effectiveSince); resetting watermarks for full re-pull"
                        )
                        resetWatermarksForServerStoreReset()
                        effectiveSince = null
                        res = apiClient.fetchDrafts(sinceRev = null)
                    }
                }
                res.onSuccess { listResp ->
                    if (GatewayRuntimeState.epoch != startEpoch) return@onSuccess
                    if (listResp.cloudDraftSend) {
                        supportsCloudDraftSend = true
                    }
                    if (listResp.btwMediaAttachmentIds) {
                        supportsBtwMediaAttachmentIds = true
                    }
                    updateServerClockOffset(listResp.serverTimeMs)
                    var appliedAny = false
                    val ordered = listResp.drafts.values.sortedBy { it.updatedAtMs }
                    for (draft in ordered) {
                        mutexFor(draft.scopeKey).withLock {
                            if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                            applyRemoteDraftLocked(draft)
                            appliedAny = true
                        }
                    }

                    // On a full snapshot pull, reconcile any previously active server drafts that vanished remotely.
                    if (effectiveSince == null) {
                        val liveRemoteScopes = listResp.drafts.keys
                        val vanished = getKnownActiveServerScopes() - liveRemoteScopes
                        for (sk in vanished) {
                            mutexFor(sk).withLock {
                                if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                                val isOpenAndFocused = (activeScopeKey == sk) && isComposerFocused
                                if (dirtyScopes.contains(sk) || isOpenAndFocused || _conflicts.value.containsKey(sk)) {
                                    return@withLock
                                }
                                val localId = resolveOrBindLocalId(sk)
                                if (localId != null) {
                                    clearLocalDraftForRemoteTombstoneLocked(
                                        scopeKey = sk,
                                        localId = localId,
                                        rev = getScopeRev(sk),
                                        reason = "vanished"
                                    )
                                    appliedAny = true
                                } else {
                                    unmarkScopeKnownActive(sk)
                                }
                            }
                        }
                    }

                    advanceGlobalRev(listResp.globalRev)
                    if (appliedAny) {
                        bumpDraftRevision()
                        _draftListChanges.tryEmit(Unit)
                    }

                    // Flush any offline dirty scopes not blocked by an active conflict.
                    val pendingDirty = dirtyScopes.toList().filterNot { _conflicts.value.containsKey(it) }
                    for (sk in pendingDirty) {
                        if (GatewayRuntimeState.epoch != startEpoch) break
                        val lid = resolveOrBindLocalId(sk) ?: continue
                        pushScopeInternal(lid, sk, force = false)
                    }
                }.onFailure { err ->
                    Log.d(TAG, "pullAllOrIncremental(sinceRev=$effectiveSince) skipped: ${err.message}")
                }
            }
        }
    }

    /** User clicked「使用远端版本」on the conflict banner. */
    fun resolveConflictUseRemote(scopeKey: String) {
        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            mutexFor(scopeKey).withLock {
                if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                val conflict = _conflicts.value[scopeKey] ?: return@withLock
                if (conflict.serverDraft.deleted) {
                    clearLocalDraftForRemoteTombstoneLocked(
                        scopeKey = scopeKey,
                        localId = conflict.localCascadeId,
                        rev = conflict.serverDraft.rev,
                        reason = conflict.serverDraft.deletedReason
                    )
                } else {
                    adoptRemoteDraftLocked(conflict.localCascadeId, conflict.serverDraft)
                }
            }
        }
    }

    /** User clicked「保留当前并覆盖」on the conflict banner. */
    fun resolveConflictKeepLocal(scopeKey: String) {
        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            mutexFor(scopeKey).withLock {
                if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                val conflict = _conflicts.value[scopeKey] ?: return@withLock
                dismissConflict(scopeKey)
                setScopeRev(scopeKey, conflict.serverDraft.rev)
                dirtyScopes.add(scopeKey)
                pushScopeLocked(conflict.localCascadeId, scopeKey, force = true)
            }
        }
    }

    /**
     * User clicked「合并两版」on the conflict banner:
     * concatenates text with `\n\n---\n\n` divider + unions attachments via OR-Set -> `force = true` PUT.
     */
    fun resolveConflictMergeBoth(scopeKey: String) {
        val startEpoch = GatewayRuntimeState.epoch
        scope.launch {
            mutexFor(scopeKey).withLock {
                if (GatewayRuntimeState.epoch != startEpoch) return@withLock
                val conflict = _conflicts.value[scopeKey] ?: return@withLock
                dismissConflict(scopeKey)
                setScopeRichText(scopeKey, null)

                val localId = conflict.localCascadeId
                val freshestLocalText = prefs.getDraftText(localId).ifBlank { conflict.localText }
                val mergedText = DraftSyncHelpers.mergeConflictText(
                    localText = freshestLocalText,
                    remoteText = conflict.serverDraft.text
                )
                val mergedAtts = conflict.mergedAttachments.ifEmpty {
                    DraftSyncHelpers.mergeAttachmentsORSet(
                        serverAtts = conflict.serverDraft.attachments,
                        serverRemoved = conflict.serverDraft.removedAttachmentIds,
                        clientAtts = conflict.localAttachments,
                        clientRemoved = getRemovedAttachmentIds(scopeKey)
                    )
                }

                val (hydratedImages, mappedFiles) = hydrateRemoteAttachments(localId, mergedAtts)
                persistLocalDraftSnapshot(
                    localId = localId,
                    scopeKey = scopeKey,
                    text = mergedText,
                    images = hydratedImages,
                    files = mappedFiles,
                    workspaceUri = conflict.serverDraft.workspaceUri,
                    workspaceName = conflict.serverDraft.workspaceName,
                    updatedAtMs = System.currentTimeMillis()
                )
                _activeDraftUpdates.tryEmit(
                    RemoteDraftUpdate.Adopted(
                        scopeKey = scopeKey,
                        localCascadeId = localId,
                        text = mergedText,
                        images = hydratedImages,
                        files = mappedFiles
                    )
                )
                bumpDraftRevision()
                _draftListChanges.tryEmit(Unit)

                setScopeRev(scopeKey, conflict.serverDraft.rev)
                clearRemovedAttachmentIds(scopeKey)
                dirtyScopes.add(scopeKey)
                pushScopeLocked(localId, scopeKey, force = true)
            }
        }
    }

    fun resetForGatewaySwitch() {
        debounceJobs.values.forEach { it.cancel() }
        debounceJobs.clear()
        inFlightImageUploads.values.forEach { it.cancel() }
        inFlightImageUploads.clear()
        dirtyScopes.clear()
        localDirtyStartedAtMs.clear()
        shareProtectedScopes.clear()
        undoRestoreGraceUntilByScope.clear()
        pendingForcePushCounts.clear()
        postSendGuardUntilByScope.clear()
        lastSubmittedSnapshotByScope.clear()
        serverSyncedTextHashByScope.clear()
        serverSyncedAttIdsByScope.clear()
        supportsCloudDraftSend = false
        supportsBtwMediaAttachmentIds = false
        activeLocalId = null
        activeScopeKey = null
        isComposerFocused = false
        _conflicts.value = emptyMap()
        reloadPersistedStateForActiveNamespace()
        bumpDraftRevision()
    }

    fun close() {
        debounceJobs.values.forEach { it.cancel() }
        debounceJobs.clear()
        inFlightImageUploads.values.forEach { it.cancel() }
        inFlightImageUploads.clear()
        scope.cancel()
    }

    // region Internal Sync Core

    private suspend fun pushScopeInternal(localId: String, scopeKey: String, force: Boolean) {
        mutexFor(scopeKey).withLock {
            pushScopeLocked(localId, scopeKey, force)
        }
    }

    private suspend fun pushScopeLocked(
        localId: String,
        scopeKey: String,
        force: Boolean,
        allowSentRebase: Boolean = true
    ) {
        if (!prefs.isPaired()) return
        if (!force && _conflicts.value.containsKey(scopeKey)) return
        val startEpoch = GatewayRuntimeState.epoch

        val text = prefs.getDraftText(localId)
        val rawImages = prefs.loadDraftImages(localId)
        val existingImgMetas = prefs.loadDraftImageMetas(localId)
        val files = prefs.loadDraftFiles(localId)
        val hasUploadingFiles = files.any { it.state == UploadState.PENDING || it.state == UploadState.UPLOADING }

        // Ensure all local draft images have been uploaded via POST /api/v1/attachments
        var allImagesUploaded = true
        val resolvedMetas = mutableListOf<PersistedDraftImageMeta>()
        val imageRoamingAtts = mutableListOf<RoamingDraftAttachment>()
        if (rawImages.isNotEmpty()) {
            var metasChanged = false
            for (idx in rawImages.indices) {
                val imgBytes = rawImages[idx]
                val existing = existingImgMetas.getOrNull(idx)
                val sha = existing?.sha256?.takeIf { it.isNotBlank() } ?: DraftSyncHelpers.sha256Hex(imgBytes)
                val existingId = existing?.attachmentId?.trim()?.takeIf { it.isNotEmpty() }
                if (existingId != null) {
                    resolvedMetas.add(existing)
                    imageRoamingAtts.add(
                        RoamingDraftAttachment(
                            attachmentId = existingId,
                            kind = "image",
                            filename = existing.filename.ifBlank { "image_${sha.take(10)}.jpg" },
                            mimeType = existing.mimeType.ifBlank { "image/jpeg" },
                            sizeBytes = existing.sizeBytes.takeIf { it > 0L } ?: imgBytes.size.toLong(),
                            sha256 = sha,
                            gatewayPath = existing.gatewayPath,
                            estimatedTokens = existing.estimatedTokens,
                            addedByDeviceId = deviceId
                        )
                    )
                } else if (imgBytes.isNotEmpty()) {
                    val mime = existing?.mimeType?.ifBlank { "image/jpeg" } ?: "image/jpeg"
                    val ext = if (mime.contains("png", ignoreCase = true)) "png" else "jpg"
                    val name = existing?.filename?.ifBlank { "image_${sha.take(10)}.$ext" } ?: "image_${sha.take(10)}.$ext"
                    val uploaded = uploadImageBytesDedup(imgBytes, sha, mime, name)
                    if (uploaded != null) {
                        val newMeta = PersistedDraftImageMeta(
                            attachmentId = uploaded.id,
                            sha256 = uploaded.sha256.ifBlank { sha },
                            filename = uploaded.name.ifBlank { name },
                            mimeType = uploaded.mime.ifBlank { mime },
                            sizeBytes = uploaded.size.takeIf { it > 0L } ?: imgBytes.size.toLong(),
                            gatewayPath = uploaded.path,
                            estimatedTokens = uploaded.estimatedTokens.toInt(),
                            isThumbOnly = false
                        )
                        resolvedMetas.add(newMeta)
                        metasChanged = true
                        imageRoamingAtts.add(
                            RoamingDraftAttachment(
                                attachmentId = uploaded.id,
                                kind = "image",
                                filename = newMeta.filename,
                                mimeType = newMeta.mimeType,
                                sizeBytes = newMeta.sizeBytes,
                                sha256 = newMeta.sha256,
                                gatewayPath = newMeta.gatewayPath,
                                estimatedTokens = newMeta.estimatedTokens,
                                addedByDeviceId = deviceId
                            )
                        )
                        _activeDraftUpdates.tryEmit(
                            RemoteDraftUpdate.ImageUploaded(
                                localCascadeId = localId,
                                sha256 = sha,
                                uploaded = uploaded
                            )
                        )
                    } else {
                        allImagesUploaded = false
                        resolvedMetas.add(
                            existing ?: PersistedDraftImageMeta(
                                sha256 = sha,
                                mimeType = mime,
                                sizeBytes = imgBytes.size.toLong()
                            )
                        )
                    }
                }
            }
            if (metasChanged && GatewayRuntimeState.epoch == startEpoch) {
                prefs.saveDraftImageMetas(localId, resolvedMetas)
            }
        }

        val fileRoamingAtts = files.mapNotNull { f ->
            val attId = f.attachmentId?.trim()?.takeIf { it.isNotEmpty() } ?: return@mapNotNull null
            if (!f.isUploaded) return@mapNotNull null
            RoamingDraftAttachment(
                attachmentId = attId,
                kind = f.kind.ifBlank { "file" },
                filename = f.name,
                mimeType = f.mimeType,
                sizeBytes = f.size,
                sha256 = f.sha256,
                gatewayPath = f.gatewayPath,
                estimatedTokens = f.resolvedEstimatedTokens().toInt(),
                addedByDeviceId = deviceId
            )
        }

        val combinedAtts = deduplicateAttachments(imageRoamingAtts + fileRoamingAtts)
        val hasLocalMediaStillPending = !allImagesUploaded || hasUploadingFiles
        val isEmpty = text.isBlank() && combinedAtts.isEmpty() && !hasLocalMediaStillPending
        val baseRev = getScopeRev(scopeKey)
        val removedIds = getRemovedAttachmentIds(scopeKey)

        if (isEmpty && baseRev == 0L && !force) {
            clearLocalDirtyTracking(scopeKey)
            return
        }
        if (!isEmpty && !DraftSyncHelpers.isWithinRoamingDraftTextLimit(text)) {
            // Gateway /gateway/drafts rejects draft text > 512 KB with HTTP 413.
            // Keep oversized drafts preserved locally (and dirty so remote pulls never overwrite them)
            // without repeatedly uploading payloads guaranteed to fail.
            return
        }

        val draftSession = if (localId.startsWith("local_draft_")) prefs.getLocalDraftSession(localId) else null
        val wsUri = draftSession?.project?.takeIf { !it.isPureChat }?.uri.orEmpty()
        val wsName = draftSession?.project?.let { if (it.isPureChat) "Chat" else it.name }.orEmpty()
        val title = LocalDraftSession.sanitizedDraftTitleLine(text).take(60)

        // Preserve Desktop Web Lexical richText sidecar whenever canonical textHash still matches.
        val matchingRichText = if (isEmpty) {
            null
        } else {
            getScopeRichText(scopeKey)?.takeIf { rt ->
                val base = rt.baseTextHash.trim()
                base.isEmpty() || base.equals(DraftSyncHelpers.textHash(text), ignoreCase = true)
            }
        }

        val req = DraftPutRequest(
            scopeKey = scopeKey,
            baseRev = baseRev,
            deviceId = deviceId,
            deviceLabel = deviceLabel,
            text = if (isEmpty) "" else text,
            richText = matchingRichText,
            attachments = if (isEmpty) emptyList() else combinedAtts,
            removedAttachmentIds = removedIds,
            workspaceUri = wsUri,
            workspaceName = wsName,
            title = title,
            force = force,
            clear = isEmpty,
            reason = if (isEmpty) "cleared" else ""
        )

        val result = apiClient.putDraft(req)
        if (GatewayRuntimeState.epoch != startEpoch) return

        result.onSuccess { resp ->
            if (resp.cloudDraftSend) {
                supportsCloudDraftSend = true
            }
            if (resp.btwMediaAttachmentIds) {
                supportsBtwMediaAttachmentIds = true
            }
            when {
                resp.isSupersededBySent -> {
                    val tomb = resp.draft ?: RoamingDraft(
                        scopeKey = scopeKey,
                        rev = baseRev + 1,
                        globalRev = resp.globalRev,
                        deleted = true,
                        deletedReason = "sent"
                    )
                    if (allowSentRebase && !isEmpty && shouldPreserveActivelyTypedDraftAgainstSent(tomb, scopeKey, localId)) {
                        setScopeRev(scopeKey, maxOf(getScopeRev(scopeKey), tomb.rev))
                        shareProtectedScopes.remove(scopeKey)
                        dirtyScopes.add(scopeKey)
                        val retryForce = isInUndoRestoreGrace(scopeKey)
                        pushScopeLocked(localId, scopeKey, force = retryForce, allowSentRebase = false)
                        return@onSuccess
                    }
                    applyRemoteDraftLocked(tomb, allowSentRebase = false)
                }
                resp.isConflict -> {
                    val serverDraft = resp.serverDraft ?: return@onSuccess
                    val mergedAtts = resp.mergedAttachments.ifEmpty {
                        DraftSyncHelpers.mergeAttachmentsORSet(
                            serverAtts = serverDraft.attachments,
                            serverRemoved = serverDraft.removedAttachmentIds,
                            clientAtts = combinedAtts,
                            clientRemoved = removedIds
                        )
                    }
                    putConflict(
                        DraftConflictState(
                            scopeKey = scopeKey,
                            localCascadeId = localId,
                            localText = prefs.getDraftText(localId),
                            localAttachments = combinedAtts,
                            serverDraft = serverDraft,
                            mergedAttachments = mergedAtts,
                            sourceDeviceLabel = serverDraft.updatedByDeviceLabel.trim()
                        )
                    )
                }
                resp.isMerged -> {
                    val mergedDraft = resp.draft ?: return@onSuccess
                    setScopeRev(scopeKey, mergedDraft.rev)
                    recordSyncedServerDraftState(mergedDraft)
                    if (mergedDraft.deleted) {
                        unmarkScopeKnownActive(scopeKey)
                        setScopeRichText(scopeKey, null)
                    } else {
                        markScopeKnownActive(scopeKey)
                        setScopeRichText(scopeKey, mergedDraft.richText)
                    }
                    clearRemovedAttachmentIds(scopeKey)
                    dismissConflict(scopeKey)

                    val latestLocalText = prefs.getDraftText(localId)
                    if (latestLocalText == text && !hasLocalMediaStillPending) {
                        clearLocalDirtyTracking(scopeKey)
                        val isOpenFocused = (activeScopeKey == scopeKey) && isComposerFocused
                        if (!isOpenFocused || mergedDraft.text == latestLocalText) {
                            adoptRemoteDraftLocked(localId, mergedDraft)
                        } else {
                            // Focused and server extended text: avoid disrupting cursor, surface non-blocking banner
                            putConflict(
                                DraftConflictState(
                                    scopeKey = scopeKey,
                                    localCascadeId = localId,
                                    localText = latestLocalText,
                                    localAttachments = combinedAtts,
                                    serverDraft = mergedDraft,
                                    mergedAttachments = mergedDraft.attachments,
                                    sourceDeviceLabel = mergedDraft.updatedByDeviceLabel.trim()
                                )
                            )
                        }
                    } else if (latestLocalText != text) {
                        // User kept typing while PUT was in flight; re-debounce with updated baseRev
                        onLocalTextEdited(localId)
                    }
                }
                else -> {
                    resp.draft?.let { saved ->
                        setScopeRev(scopeKey, saved.rev)
                        recordSyncedServerDraftState(saved)
                        if (saved.deleted) {
                            unmarkScopeKnownActive(scopeKey)
                            setScopeRichText(scopeKey, null)
                        } else {
                            markScopeKnownActive(scopeKey)
                            setScopeRichText(scopeKey, saved.richText)
                        }
                    } ?: run {
                        if (isEmpty) {
                            unmarkScopeKnownActive(scopeKey)
                            setScopeRichText(scopeKey, null)
                        }
                    }
                    clearRemovedAttachmentIds(scopeKey)
                    dismissConflict(scopeKey)
                    val latestLocalText = prefs.getDraftText(localId)
                    if (latestLocalText == text && !hasLocalMediaStillPending) {
                        clearLocalDirtyTracking(scopeKey)
                    }
                }
            }
        }.onFailure { err ->
            Log.d(TAG, "putDraft($scopeKey) failed: ${err.message}")
        }
    }

    private suspend fun applyRemoteDraftLocked(remote: RoamingDraft, allowSentRebase: Boolean = true) {
        val sk = remote.scopeKey
        val knownRev = getScopeRev(sk)
        if (remote.rev < knownRev) return
        if (remote.updatedByDeviceId == deviceId && !remote.deleted) {
            recordSyncedServerDraftState(remote)
            if (remote.rev <= knownRev) return
            if (dirtyScopes.contains(sk) || (activeScopeKey == sk && isComposerFocused)) {
                setScopeRev(sk, remote.rev)
                return
            }
        }

        val localId = resolveOrBindLocalId(sk) ?: return

        // Rule 2: Deleted / Sent tombstone clears clean/matching drafts, while protecting
        // Undo restores and genuinely unsynced diverged active typing against stale sent tombstones.
        if (remote.deleted) {
            // Already observed/processed this tombstone revision: NEVER re-wipe newer local edits/deliveries!
            if (remote.rev > 0L && remote.rev <= knownRev) {
                return
            }
            val isSent = remote.deletedReason == "sent"
            if (isSent) {
                if (allowSentRebase && shouldPreserveActivelyTypedDraftAgainstSent(remote, sk, localId)) {
                    setScopeRev(sk, maxOf(getScopeRev(sk), remote.rev))
                    dirtyScopes.add(sk)
                    if (hasLocalSyncedContent(localId)) {
                        if (!isInUndoRestoreGrace(sk)) {
                            pushScopeLocked(localId, sk, force = false, allowSentRebase = false)
                        } else if ((pendingForcePushCounts[sk]?.get() ?: 0) <= 0) {
                            pushScopeLocked(localId, sk, force = true, allowSentRebase = false)
                        }
                    }
                    return
                }
                clearLocalDraftForRemoteTombstoneLocked(
                    scopeKey = sk,
                    localId = localId,
                    rev = remote.rev,
                    reason = "sent"
                )
                return
            }
            if (isInUndoRestoreGrace(sk) || hasNewLocalEditsSinceSend(sk, localId)) {
                setScopeRev(sk, maxOf(getScopeRev(sk), remote.rev))
                if (hasNewLocalEditsSinceSend(sk, localId)) {
                    dirtyScopes.add(sk)
                    pushScopeLocked(localId, sk, force = false, allowSentRebase = false)
                }
                return
            }
            // Ignore own-device non-sent deleted echoes (e.g. a local clear PUT whose WS frame or pull races HTTP response).
            val isOwnEcho = remote.updatedByDeviceId.isNotBlank() && remote.updatedByDeviceId == deviceId
            if (isOwnEcho) {
                if (remote.rev > knownRev) {
                    setScopeRev(sk, remote.rev)
                }
                unmarkScopeKnownActive(sk)
                return
            }
            val localText = prefs.getDraftText(localId)
            val localFiles = prefs.loadDraftFiles(localId)
            val localImgMetas = prefs.loadDraftImageMetas(localId)
            val hasLocalContent = localText.isNotBlank() || localFiles.isNotEmpty() || localImgMetas.isNotEmpty() || prefs.hasDraftImages(localId)
            if (hasLocalContent && shouldPreserveLocalDraftOverStaleTombstone(remote, sk)) {
                if (remote.rev > 0L) {
                    setScopeRev(sk, remote.rev)
                }
                return
            }
            val isOpenAndFocused = (activeScopeKey == sk) && isComposerFocused
            val hasUnresolvedConflict = _conflicts.value.containsKey(sk)
            if ((isOpenAndFocused && dirtyScopes.contains(sk)) || hasUnresolvedConflict) {
                if (hasLocalContent || hasUnresolvedConflict) {
                    debounceJobs.remove(sk)?.cancel()
                    val localRoamingAtts = buildLocalRoamingAttachments(localImgMetas, localFiles)
                    putConflict(
                        DraftConflictState(
                            scopeKey = sk,
                            localCascadeId = localId,
                            localText = localText,
                            localAttachments = localRoamingAtts,
                            serverDraft = remote,
                            mergedAttachments = localRoamingAtts,
                            sourceDeviceLabel = remote.updatedByDeviceLabel.trim()
                        )
                    )
                    return
                }
            }
            clearLocalDraftForRemoteTombstoneLocked(
                scopeKey = sk,
                localId = localId,
                rev = remote.rev,
                reason = remote.deletedReason
            )
            return
        }

        // Check if local draft already has identical content
        val localText = prefs.getDraftText(localId)
        val localFiles = prefs.loadDraftFiles(localId)
        val localImgMetas = prefs.loadDraftImageMetas(localId)
        val localAttIds = buildSet {
            localImgMetas.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
            localFiles.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                .forEach { add(it) }
        }
        val remoteAttIds = remote.attachments
            .mapNotNull { it.attachmentId.trim().lowercase().takeIf { id -> id.isNotEmpty() } }
            .toSet()
        val sameContent = (localText == remote.text) && (localAttIds == remoteAttIds)

        if (sameContent) {
            setScopeRev(sk, remote.rev)
            markScopeKnownActive(sk)
            recordSyncedServerDraftState(remote)
            if (!dirtyScopes.contains(sk)) {
                setScopeRichText(sk, remote.richText)
            }
            val hasUploadingFiles = localFiles.any {
                it.state == UploadState.COMPRESSING || it.state == UploadState.PENDING || it.state == UploadState.UPLOADING
            }
            val hasPendingImages = prefs.hasDraftImages(localId) && localImgMetas.any { it.attachmentId.isNullOrBlank() }
            if (!hasUploadingFiles && !hasPendingImages) {
                clearLocalDirtyTracking(sk)
            }
            clearRemovedAttachmentIds(sk)
            dismissConflict(sk)
            if (localId.startsWith("local_draft_")) {
                upsertRemoteLocalDraftSession(
                    localId = localId,
                    scopeKey = sk,
                    text = remote.text,
                    workspaceUri = remote.workspaceUri,
                    workspaceName = remote.workspaceName,
                    updatedAtMs = remote.updatedAtMs
                )
            }
            bumpDraftRevision()
            _draftListChanges.tryEmit(Unit)
            return
        }

        // Focus Protection (Rule 4): Never overwrite input or disrupt cursor when focused & dirty
        // (or while an unresolved conflict banner is already awaiting user choice).
        val isOpenAndFocused = (activeScopeKey == sk) && isComposerFocused
        val hasUnresolvedConflict = _conflicts.value.containsKey(sk)
        if ((isOpenAndFocused && dirtyScopes.contains(sk)) || hasUnresolvedConflict) {
            debounceJobs.remove(sk)?.cancel()
            val localRoamingAtts = buildLocalRoamingAttachments(localImgMetas, localFiles)
            val localRemoved = getRemovedAttachmentIds(sk)
            val mergedAtts = DraftSyncHelpers.mergeAttachmentsORSet(
                serverAtts = remote.attachments,
                serverRemoved = remote.removedAttachmentIds,
                clientAtts = localRoamingAtts,
                clientRemoved = localRemoved
            )
            putConflict(
                DraftConflictState(
                    scopeKey = sk,
                    localCascadeId = localId,
                    localText = localText,
                    localAttachments = localRoamingAtts,
                    serverDraft = remote,
                    mergedAttachments = mergedAtts,
                    sourceDeviceLabel = remote.updatedByDeviceLabel.trim()
                )
            )
            return
        }

        // Protect freshly restored drafts (Undo / Edit Queued Message) from being silently overwritten
        // by a concurrent remote draft fetch before the force-push completes.
        if (isInUndoRestoreGrace(sk)) {
            setScopeRev(sk, maxOf(getScopeRev(sk), remote.rev))
            dirtyScopes.add(sk)
            return
        }

        // Unfocused or clean: adopt remote draft silently
        adoptRemoteDraftLocked(localId, remote)
    }

    private fun clearLocalDraftForRemoteTombstoneLocked(
        scopeKey: String,
        localId: String,
        rev: Long,
        reason: String
    ) {
        debounceJobs.remove(scopeKey)?.cancel()
        if (rev > 0L) {
            setScopeRev(scopeKey, rev)
        }
        clearLocalDirtyTracking(scopeKey)
        unmarkScopeKnownActive(scopeKey)
        setScopeRichText(scopeKey, null)
        clearRemovedAttachmentIds(scopeKey)
        dismissConflict(scopeKey)

        val preserveLocalSlashSession = (reason != "sent" && reason != "deleted")
            && localId.startsWith("local_draft_")
            && prefs.getLocalDraftSession(localId)?.draftSlashCommands?.isNotEmpty() == true
        if (preserveLocalSlashSession) {
            prefs.clearDraftText(localId)
            prefs.clearDraftImages(localId)
            prefs.clearDraftFiles(localId)
        } else if (localId.startsWith("local_draft_")) {
            prefs.deleteLocalDraftSession(localId)
        } else {
            prefs.clearDraftText(localId)
            prefs.clearDraftImages(localId)
            prefs.clearDraftFiles(localId)
        }
        bumpDraftRevision()
        _draftListChanges.tryEmit(Unit)
        _activeDraftUpdates.tryEmit(
            RemoteDraftUpdate.Cleared(
                scopeKey = scopeKey,
                localCascadeId = localId,
                reason = reason
            )
        )
    }

    private suspend fun adoptRemoteDraftLocked(localId: String, remote: RoamingDraft) {
        val sk = remote.scopeKey
        debounceJobs.remove(sk)?.cancel()
        setScopeRev(sk, remote.rev)
        markScopeKnownActive(sk)
        setScopeRichText(sk, remote.richText)

        val existingDiskFiles = prefs.loadDraftFiles(localId)
        val (hydratedImages, mappedFiles) = hydrateRemoteAttachments(localId, remote.attachments)
        val mappedFileAttIds = mappedFiles.mapNotNull { it.attachmentId?.trim()?.lowercase() }.toSet()
        val inFlightLocalFiles = existingDiskFiles.filter { f ->
            val inFlight = f.state == UploadState.COMPRESSING || f.state == UploadState.PENDING || f.state == UploadState.UPLOADING
            inFlight && (f.attachmentId.isNullOrBlank() || f.attachmentId.trim().lowercase() !in mappedFileAttIds)
        }
        val finalFiles = mappedFiles + inFlightLocalFiles

        val hasLocalDirtyMedia = dirtyScopes.contains(sk) || shareProtectedScopes.contains(sk)
        val pendingLocalImages = if (hasLocalDirtyMedia) {
            val diskImgs = prefs.loadDraftImages(localId)
            val diskMetas = prefs.loadDraftImageMetas(localId)
            val adoptedShas = hydratedImages.mapNotNull { it.meta.sha256.trim().lowercase().takeIf { s -> s.isNotEmpty() } }.toSet()
            val adoptedAttIds = hydratedImages.mapNotNull { it.meta.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }.toSet()
            diskImgs.mapIndexedNotNull { idx, bytes ->
                val meta = diskMetas.getOrNull(idx)
                val sha = meta?.sha256?.trim()?.lowercase()?.ifBlank { DraftSyncHelpers.sha256Hex(bytes) }
                    ?: DraftSyncHelpers.sha256Hex(bytes)
                val attId = meta?.attachmentId?.trim()?.lowercase()
                val alreadyPresent = (attId != null && attId in adoptedAttIds) || sha in adoptedShas
                if (!alreadyPresent && attId.isNullOrBlank()) {
                    HydratedDraftImage(
                        bytes = bytes,
                        meta = meta ?: PersistedDraftImageMeta(
                            sha256 = sha,
                            filename = "image_${sha.take(10)}.jpg",
                            mimeType = "image/jpeg",
                            sizeBytes = bytes.size.toLong()
                        )
                    )
                } else {
                    null
                }
            }
        } else {
            emptyList()
        }
        val finalImages = hydratedImages + pendingLocalImages

        if (inFlightLocalFiles.isEmpty() && pendingLocalImages.isEmpty()) {
            clearLocalDirtyTracking(sk)
        } else {
            dirtyScopes.add(sk)
        }
        clearRemovedAttachmentIds(sk)
        dismissConflict(sk)

        persistLocalDraftSnapshot(
            localId = localId,
            scopeKey = sk,
            text = remote.text,
            images = finalImages,
            files = finalFiles,
            workspaceUri = remote.workspaceUri,
            workspaceName = remote.workspaceName,
            updatedAtMs = remote.updatedAtMs
        )
        recordSyncedServerDraftState(remote)

        bumpDraftRevision()
        _draftListChanges.tryEmit(Unit)
        _activeDraftUpdates.tryEmit(
            RemoteDraftUpdate.Adopted(
                scopeKey = sk,
                localCascadeId = localId,
                text = remote.text,
                images = finalImages,
                files = finalFiles
            )
        )
    }

    private suspend fun hydrateRemoteAttachments(
        localId: String,
        attachments: List<RoamingDraftAttachment>
    ): Pair<List<HydratedDraftImage>, List<AttachmentFile>> {
        val existingDiskImages = prefs.loadDraftImages(localId)
        val existingImgMetas = prefs.loadDraftImageMetas(localId)
        val existingImageById = HashMap<String, Pair<ByteArray, PersistedDraftImageMeta>>()
        val existingImageBySha = HashMap<String, Pair<ByteArray, PersistedDraftImageMeta>>()
        existingDiskImages.forEachIndexed { idx, bytes ->
            val meta = existingImgMetas.getOrNull(idx) ?: return@forEachIndexed
            meta.attachmentId?.trim()?.lowercase()?.takeIf { it.isNotEmpty() }?.let { id ->
                existingImageById[id] = bytes to meta
            }
            meta.sha256.trim().lowercase().takeIf { it.isNotEmpty() }?.let { sha ->
                existingImageBySha[sha] = bytes to meta
            }
        }

        val existingFilesById = prefs.loadDraftFiles(localId)
            .mapNotNull { f -> f.attachmentId?.trim()?.lowercase()?.let { id -> id to f } }
            .toMap()

        val imageAtts = attachments.filter { it.isImage }
        val fileAtts = attachments.filterNot { it.isImage }

        val hydratedImages = mutableListOf<HydratedDraftImage>()
        for (att in imageAtts) {
            val attId = att.attachmentId.trim().lowercase()
            val sha = att.sha256.trim().lowercase()
            val cached = existingImageById[attId] ?: sha.takeIf { it.isNotEmpty() }?.let { existingImageBySha[it] }
            if (cached != null && cached.first.isNotEmpty()) {
                val mergedMeta = cached.second.copy(
                    attachmentId = attId,
                    sha256 = sha.ifBlank { cached.second.sha256 },
                    filename = att.filename.ifBlank { cached.second.filename },
                    mimeType = att.mimeType.ifBlank { cached.second.mimeType },
                    sizeBytes = att.sizeBytes.takeIf { it > 0L } ?: cached.second.sizeBytes,
                    gatewayPath = att.gatewayPath.ifBlank { cached.second.gatewayPath },
                    estimatedTokens = att.estimatedTokens.takeIf { it > 0 } ?: cached.second.estimatedTokens
                )
                hydratedImages.add(HydratedDraftImage(bytes = cached.first, meta = mergedMeta))
            } else {
                val thumbBytes = apiClient.fetchAttachmentBytes(attId, previewThumb = true)
                    .getOrNull()
                    ?: ByteArray(0)
                val meta = PersistedDraftImageMeta(
                    attachmentId = attId,
                    sha256 = sha,
                    filename = att.filename.ifBlank { "$attId.jpg" },
                    mimeType = att.mimeType.ifBlank { "image/jpeg" },
                    sizeBytes = att.sizeBytes,
                    gatewayPath = att.gatewayPath,
                    estimatedTokens = att.estimatedTokens,
                    isThumbOnly = true
                )
                hydratedImages.add(HydratedDraftImage(bytes = thumbBytes, meta = meta))
            }
        }

        val mappedFiles = fileAtts.map { att ->
            val attId = att.attachmentId.trim().lowercase()
            val existing = existingFilesById[attId]
            if (existing != null) {
                existing.copy(
                    name = att.filename.ifBlank { existing.name },
                    size = att.sizeBytes.takeIf { it > 0L } ?: existing.size,
                    state = UploadState.DONE,
                    progress = 1f,
                    attachmentId = attId,
                    line = existing.line ?: DraftSyncHelpers.formatAttachmentLine(att),
                    estimatedTokens = att.estimatedTokens.takeIf { it > 0 }?.toLong() ?: existing.estimatedTokens,
                    sha256 = att.sha256.ifBlank { existing.sha256 },
                    mimeType = att.mimeType.ifBlank { existing.mimeType },
                    gatewayPath = att.gatewayPath.ifBlank { existing.gatewayPath },
                    kind = att.kind.ifBlank { existing.kind }
                )
            } else {
                AttachmentFile(
                    id = "remote_$attId",
                    name = att.filename.ifBlank { attId },
                    size = att.sizeBytes,
                    localPath = "",
                    state = UploadState.DONE,
                    progress = 1f,
                    attachmentId = attId,
                    line = DraftSyncHelpers.formatAttachmentLine(att),
                    estimatedTokens = att.estimatedTokens.toLong(),
                    sha256 = att.sha256,
                    mimeType = att.mimeType,
                    gatewayPath = att.gatewayPath,
                    kind = att.kind.ifBlank { "file" }
                )
            }
        }

        return hydratedImages to mappedFiles
    }

    private fun persistLocalDraftSnapshot(
        localId: String,
        scopeKey: String,
        text: String,
        images: List<HydratedDraftImage>,
        files: List<AttachmentFile>,
        workspaceUri: String,
        workspaceName: String,
        updatedAtMs: Long
    ) {
        if (localId.startsWith("local_draft_")) {
            upsertRemoteLocalDraftSession(
                localId = localId,
                scopeKey = scopeKey,
                text = text,
                workspaceUri = workspaceUri,
                workspaceName = workspaceName,
                updatedAtMs = updatedAtMs
            )
        }
        prefs.setDraftText(localId, text)
        if (images.isEmpty()) {
            prefs.clearDraftImages(localId)
        } else {
            prefs.saveDraftImages(localId, images.map { it.bytes })
            prefs.saveDraftImageMetas(localId, images.map { it.meta })
        }
        if (files.isEmpty()) {
            prefs.clearDraftFiles(localId)
        } else {
            prefs.saveDraftFiles(localId, files)
        }
    }

    private fun upsertRemoteLocalDraftSession(
        localId: String,
        scopeKey: String,
        text: String,
        workspaceUri: String,
        workspaceName: String,
        updatedAtMs: Long
    ) {
        val existing = prefs.getLocalDraftSession(localId)
        val ts = updatedAtMs.takeIf { it > 0L } ?: System.currentTimeMillis()
        val project = resolveProjectForRemoteDraft(workspaceUri, workspaceName, existing?.project, scopeKey)
        val updated = if (existing != null) {
            existing.copy(
                project = project,
                draftText = text,
                updatedAtEpochMs = maxOf(existing.updatedAtEpochMs, ts),
                remoteScopeKey = scopeKey
            )
        } else {
            LocalDraftSession(
                id = localId,
                project = project,
                draftText = text,
                createdAtEpochMs = ts,
                updatedAtEpochMs = ts,
                remoteScopeKey = scopeKey
            )
        }
        prefs.saveLocalDraftSession(updated)
        localIdToScopeKey[localId] = scopeKey
        scopeKeyToLocalId[scopeKey] = localId
    }

    internal fun resolveProjectForRemoteDraft(
        workspaceUri: String,
        workspaceName: String,
        fallback: ProjectItem?,
        scopeKey: String = ""
    ): ProjectItem {
        val cleanUri = workspaceUri.trim()
        val cleanName = workspaceName.trim()
        val scopePid = if (scopeKey.startsWith("new:project:")) {
            scopeKey.removePrefix("new:project:").trim().takeIf { it.isNotEmpty() && it != "outside-of-project" } ?: ""
        } else {
            ""
        }
        if (cleanUri.isEmpty() && (cleanName.isEmpty() || cleanName.equals("Chat", ignoreCase = true)) && scopePid.isEmpty()) {
            return fallback ?: ProjectItem.PURE_CHAT
        }
        val cachedProjects = try {
            val raw = prefs.cachedProjectsJson
            if (!raw.isNullOrBlank()) {
                JsonConfig.instance.decodeFromString<List<ProjectItem>>(raw)
            } else {
                emptyList()
            }
        } catch (_: Exception) {
            emptyList()
        }
        if (scopePid.isNotEmpty()) {
            cachedProjects.firstOrNull {
                it.rawId == scopePid || it.id == scopePid || it.uri == scopePid || it.path == scopePid || it.name == scopePid
            }?.let { return it }
        }
        if (cleanUri.isNotEmpty()) {
            cachedProjects.firstOrNull { it.uri == cleanUri }?.let { return it }
        }
        if (cleanName.isNotEmpty() && !cleanName.equals("Chat", ignoreCase = true)) {
            cachedProjects.firstOrNull { it.name == cleanName || it.displayName == cleanName }?.let { return it }
        }
        if (fallback != null && !fallback.isPureChat && (cleanUri.isEmpty() || fallback.uri == cleanUri)) {
            return fallback
        }
        val derivedName = cleanName.takeIf { it.isNotBlank() && !it.equals("Chat", ignoreCase = true) }
            ?: cleanUri.trimEnd('/').substringAfterLast('/').ifBlank {
                scopePid.ifBlank { "Chat" }
            }
        return if (cleanUri.isEmpty() && scopePid.isEmpty() && derivedName == "Chat") {
            ProjectItem.PURE_CHAT
        } else {
            ProjectItem(
                rawId = scopePid.ifBlank { null },
                name = derivedName,
                uri = cleanUri,
                path = cleanUri.removePrefix("file://"),
                isWorkspace = cleanUri.isNotEmpty(),
                isVirtual = cleanUri.isEmpty() && scopePid.isNotEmpty()
            )
        }
    }

    private suspend fun uploadImageBytesDedup(
        bytes: ByteArray,
        sha256: String,
        mimeType: String,
        filename: String
    ): UploadedAttachment? {
        val key = "${GatewayRuntimeState.epoch}:$sha256"
        val deferred = inFlightImageUploads.computeIfAbsent(key) {
            scope.async {
                apiClient.uploadAttachmentBytes(
                    bytes = bytes,
                    displayName = filename,
                    mimeType = mimeType
                ).getOrNull()
            }
        }
        return try {
            deferred.await()
        } catch (ce: CancellationException) {
            throw ce
        } catch (_: Exception) {
            null
        } finally {
            inFlightImageUploads.remove(key, deferred)
        }
    }

    private fun buildLocalRoamingAttachments(
        imageMetas: List<PersistedDraftImageMeta>,
        files: List<AttachmentFile>
    ): List<RoamingDraftAttachment> {
        val out = mutableListOf<RoamingDraftAttachment>()
        for (m in imageMetas) {
            val id = m.attachmentId?.trim()?.takeIf { it.isNotEmpty() } ?: continue
            out.add(
                RoamingDraftAttachment(
                    attachmentId = id,
                    kind = "image",
                    filename = m.filename.ifBlank { "$id.jpg" },
                    mimeType = m.mimeType.ifBlank { "image/jpeg" },
                    sizeBytes = m.sizeBytes,
                    sha256 = m.sha256,
                    gatewayPath = m.gatewayPath,
                    estimatedTokens = m.estimatedTokens,
                    addedByDeviceId = deviceId
                )
            )
        }
        for (f in files) {
            val id = f.attachmentId?.trim()?.takeIf { it.isNotEmpty() } ?: continue
            if (!f.isUploaded) continue
            out.add(
                RoamingDraftAttachment(
                    attachmentId = id,
                    kind = f.kind.ifBlank { "file" },
                    filename = f.name,
                    mimeType = f.mimeType,
                    sizeBytes = f.size,
                    sha256 = f.sha256,
                    gatewayPath = f.gatewayPath,
                    estimatedTokens = f.resolvedEstimatedTokens().toInt(),
                    addedByDeviceId = deviceId
                )
            )
        }
        return deduplicateAttachments(out)
    }

    private fun deduplicateAttachments(list: List<RoamingDraftAttachment>): List<RoamingDraftAttachment> {
        val seen = LinkedHashSet<String>()
        val out = mutableListOf<RoamingDraftAttachment>()
        for (att in list) {
            if (seen.add(att.dedupKey()) && out.size < DraftSyncHelpers.MAX_DRAFT_ATTACHMENTS) {
                out.add(att)
            }
        }
        return out
    }

    // endregion
}
