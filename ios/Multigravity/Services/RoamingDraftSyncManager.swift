import Foundation
import Combine
import CryptoKit
import os
import UIKit

/// Orchestrates cross-device Roaming Drafts synchronization with the Gateway (`/gateway/drafts`),
/// including real-time `/gateway/events` WebSocket updates, eager image/file attachment roaming,
/// thumbnail caching, 800ms typing debounce, focus protection, and 4-rule non-destructive conflict resolution.
@MainActor
public final class RoamingDraftSyncManager: ObservableObject {
    public static let shared = RoamingDraftSyncManager()

    // MARK: - Published State

    /// Active non-blocking draft conflicts keyed by `scopeKey` (`conv:<id>`, `session:<id>`, `new:home`, `new:project:<id>`).
    @Published public private(set) var pendingConflictByScope: [String: DraftConflictState] = [:]
    /// Highest server-acknowledged `globalRev` seen for the active gateway profile.
    @Published public private(set) var globalRev: UInt64 = 0
    /// Monotonic tick incremented whenever a remote draft state is applied or resolved.
    @Published public private(set) var syncTick: UInt64 = 0

    // MARK: - Device Identity

    private static let deviceIdDefaultsKey = "ag_roaming_draft_device_id"
    public let deviceId: String

    public var deviceLabel: String {
        let name = UIDevice.current.name.trimmingCharacters(in: .whitespacesAndNewlines)
        if !name.isEmpty { return name }
        let model = UIDevice.current.model.trimmingCharacters(in: .whitespacesAndNewlines)
        return model.isEmpty ? "iPhone" : model
    }

    // MARK: - Scope Mapping

    private static let remoteSessionPrefix = "local_draft_s_"
    private static let remoteProjectPrefix = "local_draft_p_"
    private static let homeDraftLocalKey = "local_draft_new_home"

