import Darwin
import Foundation
import ImageIO
import os
import UIKit
import UniformTypeIdentifiers

/// Lightweight Share Extension entry point.
///
/// Accepts web URLs, webpages, plain/rich text, images (single & multi-select),
/// videos, audio/voice memos, PDFs, contacts/calendar items, and arbitrary files.
/// Payloads are streamed directly into the shared App Group container (staying well
/// below the ~120 MB extension Jetsam limit) and handed off to `Multigravity` via
/// `multigravity://share?batch=<id>` with a graceful fallback if the host blocks launch.
final class ShareViewController: UIViewController {
    nonisolated private static let logger = Logger(
        subsystem: Bundle.main.bundleIdentifier ?? "com.ghsaimo.antigravity.ShareExtension",
        category: "ShareExtension"
    )
    private var hasStarted = false

    private let backdropView = UIView()
    private let cardEffectView = UIVisualEffectView(effect: UIBlurEffect(style: .systemChromeMaterial))
    private let stackView = UIStackView()
    private let spinner = UIActivityIndicatorView(style: .medium)
    private let iconView = UIImageView()
    private let titleLabel = UILabel()
    private let subtitleLabel = UILabel()
    private let actionButton = UIButton(type: .system)

    override func viewDidLoad() {
        super.viewDidLoad()
        setupUI()
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard !hasStarted else { return }
        hasStarted = true
        Task { @MainActor in
            await processExtensionItems()
        }
    }

    // MARK: - UI

