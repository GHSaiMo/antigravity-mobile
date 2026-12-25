import Darwin
import Foundation
import Observation

/// A file received from another app (WeChat "用其他应用打开", Files, Share Extension, ...) that is waiting for a destination.
public struct SharedFile: Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    public let size: Int64
    public let url: URL
    public let isImage: Bool
    /// Non-nil when the file cannot be attached; it stays visible in the sheet but is never delivered.
    public let rejectReason: String?

    public var isDeliverable: Bool { rejectReason == nil }
}

/// Staging area for files, links, and text handed to the app from outside.
///
/// iOS delivers "open in" documents as copies in `Documents/Inbox`, and `ShareExtension` writes
/// complete batches into the shared App Group container (`ShareExtensionInbox`). Both are moved
/// into app caches right away. After the user picks a destination, the staged items are handed to
/// that chat (`ChatView` consumes them), which inserts shared text into the input bar and runs the
/// normal attach pipeline for files/images without auto-sending anything.
@Observable
@MainActor
public final class ShareInbox {
    public static let shared = ShareInbox()

    public private(set) var files: [SharedFile] = []
    public private(set) var sharedText: String? = nil
    /// Whether the destination sheet is open (it can be dismissed while items stay staged).
    public var showSheet = false
    /// Bumped on every delivery so an already-open chat notices new files or text.
    public private(set) var deliveryTick = 0
    private var deliveries: [String: [SharedFile]] = [:]
    private var textDeliveries: [String: [String]] = [:]
    private var hasCleanedSystemInboxAtLaunch = false
    @ObservationIgnored private var inFlightAppGroupBatchNames: Set<String> = []
    @ObservationIgnored private var inFlightStagingCount: Int = 0
    @ObservationIgnored private var stagingGeneration: UInt64 = 0

    public var hasStagedContent: Bool {
        !files.isEmpty || !(sharedText?.isEmpty ?? true)
    }

    public var hasDeliverableContent: Bool {
        files.contains(where: \.isDeliverable) || !(sharedText?.isEmpty ?? true)
    }

    public var hasPendingDeliveries: Bool {
        !deliveries.isEmpty || !textDeliveries.isEmpty
    }

    private nonisolated static let maxStaged = 20
    private nonisolated static let imageExtensions: Set<String> = ["jpg", "jpeg", "png", "heic", "heif", "gif", "webp", "bmp", "tiff", "tif"]

    private init() {}

    private var root: URL {
        let base = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("pending_share", isDirectory: true)
    }

    /// Removes staging leftovers that no list or pending delivery refers to. Call at launch.
    public func cleanupStale() {
        guard inFlightStagingCount == 0 else { return }
        let fm = FileManager.default
        let live = Set((files + deliveries.values.flatMap { $0 }).map { $0.url.deletingLastPathComponent().lastPathComponent })
        for dir in (try? fm.contentsOfDirectory(at: root, includingPropertiesForKeys: nil)) ?? [] where !live.contains(dir.lastPathComponent) {
            try? fm.removeItem(at: dir)
        }
        // Delivered-but-never-consumed copies the system left in Documents/Inbox (cold-launch only so
        // foreground transitions never race with an incoming `onOpenURL` handoff).
        if !hasCleanedSystemInboxAtLaunch {
            hasCleanedSystemInboxAtLaunch = true
            if let docs = fm.urls(for: .documentDirectory, in: .userDomainMask).first {
                try? fm.removeItem(at: docs.appendingPathComponent("Inbox", isDirectory: true))
            }
            pruneExpiredAppGroupBatches(fm: fm)
        }
    }

