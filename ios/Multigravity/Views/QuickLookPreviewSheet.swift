import SwiftUI
import QuickLook
import QuickLookThumbnailing
import SafariServices
import WebKit
import Photos
import LinkPresentation
import AVKit
import AVFoundation
import Combine
import CryptoKit

// MARK: - Native QuickLook Presentation Sheet (PPTX, DOCX, XLSX, PDF, KEY, SVG, Images, Videos)

public struct QuickLookPreviewSheet: View {
    public let url: URL
    public let title: String
    public let onDismiss: () -> Void
    @Environment(\.displayScale) private var displayScale
    @State private var isSavingPhoto: Bool = false
    @State private var isShowingDocumentPicker: Bool = false
    @State private var toastSuccessMessage: String? = nil
    @State private var toastErrorMessage: String? = nil
    @State private var showMarkdownSource: Bool = false
    @State private var compactSheetHeight: CGFloat = 312
    @State private var retainedCacheURL: URL? = nil

    private static let compactDeliveryArchiveOrCadExtensions: Set<String> = [
        "dwg", "dxf",
        "zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz4", "cab",
        "apk", "xapk", "apks", "apkm", "aab", "ipa",
        "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
        "iso", "img", "jar", "war", "vsix", "crx", "xpi",
        "mobi", "azw3", "fb2", "djvu", "cbz", "cbr",
        "stl", "step", "stp", "iges", "igs", "fbx", "glb", "gltf", "obj", "blend", "3mf",
        "psd", "ai", "sketch", "fig", "xd", "indd",
        "db", "sqlite", "sqlite3", "parquet",
        "mrs", "srs", "har", "pcap", "pcapng",
        "ttf", "otf", "woff", "woff2"
    ]

    public static func usesCompactDeliverySheet(for url: URL) -> Bool {
        guard url.isFileURL else { return false }
        if isRasterImageStatic(url: url)
            || isVideoStatic(url: url)
            || isNotebookStatic(url: url)
            || isMarkdownStatic(url: url)
            || isPDFStatic(url: url)
            || LocalFileLinkRouter.isPlainTextConfigFile(url) {
            return false
        }
        let ext = resolvedExtension(for: url)
        if compactDeliveryArchiveOrCadExtensions.contains(ext) {
            return true
        }
        return !QLPreviewController.canPreview(url as NSURL)
    }

