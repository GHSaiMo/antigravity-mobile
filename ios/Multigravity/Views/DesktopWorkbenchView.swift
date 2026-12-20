import Observation
import SwiftUI
import UIKit
import WebKit

enum DesktopWorkbenchPhase: Equatable {
    case initialLoading
    case ready
    case upstreamStarting
    case unsupportedUpstream
    case error
}

private final class WeakScriptMessageProxy: NSObject, WKScriptMessageHandler {
    private weak var delegate: (any WKScriptMessageHandler)?

    init(delegate: any WKScriptMessageHandler) {
        self.delegate = delegate
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        delegate?.userContentController(userContentController, didReceive: message)
    }
}

@Observable
@MainActor
final class DesktopWorkbenchController: NSObject {
    var phase: DesktopWorkbenchPhase = .initialLoading
    var errorDetail: String? = nil
    var canRemoteLaunch: Bool = false
    var isLaunchingDesktop: Bool = false
    var launchStatusText: String? = nil

    fileprivate var proxy: DesktopWorkbenchLoopbackProxy?
    fileprivate weak var webView: WKWebView?
    private var launchTask: Task<Void, Never>?
    private var isStopped: Bool = false

    var onExitToNative: (() -> Void)?
    var onOpenSettings: (() -> Void)?

    override init() {
        super.init()
    }

    func startIfNeeded(initialCascadeID: String?, langPref: String) async {
        isStopped = false
        let loopback = ensureProxyObject()
        do {
            _ = try await loopback.ensureStarted()
            guard !isStopped else { return }
            loadBootstrap(cascadeID: initialCascadeID, langPref: langPref)
        } catch {
            guard !isStopped else { return }
            phase = .error
            errorDetail = error.localizedDescription
        }
    }

    func reload(cascadeID: String? = nil, langPref: String) async {
        guard !isStopped else { return }
        launchStatusText = nil
        errorDetail = nil
        phase = .initialLoading
        let loopback = ensureProxyObject()
        do {
            _ = try await loopback.ensureStarted()
            guard !isStopped else { return }
            loadBootstrap(cascadeID: cascadeID, langPref: langPref)
        } catch {
            guard !isStopped else { return }
            phase = .error
            errorDetail = error.localizedDescription
        }
    }

    func navigateToCascade(_ cascadeID: String) {
        guard !isStopped,
              let wv = webView,
              let url = proxy?.cascadeURL(cascadeID: cascadeID, langPref: AppSettings.shared.appLanguage) else {
            return
        }
        wv.load(URLRequest(url: url))
    }

    func handleForegroundResume(langPref: String) async {
        guard !isStopped else { return }
        let loopback = ensureProxyObject()
        do {
            let result = try await loopback.ensureStarted()
            guard !isStopped else { return }
            if result.restarted {
                loadBootstrap(cascadeID: nil, langPref: langPref)
            } else {
                webView?.evaluateJavaScript(
                    "window.dispatchEvent(new CustomEvent('mgy:app-resume',{detail:{forceReset:false}}));",
                    completionHandler: nil
                )
            }
        } catch {
            guard !isStopped else { return }
            phase = .error
            errorDetail = error.localizedDescription
        }
    }

    func handleRouteChanged() {
        guard !isStopped else { return }
        webView?.evaluateJavaScript(
            "window.dispatchEvent(new CustomEvent('mgy:app-resume',{detail:{forceReset:true}}));",
            completionHandler: nil
        )
    }

    func probeRemoteLaunchIfNeeded() async {
        guard phase == .upstreamStarting || phase == .error else {
            canRemoteLaunch = false
            return
        }
        guard let baseURL = AppSettings.shared.gatewayURL else {
            canRemoteLaunch = false
            return
        }
        do {
            let status = try await APIClient.shared.testConnection(baseURL: baseURL)
            let healthy = status.status.lowercased() == "connected" || status.upstream?.is_healthy == true
            if healthy && phase == .upstreamStarting {
                canRemoteLaunch = false
                await reload(langPref: AppSettings.shared.appLanguage)
                return
            }
            let reason = status.upstreamReason?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
            canRemoteLaunch = (status.canLaunchUpstream == true) && (reason.isEmpty || reason == "antigravity_not_running")
        } catch {
            canRemoteLaunch = false
        }
    }

