import SwiftUI
import Foundation
import UIKit
import WebKit

// MARK: - In-Memory Cache for Agent Embed HTML Content

public struct AgentEmbedMcpContext: Sendable, Equatable {
    public let serverName: String
    public let toolName: String
    public let toolInput: String
    public let toolResult: String

    public init(
        serverName: String = "",
        toolName: String = "",
        toolInput: String = "",
        toolResult: String = ""
    ) {
        self.serverName = serverName
        self.toolName = toolName
        self.toolInput = toolInput
        self.toolResult = toolResult
    }

    public var isEmpty: Bool {
        serverName.isEmpty && toolName.isEmpty && toolInput.isEmpty && toolResult.isEmpty
    }
}

private final class AgentEmbedMcpContextBox: NSObject {
    let value: AgentEmbedMcpContext
    init(_ value: AgentEmbedMcpContext) { self.value = value }
}

public final class AgentEmbedCache: @unchecked Sendable {
    public static let shared = AgentEmbedCache()
    private let cache = NSCache<NSString, NSString>()
    private let mcpContextCache = NSCache<NSString, AgentEmbedMcpContextBox>()
    
    private init() {
        cache.countLimit = 100
        cache.totalCostLimit = 16 * 1024 * 1024
        mcpContextCache.countLimit = 100
        mcpContextCache.totalCostLimit = 4 * 1024 * 1024
    }
    
    public static func cacheKey(src: String, cascadeId: String?) -> String {
        let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return "\(cid)|\(src)"
    }

    public func content(for src: String, cascadeId: String? = nil) -> String? {
        let key = Self.cacheKey(src: src, cascadeId: cascadeId)
        return cache.object(forKey: key as NSString) as String?
    }
    
    public func insert(_ content: String, for src: String, cascadeId: String? = nil) {
        let key = Self.cacheKey(src: src, cascadeId: cascadeId)
        cache.setObject(content as NSString, forKey: key as NSString, cost: max(1, content.utf8.count))
    }

    public func mcpContext(for src: String, cascadeId: String? = nil) -> AgentEmbedMcpContext? {
        let key = Self.cacheKey(src: src, cascadeId: cascadeId)
        return mcpContextCache.object(forKey: key as NSString)?.value
    }

    public func insertMcpContext(_ context: AgentEmbedMcpContext?, for src: String, cascadeId: String? = nil) {
        let key = Self.cacheKey(src: src, cascadeId: cascadeId)
        if let context, !context.isEmpty {
            let cost = max(1, context.serverName.utf8.count + context.toolName.utf8.count + context.toolInput.utf8.count + context.toolResult.utf8.count)
            mcpContextCache.setObject(AgentEmbedMcpContextBox(context), forKey: key as NSString, cost: cost)
        } else {
            mcpContextCache.removeObject(forKey: key as NSString)
        }
    }
    
    public func remove(for src: String, cascadeId: String? = nil) {
        let key = Self.cacheKey(src: src, cascadeId: cascadeId)
        cache.removeObject(forKey: key as NSString)
        mcpContextCache.removeObject(forKey: key as NSString)
    }

    public func removeAll() {
        cache.removeAllObjects()
        mcpContextCache.removeAllObjects()
    }
}

// MARK: - AgentEmbedView

public struct AgentEmbedView: View {
    public let src: String
    
    @State private var htmlContent: String? = nil
    @State private var mcpContext: AgentEmbedMcpContext? = nil
    @State private var isLoading: Bool = false
    @State private var errorMessage: String? = nil
    @Environment(\.chatGestureFreeze) private var chatGestureFreeze
    @State private var heldHeight: CGFloat?
    @State private var embedHeight: CGFloat = 340
    @State private var heightFreezeToken = ChatGestureFreezeToken()
    @State private var loadFreezeToken = ChatGestureFreezeToken()
    @State private var detectedTitle: String? = nil
    @State private var isFullscreen: Bool = false
    @State private var reloadKey: Int = 0
    
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.currentCascadeId) private var currentCascadeId
    @Environment(\.addQuoteFromEmbed) private var addQuoteFromEmbed
    
    public init(src: String) {
        self.src = src
    }
    
    private var defaultTitle: String {
        Self.resolveDefaultTitle(from: src)
    }

    internal nonisolated static func resolveDefaultTitle(
        from src: String,
        fallback: String = String(localized: "交互预览")
    ) -> String {
        var clean = src.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
        if let hashIdx = clean.firstIndex(of: "#") {
            clean = String(clean[..<hashIdx])
        }
        if let queryIdx = clean.firstIndex(of: "?") {
            clean = String(clean[..<queryIdx])
        }
        clean = clean.replacingOccurrences(of: "\\", with: "/")
        let rawFilename = (clean as NSString).lastPathComponent
        let filename = rawFilename.removingPercentEncoding ?? rawFilename
        let nameWithoutExt = (filename as NSString).deletingPathExtension
        if !nameWithoutExt.isEmpty && nameWithoutExt != "interactive_preview" && nameWithoutExt != "widget" {
            return nameWithoutExt
        }
        return fallback
    }
    
    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // Header Bar
            HStack(spacing: 8) {
                HStack(spacing: 6) {
                    Image(systemName: "slider.horizontal.3")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.indigo)
                    
                    Text(detectedTitle ?? defaultTitle)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    
                    Text("可交互")
                        .font(.system(size: 9.5, weight: .bold))
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.12))
                        .foregroundColor(.indigo)
                        .clipShape(Capsule())
                }
                
                Spacer()
                
                // Refresh Button
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    AgentEmbedCache.shared.remove(for: src, cascadeId: currentCascadeId)
                    reloadKey += 1
                    Task {
                        await loadHtmlContent()
                    }
                }) {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(4)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("刷新交互组件")
                
                // Fullscreen Button
                if htmlContent != nil && errorMessage == nil {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        isFullscreen = true
                    }) {
                        Image(systemName: "arrow.up.left.and.arrow.down.right")
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundColor(.secondary)
                            .padding(4)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("全屏查看")
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
            .background(Color(uiColor: .tertiarySystemBackground).opacity(0.85))
            
            Divider()
            
            // Content Area
            ZStack(alignment: .bottomTrailing) {
                if let error = errorMessage {
                    VStack(alignment: .center, spacing: 10) {
                        HStack(spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 14))
                                .foregroundColor(.orange)
                            Text("交互卡片加载失败")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(.primary)
                        }
                        
                        Text(error)
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                            .multilineTextAlignment(.center)
                            .lineLimit(2)
                            .padding(.horizontal, 16)
                        
                        Button(action: {
                            Task {
                                await loadHtmlContent()
                            }
                        }) {
                            Text("重试")
                                .font(.system(size: 12, weight: .medium))
                                .padding(.horizontal, 14)
                                .padding(.vertical, 5)
                                .background(Color.indigo.opacity(0.12))
                                .foregroundColor(.indigo)
                                .clipShape(Capsule())
                        }
                        .buttonStyle(.plain)
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: heldHeight ?? 140)
                    .background(Color(uiColor: .secondarySystemBackground).opacity(0.3))
                } else if let html = htmlContent {
                    AgentEmbedWebView(
                        htmlContent: html,
                        isDark: colorScheme == .dark,
                        baseURL: URL(string: "about:blank"),
                        reloadKey: reloadKey,
                        embedSrc: src,
                        boundCascadeId: currentCascadeId ?? "",
                        mcpContext: mcpContext,
                        onHeightChange: { height in
                            guard height.isFinite, height > 0 else { return }
                            let target = max(160, min(height, 520)).rounded(.up)
                            guard target != embedHeight else { return }
                            heightFreezeToken.waitForIdle(on: chatGestureFreeze) {
                                guard target != embedHeight else { return }
                                // A web layout pass isn't a user expansion. Animating it feeds
                                // intermediate viewport sizes back into ResizeObserver.
                                var transaction = Transaction(animation: nil)
                                transaction.disablesAnimations = true
                                withTransaction(transaction) { embedHeight = target }
                            }
                        },
                        onTitleDetected: { title in
                            if let title, !title.isEmpty, self.detectedTitle == nil {
                                withAnimation(.easeInOut(duration: 0.2)) {
                                    self.detectedTitle = title
                                }
                            }
                        },
                        onQuoteText: addQuoteFromEmbed != nil ? { snippet in
                            addQuoteFromEmbed?(snippet)
                        } : nil
                    )
                    .frame(height: heldHeight ?? embedHeight)
                    .frame(maxWidth: .infinity)
                    
                    // Subtle hint pill if scrollable or for fullscreen
                    if embedHeight >= 480 {
                        Button(action: {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isFullscreen = true
                        }) {
                            HStack(spacing: 4) {
                                Image(systemName: "arrow.up.left.and.arrow.down.right")
                                    .font(.system(size: 9.5))
                                Text("全屏操作")
                                    .font(.system(size: 10, weight: .medium))
                            }
                            .foregroundColor(.secondary.opacity(0.85))
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3.5)
                            .background(Color(uiColor: .systemBackground).opacity(0.85))
                            .clipShape(Capsule())
                            .shadow(color: Color.black.opacity(0.08), radius: 2, y: 1)
                        }
                        .buttonStyle(.plain)
                        .padding(8)
                    }
                } else {
                    // Loading indicator
                    VStack(spacing: 8) {
                        ProgressView()
                            .scaleEffect(0.85)
                        Text("正在加载交互组件...")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: heldHeight ?? 160)
                }
            }
        }
        .background(Color(uiColor: .tertiarySystemBackground).opacity(0.5))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.secondary.opacity(0.2), lineWidth: 1)
        )
        .task(id: AgentEmbedCache.cacheKey(src: src, cascadeId: currentCascadeId)) {
            await loadHtmlContent()
        }
        .onDisappear {
            heightFreezeToken.cancel()
            loadFreezeToken.cancel()
        }
        .sheet(isPresented: $isFullscreen) {
            if let html = htmlContent {
                AgentEmbedFullscreenViewer(
                    htmlContent: html,
                    title: detectedTitle ?? defaultTitle,
                    baseURL: URL(string: "about:blank"),
                    embedSrc: src,
                    boundCascadeId: currentCascadeId ?? "",
                    mcpContext: mcpContext,
                    onQuoteText: addQuoteFromEmbed != nil ? { snippet in
                        addQuoteFromEmbed?(snippet)
                        isFullscreen = false
                    } : nil
                )
            }
        }
    }
    
    private func applyLoadedState(
        content: String?,
        mcpContext: AgentEmbedMcpContext?,
        error: String?
    ) {
        if chatGestureFreeze?.isActive == true {
            if heldHeight == nil {
                heldHeight = errorMessage != nil ? 140 : (htmlContent == nil ? 160 : embedHeight)
            }
            loadFreezeToken.waitForIdle(on: chatGestureFreeze) {
                heldHeight = nil
            }
        }
        self.htmlContent = content
        self.mcpContext = mcpContext
        self.errorMessage = error
    }

    private func loadHtmlContent() async {
        if let cached = AgentEmbedCache.shared.content(for: src, cascadeId: currentCascadeId) {
            applyLoadedState(
                content: cached,
                mcpContext: AgentEmbedCache.shared.mcpContext(for: src, cascadeId: currentCascadeId),
                error: nil
            )
            return
        }
        
        guard let baseURL = AppSettings.shared.gatewayURL else {
            applyLoadedState(content: nil, mcpContext: nil, error: String(localized: "未配置网关服务器"))
            return
        }
        
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        
        do {
            let resp = try await APIClient.shared.fetchFileContent(
                uri: src,
                cascadeId: currentCascadeId,
                baseURL: baseURL
            )
            let ctx = AgentEmbedMcpContext(
                serverName: resp.mcpServerName ?? "",
                toolName: resp.mcpToolName ?? "",
                toolInput: resp.mcpToolInput ?? "",
                toolResult: resp.mcpToolResult ?? ""
            )
            AgentEmbedCache.shared.insert(resp.content, for: src, cascadeId: currentCascadeId)
            AgentEmbedCache.shared.insertMcpContext(ctx.isEmpty ? nil : ctx, for: src, cascadeId: currentCascadeId)
            applyLoadedState(content: resp.content, mcpContext: ctx.isEmpty ? nil : ctx, error: nil)
        } catch APIError.serverError(let code, let msg) where msg.contains("[mcp_app_resource_failed]") {
            let detail = msg
                .replacingOccurrences(of: "[mcp_app_resource_failed]", with: "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            applyLoadedState(
                content: nil,
                mcpContext: nil,
                error: detail.isEmpty
                    ? APIError.serverError(statusCode: code, message: msg).localizedDescription
                    : detail
            )
        } catch {
            applyLoadedState(content: nil, mcpContext: nil, error: error.localizedDescription)
        }
    }
}