    /// Moves files delivered by "open in" into staging off `@MainActor` and opens the destination sheet.
    public func receive(_ urls: [URL]) {
        let fileURLs = urls.filter(\.isFileURL)
        guard !fileURLs.isEmpty else { return }
        let maxRemaining = max(0, Self.maxStaged - files.count)
        guard maxRemaining > 0 else { return }

        // Acquire security-scoped grants synchronously before returning from `onOpenURL`, then release
        // them on the background staging worker once POSIX file copying completes.
        let descriptors: [IncomingFileDescriptor] = fileURLs.prefix(maxRemaining).map { url in
            let scoped = url.startAccessingSecurityScopedResource()
            return IncomingFileDescriptor(
                url: url,
                displayName: nil,
                forceImage: nil,
                oversizedBytes: nil,
                hasPreAcquiredSecurityScope: scoped
            )
        }
        let rootDir = self.root
        let preCap = AttachmentRules.configuredMaxUploadBytes
        let generation = self.stagingGeneration
        inFlightStagingCount += 1

        Task { @MainActor [weak self] in
            let staged = await Task.detached(priority: .userInitiated) {
                ShareInbox.stageFileDescriptorsOffMain(
                    descriptors,
                    root: rootDir,
                    maxCount: maxRemaining,
                    maxCopyBytes: preCap
                )
            }.value
            guard let self else {
                Self.removeStagingDirectoriesOffMain(staged, inside: rootDir)
                return
            }
            self.inFlightStagingCount = max(0, self.inFlightStagingCount - 1)
            guard self.stagingGeneration == generation else {
                Self.removeStagingDirectoriesOffMain(staged, inside: rootDir)
                return
            }
            let added = self.finalizeStagedCandidates(staged)
            guard !added.isEmpty else { return }
            self.files.append(contentsOf: added)
            self.showSheet = true
        }
    }

    /// Stages shared plain text or URLs and opens the destination sheet.
    public func receiveText(_ text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        if let existing = sharedText, !existing.isEmpty {
            if !existing.contains(trimmed) {
                sharedText = existing + "\n\n" + trimmed
            }
        } else {
            sharedText = trimmed
        }
        showSheet = true
    }

    /// Returns true when at least one completed batch manifest is waiting in the shared App Group inbox.
    public func hasPendingAppGroupBatch() -> Bool {
        let fm = FileManager.default
        guard let inboxRoot = ShareExtensionHandoff.inboxRootURL(fileManager: fm),
              let dirs = try? fm.contentsOfDirectory(at: inboxRoot, includingPropertiesForKeys: nil) else {
            return false
        }
        return dirs.contains { dir in
            fm.fileExists(atPath: dir.appendingPathComponent(ShareExtensionHandoff.manifestFileName).path)
        }
    }

    /// Removes all waiting ShareExtension batches (used when the app is not yet paired).
    public func discardAppGroupInbox() {
        let fm = FileManager.default
        guard let inboxRoot = ShareExtensionHandoff.inboxRootURL(fileManager: fm) else { return }
        try? fm.removeItem(at: inboxRoot)
    }

