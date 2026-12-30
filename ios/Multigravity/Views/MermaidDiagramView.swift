import SwiftUI
import WebKit

public struct MermaidDiagramView: View {
    public let code: String
    public let isStreaming: Bool
    
    public enum ViewMode: String, CaseIterable, Identifiable {
        case diagram = "图表"
        case code = "代码"
        public var id: String { rawValue }
        public var localizedTitle: String {
            switch self {
            case .diagram: return String(localized: "图表")
            case .code: return String(localized: "代码")
            }
        }
    }
    
    @State private var viewMode: ViewMode = .diagram
    @State private var diagramHeight: CGFloat = 200
    @State private var renderError: String? = nil
    @State private var rendererCrashed: Bool = false
    @State private var reloadKey: Int = 0
    @State private var isFullscreen: Bool = false
    @State private var isCopied: Bool = false
    @Environment(\.colorScheme) private var colorScheme
    
    public init(code: String, isStreaming: Bool = false) {
        self.code = code
        self.isStreaming = isStreaming
    }
    
    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // Header Bar
            HStack(spacing: 6) {
                HStack(spacing: 4) {
                    Image(systemName: "point.topleft.down.to.point.bottomright.curvepath")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.secondary)
                    Text("MERMAID")
                        .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }
                
                Spacer(minLength: 4)
                
                // Mode Switcher (Diagram / Code)
                HStack(spacing: 2) {
                    ForEach(ViewMode.allCases) { mode in
                        Button(action: {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.16)) {
                                viewMode = mode
                            }
                        }) {
                            Text(mode.localizedTitle)
                                .font(.system(size: 11, weight: viewMode == mode ? .semibold : .regular))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                                .padding(.horizontal, 6.5)
                                .padding(.vertical, 3)
                                .background(viewMode == mode ? Color(uiColor: .systemBackground) : Color.clear)
                                .foregroundColor(viewMode == mode ? .primary : .secondary)
                                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                                .shadow(color: viewMode == mode ? Color.black.opacity(0.08) : Color.clear, radius: 1, y: 0.5)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(2)
                .background(Color(uiColor: .quaternarySystemFill))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .fixedSize(horizontal: true, vertical: false)
                .layoutPriority(1)
                
                // Fullscreen button (only in settled diagram mode)
                if !isStreaming && viewMode == .diagram && renderError == nil {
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
                    .accessibilityLabel("全屏查看图表")
                }
                
                // Copy Button
                Button(action: {
                    let formatted = code.hasSuffix("\n") ? code : "\(code)\n"
                    UIPasteboard.general.string = formatted
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation {
                        isCopied = true
                    }
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
                        isCopied = false
                    }
                }) {
                    HStack(spacing: 3) {
                        Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                            .font(.system(size: 10))
                        Text(isCopied ? String(localized: "已复制") : String(localized: "复制"))
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                            .font(.system(size: 11))
                    }
                    .foregroundColor(isCopied ? .green : .secondary)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(Color(uiColor: .tertiarySystemBackground).opacity(0.85))
            
            Divider()
            
            // Content
            if viewMode == .diagram && !isStreaming {
                if let error = renderError {
                    // Fallback on Mermaid syntax error
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 13))
                                .foregroundColor(.orange)
                            Text("Mermaid 语法解析失败")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.primary)
                            Spacer()
                            Button("查看源码") {
                                viewMode = .code
                            }
                            .font(.system(size: 11, weight: .medium))
                            .foregroundColor(.blue)
                        }
                        
                        Text(error)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundColor(.secondary)
                            .lineLimit(4)
                    }
                    .padding(12)
                    .background(Color(uiColor: .secondarySystemBackground).opacity(0.5))
                } else if rendererCrashed {
                    VStack(alignment: .center, spacing: 10) {
                        HStack(spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 13))
                                .foregroundColor(.orange)
                            Text("页面渲染进程已中断")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.primary)
                        }
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            rendererCrashed = false
                            renderError = nil
                            reloadKey += 1
                        } label: {
                            Text("重新加载")
                                .font(.system(size: 11.5, weight: .medium))
                                .padding(.horizontal, 14)
                                .padding(.vertical, 5)
                                .background(Color.indigo.opacity(0.12))
                                .foregroundColor(.indigo)
                                .clipShape(Capsule())
                        }
                        .buttonStyle(.plain)
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: 120)
                    .background(Color(uiColor: .secondarySystemBackground).opacity(0.5))
                } else {
                    // Rendered Diagram
                    ZStack(alignment: .bottomTrailing) {
                        MermaidWebView(
                            code: code,
                            isDark: colorScheme == .dark,
                            reloadKey: reloadKey,
                            onHeightChange: { height in
                                // Clamp between 120 and 520 for inline display
                                let target = max(120, min(height, 520))
                                withAnimation(.easeInOut(duration: 0.2)) {
                                    self.diagramHeight = target
                                }
                            },
                            onError: { err in
                                withAnimation {
                                    self.renderError = err
                                }
                            },
                            onProcessTerminated: {
                                withAnimation {
                                    self.rendererCrashed = true
                                }
                            }
                        )
                        .frame(height: diagramHeight)
                        .frame(maxWidth: .infinity)
                        
                        // Subtle hint for zoom / fullscreen
                        HStack(spacing: 4) {
                            Image(systemName: "hand.draw")
                                .font(.system(size: 9.5))
                            Text("双指可缩放")
                                .font(.system(size: 10, weight: .medium))
                        }
                        .foregroundColor(.secondary.opacity(0.75))
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color(uiColor: .systemBackground).opacity(0.7))
                        .clipShape(Capsule())
                        .padding(8)
                    }
                }
            } else {
                // Code View
                ScrollView(.horizontal, showsIndicators: true) {
                    Text(code)
                        .font(.system(size: 12.5, design: .monospaced))
                        .textSelection(.enabled)
                        .padding(10)
                }
                .environment(\.layoutDirection, .leftToRight)
                .fixedSize(horizontal: false, vertical: true)
            }
        }
        .background(Color(uiColor: .tertiarySystemBackground).opacity(0.5))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.secondary.opacity(0.2), lineWidth: 1)
        )
        .sheet(isPresented: $isFullscreen) {
            MermaidFullscreenViewer(code: code)
        }
        .onChange(of: code) { _, _ in
            if renderError != nil {
                renderError = nil
            }
            if rendererCrashed {
                rendererCrashed = false
            }
        }
        .onChange(of: isStreaming) { _, streaming in
            if !streaming {
                if renderError != nil {
                    renderError = nil
                }
                if rendererCrashed {
                    rendererCrashed = false
                }
            }
        }
    }
}