// MARK: - MCP App Namespace Helper

private enum AgentEmbedSecurityPolicy {
    /// Extracts ONLY an explicit `?serverName=` or `?server=` override (never falls back to URI host).
    static func extractExplicitMcpServer(from rawURI: String) -> String {
        let trimmed = rawURI.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
        guard !trimmed.isEmpty, let comps = URLComponents(string: trimmed) else { return "" }
        if let sn = comps.queryItems?.first(where: { $0.name == "serverName" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines), !sn.isEmpty {
            return sn
        }
        if let sn = comps.queryItems?.first(where: { $0.name == "server" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines), !sn.isEmpty {
            return sn
        }
        if let nestedUri = comps.queryItems?.first(where: { $0.name == "uri" || $0.name == "appUri" })?.value {
            return extractExplicitMcpServer(from: nestedUri)
        }
        return ""
    }

    static func extractMcpServer(from rawURI: String) -> String {
        let explicit = extractExplicitMcpServer(from: rawURI)
        if !explicit.isEmpty { return explicit }
        let trimmed = rawURI.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
        guard !trimmed.isEmpty else { return "" }
        let lower = trimmed.lowercased()
        if lower.hasPrefix("ui://") || lower.hasPrefix("mcp://") {
            guard let comps = URLComponents(string: trimmed) else { return "" }
            if let host = comps.host?.trimmingCharacters(in: .whitespacesAndNewlines), !host.isEmpty {
                return host
            }
            return ""
        }
        if let comps = URLComponents(string: trimmed),
           let nestedUri = comps.queryItems?.first(where: { $0.name == "uri" || $0.name == "appUri" })?.value {
            let nested = extractMcpServer(from: nestedUri)
            if !nested.isEmpty { return nested }
        }
        return ""
    }

    static func isToolAllowed(toolName: String, boundServer: String) -> Bool {
        let cleanTool = toolName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanTool.isEmpty, !boundServer.isEmpty else { return false }
        let expectedLower = boundServer.lowercased()
        if let slashIdx = cleanTool.firstIndex(of: "/") {
            let prefix = String(cleanTool[..<slashIdx]).lowercased()
            return prefix == expectedLower
        }
        if let colonIdx = cleanTool.firstIndex(of: ":") {
            let prefix = String(cleanTool[..<colonIdx]).lowercased()
            return prefix == expectedLower
        }
        if cleanTool.lowercased().hasPrefix("mcp_") {
            let expectedPrefix = "mcp_\(expectedLower)_"
            let expectedHyphenNormalized = "mcp_\(expectedLower.replacingOccurrences(of: "-", with: "_"))_"
            let lowerTool = cleanTool.lowercased()
            return lowerTool.hasPrefix(expectedPrefix) || lowerTool.hasPrefix(expectedHyphenNormalized)
        }
        return true
    }
}

// MARK: - AgentEmbed WKWebView Representable

public struct AgentEmbedWebView: UIViewRepresentable {
    public let htmlContent: String
    public let isDark: Bool
    public let baseURL: URL?
    public let reloadKey: Int
    public let embedSrc: String
    public let boundCascadeId: String
    public let mcpContext: AgentEmbedMcpContext?
    public let isGlobalSurface: Bool
    public var onHeightChange: ((CGFloat) -> Void)? = nil
    public var onTitleDetected: ((String?) -> Void)? = nil
    public var onQuoteText: ((String) -> Void)? = nil
    
    public init(
        htmlContent: String,
        isDark: Bool,
        baseURL: URL?,
        reloadKey: Int = 0,
        embedSrc: String = "",
        boundCascadeId: String = "",
        mcpContext: AgentEmbedMcpContext? = nil,
        isGlobalSurface: Bool = false,
        onHeightChange: ((CGFloat) -> Void)? = nil,
        onTitleDetected: ((String?) -> Void)? = nil,
        onQuoteText: ((String) -> Void)? = nil
    ) {
        self.htmlContent = htmlContent
        self.isDark = isDark
        self.baseURL = URL(string: "about:blank")
        self.reloadKey = reloadKey
        self.embedSrc = embedSrc
        self.boundCascadeId = boundCascadeId
        self.mcpContext = mcpContext
        self.isGlobalSurface = isGlobalSurface
        self.onHeightChange = onHeightChange
        self.onTitleDetected = onTitleDetected
        self.onQuoteText = onQuoteText
    }
    
    public func makeCoordinator() -> Coordinator {
        Coordinator(self)
    }
    
    public func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.preferences.setValue(false, forKey: "allowFileAccessFromFileURLs")
        let controller = WKUserContentController()
        controller.addUserScript(MGYWebViewClipboardBridge.makeUserScript())
        let weakHandler = WeakWKScriptMessageHandler(delegate: context.coordinator)
        controller.add(weakHandler, name: "agentEmbedSize")
        controller.add(weakHandler, name: "agentEmbedTitle")
        controller.add(weakHandler, name: "agentEmbedBridge")
        controller.add(weakHandler, name: "agentEmbedQuote")
        controller.add(weakHandler, name: MGYWebViewClipboardBridge.handlerName)
        config.userContentController = controller
        
        let webView = WKWebView(frame: .zero, configuration: config)
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        webView.scrollView.showsVerticalScrollIndicator = true
        webView.scrollView.showsHorizontalScrollIndicator = false
        webView.scrollView.bounces = true
        
        // Disable native zoom to keep content fixed
        webView.scrollView.minimumZoomScale = 1.0
        webView.scrollView.maximumZoomScale = 1.0
        webView.scrollView.bouncesZoom = false
        webView.scrollView.pinchGestureRecognizer?.isEnabled = false
        webView.scrollView.delegate = context.coordinator
        webView.navigationDelegate = context.coordinator
        webView.uiDelegate = context.coordinator
        MGYWebViewClipboardBridge.installUserInteractionTracker(on: webView)
        
        context.coordinator.webView = webView
        context.coordinator.disableZoomGestures()
        loadContent(into: webView)
        return webView
    }

    public static func dismantleUIView(_ uiView: WKWebView, coordinator: Coordinator) {
        let controller = uiView.configuration.userContentController
        controller.removeScriptMessageHandler(forName: "agentEmbedSize")
        controller.removeScriptMessageHandler(forName: "agentEmbedTitle")
        controller.removeScriptMessageHandler(forName: "agentEmbedBridge")
        controller.removeScriptMessageHandler(forName: "agentEmbedQuote")
        controller.removeScriptMessageHandler(forName: MGYWebViewClipboardBridge.handlerName)
        MGYWebViewClipboardBridge.removeUserInteractionTracker(from: uiView)
        uiView.scrollView.delegate = nil
        uiView.navigationDelegate = nil
        uiView.uiDelegate = nil
    }
    
    public func updateUIView(_ uiView: WKWebView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.disableZoomGestures()
        if context.coordinator.lastHtml != htmlContent ||
            context.coordinator.lastReloadKey != reloadKey ||
            context.coordinator.lastMcpContext != mcpContext ||
            context.coordinator.lastEmbedSrc != embedSrc ||
            context.coordinator.lastBoundCascadeId != boundCascadeId {
            context.coordinator.lastHtml = htmlContent
            context.coordinator.lastIsDark = isDark
            context.coordinator.lastReloadKey = reloadKey
            context.coordinator.lastMcpContext = mcpContext
            context.coordinator.lastEmbedSrc = embedSrc
            context.coordinator.lastBoundCascadeId = boundCascadeId
            loadContent(into: uiView)
        } else if context.coordinator.lastIsDark != isDark {
            context.coordinator.lastIsDark = isDark
            let js = AntigravityHTMLThemeHelper.liveThemeUpdateJS(
                isDark: isDark,
                mode: .inlineEmbed
            )
            uiView.evaluateJavaScript(js, completionHandler: nil)
            Coordinator.postBridgeNotification(
                to: uiView,
                method: "ui/notifications/host-context-changed",
                params: Coordinator.mcpHostContext(isDark: isDark)
            )
        }
    }
    
    private func loadContent(into webView: WKWebView) {
        let quoteLabel = onQuoteText != nil ? String(localized: "引用到对话") : nil
        let enhancedHTML = AgentEmbedHTMLBuilder.build(html: htmlContent, isDark: isDark, quoteButtonLabel: quoteLabel)
        webView.loadHTMLString(enhancedHTML, baseURL: URL(string: "about:blank"))
    }
    
    public final class Coordinator: NSObject, WKScriptMessageHandler, UIScrollViewDelegate, WKNavigationDelegate, WKUIDelegate {
        var parent: AgentEmbedWebView
        weak var webView: WKWebView?
        var lastHtml: String = ""
        var lastIsDark: Bool = false
        var lastReloadKey: Int = 0
        var lastMcpContext: AgentEmbedMcpContext? = nil
        var lastEmbedSrc: String = ""
        var lastBoundCascadeId: String = ""
        
        init(_ parent: AgentEmbedWebView) {
            self.parent = parent
            self.lastHtml = parent.htmlContent
            self.lastIsDark = parent.isDark
            self.lastReloadKey = parent.reloadKey
            self.lastMcpContext = parent.mcpContext
            self.lastEmbedSrc = parent.embedSrc
            self.lastBoundCascadeId = parent.boundCascadeId
        }
        
        // MARK: - UIScrollViewDelegate (Disable Zooming)
        public func viewForZooming(in scrollView: UIScrollView) -> UIView? {
            return nil
        }
        
        // MARK: - WKNavigationDelegate & Gesture Control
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

        public func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            disableZoomGestures()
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
        
        public func disableZoomGestures() {
            guard let webView = self.webView else { return }
            disableGestures(in: webView)
            
            // Re-check after brief delays to disable dynamically attached WKContentView recognizers
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                if let wv = self?.webView {
                    self?.disableGestures(in: wv)
                }
            }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { [weak self] in
                if let wv = self?.webView {
                    self?.disableGestures(in: wv)
                }
            }
        }
        
        private func disableGestures(in view: UIView) {
            for recognizer in view.gestureRecognizers ?? [] {
                if let tap = recognizer as? UITapGestureRecognizer, tap.numberOfTapsRequired == 2 {
                    tap.isEnabled = false
                }
                if recognizer is UIPinchGestureRecognizer {
                    recognizer.isEnabled = false
                }
            }
            for subview in view.subviews {
                disableGestures(in: subview)
            }
        }
        
        public func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            if message.name == MGYWebViewClipboardBridge.handlerName {
                MGYWebViewClipboardBridge.handleScriptMessage(message)
                return
            }
            let isMainFrame = message.frameInfo.isMainFrame
            let frameScheme = message.frameInfo.request.url?.scheme?.lowercased() ?? "about"
            guard isMainFrame, frameScheme.isEmpty || frameScheme == "about" else { return }
            DispatchQueue.main.async {
                if message.name == "agentEmbedSize", let body = message.body as? [String: Any] {
                    if let height = body["height"] as? CGFloat, height > 0 {
                        self.parent.onHeightChange?(height)
                    }
                } else if message.name == "agentEmbedTitle", let body = message.body as? [String: Any] {
                    if let title = body["title"] as? String {
                        self.parent.onTitleDetected?(title)
                    }
                } else if message.name == "agentEmbedQuote", let body = message.body as? [String: Any] {
                    guard MGYWebViewClipboardBridge.hasRecentUserTouch(on: self.webView) else {
                        return
                    }
                    if let raw = body["text"] as? String {
                        let cleaned = raw
                            .replacingOccurrences(of: "\r\n", with: "\n")
                            .trimmingCharacters(in: .whitespacesAndNewlines)
                        if !cleaned.isEmpty, cleaned.count <= 4000 {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            self.parent.onQuoteText?(cleaned)
                        }
                    }
                } else if message.name == "agentEmbedBridge", let body = message.body as? [String: Any] {
                    Self.handleBridgeAction(
                        body,
                        webView: self.webView,
                        embedSrc: self.parent.embedSrc,
                        boundCascadeId: self.parent.boundCascadeId,
                        isDark: self.parent.isDark,
                        isGlobalSurface: self.parent.isGlobalSurface,
                        mcpContext: self.parent.mcpContext,
                        onHeightChange: self.parent.onHeightChange
                    )
                }
            }
        }