    /// Ingests completed ShareExtension batches from the shared App Group container off `@MainActor`.
    @discardableResult
    public func receiveFromAppGroup(preferredBatchId: String? = nil) -> Bool {
        let fm = FileManager.default
        guard let inboxRoot = ShareExtensionHandoff.inboxRootURL(fileManager: fm),
              let candidates = try? fm.contentsOfDirectory(
                  at: inboxRoot,
                  includingPropertiesForKeys: [.isDirectoryKey],
                  options: [.skipsHiddenFiles]
              ),
              !candidates.isEmpty else {
            return false
        }

        // Claim ready batch directories synchronously on `@MainActor` so rapid duplicate
        // `onOpenURL` / `didBecomeActive` callbacks never double-ingest the same batch.
        var claimedDirs: [URL] = []
        for dir in candidates {
            let dirName = dir.lastPathComponent
            guard !inFlightAppGroupBatchNames.contains(dirName) else { continue }
            let manifestURL = dir.appendingPathComponent(ShareExtensionHandoff.manifestFileName)
            guard fm.fileExists(atPath: manifestURL.path) else { continue }
            inFlightAppGroupBatchNames.insert(dirName)
            claimedDirs.append(dir)
        }
        guard !claimedDirs.isEmpty else { return false }

        let claimedNames = claimedDirs.map(\.lastPathComponent)
        let rootDir = self.root
        let preCap = AttachmentRules.configuredMaxUploadBytes
        let maxRemaining = max(0, Self.maxStaged - files.count)
        let generation = self.stagingGeneration
        inFlightStagingCount += 1

        Task { @MainActor [weak self] in
            let outcome = await Task.detached(priority: .userInitiated) {
                ShareInbox.ingestAppGroupBatchesOffMain(
                    batchDirs: claimedDirs,
                    preferredBatchId: preferredBatchId,
                    root: rootDir,
                    maxCount: maxRemaining,
                    maxCopyBytes: preCap
                )
            }.value

            guard let self else {
                Self.removeStagingDirectoriesOffMain(outcome.stagedFiles, inside: rootDir)
                return
            }
            for name in claimedNames {
                self.inFlightAppGroupBatchNames.remove(name)
            }
            self.inFlightStagingCount = max(0, self.inFlightStagingCount - 1)
            guard self.stagingGeneration == generation else {
                Self.removeStagingDirectoriesOffMain(outcome.stagedFiles, inside: rootDir)
                return
            }

            var ingestedAnything = false
            let addedFiles = self.finalizeStagedCandidates(outcome.stagedFiles)
            if !addedFiles.isEmpty {
                self.files.append(contentsOf: addedFiles)
                ingestedAnything = true
            }
            for text in outcome.texts {
                if let existing = self.sharedText, !existing.isEmpty {
                    if !existing.contains(text) {
                        self.sharedText = existing + "\n\n" + text
                    }
                } else {
                    self.sharedText = text
                }
                ingestedAnything = true
            }
            if ingestedAnything {
                self.showSheet = true
            }
        }
        return true
    }

    public func remove(_ id: String) {
        if let f = files.first(where: { $0.id == id }) {
            let parentDir = f.url.deletingLastPathComponent()
            if Self.isPathContained(parentDir, inside: root, resolveSymlinks: false) {
                try? FileManager.default.removeItem(at: parentDir)
            }
        }
        files.removeAll { $0.id == id }
        if !hasStagedContent { showSheet = false }
    }

    public func clearText() {
        sharedText = nil
        if !hasStagedContent { showSheet = false }
    }

    public func discardAll() {
        let fm = FileManager.default
        let discardedFiles = files
        stagingGeneration &+= 1
        files = []
        sharedText = nil
        showSheet = false
        let protectedDirs = Set(deliveries.values.flatMap { $0 }.map { $0.url.deletingLastPathComponent().lastPathComponent })
        if inFlightStagingCount > 0 {
            // While background staging is running, delete only the already-staged discarded files'
            // parent directories instead of sweeping `root`; superseded workers delete their own dirs on completion.
            for f in discardedFiles {
                let parentDir = f.url.deletingLastPathComponent()
                if Self.isPathContained(parentDir, inside: root, resolveSymlinks: false),
                   !protectedDirs.contains(parentDir.lastPathComponent) {
                    try? fm.removeItem(at: parentDir)
                }
            }
            return
        }
        if protectedDirs.isEmpty {
            try? fm.removeItem(at: root)
        } else {
            for dir in (try? fm.contentsOfDirectory(at: root, includingPropertiesForKeys: nil)) ?? []
            where !protectedDirs.contains(dir.lastPathComponent) {
                try? fm.removeItem(at: dir)
            }
        }
    }

    private nonisolated static func removeStagingDirectoriesOffMain(
        _ candidates: [StagedFileCandidate],
        inside root: URL
    ) {
        let dirs = candidates.compactMap(\.stagingDir)
        guard !dirs.isEmpty else { return }
        Task.detached(priority: .utility) {
            let fm = FileManager.default
            for dir in dirs where isPathContained(dir, inside: root, resolveSymlinks: false) {
                try? fm.removeItem(at: dir)
            }
        }
    }

