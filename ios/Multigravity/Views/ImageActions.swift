import SwiftUI
import Photos
import LinkPresentation
import UniformTypeIdentifiers

/// 图片「保存 / 分享 / 拷贝」的统一实现，供聊天流 contextMenu、全屏预览器与长图卡片共用。
enum ImageActions {
    enum SaveOutcome {
        case saved
        case denied
        case failed(String)
    }

    // MARK: - Loading

    /// 取得可操作的 UIImage：有远程 URL 时优先拉取清晰预览档（`preview=1`，约几百 KB），失败或无 URL 时回退到内存图或延迟解码的原始数据。
    static func loadImage(_ item: IdentifiableImage) async -> UIImage? {
        if let url = item.url {
            let targetURL = url.isFileURL ? url : APIClient.shared.previewMediaURL(url, mode: .full)
            if let loaded = await loadImage(url: targetURL) {
                return loaded
            }
        }
        if let img = item.image {
            return img
        }
        if let data = item.imageData {
            if let cached = MarkdownImageCache.shared.cachedInlineImage(for: data) {
                return cached
            }
            if let decoded = await MarkdownImageCache.decodeOffMainThread(data: data) {
                MarkdownImageCache.shared.insertInlineImage(decoded, for: data)
                return decoded
            }
        }
        return nil
    }