// MARK: - Mermaid WKWebView Wrapper

public struct MermaidWebView: UIViewRepresentable {
    public let code: String
    public let isDark: Bool
    public var reloadKey: Int = 0
    public var onHeightChange: ((CGFloat) -> Void)? = nil
    public var onError: ((String) -> Void)? = nil
    public var onProcessTerminated: (() -> Void)? = nil
    
    public init(
        code: String,
        isDark: Bool,
        reloadKey: Int = 0,
        onHeightChange: ((CGFloat) -> Void)? = nil,
        onError: ((String) -> Void)? = nil,
        onProcessTerminated: (() -> Void)? = nil
    ) {
        self.code = code
        self.isDark = isDark
        self.reloadKey = reloadKey
        self.onHeightChange = onHeightChange
        self.onError = onError
        self.onProcessTerminated = onProcessTerminated
    }
    
    public func makeCoordinator() -> Coordinator {
        Coordinator(self)
    }
    
    private static let sharedProcessPool = WKProcessPool()
    
    public func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.processPool = Self.sharedProcessPool
        let controller = WKUserContentController()
        let weakHandler = WeakWKScriptMessageHandler(delegate: context.coordinator)
        controller.add(weakHandler, name: "sizeNotifier")
        controller.add(weakHandler, name: "errorNotifier")
        config.userContentController = controller
        
        let webView = WKWebView(frame: .zero, configuration: config)
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        webView.scrollView.showsVerticalScrollIndicator = false
        webView.scrollView.showsHorizontalScrollIndicator = true
        webView.scrollView.bounces = false
        webView.navigationDelegate = context.coordinator
        
