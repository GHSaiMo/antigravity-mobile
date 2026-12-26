import SwiftUI
import UIKit
import WebKit

// MARK: - Sidecar Launch Model & Safe URL Builder

public struct SidecarPanelLaunch: Identifiable, Equatable, Sendable {
    public let id: UUID
    /// First path segment of the sidecar identifier (used as the loopback proxy scope prefix).
    public let scopeSegment: String
    /// Full display title shown in the sheet navigation bar.
    public let title: String
    /// Canonical relative path under `/gateway/sidecar-ui/<scopeSegment>` with trusted query & fragment.
    public let relativeTargetPath: String
    /// Original `sidecar://...` URI (used for direct external browser handoff on non-relay hosts).
    public let rawSidecarURL: String

    public init(
        id: UUID = UUID(),
        scopeSegment: String,
        title: String,
        relativeTargetPath: String,
        rawSidecarURL: String
    ) {
        self.id = id
        self.scopeSegment = scopeSegment
        self.title = title
        self.relativeTargetPath = relativeTargetPath
        self.rawSidecarURL = rawSidecarURL
    }
}

public enum SidecarURLBuilder {
    public static let reservedBuiltInIds: Set<String> = [
        "swarm", "swarm_board", "dashboard", "automations", "sidecars", "schedule", "schedules"
    ]

    private static let fenceRegex = try? NSRegularExpression(pattern: "```[\\s\\S]*?```", options: [])
    private static let inlineCodeRegex = try? NSRegularExpression(pattern: "`[^`\\n]+`", options: [])
    private static let markdownLinkRegex = try? NSRegularExpression(
        pattern: "\\[([^\\]\\n]{1,80})\\]\\((sidecar://[^\\s\\)\\\"'<>]+)\\)",
        options: []
    )

    public static func isSafeSegment(_ seg: String, isFirst: Bool = false) -> Bool {
        guard !seg.isEmpty, seg != ".", seg != ".." else { return false }
        if isFirst && seg.hasPrefix(".") { return false }
        return seg.allSatisfy { ch in
            ch.isASCII && (ch.isLetter || ch.isNumber || ch == "." || ch == "_" || ch == "-")
        }
    }

    /// Parses and sanitizes a `sidecar://` URI into a scoped relative `/gateway/sidecar-ui/...` launch spec.
    /// Rejects path traversal (`..`, `%2e`, `%2f`, `%5c`, `\`, `\0`, control chars) and strips spoofed
    /// `ticket`, `mgy_cascade`, and `mgy_theme` query parameters before injecting trusted values.
    public static func buildLaunch(
        from rawURLString: String,
        title: String? = nil,
        cascadeId: String? = nil,
        isDraft: Bool = false,
        isLightTheme: Bool = false
    ) -> SidecarPanelLaunch? {
        let cleanRaw = rawURLString.trimmingCharacters(in: .whitespacesAndNewlines)
        guard cleanRaw.lowercased().hasPrefix("sidecar://") else { return nil }
        guard !HTTP11Codec.containsASCIIControlCharacter(cleanRaw), !cleanRaw.contains("\\") else {
            return nil
        }

        let afterScheme = String(cleanRaw.dropFirst("sidecar://".count))
        let trimmedAfterScheme = afterScheme.drop(while: { $0 == "/" })
        guard !trimmedAfterScheme.isEmpty else { return nil }

        // Separate fragment, query, and path cleanly without normalizing away encoded traversal attacks.
        var working = String(trimmedAfterScheme)
        var rawFragment: String? = nil
        if let hashIdx = working.firstIndex(of: "#") {
            rawFragment = String(working[working.index(after: hashIdx)...])
            working = String(working[..<hashIdx])
        }
        var rawQuery: String? = nil
        if let qIdx = working.firstIndex(of: "?") {
            rawQuery = String(working[working.index(after: qIdx)...])
            working = String(working[..<qIdx])
        }

        let lowerPathPart = working.lowercased()
        if lowerPathPart.contains("%2e") || lowerPathPart.contains("%2f") ||
            lowerPathPart.contains("%5c") || lowerPathPart.contains("%00") ||
            working.contains("//") {
            return nil
        }

        let hasTrailingSlash = working.hasSuffix("/")
        let rawSegments = working.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
        var pathSegments: [String] = []
        for (idx, seg) in rawSegments.enumerated() {
            if idx == rawSegments.count - 1 && seg.isEmpty && hasTrailingSlash {
                continue
            }
            if seg.isEmpty || seg == "." || seg == ".." {
                return nil
            }
            if idx == 0 {
                guard isSafeSegment(seg, isFirst: true) else { return nil }
            } else {
                guard !seg.contains("\\"), !seg.contains("\0") else { return nil }
            }
            pathSegments.append(seg)
        }
        guard let scopeSeg = pathSegments.first else { return nil }

        let joinedPath = pathSegments.joined(separator: "/")
        let baseRelPath = "/gateway/sidecar-ui/\(joinedPath)" + (hasTrailingSlash || pathSegments.count == 1 ? "/" : "")

        var comps = URLComponents()
        comps.path = baseRelPath
        if let rawQuery, !rawQuery.isEmpty {
            if HTTP11Codec.isValidPercentEncoded(rawQuery, allowed: .urlQueryAllowed) {
                comps.percentEncodedQuery = rawQuery
            } else {
                comps.query = rawQuery
            }
        }
        var items = (comps.queryItems ?? []).filter { item in
            let lk = item.name.lowercased()
            return lk != "ticket" && lk != "mgy_cascade" && lk != "mgy_theme"
        }
        let cleanCascade = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !isDraft && !cleanCascade.isEmpty && !cleanCascade.hasPrefix("local_draft_") && !cleanCascade.hasPrefix("draft_") {
            items.append(URLQueryItem(name: "mgy_cascade", value: cleanCascade))
        }
        items.append(URLQueryItem(name: "mgy_theme", value: isLightTheme ? "light" : "dark"))
        comps.queryItems = items
        if let rawFragment, !rawFragment.isEmpty {
            if HTTP11Codec.isValidPercentEncoded(rawFragment, allowed: .urlFragmentAllowed) {
                comps.percentEncodedFragment = rawFragment
            } else {
                comps.fragment = rawFragment
            }
        }
        guard let relativeTarget = comps.string,
              DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(relativeTarget, allowedPrefix: "/gateway/sidecar-ui/\(scopeSeg)") else {
            return nil
        }

        let resolvedTitle: String = {
            let trimmed = title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return trimmed.isEmpty ? joinedPath : trimmed
        }()

        return SidecarPanelLaunch(
            scopeSegment: scopeSeg,
            title: resolvedTitle,
            relativeTargetPath: relativeTarget,
            rawSidecarURL: cleanRaw
        )
    }

    public static func buildLaunch(
        sidecarId: String,
        title: String? = nil,
        cascadeId: String? = nil,
        isDraft: Bool = false,
        isLightTheme: Bool = false
    ) -> SidecarPanelLaunch? {
        let cleanId = sidecarId.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !cleanId.isEmpty else { return nil }
        return buildLaunch(
            from: "sidecar://\(cleanId)/",
            title: title,
            cascadeId: cascadeId,
            isDraft: isDraft,
            isLightTheme: isLightTheme
        )
    }

    /// Scans in-memory Agent messages in reverse chronological order for valid non-builtin `sidecar://` links.
    /// Skips fenced code blocks and inline code spans, deduplicates by `scopeSegment` (latest wins), and caps at 5.
    public static func extractOverviewSidecarLinks(from messages: [ChatMessage], maxCount: Int = 5) -> [OverviewSidecarLinkItem] {
        guard !messages.isEmpty, maxCount > 0, let linkRegex = markdownLinkRegex else { return [] }
        var seenIds = Set<String>()
        var results: [OverviewSidecarLinkItem] = []

        for msg in messages.reversed() {
            guard msg.sender == .agent else { continue }
            var cleaned = msg.content
            guard !cleaned.isEmpty, cleaned.localizedCaseInsensitiveContains("sidecar://") else { continue }
            if let fenceRegex {
                cleaned = fenceRegex.stringByReplacingMatches(
                    in: cleaned,
                    range: NSRange(cleaned.startIndex..., in: cleaned),
                    withTemplate: ""
                )
            }
            if let inlineCodeRegex {
                cleaned = inlineCodeRegex.stringByReplacingMatches(
                    in: cleaned,
                    range: NSRange(cleaned.startIndex..., in: cleaned),
                    withTemplate: ""
                )
            }
            let ns = cleaned as NSString
            let matches = linkRegex.matches(in: cleaned, range: NSRange(location: 0, length: ns.length))
            for match in matches.reversed() {
                guard match.numberOfRanges >= 3 else { continue }
                let rawLabel = ns.substring(with: match.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
                let rawURL = ns.substring(with: match.range(at: 2)).trimmingCharacters(in: .whitespacesAndNewlines)
                guard let launch = buildLaunch(from: rawURL, title: rawLabel) else { continue }
                let lowerScope = launch.scopeSegment.lowercased()
                guard !reservedBuiltInIds.contains(lowerScope),
                      seenIds.insert(lowerScope).inserted else { continue }
                let displayPath = displayPathSummary(from: rawURL, fallback: launch.scopeSegment)
                results.append(OverviewSidecarLinkItem(
                    id: lowerScope,
                    sidecarId: launch.scopeSegment,
                    label: rawLabel.isEmpty ? launch.scopeSegment : rawLabel,
                    urlString: rawURL,
                    displayPath: displayPath
                ))
                if results.count >= maxCount {
                    return results
                }
            }
        }
        return results
    }

    private static func displayPathSummary(from rawURL: String, fallback: String) -> String {
        let stripped = String(rawURL.dropFirst("sidecar://".count))
        let noFrag = stripped.split(separator: "#", maxSplits: 1).first.map(String.init) ?? stripped
        let noQuery = noFrag.split(separator: "?", maxSplits: 1).first.map(String.init) ?? noFrag
        let trimmed = noQuery.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return trimmed.isEmpty ? fallback : trimmed
    }

    @MainActor
    public static func currentEffectiveLightTheme() -> Bool {
        if let cs = AppSettings.shared.colorScheme {
            return cs == .light
        }
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let activeScene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first
        let windowStyle = (activeScene?.windows.first(where: \.isKeyWindow) ?? activeScene?.windows.first)?.traitCollection.userInterfaceStyle
        let resolvedStyle = (windowStyle != nil && windowStyle != .unspecified)
            ? windowStyle!
            : UITraitCollection.current.userInterfaceStyle
        return resolvedStyle == .light
    }
}

// MARK: - Native Loopback E2EE Sidecar Browser Sheet

@MainActor
@Observable
private final class SidecarBrowserController: NSObject {
    let launch: SidecarPanelLaunch

