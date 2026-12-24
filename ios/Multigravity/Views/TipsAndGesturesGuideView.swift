import SwiftUI
import UIKit
import WebKit

public struct TipsAndGesturesGuideView: View {
    @Environment(\.colorScheme) private var colorScheme
    @State private var settings = AppSettings.shared

    public init() {}

    public var body: some View {
        ZStack {
            Color(uiColor: .systemGroupedBackground)
                .ignoresSafeArea()

            GestureGuidePage(
                language: AppUILanguage.current,
                isDark: colorScheme == .dark,
                isDemoMode: settings.isDemoMode
            )
            .ignoresSafeArea(edges: .bottom)
        }
        .navigationTitle(String(localized: "手势与使用技巧"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

/// Seamless, cache-first embedded renderer for the official localized gesture guide.
/// - Serves L1 disk cache or L0 bundled website snapshot synchronously via `WKURLSchemeHandler`
///   so opening the page is instant with zero spinner, zero URL bar, and zero browser chrome.
/// - Runs a silent background ETag check (`If-None-Match`) when online and hot-refreshes only if
///   newer content arrived before the user began interacting or scrolling.
private struct GestureGuidePage: UIViewRepresentable {
    let language: AppUILanguage
    let isDark: Bool
    let isDemoMode: Bool

    func makeCoordinator() -> Coordinator {
        Coordinator(language: language, isDark: isDark, isDemoMode: isDemoMode)
    }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.setURLSchemeHandler(context.coordinator, forURLScheme: GestureGuideCacheStore.scheme)

        let view = WKWebView(frame: .zero, configuration: configuration)
        view.navigationDelegate = context.coordinator
        view.isOpaque = false
        view.backgroundColor = .clear
        view.scrollView.backgroundColor = .clear
        view.underPageBackgroundColor = .clear
        view.allowsLinkPreview = false
        view.allowsBackForwardNavigationGestures = false
        view.scrollView.showsVerticalScrollIndicator = false
        view.scrollView.showsHorizontalScrollIndicator = false
        view.scrollView.alwaysBounceHorizontal = false
        view.scrollView.bounces = true
        view.overrideUserInterfaceStyle = isDark ? .dark : .light

        context.coordinator.attach(webView: view)
        context.coordinator.loadCurrentGuide(in: view)
        context.coordinator.startBackgroundRefreshIfNeeded()
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {
        let coordinator = context.coordinator
        let languageChanged = coordinator.language != language
        let themeChanged = coordinator.isDark != isDark
        let demoChanged = coordinator.isDemoMode != isDemoMode

        coordinator.language = language
        coordinator.isDark = isDark
        coordinator.isDemoMode = isDemoMode

        if themeChanged {
            view.overrideUserInterfaceStyle = isDark ? .dark : .light
            let theme = isDark ? "dark" : "light"
            view.evaluateJavaScript("document.documentElement.dataset.theme = '\(theme)'", completionHandler: nil)
        }

        if languageChanged {
            coordinator.loadCurrentGuide(in: view)
            coordinator.startBackgroundRefreshIfNeeded()
        } else if demoChanged && !isDemoMode {
            coordinator.startBackgroundRefreshIfNeeded()
        }
    }

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        coordinator.cancelRefresh()
        view.navigationDelegate = nil
        view.stopLoading()
    }

    @MainActor final class Coordinator: NSObject, WKNavigationDelegate, WKURLSchemeHandler {
        var language: AppUILanguage
        var isDark: Bool
        var isDemoMode: Bool

        private weak var webView: WKWebView?
        private var refreshTask: Task<Void, Never>?
        private let store = GestureGuideCacheStore.shared

        init(language: AppUILanguage, isDark: Bool, isDemoMode: Bool) {
            self.language = language
            self.isDark = isDark
            self.isDemoMode = isDemoMode
        }

        func attach(webView: WKWebView) {
            self.webView = webView
        }

        func loadCurrentGuide(in webView: WKWebView) {
            let url = store.schemeURL(for: language, isDark: isDark)
            webView.load(URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData))
        }

        func startBackgroundRefreshIfNeeded() {
            refreshTask?.cancel()
            refreshTask = nil
            guard !isDemoMode else { return }

            let targetLanguage = language
            refreshTask = Task { [weak self] in
                guard let self else { return }
                let changed = await self.store.refreshIfNeeded(for: targetLanguage)
                guard changed, !Task.isCancelled else { return }
                await self.applySilentRefreshIfIdle(for: targetLanguage)
            }
        }

        func cancelRefresh() {
            refreshTask?.cancel()
            refreshTask = nil
        }

        private func applySilentRefreshIfIdle(for targetLanguage: AppUILanguage) async {
            guard let webView, language == targetLanguage else { return }
            let js = "document.documentElement.dataset.userInteracted !== '1' && window.scrollY < 24"
            let canHotSwap: Bool = await withCheckedContinuation { continuation in
                webView.evaluateJavaScript(js) { result, _ in
                    continuation.resume(returning: result as? Bool == true)
                }
            }
            guard canHotSwap, !Task.isCancelled, self.language == targetLanguage else { return }
            webView.reload()
        }

        // MARK: - WKURLSchemeHandler

        func webView(_ webView: WKWebView, start urlSchemeTask: any WKURLSchemeTask) {
            guard let url = urlSchemeTask.request.url,
                  let resolved = store.loadResource(for: url, isDark: isDark) else {
                let notFound = HTTPURLResponse(
                    url: urlSchemeTask.request.url ?? URL(string: "about:blank")!,
                    statusCode: 404,
                    httpVersion: "HTTP/1.1",
                    headerFields: ["Cache-Control": "no-store"]
                )!
                urlSchemeTask.didReceive(notFound)
                urlSchemeTask.didReceive(Data())
                urlSchemeTask.didFinish()
                return
            }

            let response = HTTPURLResponse(
                url: url,
                statusCode: 200,
                httpVersion: "HTTP/1.1",
                headerFields: [
                    "Content-Type": resolved.mimeType,
                    "Content-Length": String(resolved.data.count),
                    "Cache-Control": "no-store"
                ]
            )!
            urlSchemeTask.didReceive(response)
            urlSchemeTask.didReceive(resolved.data)
            urlSchemeTask.didFinish()
        }

        func webView(_ webView: WKWebView, stop urlSchemeTask: any WKURLSchemeTask) {}

        // MARK: - WKNavigationDelegate

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            guard action.targetFrame?.isMainFrame == true,
                  let url = action.request.url,
                  url.scheme == GestureGuideCacheStore.scheme,
                  url.host == GestureGuideCacheStore.host,
                  url.path.wholeMatch(of: #/\/(?:[a-z-]+-)?gestures\.html/#) != nil else {
                return .cancel
            }
            return .allow
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
            loadCurrentGuide(in: webView)
        }
    }
}
