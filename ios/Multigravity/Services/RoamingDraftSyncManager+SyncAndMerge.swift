import Foundation
import Combine
import CryptoKit
import os
import UIKit

extension RoamingDraftSyncManager {
    // MARK: - WS Events & Pulling

    /// Invoked by `ConversationEventsClient` upon receiving `type == "drafts_changed"`.
    public func handleWSEvent(_ event: DraftChangeEvent) {
        guard canSyncWithGateway else { return }
        let scopeKey = event.scopeKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !scopeKey.isEmpty, let localKey = Self.localKey(forScopeKey: scopeKey) else { return }

        // If server globalRev regressed below our local watermark, Gateway store may have been reset;
        // verify & recover via pull before dropping lower-rev events.
        if event.globalRev > 0 && globalRev > 0 && event.globalRev < globalRev {
            Task { @MainActor [weak self] in
                await self?.pullDrafts(incremental: true, force: true)
            }
            return
        }

        // Skip any revision we already observed/processed (including duplicate gateway tombstones).
        let knownRev = revByScope[scopeKey] ?? 0
        if event.rev > 0 && event.rev <= knownRev {
            return
        }

        // Ignore own-device non-sent deleted echoes (e.g. a local clear PUT whose WS frame arrives before
        // its HTTP response): advance rev watermark only and never wipe local slash/context chips or typing.
        let isOwnEcho = !event.updatedByDeviceId.isEmpty && event.updatedByDeviceId == deviceId
        let isSentTombstone = event.deleted && event.deletedReason == "sent"
        if event.deleted && isOwnEcho && !isSentTombstone {
            if event.rev > knownRev {
                revByScope[scopeKey] = event.rev
            }
            knownActiveServerScopes.remove(scopeKey)
            schedulePersistState()
            return
        }

        if event.deleted {
            let tombstone = RoamingDraft(
                scopeKey: scopeKey,
                rev: event.rev,
                globalRev: event.globalRev,
                text: "",
                updatedAtMs: event.updatedAtMs,
                updatedByDeviceId: event.updatedByDeviceId,
                updatedByDeviceLabel: event.updatedByDeviceLabel,
                deleted: true,
                deletedReason: event.deletedReason,
                sentTextHash: event.sentTextHash,
                sentAttachmentIds: event.sentAttachmentIds
            )
            handleRemoteDeletedDraft(tombstone, scopeKey: scopeKey, localKey: localKey)
            return
        }

        guard let baseURL = AppSettings.shared.serverURL else { return }
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let resp = try await APIClient.shared.fetchRoamingDraft(scopeKey: scopeKey, baseURL: baseURL)
                guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                self.updateServerClockOffset(resp.serverTimeMs)
                if let draft = resp.draft {
                    await self.applyIncomingRemoteDraft(draft, baseURL: baseURL, reqEpoch: reqEpoch, namespace: ns)
                }
            } catch {
                self.handleSyncError(error, context: "handleWSEvent(\(scopeKey))")
            }
        }
    }

    /// Called when `/gateway/events` connects or reconnects (`hello` frame).
    public func pullDraftsOnConnect() {
        isEndpointUnsupportedForCurrentGateway = false
        guard canSyncWithGateway else { return }
        let isIncremental = globalRev > 0
        Task { @MainActor [weak self] in
            await self?.pullDrafts(incremental: isIncremental, force: true)
        }
    }

    /// Called on app foreground (`scenePhase == .active`) or pull-to-refresh.
    public func pullIncrementalIfPaired(force: Bool = false) async {
        if let hydration = stateHydrationTask {
            await hydration.value
        }
        guard canSyncWithGateway else { return }
        let now = Date()
        if !force && now.timeIntervalSince(lastIncrementalPullAt) < 2.0 {
            return
        }
        await pullDrafts(incremental: globalRev > 0, force: force)
    }

    /// Fetches the latest remote draft for a specific conversation when opening `ChatView`.
    public func refreshScopeIfNeeded(localKey: String) async {
        guard canSyncWithGateway,
              let scopeKey = Self.scopeKey(forLocalKey: localKey),
              let baseURL = AppSettings.shared.serverURL else { return }
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        do {
            let resp = try await APIClient.shared.fetchRoamingDraft(scopeKey: scopeKey, baseURL: baseURL)
            guard GatewayRuntimeState.shared.epoch == reqEpoch, storageNamespace == ns else { return }
            updateServerClockOffset(resp.serverTimeMs)
            if let draft = resp.draft {
                await applyIncomingRemoteDraft(draft, baseURL: baseURL, reqEpoch: reqEpoch, namespace: ns)
            }
        } catch {
            handleSyncError(error, context: "refreshScope(\(scopeKey))")
        }
    }

    func pullDrafts(incremental: Bool, force: Bool) async {
        guard canSyncWithGateway, let baseURL = AppSettings.shared.serverURL else { return }
        if let existing = pullTask {
            if !force {
                await existing.value
                return
            }
            await existing.value
        }

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        let since: UInt64? = incremental ? globalRev : nil

        let task = Task<Void, Never> { @MainActor [weak self] in
            guard let self else { return }
            do {
                var effectiveSince = since
                var resp = try await APIClient.shared.fetchRoamingDrafts(
                    sinceRev: effectiveSince,
                    includeDeleted: false,
                    baseURL: baseURL
                )
                guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }

                // Gateway draft store reset/recreation recovery: server globalRev regressed below local watermark.
                if let requestedSince = effectiveSince, resp.globalRev < requestedSince {
                    print("ℹ️ [RoamingDrafts] Server globalRev regressed (\(resp.globalRev) < \(requestedSince)); resetting watermarks for full re-pull")
                    self.resetWatermarksForServerStoreReset()
                    effectiveSince = nil
                    resp = try await APIClient.shared.fetchRoamingDrafts(
                        sinceRev: nil,
                        includeDeleted: false,
                        baseURL: baseURL
                    )
                    guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                }

                self.isEndpointUnsupportedForCurrentGateway = false
                if resp.cloudDraftSend == true {
                    self.supportsCloudDraftSend = true
                }
                if resp.btwMediaAttachmentIds == true {
                    self.supportsBtwMediaAttachmentIds = true
                }
                self.lastIncrementalPullAt = Date()
                self.updateServerClockOffset(resp.serverTimeMs)
                self.advanceGlobalRev(resp.globalRev)

                let ordered = resp.drafts.values.sorted { $0.updatedAtMs < $1.updatedAtMs }
                for draft in ordered {
                    guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                    await self.applyIncomingRemoteDraft(draft, baseURL: baseURL, reqEpoch: reqEpoch, namespace: ns)
                }

                // On a full snapshot pull, reconcile any previously active server drafts that vanished remotely.
                if effectiveSince == nil {
                    let liveRemoteScopes = Set(resp.drafts.keys)
                    let vanished = self.knownActiveServerScopes.subtracting(liveRemoteScopes)
                    for scope in vanished {
                        guard !self.dirtyScopes.contains(scope), self.focusedScopeKey != scope else { continue }
                        if let localKey = Self.localKey(forScopeKey: scope) {
                            self.applyRemoteTombstone(
                                scopeKey: scope,
                                localKey: localKey,
                                rev: self.revByScope[scope] ?? 0,
                                globalRev: resp.globalRev,
                                reason: "cleared"
                            )
                        }
                    }
                }

                self.schedulePersistState()

                // Flush any offline dirty scopes that are not blocked by an active conflict.
                let pendingDirty = Array(self.dirtyScopes).filter { self.pendingConflictByScope[$0] == nil }
                for scope in pendingDirty {
                    guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                    await self.pushDraft(scopeKey: scope, force: false)
                }
            } catch {
                self.handleSyncError(error, context: "pullDrafts(sinceRev:\(since.map(String.init) ?? "nil"))")
            }
        }
        pullTask = task
        await task.value
        if pullTask == task {
            pullTask = nil
        }
    }

    // MARK: - Pushing Drafts (`PUT /gateway/drafts`)

    struct LocalDraftSnapshot {
        let text: String
        let images: [Data]
        let files: [DraftFile]
        let attachments: [RoamingDraftAttachment]
        let removedAttachmentIds: [String]
        let workspaceUri: String
        let workspaceName: String
        let title: String
        let hasPendingUploads: Bool
        let hasLocalComposerTokens: Bool

        /// True when any gateway-synced draft content (text or media/file attachments) is present locally.
        var hasSyncedContent: Bool {
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                || !attachments.isEmpty
                || !images.isEmpty
                || !files.isEmpty
        }

        var isEmpty: Bool {
            !hasSyncedContent && !hasLocalComposerTokens
        }
    }

    /// Protects a draft freshly restored by Undo/Revert or Edit Queued Message against stale "sent"
    /// tombstones (including matching `sentTextHash` / `lastSubmittedSnapshot`), and pushes it
    /// authoritatively with `force: true` so it never disappears when WS tombstones or debounced PUTs arrive.
    public func markRestoredFromUndo(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return }
        undoRestoreGraceUntilByScope[scopeKey] = Date().addingTimeInterval(8.0)
        lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
        lastPushedSignatureByScope.removeValue(forKey: scopeKey)
        debounceTasksByScope.removeValue(forKey: scopeKey)?.cancel()
        pendingConflictByScope.removeValue(forKey: scopeKey)
        recordDirtyStartIfNeeded(scopeKey: scopeKey, forceRefresh: true)
        localEditGenByScope[scopeKey] = (localEditGenByScope[scopeKey] ?? 0) &+ 1
        dirtyScopes.insert(scopeKey)
    }

    public func forcePushRestoredDraft(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return }
        undoRestoreGraceUntilByScope[scopeKey] = Date().addingTimeInterval(8.0)
        lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
        lastPushedSignatureByScope.removeValue(forKey: scopeKey)
        debounceTasksByScope.removeValue(forKey: scopeKey)?.cancel()
        pendingConflictByScope.removeValue(forKey: scopeKey)
        recordDirtyStartIfNeeded(scopeKey: scopeKey, forceRefresh: true)
        dirtyScopes.insert(scopeKey)

        // Avoid pushing a destructive `clear: true` PUT when the restored item only contains
        // local composer tokens (e.g. slash-command-only queued item with empty text & no media).
        let snap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        guard snap.hasSyncedContent else { return }

        if inFlightPushScopes.contains(scopeKey) {
            pendingRepushScopes.insert(scopeKey)
            pendingForceRepushScopes.insert(scopeKey)
            return
        }
        scheduledForcePushScopes.insert(scopeKey)
        Task { @MainActor [weak self] in
            guard let self else { return }
            self.scheduledForcePushScopes.remove(scopeKey)
            await self.pushDraft(scopeKey: scopeKey, force: true)
        }
    }

    public func isWithinRestoreGrace(localKey: String) -> Bool {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return false }
        return isWithinUndoRestoreGrace(scopeKey: scopeKey)
    }

    func isWithinUndoRestoreGrace(scopeKey: String) -> Bool {
        guard let until = undoRestoreGraceUntilByScope[scopeKey] else { return false }
        if Date().timeIntervalSinceReferenceDate < until.timeIntervalSinceReferenceDate { return true }
        undoRestoreGraceUntilByScope.removeValue(forKey: scopeKey)
        return false
    }

    func pushDraft(
        scopeKey: String,
        force: Bool,
        overrideBaseRev: UInt64? = nil,
        overrideText: String? = nil,
        overrideAttachments: [RoamingDraftAttachment]? = nil,
        allowSentRebase: Bool = true
    ) async {
        guard canSyncWithGateway,
              let localKey = Self.localKey(forScopeKey: scopeKey),
              let baseURL = AppSettings.shared.serverURL else {
            return
        }

        if inFlightPushScopes.contains(scopeKey) {
            pendingRepushScopes.insert(scopeKey)
            if force {
                pendingForceRepushScopes.insert(scopeKey)
            }
            return
        }

        // If an unresolved conflict exists for this scope, never silently push non-force updates over it.
        if !force && pendingConflictByScope[scopeKey] != nil {
            return
        }

        let snapshot = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)

        // Retry uploading any local draft images that were added while offline or whose upload failed earlier.
        if !snapshot.images.isEmpty {
            let scopeRecs = imageRecordsByScope[scopeKey] ?? []
            for imgData in snapshot.images {
                let hash = Self.sha256Hex(imgData)
                let hasUploaded = scopeRecs.contains(where: { $0.localHash == hash })
                    || imageRecordByLocalHash[hash] != nil
                    || uploadedImageByLocalHash[hash] != nil
                if !hasUploaded && inFlightImageUploads[hash] == nil {
                    startEagerImageUpload(scopeKey: scopeKey, localKey: localKey, imageData: imgData, localHash: hash)
                }
            }
        }

        let textToSend = overrideText ?? snapshot.text
        let attachmentsToSend = overrideAttachments ?? snapshot.attachments
        let removedToSend = force ? [] : snapshot.removedAttachmentIds
        let isEmptyPayload = textToSend.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && attachmentsToSend.isEmpty

        // Never push empty drafts that don't exist on the server (or while local images/files are still uploading).
        if isEmptyPayload {
            if snapshot.hasPendingUploads {
                return
            }
            if !force && !knownActiveServerScopes.contains(scopeKey) && (revByScope[scopeKey] ?? 0) == 0 {
                dirtyScopes.remove(scopeKey)
                return
            }
        } else if textToSend.utf8.count > Self.maxRoamingDraftTextBytes {
            // Gateway /gateway/drafts rejects draft text > 512 KB with HTTP 413.
            // Keep oversized drafts preserved locally (and dirty so remote pulls never overwrite them)
            // without repeatedly uploading payloads guaranteed to fail.
            return
        }

        let baseRev = overrideBaseRev ?? revByScope[scopeKey] ?? 0
        let signature = "\(baseRev)|\(force)|\(isEmptyPayload)|\(textToSend)|\(attachmentsToSend.map(\.attachmentId).joined(separator: ","))|\(removedToSend.joined(separator: ","))|\(snapshot.workspaceUri)|\(snapshot.workspaceName)"
        if !force && lastPushedSignatureByScope[scopeKey] == signature {
            dirtyScopes.remove(scopeKey)
            return
        }

        // Preserve Desktop richText sidecar only when canonical text hash still matches.
        let matchingRichText: RoamingDraftRichText? = {
            guard let rt = richTextByScope[scopeKey] else { return nil }
            let h = Self.textHash(textToSend)
            if let base = rt.baseTextHash, !base.isEmpty, base != h {
                return nil
            }
            return rt
        }()

        let req = DraftPutRequest(
            scopeKey: scopeKey,
            baseRev: baseRev,
            deviceId: deviceId,
            deviceLabel: deviceLabel,
            text: textToSend,
            richText: matchingRichText,
            attachments: attachmentsToSend.isEmpty ? nil : attachmentsToSend,
            removedAttachmentIds: removedToSend.isEmpty ? nil : removedToSend,
            workspaceUri: snapshot.workspaceUri.isEmpty ? nil : snapshot.workspaceUri,
            workspaceName: snapshot.workspaceName.isEmpty ? nil : snapshot.workspaceName,
            title: snapshot.title.isEmpty ? nil : snapshot.title,
            force: force ? true : nil,
            clear: isEmptyPayload ? true : nil,
            reason: isEmptyPayload ? "cleared" : nil
        )

        let editGenAtStart = localEditGenByScope[scopeKey] ?? 0
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        inFlightPushScopes.insert(scopeKey)
        defer {
            inFlightPushScopes.remove(scopeKey)
            if pendingRepushScopes.remove(scopeKey) != nil {
                let retryForce = pendingForceRepushScopes.remove(scopeKey) != nil
                Task { @MainActor [weak self] in
                    await self?.pushDraft(scopeKey: scopeKey, force: retryForce)
                }
            }
        }

        do {
            let resp = try await APIClient.shared.putRoamingDraft(req, baseURL: baseURL)
            guard GatewayRuntimeState.shared.epoch == reqEpoch, storageNamespace == ns else { return }
            isEndpointUnsupportedForCurrentGateway = false

            if resp.isSupersededBySent {
                let serverRev = resp.draft?.rev ?? (baseRev + 1)
                let tomb = resp.draft ?? RoamingDraft(
                    scopeKey: scopeKey,
                    rev: serverRev,
                    globalRev: resp.globalRev,
                    text: "",
                    deleted: true,
                    deletedReason: "sent"
                )
                if allowSentRebase && !isEmptyPayload && shouldPreserveActivelyTypedDraftAgainstSent(tomb, scopeKey: scopeKey, localKey: localKey, snapshot: snapshot) {
                    // A fresh post-send draft, active diverged typing, share delivery, or undo-restored prompt
                    // pushed with a stale baseRev against a sent tombstone: adopt its rev and rebase-push once.
                    revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, serverRev)
                    shareProtectedScopes.remove(scopeKey)
                    dirtyScopes.insert(scopeKey)
                    schedulePersistState()
                    let retryForce = isWithinUndoRestoreGrace(scopeKey: scopeKey)
                    Task { @MainActor [weak self] in
                        await self?.pushDraft(scopeKey: scopeKey, force: retryForce, allowSentRebase: false)
                    }
                    return
                }
                // Rule 2: Authoritative Sent Tombstone — immediately clear local draft everywhere!
                applyRemoteTombstone(
                    scopeKey: scopeKey,
                    localKey: localKey,
                    rev: serverRev,
                    globalRev: resp.globalRev,
                    reason: tomb.deletedReason.isEmpty ? "sent" : tomb.deletedReason
                )
                return
            }

            if resp.isConflict {
                // Rule 3: Non-destructive 409 Conflict — NEVER overwrite user's typing; surface sleek banner!
                guard let serverDraft = resp.serverDraft else { return }
                let mergedAtts = resp.mergedAttachments ?? Self.mergeAttachmentsORSet(
                    serverAttachments: serverDraft.attachments,
                    serverRemoved: serverDraft.removedAttachmentIds,
                    clientAttachments: attachmentsToSend,
                    clientRemoved: removedToSend
                )
                let latestLocalText = currentLocalText(forLocalKey: localKey)
                pendingConflictByScope[scopeKey] = DraftConflictState(
                    scopeKey: scopeKey,
                    localText: latestLocalText,
                    localAttachments: attachmentsToSend,
                    remoteDraft: serverDraft,
                    mergedAttachments: mergedAtts
                )
                syncTick &+= 1
                return
            }

            // 200 OK ("ok" or "merged")
            if resp.cloudDraftSend == true {
                supportsCloudDraftSend = true
            }
            if resp.btwMediaAttachmentIds == true {
                supportsBtwMediaAttachmentIds = true
            }
            if let saved = resp.draft {
                revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, saved.rev)
                if saved.deleted {
                    knownActiveServerScopes.remove(scopeKey)
                } else {
                    knownActiveServerScopes.insert(scopeKey)
                }
                recordSyncedServerDraftState(saved, scopeKey: scopeKey)
                lastPushedSignatureByScope[scopeKey] = signature
                if force {
                    pendingConflictByScope.removeValue(forKey: scopeKey)
                }
                let editedDuringFlight = (localEditGenByScope[scopeKey] ?? 0) != editGenAtStart
                if !editedDuringFlight {
                    clearLocalDirtyTracking(scopeKey: scopeKey)
                    removedAttachmentIdsByScope[scopeKey] = saved.removedAttachmentIds
                }

                // Rule 3 auto-merged (prefix extension or OR-Set attachment union): adopt merged server result safely.
                if resp.isMerged && !saved.deleted {
                    if !editedDuringFlight {
                        await adoptRemoteDraftSilently(saved, localKey: localKey, baseURL: baseURL, reqEpoch: reqEpoch, namespace: ns)
                    } else {
                        // User kept typing during the PUT: schedule another push on top of the new rev without disrupting typing.
                        pendingRepushScopes.insert(scopeKey)
                    }
                }
            } else if isEmptyPayload {
                knownActiveServerScopes.remove(scopeKey)
                if (localEditGenByScope[scopeKey] ?? 0) == editGenAtStart {
                    clearLocalDirtyTracking(scopeKey: scopeKey)
                }
            }
            schedulePersistState()
        } catch {
            handleSyncError(error, context: "pushDraft(\(scopeKey))")
        }
    }

    // MARK: - Applying Incoming Remote Drafts (4-Rule & Focus Protection)

    func applyIncomingRemoteDraft(
        _ remote: RoamingDraft,
        baseURL: URL,
        reqEpoch: UInt64,
        namespace: String
    ) async {
        guard GatewayRuntimeState.shared.epoch == reqEpoch, storageNamespace == namespace else { return }

        let scopeKey = remote.scopeKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !scopeKey.isEmpty, let localKey = Self.localKey(forScopeKey: scopeKey) else { return }

        let knownRev = revByScope[scopeKey] ?? 0
        if remote.rev > 0 && remote.rev < knownRev {
            return
        }

        if remote.deleted {
            // Already observed/processed this tombstone revision: NEVER re-wipe newer local edits/deliveries!
            if remote.rev > 0 && remote.rev <= knownRev {
                return
            }
            // Ignore own-device non-sent deleted echoes (e.g. from refreshScopeIfNeeded / pullDrafts racing
            // a local clear PUT): advance watermark without wiping local slash/context chips or typing.
            if !remote.updatedByDeviceId.isEmpty && remote.updatedByDeviceId == deviceId && remote.deletedReason != "sent" {
                revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
                knownActiveServerScopes.remove(scopeKey)
                schedulePersistState()
                return
            }
            handleRemoteDeletedDraft(remote, scopeKey: scopeKey, localKey: localKey)
            return
        }

        // Self-echo guard: never pop a conflict banner against our own device's writes!
        if remote.updatedByDeviceId == deviceId {
            recordSyncedServerDraftState(remote, scopeKey: scopeKey)
            if remote.rev <= (revByScope[scopeKey] ?? 0) {
                knownActiveServerScopes.insert(scopeKey)
                return
            }
            if dirtyScopes.contains(scopeKey) || inFlightPushScopes.contains(scopeKey) || focusedScopeKey == scopeKey {
                revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
                knownActiveServerScopes.insert(scopeKey)
                schedulePersistState()
                return
            }
        }

        let currentSnap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        let sameText = (currentSnap.text == remote.text)
        let sameAtts = Self.attachmentsEqual(currentSnap.attachments, remote.attachments)

        if sameText && sameAtts {
            revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
            knownActiveServerScopes.insert(scopeKey)
            recordSyncedServerDraftState(remote, scopeKey: scopeKey)
            pendingConflictByScope.removeValue(forKey: scopeKey)
            if !dirtyScopes.contains(scopeKey) {
                removedAttachmentIdsByScope[scopeKey] = remote.removedAttachmentIds
                richTextByScope[scopeKey] = remote.richText
            }
            // Ensure session entry exists locally (and refreshes workspace attribution) for remote session:* / new:* scopes.
            if Self.isSessionLikeScope(scopeKey) {
                if let existingSession = CacheManager.shared.getLocalDraftSession(id: localKey) {
                    let resolvedProject = resolveProject(
                        scopeKey: scopeKey,
                        workspaceUri: remote.workspaceUri,
                        workspaceName: remote.workspaceName,
                        fallback: existingSession.project
                    )
                    if existingSession.project.isPureChat && !resolvedProject.isPureChat {
                        let upgraded = LocalDraftSession(
                            id: existingSession.id,
                            project: resolvedProject,
                            draftText: existingSession.draftText,
                            draftImages: existingSession.draftImages,
                            draftSlashCommands: existingSession.draftSlashCommands,
                            createdAt: existingSession.createdAt,
                            updatedAt: existingSession.updatedAt
                        )
                        CacheManager.shared.saveLocalDraftSession(upgraded)
                        NotificationCenter.default.post(name: .conversationDraftChanged, object: localKey)
                    }
                } else {
                    await adoptRemoteDraftSilently(remote, localKey: localKey, baseURL: baseURL, reqEpoch: reqEpoch, namespace: namespace)
                }
            }
            return
        }

        // Rule 4: Focus protection — if user is actively editing a dirty composer (or already has a dirty conflict),
        // NEVER clobber text or disrupt typing; surface non-blocking conflict banner!
        let isFocused = (focusedScopeKey == scopeKey)
        let isDirty = dirtyScopes.contains(scopeKey)
        let hasUnsyncedLocalDraft = isDirty && (currentSnap.hasSyncedContent || (revByScope[scopeKey] ?? 0) > 0)

        if (isFocused && hasUnsyncedLocalDraft) || pendingConflictByScope[scopeKey] != nil {
            let mergedAtts = Self.mergeAttachmentsORSet(
                serverAttachments: remote.attachments,
                serverRemoved: remote.removedAttachmentIds,
                clientAttachments: currentSnap.attachments,
                clientRemoved: currentSnap.removedAttachmentIds
            )
            pendingConflictByScope[scopeKey] = DraftConflictState(
                scopeKey: scopeKey,
                localText: currentSnap.text,
                localAttachments: currentSnap.attachments,
                remoteDraft: remote,
                mergedAttachments: mergedAtts
            )
            syncTick &+= 1
            return
        }

        // Protect freshly restored drafts (Undo / Edit Queued Message) from being overwritten
        // by a concurrent remote draft fetch before the force-push completes.
        if isWithinUndoRestoreGrace(scopeKey: scopeKey) {
            revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
            dirtyScopes.insert(scopeKey)
            schedulePersistState()
            return
        }

        // Unfocused or clean scope: silently adopt remote draft + attachments + LocalDraftSession!
        await adoptRemoteDraftSilently(remote, localKey: localKey, baseURL: baseURL, reqEpoch: reqEpoch, namespace: namespace)
    }

    func adoptRemoteDraftSilently(
        _ remote: RoamingDraft,
        localKey: String,
        baseURL: URL,
        reqEpoch: UInt64,
        namespace: String
    ) async {
        let scopeKey = remote.scopeKey
        let editGenBeforeDownload = localEditGenByScope[scopeKey] ?? 0

        // 1. Download any missing image thumbnails before mutating local draft state.
        let (adoptedImages, adoptedImageRecords) = await hydrateImageAttachments(
            remote.attachments.filter(\.isImage),
            existingLocalImages: currentLocalImages(forLocalKey: localKey),
            existingRecords: imageRecordsByScope[scopeKey] ?? [],
            baseURL: baseURL
        )

        guard GatewayRuntimeState.shared.epoch == reqEpoch, storageNamespace == namespace else { return }

        if isWithinUndoRestoreGrace(scopeKey: scopeKey) {
            revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
            dirtyScopes.insert(scopeKey)
            schedulePersistState()
            return
        }

        // Re-check focus/dirty after async thumbnail downloads so we never overwrite typing started mid-download.
        if (localEditGenByScope[scopeKey] ?? 0) != editGenBeforeDownload,
           focusedScopeKey == scopeKey,
           dirtyScopes.contains(scopeKey) {
            let snap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
            let mergedAtts = Self.mergeAttachmentsORSet(
                serverAttachments: remote.attachments,
                serverRemoved: remote.removedAttachmentIds,
                clientAttachments: snap.attachments,
                clientRemoved: snap.removedAttachmentIds
            )
            pendingConflictByScope[scopeKey] = DraftConflictState(
                scopeKey: scopeKey,
                localText: snap.text,
                localAttachments: snap.attachments,
                remoteDraft: remote,
                mergedAttachments: mergedAtts
            )
            syncTick &+= 1
            return
        }

        // 2. Map non-image attachments to uploaded `DraftFile` items, preserving any matching local entries
        //    and any in-flight local uploads (e.g. files just attached from ShareInbox or document picker).
        let existingFiles = liveViewModel(forLocalKey: localKey)?.selectedFiles ?? DraftFileStore.shared.load(key: localKey)
        let mappedRemoteFiles = mapRemoteFilesToDraftFiles(
            remote.attachments.filter { !$0.isImage },
            existingFiles: existingFiles
        )
        let remoteFileAttIds = Set(mappedRemoteFiles.compactMap { $0.attachmentId?.lowercased() })
        let inFlightLocalFiles = existingFiles.filter { f in
            let isInFlight = (f.state == .compressing || f.state == .pending || f.state == .uploading)
            guard isInFlight else { return false }
            if let attId = f.attachmentId?.lowercased(), remoteFileAttIds.contains(attId) { return false }
            return true
        }
        let adoptedFiles = mappedRemoteFiles + inFlightLocalFiles

        let hasLocalDirtyMediaGuard = dirtyScopes.contains(scopeKey) || shareProtectedScopes.contains(scopeKey)
        let pendingLocalImages: [Data] = {
            guard hasLocalDirtyMediaGuard else { return [] }
            let currentImages = currentLocalImages(forLocalKey: localKey)
            guard !currentImages.isEmpty else { return [] }
            let adoptedHashes = Set(adoptedImageRecords.map(\.localHash))
            let scopeImageRecs = imageRecordsByScope[scopeKey] ?? []
            return currentImages.filter { data in
                let h = Self.sha256Hex(data)
                if adoptedHashes.contains(h) { return false }
                let isUploading = inFlightImageUploads[h] != nil || (
                    !scopeImageRecs.contains(where: { $0.localHash == h })
                    && imageRecordByLocalHash[h] == nil
                    && uploadedImageByLocalHash[h] == nil
                )
                return isUploading
            }
        }()
        let finalImages = adoptedImages + pendingLocalImages

        // 3. Apply atomically under re-entrancy guard.
        isApplyingRemoteUpdateScopes.insert(scopeKey)
        defer { isApplyingRemoteUpdateScopes.remove(scopeKey) }

        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        let hasPendingLocalAttachments = !inFlightLocalFiles.isEmpty || !pendingLocalImages.isEmpty
        if hasPendingLocalAttachments {
            dirtyScopes.insert(scopeKey)
        } else {
            clearLocalDirtyTracking(scopeKey: scopeKey)
        }
        pendingConflictByScope.removeValue(forKey: scopeKey)
        revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
        knownActiveServerScopes.insert(scopeKey)
        recordSyncedServerDraftState(remote, scopeKey: scopeKey)
        removedAttachmentIdsByScope[scopeKey] = remote.removedAttachmentIds
        imageRecordsByScope[scopeKey] = adoptedImageRecords
        richTextByScope[scopeKey] = remote.richText
        for rec in adoptedImageRecords {
            imageRecordByLocalHash[rec.localHash] = rec
        }

        let updatedDate = remote.updatedAtMs > 0
            ? Date(timeIntervalSince1970: Double(remote.updatedAtMs) / 1000.0)
            : Date()

        // Persist files & images FIRST so `CacheManager.saveDraft` / `saveLocalDraftSession` see non-empty attachments.
        DraftFileStore.shared.save(key: localKey, files: adoptedFiles)
        CacheManager.shared.saveDraftImages(key: localKey, images: finalImages)

        if remote.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            CacheManager.shared.clearTextDraft(key: localKey)
        } else {
            CacheManager.shared.saveDraft(key: localKey, text: remote.text)
        }
        CacheManager.shared.recordDraftDate(key: localKey, date: updatedDate)

        if Self.isSessionLikeScope(scopeKey) {
            let existingSession = CacheManager.shared.getLocalDraftSession(id: localKey)
            let resolvedProject = resolveProject(
                scopeKey: scopeKey,
                workspaceUri: remote.workspaceUri,
                workspaceName: remote.workspaceName,
                fallback: existingSession?.project
            )
            let session = LocalDraftSession(
                id: localKey,
                project: resolvedProject,
                draftText: remote.text,
                draftImages: finalImages,
                draftSlashCommands: existingSession?.draftSlashCommands ?? [],
                createdAt: existingSession?.createdAt ?? updatedDate,
                updatedAt: updatedDate
            )
            CacheManager.shared.saveLocalDraftSession(session)
        }

        // Update any live open ChatViewModel seamlessly.
        if let vm = liveViewModel(forLocalKey: localKey) {
            vm.applyRemoteDraft(
                text: remote.text,
                images: finalImages,
                files: adoptedFiles,
                workspaceUri: remote.workspaceUri,
                workspaceName: remote.workspaceName
            )
        }

        let sig = "\(remote.rev)|false|false|\(remote.text)|\(remote.attachments.map(\.attachmentId).joined(separator: ","))|\(remote.removedAttachmentIds.joined(separator: ","))|\(remote.workspaceUri)|\(remote.workspaceName)"
        lastPushedSignatureByScope[scopeKey] = sig

        NotificationCenter.default.post(name: .conversationDraftChanged, object: localKey)
        syncTick &+= 1
        schedulePersistState()
    }

    func handleRemoteDeletedDraft(_ remote: RoamingDraft, scopeKey: String, localKey: String) {
        let currentSnap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        let isSent = (remote.deletedReason == "sent")
        if isSent {
            if shouldPreserveActivelyTypedDraftAgainstSent(remote, scopeKey: scopeKey, localKey: localKey, snapshot: currentSnap) {
                revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
                dirtyScopes.insert(scopeKey)
                schedulePersistState()
                guard currentSnap.hasSyncedContent else { return }
                if isWithinUndoRestoreGrace(scopeKey: scopeKey) {
                    if inFlightPushScopes.contains(scopeKey) {
                        pendingRepushScopes.insert(scopeKey)
                        pendingForceRepushScopes.insert(scopeKey)
                    } else if !scheduledForcePushScopes.contains(scopeKey) {
                        scheduledForcePushScopes.insert(scopeKey)
                        Task { @MainActor [weak self] in
                            guard let self else { return }
                            self.scheduledForcePushScopes.remove(scopeKey)
                            await self.pushDraft(scopeKey: scopeKey, force: true, allowSentRebase: false)
                        }
                    }
                } else {
                    Task { @MainActor [weak self] in
                        await self?.pushDraft(scopeKey: scopeKey, force: false, allowSentRebase: false)
                    }
                }
                return
            }
            applyRemoteTombstone(
                scopeKey: scopeKey,
                localKey: localKey,
                rev: remote.rev,
                globalRev: remote.globalRev,
                reason: "sent"
            )
            return
        }

        if isWithinUndoRestoreGrace(scopeKey: scopeKey) || hasNewLocalEditsSinceSend(scopeKey: scopeKey, localKey: localKey) {
            revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
            if hasNewLocalEditsSinceSend(scopeKey: scopeKey, localKey: localKey) {
                dirtyScopes.insert(scopeKey)
                Task { @MainActor [weak self] in
                    await self?.pushDraft(scopeKey: scopeKey, force: false, allowSentRebase: false)
                }
            }
            return
        }
        let isFocusedAndDirty = (focusedScopeKey == scopeKey && dirtyScopes.contains(scopeKey))
        let hasPendingConflict = pendingConflictByScope[scopeKey] != nil

        // Protect freshly delivered shared files or brand-new local edits created AFTER an older server tombstone.
        if !currentSnap.isEmpty && shouldPreserveLocalDraftOverStaleTombstone(remote, scopeKey: scopeKey) {
            if remote.rev > 0 {
                revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, remote.rev)
                schedulePersistState()
            }
            return
        }

        if isFocusedAndDirty || hasPendingConflict {
            if currentSnap.hasSyncedContent || hasPendingConflict {
                debounceTasksByScope[scopeKey]?.cancel()
                debounceTasksByScope[scopeKey] = nil
                pendingConflictByScope[scopeKey] = DraftConflictState(
                    scopeKey: scopeKey,
                    localText: currentSnap.text,
                    localAttachments: currentSnap.attachments,
                    remoteDraft: remote,
                    mergedAttachments: currentSnap.attachments
                )
                syncTick &+= 1
                return
            }
        }
        applyRemoteTombstone(
            scopeKey: scopeKey,
            localKey: localKey,
            rev: remote.rev,
            globalRev: remote.globalRev,
            reason: remote.deletedReason.isEmpty ? "cleared" : remote.deletedReason
        )
    }

    func applyRemoteTombstone(
        scopeKey: String,
        localKey: String,
        rev: UInt64,
        globalRev: UInt64,
        reason: String
    ) {
        let clearComposerTokens = (reason == "sent" || reason == "deleted")
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        clearLocalDirtyTracking(scopeKey: scopeKey)
        if clearComposerTokens {
            localComposerTouchedAtMsByScope.removeValue(forKey: scopeKey)
        }
        pendingConflictByScope.removeValue(forKey: scopeKey)
        knownActiveServerScopes.remove(scopeKey)
        removedAttachmentIdsByScope.removeValue(forKey: scopeKey)
        imageRecordsByScope.removeValue(forKey: scopeKey)
        richTextByScope.removeValue(forKey: scopeKey)
        lastPushedSignatureByScope.removeValue(forKey: scopeKey)
        if rev > 0 {
            revByScope[scopeKey] = max(revByScope[scopeKey] ?? 0, rev)
        }

        isApplyingRemoteUpdateScopes.insert(scopeKey)
        defer { isApplyingRemoteUpdateScopes.remove(scopeKey) }

        let vm = liveViewModel(forLocalKey: localKey)
        if let vm {
            vm.clearFromRemoteTombstone(clearComposerTokens: clearComposerTokens)
        }
        let preserveLocalSlashSession: Bool = {
            guard !clearComposerTokens, Self.isSessionLikeScope(scopeKey) else { return false }
            if let vm, !vm.selectedSlashCommands.isEmpty || !vm.selectedContextItems.isEmpty {
                return true
            }
            if let session = CacheManager.shared.getLocalDraftSession(id: localKey),
               !session.draftSlashCommands.isEmpty {
                return true
            }
            return false
        }()
        if preserveLocalSlashSession {
            CacheManager.shared.clearTextDraft(key: localKey)
            CacheManager.shared.clearDraftImages(key: localKey)
            DraftFileStore.shared.clear(key: localKey)
        } else if Self.isSessionLikeScope(scopeKey) {
            CacheManager.shared.deleteLocalDraftSession(id: localKey)
        } else {
            CacheManager.shared.clearDraft(key: localKey)
        }
        NotificationCenter.default.post(name: .conversationDraftChanged, object: localKey)
        syncTick &+= 1
        schedulePersistState()
    }

    // MARK: - Conflict Resolution Actions (3 Banner Buttons)

    /// User tapped **"使用远端版本"**: discards local divergence and adopts the remote draft completely.
    public func resolveConflictUseRemote(scopeKey: String) {
        guard let conflict = pendingConflictByScope.removeValue(forKey: scopeKey),
              let localKey = Self.localKey(forScopeKey: scopeKey) else {
            return
        }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        dirtyScopes.remove(scopeKey)
        removedAttachmentIdsByScope.removeValue(forKey: scopeKey)
        syncTick &+= 1

        if conflict.remoteDraft.deleted {
            applyRemoteTombstone(
                scopeKey: scopeKey,
                localKey: localKey,
                rev: conflict.remoteDraft.rev,
                globalRev: conflict.remoteDraft.globalRev,
                reason: conflict.remoteDraft.deletedReason ?? "cleared"
            )
            return
        }

        guard let baseURL = AppSettings.shared.serverURL else {
            // Even offline, apply the text & file metadata already in `conflict.remoteDraft`.
            let reqEpoch = GatewayRuntimeState.shared.epoch
            let ns = storageNamespace
            Task { @MainActor [weak self] in
                guard let self else { return }
                let fallbackURL = URL(string: "http://127.0.0.1")!
                await self.adoptRemoteDraftSilently(conflict.remoteDraft, localKey: localKey, baseURL: fallbackURL, reqEpoch: reqEpoch, namespace: ns)
            }
            return
        }
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        Task { @MainActor [weak self] in
            await self?.adoptRemoteDraftSilently(conflict.remoteDraft, localKey: localKey, baseURL: baseURL, reqEpoch: reqEpoch, namespace: ns)
        }
    }

    /// User tapped **"保留当前并覆盖"**: force-pushes the current local composer text & attachments over the server revision.
    public func resolveConflictKeepLocal(scopeKey: String) {
        guard let conflict = pendingConflictByScope.removeValue(forKey: scopeKey) else {
            return
        }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        dirtyScopes.insert(scopeKey)
        syncTick &+= 1

        Task { @MainActor [weak self] in
            await self?.pushDraft(
                scopeKey: scopeKey,
                force: true,
                overrideBaseRev: conflict.remoteDraft.rev
            )
        }
    }

    /// User tapped **"合并两版"**: divider-concatenates local & remote text + applies OR-Set `mergedAttachments` -> `force: true` PUT.
    public func resolveConflictMerge(scopeKey: String) {
        guard let conflict = pendingConflictByScope.removeValue(forKey: scopeKey),
              let localKey = Self.localKey(forScopeKey: scopeKey) else {
            return
        }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        syncTick &+= 1

        let localTextNow = currentLocalText(forLocalKey: localKey)
        let mergedText = Self.mergeTextsWithDivider(
            localText: localTextNow,
            remoteText: conflict.remoteDraft.text,
            remoteDeviceLabel: conflict.remoteDeviceLabel
        )
        let currentSnap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        let mergedAttachments = Self.mergeAttachmentsORSet(
            serverAttachments: conflict.remoteDraft.attachments,
            serverRemoved: conflict.remoteDraft.removedAttachmentIds,
            clientAttachments: currentSnap.attachments,
            clientRemoved: currentSnap.removedAttachmentIds
        )

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        let baseURL = AppSettings.shared.serverURL

        Task { @MainActor [weak self] in
            guard let self else { return }
            let existingImages = self.currentLocalImages(forLocalKey: localKey)
            let existingRecords = self.imageRecordsByScope[scopeKey] ?? []

            let (hydratedImages, hydratedRecords): ([Data], [DraftImageAttachmentRecord])
            if let baseURL {
                (hydratedImages, hydratedRecords) = await self.hydrateImageAttachments(
                    mergedAttachments.filter(\.isImage),
                    existingLocalImages: existingImages,
                    existingRecords: existingRecords,
                    baseURL: baseURL
                )
            } else {
                (hydratedImages, hydratedRecords) = (existingImages, existingRecords)
            }
            guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }

            let existingFiles = DraftFileStore.shared.load(key: localKey)
            let mergedFiles = self.mapRemoteFilesToDraftFiles(
                mergedAttachments.filter { !$0.isImage },
                existingFiles: existingFiles
            )

            // Apply merged draft locally immediately.
            self.isApplyingRemoteUpdateScopes.insert(scopeKey)
            self.imageRecordsByScope[scopeKey] = hydratedRecords
            self.removedAttachmentIdsByScope[scopeKey] = []
            for rec in hydratedRecords {
                self.imageRecordByLocalHash[rec.localHash] = rec
            }
            DraftFileStore.shared.save(key: localKey, files: mergedFiles)
            CacheManager.shared.saveDraftImages(key: localKey, images: hydratedImages)
            if mergedText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                CacheManager.shared.clearTextDraft(key: localKey)
            } else {
                CacheManager.shared.saveDraft(key: localKey, text: mergedText)
            }
            CacheManager.shared.recordDraftDate(key: localKey)

            if let vm = self.liveViewModel(forLocalKey: localKey) {
                vm.applyRemoteDraft(
                    text: mergedText,
                    images: hydratedImages,
                    files: mergedFiles,
                    workspaceUri: conflict.remoteDraft.workspaceUri,
                    workspaceName: conflict.remoteDraft.workspaceName
                )
            }
            self.isApplyingRemoteUpdateScopes.remove(scopeKey)
            NotificationCenter.default.post(name: .conversationDraftChanged, object: localKey)

            self.dirtyScopes.insert(scopeKey)
            await self.pushDraft(
                scopeKey: scopeKey,
                force: true,
                overrideBaseRev: conflict.remoteDraft.rev,
                overrideText: mergedText,
                overrideAttachments: mergedAttachments
            )
        }
    }

    // MARK: - Thumbnail Hydration & File Mapping

    func hydrateImageAttachments(
        _ remoteImages: [RoamingDraftAttachment],
        existingLocalImages: [Data],
        existingRecords: [DraftImageAttachmentRecord],
        baseURL: URL
    ) async -> ([Data], [DraftImageAttachmentRecord]) {
        guard !remoteImages.isEmpty else { return ([], []) }

        var localByHash: [String: Data] = [:]
        for img in existingLocalImages {
            localByHash[Self.sha256Hex(img)] = img
        }
        var recordByAttId: [String: DraftImageAttachmentRecord] = [:]
        for rec in existingRecords {
            recordByAttId[rec.attachment.attachmentId.lowercased()] = rec
        }

        var resultImages: [Data] = []
        var resultRecords: [DraftImageAttachmentRecord] = []

        for att in remoteImages {
            let attId = att.attachmentId.lowercased()
            // 1. Already present locally in this scope?
            if let existingRec = recordByAttId[attId], let existingBytes = localByHash[existingRec.localHash] {
                resultImages.append(existingBytes)
                resultRecords.append(existingRec)
                continue
            }
            // 2. Check cached thumbnail on disk (`roaming_att_thumbs/<id>.jpg`).
            if let cached = loadCachedThumbnail(attachmentId: attId) {
                let hash = Self.sha256Hex(cached)
                let rec = DraftImageAttachmentRecord(localHash: hash, attachment: att, isThumbnailOnly: true)
                resultImages.append(cached)
                resultRecords.append(rec)
                continue
            }
            // 3. Download via `GET /api/v1/attachments/{id}?preview=thumb` (fallback to full bytes).
            if let downloaded = await downloadAttachmentThumbnail(attachmentId: attId, baseURL: baseURL) {
                saveCachedThumbnail(attachmentId: attId, data: downloaded)
                let hash = Self.sha256Hex(downloaded)
                let rec = DraftImageAttachmentRecord(localHash: hash, attachment: att, isThumbnailOnly: true)
                resultImages.append(downloaded)
                resultRecords.append(rec)
            }
        }

        return (resultImages, resultRecords)
    }

    func downloadAttachmentThumbnail(attachmentId: String, baseURL: URL) async -> Data? {
        if let existing = inFlightThumbDownloads[attachmentId] {
            return await existing.value
        }
        let task = Task<Data?, Never> {
            do {
                let data = try await APIClient.shared.fetchAttachmentData(
                    id: attachmentId,
                    preview: "thumb",
                    baseURL: baseURL
                )
                if !data.isEmpty, UIImage(data: data) != nil {
                    return data
                }
            } catch {
                // Fall back to full attachment bytes when preview transcoding is unavailable.
            }
            do {
                let full = try await APIClient.shared.fetchAttachmentData(
                    id: attachmentId,
                    preview: nil,
                    baseURL: baseURL
                )
                if !full.isEmpty, UIImage(data: full) != nil {
                    return full
                }
            } catch {
                print("⚠️ [RoamingDrafts] failed to download image attachment \(attachmentId): \(error.localizedDescription)")
            }
            return nil
        }
        inFlightThumbDownloads[attachmentId] = task
        let data = await task.value
        inFlightThumbDownloads.removeValue(forKey: attachmentId)
        return data
    }

    func safeThumbnailURL(for attachmentId: String) -> URL? {
        let trimmed = attachmentId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed.count <= 128 else { return nil }
        guard trimmed.unicodeScalars.allSatisfy({
            ($0.value >= 48 && $0.value <= 57) ||  // 0-9
            ($0.value >= 65 && $0.value <= 90) ||  // A-Z
            ($0.value >= 97 && $0.value <= 122) || // a-z
            $0 == "-" || $0 == "_"
        }) else {
            return nil
        }
        let dir = thumbDir(forNamespace: storageNamespace).standardizedFileURL
        let candidate = dir.appendingPathComponent("\(trimmed).jpg").standardizedFileURL
        let dirPrefix = dir.path.hasSuffix("/") ? dir.path : dir.path + "/"
        guard candidate.path.hasPrefix(dirPrefix) else { return nil }
        return candidate
    }

    func loadCachedThumbnail(attachmentId: String) -> Data? {
        guard let fileURL = safeThumbnailURL(for: attachmentId),
              let data = try? Data(contentsOf: fileURL),
              !data.isEmpty else {
            return nil
        }
        return data
    }

    func saveCachedThumbnail(attachmentId: String, data: Data) {
        guard let fileURL = safeThumbnailURL(for: attachmentId) else { return }
        Task.detached(priority: .utility) {
            try? data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    func mapRemoteFilesToDraftFiles(
        _ remoteFiles: [RoamingDraftAttachment],
        existingFiles: [DraftFile]
    ) -> [DraftFile] {
        var existingByAttId: [String: DraftFile] = [:]
        for f in existingFiles {
            if let attId = f.attachmentId?.lowercased(), !attId.isEmpty {
                existingByAttId[attId] = f
            }
        }

        var result: [DraftFile] = []
        var seenIds = Set<String>()
        for att in remoteFiles {
            let attId = att.attachmentId.lowercased()
            guard !attId.isEmpty, seenIds.insert(attId).inserted else { continue }
            if var existing = existingByAttId[attId] {
                existing.state = .done
                existing.progress = 1
                existing.error = nil
                if existing.mimeType == nil { existing.mimeType = att.mimeType }
                if existing.sha256 == nil { existing.sha256 = att.sha256 }
                if existing.gatewayPath == nil { existing.gatewayPath = att.gatewayPath }
                if existing.kind == nil { existing.kind = att.kind }
                if existing.line == nil || existing.line?.isEmpty == true {
                    existing.line = Self.formatGatewayLine(for: att)
                }
                result.append(existing)
            } else {
                result.append(DraftFile(
                    id: "roam_\(attId)",
                    name: att.filename,
                    size: att.sizeBytes ?? 0,
                    fileName: "",
                    state: .done,
                    progress: 1,
                    attachmentId: attId,
                    line: Self.formatGatewayLine(for: att),
                    error: nil,
                    estimatedTokens: att.estimatedTokens.map(Int64.init),
                    mimeType: att.mimeType,
                    sha256: att.sha256,
                    gatewayPath: att.gatewayPath,
                    kind: att.kind
                ))
            }
        }
        return result
    }

    static func formatGatewayLine(for att: RoamingDraftAttachment) -> String? {
        guard let path = att.gatewayPath?.trimmingCharacters(in: .whitespacesAndNewlines), !path.isEmpty else {
            return nil
        }
        let extRaw = (att.filename as NSString).pathExtension.lowercased()
        let ext = extRaw.isEmpty ? att.kind : extRaw
        let sizeLabel = Self.humanSize(att.sizeBytes ?? 0)
        return "- \(path) (\(ext), \(sizeLabel))"
    }

    static func humanSize(_ n: Int64) -> String {
        if n >= (1 << 20) {
            return String(format: "%.1f MB", Double(n) / Double(1 << 20))
        }
        if n >= (1 << 10) {
            return "\(Int((Double(n) / Double(1 << 10)).rounded())) KB"
        }
        return "\(max(0, n)) B"
    }

    // MARK: - Local Snapshot Helpers

    func currentLocalText(forLocalKey localKey: String) -> String {
        if let vm = liveViewModel(forLocalKey: localKey) {
            return vm.inputText
        }
        let cached = CacheManager.shared.getDraft(for: localKey)
        if !cached.isEmpty { return cached }
        return CacheManager.shared.getLocalDraftSession(id: localKey)?.draftText ?? ""
    }

    func currentLocalImages(forLocalKey localKey: String) -> [Data] {
        if let vm = liveViewModel(forLocalKey: localKey) {
            return vm.selectedImageData
        }
        return CacheManager.shared.getDraftImages(for: localKey)
    }

    func buildLocalSnapshot(scopeKey: String, localKey: String) -> LocalDraftSnapshot {
        let vm = liveViewModel(forLocalKey: localKey)
        let text = currentLocalText(forLocalKey: localKey)
        let images = currentLocalImages(forLocalKey: localKey)
        let files = vm?.selectedFiles ?? DraftFileStore.shared.load(key: localKey)

        var attachments: [RoamingDraftAttachment] = []
        var seenDedup = Set<String>()
        var hasPendingImageUpload = false

        let scopeImageRecords = imageRecordsByScope[scopeKey] ?? []
        for imgData in images {
            let hash = Self.sha256Hex(imgData)
            if let rec = scopeImageRecords.first(where: { $0.localHash == hash }) ?? imageRecordByLocalHash[hash] {
                if seenDedup.insert(rec.attachment.dedupKey).inserted {
                    attachments.append(rec.attachment)
                }
            } else if let uploaded = uploadedImageByLocalHash[hash] {
                if seenDedup.insert(uploaded.dedupKey).inserted {
                    attachments.append(uploaded)
                }
            } else {
                hasPendingImageUpload = true
            }
        }

        var hasPendingFileUpload = false
        for file in files {
            if let attId = file.attachmentId?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
               file.isUploaded,
               !attId.isEmpty {
                let att = RoamingDraftAttachment(
                    attachmentId: attId,
                    kind: file.kind ?? Self.inferredAttachmentKind(for: file.name),
                    filename: file.name,
                    mimeType: file.mimeType,
                    sizeBytes: file.size > 0 ? file.size : nil,
                    sha256: file.sha256,
                    gatewayPath: file.gatewayPath,
                    estimatedTokens: file.estimatedTokens.map(Int.init),
                    addedAtMs: nil,
                    addedByDeviceId: deviceId
                )
                if seenDedup.insert(att.dedupKey).inserted {
                    attachments.append(att)
                }
            } else if file.state == .pending || file.state == .uploading {
                hasPendingFileUpload = true
            }
        }

        var workspaceUri = ""
        var workspaceName = ""
        var title = ""

        if Self.isSessionLikeScope(scopeKey) {
            let proj = vm?.draftProject ?? vm?.draftSession?.project ?? CacheManager.shared.getLocalDraftSession(id: localKey)?.project
            if let proj, !proj.isPureChat {
                workspaceUri = proj.uri
                workspaceName = proj.name
            }
            let firstLine = LocalDraftSession.sanitizedDraftTitleLine(from: text)
            if !firstLine.isEmpty {
                title = String(firstLine.prefix(48))
            } else if !workspaceName.isEmpty {
                title = workspaceName
            }
        } else if let vm {
            if let wsUri = vm.workspaceUri, !wsUri.isEmpty {
                workspaceUri = wsUri
            }
            if !vm.workspaceName.isEmpty && vm.workspaceName != "Chat" {
                workspaceName = vm.workspaceName
            }
            if !vm.currentTitle.isEmpty {
                title = vm.currentTitle
            }
        }

        let slashCommands = vm?.selectedSlashCommands
            ?? CacheManager.shared.getLocalDraftSession(id: localKey)?.draftSlashCommands
            ?? []
        let contextItems = vm?.selectedContextItems ?? []
        let hasLocalComposerTokens = !slashCommands.isEmpty || !contextItems.isEmpty

        return LocalDraftSnapshot(
            text: text,
            images: images,
            files: files,
            attachments: attachments,
            removedAttachmentIds: removedAttachmentIdsByScope[scopeKey] ?? [],
            workspaceUri: workspaceUri,
            workspaceName: workspaceName,
            title: title,
            hasPendingUploads: hasPendingImageUpload || hasPendingFileUpload,
            hasLocalComposerTokens: hasLocalComposerTokens
        )
    }

    func resolveProject(scopeKey: String = "", workspaceUri: String, workspaceName: String, fallback: ProjectItem?) -> ProjectItem {
        let trimmedUri = workspaceUri.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedName = workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        let scopeProjectId: String = {
            guard scopeKey.hasPrefix("new:project:") else { return "" }
            let pid = String(scopeKey.dropFirst("new:project:".count)).trimmingCharacters(in: .whitespacesAndNewlines)
            return (!pid.isEmpty && pid != "outside-of-project") ? pid : ""
        }()
        if trimmedUri.isEmpty && (trimmedName.isEmpty || trimmedName == "Chat") && scopeProjectId.isEmpty {
            if let fallback, fallback.isPureChat { return fallback }
            return .pureChat
        }
        let projects = ProjectCacheManager.shared.loadProjects()
        if !scopeProjectId.isEmpty {
            if let match = projects.first(where: {
                $0.rawId == scopeProjectId
                    || $0.id == scopeProjectId
                    || $0.uri == scopeProjectId
                    || $0.path == scopeProjectId
                    || $0.name == scopeProjectId
            }) {
                return match
            }
        }
        if !trimmedUri.isEmpty {
            if let match = projects.first(where: { $0.uri == trimmedUri || $0.path == trimmedUri }) {
                return match
            }
            let normalizedPath = trimmedUri.hasPrefix("file://")
                ? String(trimmedUri.dropFirst(7)).removingPercentEncoding ?? String(trimmedUri.dropFirst(7))
                : trimmedUri
            if let match = projects.first(where: { $0.path == normalizedPath }) {
                return match
            }
            let derivedName = !trimmedName.isEmpty ? trimmedName : ((normalizedPath as NSString).lastPathComponent)
            return ProjectItem(
                rawId: scopeProjectId.isEmpty ? nil : scopeProjectId,
                name: derivedName.isEmpty ? "Workspace" : derivedName,
                uri: trimmedUri,
                path: normalizedPath,
                isWorkspace: true
            )
        }
        if !trimmedName.isEmpty && trimmedName != "Chat" {
            if let match = projects.first(where: { $0.name == trimmedName || $0.displayName == trimmedName }) {
                return match
            }
            if let fallback, !fallback.isPureChat, fallback.name == trimmedName {
                return fallback
            }
            return ProjectItem(
                rawId: scopeProjectId.isEmpty ? nil : scopeProjectId,
                name: trimmedName,
                uri: "",
                path: trimmedName,
                isWorkspace: true
            )
        }
        if !scopeProjectId.isEmpty {
            if let fallback, !fallback.isPureChat, (fallback.rawId == scopeProjectId || fallback.id == scopeProjectId) {
                return fallback
            }
            return ProjectItem(
                rawId: scopeProjectId,
                name: scopeProjectId,
                uri: "",
                path: "",
                isWorkspace: false,
                isVirtual: true
            )
        }
        return .pureChat
    }

    // MARK: - Deterministic OR-Set & Text Merge Helpers

    public nonisolated static func mergeAttachmentsORSet(
        serverAttachments: [RoamingDraftAttachment],
        serverRemoved: [String],
        clientAttachments: [RoamingDraftAttachment],
        clientRemoved: [String]
    ) -> [RoamingDraftAttachment] {
        let clientRemSet = Set(clientRemoved.map { $0.lowercased() })
        let serverRemSet = Set(serverRemoved.map { $0.lowercased() })
        var seen = Set<String>()
        var merged: [RoamingDraftAttachment] = []

        func addIfAllowed(_ a: RoamingDraftAttachment, blocked: Set<String>) {
            let id = a.attachmentId.lowercased()
            guard !id.isEmpty, !blocked.contains(id) else { return }
            guard seen.insert(a.dedupKey).inserted else { return }
            merged.append(a)
        }

        for a in serverAttachments { addIfAllowed(a, blocked: clientRemSet) }
        for a in clientAttachments { addIfAllowed(a, blocked: serverRemSet) }
        if merged.count > 24 {
            merged = Array(merged.prefix(24))
        }
        return merged
    }

    public nonisolated static func mergeTextsWithDivider(
        localText: String,
        remoteText: String,
        remoteDeviceLabel: String = ""
    ) -> String {
        let localTrimmed = localText.trimmingCharacters(in: .whitespacesAndNewlines)
        let remoteTrimmed = remoteText.trimmingCharacters(in: .whitespacesAndNewlines)
        if localTrimmed.isEmpty { return remoteText }
        if remoteTrimmed.isEmpty || localTrimmed == remoteTrimmed { return localText }
        if localText.hasPrefix(remoteText) { return localText }
        if remoteText.hasPrefix(localText) { return remoteText }
        return "\(localTrimmed)\n\n---\n\n\(remoteTrimmed)"
    }

    static func attachmentsEqual(_ a: [RoamingDraftAttachment], _ b: [RoamingDraftAttachment]) -> Bool {
        guard a.count == b.count else { return false }
        for i in 0..<a.count {
            if a[i].attachmentId.lowercased() != b[i].attachmentId.lowercased() {
                return false
            }
        }
        return true
    }

    static func inferredAttachmentKind(for filename: String) -> String {
        let ext = (filename as NSString).pathExtension.lowercased()
        // Intentionally omit svg for XSS safety.
        if ["jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "bmp", "avif"].contains(ext) {
            return "image"
        }
        if ["mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf"].contains(ext) {
            return "audio"
        }
        if ["mp4", "mov", "m4v", "webm", "mkv", "avi", "flv", "wmv", "3gp"].contains(ext) {
            return "video"
        }
        return "file"
    }

    var canSyncWithGateway: Bool {
        AppSettings.shared.isPaired
            && !AppSettings.shared.isDemoMode
            && AppSettings.shared.serverURL != nil
            && !isEndpointUnsupportedForCurrentGateway
    }

    func advanceGlobalRev(_ rev: UInt64) {
        if rev > globalRev {
            globalRev = rev
        }
    }

    func resetWatermarksForServerStoreReset() {
        globalRev = 0
        revByScope.removeAll()
        lastPushedSignatureByScope.removeAll()
        schedulePersistState()
    }

    func handleSyncError(_ error: Error, context: String) {
        if case let APIError.serverError(statusCode, _) = error,
           statusCode == 404 || statusCode == 405 || statusCode == 501 {
            isEndpointUnsupportedForCurrentGateway = true
            print("ℹ️ [RoamingDrafts] Gateway does not support /gateway/drafts (HTTP \(statusCode)); pausing sync until reconnect/switch")
            return
        }
        print("⚠️ [RoamingDrafts] \(context) failed: \(error.localizedDescription)")
    }
}