        context.coordinator.webView = webView
        loadContent(into: webView)
        return webView
    }

    public static func dismantleUIView(_ uiView: WKWebView, coordinator: Coordinator) {
        let controller = uiView.configuration.userContentController
        controller.removeScriptMessageHandler(forName: "sizeNotifier")
        controller.removeScriptMessageHandler(forName: "errorNotifier")
        uiView.navigationDelegate = nil
    }
    
    public func updateUIView(_ uiView: WKWebView, context: Context) {
        context.coordinator.parent = self
        if context.coordinator.lastCode != code || context.coordinator.lastIsDark != isDark || context.coordinator.lastReloadKey != reloadKey {
            context.coordinator.lastCode = code
            context.coordinator.lastIsDark = isDark
            context.coordinator.lastReloadKey = reloadKey
            loadContent(into: uiView)
        }
    }
    
    private func loadContent(into webView: WKWebView) {
        let html = MermaidHTMLTemplate.buildHTML(code: code, isDark: isDark, isFullscreen: false)
        // Limit file-URL access to the mermaid engine directory, not the whole bundle.
        let baseURL = Bundle.main.url(forResource: "mermaid.min", withExtension: "js")?.deletingLastPathComponent()
        webView.loadHTMLString(html, baseURL: baseURL)
    }
    
    public final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
        var parent: MermaidWebView
        weak var webView: WKWebView?
        var lastCode: String = ""
        var lastIsDark: Bool = false
        var lastReloadKey: Int = 0
        private let allowedBasePath: String? = Bundle.main.url(forResource: "mermaid.min", withExtension: "js")?
            .deletingLastPathComponent()
            .resolvingSymlinksInPath()
            .standardizedFileURL
            .path
        
        init(_ parent: MermaidWebView) {
            self.parent = parent
            self.lastCode = parent.code
            self.lastIsDark = parent.isDark
            self.lastReloadKey = parent.reloadKey
        }

        public func webView(
            _ webView: WKWebView,
            decidePolicyFor navigationAction: WKNavigationAction
        ) async -> WKNavigationActionPolicy {
            guard navigationAction.targetFrame?.isMainFrame == true,
                  let targetURL = navigationAction.request.url else {
                return .cancel
            }
            if targetURL.absoluteString.lowercased() == "about:blank" {
                return .allow
            }
            if navigationAction.navigationType == .other,
               targetURL.isFileURL,
               let allowedBasePath,
               targetURL.resolvingSymlinksInPath().standardizedFileURL.path == allowedBasePath {
                return .allow
            }
            return .cancel
        }

        public func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
            DiagnosticLogStore.shared.record(tag: "WebView", message: "Mermaid web content process terminated", level: "WARN")
            DispatchQueue.main.async { [weak self] in
                self?.parent.onProcessTerminated?()
            }
        }
        
        public func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.frameInfo.isMainFrame else { return }
            DispatchQueue.main.async {
                if message.name == "sizeNotifier", let body = message.body as? [String: Any] {
                    if let height = body["height"] as? CGFloat, height > 0 {
                        self.parent.onHeightChange?(height)
                    }
                } else if message.name == "errorNotifier", let body = message.body as? [String: Any] {
                    if let err = body["error"] as? String {
                        self.parent.onError?(err)
                    }
                }
            }
        }
    }
}

// MARK: - Mermaid Fullscreen Viewer Sheet

public struct MermaidFullscreenViewer: View {
    public let code: String
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @State private var isCopied: Bool = false
    @State private var rendererCrashed: Bool = false
    @State private var reloadKey: Int = 0
    
    public init(code: String) {
        self.code = code
    }
    
