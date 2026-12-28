import Foundation
import Combine
import CryptoKit
import os
import UIKit

extension RoamingDraftSyncManager {
    // MARK: - Local Edit Hooks

    func updateServerClockOffset(_ serverTimeMs: Int64?) {
        guard let serverTimeMs, serverTimeMs > 0 else { return }
        let localNowMs = Int64(Date().timeIntervalSince1970 * 1000)
        serverClockOffsetMs = serverTimeMs - localNowMs
        hasServerClockOffset = true
    }

    func recordDirtyStartIfNeeded(scopeKey: String, forceRefresh: Bool = false) {
        if forceRefresh || !dirtyScopes.contains(scopeKey) || localDirtyStartedAtMsByScope[scopeKey] == nil {
            localDirtyStartedAtMsByScope[scopeKey] = Int64(Date().timeIntervalSince1970 * 1000)
        }
    }

    func recordSyncedServerDraftState(_ remote: RoamingDraft, scopeKey: String) {
        if remote.deleted {
            serverSyncedTextHashByScope.removeValue(forKey: scopeKey)
            serverSyncedAttIdsByScope.removeValue(forKey: scopeKey)
        } else {
            let trimmed = remote.text.trimmingCharacters(in: .whitespacesAndNewlines)
            serverSyncedTextHashByScope[scopeKey] = Self.sha256Hex(Data(trimmed.utf8))
            serverSyncedAttIdsByScope[scopeKey] = Set(
                remote.attachments
                    .map { $0.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                    .filter { !$0.isEmpty }
            )
        }
    }

    func snapshotMatchesFingerprint(
        _ snap: LocalDraftSnapshot,
        targetTextHash: String,
        targetAttIds: Set<String>
    ) -> Bool {
        let trimmed = snap.text.trimmingCharacters(in: .whitespacesAndNewlines)
        let localAttIds = Set(
            snap.attachments
                .map { $0.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        let allAttsInTarget = localAttIds.isSubset(of: targetAttIds)
        if !trimmed.isEmpty {
            guard allAttsInTarget else { return false }
            let normTarget = targetTextHash.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            guard !normTarget.isEmpty else { return false }
            return Self.textHash(trimmed) == normTarget || Self.textHash(snap.text) == normTarget
        }
        if !localAttIds.isEmpty {
            return !targetAttIds.isEmpty && allAttsInTarget
        }
        return false
    }

    func matchesSentTombstone(_ snap: LocalDraftSnapshot, tombstone: RoamingDraft) -> Bool {
        let tHash = tombstone.sentTextHash.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let tAtts = Set(
            tombstone.sentAttachmentIds
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        guard !tHash.isEmpty || !tAtts.isEmpty else { return false }
        return snapshotMatchesFingerprint(snap, targetTextHash: tHash, targetAttIds: tAtts)
    }

    func matchesLastSubmittedSnapshot(_ snap: LocalDraftSnapshot, scopeKey: String) -> Bool {
        guard let sub = lastSubmittedSnapshotByScope[scopeKey] else { return false }
        if Date().timeIntervalSince(sub.submittedAt) > 60.0 {
            lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
            return false
        }
        return snapshotMatchesFingerprint(snap, targetTextHash: sub.textHash, targetAttIds: sub.attachmentIds)
    }

    func divergesFromLastSyncedState(_ snap: LocalDraftSnapshot, scopeKey: String) -> Bool {
        guard let syncedFullHash = serverSyncedTextHashByScope[scopeKey],
              let syncedAttIds = serverSyncedAttIdsByScope[scopeKey] else {
            return true
        }
        let trimmed = snap.text.trimmingCharacters(in: .whitespacesAndNewlines)
        let localFullHash = Self.sha256Hex(Data(trimmed.utf8))
        let localAttIds = Set(
            snap.attachments
                .map { $0.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        return localFullHash != syncedFullHash || localAttIds != syncedAttIds
    }

    func shouldPreserveActivelyTypedDraftAgainstSent(
        _ tombstone: RoamingDraft,
        scopeKey: String,
        localKey: String,
        snapshot: LocalDraftSnapshot? = nil
    ) -> Bool {
        if isWithinUndoRestoreGrace(scopeKey: scopeKey) { return true }
        let snap = snapshot ?? buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        guard !snap.isEmpty else { return false }
        if matchesLastSubmittedSnapshot(snap, scopeKey: scopeKey) { return false }
        let hasTombFingerprint = !tombstone.sentTextHash.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !tombstone.sentAttachmentIds.isEmpty
        if hasTombFingerprint && matchesSentTombstone(snap, tombstone: tombstone) { return false }
        if hasNewLocalEditsSinceSend(scopeKey: scopeKey, localKey: localKey) { return true }
        if shouldPreserveLocalDraftOverStaleTombstone(tombstone, scopeKey: scopeKey) { return true }
        // Never resurrect a clean synced draft sent on another device.
        guard dirtyScopes.contains(scopeKey) else { return false }
        guard focusedScopeKey == scopeKey else { return false }
        return hasTombFingerprint ? true : divergesFromLastSyncedState(snap, scopeKey: scopeKey)
    }

    func shouldPreserveLocalDraftOverStaleTombstone(_ remote: RoamingDraft, scopeKey: String) -> Bool {
        if shareProtectedScopes.contains(scopeKey) {
            if hasServerClockOffset, let localStartMs = localDirtyStartedAtMsByScope[scopeKey], remote.updatedAtMs > 0 {
                let serverAlignedStartMs = localStartMs + serverClockOffsetMs
                // Only yield if a live send clearly occurred AFTER the share delivery (+2s tolerance).
                return remote.updatedAtMs <= serverAlignedStartMs + 2_000
            }
            return true
        }
        let dirtyStartMs = dirtyScopes.contains(scopeKey) ? localDirtyStartedAtMsByScope[scopeKey] : nil
        let tokenTouchedMs = localComposerTouchedAtMsByScope[scopeKey]
        let latestLocalActivityMs: Int64? = {
            switch (dirtyStartMs, tokenTouchedMs) {
            case let (a?, b?): return max(a, b)
            case let (a?, nil): return a
            case let (nil, b?): return b
            case (nil, nil): return nil
            }
        }()
        if hasServerClockOffset, let localStartMs = latestLocalActivityMs, remote.updatedAtMs > 0 {
            let serverAlignedStartMs = localStartMs + serverClockOffsetMs
            return remote.updatedAtMs + 3_000 < serverAlignedStartMs
        }
        return false
    }

    func clearLocalDirtyTracking(scopeKey: String) {
        dirtyScopes.remove(scopeKey)
        localDirtyStartedAtMsByScope.removeValue(forKey: scopeKey)
        shareProtectedScopes.remove(scopeKey)
    }

    /// Records a local-only composer token change (slash command chip or `@` context item) so a stale older
    /// server tombstone returned by `refreshScopeIfNeeded` / `pullDrafts` never wipes freshly selected chips.
    public func noteLocalComposerTokensChanged(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        localComposerTouchedAtMsByScope[scopeKey] = Int64(Date().timeIntervalSince1970 * 1000)
    }

    /// Protects an explicit external share delivery (`ShareInbox`) against older server tombstones
    /// (e.g. a past `sent` tombstone whose `rev` wasn't cached locally yet when the user opened this chat).
    public func noteLocalShareDelivery(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        recordDirtyStartIfNeeded(scopeKey: scopeKey, forceRefresh: true)
        dirtyScopes.insert(scopeKey)
        shareProtectedScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1
    }

    /// Marks a scope dirty immediately when local file uploads start (before `noteLocalFilesChanged` runs on completion),
    /// so concurrent remote draft pulls never drop in-flight uploading attachments.
    public func noteLocalFilesPendingUpload(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        recordDirtyStartIfNeeded(scopeKey: scopeKey)
        dirtyScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1
    }

    /// Called on every user text change in `ChatViewModel`. Schedules an 800ms debounced push.
    public func noteLocalTextChanged(localKey: String, text: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        recordDirtyStartIfNeeded(scopeKey: scopeKey)
        dirtyScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1

        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: Self.debounceNanoseconds)
            guard !Task.isCancelled, let self else { return }
            self.debounceTasksByScope[scopeKey] = nil
            await self.pushDraft(scopeKey: scopeKey, force: false)
        }
    }

    /// Called when local draft images are added, replaced, or removed.
    /// Eagerly uploads new images via `POST /api/v1/attachments` and pushes immediately.
    public func noteLocalImagesChanged(localKey: String, images: [Data]) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }

        let hashes = images.map { Self.sha256Hex($0) }
        let hashSet = Set(hashes)

        // Track removed attachment IDs for OR-Set conflict resolution.
        let prevRecords = imageRecordsByScope[scopeKey] ?? []
        var removed = removedAttachmentIdsByScope[scopeKey] ?? []
        for rec in prevRecords where !hashSet.contains(rec.localHash) {
            let id = rec.attachment.attachmentId.lowercased()
            if !id.isEmpty && !removed.contains(id) {
                removed.append(id)
            }
        }

        // Preserve existing records for remaining images, and reuse fresh cached uploads by SHA-256.
        let nowMs = Int64(Date().timeIntervalSince1970 * 1000)
        var nextRecords: [DraftImageAttachmentRecord] = []
        var missingUploads: [(data: Data, hash: String)] = []
        var seenHashes = Set<String>()

        for (data, hash) in zip(images, hashes) {
            if !seenHashes.insert(hash).inserted { continue }
            if let existing = prevRecords.first(where: { $0.localHash == hash }) {
                nextRecords.append(existing)
                removed.removeAll { $0 == existing.attachment.attachmentId.lowercased() }
            } else if let knownRec = imageRecordByLocalHash[hash],
                      ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: knownRec.attachment.addedAtMs, nowMs: nowMs) {
                nextRecords.append(knownRec)
                removed.removeAll { $0 == knownRec.attachment.attachmentId.lowercased() }
            } else if let uploaded = uploadedImageByLocalHash[hash],
                      ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: uploaded.addedAtMs, nowMs: nowMs) {
                let rec = DraftImageAttachmentRecord(localHash: hash, attachment: uploaded, isThumbnailOnly: false)
                nextRecords.append(rec)
                imageRecordByLocalHash[hash] = rec
                removed.removeAll { $0 == uploaded.attachmentId.lowercased() }
            } else {
                if imageRecordByLocalHash[hash] != nil {
                    imageRecordByLocalHash.removeValue(forKey: hash)
                }
                if uploadedImageByLocalHash[hash] != nil {
                    uploadedImageByLocalHash.removeValue(forKey: hash)
                }
                missingUploads.append((data, hash))
            }
        }

        imageRecordsByScope[scopeKey] = nextRecords
        removedAttachmentIdsByScope[scopeKey] = Array(removed.suffix(64))
        recordDirtyStartIfNeeded(scopeKey: scopeKey)
        dirtyScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1
        schedulePersistState()

        // Eagerly upload any newly added images.
        for item in missingUploads {
            startEagerImageUpload(scopeKey: scopeKey, localKey: localKey, imageData: item.data, localHash: item.hash)
        }

        // Push immediately if no new image uploads are pending (e.g. removal or dedup hit).
        if missingUploads.isEmpty {
            flushDraftNow(localKey: localKey)
        }
    }