        private static func toJSONValue(_ value: Any?) -> JSONValue {
            guard let value else { return .null }
            if let s = value as? String { return .string(s) }
            if let b = value as? Bool { return .bool(b) }
            if let i = value as? Int { return .int(i) }
            if let d = value as? Double { return .double(d) }
            if let arr = value as? [Any] { return .array(arr.map { toJSONValue($0) }) }
            if let dict = value as? [String: Any] {
                var out: [String: JSONValue] = [:]
                for (k, v) in dict { out[k] = toJSONValue(v) }
                return .object(out)
            }
            return .null
        }

        static func mcpHostStyleVariables(isDark: Bool) -> [String: String] {
            if isDark {
                return [
                    "--color-background-primary": "#0c0d10",
                    "--color-background-secondary": "#16181e",
                    "--color-background-tertiary": "#1f222a",
                    "--color-text-primary": "#f3f4f6",
                    "--color-text-secondary": "#9ca3af",
                    "--color-text-tertiary": "#6b7280",
                    "--color-border-primary": "rgba(255,255,255,0.12)",
                    "--color-border-secondary": "rgba(255,255,255,0.08)",
                    "--color-ring-primary": "#6366f1",
                    "--font-sans": "-apple-system, BlinkMacSystemFont, \"SF Pro Text\", system-ui, sans-serif"
                ]
            }
            return [
                "--color-background-primary": "#ffffff",
                "--color-background-secondary": "#f8fafc",
                "--color-background-tertiary": "#f1f5f9",
                "--color-text-primary": "#111827",
                "--color-text-secondary": "#4b5563",
                "--color-text-tertiary": "#6b7280",
                "--color-border-primary": "rgba(15,23,42,0.12)",
                "--color-border-secondary": "rgba(15,23,42,0.08)",
                "--color-ring-primary": "#4f46e5",
                "--font-sans": "-apple-system, BlinkMacSystemFont, \"SF Pro Text\", system-ui, sans-serif"
            ]
        }

