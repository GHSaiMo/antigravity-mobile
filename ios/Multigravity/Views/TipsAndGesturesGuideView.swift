import SwiftUI
import UIKit
import WebKit

public struct TipsAndGesturesGuideView: View {
    @Environment(\.colorScheme) private var colorScheme

    public init() {}

    public var body: some View {
        ZStack {
            Color(uiColor: .systemGroupedBackground)
                .ignoresSafeArea()

            GestureGuidePage(
                language: AppUILanguage.current,
                isDark: colorScheme == .dark
            )
            .ignoresSafeArea(edges: .bottom)
        }
        .navigationTitle(String(localized: "手势与使用技巧"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

/// Seamless, purely local-bundled embedded renderer for the version-matched gesture guide.
/// Serves only the bundled static snapshot via `WKURLSchemeHandler` so opening the page is
/// instant, completely offline, and always matches the installed app version.
private struct GestureGuidePage: UIViewRepresentable {
    let language: AppUILanguage
    let isDark: Bool

    func makeCoordinator() -> Coordinator {
        Coordinator(language: language, isDark: isDark)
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

        context.coordinator.loadCurrentGuide(in: view)
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {
        let coordinator = context.coordinator
        let languageChanged = coordinator.language != language
        let themeChanged = coordinator.isDark != isDark

        coordinator.language = language
        coordinator.isDark = isDark

        if themeChanged {
            view.overrideUserInterfaceStyle = isDark ? .dark : .light
            let theme = isDark ? "dark" : "light"
            view.evaluateJavaScript("document.documentElement.dataset.theme = '\(theme)'", completionHandler: nil)
        }

        if languageChanged {
            coordinator.loadCurrentGuide(in: view)
        }
    }

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        view.navigationDelegate = nil
        view.stopLoading()
    }

    @MainActor final class Coordinator: NSObject, WKNavigationDelegate, WKURLSchemeHandler {
        var language: AppUILanguage
        var isDark: Bool

        private let store = GestureGuideCacheStore.shared

        init(language: AppUILanguage, isDark: Bool) {
            self.language = language
            self.isDark = isDark
        }

        func loadCurrentGuide(in webView: WKWebView) {
            let url = store.schemeURL(for: language, isDark: isDark)
            webView.load(URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData))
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