    private static func resolvedExtension(for url: URL) -> String {
        let direct = url.pathExtension.lowercased()
        if !direct.isEmpty { return direct }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let clean = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(uri)
            return (clean as NSString).pathExtension.lowercased()
        }
        return ""
    }

    private static func isRasterImageStatic(url: URL) -> Bool {
        let rasterExtensions: Set<String> = ["png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "tiff", "tif"]
        return rasterExtensions.contains(resolvedExtension(for: url))
    }

    private static func isVideoStatic(url: URL) -> Bool {
        let videoExtensions: Set<String> = ["mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "ts", "flv"]
        return videoExtensions.contains(resolvedExtension(for: url))
    }

    private static func isNotebookStatic(url: URL) -> Bool {
        resolvedExtension(for: url) == "ipynb"
    }

    private static func isMarkdownStatic(url: URL) -> Bool {
        let mdExtensions: Set<String> = ["md", "markdown", "rmd", "rmarkdown", "tex", "latex"]
        return mdExtensions.contains(resolvedExtension(for: url))
    }

    private static func isPDFStatic(url: URL) -> Bool {
        resolvedExtension(for: url) == "pdf"
    }

    private var isCompactDelivery: Bool {
        Self.usesCompactDeliverySheet(for: url)
    }
    
    public init(url: URL, title: String = "", onDismiss: @escaping () -> Void) {
        self.url = url
        let fallback = url.lastPathComponent.removingPercentEncoding ?? url.lastPathComponent
        self.title = title.isEmpty ? fallback : title
        self.onDismiss = onDismiss
    }
    
    @ViewBuilder
    private var saveButton: some View {
        if isRasterImage(url: url) {
            Menu {
                Button(action: saveToPhotosAlbum) {
                    Label("保存到相册", systemImage: "photo")
                }
                Button(action: openDocumentExporter) {
                    Label("存储到“文件”", systemImage: "folder")
                }
            } label: {
                if isSavingPhoto {
                    ProgressView()
                        .scaleEffect(0.8)
                } else {
                    Image(systemName: "square.and.arrow.down")
                        .font(.system(size: 16, weight: .semibold))
                }
            } primaryAction: {
                saveToPhotosAlbum()
            }
            .disabled(isSavingPhoto)
            .accessibilityLabel("保存到相册或文件")
        } else if isSVG(url: url) {
            Menu {
                Button(action: openDocumentExporter) {
                    Label("存储到“文件”", systemImage: "folder")
                }
                Button(action: saveSVGAsImageToPhotos) {
                    Label("保存到相册", systemImage: "photo")
                }
            } label: {
                if isSavingPhoto {
                    ProgressView()
                        .scaleEffect(0.8)
                } else {
                    Image(systemName: "square.and.arrow.down")
                        .font(.system(size: 16, weight: .semibold))
                }
            } primaryAction: {
                openDocumentExporter()
            }
            .disabled(isSavingPhoto)
            .accessibilityLabel("保存到文件或相册")
        } else if isWebM(url: url) {
            Button(action: openDocumentExporter) {
                Image(systemName: "square.and.arrow.down")
                    .font(.system(size: 16, weight: .semibold))
            }
            .accessibilityLabel("存储 WebM 录屏到“文件”")
        } else if isVideo(url: url) {
            Menu {
                Button(action: saveVideoToPhotosAlbum) {
                    Label("保存到相册", systemImage: "video")
                }
                Button(action: openDocumentExporter) {
                    Label("存储到“文件”", systemImage: "folder")
                }
            } label: {
                if isSavingPhoto {
                    ProgressView()
                        .scaleEffect(0.8)
                } else {
                    Image(systemName: "square.and.arrow.down")
                        .font(.system(size: 16, weight: .semibold))
                }
            } primaryAction: {
                saveVideoToPhotosAlbum()
            }
            .disabled(isSavingPhoto)
            .accessibilityLabel("保存视频到相册或文件")
        } else {
            Button(action: openDocumentExporter) {
                Image(systemName: "square.and.arrow.down")
                    .font(.system(size: 16, weight: .semibold))
            }
            .accessibilityLabel("存储到“文件”")
        }
    }
    
    public var body: some View {
        Group {
            if isCompactDelivery {
                QuickLookUnsupportedFileView(
                    url: url,
                    title: title,
                    onSaveToFiles: openDocumentExporter,
                    onShare: {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        presentNativeFileShare()
                    }
                )
                .background(
                    GeometryReader { proxy in
                        Color.clear
                            .preference(key: CompactDeliveryHeightPreferenceKey.self, value: proxy.size.height)
                    }
                )
                .onPreferenceChange(CompactDeliveryHeightPreferenceKey.self) { measured in
                    guard measured > 0 else { return }
                    let clamped = min(max(ceil(measured), 268), 440)
                    if abs(clamped - compactSheetHeight) > 1 {
                        compactSheetHeight = clamped
                    }
                }
            } else {
                NavigationStack {
                    Group {
                        if isRasterImage(url: url) {
                            HighResolutionImageViewer(url: url)
                                .ignoresSafeArea(edges: .bottom)
                        } else if isVideo(url: url) {
                            NativeVideoPlayerViewer(url: url)
                                .ignoresSafeArea(edges: .bottom)
                        } else if isNotebook(url: url) {
                            NotebookPreviewView(url: url)
                        } else if isMarkdown(url: url) && !showMarkdownSource {
                            QuickLookMarkdownPreviewView(url: url)
                        } else if isPDF(url: url) {
                            PdfDocumentPreviewView(url: url)
                                .ignoresSafeArea(edges: .bottom)
                        } else if LocalFileLinkRouter.isPlainTextConfigFile(url) {
                            QuickLookPlainTextPreviewView(
                                url: url,
                                title: title,
                                onSaveToFiles: openDocumentExporter,
                                onShare: {
                                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                    presentNativeFileShare()
                                }
                            )
                        } else {
                            QuickLookControllerRepresentable(url: url)
                                .ignoresSafeArea(edges: .bottom)
                        }
                    }
                    .navigationTitle(title)
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .topBarLeading) {
                            saveButton
                        }
                        ToolbarItemGroup(placement: .topBarTrailing) {
                            if isMarkdown(url: url) {
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    showMarkdownSource.toggle()
                                } label: {
                                    Image(systemName: showMarkdownSource ? "doc.richtext" : "chevron.left.forwardslash.chevron.right")
                                        .font(.system(size: 15, weight: .semibold))
                                }
                                .accessibilityLabel(showMarkdownSource ? String(localized: "文档详情") : String(localized: "查看源码"))
                            }
                            if url.isFileURL {
                                Button {
                                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                    presentNativeFileShare()
                                } label: {
                                    Image(systemName: "square.and.arrow.up")
                                        .font(.system(size: 16, weight: .semibold))
                                }
                                .accessibilityLabel("分享")
                            } else {
                                ShareLink(item: url, preview: SharePreview(title)) {
                                    Image(systemName: "square.and.arrow.up")
                                        .font(.system(size: 16, weight: .semibold))
                                }
                                .accessibilityLabel("分享")
                            }
                        }
                    }
                }
            }
        }
        .modifier(CompactDeliveryDetentModifier(enabled: isCompactDelivery, height: compactSheetHeight))
        .sheet(isPresented: $isShowingDocumentPicker) {
            DocumentExporterRepresentable(url: preparedExportURL()) { _ in
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                showSuccessToast(String(localized: "已保存至“文件”"))
            }
        }
        .onAppear {
            retainCacheLease(for: url)
        }
        .onChange(of: url) { _, newURL in
            showMarkdownSource = false
            retainCacheLease(for: newURL)
        }
        .onDisappear {
            releaseCacheLease()
        }
        .overlay(alignment: .center) {
            toastOverlay
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.78), value: toastSuccessMessage)
        .animation(.spring(response: 0.3, dampingFraction: 0.78), value: toastErrorMessage)
    }
    
    @ViewBuilder
    private var toastOverlay: some View {
        if let msg = toastSuccessMessage {
            VStack(spacing: 12) {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 40, weight: .semibold))
                    .foregroundColor(.green)
                Text(msg)
                    .font(.system(size: 14.5, weight: .medium))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 20)
            .background(.ultraThinMaterial)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
            )
            .shadow(color: Color.black.opacity(0.18), radius: 20, x: 0, y: 8)
            .transition(.scale(scale: 0.85).combined(with: .opacity))
        } else if let err = toastErrorMessage {
            VStack(spacing: 12) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 40, weight: .semibold))
                    .foregroundColor(.orange)
                Text(err)
                    .font(.system(size: 14.5, weight: .medium))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 20)
            .background(.ultraThinMaterial)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
            )
            .shadow(color: Color.black.opacity(0.18), radius: 20, x: 0, y: 8)
            .transition(.scale(scale: 0.85).combined(with: .opacity))
        }
    }
    
    private func showSuccessToast(_ msg: String) {
        toastSuccessMessage = msg
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.6) {
            if toastSuccessMessage == msg {
                toastSuccessMessage = nil
            }
        }
    }
    
    private func showErrorToast(_ msg: String) {
        toastErrorMessage = msg
        DispatchQueue.main.asyncAfter(deadline: .now() + 3.0) {
            if toastErrorMessage == msg {
                toastErrorMessage = nil
            }
        }
    }

    /// Stages a clean-named hardlink/copy (e.g. `claude_shadowrocket_v2.conf` instead of the internal
    /// hash-suffixed cache name) in `tmp/mgy-file-export/` so Files export and third-party share targets
    /// (such as Shadowrocket / OpenVPN / Surge) receive the original filename and extension.
    private func preparedExportURL() -> URL {
        guard url.isFileURL else { return url }
        let desiredName = LocalFileLinkRouter.sanitizedExportFileName(title: title, sourceURL: url)
        guard !desiredName.isEmpty, desiredName != url.lastPathComponent else {
            return url
        }
        let digest = SHA256.hash(data: Data("\(url.path)|\(desiredName)".utf8))
        let hashPrefix = digest.compactMap { String(format: "%02x", $0) }.prefix(8).joined()
        let stageDir = FileManager.default.temporaryDirectory
            .appendingPathComponent("mgy-file-export", isDirectory: true)
            .appendingPathComponent(hashPrefix, isDirectory: true)
        let stagedURL = stageDir.appendingPathComponent(desiredName)
        do {
            try FileManager.default.createDirectory(at: stageDir, withIntermediateDirectories: true)
            if FileManager.default.fileExists(atPath: stagedURL.path) {
                try? FileManager.default.removeItem(at: stagedURL)
            }
            do {
                try FileManager.default.linkItem(at: url, to: stagedURL)
            } catch {
                try FileManager.default.copyItem(at: url, to: stagedURL)
            }
            return stagedURL
        } catch {
            return url
        }
    }

    private func retainCacheLease(for targetURL: URL) {
        if retainedCacheURL == targetURL { return }
        if let previous = retainedCacheURL {
            DocumentCacheManager.shared.releaseActiveURL(previous)
        }
        if targetURL.isFileURL {
            DocumentCacheManager.shared.retainActiveURL(targetURL)
            retainedCacheURL = targetURL
        } else {
            retainedCacheURL = nil
        }
    }

    private func releaseCacheLease() {
        if let previous = retainedCacheURL {
            DocumentCacheManager.shared.releaseActiveURL(previous)
            retainedCacheURL = nil
        }
    }

    private func openDocumentExporter() {
        if url.isFileURL && !FileManager.default.fileExists(atPath: url.path) {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            showErrorToast(String(localized: "无法读取文件：\(title)"))
            return
        }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isShowingDocumentPicker = true
    }

    @MainActor
    private func presentNativeFileShare() {
        if url.isFileURL && !FileManager.default.fileExists(atPath: url.path) {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            showErrorToast(String(localized: "无法读取文件：\(title)"))
            return
        }
        let exportURL = preparedExportURL()
        let items: [Any] = isRasterImage(url: url)
            ? [ImageActivityItemSource(fileURL: exportURL, title: title)]
            : [exportURL]
        NativeSharePresenter.shareItems(items)
    }
    
    private func isRasterImage(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        let rasterExtensions = ["png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "tiff", "tif"]
        if rasterExtensions.contains(ext) { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let uriExt = (uri as NSString).pathExtension.lowercased()
            if rasterExtensions.contains(uriExt) { return true }
        }
        return false
    }
    
    private func isSVG(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        if ext == "svg" { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            return (uri as NSString).pathExtension.lowercased() == "svg"
        }
        return false
    }

    private func isMarkdown(url: URL) -> Bool {
        let mdExtensions: Set<String> = ["md", "markdown", "rmd", "rmarkdown", "tex", "latex"]
        if mdExtensions.contains(url.pathExtension.lowercased()) { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let clean = uri.split(separator: "#", maxSplits: 1).first
                .flatMap { $0.split(separator: "?", maxSplits: 1).first }
                .map(String.init) ?? uri
            if mdExtensions.contains((clean as NSString).pathExtension.lowercased()) { return true }
        }
        return false
    }

    private func isNotebook(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        if ext == "ipynb" { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            return (uri as NSString).pathExtension.lowercased() == "ipynb"
        }
        return false
    }

    private func isPDF(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        if ext == "pdf" { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            return (uri as NSString).pathExtension.lowercased() == "pdf"
        }
        return false
    }
    
    private func isVideo(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        let videoExtensions = ["mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "ts", "flv"]
        if videoExtensions.contains(ext) { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let uriExt = (uri as NSString).pathExtension.lowercased()
            if videoExtensions.contains(uriExt) { return true }
        }
        return false
    }
    
    private func isWebM(url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        if ext == "webm" { return true }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let uriExt = (uri as NSString).pathExtension.lowercased()
            if uriExt == "webm" { return true }
        }
        return false
    }
    
    private func saveVideoToPhotosAlbum() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isSavingPhoto = true
        
        PHPhotoLibrary.requestAuthorization(for: .addOnly) { status in
            guard status == .authorized || status == .limited else {
                DispatchQueue.main.async {
                    self.isSavingPhoto = false
                    self.showErrorToast(String(localized: "未获得相册权限，请在系统设置中开启"))
                }
                return
            }
            
            let performSave: (URL, Bool) -> Void = { fileURL, deleteAfterSave in
                PHPhotoLibrary.shared().performChanges {
                    let request = PHAssetCreationRequest.forAsset()
                    request.addResource(with: .video, fileURL: fileURL, options: nil)
                } completionHandler: { success, error in
                    if deleteAfterSave {
                        try? FileManager.default.removeItem(at: fileURL)
                    }
                    DispatchQueue.main.async {
                        self.isSavingPhoto = false
                        if success {
                            UINotificationFeedbackGenerator().notificationOccurred(.success)
                            self.showSuccessToast(String(localized: "视频已保存至相册"))
                        } else {
                            UINotificationFeedbackGenerator().notificationOccurred(.error)
                            self.showErrorToast(String(localized: "保存失败: \(error?.localizedDescription ?? String(localized: "未知错误"))"))
                        }
                    }
                }
            }
            
            if self.url.isFileURL {
                guard FileManager.default.fileExists(atPath: self.url.path) else {
                    DispatchQueue.main.async {
                        self.isSavingPhoto = false
                        UINotificationFeedbackGenerator().notificationOccurred(.error)
                        self.showErrorToast(String(localized: "无法读取视频内容"))
                    }
                    return
                }
                performSave(self.url, false)
            } else {
                Task {
                    do {
                        let isGatewayOrigin = NetworkTransport.isConfiguredGatewayOrigin(self.url)
                        var request = URLRequest(url: self.url)
                        request.timeoutInterval = 60
                        let (tempURL, httpResp) = try await NetworkTransport.shared.download(request: request, allowE2EE: isGatewayOrigin)
                        guard (200...299).contains(httpResp.statusCode) else {
                            try? FileManager.default.removeItem(at: tempURL)
                            throw APIError.serverError(statusCode: httpResp.statusCode, message: "HTTP \(httpResp.statusCode)")
                        }
                        let rawExt: String = {
                            if !self.url.pathExtension.isEmpty { return self.url.pathExtension }
                            if let comps = URLComponents(url: self.url, resolvingAgainstBaseURL: false),
                               let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
                                let uriExt = (uri as NSString).pathExtension
                                if !uriExt.isEmpty { return uriExt }
                            }
                            return "mp4"
                        }()
                        let cleanExt = String(rawExt.lowercased().filter { $0.isASCII && ($0.isLetter || $0.isNumber) }.prefix(8))
                        let ext = cleanExt.isEmpty ? "mp4" : cleanExt
                        let destURL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString).appendingPathExtension(ext)
                        try? FileManager.default.removeItem(at: destURL)
                        try FileManager.default.moveItem(at: tempURL, to: destURL)
                        performSave(destURL, true)
                    } catch {
                        DispatchQueue.main.async {
                            self.isSavingPhoto = false
                            self.showErrorToast(String(localized: "下载视频失败: \(error.localizedDescription)"))
                        }
                    }
                }
            }
        }
    }
    
    private func saveToPhotosAlbum() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isSavingPhoto = true
        
        PHPhotoLibrary.requestAuthorization(for: .addOnly) { status in
            guard status == .authorized || status == .limited else {
                DispatchQueue.main.async {
                    self.isSavingPhoto = false
                    self.showErrorToast(String(localized: "未获得相册权限，请在系统设置中开启"))
                }
                return
            }
            
            PHPhotoLibrary.shared().performChanges {
                let request = PHAssetCreationRequest.forAsset()
                request.addResource(with: .photo, fileURL: self.url, options: nil)
            } completionHandler: { success, error in
                DispatchQueue.main.async {
                    self.isSavingPhoto = false
                    if success {
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        self.showSuccessToast(String(localized: "已保存至系统相册"))
                    } else {
                        UINotificationFeedbackGenerator().notificationOccurred(.error)
                        self.showErrorToast(String(localized: "保存失败: \(error?.localizedDescription ?? String(localized: "未知错误"))"))
                    }
                }
            }
        }
    }
    
    private func saveSVGAsImageToPhotos() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isSavingPhoto = true
        let targetURL = self.url
        
        let request = QLThumbnailGenerator.Request(
            fileAt: targetURL,
            size: CGSize(width: 2048, height: 2048),
            scale: displayScale,
            representationTypes: .all
        )
        QLThumbnailGenerator.shared.generateBestRepresentation(for: request) { thumbnail, _ in
            DispatchQueue.main.async {
                if let uiImage = thumbnail?.uiImage {
                    self.saveUIImageToPhotos(uiImage)
                } else {
                    self.saveToPhotosAlbum()
                }
            }
        }
    }
    
    private func saveUIImageToPhotos(_ image: UIImage) {
        PHPhotoLibrary.requestAuthorization(for: .addOnly) { status in
            guard status == .authorized || status == .limited else {
                DispatchQueue.main.async {
                    self.isSavingPhoto = false
                    self.showErrorToast(String(localized: "未获得相册权限，请在系统设置中开启"))
                }
                return
            }
            
            PHPhotoLibrary.shared().performChanges {
                let req = PHAssetCreationRequest.forAsset()
                if let pngData = image.pngData() {
                    req.addResource(with: .photo, data: pngData, options: nil)
                }
            } completionHandler: { success, error in
                DispatchQueue.main.async {
                    self.isSavingPhoto = false
                    if success {
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        self.showSuccessToast(String(localized: "已保存至系统相册"))
                    } else {
                        UINotificationFeedbackGenerator().notificationOccurred(.error)
                        self.showErrorToast(String(localized: "保存失败: \(error?.localizedDescription ?? String(localized: "未知错误"))"))
                    }
                }
            }
        }
    }
}

// MARK: - Native Video Player Viewer (With WebM & Error Hardware Acceleration Fallback)

public struct NativeVideoPlayerViewer: View {
    public let url: URL
    @State private var player: AVPlayer? = nil
    @State private var useWebMFallback: Bool = false
    @State private var loadErrorMessage: String? = nil
    @State private var statusObserver: NSKeyValueObservation? = nil
    @State private var playbackEndObserver: NSObjectProtocol? = nil
    
    public init(url: URL) {
        self.url = url
        let ext = url.pathExtension.lowercased()
        let isWebM = ext == "webm" || url.absoluteString.lowercased().contains(".webm")
        _useWebMFallback = State(initialValue: isWebM)
    }

    static func isMissingLocalFileError(_ error: Error?, url: URL) -> Bool {
        if url.isFileURL && !FileManager.default.fileExists(atPath: url.path) {
            return true
        }
        var current = error as NSError?
        var depth = 0
        while let nsErr = current, depth < 6 {
            if nsErr.domain == NSCocoaErrorDomain &&
                (nsErr.code == NSFileReadNoSuchFileError || nsErr.code == NSFileNoSuchFileError) {
                return true
            }
            if nsErr.domain == NSPOSIXErrorDomain && nsErr.code == Int(ENOENT) {
                return true
            }
            if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorFileDoesNotExist {
                return true
            }
            current = nsErr.userInfo[NSUnderlyingErrorKey] as? NSError
            depth += 1
        }
        return false
    }
    
