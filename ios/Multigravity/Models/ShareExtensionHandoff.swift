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
    /// Hard staging copy cap inside the memory-constrained extension process (above the 200 MB direct media limit).
    public static let maxCopyBytes: Int64 = 250 * 1024 * 1024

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

    /// Location for the latest redacted ShareExtension failure diagnostic summary (outside `ShareExtensionInbox`
    /// so batch enumeration and orphan pruning never treat it as a pending share batch).
    public static func diagnosticFileURL(fileManager: FileManager = .default) -> URL? {
        guard let container = fileManager.containerURL(forSecurityApplicationGroupIdentifier: appGroupID) else {
            return nil
        }
        return container.appendingPathComponent(diagnosticFileName, isDirectory: false)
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
