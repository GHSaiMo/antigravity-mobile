import SwiftUI
import AVFoundation
import CryptoKit

func formatFileSize(_ bytes: Int64) -> String {
    if bytes >= 1 << 20 { return String(format: "%.1f MB", Double(bytes) / 1_048_576.0) }
    if bytes >= 1 << 10 { return "\(Int((Double(bytes) / 1024.0).rounded())) KB" }
    return "\(bytes) B"
}

/// Square badge for a file type: the app's file icon when one exists, otherwise the extension on a tinted tile.
struct FileTypeBadge: View {
    let fileName: String
    var size: CGFloat = 36
    
    var body: some View {
        let iconName = FileIconResolver.resolveIcon(for: fileName)
        let isWeChat = FileIconResolver.isWeChatChatArchive(fileName)
        let isFullBleed = FileIconResolver.isFullBleedSquareIcon(iconName)
        let accent = FileIconResolver.resolve(for: fileName).color
        let cornerRadius = max(8, size * 0.24)
        
        Group {
            if isWeChat, UIImage(named: "file_icon_wechat") != nil {
                Image("file_icon_wechat")
                    .resizable()
                    .scaledToFill()
            } else if let icon = iconName, isFullBleed, UIImage(named: icon) != nil {
                Image(icon)
                    .resizable()
                    .scaledToFill()
            } else if let icon = iconName, UIImage(named: icon) != nil {
                Image(icon)
                    .resizable()
                    .scaledToFit()
                    .padding(size * 0.20)
            } else {
                Text(extLabel)
                    .font(.system(size: size * 0.28, weight: .bold))
                    .foregroundColor(.indigo)
                    .lineLimit(1)
                    .minimumScaleFactor(0.6)
            }
        }
        .frame(width: size, height: size)
        .background(
            isWeChat
                ? Color(red: 0x07/255.0, green: 0xC1/255.0, blue: 0x60/255.0)
                : (iconName != nil && !isFullBleed ? accent.opacity(0.14) : Color.indigo.opacity(0.12))
        )
        .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
        .overlay {
            if iconName != nil && !isFullBleed && !isWeChat {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .stroke(accent.opacity(0.28), lineWidth: 0.6)
            }
        }
    }
    
    private var extLabel: String {
        let ext = (fileName as NSString).pathExtension.uppercased()
        return ext.isEmpty ? "FILE" : String(ext.prefix(4))
    }
}

/// Chip for a file attached to the draft: type badge, name, size / upload state, remove button.
struct DraftFileChipView: View {
    let file: DraftFile
    let onRemove: () -> Void
    let onRetry: () -> Void
    
    private var isBusy: Bool { file.state == .compressing || file.state == .pending || file.state == .uploading }
    