    public var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            
            if let loadErrorMessage {
                VStack(spacing: 10) {
                    Image(systemName: "video.slash")
                        .font(.system(size: 32))
                        .foregroundStyle(.secondary)
                    Text(loadErrorMessage)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(.white.opacity(0.85))
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 24)
                }
            } else if useWebMFallback {
                WebMVideoPlayerViewer(url: url)
                    .ignoresSafeArea(edges: .bottom)
            } else if let player = player {
                AVPlayerViewControllerRepresentable(player: player)
                    .ignoresSafeArea(edges: .bottom)
            } else {
                ProgressView()
                    .tint(.white)
            }
        }
        .onAppear {
            startPlaybackOrReportMissing()
        }
        .onChange(of: url) { _, newURL in
            let ext = newURL.pathExtension.lowercased()
            useWebMFallback = ext == "webm" || newURL.absoluteString.lowercased().contains(".webm")
            loadErrorMessage = nil
            startPlaybackOrReportMissing()
        }
        .onDisappear {
            tearDownPlayer()
        }
    }

    private func startPlaybackOrReportMissing() {
        if url.isFileURL && !FileManager.default.fileExists(atPath: url.path) {
            tearDownPlayer()
            useWebMFallback = false
            loadErrorMessage = String(localized: "无法加载视频预览")
            return
        }
        loadErrorMessage = nil
        if !useWebMFallback {
            setupPlayer()
        }
    }
    
    private func setupPlayer() {
        tearDownPlayer()
        if url.isFileURL && !FileManager.default.fileExists(atPath: url.path) {
            useWebMFallback = false
            loadErrorMessage = String(localized: "无法加载视频预览")
            return
        }
        do {
            try AVAudioSession.sharedInstance().setCategory(.playback, mode: .moviePlayback)
            try AVAudioSession.sharedInstance().setActive(true)
        } catch {
            print("Failed to set audio session category: \(error)")
        }
        
        let item = AVPlayerItem(url: url)
        let targetURL = url
        statusObserver = item.observe(\.status, options: [.new]) { observedItem, _ in
            if observedItem.status == .failed {
                let itemError = observedItem.error
                DispatchQueue.main.async {
                    if Self.isMissingLocalFileError(itemError, url: targetURL) {
                        self.tearDownPlayer()
                        self.useWebMFallback = false
                        self.loadErrorMessage = String(localized: "无法加载视频预览")
                    } else {
                        self.useWebMFallback = true
                    }
                }
            }
        }
        
        let p = AVPlayer(playerItem: item)
        p.actionAtItemEnd = .pause
        self.player = p
        
        if let existingObserver = playbackEndObserver {
            NotificationCenter.default.removeObserver(existingObserver)
            playbackEndObserver = nil
        }
        playbackEndObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemDidPlayToEndTime,
            object: item,
            queue: .main
        ) { [weak p] _ in
            p?.seek(to: .zero)
        }
        
        p.play()
    }
    
    private func tearDownPlayer() {
        statusObserver?.invalidate()
        statusObserver = nil
        if let observer = playbackEndObserver {
            NotificationCenter.default.removeObserver(observer)
            playbackEndObserver = nil
        }
        player?.pause()
        player = nil
    }
}

// MARK: - WebM Screencast Video Player Viewer (WebKit Hardware Accelerated)

public struct WebMVideoPlayerViewer: View {
    public let url: URL
    
    public init(url: URL) {
        self.url = url
    }
    
    public var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            WebMWebViewRepresentable(url: url)
                .ignoresSafeArea(edges: .bottom)
        }
    }
}

public struct WebMWebViewRepresentable: UIViewRepresentable {
    public let url: URL
    
    public init(url: URL) {
        self.url = url
    }

    public final class Coordinator: NSObject, WKNavigationDelegate {
        let allowedBasePath: String
        init(allowedBaseDir: URL) {
            self.allowedBasePath = allowedBaseDir.resolvingSymlinksInPath().standardizedFileURL.path
        }

        public func webView(
            _ webView: WKWebView,
            decidePolicyFor navigationAction: WKNavigationAction
        ) async -> WKNavigationActionPolicy {
            guard let target = navigationAction.request.url else { return .cancel }
            let lower = target.absoluteString.lowercased()
            if lower == "about:blank" || lower == "about:srcdoc" {
                return .allow
            }
            if target.isFileURL,
               target.resolvingSymlinksInPath().standardizedFileURL.path == allowedBasePath {
                return .allow
            }
            return .cancel
        }
    }

    public func makeCoordinator() -> Coordinator {
        Coordinator(allowedBaseDir: url.deletingLastPathComponent())
    }
    
    public func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.allowsInlineMediaPlayback = true
        config.mediaTypesRequiringUserActionForPlayback = []
        config.allowsPictureInPictureMediaPlayback = true
        config.preferences.setValue(false, forKey: "allowFileAccessFromFileURLs")
        let pagePrefs = WKWebpagePreferences()
        pagePrefs.allowsContentJavaScript = false
        config.defaultWebpagePreferences = pagePrefs
        
        let webView = WKWebView(frame: .zero, configuration: config)
        webView.navigationDelegate = context.coordinator
        webView.isOpaque = false
        webView.backgroundColor = .black
        webView.scrollView.backgroundColor = .black
        webView.scrollView.isScrollEnabled = false
        webView.scrollView.contentInsetAdjustmentBehavior = .never
        
        loadVideo(in: webView)
        return webView
    }
    
    public func updateUIView(_ uiView: WKWebView, context: Context) {}

    public static func dismantleUIView(_ uiView: WKWebView, coordinator: Coordinator) {
        uiView.navigationDelegate = nil
    }
    
    private func loadVideo(in webView: WKWebView) {
        guard url.isFileURL else {
            webView.loadHTMLString("<!DOCTYPE html><html><head><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none';\"></head><body style=\"background:#000\"></body></html>", baseURL: URL(string: "about:blank"))
            return
        }
        let parentDir = url.deletingLastPathComponent()
        let rawName = url.lastPathComponent
        let encodedPath = rawName.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? rawName
        let escapedSrc = encodedPath
            .replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "\"", with: "&quot;")
            .replacingOccurrences(of: "'", with: "&#39;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
        let html = """
        <!DOCTYPE html>
        <html>
        <head>
        <meta charset="utf-8">
        <meta http-equiv="Content-Security-Policy" content="default-src 'none'; media-src 'self' file:; style-src 'unsafe-inline';">
        <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, user-scalable=no">
        <style>
          * { margin: 0; padding: 0; box-sizing: border-box; }
          body, html { width: 100%; height: 100%; background: #000; display: flex; align-items: center; justify-content: center; overflow: hidden; }
          video { width: 100%; height: 100%; max-width: 100vw; max-height: 100vh; object-fit: contain; background: #000; }
        </style>
        </head>
        <body>
          <video src="\(escapedSrc)" controls playsinline autoplay></video>
        </body>
        </html>
        """
        webView.loadHTMLString(html, baseURL: parentDir)
    }
}

public struct AVPlayerViewControllerRepresentable: UIViewControllerRepresentable {
    public let player: AVPlayer
    
    public init(player: AVPlayer) {
        self.player = player
    }
    
    public func makeUIViewController(context: Context) -> AVPlayerViewController {
        let controller = AVPlayerViewController()
        controller.player = player
        controller.showsPlaybackControls = true
        controller.allowsPictureInPicturePlayback = true
        controller.updatesNowPlayingInfoCenter = false
        controller.videoGravity = .resizeAspect
        if #available(iOS 16.0, *) {
            controller.speeds = [
                AVPlaybackSpeed(rate: 0.5, localizedName: "0.5×"),
                AVPlaybackSpeed(rate: 0.75, localizedName: "0.75×"),
                AVPlaybackSpeed(rate: 1.0, localizedName: "1.0×"),
                AVPlaybackSpeed(rate: 1.25, localizedName: "1.25×"),
                AVPlaybackSpeed(rate: 1.5, localizedName: "1.5×"),
                AVPlaybackSpeed(rate: 2.0, localizedName: "2.0×")
            ]
        }
        return controller
    }
    
    public func updateUIViewController(_ uiViewController: AVPlayerViewController, context: Context) {
        if uiViewController.player !== player {
            uiViewController.player = player
        }
    }
}

private struct QuickLookMarkdownPreviewView: View {
    let url: URL
    private static let maxRenderedMarkdownBytes = 1_048_576 // 1 MB safety cap

    @State private var markdownText: String? = nil
    @State private var fallbackToQuickLook: Bool = false
    @State private var isLoading: Bool = true