    static func loadImage(url: URL, maxPixelSize: CGFloat? = nil) async -> UIImage? {
        if let cached = MarkdownImageCache.shared.image(for: url, maxPixelSize: maxPixelSize) { return cached }
        if url.isFileURL {
            if let data = try? Data(contentsOf: url) {
                return await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: maxPixelSize)
            }
            return UIImage(contentsOfFile: url.path)
        }
        var request = URLRequest(url: url)
        request.cachePolicy = .returnCacheDataElseLoad
        request.timeoutInterval = 15
        guard let (data, response) = try? await NetworkTransport.shared.fetchCachedData(for: request) else { return nil }
        if let http = response as? HTTPURLResponse, http.statusCode >= 400 { return nil }
        guard let image = await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: maxPixelSize) else { return nil }
        MarkdownImageCache.shared.insert(image, for: url, maxPixelSize: maxPixelSize)
        return image
    }

    // MARK: - Save

    static func saveToPhotos(_ image: UIImage, fileURL: URL? = nil) async -> SaveOutcome {
        let status = await PHPhotoLibrary.requestAuthorization(for: .addOnly)
        guard status == .authorized || status == .limited else { return .denied }
        do {
            try await PHPhotoLibrary.shared().performChanges {
                if let fileURL, fileURL.isFileURL, FileManager.default.fileExists(atPath: fileURL.path) {
                    PHAssetCreationRequest.forAsset().addResource(with: .photo, fileURL: fileURL, options: nil)
                } else {
                    PHAssetChangeRequest.creationRequestForAsset(from: image)
                }
            }
            return .saved
        } catch {
            return .failed(error.localizedDescription)
        }
    }

    /// SwiftUI 场景：保存并用 HUD + 触觉反馈提示结果。
    @MainActor
    @discardableResult
    static func saveWithFeedback(_ image: UIImage, fileURL: URL? = nil) async -> SaveOutcome {
        let outcome = await saveToPhotos(image, fileURL: fileURL)
        switch outcome {
        case .saved:
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            CopiedHUD.show(String(localized: "已保存到相册"))
        case .denied:
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            presentPermissionAlert()
        case .failed(let message):
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            CopiedHUD.show(String(localized: "保存失败: \(message)"))
        }
        return outcome
    }

    @MainActor
    static func presentPermissionAlert() {
        guard let top = topViewController() else { return }
        let alert = UIAlertController(
            title: String(localized: "需要相册权限"),
            message: String(localized: "请在系统“设置”中允许 Multigravity 访问相册以保存图片。"),
            preferredStyle: .alert
        )
        alert.addAction(UIAlertAction(title: String(localized: "前往设置"), style: .default) { _ in
            if let url = URL(string: UIApplication.openSettingsURLString) {
                UIApplication.shared.open(url)
            }
        })
        alert.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel))
        top.present(alert, animated: true)
    }

    // MARK: - Copy

    @MainActor
    static func copy(_ image: UIImage) {
        UIPasteboard.general.image = image
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已拷贝图片"))
    }

    // MARK: - Share

    @MainActor
    private static var isPreparingShare = false

    @MainActor
    static func share(
        _ image: UIImage,
        title: String? = nil,
        from presenter: UIViewController? = nil,
        sourceView: UIView? = nil,
        onComplete: (@MainActor (Bool) -> Void)? = nil
    ) {
        guard !isPreparingShare else { return }
        let hasExplicitPresenter = (presenter != nil)
        guard let initialHost = presenter ?? topViewController(),
              initialHost.viewIfLoaded?.window != nil,
              !initialHost.isBeingDismissed,
              initialHost.presentedViewController == nil,
              !(initialHost is UIActivityViewController) else {
            return
        }
        isPreparingShare = true

        Task { @MainActor [weak presenter, weak sourceView] in
            defer { isPreparingShare = false }
            let outcome = await Task.detached(priority: .userInitiated) {
                SafeImageActivityItemSource.sweepStaleDirectories()
                return SafeImageActivityItemSource.prepare(image: image, title: title)
            }.value

            let prepared: SafeImageActivityItemSource?
            let failureStage: String?
            let failureCode: String?
            switch outcome {
            case .ready(let source):
                prepared = source
                failureStage = nil
                failureCode = nil
            case .failed(let stage, let code):
                prepared = nil
                failureStage = stage
                failureCode = code
            }

            let resolvedHost: UIViewController? = hasExplicitPresenter ? presenter : topViewController()
            guard let host = resolvedHost,
                  host.viewIfLoaded?.window != nil,
                  !host.isBeingDismissed,
                  host.presentedViewController == nil,
                  !(host is UIActivityViewController) else {
                prepared?.scheduleCleanup(after: 0)
                return
            }

            let pixelSize = SafeImageActivityItemSource.orientedPixelSize(of: image)
            let activityItems: [Any]
            if let prepared {
                activityItems = [prepared]
            } else {
                let stageDesc = failureStage ?? "unknown"
                let codeDesc = failureCode.map { ", code=\($0)" } ?? ""
                DiagnosticLogStore.shared.record(
                    tag: "Share",
                    message: "Temp file staging failed (stage=\(stageDesc)\(codeDesc)); falling back to raw UIImage (\(pixelSize.width)x\(pixelSize.height))",
                    level: "WARN"
                )
                activityItems = [image]
            }

            let controller = UIActivityViewController(activityItems: activityItems, applicationActivities: nil)
            controller.completionWithItemsHandler = { activityType, completed, _, error in
                let activityName = activityType?.rawValue ?? "none"
                if let error {
                    DiagnosticLogStore.shared.recordError(
                        tag: "Share",
                        message: "Image share failed (activity=\(activityName), completed=\(completed), size=\(pixelSize.width)x\(pixelSize.height))",
                        error: error
                    )
                } else {
                    DiagnosticLogStore.shared.record(
                        tag: "Share",
                        message: "Image share finished (activity=\(activityName), completed=\(completed), size=\(pixelSize.width)x\(pixelSize.height))"
                    )
                }
                // Delay temp directory removal so Share Extensions (e.g. WeChat, AirDrop)
                // finish copying the shared fileURL after dismissing the sheet.
                prepared?.scheduleCleanup(after: SafeImageActivityItemSource.cleanupDelaySeconds)
                if let onComplete {
                    let succeeded = completed && error == nil
                    Task { @MainActor in
                        onComplete(succeeded)
                    }
                }
            }
            if let popover = controller.popoverPresentationController {
                let anchor = sourceView ?? host.view
                popover.sourceView = anchor
                popover.sourceRect = CGRect(x: anchor?.bounds.midX ?? 0, y: anchor?.bounds.midY ?? 0, width: 0, height: 0)
                popover.permittedArrowDirections = []
            }
            host.present(controller, animated: true)
        }
    }

    // MARK: - Convenience for SwiftUI menus

    @MainActor
    static func performSave(_ item: IdentifiableImage) {
        Task {
            guard let image = await loadImage(item) else {
                CopiedHUD.show(String(localized: "图片尚未加载完成"))
                return
            }
            await saveWithFeedback(image, fileURL: item.url)
        }
    }

    @MainActor
    static func performShare(_ item: IdentifiableImage) {
        Task {
            guard let image = await loadImage(item) else {
                CopiedHUD.show(String(localized: "图片尚未加载完成"))
                return
            }
            share(image)
        }
    }

    @MainActor
    static func performCopy(_ item: IdentifiableImage) {
        Task {
            guard let image = await loadImage(item) else {
                CopiedHUD.show(String(localized: "图片尚未加载完成"))
                return
            }
            copy(image)
        }
    }

    // MARK: - Top view controller

    @MainActor
    static func topViewController() -> UIViewController? {
        let scene = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive })
            ?? UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        var top = scene?.windows.first(where: { $0.isKeyWindow })?.rootViewController
            ?? scene?.windows.first?.rootViewController
        while let presented = top?.presentedViewController, !presented.isBeingDismissed {
            top = presented
        }
        return top
    }
}

