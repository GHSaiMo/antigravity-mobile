import PhotosUI
import UIKit
import UniformTypeIdentifiers

/// Out-of-process system privacy photo picker bridge (`PHPickerViewController`).
/// Initialized strictly WITHOUT `PHPhotoLibrary.shared()` so iOS runs in sandboxed privacy mode
/// and never requests full or limited Photo Library read permissions.
@MainActor
public final class ZLPhotoPickerBridge: NSObject, PHPickerViewControllerDelegate {
    public static let shared = ZLPhotoPickerBridge()

    private var onImagesPicked: (([UIImage]) -> Void)?
    private var onVideosPicked: (([URL]) -> Void)?
    private var maxImageSlotsForSession: Int = 10
    private var maxVideoSlotsForSession: Int = 5

    private override init() {
        super.init()
    }

    public func present(maxCount: Int = 10, onImagesPicked: @escaping ([UIImage]) -> Void) {
        presentMedia(
            maxImageSlots: maxCount,
            maxVideoSlots: 0,
            onImagesPicked: onImagesPicked,
            onVideosPicked: { _ in }
        )
    }

    /// Presents the sandboxed system `PHPickerViewController` supporting both photos and videos
    /// without requesting full Photo Library permissions.
    public func presentMedia(
        maxImageSlots: Int,
        maxVideoSlots: Int,
        onImagesPicked: @escaping ([UIImage]) -> Void,
        onVideosPicked: @escaping ([URL]) -> Void
    ) {
        let clampedImages = max(0, maxImageSlots)
        let clampedVideos = max(0, maxVideoSlots)
        let totalLimit = clampedImages + clampedVideos
        guard totalLimit > 0 else { return }

        self.maxImageSlotsForSession = clampedImages
        self.maxVideoSlotsForSession = clampedVideos
        self.onImagesPicked = onImagesPicked
        self.onVideosPicked = onVideosPicked

        presentWhenReady { [weak self] topVC in
            guard let self else { return }
            var config = PHPickerConfiguration()
            if clampedImages > 0 && clampedVideos > 0 {
                config.filter = .any(of: [.images, .videos])
            } else if clampedVideos > 0 {
                config.filter = .videos
            } else {
                config.filter = .images
            }
            config.selectionLimit = min(10, totalLimit)
            config.selection = .ordered
            config.preferredAssetRepresentationMode = .current

            let picker = PHPickerViewController(configuration: config)
            picker.delegate = self
            topVC.present(picker, animated: true)
        }
    }

