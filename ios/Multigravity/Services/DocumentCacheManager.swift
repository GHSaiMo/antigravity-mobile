import Foundation
import CryptoKit

public final class DocumentCacheManager: @unchecked Sendable {
    public static let shared = DocumentCacheManager()

    public struct CachedDocumentEntry: Sendable {
        public let url: URL
        public let etag: String?
        public let fileName: String?

        public init(url: URL, etag: String?, fileName: String?) {
            self.url = url
            self.etag = etag
            self.fileName = fileName
        }
    }

    private struct CachedDocumentMetadata: Codable {
        let etag: String?
        let fileName: String?
        let updatedAt: TimeInterval
    }
    
    private let fileManager = FileManager.default
    private let baseDirectory: URL
    private let lock = NSLock()
    private var storageNamespace: String = ""
    private let pruneQueue = DispatchQueue(label: "com.multigravity.documentcache.prune", qos: .utility)
    private var lastPruneDate: Date = .distantPast
    private var activeURLRefCounts: [String: Int] = [:]
    private var recentlySavedUntil: [String: Date] = [:]
    private let maxDiskBytesProvider: @Sendable () -> Int64
    private let recentSaveGraceSeconds: TimeInterval
    private nonisolated static let minDiskBytes: Int64 = 256 * 1024 * 1024 // 256 MiB floor per namespace
    private nonisolated static let defaultDiskBytes: Int64 = 1024 * 1024 * 1024 // 1 GiB default aligned with mediaCacheMaxMB
    private static let maxRetentionSeconds: TimeInterval = 7 * 24 * 3600 // 7 days
    private static let minPruneIntervalSeconds: TimeInterval = 60
    private static let defaultRecentSaveGraceSeconds: TimeInterval = 300 // 5 min grace for just-saved / reopened files

    internal nonisolated static func configuredDiskBudgetBytes(userDefaults: UserDefaults = .standard) -> Int64 {
        let mb = userDefaults.integer(forKey: "antigravity.media_cache_max_mb")
        let effectiveMB = (mb >= 100 && mb <= 4096) ? mb : 1024
        return max(minDiskBytes, Int64(effectiveMB) * 1024 * 1024)
    }

    private static func canonicalPath(for url: URL) -> String {
        url.resolvingSymlinksInPath().standardizedFileURL.path
    }

    private var cacheDirectory: URL {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        return directory(forNamespace: ns)
    }

    private func directory(forNamespace ns: String) -> URL {
        if ns.isEmpty {
            return baseDirectory
        }
        let dir = baseDirectory.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
        try? fileManager.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    public func switchStorageNamespace(_ namespace: String) {
        lock.lock()
        storageNamespace = namespace
        lock.unlock()
        _ = directory(forNamespace: namespace)
    }

    public func clearStorage(forNamespace namespace: String) {
        let dir = directory(forNamespace: namespace)
        if namespace.isEmpty {
            if let items = try? fileManager.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
                for item in items where item.lastPathComponent != "profiles" && item.lastPathComponent != "wechat_archives" {
                    try? fileManager.removeItem(at: item)
                }
            }
        } else {
            try? fileManager.removeItem(at: dir)
        }
    }
    
    private init() {
        let baseCaches = fileManager.urls(for: .cachesDirectory, in: .userDomainMask).first ?? fileManager.temporaryDirectory
        let docsDir = baseCaches.appendingPathComponent("antigravity_documents", isDirectory: true)
        try? fileManager.createDirectory(at: docsDir, withIntermediateDirectories: true)
        self.baseDirectory = docsDir
        self.maxDiskBytesProvider = { Self.configuredDiskBudgetBytes() }
        self.recentSaveGraceSeconds = Self.defaultRecentSaveGraceSeconds
    }

