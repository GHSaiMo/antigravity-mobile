import Foundation

/// Shared App Group handoff contract between `ShareExtension` and `Multigravity`.
///
/// The Share Extension stages extracted texts, URLs, and media/file copies inside
/// `<AppGroupContainer>/ShareExtensionInbox/<batchId>/` and writes `manifest.json`
/// atomically as the final step. The main app consumes complete batches on deep link
/// (`multigravity://share?batch=<id>`) or when returning to foreground.
nonisolated public enum ShareExtensionHandoff {
    public static let inboxDirectoryName = "ShareExtensionInbox"
    public static let manifestFileName = "manifest.json"
    public static let filesDirectoryName = "files"
    public static let diagnosticFileName = "ShareExtensionLastDiagnostic.json"
    public static let deepLinkScheme = "multigravity"
    public static let deepLinkHost = "share"
    public static let maxBatchAge: TimeInterval = 24 * 60 * 60
    public static let maxOrphanAge: TimeInterval = 5 * 60
    public static let maxFilesPerBatch = 20
    /// Baseline staging copy cap inside the memory-constrained extension process (above the 200 MB default upload limit).
    public static let maxCopyBytes: Int64 = 250 * 1024 * 1024

    public static let maxUploadMBDefaultsKey = "mgy_max_upload_mb"
    public static let defaultMaxUploadMB: Int = 200
    public static let minMaxUploadMB: Int = 10
    public static let maxConfigurableUploadMB: Int = 4096

    public static func normalizedMaxUploadMB(_ raw: Int) -> Int {
        guard raw > 0 else { return defaultMaxUploadMB }
        return min(maxConfigurableUploadMB, max(minMaxUploadMB, raw))
    }

    public static func configuredMaxUploadMB() -> Int {
        if let shared = UserDefaults(suiteName: appGroupID) {
            let v = shared.integer(forKey: maxUploadMBDefaultsKey)
            if v >= minMaxUploadMB {
                return normalizedMaxUploadMB(v)
            }
        }
        let local = UserDefaults.standard.integer(forKey: maxUploadMBDefaultsKey)
        if local >= minMaxUploadMB {
            return normalizedMaxUploadMB(local)
        }
        return defaultMaxUploadMB
    }

    public static func saveConfiguredMaxUploadMB(_ raw: Int) {
        let normalized = normalizedMaxUploadMB(raw)
        UserDefaults.standard.set(normalized, forKey: maxUploadMBDefaultsKey)
        UserDefaults(suiteName: appGroupID)?.set(normalized, forKey: maxUploadMBDefaultsKey)
    }

    /// Active staging copy cap inside ShareExtension: scales up with the gateway-synced upload limit
    /// because payload extraction streams in fixed ~256 KB chunks.
    public static var effectiveMaxCopyBytes: Int64 {
        max(maxCopyBytes, Int64(configuredMaxUploadMB()) * 1024 * 1024)
    }

    public static var appGroupID: String {
        if let configured = Bundle.main.object(forInfoDictionaryKey: "MGYAppGroupIdentifier") as? String,
           !configured.isEmpty,
           !configured.contains("$(") {
            return configured
        }
        return "group.com.ghsaimo.antigravity"
    }

    public static func inboxRootURL(fileManager: FileManager = .default) -> URL? {
        guard let container = fileManager.containerURL(forSecurityApplicationGroupIdentifier: appGroupID) else {
            return nil
        }
        return container.appendingPathComponent(inboxDirectoryName, isDirectory: true)
    }

    /// Location for the latest redacted ShareExtension failure diagnostic summary
    /// (inside `Library/Caches` of the App Group container so `devicectl` can pull it
    /// and `ShareExtensionInbox` batch scanning/pruning never touches it).
    public static func diagnosticFileURL(fileManager: FileManager = .default) -> URL? {
        guard let container = fileManager.containerURL(forSecurityApplicationGroupIdentifier: appGroupID) else {
            return nil
        }
        return container
            .appendingPathComponent("Library", isDirectory: true)
            .appendingPathComponent("Caches", isDirectory: true)
            .appendingPathComponent(diagnosticFileName, isDirectory: false)
    }

    /// Normalizes Darwin `/private/{var,tmp,etc}` prefixes so existing and not-yet-created paths
    /// compare consistently. (`URL.standardizedFileURL` strips `/private` for existing directories
    /// like App Group containers under `/private/var/mobile/...` while keeping `/private` on
    /// non-existent child file URLs, causing naive `hasPrefix` containment checks to fail.)
    public static func normalizeDarwinPrivatePrefix(_ path: String) -> String {
        for prefix in ["/private/var", "/private/tmp", "/private/etc"] {
            if path == prefix || path.hasPrefix(prefix + "/") {
                return String(path.dropFirst("/private".count))
            }
        }
        return path
    }

    /// Returns a canonical path suitable for prefix/containment comparison across both existing
    /// entries (including dangling symlinks) and not-yet-created child files.
    public static func canonicalPath(_ url: URL, resolveSymlinks: Bool, fileManager: FileManager = .default) -> String {
        let std = url.standardized
        guard resolveSymlinks else {
            return normalizeDarwinPrivatePrefix(std.path)
        }
        var current = std
        for _ in 0..<16 {
            if let attrs = try? fileManager.attributesOfItem(atPath: current.path),
               (attrs[.type] as? FileAttributeType) == .typeSymbolicLink,
               let dest = try? fileManager.destinationOfSymbolicLink(atPath: current.path) {
                if dest.hasPrefix("/") {
                    current = URL(fileURLWithPath: dest).standardized
                } else {
                    current = current.deletingLastPathComponent().appendingPathComponent(dest).standardized
                }
                continue
            }
            break
        }
        if fileManager.fileExists(atPath: current.path) {
            return normalizeDarwinPrivatePrefix(current.resolvingSymlinksInPath().standardized.path)
        }
        var tail: [String] = []
        var cursor = current
        while cursor.path != "/" && !cursor.path.isEmpty && !fileManager.fileExists(atPath: cursor.path) {
            tail.append(cursor.lastPathComponent)
            let parent = cursor.deletingLastPathComponent()
            if parent.path == cursor.path { break }
            cursor = parent
        }
        var resolved = cursor.resolvingSymlinksInPath()
        for component in tail.reversed() {
            resolved.appendPathComponent(component)
        }
        return normalizeDarwinPrivatePrefix(resolved.standardized.path)
    }

    public static func isPathContained(
        _ candidate: URL,
        inside directory: URL,
        resolveSymlinks: Bool,
        fileManager: FileManager = .default
    ) -> Bool {
        let basePath = canonicalPath(directory, resolveSymlinks: resolveSymlinks, fileManager: fileManager)
        let targetPath = canonicalPath(candidate, resolveSymlinks: resolveSymlinks, fileManager: fileManager)
        let prefix = basePath.hasSuffix("/") ? basePath : basePath + "/"
        return targetPath.hasPrefix(prefix)
    }

    public static func deepLinkURL(batchId: String) -> URL? {
        var components = URLComponents()
        components.scheme = deepLinkScheme
        components.host = deepLinkHost
        components.queryItems = [URLQueryItem(name: "batch", value: batchId)]
        return components.url
    }

    public struct FileEntry: Codable, Equatable, Sendable {
        public let storedName: String
        public let originalName: String
        public let isImage: Bool
        /// Set when the extension skipped copying a huge file (> maxCopyBytes) so the main app
        /// can still surface an explicit size-limit rejection card instead of silently dropping it.
        public let oversizedBytes: Int64?

        public init(
            storedName: String,
            originalName: String,
            isImage: Bool,
            oversizedBytes: Int64? = nil
        ) {
            self.storedName = storedName
            self.originalName = originalName
            self.isImage = isImage
            self.oversizedBytes = oversizedBytes
        }
    }

    public struct Manifest: Codable, Equatable, Sendable {
        public let id: String
        public let createdAt: Date
        public let text: String?
        public let files: [FileEntry]

        public init(id: String, createdAt: Date = Date(), text: String?, files: [FileEntry]) {
            self.id = id
            self.createdAt = createdAt
            self.text = text
            self.files = files
        }
    }
}