    /// Maps an iOS local draft key (`cascadeId`, `local_draft_*`, `draft_project_*`) to the Gateway wire `scopeKey`.
    public static func scopeKey(forLocalKey localKey: String) -> String? {
        let key = localKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return nil }
        if key == homeDraftLocalKey {
            return "new:home"
        }
        if key.hasPrefix(remoteSessionPrefix) {
            let suffix = String(key.dropFirst(remoteSessionPrefix.count))
            return suffix.isEmpty ? nil : "session:\(suffix)"
        }
        if key.hasPrefix(remoteProjectPrefix) {
            let suffix = String(key.dropFirst(remoteProjectPrefix.count))
            return suffix.isEmpty ? nil : "new:project:\(suffix)"
        }
        if key.hasPrefix("draft_project_") {
            let suffix = String(key.dropFirst("draft_project_".count))
            return suffix.isEmpty ? nil : "new:project:\(suffix)"
        }
        if key.hasPrefix("local_draft_") || key.hasPrefix("draft_") {
            return "session:\(key)"
        }
        return "conv:\(key)"
    }

    /// Maps a Gateway wire `scopeKey` back to an iOS local draft key used by `CacheManager` & `DraftFileStore`.
    public static func localKey(forScopeKey scopeKey: String) -> String? {
        let key = scopeKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return nil }
        if key == "new:home" {
            return homeDraftLocalKey
        }
        if key.hasPrefix("new:project:") {
            let suffix = String(key.dropFirst("new:project:".count))
            return suffix.isEmpty ? nil : "\(remoteProjectPrefix)\(suffix)"
        }
        if key.hasPrefix("conv:") {
            let suffix = String(key.dropFirst("conv:".count))
            return suffix.isEmpty ? nil : suffix
        }
        if key.hasPrefix("session:") {
            let suffix = String(key.dropFirst("session:".count))
            guard !suffix.isEmpty else { return nil }
            if suffix.hasPrefix("local_draft_") {
                return suffix
            }
            return "\(remoteSessionPrefix)\(suffix)"
        }
        return nil
    }

    public static func isSessionLikeScope(_ scopeKey: String) -> Bool {
        scopeKey.hasPrefix("session:") || scopeKey == "new:home" || scopeKey.hasPrefix("new:project:")
    }

    // MARK: - Internal State

    private struct WeakViewModelBox {
        weak var viewModel: ChatViewModel?
    }

    private nonisolated struct PersistedState: Codable, Sendable {
        var globalRev: UInt64
        var revByScope: [String: UInt64]
        var removedAttachmentIdsByScope: [String: [String]]
        var imageRecordsByScope: [String: [DraftImageAttachmentRecord]]
        var uploadedImageByLocalHash: [String: RoamingDraftAttachment]
        var knownActiveServerScopes: [String]
        var richTextByScope: [String: RoamingDraftRichText]
    }

    private var storageNamespace: String = ""
    private var revByScope: [String: UInt64] = [:]
    private var removedAttachmentIdsByScope: [String: [String]] = [:]
    private var imageRecordsByScope: [String: [DraftImageAttachmentRecord]] = [:]
    private var uploadedImageByLocalHash: [String: RoamingDraftAttachment] = [:]
    private var imageRecordByLocalHash: [String: DraftImageAttachmentRecord] = [:]
    private var knownActiveServerScopes: Set<String> = []
    private var richTextByScope: [String: RoamingDraftRichText] = [:]

    private(set) var focusedScopeKey: String? = nil
    private(set) var dirtyScopes: Set<String> = []
    private var localEditGenByScope: [String: UInt64] = [:]
    /// Server-aligned epoch ms (`localNowMs + serverClockOffsetMs`) when a clean scope first became locally dirty.
    private var localDirtyStartedAtMsByScope: [String: Int64] = [:]
    /// Local epoch ms when local-only composer tokens (slash commands / `@` context items) were last updated.
    private var localComposerTouchedAtMsByScope: [String: Int64] = [:]
    /// Scopes that received an explicit local `ShareInbox` delivery and have not yet synced past any pre-existing server tombstone.
    private var shareProtectedScopes: Set<String> = []
    /// Estimated `serverTimeMs - localNowMs` updated from `/gateway/drafts` responses.
    private var serverClockOffsetMs: Int64 = 0
    private var hasServerClockOffset: Bool = false
    private var debounceTasksByScope: [String: Task<Void, Never>] = [:]
    private var inFlightPushScopes: Set<String> = []
    private var pendingRepushScopes: Set<String> = []
    private var pendingForceRepushScopes: Set<String> = []
    private var scheduledForcePushScopes: Set<String> = []
    private var inFlightImageUploads: [String: Task<RoamingDraftAttachment?, Never>] = [:]
    private var inFlightThumbDownloads: [String: Task<Data?, Never>] = [:]
    private var lastPushedSignatureByScope: [String: String] = [:]
    private var serverSyncedTextHashByScope: [String: String] = [:]
    private var serverSyncedAttIdsByScope: [String: Set<String>] = [:]
    public private(set) var supportsCloudDraftSend: Bool = false
    public private(set) var supportsBtwMediaAttachmentIds: Bool = false
    private struct SubmittedDraftSnapshot {
        let textHash: String
        let attachmentIds: Set<String>
        let submittedAt: Date
    }

    private var isApplyingRemoteUpdateScopes: Set<String> = []
    private var undoRestoreGraceUntilByScope: [String: Date] = [:]
    private var sendStartedEditGenByScope: [String: UInt64] = [:]
    private var postSendGuardUntilByScope: [String: Date] = [:]
    private var lastSubmittedSnapshotByScope: [String: SubmittedDraftSnapshot] = [:]
    private var registeredViewModels: [WeakViewModelBox] = []

    private var pullTask: Task<Void, Never>? = nil
    private var lastIncrementalPullAt: Date = .distantPast
    private var isEndpointUnsupportedForCurrentGateway: Bool = false

    private static let debounceNanoseconds: UInt64 = 800_000_000 // 800 ms
    /// Matches Go Gateway `maxDraftTextBytes` (`internal/proxy/drafts.go`: 512 KB UTF-8).
    public static let maxRoamingDraftTextBytes: Int = 512 * 1024
    private static let maxGatewayAttachmentsPerMessage = 24
    private static let maxCachedUploadedImages = 200

    private let baseStateRoot: URL
    private let baseThumbRoot: URL
    private let ioQueue = DispatchQueue(label: "com.antigravity.mobile.roamingdrafts.io", qos: .utility)
    private var persistTask: Task<Void, Never>? = nil
    private var stateHydrationTask: Task<Void, Never>? = nil
    private var stateLoadGeneration: UInt64 = 0

    // MARK: - Init & Multi-Gateway Namespace Switching

    private init() {
        let defaults = UserDefaults.standard
        if let existing = defaults.string(forKey: Self.deviceIdDefaultsKey)?.trimmingCharacters(in: .whitespacesAndNewlines),
           !existing.isEmpty {
            self.deviceId = existing
        } else {
            let created = "ios-\(UUID().uuidString.lowercased())"
            defaults.set(created, forKey: Self.deviceIdDefaultsKey)
            self.deviceId = created
        }

        let fm = FileManager.default
        let appSupport = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? fm.temporaryDirectory
        self.baseStateRoot = appSupport.appendingPathComponent("roaming_drafts", isDirectory: true)

        let caches = fm.urls(for: .cachesDirectory, in: .userDomainMask).first
            ?? fm.temporaryDirectory
        self.baseThumbRoot = caches.appendingPathComponent("AntigravityCache/roaming_att_thumbs", isDirectory: true)

        let stateRoot = self.baseStateRoot
        let thumbRoot = self.baseThumbRoot
        ioQueue.async {
            let bgFM = FileManager.default
            try? bgFM.createDirectory(at: stateRoot, withIntermediateDirectories: true)
            try? bgFM.createDirectory(at: thumbRoot, withIntermediateDirectories: true)
        }

        scheduleLoadPersistedState()
    }

    private func stateFileURL(forNamespace ns: String, createDirectory: Bool = true) -> URL {
        if ns.isEmpty {
            return baseStateRoot.appendingPathComponent("state.json")
        }
        let dir = baseStateRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        if createDirectory {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        }
        return dir.appendingPathComponent("state.json")
    }

    private func thumbDir(forNamespace ns: String) -> URL {
        let dir: URL
        if ns.isEmpty {
            dir = baseThumbRoot
        } else {
            dir = baseThumbRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    public func switchStorageNamespace(_ namespace: String) {
        for task in debounceTasksByScope.values { task.cancel() }
        debounceTasksByScope.removeAll()
        pullTask?.cancel()
        pullTask = nil
        for task in inFlightImageUploads.values { task.cancel() }
        inFlightImageUploads.removeAll()
        for task in inFlightThumbDownloads.values { task.cancel() }
        inFlightThumbDownloads.removeAll()

        inFlightPushScopes.removeAll()
        pendingRepushScopes.removeAll()
        pendingForceRepushScopes.removeAll()
        scheduledForcePushScopes.removeAll()
        dirtyScopes.removeAll()
        localEditGenByScope.removeAll()
        localDirtyStartedAtMsByScope.removeAll()
        localComposerTouchedAtMsByScope.removeAll()
        shareProtectedScopes.removeAll()
        lastPushedSignatureByScope.removeAll()
        serverSyncedTextHashByScope.removeAll()
        serverSyncedAttIdsByScope.removeAll()
        undoRestoreGraceUntilByScope.removeAll()
        sendStartedEditGenByScope.removeAll()
        postSendGuardUntilByScope.removeAll()
        lastSubmittedSnapshotByScope.removeAll()
        supportsCloudDraftSend = false
        supportsBtwMediaAttachmentIds = false
        isApplyingRemoteUpdateScopes.removeAll()
        pendingConflictByScope.removeAll()
        focusedScopeKey = nil
        isEndpointUnsupportedForCurrentGateway = false
        lastIncrementalPullAt = .distantPast

        storageNamespace = namespace
        scheduleLoadPersistedState()
        syncTick &+= 1
    }

    public func clearStorage(forNamespace namespace: String) {
        if storageNamespace == namespace {
            switchStorageNamespace(namespace)
            stateHydrationTask?.cancel()
            stateHydrationTask = nil
            stateLoadGeneration &+= 1
            globalRev = 0
            revByScope.removeAll()
            removedAttachmentIdsByScope.removeAll()
            imageRecordsByScope.removeAll()
            uploadedImageByLocalHash.removeAll()
            imageRecordByLocalHash.removeAll()
            knownActiveServerScopes.removeAll()
            richTextByScope.removeAll()
            pendingConflictByScope.removeAll()
        }
        let stateURL = stateFileURL(forNamespace: namespace, createDirectory: false)
        let thumbURL = thumbDir(forNamespace: namespace)
        ioQueue.async {
            try? FileManager.default.removeItem(at: stateURL)
            try? FileManager.default.removeItem(at: thumbURL)
        }
    }

    public func clearAllStorage() {
        switchStorageNamespace("")
        stateHydrationTask?.cancel()
        stateHydrationTask = nil
        stateLoadGeneration &+= 1
        globalRev = 0
        revByScope.removeAll()
        removedAttachmentIdsByScope.removeAll()
        imageRecordsByScope.removeAll()
        uploadedImageByLocalHash.removeAll()
        imageRecordByLocalHash.removeAll()
        knownActiveServerScopes.removeAll()
        richTextByScope.removeAll()
        pendingConflictByScope.removeAll()
        let stateRoot = baseStateRoot
        let thumbRoot = baseThumbRoot
        ioQueue.async {
            let fm = FileManager.default
            try? fm.removeItem(at: stateRoot)
            try? fm.removeItem(at: thumbRoot)
            try? fm.createDirectory(at: stateRoot, withIntermediateDirectories: true)
            try? fm.createDirectory(at: thumbRoot, withIntermediateDirectories: true)
        }
    }

    private func scheduleLoadPersistedState() {
        stateHydrationTask?.cancel()
        stateLoadGeneration &+= 1
        let gen = stateLoadGeneration
        let ns = storageNamespace

        globalRev = 0
        revByScope = [:]
        removedAttachmentIdsByScope = [:]
        imageRecordsByScope = [:]
        uploadedImageByLocalHash = [:]
        imageRecordByLocalHash = [:]
        knownActiveServerScopes = []
        richTextByScope = [:]

        let url = stateFileURL(forNamespace: ns, createDirectory: false)
        let queue = ioQueue
        stateHydrationTask = Task { @MainActor [weak self] in
            let decoded: PersistedState? = await withCheckedContinuation { continuation in
                queue.async {
                    guard let data = try? Data(contentsOf: url),
                          let state = try? JSONDecoder().decode(PersistedState.self, from: data) else {
                        continuation.resume(returning: nil)
                        return
                    }
                    continuation.resume(returning: state)
                }
            }
            guard let self, !Task.isCancelled, self.stateLoadGeneration == gen, self.storageNamespace == ns else {
                return
            }
            defer { self.stateHydrationTask = nil }
            guard let state = decoded else { return }
            if self.globalRev == 0 {
                self.globalRev = state.globalRev
            }
            for (k, v) in state.revByScope where self.revByScope[k] == nil {
                self.revByScope[k] = v
            }
            for (k, v) in state.removedAttachmentIdsByScope where self.removedAttachmentIdsByScope[k] == nil {
                self.removedAttachmentIdsByScope[k] = v
            }
            for (k, v) in state.imageRecordsByScope where self.imageRecordsByScope[k] == nil {
                self.imageRecordsByScope[k] = v
                for rec in v where self.imageRecordByLocalHash[rec.localHash] == nil {
                    self.imageRecordByLocalHash[rec.localHash] = rec
                }
            }
            for (k, v) in state.uploadedImageByLocalHash where self.uploadedImageByLocalHash[k] == nil {
                self.uploadedImageByLocalHash[k] = v
            }
            self.knownActiveServerScopes.formUnion(state.knownActiveServerScopes)
            for (k, v) in state.richTextByScope where self.richTextByScope[k] == nil {
                self.richTextByScope[k] = v
            }
            self.syncTick &+= 1
        }
    }

    private func schedulePersistState() {
        persistTask?.cancel()
        let ns = storageNamespace
        if uploadedImageByLocalHash.count > Self.maxCachedUploadedImages {
            let trimmedKeys = Array(uploadedImageByLocalHash.keys.prefix(Self.maxCachedUploadedImages))
            var next: [String: RoamingDraftAttachment] = [:]
            for k in trimmedKeys { next[k] = uploadedImageByLocalHash[k] }
            uploadedImageByLocalHash = next
        }
        let snapshot = PersistedState(
            globalRev: globalRev,
            revByScope: revByScope,
            removedAttachmentIdsByScope: removedAttachmentIdsByScope,
            imageRecordsByScope: imageRecordsByScope,
            uploadedImageByLocalHash: uploadedImageByLocalHash,
            knownActiveServerScopes: Array(knownActiveServerScopes),
            richTextByScope: richTextByScope
        )
        let url = stateFileURL(forNamespace: ns, createDirectory: false)
        let queue = ioQueue
        persistTask = Task {
            try? await Task.sleep(nanoseconds: 250_000_000)
            guard !Task.isCancelled else { return }
            await withCheckedContinuation { (continuation: CheckedContinuation<Void, Never>) in
                queue.async {
                    try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
                    if let encoded = try? JSONEncoder().encode(snapshot) {
                        try? encoded.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                    }
                    continuation.resume()
                }
            }
        }
    }

    // MARK: - Live ViewModel Registry & Focus Tracking

    public func register(viewModel: ChatViewModel) {
        registeredViewModels.removeAll { $0.viewModel == nil }
        if !registeredViewModels.contains(where: { $0.viewModel === viewModel }) {
            registeredViewModels.append(WeakViewModelBox(viewModel: viewModel))
        }
    }

    private func liveViewModel(forLocalKey localKey: String) -> ChatViewModel? {
        registeredViewModels.removeAll { $0.viewModel == nil }
        return registeredViewModels.first(where: { $0.viewModel?.draftKey == localKey })?.viewModel
    }

    public func setFocused(localKey: String?) {
        if let localKey, let scope = Self.scopeKey(forLocalKey: localKey) {
            focusedScopeKey = scope
        } else {
            focusedScopeKey = nil
        }
    }

    public func clearFocus(localKey: String) {
        guard let scope = Self.scopeKey(forLocalKey: localKey) else { return }
        if focusedScopeKey == scope {
            focusedScopeKey = nil
        }
    }

    public func conflict(forLocalKey localKey: String) -> DraftConflictState? {
        guard let scope = Self.scopeKey(forLocalKey: localKey) else { return nil }
        return pendingConflictByScope[scope]
    }

    public func isApplyingRemoteUpdate(forLocalKey localKey: String) -> Bool {
        guard let scope = Self.scopeKey(forLocalKey: localKey) else { return false }
        return isApplyingRemoteUpdateScopes.contains(scope)
    }

    // MARK: - Hashing Utilities

    public nonisolated static func sha256Hex(_ data: Data) -> String {
        let digest = SHA256.hash(data: data)
        return digest.map { String(format: "%02x", $0) }.joined()
    }

    /// Mirrors `hashDraftText` in `internal/proxy/drafts.go` (first 16 bytes of SHA-256 as lowercase hex).
    public nonisolated static func textHash(_ text: String) -> String {
        let digest = SHA256.hash(data: Data(text.utf8))
        return digest.prefix(16).map { String(format: "%02x", $0) }.joined()
    }

    // MARK: - Local Edit Hooks

    private func updateServerClockOffset(_ serverTimeMs: Int64?) {
        guard let serverTimeMs, serverTimeMs > 0 else { return }
        let localNowMs = Int64(Date().timeIntervalSince1970 * 1000)
        serverClockOffsetMs = serverTimeMs - localNowMs
        hasServerClockOffset = true
    }

    private func recordDirtyStartIfNeeded(scopeKey: String, forceRefresh: Bool = false) {
        if forceRefresh || !dirtyScopes.contains(scopeKey) || localDirtyStartedAtMsByScope[scopeKey] == nil {
            localDirtyStartedAtMsByScope[scopeKey] = Int64(Date().timeIntervalSince1970 * 1000)
        }
    }

    private func recordSyncedServerDraftState(_ remote: RoamingDraft, scopeKey: String) {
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

    private func snapshotMatchesFingerprint(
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

    private func matchesSentTombstone(_ snap: LocalDraftSnapshot, tombstone: RoamingDraft) -> Bool {
        let tHash = tombstone.sentTextHash.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let tAtts = Set(
            tombstone.sentAttachmentIds
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        guard !tHash.isEmpty || !tAtts.isEmpty else { return false }
        return snapshotMatchesFingerprint(snap, targetTextHash: tHash, targetAttIds: tAtts)
    }

    private func matchesLastSubmittedSnapshot(_ snap: LocalDraftSnapshot, scopeKey: String) -> Bool {
        guard let sub = lastSubmittedSnapshotByScope[scopeKey] else { return false }
        if Date().timeIntervalSince(sub.submittedAt) > 60.0 {
            lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
            return false
        }
        return snapshotMatchesFingerprint(snap, targetTextHash: sub.textHash, targetAttIds: sub.attachmentIds)
    }

    private func divergesFromLastSyncedState(_ snap: LocalDraftSnapshot, scopeKey: String) -> Bool {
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

    private func shouldPreserveActivelyTypedDraftAgainstSent(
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

    private func shouldPreserveLocalDraftOverStaleTombstone(_ remote: RoamingDraft, scopeKey: String) -> Bool {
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

    private func clearLocalDirtyTracking(scopeKey: String) {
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

        // Preserve existing records for remaining images, and reuse cached uploads by SHA-256.
        var nextRecords: [DraftImageAttachmentRecord] = []
        var missingUploads: [(data: Data, hash: String)] = []
        var seenHashes = Set<String>()

        for (data, hash) in zip(images, hashes) {
            if !seenHashes.insert(hash).inserted { continue }
            if let existing = prevRecords.first(where: { $0.localHash == hash }) {
                nextRecords.append(existing)
                removed.removeAll { $0 == existing.attachment.attachmentId.lowercased() }
            } else if let knownRec = imageRecordByLocalHash[hash] {
                nextRecords.append(knownRec)
                removed.removeAll { $0 == knownRec.attachment.attachmentId.lowercased() }
            } else if let uploaded = uploadedImageByLocalHash[hash] {
                let rec = DraftImageAttachmentRecord(localHash: hash, attachment: uploaded, isThumbnailOnly: false)
                nextRecords.append(rec)
                imageRecordByLocalHash[hash] = rec
                removed.removeAll { $0 == uploaded.attachmentId.lowercased() }
            } else {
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
        if !trimmed.isEmpty || !attIds.isEmpty {
            lastSubmittedSnapshotByScope[scopeKey] = SubmittedDraftSnapshot(
                textHash: trimmed.isEmpty ? "" : Self.textHash(trimmed),
                attachmentIds: attIds,
                submittedAt: Date()
            )
        } else {
            lastSubmittedSnapshotByScope.removeValue(forKey: scopeKey)
        }
        serverSyncedTextHashByScope.removeValue(forKey: scopeKey)
        serverSyncedAttIdsByScope.removeValue(forKey: scopeKey)
        undoRestoreGraceUntilByScope.removeValue(forKey: scopeKey)
        scheduledForcePushScopes.remove(scopeKey)
        pendingForceRepushScopes.remove(scopeKey)
        debounceTasksByScope[scopeKey]?.cancel()
        debounceTasksByScope[scopeKey] = nil
        clearLocalDirtyTracking(scopeKey: scopeKey)
        localComposerTouchedAtMsByScope.removeValue(forKey: scopeKey)
        pendingConflictByScope.removeValue(forKey: scopeKey)
        sendStartedEditGenByScope[scopeKey] = localEditGenByScope[scopeKey] ?? 0
        postSendGuardUntilByScope[scopeKey] = Date().addingTimeInterval(30.0)
    }

    private func hasNewLocalEditsSinceSend(scopeKey: String, localKey: String? = nil) -> Bool {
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
        forBtw: Bool = false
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

        let allowMediaAttachmentIds = forBtw ? supportsBtwMediaAttachmentIds : supportsCloudDraftSend
        for imgData in images {
            let hash = Self.sha256Hex(imgData)
            var record = scopeRecords.first(where: { $0.localHash == hash }) ?? imageRecordByLocalHash[hash]
            var uploadedAttId = record?.attachment.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                ?? uploadedImageByLocalHash[hash]?.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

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
           let sk = scopeKey,
           !dirtyScopes.contains(sk),
           !inFlightPushScopes.contains(sk),
           debounceTasksByScope[sk] == nil,
           pendingConflictByScope[sk] == nil,
           let rev = revByScope[sk], rev > 0,
           let syncedTextHash = serverSyncedTextHashByScope[sk],
           syncedTextHash == Self.sha256Hex(Data(text.utf8)),
           let syncedAttIds = serverSyncedAttIdsByScope[sk],
           syncedAttIds == Set(mediaAttachmentIds).union(attachmentIds) {
            cloudDraft = CloudDraftSendDescriptor(scopeKey: sk, rev: rev)
        }

        return ResolvedSendAttachments(
            inlineImages: inlineImages,
            mediaAttachmentIds: mediaAttachmentIds,
            attachmentIds: attachmentIds,
            cloudDraft: cloudDraft
        )
    }

    // MARK: - Eager Image Upload

    private func startEagerImageUpload(scopeKey: String, localKey: String, imageData: Data, localHash: String) {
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
        let displayName = "draft_\(localHash.prefix(8)).jpg"

        let uploadTask = Task<RoamingDraftAttachment?, Never> {
            let tmpURL = FileManager.default.temporaryDirectory
                .appendingPathComponent("mgy_roam_img_\(UUID().uuidString).jpg")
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
                    preferredExtension: imgExt.isEmpty ? "jpg" : imgExt
                )
                return RoamingDraftAttachment(
                    attachmentId: uploaded.id.lowercased(),
                    kind: "image",
                    filename: uploaded.name.isEmpty ? displayName : uploaded.name,
                    mimeType: uploaded.mime.isEmpty ? "image/jpeg" : uploaded.mime,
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

    private func attachUploadedImageRecord(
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

    private func pullDrafts(incremental: Bool, force: Bool) async {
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

    private struct LocalDraftSnapshot {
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

    private func isWithinUndoRestoreGrace(scopeKey: String) -> Bool {
        guard let until = undoRestoreGraceUntilByScope[scopeKey] else { return false }
        if Date().timeIntervalSinceReferenceDate < until.timeIntervalSinceReferenceDate { return true }
        undoRestoreGraceUntilByScope.removeValue(forKey: scopeKey)
        return false
    }

    private func pushDraft(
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

    private func applyIncomingRemoteDraft(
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
            // Ensure session entry exists locally for remote session:* / new:* scopes.
            if Self.isSessionLikeScope(scopeKey), CacheManager.shared.getLocalDraftSession(id: localKey) == nil {
                await adoptRemoteDraftSilently(remote, localKey: localKey, baseURL: baseURL, reqEpoch: reqEpoch, namespace: namespace)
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

    private func adoptRemoteDraftSilently(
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

    private func handleRemoteDeletedDraft(_ remote: RoamingDraft, scopeKey: String, localKey: String) {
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

    private func applyRemoteTombstone(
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

    private func hydrateImageAttachments(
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

    private func downloadAttachmentThumbnail(attachmentId: String, baseURL: URL) async -> Data? {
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

    private func safeThumbnailURL(for attachmentId: String) -> URL? {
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

    private func loadCachedThumbnail(attachmentId: String) -> Data? {
        guard let fileURL = safeThumbnailURL(for: attachmentId),
              let data = try? Data(contentsOf: fileURL),
              !data.isEmpty else {
            return nil
        }
        return data
    }

    private func saveCachedThumbnail(attachmentId: String, data: Data) {
        guard let fileURL = safeThumbnailURL(for: attachmentId) else { return }
        Task.detached(priority: .utility) {
            try? data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    private func mapRemoteFilesToDraftFiles(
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

    private static func formatGatewayLine(for att: RoamingDraftAttachment) -> String? {
        guard let path = att.gatewayPath?.trimmingCharacters(in: .whitespacesAndNewlines), !path.isEmpty else {
            return nil
        }
        let extRaw = (att.filename as NSString).pathExtension.lowercased()
        let ext = extRaw.isEmpty ? att.kind : extRaw
        let sizeLabel = Self.humanSize(att.sizeBytes ?? 0)
        return "- \(path) (\(ext), \(sizeLabel))"
    }

    private static func humanSize(_ n: Int64) -> String {
        if n >= (1 << 20) {
            return String(format: "%.1f MB", Double(n) / Double(1 << 20))
        }
        if n >= (1 << 10) {
            return "\(Int((Double(n) / Double(1 << 10)).rounded())) KB"
        }
        return "\(max(0, n)) B"
    }

    // MARK: - Local Snapshot Helpers

    private func currentLocalText(forLocalKey localKey: String) -> String {
        if let vm = liveViewModel(forLocalKey: localKey) {
            return vm.inputText
        }
        let cached = CacheManager.shared.getDraft(for: localKey)
        if !cached.isEmpty { return cached }
        return CacheManager.shared.getLocalDraftSession(id: localKey)?.draftText ?? ""
    }

    private func currentLocalImages(forLocalKey localKey: String) -> [Data] {
        if let vm = liveViewModel(forLocalKey: localKey) {
            return vm.selectedImageData
        }
        return CacheManager.shared.getDraftImages(for: localKey)
    }

    private func buildLocalSnapshot(scopeKey: String, localKey: String) -> LocalDraftSnapshot {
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
            let firstLine = text.trimmingCharacters(in: .whitespacesAndNewlines)
                .components(separatedBy: .newlines)
                .first?
                .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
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

    private func resolveProject(workspaceUri: String, workspaceName: String, fallback: ProjectItem?) -> ProjectItem {
        let trimmedUri = workspaceUri.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedName = workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedUri.isEmpty && (trimmedName.isEmpty || trimmedName == "Chat") {
            if let fallback, fallback.isPureChat { return fallback }
            return .pureChat
        }
        let projects = ProjectCacheManager.shared.loadProjects()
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
                rawId: nil,
                name: derivedName.isEmpty ? "Workspace" : derivedName,
                uri: trimmedUri,
                path: normalizedPath,
                isWorkspace: true
            )
        }
        if let match = projects.first(where: { $0.name == trimmedName || $0.displayName == trimmedName }) {
            return match
        }
        if let fallback, !fallback.isPureChat, fallback.name == trimmedName {
            return fallback
        }
        return ProjectItem(
            rawId: nil,
            name: trimmedName,
            uri: "",
            path: trimmedName,
            isWorkspace: true
        )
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

    private static func attachmentsEqual(_ a: [RoamingDraftAttachment], _ b: [RoamingDraftAttachment]) -> Bool {
        guard a.count == b.count else { return false }
        for i in 0..<a.count {
            if a[i].attachmentId.lowercased() != b[i].attachmentId.lowercased() {
                return false
            }
        }
        return true
    }

    private static func inferredAttachmentKind(for filename: String) -> String {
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

    private var canSyncWithGateway: Bool {
        AppSettings.shared.isPaired
            && !AppSettings.shared.isDemoMode
            && AppSettings.shared.serverURL != nil
            && !isEndpointUnsupportedForCurrentGateway
    }

    private func advanceGlobalRev(_ rev: UInt64) {
        if rev > globalRev {
            globalRev = rev
        }
    }

    private func resetWatermarksForServerStoreReset() {
        globalRev = 0
        revByScope.removeAll()
        lastPushedSignatureByScope.removeAll()
        schedulePersistState()
    }

    private func handleSyncError(_ error: Error, context: String) {
        if case let APIError.serverError(statusCode, _) = error,
           statusCode == 404 || statusCode == 405 || statusCode == 501 {
            isEndpointUnsupportedForCurrentGateway = true
            print("ℹ️ [RoamingDrafts] Gateway does not support /gateway/drafts (HTTP \(statusCode)); pausing sync until reconnect/switch")
            return
        }
        print("⚠️ [RoamingDrafts] \(context) failed: \(error.localizedDescription)")
    }
}