    nonisolated public func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
        Task { @MainActor in
            picker.dismiss(animated: true)
            let imageCallback = self.onImagesPicked
            let videoCallback = self.onVideosPicked
            let imageCap = self.maxImageSlotsForSession
            let videoCap = self.maxVideoSlotsForSession
            self.onImagesPicked = nil
            self.onVideosPicked = nil
            guard !results.isEmpty else { return }

            let loaded = await Self.loadMediaInOrder(from: results, maxImages: imageCap, maxVideos: videoCap)
            if !loaded.images.isEmpty, let imageCallback {
                imageCallback(loaded.images)
            }
            if !loaded.videoURLs.isEmpty, let videoCallback {
                videoCallback(loaded.videoURLs)
            }
        }
    }

    private static func loadMediaInOrder(
        from results: [PHPickerResult],
        maxImages: Int,
        maxVideos: Int
    ) async -> (images: [UIImage], videoURLs: [URL]) {
        var images: [UIImage] = []
        var videoURLs: [URL] = []
        for item in results {
            let provider = item.itemProvider
            if provider.hasItemConformingToTypeIdentifier(UTType.movie.identifier) {
                guard videoURLs.count < maxVideos else { continue }
                if let url = await loadSingleVideoURL(from: provider) {
                    videoURLs.append(url)
                }
            } else {
                guard images.count < maxImages else { continue }
                if let img = await loadSingleImage(from: provider) {
                    images.append(img)
                }
            }
        }
        return (images, videoURLs)
    }

    private static func loadSingleVideoURL(from provider: NSItemProvider) async -> URL? {
        let typeId: String
        if provider.hasItemConformingToTypeIdentifier(UTType.mpeg4Movie.identifier) {
            typeId = UTType.mpeg4Movie.identifier
        } else if provider.hasItemConformingToTypeIdentifier(UTType.quickTimeMovie.identifier) {
            typeId = UTType.quickTimeMovie.identifier
        } else {
            typeId = UTType.movie.identifier
        }
        let suggestedBase = provider.suggestedName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return await withCheckedContinuation { cont in
            var resumed = false
            _ = provider.loadFileRepresentation(forTypeIdentifier: typeId) { url, _ in
                guard !resumed else { return }
                resumed = true
                guard let url else {
                    cont.resume(returning: nil)
                    return
                }
                let stagingDir = FileManager.default.temporaryDirectory
                    .appendingPathComponent("mgy-picked-videos", isDirectory: true)
                    .appendingPathComponent(UUID().uuidString, isDirectory: true)
                do {
                    try FileManager.default.createDirectory(at: stagingDir, withIntermediateDirectories: true)
                    let ext = url.pathExtension.isEmpty ? "mov" : url.pathExtension
                    let rawName: String
                    if !suggestedBase.isEmpty {
                        rawName = (suggestedBase as NSString).pathExtension.isEmpty
                            ? "\(suggestedBase).\(ext)"
                            : suggestedBase
                    } else if !url.lastPathComponent.isEmpty {
                        rawName = url.lastPathComponent
                    } else {
                        rawName = "video_\(Int(Date().timeIntervalSince1970)).\(ext)"
                    }
                    let target = stagingDir.appendingPathComponent(rawName)
                    if FileManager.default.fileExists(atPath: target.path) {
                        try? FileManager.default.removeItem(at: target)
                    }
                    try FileManager.default.copyItem(at: url, to: target)
                    cont.resume(returning: target)
                } catch {
                    try? FileManager.default.removeItem(at: stagingDir)
                    cont.resume(returning: nil)
                }
            }
        }
    }

    private static func loadSingleImage(from provider: NSItemProvider) async -> UIImage? {
        if provider.canLoadObject(ofClass: UIImage.self) {
            let objImage: UIImage? = await withCheckedContinuation { cont in
                var resumed = false
                _ = provider.loadObject(ofClass: UIImage.self) { object, _ in
                    if !resumed {
                        resumed = true
                        cont.resume(returning: object as? UIImage)
                    }
                }
            }
            if let objImage {
                return objImage
            }
        }
        if provider.hasItemConformingToTypeIdentifier(UTType.image.identifier) {
            return await withCheckedContinuation { cont in
                var resumed = false
                _ = provider.loadDataRepresentation(forTypeIdentifier: UTType.image.identifier) { data, _ in
                    if !resumed {
                        resumed = true
                        cont.resume(returning: data.flatMap(UIImage.init(data:)))
                    }
                }
            }
        }
        return nil
    }

    fileprivate func presentWhenReady(attempt: Int = 0, block: @escaping @MainActor (UIViewController) -> Void) {
        if let topVC = Self.stableTopViewController() {
            block(topVC)
        } else if attempt < 12 {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.06) { [weak self] in
                self?.presentWhenReady(attempt: attempt + 1, block: block)
            }
        }
    }

    static func stableTopViewController() -> UIViewController? {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let activeScene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first
        guard let window = activeScene?.windows.first(where: { $0.isKeyWindow }) ?? activeScene?.windows.first,
              var top = window.rootViewController else {
            return nil
        }
        while let presented = top.presentedViewController {
            if presented.isBeingDismissed {
                return nil
            }
            top = presented
        }
        if top.isBeingDismissed {
            return nil
        }
        return top
    }
}

/// Out-of-process system document picker bridge filtered by category `UTType`s.
@MainActor
public final class SystemDocumentPickerBridge: NSObject, UIDocumentPickerDelegate {
    public static let shared = SystemDocumentPickerBridge()

    private var onFilesPicked: (([URL]) -> Void)?

    private override init() {
        super.init()
    }

    public func present(
        contentTypes: [UTType],
        allowsMultipleSelection: Bool = true,
        onFilesPicked: @escaping ([URL]) -> Void
    ) {
        self.onFilesPicked = onFilesPicked
        let effectiveTypes = contentTypes.isEmpty ? [UTType.item] : contentTypes

        presentWhenReady { [weak self] topVC in
            guard let self else { return }
            let picker = UIDocumentPickerViewController(forOpeningContentTypes: effectiveTypes, asCopy: true)
            picker.allowsMultipleSelection = allowsMultipleSelection
            picker.delegate = self
            topVC.present(picker, animated: true)
        }
    }

    nonisolated public func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        Task { @MainActor in
            let callback = self.onFilesPicked
            self.onFilesPicked = nil
            guard !urls.isEmpty else { return }
            callback?(urls)
        }
    }

    nonisolated public func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        Task { @MainActor in
            self.onFilesPicked = nil
        }
    }

    private func presentWhenReady(attempt: Int = 0, block: @escaping @MainActor (UIViewController) -> Void) {
        if let topVC = ZLPhotoPickerBridge.stableTopViewController() {
            block(topVC)
        } else if attempt < 12 {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.06) { [weak self] in
                self?.presentWhenReady(attempt: attempt + 1, block: block)
            }
        }
    }
}