    func triggerLaunchDesktop() {
        guard !isLaunchingDesktop, let baseURL = AppSettings.shared.gatewayURL else { return }
        isLaunchingDesktop = true
        launchStatusText = String(localized: "正在唤醒电脑端 Antigravity...")
        launchTask?.cancel()
        launchTask = Task { [weak self] in
            guard let self else { return }
            defer { self.isLaunchingDesktop = false }
            do {
                _ = try await APIClient.shared.launchUpstream(baseURL: baseURL)
                self.launchStatusText = String(localized: "正在等待电脑端 Antigravity 启动...")
                for _ in 0..<18 {
                    try? await Task.sleep(nanoseconds: 1_500_000_000)
                    guard !Task.isCancelled, !self.isStopped else { return }
                    if let status = try? await APIClient.shared.testConnection(baseURL: baseURL),
                       status.status.lowercased() == "connected" || status.upstream?.is_healthy == true {
                        self.launchStatusText = nil
                        await self.reload(langPref: AppSettings.shared.appLanguage)
                        return
                    }
                }
                self.launchStatusText = String(localized: "启动超时，请确认电脑端已弹出或重试。")
            } catch {
                self.launchStatusText = error.localizedDescription
            }
        }
    }

    func teardown() {
        isStopped = true
        launchTask?.cancel()
        launchTask = nil
        if let wv = webView {
            MGYWebViewClipboardBridge.removeUserInteractionTracker(from: wv)
            wv.navigationDelegate = nil
            wv.uiDelegate = nil
            wv.configuration.userContentController.removeAllScriptMessageHandlers()
            wv.stopLoading()
        }
        webView = nil
        proxy?.stop()
        proxy = nil
    }

    fileprivate func loadBootstrap(cascadeID: String?, langPref: String) {
        guard let wv = webView,
              let url = proxy?.bootstrapURL(cascadeID: cascadeID, langPref: langPref) else {
            return
        }
        phase = .initialLoading
        errorDetail = nil
        wv.load(URLRequest(url: url))
    }