        static func mcpHostContext(isDark: Bool) -> [String: Any] {
            [
                "theme": isDark ? "dark" : "light",
                "platform": "mobile",
                "displayMode": "inline",
                "locale": Locale.current.identifier,
                "timeZone": TimeZone.current.identifier,
                "containerDimensions": ["maxHeight": 520],
                "styles": ["variables": mcpHostStyleVariables(isDark: isDark)]
            ]
        }

        private static func escapeForJSExpression(_ jsonText: String) -> String {
            jsonText
                .replacingOccurrences(of: "\u{2028}", with: "\\u2028")
                .replacingOccurrences(of: "\u{2029}", with: "\\u2029")
        }

        @MainActor
        static func postBridgeNotification(to webView: WKWebView?, method: String, params: [String: Any]) {
            guard let webView else { return }
            let envelope: [String: Any] = [
                "jsonrpc": "2.0",
                "method": method,
                "params": params
            ]
            guard let jsonData = try? JSONSerialization.data(withJSONObject: envelope),
                  let rawJSONText = String(data: jsonData, encoding: .utf8) else { return }
            let safeJSON = escapeForJSExpression(rawJSONText)
            let js = "window.dispatchEvent(new MessageEvent('message', { data: \(safeJSON), source: window.parent }));"
            webView.evaluateJavaScript(js, completionHandler: nil)
        }

        private static func unwrapMcpToolResult(rawJSON: String?) -> Any? {
            guard let rawJSON,
                  let data = rawJSON.data(using: .utf8),
                  let parsed = try? JSONSerialization.jsonObject(with: data) else {
                return nil
            }
            if let dict = parsed as? [String: Any] {
                if let toolResult = dict["toolResult"] {
                    return toolResult
                }
                if let resStr = dict["callToolResultJson"] as? String,
                   let resData = resStr.data(using: .utf8),
                   let resObj = try? JSONSerialization.jsonObject(with: resData) {
                    return resObj
                }
            }
            return parsed
        }

        @MainActor
        private static func postBridgeReply(
            to webView: WKWebView?,
            id: Any?,
            jsonrpc: String?,
            ok: Bool,
            resultObject: Any? = nil,
            rawJSON: String? = nil,
            unwrapToolResult: Bool = false,
            error: String? = nil
        ) {
            guard let webView else { return }
            var envelope: [String: Any] = [:]
            if let jsonrpc {
                envelope["jsonrpc"] = jsonrpc
            } else {
                envelope["ok"] = ok
            }
            if let id { envelope["id"] = id }
            if ok {
                if let resultObject {
                    envelope["result"] = resultObject
                } else if unwrapToolResult, let unwrapped = unwrapMcpToolResult(rawJSON: rawJSON) {
                    envelope["result"] = unwrapped
                } else if let rawJSON,
                          let data = rawJSON.data(using: .utf8),
                          let parsed = try? JSONSerialization.jsonObject(with: data) {
                    envelope["result"] = parsed
                } else {
                    envelope["result"] = [String: Any]()
                }
            } else {
                let errMsg = error ?? "request failed"
                if jsonrpc != nil {
                    envelope["error"] = ["code": -32000, "message": errMsg]
                } else {
                    envelope["error"] = errMsg
                }
            }
            guard let jsonData = try? JSONSerialization.data(withJSONObject: envelope),
                  let rawJSONText = String(data: jsonData, encoding: .utf8) else { return }
            let safeJSON = escapeForJSExpression(rawJSONText)
            let js = "window.dispatchEvent(new MessageEvent('message', { data: \(safeJSON), source: window.parent }));"
            webView.evaluateJavaScript(js, completionHandler: nil)
        }

        private enum BridgeRequestID: Sendable {
            case string(String)
            case int(Int)
            case double(Double)

            init?(raw: Any?) {
                guard let raw else { return nil }
                if let num = raw as? NSNumber, CFGetTypeID(num) == CFBooleanGetTypeID() {
                    return nil
                }
                if let s = raw as? String {
                    self = .string(s)
                } else if let i = raw as? Int {
                    self = .int(i)
                } else if let d = raw as? Double {
                    self = .double(d)
                } else {
                    return nil
                }
            }

            var jsonValue: Any {
                switch self {
                case .string(let s): return s
                case .int(let i): return i
                case .double(let d): return d
                }
            }
        }