/// 聊天流中图片的统一长按菜单：保存图片 / 分享图片。
struct ImageContextMenu: ViewModifier {
    let item: IdentifiableImage
    let onOpen: () -> Void

    func body(content: Content) -> some View {
        content.contextMenu {
            Button {
                ImageActions.performSave(item)
            } label: {
                Label("保存图片", systemImage: "square.and.arrow.down")
            }
            Button {
                ImageActions.performShare(item)
            } label: {
                Label("分享图片", systemImage: "square.and.arrow.up")
            }
        }
    }
}

extension View {
    func imageContextMenu(item: IdentifiableImage, onOpen: @escaping () -> Void) -> some View {
        modifier(ImageContextMenu(item: item, onOpen: onOpen))
    }
}

/// 将内存 `UIImage` 落盘为临时 `fileURL` 再交给 `UIActivityViewController`：
/// - 拷贝通道（`copyToPasteboard`）：直接交付 `UIImage`，避免剪贴板引用延时清理的临时文件；
/// - 其他非微信渠道（存相册 / AirDrop / 文件等）：交付 100% 原分辨率 PNG 文件；
/// - 微信/腾讯系分享扩展：交付 JPEG 文件并按总像素预算（6 MP）与体积上限（8 MB）温和压缩，
///   在保留竖向长图文字清晰度（~2x-2.6x）的同时大幅降低扩展沙盒的内存与跨进程负载。
nonisolated private final class SafeImageActivityItemSource: NSObject, UIActivityItemSource, @unchecked Sendable {
    enum PrepareOutcome: Sendable {
        case ready(SafeImageActivityItemSource)
        case failed(stage: String, errorCode: String?)
    }

    private struct WeChatJPEGResult: Sendable {
        let url: URL
        let width: Int
        let height: Int
        let bytes: Int
    }

    static let directoryPrefix = "mgy-share-"
    static let cleanupDelaySeconds: TimeInterval = 60
    private static let staleDirectoryMaxAge: TimeInterval = 600
    private static let thumbnailMaxDimension: CGFloat = 300
    private static let weChatMaxTotalPixels: Double = 6_000_000
    private static let weChatMaxDimension: CGFloat = 8192
    private static let weChatMaxFileBytes: Int = 8 * 1024 * 1024
    private static let weChatSmallAlphaPNGMaxPixels: Double = 4_000_000
    private static let weChatSmallAlphaPNGMaxBytes: Int = 4 * 1024 * 1024

    private let image: UIImage
    private let shareDirectory: URL
    private let originalURL: URL
    private let originalFileSize: Int
    private let originalIsJPEG: Bool
    private let hasAlpha: Bool
    private let preferPNGForWeChat: Bool
    private let pixelWidth: Int
    private let pixelHeight: Int
    private let title: String?
    private let thumbnail: UIImage?

    private let encodeLock = NSLock()
    private var didAttemptWeChatJPEG = false
    private var cachedWeChatResult: WeChatJPEGResult?

    private let logLock = NSLock()
    private var loggedActivityKeys: Set<String> = []

    private init(
        image: UIImage,
        shareDirectory: URL,
        originalURL: URL,
        originalFileSize: Int,
        originalIsJPEG: Bool,
        hasAlpha: Bool,
        pixelWidth: Int,
        pixelHeight: Int,
        title: String?,
        thumbnail: UIImage?
    ) {
        self.image = image
        self.shareDirectory = shareDirectory
        self.originalURL = originalURL
        self.originalFileSize = originalFileSize
        self.originalIsJPEG = originalIsJPEG
        self.hasAlpha = hasAlpha
        let totalPixels = Double(pixelWidth) * Double(pixelHeight)
        self.preferPNGForWeChat = hasAlpha
            && !originalIsJPEG
            && totalPixels <= Self.weChatSmallAlphaPNGMaxPixels
            && originalFileSize <= Self.weChatSmallAlphaPNGMaxBytes
        self.pixelWidth = pixelWidth
        self.pixelHeight = pixelHeight
        self.title = title
        self.thumbnail = thumbnail
        super.init()
    }

    static func orientedPixelSize(of image: UIImage) -> (width: Int, height: Int) {
        let w = Int((image.size.width * image.scale).rounded())
        let h = Int((image.size.height * image.scale).rounded())
        if w > 0, h > 0 { return (w, h) }
        if let cg = image.cgImage { return (cg.width, cg.height) }
        return (0, 0)
    }

    private static func errorCodeTag(_ error: Error) -> String {
        let ns = error as NSError
        return "\(ns.domain)(\(ns.code))"
    }

    static func prepare(image: UIImage, title: String?) -> PrepareOutcome {
        let fm = FileManager.default
        let dir = fm.temporaryDirectory.appendingPathComponent("\(directoryPrefix)\(UUID().uuidString)", isDirectory: true)
        do {
            try fm.createDirectory(at: dir, withIntermediateDirectories: true)
        } catch {
            return .failed(stage: "mkdir", errorCode: errorCodeTag(error))
        }

        let size = orientedPixelSize(of: image)
        let alpha = imageHasAlpha(image)

        let encoded: (data: Data, isJPEG: Bool)? = autoreleasepool {
            if let png = image.pngData() {
                return (png, false)
            }
            if let jpg = image.jpegData(compressionQuality: 0.92) {
                return (jpg, true)
            }
            return nil
        }
        guard let encoded else {
            try? fm.removeItem(at: dir)
            return .failed(stage: "encode", errorCode: nil)
        }

        let fileURL = dir.appendingPathComponent(encoded.isJPEG ? "image.jpg" : "image.png")
        do {
            try encoded.data.write(to: fileURL, options: .atomic)
        } catch {
            try? fm.removeItem(at: dir)
            return .failed(stage: "write", errorCode: errorCodeTag(error))
        }

        let thumb: UIImage? = autoreleasepool {
            makeThumbnail(from: image, maxDimension: thumbnailMaxDimension)
        }
        let source = SafeImageActivityItemSource(
            image: image,
            shareDirectory: dir,
            originalURL: fileURL,
            originalFileSize: encoded.data.count,
            originalIsJPEG: encoded.isJPEG,
            hasAlpha: alpha,
            pixelWidth: size.width,
            pixelHeight: size.height,
            title: title,
            thumbnail: thumb
        )
        return .ready(source)
    }

    func scheduleCleanup(after delay: TimeInterval) {
        let dir = shareDirectory
        let remove: @Sendable () -> Void = {
            _ = try? FileManager.default.removeItem(at: dir)
        }
        if delay <= 0 {
            DispatchQueue.global(qos: .utility).async(execute: remove)
        } else {
            DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + delay, execute: remove)
        }
    }

    static func sweepStaleDirectories() {
        let fm = FileManager.default
        let tmp = fm.temporaryDirectory
        guard let entries = try? fm.contentsOfDirectory(
            at: tmp,
            includingPropertiesForKeys: [.contentModificationDateKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let cutoff = Date().addingTimeInterval(-staleDirectoryMaxAge)
        for url in entries where url.lastPathComponent.hasPrefix(directoryPrefix) {
            let modified = (try? url.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast
            if modified < cutoff {
                try? fm.removeItem(at: url)
            }
        }
    }

    // MARK: - UIActivityItemSource

    func activityViewControllerPlaceholderItem(_ activityViewController: UIActivityViewController) -> Any {
        return originalURL
    }

    func activityViewController(
        _ activityViewController: UIActivityViewController,
        dataTypeIdentifierForActivityType activityType: UIActivity.ActivityType?
    ) -> String {
        if Self.isWeChatFamily(activityType), !preferPNGForWeChat {
            return UTType.jpeg.identifier
        }
        return originalIsJPEG ? UTType.jpeg.identifier : UTType.png.identifier
    }

    func activityViewController(
        _ activityViewController: UIActivityViewController,
        itemForActivityType activityType: UIActivity.ActivityType?
    ) -> Any? {
        if activityType == .copyToPasteboard {
            return image
        }
        guard let activityType else {
            return originalURL
        }
        let activityName = activityType.rawValue
        if Self.isWeChatFamily(activityType) {
            if preferPNGForWeChat {
                recordOnce(
                    key: "wechat-png:\(activityName)",
                    message: "Prepared WeChat image (activity=\(activityName), size=\(pixelWidth)x\(pixelHeight), format=png-alpha, bytes=\(originalFileSize))"
                )
                return originalURL
            }
            if let result = cachedOrBuildWeChatJPEG() {
                recordOnce(
                    key: "wechat-jpg:\(activityName)",
                    message: "Prepared WeChat image (activity=\(activityName), orig=\(pixelWidth)x\(pixelHeight), out=\(result.width)x\(result.height), format=jpg, bytes=\(result.bytes))"
                )
                return result.url
            }
            recordOnce(
                key: "wechat-fallback:\(activityName)",
                message: "WeChat JPEG optimization failed; falling back to original file (activity=\(activityName), size=\(pixelWidth)x\(pixelHeight))",
                level: "WARN"
            )
            return originalURL
        }
        recordOnce(
            key: "orig:\(activityName)",
            message: "Prepared image (activity=\(activityName), size=\(pixelWidth)x\(pixelHeight), format=\(originalURL.pathExtension), bytes=\(originalFileSize))"
        )
        return originalURL
    }

    func activityViewControllerLinkMetadata(_ activityViewController: UIActivityViewController) -> LPLinkMetadata? {
        let metadata = LPLinkMetadata()
        if let title, !title.isEmpty {
            metadata.title = title
        }
        if let thumbnail {
            metadata.iconProvider = NSItemProvider(object: thumbnail)
            metadata.imageProvider = NSItemProvider(object: thumbnail)
        }
        return metadata
    }

    // MARK: - Helpers

    private func recordOnce(key: String, message: String, level: String = "INFO") {
        logLock.lock()
        let inserted = loggedActivityKeys.insert(key).inserted
        logLock.unlock()
        guard inserted else { return }
        Task { @MainActor in
            DiagnosticLogStore.shared.record(tag: "Share", message: message, level: level)
        }
    }

    private func cachedOrBuildWeChatJPEG() -> WeChatJPEGResult? {
        encodeLock.lock()
        defer { encodeLock.unlock() }
        if didAttemptWeChatJPEG {
            return cachedWeChatResult
        }
        let built = buildWeChatJPEG()
        cachedWeChatResult = built
        didAttemptWeChatJPEG = true
        return built
    }

    private static func isWeChatFamily(_ activityType: UIActivity.ActivityType?) -> Bool {
        guard let raw = activityType?.rawValue.lowercased() else { return false }
        return raw.contains("tencent")
            || raw.contains(".xin.")
            || raw.hasSuffix(".xin")
            || raw.contains("wechat")
            || raw.contains("weixin")
    }

    private static func imageHasAlpha(_ image: UIImage) -> Bool {
        guard let alpha = image.cgImage?.alphaInfo else { return false }
        switch alpha {
        case .first, .last, .premultipliedFirst, .premultipliedLast, .alphaOnly:
            return true
        case .none, .noneSkipFirst, .noneSkipLast:
            return false
        @unknown default:
            return false
        }
    }

    private func buildWeChatJPEG() -> WeChatJPEGResult? {
        guard pixelWidth > 0, pixelHeight > 0 else { return nil }
        let w = CGFloat(pixelWidth)
        let h = CGFloat(pixelHeight)
        let totalPixels = Double(w) * Double(h)

        var factor: CGFloat = 1.0
        if totalPixels > Self.weChatMaxTotalPixels {
            factor = min(factor, CGFloat(sqrt(Self.weChatMaxTotalPixels / totalPixels)))
        }
        let maxSide = max(w, h)
        if maxSide > Self.weChatMaxDimension {
            factor = min(factor, Self.weChatMaxDimension / maxSide)
        }

        var targetW = max(1, Int((w * factor).rounded()))
        var targetH = max(1, Int((h * factor).rounded()))
        var encoded: Data? = autoreleasepool {
            let candidate: UIImage
            if factor < 0.999 || hasAlpha {
                candidate = Self.renderOpaqueStandardImage(image, pixelWidth: targetW, pixelHeight: targetH, fillWhite: hasAlpha)
            } else {
                candidate = image
            }
            let qualities: [CGFloat] = [0.88, 0.80, 0.72, 0.60]
            var best: Data?
            for q in qualities {
                let data: Data? = autoreleasepool { candidate.jpegData(compressionQuality: q) }
                if let data {
                    best = data
                    if data.count <= Self.weChatMaxFileBytes {
                        break
                    }
                }
            }
            return best
        }

        if let current = encoded, current.count > Self.weChatMaxFileBytes {
            targetW = max(1, Int((CGFloat(targetW) * 0.75).rounded()))
            targetH = max(1, Int((CGFloat(targetH) * 0.75).rounded()))
            let smaller: Data? = autoreleasepool {
                let candidate = Self.renderOpaqueStandardImage(image, pixelWidth: targetW, pixelHeight: targetH, fillWhite: hasAlpha)
                return candidate.jpegData(compressionQuality: 0.72)
            }
            if let smaller {
                encoded = smaller
            }
        }

        guard let finalData = encoded else { return nil }
        let wechatURL = shareDirectory.appendingPathComponent("wechat.jpg")
        do {
            try finalData.write(to: wechatURL, options: .atomic)
            return WeChatJPEGResult(url: wechatURL, width: targetW, height: targetH, bytes: finalData.count)
        } catch {
            return nil
        }
    }

    private static func renderOpaqueStandardImage(
        _ image: UIImage,
        pixelWidth: Int,
        pixelHeight: Int,
        fillWhite: Bool
    ) -> UIImage {
        let targetSize = CGSize(width: pixelWidth, height: pixelHeight)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        format.preferredRange = .standard
        return UIGraphicsImageRenderer(size: targetSize, format: format).image { ctx in
            if fillWhite {
                UIColor.white.setFill()
                ctx.fill(CGRect(origin: .zero, size: targetSize))
            }
            image.draw(in: CGRect(origin: .zero, size: targetSize))
        }
    }

    private static func makeThumbnail(from image: UIImage, maxDimension: CGFloat) -> UIImage? {
        let size = orientedPixelSize(of: image)
        guard size.width > 0, size.height > 0 else { return nil }
        let longest = CGFloat(max(size.width, size.height))
        let ratio = min(1, maxDimension / longest)
        let targetW = max(1, Int((CGFloat(size.width) * ratio).rounded()))
        let targetH = max(1, Int((CGFloat(size.height) * ratio).rounded()))
        let targetSize = CGSize(width: targetW, height: targetH)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = !imageHasAlpha(image)
        format.preferredRange = .standard
        return UIGraphicsImageRenderer(size: targetSize, format: format).image { _ in
            image.draw(in: CGRect(origin: .zero, size: targetSize))
        }
    }
}
