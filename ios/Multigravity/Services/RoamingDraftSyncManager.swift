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
    @Published public internal(set) var pendingConflictByScope: [String: DraftConflictState] = [:]
    /// Highest server-acknowledged `globalRev` seen for the active gateway profile.
    @Published public internal(set) var globalRev: UInt64 = 0
    /// Monotonic tick incremented whenever a remote draft state is applied or resolved.
    @Published public internal(set) var syncTick: UInt64 = 0

    // MARK: - Device Identity

    static let deviceIdDefaultsKey = "ag_roaming_draft_device_id"
    public let deviceId: String

    public var deviceLabel: String {
        let name = UIDevice.current.name.trimmingCharacters(in: .whitespacesAndNewlines)
        if !name.isEmpty { return name }
        let model = UIDevice.current.model.trimmingCharacters(in: .whitespacesAndNewlines)
        return model.isEmpty ? "iPhone" : model
    }

    // MARK: - Scope Mapping

    static let remoteSessionPrefix = "local_draft_s_"
    static let remoteProjectPrefix = "local_draft_p_"
    static let homeDraftLocalKey = "local_draft_new_home"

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

    struct WeakViewModelBox {
        weak var viewModel: ChatViewModel?
    }

    nonisolated struct PersistedState: Codable, Sendable {
        var globalRev: UInt64
        var revByScope: [String: UInt64]
        var removedAttachmentIdsByScope: [String: [String]]
        var imageRecordsByScope: [String: [DraftImageAttachmentRecord]]
        var uploadedImageByLocalHash: [String: RoamingDraftAttachment]
        var knownActiveServerScopes: [String]
        var richTextByScope: [String: RoamingDraftRichText]
    }

    var storageNamespace: String = ""
    var revByScope: [String: UInt64] = [:]
    var removedAttachmentIdsByScope: [String: [String]] = [:]
    var imageRecordsByScope: [String: [DraftImageAttachmentRecord]] = [:]
    var uploadedImageByLocalHash: [String: RoamingDraftAttachment] = [:]
    var imageRecordByLocalHash: [String: DraftImageAttachmentRecord] = [:]
    var knownActiveServerScopes: Set<String> = []
    var richTextByScope: [String: RoamingDraftRichText] = [:]

    internal(set) var focusedScopeKey: String? = nil
    internal(set) var dirtyScopes: Set<String> = []
    var localEditGenByScope: [String: UInt64] = [:]
    /// Server-aligned epoch ms (`localNowMs + serverClockOffsetMs`) when a clean scope first became locally dirty.
    var localDirtyStartedAtMsByScope: [String: Int64] = [:]
    /// Local epoch ms when local-only composer tokens (slash commands / `@` context items) were last updated.
    var localComposerTouchedAtMsByScope: [String: Int64] = [:]
    /// Scopes that received an explicit local `ShareInbox` delivery and have not yet synced past any pre-existing server tombstone.
    var shareProtectedScopes: Set<String> = []
    /// Estimated `serverTimeMs - localNowMs` updated from `/gateway/drafts` responses.
    var serverClockOffsetMs: Int64 = 0
    var hasServerClockOffset: Bool = false
    var debounceTasksByScope: [String: Task<Void, Never>] = [:]
    var inFlightPushScopes: Set<String> = []
    var pendingRepushScopes: Set<String> = []
    var pendingForceRepushScopes: Set<String> = []
    var scheduledForcePushScopes: Set<String> = []
    var inFlightImageUploads: [String: Task<RoamingDraftAttachment?, Never>] = [:]
    var inFlightThumbDownloads: [String: Task<Data?, Never>] = [:]
    var lastPushedSignatureByScope: [String: String] = [:]
    var serverSyncedTextHashByScope: [String: String] = [:]
    var serverSyncedAttIdsByScope: [String: Set<String>] = [:]
    public internal(set) var supportsCloudDraftSend: Bool = false
    public internal(set) var supportsBtwMediaAttachmentIds: Bool = false
    struct SubmittedDraftSnapshot {
        let textHash: String
        let attachmentIds: Set<String>
        let submittedAt: Date
    }

    var isApplyingRemoteUpdateScopes: Set<String> = []
    var undoRestoreGraceUntilByScope: [String: Date] = [:]
    var sendStartedEditGenByScope: [String: UInt64] = [:]
    var postSendGuardUntilByScope: [String: Date] = [:]
    var lastSubmittedSnapshotByScope: [String: SubmittedDraftSnapshot] = [:]
    var registeredViewModels: [WeakViewModelBox] = []

    var pullTask: Task<Void, Never>? = nil
    var lastIncrementalPullAt: Date = .distantPast
    var isEndpointUnsupportedForCurrentGateway: Bool = false

    static let debounceNanoseconds: UInt64 = 800_000_000 // 800 ms
    /// Matches Go Gateway `maxDraftTextBytes` (`internal/proxy/drafts.go`: 512 KB UTF-8).
    public static let maxRoamingDraftTextBytes: Int = 512 * 1024
    static let maxGatewayAttachmentsPerMessage = 24
    static let maxCachedUploadedImages = 200

    let baseStateRoot: URL
    let baseThumbRoot: URL
    let ioQueue = DispatchQueue(label: "com.antigravity.mobile.roamingdrafts.io", qos: .utility)
    var persistTask: Task<Void, Never>? = nil
    var stateHydrationTask: Task<Void, Never>? = nil
    var stateLoadGeneration: UInt64 = 0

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

    func stateFileURL(forNamespace ns: String, createDirectory: Bool = true) -> URL {
        if ns.isEmpty {
            return baseStateRoot.appendingPathComponent("state.json")
        }
        let dir = baseStateRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        if createDirectory {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        }
        return dir.appendingPathComponent("state.json")
    }

    func thumbDir(forNamespace ns: String, createDirectory: Bool = true) -> URL {
        let dir: URL
        if ns.isEmpty {
            dir = baseThumbRoot
        } else {
            dir = baseThumbRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        }
        if createDirectory {
            try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        }
        return dir
    }

    public func switchStorageNamespace(_ namespace: String) {
        persistTask?.cancel()
        persistTask = nil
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
            persistTask?.cancel()
            persistTask = nil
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
        let thumbURL = thumbDir(forNamespace: namespace, createDirectory: false)
        ioQueue.async {
            try? FileManager.default.removeItem(at: stateURL)
            try? FileManager.default.removeItem(at: thumbURL)
        }
    }

    /// Evicts stale/expired attachment IDs (e.g. after gateway `not found in inbox`) across all
    /// upload caches and scope records so subsequent sends re-upload or inline fresh image bytes.
    public func evictStaleAttachmentIds(
        _ ids: Set<String>,
        localHashes: Set<String> = [],
        scopeKey: String? = nil
    ) {
        let normIds = Set(ids.map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }.filter { !$0.isEmpty })
        let normHashes = Set(localHashes.map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }.filter { !$0.isEmpty })
        guard !normIds.isEmpty || !normHashes.isEmpty || scopeKey != nil else { return }

        var affectedScopes: Set<String> = []
        if let sk = scopeKey?.trimmingCharacters(in: .whitespacesAndNewlines), !sk.isEmpty {
            affectedScopes.insert(sk)
        }

        uploadedImageByLocalHash = uploadedImageByLocalHash.filter { hash, att in
            let id = att.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return !normIds.contains(id) && !normHashes.contains(hash.lowercased())
        }
        imageRecordByLocalHash = imageRecordByLocalHash.filter { hash, rec in
            let id = rec.attachment.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return !normIds.contains(id) && !normHashes.contains(hash.lowercased())
        }
        for (sk, recs) in imageRecordsByScope {
            let filtered = recs.filter { rec in
                let id = rec.attachment.attachmentId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                return !normIds.contains(id) && !normHashes.contains(rec.localHash.lowercased())
            }
            if filtered.count != recs.count {
                affectedScopes.insert(sk)
                if filtered.isEmpty {
                    imageRecordsByScope.removeValue(forKey: sk)
                } else {
                    imageRecordsByScope[sk] = filtered
                }
            }
        }
        for hash in normHashes {
            inFlightImageUploads[hash]?.cancel()
            inFlightImageUploads.removeValue(forKey: hash)
        }
        for sk in affectedScopes {
            serverSyncedTextHashByScope.removeValue(forKey: sk)
            serverSyncedAttIdsByScope.removeValue(forKey: sk)
            lastPushedSignatureByScope.removeValue(forKey: sk)
        }
        schedulePersistState()
    }

    /// Clears persisted uploaded-image ID caches when the user clears local caches in Settings,
    /// without discarding active text drafts.
    public func clearUploadedImageCache() {
        for task in inFlightImageUploads.values { task.cancel() }
        inFlightImageUploads.removeAll()
        uploadedImageByLocalHash.removeAll()
        imageRecordByLocalHash.removeAll()
        imageRecordsByScope.removeAll()
        serverSyncedTextHashByScope.removeAll()
        serverSyncedAttIdsByScope.removeAll()
        lastPushedSignatureByScope.removeAll()
        schedulePersistState()
    }

    public func clearAllStorage() {
        switchStorageNamespace("")
        persistTask?.cancel()
        persistTask = nil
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

    func scheduleLoadPersistedState() {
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
            let nowMs = Int64(Date().timeIntervalSince1970 * 1000)
            for (k, v) in state.imageRecordsByScope where self.imageRecordsByScope[k] == nil {
                self.imageRecordsByScope[k] = v
                for rec in v where self.imageRecordByLocalHash[rec.localHash] == nil {
                    if ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: rec.attachment.addedAtMs, nowMs: nowMs) {
                        self.imageRecordByLocalHash[rec.localHash] = rec
                    }
                }
            }
            for (k, v) in state.uploadedImageByLocalHash where self.uploadedImageByLocalHash[k] == nil {
                if ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: v.addedAtMs, nowMs: nowMs) {
                    self.uploadedImageByLocalHash[k] = v
                }
            }
            self.knownActiveServerScopes.formUnion(state.knownActiveServerScopes)
            for (k, v) in state.richTextByScope where self.richTextByScope[k] == nil {
                self.richTextByScope[k] = v
            }
            self.syncTick &+= 1
        }
    }

    func schedulePersistState() {
        persistTask?.cancel()
        let ns = storageNamespace

        let activeImageHashes = Set(imageRecordsByScope.values.flatMap { $0.map(\.localHash) })
        if uploadedImageByLocalHash.count > Self.maxCachedUploadedImages {
            var next: [String: RoamingDraftAttachment] = [:]
            next.reserveCapacity(Self.maxCachedUploadedImages)
            // Always retain attachments referenced by currently active scopes before keeping historical entries.
            for hash in activeImageHashes {
                if let att = uploadedImageByLocalHash[hash] {
                    next[hash] = att
                }
            }
            if next.count < Self.maxCachedUploadedImages {
                for (hash, att) in uploadedImageByLocalHash where next[hash] == nil {
                    next[hash] = att
                    if next.count >= Self.maxCachedUploadedImages { break }
                }
            }
            uploadedImageByLocalHash = next
        }
        if imageRecordByLocalHash.count > Self.maxCachedUploadedImages {
            imageRecordByLocalHash = imageRecordByLocalHash.filter { hash, _ in
                activeImageHashes.contains(hash) || uploadedImageByLocalHash[hash] != nil
            }
        }
        let now = Date()
        if !undoRestoreGraceUntilByScope.isEmpty {
            undoRestoreGraceUntilByScope = undoRestoreGraceUntilByScope.filter { $0.value > now }
        }
        if !postSendGuardUntilByScope.isEmpty {
            postSendGuardUntilByScope = postSendGuardUntilByScope.filter { $0.value > now }
        }
        if !lastSubmittedSnapshotByScope.isEmpty {
            lastSubmittedSnapshotByScope = lastSubmittedSnapshotByScope.filter {
                now.timeIntervalSince($0.value.submittedAt) < 300
            }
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

    func liveViewModel(forLocalKey localKey: String) -> ChatViewModel? {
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

}