    var pageTitle: String
    var canGoBack: Bool = false
    var canGoForward: Bool = false
    var isLoading: Bool = true
    var estimatedProgress: Double = 0.0
    var errorMessage: String? = nil

    private var proxy: DesktopWorkbenchLoopbackProxy?
    private weak var webView: WKWebView?
    private var lastLoadedRelativeTarget: String
    private var isStopped: Bool = false
    private var observations: [NSKeyValueObservation] = []

    init(launch: SidecarPanelLaunch) {
        self.launch = launch
        self.pageTitle = launch.title
        self.lastLoadedRelativeTarget = launch.relativeTargetPath
        super.init()
    }

    var isRelayMode: Bool {
        guard let host = AppSettings.shared.gatewayURL?.host else { return false }
        return E2EECrypto.shared.isRelayHost(host)
    }

    func attach(webView: WKWebView) {
        self.webView = webView
        observations = [
            webView.observe(\.canGoBack, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.canGoBack = wv.canGoBack }
            },
            webView.observe(\.canGoForward, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.canGoForward = wv.canGoForward }
            },
            webView.observe(\.isLoading, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.isLoading = wv.isLoading }
            },
            webView.observe(\.estimatedProgress, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.estimatedProgress = wv.estimatedProgress }
            },
            webView.observe(\.title, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in
                    let t = wv.title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    if !t.isEmpty {
                        self?.pageTitle = t
                    }
                }
            }
        ]
        Task { await startAndLoad(forceReload: true) }
    }

    func startAndLoad(forceReload: Bool = false) async {
        guard !isStopped else { return }
        if ConnectionManager.shared.isDirectWifi {
            _ = await ConnectionManager.shared.probeLanFastIfNeeded(force: false, timeout: 0.45)
            guard !isStopped else { return }
        }
        let p = ensureProxy()
        do {
            let res = try await p.ensureStarted()
            guard !isStopped else { return }
            if forceReload || res.restarted {
                loadTarget(lastLoadedRelativeTarget)
            }
        } catch {
            errorMessage = error.localizedDescription
            isLoading = false
        }
    }

    func loadTarget(_ relativeTarget: String) {
        guard let wv = webView,
              let url = proxy?.bootstrapURL(targetPath: relativeTarget) else {
            return
        }
        errorMessage = nil
        isLoading = true
        wv.load(URLRequest(url: url))
    }

    func goBack() {
        webView?.goBack()
    }

    func goForward() {
        webView?.goForward()
    }

    func reload() {
        errorMessage = nil
        if let wv = webView, let cur = wv.url, proxy?.isOwnOrigin(cur) == true {
            wv.reload()
        } else {
            Task { await startAndLoad(forceReload: true) }
        }
    }

    func openInExternalBrowser() {
        guard !isRelayMode, let gwURL = AppSettings.shared.gatewayURL else { return }
        let targetRel = lastLoadedRelativeTarget
        Task { @MainActor in
            let ticket = try? await APIClient.shared.fetchWSTicket(baseURL: gwURL)
            let baseStr = gwURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let fullURL = URL(string: "\(baseStr)\(targetRel)"),
                  var comps = URLComponents(url: fullURL, resolvingAgainstBaseURL: false) else {
                return
            }
            var items = (comps.queryItems ?? []).filter { $0.name.lowercased() != "ticket" }
            if let ticket, !ticket.isEmpty {
                items.append(URLQueryItem(name: "ticket", value: ticket))
            }
            comps.queryItems = items
            if let finalURL = comps.url {
                await UIApplication.shared.open(finalURL)
            }
        }
    }

    func stop() {
        isStopped = true
        observations.removeAll()
        if let wv = webView {
            MGYWebViewClipboardBridge.removeUserInteractionTracker(from: wv)
        }
        webView?.stopLoading()
        webView?.navigationDelegate = nil
        webView?.uiDelegate = nil
        webView = nil
        proxy?.stop()
        proxy = nil
    }

    private func ensureProxy() -> DesktopWorkbenchLoopbackProxy {
        if let existing = proxy { return existing }
        let created = DesktopWorkbenchLoopbackProxy(
            resolveUpstreamEndpoints: {
                await MainActor.run {
                    let s = AppSettings.shared
                    let primary = s.gatewayURL
                    let cloudRaw = s.primaryCloudURL ?? s.relayServerURL ?? s.customServerURL
                    let cloudURL = cloudRaw.flatMap { URL(string: $0) }
                    return (primary: primary, fallbackCloud: cloudURL)
                }
            },
            allowedPathPrefix: "/gateway/sidecar-ui/\(launch.scopeSegment)",
            injectDesktopCookies: false
        )
        proxy = created
        return created
    }

    fileprivate func isOwnOrigin(_ url: URL?) -> Bool {
        proxy?.isOwnOrigin(url) == true
    }

    fileprivate func recordVisitedOwnURL(_ url: URL) {
        guard url.path != DesktopWorkbenchLoopbackProxy.bootstrapPath else { return }
        var rel = url.path.isEmpty ? "/" : url.path
        if let q = url.query, !q.isEmpty { rel += "?\(q)" }
        if let f = url.fragment, !f.isEmpty { rel += "#\(f)" }
        if DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(rel, allowedPrefix: "/gateway/sidecar-ui/\(launch.scopeSegment)") {
            lastLoadedRelativeTarget = rel
        }
    }
}

extension SidecarBrowserController: WKNavigationDelegate, WKUIDelegate {
    func webView(
        _ webView: WKWebView,
        decidePolicyFor navigationAction: WKNavigationAction,
        decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
    ) {
        guard let url = navigationAction.request.url else {
            decisionHandler(.cancel)
            return
        }
        let scheme = url.scheme?.lowercased() ?? ""
        if isOwnOrigin(url) {
            decisionHandler(.allow)
            return
        }
        let isMainFrame = navigationAction.targetFrame?.isMainFrame ?? true
        if scheme == "about" {
            let lowerAbs = url.absoluteString.lowercased()
            if !isMainFrame || lowerAbs == "about:blank" || lowerAbs == "about:srcdoc" {
                decisionHandler(.allow)
                return
            }
            decisionHandler(.cancel)
            return
        }
        if scheme == "blob" || scheme == "data" {
            decisionHandler(isMainFrame ? .cancel : .allow)
            return
        }
        if (scheme == "http" || scheme == "https"),
           isMainFrame,
           navigationAction.navigationType == .linkActivated {
            if MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) {
                _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
            }
            decisionHandler(.cancel)
            return
        }
        decisionHandler(.cancel)
    }

    func webView(
        _ webView: WKWebView,
        createWebViewWith configuration: WKWebViewConfiguration,
        for navigationAction: WKNavigationAction,
        windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
        guard let url = navigationAction.request.url else { return nil }
        if isOwnOrigin(url) {
            webView.load(navigationAction.request)
        } else if let scheme = url.scheme?.lowercased(),
                  (scheme == "http" || scheme == "https"),
                  MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) {
            _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
        }
        return nil
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        errorMessage = nil
        if let url = webView.url, isOwnOrigin(url) {
            recordVisitedOwnURL(url)
        }
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        isLoading = false
        if let url = webView.url, isOwnOrigin(url) {
            recordVisitedOwnURL(url)
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        guard !isRequestCancellation(error) else { return }
        isLoading = false
        errorMessage = error.localizedDescription
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        guard !isRequestCancellation(error) else { return }
        isLoading = false
        errorMessage = error.localizedDescription
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        Task { await startAndLoad(forceReload: true) }
    }
}

private struct SidecarWebViewRepresentable: UIViewRepresentable {
    let controller: SidecarBrowserController

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.allowsInlineMediaPlayback = true
        config.defaultWebpagePreferences.allowsContentJavaScript = true

