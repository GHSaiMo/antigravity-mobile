import Foundation
import Photos
import UIKit

/// Non-image attachments (documents, archives, audio/video, source files).
///
/// Picking a file copies it into app storage, then uploads it to the gateway right away so that
/// "send" only has to reference the returned attachment id. Oversized videos are held for user
/// confirmation and hardware-compressed into MP4 to fit the active channel cap (64 MB over relay
/// pool, 200 MB over direct connection). State is persisted per draft (`DraftFileStore`).
extension ChatViewModel {
    private var isRelayUploadActive: Bool {
        guard let baseURL = settings.serverURL else { return false }
        return apiClient.isRelayUploadActive(baseURL: baseURL)
    }

    /// Adds files picked with the system document picker or shared into the app.
    /// Security-scoped access is acquired synchronously before offloading `NSFileCoordinator` /
    /// file copy I/O (including iCloud Drive downloads) off `@MainActor`.
    @MainActor
    public func addFiles(from urls: [URL], onComplete: (@MainActor (_ didAddAny: Bool) -> Void)? = nil) {
        let key = draftKey
        guard !key.isEmpty, !urls.isEmpty else {
            onComplete?(false)
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let dir = DraftFileStore.shared.directory(for: key)
        let isRelay = isRelayUploadActive
        let maxFiles = AttachmentRules.maxFilesPerMessage

        struct PendingCopy: Sendable {
            let sourceURL: URL
            let scoped: Bool
            let name: String
            let localName: String
            let targetURL: URL
        }
        struct CopyOutcome: Sendable {
            let name: String
            let localName: String
            let targetURL: URL
            let size: Int64
            let didCopy: Bool
        }

        var preRejected: [String] = []
        var copiesToRun: [PendingCopy] = []
        var plannedCount = selectedFiles.count

        for url in urls {
            let name = url.lastPathComponent
            if plannedCount >= maxFiles {
                preRejected.append(String(localized: "一条消息最多附带 \(maxFiles) 个文件", locale: AppUILanguage.westernDigitLocale))
                continue
            }

            let scoped = url.startAccessingSecurityScopedResource()
            let declared = (try? url.resourceValues(forKeys: [.fileSizeKey]))?.fileSize.map(Int64.init) ?? -1
            let preOutcome = AttachmentRules.checkFile(
                name: name,
                size: declared >= 0 ? declared : 1,
                existing: selectedFiles,
                isRelay: isRelay
            )
            if case .rejected(let reason) = preOutcome {
                if scoped { url.stopAccessingSecurityScopedResource() }
                preRejected.append(reason)
                continue
            }

            let localName = "\(UUID().uuidString)-\(Self.safeLocalName(name))"
            let target = dir.appendingPathComponent(localName)
            copiesToRun.append(PendingCopy(sourceURL: url, scoped: scoped, name: name, localName: localName, targetURL: target))
            plannedCount += 1
        }

        if copiesToRun.isEmpty {
            if !preRejected.isEmpty {
                var seen = Set<String>()
                attachmentNotice = preRejected.filter { seen.insert($0).inserted }.joined(separator: "\n")
            }
            onComplete?(false)
            return
        }

        let workList = copiesToRun
        let initialRejected = preRejected
        Task { @MainActor [weak self] in
            let outcomes: [CopyOutcome] = await Task.detached(priority: .userInitiated) {
                try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
                var results: [CopyOutcome] = []
                results.reserveCapacity(workList.count)
                for item in workList {
                    defer {
                        if item.scoped { item.sourceURL.stopAccessingSecurityScopedResource() }
                    }
                    var coordinationError: NSError?
                    var didCopy = false
                    NSFileCoordinator().coordinate(readingItemAt: item.sourceURL, options: [], error: &coordinationError) { readURL in
                        didCopy = (try? FileManager.default.copyItem(at: readURL, to: item.targetURL)) != nil
                    }
                    let size: Int64 = didCopy
                        ? (((try? FileManager.default.attributesOfItem(atPath: item.targetURL.path))?[.size] as? NSNumber)?.int64Value ?? 0)
                        : 0
                    results.append(CopyOutcome(
                        name: item.name,
                        localName: item.localName,
                        targetURL: item.targetURL,
                        size: size,
                        didCopy: didCopy
                    ))
                }
                return results
            }.value

            guard GatewayRuntimeState.shared.epoch == startEpoch,
                  let self,
                  self.draftKey == key else {
                for outcome in outcomes where outcome.didCopy {
                    try? FileManager.default.removeItem(at: outcome.targetURL)
                }
                onComplete?(false)
                return
            }

            let relayNow = self.isRelayUploadActive
            var accepted: [DraftFile] = []
            var oversized: [PendingOversizedVideo] = []
            var rejected = initialRejected

            for outcome in outcomes {
                guard outcome.didCopy else {
                    rejected.append(String(localized: "无法读取文件：\(outcome.name)"))
                    continue
                }
                let existing = self.selectedFiles + accepted
                if existing.count + oversized.count >= AttachmentRules.maxFilesPerMessage {
                    try? FileManager.default.removeItem(at: outcome.targetURL)
                    rejected.append(String(localized: "一条消息最多附带 \(AttachmentRules.maxFilesPerMessage) 个文件", locale: AppUILanguage.westernDigitLocale))
                    continue
                }
                switch AttachmentRules.checkFile(name: outcome.name, size: outcome.size, existing: existing, isRelay: relayNow) {
                case .allowed:
                    accepted.append(DraftFile(name: outcome.name, size: outcome.size, fileName: outcome.localName))
                case .oversizedVideo(let maxBytes, let relay):
                    oversized.append(
                        PendingOversizedVideo(
                            sourceURL: outcome.targetURL,
                            ownsSourceFile: true,
                            name: outcome.name,
                            sizeBytes: outcome.size,
                            maxBytes: maxBytes,
                            isRelay: relay
                        )
                    )
                case .rejected(let reason):
                    try? FileManager.default.removeItem(at: outcome.targetURL)
                    rejected.append(reason)
                }
            }

            if !accepted.isEmpty {
                self.markDraftMutated()
                self.selectedFiles.append(contentsOf: accepted)
                self.persistDraftFiles()
                self.cacheManager.recordDraftDate(key: key)
                if var updated = self.draftSession, key == updated.id {
                    updated.updatedAt = Date()
                    self.draftSession = updated
                    self.cacheManager.saveLocalDraftSession(updated)
                }
                RoamingDraftSyncManager.shared.noteLocalFilesPendingUpload(localKey: key)
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
                for file in accepted { self.startUpload(fileId: file.id) }
            }
            if !oversized.isEmpty {
                self.pendingOversizedVideos.append(contentsOf: oversized)
            }
            if !rejected.isEmpty {
                var seen = Set<String>()
                self.attachmentNotice = rejected.filter { seen.insert($0).inserted }.joined(separator: "\n")
            }
            onComplete?(!accepted.isEmpty)
        }
    }

    /// Adds videos picked from the Photos library grid. Oversized videos are detected zero-copy
    /// via `PHAssetResource` and routed to the compression prompt before copying/exporting.
    @MainActor
    public func addVideoAssets(_ assets: [PHAsset]) {
        let key = draftKey
        guard !key.isEmpty, !assets.isEmpty else { return }
        let dir = DraftFileStore.shared.directory(for: key)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)

        let isRelay = isRelayUploadActive
        var toExport: [(asset: PHAsset, meta: VideoAttachmentProcessor.VideoAssetMetadata, placeholder: DraftFile)] = []
        var oversized: [PendingOversizedVideo] = []
        var rejected: [String] = []

        for asset in assets {
            let meta = VideoAttachmentProcessor.probeAsset(asset)
            let existing = selectedFiles + toExport.map(\.placeholder)
            if existing.count + oversized.count >= AttachmentRules.maxFilesPerMessage {
                rejected.append(String(localized: "一条消息最多附带 \(AttachmentRules.maxFilesPerMessage) 个文件", locale: AppUILanguage.westernDigitLocale))
                continue
            }

            let probeSize = meta.estimatedSize > 0 ? meta.estimatedSize : 1
            switch AttachmentRules.checkFile(
                name: meta.name,
                size: probeSize,
                existing: existing,
                isRelay: isRelay,
                forceVideo: true
            ) {
            case .rejected(let reason):
                rejected.append(reason)
            case .oversizedVideo(let maxBytes, let relay):
                oversized.append(
                    PendingOversizedVideo(
                        assetLocalIdentifier: asset.localIdentifier,
                        name: meta.name,
                        sizeBytes: meta.estimatedSize > 0 ? meta.estimatedSize : maxBytes + 1,
                        maxBytes: maxBytes,
                        isRelay: relay
                    )
                )
            case .allowed:
                let placeholder = DraftFile(
                    name: meta.name,
                    size: max(1, meta.estimatedSize),
                    fileName: "",
                    state: .pending,
                    progress: 0
                )
                toExport.append((asset, meta, placeholder))
            }
        }

        if !toExport.isEmpty {
            markDraftMutated()
            for entry in toExport {
                selectedFiles.append(entry.placeholder)
            }
            persistDraftFiles()
            cacheManager.recordDraftDate(key: key)
            if var updated = draftSession, key == updated.id {
                updated.updatedAt = Date()
                self.draftSession = updated
                cacheManager.saveLocalDraftSession(updated)
            }
            RoamingDraftSyncManager.shared.noteLocalFilesPendingUpload(localKey: key)
            NotificationCenter.default.post(name: .conversationDraftChanged, object: key)

            for entry in toExport {
                let fileId = entry.placeholder.id
                let asset = entry.asset
                let preferredName = entry.meta.name
                let startEpoch = GatewayRuntimeState.shared.epoch
                let taskID = UUID()
                let exportTask = Task { [weak self] in
                    do {
                        let exported = try await VideoAttachmentProcessor.exportOriginalVideo(
                            asset: asset,
                            preferredName: preferredName,
                            to: dir
                        )
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                            try? FileManager.default.removeItem(at: exported.url)
                            return
                        }
                        await MainActor.run {
                            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                                try? FileManager.default.removeItem(at: exported.url)
                                return
                            }
                            DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                            if let self {
                                self.fileUploadTasks[fileId] = nil
                                let others = self.selectedFiles.filter { $0.id != fileId }
                                let relayNow = self.isRelayUploadActive
                                switch AttachmentRules.checkFile(
                                    name: exported.name,
                                    size: exported.size,
                                    existing: others,
                                    isRelay: relayNow,
                                    forceVideo: true
                                ) {
                                case .allowed:
                                    self.updateFile(fileId, persist: true) {
                                        $0.name = exported.name
                                        $0.size = exported.size
                                        $0.fileName = exported.url.lastPathComponent
                                        $0.state = .pending
                                        $0.progress = 0
                                        $0.error = nil
                                    }
                                    self.startUpload(fileId: fileId)
                                case .oversizedVideo(let maxBytes, let relay):
                                    self.selectedFiles.removeAll(where: { $0.id == fileId })
                                    self.persistDraftFiles()
                                    NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
                                    self.pendingOversizedVideos.append(
                                        PendingOversizedVideo(
                                            sourceURL: exported.url,
                                            ownsSourceFile: true,
                                            name: exported.name,
                                            sizeBytes: exported.size,
                                            maxBytes: maxBytes,
                                            isRelay: relay
                                        )
                                    )
                                case .rejected(let reason):
                                    try? FileManager.default.removeItem(at: exported.url)
                                    self.selectedFiles.removeAll(where: { $0.id == fileId })
                                    self.persistDraftFiles()
                                    self.attachmentNotice = reason
                                }
                            } else {
                                // User navigated back to the list while the video was exporting:
                                // keep the exported file in DraftFileStore and seamlessly kick off background upload!
                                DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                                    $0.name = exported.name
                                    $0.size = exported.size
                                    $0.fileName = exported.url.lastPathComponent
                                    $0.state = .pending
                                    $0.progress = 0
                                    $0.error = nil
                                }
                                Self.startBackgroundUpload(draftKey: key, fileId: fileId)
                            }
                        }
                    } catch is CancellationError {
                        await MainActor.run {
                            DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                        }
                        return
                    } catch {
                        await MainActor.run {
                            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                            DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                            if let self {
                                self.fileUploadTasks[fileId] = nil
                                self.selectedFiles.removeAll(where: { $0.id == fileId })
                                self.persistDraftFiles()
                                self.attachmentNotice = error.localizedDescription
                            } else {
                                DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                                    $0.state = .failed
                                    $0.error = error.localizedDescription
                                }
                                DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .failed, progress: 0)
                            }
                        }
                    }
                }
                DraftFileUploadManager.shared.registerTask(draftKey: key, fileId: fileId, taskID: taskID, initialState: .pending, task: exportTask)
            }
        }

        if !oversized.isEmpty {
            pendingOversizedVideos.append(contentsOf: oversized)
        }
        if !rejected.isEmpty {
            var seen = Set<String>()
            attachmentNotice = rejected.filter { seen.insert($0).inserted }.joined(separator: "\n")
        }
    }

    @MainActor
    public func dismissOversizedVideos() {
        let pending = pendingOversizedVideos
        pendingOversizedVideos = []
        for item in pending where item.ownsSourceFile && item.existingFileId == nil {
            if let url = item.sourceURL {
                try? FileManager.default.removeItem(at: url)
            }
        }
    }

    @MainActor
    public func confirmCompressOversizedVideos() {
        let key = draftKey
        let pending = pendingOversizedVideos
        pendingOversizedVideos = []
        guard !key.isEmpty, !pending.isEmpty else { return }

        let dir = DraftFileStore.shared.directory(for: key)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)

        var rejected: [String] = []
        for item in pending {
            if item.existingFileId == nil && selectedFiles.count >= AttachmentRules.maxFilesPerMessage {
                if item.ownsSourceFile, let src = item.sourceURL {
                    try? FileManager.default.removeItem(at: src)
                }
                rejected.append(String(localized: "一条消息最多附带 \(AttachmentRules.maxFilesPerMessage) 个文件", locale: AppUILanguage.westernDigitLocale))
                continue
            }

            let compressedName = VideoAttachmentProcessor.compressedDisplayName(item.name)
            let localFileName = "\(UUID().uuidString)-\(Self.safeLocalName(compressedName))"
            let outURL = dir.appendingPathComponent(localFileName)

            let fileId: String
            var oldLocalURL: URL? = nil
            if let existingId = item.existingFileId,
               let existingFile = selectedFiles.first(where: { $0.id == existingId }) {
                fileId = existingId
                if !existingFile.fileName.isEmpty {
                    oldLocalURL = DraftFileStore.shared.localURL(for: existingFile, key: key)
                }
                updateFile(fileId, persist: true) {
                    $0.name = compressedName
                    $0.state = .compressing
                    $0.progress = 0
                    $0.error = nil
                }
            } else {
                let draft = DraftFile(
                    name: compressedName,
                    size: item.sizeBytes,
                    fileName: localFileName,
                    state: .compressing,
                    progress: 0
                )
                fileId = draft.id
                markDraftMutated()
                selectedFiles.append(draft)
                persistDraftFiles()
                cacheManager.recordDraftDate(key: key)
                if var updated = draftSession, key == updated.id {
                    updated.updatedAt = Date()
                    self.draftSession = updated
                    cacheManager.saveLocalDraftSession(updated)
                }
                RoamingDraftSyncManager.shared.noteLocalFilesPendingUpload(localKey: key)
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }

            let ownedSrcToDelete = (item.ownsSourceFile && item.existingFileId == nil) ? item.sourceURL : nil
            let startEpoch = GatewayRuntimeState.shared.epoch
            let taskID = UUID()
            DraftFileUploadManager.shared.cancel(draftKey: key, fileId: fileId)
            let compressTask = Task { [weak self] in
                do {
                    let progressHandler: @Sendable (Double) -> Void = { p in
                        Task { @MainActor [weak self] in
                            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                            DraftFileUploadManager.shared.updateLiveProgress(draftKey: key, fileId: fileId, taskID: taskID, state: .compressing, progress: p)
                            self?.updateFile(fileId, persist: false) { f in
                                guard f.state == .compressing else { return }
                                f.progress = max(f.progress, p)
                            }
                        }
                    }

                    let finalSize: Int64
                    if let assetId = item.assetLocalIdentifier {
                        finalSize = try await VideoAttachmentProcessor.compressPHAssetToFit(
                            localIdentifier: assetId,
                            outputURL: outURL,
                            maxAllowedBytes: item.maxBytes,
                            onProgress: progressHandler
                        )
                    } else if let srcURL = item.sourceURL {
                        finalSize = try await VideoAttachmentProcessor.compressFileToFit(
                            sourceURL: srcURL,
                            outputURL: outURL,
                            maxAllowedBytes: item.maxBytes,
                            onProgress: progressHandler
                        )
                    } else {
                        throw VideoAttachmentProcessor.ProcessorError.unreadableVideo
                    }

                    guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else {
                        try? FileManager.default.removeItem(at: outURL)
                        return
                    }
                    if let ownedSrcToDelete, ownedSrcToDelete != outURL {
                        try? FileManager.default.removeItem(at: ownedSrcToDelete)
                    }
                    if let oldLocalURL, oldLocalURL != outURL {
                        try? FileManager.default.removeItem(at: oldLocalURL)
                    }

                    await MainActor.run {
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                        if let self {
                            self.fileUploadTasks[fileId] = nil
                            self.updateFile(fileId, persist: true) {
                                $0.name = compressedName
                                $0.size = finalSize
                                $0.fileName = localFileName
                                $0.state = .pending
                                $0.progress = 0
                                $0.error = nil
                            }
                            self.startUpload(fileId: fileId)
                        } else {
                            DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                                $0.name = compressedName
                                $0.size = finalSize
                                $0.fileName = localFileName
                                $0.state = .pending
                                $0.progress = 0
                                $0.error = nil
                            }
                            Self.startBackgroundUpload(draftKey: key, fileId: fileId)
                        }
                    }
                } catch is CancellationError {
                    try? FileManager.default.removeItem(at: outURL)
                    await MainActor.run {
                        DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                    }
                    return
                } catch {
                    try? FileManager.default.removeItem(at: outURL)
                    if let ownedSrcToDelete {
                        try? FileManager.default.removeItem(at: ownedSrcToDelete)
                    }
                    await MainActor.run {
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                        if let self {
                            self.fileUploadTasks[fileId] = nil
                            if item.existingFileId == nil {
                                self.selectedFiles.removeAll(where: { $0.id == fileId })
                                self.persistDraftFiles()
                            } else {
                                self.updateFile(fileId, persist: true) {
                                    $0.state = .failed
                                    $0.progress = 0
                                    $0.error = error.localizedDescription
                                }
                            }
                            self.attachmentNotice = error.localizedDescription
                        } else {
                            DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                                $0.state = .failed
                                $0.progress = 0
                                $0.error = error.localizedDescription
                            }
                            DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .failed, progress: 0)
                        }
                    }
                }
            }
            DraftFileUploadManager.shared.registerTask(draftKey: key, fileId: fileId, taskID: taskID, initialState: .compressing, task: compressTask)
        }

        if !rejected.isEmpty {
            var seen = Set<String>()
            attachmentNotice = rejected.filter { seen.insert($0).inserted }.joined(separator: "\n")
        }
    }

    nonisolated private static func safeLocalName(_ name: String) -> String {
        let bad = CharacterSet(charactersIn: "\\/:*?\"<>|").union(.controlCharacters)
        let cleaned = name.components(separatedBy: bad).joined(separator: "_")
        return String(cleaned.prefix(100))
    }

    @MainActor
    func persistDraftFiles() {
        let key = draftKey
        guard !key.isEmpty else { return }
        DraftFileStore.shared.save(key: key, files: selectedFiles)
    }

    @MainActor
    private func updateFile(_ id: String, persist: Bool, _ transform: (inout DraftFile) -> Void) {
        guard let idx = selectedFiles.firstIndex(where: { $0.id == id }) else { return }
        transform(&selectedFiles[idx])
        if persist { persistDraftFiles() }
    }

    @MainActor
    private static func startBackgroundUpload(draftKey key: String, fileId: String) {
        guard !key.isEmpty,
              let baseURL = AppSettings.shared.serverURL,
              let file = DraftFileStore.shared.load(key: key).first(where: { $0.id == fileId }) else {
            return
        }
        let localURL = DraftFileStore.shared.localURL(for: file, key: key)
        guard !file.fileName.isEmpty, FileManager.default.fileExists(atPath: localURL.path) else {
            DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                $0.state = .failed
                $0.error = String(localized: "原本地文件已失效，请移除后重新选择")
            }
            DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .failed, progress: 0)
            return
        }

        DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
            $0.state = .uploading
            $0.progress = 0
            $0.error = nil
        }
        DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .uploading, progress: 0)

        let startEpoch = GatewayRuntimeState.shared.epoch
        let taskID = UUID()
        let task = Task {
            do {
                let uploaded = try await APIClient.shared.uploadAttachment(
                    fileURL: localURL,
                    displayName: file.name,
                    baseURL: baseURL,
                    onProgress: { progress in
                        Task { @MainActor in
                            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                            DraftFileUploadManager.shared.updateLiveProgress(draftKey: key, fileId: fileId, taskID: taskID, state: .uploading, progress: progress)
                        }
                    }
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let resolvedRawURL = APIClient.shared.resolveMediaURL(uploaded.path, baseURL: baseURL)
                let attURL = baseURL.appendingPathComponent("api/v1/attachments/\(uploaded.id)").absoluteString
                let fileExt = (file.name as NSString).pathExtension
                _ = await Task.detached(priority: .utility) {
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return nil as URL? }
                    return CacheManager.shared.storeMediaFile(
                        from: localURL,
                        forKeys: [uploaded.id, uploaded.path, resolvedRawURL, attURL],
                        preferredExtension: fileExt.isEmpty ? "bin" : fileExt
                    )
                }.value
                await MainActor.run {
                    guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                    DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                        $0.state = .done
                        $0.progress = 1
                        $0.attachmentId = uploaded.id
                        $0.line = uploaded.line
                        $0.estimatedTokens = uploaded.estimatedTokens
                        $0.mimeType = uploaded.mime
                        $0.sha256 = uploaded.sha256
                        $0.gatewayPath = uploaded.path
                        $0.kind = uploaded.kind
                        $0.error = nil
                    }
                    DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .done, progress: 1)
                    NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
                    RoamingDraftSyncManager.shared.noteLocalFilesChanged(localKey: key)
                }
            } catch {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let message = error.localizedDescription
                await MainActor.run {
                    guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                    DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                        $0.state = .failed
                        $0.error = message
                    }
                    DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .failed, progress: 0)
                }
            }
        }
        DraftFileUploadManager.shared.registerTask(draftKey: key, fileId: fileId, taskID: taskID, initialState: .uploading, task: task)
    }

    @MainActor
    public func startUpload(fileId: String) {
        guard let file = selectedFiles.first(where: { $0.id == fileId }) else { return }
        guard let baseURL = settings.serverURL else {
            attachmentNotice = String(localized: "未连接到网关，请检查连接后重试")
            return
        }
        let key = draftKey
        let localURL = DraftFileStore.shared.localURL(for: file, key: key)
        guard !file.fileName.isEmpty, FileManager.default.fileExists(atPath: localURL.path) else {
            let msg = String(localized: "原本地文件已失效，请移除后重新选择")
            updateFile(fileId, persist: true) {
                $0.state = .failed
                $0.progress = 0
                $0.error = msg
            }
            attachmentNotice = msg
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            return
        }

        let isRelay = apiClient.isRelayUploadActive(baseURL: baseURL)
        let actualSize = ((try? FileManager.default.attributesOfItem(atPath: localURL.path))?[.size] as? NSNumber)?.int64Value ?? file.size
        let directCap = AttachmentRules.configuredMaxUploadBytes
        let activeCap = AttachmentRules.maxFileBytes(for: file.name, isRelay: isRelay)
        if actualSize > activeCap {
            let capMB = activeCap / 1024 / 1024
            let directMB = AttachmentRules.configuredMaxUploadMB
            let relayCapped = isRelay && directCap > activeCap
            let msg = relayCapped
                ? String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高 \(directMB)MB）", locale: AppUILanguage.westernDigitLocale)
                : String(localized: "文件超过 \(capMB)MB：\(file.name)", locale: AppUILanguage.westernDigitLocale)
            updateFile(fileId, persist: true) {
                $0.state = .failed
                $0.progress = 0
                $0.error = msg
            }
            if AttachmentRules.isVideoName(file.name) {
                if !pendingOversizedVideos.contains(where: { $0.existingFileId == fileId }) {
                    pendingOversizedVideos.append(
                        PendingOversizedVideo(
                            sourceURL: localURL,
                            ownsSourceFile: false,
                            existingFileId: fileId,
                            name: file.name,
                            sizeBytes: actualSize,
                            maxBytes: activeCap,
                            isRelay: isRelay
                        )
                    )
                }
            } else {
                attachmentNotice = msg
            }
            return
        }

        DraftFileUploadManager.shared.cancel(draftKey: key, fileId: fileId)
        updateFile(fileId, persist: true) { $0.state = .uploading; $0.progress = 0; $0.error = nil }

        let client = apiClient
        let startEpoch = GatewayRuntimeState.shared.epoch
        let taskID = UUID()
        let uploadTask = Task { [weak self] in
            do {
                let uploaded = try await client.uploadAttachment(
                    fileURL: localURL,
                    displayName: file.name,
                    baseURL: baseURL,
                    onProgress: { progress in
                        Task { @MainActor [weak self] in
                            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                            DraftFileUploadManager.shared.updateLiveProgress(draftKey: key, fileId: fileId, taskID: taskID, state: .uploading, progress: progress)
                            self?.updateFile(fileId, persist: false) { file in
                                guard file.state == .uploading else { return }
                                file.progress = max(file.progress, progress)
                            }
                        }
                    }
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let resolvedRawURL = APIClient.shared.resolveMediaURL(uploaded.path, baseURL: baseURL)
                let attURL = baseURL.appendingPathComponent("api/v1/attachments/\(uploaded.id)").absoluteString
                let fileExt = (file.name as NSString).pathExtension
                _ = await Task.detached(priority: .utility) {
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return nil as URL? }
                    return CacheManager.shared.storeMediaFile(
                        from: localURL,
                        forKeys: [uploaded.id, uploaded.path, resolvedRawURL, attURL],
                        preferredExtension: fileExt.isEmpty ? "bin" : fileExt
                    )
                }.value
                await MainActor.run {
                    guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                    if let self {
                        self.updateFile(fileId, persist: true) {
                            $0.state = .done
                            $0.progress = 1
                            $0.attachmentId = uploaded.id
                            $0.line = uploaded.line
                            $0.estimatedTokens = uploaded.estimatedTokens
                            $0.mimeType = uploaded.mime
                            $0.sha256 = uploaded.sha256
                            $0.gatewayPath = uploaded.path
                            $0.kind = uploaded.kind
                            $0.error = nil
                        }
                        self.fileUploadTasks[fileId] = nil
                        if !key.isEmpty {
                            RoamingDraftSyncManager.shared.noteLocalFilesChanged(localKey: key)
                        }
                    } else {
                        DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                            $0.state = .done
                            $0.progress = 1
                            $0.attachmentId = uploaded.id
                            $0.line = uploaded.line
                            $0.estimatedTokens = uploaded.estimatedTokens
                            $0.mimeType = uploaded.mime
                            $0.sha256 = uploaded.sha256
                            $0.gatewayPath = uploaded.path
                            $0.kind = uploaded.kind
                            $0.error = nil
                        }
                        if !key.isEmpty {
                            RoamingDraftSyncManager.shared.noteLocalFilesChanged(localKey: key)
                        }
                    }
                    DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .done, progress: 1)
                }
            } catch {
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                let message = error.localizedDescription
                await MainActor.run {
                    guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    DraftFileUploadManager.shared.finishTask(draftKey: key, fileId: fileId, taskID: taskID)
                    if let self {
                        self.updateFile(fileId, persist: true) {
                            $0.state = .failed
                            $0.error = message
                        }
                        self.fileUploadTasks[fileId] = nil
                    } else {
                        DraftFileStore.shared.updateFile(key: key, fileId: fileId) {
                            $0.state = .failed
                            $0.error = message
                        }
                    }
                    DraftFileUploadManager.shared.postUpdate(draftKey: key, fileId: fileId, state: .failed, progress: 0)
                }
            }
        }
        DraftFileUploadManager.shared.registerTask(draftKey: key, fileId: fileId, taskID: taskID, initialState: .uploading, task: uploadTask)
    }

    @MainActor
    public func retryFileUpload(_ fileId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        startUpload(fileId: fileId)
    }

    @MainActor
    public func handleBackgroundUploadUpdate(notification: Notification) {
        guard let updatedKey = notification.object as? String,
              !updatedKey.isEmpty,
              updatedKey == draftKey,
              !isSending else { return }
        let saved = DraftFileStore.shared.load(key: updatedKey)
        let synced = saved.map { DraftFileUploadManager.shared.liveOverlay(draftKey: updatedKey, file: $0) }
        if synced != selectedFiles {
            selectedFiles = synced
        }
    }

    @MainActor
    public func removeFile(_ fileId: String) {
        let key = draftKey
        if !key.isEmpty {
            DraftFileUploadManager.shared.cancel(draftKey: key, fileId: fileId)
        }
        fileUploadTasks[fileId]?.cancel()
        fileUploadTasks[fileId] = nil
        guard let file = selectedFiles.first(where: { $0.id == fileId }) else { return }
        let removedAttId = file.attachmentId
        markDraftMutated()
        selectedFiles.removeAll(where: { $0.id == fileId })
        if !file.fileName.isEmpty {
            try? FileManager.default.removeItem(at: DraftFileStore.shared.localURL(for: file, key: key))
        }
        persistDraftFiles()
        NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
        if !key.isEmpty && !isApplyingRemoteOrRestoringDraft {
            RoamingDraftSyncManager.shared.noteLocalFilesChanged(localKey: key, removedAttachmentId: removedAttId)
        }
    }

    /// True when every attached file has been uploaded (or there are none).
    public var allFilesUploaded: Bool {
        selectedFiles.allSatisfy { $0.isUploaded }
    }

    public var hasPendingFileUploads: Bool {
        selectedFiles.contains { $0.state == .compressing || $0.state == .pending || $0.state == .uploading }
    }

    /// Reloads a draft's files from storage and resumes any upload that is not already running.
    @MainActor
    public func restoreDraftFiles() {
        guard !isSending else { return }
        let key = draftKey
        guard !key.isEmpty else { return }
        let saved = DraftFileStore.shared.load(key: key)
        guard !saved.isEmpty else { return }
        applyRestoredDraftFiles(saved)
    }

    @MainActor
    func applyRestoredDraftFiles(_ saved: [DraftFile]) {
        guard !saved.isEmpty else { return }
        let key = draftKey
        let inMemory = Dictionary(uniqueKeysWithValues: selectedFiles.map { ($0.id, $0) })
        var merged: [DraftFile] = saved.compactMap { f in
            if DraftFileUploadManager.shared.isActive(draftKey: key, fileId: f.id) {
                return DraftFileUploadManager.shared.liveOverlay(draftKey: key, file: f)
            }
            if fileUploadTasks[f.id] != nil { return inMemory[f.id] ?? f }
            if let mem = inMemory[f.id], mem.isUploaded { return mem }
            if f.state == .done { return f }
            if f.state == .failed { return f }
            if f.state == .compressing || f.fileName.isEmpty {
                if !f.fileName.isEmpty {
                    try? FileManager.default.removeItem(at: DraftFileStore.shared.localURL(for: f, key: key))
                }
                return nil
            }
            var copy = f
            copy.state = .pending
            copy.progress = 0
            copy.error = nil
            return copy
        }
        let mergedIds = Set(merged.map(\.id))
        for mem in selectedFiles where !mergedIds.contains(mem.id) {
            if fileUploadTasks[mem.id] != nil || mem.isUploaded || mem.state == .pending || mem.state == .uploading || mem.state == .compressing {
                merged.append(mem)
            }
        }
        if merged != selectedFiles {
            selectedFiles = merged
            if merged.count != saved.count {
                persistDraftFiles()
            }
        }
        for file in merged where file.state == .pending && !DraftFileUploadManager.shared.isActive(draftKey: key, fileId: file.id) {
            startUpload(fileId: file.id)
        }
    }
}