    /// Hands the deliverable files and/or shared text to a conversation; its `ChatView` picks them
    /// up via `takeDelivery` and `takeTextDelivery`.
    /// Pass `notifyImmediately: false` when navigating to a different conversation after sheet dismissal
    /// so an outgoing/retiring `ChatView` behind the sheet cannot prematurely consume the delivery.
    public func deliver(to conversationId: String, notifyImmediately: Bool = true) {
        let okFiles = files.filter { $0.isDeliverable }
        let okText = sharedText?.trimmingCharacters(in: .whitespacesAndNewlines)
        let hasText = !(okText?.isEmpty ?? true)
        guard !okFiles.isEmpty || hasText else { return }

        if !okFiles.isEmpty {
            deliveries[conversationId, default: []].append(contentsOf: okFiles)
        }
        if let okText, !okText.isEmpty {
            textDeliveries[conversationId, default: []].append(okText)
        }
        files = []
        sharedText = nil
        showSheet = false
        if notifyImmediately {
            deliveryTick += 1
        }
    }

    public func notifyDeliveryReady() {
        deliveryTick += 1
    }

    public func takeDelivery(for conversationId: String) -> [SharedFile] {
        deliveries.removeValue(forKey: conversationId) ?? []
    }

    public func takeTextDelivery(for conversationId: String) -> String? {
        guard let chunks = textDeliveries.removeValue(forKey: conversationId), !chunks.isEmpty else {
            return nil
        }
        let joined = chunks
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
            .joined(separator: "\n\n")
        return joined.isEmpty ? nil : joined
    }

    // MARK: - Internal staging helpers

    private nonisolated static func isSafeSinglePathComponent(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              trimmed != ".",
              trimmed != "..",
              !trimmed.contains("/"),
              !trimmed.contains("\\"),
              !trimmed.contains("\0") else {
            return false
        }
        return true
    }

    private nonisolated static func sanitizeSingleFileName(_ raw: String, fallback: String = "shared_file") -> String {
        let cleaned = raw
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .filter { !$0.isNewline && $0 != "\0" }
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.allSatisfy({ $0 == "." }) {
            return fallback
        }
        return cleaned
    }

    private nonisolated static func isPathContained(_ candidate: URL, inside directory: URL, resolveSymlinks: Bool) -> Bool {
        ShareExtensionHandoff.isPathContained(candidate, inside: directory, resolveSymlinks: resolveSymlinks)
    }

    private nonisolated struct IncomingFileDescriptor: Sendable {
        let url: URL
        let displayName: String?
        let forceImage: Bool?
        let oversizedBytes: Int64?
        let hasPreAcquiredSecurityScope: Bool
    }

    private nonisolated struct StagedFileCandidate: Sendable {
        let name: String
        let size: Int64
        let url: URL
        let stagingDir: URL?
        let isImage: Bool
        let preRejectKind: PreRejectKind?

        enum PreRejectKind: Sendable {
            case oversized(capMB: Int64)
            case unreadable
        }
    }

    private nonisolated struct AppGroupIngestOutcome: Sendable {
        let stagedFiles: [StagedFileCandidate]
        let texts: [String]
    }