    var body: some View {
        Group {
            if isLoading {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if fallbackToQuickLook {
                QuickLookControllerRepresentable(url: url)
                    .ignoresSafeArea(edges: .bottom)
            } else if let text = markdownText, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                ScrollView(.vertical, showsIndicators: true) {
                    MarkdownContentView(content: text)
                        .environment(\.markdownAllowLazyBlockStack, true)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 14)
                }
            } else {
                VStack(spacing: 8) {
                    Image(systemName: "doc.text")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("文档内容为空")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .task(id: url) {
            isLoading = true
            fallbackToQuickLook = false
            markdownText = nil
            guard url.isFileURL else {
                fallbackToQuickLook = true
                isLoading = false
                return
            }
            let targetURL = url
            let isLatexFile = LaTeXDocumentConverter.isLatexDocumentPath(targetURL.path)
            let maxBytes = Self.maxRenderedMarkdownBytes
            let loaded: String? = await Task.detached(priority: .userInitiated) {
                if let attrs = try? FileManager.default.attributesOfItem(atPath: targetURL.path),
                   let size = attrs[.size] as? NSNumber,
                   size.intValue > maxBytes {
                    return nil
                }
                let raw: String?
                if let utf8 = try? String(contentsOf: targetURL, encoding: .utf8) {
                    raw = utf8
                } else {
                    var usedEnc: String.Encoding = .utf8
                    raw = try? String(contentsOf: targetURL, usedEncoding: &usedEnc)
                }
                guard let text = raw else { return nil }
                return isLatexFile ? LaTeXDocumentConverter.toMarkdown(text) : text
            }.value
            if let loaded {
                markdownText = loaded
            } else {
                fallbackToQuickLook = true
            }
            isLoading = false
        }
    }
}

/// Native selectable monospace preview for plain-text configuration/profile files
/// (`.conf`, `.cfg`, `.ini`, `.yaml`, `.yml`, `.toml`, `.xml`, `.ovpn`, etc.) that iOS QuickLook
/// cannot render natively. Falls back cleanly to `QuickLookUnsupportedFileView` for binary payloads.
private struct QuickLookPlainTextPreviewView: View {
    let url: URL
    let title: String
    let onSaveToFiles: () -> Void
    let onShare: () -> Void

    private static let maxPreviewBytes = 512 * 1024 // 512 KB render cap; Save/Share exports full file

    @State private var textContent: String? = nil
    @State private var wasTruncated: Bool = false
    @State private var isBinaryFallback: Bool = false
    @State private var isLoading: Bool = true

    private var truncatedCaption: String {
        String(localized: "文件较大，仅展示前 512 KB 预览；存储到“文件”或分享将导出完整原文件。")
    }

    var body: some View {
        Group {
            if isLoading {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if isBinaryFallback {
                QuickLookUnsupportedFileView(
                    url: url,
                    title: title,
                    onSaveToFiles: onSaveToFiles,
                    onShare: onShare
                )
            } else if let text = textContent, !text.isEmpty {
                ScrollView(.vertical, showsIndicators: true) {
                    VStack(alignment: .leading, spacing: 12) {
                        Text(text)
                            .font(.system(size: 12.5, design: .monospaced))
                            .foregroundColor(.primary)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        if wasTruncated {
                            Text(truncatedCaption)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .padding(.top, 4)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 14)
                }
            } else {
                VStack(spacing: 8) {
                    Image(systemName: "doc.text")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("文档内容为空")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .task(id: url) {
            isLoading = true
            isBinaryFallback = false
            wasTruncated = false
            textContent = nil
            guard url.isFileURL else {
                isBinaryFallback = true
                isLoading = false
                return
            }
            let targetURL = url
            let cap = Self.maxPreviewBytes
            let result: (text: String?, truncated: Bool, binary: Bool) = await Task.detached(priority: .userInitiated) {
                guard let handle = try? FileHandle(forReadingFrom: targetURL) else {
                    return (nil, false, true)
                }
                defer { try? handle.close() }
                let fileSize = ((try? FileManager.default.attributesOfItem(atPath: targetURL.path))?[.size] as? Int64) ?? 0
                let rawData: Data
                do {
                    rawData = try handle.read(upToCount: cap) ?? Data()
                } catch {
                    return (nil, false, true)
                }
                if rawData.isEmpty {
                    return ("", false, false)
                }
                // Reject binary payloads (e.g. binary .plist) so they get the clear Save/Share fallback card.
                if rawData.contains(0) {
                    return (nil, false, true)
                }
                let truncated = fileSize > Int64(rawData.count)
                if let utf8 = String(data: rawData, encoding: .utf8) {
                    return (utf8, truncated, false)
                }
                // If truncated mid multi-byte UTF-8 sequence, trim up to 3 trailing bytes before decoding.
                if truncated && rawData.count > 4 {
                    for trim in 1...3 {
                        if let utf8 = String(data: rawData.dropLast(trim), encoding: .utf8) {
                            return (utf8, true, false)
                        }
                    }
                }
                if let utf16 = String(data: rawData, encoding: .utf16) {
                    return (utf16, truncated, false)
                }
                if let latin1 = String(data: rawData, encoding: .isoLatin1) {
                    return (latin1, truncated, false)
                }
                return (nil, false, true)
            }.value
            guard !Task.isCancelled else { return }
            isBinaryFallback = result.binary
            wasTruncated = result.truncated
            textContent = result.text
            isLoading = false
        }
    }
}

/// Clean native fallback view when iOS QuickLook cannot preview a downloaded file format.
/// Provides prominent Share / Open-in-App and Save-to-Files actions instead of an empty QL placeholder.
private struct CompactDeliveryHeightPreferenceKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        let next = nextValue()
        if next > 0 { value = next }
    }
}

private struct CompactDeliveryDetentModifier: ViewModifier {
    let enabled: Bool
    let height: CGFloat

    func body(content: Content) -> some View {
        if enabled {
            content
                .presentationDetents([.height(height)])
                .presentationDragIndicator(.visible)
                .presentationCornerRadius(24)
        } else {
            content
                .presentationDragIndicator(.visible)
        }
    }
}

private struct QuickLookUnsupportedFileView: View {
    let url: URL
    let title: String
    let onSaveToFiles: () -> Void
    let onShare: () -> Void
    @Environment(\.colorScheme) private var colorScheme

    private static let archiveExtensions: Set<String> = ["zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz4", "cab"]
    private static let installerExtensions: Set<String> = [
        "apk", "xapk", "apks", "apkm", "aab", "ipa",
        "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
        "jar", "war", "vsix", "crx", "xpi"
    ]
    private static let diskImageExtensions: Set<String> = ["iso", "img"]
    private static let ebookExtensions: Set<String> = ["epub", "mobi", "azw3", "fb2", "djvu", "cbz", "cbr"]
    private static let model3DExtensions: Set<String> = ["stl", "step", "stp", "iges", "igs", "fbx", "glb", "gltf", "obj", "blend", "3mf", "usdz"]

    private var fileExt: String {
        let fromURL = url.pathExtension.lowercased()
        if !fromURL.isEmpty { return fromURL }
        return (title as NSString).pathExtension.lowercased()
    }

    private var formattedFileSize: String? {
        guard url.isFileURL,
              let attrs = try? FileManager.default.attributesOfItem(atPath: url.path),
              let bytes = attrs[.size] as? Int64,
              bytes >= 0 else {
            return nil
        }
        return AppUILanguage.formatByteCount(bytes)
    }

    private var formatAccentColor: Color {
        let isDark = colorScheme == .dark
        switch fileExt {
        case "dwg":
            return isDark ? Color(red: 0.220, green: 0.741, blue: 0.973) : Color(red: 0.008, green: 0.518, blue: 0.780)
        case "dxf":
            return isDark ? Color(red: 0.176, green: 0.831, blue: 0.749) : Color(red: 0.051, green: 0.580, blue: 0.533)
        case let e where Self.archiveExtensions.contains(e):
            return isDark ? Color(red: 0.984, green: 0.749, blue: 0.141) : Color(red: 0.851, green: 0.467, blue: 0.024)
        case let e where Self.installerExtensions.contains(e):
            switch e {
            case "apk", "xapk", "apks", "apkm", "aab":
                return isDark ? Color(red: 0.290, green: 0.871, blue: 0.502) : Color(red: 0.086, green: 0.639, blue: 0.290)
            case "ipa", "vsix", "crx", "xpi":
                return isDark ? Color(red: 0.376, green: 0.647, blue: 0.980) : Color(red: 0.145, green: 0.388, blue: 0.922)
            case "exe", "msi":
                return isDark ? Color(red: 0.220, green: 0.741, blue: 0.973) : Color(red: 0.012, green: 0.412, blue: 0.631)
            case "deb", "rpm", "appimage", "jar", "war":
                return isDark ? Color(red: 0.984, green: 0.573, blue: 0.235) : Color(red: 0.918, green: 0.345, blue: 0.047)
            default:
                return isDark ? Color(red: 0.580, green: 0.639, blue: 0.722) : Color(red: 0.278, green: 0.333, blue: 0.412)
            }
        case let e where Self.diskImageExtensions.contains(e):
            return isDark ? Color(red: 0.580, green: 0.639, blue: 0.722) : Color(red: 0.200, green: 0.255, blue: 0.333)
        case let e where Self.ebookExtensions.contains(e):
            return isDark ? Color(red: 0.176, green: 0.831, blue: 0.749) : Color(red: 0.059, green: 0.463, blue: 0.431)
        case let e where Self.model3DExtensions.contains(e):
            return isDark ? Color(red: 0.220, green: 0.741, blue: 0.973) : Color(red: 0.008, green: 0.518, blue: 0.780)
        default:
            return fileExt.isEmpty ? Color.indigo : FileIconResolver.resolve(for: "f.\(fileExt)").color
        }
    }

    private var formatLabel: String {
        let upper = fileExt.uppercased()
        switch fileExt {
        case "dwg":
            return String(localized: "DWG 图纸")
        case "dxf":
            return String(localized: "DXF 图纸")
        case let e where Self.archiveExtensions.contains(e):
            return String(format: String(localized: "%@ 压缩包"), upper)
        case let e where Self.installerExtensions.contains(e):
            return String(format: String(localized: "%@ 安装包"), upper)
        case let e where Self.diskImageExtensions.contains(e):
            return String(format: String(localized: "%@ 磁盘镜像"), upper)
        case let e where Self.ebookExtensions.contains(e):
            return String(format: String(localized: "%@ 电子书"), upper)
        case let e where Self.model3DExtensions.contains(e):
            return String(localized: "3D 模型")
        default:
            return upper.isEmpty ? String(localized: "文件") : String(format: String(localized: "%@ 文件"), upper)
        }
    }

    private var unsupportedCaption: String {
        switch fileExt {
        case "dwg", "dxf":
            return String(localized: "手机端暂不支持直接渲染 CAD 图纸，可直接一键转发或交给专业看图软件打开。")
        case let e where Self.archiveExtensions.contains(e):
            return String(localized: "手机端暂不支持直接展开此压缩包，可直接一键转发或用其他应用打开。")
        default:
            return String(localized: "手机端暂不支持直接预览此格式，可直接一键转发或用其他应用打开。")
        }
    }

    @ViewBuilder
    private var fileIconBadge: some View {
        let resolvedName = FileIconResolver.resolveIcon(for: title) ?? FileIconResolver.resolveIcon(for: url.lastPathComponent)
        if let icon = resolvedName, FileIconResolver.isFullBleedSquareIcon(icon), UIImage(named: icon) != nil {
            Image(icon)
                .resizable()
                .scaledToFit()
                .frame(width: 48, height: 48)
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        } else if let icon = resolvedName, UIImage(named: icon) != nil {
            ZStack {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(formatAccentColor.opacity(0.14))
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(formatAccentColor.opacity(0.28), lineWidth: 0.6)
                    )
                Image(icon)
                    .resizable()
                    .scaledToFit()
                    .frame(width: 28, height: 28)
            }
            .frame(width: 48, height: 48)
        } else {
            let sfName: String = {
                if Self.archiveExtensions.contains(fileExt) { return "doc.zipper" }
                if Self.model3DExtensions.contains(fileExt) { return "cube.transparent" }
                return "doc.fill"
            }()
            let shortExt = String(fileExt.prefix(4)).uppercased()
            ZStack {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(formatAccentColor.opacity(0.14))
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(formatAccentColor.opacity(0.28), lineWidth: 0.6)
                    )
                VStack(spacing: 2) {
                    Image(systemName: sfName)
                        .font(.system(size: shortExt.isEmpty ? 22 : 18, weight: .semibold))
                        .foregroundColor(formatAccentColor)
                    if !shortExt.isEmpty {
                        Text(shortExt)
                            .font(.system(size: 8.5, weight: .bold))
                            .foregroundColor(formatAccentColor)
                            .lineLimit(1)
                    }
                }
            }
            .frame(width: 48, height: 48)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            // Compact file identity card
            HStack(alignment: .center, spacing: 12) {
                fileIconBadge
                VStack(alignment: .leading, spacing: 4) {
                    Text("\u{2066}\(title)\u{2069}")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                    HStack(spacing: 6) {
                        Text(formatLabel)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundColor(formatAccentColor)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        if let sizeText = formattedFileSize {
                            Text("·")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                            Text(sizeText)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                                .environment(\.layoutDirection, .leftToRight)
                        }
                        Text("·")
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                        Text(String(localized: "已就绪"))
                            .font(.system(size: 12))
                            .foregroundColor(.green)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(14)
            .background(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Color(uiColor: colorScheme == .dark ? .tertiarySystemBackground : .secondarySystemGroupedBackground))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Color.primary.opacity(colorScheme == .dark ? 0.12 : 0.08), lineWidth: 0.6)
            )

            Text(unsupportedCaption)
                .font(.system(size: 12.5))
                .foregroundColor(.secondary)
                .fixedSize(horizontal: false, vertical: true)

            VStack(spacing: 10) {
                Button(action: onShare) {
                    Label(String(localized: "一键转发 / 分享原文件"), systemImage: "square.and.arrow.up")
                        .font(.system(size: 15, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.76)
                        .foregroundColor(.white)
                        .padding(.horizontal, 12)
                        .frame(maxWidth: .infinity)
                        .frame(height: 50)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(Color.indigo)
                        )
                }
                .buttonStyle(.plain)

                Button(action: onSaveToFiles) {
                    Label(String(localized: "存储到“文件”"), systemImage: "square.and.arrow.down")
                        .font(.system(size: 14, weight: .medium))
                        .lineLimit(1)
                        .minimumScaleFactor(0.76)
                        .foregroundColor(.primary)
                        .padding(.horizontal, 12)
                        .frame(maxWidth: .infinity)
                        .frame(height: 44)
                        .background(
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill(Color(uiColor: .secondarySystemFill).opacity(colorScheme == .dark ? 0.65 : 0.8))
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .stroke(Color.primary.opacity(0.10), lineWidth: 0.6)
                        )
                }
                .buttonStyle(.plain)
            }
            .padding(.top, 2)
        }
        .padding(.horizontal, 20)
        .padding(.top, 26)
        .padding(.bottom, 20)
        .frame(maxWidth: .infinity, alignment: .topLeading)
    }
}

public struct QuickLookControllerRepresentable: UIViewControllerRepresentable {
    public let url: URL
    
    public init(url: URL) {
        self.url = url
    }
    
    public func makeCoordinator() -> Coordinator {
        Coordinator(url: url)
    }
    
    public func makeUIViewController(context: Context) -> QuickLookContainerViewController {
        let container = QuickLookContainerViewController(url: url)
        container.qlController.dataSource = context.coordinator
        container.qlController.delegate = context.coordinator
        return container
    }
    
    public func updateUIViewController(_ uiViewController: QuickLookContainerViewController, context: Context) {
        context.coordinator.url = url
        uiViewController.url = url
    }
    
    public final class Coordinator: NSObject, QLPreviewControllerDataSource, QLPreviewControllerDelegate {
        var url: URL
        
        init(url: URL) {
            self.url = url
        }
        
        public func numberOfPreviewItems(in controller: QLPreviewController) -> Int {
            return 1
        }
        
        public func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> QLPreviewItem {
            return url as NSURL
        }
    }
}

public final class QuickLookContainerViewController: UIViewController {
    let qlController = QLPreviewController()
    var url: URL {
        didSet {
            qlController.reloadData()
        }
    }
    
    init(url: URL) {
        self.url = url
        super.init(nibName: nil, bundle: nil)
    }
    
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }
    
    public override func viewDidLoad() {
        super.viewDidLoad()
        addChild(qlController)
        view.addSubview(qlController.view)
        qlController.view.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            qlController.view.topAnchor.constraint(equalTo: view.topAnchor),
            qlController.view.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            qlController.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            qlController.view.trailingAnchor.constraint(equalTo: view.trailingAnchor)
        ])
        qlController.didMove(toParent: self)
    }

    public override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        qlController.reloadData()
    }
}

