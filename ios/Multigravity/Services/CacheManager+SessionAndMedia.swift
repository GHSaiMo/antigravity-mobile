import Foundation
import CryptoKit
#if canImport(UIKit)
import UIKit
#endif

extension CacheManager {
    // MARK: - Chat Session Cache
    
    public nonisolated func saveSession(_ session: CachedChatSession) {
        guard Self.isValidCascadeId(session.cascadeId) else { return }
        lock.lock()
        insertMemSessionLocked(session)
        lock.unlock()
        
        if let t = session.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty, t != "未命名会话" {
            updateConversationTitle(cascadeId: session.cascadeId, newTitle: t)
        } else if let firstUserMsg = session.messages.first(where: { $0.isUser }),
                  let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
            let derived = String(prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).prefix(36))
            if !derived.isEmpty {
                updateConversationTitle(cascadeId: session.cascadeId, newTitle: derived)
            }
        }
        
        let cascadeId = session.cascadeId
        let isStreaming = Self.isStreamingSessionStatus(session.status)
        lock.lock()
        pendingSessionWrites[cascadeId] = session
        let targetDir = directory(forNamespace: storageNamespace)
        let existing = pendingSessionWriteWorkItems[cascadeId]
        let shouldSchedule: Bool
        if let existing {
            if existing.isStreamingDelay && !isStreaming {
                // Session just finished/became idle: cancel the slower 15s streaming timer
                // and reschedule on the faster 3s idle cadence so completed turns persist promptly.
                existing.workItem.cancel()
                pendingSessionWriteWorkItems.removeValue(forKey: cascadeId)
                shouldSchedule = true
            } else {
                shouldSchedule = false
            }
        } else {
            shouldSchedule = true
        }
        var scheduledWorkItem: DispatchWorkItem?
        let delay = isStreaming ? Self.streamingSessionWriteInterval : Self.idleSessionWriteInterval
        if shouldSchedule {
            let workItem = DispatchWorkItem { [weak self] in
                self?.writePendingSession(cascadeId, targetDir: targetDir)
            }
            pendingSessionWriteWorkItems[cascadeId] = (workItem: workItem, isStreamingDelay: isStreaming)
            scheduledWorkItem = workItem
        }
        lock.unlock()
        if let scheduledWorkItem {
            ioQueue.asyncAfter(deadline: .now() + delay, execute: scheduledWorkItem)
        }
    }

    /// Keep full loaded conversation history on disk (up to configurable retention days & 1 GB cap)
    /// so jumping to previous turns hits local cache with 0 network latency; only strip huge inline
    /// base64 blobs when remote image URLs are already available.
    nonisolated static let maxDiskCachedMessages = 10_000

    /// Returns a disk-safe copy preserving full loaded history (no 40-message truncation) while
    /// keeping `turnOutline` and `historyEpoch` intact for incremental tail catch-up on reopen.
    nonisolated static func trimmedForDiskPersistence(_ session: CachedChatSession) -> CachedChatSession {
        guard session.messages.count > maxDiskCachedMessages else { return session }
        let dropped = session.messages.count - maxDiskCachedMessages
        let tail = Array(session.messages.suffix(maxDiskCachedMessages))
        let adjustedOffset = max(0, session.nextOffset) + dropped
        return CachedChatSession(
            cascadeId: session.cascadeId,
            status: session.status,
            duration: session.duration,
            stepCount: session.stepCount,
            totalTools: session.totalTools,
            hasMore: true,
            nextOffset: adjustedOffset,
            messages: tail,
            turnOutline: session.turnOutline,
            title: session.title,
            cascadeConfigRaw: session.cascadeConfigRaw,
            canProceed: session.canProceed,
            proceedArtifactUri: session.proceedArtifactUri,
            pendingInteraction: session.pendingInteraction,
            queuedMessages: session.queuedMessages,
            runningTasks: session.runningTasks,
            subagents: session.subagents,
            contextMeter: session.contextMeter,
            activeFocus: session.activeFocus,
            activeFocusStartedAt: session.activeFocusStartedAt,
            activePlan: session.activePlan,
            swarmBrief: session.swarmBrief,
            hasGitChanges: session.hasGitChanges,
            hasUncommittedFiles: session.hasUncommittedFiles,
            gitChipLabel: session.gitChipLabel,
            hasSessionChanges: session.hasSessionChanges,
            workspaceName: session.workspaceName,
            branchOrigin: session.branchOrigin,
            sideQuestions: session.sideQuestions,
            historyEpoch: session.historyEpoch,
            savedAt: session.savedAt
        )
    }

    nonisolated func rollingRetentionSeconds() -> TimeInterval {
        let days = UserDefaults.standard.integer(forKey: "antigravity.cache_retention_days")
        let effectiveDays = (days >= 1 && days <= 30) ? days : 2
        return TimeInterval(effectiveDays) * 86400.0
    }

    nonisolated func rollingTotalBudgetBytes() -> Int64 {
        let mb = UserDefaults.standard.integer(forKey: "antigravity.media_cache_max_mb")
        let effectiveMB = (mb >= 100 && mb <= 4096) ? mb : 1024
        return Int64(effectiveMB) * 1024 * 1024
    }

    /// Runs on `ioQueue`: encodes and writes the latest pending snapshot of one session.
    nonisolated func writePendingSession(_ cascadeId: String, targetDir: URL? = nil) {
        lock.lock()
        let session = pendingSessionWrites.removeValue(forKey: cascadeId)
        pendingSessionWriteWorkItems.removeValue(forKey: cascadeId)
        let resolvedDir = targetDir ?? directory(forNamespace: storageNamespace)
        lock.unlock()
        guard Self.isValidCascadeId(cascadeId),
              let session else { return }
        writeSessionSnapshotOnIOQueue(cascadeId: cascadeId, session: session, targetDir: resolvedDir)
    }

    /// Runs on `ioQueue`: skips identical session rewrites via SHA-256 deduplication (with stabilized `savedAt`)
    /// and rate-limits directory pruning to avoid excessive disk I/O.
    nonisolated func writeSessionSnapshotOnIOQueue(cascadeId: String, session: CachedChatSession, targetDir: URL) {
        guard Self.isValidCascadeId(cascadeId) else { return }
        let fileURL = targetDir.appendingPathComponent("sessions/\(cascadeId).json")
        let fileKey = fileURL.standardizedFileURL.path
        lock.lock()
        let canonicalSavedAt = lastPersistedSessionSavedAt[fileKey] ?? session.savedAt
        lock.unlock()
        let diskSession = Self.trimmedForDiskPersistence(session).withSavedAt(canonicalSavedAt)
        guard let data = try? Self.deterministicEncoder.encode(diskSession) else { return }
        let didWrite = writeDataIfChangedOnIOQueue(data, to: fileURL)
        guard didWrite else { return }

        lock.lock()
        lastPersistedSessionSavedAt[fileKey] = canonicalSavedAt
        let now = Date()
        let shouldPrune = now.timeIntervalSince(lastSessionPruneAt) >= Self.sessionPruneMinInterval
        if shouldPrune {
            lastSessionPruneAt = now
        }
        lock.unlock()

        if shouldPrune {
            pruneSessionFiles(in: targetDir, maxCount: Self.maxDiskSessions)
        }
    }

    nonisolated func pruneSessionFiles(in targetDir: URL? = nil, maxCount: Int = 200) {
        let baseDir = targetDir ?? cacheDir
        let sessionsDir = baseDir.appendingPathComponent("sessions", isDirectory: true)
        let fm = FileManager.default
        guard let urls = try? fm.contentsOfDirectory(
            at: sessionsDir,
            includingPropertiesForKeys: [.contentModificationDateKey, .fileSizeKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let jsonFiles = urls.filter { $0.pathExtension == "json" }
        let now = Date()
        let cutoff = now.addingTimeInterval(-rollingRetentionSeconds())
        var alive: [(url: URL, date: Date, size: Int64)] = []
        var totalBytes: Int64 = 0
        var removedKeys: [String] = []
        for u in jsonFiles {
            let rv = try? u.resourceValues(forKeys: [.contentModificationDateKey, .fileSizeKey])
            let d = rv?.contentModificationDate ?? .distantPast
            let sz = Int64(rv?.fileSize ?? 0)
            if d < cutoff {
                try? fm.removeItem(at: u)
                removedKeys.append(u.standardizedFileURL.path)
            } else {
                alive.append((u, d, sz))
                totalBytes += sz
            }
        }
        if alive.count > maxCount || totalBytes > Self.maxSessionDiskBytes {
            let sorted = alive.sorted { $0.date < $1.date }
            var remainingCount = alive.count
            for stale in sorted {
                guard remainingCount > maxCount || totalBytes > Self.maxSessionDiskBytes else { break }
                try? fm.removeItem(at: stale.url)
                removedKeys.append(stale.url.standardizedFileURL.path)
                remainingCount -= 1
                totalBytes -= stale.size
            }
        }
        if !removedKeys.isEmpty {
            lock.lock()
            for key in removedKeys {
                lastWrittenFileDigests.removeValue(forKey: key)
                lastPersistedSessionSavedAt.removeValue(forKey: key)
            }
            lock.unlock()
        }
    }

    // MARK: - Persistent Media Cache (1x Physical Dedupe via Alias Map, default 2d / 1GB rolling LRU)

    public nonisolated var mediaCacheDirectory: URL {
        let dir = cacheDir.appendingPathComponent("media_cache", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    nonisolated func loadMediaAliasesLocked(in dir: URL) -> [String: String] {
        if let cached = memMediaAliases {
            return cached
        }
        let aliasFile = dir.appendingPathComponent(Self.mediaAliasesFilename)
        if let data = try? Data(contentsOf: aliasFile),
           let decoded = try? Self.decoder.decode([String: String].self, from: data) {
            memMediaAliases = decoded
            return decoded
        }
        memMediaAliases = [:]
        return [:]
    }

    nonisolated func persistMediaAliasesLocked(_ aliases: [String: String], in dir: URL) {
        memMediaAliases = aliases
        guard let data = try? Self.encoder.encode(aliases) else { return }
        let aliasFile = dir.appendingPathComponent(Self.mediaAliasesFilename)
        ioQueue.async {
            try? data.write(to: aliasFile, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    nonisolated static func stableMediaHash(_ key: String) -> String {
        var hash: UInt64 = 14695981039346656037
        for b in key.utf8 {
            hash ^= UInt64(b)
            hash = hash &* 1099511628211
        }
        return String(format: "%016llx", hash)
    }

    nonisolated func loadMediaStemIndexLocked(in dir: URL) -> [String: String] {
        if let cached = memMediaStemIndex {
            return cached
        }
        var index: [String: String] = [:]
        if let urls = try? FileManager.default.contentsOfDirectory(
            at: dir,
            includingPropertiesForKeys: nil,
            options: [.skipsHiddenFiles]
        ) {
            index.reserveCapacity(urls.count)
            for url in urls {
                let name = url.lastPathComponent
                guard name != Self.mediaAliasesFilename else { continue }
                let stem = url.deletingPathExtension().lastPathComponent
                if !stem.isEmpty {
                    index[stem] = name
                }
            }
        }
        memMediaStemIndex = index
        return index
    }

    nonisolated func scheduleRollingCachePruneIfNeeded() {
        let now = Date()
        lock.lock()
        guard now.timeIntervalSince(lastRollingCachePruneAt) >= Self.rollingCachePruneMinInterval else {
            lock.unlock()
            return
        }
        lastRollingCachePruneAt = now
        lock.unlock()
        ioQueue.async { [weak self] in
            self?.pruneRollingCaches()
        }
    }

    nonisolated func validateCachedMediaURL(_ fileURL: URL) -> URL? {
        let fm = FileManager.default
        guard fm.fileExists(atPath: fileURL.path) else { return nil }
        let now = Date()
        let cutoff = now.addingTimeInterval(-rollingRetentionSeconds())
        let mdate = try? fileURL.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate
        if let mdate, mdate < cutoff {
            try? fm.removeItem(at: fileURL)
            let stem = fileURL.deletingPathExtension().lastPathComponent
            let stdPath = fileURL.standardizedFileURL.path
            lock.lock()
            if memMediaStemIndex?[stem] == fileURL.lastPathComponent {
                memMediaStemIndex?.removeValue(forKey: stem)
            }
            lastMediaMtimeTouchByPath.removeValue(forKey: stdPath)
            lock.unlock()
            return nil
        }
        let stdPath = fileURL.standardizedFileURL.path
        let shouldTouch: Bool = {
            if let mdate, now.timeIntervalSince(mdate) < Self.mediaMtimeTouchMinInterval {
                return false
            }
            lock.lock()
            defer { lock.unlock() }
            if let lastTouch = lastMediaMtimeTouchByPath[stdPath],
               now.timeIntervalSince(lastTouch) < Self.mediaMtimeTouchMinInterval {
                return false
            }
            lastMediaMtimeTouchByPath[stdPath] = now
            return true
        }()
        if shouldTouch {
            try? fm.setAttributes([.modificationDate: now], ofItemAtPath: fileURL.path)
        }
        return fileURL
    }

    public nonisolated func cachedMediaFileURL(forKey key: String, preferredExtension: String = "bin") -> URL? {
        let trimmed = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let stem = Self.stableMediaHash(trimmed)
        let dir = mediaCacheDirectory
        // 1. O(1) alias map lookup (deduped multi-key assets point to 1 canonical physical file)
        lock.lock()
        let aliases = loadMediaAliasesLocked(in: dir)
        let aliasedFilename = aliases[stem]
        let indexedFilename = loadMediaStemIndexLocked(in: dir)[stem]
        lock.unlock()
        if let filename = aliasedFilename, !filename.isEmpty, filename != Self.mediaAliasesFilename {
            let candidate = dir.appendingPathComponent(filename)
            if let valid = validateCachedMediaURL(candidate) {
                return valid
            }
        }
        // 2. Direct canonical file lookup
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let directFilename = ext.isEmpty ? stem : "\(stem).\(ext)"
        let direct = dir.appendingPathComponent(directFilename)
        if let valid = validateCachedMediaURL(direct) {
            lock.lock()
            memMediaStemIndex?[stem] = directFilename
            lock.unlock()
            return valid
        }
        // 3. O(1) in-memory stem index lookup for legacy files saved with a different extension
        if let filename = indexedFilename, filename != directFilename {
            let candidate = dir.appendingPathComponent(filename)
            if let valid = validateCachedMediaURL(candidate) {
                return valid
            }
            lock.lock()
            if memMediaStemIndex?[stem] == filename {
                memMediaStemIndex?.removeValue(forKey: stem)
            }
            lock.unlock()
        }
        return nil
    }

    @discardableResult
    public nonisolated func storeMediaFile(from sourceURL: URL, forKeys keys: [String], preferredExtension: String) -> URL? {
        let fm = FileManager.default
        guard fm.fileExists(atPath: sourceURL.path) else { return nil }
        let cleanedKeys = keys
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        guard let canonicalKey = cleanedKeys.first else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let dir = mediaCacheDirectory
        let canonicalStem = Self.stableMediaHash(canonicalKey)
        let canonicalFilename = ext.isEmpty ? canonicalStem : "\(canonicalStem).\(ext)"
        let dest = dir.appendingPathComponent(canonicalFilename)

        // Write ONE physical file on disk; map all keys to this single canonical file via aliases.json.
        if sourceURL.standardizedFileURL != dest.standardizedFileURL {
            let tmpDest = dir.appendingPathComponent(".\(canonicalFilename).\(UUID().uuidString).tmp")
            do {
                try fm.copyItem(at: sourceURL, to: tmpDest)
                try? fm.setAttributes(
                    [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
                    ofItemAtPath: tmpDest.path
                )
                if fm.fileExists(atPath: dest.path) {
                    _ = try? fm.replaceItemAt(dest, withItemAt: tmpDest)
                } else {
                    try fm.moveItem(at: tmpDest, to: dest)
                }
            } catch {
                try? fm.removeItem(at: tmpDest)
                return nil
            }
        }

        lock.lock()
        var aliases = loadMediaAliasesLocked(in: dir)
        for key in cleanedKeys {
            aliases[Self.stableMediaHash(key)] = canonicalFilename
        }
        persistMediaAliasesLocked(aliases, in: dir)
        memMediaStemIndex?[canonicalStem] = canonicalFilename
        let now = Date()
        let canonicalDestPath = dest.resolvingSymlinksInPath().standardizedFileURL.path
        lastMediaMtimeTouchByPath[dest.standardizedFileURL.path] = now
        recentlySavedMediaUntil[canonicalDestPath] = now.addingTimeInterval(Self.recentMediaSaveGraceSeconds)
        lock.unlock()

        scheduleRollingCachePruneIfNeeded()
        return dest
    }

    @discardableResult
    public nonisolated func storeMediaData(_ data: Data, forKeys keys: [String], preferredExtension: String) -> URL? {
        guard !data.isEmpty else { return nil }
        let cleanedKeys = keys
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        guard let canonicalKey = cleanedKeys.first else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let dir = mediaCacheDirectory
        let canonicalStem = Self.stableMediaHash(canonicalKey)
        let canonicalFilename = ext.isEmpty ? canonicalStem : "\(canonicalStem).\(ext)"
        let dest = dir.appendingPathComponent(canonicalFilename)

        // Write ONE physical copy atomically and register all alias keys.
        do {
            try data.write(to: dest, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } catch {
            return nil
        }

        lock.lock()
        var aliases = loadMediaAliasesLocked(in: dir)
        for key in cleanedKeys {
            aliases[Self.stableMediaHash(key)] = canonicalFilename
        }
        persistMediaAliasesLocked(aliases, in: dir)
        memMediaStemIndex?[canonicalStem] = canonicalFilename
        let now = Date()
        let canonicalDestPath = dest.resolvingSymlinksInPath().standardizedFileURL.path
        lastMediaMtimeTouchByPath[dest.standardizedFileURL.path] = now
        recentlySavedMediaUntil[canonicalDestPath] = now.addingTimeInterval(Self.recentMediaSaveGraceSeconds)
        lock.unlock()

        scheduleRollingCachePruneIfNeeded()
        return dest
    }

    public nonisolated func pruneRollingCaches() {
        lock.lock()
        lastRollingCachePruneAt = Date()
        lock.unlock()
        pruneSessionFiles(maxCount: Self.maxDiskSessions)
        Task { @MainActor in
            DocumentCacheManager.shared.pruneDiskCache()
        }
        let fm = FileManager.default
        let dir = mediaCacheDirectory
        guard let urls = try? fm.contentsOfDirectory(
            at: dir,
            includingPropertiesForKeys: [.contentModificationDateKey, .fileSizeKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let now = Date()
        let cutoff = now.addingTimeInterval(-rollingRetentionSeconds())
        lock.lock()
        recentlySavedMediaUntil = recentlySavedMediaUntil.filter { $0.value > now }
        let protectedPaths = Set(recentlySavedMediaUntil.keys)
        lock.unlock()
        var alive: [(url: URL, date: Date, size: Int64, isProtected: Bool)] = []
        var totalBytes: Int64 = 0
        for u in urls where u.lastPathComponent != Self.mediaAliasesFilename {
            let rv = try? u.resourceValues(forKeys: [.contentModificationDateKey, .fileSizeKey])
            let d = rv?.contentModificationDate ?? .distantPast
            let sz = Int64(rv?.fileSize ?? 0)
            let isProtected = protectedPaths.contains(u.resolvingSymlinksInPath().standardizedFileURL.path)
            if d < cutoff && !isProtected {
                try? fm.removeItem(at: u)
            } else {
                alive.append((u, d, sz, isProtected))
                totalBytes += sz
            }
        }
        let budget = rollingTotalBudgetBytes()
        var survivingNames = Set(alive.map { $0.url.lastPathComponent })
        if totalBytes > budget {
            let sorted = alive.filter { !$0.isProtected }.sorted { $0.date < $1.date }
            for item in sorted {
                guard totalBytes > budget else { break }
                try? fm.removeItem(at: item.url)
                survivingNames.remove(item.url.lastPathComponent)
                totalBytes -= item.size
            }
        }
        // Clean dangling alias entries and refresh in-memory stem index to surviving files
        var rebuiltIndex: [String: String] = [:]
        rebuiltIndex.reserveCapacity(survivingNames.count)
        var survivingPaths = Set<String>()
        survivingPaths.reserveCapacity(survivingNames.count)
        for name in survivingNames {
            let u = dir.appendingPathComponent(name)
            let stem = u.deletingPathExtension().lastPathComponent
            if !stem.isEmpty {
                rebuiltIndex[stem] = name
            }
            survivingPaths.insert(u.standardizedFileURL.path)
        }
        lock.lock()
        memMediaStemIndex = rebuiltIndex
        lastMediaMtimeTouchByPath = lastMediaMtimeTouchByPath.filter { survivingPaths.contains($0.key) }
        var aliases = loadMediaAliasesLocked(in: dir)
        let beforeCount = aliases.count
        aliases = aliases.filter { survivingNames.contains($0.value) }
        if aliases.count != beforeCount {
            persistMediaAliasesLocked(aliases, in: dir)
        }
        lock.unlock()
    }

    public nonisolated func totalLocalCacheBytes() -> Int64 {
        let fm = FileManager.default
        var total: Int64 = 0
        for sub in [cacheDir.appendingPathComponent("sessions", isDirectory: true), mediaCacheDirectory] {
            if let urls = try? fm.contentsOfDirectory(at: sub, includingPropertiesForKeys: [.fileSizeKey], options: [.skipsHiddenFiles]) {
                for u in urls {
                    total += Int64((try? u.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0)
                }
            }
        }
        return total
    }

    /// Writes every pending session and pending conversation-list snapshot now
    /// (e.g. when the app moves to the background or switches gateway storage namespace).
    public func flushPendingSessionWrites(completion: (@Sendable () -> Void)? = nil) {
        lock.lock()
        let sessionsToFlush = pendingSessionWrites
        pendingSessionWrites.removeAll()
        for entry in pendingSessionWriteWorkItems.values {
            entry.workItem.cancel()
        }
        pendingSessionWriteWorkItems.removeAll()
        let targetDir = directory(forNamespace: storageNamespace)

        let conversationsToFlush = pendingConversationsWrite
        pendingConversationsWrite = nil
        pendingSaveConversationsWorkItem?.cancel()
        pendingSaveConversationsWorkItem = nil
        lock.unlock()

        guard !sessionsToFlush.isEmpty || conversationsToFlush != nil else {
            completion?()
            return
        }
        ioQueue.async { [weak self] in
            if let self {
                if let conversationsToFlush {
                    self.writeConversationsSnapshotOnIOQueue(conversationsToFlush.items, to: conversationsToFlush.fileURL)
                }
                for (id, session) in sessionsToFlush {
                    self.writeSessionSnapshotOnIOQueue(cascadeId: id, session: session, targetDir: targetDir)
                }
            }
            completion?()
        }
    }
    
    public nonisolated func loadMemoryCachedSession(for cascadeId: String) -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        lock.lock()
        defer { lock.unlock() }
        if let mem = memSessions[cascadeId] ?? pendingSessionWrites[cascadeId] {
            if let existingIdx = memSessionOrder.firstIndex(of: cascadeId) {
                memSessionOrder.remove(at: existingIdx)
                memSessionOrder.append(cascadeId)
            }
            return mem
        }
        return nil
    }

    public func loadSession(for cascadeId: String) -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        if let mem = loadMemoryCachedSession(for: cascadeId) {
            return mem
        }
        lock.lock()
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("sessions/\(cascadeId).json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) else {
            return nil
        }
        let session = decoded.healingMisclassifiedTools()
        
        lock.lock()
        if storageNamespace == targetNS {
            insertMemSessionLocked(session)
            let fileKey = fileURL.standardizedFileURL.path
            if lastPersistedSessionSavedAt[fileKey] == nil {
                lastPersistedSessionSavedAt[fileKey] = session.savedAt
            }
        }
        lock.unlock()
        return session
    }
    
    public func loadSessionAsync(for cascadeId: String) async -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        lock.lock()
        if let mem = memSessions[cascadeId] ?? pendingSessionWrites[cascadeId] {
            lock.unlock()
            return mem
        }
        lock.unlock()
        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                guard let self = self else {
                    continuation.resume(returning: nil)
                    return
                }
                let session = self.loadSession(for: cascadeId)
                continuation.resume(returning: session)
            }
        }
    }
    
    private nonisolated static let markdownPrewarmQueue = DispatchQueue(
        label: "com.multigravity.markdownPrewarm",
        qos: .utility
    )

    public func prewarmSessions(for cascadeIds: [String]) {
        guard !cascadeIds.isEmpty else { return }
        let boundedIds = Array(cascadeIds.filter { Self.isValidCascadeId($0) && !$0.hasPrefix("local_draft_") }.prefix(Self.maxMemSessions))
        guard !boundedIds.isEmpty else { return }
        ioQueue.async { [weak self] in
            guard let self = self else { return }
            var tailAgentTexts: [String] = []
            tailAgentTexts.reserveCapacity(12)
            let maxMarkdownPrewarmSessions = 4
            let maxAgentMessagesPerSession = 3

            for (sessionIdx, cid) in boundedIds.enumerated() {
                self.lock.lock()
                let targetNS = self.storageNamespace
                let existingMem = self.memSessions[cid]
                let fileURL = self.directory(forNamespace: targetNS).appendingPathComponent("sessions/\(cid).json")
                self.lock.unlock()

                let session: CachedChatSession?
                if let existingMem {
                    session = existingMem
                } else if let data = try? Data(contentsOf: fileURL),
                          let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) {
                    let healed = decoded.healingMisclassifiedTools()
                    self.lock.lock()
                    if self.storageNamespace == targetNS {
                        self.insertMemSessionLocked(healed)
                    }
                    self.lock.unlock()
                    session = healed
                } else {
                    session = nil
                }

                if sessionIdx < maxMarkdownPrewarmSessions, let session {
                    var picked = 0
                    for msg in session.messages.reversed() where msg.sender == .agent {
                        if msg.content.utf16.count >= 80 {
                            tailAgentTexts.append(msg.content)
                            picked += 1
                            if picked >= maxAgentMessagesPerSession { break }
                        }
                    }
                }
            }

            if !tailAgentTexts.isEmpty {
                Self.markdownPrewarmQueue.async {
                    MarkdownBlockCache.shared.prewarmCompletedMessages(
                        tailAgentTexts,
                        maxTotalChars: 120_000
                    )
                }
            }
        }
    }
    
    public func clearCache() {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        clearStorage(forNamespace: ns)
    }
    
}