    private nonisolated static func ingestAppGroupBatchesOffMain(
        batchDirs: [URL],
        preferredBatchId: String?,
        root: URL,
        maxCount: Int,
        maxCopyBytes: Int64
    ) -> AppGroupIngestOutcome {
        let fm = FileManager.default
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        let now = Date()

        struct LoadedBatch {
            let dir: URL
            let manifest: ShareExtensionHandoff.Manifest
        }

        var loaded: [LoadedBatch] = []
        for dir in batchDirs {
            let manifestURL = dir.appendingPathComponent(ShareExtensionHandoff.manifestFileName)
            guard fm.fileExists(atPath: manifestURL.path) else { continue }
            guard let data = try? Data(contentsOf: manifestURL),
                  let manifest = try? decoder.decode(ShareExtensionHandoff.Manifest.self, from: data) else {
                try? fm.removeItem(at: dir)
                continue
            }
            if now.timeIntervalSince(manifest.createdAt) > ShareExtensionHandoff.maxBatchAge {
                try? fm.removeItem(at: dir)
                continue
            }
            loaded.append(LoadedBatch(dir: dir, manifest: manifest))
        }

        guard !loaded.isEmpty else {
            return AppGroupIngestOutcome(stagedFiles: [], texts: [])
        }
        loaded.sort { lhs, rhs in
            if lhs.manifest.createdAt != rhs.manifest.createdAt {
                return lhs.manifest.createdAt < rhs.manifest.createdAt
            }
            if let preferred = preferredBatchId {
                if lhs.manifest.id == preferred { return false }
                if rhs.manifest.id == preferred { return true }
            }
            return lhs.manifest.id < rhs.manifest.id
        }

        var allCandidates: [StagedFileCandidate] = []
        var texts: [String] = []

        for batch in loaded {
            let remaining = max(0, maxCount - allCandidates.count)
            if remaining > 0 {
                let filesDir = batch.dir.appendingPathComponent(ShareExtensionHandoff.filesDirectoryName, isDirectory: true)
                let descriptors: [IncomingFileDescriptor] = batch.manifest.files.compactMap { entry in
                    let safeDisplayName = sanitizeSingleFileName(entry.originalName)
                    if let oversized = entry.oversizedBytes, oversized > 0, entry.storedName.isEmpty {
                        let placeholderURL = filesDir.appendingPathComponent(safeDisplayName)
                        return IncomingFileDescriptor(
                            url: placeholderURL,
                            displayName: safeDisplayName,
                            forceImage: entry.isImage,
                            oversizedBytes: oversized,
                            hasPreAcquiredSecurityScope: false
                        )
                    }
                    guard isSafeSinglePathComponent(entry.storedName) else {
                        return nil
                    }
                    let sourceURL = filesDir.appendingPathComponent(entry.storedName)
                    guard isPathContained(sourceURL, inside: filesDir, resolveSymlinks: true) else {
                        return nil
                    }
                    return IncomingFileDescriptor(
                        url: sourceURL,
                        displayName: safeDisplayName,
                        forceImage: entry.isImage,
                        oversizedBytes: entry.oversizedBytes,
                        hasPreAcquiredSecurityScope: false
                    )
                }
                let batchStaged = stageFileDescriptorsOffMain(
                    descriptors,
                    root: root,
                    maxCount: remaining,
                    maxCopyBytes: maxCopyBytes
                )
                allCandidates.append(contentsOf: batchStaged)
            }
            if let text = batch.manifest.text?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty {
                texts.append(text)
            }
            // Remove batch immediately after staging so repeated foreground/openURL callbacks never double-ingest.
            try? fm.removeItem(at: batch.dir)
        }

        return AppGroupIngestOutcome(stagedFiles: allCandidates, texts: texts)
    }