    private func ensureProxyObject() -> DesktopWorkbenchLoopbackProxy {
        if let existing = proxy {
            return existing
        }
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
            onDesktopStatusObserved: { [weak self] status in
                Task { @MainActor [weak self] in
                    guard let self, !self.isStopped else { return }
                    switch status {
                    case "upstream_starting":
                        self.phase = .upstreamStarting
                        self.errorDetail = nil
                        await self.probeRemoteLaunchIfNeeded()
                    case "unsupported_upstream":
                        self.phase = .unsupportedUpstream
                        self.errorDetail = nil
                    default:
                        break
                    }
                }
            }
        )
        proxy = created
        return created
    }

    static func fallbackEmbedBridgeJS(nativeLabel: String, settingsLabel: String, isRTL: Bool = false) -> String {
        let safeNative = jsonQuote(nativeLabel)
        let safeSettings = jsonQuote(settingsLabel)
        let rtlLiteral = isRTL ? "true" : "false"
        return """
        (() => {
          window.__MGY_APP_EMBED__ = true;
          if (window.__MGY_APP_EMBED_MOUNTED__) return;
          window.__MGY_APP_EMBED_MOUNTED__ = true;
          const nativeLabel = \(safeNative);
          const settingsLabel = \(safeSettings);
          const isRTL = \(rtlLiteral) || document.documentElement.dir === "rtl";
          function postNative(action) {
            try {
              if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mgyAppBridge) {
                window.webkit.messageHandlers.mgyAppBridge.postMessage({ action });
              }
            } catch (_) {}
          }
          function ensureStyles() {
            if (document.getElementById("mgy-app-embed-css")) return;
            const st = document.createElement("style");
            st.id = "mgy-app-embed-css";
            st.textContent =
              "#mgy-app-embed-bar{display:flex;flex-wrap:wrap;align-items:center;gap:6px;width:100%;margin-bottom:6px;}" +
              "#mgy-app-embed-bar[dir='rtl']{direction:rtl;justify-content:flex-start;}" +
              "#mgy-app-embed-bar button,#mgy-app-embed-pill button{appearance:none;border:1px solid var(--mgy-border,rgba(148,163,184,0.22));background:var(--mgy-surface,rgba(148,163,184,0.08));color:var(--mgy-ink,var(--foreground,inherit));border-radius:8px;font-size:12px;font-weight:500;line-height:1.2;padding:6px 8px;cursor:pointer;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}" +
              "#mgy-app-embed-bar button{flex:1 1 auto;min-width:0;min-height:30px;}" +
              "#mgy-app-embed-pill{position:fixed;left:max(10px,env(safe-area-inset-left,0px));bottom:max(10px,env(safe-area-inset-bottom,0px));z-index:8040;display:none;align-items:center;gap:4px;max-width:calc(100vw - 20px);padding:4px;border-radius:999px;background:rgba(15,23,42,0.78);backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);border:1px solid rgba(148,163,184,0.32);color:#f8fafc;opacity:0.86;transition:opacity 140ms ease;}" +
              "#mgy-app-embed-pill:hover,#mgy-app-embed-pill:active{opacity:1;}" +
              "#mgy-app-embed-pill[dir='rtl']{left:auto;right:max(10px,env(safe-area-inset-right,0px));direction:rtl;}" +
              "@media (prefers-color-scheme: light){#mgy-app-embed-pill{background:rgba(255,255,255,0.90);color:#0f172a;border-color:rgba(15,23,42,0.14);}}" +
              "html.dark #mgy-app-embed-pill,body.dark #mgy-app-embed-pill,html[data-theme='dark'] #mgy-app-embed-pill,html[style*='color-scheme: dark'] #mgy-app-embed-pill{background:rgba(15,23,42,0.78);color:#f8fafc;border-color:rgba(148,163,184,0.32);}" +
              "html.light #mgy-app-embed-pill,body.light #mgy-app-embed-pill,html[data-theme='light'] #mgy-app-embed-pill,html[style*='color-scheme: light'] #mgy-app-embed-pill{background:rgba(255,255,255,0.90);color:#0f172a;border-color:rgba(15,23,42,0.14);}" +
              "#mgy-app-embed-pill button{border:0;background:transparent;padding:6px 10px;border-radius:999px;color:inherit;}" +
              "#mgy-app-embed-pill .mgy-embed-sep{width:1px;height:14px;background:currentColor;opacity:0.2;flex:0 0 auto;}";
            document.head.appendChild(st);
          }
          function makeButton(label, action) {
            const btn = document.createElement("button");
            btn.type = "button";
            btn.textContent = label;
            btn.title = label;
            btn.setAttribute("aria-label", label);
            btn.addEventListener("click", () => postNative(action));
            return btn;
          }
          function ensurePill() {
            let pill = document.getElementById("mgy-app-embed-pill");
            if (pill) return pill;
            pill = document.createElement("div");
            pill.id = "mgy-app-embed-pill";
            if (isRTL) pill.setAttribute("dir", "rtl");
            const sep = document.createElement("span");
            sep.className = "mgy-embed-sep";
            sep.setAttribute("aria-hidden", "true");
            pill.appendChild(makeButton(nativeLabel, "exit_native"));
            pill.appendChild(sep);
            pill.appendChild(makeButton(settingsLabel, "open_settings"));
            (document.body || document.documentElement).appendChild(pill);
            return pill;
          }
          function isSidebarVisible() {
            const bar = document.getElementById("mgy-app-embed-bar");
            if (!bar || !bar.isConnected) return false;
            const rect = bar.getBoundingClientRect();
            return rect.width >= 60 && rect.height >= 16 && rect.right > 0 && rect.left < window.innerWidth;
          }
          function syncControls() {
            ensureStyles();
            const pill = ensurePill();
            let bar = document.getElementById("mgy-app-embed-bar");
            if (!bar || !bar.isConnected) {
              const anchor = document.getElementById("mgy-desktop-footer-row") || (() => {
                const btns = document.querySelectorAll(".bg-sidebar button");
                return btns.length > 0 ? btns[btns.length - 1] : null;
              })();
              if (anchor && anchor.parentElement) {
                bar = document.createElement("div");
                bar.id = "mgy-app-embed-bar";
                if (isRTL) bar.setAttribute("dir", "rtl");
                bar.appendChild(makeButton(nativeLabel, "exit_native"));
                bar.appendChild(makeButton(settingsLabel, "open_settings"));
                anchor.parentElement.insertBefore(bar, anchor);
              }
            }
            pill.style.display = isSidebarVisible() ? "none" : "flex";
          }
          let timer = 0;
          let rafPending = false;
          const schedule = () => {
            if (timer) return;
            timer = setTimeout(() => {
              timer = 0;
              if (rafPending) return;
              rafPending = true;
              requestAnimationFrame(() => { rafPending = false; syncControls(); });
            }, 100);
          };
          syncControls();
          new MutationObserver(schedule).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "style", "hidden", "data-theme", "dir"] });
          window.addEventListener("resize", schedule, { passive: true });
        })();
        """
    }

    private static func jsonQuote(_ str: String) -> String {
        guard let data = try? JSONSerialization.data(withJSONObject: [str]),
              let arrStr = String(data: data, encoding: .utf8),
              arrStr.count >= 2 else {
            return "\"\""
        }
        return String(arrStr.dropFirst().dropLast())
    }
}