    public var body: some View {
        NavigationStack {
            ZStack {
                VStack(spacing: 0) {
                    MermaidWebView(
                        code: code,
                        isDark: colorScheme == .dark,
                        reloadKey: reloadKey,
                        onHeightChange: nil,
                        onError: nil,
                        onProcessTerminated: {
                            rendererCrashed = true
                        }
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color(uiColor: .systemBackground))
                }

                if rendererCrashed {
                    VStack(spacing: 12) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 28))
                            .foregroundColor(.orange)
                        Text("页面渲染进程已中断")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            rendererCrashed = false
                            reloadKey += 1
                        } label: {
                            Text("重新加载")
                                .font(.system(size: 13.5, weight: .semibold))
                                .padding(.horizontal, 18)
                                .padding(.vertical, 8)
                                .background(Color.indigo.opacity(0.14))
                                .foregroundColor(.indigo)
                                .clipShape(Capsule())
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(24)
                    .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .stroke(Color.primary.opacity(0.1), lineWidth: 0.8)
                    )
                    .padding()
                }
            }
            .navigationTitle("Mermaid 架构图")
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
                        let formatted = code.hasSuffix("\n") ? code : "\(code)\n"
                        UIPasteboard.general.string = formatted
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation {
                            isCopied = true
                        }
                        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
                            isCopied = false
                        }
                    }) {
                        HStack(spacing: 4) {
                            Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                            Text(isCopied ? String(localized: "已复制") : String(localized: "复制源码"))
                        }
                        .font(.system(size: 14))
                        .foregroundColor(isCopied ? .green : .blue)
                    }
                }
            }
        }
    }
}

// MARK: - HTML Template Generator

private enum MermaidHTMLTemplate {
    private static func escapeForInlineScript(_ raw: String) -> String {
        guard let data = try? JSONEncoder().encode(raw),
              let json = String(data: data, encoding: .utf8) else {
            return "\"\""
        }
        return json
            .replacingOccurrences(of: "<", with: "\\u003c")
            .replacingOccurrences(of: ">", with: "\\u003e")
            .replacingOccurrences(of: "&", with: "\\u0026")
            .replacingOccurrences(of: "\u{2028}", with: "\\u2028")
            .replacingOccurrences(of: "\u{2029}", with: "\\u2029")
    }