        let wv = WKWebView(frame: .zero, configuration: config)
        wv.navigationDelegate = controller
        wv.uiDelegate = controller
        wv.allowsBackForwardNavigationGestures = true
        wv.isOpaque = false
        wv.backgroundColor = .clear
        wv.scrollView.backgroundColor = .clear
        MGYWebViewClipboardBridge.installUserInteractionTracker(on: wv)
        controller.attach(webView: wv)
        return wv
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    static func dismantleUIView(_ uiView: WKWebView, coordinator: ()) {
        MGYWebViewClipboardBridge.removeUserInteractionTracker(from: uiView)
    }
}

public struct SidecarBrowserSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    @State private var controller: SidecarBrowserController

    public init(launch: SidecarPanelLaunch) {
        self._controller = State(initialValue: SidecarBrowserController(launch: launch))
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                if controller.isLoading && controller.estimatedProgress < 0.99 {
                    ProgressView(value: max(0.08, controller.estimatedProgress))
                        .progressViewStyle(.linear)
                        .tint(.indigo)
                }

                ZStack {
                    SidecarWebViewRepresentable(controller: controller)
                        .ignoresSafeArea(edges: .bottom)

                    if let err = controller.errorMessage {
                        VStack(spacing: 12) {
                            Image(systemName: "wifi.exclamationmark")
                                .font(.system(size: 32))
                                .foregroundColor(.secondary)
                            Text(String(localized: "插件面板加载失败"))
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundColor(.primary)
                            Text(err)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 24)
                            Button {
                                controller.reload()
                            } label: {
                                Text(String(localized: "重试"))
                                    .font(.system(size: 13.5, weight: .semibold))
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .background(Color(uiColor: .systemBackground).opacity(0.94))
                    }
                }
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    HStack(spacing: 12) {
                        Button { controller.goBack() } label: {
                            Image(systemName: "chevron.left")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .disabled(!controller.canGoBack)

                        Button { controller.goForward() } label: {
                            Image(systemName: "chevron.right")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .disabled(!controller.canGoForward)
                    }
                }

                ToolbarItem(placement: .principal) {
                    VStack(spacing: 1) {
                        Text(controller.pageTitle)
                            .font(.system(size: 14, weight: .semibold))
                            .lineLimit(1)
                        HStack(spacing: 4) {
                            if controller.isRelayMode {
                                Image(systemName: "lock.shield.fill")
                                    .font(.system(size: 9.5))
                                    .foregroundColor(.indigo)
                            }
                            Text(controller.launch.scopeSegment)
                                .font(.system(size: 10.5, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }
                }

                ToolbarItem(placement: .topBarTrailing) {
                    HStack(spacing: 10) {
                        Button { controller.reload() } label: {
                            Image(systemName: "arrow.clockwise")
                                .font(.system(size: 13.5, weight: .semibold))
                        }
                        if !controller.isRelayMode {
                            Button { controller.openInExternalBrowser() } label: {
                                Image(systemName: "safari")
                                    .font(.system(size: 14))
                            }
                        }
                        Button {
                            controller.stop()
                            dismiss()
                        } label: {
                            Text(String(localized: "完成"))
                                .font(.system(size: 14, weight: .semibold))
                        }
                    }
                }
            }
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task { await controller.startAndLoad(forceReload: false) }
            }
        }
        .onDisappear {
            controller.stop()
        }
    }
}

// MARK: - Local Dev Server Real-Time Preview (Option C2)

public struct DevPreviewPortInfo: Decodable, Identifiable, Equatable, Sendable {
    public let port: Int
    public let url: String
    public let previewPath: String
    public let title: String
    public let framework: String
    public let hmrLikely: Bool

    public var id: Int { port }

    public var displayHost: String {
        "localhost:\(port)"
    }
}

public struct DevPreviewPortsResponse: Decodable, Sendable {
    public let ok: Bool?
    public let ports: [DevPreviewPortInfo]
    public let allowedSummary: String?
}

public struct OverviewDevPreviewItem: Identifiable, Equatable, Sendable {
    public let id: String
    public let port: Int
    public let title: String
    public let displayHostPath: String
    public let urlString: String
    public let hmrLikely: Bool

    public init(
        id: String,
        port: Int,
        title: String,
        displayHostPath: String,
        urlString: String,
        hmrLikely: Bool = true
    ) {
        self.id = id
        self.port = port
        self.title = title
        self.displayHostPath = displayHostPath
        self.urlString = urlString
        self.hmrLikely = hmrLikely
    }
}

public struct DevPreviewLaunch: Identifiable, Equatable, Sendable {
    public let id: UUID
    public let port: Int
    public let title: String
    public let hostPath: String
    public let relativeTargetPath: String
    public let rawLocalURL: String

    public var mountPrefix: String {
        "/gateway/dev-preview/\(port)"
    }

    public var initialSubPath: String {
        let stripped = DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation(
            relativeTargetPath,
            mountPrefix: mountPrefix
        )
        return stripped.hasPrefix("/") ? stripped : "/"
    }

    public init(
        id: UUID = UUID(),
        port: Int,
        title: String,
        hostPath: String,
        relativeTargetPath: String,
        rawLocalURL: String
    ) {
        self.id = id
        self.port = port
        self.title = title
        self.hostPath = hostPath
        self.relativeTargetPath = relativeTargetPath
        self.rawLocalURL = rawLocalURL
    }
}

public enum DevPreviewURLBuilder {
    private static let blockedPorts: Set<Int> = [
        1080, 2375, 2376, 3306, 5432, 6379, 7890, 7891,
        9222, 9229, 10808, 10809, 11211, 11434, 27017, 50051
    ]

    private static let urlRegex = try? NSRegularExpression(
        pattern: #"https?://(?:localhost|127\.0\.0\.1|\[::1\]):(\d{4,5})(/[^\s\)\]"'<>`]*)?"#,
        options: [.caseInsensitive]
    )

    private static let cliPortRegex = try? NSRegularExpression(
        pattern: #"(?:--port(?:=|\s+)|-p\s+|PORT=|(?:localhost|127\.0\.0\.1):)(\d{4,5})\b"#,
        options: [.caseInsensitive]
    )

    public static func isAllowedClientPort(_ port: Int) -> Bool {
        (1024...65535).contains(port) && !blockedPorts.contains(port)
    }

    public static func isLocalhostDevURL(_ url: URL?) -> Bool {
        guard let url else { return false }
        let scheme = url.scheme?.lowercased() ?? ""
        guard scheme == "http" || scheme == "https" else { return false }
        let host = url.host?.lowercased() ?? ""
        guard host == "localhost" || host == "127.0.0.1" || host == "::1" else { return false }
        guard let port = url.port else { return false }
        return isAllowedClientPort(port)
    }

    public static func buildLaunch(from url: URL, title: String? = nil) -> DevPreviewLaunch? {
        guard isLocalhostDevURL(url), let port = url.port else { return nil }
        let rawPath = url.path.isEmpty ? "/" : url.path
        return buildLaunch(
            port: port,
            path: rawPath,
            query: url.query,
            fragment: url.fragment,
            title: title
        )
    }

    public static func buildLaunch(from rawURLString: String, title: String? = nil) -> DevPreviewLaunch? {
        let trimmed = rawURLString.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: trimmed) else { return nil }
        return buildLaunch(from: url, title: title)
    }

    public static func buildLaunch(
        port: Int,
        path: String = "/",
        query: String? = nil,
        fragment: String? = nil,
        title: String? = nil
    ) -> DevPreviewLaunch? {
        guard isAllowedClientPort(port) else { return nil }
        let cleanPath = path.hasPrefix("/") ? path : "/\(path)"
        let lowerPath = cleanPath.lowercased()
        if cleanPath.contains("..") || cleanPath.contains("//") || cleanPath.contains("\\") ||
            cleanPath.contains("\r") || cleanPath.contains("\n") || cleanPath.contains("\0") ||
            lowerPath.contains("%2e") || lowerPath.contains("%2f") ||
            lowerPath.contains("%5c") || lowerPath.contains("%00") {
            return nil
        }

        let scopePrefix = "/gateway/dev-preview/\(port)"
        var rel = "\(scopePrefix)\(cleanPath)"
        if let query, !query.isEmpty {
            rel += "?\(query)"
        }
        if let fragment, !fragment.isEmpty {
            rel += "#\(fragment)"
        }
        guard DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(rel, allowedPrefix: scopePrefix) else {
            return nil
        }

        let displaySub = cleanPath == "/" ? "" : cleanPath
        let hostPath = "localhost:\(port)\(displaySub)"
        let resolvedTitle: String = {
            let t = title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return t.isEmpty ? hostPath : t
        }()
        return DevPreviewLaunch(
            port: port,
            title: resolvedTitle,
            hostPath: hostPath,
            relativeTargetPath: rel,
            rawLocalURL: "http://localhost:\(port)\(cleanPath)"
        )
    }

    public static func extractPorts(from texts: [String]) -> [Int] {
        guard let cliPortRegex else { return [] }
        var ports = Set<Int>()
        for text in texts where !text.isEmpty {
            let ns = text as NSString
            for m in cliPortRegex.matches(in: text, range: NSRange(location: 0, length: ns.length)) {
                guard m.numberOfRanges >= 2 else { continue }
                if let p = Int(ns.substring(with: m.range(at: 1))), isAllowedClientPort(p) {
                    ports.insert(p)
                }
            }
        }
        return Array(ports).sorted()
    }

    public static func extractOverviewDevPreviewLinks(
        from messages: [ChatMessage],
        runningTasks: [RunningTaskItem],
        maxCount: Int = 5
    ) -> [OverviewDevPreviewItem] {
        guard maxCount > 0 else { return [] }
        var seenPorts = Set<Int>()
        var results: [OverviewDevPreviewItem] = []

        if let urlRegex {
            for msg in messages.reversed() {
                let text = msg.content
                guard !text.isEmpty,
                      text.localizedCaseInsensitiveContains("localhost:") ||
                        text.contains("127.0.0.1:") ||
                        text.contains("[::1]:") else { continue }
                let ns = text as NSString
                let matches = urlRegex.matches(in: text, range: NSRange(location: 0, length: ns.length))
                for m in matches.reversed() {
                    guard m.numberOfRanges >= 2 else { continue }
                    let rawMatch = ns.substring(with: m.range(at: 0)).trimmingCharacters(in: CharacterSet(charactersIn: ".,;:!?)"))
                    guard let port = Int(ns.substring(with: m.range(at: 1))),
                          isAllowedClientPort(port),
                          let launch = buildLaunch(from: rawMatch),
                          seenPorts.insert(port).inserted else { continue }
                    results.append(OverviewDevPreviewItem(
                        id: "dev-port-\(port)",
                        port: port,
                        title: String(localized: "实时预览本地页面"),
                        displayHostPath: launch.hostPath,
                        urlString: launch.rawLocalURL,
                        hmrLikely: port == 5173 || port == 5174 || port == 3000 || port == 3001 || port == 4321 || port == 8080
                    ))
                    if results.count >= maxCount {
                        return results
                    }
                }
            }
        }

        // Also detect ports from running daemon dev-server tasks (e.g. "npm run dev -- --port 5173").
        for task in runningTasks {
            let combined = "\(task.commandLine ?? "") \(task.toolSummary ?? "")"
            for port in extractPorts(from: [combined]) {
                guard seenPorts.insert(port).inserted else { continue }
                let summary = task.toolSummary?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let title = summary.isEmpty ? String(localized: "实时预览本地页面") : summary
                results.append(OverviewDevPreviewItem(
                    id: "dev-port-\(port)",
                    port: port,
                    title: title,
                    displayHostPath: "localhost:\(port)",
                    urlString: "http://localhost:\(port)/",
                    hmrLikely: true
                ))
                if results.count >= maxCount {
                    return results
                }
            }
        }
        return results
    }
}

