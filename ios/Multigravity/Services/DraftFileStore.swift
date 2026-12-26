import Foundation

/// Persists the files attached to a draft: the local copies plus a `meta.json` describing them.
///
/// Lives in Application Support (not Caches) so that a pending upload is not purged by the system.
public final class DraftFileStore: @unchecked Sendable {
    public static let shared = DraftFileStore()
    
    private let baseRoot: URL
    private let lock = NSLock()
    private var storageNamespace: String = ""
    private var hasFilesCache: [String: Bool] = [:]
    private static let maxHasFilesCacheEntries = 512
    private var existingDraftDirs: Set<String>? = nil

    private func setHasFilesCachedLocked(_ key: String, _ present: Bool) {
        if hasFilesCache[key] == nil && hasFilesCache.count >= Self.maxHasFilesCacheEntries {
            hasFilesCache.removeAll(keepingCapacity: true)
        }
        hasFilesCache[key] = present
    }

    private func safeKey(_ key: String) -> String {
        let cleaned = key
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .filter { !$0.isNewline && $0 != "\0" }
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.allSatisfy({ $0 == "." }) {
            return "_invalid"
        }
        return cleaned
    }

    private func safeFileName(_ raw: String) -> String {
        let last = (raw as NSString).lastPathComponent
        let cleaned = last
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .filter { !$0.isNewline && $0 != "\0" }
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.allSatisfy({ $0 == "." }) {
            return "_file"
        }
        return cleaned
    }

    private func ensureExistingDirsLoadedLocked() -> Set<String> {
        if let dirs = existingDraftDirs {
            return dirs
        }
        let names = (try? FileManager.default.contentsOfDirectory(atPath: rootLocked.path)) ?? []
        let set = Set(names)
        existingDraftDirs = set
        return set
    }

    private func rootDir(forNamespace ns: String) -> URL {
        if ns.isEmpty { return baseRoot }
        return baseRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(safeKey(ns), isDirectory: true)
    }

    private var rootLocked: URL {
        rootDir(forNamespace: storageNamespace)
    }

    private func directoryLocked(for key: String) -> URL {
        rootLocked.appendingPathComponent(safeKey(key), isDirectory: true)
    }
    
    private init() {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        baseRoot = base.appendingPathComponent("draft_files", isDirectory: true)
        try? FileManager.default.createDirectory(at: baseRoot, withIntermediateDirectories: true)
    }

    public func switchStorageNamespace(_ namespace: String) {
        lock.lock()
        storageNamespace = namespace
        hasFilesCache.removeAll()
        existingDraftDirs = nil
        let dir = rootDir(forNamespace: namespace)
        lock.unlock()
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    }