    var body: some View {
        ZStack(alignment: .topTrailing) {
            Button(action: {
                if file.state == .failed {
                    onRetry()
                }
            }) {
                HStack(spacing: 8) {
                    ZStack {
                        FileTypeBadge(fileName: file.name, size: 36)
                        if isBusy {
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(Color.black.opacity(0.50))
                                .frame(width: 36, height: 36)
                            UploadProgressRing(
                                progress: (file.state == .uploading || file.state == .compressing) && file.progress > 0 ? file.progress : nil,
                                size: 24,
                                lineWidth: 2.8
                            )
                        } else if file.state == .failed {
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(Color.black.opacity(0.50))
                                .frame(width: 36, height: 36)
                            Image(systemName: "arrow.clockwise")
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundColor(.white)
                        }
                    }
                    VStack(alignment: .leading, spacing: 1) {
                        Text(file.name)
                            .font(.system(size: 13, weight: .medium))
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .foregroundColor(.primary)
                        Text(subtitle)
                            .font(.system(size: 11))
                            .monospacedDigit()
                            .foregroundColor(file.state == .failed ? .red : .secondary)
                            .lineLimit(1)
                    }
                    .padding(.trailing, 10)
                }
                .padding(.horizontal, 8)
                .frame(height: 52)
                .frame(maxWidth: 240, alignment: .leading)
                .background(Color(uiColor: .secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(file.state == .failed ? Color.red : Color.secondary.opacity(0.25), lineWidth: 1)
                )
                .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .allowsHitTesting(file.state == .failed)
            
            Button(action: onRemove) {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(.white)
                    .background(Circle().fill(Color.black.opacity(0.65)))
            }
            .buttonStyle(.plain)
            .offset(x: 4, y: -4)
        }
        .padding(.top, 4)
        .padding(.trailing, 4)
    }
    
    private var subtitle: String {
        let sizeText = formatFileSize(file.size)
        let estTokens = file.resolvedEstimatedTokens
        let tokenSuffix = estTokens >= 10_000
            ? " · ~\(AccountQuotaSheet.formatTokensCompact(estTokens)) tok"
            : ""
        let prefix = FileIconResolver.isWeChatChatArchive(file.name)
            ? String(localized: "微信聊天记录 · \(sizeText)")
            : "\(sizeText)\(tokenSuffix)"
        switch file.state {
        case .failed:
            return String(localized: "上传失败，点按重试")
        case .done:
            return prefix
        case .compressing where file.progress > 0:
            let percent = max(1, min(99, Int((file.progress * 100).rounded())))
            return String(localized: "压缩中 \(percent)%", locale: AppUILanguage.westernDigitLocale)
        case .compressing:
            return String(localized: "视频压缩中...")
        case .uploading where file.progress > 0:
            let percent = max(1, min(99, Int((file.progress * 100).rounded())))
            return "\(prefix) · \(percent)%"
        default:
            return String(localized: "\(prefix) · 上传中")
        }
    }
}

/// Circular upload progress ring aligned with Android's Material3 CircularProgressIndicator:
/// - Determinate (`progress > 0`): translucent white track + clockwise white arc from 12 o'clock.
/// - Indeterminate (`progress == nil` or `<= 0`): subtle track + smoothly rotating connecting arc.
private struct UploadProgressRing: View {
    let progress: Double?
    var size: CGFloat = 24
    var lineWidth: CGFloat = 2.8

    var body: some View {
        if let progress, progress > 0 {
            let clamped = min(max(progress, 0.03), 1.0)
            ZStack {
                Circle()
                    .stroke(Color.white.opacity(0.28), lineWidth: lineWidth)
                Circle()
                    .trim(from: 0, to: clamped)
                    .stroke(
                        Color.white,
                        style: StrokeStyle(lineWidth: lineWidth, lineCap: .round)
                    )
                    .rotationEffect(.degrees(-90))
                    .animation(.linear(duration: 0.10), value: clamped)
            }
            .frame(width: size, height: size)
        } else {
            IndeterminateUploadRing(size: size, lineWidth: lineWidth)
        }
    }
}

private struct IndeterminateUploadRing: View {
    let size: CGFloat
    let lineWidth: CGFloat
    @State private var rotation: Double = 0

    var body: some View {
        ZStack {
            Circle()
                .stroke(Color.white.opacity(0.14), lineWidth: lineWidth)
            Circle()
                .trim(from: 0, to: 0.24)
                .stroke(
                    Color.white.opacity(0.9),
                    style: StrokeStyle(lineWidth: lineWidth, lineCap: .round)
                )
                .rotationEffect(.degrees(rotation))
        }
        .frame(width: size, height: size)
        .onAppear {
            rotation = 0
            withAnimation(.linear(duration: 0.9).repeatForever(autoreverses: false)) {
                rotation = 360
            }
        }
    }
}

/// File card shown in a user message bubble for files attached to that message.
struct MessageFileCardView: View {
    let file: AttachmentRules.ParsedFile
    let onTap: () -> Void
    
    private var typeLabel: String {
        FileIconResolver.isWeChatChatArchive(file.name) ? String(localized: "微信聊天记录") : file.ext.uppercased()
    }
    
    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 10) {
                FileTypeBadge(fileName: file.name, size: 36)
                VStack(alignment: .leading, spacing: 1) {
                    Text(file.name)
                        .font(.system(size: 13, weight: .medium))
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .foregroundColor(.primary)
                    Text("\(typeLabel) · \(file.sizeLabel)")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .frame(maxWidth: 280, alignment: .leading)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Color.secondary.opacity(0.2), lineWidth: 0.5)
            )
        }
        .buttonStyle(.plain)
    }
}

// MARK: - Unified Video Media Thumbnail & Full-Screen Preview Player

public struct DraftVideoPreviewItem: Identifiable, Hashable, Sendable {
    public let id: String
    public let url: URL
    public let title: String