    private nonisolated static func stageFileDescriptorsOffMain(
        _ descriptors: [IncomingFileDescriptor],
        root: URL,
        maxCount: Int,
        maxCopyBytes: Int64
    ) -> [StagedFileCandidate] {
        let fm = FileManager.default
        var staged: [StagedFileCandidate] = []
        let capMB = maxCopyBytes / 1024 / 1024

        for descriptor in descriptors {
            let url = descriptor.url
            let shouldStopScope = descriptor.hasPreAcquiredSecurityScope
            let locallyScoped = shouldStopScope ? false : url.startAccessingSecurityScopedResource()
            defer {
                if shouldStopScope || locallyScoped {
                    url.stopAccessingSecurityScopedResource()
                }
            }
            guard staged.count < maxCount else { continue }

            let rawName = (descriptor.displayName?.isEmpty == false ? descriptor.displayName! : url.lastPathComponent)
            let name = sanitizeSingleFileName(rawName)
            let ext = (name as NSString).pathExtension.lowercased()
            let isImage = descriptor.forceImage ?? imageExtensions.contains(ext)

            if let oversizedBytes = descriptor.oversizedBytes, oversizedBytes > maxCopyBytes {
                staged.append(StagedFileCandidate(
                    name: name,
                    size: oversizedBytes,
                    url: url,
                    stagingDir: nil,
                    isImage: isImage,
                    preRejectKind: .oversized(capMB: capMB)
                ))
                continue
            }

            let dir = root.appendingPathComponent(UUID().uuidString, isDirectory: true)
            try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
            let target = dir.appendingPathComponent(name)
            guard isPathContained(target, inside: dir, resolveSymlinks: false) else {
                try? fm.removeItem(at: dir)
                continue
            }

            let copyOutcome = copyValidatedRegularFile(from: url, to: target, maxBytes: maxCopyBytes)
            // The app's Documents/Inbox copy is ours to delete; anything else (in-place Files/iCloud access) must be left alone.
            if isInsideAppDocumentsInbox(url) { try? fm.removeItem(at: url) }

            switch copyOutcome {
            case .copied(let bytesWritten):
                try? fm.setAttributes([.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication], ofItemAtPath: target.path)
                staged.append(StagedFileCandidate(
                    name: name,
                    size: bytesWritten,
                    url: target,
                    stagingDir: dir,
                    isImage: isImage,
                    preRejectKind: nil
                ))
            case .oversized(let reportedBytes):
                try? fm.removeItem(at: dir)
                staged.append(StagedFileCandidate(
                    name: name,
                    size: reportedBytes,
                    url: url,
                    stagingDir: nil,
                    isImage: isImage,
                    preRejectKind: .oversized(capMB: capMB)
                ))
            case .rejected:
                try? fm.removeItem(at: dir)
                staged.append(StagedFileCandidate(
                    name: name,
                    size: 0,
                    url: target,
                    stagingDir: nil,
                    isImage: false,
                    preRejectKind: .unreadable
                ))
            }
        }

        return staged
    }

    private func finalizeStagedCandidates(_ candidates: [StagedFileCandidate]) -> [SharedFile] {
        let fm = FileManager.default
        var added: [SharedFile] = []
        let remainingSlots = max(0, Self.maxStaged - files.count)

        for candidate in candidates {
            guard added.count < remainingSlots else {
                if let dir = candidate.stagingDir {
                    try? fm.removeItem(at: dir)
                }
                continue
            }

            if let preReject = candidate.preRejectKind {
                let reason: String
                switch preReject {
                case .oversized(let capMB):
                    reason = String(localized: "文件超过 \(capMB)MB：\(candidate.name)", locale: AppUILanguage.westernDigitLocale)
                case .unreadable:
                    reason = String(localized: "无法读取文件：\(candidate.name)")
                }
                added.append(SharedFile(
                    id: UUID().uuidString,
                    name: candidate.name,
                    size: candidate.size,
                    url: candidate.url,
                    isImage: candidate.isImage,
                    rejectReason: reason
                ))
                continue
            }

            let reason: String? = {
                if candidate.size <= 0 { return String(localized: "文件为空：\(candidate.name)") }
                if candidate.isImage {
                    let imgCap = AttachmentRules.configuredMaxUploadBytes
                    return candidate.size > imgCap
                        ? String(localized: "文件超过 \(imgCap / 1024 / 1024)MB：\(candidate.name)", locale: AppUILanguage.westernDigitLocale)
                        : nil
                }
                return AttachmentRules.validate(name: candidate.name, size: candidate.size, existing: [])
            }()
            if reason != nil, let dir = candidate.stagingDir {
                try? fm.removeItem(at: dir)
            }
            added.append(SharedFile(
                id: UUID().uuidString,
                name: candidate.name,
                size: candidate.size,
                url: candidate.url,
                isImage: candidate.isImage,
                rejectReason: reason
            ))
        }

        return added
    }

    private nonisolated enum RegularFileCopyOutcome: Sendable {
        case copied(Int64)
        case oversized(Int64)
        case rejected
    }