    private func setupUI() {
        view.backgroundColor = .clear

        backdropView.backgroundColor = UIColor.black.withAlphaComponent(0.24)
        backdropView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(backdropView)

        cardEffectView.layer.cornerRadius = 22
        cardEffectView.layer.cornerCurve = .continuous
        cardEffectView.clipsToBounds = true
        cardEffectView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(cardEffectView)

        stackView.axis = .vertical
        stackView.alignment = .center
        stackView.spacing = 10
        stackView.translatesAutoresizingMaskIntoConstraints = false
        cardEffectView.contentView.addSubview(stackView)

        spinner.color = .systemIndigo
        spinner.startAnimating()

        iconView.isHidden = true
        iconView.contentMode = .scaleAspectFit
        iconView.preferredSymbolConfiguration = UIImage.SymbolConfiguration(pointSize: 30, weight: .semibold)

        titleLabel.text = String(localized: "正在发送到 Multigravity…")
        titleLabel.font = .systemFont(ofSize: 16, weight: .semibold)
        titleLabel.textColor = .label
        titleLabel.textAlignment = .center
        titleLabel.numberOfLines = 2

        subtitleLabel.font = .systemFont(ofSize: 13)
        subtitleLabel.textColor = .secondaryLabel
        subtitleLabel.textAlignment = .center
        subtitleLabel.numberOfLines = 3
        subtitleLabel.isHidden = true

        var buttonConfig = UIButton.Configuration.filled()
        buttonConfig.baseBackgroundColor = .systemIndigo
        buttonConfig.baseForegroundColor = .white
        buttonConfig.cornerStyle = .capsule
        buttonConfig.contentInsets = NSDirectionalEdgeInsets(top: 10, leading: 28, bottom: 10, trailing: 28)
        actionButton.configuration = buttonConfig
        actionButton.isHidden = true
        actionButton.addTarget(self, action: #selector(finishTapped), for: .touchUpInside)

        stackView.addArrangedSubview(spinner)
        stackView.addArrangedSubview(iconView)
        stackView.addArrangedSubview(titleLabel)
        stackView.addArrangedSubview(subtitleLabel)
        stackView.addArrangedSubview(actionButton)
        stackView.setCustomSpacing(16, after: subtitleLabel)

        NSLayoutConstraint.activate([
            backdropView.topAnchor.constraint(equalTo: view.topAnchor),
            backdropView.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            backdropView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            backdropView.trailingAnchor.constraint(equalTo: view.trailingAnchor),

            cardEffectView.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            cardEffectView.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            cardEffectView.widthAnchor.constraint(lessThanOrEqualToConstant: 300),
            cardEffectView.widthAnchor.constraint(greaterThanOrEqualToConstant: 220),
            cardEffectView.leadingAnchor.constraint(greaterThanOrEqualTo: view.leadingAnchor, constant: 28),
            cardEffectView.trailingAnchor.constraint(lessThanOrEqualTo: view.trailingAnchor, constant: -28),

            stackView.topAnchor.constraint(equalTo: cardEffectView.contentView.topAnchor, constant: 22),
            stackView.bottomAnchor.constraint(equalTo: cardEffectView.contentView.bottomAnchor, constant: -22),
            stackView.leadingAnchor.constraint(equalTo: cardEffectView.contentView.leadingAnchor, constant: 20),
            stackView.trailingAnchor.constraint(equalTo: cardEffectView.contentView.trailingAnchor, constant: -20),
        ])
    }

    private func showSavedFallback() {
        spinner.stopAnimating()
        spinner.isHidden = true
        iconView.image = UIImage(systemName: "checkmark.circle.fill")
        iconView.tintColor = .systemGreen
        iconView.isHidden = false
        titleLabel.text = String(localized: "已暂存到 Multigravity")
        subtitleLabel.text = String(localized: "切换到 Multigravity 即可选择对话投递")
        subtitleLabel.isHidden = false
        actionButton.configuration?.title = String(localized: "完成")
        actionButton.isHidden = false
    }

    private func showFailure(_ message: String) {
        spinner.stopAnimating()
        spinner.isHidden = true
        iconView.image = UIImage(systemName: "exclamationmark.circle.fill")
        iconView.tintColor = .systemRed
        iconView.isHidden = false
        titleLabel.text = message
        subtitleLabel.isHidden = true
        actionButton.configuration?.title = String(localized: "关闭")
        actionButton.isHidden = false
    }

    @objc private func finishTapped() {
        extensionContext?.completeRequest(returningItems: nil)
    }

    // MARK: - Extraction & Handoff

    private func processExtensionItems() async {
        let items = (extensionContext?.inputItems as? [NSExtensionItem]) ?? []
        guard !items.isEmpty else {
            showFailure(String(localized: "未识别到可分享的内容"))
            return
        }

        guard let inboxRoot = ShareExtensionHandoff.inboxRootURL() else {
            showFailure(String(localized: "无法访问共享存储空间"))
            return
        }

        let batchId = UUID().uuidString
        let fm = FileManager.default
        let batchDir = inboxRoot.appendingPathComponent(batchId, isDirectory: true)
        let filesDir = batchDir.appendingPathComponent(ShareExtensionHandoff.filesDirectoryName, isDirectory: true)

        do {
            try fm.createDirectory(at: filesDir, withIntermediateDirectories: true)
        } catch {
            showFailure(String(localized: "无法保存分享的内容"))
            return
        }

        var collectedTexts: [String] = []
        var collectedFiles: [ShareExtensionHandoff.FileEntry] = []
        var fileIndex = 0

        for item in items {
            let itemTitle = item.attributedTitle?.string.trimmingCharacters(in: .whitespacesAndNewlines)
            let itemBody = item.attributedContentText?.string.trimmingCharacters(in: .whitespacesAndNewlines)
            var itemTexts: [String] = []
            var itemURLs: [String] = []

            for provider in item.attachments ?? [] {
                let result = await extractProvider(
                    provider,
                    filesDir: filesDir,
                    fileIndex: &fileIndex,
                    canAddFile: collectedFiles.count < ShareExtensionHandoff.maxFilesPerBatch
                )
                switch result {
                case .none:
                    break
                case .file(let entry):
                    collectedFiles.append(entry)
                case .text(let text, let url):
                    if let t = text, !t.isEmpty {
                        itemTexts.append(t)
                    }
                    if let u = url, !u.isEmpty {
                        itemURLs.append(u)
                    }
                }
            }

            if !itemURLs.isEmpty, let title = itemTitle, !title.isEmpty {
                let alreadyPresent = itemTexts.contains(where: { $0.contains(title) })
                    || itemURLs.contains(where: { $0.contains(title) })
                if !alreadyPresent {
                    itemTexts.insert(title, at: 0)
                }
            }

            if itemTexts.isEmpty && itemURLs.isEmpty, let body = itemBody, !body.isEmpty {
                itemTexts.append(body)
            }

            collectedTexts.append(contentsOf: itemTexts)
            for u in itemURLs {
                if !collectedTexts.contains(where: { $0.contains(u) }) {
                    collectedTexts.append(u)
                }
            }
        }

        let mergedText = Self.mergeTextSegments(collectedTexts)
        guard mergedText != nil || !collectedFiles.isEmpty else {
            try? fm.removeItem(at: batchDir)
            showFailure(String(localized: "未识别到可分享的内容"))
            return
        }

        let manifest = ShareExtensionHandoff.Manifest(
            id: batchId,
            createdAt: Date(),
            text: mergedText,
            files: collectedFiles
        )
        let manifestURL = batchDir.appendingPathComponent(ShareExtensionHandoff.manifestFileName)
        do {
            let encoder = JSONEncoder()
            encoder.dateEncodingStrategy = .iso8601
            let data = try encoder.encode(manifest)
            try data.write(to: manifestURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } catch {
            try? fm.removeItem(at: batchDir)
            showFailure(String(localized: "无法保存分享的内容"))
            return
        }

        await openHostApp(batchId: batchId)
    }

    private func openHostApp(batchId: String) async {
        guard let deepLink = ShareExtensionHandoff.deepLinkURL(batchId: batchId) else {
            showSavedFallback()
            return
        }

        // Walk the responder chain to locate UIApplication and call the non-deprecated
        // `open(_:options:completionHandler:)` API (iOS 18+ blocks legacy 1-arg `openURL(_:)`).
        var responder: UIResponder? = self
        while let current = responder {
            if let application = current as? UIApplication {
                let opened = await application.open(deepLink, options: [:])
                if opened {
                    extensionContext?.completeRequest(returningItems: nil)
                    return
                }
                break
            }
            responder = current.next
        }

        if let context = extensionContext {
            let opened = await withCheckedContinuation { continuation in
                context.open(deepLink) { success in
                    continuation.resume(returning: success)
                }
            }
            if opened {
                context.completeRequest(returningItems: nil)
                return
            }
        }

        showSavedFallback()
    }

    // MARK: - Provider Extraction

    private enum ProviderResult: Sendable {
        case none
        case file(ShareExtensionHandoff.FileEntry)
        case text(text: String?, url: String?)
    }

    private func extractProvider(
        _ provider: NSItemProvider,
        filesDir: URL,
        fileIndex: inout Int,
        canAddFile: Bool
    ) async -> ProviderResult {
        // 1. Video / Movie (stream file-to-file to avoid memory spikes)
        if provider.hasItemConformingToTypeIdentifier(UTType.movie.identifier) {
            guard canAddFile else { return .none }
            let typeId = Self.preferredConcreteType(in: provider, conformingTo: .movie) ?? UTType.movie.identifier
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "video",
                defaultExt: "mp4",
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 2. Audio / Voice Memos (stream file-to-file)
        if provider.hasItemConformingToTypeIdentifier(UTType.audio.identifier) {
            guard canAddFile else { return .none }
            let typeId = Self.preferredConcreteType(in: provider, conformingTo: .audio) ?? UTType.audio.identifier
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "audio",
                defaultExt: "m4a",
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 3. Image (Photos multi-select, screenshots, web/app images)
        if provider.hasItemConformingToTypeIdentifier(UTType.image.identifier) {
            guard canAddFile else { return .none }
            let typeId = Self.preferredConcreteType(in: provider, conformingTo: .image) ?? UTType.image.identifier
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "image",
                defaultExt: "jpg",
                isImage: true
            ) {
                fileIndex += 1
                return .file(entry)
            }
            if let entry = await Self.copyImageFallback(
                provider: provider,
                destDir: filesDir,
                index: fileIndex
            ) {
                fileIndex += 1
                return .file(entry)
            }
            return .none
        }

        // 4. Local file URL (Files, Mail, WeChat, etc.)
        if provider.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) {
            guard canAddFile else { return .none }
            let localURL = await Self.loadURL(provider: provider, typeIdentifier: UTType.fileURL.identifier)
            if let localURL,
               localURL.isFileURL,
               let entry = Self.copyLocalFileURL(localURL, suggestedName: provider.suggestedName, destDir: filesDir, index: fileIndex) {
                fileIndex += 1
                return .file(entry)
            }
            // If direct file-URL copy failed (e.g. cross-app sandbox / symlink / missing security scope),
            // prefer the provider's concrete non-URL data UTI (e.g. `public.zip-archive` for WeChat chat
            // history exports) rather than `"public.file-url"`, which yields the URL text instead of file bytes.
            let fallbackName: String? = {
                if let name = provider.suggestedName, !name.isEmpty { return name }
                if let localURL, localURL.isFileURL, !localURL.lastPathComponent.isEmpty {
                    return localURL.lastPathComponent
                }
                return nil
            }()
            let concreteType = Self.preferredConcreteType(in: provider, conformingTo: .data)
            let loadTypeId = concreteType ?? UTType.data.identifier
            let fallbackExt = UTType(loadTypeId)?.preferredFilenameExtension
                ?? (localURL?.isFileURL == true ? localURL?.pathExtension : nil)
                ?? ""
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: loadTypeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "file",
                defaultExt: fallbackExt,
                isImage: false,
                fallbackName: fallbackName
            ) {
                fileIndex += 1
                return .file(entry)
            }
            if let entry = await Self.copyInPlaceOrDataFallback(
                provider: provider,
                typeIdentifier: loadTypeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "file",
                defaultExt: fallbackExt,
                isImage: false,
                fallbackName: fallbackName
            ) {
                fileIndex += 1
                return .file(entry)
            }
            Self.logger.warning("fileURL extraction fell through; types=\(provider.registeredTypeIdentifiers.joined(separator: ","), privacy: .public)")
        }

        // 5. Structured document streams without fileURL (PDF, vCard, Calendar ICS)
        if provider.hasItemConformingToTypeIdentifier(UTType.pdf.identifier) {
            guard canAddFile else { return .none }
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: UTType.pdf.identifier,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "document",
                defaultExt: "pdf",
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.vCard.identifier) {
            guard canAddFile else { return .none }
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: UTType.vCard.identifier,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "contact",
                defaultExt: "vcf",
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        let icsIdentifier = "com.apple.ical.ics"
        if provider.hasItemConformingToTypeIdentifier(icsIdentifier) {
            guard canAddFile else { return .none }
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: icsIdentifier,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "event",
                defaultExt: "ics",
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        // 6. Web URL (TestFlight feedback links, Safari URLs, app links)
        if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
            if let loadedURL = await Self.loadURL(provider: provider, typeIdentifier: UTType.url.identifier) {
                if loadedURL.isFileURL {
                    guard canAddFile else { return .none }
                    if let entry = Self.copyLocalFileURL(loadedURL, suggestedName: provider.suggestedName, destDir: filesDir, index: fileIndex) {
                        fileIndex += 1
                        return .file(entry)
                    }
                    // Fall through to Step 8 (UTType.data) instead of short-circuiting with `.none`
                    // so concrete archive/file representations can still be loaded.
                } else {
                    let urlString = loadedURL.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
                    var extraText: String? = nil
                    if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier),
                       let plain = await Self.loadPlainText(provider: provider),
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
            if let plain = await Self.loadPlainText(provider: provider), !plain.isEmpty {
                return .text(text: plain, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.rtf.identifier) {
            if let text = await Self.loadRichTextAsPlain(provider: provider, type: .rtf), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.html.identifier) {
            if let text = await Self.loadRichTextAsPlain(provider: provider, type: .html), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        if provider.hasItemConformingToTypeIdentifier(UTType.text.identifier) {
            if let text = await Self.loadTextFallback(provider: provider), !text.isEmpty {
                return .text(text: text, url: nil)
            }
        }

        // 8. Generic file / binary data fallback (Office docs, archives, WeChat archives, etc.)
        if provider.hasItemConformingToTypeIdentifier(UTType.data.identifier) {
            guard canAddFile else { return .none }
            let typeId = Self.preferredConcreteType(in: provider, conformingTo: .data) ?? UTType.data.identifier
            let fallbackExt = UTType(typeId)?.preferredFilenameExtension ?? ""
            if let entry = await Self.copyFileRepresentation(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "attachment",
                defaultExt: fallbackExt,
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
            if let entry = await Self.copyInPlaceOrDataFallback(
                provider: provider,
                typeIdentifier: typeId,
                destDir: filesDir,
                index: fileIndex,
                defaultStem: "attachment",
                defaultExt: fallbackExt,
                isImage: false
            ) {
                fileIndex += 1
                return .file(entry)
            }
        }

        Self.logger.warning("extractProvider returned .none; types=\(provider.registeredTypeIdentifiers.joined(separator: ","), privacy: .public)")
        return .none
    }

    // MARK: - Helpers (nonisolated for background provider callbacks)

    nonisolated private static let imageExtensions: Set<String> = [
        "jpg", "jpeg", "png", "heic", "heif", "gif", "webp", "bmp", "tiff", "tif"
    ]

    nonisolated private static func preferredConcreteType(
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
            // When looking for a concrete binary/file representation under `public.data`,
            // skip URL reference types (`public.file-url`, `public.url`) which conform to `public.data`
            // but represent the URL string rather than the file's payload bytes.
            if base == .data && (ut == .fileURL || ut == .url) {
                continue
            }
            return identifier
        }
        return nil
    }

    nonisolated private static func sanitizeFileName(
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
        if name.count > 100 {
            let ext = (name as NSString).pathExtension
            let stem = (name as NSString).deletingPathExtension
            let maxStem = max(1, 100 - (ext.isEmpty ? 0 : ext.count + 1))
            name = ext.isEmpty ? String(stem.prefix(maxStem)) : "\(stem.prefix(maxStem)).\(ext)"
        }
        let cleanExt = fallbackExtension
            .trimmingCharacters(in: CharacterSet(charactersIn: ". \t\r\n"))
            .replacingOccurrences(of: "/", with: "")
            .replacingOccurrences(of: "\\", with: "")
            .filter { $0 != "\0" }
        let existingExt = (name as NSString).pathExtension
        if existingExt.isEmpty && !cleanExt.isEmpty {
            name += ".\(cleanExt)"
        }
        if name == "." || name == ".." || name.allSatisfy({ $0 == "." }) {
            name = cleanExt.isEmpty ? defaultStem : "\(defaultStem).\(cleanExt)"
        }
        return name
    }

    nonisolated private static func isImageFileName(_ name: String, forced: Bool) -> Bool {
        let ext = (name as NSString).pathExtension.lowercased()
        if !ext.isEmpty {
            return imageExtensions.contains(ext)
        }
        return forced
    }

    /// Verifies that a symlink's resolved target does not point into our own App Group container,
    /// the extension's persistent storage (`Library`/`Documents`), or sensitive system directories.
    /// Legitimate cross-app share staging symlinks (e.g. WeChat or iOS ShareSheet temp staging)
    /// point outside these paths and are safe to dereference into a newly created regular file.
    nonisolated private static func isSafeSymlinkTarget(_ resolvedURL: URL) -> Bool {
        let resolvedPath = resolvedURL.resolvingSymlinksInPath().standardizedFileURL.path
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
            forbiddenPrefixes.append(appGroupURL.resolvingSymlinksInPath().standardizedFileURL.path)
        }
        let extHome = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true).resolvingSymlinksInPath().standardizedFileURL
        forbiddenPrefixes.append(extHome.appendingPathComponent("Library", isDirectory: true).path)
        forbiddenPrefixes.append(extHome.appendingPathComponent("Documents", isDirectory: true).path)

        for rawPrefix in forbiddenPrefixes {
            let prefix = rawPrefix.hasSuffix("/") ? String(rawPrefix.dropLast()) : rawPrefix
            if resolvedPath == prefix || resolvedPath.hasPrefix(prefix + "/") {
                return false
            }
        }
        return true
    }

    /// Streams bytes from a validated regular file (dereferencing safe host-staged symlinks) into a
    /// brand-new regular file at `destDir/<index>-<displayName>`.
    ///
    /// - Never creates a symlink in the App Group handoff directory (`O_CREAT | O_NOFOLLOW`).
    /// - Validates `S_IFREG` on the opened file descriptor (`fstat`) to avoid TOCTOU races and reject directories/FIFOs.
    /// - Enforces `ShareExtensionHandoff.maxCopyBytes` with constant ~256 KB RAM usage.
    nonisolated private static func streamCopyValidatedRegularFile(
        from sourceURL: URL,
        destDir: URL,
        index: Int,
        displayName: String,
        isImage: Bool
    ) -> ShareExtensionHandoff.FileEntry? {
        let fm = FileManager.default
        let storedName = "\(index)-\(displayName)"
        let targetURL = destDir.appendingPathComponent(storedName)
        let stdDest = destDir.standardizedFileURL.path
        let stdTarget = targetURL.standardizedFileURL.path
        guard stdTarget.hasPrefix(stdDest.hasSuffix("/") ? stdDest : stdDest + "/") else {
            return nil
        }

        // Check whether the leaf is a symlink; if so, ensure its resolved target cannot read
        // Multigravity's own App Group / extension storage or system paths.
        let lstatAttrs = try? fm.attributesOfItem(atPath: sourceURL.path)
        let readFD: Int32
        if let fileType = lstatAttrs?[.type] as? FileAttributeType {
            if fileType == .typeSymbolicLink {
                let resolved = sourceURL.resolvingSymlinksInPath().standardizedFileURL
                guard isSafeSymlinkTarget(resolved) else {
                    logger.warning("Blocked unsafe symlink target in ShareExtension")
                    return nil
                }
                let fd = open(sourceURL.path, O_RDONLY)
                readFD = fd >= 0 ? fd : open(resolved.path, O_RDONLY)
            } else if fileType != .typeRegular {
                logger.warning("Rejected non-regular shared item type=\(fileType.rawValue, privacy: .public)")
                return nil
            } else {
                readFD = open(sourceURL.path, O_RDONLY | O_NOFOLLOW)
            }
        } else {
            // `lstat` can fail on some coordinated/security-scoped paths before open(); still guard resolved target.
            let resolved = sourceURL.resolvingSymlinksInPath().standardizedFileURL
            guard isSafeSymlinkTarget(resolved) else {
                logger.warning("Blocked unsafe resolved path in ShareExtension")
                return nil
            }
            readFD = open(sourceURL.path, O_RDONLY)
        }
        guard readFD >= 0 else {
            let err = errno
            logger.warning("open(read) failed in ShareExtension errno=\(err, privacy: .public)")
            return nil
        }
        defer { close(readFD) }

        var st = stat()
        guard fstat(readFD, &st) == 0 else { return nil }
        guard (st.st_mode & S_IFMT) == S_IFREG else {
            logger.warning("fstat rejected non-regular fd mode=\(st.st_mode, privacy: .public)")
            return nil
        }
        let reportedSize = Int64(st.st_size)
        if reportedSize > ShareExtensionHandoff.maxCopyBytes {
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
            return nil
        }

        let chunkSize = 256 * 1024
        let buffer = UnsafeMutablePointer<UInt8>.allocate(capacity: chunkSize)
        defer { buffer.deallocate() }

        var totalWritten: Int64 = 0
        var oversized = false
        var ioFailed = false

        readLoop: while true {
            let n = read(readFD, buffer, chunkSize)
            if n == 0 {
                break
            }
            if n < 0 {
                if errno == EINTR { continue }
                ioFailed = true
                break
            }
            totalWritten += Int64(n)
            if totalWritten > ShareExtensionHandoff.maxCopyBytes {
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
            try? fm.removeItem(at: targetURL)
            return nil
        }

        try? fm.setAttributes(
            [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
            ofItemAtPath: targetURL.path
        )
        return ShareExtensionHandoff.FileEntry(
            storedName: storedName,
            originalName: displayName,
            isImage: isImage
        )
    }

    nonisolated private static func copyLocalFileURL(
        _ sourceURL: URL,
        suggestedName: String?,
        destDir: URL,
        index: Int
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
            coordinatedEntry = streamCopyValidatedRegularFile(
                from: readURL,
                destDir: destDir,
                index: index,
                displayName: displayName,
                isImage: isImage
            )
        }
        if let coordinatedEntry {
            return coordinatedEntry
        }
        if let coordinationError {
            logger.warning("NSFileCoordinator failed domain=\(coordinationError.domain, privacy: .public) code=\(coordinationError.code, privacy: .public); trying direct read")
        }
        return streamCopyValidatedRegularFile(
            from: sourceURL,
            destDir: destDir,
            index: index,
            displayName: displayName,
            isImage: isImage
        )
    }

    nonisolated private static func copyFileRepresentation(
        provider: NSItemProvider,
        typeIdentifier: String,
        destDir: URL,
        index: Int,
        defaultStem: String,
        defaultExt: String,
        isImage: Bool,
        fallbackName: String? = nil
    ) async -> ShareExtensionHandoff.FileEntry? {
        let preferredSuggested = (provider.suggestedName?.isEmpty == false) ? provider.suggestedName : fallbackName
        let inferredExt = UTType(typeIdentifier)?.preferredFilenameExtension ?? defaultExt

        return await withCheckedContinuation { continuation in
            provider.loadFileRepresentation(forTypeIdentifier: typeIdentifier) { tempURL, error in
                guard let tempURL else {
                    if let error = error as NSError? {
                        logger.warning("loadFileRepresentation failed type=\(typeIdentifier, privacy: .public) domain=\(error.domain, privacy: .public) code=\(error.code, privacy: .public)")
                    }
                    continuation.resume(returning: nil)
                    return
                }
                let scoped = tempURL.startAccessingSecurityScopedResource()
                defer { if scoped { tempURL.stopAccessingSecurityScopedResource() } }

                let rawName: String? = {
                    let tempName = tempURL.lastPathComponent
                    if let suggested = preferredSuggested, !suggested.isEmpty {
                        let suggestedExt = (suggested as NSString).pathExtension
                        let tempExt = tempURL.pathExtension
                        if suggestedExt.isEmpty && !tempExt.isEmpty {
                            return "\(suggested).\(tempExt)"
                        }
                        return suggested
                    }
                    return tempName.isEmpty ? nil : tempName
                }()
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
                    isImage: resolvedIsImage
                )
                continuation.resume(returning: entry)
            }
        }
    }

    /// Last-resort fallback when both `copyLocalFileURL` and `loadFileRepresentation` fail:
    /// tries `loadInPlaceFileRepresentation` first (streaming from disk), then `loadDataRepresentation`
    /// for small/medium data-only providers.
    nonisolated private static func copyInPlaceOrDataFallback(
        provider: NSItemProvider,
        typeIdentifier: String,
        destDir: URL,
        index: Int,
        defaultStem: String,
        defaultExt: String,
        isImage: Bool,
        fallbackName: String? = nil
    ) async -> ShareExtensionHandoff.FileEntry? {
        let preferredSuggested = (provider.suggestedName?.isEmpty == false) ? provider.suggestedName : fallbackName
        let inferredExt = UTType(typeIdentifier)?.preferredFilenameExtension ?? defaultExt

        let inPlaceEntry: ShareExtensionHandoff.FileEntry? = await withCheckedContinuation { continuation in
            provider.loadInPlaceFileRepresentation(forTypeIdentifier: typeIdentifier) { url, isInPlace, _ in
                guard let url, url.isFileURL else {
                    continuation.resume(returning: nil)
                    return
                }
                if isInPlace {
                    let entry = copyLocalFileURL(
                        url,
                        suggestedName: preferredSuggested,
                        destDir: destDir,
                        index: index
                    )
                    continuation.resume(returning: entry)
                    return
                }
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                let rawName: String? = {
                    if let suggested = preferredSuggested, !suggested.isEmpty {
                        let suggestedExt = (suggested as NSString).pathExtension
                        let tempExt = url.pathExtension
                        if suggestedExt.isEmpty && !tempExt.isEmpty {
                            return "\(suggested).\(tempExt)"
                        }
                        return suggested
                    }
                    return url.lastPathComponent.isEmpty ? nil : url.lastPathComponent
                }()
                let extToUse = url.pathExtension.isEmpty ? inferredExt : url.pathExtension
                let displayName = sanitizeFileName(rawName, defaultStem: defaultStem, fallbackExtension: extToUse)
                let resolvedIsImage = isImageFileName(displayName, forced: isImage)
                let entry = streamCopyValidatedRegularFile(
                    from: url,
                    destDir: destDir,
                    index: index,
                    displayName: displayName,
                    isImage: resolvedIsImage
                )
                continuation.resume(returning: entry)
            }
        }
        if let inPlaceEntry {
            return inPlaceEntry
        }

        return await withCheckedContinuation { continuation in
            provider.loadDataRepresentation(forTypeIdentifier: typeIdentifier) { data, _ in
                guard let data, !data.isEmpty else {
                    continuation.resume(returning: nil)
                    return
                }
                let displayName = sanitizeFileName(preferredSuggested, defaultStem: defaultStem, fallbackExtension: inferredExt)
                let resolvedIsImage = isImageFileName(displayName, forced: isImage)
                let byteCount = Int64(data.count)
                if byteCount > ShareExtensionHandoff.maxCopyBytes {
                    continuation.resume(returning: ShareExtensionHandoff.FileEntry(
                        storedName: "",
                        originalName: displayName,
                        isImage: resolvedIsImage,
                        oversizedBytes: byteCount
                    ))
                    return
                }
                let storedName = "\(index)-\(displayName)"
                let targetURL = destDir.appendingPathComponent(storedName)
                let stdDest = destDir.standardizedFileURL.path
                let stdTarget = targetURL.standardizedFileURL.path
                guard stdTarget.hasPrefix(stdDest.hasSuffix("/") ? stdDest : stdDest + "/") else {
                    continuation.resume(returning: nil)
                    return
                }
                do {
                    try data.write(to: targetURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                    continuation.resume(returning: ShareExtensionHandoff.FileEntry(
                        storedName: storedName,
                        originalName: displayName,
                        isImage: resolvedIsImage
                    ))
                } catch {
                    try? FileManager.default.removeItem(at: targetURL)
                    continuation.resume(returning: nil)
                }
            }
        }
    }

    nonisolated private static func copyImageFallback(
        provider: NSItemProvider,
        destDir: URL,
        index: Int
    ) async -> ShareExtensionHandoff.FileEntry? {
        let suggestedName = provider.suggestedName
        let concreteExt = preferredConcreteType(in: provider, conformingTo: .image)
            .flatMap { UTType($0)?.preferredFilenameExtension } ?? "jpg"

        return await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: UTType.image.identifier, options: nil) { item, _ in
                if let url = item as? URL, url.isFileURL {
                    let entry = copyLocalFileURL(url, suggestedName: suggestedName, destDir: destDir, index: index)
                    continuation.resume(returning: entry)
                    return
                }
                if let data = item as? Data, !data.isEmpty {
                    let displayName = sanitizeFileName(suggestedName, defaultStem: "image", fallbackExtension: concreteExt)
                    let storedName = "\(index)-\(displayName)"
                    let targetURL = destDir.appendingPathComponent(storedName)
                    if (try? data.write(to: targetURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])) != nil {
                        continuation.resume(returning: ShareExtensionHandoff.FileEntry(
                            storedName: storedName,
                            originalName: displayName,
                            isImage: true
                        ))
                        return
                    }
                }
                if let image = item as? UIImage {
                    if let entry = autoreleasepool(invoking: {
                        Self.writeImageStreamingToDisk(
                            image,
                            destDir: destDir,
                            index: index,
                            suggestedName: suggestedName
                        )
                    }) {
                        continuation.resume(returning: entry)
                        return
                    }
                }
                continuation.resume(returning: nil)
            }
        }
    }

    nonisolated private static func cgImagePropertyOrientation(from orientation: UIImage.Orientation) -> UInt32 {
        switch orientation {
        case .up: return 1
        case .upMirrored: return 2
        case .down: return 3
        case .downMirrored: return 4
        case .leftMirrored: return 5
        case .right: return 6
        case .rightMirrored: return 7
        case .left: return 8
        @unknown default: return 1
        }
    }

    /// Stream `UIImage` directly to disk via ImageIO (`CGImageDestination`) inside an `autoreleasepool`
    /// without materializing multi-tens-of-MB intermediate `pngData()`/`jpegData()` buffers in RAM.
    nonisolated private static func writeImageStreamingToDisk(
        _ image: UIImage,
        destDir: URL,
        index: Int,
        suggestedName: String?
    ) -> ShareExtensionHandoff.FileEntry? {
        let baseName = suggestedName.map { ($0 as NSString).deletingPathExtension }

        if let cgImage = image.cgImage {
            let pixelCount = cgImage.width * cgImage.height
            let alpha = cgImage.alphaInfo
            let hasAlpha = alpha != .none && alpha != .noneSkipFirst && alpha != .noneSkipLast
            let usePNG = hasAlpha && pixelCount <= 4_000_000
            let ext = usePNG ? "png" : "jpg"
            let uti = (usePNG ? UTType.png : UTType.jpeg).identifier as CFString

            let displayName = sanitizeFileName(baseName, defaultStem: "image", fallbackExtension: ext)
            let storedName = "\(index)-\(displayName)"
            let targetURL = destDir.appendingPathComponent(storedName)

            if let destination = CGImageDestinationCreateWithURL(targetURL as CFURL, uti, 1, nil) {
                var props: [CFString: Any] = [
                    kCGImagePropertyOrientation: cgImagePropertyOrientation(from: image.imageOrientation)
                ]
                if !usePNG {
                    props[kCGImageDestinationLossyCompressionQuality] = 0.90
                }
                CGImageDestinationAddImage(destination, cgImage, props as CFDictionary)
                if CGImageDestinationFinalize(destination) {
                    try? FileManager.default.setAttributes(
                        [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
                        ofItemAtPath: targetURL.path
                    )
                    return ShareExtensionHandoff.FileEntry(
                        storedName: storedName,
                        originalName: displayName,
                        isImage: true
                    )
                }
                try? FileManager.default.removeItem(at: targetURL)
            }
        }

        // Fallback for non-CGImage-backed UIImages (e.g. CIImage): write JPEG directly without pngData() double-buffering.
        guard let jpeg = image.jpegData(compressionQuality: 0.90) else { return nil }
        let displayName = sanitizeFileName(baseName, defaultStem: "image", fallbackExtension: "jpg")
        let storedName = "\(index)-\(displayName)"
        let targetURL = destDir.appendingPathComponent(storedName)
        guard (try? jpeg.write(to: targetURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])) != nil else { return nil }
        return ShareExtensionHandoff.FileEntry(
            storedName: storedName,
            originalName: displayName,
            isImage: true
        )
    }

    nonisolated private static func loadURL(provider: NSItemProvider, typeIdentifier: String) async -> URL? {
        await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: typeIdentifier, options: nil) { item, _ in
                if let url = item as? URL {
                    continuation.resume(returning: url)
                } else if let str = item as? String,
                          let url = URL(string: str.trimmingCharacters(in: .whitespacesAndNewlines)) {
                    continuation.resume(returning: url)
                } else if let data = item as? Data {
                    if let url = URL(dataRepresentation: data, relativeTo: nil) {
                        continuation.resume(returning: url)
                    } else if let str = String(data: data, encoding: .utf8)?
                        .trimmingCharacters(in: .whitespacesAndNewlines),
                              let url = URL(string: str) {
                        continuation.resume(returning: url)
                    } else {
                        continuation.resume(returning: nil)
                    }
                } else {
                    continuation.resume(returning: nil)
                }
            }
        }
    }