// MARK: - Native High-Resolution Image Presentation Sheet (PNG, JPG, WEBP, GIF, etc.)

public struct HighResolutionImageViewer: UIViewControllerRepresentable {
    public let url: URL
    
    public init(url: URL) {
        self.url = url
    }
    
    public func makeUIViewController(context: Context) -> HighResolutionImageViewController {
        return HighResolutionImageViewController(url: url)
    }
    
    public func updateUIViewController(_ uiViewController: HighResolutionImageViewController, context: Context) {
        if uiViewController.url != url {
            uiViewController.updateURL(url)
        }
    }
}

public final class HighResolutionImageViewController: UIViewController, UIScrollViewDelegate {
    public private(set) var url: URL
    private let scrollView = UIScrollView()
    private let containerView = UIView()
    private let loadingIndicator = UIActivityIndicatorView(style: .medium)
    
    private struct ImageSlice {
        let image: UIImage
        let pixelRect: CGRect
    }
    
    private var slices: [ImageSlice] = []
    private var sliceImageViews: [UIImageView] = []
    private var originalImageSize: CGSize = .zero
    private var lastLayoutViewportSize: CGSize = .zero
    private var isLoaded: Bool = false
    private var initialScrollDone: Bool = false
    
    public init(url: URL) {
        self.url = url
        super.init(nibName: nil, bundle: nil)
    }
    
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }
    
    public override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        
        scrollView.delegate = self
        scrollView.minimumZoomScale = 1.0
        scrollView.maximumZoomScale = 5.0
        scrollView.zoomScale = 1.0
        scrollView.showsVerticalScrollIndicator = true
        scrollView.showsHorizontalScrollIndicator = false
        scrollView.alwaysBounceVertical = true
        scrollView.contentInsetAdjustmentBehavior = .never
        scrollView.backgroundColor = .systemBackground
        
        view.addSubview(scrollView)
        scrollView.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            scrollView.topAnchor.constraint(equalTo: view.topAnchor),
            scrollView.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            scrollView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            scrollView.trailingAnchor.constraint(equalTo: view.trailingAnchor)
        ])
        
        containerView.backgroundColor = .clear
        scrollView.addSubview(containerView)
        
        loadingIndicator.hidesWhenStopped = true
        view.addSubview(loadingIndicator)
        loadingIndicator.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            loadingIndicator.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            loadingIndicator.centerYAnchor.constraint(equalTo: view.centerYAnchor)
        ])
        
        let doubleTap = UITapGestureRecognizer(target: self, action: #selector(handleDoubleTap(_:)))
        doubleTap.numberOfTapsRequired = 2
        scrollView.addGestureRecognizer(doubleTap)
        
        loadImage()
    }
    
    public func updateURL(_ newURL: URL) {
        self.url = newURL
        self.isLoaded = false
        self.initialScrollDone = false
        self.lastLayoutViewportSize = .zero
        scrollView.setZoomScale(1.0, animated: false)
        loadImage()
    }
    
    private func loadImage() {
        loadingIndicator.startAnimating()
        let targetURL = self.url
        
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            guard let self = self else { return }
            var loadedImage: UIImage? = nil
            if let data = try? Data(contentsOf: targetURL) {
                loadedImage = UIImage(data: data)
            } else if let img = UIImage(contentsOfFile: targetURL.path) {
                loadedImage = img
            }
            
            guard let rawImage = loadedImage else {
                DispatchQueue.main.async {
                    self.loadingIndicator.stopAnimating()
                }
                return
            }
            
            let image = self.normalizeOrientation(rawImage)
            let generatedSlices = self.generateSlices(for: image)
            
            DispatchQueue.main.async {
                guard self.url == targetURL else { return }
                self.setupWithSlices(generatedSlices, originalSize: image.size)
            }
        }
    }
    
    private func normalizeOrientation(_ image: UIImage) -> UIImage {
        if image.imageOrientation == .up { return image }
        return autoreleasepool {
            let format = UIGraphicsImageRendererFormat()
            format.scale = image.scale
            format.opaque = false
            let renderer = UIGraphicsImageRenderer(size: image.size, format: format)
            return renderer.image { _ in
                image.draw(in: CGRect(origin: .zero, size: image.size))
            }
        }
    }
    
    private func generateSlices(for image: UIImage) -> [ImageSlice] {
        guard let cgImage = image.cgImage else {
            return [ImageSlice(image: image, pixelRect: CGRect(origin: .zero, size: image.size))]
        }
        
        let totalPixelWidth = cgImage.width
        let totalPixelHeight = cgImage.height
        guard totalPixelWidth > 0, totalPixelHeight > 0 else { return [] }
        
        // Chunk height of 2048 px guarantees zero GPU downsampling and negligible memory overhead
        let maxSliceHeight = 2048
        if totalPixelHeight <= maxSliceHeight {
            return [ImageSlice(image: image, pixelRect: CGRect(x: 0, y: 0, width: totalPixelWidth, height: totalPixelHeight))]
        }
        
        var slices: [ImageSlice] = []
        var currentY = 0
        while currentY < totalPixelHeight {
            let sliceH = min(maxSliceHeight, totalPixelHeight - currentY)
            let rect = CGRect(x: 0, y: currentY, width: totalPixelWidth, height: sliceH)
            if let cropped = cgImage.cropping(to: rect) {
                let sliceImg = UIImage(cgImage: cropped, scale: image.scale, orientation: .up)
                slices.append(ImageSlice(image: sliceImg, pixelRect: rect))
            }
            currentY += sliceH
        }
        return slices
    }
    
    private func setupWithSlices(_ slices: [ImageSlice], originalSize: CGSize) {
        self.slices = slices
        self.originalImageSize = originalSize
        self.lastLayoutViewportSize = .zero
        self.isLoaded = true
        self.loadingIndicator.stopAnimating()
        
        containerView.subviews.forEach { $0.removeFromSuperview() }
        sliceImageViews.removeAll()
        
        for slice in slices {
            let iv = UIImageView(image: slice.image)
            iv.contentMode = .scaleToFill
            iv.clipsToBounds = true
            containerView.addSubview(iv)
            sliceImageViews.append(iv)
        }
        
        view.layoutIfNeeded()
        layoutImageViews()
    }
    
    public override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        if scrollView.zoomScale == 1.0 {
            layoutImageViews()
        } else {
            centerContainerView(in: scrollView.bounds.size)
        }
    }
    
    private func layoutImageViews() {
        guard isLoaded, !slices.isEmpty, originalImageSize.width > 0, originalImageSize.height > 0 else { return }
        let viewportSize = scrollView.bounds.size.width > 0 && scrollView.bounds.size.height > 0
            ? scrollView.bounds.size
            : view.bounds.size
        let viewportWidth = viewportSize.width
        let viewportHeight = viewportSize.height
        guard viewportWidth > 0, viewportHeight > 0 else { return }
        guard viewportSize != lastLayoutViewportSize else { return }
        lastLayoutViewportSize = viewportSize
        
        let scale = viewportWidth / originalImageSize.width
        let totalDisplayHeight = originalImageSize.height * scale
        
        scrollView.contentInset = .zero
        containerView.transform = .identity
        containerView.frame = CGRect(x: 0, y: 0, width: viewportWidth, height: totalDisplayHeight)
        scrollView.contentSize = CGSize(width: viewportWidth, height: totalDisplayHeight)
        
        var currentY: CGFloat = 0
        for (idx, slice) in slices.enumerated() {
            guard idx < sliceImageViews.count else { break }
            let iv = sliceImageViews[idx]
            let sliceDisplayHeight = slice.pixelRect.height * scale
            iv.frame = CGRect(x: 0, y: currentY, width: viewportWidth, height: sliceDisplayHeight)
            currentY += sliceDisplayHeight
        }
        
        centerContainerView(in: viewportSize)
        
        if !initialScrollDone {
            scrollView.contentOffset = .zero
            initialScrollDone = true
        }
    }
    
    private func centerContainerView(in viewportSize: CGSize) {
        let contentSize = scrollView.contentSize
        let offsetX = max((viewportSize.width - contentSize.width) * 0.5, 0)
        let offsetY = max((viewportSize.height - contentSize.height) * 0.5, 0)
        containerView.center = CGPoint(
            x: contentSize.width * 0.5 + offsetX,
            y: contentSize.height * 0.5 + offsetY
        )
    }
    
    // MARK: - UIScrollViewDelegate
    
    public func viewForZooming(in scrollView: UIScrollView) -> UIView? {
        return containerView
    }
    
    public func scrollViewDidZoom(_ scrollView: UIScrollView) {
        centerContainerView(in: scrollView.bounds.size)
    }
    
    public func scrollViewDidEndZooming(_ scrollView: UIScrollView, with view: UIView?, atScale scale: CGFloat) {
        if scale <= 1.001 {
            layoutImageViews()
        }
    }
    
    @objc private func handleDoubleTap(_ gesture: UITapGestureRecognizer) {
        if scrollView.zoomScale > 1.1 {
            scrollView.setZoomScale(1.0, animated: true)
        } else {
            let rawPoint = gesture.location(in: containerView)
            let pointInContainer = CGPoint(
                x: min(max(rawPoint.x, 0), containerView.bounds.width),
                y: min(max(rawPoint.y, 0), containerView.bounds.height)
            )
            let targetScale: CGFloat = min(2.5, scrollView.maximumZoomScale)
            let width = scrollView.bounds.width / targetScale
            let height = scrollView.bounds.height / targetScale
            let x = pointInContainer.x - (width / 2.0)
            let y = pointInContainer.y - (height / 2.0)
            let zoomRect = CGRect(x: x, y: y, width: width, height: height)
            scrollView.zoom(to: zoomRect, animated: true)
        }
    }
}

// MARK: - Interactive HTML Presentation Sheet (WKWebView)

public struct HTMLPreviewSheet: View {
    public let url: URL
    public let title: String
    public let onDismiss: () -> Void
    @Environment(\.colorScheme) private var colorScheme
    @State private var isShowingDocumentPicker: Bool = false
    @State private var toastSuccessMessage: String? = nil
    @State private var retainedCacheURL: URL? = nil
    
    public init(url: URL, title: String = "", onDismiss: @escaping () -> Void) {
        self.url = url
        let fallback = url.lastPathComponent.removingPercentEncoding ?? url.lastPathComponent
        self.title = title.isEmpty ? fallback : title
        self.onDismiss = onDismiss
    }
    