    public init(id: String = UUID().uuidString, url: URL, title: String) {
        self.id = id
        self.url = url
        self.title = title
    }
}

@MainActor
final class DraftVideoThumbnailCache {
    static let shared = DraftVideoThumbnailCache()
    struct Entry {
        let image: UIImage
        let durationLabel: String?
    }
    private var entries: [String: Entry] = [:]
    private var localFileCache: [String: URL] = [:]
    private var memoryWarningObserver: NSObjectProtocol?

    private init() {
        memoryWarningObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.clearAll()
            }
        }
    }

    func clearAll() {
        entries.removeAll(keepingCapacity: false)
        localFileCache.removeAll(keepingCapacity: false)
    }

    func cached(for key: String) -> Entry? { entries[key] }

    func store(_ entry: Entry, for key: String) {
        if entries.count > 48 { entries.removeAll(keepingCapacity: true) }
        entries[key] = entry
    }

    func cachedLocalVideoURL(for remoteURL: URL) -> URL? {
        if let u = localFileCache[remoteURL.absoluteString], FileManager.default.fileExists(atPath: u.path) {
            return u
        }
        return nil
    }

    nonisolated static func formatDuration(_ seconds: Double) -> String? {
        guard seconds.isFinite && seconds > 0 else { return nil }
        let total = max(1, Int(seconds.rounded()))
        let m = total / 60
        let s = total % 60
        return String(format: "%d:%02d", m, s)
    }

    static func generateThumbnail(from localURL: URL) async -> Entry? {
        await Task.detached(priority: .userInitiated) { () -> Entry? in
            guard FileManager.default.fileExists(atPath: localURL.path) else { return nil }
            let asset = AVURLAsset(url: localURL)
            let durationSecs = (try? await asset.load(.duration))?.seconds ?? 0
            let gen = AVAssetImageGenerator(asset: asset)
            gen.appliesPreferredTrackTransform = true
            gen.maximumSize = CGSize(width: 320, height: 320)
            let time = CMTime(seconds: min(0.2, max(0, durationSecs * 0.05)), preferredTimescale: 600)
            guard let cgImg = try? gen.copyCGImage(at: time, actualTime: nil)
                ?? (try? gen.copyCGImage(at: .zero, actualTime: nil)) else {
                return nil
            }
            return Entry(image: UIImage(cgImage: cgImg), durationLabel: formatDuration(durationSecs))
        }.value
    }

    func resolvePlayableLocalURL(for url: URL, preferredExtension: String = "mp4") async -> URL? {
        if url.isFileURL {
            return FileManager.default.fileExists(atPath: url.path) ? url : nil
        }
        let key = url.absoluteString
        if let existing = cachedLocalVideoURL(for: url) {
            return existing
        }
        let ext = url.pathExtension.isEmpty ? (preferredExtension.isEmpty ? "mp4" : preferredExtension) : url.pathExtension
        let lastSeg = url.lastPathComponent
        if let persistentHit = await Task.detached(priority: .utility, operation: {
            CacheManager.shared.cachedMediaFileURL(forKey: key, preferredExtension: ext)
                ?? (!lastSeg.isEmpty ? CacheManager.shared.cachedMediaFileURL(forKey: lastSeg, preferredExtension: ext) : nil)
        }).value {
            if localFileCache.count >= 64 { localFileCache.removeAll(keepingCapacity: true) }
            localFileCache[key] = persistentHit
            return persistentHit
        }
        let isGatewayOrigin = NetworkTransport.isConfiguredGatewayOrigin(url)
        var req = URLRequest(url: url)
        req.timeoutInterval = 90
        if isGatewayOrigin,
           let token = KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken,
           !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        do {
            // Stream remote video directly to disk via NetworkTransport.download (supports E2EE + auth)
            // instead of buffering multi-tens-of-MB videos into RAM.
            let (tempURL, http) = try await NetworkTransport.shared.download(request: req, allowE2EE: isGatewayOrigin)
            defer { try? FileManager.default.removeItem(at: tempURL) }
            guard (200...299).contains(http.statusCode) else {
                return nil
            }
            if let saved = await Task.detached(priority: .utility, operation: {
                CacheManager.shared.storeMediaFile(from: tempURL, forKeys: [key, lastSeg], preferredExtension: ext)
            }).value {
                if localFileCache.count >= 64 { localFileCache.removeAll(keepingCapacity: true) }
                localFileCache[key] = saved
                return saved
            }
            return nil
        } catch {
            return nil
        }
    }
}