extension DesktopWorkbenchController: WKScriptMessageHandler {
    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        let isTrustedOwnMainFrame = message.frameInfo.isMainFrame
            && (message.frameInfo.request.url.flatMap { proxy?.isOwnOrigin($0) } == true)
        if message.name == MGYWebViewClipboardBridge.handlerName {
            MGYWebViewClipboardBridge.handleScriptMessage(
                message,
                allowVerifiedOrigin: isTrustedOwnMainFrame
            )
            return
        }
        guard message.name == "mgyAppBridge",
              isTrustedOwnMainFrame,
              let body = message.body as? [String: Any],
              let action = body["action"] as? String else {
            return
        }
        switch action {
        case "exit_native":
            onExitToNative?()
        case "open_settings":
            onOpenSettings?()
        case "reload":
            Task { await reload(langPref: AppSettings.shared.appLanguage) }
        case "launch_desktop":
            triggerLaunchDesktop()
        default:
            break
        }
    }
}

extension DesktopWorkbenchController: WKNavigationDelegate, WKUIDelegate {
    func webView(
        _ webView: WKWebView,
        decidePolicyFor navigationAction: WKNavigationAction,
        decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
    ) {
        guard let url = navigationAction.request.url else {
            decisionHandler(.cancel)
            return
        }
        if proxy?.isOwnOrigin(url) == true {
            // Guard against older gateways redirecting iPad back to /?view=pwa.
            if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
               let viewVal = comps.queryItems?.first(where: { $0.name.lowercased() == "view" })?.value?.lowercased(),
               viewVal == "pwa" || viewVal == "mobile" {
                decisionHandler(.cancel)
                loadBootstrap(cascadeID: nil, langPref: AppSettings.shared.appLanguage)
                return
            }
            decisionHandler(.allow)
            return
        }
        let scheme = url.scheme?.lowercased() ?? ""
        if scheme == "http" || scheme == "https" {
            if navigationAction.targetFrame?.isMainFrame == true || navigationAction.navigationType == .linkActivated {
                _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
                decisionHandler(.cancel)
                return
            }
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
        decisionHandler(.cancel)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        guard let url = webView.url,
              proxy?.isOwnOrigin(url) == true,
              url.path != DesktopWorkbenchLoopbackProxy.bootstrapPath else {
            return
        }
        let fallbackJS = Self.fallbackEmbedBridgeJS(
            nativeLabel: String(localized: "原生视图"),
            settingsLabel: String(localized: "App 设置"),
            isRTL: AppUILanguage.current.isRTL
        )
        webView.evaluateJavaScript(fallbackJS, completionHandler: nil)
        if phase == .initialLoading || phase == .error {
            phase = .ready
            errorDetail = nil
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: any Error) {
        handleNavError(error)
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: any Error) {
        handleNavError(error)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        Task { await reload(langPref: AppSettings.shared.appLanguage) }
    }

    func webView(
        _ webView: WKWebView,
        createWebViewWith configuration: WKWebViewConfiguration,
        for navigationAction: WKNavigationAction,
        windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
        if let url = navigationAction.request.url {
            if proxy?.isOwnOrigin(url) == true {
                webView.load(navigationAction.request)
            } else if let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" {
                _ = MGYWebViewClipboardBridge.presentSafariLink(from: webView, url: url)
            }
        }
        return nil
    }

    func webView(
        _ webView: WKWebView,
        runJavaScriptAlertPanelWithMessage message: String,
        initiatedByFrame frame: WKFrameInfo,
        completionHandler: @escaping () -> Void
    ) {
        MGYWebViewClipboardBridge.presentAlert(from: webView, message: message, completionHandler: completionHandler)
    }

    func webView(
        _ webView: WKWebView,
        runJavaScriptConfirmPanelWithMessage message: String,
        initiatedByFrame frame: WKFrameInfo,
        completionHandler: @escaping (Bool) -> Void
    ) {
        MGYWebViewClipboardBridge.presentConfirm(from: webView, message: message, completionHandler: completionHandler)
    }

    func webView(
        _ webView: WKWebView,
        runJavaScriptTextInputPanelWithPrompt prompt: String,
        defaultText: String?,
        initiatedByFrame frame: WKFrameInfo,
        completionHandler: @escaping (String?) -> Void
    ) {
        MGYWebViewClipboardBridge.presentPrompt(
            from: webView,
            prompt: prompt,
            defaultText: defaultText,
            completionHandler: completionHandler
        )
    }

    private func handleNavError(_ error: any Error) {
        let nsErr = error as NSError
        if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled {
            return
        }
        // WebKit frame load interrupted by redirect/policy handler is benign.
        if nsErr.domain == "WebKitErrorDomain" && nsErr.code == 102 {
            return
        }
        guard phase != .upstreamStarting && phase != .unsupportedUpstream else { return }
        phase = .error
        errorDetail = error.localizedDescription
        Task { await probeRemoteLaunchIfNeeded() }
    }
}

private struct DesktopWorkbenchWebViewRepresentable: UIViewRepresentable {
    let controller: DesktopWorkbenchController

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        config.allowsInlineMediaPlayback = true
        config.defaultWebpagePreferences.preferredContentMode = .desktop
        config.defaultWebpagePreferences.allowsContentJavaScript = true

