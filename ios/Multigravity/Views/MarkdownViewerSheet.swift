import Foundation
import SwiftUI
import UIKit
import PhotosUI
import AVFoundation
import CryptoKit

// MARK: - Markdown Viewer Sheet (Implementation Plan & Markdown Artifacts)
public struct MarkdownViewerSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    public let data: MarkdownFileViewerData
    public let cascadeId: String?
    public let onDismiss: (() -> Void)?
    public let onProceed: (() -> Void)?
    public let onRetry: (() -> Void)?
    public let onRefresh: (() -> Void)?
    
    @State private var previewImage: IdentifiableImage? = nil
    @State private var isShowingDocumentPicker: Bool = false
    @State private var toastSuccessMessage: String? = nil
    @State private var toastErrorMessage: String? = nil
    @State private var toastErrorNonce: Int = 0
    @State private var previewQuickLookURL: URL? = nil
    @State private var previewQuickLookTitle: String = ""
    @State private var previewHTMLURL: URL? = nil
    @State private var previewHTMLTitle: String = ""
    private struct FailedLinkedFileDownload {
        let uri: String
        let fileName: String
        let isHTML: Bool
    }

    @State private var isDownloadingLinkedFile: Bool = false
    @State private var downloadingLinkedFileName: String = ""
    @State private var linkedFileDownloadTask: Task<Void, Never>? = nil
    @State private var activeLinkedFileDownloadID: UUID? = nil
    @State private var failedLinkedFileDownload: FailedLinkedFileDownload? = nil
    @State private var artifactSnapshots: [ArtifactSnapshotItem] = []
    @State private var selectedSnapshot: ArtifactSnapshotItem? = nil
    @State private var showSnapshotsSheet: Bool = false
    @State private var translatedMarkdown: String? = nil
    @State private var isTranslatingMarkdown: Bool = false
    @State private var showOriginalMarkdown: Bool = false
    @State private var showRawLatexSource: Bool = false
    @State private var pendingExternalLink: PendingExternalLink? = nil
    @State private var inAppBrowserItem: IdentifiableURL? = nil
    @State private var preparedShareURL: URL? = nil
    
    public init(
        data: MarkdownFileViewerData,
        cascadeId: String? = nil,
        onDismiss: (() -> Void)? = nil,
        onProceed: (() -> Void)? = nil,
        onRetry: (() -> Void)? = nil,
        onRefresh: (() -> Void)? = nil
    ) {
        self.data = data
        self.cascadeId = cascadeId
        self.onDismiss = onDismiss
        self.onProceed = onProceed
        self.onRetry = onRetry
        self.onRefresh = onRefresh
    }
    
    private var activeRawMarkdown: String {
        selectedSnapshot?.content ?? data.content
    }

    private var isLatexDocument: Bool {
        LaTeXDocumentConverter.isLatexDocumentPath(data.title)
            || LaTeXDocumentConverter.isLatexDocumentPath(data.uri)
    }

    private var hasMarkdownTranslation: Bool {
        guard !isLatexDocument, AIAssistManager.shared.isStepDetailTranslateActive else { return false }
        return translatedMarkdown != nil
            || AIAssistManager.shared.cachedMarkdownProseTranslation(activeRawMarkdown, kind: "artifact") != nil
    }

    private var displayedMarkdown: String {
        if isLatexDocument {
            if showRawLatexSource {
                let fence = LaTeXDocumentConverter.safeBacktickFence(for: activeRawMarkdown)
                return "\(fence)tex-raw\n\(activeRawMarkdown)\n\(fence)"
            }
            return LaTeXDocumentConverter.toMarkdown(activeRawMarkdown)
        }
        guard !showOriginalMarkdown, AIAssistManager.shared.isStepDetailTranslateActive else {
            return activeRawMarkdown
        }
        if let tr = translatedMarkdown, !tr.isEmpty {
            return tr
        }
        if let cached = AIAssistManager.shared.cachedMarkdownProseTranslation(activeRawMarkdown, kind: "artifact") {
            return cached
        }
        return activeRawMarkdown
    }

    private var canShareDocument: Bool {
        if let fileURL = data.cachedFileURL, FileManager.default.fileExists(atPath: fileURL.path) {
            return true
        }
        return !data.content.isEmpty
    }

    private var effectiveShareURL: URL? {
        if let fileURL = data.cachedFileURL, FileManager.default.fileExists(atPath: fileURL.path) {
            return fileURL
        }
        return preparedShareURL
    }

    private nonisolated static func writeShareFile(
        content: String,
        title: String,
        uri: String,
        id: String,
        isLatex: Bool
    ) -> URL? {
        guard !content.isEmpty else { return nil }
        let baseName = title.isEmpty ? "document" : title
        let safeName = baseName.replacingOccurrences(of: "/", with: "_")
        let lowerExt = (safeName as NSString).pathExtension.lowercased()
        let fileName: String = {
            if lowerExt == "md" || lowerExt == "markdown" || lowerExt == "tex" || lowerExt == "latex" {
                return safeName
            }
            return isLatex ? "\(safeName).tex" : "\(safeName).md"
        }()
        let uriKey = uri.isEmpty ? id : uri
        let digest = SHA256.hash(data: Data(uriKey.utf8))
        let hashPrefix = digest.compactMap { String(format: "%02x", $0) }.prefix(8).joined()
        let tempDir = FileManager.default.temporaryDirectory.appendingPathComponent("md-share-\(hashPrefix)", isDirectory: true)
        try? FileManager.default.createDirectory(at: tempDir, withIntermediateDirectories: true)
        let tempURL = tempDir.appendingPathComponent(fileName)
        do {
            try content.write(to: tempURL, atomically: true, encoding: .utf8)
            return tempURL
        } catch {
            return nil
        }
    }
    
    public var body: some View {
        NavigationStack {
            GeometryReader { geometry in
                let viewportWidth = geometry.size.width
                let isWideLayout = horizontalSizeClass == .regular || viewportWidth >= 640
                let horizontalPadding: CGFloat = isWideLayout ? 24 : 16
                let resolvedContentWidth: CGFloat? = viewportWidth > 0
                    ? (isWideLayout ? min(viewportWidth, chatReadableMaxWidth) : viewportWidth)
                    : nil
                let availableMarkdownWidth: CGFloat? = resolvedContentWidth.map {
                    max($0 - horizontalPadding * 2, 160)
                }

                ZStack(alignment: .bottom) {
                    ScrollView(.vertical, showsIndicators: true) {
                        VStack(alignment: .leading, spacing: 14) {
                            // Main Markdown Content Body
                            if data.isLoading {
                                VStack(spacing: 12) {
                                    ProgressView()
                                        .scaleEffect(1.1)
                                    Text("正在从电脑端拉取文档...")
                                        .font(.system(size: 13.5))
                                        .foregroundColor(.secondary)
                                }
                                .frame(maxWidth: .infinity, minHeight: 240)
                            } else if let err = data.errorMessage {
                                VStack(spacing: 12) {
                                    Image(systemName: "exclamationmark.triangle.fill")
                                        .font(.system(size: 32))
                                        .foregroundColor(.orange)
                                    Text(err)
                                        .font(.system(size: 14))
                                        .foregroundColor(.secondary)
                                        .multilineTextAlignment(.center)
                                        .padding(.horizontal, 24)
                                    if let retry = onRetry {
                                        Button("重新加载", action: retry)
                                            .buttonStyle(.borderedProminent)
                                            .padding(.top, 4)
                                    }
                                }
                                .frame(maxWidth: .infinity, minHeight: 240)
                            } else if data.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                VStack(spacing: 8) {
                                    Image(systemName: "doc.text")
                                        .font(.system(size: 32))
                                        .foregroundColor(.secondary)
                                    Text("文档内容为空")
                                        .font(.system(size: 14))
                                        .foregroundColor(.secondary)
                                }
                                .frame(maxWidth: .infinity, minHeight: 200)
                            } else {
                                if let snap = selectedSnapshot {
                                    HStack(spacing: 8) {
                                        Label("正在预览历史版本 v\(snap.index)", systemImage: "clock.arrow.circlepath")
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundColor(.indigo)
                                        Spacer()
                                        Button("返回最新") { selectedSnapshot = nil }
                                            .font(.system(size: 12, weight: .semibold))
                                    }
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(Color.indigo.opacity(0.1))
                                    .clipShape(RoundedRectangle(cornerRadius: 8))
                                }
                                MarkdownContentView(content: displayedMarkdown, onImageTap: { url in
                                    previewImage = IdentifiableImage(url: url)
                                })
                                .environment(\.currentCascadeId, cascadeId)
                                .environment(\.markdownAllowLazyBlockStack, true)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            }
                        }
                        .padding(.horizontal, horizontalPadding)
                        .padding(.top, 14)
                        .padding(.bottom, data.canProceed ? 90 : 32)
                        .environment(\.markdownAvailableWidth, availableMarkdownWidth)
                        .frame(width: resolvedContentWidth, alignment: .leading)
                        .frame(maxWidth: .infinity, alignment: .center)
                    }
                    .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    
                    // Bottom Fixed Proceed Bar (when planning mode artifact needs approval)
                    if data.canProceed {
                        VStack(spacing: 0) {
                            Divider()
                            HStack(spacing: 12) {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("方案查阅完毕")
                                        .font(.system(size: 11.5, weight: .medium))
                                        .foregroundColor(.secondary)
                                    Text("点击立即进入自动化执行")
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                }
                                
                                Spacer()
                                
                                Button(action: {
                                    onProceed?()
                                }) {
                                    HStack(spacing: 6) {
                                        Image(systemName: "play.fill")
                                            .font(.system(size: 12, weight: .bold))
                                        Text(AppUILanguage.current == .en ? "Proceed" : String(localized: "确认执行"))
                                            .font(.system(size: 13.5, weight: .semibold))
                                    }
                                    .foregroundColor(.white)
                                    .padding(.horizontal, 16)
                                    .padding(.vertical, 9)
                                    .background(Color.blue)
                                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                                    .shadow(color: Color.blue.opacity(0.35), radius: 5, x: 0, y: 2.5)
                                }
                                .buttonStyle(.plain)
                            }
                            .padding(.horizontal, horizontalPadding)
                            .padding(.vertical, 10)
                            .frame(width: resolvedContentWidth, alignment: .leading)
                            .frame(maxWidth: .infinity, alignment: .center)
                            .background(Color(uiColor: .systemBackground).opacity(0.95))
                        }
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
            }
            .navigationTitle(data.title.isEmpty ? String(localized: "文档详情") : data.title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        if effectiveShareURL == nil, canShareDocument {
                            preparedShareURL = Self.writeShareFile(
                                content: data.content,
                                title: data.title,
                                uri: data.uri,
                                id: data.id,
                                isLatex: isLatexDocument
                            )
                        }
                        if effectiveShareURL != nil {
                            isShowingDocumentPicker = true
                        }
                    }) {
                        Image(systemName: "square.and.arrow.down")
                            .font(.system(size: 16, weight: .semibold))
                    }
                    .disabled(!canShareDocument)
                    .accessibilityLabel("存储到“文件”")
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    if isLatexDocument && !data.isLoading && !activeRawMarkdown.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showRawLatexSource.toggle()
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: showRawLatexSource ? "doc.richtext" : "chevron.left.forwardslash.chevron.right")
                                    .font(.system(size: 12.5, weight: .semibold))
                                Text(showRawLatexSource ? String(localized: "预览") : String(localized: "源码"))
                                    .font(.system(size: 12.5, weight: .semibold))
                            }
                            .foregroundColor(showRawLatexSource ? .indigo : .primary)
                        }
                        .accessibilityLabel(showRawLatexSource ? String(localized: "预览") : String(localized: "源码"))
                    }
                    if isTranslatingMarkdown && !hasMarkdownTranslation {
                        ProgressView()
                            .controlSize(.small)
                    } else if hasMarkdownTranslation {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showOriginalMarkdown.toggle()
                        } label: {
                            Image(systemName: showOriginalMarkdown ? "character.bubble" : "character.bubble.fill")
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundColor(showOriginalMarkdown ? .primary : .indigo)
                        }
                        .accessibilityLabel(showOriginalMarkdown ? String(localized: "查看译文") : String(localized: "查看原文"))
                    }
                    if artifactSnapshots.count > 1 {
                        Button {
                            showSnapshotsSheet = true
                        } label: {
                            Image(systemName: "clock.arrow.circlepath")
                                .font(.system(size: 15, weight: .semibold))
                        }
                        .accessibilityLabel("查看历史版本")
                    }
                    if let url = effectiveShareURL {
                        ShareLink(item: url, preview: SharePreview(data.title.isEmpty ? String(localized: "文档详情") : data.title)) {
                            Image(systemName: "square.and.arrow.up")
                                .font(.system(size: 16, weight: .semibold))
                        }
                        .accessibilityLabel("分享")
                    }
                }
            }
            .task(id: "\(data.id)|\(data.uri)|\(data.title)|\(data.content.count)|\(data.cachedFileURL?.path ?? "")") {
                if let fileURL = data.cachedFileURL, FileManager.default.fileExists(atPath: fileURL.path) {
                    preparedShareURL = fileURL
                    return
                }
                guard !data.content.isEmpty else {
                    preparedShareURL = nil
                    return
                }
                let content = data.content
                let title = data.title
                let uri = data.uri
                let id = data.id
                let isLatex = isLatexDocument
                let url = await Task.detached(priority: .utility) {
                    Self.writeShareFile(content: content, title: title, uri: uri, id: id, isLatex: isLatex)
                }.value
                guard !Task.isCancelled else { return }
                preparedShareURL = url
            }
            .task(id: "\(data.uri)|\(data.isLoading)|\(selectedSnapshot?.index ?? -1)|\(activeRawMarkdown.count)|\(AIAssistManager.shared.isStepDetailTranslateActive)") {
                let raw = activeRawMarkdown
                showOriginalMarkdown = false
                if isLatexDocument {
                    translatedMarkdown = nil
                    return
                }
                translatedMarkdown = AIAssistManager.shared.cachedMarkdownProseTranslation(raw, kind: "artifact")
                guard !data.isLoading,
                      AIAssistManager.shared.isStepDetailTranslateActive,
                      AIAssistManager.needsStepDetailTranslation(raw) else { return }
                try? await Task.sleep(nanoseconds: 400_000_000)
                guard !Task.isCancelled else { return }
                isTranslatingMarkdown = true
                defer { isTranslatingMarkdown = false }
                let tr = await AIAssistManager.shared.translateMarkdownProseOnDemand(
                    raw,
                    kind: "artifact",
                    sourceModule: "ios.markdown_viewer",
                    cascadeId: cascadeId
                )
                guard !Task.isCancelled else { return }
                if let tr {
                    translatedMarkdown = tr
                }
            }
            .task(id: data.uri) {
                guard let cid = cascadeId, !cid.isEmpty,
                      let gw = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
                if let list = try? await APIClient.shared.fetchArtifactSnapshots(
                    cascadeId: cid,
                    uri: data.uri,
                    artifactName: data.title,
                    baseURL: gw
                ), list.count > 1 {
                    artifactSnapshots = list
                }
            }
            .sheet(isPresented: $showSnapshotsSheet) {
                ArtifactSnapshotsSheet(snapshots: artifactSnapshots) { snap in
                    selectedSnapshot = snap
                }
                .mgyPresentationSizingPage()
            }
            .sheet(isPresented: $isShowingDocumentPicker) {
                if let url = effectiveShareURL {
                    DocumentExporterRepresentable(url: url) { _ in
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        toastSuccessMessage = String(localized: "已保存至“文件”")
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2.6) {
                            toastSuccessMessage = nil
                        }
                    }
                }
            }
        }
        .presentationDragIndicator(.visible)
        .mgyPresentationSizingPage()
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
            } else if let err = toastErrorMessage {
                VStack(spacing: 12) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 36, weight: .semibold))
                        .foregroundColor(.orange)
                    Text(err)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(.primary)
                        .multilineTextAlignment(.center)
                    if let failed = failedLinkedFileDownload {
                        HStack(spacing: 16) {
                            Button {
                                toastErrorMessage = nil
                                failedLinkedFileDownload = nil
                            } label: {
                                Text("取消")
                                    .font(.system(size: 13.5, weight: .medium))
                                    .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)

                            Button {
                                toastErrorMessage = nil
                                failedLinkedFileDownload = nil
                                downloadAndPresentLinkedFile(uri: failed.uri, fileName: failed.fileName, isHTML: failed.isHTML)
                            } label: {
                                Text("重试")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundColor(.indigo)
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.top, 2)
                    }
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
            } else if isDownloadingLinkedFile {
                ZStack {
                    Color.black.opacity(0.12)
                        .ignoresSafeArea()
                        .onTapGesture {
                            cancelLinkedFileDownload()
                        }

                    VStack(spacing: 12) {
                        ProgressView()
                            .scaleEffect(1.1)
                        Text(downloadingLinkedFileName.isEmpty ? String(localized: "正在下载文件") : downloadingLinkedFileName)
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundColor(.primary)
                            .lineLimit(2)
                            .multilineTextAlignment(.center)
                        Button {
                            cancelLinkedFileDownload()
                        } label: {
                            Text("取消")
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundColor(.secondary)
                                .padding(.horizontal, 14)
                                .padding(.vertical, 4)
                        }
                        .buttonStyle(.plain)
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
                }
                .transition(.opacity)
            }
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.78), value: toastSuccessMessage)
        .animation(.spring(response: 0.3, dampingFraction: 0.78), value: toastErrorMessage)
        .animation(.easeInOut(duration: 0.15), value: isDownloadingLinkedFile)
        .fullScreenCover(item: $previewImage) { item in
            ImageViewerSheet(item: item)
                .presentationBackground(.clear)
                .ignoresSafeArea()
        }
        .environment(\.openURL, OpenURLAction { url in
            if let copyEntry = InlineCopyActionRegistry.shared.resolve(url) {
                performInlineCopy(copyEntry)
                return .handled
            }
            if InlineCopyActionRegistry.isInternalCopyURL(url) {
                return .handled
            }
            if url.scheme?.lowercased() == "conversation" {
                guard let targetId = MarkdownContentView.conversationId(from: url),
                      AppSettings.shared.isPaired else { return .handled }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if let onDismiss {
                    onDismiss()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) {
                        NotificationCenter.default.post(name: .openConversationById, object: targetId)
                    }
                } else {
                    NotificationCenter.default.post(name: .openConversationById, object: targetId)
                }
                return .handled
            }
            if MarkdownContentView.isExternalWebURL(url) {
                let webURL = MarkdownContentView.canonicalWebURL(url)
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let title = InlineCopyActionRegistry.shared.resolveExternalLinkTitle(for: webURL)
                pendingExternalLink = PendingExternalLink(url: webURL, displayTitle: title)
                return .handled
            }
            let route = LocalFileLinkRouter.route(url: url, defaultTitle: String(localized: "文档详情"))
            switch route {
            case .blockedOrIgnored:
                return .handled
            case .weChatArchive(let targetURI, let fileName):
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                downloadAndPresentLinkedFile(uri: targetURI, fileName: fileName, isHTML: false)
                return .handled
            case .downloadAndPreview(let targetURI, let fileName, let isHTML):
                let ext = LocalFileLinkRouter.extractSafeExtension(from: fileName)
                    .isEmpty ? LocalFileLinkRouter.extractSafeExtension(from: targetURI)
                    : LocalFileLinkRouter.extractSafeExtension(from: fileName)
                if LocalFileLinkRouter.videoExtensions.contains(ext) {
                    if let baseURL = AppSettings.shared.serverURL {
                        let resolved = APIClient.shared.resolveMediaURL(targetURI, baseURL: baseURL, cascadeId: cascadeId)
                        if let videoURL = URL(string: resolved),
                           let scheme = videoURL.scheme?.lowercased(),
                           (scheme == "http" || scheme == "https") {
                            previewQuickLookTitle = fileName
                            previewQuickLookURL = videoURL
                            return .handled
                        }
                    } else if let scheme = url.scheme?.lowercased(), (scheme == "http" || scheme == "https") {
                        previewQuickLookTitle = fileName
                        previewQuickLookURL = url
                        return .handled
                    }
                }
                if LocalFileLinkRouter.imageExtensions.contains(ext) {
                    let base = AppSettings.shared.serverURL ?? URL(string: "http://127.0.0.1:58900")!
                    let resolved = APIClient.shared.resolveMediaURL(targetURI, baseURL: base, cascadeId: cascadeId)
                    if let imgURL = URL(string: resolved) {
                        previewImage = IdentifiableImage(url: imgURL)
                        return .handled
                    }
                }
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                downloadAndPresentLinkedFile(uri: targetURI, fileName: fileName, isHTML: isHTML)
                return .handled
            case .markdownViewer(let targetURI, let title, _, _):
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                downloadAndPresentLinkedFile(uri: targetURI, fileName: title, isHTML: false)
                return .handled
            }
        })
        .onChange(of: data.uri) { _, _ in
            pendingExternalLink = nil
            cancelLinkedFileDownload()
            failedLinkedFileDownload = nil
        }
        .onDisappear {
            pendingExternalLink = nil
            cancelLinkedFileDownload()
            failedLinkedFileDownload = nil
        }
        .externalLinkActionDialog(
            pending: $pendingExternalLink,
            onOpenInDefaultBrowser: { url in
                let webURL = MarkdownContentView.canonicalWebURL(url)
                guard let scheme = webURL.scheme?.lowercased(),
                      (scheme == "http" || scheme == "https"),
                      let host = webURL.host,
                      !host.isEmpty else {
                    return
                }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                UIApplication.shared.open(webURL, options: [:]) { opened in
                    if !opened {
                        Task { @MainActor in
                            inAppBrowserItem = IdentifiableURL(url: webURL)
                        }
                    }
                }
            },
            onPreviewInApp: { url in
                let webURL = MarkdownContentView.canonicalWebURL(url)
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                inAppBrowserItem = IdentifiableURL(url: webURL)
            }
        )
        .fullScreenCover(item: $inAppBrowserItem) { item in
            SafariWebViewSheet(url: item.url) {
                inAppBrowserItem = nil
            }
        }
        .sheet(isPresented: Binding(
            get: { previewQuickLookURL != nil },
            set: { if !$0 { previewQuickLookURL = nil } }
        )) {
            if let qlURL = previewQuickLookURL {
                QuickLookPreviewSheet(url: qlURL, title: previewQuickLookTitle) {
                    previewQuickLookURL = nil
                }
                .presentationDragIndicator(.visible)
            }
        }
        .sheet(isPresented: Binding(
            get: { previewHTMLURL != nil },
            set: { if !$0 { previewHTMLURL = nil } }
        )) {
            if let htmlURL = previewHTMLURL {
                HTMLPreviewSheet(url: htmlURL, title: previewHTMLTitle) {
                    previewHTMLURL = nil
                }
                .presentationDragIndicator(.visible)
            }
        }
    }

    private func showErrorToast(_ msg: String, duration: TimeInterval = 3.0) {
        toastErrorNonce += 1
        let nonce = toastErrorNonce
        toastErrorMessage = msg
        DispatchQueue.main.asyncAfter(deadline: .now() + duration) {
            if toastErrorNonce == nonce && toastErrorMessage == msg {
                toastErrorMessage = nil
                failedLinkedFileDownload = nil
            }
        }
    }

    private func cancelLinkedFileDownload() {
        activeLinkedFileDownloadID = nil
        linkedFileDownloadTask?.cancel()
        linkedFileDownloadTask = nil
        isDownloadingLinkedFile = false
    }

    private func downloadAndPresentLinkedFile(uri: String, fileName: String, isHTML: Bool) {
        activeLinkedFileDownloadID = nil
        linkedFileDownloadTask?.cancel()
        linkedFileDownloadTask = nil
        failedLinkedFileDownload = nil
        toastErrorMessage = nil

        guard let baseURL = AppSettings.shared.serverURL ?? AppSettings.shared.gatewayURL else {
            if let cached = DocumentCacheManager.shared.getCachedDocument(for: uri, fileName: fileName, cascadeId: cascadeId) {
                let resolvedName = cached.fileName ?? fileName
                if isHTML {
                    previewHTMLTitle = resolvedName
                    previewHTMLURL = cached.url
                } else {
                    previewQuickLookTitle = resolvedName
                    previewQuickLookURL = cached.url
                }
            } else {
                showErrorToast(String(localized: "未连接到网关服务器"))
            }
            return
        }

        let downloadID = UUID()
        activeLinkedFileDownloadID = downloadID
        downloadingLinkedFileName = fileName
        isDownloadingLinkedFile = true
        let cid = cascadeId
        linkedFileDownloadTask = Task { @MainActor in
            defer {
                if activeLinkedFileDownloadID == downloadID {
                    activeLinkedFileDownloadID = nil
                    isDownloadingLinkedFile = false
                    linkedFileDownloadTask = nil
                }
            }
            do {
                let (localURL, resolvedName) = try await APIClient.shared.downloadFile(
                    uri: uri,
                    cascadeId: cid,
                    baseURL: baseURL,
                    revalidateCache: true
                )
                guard !Task.isCancelled, activeLinkedFileDownloadID == downloadID else { return }
                failedLinkedFileDownload = nil
                if isHTML {
                    previewHTMLTitle = resolvedName
                    previewHTMLURL = localURL
                } else {
                    previewQuickLookTitle = resolvedName
                    previewQuickLookURL = localURL
                }
            } catch {
                guard !Task.isCancelled, activeLinkedFileDownloadID == downloadID else { return }
                failedLinkedFileDownload = FailedLinkedFileDownload(uri: uri, fileName: fileName, isHTML: isHTML)
                showErrorToast(String(localized: "下载文档失败: \(error.localizedDescription)"), duration: 6.0)
            }
        }
    }
}
