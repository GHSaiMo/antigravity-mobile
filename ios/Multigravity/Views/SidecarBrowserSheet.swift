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
        guard !cleanRaw.contains("\r"), !cleanRaw.contains("\n"), !cleanRaw.contains("\0"), !cleanRaw.contains("\\") else {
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
            comps.percentEncodedQuery = rawQuery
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
            comps.percentEncodedFragment = rawFragment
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
        if scheme == "about" || scheme == "blob" || scheme == "data" {
            decisionHandler(.allow)
            return
        }
        if isOwnOrigin(url) {
            decisionHandler(.allow)
            return
        }
        if (scheme == "http" || scheme == "https"), navigationAction.targetFrame?.isMainFrame == true {
            UIApplication.shared.open(url)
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
        } else if let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" {
            UIApplication.shared.open(url)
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
        controller.attach(webView: wv)
        return wv
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}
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

    private var proxy: DesktopWorkbenchLoopbackProxy?
    private weak var webView: WKWebView?
    private var lastLoadedRelativeTarget: String
    private var isStopped: Bool = false
    private var observations: [NSKeyValueObservation] = []

    init(launch: DevPreviewLaunch) {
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
        if AppSettings.shared.isDemoMode {
            isLoading = false
            estimatedProgress = 1.0
            let html = """
            <!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
            <title>Dev Preview · \(launch.hostPath)</title>
            <style>body{margin:0;font-family:-apple-system,sans-serif;background:#0B0E14;color:#F3F4F6;display:flex;align-items:center;justify-content:center;min-height:100vh;padding:24px;box-sizing:border-box}
            .box{max-width:340px;width:100%;background:#131823;border:1px solid rgba(99,102,241,.28);border-radius:16px;padding:20px;text-align:center}
            .badge{display:inline-block;padding:4px 10px;border-radius:99px;background:rgba(20,184,166,.14);color:#5EEAD4;font-size:12px;font-weight:600;margin-bottom:12px}
            code{font-family:ui-monospace,Menlo,monospace;color:#818CF8}</style></head>
            <body><div class="box"><div class="badge">Demo Mode · HMR Preview</div>
            <h2 style="margin:0 0 8px;font-size:18px">\(launch.title)</h2>
            <p style="margin:0;font-size:13px;color:#94A3B8;line-height:1.5">Connected preview route:<br><code>\(launch.hostPath)</code></p></div></body></html>
            """
            webView?.loadHTMLString(html, baseURL: nil)
            return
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
            allowedPathPrefix: "/gateway/dev-preview/\(launch.port)",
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
        if DesktopWorkbenchLoopbackProxy.isPathAllowedByScope(rel, allowedPrefix: "/gateway/dev-preview/\(launch.port)") {
            lastLoadedRelativeTarget = rel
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
        if scheme == "about" || scheme == "blob" || scheme == "data" {
            decisionHandler(.allow)
            return
        }
        if isOwnOrigin(url) {
            decisionHandler(.allow)
            return
        }
        if (scheme == "http" || scheme == "https"), navigationAction.targetFrame?.isMainFrame == true {
            UIApplication.shared.open(url)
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
        } else if let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" {
            UIApplication.shared.open(url)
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

private struct DevPreviewWebViewRepresentable: UIViewRepresentable {
    let controller: DevPreviewBrowserController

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
        controller.attach(webView: wv)
        return wv
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}
}

public struct DevPreviewSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    @State private var controller: DevPreviewBrowserController

    public init(launch: DevPreviewLaunch) {
        self._controller = State(initialValue: DevPreviewBrowserController(launch: launch))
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
                    DevPreviewWebViewRepresentable(controller: controller)
                        .ignoresSafeArea(edges: .bottom)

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