    internal init(
        baseDirectory: URL,
        maxDiskBytesProvider: (@Sendable () -> Int64)? = nil,
        recentSaveGraceSeconds: TimeInterval = DocumentCacheManager.defaultRecentSaveGraceSeconds
    ) {
        try? fileManager.createDirectory(at: baseDirectory, withIntermediateDirectories: true)
        self.baseDirectory = baseDirectory
        self.maxDiskBytesProvider = maxDiskBytesProvider ?? { Self.configuredDiskBudgetBytes() }
        self.recentSaveGraceSeconds = max(0, recentSaveGraceSeconds)
    }

    /// Marks a cached file URL as actively in use (e.g. open in QuickLook / video player / exporter)
    /// so background pruning never evicts it mid-preview or mid-save.
    public func retainActiveURL(_ url: URL) {
        guard url.isFileURL else { return }
        let key = Self.canonicalPath(for: url)
        lock.lock()
        activeURLRefCounts[key, default: 0] += 1
        lock.unlock()
    }

    /// Releases an active preview/export lease previously acquired with `retainActiveURL(_:)`.
    public func releaseActiveURL(_ url: URL) {
        guard url.isFileURL else { return }
        let key = Self.canonicalPath(for: url)
        lock.lock()
        if let count = activeURLRefCounts[key] {
            if count <= 1 {
                activeURLRefCounts.removeValue(forKey: key)
            } else {
                activeURLRefCounts[key] = count - 1
            }
        }
        lock.unlock()
    }

    private func markRecentlySaved(_ url: URL) {
        guard url.isFileURL, recentSaveGraceSeconds > 0 else { return }
        let key = Self.canonicalPath(for: url)
        let expiry = Date().addingTimeInterval(recentSaveGraceSeconds)
        lock.lock()
        recentlySavedUntil[key] = expiry
        lock.unlock()
    }
    
    private static func cleanFilePath(from raw: String) -> String {
        var candidate = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if let comps = URLComponents(string: candidate),
           let paramUri = comps.queryItems?.first(where: { $0.name == "uri" })?.value,
           !paramUri.isEmpty {
            candidate = paramUri
        }
        return LocalFileLinkRouter.stripTrailingLocalLocationSuffix(candidate)
    }

    /// Extracts a clean alphanumeric file extension (`[A-Za-z0-9]{1,16}`), ignoring trailing punctuation
    /// or query/fragment noise (e.g. `面板 (dashboard.html)` or `file.html?v=1#top`).
    private static func safeExtension(from raw: String) -> String {
        let candidate = cleanFilePath(from: raw)
        let ext = (candidate as NSString).pathExtension.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !ext.isEmpty, ext.count <= 16,
              ext.unicodeScalars.allSatisfy({ CharacterSet.alphanumerics.contains($0) }) else {
            return ""
        }
        return ext.lowercased()
    }