        let ucc = WKUserContentController()
        let proxyHandler = WeakScriptMessageProxy(delegate: controller)
        ucc.addUserScript(MGYWebViewClipboardBridge.makeUserScript())
        ucc.add(proxyHandler, name: "mgyAppBridge")
        ucc.add(proxyHandler, name: MGYWebViewClipboardBridge.handlerName)
        config.userContentController = ucc

        let webView = WKWebView(frame: .zero, configuration: config)
        webView.navigationDelegate = controller
        webView.uiDelegate = controller
        webView.allowsBackForwardNavigationGestures = false
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        MGYWebViewClipboardBridge.installUserInteractionTracker(on: webView)

        controller.webView = webView
        return webView
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {
        if controller.webView !== uiView {
            controller.webView = uiView
        }
    }
}

public struct DesktopWorkbenchView: View {
    @Environment(\.scenePhase) private var scenePhase
    @State private var settings = AppSettings.shared
    @State private var gatewayStore = GatewayProfileStore.shared
    @State private var controller = DesktopWorkbenchController()

    public let targetCascadeID: String?
    public let onConsumeTargetCascadeID: () -> Void
    public let onExitToNative: () -> Void
    public let onOpenSettings: () -> Void

    public init(
        targetCascadeID: String?,
        onConsumeTargetCascadeID: @escaping () -> Void,
        onExitToNative: @escaping () -> Void,
        onOpenSettings: @escaping () -> Void
    ) {
        self.targetCascadeID = targetCascadeID
        self.onConsumeTargetCascadeID = onConsumeTargetCascadeID
        self.onExitToNative = onExitToNative
        self.onOpenSettings = onOpenSettings
    }