    /// Opens `sourceURL` without following a final-component symlink (`O_NOFOLLOW`), verifies via `fstat`
    /// that the opened descriptor is a regular file (`S_IFREG`), and stream-copies up to `maxBytes` into
    /// a newly created regular file at `targetURL`. Rejects symlinks, directories, FIFOs, and sockets.
    private nonisolated static func copyValidatedRegularFile(
        from sourceURL: URL,
        to targetURL: URL,
        maxBytes: Int64
    ) -> RegularFileCopyOutcome {
        guard sourceURL.isFileURL else { return .rejected }
        var lst = stat()
        if lstat(sourceURL.path, &lst) == 0 {
            guard (lst.st_mode & S_IFMT) == S_IFREG else {
                return .rejected
            }
            let preSize = Int64(lst.st_size)
            if preSize > maxBytes {
                return .oversized(preSize)
            }
        }

        let readFD = open(sourceURL.path, O_RDONLY | O_NOFOLLOW)
        guard readFD >= 0 else { return .rejected }
        defer { close(readFD) }

        var st = stat()
        guard fstat(readFD, &st) == 0, (st.st_mode & S_IFMT) == S_IFREG else {
            return .rejected
        }
        let reportedSize = Int64(st.st_size)
        if reportedSize > maxBytes {
            return .oversized(reportedSize)
        }

        let writeFD = open(targetURL.path, O_WRONLY | O_CREAT | O_TRUNC | O_NOFOLLOW, mode_t(0o600))
        guard writeFD >= 0 else { return .rejected }

        let chunkSize = 256 * 1024
        let buffer = UnsafeMutablePointer<UInt8>.allocate(capacity: chunkSize)
        defer { buffer.deallocate() }

        var totalWritten: Int64 = 0
        var ioFailed = false
        var oversized = false

        readLoop: while true {
            let n = read(readFD, buffer, chunkSize)
            if n == 0 { break }
            if n < 0 {
                if errno == EINTR { continue }
                ioFailed = true
                break
            }
            totalWritten += Int64(n)
            if totalWritten > maxBytes {
                oversized = true
                break
            }
            var offset = 0
            while offset < n {
                let w = write(writeFD, buffer.advanced(by: offset), n - offset)
                if w < 0 {
                    if errno == EINTR { continue }
                    ioFailed = true
                    break readLoop
                }
                offset += w
            }
        }
        if close(writeFD) != 0 {
            ioFailed = true
        }
        if oversized {
            try? FileManager.default.removeItem(at: targetURL)
            return .oversized(totalWritten)
        }
        if ioFailed {
            try? FileManager.default.removeItem(at: targetURL)
            return .rejected
        }
        return .copied(totalWritten)
    }

    /// Returns `true` only when `url` is a private copy inside this app's `Documents/Inbox` directory
    /// (safe to delete after handoff, unlike in-place Files/iCloud URLs from `LSSupportsOpeningDocumentsInPlace`).
    public nonisolated static func isInsideAppDocumentsInbox(_ url: URL) -> Bool {
        guard url.isFileURL,
              let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first else {
            return false
        }
        let inboxDir = docs.appendingPathComponent("Inbox", isDirectory: true)
        return isPathContained(url, inside: inboxDir, resolveSymlinks: true)
    }

    private func pruneExpiredAppGroupBatches(fm: FileManager) {
        guard let inboxRoot = ShareExtensionHandoff.inboxRootURL(fileManager: fm),
              let dirs = try? fm.contentsOfDirectory(
                  at: inboxRoot,
                  includingPropertiesForKeys: [.contentModificationDateKey],
                  options: [.skipsHiddenFiles]
              ) else {
            return
        }
        let now = Date()
        for dir in dirs {
            let manifestURL = dir.appendingPathComponent(ShareExtensionHandoff.manifestFileName)
            let modified = (try? dir.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate ?? .distantPast
            let age = now.timeIntervalSince(modified)
            if fm.fileExists(atPath: manifestURL.path) {
                if age > ShareExtensionHandoff.maxBatchAge {
                    try? fm.removeItem(at: dir)
                }
            } else if age > ShareExtensionHandoff.maxOrphanAge {
                try? fm.removeItem(at: dir)
            }
        }
    }
}
