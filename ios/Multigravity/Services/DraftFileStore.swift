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
    private var existingDraftDirs: Set<String>? = nil

    private func safeKey(_ key: String) -> String {
        key.replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: ":", with: "_")
    }

    private func ensureExistingDirsLoadedLocked() -> Set<String> {
        if let dirs = existingDraftDirs {
            return dirs
        }
        let names = (try? FileManager.default.contentsOfDirectory(atPath: root.path)) ?? []
        let set = Set(names)
        existingDraftDirs = set
        return set
    }

    private func rootDir(forNamespace ns: String) -> URL {
        if ns.isEmpty { return baseRoot }
        return baseRoot.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
    }

    private var root: URL {
        rootDir(forNamespace: storageNamespace)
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
        return root.appendingPathComponent(safeKey(key), isDirectory: true)
    }
    
    public func localURL(for file: DraftFile, key: String) -> URL {
        directory(for: key).appendingPathComponent(file.fileName)
    }
    
    public func save(key: String, files: [DraftFile]) {
        guard !key.isEmpty else { return }
        lock.lock(); defer { lock.unlock() }
        let safe = safeKey(key)
        let dir = root.appendingPathComponent(safe, isDirectory: true)
        let meta = dir.appendingPathComponent("meta.json")
        if files.isEmpty {
            hasFilesCache[key] = false
            existingDraftDirs?.remove(safe)
            try? FileManager.default.removeItem(at: dir)
            return
        }
        hasFilesCache[key] = true
        existingDraftDirs?.insert(safe)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        if let data = try? JSONEncoder().encode(files) {
            try? data.write(to: meta, options: .atomic)
        }
    }

    /// Atomically updates a single file record inside `meta.json` if that draft and file still exist.
    /// Safe to invoke after a `ChatViewModel` has been deallocated so completed uploads survive leaving a chat.
    @discardableResult
    public func updateFile(key: String, fileId: String, _ transform: (inout DraftFile) -> Void) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock(); defer { lock.unlock() }
        let dir = directory(for: key)
        let meta = dir.appendingPathComponent("meta.json")
        guard let data = try? Data(contentsOf: meta),
              var files = try? JSONDecoder().decode([DraftFile].self, from: data),
              let idx = files.firstIndex(where: { $0.id == fileId }) else {
            return false
        }
        transform(&files[idx])
        if let encoded = try? JSONEncoder().encode(files) {
            try? encoded.write(to: meta, options: .atomic)
        }
        return true
    }
    
    /// Loads a draft's files. Entries that were not fully uploaded and whose local copy is gone are dropped.
    public func load(key: String) -> [DraftFile] {
        guard !key.isEmpty else { return [] }
        lock.lock(); defer { lock.unlock() }
        let dir = directory(for: key)
        guard let data = try? Data(contentsOf: dir.appendingPathComponent("meta.json")),
              let files = try? JSONDecoder().decode([DraftFile].self, from: data) else { return [] }
        return files.filter {
            $0.isUploaded || FileManager.default.fileExists(atPath: dir.appendingPathComponent($0.fileName).path)
        }
    }
    
    public func hasFiles(for key: String) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock()
        if let cached = hasFilesCache[key] {
            lock.unlock()
            return cached
        }
        let dirs = ensureExistingDirsLoadedLocked()
        if !dirs.contains(safeKey(key)) {
            hasFilesCache[key] = false
            lock.unlock()
            return false
        }
        lock.unlock()
        let present = !load(key: key).isEmpty
        lock.lock()
        hasFilesCache[key] = present
        lock.unlock()
        return present
    }
    
    /// Removes the metadata and local copies of a draft's files.
    public func clear(key: String) {
        guard !key.isEmpty else { return }
        lock.lock(); defer { lock.unlock() }
        hasFilesCache[key] = false
        existingDraftDirs?.remove(safeKey(key))
        try? FileManager.default.removeItem(at: directory(for: key))
    }
}