        private static func extractMessageText(from params: [String: Any]) -> String {
            if let t = (params["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty {
                return t
            }
            if let m = (params["message"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty {
                return m
            }
            if let blocks = params["content"] as? [[String: Any]] {
                let texts = blocks.compactMap { block -> String? in
                    guard let txt = block["text"] as? String else { return nil }
                    let trimmed = txt.trimmingCharacters(in: .whitespacesAndNewlines)
                    return trimmed.isEmpty ? nil : trimmed
                }
                if !texts.isEmpty {
                    return texts.joined(separator: "\n")
                }
            }
            return ""
        }

        @MainActor
        private static func handleBridgeAction(
            _ body: [String: Any],
            webView: WKWebView?,
            embedSrc: String,
            boundCascadeId: String,
            isDark: Bool,
            isGlobalSurface: Bool,
            mcpContext: AgentEmbedMcpContext?,
            onHeightChange: ((CGFloat) -> Void)?
        ) {
            let activeScheme = webView?.url?.scheme?.lowercased() ?? "about"
            guard activeScheme.isEmpty || activeScheme == "about" else { return }
            let action = (body["method"] as? String) ?? (body["type"] as? String) ?? ""
            let params = (body["params"] as? [String: Any]) ?? body
            let reqId = body["id"]
            let jsonrpc = body["jsonrpc"] as? String
            let srcServer = AgentEmbedSecurityPolicy.extractMcpServer(from: embedSrc)
            let boundServer = !(mcpContext?.serverName ?? "").isEmpty
                ? (mcpContext?.serverName ?? "")
                : srcServer
            switch action {
            case "ui/initialize":
                let reqProto = (params["protocolVersion"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
                let version = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.0"
                var hostCapabilities: [String: Any] = [
                    "openLinks": [String: Any](),
                    "serverTools": [String: Any](),
                    "serverResources": [String: Any]()
                ]
                if !isGlobalSurface {
                    hostCapabilities["message"] = ["text": [String: Any]()]
                }
                let initResult: [String: Any] = [
                    "protocolVersion": (reqProto?.isEmpty == false ? reqProto! : "2026-01-26"),
                    "hostInfo": ["name": "Multigravity", "version": version],
                    "hostCapabilities": hostCapabilities,
                    "hostContext": mcpHostContext(isDark: isDark)
                ]
                postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc ?? "2.0", ok: true, resultObject: initResult)
            case "ui/notifications/initialized":
                if let ctx = mcpContext {
                    if !ctx.toolInput.isEmpty,
                       let data = ctx.toolInput.data(using: .utf8),
                       let args = try? JSONSerialization.jsonObject(with: data) {
                        postBridgeNotification(to: webView, method: "ui/notifications/tool-input", params: ["arguments": args])
                    }
                    if !ctx.toolResult.isEmpty,
                       let data = ctx.toolResult.data(using: .utf8),
                       let resObj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                        postBridgeNotification(to: webView, method: "ui/notifications/tool-result", params: resObj)
                    }
                }
            case "ui/notifications/size-changed":
                if let h = params["height"] as? CGFloat, h > 0 {
                    onHeightChange?(h)
                } else if let h = params["height"] as? Double, h > 0 {
                    onHeightChange?(CGFloat(h))
                } else if let h = params["height"] as? Int, h > 0 {
                    onHeightChange?(CGFloat(h))
                }
            case "ui/open-link":
                guard let webView, MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) else {
                    if reqId != nil {
                        postBridgeReply(
                            to: webView,
                            id: reqId,
                            jsonrpc: jsonrpc,
                            ok: false,
                            error: "User interaction required"
                        )
                    }
                    return
                }
                let rawURL = ((params["url"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                if let url = URL(string: rawURL),
                   let scheme = url.scheme?.lowercased(),
                   (scheme == "http" || scheme == "https"),
                   let host = url.host, !host.isEmpty {
                    let presented = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
                    if presented {
                        postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: true, resultObject: [String: Any]())
                    } else if reqId != nil {
                        postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Unable to present link")
                    }
                } else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Unsupported link URL")
                }
            case "ping":
                postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc ?? "2.0", ok: true, resultObject: [String: Any]())
            case "sendMessage", "ui/message":
                guard let webView, MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) else {
                    if reqId != nil {
                        postBridgeReply(
                            to: webView,
                            id: reqId,
                            jsonrpc: jsonrpc,
                            ok: false,
                            error: "User interaction required"
                        )
                    }
                    return
                }
                guard let gwUrl = AppSettings.shared.gatewayURL else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Gateway not configured")
                    return
                }
                let text = extractMessageText(from: params)
                // Always bind strictly to the current host conversation; ignore untrusted JS cascadeId.
                let cid = !boundCascadeId.isEmpty ? boundCascadeId : ChatViewModel.activeCascadeId
                guard !text.isEmpty, !cid.isEmpty else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "No active conversation bound")
                    return
                }
                let safeReqId = BridgeRequestID(raw: reqId)
                let hasReqId = (reqId != nil)
                MGYWebViewClipboardBridge.presentSendMessageConfirmation(
                    from: webView,
                    messageText: text
                ) { [weak webView] confirmed in
                    Task { @MainActor in
                        guard confirmed else {
                            if hasReqId {
                                postBridgeReply(
                                    to: webView,
                                    id: safeReqId?.jsonValue,
                                    jsonrpc: jsonrpc,
                                    ok: false,
                                    error: "User cancelled"
                                )
                            }
                            return
                        }
                        do {
                            try await APIClient.shared.sendMessage(cascadeId: cid, text: text, baseURL: gwUrl)
                            postBridgeReply(
                                to: webView,
                                id: safeReqId?.jsonValue,
                                jsonrpc: jsonrpc,
                                ok: true,
                                resultObject: [String: Any]()
                            )
                        } catch {
                            postBridgeReply(
                                to: webView,
                                id: safeReqId?.jsonValue,
                                jsonrpc: jsonrpc,
                                ok: false,
                                error: error.localizedDescription
                            )
                        }
                    }
                }
            case "callServerTool", "tools/call":
                guard let gwUrl = AppSettings.shared.gatewayURL else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Gateway not configured")
                    return
                }
                let toolName = ((params["name"] as? String) ?? (params["toolName"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let reqServer = ((params["serverName"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let reqAppUri = ((params["appUri"] as? String) ?? (params["uri"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !toolName.isEmpty else { return }
                guard !boundServer.isEmpty else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "MCP tool execution denied outside bound MCP App")
                    return
                }
                if !reqServer.isEmpty && reqServer.caseInsensitiveCompare(boundServer) != .orderedSame {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Cross-server MCP tool execution denied")
                    return
                }
                let reqUriExplicitServer = AgentEmbedSecurityPolicy.extractExplicitMcpServer(from: reqAppUri)
                if !reqUriExplicitServer.isEmpty && reqUriExplicitServer.caseInsensitiveCompare(boundServer) != .orderedSame {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Cross-server MCP appUri denied")
                    return
                }
                guard AgentEmbedSecurityPolicy.isToolAllowed(toolName: toolName, boundServer: boundServer) else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Tool namespace mismatch for MCP server")
                    return
                }
                let args = toJSONValue(params["arguments"])
                let lockedAppUri = embedSrc.trimmingCharacters(in: .whitespacesAndNewlines)
                let cid = !boundCascadeId.isEmpty ? boundCascadeId : ChatViewModel.activeCascadeId
                let safeReqId = BridgeRequestID(raw: reqId)
                Task { @MainActor [weak webView] in
                    do {
                        let raw = try await APIClient.shared.callMcpAppTool(
                            toolName: toolName,
                            arguments: args,
                            appUri: lockedAppUri,
                            serverName: boundServer,
                            cascadeId: cid,
                            baseURL: gwUrl
                        )
                        postBridgeReply(
                            to: webView,
                            id: safeReqId?.jsonValue,
                            jsonrpc: jsonrpc,
                            ok: true,
                            rawJSON: raw,
                            unwrapToolResult: jsonrpc != nil
                        )
                    } catch {
                        postBridgeReply(to: webView, id: safeReqId?.jsonValue, jsonrpc: jsonrpc, ok: false, error: error.localizedDescription)
                    }
                }
            case "resources/read":
                guard let gwUrl = AppSettings.shared.gatewayURL else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Gateway not configured")
                    return
                }
                let uri = ((params["uri"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let reqServer = ((params["serverName"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !uri.isEmpty else { return }
                guard !boundServer.isEmpty else {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "MCP resource read denied outside bound MCP App")
                    return
                }
                if uri.lowercased().hasPrefix("file:") {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Local file MCP resource URI denied")
                    return
                }
                if !reqServer.isEmpty && reqServer.caseInsensitiveCompare(boundServer) != .orderedSame {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Cross-server MCP resource read denied")
                    return
                }
                let uriExplicitServer = AgentEmbedSecurityPolicy.extractExplicitMcpServer(from: uri)
                if !uriExplicitServer.isEmpty && uriExplicitServer.caseInsensitiveCompare(boundServer) != .orderedSame {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Cross-server MCP resource URI denied")
                    return
                }
                let uriHostServer = AgentEmbedSecurityPolicy.extractMcpServer(from: uri)
                if !uriHostServer.isEmpty,
                   uriHostServer.caseInsensitiveCompare(boundServer) != .orderedSame,
                   (srcServer.isEmpty || uriHostServer.caseInsensitiveCompare(srcServer) != .orderedSame) {
                    postBridgeReply(to: webView, id: reqId, jsonrpc: jsonrpc, ok: false, error: "Cross-server MCP resource URI denied")
                    return
                }
                let safeReqId = BridgeRequestID(raw: reqId)
                Task { @MainActor [weak webView] in
                    do {
                        let raw = try await APIClient.shared.getMcpAppResource(
                            uri: uri,
                            serverName: boundServer,
                            baseURL: gwUrl
                        )
                        postBridgeReply(to: webView, id: safeReqId?.jsonValue, jsonrpc: jsonrpc, ok: true, rawJSON: raw)
                    } catch {
                        postBridgeReply(to: webView, id: safeReqId?.jsonValue, jsonrpc: jsonrpc, ok: false, error: error.localizedDescription)
                    }
                }
            default:
                break
            }
        }
    }
}

// MARK: - Fullscreen Viewer

public struct AgentEmbedFullscreenViewer: View {
    public let htmlContent: String
    public let title: String
    public let baseURL: URL?
    public let embedSrc: String
    public let boundCascadeId: String
    public let mcpContext: AgentEmbedMcpContext?
    public var onQuoteText: ((String) -> Void)? = nil
    
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @State private var reloadKey: Int = 0
    
    public init(
        htmlContent: String,
        title: String,
        baseURL: URL?,
        embedSrc: String = "",
        boundCascadeId: String = "",
        mcpContext: AgentEmbedMcpContext? = nil,
        onQuoteText: ((String) -> Void)? = nil
    ) {
        self.htmlContent = htmlContent
        self.title = title
        self.baseURL = URL(string: "about:blank")
        self.embedSrc = embedSrc
        self.boundCascadeId = boundCascadeId
        self.mcpContext = mcpContext
        self.onQuoteText = onQuoteText
    }
    
    public var body: some View {
        NavigationStack {
            AgentEmbedWebView(
                htmlContent: htmlContent,
                isDark: colorScheme == .dark,
                baseURL: URL(string: "about:blank"),
                reloadKey: reloadKey,
                embedSrc: embedSrc,
                boundCascadeId: boundCascadeId,
                mcpContext: mcpContext,
                onHeightChange: nil,
                onTitleDetected: nil,
                onQuoteText: onQuoteText
            )
            .background(Color(uiColor: .systemBackground))
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("完成") {
                        dismiss()
                    }
                    .font(.system(size: 15, weight: .semibold))
                }
                
                ToolbarItem(placement: .primaryAction) {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        reloadKey += 1
                    }) {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 14))
                    }
                }
            }
        }
    }
}

// MARK: - Shared Antigravity Generative UI HTML Theme Helper

internal enum AntigravityHTMLRenderMode {
    case inlineEmbed
    case standalone
}

internal struct AntigravityPreparedHTML {
    let html: String
    let isGenerativeUI: Bool
}

internal enum AntigravityHTMLThemeHelper {
    static let styleElementID = "antigravity-theme-vars"
    static let allowedTailwindCDNURL = "https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js"
    static let strictCSPMetaTag =
        #"<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; style-src 'unsafe-inline'; img-src data: blob: https:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">"#

    static func darkBackgroundUIColor(isDark: Bool) -> UIColor {
        isDark
            ? UIColor(red: 15.0 / 255.0, green: 17.0 / 255.0, blue: 23.0 / 255.0, alpha: 1.0) // #0f1117
            : UIColor.white
    }