public struct DevPreviewSelectedElement: Equatable, Sendable {
    public let summary: String
    public let tag: String
    public let selector: String
    public let domPath: String
    public let component: String
    public let pagePath: String
    public let width: Int
    public let height: Int
    public let viewportWidth: Int
    public let viewportHeight: Int
    public let text: String
    public let styles: String
    public let html: String
    public let canSelectParent: Bool

    public func formattedQuote(port: Int) -> String {
        let cleanPath = pagePath.isEmpty ? "/" : pagePath
        let hostLine = cleanPath == "/" ? "localhost:\(port)" : "localhost:\(port)\(cleanPath)"
        let tagLabel = String(localized: "[网页元素]")
        var lines: [String] = []
        if viewportWidth > 0 && viewportHeight > 0 {
            lines.append("\(tagLabel) \(hostLine) (\(viewportWidth)×\(viewportHeight))")
        } else {
            lines.append("\(tagLabel) \(hostLine)")
        }
        let sizePart = (width > 0 || height > 0) ? " (\(width)×\(height))" : ""
        lines.append("\(String(localized: "元素:")) \(summary)\(sizePart)")
        if !component.isEmpty {
            lines.append("\(String(localized: "组件:")) \(component)")
        }
        if !selector.isEmpty {
            lines.append("\(String(localized: "选择器:")) \(selector)")
        }
        if !domPath.isEmpty && domPath != selector {
            lines.append("\(String(localized: "路径:")) \(domPath)")
        }
        if !text.isEmpty {
            lines.append("\(String(localized: "文本:")) \(text)")
        }
        if !styles.isEmpty {
            lines.append("\(String(localized: "样式:")) \(styles)")
        }
        if !html.isEmpty {
            lines.append("HTML: \(html)")
        }
        return lines.joined(separator: "\n")
    }
}

private enum DevPreviewElementPickerScript {
    static let handlerName = "mgyDevPreviewPicker"

