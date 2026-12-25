import Darwin
import Foundation
import os
import UniformTypeIdentifiers

/// UIKit-free payload extraction engine shared by `ShareViewController` and macOS regression tests.
///
/// Handles local file URLs, archives (including WeChat forwarded `.zip` / chat history archives),
/// media, structured documents, web URLs, and rich/plain text while preserving strict sandbox,
/// symlink, regular-file (`S_IFREG`), and memory/size-cap invariants.
nonisolated enum SharePayloadExtractor {
    private static let logger = Logger(
        subsystem: Bundle.main.bundleIdentifier ?? "com.ghsaimo.antigravity.ShareExtension",
        category: "ShareExtension"
    )

    static let imageExtensions: Set<String> = [
        "jpg", "jpeg", "png", "heic", "heif", "gif", "webp", "bmp", "tiff", "tif"
    ]

    enum ProviderResult: Sendable, Equatable {
        case none
        case file(ShareExtensionHandoff.FileEntry)
        case text(text: String?, url: String?)
    }

    struct DiagnosticReport: Codable, Sendable, Equatable {
        let timestamp: Date
        let appVersion: String?
        let buildVersion: String?
        let itemCount: Int
        let attachmentCount: Int
        let events: [String]
    }

    /// Thread-safe redacted diagnostic recorder (never stores filenames, full paths, URLs, or content).
    final class DiagnosticRecorder: Sendable {
        private let state = OSAllocatedUnfairLock(initialState: [String]())
        private let maxEvents = 128

        init() {}

        func record(_ event: String) {
            let clean = String(event.prefix(180))
            state.withLock { events in
                if events.count < maxEvents {
                    events.append(clean)
                }
            }
        }

        var events: [String] {
            state.withLock { $0 }
        }
    }

    struct ExtractionConfig: Sendable {
        let maxCopyBytes: Int64
        let forbiddenSymlinkPrefixes: [String]

        init(
            maxCopyBytes: Int64 = ShareExtensionHandoff.effectiveMaxCopyBytes,
            forbiddenSymlinkPrefixes: [String]? = nil
        ) {
            self.maxCopyBytes = maxCopyBytes
            self.forbiddenSymlinkPrefixes = forbiddenSymlinkPrefixes ?? SharePayloadExtractor.defaultForbiddenSymlinkPrefixes()
        }
    }

    typealias ImageFallbackHandler = @Sendable (NSItemProvider, URL, Int) async -> ShareExtensionHandoff.FileEntry?
    typealias RTFLoaderHandler = @Sendable (Data) async -> String?

    // MARK: - Diagnostic Persistence

    static func writeDiagnosticReport(
        to url: URL,
        itemCount: Int,
        attachmentCount: Int,
        recorder: DiagnosticRecorder
    ) {
        let report = DiagnosticReport(
            timestamp: Date(),
            appVersion: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String,
            buildVersion: Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String,
            itemCount: itemCount,
            attachmentCount: attachmentCount,
            events: recorder.events
        )
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        guard let data = try? encoder.encode(report) else { return }
        try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        _ = writeAtomicProtected(data, to: url)
    }

    static func clearDiagnosticReport(at url: URL) {
        try? FileManager.default.removeItem(at: url)
    }

    // MARK: - Provider Extraction

    static func extractProvider(
        _ provider: NSItemProvider,
        filesDir: URL,
        fileIndex: inout Int,
        canAddFile: Bool,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil,
        imageFallback: ImageFallbackHandler? = nil,
        rtfLoader: RTFLoaderHandler? = nil
    ) async -> ProviderResult {
        let registeredTypes = provider.registeredTypeIdentifiers
        let suggestedExt = (provider.suggestedName as NSString?)?.pathExtension.lowercased() ?? ""
        let canLoadObjURL = provider.canLoadObject(ofClass: URL.self)
        let hasFileURL = provider.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier)
        let hasURL = provider.hasItemConformingToTypeIdentifier(UTType.url.identifier)
        let hasData = provider.hasItemConformingToTypeIdentifier(UTType.data.identifier)
        let hasItem = provider.hasItemConformingToTypeIdentifier(UTType.item.identifier)
        let hasArchive = hasArchiveType(in: provider)
        diagnostics?.record("provider types=[\(registeredTypes.joined(separator: ","))] ext=\(suggestedExt) flags=objU:\(canLoadObjURL ? 1 : 0),fU:\(hasFileURL ? 1 : 0),u:\(hasURL ? 1 : 0),d:\(hasData ? 1 : 0),i:\(hasItem ? 1 : 0),a:\(hasArchive ? 1 : 0)")

        var triedBinaryTypes = Set<String>()

        // 1. Video / Movie (stream file-to-file to avoid memory spikes)
        if provider.hasItemConformingToTypeIdentifier(UTType.movie.identifier) {
            guard canAddFile else { return .none }
            let typeId = preferredConcreteType(in: provider, conformingTo: .movie) ?? UTType.movie.identifier
            if let entry = await copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "video",
                defaultExt: "mp4",
                isImage: false,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 2. Audio / Voice Memos (stream file-to-file)
        if provider.hasItemConformingToTypeIdentifier(UTType.audio.identifier) {
            guard canAddFile else { return .none }
            let typeId = preferredConcreteType(in: provider, conformingTo: .audio) ?? UTType.audio.identifier
            if let entry = await copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "audio",
                defaultExt: "m4a",
                isImage: false,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 3. Image (Photos multi-select, screenshots, web/app images)
        if provider.hasItemConformingToTypeIdentifier(UTType.image.identifier) {
            guard canAddFile else { return .none }
            let typeId = preferredConcreteType(in: provider, conformingTo: .image) ?? UTType.image.identifier
            if let entry = await copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "image",
                defaultExt: "jpg",
                isImage: true,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
            if let imageFallback,
               let entry = await imageFallback(provider, filesDir, fileIndex) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 4. Local file URL (Files, Mail, WeChat "用其他应用打开", etc.)
        var failedLocalFileURL: URL?
        if provider.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) {
            guard canAddFile else { return .none }
            var bestLocalURL: URL?
            let itemOutcome = await loadURLItemOutcome(
                provider: provider,
                typeIdentifier: UTType.fileURL.identifier,
                expectsFileURL: true,
                diagnostics: diagnostics
            )
            var shouldTryLoadObject = false
            switch itemOutcome {
            case .url(let itemURL, let wasDirectURLObject):
                diagnostics?.record("step4.itemURL direct=\(wasDirectURLObject) ext=\(itemURL.pathExtension.lowercased())")
                bestLocalURL = itemURL
                if let entry = copyLocalFileURL(
                    itemURL,
                    suggestedName: provider.suggestedName,
                    destDir: filesDir,
                    index: fileIndex,
                    config: config,
                    diagnostics: diagnostics
                ) {
                    fileIndex += 1
                    return .file(entry)
                }
                failedLocalFileURL = itemURL
                // Only fall back to `loadObject(ofClass: NSURL.self)` when `loadItem` returned
                // serialized URL text/data (`!wasDirectURLObject`), which may lack a security-scoped
                // sandbox extension on iOS. Never call `loadObject` when `loadItem` already gave a
                // direct `NSURL` (e.g. an ephemeral `registerFileRepresentation` temp file holding
                // raw binary bytes, where Foundation on macOS 26 / iOS 26 crashes with
                // `-[NSURL isFileReferenceURL]: object was not initialized`).
                shouldTryLoadObject = !wasDirectURLObject
            case .plistArchiveData:
                diagnostics?.record("step4.itemURL=bplist")
                shouldTryLoadObject = true
            case .nonURLBinaryData:
                diagnostics?.record("step4.itemURL=binary_data")
                shouldTryLoadObject = false
            case .none:
                diagnostics?.record("step4.itemURL=nil")
                shouldTryLoadObject = false
            }

            if shouldTryLoadObject,
               let objURL = await loadURLViaLoadObject(
                   provider: provider,
                   expectsFileURL: true,
                   diagnostics: diagnostics
               ) {
                diagnostics?.record("step4.objURL isFile=\(objURL.isFileURL) ext=\(objURL.pathExtension.lowercased())")
                if bestLocalURL == nil { bestLocalURL = objURL }
                // Retry copyLocalFileURL because `loadObject(ofClass: NSURL.self)` may carry a
                // security-scoped sandbox extension that a Data-decoded `itemURL` lacked.
                if let entry = copyLocalFileURL(
                    objURL,
                    suggestedName: provider.suggestedName,
                    destDir: filesDir,
                    index: fileIndex,
                    config: config,
                    diagnostics: diagnostics
                ) {
                    fileIndex += 1
                    return .file(entry)
                }
                if failedLocalFileURL == nil { failedLocalFileURL = objURL }
            } else if shouldTryLoadObject {
                diagnostics?.record("step4.objURL=nil")
            }

            let fallbackName: String? = {
                if let name = provider.suggestedName, !name.isEmpty { return name }
                if let bestLocalURL, bestLocalURL.isFileURL, !bestLocalURL.lastPathComponent.isEmpty {
                    return bestLocalURL.lastPathComponent
                }
                return nil
            }()
            let localExt = (bestLocalURL?.isFileURL == true ? bestLocalURL?.pathExtension : nil) ?? ""

            let candidates = candidateBinaryTypeIdentifiers(
                from: registeredTypes,
                includeTextTypes: true,
                includeFileURLFallback: true,
                conformsToData: provider.hasItemConformingToTypeIdentifier(UTType.data.identifier),
                conformsToItem: provider.hasItemConformingToTypeIdentifier(UTType.item.identifier)
            )
            diagnostics?.record("step4.candidates=[\(candidates.joined(separator: ","))]")
            if let entry = await extractFromCandidateTypes(
                candidates,
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "file",
                fallbackName: fallbackName,
                fallbackExt: localExt,
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
            logger.warning("fileURL extraction fell through; types=\(registeredTypes.joined(separator: ","), privacy: .public)")
            diagnostics?.record("step4.fell_through")
        }

        // 5a. Archives without fileURL (WeChat forwarded .zip / chat history archives, tar/gz, etc.)
        // Handled BEFORE Step 6 (url) and Step 7 (plainText) so a zip attachment carrying an extra
        // plain-text title/filename is never misclassified as plain text.
        if hasArchiveType(in: provider) {
            guard canAddFile else { return .none }
            let archiveCandidates = archiveTypeIdentifiers(in: provider)
            if let entry = await extractFromCandidateTypes(
                archiveCandidates,
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "archive",
                fallbackName: provider.suggestedName,
                fallbackExt: "zip",
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
            diagnostics?.record("step5a.archive_fell_through")
        }

        // 5b. Structured document streams without fileURL (PDF, vCard, Calendar ICS)
        if provider.hasItemConformingToTypeIdentifier(UTType.pdf.identifier) {
            guard canAddFile else { return .none }
            if let entry = await extractFromCandidateTypes(
                [UTType.pdf.identifier],
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "document",
                fallbackName: provider.suggestedName,
                fallbackExt: "pdf",
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.vCard.identifier) {
            guard canAddFile else { return .none }
            if let entry = await extractFromCandidateTypes(
                [UTType.vCard.identifier],
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "contact",
                fallbackName: provider.suggestedName,
                fallbackExt: "vcf",
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        let icsIdentifier = "com.apple.ical.ics"
        if provider.hasItemConformingToTypeIdentifier(icsIdentifier) {
            guard canAddFile else { return .none }
            if let entry = await extractFromCandidateTypes(
                [icsIdentifier],
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "event",
                fallbackName: provider.suggestedName,
                fallbackExt: "ics",
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        // 6. Web URL (TestFlight feedback links, Safari URLs, app links) or file:// URL without public.file-url
        if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
            if let loadedURL = await loadURL(
                provider: provider,
                typeIdentifier: UTType.url.identifier,
                diagnostics: diagnostics
            ) {
                if loadedURL.isFileURL {
                    guard canAddFile else { return .none }
                    if loadedURL.standardizedFileURL != failedLocalFileURL?.standardizedFileURL,
                       let entry = copyLocalFileURL(
                           loadedURL,
                           suggestedName: provider.suggestedName,
                           destDir: filesDir,
                           index: fileIndex,
                           config: config,
                           diagnostics: diagnostics
                       ) {
                        fileIndex += 1
                        return .file(entry)
                    }
                    let fallbackName: String? = {
                        if let name = provider.suggestedName, !name.isEmpty { return name }
                        return loadedURL.lastPathComponent.isEmpty ? nil : loadedURL.lastPathComponent
                    }()
                    let candidates = candidateBinaryTypeIdentifiers(
                        from: registeredTypes,
                        includeTextTypes: true,
                        includeFileURLFallback: false,
                        conformsToData: provider.hasItemConformingToTypeIdentifier(UTType.data.identifier),
                        conformsToItem: provider.hasItemConformingToTypeIdentifier(UTType.item.identifier)
                    )
                    if let entry = await extractFromCandidateTypes(
                        candidates,
                        provider: provider,
                        filesDir: filesDir,
                        index: fileIndex,
                        defaultStem: "file",
                        fallbackName: fallbackName,
                        fallbackExt: loadedURL.pathExtension,
                        failedSourceURL: loadedURL,
                        triedTypes: &triedBinaryTypes,
                        config: config,
                        diagnostics: diagnostics
                    ) {
                        fileIndex += 1
                        return .file(entry)
                    }
                } else {
                    let urlString = loadedURL.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
                    var extraText: String? = nil
                    if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier),
                       let plain = await loadPlainText(provider: provider),
                       !plain.isEmpty {
                        if plain.contains(urlString) {
                            return .text(text: plain, url: nil)
                        } else if plain != urlString {
                            extraText = plain
                        }
                    }
                    return .text(text: extraText, url: urlString.isEmpty ? nil : urlString)
                }
            }
        }

        // 7. Plain text / Source code / Rich text
        if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier) {
            if let plain = await loadPlainText(provider: provider), !plain.isEmpty {
                return .text(text: plain, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.rtf.identifier) {
            if let text = await loadRichTextAsPlain(provider: provider, type: .rtf, rtfLoader: rtfLoader), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.html.identifier) {
            if let text = await loadRichTextAsPlain(provider: provider, type: .html, rtfLoader: rtfLoader), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.text.identifier) {
            if let text = await loadTextFallback(provider: provider), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        // 8. Generic / custom binary file fallback (Office docs, archives, third-party UTIs, public.item, etc.)
        if canAddFile {
            let fallbackCandidates = candidateBinaryTypeIdentifiers(
                from: registeredTypes,
                includeTextTypes: false,
                includeFileURLFallback: false,
                conformsToData: provider.hasItemConformingToTypeIdentifier(UTType.data.identifier),
                conformsToItem: provider.hasItemConformingToTypeIdentifier(UTType.item.identifier)
            )
            if let entry = await extractFromCandidateTypes(
                fallbackCandidates,
                provider: provider,
                filesDir: filesDir,
                index: fileIndex,
                defaultStem: "attachment",
                fallbackName: provider.suggestedName,
                fallbackExt: "",
                failedSourceURL: failedLocalFileURL,
                triedTypes: &triedBinaryTypes,
                config: config,
                diagnostics: diagnostics
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        logger.warning("extractProvider returned .none; types=\(registeredTypes.joined(separator: ","), privacy: .public)")
        diagnostics?.record("extractProvider=none")
        return .none
    }

    // MARK: - Candidate Type Prioritization

    static func isArchiveTypeIdentifier(_ identifier: String) -> Bool {
        if identifier == "com.pkware.zip-archive"
            || identifier == "public.zip-archive"
            || identifier == UTType.archive.identifier {
            return true
        }
        guard let ut = UTType(identifier) else { return false }
        return ut.conforms(to: .archive) || ut.conforms(to: .zip)
    }

    static func hasArchiveType(in provider: NSItemProvider) -> Bool {
        if provider.hasItemConformingToTypeIdentifier(UTType.archive.identifier)
            || provider.hasItemConformingToTypeIdentifier(UTType.zip.identifier)
            || provider.hasItemConformingToTypeIdentifier("com.pkware.zip-archive") {
            return true
        }
        return provider.registeredTypeIdentifiers.contains(where: isArchiveTypeIdentifier)
    }

    static func archiveTypeIdentifiers(in provider: NSItemProvider) -> [String] {
        var result: [String] = []
        var seen = Set<String>()
        func appendUnique(_ id: String) {
            if seen.insert(id).inserted { result.append(id) }
        }
        for id in provider.registeredTypeIdentifiers where isArchiveTypeIdentifier(id) {
            appendUnique(id)
        }
        if provider.hasItemConformingToTypeIdentifier(UTType.zip.identifier) {
            appendUnique(UTType.zip.identifier)
        }
        if provider.hasItemConformingToTypeIdentifier("com.pkware.zip-archive") {
            appendUnique("com.pkware.zip-archive")
        }
        if provider.hasItemConformingToTypeIdentifier(UTType.archive.identifier) {
            appendUnique(UTType.archive.identifier)
        }
        return result
    }

    static func preferredExtension(forTypeIdentifier identifier: String) -> String {
        if identifier == "com.pkware.zip-archive" || identifier == "public.zip-archive" {
            return "zip"
        }
        if identifier == "org.gnu.gnu-zip-archive" {
            return "gz"
        }
        if identifier == "public.tar-archive" {
            return "tar"
        }
        if identifier == "com.apple.ical.ics" {
            return "ics"
        }
        if let ut = UTType(identifier) {
            if let ext = ut.preferredFilenameExtension, !ext.isEmpty {
                return ext
            }
            if ut.conforms(to: .zip) {
                return "zip"
            }
            if ut.conforms(to: .gzip) {
                return "gz"
            }
        }
        return ""
    }

    /// Ranks registered/conforming type identifiers for binary file extraction so archives and
    /// concrete binary formats are always attempted before generic `public.data`, text metadata,
    /// or URL reference types.
    static func candidateBinaryTypeIdentifiers(
        from registeredTypes: [String],
        includeTextTypes: Bool,
        includeFileURLFallback: Bool,
        conformsToData: Bool,
        conformsToItem: Bool
    ) -> [String] {
        var tier1Archives: [String] = []
        var tier2BinaryData: [String] = []
        var tier3CustomOrOther: [String] = []
        var tier4TextFiles: [String] = []
        var tier5Generic: [String] = []

        for id in registeredTypes {
            if id == UTType.data.identifier || id == UTType.item.identifier || id == UTType.content.identifier {
                continue
            }
            if id == UTType.fileURL.identifier || id == UTType.url.identifier {
                continue
            }
            if isArchiveTypeIdentifier(id) {
                tier1Archives.append(id)
                continue
            }
            if let ut = UTType(id) {
                if ut == .fileURL || ut == .url {
                    continue
                }
                if ut.conforms(to: .text) {
                    if includeTextTypes {
                        tier4TextFiles.append(id)
                    }
                    continue
                }
                if ut.conforms(to: .data) {
                    tier2BinaryData.append(id)
                } else {
                    tier3CustomOrOther.append(id)
                }
            } else {
                // Unknown / third-party custom UTI (e.g. WeChat custom identifier)
                tier3CustomOrOther.append(id)
            }
        }

        if conformsToData || registeredTypes.contains(UTType.data.identifier) {
            tier5Generic.append(UTType.data.identifier)
        }
        if conformsToItem || registeredTypes.contains(UTType.item.identifier) {
            tier5Generic.append(UTType.item.identifier)
        }
        if includeFileURLFallback && registeredTypes.contains(UTType.fileURL.identifier) {
            tier5Generic.append(UTType.fileURL.identifier)
        }

        var ordered: [String] = []
        var seen = Set<String>()
        for list in [tier1Archives, tier2BinaryData, tier3CustomOrOther, tier4TextFiles, tier5Generic] {
            for id in list where seen.insert(id).inserted {
                ordered.append(id)
            }
        }
        return ordered
    }

    static func preferredConcreteType(
        in provider: NSItemProvider,
        conformingTo base: UTType
    ) -> String? {
        for identifier in provider.registeredTypeIdentifiers {
            guard identifier != base.identifier,
                  identifier != UTType.item.identifier,
                  identifier != UTType.data.identifier,
                  let ut = UTType(identifier),
                  ut.conforms(to: base) else {
                continue
            }
            if base == .data && (ut == .fileURL || ut == .url) {
                continue
            }
            return identifier
        }
        return nil
    }

    // MARK: - Multi-Candidate 4-Stage File Extraction

    private static func shouldGuardAgainstURLStub(typeIdentifier: String) -> Bool {
        typeIdentifier == UTType.fileURL.identifier
            || typeIdentifier == UTType.url.identifier
            || typeIdentifier == UTType.data.identifier
            || typeIdentifier == UTType.item.identifier
            || isArchiveTypeIdentifier(typeIdentifier)
    }

    /// Detects a small single-line `"file:///..."` URL-text stub produced when `NSItemProvider`
    /// serializes a `public.file-url` reference as raw UTF-8 bytes instead of the file's contents.
    static func parseFileURLStub(from data: Data) -> URL? {
        guard !data.isEmpty, data.count <= 4096 else { return nil }
        guard let raw = String(data: data, encoding: .utf8) else { return nil }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              !trimmed.contains("\n"),
              !trimmed.contains("\r"),
              trimmed.lowercased().hasPrefix("file://"),
              let url = URL(string: trimmed),
              url.isFileURL else {
            return nil
        }
        return url
    }

    private static func extractFromCandidateTypes(
        _ candidates: [String],
        provider: NSItemProvider,
        filesDir: URL,
        index: Int,
        defaultStem: String,
        fallbackName: String?,
        fallbackExt: String,
        failedSourceURL: URL?,
        triedTypes: inout Set<String>,
        config: ExtractionConfig,
        diagnostics: DiagnosticRecorder?
    ) async -> ShareExtensionHandoff.FileEntry? {
        for typeId in candidates {
            guard triedTypes.insert(typeId).inserted else { continue }
            let typeExt = preferredExtension(forTypeIdentifier: typeId)
            let resolvedExt = !typeExt.isEmpty ? typeExt : fallbackExt
            let guardStub = shouldGuardAgainstURLStub(typeIdentifier: typeId)

            if let entry = await copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: index,
                defaultStem: defaultStem,
                defaultExt: resolvedExt,
                isImage: false,
                fallbackName: fallbackName,
                guardAgainstURLStub: guardStub,
                failedSourceURL: failedSourceURL,
                config: config,
                diagnostics: diagnostics
            ) {
                return entry
            }

            if let entry = await copyInPlaceOrDataFallback(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: index,
                defaultStem: defaultStem,
                defaultExt: resolvedExt,
                isImage: false,
                fallbackName: fallbackName,
                guardAgainstURLStub: guardStub,
                failedSourceURL: failedSourceURL,
                config: config,
                diagnostics: diagnostics
            ) {
                return entry
            }

            // Stage 4: Legacy `loadItem` fallback for concrete file UTIs (e.g. ObjC providers
            // returning NSURL or NSData only via `loadItem(forTypeIdentifier:)`).
            if typeId != UTType.fileURL.identifier && typeId != UTType.url.identifier,
               let entry = await copyLoadItemFallback(
                   provider: provider,
                   typeIdentifier: typeId,
                   destDir: filesDir,
                   index: index,
                   defaultStem: defaultStem,
                   defaultExt: resolvedExt,
                   isImage: false,
                   fallbackName: fallbackName,
                   guardAgainstURLStub: guardStub,
                   failedSourceURL: failedSourceURL,
                   config: config,
                   diagnostics: diagnostics
               ) {
                return entry
            }
        }
        return nil
    }

    // MARK: - Filename & Path Helpers

    static func sanitizeFileName(
        _ raw: String?,
        defaultStem: String,
        fallbackExtension: String
    ) -> String {
        let cleaned = (raw ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .filter { !$0.isNewline && $0 != "\0" }

        var name = (cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.allSatisfy({ $0 == "." }))
            ? defaultStem
            : cleaned

        let cleanExt = fallbackExtension
            .trimmingCharacters(in: CharacterSet(charactersIn: ". \t\r\n"))
            .replacingOccurrences(of: "/", with: "")
            .replacingOccurrences(of: "\\", with: "")
            .filter { $0 != "\0" }

        let existingExt = (name as NSString).pathExtension
        if existingExt.isEmpty && !cleanExt.isEmpty {
            name += ".\(cleanExt)"
        }

        // Enforce both character cap (100) and UTF-8 byte cap (220 bytes) so `"\(index)-\(name)"`
        // stays safely below POSIX 255-byte NAME_MAX even for long CJK/emoji filenames.
        let maxChars = 100
        let maxUTF8Bytes = 220
        if name.count > maxChars || name.utf8.count > maxUTF8Bytes {
            let ext = (name as NSString).pathExtension
            let stem = (name as NSString).deletingPathExtension
            let extSuffix = ext.isEmpty ? "" : ".\(ext)"
            let maxStemChars = max(1, maxChars - extSuffix.count)
            let maxStemBytes = max(1, maxUTF8Bytes - extSuffix.utf8.count)

            var truncatedStem = ""
            var charCount = 0
            var byteCount = 0
            for ch in stem {
                let chBytes = ch.utf8.count
                if charCount + 1 > maxStemChars || byteCount + chBytes > maxStemBytes {
                    break
                }
                truncatedStem.append(ch)
                charCount += 1
                byteCount += chBytes
            }
            if truncatedStem.isEmpty || truncatedStem == "." || truncatedStem == ".." || truncatedStem.allSatisfy({ $0 == "." }) {
                truncatedStem = defaultStem
            }
            name = extSuffix.isEmpty ? truncatedStem : "\(truncatedStem)\(extSuffix)"
        }

        if name == "." || name == ".." || name.allSatisfy({ $0 == "." }) {
            name = cleanExt.isEmpty ? defaultStem : "\(defaultStem).\(cleanExt)"
        }
        return name
    }

    static func isImageFileName(_ name: String, forced: Bool) -> Bool {
        let ext = (name as NSString).pathExtension.lowercased()
        if !ext.isEmpty {
            return imageExtensions.contains(ext)
        }
        return forced
    }

    static func defaultForbiddenSymlinkPrefixes() -> [String] {
        let fm = FileManager.default
        var forbiddenPrefixes: [String] = [
            "/etc",
            "/private/etc",
            "/System",
            "/usr",
            "/bin",
            "/sbin",
            "/dev",
            "/var/db",
            "/private/var/db",
        ]
        if let appGroupURL = fm.containerURL(forSecurityApplicationGroupIdentifier: ShareExtensionHandoff.appGroupID) {
            forbiddenPrefixes.append(ShareExtensionHandoff.canonicalPath(appGroupURL, resolveSymlinks: true))
        }
        let extHome = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true)
        forbiddenPrefixes.append(ShareExtensionHandoff.canonicalPath(extHome.appendingPathComponent("Library", isDirectory: true), resolveSymlinks: true))
        forbiddenPrefixes.append(ShareExtensionHandoff.canonicalPath(extHome.appendingPathComponent("Documents", isDirectory: true), resolveSymlinks: true))
        return forbiddenPrefixes
    }

    /// Verifies that a symlink's resolved target does not point into our own App Group container,
    /// the extension's persistent storage (`Library`/`Documents`), or sensitive system directories.
    /// Legitimate cross-app share staging symlinks (e.g. WeChat or iOS ShareSheet temp staging)
    /// point outside these paths and are safe to dereference into a newly created regular file.
    static func isSafeSymlinkTarget(
        _ resolvedURL: URL,
        forbiddenPrefixes: [String] = defaultForbiddenSymlinkPrefixes()
    ) -> Bool {
        let resolvedPath = ShareExtensionHandoff.canonicalPath(resolvedURL, resolveSymlinks: true)
        for rawPrefix in forbiddenPrefixes {
            let normalized = ShareExtensionHandoff.normalizeDarwinPrivatePrefix(rawPrefix)
            let prefix = normalized.hasSuffix("/") ? String(normalized.dropLast()) : normalized
            if resolvedPath == prefix || resolvedPath.hasPrefix(prefix + "/") {
                return false
            }
        }
        return true
    }

    // MARK: - Secure File Streaming & Persistence

    private static func applyFileProtection(atPath path: String) {
        #if os(iOS)
        try? FileManager.default.setAttributes(
            [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
            ofItemAtPath: path
        )
        #endif
    }

    private static func writeAtomicProtected(_ data: Data, to url: URL) -> Bool {
        do {
            #if os(iOS)
            try data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            #else
            try data.write(to: url, options: [.atomic])
            #endif
            return true
        } catch {
            try? FileManager.default.removeItem(at: url)
            return false
        }
    }

    private static func writeDataAsFileEntry(
        _ data: Data,
        destDir: URL,
        index: Int,
        displayName: String,
        isImage: Bool,
        guardAgainstURLStub: Bool,
        failedSourceURL: URL?,
        suggestedName: String?,
        config: ExtractionConfig,
        diagnostics: DiagnosticRecorder?
    ) -> ShareExtensionHandoff.FileEntry? {
        guard !data.isEmpty else { return nil }

        if guardAgainstURLStub, let stubURL = parseFileURLStub(from: data) {
            diagnostics?.record("stub_data_rejected")
            if stubURL.standardizedFileURL != failedSourceURL?.standardizedFileURL {
                return copyLocalFileURL(
                    stubURL,
                    suggestedName: suggestedName,
                    destDir: destDir,
                    index: index,
                    config: config,
                    diagnostics: diagnostics
                )
            }
            return nil
        }

        let byteCount = Int64(data.count)
        if byteCount > config.maxCopyBytes {
            return ShareExtensionHandoff.FileEntry(
                storedName: "",
                originalName: displayName,
                isImage: isImage,
                oversizedBytes: byteCount
            )
        }
        let storedName = "\(index)-\(displayName)"
        let targetURL = destDir.appendingPathComponent(storedName)
        guard ShareExtensionHandoff.isPathContained(targetURL, inside: destDir, resolveSymlinks: false) else {
            diagnostics?.record("write_data_containment_failed")
            return nil
        }
        guard writeAtomicProtected(data, to: targetURL) else {
            diagnostics?.record("write_data_failed")
            return nil
        }
        return ShareExtensionHandoff.FileEntry(
            storedName: storedName,
            originalName: displayName,
            isImage: isImage
        )
    }

    /// Streams bytes from a validated regular file (dereferencing safe host-staged symlinks) into a
    /// brand-new regular file at `destDir/<index>-<displayName>`.
    ///
    /// - Never creates a symlink in the App Group handoff directory (`O_CREAT | O_NOFOLLOW`).
    /// - Validates `S_IFREG` on the opened file descriptor (`fstat`) to avoid TOCTOU races and reject directories/FIFOs.
    /// - Enforces `config.maxCopyBytes` with constant ~256 KB RAM usage.
    static func streamCopyValidatedRegularFile(
        from sourceURL: URL,
        destDir: URL,
        index: Int,
        displayName: String,
        isImage: Bool,
        guardAgainstURLStub: Bool = false,
        failedSourceURL: URL? = nil,
        suggestedName: String? = nil,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil
    ) -> ShareExtensionHandoff.FileEntry? {
        let fm = FileManager.default
        let storedName = "\(index)-\(displayName)"
        let targetURL = destDir.appendingPathComponent(storedName)
        guard ShareExtensionHandoff.isPathContained(targetURL, inside: destDir, resolveSymlinks: false) else {
            diagnostics?.record("stream.containment_failed")
            return nil
        }

        // Always validate the resolved source path before opening — guards direct reads of forbidden
        // files (e.g., App Group credentials or /etc) and parent-directory symlink traversal, not just
        // final-component symlinks.
        let resolvedSource = sourceURL.resolvingSymlinksInPath().standardizedFileURL
        guard isSafeSymlinkTarget(resolvedSource, forbiddenPrefixes: config.forbiddenSymlinkPrefixes) else {
            logger.warning("Blocked unsafe source path in ShareExtension")
            diagnostics?.record("stream.blocked_source")
            return nil
        }

        let lstatAttrs = try? fm.attributesOfItem(atPath: sourceURL.path)
        let readFD: Int32
        if let fileType = lstatAttrs?[.type] as? FileAttributeType {
            if fileType == .typeSymbolicLink {
                let fd = open(sourceURL.path, O_RDONLY)
                readFD = fd >= 0 ? fd : open(resolvedSource.path, O_RDONLY)
            } else if fileType != .typeRegular {
                logger.warning("Rejected non-regular shared item type=\(fileType.rawValue, privacy: .public)")
                diagnostics?.record("stream.non_regular(\(fileType.rawValue))")
                return nil
            } else {
                readFD = open(sourceURL.path, O_RDONLY | O_NOFOLLOW)
            }
        } else {
            // `lstat` can fail on some coordinated/security-scoped paths before open().
            readFD = open(sourceURL.path, O_RDONLY)
        }
        guard readFD >= 0 else {
            let err = errno
            logger.warning("open(read) failed in ShareExtension errno=\(err, privacy: .public)")
            diagnostics?.record("stream.open_read_err=\(err)")
            return nil
        }
        defer { close(readFD) }

        // Post-open verification on the actual opened file descriptor eliminates TOCTOU symlink swaps
        // and any intermediate directory symlink resolution discrepancies.
        var realPathBuf = [CChar](repeating: 0, count: Int(MAXPATHLEN))
        guard fcntl(readFD, F_GETPATH, &realPathBuf) == 0 else {
            diagnostics?.record("stream.getpath_err=\(errno)")
            return nil
        }
        let openedRealPath = String(cString: realPathBuf)
        guard isSafeSymlinkTarget(URL(fileURLWithPath: openedRealPath), forbiddenPrefixes: config.forbiddenSymlinkPrefixes) else {
            logger.warning("Blocked unsafe opened descriptor path in ShareExtension")
            diagnostics?.record("stream.blocked_fd_path")
            return nil
        }

        var st = stat()
        guard fstat(readFD, &st) == 0 else {
            diagnostics?.record("stream.fstat_err=\(errno)")
            return nil
        }
        guard (st.st_mode & S_IFMT) == S_IFREG else {
            logger.warning("fstat rejected non-regular fd mode=\(st.st_mode, privacy: .public)")
            diagnostics?.record("stream.fstat_non_reg=\(st.st_mode & S_IFMT)")
            return nil
        }
        let reportedSize = Int64(st.st_size)
        if reportedSize > config.maxCopyBytes {
            return ShareExtensionHandoff.FileEntry(
                storedName: "",
                originalName: displayName,
                isImage: isImage,
                oversizedBytes: reportedSize
            )
        }

        try? fm.removeItem(at: targetURL)
        let writeFD = open(targetURL.path, O_WRONLY | O_CREAT | O_TRUNC | O_NOFOLLOW, mode_t(0o600))
        guard writeFD >= 0 else {
            let err = errno
            logger.warning("open(write) failed in ShareExtension errno=\(err, privacy: .public)")
            diagnostics?.record("stream.open_write_err=\(err)")
            return nil
        }

        let chunkSize = 256 * 1024
        let buffer = UnsafeMutablePointer<UInt8>.allocate(capacity: chunkSize)
        defer { buffer.deallocate() }

        var totalWritten: Int64 = 0
        var oversized = false
        var ioFailed = false
        var stubPeek = Data()

        readLoop: while true {
            let n = read(readFD, buffer, chunkSize)
            if n == 0 {
                break
            }
            if n < 0 {
                if errno == EINTR { continue }
                ioFailed = true
                diagnostics?.record("stream.read_err=\(errno)")
                break
            }
            if guardAgainstURLStub && totalWritten < 4097 {
                let remaining = max(0, 4097 - stubPeek.count)
                if remaining > 0 {
                    stubPeek.append(buffer, count: min(n, remaining))
                }
            }
            totalWritten += Int64(n)
            if totalWritten > config.maxCopyBytes {
                oversized = true
                break
            }
            var offset = 0
            while offset < n {
                let w = write(writeFD, buffer.advanced(by: offset), n - offset)
                if w < 0 {
                    if errno == EINTR { continue }
                    ioFailed = true
                    diagnostics?.record("stream.write_err=\(errno)")
                    break readLoop
                }
                offset += w
            }
        }

        close(writeFD)

        if oversized {
            try? fm.removeItem(at: targetURL)
            return ShareExtensionHandoff.FileEntry(
                storedName: "",
                originalName: displayName,
                isImage: isImage,
                oversizedBytes: max(reportedSize, totalWritten)
            )
        }
        guard !ioFailed, totalWritten > 0 else {
            if !ioFailed && totalWritten == 0 {
                diagnostics?.record("stream.empty_file")
            }
            try? fm.removeItem(at: targetURL)
            return nil
        }

        if guardAgainstURLStub, totalWritten <= 4096, let stubURL = parseFileURLStub(from: stubPeek) {
            try? fm.removeItem(at: targetURL)
            diagnostics?.record("stream.stub_file_rejected")
            if stubURL.standardizedFileURL != failedSourceURL?.standardizedFileURL
                && stubURL.standardizedFileURL != sourceURL.standardizedFileURL {
                return copyLocalFileURL(
                    stubURL,
                    suggestedName: suggestedName,
                    destDir: destDir,
                    index: index,
                    config: config,
                    diagnostics: diagnostics
                )
            }
            return nil
        }

        applyFileProtection(atPath: targetURL.path)
        return ShareExtensionHandoff.FileEntry(
            storedName: storedName,
            originalName: displayName,
            isImage: isImage
        )
    }

    static func copyLocalFileURL(
        _ sourceURL: URL,
        suggestedName: String?,
        destDir: URL,
        index: Int,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil
    ) -> ShareExtensionHandoff.FileEntry? {
        let scoped = sourceURL.startAccessingSecurityScopedResource()
        defer { if scoped { sourceURL.stopAccessingSecurityScopedResource() } }

        let rawName = sourceURL.lastPathComponent.isEmpty ? suggestedName : sourceURL.lastPathComponent
        let fallbackExt = sourceURL.pathExtension
        let displayName = sanitizeFileName(rawName, defaultStem: "file", fallbackExtension: fallbackExt)
        let isImage = isImageFileName(displayName, forced: false)

        var coordinationError: NSError?
        var coordinatedEntry: ShareExtensionHandoff.FileEntry?
        NSFileCoordinator().coordinate(readingItemAt: sourceURL, options: [], error: &coordinationError) { readURL in
            let readScoped = (readURL != sourceURL) ? readURL.startAccessingSecurityScopedResource() : false
            defer { if readScoped { readURL.stopAccessingSecurityScopedResource() } }
            coordinatedEntry = streamCopyValidatedRegularFile(
                from: readURL,
                destDir: destDir,
                index: index,
                displayName: displayName,
                isImage: isImage,
                config: config,
                diagnostics: diagnostics
            )
        }
        if let coordinatedEntry {
            return coordinatedEntry
        }
        if let coordinationError {
            logger.warning("NSFileCoordinator failed domain=\(coordinationError.domain, privacy: .public) code=\(coordinationError.code, privacy: .public); trying direct read")
            diagnostics?.record("coord_err=\(coordinationError.domain):\(coordinationError.code)")
        }
        return streamCopyValidatedRegularFile(
            from: sourceURL,
            destDir: destDir,
            index: index,
            displayName: displayName,
            isImage: isImage,
            config: config,
            diagnostics: diagnostics
        )
    }

    static func copyFileRepresentation(
        provider: NSItemProvider,
        typeIdentifier: String,
        destDir: URL,
        index: Int,
        defaultStem: String,
        defaultExt: String,
        isImage: Bool,
        fallbackName: String? = nil,
        guardAgainstURLStub: Bool = false,
        failedSourceURL: URL? = nil,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil
    ) async -> ShareExtensionHandoff.FileEntry? {
        let preferredSuggested = (provider.suggestedName?.isEmpty == false) ? provider.suggestedName : fallbackName
        let inferredExt: String = {
            let fromType = preferredExtension(forTypeIdentifier: typeIdentifier)
            return !fromType.isEmpty ? fromType : defaultExt
        }()

        return await withCheckedContinuation { continuation in
            provider.loadFileRepresentation(forTypeIdentifier: typeIdentifier) { tempURL, error in
                guard let tempURL else {
                    if let error = error as NSError? {
                        logger.warning("loadFileRepresentation failed type=\(typeIdentifier, privacy: .public) domain=\(error.domain, privacy: .public) code=\(error.code, privacy: .public)")
                        diagnostics?.record("fileRep(\(typeIdentifier))_err=\(error.domain):\(error.code)")
                    } else {
                        diagnostics?.record("fileRep(\(typeIdentifier))=nil")
                    }
                    continuation.resume(returning: nil)
                    return
                }
                diagnostics?.record("fileRep(\(typeIdentifier))=url(ext=\(tempURL.pathExtension.lowercased()))")
                let scoped = tempURL.startAccessingSecurityScopedResource()
                defer { if scoped { tempURL.stopAccessingSecurityScopedResource() } }

                let rawName = resolveRawName(preferredSuggested: preferredSuggested, url: tempURL)
                let extToUse = tempURL.pathExtension.isEmpty ? inferredExt : tempURL.pathExtension
                let displayName = sanitizeFileName(rawName, defaultStem: defaultStem, fallbackExtension: extToUse)
                let resolvedIsImage = isImageFileName(displayName, forced: isImage)

                // MUST stream-copy synchronously before returning from loadFileRepresentation,
                // because iOS deletes `tempURL` as soon as this callback finishes.
                let entry = streamCopyValidatedRegularFile(
                    from: tempURL,
                    destDir: destDir,
                    index: index,
                    displayName: displayName,
                    isImage: resolvedIsImage,
                    guardAgainstURLStub: guardAgainstURLStub,
                    failedSourceURL: failedSourceURL,
                    suggestedName: preferredSuggested,
                    config: config,
                    diagnostics: diagnostics
                )
                continuation.resume(returning: entry)
            }
        }
    }

    /// Secondary fallback when `copyLocalFileURL` and `loadFileRepresentation` fail:
    /// tries `loadInPlaceFileRepresentation` first (streaming from disk), then `loadDataRepresentation`.
    static func copyInPlaceOrDataFallback(
        provider: NSItemProvider,
        typeIdentifier: String,
        destDir: URL,
        index: Int,
        defaultStem: String,
        defaultExt: String,
        isImage: Bool,
        fallbackName: String? = nil,
        guardAgainstURLStub: Bool = false,
        failedSourceURL: URL? = nil,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil
    ) async -> ShareExtensionHandoff.FileEntry? {
        let preferredSuggested = (provider.suggestedName?.isEmpty == false) ? provider.suggestedName : fallbackName
        let inferredExt: String = {
            let fromType = preferredExtension(forTypeIdentifier: typeIdentifier)
            return !fromType.isEmpty ? fromType : defaultExt
        }()

        let inPlaceEntry: ShareExtensionHandoff.FileEntry? = await withCheckedContinuation { continuation in
            provider.loadInPlaceFileRepresentation(forTypeIdentifier: typeIdentifier) { url, isInPlace, error in
                guard let url, url.isFileURL else {
                    if let error = error as NSError? {
                        diagnostics?.record("inPlace(\(typeIdentifier))_err=\(error.domain):\(error.code)")
                    } else {
                        diagnostics?.record("inPlace(\(typeIdentifier))=nil")
                    }
                    continuation.resume(returning: nil)
                    return
                }
                diagnostics?.record("inPlace(\(typeIdentifier))=url(inPlace=\(isInPlace),ext=\(url.pathExtension.lowercased()))")
                if isInPlace {
                    let entry = copyLocalFileURL(
                        url,
                        suggestedName: preferredSuggested,
                        destDir: destDir,
                        index: index,
                        config: config,
                        diagnostics: diagnostics
                    )
                    continuation.resume(returning: entry)
                    return
                }
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                let rawName = resolveRawName(preferredSuggested: preferredSuggested, url: url)
                let extToUse = url.pathExtension.isEmpty ? inferredExt : url.pathExtension
                let displayName = sanitizeFileName(rawName, defaultStem: defaultStem, fallbackExtension: extToUse)
                let resolvedIsImage = isImageFileName(displayName, forced: isImage)
                let entry = streamCopyValidatedRegularFile(
                    from: url,
                    destDir: destDir,
                    index: index,
                    displayName: displayName,
                    isImage: resolvedIsImage,
                    guardAgainstURLStub: guardAgainstURLStub,
                    failedSourceURL: failedSourceURL,
                    suggestedName: preferredSuggested,
                    config: config,
                    diagnostics: diagnostics
                )
                continuation.resume(returning: entry)
            }
        }
        if let inPlaceEntry {
            return inPlaceEntry
        }

        return await withCheckedContinuation { continuation in
            provider.loadDataRepresentation(forTypeIdentifier: typeIdentifier) { data, error in
                guard let data, !data.isEmpty else {
                    if let error = error as NSError? {
                        diagnostics?.record("dataRep(\(typeIdentifier))_err=\(error.domain):\(error.code)")
                    } else {
                        diagnostics?.record("dataRep(\(typeIdentifier))=empty")
                    }
                    continuation.resume(returning: nil)
                    return
                }
                diagnostics?.record("dataRep(\(typeIdentifier))=bytes(\(data.count))")
                let displayName = sanitizeFileName(preferredSuggested, defaultStem: defaultStem, fallbackExtension: inferredExt)
                let resolvedIsImage = isImageFileName(displayName, forced: isImage)
                let entry = writeDataAsFileEntry(
                    data,
                    destDir: destDir,
                    index: index,
                    displayName: displayName,
                    isImage: resolvedIsImage,
                    guardAgainstURLStub: guardAgainstURLStub,
                    failedSourceURL: failedSourceURL,
                    suggestedName: preferredSuggested,
                    config: config,
                    diagnostics: diagnostics
                )
                continuation.resume(returning: entry)
            }
        }
    }

    /// Stage 4 fallback for legacy Objective-C providers that only expose a URL or Data via `loadItem`.
    static func copyLoadItemFallback(
        provider: NSItemProvider,
        typeIdentifier: String,
        destDir: URL,
        index: Int,
        defaultStem: String,
        defaultExt: String,
        isImage: Bool,
        fallbackName: String? = nil,
        guardAgainstURLStub: Bool = false,
        failedSourceURL: URL? = nil,
        config: ExtractionConfig = ExtractionConfig(),
        diagnostics: DiagnosticRecorder? = nil
    ) async -> ShareExtensionHandoff.FileEntry? {
        let preferredSuggested = (provider.suggestedName?.isEmpty == false) ? provider.suggestedName : fallbackName
        let inferredExt: String = {
            let fromType = preferredExtension(forTypeIdentifier: typeIdentifier)
            return !fromType.isEmpty ? fromType : defaultExt
        }()

        return await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: typeIdentifier, options: nil) { item, error in
                if let url = safeURL(from: item), url.isFileURL {
                    if url.standardizedFileURL != failedSourceURL?.standardizedFileURL {
                        let entry = copyLocalFileURL(
                            url,
                            suggestedName: preferredSuggested,
                            destDir: destDir,
                            index: index,
                            config: config,
                            diagnostics: diagnostics
                        )
                        continuation.resume(returning: entry)
                        return
                    }
                    continuation.resume(returning: nil)
                    return
                }
                if let data = item as? Data, !data.isEmpty {
                    let displayName = sanitizeFileName(preferredSuggested, defaultStem: defaultStem, fallbackExtension: inferredExt)
                    let resolvedIsImage = isImageFileName(displayName, forced: isImage)
                    let entry = writeDataAsFileEntry(
                        data,
                        destDir: destDir,
                        index: index,
                        displayName: displayName,
                        isImage: resolvedIsImage,
                        guardAgainstURLStub: guardAgainstURLStub,
                        failedSourceURL: failedSourceURL,
                        suggestedName: preferredSuggested,
                        config: config,
                        diagnostics: diagnostics
                    )
                    continuation.resume(returning: entry)
                    return
                }
                if let error = error as NSError? {
                    diagnostics?.record("loadItem(\(typeIdentifier))_err=\(error.domain):\(error.code)")
                } else {
                    let kind = item.map { String(describing: type(of: $0)) } ?? "nil"
                    diagnostics?.record("loadItem(\(typeIdentifier))=other(\(kind))")
                }
                continuation.resume(returning: nil)
            }
        }
    }

    private static func resolveRawName(preferredSuggested: String?, url: URL) -> String? {
        if let suggested = preferredSuggested, !suggested.isEmpty {
            let suggestedExt = (suggested as NSString).pathExtension
            let tempExt = url.pathExtension
            if suggestedExt.isEmpty && !tempExt.isEmpty {
                return "\(suggested).\(tempExt)"
            }
            return suggested
        }
        return url.lastPathComponent.isEmpty ? nil : url.lastPathComponent
    }

    // MARK: - URL & Text Loaders

    enum LoadItemURLOutcome: Sendable {
        case url(url: URL, wasDirectURLObject: Bool)
        case plistArchiveData
        case nonURLBinaryData
        case none
    }

    /// Safely bridges an Objective-C `NSURL` (from `NSSecureCoding` / `NSItemProviderReading`)
    /// without crashing in `URL._forceBridgeFromObjectiveC` (`-[NSURL isFileReferenceURL]: object
    /// was not initialized`) or Swift's null-pointer-to-`URL` cast when Foundation returns an
    /// uninitialized or null `NSURL` (e.g. decoding binary payloads containing NUL bytes under
    /// `public.file-url` on macOS 26 / iOS 26 / macOS 27).
    static func safeURL(from object: AnyObject?) -> URL? {
        guard let nsurl = object as? NSURL,
              let abs = nsurl.absoluteString, !abs.isEmpty,
              let scheme = nsurl.scheme, !scheme.isEmpty else {
            return nil
        }
        return nsurl as URL
    }

    private static func parseURLFromItemData(_ data: Data, expectsFileURL: Bool) -> URL? {
        // Real URL strings are compact and never contain embedded NUL bytes. Rejecting NUL bytes
        // and requiring a non-empty scheme prevents binary archives (e.g. ZIP `PK\x03\x04...\0`)
        // from being misparsed as a bogus relative URL by `URL(dataRepresentation:relativeTo:)`.
        guard !data.isEmpty, data.count <= 65_536, !data.contains(0) else { return nil }
        if let str = String(data: data, encoding: .utf8)?
            .trimmingCharacters(in: .whitespacesAndNewlines),
           !str.isEmpty,
           let url = URL(string: str),
           let scheme = url.scheme, !scheme.isEmpty {
            if expectsFileURL && !url.isFileURL { return nil }
            return url
        }
        if let url = URL(dataRepresentation: data, relativeTo: nil),
           let scheme = url.scheme, !scheme.isEmpty {
            if expectsFileURL && !url.isFileURL { return nil }
            return url
        }
        return nil
    }

    /// Loads a URL via `loadObject(ofClass: NSURL.self)` (rather than Swift's bridged `URL.self`)
    /// so Foundation can deliver a security-scoped `NSURL` without crashing inside
    /// `URL._forceBridgeFromObjectiveC` if macOS 26 / iOS 26 produces an uninitialized `NSURL`.
    static func loadURLViaLoadObject(
        provider: NSItemProvider,
        expectsFileURL: Bool,
        diagnostics: DiagnosticRecorder? = nil
    ) async -> URL? {
        guard provider.canLoadObject(ofClass: NSURL.self) else { return nil }
        let loaded: URL? = await withCheckedContinuation { continuation in
            _ = provider.loadObject(ofClass: NSURL.self) { object, error in
                if let error = error as NSError? {
                    diagnostics?.record("loadObjURL_err=\(error.domain):\(error.code)")
                }
                guard let url = safeURL(from: object) else {
                    if object != nil {
                        diagnostics?.record("loadObjURL=uninitialized_nsurl")
                    }
                    continuation.resume(returning: nil)
                    return
                }
                if expectsFileURL && !url.isFileURL {
                    continuation.resume(returning: nil)
                    return
                }
                continuation.resume(returning: url)
            }
        }
        return loaded
    }

    static func loadURLItemOutcome(
        provider: NSItemProvider,
        typeIdentifier: String,
        expectsFileURL: Bool,
        diagnostics: DiagnosticRecorder? = nil
    ) async -> LoadItemURLOutcome {
        await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: typeIdentifier, options: nil) { item, error in
                if let url = safeURL(from: item) {
                    if expectsFileURL && !url.isFileURL {
                        continuation.resume(returning: .none)
                    } else {
                        continuation.resume(returning: .url(url: url, wasDirectURLObject: true))
                    }
                } else if let str = item as? String,
                          let url = URL(string: str.trimmingCharacters(in: .whitespacesAndNewlines)),
                          let scheme = url.scheme, !scheme.isEmpty {
                    if expectsFileURL && !url.isFileURL {
                        continuation.resume(returning: .none)
                    } else {
                        continuation.resume(returning: .url(url: url, wasDirectURLObject: false))
                    }
                } else if let data = item as? Data {
                    diagnostics?.record("loadItemURL(\(typeIdentifier))=data")
                    if let url = parseURLFromItemData(data, expectsFileURL: expectsFileURL) {
                        continuation.resume(returning: .url(url: url, wasDirectURLObject: false))
                    } else if data.starts(with: Data("bplist00".utf8)) {
                        continuation.resume(returning: .plistArchiveData)
                    } else {
                        continuation.resume(returning: .nonURLBinaryData)
                    }
                } else {
                    if let error = error as NSError? {
                        diagnostics?.record("loadItemURL(\(typeIdentifier))_err=\(error.domain):\(error.code)")
                    }
                    continuation.resume(returning: .none)
                }
            }
        }
    }

    static func loadURLViaLoadItem(
        provider: NSItemProvider,
        typeIdentifier: String,
        diagnostics: DiagnosticRecorder? = nil
    ) async -> (url: URL, wasDirectURLObject: Bool)? {
        let expectsFileURL = (typeIdentifier == UTType.fileURL.identifier)
        if case .url(let url, let wasDirectURLObject) = await loadURLItemOutcome(
            provider: provider,
            typeIdentifier: typeIdentifier,
            expectsFileURL: expectsFileURL,
            diagnostics: diagnostics
        ) {
            return (url, wasDirectURLObject)
        }
        return nil
    }

    static func loadURL(
        provider: NSItemProvider,
        typeIdentifier: String,
        diagnostics: DiagnosticRecorder? = nil
    ) async -> URL? {
        let expectsFileURL = (typeIdentifier == UTType.fileURL.identifier)
        switch await loadURLItemOutcome(
            provider: provider,
            typeIdentifier: typeIdentifier,
            expectsFileURL: expectsFileURL,
            diagnostics: diagnostics
        ) {
        case .url(let url, _):
            return url
        case .plistArchiveData, .none:
            return await loadURLViaLoadObject(
                provider: provider,
                expectsFileURL: expectsFileURL,
                diagnostics: diagnostics
            )
        case .nonURLBinaryData:
            return nil
        }
    }

    static func loadPlainText(provider: NSItemProvider) async -> String? {
        await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: UTType.plainText.identifier, options: nil) { item, _ in
                if let str = item as? String {
                    continuation.resume(returning: str.trimmingCharacters(in: .whitespacesAndNewlines))
                } else if let attr = item as? NSAttributedString {
                    continuation.resume(returning: attr.string.trimmingCharacters(in: .whitespacesAndNewlines))
                } else if let data = item as? Data, let str = String(data: data, encoding: .utf8) {
                    continuation.resume(returning: str.trimmingCharacters(in: .whitespacesAndNewlines))
                } else {
                    continuation.resume(returning: nil)
                }
            }
        }
    }

    static func loadTextFallback(provider: NSItemProvider) async -> String? {
        await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: UTType.text.identifier, options: nil) { item, _ in
                if let str = item as? String {
                    continuation.resume(returning: str.trimmingCharacters(in: .whitespacesAndNewlines))
                } else if let attr = item as? NSAttributedString {
                    continuation.resume(returning: attr.string.trimmingCharacters(in: .whitespacesAndNewlines))
                } else if let data = item as? Data, let str = String(data: data, encoding: .utf8) {
                    continuation.resume(returning: str.trimmingCharacters(in: .whitespacesAndNewlines))
                } else {
                    continuation.resume(returning: nil)
                }
            }
        }
    }

    static func loadRichTextAsPlain(
        provider: NSItemProvider,
        type: UTType,
        rtfLoader: RTFLoaderHandler? = nil
    ) async -> String? {
        let data: Data? = await withCheckedContinuation { continuation in
            provider.loadDataRepresentation(forTypeIdentifier: type.identifier) { raw, _ in
                continuation.resume(returning: raw)
            }
        }
        guard let data, !data.isEmpty, data.count <= 64 * 1024 else { return nil }
        if type == .rtf {
            return await rtfLoader?(data)
        }
        let html = String(data: data, encoding: .utf8) ?? String(decoding: data, as: UTF8.self)
        let stripped = stripHTMLToPlainText(html)
        return stripped.isEmpty ? nil : stripped
    }

    private static let htmlBlockStripRegexes: [NSRegularExpression] = [
        #"(?is)<script\b[^>]*>.*?</script>"#,
        #"(?is)<style\b[^>]*>.*?</style>"#,
        #"(?is)<!--.*?-->"#,
    ].compactMap { try? NSRegularExpression(pattern: $0) }
    private static let htmlBreakRegex = try? NSRegularExpression(pattern: #"(?i)<(?:br\s*/?|/p|/div|/li|/tr|/h[1-6])>"#)
    private static let htmlTagRegex = try? NSRegularExpression(pattern: #"<[^>]+>"#)
    private static let htmlNumericEntityRegex = try? NSRegularExpression(pattern: #"&#(?:x([0-9A-Fa-f]{1,6})|([0-9]{1,7}));"#)

    static func stripHTMLToPlainText(_ html: String) -> String {
        var text = html
        for regex in htmlBlockStripRegexes {
            let range = NSRange(text.startIndex..<text.endIndex, in: text)
            text = regex.stringByReplacingMatches(in: text, range: range, withTemplate: "")
        }
        if let brRegex = htmlBreakRegex {
            let range = NSRange(text.startIndex..<text.endIndex, in: text)
            text = brRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "\n")
        }
        if let tagRegex = htmlTagRegex {
            let range = NSRange(text.startIndex..<text.endIndex, in: text)
            text = tagRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "")
        }
        text = decodeHTMLEntities(text)
        let lines = text
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .components(separatedBy: "\n")
            .map { $0.trimmingCharacters(in: .whitespaces) }
        var collapsed: [String] = []
        var prevEmpty = true
        for line in lines {
            if line.isEmpty {
                if !prevEmpty {
                    collapsed.append("")
                    prevEmpty = true
                }
            } else {
                collapsed.append(line)
                prevEmpty = false
            }
        }
        return collapsed.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    static func decodeHTMLEntities(_ input: String) -> String {
        guard input.contains("&") else { return input }
        var out = input
        if let numRegex = htmlNumericEntityRegex {
            let ns = out as NSString
            let matches = numRegex.matches(in: out, range: NSRange(location: 0, length: ns.length))
            if !matches.isEmpty {
                let mutable = NSMutableString(string: out)
                for match in matches.reversed() {
                    let codePoint: UInt32?
                    if match.range(at: 1).location != NSNotFound {
                        codePoint = UInt32(ns.substring(with: match.range(at: 1)), radix: 16)
                    } else if match.range(at: 2).location != NSNotFound {
                        codePoint = UInt32(ns.substring(with: match.range(at: 2)), radix: 10)
                    } else {
                        codePoint = nil
                    }
                    if let cp = codePoint, let scalar = UnicodeScalar(cp) {
                        mutable.replaceCharacters(in: match.range, with: String(scalar))
                    }
                }
                out = mutable as String
            }
        }
        return out
            .replacingOccurrences(of: "&nbsp;", with: " ")
            .replacingOccurrences(of: "&lt;", with: "<")
            .replacingOccurrences(of: "&gt;", with: ">")
            .replacingOccurrences(of: "&quot;", with: "\"")
            .replacingOccurrences(of: "&#39;", with: "'")
            .replacingOccurrences(of: "&apos;", with: "'")
            .replacingOccurrences(of: "&amp;", with: "&")
    }

    static func mergeTextSegments(_ segments: [String]) -> String? {
        var unique: [String] = []
        for raw in segments {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            if unique.contains(trimmed) { continue }
            unique.append(trimmed)
        }
        guard !unique.isEmpty else { return nil }

        // Remove standalone URL entries already embedded inside a richer text segment.
        let filtered = unique.filter { candidate in
            let lower = candidate.lowercased()
            guard (lower.hasPrefix("http://") || lower.hasPrefix("https://")), !candidate.contains("\n") else {
                return true
            }
            return !unique.contains(where: { $0 != candidate && $0.contains(candidate) })
        }
        let finalSegments = filtered.isEmpty ? unique : filtered
        if finalSegments.count == 2,
           !finalSegments[0].contains("\n"),
           (finalSegments[1].lowercased().hasPrefix("http://") || finalSegments[1].lowercased().hasPrefix("https://")) {
            return "\(finalSegments[0])\n\(finalSegments[1])"
        }
        return finalSegments.joined(separator: "\n\n")
    }
}