    public var body: some View {
        NavigationStack {
            HTMLWebViewRepresentable(url: url, isDark: colorScheme == .dark)
                .ignoresSafeArea(edges: .bottom)
                .navigationTitle(title)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button(action: {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            isShowingDocumentPicker = true
                        }) {
                            Image(systemName: "square.and.arrow.down")
                                .font(.system(size: 16, weight: .semibold))
                        }
                        .accessibilityLabel("存储到“文件”")
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        ShareLink(item: url, preview: SharePreview(title)) {
                            Image(systemName: "square.and.arrow.up")
                                .font(.system(size: 16, weight: .semibold))
                        }
                        .accessibilityLabel("分享")
                    }
                }
                .sheet(isPresented: $isShowingDocumentPicker) {
                    DocumentExporterRepresentable(url: url) { _ in
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        toastSuccessMessage = String(localized: "已保存至“文件”")
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2.6) {
                            toastSuccessMessage = nil
                        }
                    }
                }
        }
        .presentationDragIndicator(.visible)
        .onAppear {
            if url.isFileURL {
                DocumentCacheManager.shared.retainActiveURL(url)
                retainedCacheURL = url
            }
        }
        .onChange(of: url) { _, newURL in
            if let previous = retainedCacheURL, previous != newURL {
                DocumentCacheManager.shared.releaseActiveURL(previous)
            }
            if newURL.isFileURL {
                DocumentCacheManager.shared.retainActiveURL(newURL)
                retainedCacheURL = newURL
            } else {
                retainedCacheURL = nil
            }
        }
        .onDisappear {
            if let previous = retainedCacheURL {
                DocumentCacheManager.shared.releaseActiveURL(previous)
                retainedCacheURL = nil
            }
        }
        .overlay(alignment: .center) {
            if let msg = toastSuccessMessage {
                VStack(spacing: 12) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 40, weight: .semibold))
                        .foregroundColor(.green)
                    Text(msg)
                        .font(.system(size: 14.5, weight: .medium))
                        .foregroundColor(.primary)
                        .multilineTextAlignment(.center)
                }
                .padding(.horizontal, 24)
                .padding(.vertical, 20)
                .background(.ultraThinMaterial)
                .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
                )
                .shadow(color: Color.black.opacity(0.18), radius: 20, x: 0, y: 8)
                .transition(.scale(scale: 0.85).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.78), value: toastSuccessMessage)
    }
}

// MARK: - Native Document Exporter (Save to Files app)

public struct DocumentExporterRepresentable: UIViewControllerRepresentable {
    public let url: URL
    public var onCompletion: ((URL) -> Void)? = nil
    public var onDismiss: (() -> Void)? = nil
    
    public init(url: URL, onCompletion: ((URL) -> Void)? = nil, onDismiss: (() -> Void)? = nil) {
        self.url = url
        self.onCompletion = onCompletion
        self.onDismiss = onDismiss
    }
    
    public func makeUIViewController(context: Context) -> UIDocumentPickerViewController {
        let picker = UIDocumentPickerViewController(forExporting: [url], asCopy: true)
        picker.delegate = context.coordinator
        picker.shouldShowFileExtensions = true
        return picker
    }
    
    public func updateUIViewController(_ uiViewController: UIDocumentPickerViewController, context: Context) {}
    
    public func makeCoordinator() -> Coordinator {
        Coordinator(self)
    }
    
    public final class Coordinator: NSObject, UIDocumentPickerDelegate {
        let parent: DocumentExporterRepresentable
        
        init(_ parent: DocumentExporterRepresentable) {
            self.parent = parent
        }
        
        public func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
            if let target = urls.first {
                parent.onCompletion?(target)
            }
        }
        
        public func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
            parent.onDismiss?()
        }
    }
}


// MARK: - Native Clipboard & JS Dialog Bridge for WKWebView HTML Previews / Embeds

/// Weak proxy so `WKUserContentController.add(_:name:)` never retains a SwiftUI Coordinator.
final class WeakWKScriptMessageHandler: NSObject, WKScriptMessageHandler {
    weak var delegate: WKScriptMessageHandler?

    init(delegate: WKScriptMessageHandler) {
        self.delegate = delegate
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        delegate?.userContentController(userContentController, didReceive: message)
    }
}

/// Bridges `navigator.clipboard.writeText`, `navigator.clipboard.write`, `document.execCommand('copy')`,
/// and native `alert`/`confirm`/`prompt` dialogs inside sandboxed `about:blank` WKWebViews.
/// Enforces userActivation + native recent-touch gating for clipboard writes, explicit dialog attribution,
/// rate limiting, and guaranteed one-shot completionHandler delivery to prevent WebKit crashes.
enum MGYWebViewClipboardBridge {
    static let handlerName = "mgyClipboard"
    private static let maxTextLength = 1_048_576
    private static let maxWritesPerWindow = 8
    private static let rateLimitWindowSeconds: CFAbsoluteTime = 2.0
    private static let userTouchWindowSeconds: CFAbsoluteTime = 2.5
    private static let maxDialogsPerWindow = 3
    private static let dialogRateLimitWindowSeconds: CFAbsoluteTime = 5.0

    @MainActor private static var recentWriteTimestamps: [CFAbsoluteTime] = []
    @MainActor private static var recentDialogTimestamps: [CFAbsoluteTime] = []
    @MainActor private static var lastUserTouchByWebView: [ObjectIdentifier: CFAbsoluteTime] = [:]
    @MainActor private static var lastCopiedText: String?
    @MainActor private static var lastCopiedAt: CFAbsoluteTime = 0

    /// Non-interfering touch tracker that records the latest real user touch inside a WKWebView
    /// so background timers / page-load scripts cannot silently overwrite UIPasteboard.
    private final class TouchTrackerGestureRecognizer: UIGestureRecognizer, UIGestureRecognizerDelegate {
        private weak var trackedWebView: WKWebView?

        init(webView: WKWebView) {
            self.trackedWebView = webView
            super.init(target: nil, action: nil)
            cancelsTouchesInView = false
            delaysTouchesBegan = false
            delaysTouchesEnded = false
            delegate = self
        }

        override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
            super.touchesBegan(touches, with: event)
            if let wv = trackedWebView {
                MGYWebViewClipboardBridge.recordUserTouch(on: wv)
            }
            state = .failed
        }