    public func clearStorage(forNamespace namespace: String) {
        lock.lock()
        if storageNamespace == namespace {
            hasFilesCache.removeAll()
            existingDraftDirs = nil
        }
        let dir = rootDir(forNamespace: namespace)
        lock.unlock()
        if namespace.isEmpty {
            if let items = try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
                for item in items where item.lastPathComponent != "profiles" {
                    try? FileManager.default.removeItem(at: item)
                }
            }
        } else {
            try? FileManager.default.removeItem(at: dir)
        }
    }
    
    public func directory(for key: String) -> URL {
        lock.lock()
        let dir = directoryLocked(for: key)
        lock.unlock()
        return dir
    }
    
    public func localURL(for file: DraftFile, key: String) -> URL {
        directory(for: key).appendingPathComponent(safeFileName(file.fileName))
    }
    
    public func save(key: String, files: [DraftFile]) {
        guard !key.isEmpty else { return }
        lock.lock(); defer { lock.unlock() }
        let safe = safeKey(key)
        let dir = rootLocked.appendingPathComponent(safe, isDirectory: true)
        let meta = dir.appendingPathComponent("meta.json")
        if files.isEmpty {
            setHasFilesCachedLocked(key, false)
            existingDraftDirs?.remove(safe)
            try? FileManager.default.removeItem(at: dir)
            return
        }
        setHasFilesCachedLocked(key, true)
        existingDraftDirs?.insert(safe)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        if let data = try? JSONEncoder().encode(files) {
            try? data.write(to: meta, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    /// Atomically updates a single file record inside `meta.json` if that draft and file still exist.
    /// Safe to invoke after a `ChatViewModel` has been deallocated so completed uploads survive leaving a chat.
    @discardableResult
    public func updateFile(key: String, fileId: String, _ transform: (inout DraftFile) -> Void) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock(); defer { lock.unlock() }
        let dir = directoryLocked(for: key)
        let meta = dir.appendingPathComponent("meta.json")
        guard let data = try? Data(contentsOf: meta),
              var files = try? JSONDecoder().decode([DraftFile].self, from: data),
              let idx = files.firstIndex(where: { $0.id == fileId }) else {
            return false
        }
        transform(&files[idx])
        if let encoded = try? JSONEncoder().encode(files) {
            try? encoded.write(to: meta, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
        return true
    }
    
    /// Loads a draft's files. Entries that were not fully uploaded and whose local copy is gone are dropped.
    public func load(key: String) -> [DraftFile] {
        guard !key.isEmpty else { return [] }
        lock.lock(); defer { lock.unlock() }
        return loadLocked(key: key)
    }

    private func loadLocked(key: String) -> [DraftFile] {
        let dir = directoryLocked(for: key)
        guard let data = try? Data(contentsOf: dir.appendingPathComponent("meta.json")),
              let files = try? JSONDecoder().decode([DraftFile].self, from: data) else { return [] }
        return files.filter {
            $0.isUploaded
                || (!$0.fileName.isEmpty && FileManager.default.fileExists(atPath: dir.appendingPathComponent(safeFileName($0.fileName)).path))
                || $0.state == .pending
                || $0.state == .compressing
                || $0.state == .uploading
                || $0.state == .failed
        }
    }
    
    public func hasFiles(for key: String) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock(); defer { lock.unlock() }
        if let cached = hasFilesCache[key] {
            return cached
        }
        let dirs = ensureExistingDirsLoadedLocked()
        if !dirs.contains(safeKey(key)) {
            setHasFilesCachedLocked(key, false)
            return false
        }
        let present = !loadLocked(key: key).isEmpty
        setHasFilesCachedLocked(key, present)
        return present
    }

    /// Returns the set of draft keys that currently have attached files, in O(|draftDirs|).
    public func activeDraftKeys() -> Set<String> {
        lock.lock()
        let dirs = ensureExistingDirsLoadedLocked()
        lock.unlock()
        guard !dirs.isEmpty else { return [] }
        var result = Set<String>()
        for dirName in dirs {
            if hasFiles(for: dirName) {
                result.insert(dirName)
            }
        }
        return result
    }
    
    /// Removes the metadata and local copies of a draft's files.
    public func clear(key: String) {
        guard !key.isEmpty else { return }
        lock.lock(); defer { lock.unlock() }
        setHasFilesCachedLocked(key, false)
        existingDraftDirs?.remove(safeKey(key))
        try? FileManager.default.removeItem(at: directoryLocked(for: key))
    }
}

public extension Notification.Name {
    static let draftFileUploadDidUpdate = Notification.Name("multigravity.draftFileUploadDidUpdate")
}

/// App-lifetime background coordinator for draft file/video exports, compressions, and gateway uploads.
/// Owning tasks here (instead of on transient `ChatViewModel` instances) guarantees that navigating back
/// to the conversation list or switching conversations NEVER interrupts an in-flight photo/video upload.
@MainActor
public final class DraftFileUploadManager {
    public static let shared = DraftFileUploadManager()

    private struct Key: Hashable {
        let draftKey: String
        let fileId: String
    }

    private var activeTasks: [Key: Task<Void, Never>] = [:]
    private var activeTaskIDs: [Key: UUID] = [:]
    private var liveProgress: [Key: Double] = [:]
    private var liveStates: [Key: UploadState] = [:]

    private init() {}

    public func isActive(draftKey: String, fileId: String) -> Bool {
        activeTasks[Key(draftKey: draftKey, fileId: fileId)] != nil
    }

    public func liveOverlay(draftKey: String, file: DraftFile) -> DraftFile {
        let k = Key(draftKey: draftKey, fileId: file.id)
        guard activeTasks[k] != nil else { return file }
        var copy = file
        if let st = liveStates[k] { copy.state = st }
        if let p = liveProgress[k] { copy.progress = max(copy.progress, p) }
        return copy
    }

    public func registerTask(
        draftKey: String,
        fileId: String,
        taskID: UUID = UUID(),
        initialState: UploadState,
        task: Task<Void, Never>
    ) {
        let k = Key(draftKey: draftKey, fileId: fileId)
        activeTasks[k]?.cancel()
        activeTasks[k] = task
        activeTaskIDs[k] = taskID
        liveStates[k] = initialState
        liveProgress[k] = 0
    }

    public func updateLiveProgress(
        draftKey: String,
        fileId: String,
        taskID: UUID? = nil,
        state: UploadState,
        progress: Double
    ) {
        let k = Key(draftKey: draftKey, fileId: fileId)
        if let taskID, activeTaskIDs[k] != taskID { return }
        liveStates[k] = state
        liveProgress[k] = max(liveProgress[k] ?? 0, progress)
        postUpdate(draftKey: draftKey, fileId: fileId, state: state, progress: liveProgress[k] ?? progress)
    }

    public func finishTask(draftKey: String, fileId: String, taskID: UUID? = nil) {
        let k = Key(draftKey: draftKey, fileId: fileId)
        if let taskID, activeTaskIDs[k] != taskID { return }
        activeTasks[k] = nil
        activeTaskIDs[k] = nil
        liveStates[k] = nil
        liveProgress[k] = nil
    }

    public func cancel(draftKey: String, fileId: String) {
        let k = Key(draftKey: draftKey, fileId: fileId)
        activeTasks[k]?.cancel()
        activeTasks[k] = nil
        activeTaskIDs[k] = nil
        liveStates[k] = nil
        liveProgress[k] = nil
    }

    public func cancelAll(draftKey: String) {
        let matching = activeTasks.keys.filter { $0.draftKey == draftKey }
        for k in matching {
            activeTasks[k]?.cancel()
            activeTasks[k] = nil
            activeTaskIDs[k] = nil
            liveStates[k] = nil
            liveProgress[k] = nil
        }
    }

    public func cancelAll() {
        for task in activeTasks.values {
            task.cancel()
        }
        activeTasks.removeAll()
        activeTaskIDs.removeAll()
        liveStates.removeAll()
        liveProgress.removeAll()
    }

    public func postUpdate(draftKey: String, fileId: String, state: UploadState? = nil, progress: Double? = nil) {
        var info: [String: Any] = ["draftKey": draftKey, "fileId": fileId]
        if let state { info["state"] = state.rawValue }
        if let progress { info["progress"] = progress }
        NotificationCenter.default.post(name: .draftFileUploadDidUpdate, object: draftKey, userInfo: info)
    }
}