    /// Detects whether an HTML document relies on Antigravity Generative UI host-injected theme variables
    /// (and is not a self-styled Marp slide deck or a page that already defines its own :root palette).
    static func usesAntigravityTheme(_ html: String) -> Bool {
        let lower = html.lowercased()
        if lower.contains("data-marpit-svg") || lower.contains("bespoke-marp") || lower.contains("marpit") {
            return false
        }
        if lower.contains("gstatic.com/antigravity") {
            return true
        }
        if lower.contains("themechange") && lower.contains("addeventlistener") {
            return true
        }
        if lower.contains("classlist.contains('light')") || lower.contains("classlist.contains(\"light\")") {
            return true
        }
        let semanticRefs = [
            "var(--background)",
            "var(--foreground)",
            "var(--card)",
            "var(--card-border)",
            "var(--content)",
            "var(--muted-foreground)",
            "var(--chart-1)",
            "var(--chart-2)",
            "var(--chart-3)",
            "var(--code-foreground)"
        ]
        let hasSemanticRef = semanticRefs.contains { lower.contains($0) }
        guard hasSemanticRef else { return false }

        // If the document itself already defines both --background and --foreground in CSS, respect its own theme.
        let selfDefinesBackground = html.range(
            of: #"--background\s*:"#,
            options: [.regularExpression, .caseInsensitive]
        ) != nil
        let selfDefinesForeground = html.range(
            of: #"--foreground\s*:"#,
            options: [.regularExpression, .caseInsensitive]
        ) != nil
        return !(selfDefinesBackground && selfDefinesForeground)
    }

    /// Builds the CSS text inside `<style id="antigravity-theme-vars">`.
    static func themeCSSBody(isDark: Bool, mode: AntigravityHTMLRenderMode, includeContainerTheme: Bool) -> String {
        let paletteDark = includeContainerTheme ? isDark : false
        let vars = """
        :root {
          --background: \(paletteDark ? "#0f1117" : "#ffffff");
          --content: \(paletteDark ? "#13161f" : "#f8fafc");
          --card: \(paletteDark ? "#181c26" : "#f4f4f5");
          --sidebar: \(paletteDark ? "#141720" : "#fafafa");
          --card-border: \(paletteDark ? "rgba(255, 255, 255, 0.10)" : "rgba(15, 23, 42, 0.10)");
          --border: \(paletteDark ? "rgba(255, 255, 255, 0.14)" : "rgba(15, 23, 42, 0.13)");
          --foreground: \(paletteDark ? "#f4f4f5" : "#18181b");
          --muted-foreground: \(paletteDark ? "#a1a1aa" : "#64748b");
          --placeholder: \(paletteDark ? "#71717a" : "#94a3b8");
          --code-foreground: \(paletteDark ? "#e4e4e7" : "#1e293b");
          --primary: \(paletteDark ? "#6e7bf2" : "#4f46e5");
          --primary-foreground: #ffffff;
          --secondary: \(paletteDark ? "#27272a" : "#e4e4e7");
          --secondary-foreground: \(paletteDark ? "#f4f4f5" : "#18181b");
          --accent: \(paletteDark ? "rgba(255, 255, 255, 0.08)" : "rgba(15, 23, 42, 0.06)");
          --accent-foreground: \(paletteDark ? "#f4f4f5" : "#18181b");
          --muted: \(paletteDark ? "#27272a" : "#f4f4f5");
          --link: \(paletteDark ? "#60a5fa" : "#2563eb");
          --success: \(paletteDark ? "#34d399" : "#16a34a");
          --warning: \(paletteDark ? "#fbbf24" : "#d97706");
          --error: \(paletteDark ? "#f87171" : "#dc2626");
          --destructive: \(paletteDark ? "#f87171" : "#dc2626");
          --destructive-foreground: #ffffff;
          --chart-1: \(paletteDark ? "#60a5fa" : "#2563eb");
          --chart-2: \(paletteDark ? "#818cf8" : "#4f46e5");
          --chart-3: \(paletteDark ? "#2dd4bf" : "#0d9488");
          --chart-4: \(paletteDark ? "#fb923c" : "#ea580c");
          --chart-5: \(paletteDark ? "#38bdf8" : "#0284c7");
          --chart-6: \(paletteDark ? "#facc15" : "#ca8a04");\(includeContainerTheme ? "\n  color-scheme: \(isDark ? "dark" : "light");" : "")
        }
        """

        switch mode {
        case .inlineEmbed:
            return """
            \(vars)
            :where(*) {
              box-sizing: border-box;
            }
            :where(html, body) {
              margin: 0;
              padding: 8px;
              background: transparent;
              color: var(--foreground);
              font-size: 14px;
              font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
              -webkit-text-size-adjust: 100%;
              -webkit-tap-highlight-color: transparent;
              touch-action: pan-x pan-y;
              overscroll-behavior: none;
            }
            :where(img, svg, video) {
              max-width: 100%;
            }
            """
        case .standalone:
            guard includeContainerTheme else {
                return vars
            }
            return """
            \(vars)
            :where(*) {
              box-sizing: border-box;
            }
            :where(html, body) {
              margin: 0;
              background-color: var(--background);
              color: var(--foreground);
              font-size: 14px;
              font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
              -webkit-text-size-adjust: 100%;
              -webkit-tap-highlight-color: transparent;
            }
            """
        }
    }

    static func liveThemeUpdateJS(isDark: Bool, mode: AntigravityHTMLRenderMode) -> String {
        let cssBody = themeCSSBody(isDark: isDark, mode: mode, includeContainerTheme: true)
        let encodedCSS: String = {
            if let data = try? JSONSerialization.data(withJSONObject: [cssBody], options: []),
               let arr = String(data: data, encoding: .utf8),
               arr.count >= 2 {
                return String(arr.dropFirst().dropLast())
            }
            return "\"\""
        }()
        let addClass = isDark ? "dark" : "light"
        let removeClass = isDark ? "light" : "dark"
        return """
        (function() {
          try {
            var styleEl = document.getElementById('\(styleElementID)');
            if (!styleEl) {
              styleEl = document.createElement('style');
              styleEl.id = '\(styleElementID)';
              var head = document.head || document.documentElement;
              head.insertBefore(styleEl, head.firstChild);
            }
            styleEl.textContent = \(encodedCSS);
            var root = document.documentElement;
            if (root) {
              root.classList.remove('\(removeClass)');
              root.classList.add('\(addClass)');
            }
            window.dispatchEvent(new Event('themechange'));
          } catch (e) {}
        })();
        """
    }

    static func prepareStandaloneHTML(_ html: String, isDark: Bool) -> AntigravityPreparedHTML {
        let isGenUI = usesAntigravityTheme(html)
        let styleTag = "<style id=\"\(styleElementID)\">\n\(themeCSSBody(isDark: isDark, mode: .standalone, includeContainerTheme: isGenUI))\n</style>"
        let hasViewport = html.range(
            of: #"<meta\s+[^>]*?name\s*=\s*["']viewport["'][^>]*>"#,
            options: [.regularExpression, .caseInsensitive]
        ) != nil
        let viewportTag = hasViewport ? "" : "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0, viewport-fit=cover\">"

        var modified = html
        if isGenUI {
            modified = applyHtmlRootThemeClass(modified, isDark: isDark)
        }
        let injection = [strictCSPMetaTag, viewportTag, styleTag].filter { !$0.isEmpty }.joined(separator: "\n")
        modified = injectIntoHead(modified, injection: injection, rootThemeClass: isGenUI ? (isDark ? "dark" : "light") : nil)
        return AntigravityPreparedHTML(html: modified, isGenerativeUI: isGenUI)
    }

    private struct HTMLPrologueScan {
        var htmlOpenTagRange: Range<String.UnicodeScalarView.Index>?
        var headOpenTagRange: Range<String.UnicodeScalarView.Index>?
        var pureCharsetMetaAfterHeadEnd: String.UnicodeScalarView.Index?
    }

    private static func asciiLower(_ scalar: UnicodeScalar) -> UInt32 {
        (scalar.value >= 0x41 && scalar.value <= 0x5A) ? (scalar.value + 32) : scalar.value
    }

    private static func skipWhitespaceAndBOM(
        in scalars: String.UnicodeScalarView,
        from start: String.UnicodeScalarView.Index
    ) -> String.UnicodeScalarView.Index {
        var idx = start
        while idx < scalars.endIndex {
            let s = scalars[idx]
            if s.value == 0x20 || s.value == 0x09 || s.value == 0x0A || s.value == 0x0C
                || s.value == 0x0D || s.value == 0xFEFF || s.properties.isWhitespace {
                idx = scalars.index(after: idx)
            } else {
                break
            }
        }
        return idx
    }

    private static func hasASCIIPrefixCI(
        _ scalars: String.UnicodeScalarView,
        at start: String.UnicodeScalarView.Index,
        prefix: String
    ) -> Bool {
        var si = start
        for ps in prefix.unicodeScalars {
            guard si < scalars.endIndex, asciiLower(scalars[si]) == asciiLower(ps) else {
                return false
            }
            si = scalars.index(after: si)
        }
        return true
    }

