import Foundation
import ImageIO
import os
import UIKit
import UniformTypeIdentifiers

/// Lightweight Share Extension entry point.
///
/// Accepts web URLs, webpages, plain/rich text, images (single & multi-select),
/// videos, audio/voice memos, PDFs, contacts/calendar items, archives (including WeChat `.zip`),
/// and arbitrary files. Payloads are streamed directly into the shared App Group container
/// (staying well below the ~120 MB extension Jetsam limit) and handed off to `Multigravity` via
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
        let diagnostics = SharePayloadExtractor.DiagnosticRecorder()
        let diagnosticURL = ShareExtensionHandoff.diagnosticFileURL()

        let items = (extensionContext?.inputItems as? [NSExtensionItem]) ?? []
        guard !items.isEmpty else {
            diagnostics.record("empty_input_items")
            if let diagnosticURL {
                SharePayloadExtractor.writeDiagnosticReport(
                    to: diagnosticURL,
                    itemCount: 0,
                    attachmentCount: 0,
                    recorder: diagnostics
                )
            }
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
        var totalAttachments = 0

        for (itemIdx, item) in items.enumerated() {
            let itemTitle = item.attributedTitle?.string.trimmingCharacters(in: .whitespacesAndNewlines)
            let itemBody = item.attributedContentText?.string.trimmingCharacters(in: .whitespacesAndNewlines)
            var itemTexts: [String] = []
            var itemURLs: [String] = []

            let attachments = item.attachments ?? []
            totalAttachments += attachments.count
            diagnostics.record("item[\(itemIdx)] attachments=\(attachments.count) hasTitle=\(!(itemTitle?.isEmpty ?? true)) hasBody=\(!(itemBody?.isEmpty ?? true))")
            for provider in attachments {
                let result = await SharePayloadExtractor.extractProvider(
                    provider,
                    filesDir: filesDir,
                    fileIndex: &fileIndex,
                    canAddFile: collectedFiles.count < ShareExtensionHandoff.maxFilesPerBatch,
                    diagnostics: diagnostics,
                    imageFallback: { provider, destDir, idx in
                        await Self.copyImageFallback(provider: provider, destDir: destDir, index: idx)
                    },
                    rtfLoader: { data in
                        await Self.loadRTFDataAsPlain(data)
                    }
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

        let mergedText = SharePayloadExtractor.mergeTextSegments(collectedTexts)
        guard mergedText != nil || !collectedFiles.isEmpty else {
            try? fm.removeItem(at: batchDir)
            if let diagnosticURL {
                SharePayloadExtractor.writeDiagnosticReport(
                    to: diagnosticURL,
                    itemCount: items.count,
                    attachmentCount: totalAttachments,
                    recorder: diagnostics
                )
            }
            Self.logger.warning("ShareExtension failed to recognize payload; items=\(items.count, privacy: .public) attachments=\(totalAttachments, privacy: .public)")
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

        if let diagnosticURL {
            SharePayloadExtractor.clearDiagnosticReport(at: diagnosticURL)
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

    // MARK: - UIKit-Specific Helpers

    @MainActor
    private static func loadRTFDataAsPlain(_ data: Data) -> String? {
        let options: [NSAttributedString.DocumentReadingOptionKey: Any] = [
            .documentType: NSAttributedString.DocumentType.rtf,
            .characterEncoding: String.Encoding.utf8.rawValue,
        ]
        guard let attr = try? NSAttributedString(data: data, options: options, documentAttributes: nil) else {
            return nil
        }
        let trimmed = attr.string.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    nonisolated private static func copyImageFallback(
        provider: NSItemProvider,
        destDir: URL,
        index: Int
    ) async -> ShareExtensionHandoff.FileEntry? {
        let suggestedName = provider.suggestedName
        let concreteExt = SharePayloadExtractor.preferredConcreteType(in: provider, conformingTo: .image)
            .flatMap { UTType($0)?.preferredFilenameExtension } ?? "jpg"

        return await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: UTType.image.identifier, options: nil) { item, _ in
                if let url = item as? URL, url.isFileURL {
                    let entry = SharePayloadExtractor.copyLocalFileURL(
                        url,
                        suggestedName: suggestedName,
                        destDir: destDir,
                        index: index
                    )
                    continuation.resume(returning: entry)
                    return
                }
                if let data = item as? Data, !data.isEmpty {
                    let displayName = SharePayloadExtractor.sanitizeFileName(
                        suggestedName,
                        defaultStem: "image",
                        fallbackExtension: concreteExt
                    )
                    let byteCount = Int64(data.count)
                    if byteCount > ShareExtensionHandoff.effectiveMaxCopyBytes {
                        continuation.resume(returning: ShareExtensionHandoff.FileEntry(
                            storedName: "",
                            originalName: displayName,
                            isImage: true,
                            oversizedBytes: byteCount
                        ))
                        return
                    }
                    let storedName = "\(index)-\(displayName)"
                    let targetURL = destDir.appendingPathComponent(storedName)
                    guard ShareExtensionHandoff.isPathContained(targetURL, inside: destDir, resolveSymlinks: false) else {
                        continuation.resume(returning: nil)
                        return
                    }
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

            let displayName = SharePayloadExtractor.sanitizeFileName(baseName, defaultStem: "image", fallbackExtension: ext)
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
        let displayName = SharePayloadExtractor.sanitizeFileName(baseName, defaultStem: "image", fallbackExtension: "jpg")
        let storedName = "\(index)-\(displayName)"
        let targetURL = destDir.appendingPathComponent(storedName)
        guard (try? jpeg.write(to: targetURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])) != nil else { return nil }
        return ShareExtensionHandoff.FileEntry(
            storedName: storedName,
            originalName: displayName,
            isImage: true
        )
    }
}