/// Square video thumbnail tile matching the exact size, corner radius, and remove button of draft images.
struct DraftVideoThumbnailTile: View {
    let file: DraftFile
    let draftKey: String
    var size: CGFloat = 68
    var cornerRadius: CGFloat = 13
    let onPreview: (DraftVideoPreviewItem) -> Void
    let onRemove: () -> Void
    let onRetry: () -> Void

    @State private var thumbnail: UIImage? = nil
    @State private var durationLabel: String? = nil

    private var isBusy: Bool { file.state == .compressing || file.state == .pending || file.state == .uploading }

    private var resolvedMediaURL: URL? {
        if !draftKey.isEmpty, !file.fileName.isEmpty {
            let local = DraftFileStore.shared.localURL(for: file, key: draftKey)
            if FileManager.default.fileExists(atPath: local.path) {
                return local
            }
        }
        if let baseURL = AppSettings.shared.serverURL {
            if let attId = file.attachmentId, !attId.isEmpty {
                return baseURL.appendingPathComponent("api/v1/attachments").appendingPathComponent(attId)
            }
            if let gwPath = file.gatewayPath, !gwPath.isEmpty {
                let resolved = APIClient.shared.resolveMediaURL(gwPath, baseURL: baseURL)
                return URL(string: resolved)
            }
        }
        return nil
    }

    var body: some View {
        ZStack(alignment: .topTrailing) {
            Button {
                if file.state == .failed {
                    onRetry()
                } else if let url = resolvedMediaURL {
                    onPreview(DraftVideoPreviewItem(id: file.id, url: url, title: file.name))
                }
            } label: {
                ZStack {
                    if let thumbnail {
                        Image(uiImage: thumbnail)
                            .resizable()
                            .scaledToFill()
                    } else {
                        LinearGradient(
                            colors: [Color(white: 0.18), Color(white: 0.11)],
                            startPoint: .topLeading,
                            endPoint: .bottomTrailing
                        )
                    }

                    if isBusy {
                        Color.black.opacity(0.45)
                        UploadProgressRing(
                            progress: (file.state == .uploading || file.state == .compressing) && file.progress > 0 ? file.progress : nil,
                            size: size >= 64 ? 26 : 22,
                            lineWidth: 2.6
                        )
                    } else if file.state == .failed {
                        Color.black.opacity(0.52)
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundColor(.white)
                    } else {
                        Circle()
                            .fill(Color.black.opacity(0.56))
                            .frame(width: size >= 64 ? 26 : 22, height: size >= 64 ? 26 : 22)
                            .overlay(
                                Image(systemName: "play.fill")
                                    .font(.system(size: size >= 64 ? 11 : 9.5, weight: .bold))
                                    .foregroundColor(.white)
                                    .offset(x: 1)
                            )
                    }

                    // Bottom-left compact video tag (duration or VIDEO badge)
                    VStack {
                        Spacer(minLength: 0)
                        HStack(spacing: 3) {
                            Image(systemName: "video.fill")
                                .font(.system(size: 8, weight: .bold))
                            if let durationLabel {
                                Text(durationLabel)
                                    .font(.system(size: 9, weight: .semibold))
                                    .monospacedDigit()
                            } else {
                                Text(extBadge)
                                    .font(.system(size: 8.5, weight: .semibold))
                            }
                            Spacer(minLength: 0)
                        }
                        .foregroundColor(.white)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 2.5)
                        .background(
                            LinearGradient(
                                colors: [Color.clear, Color.black.opacity(0.72)],
                                startPoint: .top,
                                endPoint: .bottom
                            )
                        )
                    }
                }
                .frame(width: size, height: size)
                .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
                .contentShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                        .stroke(file.state == .failed ? Color.red.opacity(0.85) : Color.white.opacity(0.16), lineWidth: file.state == .failed ? 1.2 : 0.8)
                )
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "预览视频 \(file.name)"))

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onRemove()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color.black.opacity(0.68))
                        .frame(width: size >= 64 ? 21 : 19, height: size >= 64 ? 21 : 19)
                    Image(systemName: "xmark")
                        .font(.system(size: size >= 64 ? 9.5 : 9, weight: .bold))
                        .foregroundColor(.white)
                }
            }
            .buttonStyle(.plain)
            .padding(size >= 64 ? 4.5 : 3.5)
            .accessibilityLabel(String(localized: "移除视频"))
        }
        .task(id: "\(file.id)|\(file.fileName)|\(file.attachmentId ?? "")") {
            if let cached = DraftVideoThumbnailCache.shared.cached(for: file.id) {
                thumbnail = cached.image
                durationLabel = cached.durationLabel
                return
            }
            guard let url = resolvedMediaURL else { return }
            let localURL: URL?
            if url.isFileURL {
                localURL = url
            } else if file.size <= 15 * 1024 * 1024 || DraftVideoThumbnailCache.shared.cachedLocalVideoURL(for: url) != nil {
                let ext = (file.name as NSString).pathExtension
                localURL = await DraftVideoThumbnailCache.shared.resolvePlayableLocalURL(for: url, preferredExtension: ext.isEmpty ? "mp4" : ext)
            } else {
                localURL = nil
            }
            guard let localURL else { return }
            if let generated = await DraftVideoThumbnailCache.generateThumbnail(from: localURL) {
                DraftVideoThumbnailCache.shared.store(generated, for: file.id)
                thumbnail = generated.image
                durationLabel = generated.durationLabel
            }
        }
    }

    private var extBadge: String {
        let ext = (file.name as NSString).pathExtension.uppercased()
        return ext.isEmpty ? "VIDEO" : String(ext.prefix(4))
    }
}