        override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent) {
            super.pressesBegan(presses, with: event)
            if !presses.isEmpty, let wv = trackedWebView {
                MGYWebViewClipboardBridge.recordUserTouch(on: wv)
            }
            state = .failed
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            true
        }
    }

    @MainActor
    static func installUserInteractionTracker(on webView: WKWebView) {
        let alreadyInstalled = (webView.gestureRecognizers ?? []).contains { $0 is TouchTrackerGestureRecognizer }
        if !alreadyInstalled {
            webView.addGestureRecognizer(TouchTrackerGestureRecognizer(webView: webView))
        }
    }

    @MainActor
    static func removeUserInteractionTracker(from webView: WKWebView) {
        lastUserTouchByWebView.removeValue(forKey: ObjectIdentifier(webView))
    }

    @MainActor
    static func recordUserTouch(on webView: WKWebView) {
        lastUserTouchByWebView[ObjectIdentifier(webView)] = CFAbsoluteTimeGetCurrent()
    }

    @MainActor
    static func hasRecentUserTouch(on webView: WKWebView?) -> Bool {
        guard let webView else { return false }
        guard let lastTouch = lastUserTouchByWebView[ObjectIdentifier(webView)] else { return false }
        return (CFAbsoluteTimeGetCurrent() - lastTouch) <= userTouchWindowSeconds
    }

    /// Ensures WebKit's WKUIDelegate completionHandler is ALWAYS invoked exactly once even if
    /// the presenting sheet dismisses while an alert is visible (preventing NSInternalInconsistencyException).
    private final class OneShotCompletion<Value> {
        private var handler: ((Value) -> Void)?
        private let fallback: Value

        init(_ handler: @escaping (Value) -> Void, fallback: Value) {
            self.handler = handler
            self.fallback = fallback
        }

        func resolve(_ value: Value) {
            guard let cb = handler else { return }
            handler = nil
            cb(value)
        }

        deinit {
            if let cb = handler {
                handler = nil
                cb(fallback)
            }
        }
    }

    static let bridgeJavaScript = """
    (function() {
      if (window.__MGY_NATIVE_CLIPBOARD_BRIDGE__) return;
      window.__MGY_NATIVE_CLIPBOARD_BRIDGE__ = true;

      function hasUserGesture() {
        try {
          if (window.navigator && window.navigator.userActivation) {
            return !!window.navigator.userActivation.isActive;
          }
        } catch (_) {}
        return true;
      }

      function postNativeCopy(rawText) {
        var text = String(rawText == null ? '' : rawText);
        if (!text) return false;
        if (!hasUserGesture()) return false;
        try {
          var handlers = window.webkit && window.webkit.messageHandlers;
          if (handlers && handlers.mgyClipboard && typeof handlers.mgyClipboard.postMessage === 'function') {
            handlers.mgyClipboard.postMessage({ text: text });
            return true;
          }
        } catch (_) {}
        return false;
      }

      function bridgeWriteText(rawText) {
        var text = String(rawText == null ? '' : rawText);
        if (!text) {
          return Promise.reject(new Error('Empty clipboard payload'));
        }
        if (postNativeCopy(text)) {
          return Promise.resolve();
        }
        return Promise.reject(new Error('Native clipboard bridge unavailable'));
      }

      function bridgeWrite(items) {
        if (Array.isArray(items) && items.length > 0 && items[0] && typeof items[0].getType === 'function') {
          return items[0].getType('text/plain')
            .then(function(blob) { return blob.text(); })
            .then(function(txt) { return bridgeWriteText(txt); });
        }
        return Promise.reject(new Error('ClipboardItem write unavailable'));
      }

      try {
        var nav = window.navigator;
        if (nav) {
          var origClipboard = null;
          try { origClipboard = nav.clipboard || null; } catch (_) {}
          var installed = false;
          if (origClipboard) {
            try {
              Object.defineProperty(origClipboard, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
              Object.defineProperty(origClipboard, 'write', { configurable: true, writable: true, value: bridgeWrite });
              installed = true;
            } catch (_) {}
            if (!installed && typeof Clipboard !== 'undefined' && Clipboard.prototype) {
              try {
                Object.defineProperty(Clipboard.prototype, 'writeText', { configurable: true, writable: true, value: bridgeWriteText });
                Object.defineProperty(Clipboard.prototype, 'write', { configurable: true, writable: true, value: bridgeWrite });
                installed = true;
              } catch (_) {}
            }
          }
          if (!installed) {
            var shim = { writeText: bridgeWriteText, write: bridgeWrite };
            try {
              Object.defineProperty(nav, 'clipboard', { configurable: true, get: function() { return shim; } });
              installed = true;
            } catch (_) {}
            if (!installed && typeof Navigator !== 'undefined' && Navigator.prototype) {
              try {
                Object.defineProperty(Navigator.prototype, 'clipboard', { configurable: true, get: function() { return shim; } });
              } catch (_) {}
            }
          }
        }
      } catch (_) {}

      try {
        var origExecCommand = typeof document.execCommand === 'function' ? document.execCommand.bind(document) : null;
        if (origExecCommand) {
          document.execCommand = function(commandId, showUI, value) {
            if (String(commandId || '').toLowerCase() === 'copy') {
              var selected = '';
              try {
                var el = document.activeElement;
                if (el && (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') && typeof el.value === 'string') {
                  var start = typeof el.selectionStart === 'number' ? el.selectionStart : 0;
                  var end = typeof el.selectionEnd === 'number' ? el.selectionEnd : el.value.length;
                  selected = end > start ? el.value.slice(start, end) : el.value;
                }
                if (!selected && window.getSelection) {
                  selected = String(window.getSelection() || '');
                }
              } catch (_) {}
              if (selected && postNativeCopy(selected)) {
                return true;
              }
            }
            return origExecCommand(commandId, showUI, value);
          };
        }
      } catch (_) {}
    })();
    """

    static func makeUserScript() -> WKUserScript {
        WKUserScript(
            source: bridgeJavaScript,
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        )
    }

    static func handleScriptMessage(_ message: WKScriptMessage, allowVerifiedOrigin: Bool = false) {
        guard message.name == handlerName, message.frameInfo.isMainFrame else { return }
        if !allowVerifiedOrigin {
            let scheme = message.frameInfo.request.url?.scheme?.lowercased() ?? ""
            guard scheme.isEmpty || scheme == "about" || scheme == "file" else { return }
        }
        let text: String?
        if let dict = message.body as? [String: Any], let value = dict["text"] as? String {
            text = value
        } else if let raw = message.body as? String {
            text = raw
        } else {
            text = nil
        }
        guard let payload = text, !payload.isEmpty, payload.count <= maxTextLength else { return }
        weak let sourceWebView = message.webView
        Task { @MainActor in
            guard hasRecentUserTouch(on: sourceWebView) else { return }
            copyTextToPasteboard(payload)
        }
    }

    @MainActor
    static func copyTextToPasteboard(_ text: String) {
        let now = CFAbsoluteTimeGetCurrent()
        recentWriteTimestamps.removeAll { now - $0 > rateLimitWindowSeconds }
        guard recentWriteTimestamps.count < maxWritesPerWindow else { return }
        recentWriteTimestamps.append(now)

        UIPasteboard.general.string = text
        let isDuplicateFeedback = (lastCopiedText == text && (now - lastCopiedAt) < 0.4)
        lastCopiedText = text
        lastCopiedAt = now
        if !isDuplicateFeedback {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            CopiedHUD.show(String(localized: "已复制"))
        }
    }

    @MainActor
    private static func topPresenter(for webView: WKWebView) -> UIViewController? {
        let rootVC = webView.window?.rootViewController
            ?? UIApplication.shared.connectedScenes
                .compactMap({ $0 as? UIWindowScene })
                .flatMap({ $0.windows })
                .first(where: { $0.isKeyWindow })?.rootViewController
        guard var top = rootVC else { return nil }
        while let presented = top.presentedViewController, !presented.isBeingDismissed {
            top = presented
        }
        return top
    }

    @MainActor
    private static func allowDialogPresentation() -> Bool {
        let now = CFAbsoluteTimeGetCurrent()
        recentDialogTimestamps.removeAll { now - $0 > dialogRateLimitWindowSeconds }
        guard recentDialogTimestamps.count < maxDialogsPerWindow else { return false }
        recentDialogTimestamps.append(now)
        return true
    }

    @MainActor
    private static func safePresenter(for webView: WKWebView) -> UIViewController? {
        guard webView.window != nil else { return nil }
        guard let presenter = topPresenter(for: webView) else { return nil }
        guard presenter.presentedViewController == nil,
              !presenter.isBeingPresented,
              !presenter.isBeingDismissed else {
            return nil
        }
        return presenter
    }

    @MainActor
    static func presentAlert(from webView: WKWebView, message: String, completionHandler: @escaping () -> Void) {
        let once = OneShotCompletion(completionHandler, fallback: ())
        guard allowDialogPresentation(), let presenter = safePresenter(for: webView) else {
            once.resolve(())
            return
        }
        let alert = UIAlertController(title: String(localized: "网页内容提示"), message: message, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: String(localized: "确定"), style: .default) { _ in
            once.resolve(())
        })
        presenter.present(alert, animated: true)
    }

    @MainActor
    static func presentConfirm(from webView: WKWebView, message: String, completionHandler: @escaping (Bool) -> Void) {
        let once = OneShotCompletion(completionHandler, fallback: false)
        guard allowDialogPresentation(), let presenter = safePresenter(for: webView) else {
            once.resolve(false)
            return
        }
        let alert = UIAlertController(title: String(localized: "网页内容提示"), message: message, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel) { _ in
            once.resolve(false)
        })
        alert.addAction(UIAlertAction(title: String(localized: "确定"), style: .default) { _ in
            once.resolve(true)
        })
        presenter.present(alert, animated: true)
    }

    @MainActor
    static func presentPrompt(
        from webView: WKWebView,
        prompt: String,
        defaultText: String?,
        completionHandler: @escaping (String?) -> Void
    ) {
        let once = OneShotCompletion(completionHandler, fallback: nil)
        guard allowDialogPresentation(), let presenter = safePresenter(for: webView) else {
            once.resolve(nil)
            return
        }
        let alert = UIAlertController(title: String(localized: "网页内容提示"), message: prompt, preferredStyle: .alert)
        alert.addTextField { field in
            field.text = defaultText
        }
        alert.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel) { _ in
            once.resolve(nil)
        })
        alert.addAction(UIAlertAction(title: String(localized: "确定"), style: .default) { [weak alert] _ in
            once.resolve(alert?.textFields?.first?.text ?? "")
        })
        presenter.present(alert, animated: true)
    }

    /// Presents an external HTTP(S) link in an in-app SFSafariViewController so untrusted HTML
    /// cannot silently trigger arbitrary Universal Links to external apps.
    @MainActor
    @discardableResult
    static func presentSafariLink(from webView: WKWebView, url: URL) -> Bool {
        let safeURL = MarkdownContentView.canonicalWebURL(url)
        guard let scheme = safeURL.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = safeURL.host, !host.isEmpty else {
            return false
        }
        guard allowDialogPresentation(), let presenter = safePresenter(for: webView) else {
            return false
        }
        let configuration = SFSafariViewController.Configuration()
        configuration.entersReaderIfAvailable = false
        configuration.barCollapsingEnabled = true
        let safariVC = SFSafariViewController(url: safeURL, configuration: configuration)
        safariVC.preferredControlTintColor = UIColor.systemIndigo
        safariVC.dismissButtonStyle = .done
        presenter.present(safariVC, animated: true)
        return true
    }

    /// Presents an on-demand native confirmation alert showing the exact prompt text before an
    /// embedded widget is allowed to dispatch a chat message to the active conversation.
    @MainActor
    static func presentSendMessageConfirmation(
        from webView: WKWebView,
        messageText: String,
        completionHandler: @escaping (Bool) -> Void
    ) {
        let once = OneShotCompletion(completionHandler, fallback: false)
        guard allowDialogPresentation(), let presenter = safePresenter(for: webView) else {
            once.resolve(false)
            return
        }
        let trimmed = messageText.trimmingCharacters(in: .whitespacesAndNewlines)
        let preview: String
        if trimmed.count > 400 {
            preview = String(trimmed.prefix(400)) + "… (\(trimmed.count))"
        } else {
            preview = trimmed
        }
        let title = "\(String(localized: "网页内容提示")) · \(String(localized: "发送消息"))"
        let alert = UIAlertController(title: title, message: preview, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: String(localized: "取消"), style: .cancel) { _ in
            once.resolve(false)
        })
        alert.addAction(UIAlertAction(title: String(localized: "发送"), style: .default) { _ in
            once.resolve(true)
        })
        presenter.present(alert, animated: true)
    }
}

public struct HTMLWebViewRepresentable: UIViewRepresentable {
    public let url: URL
    public var isDark: Bool = false

    public final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate {
        var lastURL: URL?
        var lastIsDark: Bool = false
        var isGenerativeUI: Bool = false
        var loadGeneration: UInt64 = 0
        var loadTask: Task<Void, Never>?

        public func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            MGYWebViewClipboardBridge.handleScriptMessage(message)
        }

        public func webView(
            _ webView: WKWebView,
            decidePolicyFor navigationAction: WKNavigationAction
        ) async -> WKNavigationActionPolicy {
            guard let targetURL = navigationAction.request.url else {
                return .cancel
            }
            let lowerAbsolute = targetURL.absoluteString.lowercased()
            let scheme = targetURL.scheme?.lowercased() ?? ""
            let isMainFrame = navigationAction.targetFrame?.isMainFrame ?? true
            if lowerAbsolute == "about:blank" || lowerAbsolute == "about:srcdoc" {
                return .allow
            }
            // Documents are always loaded via loadHTMLString(..., baseURL: about:blank) with strict CSP.
            // Never permit direct file:// navigation, which would reload raw HTML from disk without CSP.
            if scheme == "file" || targetURL.isFileURL {
                return .cancel
            }
            if isMainFrame {
                if navigationAction.navigationType == .linkActivated,
                   (scheme == "http" || scheme == "https") {
                    await MainActor.run {
                        if MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) {
                            _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: targetURL)
                        }
                    }
                }
                return .cancel
            }
            // Subframe lock: deny all external http/https subframes; allow only inline data:/blob: frames.
            if scheme == "data" || scheme == "blob" {
                return .allow
            }
            return .cancel
        }

        @MainActor
        public func webView(
            _ webView: WKWebView,
            runJavaScriptAlertPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo,
            completionHandler: @escaping @MainActor () -> Void
        ) {
            MGYWebViewClipboardBridge.presentAlert(from: webView, message: message, completionHandler: completionHandler)
        }

        @MainActor
        public func webView(
            _ webView: WKWebView,
            runJavaScriptConfirmPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo,
            completionHandler: @escaping @MainActor (Bool) -> Void
        ) {
            MGYWebViewClipboardBridge.presentConfirm(from: webView, message: message, completionHandler: completionHandler)
        }

        @MainActor
        public func webView(
            _ webView: WKWebView,
            runJavaScriptTextInputPanelWithPrompt prompt: String,
            defaultText: String?,
            initiatedByFrame frame: WKFrameInfo,
            completionHandler: @escaping @MainActor (String?) -> Void
        ) {
            MGYWebViewClipboardBridge.presentPrompt(
                from: webView,
                prompt: prompt,
                defaultText: defaultText,
                completionHandler: completionHandler
            )
        }
    }

    public func makeCoordinator() -> Coordinator { Coordinator() }
    
    public func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.allowsInlineMediaPlayback = true
        config.preferences.setValue(false, forKey: "allowFileAccessFromFileURLs")
        let prefs = WKWebpagePreferences()
        prefs.allowsContentJavaScript = true
        config.defaultWebpagePreferences = prefs
        let controller = WKUserContentController()
        controller.addUserScript(MGYWebViewClipboardBridge.makeUserScript())
        controller.add(WeakWKScriptMessageHandler(delegate: context.coordinator), name: MGYWebViewClipboardBridge.handlerName)
        config.userContentController = controller
        let webView = WKWebView(frame: .zero, configuration: config)
        webView.allowsBackForwardNavigationGestures = false
        webView.scrollView.contentInsetAdjustmentBehavior = .automatic
        webView.navigationDelegate = context.coordinator
        webView.uiDelegate = context.coordinator
        MGYWebViewClipboardBridge.installUserInteractionTracker(on: webView)
        loadDocument(into: webView, coordinator: context.coordinator)
        return webView
    }

    public static func dismantleUIView(_ uiView: WKWebView, coordinator: Coordinator) {
        coordinator.loadTask?.cancel()
        coordinator.loadTask = nil
        uiView.configuration.userContentController.removeScriptMessageHandler(forName: MGYWebViewClipboardBridge.handlerName)
        MGYWebViewClipboardBridge.removeUserInteractionTracker(from: uiView)
        uiView.navigationDelegate = nil
        uiView.uiDelegate = nil
    }
    
    public func updateUIView(_ uiView: WKWebView, context: Context) {
        if context.coordinator.lastURL != url {
            loadDocument(into: uiView, coordinator: context.coordinator)
        } else if context.coordinator.lastIsDark != isDark {
            context.coordinator.lastIsDark = isDark
            if context.coordinator.isGenerativeUI {
                applyWebViewBackground(uiView, isGenerativeUI: true, isDark: isDark)
                let js = AntigravityHTMLThemeHelper.liveThemeUpdateJS(isDark: isDark, mode: .standalone)
                uiView.evaluateJavaScript(js, completionHandler: nil)
            }
        }
    }

    nonisolated private static func readBoundedHTML(from url: URL, maxBytes: Int = 20 * 1024 * 1024) -> String? {
        if let fileSize = (try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize), fileSize > maxBytes {
            return nil
        }
        guard let data = try? Data(contentsOf: url, options: .mappedIfSafe), data.count <= maxBytes else {
            return nil
        }
        if let utf8 = String(data: data, encoding: .utf8) {
            return utf8
        }
        if let utf16 = String(data: data, encoding: .utf16) {
            return utf16
        }
        return String(decoding: data, as: UTF8.self)
    }

    private func loadDocument(into webView: WKWebView, coordinator: Coordinator) {
        coordinator.lastURL = url
        coordinator.lastIsDark = isDark
        coordinator.loadTask?.cancel()
        coordinator.loadGeneration &+= 1
        let gen = coordinator.loadGeneration
        let targetURL = url
        let darkSnapshot = isDark

        coordinator.loadTask = Task { @MainActor [weak webView, weak coordinator] in
            let rawHTML = await Task.detached(priority: .userInitiated) {
                Self.readBoundedHTML(from: targetURL)
            }.value
            guard let webView, let coordinator, !Task.isCancelled, coordinator.loadGeneration == gen else { return }
            let currentIsDark = coordinator.lastIsDark
            if let rawHTML {
                let prepared = AntigravityHTMLThemeHelper.prepareStandaloneHTML(rawHTML, isDark: currentIsDark)
                coordinator.isGenerativeUI = prepared.isGenerativeUI
                applyWebViewBackground(webView, isGenerativeUI: prepared.isGenerativeUI, isDark: currentIsDark)
                webView.loadHTMLString(prepared.html, baseURL: URL(string: "about:blank"))
            } else {
                _ = darkSnapshot
                coordinator.isGenerativeUI = false
                applyWebViewBackground(webView, isGenerativeUI: false, isDark: currentIsDark)
                let emptyHTML = "<!DOCTYPE html><html><head><meta charset=\"utf-8\">\(AntigravityHTMLThemeHelper.strictCSPMetaTag)</head><body></body></html>"
                webView.loadHTMLString(emptyHTML, baseURL: URL(string: "about:blank"))
            }
        }
    }

    private func applyWebViewBackground(_ webView: WKWebView, isGenerativeUI: Bool, isDark: Bool) {
        let bg: UIColor = isGenerativeUI
            ? AntigravityHTMLThemeHelper.darkBackgroundUIColor(isDark: isDark)
            : .white
        webView.isOpaque = !isGenerativeUI
        webView.backgroundColor = bg
        webView.scrollView.backgroundColor = bg
    }
}

