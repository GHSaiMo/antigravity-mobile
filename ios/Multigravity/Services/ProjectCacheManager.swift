import Foundation

public final class ProjectCacheManager: @unchecked Sendable {
    public static let shared = ProjectCacheManager()

    private let baseDir: URL
    private let lock = NSLock()
    private let ioQueue = DispatchQueue(label: "com.antigravity.mobile.projects.cache.io", qos: .utility)

    private var storageNamespace: String = ""
    private var memProjects: [ProjectItem]?
    private var inFlightFetch: (id: UInt64, key: String, task: Task<[ProjectItem], Never>)?
    private var nextFetchID: UInt64 = 0
    private var lastSuccessfulFetchAtByKey: [String: Date] = [:]
    private static let fetchTTL: TimeInterval = 20.0

    private init() {
        let fm = FileManager.default
        let base = fm.urls(for: .cachesDirectory, in: .userDomainMask).first ?? fm.temporaryDirectory
        let dir = base.appendingPathComponent("AntigravityCache", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        self.baseDir = dir
    }

    private func fileURL(forNamespace ns: String) -> URL {
        if ns.isEmpty {
            return baseDir.appendingPathComponent("projects.json")
        }
        let dir = baseDir.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.appendingPathComponent("projects.json")
    }

    public func switchStorageNamespace(_ namespace: String) {
        lock.lock()
        storageNamespace = namespace
        memProjects = nil
        let previousFetch = inFlightFetch
        inFlightFetch = nil
        lastSuccessfulFetchAtByKey.removeAll()
        lock.unlock()
        previousFetch?.task.cancel()
    }

    public func clearStorage(forNamespace namespace: String) {
        lock.lock()
        if storageNamespace == namespace {
            memProjects = nil
            lastSuccessfulFetchAtByKey.removeAll()
        }
        lock.unlock()
        let url = fileURL(forNamespace: namespace)
        ioQueue.async {
            try? FileManager.default.removeItem(at: url)
        }
    }

    /// Loads cached projects from in-memory cache or local disk storage (projects.json).
    /// Returns an empty array if projects have never been fetched and cached before.
    public func loadProjects() -> [ProjectItem] {
        lock.lock()
        if let mem = memProjects, !mem.isEmpty {
            lock.unlock()
            return mem
        }
        let ns = storageNamespace
        lock.unlock()

        if let data = try? Data(contentsOf: fileURL(forNamespace: ns)) {
            let decoder = JSONDecoder()
            decoder.dateDecodingStrategy = .iso8601
            if let decoded = try? decoder.decode([ProjectItem].self, from: data), !decoded.isEmpty {
                lock.lock()
                if storageNamespace == ns {
                    memProjects = decoded
                }
                lock.unlock()
                return decoded
            }
        }

        return []
    }

    /// Persists project list to in-memory cache and asynchronously writes to local disk.
    public func saveProjects(_ items: [ProjectItem]) {
        guard !items.isEmpty else { return }

        lock.lock()
        let ns = storageNamespace
        memProjects = items
        lock.unlock()

        let fileURL = fileURL(forNamespace: ns)
        ioQueue.async {
            let encoder = JSONEncoder()
            encoder.dateEncodingStrategy = .iso8601
            if let data = try? encoder.encode(items) {
                try? data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            }
        }
    }

    private func clearInFlightFetch(matchingId id: UInt64) {
        lock.withLock {
            if inFlightFetch?.id == id {
                inFlightFetch = nil
            }
        }
    }

    private func currentStorageNamespace() -> String {
        lock.withLock { storageNamespace }
    }

    private func cachedProjectsIfFresh(startEpoch: UInt64, url: URL) -> [ProjectItem]? {
        lock.withLock {
            let key = "\(startEpoch)|\(storageNamespace)|\(url.absoluteString)"
            guard let cached = memProjects, !cached.isEmpty,
                  let lastFetched = lastSuccessfulFetchAtByKey[key],
                  Date().timeIntervalSince(lastFetched) < Self.fetchTTL else {
                return nil
            }
            return cached
        }
    }

    private func recordSuccessfulFetch(key: String) {
        lock.withLock {
            lastSuccessfulFetchAtByKey[key] = Date()
        }
    }

    private func acquireOrStartFetchTask(startEpoch: UInt64, url: URL) -> Task<[ProjectItem], Never> {
        lock.withLock {
            let startNamespace = storageNamespace
            let key = "\(startEpoch)|\(startNamespace)|\(url.absoluteString)"
            if let existing = inFlightFetch, existing.key == key {
                return existing.task
            }
            nextFetchID &+= 1
            let fetchID = nextFetchID
            let newTask = Task<[ProjectItem], Never> { [weak self] in
                guard let self else { return [] }
                defer { self.clearInFlightFetch(matchingId: fetchID) }
                do {
                    let fetched = try await APIClient.shared.fetchProjects(baseURL: url)
                    guard GatewayRuntimeState.shared.epoch == startEpoch,
                          self.currentStorageNamespace() == startNamespace else {
                        return self.loadProjects()
                    }
                    if !fetched.isEmpty {
                        self.saveProjects(fetched)
                        self.recordSuccessfulFetch(key: key)
                        return fetched
                    }
                } catch {
                    // Keep existing local disk cache if network request fails
                }
                return self.loadProjects()
            }
            inFlightFetch = (id: fetchID, key: key, task: newTask)
            return newTask
        }
    }

    /// Asynchronously fetches upstream projects from the gateway and saves them to local cache.
    @discardableResult
    public func fetchAndCacheProjects(baseURL: URL? = nil, force: Bool = false) async -> [ProjectItem] {
        guard AppSettings.shared.isPaired else {
            return loadProjects()
        }
        guard let url = baseURL ?? AppSettings.shared.gatewayURL else {
            return loadProjects()
        }

        let startEpoch = GatewayRuntimeState.shared.epoch
        if !force, let fresh = cachedProjectsIfFresh(startEpoch: startEpoch, url: url) {
            return fresh
        }
        let task = acquireOrStartFetchTask(startEpoch: startEpoch, url: url)
        return await task.value
    }
}