    private static func findHTMLCommentEnd(
        in scalars: String.UnicodeScalarView,
        commentStart: String.UnicodeScalarView.Index
    ) -> String.UnicodeScalarView.Index? {
        guard let bodyStart = scalars.index(commentStart, offsetBy: 4, limitedBy: scalars.endIndex) else {
            return nil
        }
        // HTML5 abrupt-closing comments: <!--> and <!--->
        if bodyStart < scalars.endIndex && scalars[bodyStart].value == 0x3E {
            return scalars.index(after: bodyStart)
        }
        if hasASCIIPrefixCI(scalars, at: bodyStart, prefix: "->"),
           let end = scalars.index(bodyStart, offsetBy: 2, limitedBy: scalars.endIndex) {
            return end
        }
        var idx = bodyStart
        while idx < scalars.endIndex {
            if hasASCIIPrefixCI(scalars, at: idx, prefix: "-->"),
               let end = scalars.index(idx, offsetBy: 3, limitedBy: scalars.endIndex) {
                return end
            }
            if hasASCIIPrefixCI(scalars, at: idx, prefix: "--!>"),
               let end = scalars.index(idx, offsetBy: 4, limitedBy: scalars.endIndex) {
                return end
            }
            idx = scalars.index(after: idx)
        }
        return nil
    }

    private static func findCDATABlockEnd(
        in scalars: String.UnicodeScalarView,
        cdataStart: String.UnicodeScalarView.Index
    ) -> String.UnicodeScalarView.Index? {
        guard var idx = scalars.index(cdataStart, offsetBy: 9, limitedBy: scalars.endIndex) else {
            return nil
        }
        while idx < scalars.endIndex {
            if hasASCIIPrefixCI(scalars, at: idx, prefix: "]]>"),
               let end = scalars.index(idx, offsetBy: 3, limitedBy: scalars.endIndex) {
                return end
            }
            idx = scalars.index(after: idx)
        }
        return nil
    }

    private static func findTagEnd(
        in scalars: String.UnicodeScalarView,
        openBracket: String.UnicodeScalarView.Index
    ) -> String.UnicodeScalarView.Index? {
        guard openBracket < scalars.endIndex, scalars[openBracket].value == 0x3C else { return nil }
        var idx = scalars.index(after: openBracket)
        var quote: UInt32 = 0
        while idx < scalars.endIndex {
            let v = scalars[idx].value
            if quote != 0 {
                if v == quote {
                    quote = 0
                }
            } else {
                if v == 0x22 || v == 0x27 {
                    quote = v
                } else if v == 0x3E {
                    return scalars.index(after: idx)
                }
            }
            idx = scalars.index(after: idx)
        }
        return nil
    }

    private static func readOpenTagName(
        in scalars: String.UnicodeScalarView,
        openBracket: String.UnicodeScalarView.Index
    ) -> String? {
        guard openBracket < scalars.endIndex, scalars[openBracket].value == 0x3C else { return nil }
        var idx = scalars.index(after: openBracket)
        let nameStart = idx
        while idx < scalars.endIndex {
            let v = scalars[idx].value
            if (v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A) || (v >= 0x30 && v <= 0x39) {
                idx = scalars.index(after: idx)
            } else {
                break
            }
        }
        guard idx > nameStart else { return nil }
        if idx < scalars.endIndex {
            let next = scalars[idx]
            let isBoundary = next.value == 0x3E || next.value == 0x2F
                || next.value == 0x20 || next.value == 0x09 || next.value == 0x0A
                || next.value == 0x0C || next.value == 0x0D || next.properties.isWhitespace
            guard isBoundary else { return nil }
        }
        return String(scalars[nameStart..<idx]).lowercased()
    }

    /// Scans the HTML prologue (skipping BOM, whitespace, HTML comments `<!-- ... -->`,
    /// CDATA sections, `<!DOCTYPE ...>`, and `<? ... ?>`) to locate the genuine leading `<html>`
    /// and `<head>` tags. Stops immediately upon encountering any other element (e.g. `<script>`,
    /// `<style>`, `<title>`, `<body>`, etc.) or text node so neither comments (`<!-- <head> -->`)
    /// nor raw-text elements nor pre-`<head>` tags can bypass CSP injection.
    private static func scanHTMLPrologue(_ html: String) -> HTMLPrologueScan {
        let scalars = html.unicodeScalars
        var scan = HTMLPrologueScan()
        var i = scalars.startIndex
        while i < scalars.endIndex {
            i = skipWhitespaceAndBOM(in: scalars, from: i)
            guard i < scalars.endIndex, scalars[i].value == 0x3C else {
                break
            }
            if hasASCIIPrefixCI(scalars, at: i, prefix: "<!--") {
                guard let commentEnd = findHTMLCommentEnd(in: scalars, commentStart: i) else {
                    break
                }
                i = commentEnd
                continue
            }
            if hasASCIIPrefixCI(scalars, at: i, prefix: "<![cdata[") {
                guard let cdataEnd = findCDATABlockEnd(in: scalars, cdataStart: i) else {
                    break
                }
                i = cdataEnd
                continue
            }
            if hasASCIIPrefixCI(scalars, at: i, prefix: "<!doctype") || hasASCIIPrefixCI(scalars, at: i, prefix: "<?") {
                guard let declEnd = findTagEnd(in: scalars, openBracket: i) else {
                    break
                }
                i = declEnd
                continue
            }
            guard let tagName = readOpenTagName(in: scalars, openBracket: i) else {
                break
            }
            if tagName == "html" && scan.htmlOpenTagRange == nil && scan.headOpenTagRange == nil {
                guard let tagEnd = findTagEnd(in: scalars, openBracket: i) else {
                    break
                }
                scan.htmlOpenTagRange = i..<tagEnd
                i = tagEnd
                continue
            }
            if tagName == "head" {
                guard let tagEnd = findTagEnd(in: scalars, openBracket: i) else {
                    break
                }
                scan.headOpenTagRange = i..<tagEnd
                // Preserve an immediately-following pure `<meta charset=...>` ahead of our injected CSP
                // so HTML5's 1024-byte charset prescan succeeds while rejecting any `http-equiv` tag.
                let afterHead = skipWhitespaceAndBOM(in: scalars, from: tagEnd)
                if afterHead < scalars.endIndex,
                   scalars[afterHead].value == 0x3C,
                   readOpenTagName(in: scalars, openBracket: afterHead) == "meta",
                   let metaEnd = findTagEnd(in: scalars, openBracket: afterHead) {
                    let metaLower = String(scalars[afterHead..<metaEnd]).lowercased()
                    if metaLower.contains("charset") && !metaLower.contains("http-equiv") {
                        scan.pureCharsetMetaAfterHeadEnd = metaEnd
                    }
                }
                break
            }
            break
        }
        return scan
    }

    private nonisolated static let htmlClassAttrRegex = try? NSRegularExpression(
        pattern: #"(\bclass\s*=\s*)(["'])([^"']*)(\2)"#,
        options: [.caseInsensitive]
    )

    /// Safely adds `dark` or `light` ONLY to the real leading `<html ...>` tag (ignoring HTML comments)
    /// without touching descendant `class="..."` attributes.
    static func applyHtmlRootThemeClass(_ html: String, isDark: Bool) -> String {
        let darkClass = isDark ? "dark" : "light"
        let oppositeClass = isDark ? "light" : "dark"
        let scalars = html.unicodeScalars
        guard let tagRange = scanHTMLPrologue(html).htmlOpenTagRange else {
            return html
        }
        let rawTag = String(scalars[tagRange])
        let rawScalars = rawTag.unicodeScalars
        guard rawScalars.count >= 6, rawScalars.last?.value == 0x3E else {
            return html
        }
        let attrsStart = rawScalars.index(rawScalars.startIndex, offsetBy: 5)
        let attrsEnd = rawScalars.index(before: rawScalars.endIndex)
        let attrs = String(rawScalars[attrsStart..<attrsEnd])
        let updatedTag: String
        if let classRegex = htmlClassAttrRegex,
           let classMatch = classRegex.firstMatch(in: attrs, options: [], range: NSRange(attrs.startIndex..<attrs.endIndex, in: attrs)),
           let fullClassRange = Range(classMatch.range, in: attrs),
           let prefixRange = Range(classMatch.range(at: 1), in: attrs),
           let quoteRange = Range(classMatch.range(at: 2), in: attrs),
           let valueRange = Range(classMatch.range(at: 3), in: attrs) {
            let tokens = attrs[valueRange]
                .split(whereSeparator: { $0.isWhitespace })
                .map(String.init)
                .filter { $0 != oppositeClass && $0 != darkClass }
            let merged = ([darkClass] + tokens).joined(separator: " ")
            let quote = String(attrs[quoteRange])
            var newAttrs = attrs
            newAttrs.replaceSubrange(fullClassRange, with: "\(attrs[prefixRange])\(quote)\(merged)\(quote)")
            updatedTag = "<html\(newAttrs)>"
        } else {
            updatedTag = "<html class=\"\(darkClass)\"\(attrs)>"
        }
        return String(scalars[..<tagRange.lowerBound]) + updatedTag + String(scalars[tagRange.upperBound...])
    }