// MARK: - Activity View Controller for Sharing files

public struct ShareSheetView: UIViewControllerRepresentable {
    public let activityItems: [Any]
    public let onDismiss: (() -> Void)?
    
    public init(activityItems: [Any], onDismiss: (() -> Void)? = nil) {
        self.activityItems = activityItems
        self.onDismiss = onDismiss
    }
    
    public func makeUIViewController(context: Context) -> UIActivityViewController {
        let controller = UIActivityViewController(activityItems: activityItems, applicationActivities: nil)
        controller.completionWithItemsHandler = { _, _, _, _ in
            self.onDismiss?()
        }
        return controller
    }
    
    public func updateUIViewController(_ uiViewController: UIActivityViewController, context: Context) {}
}

// MARK: - Safe Image Activity Item Source (Prevent WeChat Extension Jetsam OOM)

public final class ImageActivityItemSource: NSObject, UIActivityItemSource {
    public let fileURL: URL
    public let title: String
    
    public init(fileURL: URL, title: String) {
        self.fileURL = fileURL
        self.title = title
        super.init()
    }
    
    public func activityViewControllerPlaceholderItem(_ activityViewController: UIActivityViewController) -> Any {
        return fileURL
    }
    
    public func activityViewController(_ activityViewController: UIActivityViewController, itemForActivityType activityType: UIActivity.ActivityType?) -> Any? {
        let typeString = activityType?.rawValue.lowercased() ?? ""
        let isWeChat = typeString.contains("tencent") || typeString.contains("xin")
        
        if isWeChat {
            // Stream image dimensions via CGImageSourceCreateWithURL (zero full-file RAM copy)
            // to guard WeChat's ~60MB share extension sandbox against oversized images (> 3000px).
            let sourceOpts: [CFString: Any] = [kCGImageSourceShouldCache: false]
            if let source = CGImageSourceCreateWithURL(fileURL as CFURL, sourceOpts as CFDictionary),
               let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
               let height = properties[kCGImagePropertyPixelHeight] as? Int,
               let width = properties[kCGImagePropertyPixelWidth] as? Int,
               height > 3000 || width > 3000 {
                
                // Downscale proportionally so max dimension is 3000px for safe memory consumption inside WeChat's extension
                let maxDim = 3000
                let options: [CFString: Any] = [
                    kCGImageSourceThumbnailMaxPixelSize: maxDim,
                    kCGImageSourceCreateThumbnailFromImageAlways: true,
                    kCGImageSourceCreateThumbnailWithTransform: true,
                    kCGImageSourceShouldCacheImmediately: true
                ]
                if let cgDownscaled = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) {
                    let downscaledImg = UIImage(cgImage: cgDownscaled)
                    if let jpegData = downscaledImg.jpegData(compressionQuality: 0.85) {
                        let tempPath = (NSTemporaryDirectory() as NSString).appendingPathComponent("wechat_\(fileURL.lastPathComponent).jpg")
                        let tempURL = URL(fileURLWithPath: tempPath)
                        try? jpegData.write(to: tempURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                        return tempURL
                    }
                }
            }
        }
        
        // For Save to Photos, AirDrop, Files, Copy, etc., always provide the 100% original full-res file!
        return fileURL
    }
    
    public func activityViewControllerLinkMetadata(_ activityViewController: UIActivityViewController) -> LPLinkMetadata? {
        let metadata = LPLinkMetadata()
        metadata.title = title
        
        // Stream a lightweight 300px thumbnail directly from disk without loading the full file into memory on the main thread
        let sourceOpts: [CFString: Any] = [kCGImageSourceShouldCache: false]
        if let source = CGImageSourceCreateWithURL(fileURL as CFURL, sourceOpts as CFDictionary) {
            let options: [CFString: Any] = [
                kCGImageSourceThumbnailMaxPixelSize: 300,
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceShouldCacheImmediately: true
            ]
            if let cgThumb = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) {
                let thumb = UIImage(cgImage: cgThumb)
                metadata.iconProvider = NSItemProvider(object: thumb)
                metadata.imageProvider = NSItemProvider(object: thumb)
            }
        }
        return metadata
    }
}

// MARK: - Native URL Activity Item Sources (WeChat & Third-Party Share Extension Compatible)

/// 直接返回原生 `NSURL` 的分享数据源。
/// 避免 SwiftUI `ShareLink` 通过 `CoreTransferable` 将 `public.url` 封装成 `NSData`（bplist00）
/// 导致微信等使用 `loadItem(forTypeIdentifier: "public.url")` 校验 `NSURL` 的分享扩展报错
/// 「不支持的分享类型，无法分享到微信」。
public final class URLActivityItemSource: NSObject, UIActivityItemSource {
    public let url: URL
    public let title: String?
    public let subject: String?
    private let iconThumbnail: UIImage?

    public init(
        url: URL,
        title: String? = nil,
        subject: String? = nil,
        icon: UIImage? = nil
    ) {
        self.url = url
        self.title = title
        self.subject = subject
        self.iconThumbnail = icon.map { Self.makeIconThumbnail($0) }
        super.init()
    }

    public func activityViewControllerPlaceholderItem(_ activityViewController: UIActivityViewController) -> Any {
        return url
    }

    public func activityViewController(
        _ activityViewController: UIActivityViewController,
        itemForActivityType activityType: UIActivity.ActivityType?
    ) -> Any? {
        return url
    }

    public func activityViewController(
        _ activityViewController: UIActivityViewController,
        subjectForActivityType activityType: UIActivity.ActivityType?
    ) -> String {
        return subject ?? title ?? ""
    }

    public func activityViewControllerLinkMetadata(_ activityViewController: UIActivityViewController) -> LPLinkMetadata? {
        let metadata = LPLinkMetadata()
        metadata.originalURL = url
        metadata.url = url
        if let title, !title.isEmpty {
            metadata.title = title
        }
        if let iconThumbnail {
            metadata.iconProvider = NSItemProvider(object: iconThumbnail)
        }
        return metadata
    }

    private static func makeIconThumbnail(_ image: UIImage, maxDimension: CGFloat = 128) -> UIImage {
        let size = image.size
        guard size.width > 0, size.height > 0 else { return image }
        let longest = max(size.width, size.height)
        if longest <= maxDimension {
            return image
        }
        let scale = maxDimension / longest
        let targetSize = CGSize(width: round(size.width * scale), height: round(size.height * scale))
        let format = UIGraphicsImageRendererFormat.default()
        format.scale = 1
        format.opaque = false
        return UIGraphicsImageRenderer(size: targetSize, format: format).image { _ in
            image.draw(in: CGRect(origin: .zero, size: targetSize))
        }
    }
}

/// 附带推荐文案的分享数据源：对微信/QQ/企业微信、拷贝、隔空投送、阅读列表返回 `nil`，
/// 保证目标端收到单个纯净原生 `NSURL`（微信将自动抓取网页 OG 元数据展示卡片）；
/// 对信息、邮件、备忘录、社交应用等仍保留推荐文案。
public final class ShareMessageActivityItemSource: NSObject, UIActivityItemSource {
    public let message: String

    public init(message: String) {
        self.message = message
        super.init()
    }

    public func activityViewControllerPlaceholderItem(_ activityViewController: UIActivityViewController) -> Any {
        return message
    }

    public func activityViewController(
        _ activityViewController: UIActivityViewController,
        itemForActivityType activityType: UIActivity.ActivityType?
    ) -> Any? {
        if let activityType {
            let raw = activityType.rawValue.lowercased()
            if raw.contains("tencent")
                || raw.contains("xin")
                || activityType == .copyToPasteboard
                || activityType == .airDrop
                || activityType == .addToReadingList {
                return nil
            }
        }
        return message
    }
}

public enum NativeSharePresenter {
    @MainActor
    public static func shareURL(
        _ url: URL,
        title: String? = nil,
        subject: String? = nil,
        message: String? = nil,
        icon: UIImage? = nil,
        from presenter: UIViewController? = nil,
        sourceView: UIView? = nil
    ) {
        guard let host = presenter ?? topViewController() else { return }
        var items: [Any] = [
            URLActivityItemSource(url: url, title: title, subject: subject, icon: icon)
        ]
        if let message, !message.isEmpty {
            items.append(ShareMessageActivityItemSource(message: message))
        }
        let controller = UIActivityViewController(activityItems: items, applicationActivities: nil)
        if let popover = controller.popoverPresentationController {
            let anchor = sourceView ?? host.view
            popover.sourceView = anchor
            popover.sourceRect = CGRect(
                x: anchor?.bounds.midX ?? 0,
                y: anchor?.bounds.midY ?? 0,
                width: 0,
                height: 0
            )
            popover.permittedArrowDirections = []
        }
        host.present(controller, animated: true)
    }

    @MainActor
    public static func shareItems(
        _ items: [Any],
        from presenter: UIViewController? = nil,
        sourceView: UIView? = nil
    ) {
        guard !items.isEmpty, let host = presenter ?? topViewController() else { return }
        let controller = UIActivityViewController(activityItems: items, applicationActivities: nil)
        if let popover = controller.popoverPresentationController {
            let anchor = sourceView ?? host.view
            popover.sourceView = anchor
            popover.sourceRect = CGRect(
                x: anchor?.bounds.midX ?? 0,
                y: anchor?.bounds.midY ?? 0,
                width: 0,
                height: 0
            )
            popover.permittedArrowDirections = []
        }
        host.present(controller, animated: true)
    }

    @MainActor
    private static func topViewController() -> UIViewController? {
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