    public var body: some View {
        ZStack {
            Color(uiColor: .systemBackground)
                .ignoresSafeArea()

            DesktopWorkbenchWebViewRepresentable(controller: controller)
                .ignoresSafeArea(edges: .bottom)

            if controller.phase != .ready {
                statusOverlay
                    .transition(.opacity)
            }
        }
        .onAppear {
            controller.onExitToNative = onExitToNative
            controller.onOpenSettings = onOpenSettings
            let initialCid = targetCascadeID
            if initialCid != nil {
                onConsumeTargetCascadeID()
            }
            Task {
                await controller.startIfNeeded(initialCascadeID: initialCid, langPref: settings.appLanguage)
            }
        }
        .onDisappear {
            controller.teardown()
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task {
                    await controller.handleForegroundResume(langPref: settings.appLanguage)
                }
            }
        }
        .onChange(of: gatewayStore.activeProfileId) { _, _ in
            Task {
                await controller.reload(langPref: settings.appLanguage)
            }
        }
        .onChange(of: settings.appLanguage) { _, newLang in
            Task {
                await controller.reload(langPref: newLang)
            }
        }
        .onChange(of: targetCascadeID) { _, newCID in
            guard let cid = newCID?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty else {
                return
            }
            onConsumeTargetCascadeID()
            controller.navigateToCascade(cid)
        }
        .onReceive(NotificationCenter.default.publisher(for: .networkRoutingPreferenceChanged)) { _ in
            controller.handleRouteChanged()
        }
    }

    @ViewBuilder
    private var statusOverlay: some View {
        ZStack {
            Color(uiColor: .systemBackground).opacity(0.95)
                .ignoresSafeArea()

            VStack(spacing: 14) {
                switch controller.phase {
                case .initialLoading:
                    ProgressView()
                        .controlSize(.large)
                        .tint(.indigo)
                    Text("正在加载桌面工作台...")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.primary)
                    Text("通过 App 原生加速与加密通道连接电脑端工作台")
                        .font(.system(size: 13.5))
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)

                case .upstreamStarting:
                    Image(systemName: "desktopcomputer")
                        .font(.system(size: 34, weight: .medium))
                        .foregroundStyle(.indigo)
                    Text("电脑端 Antigravity 尚未运行")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.primary)
                    Text(controller.launchStatusText ?? String(localized: "桌面工作台需要电脑端 Antigravity 运行后才能载入，可直接远程唤醒或先切回原生界面。"))
                        .font(.system(size: 13.5))
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)