/// Unified square video card inside sent user message bubbles (matches user image thumbnails + tap-to-preview).
struct MessageVideoThumbnailCard: View {
    let file: AttachmentRules.ParsedFile
    var size: CGFloat = 136
    let onPreview: (DraftVideoPreviewItem) -> Void

    @State private var thumbnail: UIImage? = nil
    @State private var durationLabel: String? = nil

    private var resolvedURL: URL? {
        if FileManager.default.fileExists(atPath: file.path) {
            return URL(fileURLWithPath: file.path)
        }
        if let baseURL = AppSettings.shared.serverURL {
            let resolved = APIClient.shared.resolveMediaURL(file.path, baseURL: baseURL)
            return URL(string: resolved)
        }
        return nil
    }

    var body: some View {
        Button {
            if let url = resolvedURL {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onPreview(DraftVideoPreviewItem(id: file.id, url: url, title: file.name))
            }
        } label: {
            ZStack {
                if let thumbnail {
                    Image(uiImage: thumbnail)
                        .resizable()
                        .scaledToFill()
                } else {
                    LinearGradient(
                        colors: [Color(white: 0.19), Color(white: 0.11)],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                }

                Circle()
                    .fill(Color.black.opacity(0.55))
                    .frame(width: 38, height: 38)
                    .overlay(
                        Image(systemName: "play.fill")
                            .font(.system(size: 16, weight: .bold))
                            .foregroundColor(.white)
                            .offset(x: 1.5)
                    )

                VStack {
                    Spacer(minLength: 0)
                    HStack(spacing: 4) {
                        Image(systemName: "video.fill")
                            .font(.system(size: 10, weight: .semibold))
                        Text(durationLabel ?? file.sizeLabel)
                            .font(.system(size: 10.5, weight: .semibold))
                            .monospacedDigit()
                            .lineLimit(1)
                        Spacer(minLength: 0)
                    }
                    .foregroundColor(.white)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 5)
                    .background(
                        LinearGradient(
                            colors: [Color.clear, Color.black.opacity(0.75)],
                            startPoint: .top,
                            endPoint: .bottom
                        )
                    )
                }
            }
            .frame(width: size, height: size)
            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
        .task(id: file.path) {
            if let cached = DraftVideoThumbnailCache.shared.cached(for: file.path) {
                thumbnail = cached.image
                durationLabel = cached.durationLabel
                return
            }
            guard let url = resolvedURL else { return }
            let localURL: URL?
            if url.isFileURL {
                localURL = FileManager.default.fileExists(atPath: url.path) ? url : nil
            } else if DraftVideoThumbnailCache.shared.cachedLocalVideoURL(for: url) != nil || Self.isSmallEnoughForAutoThumb(file.sizeLabel) {
                let ext = (file.name as NSString).pathExtension
                localURL = await DraftVideoThumbnailCache.shared.resolvePlayableLocalURL(for: url, preferredExtension: ext.isEmpty ? "mp4" : ext)
            } else {
                localURL = nil
            }
            if let localURL,
               let generated = await DraftVideoThumbnailCache.generateThumbnail(from: localURL) {
                DraftVideoThumbnailCache.shared.store(generated, for: file.path)
                thumbnail = generated.image
                durationLabel = generated.durationLabel
            }
        }
    }

    private static func isSmallEnoughForAutoThumb(_ sizeLabel: String) -> Bool {
        let lower = sizeLabel.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if lower.hasSuffix("kb") || lower.hasSuffix(" b") || lower.hasSuffix("bytes") { return true }
        if lower.hasSuffix("mb"), let val = Double(lower.replacingOccurrences(of: "mb", with: "").trimmingCharacters(in: .whitespaces)) {
            return val <= 15.0
        }
        return false
    }
}

/// Full-screen video player sheet supporting both local draft videos and E2EE/authenticated gateway videos.
public struct DraftVideoPreviewSheet: View {
    public let item: DraftVideoPreviewItem
    @Environment(\.dismiss) private var dismiss
    @State private var playableURL: URL? = nil
    @State private var loadFailed: Bool = false
    @State private var dragOffsetY: CGFloat = 0