    nonisolated private static func loadPlainText(provider: NSItemProvider) async -> String? {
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

    nonisolated private static func loadTextFallback(provider: NSItemProvider) async -> String? {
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

    /// Extracts plain text from RTF via `NSAttributedString` and from HTML via a pure-Swift offline parser
    /// (avoiding `NSAttributedString(.html)`, which spins up WebKit on the main thread and fetches external subresources).
    private static func loadRichTextAsPlain(provider: NSItemProvider, type: UTType) async -> String? {
        let data: Data? = await withCheckedContinuation { continuation in
            provider.loadDataRepresentation(forTypeIdentifier: type.identifier) { raw, _ in
                continuation.resume(returning: raw)
            }
        }
        guard let data, !data.isEmpty, data.count <= 64 * 1024 else { return nil }
        if type == .rtf {
            let options: [NSAttributedString.DocumentReadingOptionKey: Any] = [
                .documentType: NSAttributedString.DocumentType.rtf,
                .characterEncoding: String.Encoding.utf8.rawValue,
            ]
            if let attr = try? NSAttributedString(data: data, options: options, documentAttributes: nil) {
                let trimmed = attr.string.trimmingCharacters(in: .whitespacesAndNewlines)
                return trimmed.isEmpty ? nil : trimmed
            }
            return nil
        }
        let html = String(data: data, encoding: .utf8) ?? String(decoding: data, as: UTF8.self)
        let stripped = stripHTMLToPlainText(html)
        return stripped.isEmpty ? nil : stripped
    }

    nonisolated private static func stripHTMLToPlainText(_ html: String) -> String {
        var text = html
        let blockStripPatterns = [
            #"(?is)<script\b[^>]*>.*?</script>"#,
            #"(?is)<style\b[^>]*>.*?</style>"#,
            #"(?is)<!--.*?-->"#,
        ]
        for pattern in blockStripPatterns {
            if let regex = try? NSRegularExpression(pattern: pattern) {
                let range = NSRange(text.startIndex..<text.endIndex, in: text)
                text = regex.stringByReplacingMatches(in: text, range: range, withTemplate: "")
            }
        }
        if let brRegex = try? NSRegularExpression(pattern: #"(?i)<(?:br\s*/?|/p|/div|/li|/tr|/h[1-6])>"#) {
            let range = NSRange(text.startIndex..<text.endIndex, in: text)
            text = brRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "\n")
        }
        if let tagRegex = try? NSRegularExpression(pattern: #"<[^>]+>"#) {
            let range = NSRange(text.startIndex..<text.endIndex, in: text)
            text = tagRegex.stringByReplacingMatches(in: text, range: range, withTemplate: "")
        }
        // Decode common HTML entities offline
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

    nonisolated private static func decodeHTMLEntities(_ input: String) -> String {
        guard input.contains("&") else { return input }
        var out = input
        if let numRegex = try? NSRegularExpression(pattern: #"&#(?:x([0-9A-Fa-f]{1,6})|([0-9]{1,7}));"#) {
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

    nonisolated private static func mergeTextSegments(_ segments: [String]) -> String? {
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