    /// Self-contained, zero-dependency DOM element picker engine for local dev-preview WebViews.
    /// Preserves smooth touch scrolling (only intercepts taps with finger travel <= 8px),
    /// pierces open Shadow DOM, redacts password/token inputs, extracts React/Vue/Astro/Svelte
    /// dev component source hints, and supports stepping up to parent elements.
    static let installJS = #"""
    (function(){
      if (window.__MGY_EL_PICKER__) return;
      var OVERLAY_ATTR = 'data-mgy-el-picker';
      var SENSITIVE_RE = /pass(word|wd)|secret|token|otp|cvv|cvc|credit|card/i;
      var active = false;
      var selectedEl = null;
      var boxEl = null;
      var labelEl = null;
      var touchStartX = 0, touchStartY = 0, touchMoved = false, suppressClickUntil = 0;

      function ensureOverlay() {
        if (!boxEl || !boxEl.isConnected) {
          boxEl = document.createElement('div');
          boxEl.setAttribute(OVERLAY_ATTR, '1');
          boxEl.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;border:2px solid #6366F1;background:rgba(99,102,241,0.14);border-radius:4px;box-sizing:border-box;display:none;transition:all 80ms ease-out;';
          (document.documentElement || document.body).appendChild(boxEl);
        }
        if (!labelEl || !labelEl.isConnected) {
          labelEl = document.createElement('div');
          labelEl.setAttribute(OVERLAY_ATTR, '1');
          labelEl.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;background:#4F46E5;color:#FFFFFF;font:600 11px/1.3 ui-monospace,SFMono-Regular,Menlo,monospace;padding:3px 7px;border-radius:6px;white-space:nowrap;max-width:85vw;overflow:hidden;text-overflow:ellipsis;box-shadow:0 4px 12px rgba(0,0,0,0.28);display:none;';
          (document.documentElement || document.body).appendChild(labelEl);
        }
      }

      function hideOverlay() {
        if (boxEl) boxEl.style.display = 'none';
        if (labelEl) labelEl.style.display = 'none';
      }

      function isOwnOverlay(el) {
        return !!(el && el.nodeType === 1 && (el.getAttribute(OVERLAY_ATTR) === '1' || (el.closest && el.closest('[' + OVERLAY_ATTR + '="1"]'))));
      }

      function deepElementFromPoint(x, y) {
        var root = document;
        var el = null;
        for (var depth = 0; depth < 12; depth++) {
          var hit = root.elementFromPoint ? root.elementFromPoint(x, y) : null;
          if (!hit || hit === el) break;
          if (isOwnOverlay(hit)) break;
          el = hit;
          if (el.shadowRoot && el.shadowRoot.elementFromPoint) {
            root = el.shadowRoot;
          } else {
            break;
          }
        }
        return el;
      }

      function cleanClassList(el) {
        if (!el || !el.classList) return [];
        var out = [];
        for (var i = 0; i < el.classList.length && out.length < 3; i++) {
          var c = el.classList[i];
          if (c && c.length <= 40 && !/^mgy-/.test(c)) out.push(c);
        }
        return out;
      }

      function shortLabel(el) {
        if (!el || el.nodeType !== 1) return '';
        var tag = el.tagName.toLowerCase();
        if (el.id) return tag + '#' + el.id.slice(0, 32);
        var cls = cleanClassList(el);
        if (cls.length) return tag + '.' + cls.slice(0, 2).join('.');
        return tag;
      }

      function cssEscapeSafe(v) {
        if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') return CSS.escape(v);
        return String(v).replace(/([^a-zA-Z0-9_-])/g, '\\$1');
      }

      function buildSelector(el) {
        if (!el || el.nodeType !== 1) return '';
        if (el.id) {
          var idSel = '#' + cssEscapeSafe(el.id);
          try { if (document.querySelectorAll(idSel).length === 1) return idSel; } catch (_) {}
        }
        var testId = el.getAttribute && (el.getAttribute('data-testid') || el.getAttribute('data-test-id'));
        if (testId) {
          var tSel = '[data-testid="' + String(testId).replace(/"/g, '\\"') + '"]';
          try { if (document.querySelectorAll(tSel).length === 1) return tSel; } catch (_) {}
        }
        var parts = [];
        var cur = el;
        var steps = 0;
        while (cur && cur.nodeType === 1 && cur !== document.body && cur !== document.documentElement && steps < 5) {
          var tag = cur.tagName.toLowerCase();
          if (cur.id) {
            parts.unshift(tag + '#' + cssEscapeSafe(cur.id));
            break;
          }
          var seg = tag;
          var cls = cleanClassList(cur);
          if (cls.length) {
            seg += '.' + cls.slice(0, 2).map(cssEscapeSafe).join('.');
          }
          var parent = cur.parentElement;
          if (parent) {
            var same = 0, idx = 0;
            for (var i = 0; i < parent.children.length; i++) {
              if (parent.children[i].tagName === cur.tagName) {
                same++;
                if (parent.children[i] === cur) idx = same;
              }
            }
            if (same > 1 && idx > 0) seg += ':nth-of-type(' + idx + ')';
          }
          parts.unshift(seg);
          cur = parent;
          steps++;
        }
        return parts.join(' > ');
      }

      function buildDomPath(el) {
        var parts = [];
        var cur = el;
        var steps = 0;
        while (cur && cur.nodeType === 1 && cur !== document.documentElement && steps < 5) {
          parts.unshift(shortLabel(cur));
          cur = cur.parentElement;
          steps++;
        }
        return parts.join(' > ');
      }

      function detectComponentHint(el) {
        try {
          var astroFile = el.getAttribute && (el.getAttribute('data-astro-source-file') || el.getAttribute('data-source') || el.getAttribute('data-component'));
          if (astroFile) {
            var loc = el.getAttribute('data-astro-source-loc') || '';
            return loc ? (astroFile + ':' + loc) : astroFile;
          }
          if (el.__svelte_meta && el.__svelte_meta.loc) {
            var sl = el.__svelte_meta.loc;
            return (sl.file || 'Svelte') + (sl.line ? (':' + sl.line) : '');
          }
          var vueComp = el.__vueParentComponent;
          if (vueComp && vueComp.type) {
            var vName = vueComp.type.name || vueComp.type.__name || '';
            var vFile = vueComp.type.__file || '';
            if (vName && vFile) return vName + ' (' + vFile + ')';
            if (vFile) return vFile;
            if (vName) return vName;
          }
          var keys = Object.keys(el);
          for (var i = 0; i < keys.length; i++) {
            var k = keys[i];
            if (k.indexOf('__reactFiber$') === 0 || k.indexOf('__reactInternalInstance$') === 0) {
              var fiber = el[k];
              var guard = 0;
              var name = '';
              var src = null;
              while (fiber && guard < 20) {
                if (!src && fiber._debugSource && fiber._debugSource.fileName) {
                  src = fiber._debugSource;
                }
                if (!name && fiber.type && typeof fiber.type !== 'string') {
                  var fn = fiber.type.displayName || fiber.type.name || '';
                  if (fn && !/^(Fragment|Provider|Consumer|Suspense|ForwardRef|Memo)$/i.test(fn)) {
                    name = fn;
                  }
                }
                if (name && src) break;
                fiber = fiber._debugOwner || fiber.return;
                guard++;
              }
              if (src) {
                var shortFile = String(src.fileName).replace(/^.*?\/(src|app|pages|components)\//, '$1/');
                var locStr = shortFile + (src.lineNumber ? (':' + src.lineNumber) : '');
                return name ? (name + ' (' + locStr + ')') : locStr;
              }
              if (name) return name;
              break;
            }
          }
        } catch (_) {}
        return '';
      }

      function isSensitiveInput(el) {
        if (!el || el.nodeType !== 1) return false;
        var tag = el.tagName.toLowerCase();
        if (tag === 'input' || tag === 'textarea') {
          var typ = String(el.getAttribute('type') || '').toLowerCase();
          if (typ === 'password') return true;
          var meta = [el.getAttribute('name'), el.id, el.getAttribute('autocomplete'), el.getAttribute('aria-label')].join(' ');
          if (SENSITIVE_RE.test(meta)) return true;
        }
        return false;
      }

      function extractText(el) {
        if (!el || el.nodeType !== 1) return '';
        if (isSensitiveInput(el)) return '[redacted]';
        var raw = (el.innerText || el.textContent || el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('alt') || '').replace(/\s+/g, ' ').trim();
        return raw.length > 140 ? (raw.slice(0, 140) + '…') : raw;
      }

      function extractOuterHTML(el) {
        if (!el || el.nodeType !== 1) return '';
        try {
          var clone = el.cloneNode(true);
          var inputs = clone.querySelectorAll ? clone.querySelectorAll('input,textarea') : [];
          if (isSensitiveInput(clone)) {
            clone.removeAttribute('value');
            if ('value' in clone) clone.value = '';
          }
          for (var i = 0; i < inputs.length; i++) {
            if (isSensitiveInput(inputs[i])) {
              inputs[i].removeAttribute('value');
              inputs[i].setAttribute('value', '[redacted]');
            }
          }
          var s = String(clone.outerHTML || '').replace(/\s+/g, ' ').trim();
          return s.length > 500 ? (s.slice(0, 500) + '…') : s;
        } catch (_) {
          return '';
        }
      }

      function extractStyles(el) {
        try {
          var cs = window.getComputedStyle(el);
          if (!cs) return '';
          var pairs = [];
          if (cs.display) pairs.push('display: ' + cs.display);
          if (cs.fontSize) pairs.push('font-size: ' + cs.fontSize);
          if (cs.color) pairs.push('color: ' + cs.color);
          if (cs.backgroundColor && cs.backgroundColor !== 'rgba(0, 0, 0, 0)' && cs.backgroundColor !== 'transparent') {
            pairs.push('background: ' + cs.backgroundColor);
          }
          if (cs.padding && cs.padding !== '0px') pairs.push('padding: ' + cs.padding);
          if (cs.borderRadius && cs.borderRadius !== '0px') pairs.push('border-radius: ' + cs.borderRadius);
          return pairs.join('; ');
        } catch (_) {
          return '';
        }
      }

      function virtualPagePath() {
        var lp = location.pathname || '/';
        var m = lp.match(/^\/gateway\/dev-preview\/\d+(\/.*)?$/);
        var vp = m ? (m[1] || '/') : lp;
        return vp + (location.search || '');
      }

      function getParentCandidate(el) {
        if (!el) return null;
        if (el.parentElement && el.parentElement !== document.body && el.parentElement !== document.documentElement) {
          return el.parentElement;
        }
        var rn = el.getRootNode ? el.getRootNode() : null;
        if (rn && rn.host && rn.host !== document.body && rn.host !== document.documentElement) {
          return rn.host;
        }
        return null;
      }

      function updateOverlayPosition() {
        if (!active || !selectedEl || !selectedEl.isConnected) {
          hideOverlay();
          return;
        }
        ensureOverlay();
        var r = selectedEl.getBoundingClientRect();
        boxEl.style.display = 'block';
        boxEl.style.left = Math.max(0, r.left) + 'px';
        boxEl.style.top = Math.max(0, r.top) + 'px';
        boxEl.style.width = Math.max(4, r.width) + 'px';
        boxEl.style.height = Math.max(4, r.height) + 'px';

        labelEl.textContent = shortLabel(selectedEl) + ' · ' + Math.round(r.width) + '×' + Math.round(r.height);
        labelEl.style.display = 'block';
        var topPos = r.top - 26;
        if (topPos < 6) topPos = Math.min(window.innerHeight - 28, r.bottom + 6);
        labelEl.style.left = Math.max(6, Math.min(window.innerWidth - 160, r.left)) + 'px';
        labelEl.style.top = Math.max(6, topPos) + 'px';
      }

      function emitSelection(el) {
        if (!el || !el.isConnected || el === document.body || el === document.documentElement) {
          selectedEl = null;
          hideOverlay();
          postToHost({ event: 'cleared' });
          return;
        }
        selectedEl = el;
        updateOverlayPosition();
        var r = el.getBoundingClientRect();
        var payload = {
          event: 'selected',
          summary: shortLabel(el),
          tag: el.tagName.toLowerCase(),
          selector: buildSelector(el),
          domPath: buildDomPath(el),
          component: detectComponentHint(el),
          pagePath: virtualPagePath(),
          width: Math.round(r.width),
          height: Math.round(r.height),
          viewportWidth: Math.round(window.innerWidth || 0),
          viewportHeight: Math.round(window.innerHeight || 0),
          text: extractText(el),
          styles: extractStyles(el),
          html: extractOuterHTML(el),
          canSelectParent: !!getParentCandidate(el)
        };
        postToHost(payload);
      }

      function postToHost(payload) {
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mgyDevPreviewPicker) {
            window.webkit.messageHandlers.mgyDevPreviewPicker.postMessage(payload);
          }
        } catch (_) {}
      }

      function onTouchStart(e) {
        if (!active || !e.touches || e.touches.length !== 1) return;
        touchStartX = e.touches[0].clientX;
        touchStartY = e.touches[0].clientY;
        touchMoved = false;
      }

      function onTouchMove(e) {
        if (!active || !e.touches || e.touches.length !== 1) return;
        var dx = e.touches[0].clientX - touchStartX;
        var dy = e.touches[0].clientY - touchStartY;
        if (Math.abs(dx) > 8 || Math.abs(dy) > 8) touchMoved = true;
      }

      function onTouchEnd(e) {
        if (!active || touchMoved) return;
        if (!e.changedTouches || e.changedTouches.length !== 1) return;
        var t = e.changedTouches[0];
        var dx = t.clientX - touchStartX;
        var dy = t.clientY - touchStartY;
        if (Math.abs(dx) > 8 || Math.abs(dy) > 8) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        suppressClickUntil = Date.now() + 450;
        var hit = deepElementFromPoint(t.clientX, t.clientY);
        if (hit) emitSelection(hit);
      }

      function onClickCapture(e) {
        if (!active) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        if (Date.now() < suppressClickUntil) return;
        var hit = deepElementFromPoint(e.clientX, e.clientY);
        if (hit) emitSelection(hit);
      }

      function onScrollOrResize() {
        if (active && selectedEl) updateOverlayPosition();
      }

      function attachListeners() {
        document.addEventListener('touchstart', onTouchStart, { capture: true, passive: true });
        document.addEventListener('touchmove', onTouchMove, { capture: true, passive: true });
        document.addEventListener('touchend', onTouchEnd, { capture: true, passive: false });
        document.addEventListener('click', onClickCapture, true);
        window.addEventListener('scroll', onScrollOrResize, true);
        window.addEventListener('resize', onScrollOrResize, true);
      }

      function detachListeners() {
        document.removeEventListener('touchstart', onTouchStart, true);
        document.removeEventListener('touchmove', onTouchMove, true);
        document.removeEventListener('touchend', onTouchEnd, true);
        document.removeEventListener('click', onClickCapture, true);
        window.removeEventListener('scroll', onScrollOrResize, true);
        window.removeEventListener('resize', onScrollOrResize, true);
      }

      window.__MGY_EL_PICKER__ = {
        setActive: function(flag) {
          var next = !!flag;
          if (next === active) return;
          active = next;
          if (active) {
            ensureOverlay();
            attachListeners();
          } else {
            detachListeners();
            selectedEl = null;
            hideOverlay();
          }
        },
        selectParent: function() {
          if (!active || !selectedEl) return;
          var parent = getParentCandidate(selectedEl);
          if (parent) emitSelection(parent);
        },
        clearSelection: function() {
          selectedEl = null;
          hideOverlay();
        }
      };
    })();
    """#
}

private enum DevPreviewDiagnosticScript {
    static let handlerName = "mgyDevPreviewDiag"

    static let installJS = #"""
    (function(){
      if (window.__MGY_DEV_PREVIEW_DIAG__) return;
      window.__MGY_DEV_PREVIEW_DIAG__ = true;
      var sent = 0;
      var emptyChecked = false;
      function emit(kind, msg) {
        if (sent >= 12) return;
        sent++;
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mgyDevPreviewDiag) {
            window.webkit.messageHandlers.mgyDevPreviewDiag.postMessage({
              kind: String(kind || 'error'),
              message: String(msg || '').replace(/[\r\n]+/g, ' ').slice(0, 220),
              path: String(location.pathname || '/').slice(0, 120)
            });
          }
        } catch (_) {}
      }
      function safeSrcPath(el) {
        try {
          var raw = el && el.getAttribute && (el.getAttribute('src') || el.getAttribute('href'));
          if (!raw) return '';
          var u = new URL(raw, location.href);
          return u.pathname ? (' (' + u.pathname.slice(0, 100) + ')') : '';
        } catch (_) { return ''; }
      }
      function formatArg(a) {
        if (a === null || a === undefined) return '';
        if (typeof a === 'string') return a;
        if (typeof a === 'object') {
          if (typeof a.message === 'string' && a.message) {
            return (a.name ? (a.name + ': ') : '') + a.message;
          }
          try { return JSON.stringify(a).slice(0, 140); } catch (_) {}
        }
        try { return String(a); } catch (_) { return ''; }
      }
      window.addEventListener('error', function(e) {
        var detail = (e && e.message)
          ? e.message
          : (e && e.target && e.target.tagName
              ? ('resource failed: ' + e.target.tagName + safeSrcPath(e.target))
              : 'script error');
        emit('error', detail);
      }, true);
      window.addEventListener('unhandledrejection', function(e) {
        var r = e && e.reason;
        var detail = (r && r.message) ? r.message : String(r || 'unhandled rejection');
        emit('rejection', detail);
      });
      try {
        if (typeof console !== 'undefined' && typeof console.error === 'function') {
          var origErr = console.error;
          console.error = function() {
            try {
              var parts = [];
              for (var i = 0; i < arguments.length && i < 4; i++) {
                var s = formatArg(arguments[i]).trim();
                if (s) parts.push(s);
              }
              if (parts.length > 0) emit('console_error', parts.join(' '));
            } catch (_) {}
            return origErr.apply(this, arguments);
          };
        }
      } catch (_) {}
      function checkEmptyDom() {
        if (emptyChecked) return;
        emptyChecked = true;
        try {
          var body = document.body;
          if (!body) {
            emit('empty_dom', 'no body readyState=' + document.readyState);
            return;
          }
          var txt = (body.innerText || '').trim();
          if (txt.length > 0) return;
          if (body.querySelector && body.querySelector('canvas,svg,img,video,iframe,input,button,textarea')) return;
          var mount = document.getElementById('app') || document.getElementById('root') || document.getElementById('__nuxt') || document.getElementById('__next');
          var mountState = mount ? ('#' + mount.id + '(children=' + mount.childNodes.length + ')') : 'none';
          var modScripts = document.querySelectorAll ? document.querySelectorAll('script[type="module"]').length : 0;
          emit('empty_dom', 'body_empty mount=' + mountState + ' module_scripts=' + modScripts + ' readyState=' + document.readyState);
        } catch (_) {}
      }
      window.addEventListener('load', function() {
        setTimeout(checkEmptyDom, 1800);
      }, { once: true });
    })();
    """#
}

private final class WeakDevPreviewScriptMessageHandler: NSObject, WKScriptMessageHandler {
    weak var controller: DevPreviewBrowserController?

    init(controller: DevPreviewBrowserController) {
        self.controller = controller
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.frameInfo.isMainFrame,
              let dict = message.body as? [String: Any] else { return }
        let frameURL = message.frameInfo.request.url
        if message.name == DevPreviewDiagnosticScript.handlerName {
            Task { @MainActor [weak self] in
                guard let controller = self?.controller,
                      controller.isTrustedElementPickerOrigin(frameURL) else {
                    return
                }
                controller.handleDiagnosticMessage(dict)
            }
            return
        }
        guard message.name == DevPreviewElementPickerScript.handlerName else { return }
        Task { @MainActor [weak self] in
            guard let controller = self?.controller,
                  controller.isTrustedElementPickerOrigin(frameURL) else {
                return
            }
            controller.handleElementPickerMessage(dict)
        }
    }
}

@MainActor
@Observable
private final class DevPreviewBrowserController: NSObject {
    let launch: DevPreviewLaunch

    var pageTitle: String
    var canGoBack: Bool = false
    var canGoForward: Bool = false
    var isLoading: Bool = true
    var estimatedProgress: Double = 0.0
    var errorMessage: String? = nil
    var isElementPickerActive: Bool = false
    var selectedElement: DevPreviewSelectedElement? = nil

    private var proxy: DesktopWorkbenchLoopbackProxy?
    private weak var webView: WKWebView?
    private var lastLoadedSubPath: String
    private var isStopped: Bool = false
    private var observations: [NSKeyValueObservation] = []

    init(launch: DevPreviewLaunch) {
        self.launch = launch
        self.pageTitle = launch.title
        self.lastLoadedSubPath = launch.initialSubPath
        super.init()
    }

    var isRelayMode: Bool {
        guard let host = AppSettings.shared.gatewayURL?.host else { return false }
        return E2EECrypto.shared.isRelayHost(host)
    }

    func attach(webView: WKWebView) {
        self.webView = webView
        observations = [
            webView.observe(\.canGoBack, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.canGoBack = wv.canGoBack }
            },
            webView.observe(\.canGoForward, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.canGoForward = wv.canGoForward }
            },
            webView.observe(\.isLoading, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.isLoading = wv.isLoading }
            },
            webView.observe(\.estimatedProgress, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in self?.estimatedProgress = wv.estimatedProgress }
            },
            webView.observe(\.title, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor in
                    let t = wv.title?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    if !t.isEmpty {
                        self?.pageTitle = t
                    }
                }
            }
        ]
        Task { await startAndLoad(forceReload: true) }
    }

    func startAndLoad(forceReload: Bool = false) async {
        guard !isStopped else { return }
        if AppSettings.shared.isDemoMode {
            isLoading = false
            estimatedProgress = 1.0
            let safeHostPath = Self.escapeHTML(launch.hostPath)
            let safeTitle = Self.escapeHTML(launch.title)
            let html = """
            <!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
            <title>Dev Preview · \(safeHostPath)</title>
            <style>body{margin:0;font-family:-apple-system,sans-serif;background:#0B0E14;color:#F3F4F6;display:flex;align-items:center;justify-content:center;min-height:100vh;padding:24px;box-sizing:border-box}
            .box{max-width:340px;width:100%;background:#131823;border:1px solid rgba(99,102,241,.28);border-radius:16px;padding:20px;text-align:center}
            .badge{display:inline-block;padding:4px 10px;border-radius:99px;background:rgba(20,184,166,.14);color:#5EEAD4;font-size:12px;font-weight:600;margin-bottom:12px}
            code{font-family:ui-monospace,Menlo,monospace;color:#818CF8}</style></head>
            <body><div class="box"><div class="badge">Demo Mode · HMR Preview</div>
            <h2 style="margin:0 0 8px;font-size:18px">\(safeTitle)</h2>
            <p style="margin:0;font-size:13px;color:#94A3B8;line-height:1.5">Connected preview route:<br><code>\(safeHostPath)</code></p></div></body></html>
            """
            webView?.loadHTMLString(html, baseURL: nil)
            return
        }
        if ConnectionManager.shared.isDirectWifi {
            _ = await ConnectionManager.shared.probeLanFastIfNeeded(force: false, timeout: 0.45)
            guard !isStopped else { return }
        }
        let p = ensureProxy()
        do {
            let res = try await p.ensureStarted()
            guard !isStopped else { return }
            if forceReload || res.restarted {
                loadTarget(lastLoadedSubPath)
            }
        } catch {
            errorMessage = error.localizedDescription
            isLoading = false
        }
    }

    func loadTarget(_ relativeTarget: String) {
        guard let wv = webView,
              let url = proxy?.bootstrapURL(targetPath: relativeTarget) else {
            return
        }
        errorMessage = nil
        isLoading = true
        wv.load(URLRequest(url: url))
    }

    func goBack() { webView?.goBack() }
    func goForward() { webView?.goForward() }

    func reload() {
        errorMessage = nil
        if let wv = webView, let cur = wv.url, proxy?.isOwnOrigin(cur) == true {
            wv.reload()
        } else {
            Task { await startAndLoad(forceReload: true) }
        }
    }

    func openInExternalBrowser() {
        guard !isRelayMode, let gwURL = AppSettings.shared.gatewayURL else { return }
        let cleanSubPath = lastLoadedSubPath.hasPrefix("/") ? lastLoadedSubPath : "/\(lastLoadedSubPath)"
        let targetRel = "\(launch.mountPrefix)\(cleanSubPath)"
        Task { @MainActor in
            let ticket = try? await APIClient.shared.fetchWSTicket(baseURL: gwURL)
            let baseStr = gwURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let fullURL = URL(string: "\(baseStr)\(targetRel)"),
                  var comps = URLComponents(url: fullURL, resolvingAgainstBaseURL: false) else {
                return
            }
            var items = (comps.queryItems ?? []).filter { $0.name.lowercased() != "ticket" }
            if let ticket, !ticket.isEmpty {
                items.append(URLQueryItem(name: "ticket", value: ticket))
            }
            comps.queryItems = items
            if let finalURL = comps.url {
                await UIApplication.shared.open(finalURL)
            }
        }
    }

    func toggleElementPicker() {
        setElementPickerActive(!isElementPickerActive)
    }

    func setElementPickerActive(_ active: Bool) {
        isElementPickerActive = active
        if !active {
            selectedElement = nil
        }
        syncElementPickerStateToWebView()
    }

    func selectParentElement() {
        guard isElementPickerActive, let wv = webView else { return }
        wv.evaluateJavaScript("window.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.selectParent();", completionHandler: nil)
    }

    func clearSelectedElement() {
        selectedElement = nil
        webView?.evaluateJavaScript("window.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.clearSelection();", completionHandler: nil)
    }

    func syncElementPickerStateToWebView() {
        guard let wv = webView else { return }
        let flag = isElementPickerActive ? "true" : "false"
        let js = "\(DevPreviewElementPickerScript.installJS)\nwindow.__MGY_EL_PICKER__ && window.__MGY_EL_PICKER__.setActive(\(flag));"
        wv.evaluateJavaScript(js, completionHandler: nil)
    }

    private static func escapeHTML(_ raw: String) -> String {
        var out = ""
        out.reserveCapacity(raw.count)
        for ch in raw {
            switch ch {
            case "&": out.append("&amp;")
            case "<": out.append("&lt;")
            case ">": out.append("&gt;")
            case "\"": out.append("&quot;")
            case "'": out.append("&#39;")
            default: out.append(ch)
            }
        }
        return out
    }

    fileprivate func isTrustedElementPickerOrigin(_ url: URL?) -> Bool {
        if isOwnOrigin(url) { return true }
        if AppSettings.shared.isDemoMode,
           let abs = url?.absoluteString.lowercased(),
           abs == "about:blank" {
            return true
        }
        return false
    }

    func handleElementPickerMessage(_ dict: [String: Any]) {
        guard isElementPickerActive else { return }
        let event = (dict["event"] as? String) ?? ""
        if event == "cleared" {
            selectedElement = nil
            return
        }
        guard event == "selected" else { return }
        let clampedString: (String, Int) -> String = { key, limit in
            let raw = (dict[key] as? String) ?? ""
            return raw.count > limit ? String(raw.prefix(limit)) : raw
        }
        let summary = clampedString("summary", 240).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !summary.isEmpty else { return }
        let intVal: (String) -> Int = { key in
            if let n = dict[key] as? Int { return max(0, min(n, 32_768)) }
            if let d = dict[key] as? Double, d.isFinite { return max(0, min(Int(d.rounded()), 32_768)) }
            return 0
        }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        selectedElement = DevPreviewSelectedElement(
            summary: summary,
            tag: clampedString("tag", 64),
            selector: clampedString("selector", 512),
            domPath: clampedString("domPath", 512),
            component: clampedString("component", 128),
            pagePath: clampedString("pagePath", 512).isEmpty ? "/" : clampedString("pagePath", 512),
            width: intVal("width"),
            height: intVal("height"),
            viewportWidth: intVal("viewportWidth"),
            viewportHeight: intVal("viewportHeight"),
            text: clampedString("text", 1024),
            styles: clampedString("styles", 1024),
            html: clampedString("html", 2048),
            canSelectParent: (dict["canSelectParent"] as? Bool) ?? false
        )
    }

    func handleDiagnosticMessage(_ dict: [String: Any]) {
        let rawKind = ((dict["kind"] as? String) ?? "error").trimmingCharacters(in: .whitespacesAndNewlines)
        let filteredKind = String(rawKind.unicodeScalars.filter { s in
            let v = s.value
            return (v >= 0x30 && v <= 0x39) || (v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A) || v == 0x5F
        }.prefix(24))
        let kind = filteredKind.isEmpty ? "error" : filteredKind
        let rawMsg = ((dict["message"] as? String) ?? "")
            .replacingOccurrences(of: "\r", with: " ")
            .replacingOccurrences(of: "\n", with: " ")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let path = ((dict["path"] as? String) ?? "/")
            .replacingOccurrences(of: "\r", with: "")
            .replacingOccurrences(of: "\n", with: "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !rawMsg.isEmpty else { return }
        let msg = rawMsg.count > 200 ? String(rawMsg.prefix(200)) + "…" : rawMsg
        DiagnosticLogStore.shared.record(
            tag: "DevPreview",
            message: "port=\(launch.port) js_\(kind) path=\(path): \(msg)",
            level: "WARN"
        )
    }

    func stop() {
        isStopped = true
        observations.removeAll()
        if let wv = webView {
            MGYWebViewClipboardBridge.removeUserInteractionTracker(from: wv)
            wv.configuration.userContentController.removeScriptMessageHandler(forName: DevPreviewElementPickerScript.handlerName)
            wv.configuration.userContentController.removeScriptMessageHandler(forName: DevPreviewDiagnosticScript.handlerName)
            wv.stopLoading()
            wv.navigationDelegate = nil
            wv.uiDelegate = nil
        }
        webView = nil
        proxy?.stop()
        proxy = nil
    }

    private func ensureProxy() -> DesktopWorkbenchLoopbackProxy {
        if let existing = proxy { return existing }
        let port = launch.port
        let created = DesktopWorkbenchLoopbackProxy(
            resolveUpstreamEndpoints: {
                await MainActor.run {
                    let s = AppSettings.shared
                    let primary = s.gatewayURL
                    let cloudRaw = s.primaryCloudURL ?? s.relayServerURL ?? s.customServerURL
                    let cloudURL = cloudRaw.flatMap { URL(string: $0) }
                    return (primary: primary, fallbackCloud: cloudURL)
                }
            },
            upstreamMountPrefix: launch.mountPrefix,
            injectDesktopCookies: false,
            onDiagnosticEvent: { level, message in
                DiagnosticLogStore.shared.record(
                    tag: "DevPreview",
                    message: "port=\(port) \(message)",
                    level: level
                )
            }
        )
        proxy = created
        return created
    }

    fileprivate func isOwnOrigin(_ url: URL?) -> Bool {
        proxy?.isOwnOrigin(url) == true
    }

    fileprivate func recordVisitedOwnURL(_ url: URL) {
        guard url.path != DesktopWorkbenchLoopbackProxy.bootstrapPath else { return }
        var rel = url.path.isEmpty ? "/" : url.path
        if let q = url.query, !q.isEmpty { rel += "?\(q)" }
        if let f = url.fragment, !f.isEmpty { rel += "#\(f)" }
        let stripped = DesktopWorkbenchLoopbackProxy.stripMountPrefixFromLocation(rel, mountPrefix: launch.mountPrefix)
        if DesktopWorkbenchLoopbackProxy.isSafeRootMountedPath(stripped) {
            lastLoadedSubPath = stripped
        }
    }
}

extension DevPreviewBrowserController: WKNavigationDelegate, WKUIDelegate {
    func webView(
        _ webView: WKWebView,
        decidePolicyFor navigationAction: WKNavigationAction,
        decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
    ) {
        guard let url = navigationAction.request.url else {
            decisionHandler(.cancel)
            return
        }
        let scheme = url.scheme?.lowercased() ?? ""
        if isOwnOrigin(url) {
            decisionHandler(.allow)
            return
        }
        let isMainFrame = navigationAction.targetFrame?.isMainFrame ?? true
        if scheme == "about" {
            let lowerAbs = url.absoluteString.lowercased()
            if !isMainFrame || lowerAbs == "about:blank" || lowerAbs == "about:srcdoc" {
                decisionHandler(.allow)
                return
            }
            decisionHandler(.cancel)
            return
        }
        if scheme == "blob" || scheme == "data" {
            decisionHandler(isMainFrame ? .cancel : .allow)
            return
        }
        if (scheme == "http" || scheme == "https"),
           isMainFrame,
           navigationAction.navigationType == .linkActivated {
            if MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) {
                _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
            }
            decisionHandler(.cancel)
            return
        }
        decisionHandler(.cancel)
    }

    func webView(
        _ webView: WKWebView,
        createWebViewWith configuration: WKWebViewConfiguration,
        for navigationAction: WKNavigationAction,
        windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
        guard let url = navigationAction.request.url else { return nil }
        if isOwnOrigin(url) {
            webView.load(navigationAction.request)
        } else if let scheme = url.scheme?.lowercased(),
                  (scheme == "http" || scheme == "https"),
                  MGYWebViewClipboardBridge.hasRecentUserTouch(on: webView) {
            _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
        }
        return nil
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        errorMessage = nil
        selectedElement = nil
        if let url = webView.url, isOwnOrigin(url) {
            recordVisitedOwnURL(url)
        }
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        isLoading = false
        if let url = webView.url, isOwnOrigin(url) {
            recordVisitedOwnURL(url)
        }
        if isElementPickerActive {
            syncElementPickerStateToWebView()
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        guard !isRequestCancellation(error) else { return }
        isLoading = false
        errorMessage = error.localizedDescription
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        guard !isRequestCancellation(error) else { return }
        isLoading = false
        errorMessage = error.localizedDescription
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        Task { await startAndLoad(forceReload: true) }
    }
}

private struct DevPreviewWebViewRepresentable: UIViewRepresentable {
    let controller: DevPreviewBrowserController

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.allowsInlineMediaPlayback = true
        config.defaultWebpagePreferences.allowsContentJavaScript = true
        let msgHandler = WeakDevPreviewScriptMessageHandler(controller: controller)
        config.userContentController.add(msgHandler, name: DevPreviewElementPickerScript.handlerName)
        config.userContentController.add(msgHandler, name: DevPreviewDiagnosticScript.handlerName)
        config.userContentController.addUserScript(WKUserScript(
            source: DevPreviewDiagnosticScript.installJS,
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        ))

        let wv = WKWebView(frame: .zero, configuration: config)
        wv.navigationDelegate = controller
        wv.uiDelegate = controller
        wv.allowsBackForwardNavigationGestures = true
        wv.isOpaque = true
        wv.backgroundColor = .systemBackground
        wv.scrollView.backgroundColor = .systemBackground
        MGYWebViewClipboardBridge.installUserInteractionTracker(on: wv)
        controller.attach(webView: wv)
        return wv
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    static func dismantleUIView(_ uiView: WKWebView, coordinator: ()) {
        MGYWebViewClipboardBridge.removeUserInteractionTracker(from: uiView)
        uiView.configuration.userContentController.removeScriptMessageHandler(forName: DevPreviewElementPickerScript.handlerName)
        uiView.configuration.userContentController.removeScriptMessageHandler(forName: DevPreviewDiagnosticScript.handlerName)
    }
}

public struct DevPreviewSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    @State private var controller: DevPreviewBrowserController
    private let onAddElementQuote: ((String) -> Void)?

    public init(
        launch: DevPreviewLaunch,
        onAddElementQuote: ((String) -> Void)? = nil
    ) {
        self._controller = State(initialValue: DevPreviewBrowserController(launch: launch))
        self.onAddElementQuote = onAddElementQuote
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                if controller.isLoading && controller.estimatedProgress < 0.99 {
                    ProgressView(value: max(0.08, controller.estimatedProgress))
                        .progressViewStyle(.linear)
                        .tint(.indigo)
                }

                ZStack(alignment: .bottom) {
                    DevPreviewWebViewRepresentable(controller: controller)
                        .ignoresSafeArea(edges: .bottom)

                    if controller.isElementPickerActive && controller.errorMessage == nil {
                        elementPickerBottomBar
                            .transition(.move(edge: .bottom).combined(with: .opacity))
                    }

                    if let err = controller.errorMessage {
                        VStack(spacing: 12) {
                            Image(systemName: "wifi.exclamationmark")
                                .font(.system(size: 32))
                                .foregroundColor(.secondary)
                            Text(String(localized: "本地预览连接失败"))
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundColor(.primary)
                            Text(err)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 24)
                            Button {
                                controller.reload()
                            } label: {
                                Text(String(localized: "重试"))
                                    .font(.system(size: 13.5, weight: .semibold))
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .background(Color(uiColor: .systemBackground).opacity(0.94))
                    }
                }
                .animation(.spring(response: 0.26, dampingFraction: 0.88), value: controller.isElementPickerActive)
                .animation(.spring(response: 0.24, dampingFraction: 0.88), value: controller.selectedElement)
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    HStack(spacing: 12) {
                        Button { controller.goBack() } label: {
                            Image(systemName: "chevron.left")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .disabled(!controller.canGoBack)

                        Button { controller.goForward() } label: {
                            Image(systemName: "chevron.right")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .disabled(!controller.canGoForward)
                    }
                }

                ToolbarItem(placement: .principal) {
                    VStack(spacing: 1) {
                        Text(controller.pageTitle)
                            .font(.system(size: 14, weight: .semibold))
                            .lineLimit(1)
                        HStack(spacing: 4) {
                            if controller.isRelayMode {
                                Image(systemName: "lock.shield.fill")
                                    .font(.system(size: 9.5))
                                    .foregroundColor(.indigo)
                            }
                            Text(controller.launch.hostPath)
                                .font(.system(size: 10.5, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }
                }

                ToolbarItem(placement: .topBarTrailing) {
                    HStack(spacing: 8) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            controller.toggleElementPicker()
                        } label: {
                            Image(systemName: "scope")
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundColor(controller.isElementPickerActive ? .indigo : .primary)
                                .padding(5)
                                .background(
                                    controller.isElementPickerActive
                                        ? Color.indigo.opacity(0.16)
                                        : Color.clear
                                )
                                .clipShape(Circle())
                        }
                        .accessibilityLabel(String(localized: "选择网页元素"))

                        Button { controller.reload() } label: {
                            Image(systemName: "arrow.clockwise")
                                .font(.system(size: 13.5, weight: .semibold))
                        }
                        if !controller.isRelayMode {
                            Button { controller.openInExternalBrowser() } label: {
                                Image(systemName: "safari")
                                    .font(.system(size: 14))
                            }
                        }
                        Button {
                            controller.stop()
                            dismiss()
                        } label: {
                            Text(String(localized: "完成"))
                                .font(.system(size: 14, weight: .semibold))
                        }
                    }
                }
            }
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task { await controller.startAndLoad(forceReload: false) }
            }
        }
        .onDisappear {
            controller.stop()
        }
    }

    @ViewBuilder
    private var elementPickerBottomBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let el = controller.selectedElement {
                HStack(spacing: 6) {
                    Circle()
                        .fill(Color.indigo)
                        .frame(width: 7, height: 7)
                    Text(el.summary)
                        .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    if el.width > 0 || el.height > 0 {
                        Text("\(el.width)×\(el.height)")
                            .font(.system(size: 10.5, design: .monospaced))
                            .foregroundColor(.secondary)
                    }
                    if !el.component.isEmpty {
                        Text(el.component)
                            .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                            .foregroundColor(.teal)
                            .lineLimit(1)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(Color.teal.opacity(0.14))
                            .clipShape(Capsule())
                    }
                    Spacer(minLength: 4)
                    Button {
                        controller.clearSelectedElement()
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 16))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }

                if !el.selector.isEmpty {
                    Text(el.selector)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }

                HStack(spacing: 8) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        controller.selectParentElement()
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.up")
                                .font(.system(size: 11, weight: .semibold))
                            Text(String(localized: "父级"))
                                .font(.system(size: 12.5, weight: .semibold))
                        }
                        .foregroundColor(el.canSelectParent ? .primary : .secondary.opacity(0.5))
                        .padding(.horizontal, 11)
                        .padding(.vertical, 7)
                        .background(Color(uiColor: .tertiarySystemBackground))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .disabled(!el.canSelectParent)

                    Spacer(minLength: 4)

                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        let quote = el.formattedQuote(port: controller.launch.port)
                        if let onAddElementQuote {
                            controller.stop()
                            dismiss()
                            onAddElementQuote(quote)
                        } else {
                            UIPasteboard.general.string = quote
                            CopiedHUD.show(String(localized: "已复制网页元素信息"))
                            controller.setElementPickerActive(false)
                        }
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: onAddElementQuote != nil ? "plus.bubble.fill" : "doc.on.doc")
                                .font(.system(size: 12, weight: .semibold))
                            Text(onAddElementQuote != nil ? String(localized: "添加到对话") : String(localized: "复制元素"))
                                .font(.system(size: 13, weight: .semibold))
                        }
                        .foregroundColor(.white)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 7.5)
                        .background(Color.indigo)
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
            } else {
                HStack(spacing: 8) {
                    Image(systemName: "scope")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(.indigo)
                    Text(String(localized: "轻点网页任意元素选中，仍可正常滑动"))
                        .font(.system(size: 12.5, weight: .medium))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 4)
                    Button {
                        controller.setElementPickerActive(false)
                    } label: {
                        Text(String(localized: "退出"))
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(.ultraThinMaterial)
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(Color.indigo.opacity(0.28), lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .shadow(color: Color.black.opacity(0.22), radius: 12, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, 12)
    }
}