    public init(item: DraftVideoPreviewItem) {
        self.item = item
    }

    private var dismissProgress: Double {
        min(1.0, max(0.0, Double(dragOffsetY) / 260.0))
    }

    public var body: some View {
        ZStack(alignment: .topTrailing) {
            Color.black.opacity(1.0 - dismissProgress * 0.55)
                .ignoresSafeArea()

            Group {
                if let playableURL {
                    NativeVideoPlayerViewer(url: playableURL)
                        .ignoresSafeArea()
                } else if loadFailed {
                    VStack(spacing: 10) {
                        Image(systemName: "video.slash")
                            .font(.system(size: 32))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "无法加载视频预览"))
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(.white.opacity(0.85))
                    }
                } else {
                    ProgressView()
                        .tint(.white)
                        .scaleEffect(1.1)
                }
            }
            .offset(y: dragOffsetY)
            .scaleEffect(1.0 - dismissProgress * 0.08)

            HStack {
                Text(item.title)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(.white.opacity(0.9))
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 6)
                    .background(Color.black.opacity(0.45), in: Capsule())

                Spacer(minLength: 12)

                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 14, weight: .bold))
                        .foregroundColor(.white)
                        .frame(width: 34, height: 34)
                        .background(Color.black.opacity(0.55), in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "关闭"))
            }
            .padding(.horizontal, 16)
            .padding(.top, 14)
            .opacity(1.0 - dismissProgress * 1.2)
        }
        .simultaneousGesture(
            DragGesture(minimumDistance: 18)
                .onChanged { value in
                    // Only track clear downward swipes so horizontal scrubbing on AVPlayer stays smooth
                    guard value.translation.height > 0,
                          abs(value.translation.height) > abs(value.translation.width) * 1.35 else {
                        return
                    }
                    dragOffsetY = value.translation.height
                }
                .onEnded { value in
                    guard dragOffsetY > 0 else { return }
                    let shouldDismiss = value.translation.height > 96 || value.predictedEndTranslation.height > 210
                    if shouldDismiss {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        dismiss()
                    } else {
                        withAnimation(.spring(response: 0.24, dampingFraction: 0.85)) {
                            dragOffsetY = 0
                        }
                    }
                }
        )
        .task(id: item.url) {
            let ext = (item.title as NSString).pathExtension
            if let local = await DraftVideoThumbnailCache.shared.resolvePlayableLocalURL(for: item.url, preferredExtension: ext) {
                playableURL = local
                if DraftVideoThumbnailCache.shared.cached(for: item.id) == nil,
                   let generated = await DraftVideoThumbnailCache.generateThumbnail(from: local) {
                    DraftVideoThumbnailCache.shared.store(generated, for: item.id)
                }
            } else {
                loadFailed = true
            }
        }
    }
}