    /// Inserts `injection` at the beginning of the real `<head>` (skipping comments and raw-text blocks;
    /// right after an immediate pure `<meta charset=...>` if present, preserving HTML5 1024-byte charset
    /// prescan while guaranteeing CSP is always parsed before any page `<script>`/`<style>` tags).
    static func injectIntoHead(_ html: String, injection: String, rootThemeClass: String?) -> String {
        let block = "\n\(injection)\n"
        let scalars = html.unicodeScalars
        let scan = scanHTMLPrologue(html)
        if let headRange = scan.headOpenTagRange {
            let insertPos = scan.pureCharsetMetaAfterHeadEnd ?? headRange.upperBound
            return String(scalars[..<insertPos]) + block + String(scalars[insertPos...])
        }
        if let htmlRange = scan.htmlOpenTagRange {
            let insertPos = htmlRange.upperBound
            return String(scalars[..<insertPos]) + "<head><meta charset=\"UTF-8\">\(block)</head>" + String(scalars[insertPos...])
        }
        let classAttr = rootThemeClass.map { " class=\"\($0)\"" } ?? ""
        return "<!DOCTYPE html><html\(classAttr)><head><meta charset=\"UTF-8\">\(block)</head><body>\(html)</body></html>"
    }
}

// MARK: - HTML Enhancement Builder

private enum AgentEmbedHTMLBuilder {
    private nonisolated static let viewportMetaRegex = try? NSRegularExpression(
        pattern: #"<meta\s+[^>]*?name=["']viewport["'][^>]*>"#,
        options: .caseInsensitive
    )

    static func build(html: String, isDark: Bool, quoteButtonLabel: String? = nil) -> String {
        let themeCSS = "<style id=\"\(AntigravityHTMLThemeHelper.styleElementID)\">\n\(AntigravityHTMLThemeHelper.themeCSSBody(isDark: isDark, mode: .inlineEmbed, includeContainerTheme: true))\n</style>"
        
        let viewportMeta = """
        <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=1.0, minimum-scale=1.0, user-scalable=no, viewport-fit=cover">
        """

        let quoteBridgeScript: String
        if let rawLabel = quoteButtonLabel, !rawLabel.isEmpty,
           let labelData = try? JSONSerialization.data(withJSONObject: [rawLabel]),
           let labelArr = String(data: labelData, encoding: .utf8) {
            quoteBridgeScript = """
            <script id="antigravity-embed-quote-bridge">
              (function() {
                if (window.__mgyQuoteBridgeInstalled) return;
                window.__mgyQuoteBridgeInstalled = true;
                var LABEL = (\(labelArr))[0] || 'Add to Chat';
                var btn = null, lastText = '', rafId = 0;
                function ensureBtn() {
                  if (btn && btn.isConnected) return btn;
                  btn = document.createElement('button');
                  btn.type = 'button';
                  btn.textContent = LABEL;
                  btn.style.cssText = 'position:fixed;z-index:2147483647;display:none;align-items:center;padding:6px 11px;border:none;border-radius:999px;background:#4F46E5;color:#fff;font-size:12px;font-weight:600;line-height:1.2;font-family:-apple-system,BlinkMacSystemFont,sans-serif;box-shadow:0 4px 14px rgba(15,23,42,0.3);-webkit-user-select:none;user-select:none;white-space:nowrap;';
                  var pick = function(ev) {
                    ev.preventDefault();
                    ev.stopPropagation();
                    var txt = lastText;
                    hideBtn();
                    try { var sel = window.getSelection && window.getSelection(); if (sel && sel.removeAllRanges) sel.removeAllRanges(); } catch(_) {}
                    if (txt && window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedQuote) {
                      try { window.webkit.messageHandlers.agentEmbedQuote.postMessage({ text: txt }); } catch(_) {}
                    }
                  };
                  btn.addEventListener('touchstart', pick, { passive: false, capture: true });
                  btn.addEventListener('mousedown', pick, true);
                  (document.body || document.documentElement).appendChild(btn);
                  return btn;
                }
                function hideBtn() { lastText = ''; if (btn) btn.style.display = 'none'; }
                function updatePos() {
                  rafId = 0;
                  try {
                    var sel = window.getSelection && window.getSelection();
                    if (!sel || sel.isCollapsed || sel.rangeCount === 0) { hideBtn(); return; }
                    var raw = String(sel.toString() || '').replace(/\\r\\n/g, '\\n').trim();
                    if (!raw || raw.length > 4000) { hideBtn(); return; }
                    var rect = sel.getRangeAt(0).getBoundingClientRect();
                    if (!rect || (rect.width === 0 && rect.height === 0)) { hideBtn(); return; }
                    lastText = raw;
                    var el = ensureBtn();
                    el.style.display = 'inline-flex';
                    var bw = el.offsetWidth || 92, bh = el.offsetHeight || 30;
                    var vw = window.innerWidth || document.documentElement.clientWidth || 320;
                    var vh = window.innerHeight || document.documentElement.clientHeight || 320;
                    var left = Math.max(8, Math.min(vw - bw - 8, rect.left + rect.width / 2 - bw / 2));
                    var top = rect.bottom + 8;
                    if (top + bh > vh - 6) top = Math.max(6, rect.top - bh - 8);
                    el.style.left = Math.round(left) + 'px';
                    el.style.top = Math.round(top) + 'px';
                  } catch(_) { hideBtn(); }
                }
                function schedule() { if (!rafId) rafId = requestAnimationFrame(updatePos); }
                document.addEventListener('selectionchange', schedule, true);
                document.addEventListener('touchend', function() { setTimeout(schedule, 80); }, true);
                document.addEventListener('mouseup', schedule, true);
                window.addEventListener('scroll', hideBtn, true);
              })();
            </script>
            """
        } else {
            quoteBridgeScript = ""
        }
        
        let reporterScript = """
        <script id="antigravity-embed-injected-reporter">
          (function() {
            // Bridge interactive MCP App postMessage events back to native handler
            try {
              window.__origParentPostMessage = window.parent && window.parent.postMessage ? window.parent.postMessage.bind(window.parent) : null;
              window.parent = window.parent || {};
              window.parent.postMessage = function(data) {
                try {
                  if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedBridge) {
                    window.webkit.messageHandlers.agentEmbedBridge.postMessage(data);
                  }
                } catch(e) {}
              };
            } catch(e) {}
            // Prevent pinch-to-zoom gestures in WebKit/Safari
            document.addEventListener('gesturestart', function(e) { e.preventDefault(); }, { passive: false });
            document.addEventListener('gesturechange', function(e) { e.preventDefault(); }, { passive: false });
            document.addEventListener('gestureend', function(e) { e.preventDefault(); });

            var lastHeight = 0;
            function reportSize() {
              try {
                var body = document.body;
                var html = document.documentElement;
                if (!body) return;
                // Measure the document's content, including siblings, without a
                // clientHeight floor that would prevent it from shrinking again.
                var rect = body.getBoundingClientRect();
                var bottom = rect.bottom + window.scrollY + parseFloat(getComputedStyle(html).paddingBottom || 0);
                var h = Math.ceil(Math.max(bottom, rect.top + window.scrollY + body.scrollHeight));
                if (h > 0 && h !== lastHeight && window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedSize) {
                  lastHeight = h;
                  window.webkit.messageHandlers.agentEmbedSize.postMessage({ height: h });
                }
              } catch(e) {}
            }

            function reportTitle() {
              try {
                var el = document.querySelector('h1, h2, h3, h4, title');
                if (el && el.innerText) {
                  var t = el.innerText.trim();
                  if (t.length > 0 && t.length < 50 && window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agentEmbedTitle) {
                    window.webkit.messageHandlers.agentEmbedTitle.postMessage({ title: t });
                  }
                }
              } catch(e) {}
            }

            // This script is injected into <head>, before document.body exists.
            function observeContent() {
              reportSize();
              reportTitle();
              if (window.ResizeObserver && document.body) {
                var observer = new ResizeObserver(reportSize);
                observer.observe(document.body);
              }
            }
            if (document.readyState === 'loading') {
              document.addEventListener('DOMContentLoaded', observeContent, { once: true });
            } else {
              observeContent();
            }
            window.addEventListener('load', reportSize, { once: true });
          })();
        </script>
        """
        
        var modified = html
        
        // Strip any existing viewport meta tags to prevent conflicting zoom/scale settings
        if let vpRegex = viewportMetaRegex {
            let range = NSRange(modified.startIndex..<modified.endIndex, in: modified)
            modified = vpRegex.stringByReplacingMatches(in: modified, options: [], range: range, withTemplate: "")
        }
        
        let darkClass = isDark ? "dark" : "light"
        modified = AntigravityHTMLThemeHelper.applyHtmlRootThemeClass(modified, isDark: isDark)
        let injections = [
            AntigravityHTMLThemeHelper.strictCSPMetaTag,
            viewportMeta,
            themeCSS,
            reporterScript,
            quoteBridgeScript
        ].filter { !$0.isEmpty }.joined(separator: "\n")
        return AntigravityHTMLThemeHelper.injectIntoHead(modified, injection: injections, rootThemeClass: darkClass)
    }
}