                case .unsupportedUpstream:
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 32, weight: .medium))
                        .foregroundStyle(.orange)
                    Text("当前上游不支持桌面工作台")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.primary)
                    Text("当前仅连接了 CLI 上游或不含工作台页面的版本，请切回原生视图以查看所有对话。")
                        .font(.system(size: 13.5))
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)

                case .error, .ready:
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 32, weight: .medium))
                        .foregroundStyle(.orange)
                    Text("桌面工作台连接中断")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(.primary)
                    Text(controller.launchStatusText ?? controller.errorDetail ?? String(localized: "无法连接电脑端工作台，请检查网络或尝试重试。"))
                        .font(.system(size: 13.5))
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }

                VStack(spacing: 10) {
                    if (controller.phase == .upstreamStarting || controller.phase == .error) && controller.canRemoteLaunch {
                        Button {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            controller.triggerLaunchDesktop()
                        } label: {
                            HStack(spacing: 6) {
                                if controller.isLaunchingDesktop {
                                    ProgressView()
                                        .controlSize(.small)
                                        .tint(.white)
                                } else {
                                    Image(systemName: "play.fill")
                                        .font(.system(size: 13, weight: .semibold))
                                }
                                Text(controller.isLaunchingDesktop ? String(localized: "正在启动电脑端 Antigravity...") : String(localized: "启动电脑端 Antigravity"))
                                    .font(.system(size: 14.5, weight: .semibold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                            .padding(.horizontal, 14)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 11)
                            .foregroundStyle(.white)
                            .background(Color.indigo, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .disabled(controller.isLaunchingDesktop)
                    }

                    if controller.phase != .initialLoading {
                        ViewThatFits(in: .horizontal) {
                            HStack(spacing: 10) {
                                retryActionButton(fullWidth: false)
                                exitToNativeActionButton(idealSingleLine: true)
                            }
                            VStack(spacing: 10) {
                                exitToNativeActionButton(idealSingleLine: false)
                                retryActionButton(fullWidth: true)
                            }
                        }
                    } else {
                        exitToNativeActionButton(idealSingleLine: false)
                    }

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onOpenSettings()
                    } label: {
                        Label(String(localized: "App 设置"), systemImage: "gearshape")
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundStyle(.secondary)
                            .padding(.top, 4)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.top, 6)
            }
            .padding(.horizontal, 26)
            .padding(.vertical, 28)
            .frame(maxWidth: 440)
            .background(Color(uiColor: .secondarySystemBackground), in: RoundedRectangle(cornerRadius: 20, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 20, style: .continuous)
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
            )
            .padding(24)
        }
    }

    @ViewBuilder
    private func retryActionButton(fullWidth: Bool) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            Task { await controller.reload(langPref: settings.appLanguage) }
        } label: {
            Label(String(localized: "重试"), systemImage: "arrow.clockwise")
                .font(.system(size: 14, weight: .medium))
                .lineLimit(1)
                .minimumScaleFactor(fullWidth ? 0.85 : 1.0)
                .fixedSize(horizontal: !fullWidth, vertical: false)
                .padding(.horizontal, 14)
                .frame(minWidth: fullWidth ? nil : 104, maxWidth: fullWidth ? .infinity : nil)
                .padding(.vertical, 10)
                .foregroundStyle(.primary)
                .background(Color(uiColor: .secondarySystemFill), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func exitToNativeActionButton(idealSingleLine: Bool) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onExitToNative()
        } label: {
            Label(String(localized: "切回原生界面"), systemImage: "sidebar.leading")
                .font(.system(size: 14, weight: .semibold))
                .lineLimit(1)
                .minimumScaleFactor(idealSingleLine ? 1.0 : 0.85)
                .fixedSize(horizontal: idealSingleLine, vertical: false)
                .padding(.horizontal, 14)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 10)
                .foregroundStyle(controller.canRemoteLaunch ? Color.primary : Color.white)
                .background(
                    controller.canRemoteLaunch ? Color(uiColor: .secondarySystemFill) : Color.indigo,
                    in: RoundedRectangle(cornerRadius: 12, style: .continuous)
                )
        }
        .buttonStyle(.plain)
    }
}