    /// Called when draft files finish uploading or are removed.
    public func noteLocalFilesChanged(localKey: String, removedAttachmentId: String? = nil) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        if let rem = removedAttachmentId?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), !rem.isEmpty {
            var list = removedAttachmentIdsByScope[scopeKey] ?? []
            if !list.contains(rem) {
                list.append(rem)
                removedAttachmentIdsByScope[scopeKey] = Array(list.suffix(64))
            }
        }
        recordDirtyStartIfNeeded(scopeKey: scopeKey)
        dirtyScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1
        schedulePersistState()
        flushDraftNow(localKey: localKey)
    }

    /// Called when a `LocalDraftSession` switches its target workspace before sending.
    public func noteDraftMetadataChanged(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey),
              !isApplyingRemoteUpdateScopes.contains(scopeKey) else {
            return
        }
        let payload = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        guard payload.hasSyncedContent || knownActiveServerScopes.contains(scopeKey) else { return }
        recordDirtyStartIfNeeded(scopeKey: scopeKey)
        dirtyScopes.insert(scopeKey)
        localEditGenByScope[scopeKey, default: 0] &+= 1
        flushDraftNow(localKey: localKey)
    }

    /// Cancels debounce and pushes a scope immediately (e.g. conversation switch or attachment change).
    public func flushDraftNow(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        guard dirtyScopes.contains(scopeKey) else { return }
        let shouldForce = isWithinUndoRestoreGrace(scopeKey: scopeKey)
        if shouldForce {
            let snap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
            guard snap.hasSyncedContent else { return }
        }
        Task { @MainActor [weak self] in
            await self?.pushDraft(scopeKey: scopeKey, force: shouldForce)
        }
    }

    /// Immediately flushes all dirty drafts when the app enters background, requesting a brief iOS background task window.
    public func flushAllDirtyDraftsForBackground() {
        for (scope, task) in debounceTasksByScope {
            task.cancel()
            dirtyScopes.insert(scope)
        }
        debounceTasksByScope.removeAll()

        let scopesToFlush = Array(dirtyScopes).filter { pendingConflictByScope[$0] == nil }
        guard !scopesToFlush.isEmpty else { return }
        guard canSyncWithGateway else { return }

        let bgBox = OSAllocatedUnfairLock<UIBackgroundTaskIdentifier>(initialState: .invalid)
        let endBgTaskOnce: @Sendable () -> Void = {
            let id = bgBox.withLock { current -> UIBackgroundTaskIdentifier in
                let prev = current
                current = .invalid
                return prev
            }
            guard id != .invalid else { return }
            if Thread.isMainThread {
                MainActor.assumeIsolated {
                    UIApplication.shared.endBackgroundTask(id)
                }
            } else {
                Task { @MainActor in
                    UIApplication.shared.endBackgroundTask(id)
                }
            }
        }
        let startedId = UIApplication.shared.beginBackgroundTask(withName: "RoamingDraftFlush") {
            endBgTaskOnce()
        }
        bgBox.withLock { $0 = startedId }

        Task { @MainActor [weak self] in
            defer { endBgTaskOnce() }
            guard let self else { return }
            for scope in scopesToFlush {
                await self.pushDraft(scopeKey: scope, force: false)
            }
        }
    }

    public nonisolated struct PreSubmitCloudDraftState: Sendable {
        public let scopeKey: String
        public let rev: UInt64
        public let syncedTextHash: String
        public let syncedAttIds: Set<String>
    }

    /// Captures clean server-synced draft eligibility immediately before `clearCurrentDraftForSubmission()`
    /// wipes local composer state, so `resolveSendAttachments` can still use `useCloudDraft: true`
    /// without delaying input-bar dismissal on tap.
    public func snapshotPreSubmitCloudState(localKey: String) -> PreSubmitCloudDraftState? {
        guard supportsCloudDraftSend,
              let sk = Self.scopeKey(forLocalKey: localKey),
              !dirtyScopes.contains(sk),
              !inFlightPushScopes.contains(sk),
              debounceTasksByScope[sk] == nil,
              pendingConflictByScope[sk] == nil,
              let rev = revByScope[sk], rev > 0,
              let syncedTextHash = serverSyncedTextHashByScope[sk],
              let syncedAttIds = serverSyncedAttIdsByScope[sk] else {
            return nil
        }
        return PreSubmitCloudDraftState(
            scopeKey: sk,
            rev: rev,
            syncedTextHash: syncedTextHash,
            syncedAttIds: syncedAttIds
        )
    }

    /// Cancels any pending debounce for `localKey` right before submitting a message (without deleting remote draft yet).
    public func noteDraftSubmitting(localKey: String) {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return }
        let preSnap = buildLocalSnapshot(scopeKey: scopeKey, localKey: localKey)
        let trimmed = preSnap.text.trimmingCharacters(in: .whitespacesAndNewlines)
        let attIds = Set(
            preSnap.attachments
                .map { $0.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        let now = Date()
        if !trimmed.isEmpty || !attIds.isEmpty {
            lastSubmittedSnapshotByScope[scopeKey] = SubmittedDraftSnapshot(
                textHash: trimmed.isEmpty ? "" : Self.textHash(trimmed),
                attachmentIds: attIds,
                submittedAt: now
            )
        } else if !ChatMessageMergePolicy.shouldPreserveSubmittedSnapshotOnEmptyResubmit(
            existingSubmittedAt: lastSubmittedSnapshotByScope[scopeKey]?.submittedAt,
            now: now
        ) {
            lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
        }
        serverSyncedTextHashByScope.removeValue(forKey: scopeKey)
        serverSyncedAttIdsByScope.removeValue(forKey: scopeKey)
        undoRestoreGraceUntilByScope.removeValue(forKey: scopeKey)
        scheduledForcePushScopes.remove(scopeKey)
        pendingRepushScopes.remove(scopeKey)
        pendingForceRepushScopes.remove(scopeKey)
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        clearLocalDirtyTracking(scopeKey: scopeKey)
        localComposerTouchedAtMsByScope.removeValue(forKey: scopeKey)
        pendingConflictByScope.removeValue(forKey: scopeKey)
        sendStartedEditGenByScope[scopeKey] = localEditGenByScope[scopeKey] ?? 0
        postSendGuardUntilByScope[scopeKey] = now.addingTimeInterval(30.0)
    }

    func hasNewLocalEditsSinceSend(scopeKey: String, localKey: String? = nil) -> Bool {
        if let sendGen = sendStartedEditGenByScope[scopeKey] {
            let currentGen = localEditGenByScope[scopeKey] ?? 0
            if currentGen != sendGen {
                let resolvedLocal = localKey ?? Self.localKey(forScopeKey: scopeKey)
                if let lk = resolvedLocal {
                    let snap = buildLocalSnapshot(scopeKey: scopeKey, localKey: lk)
                    if !snap.isEmpty && !matchesLastSubmittedSnapshot(snap, scopeKey: scopeKey) {
                        return true
                    }
                }
            }
        }
        if let until = postSendGuardUntilByScope[scopeKey], Date() < until {
            let resolvedLocal = localKey ?? Self.localKey(forScopeKey: scopeKey)
            if let lk = resolvedLocal {
                let snap = buildLocalSnapshot(scopeKey: scopeKey, localKey: lk)
                if !snap.isEmpty && !matchesLastSubmittedSnapshot(snap, scopeKey: scopeKey) && (dirtyScopes.contains(scopeKey) || focusedScopeKey == scopeKey) {
                    return true
                }
            }
        }
        return false
    }

    /// Marks a draft as sent after `SendUserCascadeMessage` or `createCascade` succeeds.
    /// When `sendDeleteRequest` is true (e.g. `LocalDraftSession` / new conversation sends), also issues
    /// `DELETE /gateway/drafts?scopeKey=...&reason=sent` so all other devices clear the draft immediately.
    public func markDraftSent(scopeKey: String?, sendDeleteRequest: Bool) {
        guard let scopeKey = scopeKey?.trimmingCharacters(in: .whitespacesAndNewlines), !scopeKey.isEmpty else {
            return
        }
        // If the user already started composing a brand-new follow-up message or restored a draft
        // (via Undo/Revert or Edit Queued Message) while this send was in-flight,
        // DO NOT cancel their draft sync or wipe their pending edits!
        if isWithinUndoRestoreGrace(scopeKey: scopeKey) || hasNewLocalEditsSinceSend(scopeKey: scopeKey) {
            return
        }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        pendingRepushScopes.remove(scopeKey)
        pendingForceRepushScopes.remove(scopeKey)
        clearLocalDirtyTracking(scopeKey: scopeKey)
        localComposerTouchedAtMsByScope.removeValue(forKey: scopeKey)
        pendingConflictByScope.removeValue(forKey: scopeKey)
        knownActiveServerScopes.remove(scopeKey)
        removedAttachmentIdsByScope.removeValue(forKey: scopeKey)
        imageRecordsByScope.removeValue(forKey: scopeKey)
        richTextByScope.removeValue(forKey: scopeKey)
        lastPushedSignatureByScope.removeValue(forKey: scopeKey)
        schedulePersistState()

        guard sendDeleteRequest, canSyncWithGateway, let baseURL = AppSettings.shared.serverURL else {
            return
        }
        let baseRev = revByScope[scopeKey]
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let resp = try await APIClient.shared.deleteRoamingDraft(
                    scopeKey: scopeKey,
                    baseRev: baseRev,
                    reason: "sent",
                    deviceId: self.deviceId,
                    deviceLabel: self.deviceLabel,
                    force: true,
                    baseURL: baseURL
                )
                guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                if let rev = resp.draft?.rev {
                    self.revByScope[scopeKey] = max(self.revByScope[scopeKey] ?? 0, rev)
                }
                self.schedulePersistState()
            } catch {
                self.handleSyncError(error, context: "markDraftSent(\(scopeKey))")
            }
        }
    }

    /// Explicitly deletes a draft on `/gateway/drafts` (e.g. when the user deletes a draft session in ConversationListView).
    public func deleteRemoteDraft(localKey: String, reason: String = "deleted") {
        guard let scopeKey = Self.scopeKey(forLocalKey: localKey) else { return }
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        clearLocalDirtyTracking(scopeKey: scopeKey)
        localComposerTouchedAtMsByScope.removeValue(forKey: scopeKey)
        pendingConflictByScope.removeValue(forKey: scopeKey)
        knownActiveServerScopes.remove(scopeKey)
        removedAttachmentIdsByScope.removeValue(forKey: scopeKey)
        imageRecordsByScope.removeValue(forKey: scopeKey)
        richTextByScope.removeValue(forKey: scopeKey)
        lastPushedSignatureByScope.removeValue(forKey: scopeKey)
        schedulePersistState()

        guard canSyncWithGateway, let baseURL = AppSettings.shared.serverURL else { return }
        let baseRev = revByScope[scopeKey]
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let resp = try await APIClient.shared.deleteRoamingDraft(
                    scopeKey: scopeKey,
                    baseRev: baseRev,
                    reason: reason,
                    deviceId: self.deviceId,
                    deviceLabel: self.deviceLabel,
                    force: true,
                    baseURL: baseURL
                )
                guard GatewayRuntimeState.shared.epoch == reqEpoch, self.storageNamespace == ns else { return }
                if let rev = resp.draft?.rev {
                    self.revByScope[scopeKey] = max(self.revByScope[scopeKey] ?? 0, rev)
                }
                self.schedulePersistState()
            } catch {
                self.handleSyncError(error, context: "deleteRemoteDraft(\(scopeKey))")
            }
        }
    }

    // MARK: - Attachment Resolution for Sending

    public nonisolated struct CloudDraftSendDescriptor: Sendable {
        public let scopeKey: String
        public let rev: UInt64
    }

    public nonisolated struct ResolvedSendAttachments: Sendable {
        public let inlineImages: [Data]
        public let mediaAttachmentIds: [String]
        public let attachmentIds: [String]
        public let cloudDraft: CloudDraftSendDescriptor?
    }

    /// Resolves draft images & files for `SendUserCascadeMessage`:
    /// - All uploaded `DraftFile`s (videos/docs) go in `attachmentIds`.
    /// - ANY image already eagerly uploaded to the gateway (`imageRecordsByScope` / `uploadedImageByLocalHash`,
    ///   or an in-flight eager upload that completes within 12s) goes in `mediaAttachmentIds` so the gateway
    ///   hydrates bytes from local Inbox SSD in ~1ms — eliminating duplicate multi-MB base64 uploads on Send!
    /// - When the draft text + attachments are already cleanly synced to a cloud-draft-capable gateway,
    ///   populates `cloudDraft` so the caller can send a lightweight `useCloudDraft: true` trigger.
    public func resolveSendAttachments(
        localKey: String,
        text: String = "",
        images: [Data],
        files: [DraftFile],
        baseURL: URL,
        forBtw: Bool = false,
        preSubmitCloudState: PreSubmitCloudDraftState? = nil
    ) async -> ResolvedSendAttachments {
        var attachmentIds: [String] = []
        var seenAttIds = Set<String>()
        var allFilesUploaded = true
        for f in files {
            if let attId = f.attachmentId?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
               !attId.isEmpty {
                if seenAttIds.insert(attId).inserted {
                    attachmentIds.append(attId)
                }
            } else {
                allFilesUploaded = false
            }
        }

        let scopeKey = Self.scopeKey(forLocalKey: localKey)
        let scopeRecords = scopeKey.flatMap { imageRecordsByScope[$0] } ?? []

        var inlineImages: [Data] = []
        var mediaAttachmentIds: [String] = []
        var seenMediaIds = Set<String>()

        let nowMs = Int64(Date().timeIntervalSince1970 * 1000)
        let allowMediaAttachmentIds = forBtw ? supportsBtwMediaAttachmentIds : supportsCloudDraftSend
        for imgData in images {
            let hash = Self.sha256Hex(imgData)
            var record = scopeRecords.first(where: { $0.localHash == hash })
            if record == nil,
               let cachedRec = imageRecordByLocalHash[hash],
               ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: cachedRec.attachment.addedAtMs, nowMs: nowMs) {
                record = cachedRec
            }
            let freshUploaded = uploadedImageByLocalHash[hash].flatMap { att in
                ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: att.addedAtMs, nowMs: nowMs) ? att : nil
            }
            var uploadedAttId = record?.attachment.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                ?? freshUploaded?.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

            // Only await in-flight eager upload or emit `mediaAttachmentIds` when the connected
            // gateway supports cloud-draft / mediaAttachmentIds hydration (v1.3.3+). Older gateways
            // ignore `mediaAttachmentIds`, so they MUST receive inline `media[]` to avoid dropping photos.
            if allowMediaAttachmentIds,
               (uploadedAttId == nil || uploadedAttId?.isEmpty == true),
               let inflight = inFlightImageUploads[hash] {
                // Non-blocking 12s race: Swift structured TaskGroup waits for cancelled child tasks to exit,
                // which would still hang on a stalled network upload. A one-shot CheckedContinuation races
                // the upload against a 12s deadline and returns immediately when the deadline fires.
                let waited: RoamingDraftAttachment? = await withCheckedContinuation { continuation in
                    let lock = NSLock()
                    var resumed = false
                    func finishOnce(_ value: RoamingDraftAttachment?) {
                        lock.lock()
                        guard !resumed else {
                            lock.unlock()
                            return
                        }
                        resumed = true
                        lock.unlock()
                        continuation.resume(returning: value)
                    }
                    let timeoutTask = Task {
                        try? await Task.sleep(nanoseconds: 12_000_000_000)
                        finishOnce(nil)
                    }
                    Task {
                        let result = await inflight.value
                        timeoutTask.cancel()
                        finishOnce(result)
                    }
                }
                if let waited {
                    uploadedAttId = waited.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                    record = scopeKey.flatMap { imageRecordsByScope[$0]?.first(where: { $0.localHash == hash }) } ?? imageRecordByLocalHash[hash]
                }
            }

            if allowMediaAttachmentIds, let attId = uploadedAttId, !attId.isEmpty {
                if seenMediaIds.contains(attId) || seenAttIds.contains(attId) {
                    continue
                }
                if mediaAttachmentIds.count < Self.maxGatewayAttachmentsPerMessage {
                    seenMediaIds.insert(attId)
                    mediaAttachmentIds.append(attId)
                    continue
                }
            }

            if let record, record.isThumbnailOnly {
                let attId = record.attachment.attachmentId.lowercased()
                if let fullData = try? await APIClient.shared.fetchAttachmentData(
                    id: attId,
                    preview: nil,
                    baseURL: baseURL
                ), !fullData.isEmpty {
                    inlineImages.append(fullData)
                } else {
                    inlineImages.append(imgData)
                }
            } else {
                inlineImages.append(imgData)
            }
        }

        // Eligible for cloud-draft direct send when server supports it and synced server state matches 1:1.
        var cloudDraft: CloudDraftSendDescriptor? = nil
        if supportsCloudDraftSend,
           inlineImages.isEmpty,
           allFilesUploaded,
           let sk = scopeKey {
            let trimmedTextHash = Self.sha256Hex(Data(text.trimmingCharacters(in: .whitespacesAndNewlines).utf8))
            let allAttIds = Set(mediaAttachmentIds).union(attachmentIds)
            if let pre = preSubmitCloudState,
               pre.scopeKey == sk,
               pre.rev > 0,
               pre.syncedTextHash == trimmedTextHash,
               pre.syncedAttIds == allAttIds {
                cloudDraft = CloudDraftSendDescriptor(scopeKey: sk, rev: pre.rev)
            } else if !dirtyScopes.contains(sk),
                      !inFlightPushScopes.contains(sk),
                      debounceTasksByScope[sk] == nil,
                      pendingConflictByScope[sk] == nil,
                      let rev = revByScope[sk], rev > 0,
                      let syncedTextHash = serverSyncedTextHashByScope[sk],
                      syncedTextHash == trimmedTextHash,
                      let syncedAttIds = serverSyncedAttIdsByScope[sk],
                      syncedAttIds == allAttIds {
                cloudDraft = CloudDraftSendDescriptor(scopeKey: sk, rev: rev)
            }
        }

        return ResolvedSendAttachments(
            inlineImages: inlineImages,
            mediaAttachmentIds: mediaAttachmentIds,
            attachmentIds: attachmentIds,
            cloudDraft: cloudDraft
        )
    }

    // MARK: - Eager Image Upload

    func startEagerImageUpload(scopeKey: String, localKey: String, imageData: Data, localHash: String) {
        guard canSyncWithGateway, let baseURL = AppSettings.shared.serverURL else { return }

        if let existingTask = inFlightImageUploads[localHash] {
            let reqEpoch = GatewayRuntimeState.shared.epoch
            let ns = storageNamespace
            Task { @MainActor [weak self] in
                let uploaded = await existingTask.value
                guard let self, let uploaded,
                      GatewayRuntimeState.shared.epoch == reqEpoch,
                      self.storageNamespace == ns else { return }
                self.attachUploadedImageRecord(scopeKey: scopeKey, localKey: localKey, localHash: localHash, attachment: uploaded)
            }
            return
        }

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let ns = storageNamespace
        let devId = self.deviceId
        let detectedFormat = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: imageData)
        let displayName = "draft_\(localHash.prefix(8)).\(detectedFormat.fileExtension)"

        let uploadTask = Task<RoamingDraftAttachment?, Never> {
            let tmpURL = FileManager.default.temporaryDirectory
                .appendingPathComponent("mgy_roam_img_\(UUID().uuidString).\(detectedFormat.fileExtension)")
            do {
                try imageData.write(to: tmpURL, options: .atomic)
            } catch {
                return nil
            }
            defer { try? FileManager.default.removeItem(at: tmpURL) }

            do {
                let uploaded = try await APIClient.shared.uploadAttachment(
                    fileURL: tmpURL,
                    displayName: displayName,
                    baseURL: baseURL
                )
                let resolvedRawURL = APIClient.shared.resolveMediaURL(uploaded.path, baseURL: baseURL)
                let attURL = baseURL.appendingPathComponent("api/v1/attachments/\(uploaded.id.lowercased())").absoluteString
                let imgExt = (displayName as NSString).pathExtension
                CacheManager.shared.storeMediaData(
                    imageData,
                    forKeys: [uploaded.id.lowercased(), uploaded.path, resolvedRawURL, attURL],
                    preferredExtension: imgExt.isEmpty ? detectedFormat.fileExtension : imgExt
                )
                return RoamingDraftAttachment(
                    attachmentId: uploaded.id.lowercased(),
                    kind: "image",
                    filename: uploaded.name.isEmpty ? displayName : uploaded.name,
                    mimeType: uploaded.mime.isEmpty ? detectedFormat.mimeType : uploaded.mime,
                    sizeBytes: uploaded.size,
                    sha256: uploaded.sha256.lowercased(),
                    gatewayPath: uploaded.path,
                    estimatedTokens: uploaded.estimatedTokens.map(Int.init),
                    addedAtMs: Int64(Date().timeIntervalSince1970 * 1000),
                    addedByDeviceId: devId
                )
            } catch {
                print("⚠️ [RoamingDrafts] eager image upload failed: \(error.localizedDescription)")
                return nil
            }
        }

        inFlightImageUploads[localHash] = uploadTask
        Task { @MainActor [weak self] in
            let uploaded = await uploadTask.value
            guard let self else { return }
            self.inFlightImageUploads.removeValue(forKey: localHash)
            guard let uploaded,
                  GatewayRuntimeState.shared.epoch == reqEpoch,
                  self.storageNamespace == ns else {
                return
            }
            self.uploadedImageByLocalHash[localHash] = uploaded
            self.attachUploadedImageRecord(scopeKey: scopeKey, localKey: localKey, localHash: localHash, attachment: uploaded)
        }
    }

    func attachUploadedImageRecord(
        scopeKey: String,
        localKey: String,
        localHash: String,
        attachment: RoamingDraftAttachment
    ) {
        let rec = DraftImageAttachmentRecord(localHash: localHash, attachment: attachment, isThumbnailOnly: false)
        imageRecordByLocalHash[localHash] = rec

        // Verify the image is still attached to this draft before registering & pushing.
        let currentImages = currentLocalImages(forLocalKey: localKey)
        guard currentImages.contains(where: { Self.sha256Hex($0) == localHash }) else {
            schedulePersistState()
            return
        }

        var records = imageRecordsByScope[scopeKey] ?? []
        if !records.contains(where: { $0.localHash == localHash }) {
            records.append(rec)
            imageRecordsByScope[scopeKey] = records
        }
        removedAttachmentIdsByScope[scopeKey]?.removeAll { $0 == attachment.attachmentId.lowercased() }
        dirtyScopes.insert(scopeKey)
        schedulePersistState()
        flushDraftNow(localKey: localKey)
    }

}