    static func buildHTML(code: String, isDark: Bool, isFullscreen: Bool) -> String {
        let jsonCode = escapeForInlineScript(code)
        let missingEngineErrorJSON = escapeForInlineScript(String(localized: "未能加载 mermaid.min.js 引擎"))
        
        return """
        <!DOCTYPE html>
        <html>
        <head>
          <meta charset="utf-8">
          <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' file:; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none';">
          <meta name="viewport" content="width=device-width, initial-scale=1.0, maximum-scale=5.0, user-scalable=yes">
          <style>
            :root {
              color-scheme: light dark;
            }
            * {
              box-sizing: border-box;
              -webkit-touch-callout: none;
            }
            html, body {
              margin: 0;
              padding: 0;
              width: 100%;
              min-height: 100%;
              background: transparent;
              font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
              display: flex;
              justify-content: center;
              align-items: center;
            }
            #wrapper {
              width: 100%;
              display: flex;
              justify-content: center;
              align-items: center;
              padding: 10px;
              overflow-x: auto;
              -webkit-overflow-scrolling: touch;
            }
            #container {
              display: block;
              width: 100%;
              max-width: 100%;
              text-align: center;
            }
            svg {
              max-width: 100%;
              height: auto !important;
              display: block;
              margin: 0 auto;
            }
            body.fullscreen #wrapper {
              padding: 24px 16px;
            }
            body.fullscreen svg {
              max-width: 95vw;
            }
          </style>
          <script src="mermaid.min.js"></script>
        </head>
        <body class="\(isFullscreen ? "fullscreen" : "")">
          <div id="wrapper">
            <div id="container"></div>
          </div>
          <script>
            (function() {
              const isDark = \(isDark ? "true" : "false");
              const rawCode = \(jsonCode);
              
              if (typeof mermaid === 'undefined') {
                if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.errorNotifier) {
                  window.webkit.messageHandlers.errorNotifier.postMessage({ error: \(missingEngineErrorJSON) });
                }
                return;
              }

              function repairMermaid(code) {
                if (!code || typeof code !== 'string') return code;
                try {
                  const lines = code.split('\\n');
                  const repairedLines = lines.map(function(line) {
                    let l = line;
                    const trimmed = l.trim();
                    if (trimmed.indexOf('%%') === 0 || trimmed.indexOf('graph ') === 0 || trimmed.indexOf('flowchart ') === 0 || trimmed.indexOf('sequenceDiagram') === 0 || trimmed.indexOf('classDiagram') === 0 || trimmed.indexOf('stateDiagram') === 0 || trimmed.indexOf('erDiagram') === 0) {
                      return l;
                    }

                    const stashedStrings = [];
                    l = l.replace(/"([^"\\\\]*(?:\\\\.[^"\\\\]*)*)"/g, function(match) {
                      const token = '___STR_' + stashedStrings.length + '___';
                      stashedStrings.push(match);
                      return token;
                    });

                    // Subgraph with unquoted sensitive characters: subgraph ID[content]
                    l = l.replace(/^(\\s*subgraph\\s+)([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\[([^\\[\\]\\r\\n]+)\\](?=[^\\]]|$)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()\\[\\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });

                    // Bare subgraph title without brackets containing sensitive characters (e.g. subgraph Container 1: 40ft FCL (4,000 Gallons))
                    l = l.replace(/^(\\s*subgraph\\s+)([^\\r\\n]+)$/g, function(match, prefix, rest) {
                      const rTrim = rest.trim();
                      if (!rTrim || rTrim.indexOf('[') !== -1) return match;
                      if (rTrim.indexOf('___STR_') === 0 && rTrim.slice(-3) === '___') return match;
                      if (/[()\\[\\]{}+*#;:,]/.test(rTrim)) {
                        const safe = rTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + token;
                      }
                      return match;
                    });

                    // Double curly braces (Hexagon): ID{{content}}
                    l = l.replace(/(^|[>\\s\\-|&,;])([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\{\\{([^{}\\r\\n]+)\\}\\}(?=[^}]|$)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()\\[\\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '{{' + token + '}}';
                      }
                      return match;
                    });

                    // Single curly braces (Rhombus/Diamond): ID{content}
                    l = l.replace(/(^|[>\\s\\-|&,;])([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\{([^{}\\r\\n]+)\\}(?=[^}]|$)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (/[()\\[\\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '{' + token + '}';
                      }
                      return match;
                    });

                    // Square brackets: ID[content]
                    l = l.replace(/(^|[>\\s\\-|&,;])([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\[([^\\[\\]\\r\\n]+)\\](?=[^\\]]|$)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (cTrim.indexOf('(') === 0 && cTrim.slice(-1) === ')') return match;
                      if (/[()\\[\\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '[' + token + ']';
                      }
                      return match;
                    });

                    // Round parentheses with nested parentheses: ID(outer (inner) tail)
                    l = l.replace(/(^|[>\\s\\-|&,;])([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\((?![(\\[])([^()\\r\\n]*\\([^()\\r\\n]*\\)[^()\\r\\n]*)\\)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      const safe = cTrim.replace(/"/g, "'");
                      const token = '___STR_' + stashedStrings.length + '___';
                      stashedStrings.push('"' + safe + '"');
                      return prefix + id + '(' + token + ')';
                    });

                    // Round parentheses: ID(content)
                    l = l.replace(/(^|[>\\s\\-|&,;])([A-Za-z0-9_\\-\\u4e00-\\u9fa5]+)\\s*\\(([^()\\r\\n]+)\\)(?=[^)]|$)/g, function(match, prefix, id, content) {
                      const cTrim = content.trim();
                      if (cTrim.indexOf('___STR_') === 0 && cTrim.slice(-3) === '___') return match;
                      if (cTrim.indexOf('[') === 0 && cTrim.slice(-1) === ']') return match;
                      if (/[()\\[\\]{}+*#;:]/.test(cTrim)) {
                        const safe = cTrim.replace(/"/g, "'");
                        const token = '___STR_' + stashedStrings.length + '___';
                        stashedStrings.push('"' + safe + '"');
                        return prefix + id + '(' + token + ')';
                      }
                      return match;
                    });

                    // Restore stashed strings
                    for (let i = 0; i < stashedStrings.length; i++) {
                      l = l.split('___STR_' + i + '___').join(stashedStrings[i]);
                    }

                    return l;
                  });

                  return repairedLines.join('\\n');
                } catch (e) {
                  return code;
                }
              }
              
              try {
                mermaid.initialize({
                  startOnLoad: false,
                  securityLevel: 'strict',
                  theme: isDark ? 'dark' : 'default',
                  themeVariables: isDark ? {
                    darkMode: true,
                    background: 'transparent',
                    primaryColor: '#1e293b',
                    primaryTextColor: '#f8fafc',
                    primaryBorderColor: '#475569',
                    lineColor: '#94a3b8',
                    secondaryColor: '#334155',
                    tertiaryColor: '#0f172a'
                  } : {
                    darkMode: false,
                    background: 'transparent',
                    primaryColor: '#f1f5f9',
                    primaryTextColor: '#0f172a',
                    primaryBorderColor: '#cbd5e1',
                    lineColor: '#64748b',
                    secondaryColor: '#f8fafc',
                    tertiaryColor: '#ffffff'
                  }
                });

                function cleanupMermaidTemp(id) {
                  if (id) {
                    ['d' + id, id, 'i' + id].forEach(function(elId) {
                      const el = document.getElementById(elId);
                      if (el) el.remove();
                    });
                  }
                  document.querySelectorAll('body > [id^="dmermaid_"], body > svg[id^="mermaid_"], body > iframe[id^="imermaid_"]').forEach(function(el) {
                    el.remove();
                  });
                }

                function reportRenderError(err) {
                  const msg = (err && err.message) ? err.message : String(err);
                  if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.errorNotifier) {
                    window.webkit.messageHandlers.errorNotifier.postMessage({ error: msg });
                  }
                }

                function doRender(targetCode, isRetry) {
                  const id = 'mermaid_' + Math.random().toString(36).substring(2, 9);
                  mermaid.render(id, targetCode).then(function(result) {
                    cleanupMermaidTemp(id);
                    const container = document.getElementById('container');
                    container.innerHTML = result.svg;
                    
                    setTimeout(function() {
                      let h = 200, w = 300;
                      const svgEl = container.querySelector('svg');
                      if (svgEl) {
                        const rect = svgEl.getBoundingClientRect();
                        h = Math.ceil(rect.height || svgEl.clientHeight || 200) + 20;
                        w = Math.ceil(rect.width || svgEl.clientWidth || 300);
                      } else {
                        h = Math.ceil(document.body.scrollHeight || 200);
                      }
                      if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.sizeNotifier) {
                        window.webkit.messageHandlers.sizeNotifier.postMessage({ height: h, width: w });
                      }
                    }, 60);
                  }).catch(function(err) {
                    cleanupMermaidTemp(id);
                    if (!isRetry) {
                      const repaired = repairMermaid(targetCode);
                      if (repaired && repaired !== targetCode) {
                        doRender(repaired, true);
                        return;
                      }
                    }
                    reportRenderError(err);
                  });
                }

                if (typeof mermaid.parse === 'function') {
                  Promise.resolve().then(function() {
                    return mermaid.parse(rawCode);
                  }).then(function(ok) {
                    if (ok === false) throw new Error('Mermaid syntax error');
                    doRender(rawCode, false);
                  }).catch(function(parseErr) {
                    const repaired = repairMermaid(rawCode);
                    if (repaired && repaired !== rawCode) {
                      Promise.resolve().then(function() {
                        return mermaid.parse(repaired);
                      }).then(function(ok) {
                        if (ok === false) throw parseErr;
                        doRender(repaired, true);
                      }).catch(function(retryParseErr) {
                        reportRenderError(retryParseErr);
                      });
                    } else {
                      reportRenderError(parseErr);
                    }
                  });
                } else {
                  doRender(rawCode, false);
                }
              } catch (e) {
                if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.errorNotifier) {
                  window.webkit.messageHandlers.errorNotifier.postMessage({ error: String(e) });
                }
              }
            })();
          </script>
        </body>
        </html>
        """
    }
}