    /// Computes deterministic target URL in the cache directory based on uri and file name
    public func cacheFileURL(for uri: String, fileName: String, cascadeId: String? = nil) -> URL {
        let cleanUri = uri.trimmingCharacters(in: .whitespacesAndNewlines)
        let scopeKey: String
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty, !cleanUri.contains(cid) {
            scopeKey = "\(cid)_\(cleanUri)"
        } else {
            scopeKey = cleanUri
        }
        let hash = SHA256.hash(data: Data(scopeKey.utf8))
        let hashPrefix = hash.compactMap { String(format: "%02x", $0) }.prefix(8).joined()
        
        let uriExt = Self.safeExtension(from: cleanUri)
        let fileExt = Self.safeExtension(from: fileName)
        let ext = uriExt.isEmpty ? fileExt : uriExt
        let trimmedName = fileName.trimmingCharacters(in: .whitespacesAndNewlines)
        let rawBase: String
        if !ext.isEmpty && trimmedName.lowercased().hasSuffix(".\(ext)") {
            rawBase = String(trimmedName.dropLast(ext.count + 1))
        } else if !uriExt.isEmpty {
            let uriLast = Self.cleanFilePath(from: cleanUri) as NSString
            let uriName = uriLast.lastPathComponent.removingPercentEncoding ?? uriLast.lastPathComponent
            rawBase = uriName.lowercased().hasSuffix(".\(uriExt)") ? String(uriName.dropLast(uriExt.count + 1)) : trimmedName
        } else {
            rawBase = (trimmedName as NSString).deletingPathExtension
        }
        var sanitizedBase = (rawBase.isEmpty ? "document" : rawBase)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .replacingOccurrences(of: "?", with: "_")
            .replacingOccurrences(of: "&", with: "_")
            .replacingOccurrences(of: "#", with: "_")
            .replacingOccurrences(of: "\0", with: "")
            .replacingOccurrences(of: "\r", with: "_")
            .replacingOccurrences(of: "\n", with: "_")
            .trimmingCharacters(in: CharacterSet(charactersIn: ". "))
        if sanitizedBase.isEmpty {
            sanitizedBase = "document"
        }
        // Keep base safely below APFS 255-byte NAME_MAX even for 3-4 byte CJK/emoji scalars + suffix + ".cachemeta.json".
        let maxBaseUTF8Bytes = 120
        if sanitizedBase.utf8.count > maxBaseUTF8Bytes {
            var truncated = ""
            var byteCount = 0
            for ch in sanitizedBase {
                let chBytes = String(ch).utf8.count
                if byteCount + chBytes > maxBaseUTF8Bytes { break }
                truncated.append(ch)
                byteCount += chBytes
            }
            sanitizedBase = truncated.isEmpty ? "document" : truncated
        }
        let base = sanitizedBase
        
        let finalFileName = ext.isEmpty ? "\(base)_\(hashPrefix)" : "\(base)_\(hashPrefix).\(ext)"
        return cacheDirectory.appendingPathComponent(finalFileName)
    }
    
    private func metadataURL(for fileURL: URL) -> URL {
        return fileURL.appendingPathExtension("meta.json")
    }

    private func cacheMetadataURL(for fileURL: URL) -> URL {
        return fileURL.appendingPathExtension("cachemeta.json")
    }

    /// Returns true only when `raw` points to an explicit absolute path or remote URL
    /// (e.g. `file:///Users/...`, `/Users/...`, `~/...`, `C:\...`, `https://...`),
    /// and false for relative paths, bare filenames, or single-segment repo-root shortcuts
    /// such as `/AGENTS.md` whose resolution depends on `cascadeId`.
    public static func isExplicitAbsoluteFileURI(_ raw: String) -> Bool {
        var candidate = cleanFilePath(from: raw)
        if candidate.hasPrefix("MEDIA:") {
            candidate = String(candidate.dropFirst(6)).trimmingCharacters(in: .whitespaces)
        }
        candidate = candidate.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
        let lower = candidate.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") {
            return true
        }
        if lower.hasPrefix("file://~/") || candidate.hasPrefix("~/") || candidate.hasPrefix("~\\") {
            return true
        }
        if lower.hasPrefix("file://") {
            candidate = String(candidate.dropFirst(7))
        }
        if candidate.count >= 3 {
            let chars = Array(candidate)
            if chars[0].isASCII && chars[0].isLetter && chars[1] == ":" && (chars[2] == "/" || chars[2] == "\\") {
                return true
            }
            if chars.count >= 4 && (chars[0] == "/" || chars[0] == "\\") && chars[1].isASCII && chars[1].isLetter && chars[2] == ":" && (chars[3] == "/" || chars[3] == "\\") {
                return true
            }
        }
        if candidate.hasPrefix("/") {
            let components = candidate.split(separator: "/").filter { !$0.isEmpty }
            return components.count >= 2
        }
        return false
    }

    private func readCacheMetadata(for fileURL: URL) -> CachedDocumentMetadata? {
        let metaURL = cacheMetadataURL(for: fileURL)
        guard fileManager.fileExists(atPath: metaURL.path),
              let data = try? Data(contentsOf: metaURL) else {
            return nil
        }
        return try? JSONDecoder().decode(CachedDocumentMetadata.self, from: data)
    }

    private func writeCacheMetadata(_ meta: CachedDocumentMetadata, for fileURL: URL) {
        let metaURL = cacheMetadataURL(for: fileURL)
        if let data = try? JSONEncoder().encode(meta) {
            try? data.write(to: metaURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    private func normalizedNonEmpty(_ value: String?) -> String? {
        guard let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    /// Checks if a valid non-empty cached document exists and returns its URL + stored ETag metadata.
    public func getCachedDocument(for uri: String, fileName: String, cascadeId: String? = nil) -> CachedDocumentEntry? {
        let loadEntry: (URL) -> CachedDocumentEntry? = { url in
            guard self.fileManager.fileExists(atPath: url.path) else { return nil }
            let attributes = try? self.fileManager.attributesOfItem(atPath: url.path)
            let size = (attributes?[.size] as? Int64) ?? 0
            guard size > 0 else { return nil }
            let meta = self.readCacheMetadata(for: url)
            return CachedDocumentEntry(
                url: url,
                etag: self.normalizedNonEmpty(meta?.etag),
                fileName: self.normalizedNonEmpty(meta?.fileName)
            )
        }

        let fileURL = cacheFileURL(for: uri, fileName: fileName, cascadeId: cascadeId)
        if let entry = loadEntry(fileURL) {
            return entry
        }
        // Only fall back to legacy unscoped cache entries for explicit absolute paths / remote URLs;
        // relative paths and bare filenames must stay isolated per conversation.
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !cid.isEmpty,
           Self.isExplicitAbsoluteFileURI(uri) {
            let unscopedURL = cacheFileURL(for: uri, fileName: fileName, cascadeId: nil)
            if unscopedURL != fileURL, let entry = loadEntry(unscopedURL) {
                return entry
            }
        }
        return nil
    }
    
    /// Checks if a valid non-empty cached file exists for the given uri/fileName
    public func getCachedFile(for uri: String, fileName: String, cascadeId: String? = nil) -> URL? {
        return getCachedDocument(for: uri, fileName: fileName, cascadeId: cascadeId)?.url
    }

    /// Updates sidecar metadata (e.g. refreshed ETag from a 304 Not Modified response).
    public func updateCachedMetadata(for fileURL: URL, etag: String?, fileName: String? = nil) {
        let existing = readCacheMetadata(for: fileURL)
        let resolvedETag = normalizedNonEmpty(etag) ?? normalizedNonEmpty(existing?.etag)
        let resolvedName = normalizedNonEmpty(fileName) ?? normalizedNonEmpty(existing?.fileName)
        let now = Date()
        let meta = CachedDocumentMetadata(
            etag: resolvedETag,
            fileName: resolvedName,
            updatedAt: now.timeIntervalSince1970
        )
        writeCacheMetadata(meta, for: fileURL)
        if fileManager.fileExists(atPath: fileURL.path) {
            try? fileManager.setAttributes([.modificationDate: now], ofItemAtPath: fileURL.path)
            markRecentlySaved(fileURL)
        }
    }
    
    /// Saves a downloaded file into the cache location (along with optional ETag metadata) and returns the cached destination URL
    @discardableResult
    public func saveToCache(
        from sourceURL: URL,
        for uri: String,
        fileName: String,
        cascadeId: String? = nil,
        etag: String? = nil
    ) throws -> URL {
        let destination = cacheFileURL(for: uri, fileName: fileName, cascadeId: cascadeId)
        if fileManager.fileExists(atPath: destination.path) {
            try? fileManager.removeItem(at: destination)
        }
        try fileManager.moveItem(at: sourceURL, to: destination)
        let now = Date()
        try? fileManager.setAttributes(
            [
                .protectionKey: FileProtectionType.completeUntilFirstUserAuthentication,
                .modificationDate: now
            ],
            ofItemAtPath: destination.path
        )

        let meta = CachedDocumentMetadata(
            etag: normalizedNonEmpty(etag),
            fileName: normalizedNonEmpty(fileName),
            updatedAt: now.timeIntervalSince1970
        )
        writeCacheMetadata(meta, for: destination)

        // Clean up any superseded legacy unscoped copy for the same absolute URI.
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !cid.isEmpty,
           Self.isExplicitAbsoluteFileURI(uri) {
            let legacyURL = cacheFileURL(for: uri, fileName: fileName, cascadeId: nil)
            if legacyURL != destination {
                try? fileManager.removeItem(at: legacyURL)
                try? fileManager.removeItem(at: cacheMetadataURL(for: legacyURL))
            }
        }
        markRecentlySaved(destination)
        schedulePruneIfNeeded(protecting: destination)
        return destination
    }
    
    // MARK: - Markdown Documents Persistent Cache
    
    /// Saves markdown document content and metadata to local disk cache
    @discardableResult
    public func saveMarkdownToCache(
        response: FileContentResponse,
        for uri: String,
        fileName: String,
        cascadeId: String? = nil
    ) throws -> (fileURL: URL, response: FileContentResponse) {
        var resolvedName = fileName.trimmingCharacters(in: .whitespacesAndNewlines)
        if resolvedName.isEmpty {
            resolvedName = "document.md"
        } else {
            let ext = (resolvedName as NSString).pathExtension.lowercased()
            if !ext.contains("md") && ext != "tex" && ext != "latex" {
                resolvedName = "\(resolvedName).md"
            }
        }
        let fileURL = cacheFileURL(for: uri, fileName: resolvedName, cascadeId: cascadeId)
        guard let data = response.content.data(using: .utf8) else {
            throw NSError(domain: "DocumentCacheManager", code: -1, userInfo: [NSLocalizedDescriptionKey: "Invalid markdown content encoding"])
        }
        if fileManager.fileExists(atPath: fileURL.path) {
            try? fileManager.removeItem(at: fileURL)
        }
        try data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        
        let meta = metadataURL(for: fileURL)
        if let metaData = try? JSONEncoder().encode(response) {
            if fileManager.fileExists(atPath: meta.path) {
                try? fileManager.removeItem(at: meta)
            }
            try? metaData.write(to: meta, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
        markRecentlySaved(fileURL)
        schedulePruneIfNeeded(protecting: fileURL)
        return (fileURL, response)
    }
    
    /// Retrieves cached markdown document content and metadata if available on disk
    public func getCachedMarkdown(
        for uri: String,
        fileName: String,
        cascadeId: String? = nil
    ) -> (fileURL: URL, response: FileContentResponse)? {
        var resolvedName = fileName.trimmingCharacters(in: .whitespacesAndNewlines)
        if resolvedName.isEmpty {
            resolvedName = "document.md"
        } else {
            let ext = (resolvedName as NSString).pathExtension.lowercased()
            if !ext.contains("md") && ext != "tex" && ext != "latex" {
                resolvedName = "\(resolvedName).md"
            }
        }
        
        let checkCandidate: (URL) -> (fileURL: URL, response: FileContentResponse)? = { url in
            guard self.fileManager.fileExists(atPath: url.path) else { return nil }
            let meta = self.metadataURL(for: url)
            if self.fileManager.fileExists(atPath: meta.path),
               let metaData = try? Data(contentsOf: meta),
               let decoded = try? JSONDecoder().decode(FileContentResponse.self, from: metaData),
               !decoded.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                return (url, decoded)
            }
            if let text = try? String(contentsOf: url, encoding: .utf8), !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                let fallbackResp = FileContentResponse(
                    uri: uri,
                    filename: resolvedName,
                    content: text,
                    summary: nil,
                    requestFeedback: nil,
                    userFacing: nil
                )
                return (url, fallbackResp)
            }
            return nil
        }
        
        let fileURL = cacheFileURL(for: uri, fileName: resolvedName, cascadeId: cascadeId)
        if let hit = checkCandidate(fileURL) {
            return hit
        }
        if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !cid.isEmpty,
           Self.isExplicitAbsoluteFileURI(uri) {
            let fallbackURL = cacheFileURL(for: uri, fileName: resolvedName, cascadeId: nil)
            if fallbackURL != fileURL, let hit = checkCandidate(fallbackURL) {
                return hit
            }
        }
        return nil
    }
    
    /// Prunes expired (> 7d) or over-budget document cache entries in the current namespace
    /// while preserving any actively previewed/exported or recently saved files.
    public func pruneDiskCache() {
        let dir = cacheDirectory
        pruneQueue.async { [weak self] in
            self?.performPrune(in: dir, excluding: nil)
        }
    }

    internal func pruneDiskCacheSynchronously(protecting protectedURL: URL? = nil) {
        let dir = cacheDirectory
        pruneQueue.sync {
            performPrune(in: dir, excluding: protectedURL)
        }
    }

    private func schedulePruneIfNeeded(protecting protectedURL: URL? = nil) {
        let now = Date()
        lock.lock()
        let shouldRun = now.timeIntervalSince(lastPruneDate) >= Self.minPruneIntervalSeconds
        if shouldRun {
            lastPruneDate = now
        }
        let dir = directory(forNamespace: storageNamespace)
        lock.unlock()
        guard shouldRun else { return }
        pruneQueue.async { [weak self] in
            self?.performPrune(in: dir, excluding: protectedURL)
        }
    }

    private func snapshotProtectedPaths(excluding explicitURL: URL?, now: Date) -> Set<String> {
        lock.lock()
        defer { lock.unlock() }
        recentlySavedUntil = recentlySavedUntil.filter { $0.value > now }
        var protected = Set<String>()
        for (path, count) in activeURLRefCounts where count > 0 {
            protected.insert(path)
        }
        for path in recentlySavedUntil.keys {
            protected.insert(path)
        }
        if let explicitURL, explicitURL.isFileURL {
            protected.insert(Self.canonicalPath(for: explicitURL))
        }
        return protected
    }

    private func performPrune(in dir: URL, excluding explicitURL: URL?) {
        let fm = FileManager.default
        let keys: [URLResourceKey] = [.isRegularFileKey, .fileSizeKey, .contentModificationDateKey]
        guard let urls = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: keys, options: [.skipsHiddenFiles]) else {
            return
        }
        let now = Date()
        let cutoff = now.addingTimeInterval(-Self.maxRetentionSeconds)
        let protectedPaths = snapshotProtectedPaths(excluding: explicitURL, now: now)
        let maxBytes = max(1, maxDiskBytesProvider())
        var evictableEntries: [(url: URL, size: Int64, mtime: Date)] = []
        var totalBytes: Int64 = 0
        for url in urls {
            let name = url.lastPathComponent
            if name == "profiles" || name == "wechat_archives" { continue }
            if name.hasSuffix(".meta.json") || name.hasSuffix(".cachemeta.json") { continue }
            guard let vals = try? url.resourceValues(forKeys: Set(keys)), vals.isRegularFile == true else { continue }
            let size = Int64(vals.fileSize ?? 0)
            let mtime = vals.contentModificationDate ?? .distantPast
            let isProtected = protectedPaths.contains(Self.canonicalPath(for: url))
            if mtime < cutoff && !isProtected {
                try? fm.removeItem(at: url)
                try? fm.removeItem(at: metadataURL(for: url))
                try? fm.removeItem(at: cacheMetadataURL(for: url))
                continue
            }
            totalBytes += size
            if !isProtected {
                evictableEntries.append((url: url, size: size, mtime: mtime))
            }
        }
        guard totalBytes > maxBytes else { return }
        evictableEntries.sort { $0.mtime < $1.mtime }
        for entry in evictableEntries {
            guard totalBytes > maxBytes else { break }
            try? fm.removeItem(at: entry.url)
            try? fm.removeItem(at: metadataURL(for: entry.url))
            try? fm.removeItem(at: cacheMetadataURL(for: entry.url))
            totalBytes -= entry.size
        }
    }

    /// Clears all cached documents from disk
    public func clearCache() {
        lock.lock()
        recentlySavedUntil.removeAll()
        lock.unlock()
        try? fileManager.removeItem(at: cacheDirectory)
        try? fileManager.createDirectory(at: cacheDirectory, withIntermediateDirectories: true)
        WeChatArchiveCacheManager.shared.clearCache()
    }
}
