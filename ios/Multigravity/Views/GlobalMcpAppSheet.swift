import SwiftUI
import UIKit

struct MgyPresentPluginBoardModifier<Item: Identifiable, BoardContent: View>: ViewModifier {
    @Binding var item: Item?
    @ViewBuilder let boardContent: (Item) -> BoardContent

    func body(content: Content) -> some View {
        if UIDevice.current.userInterfaceIdiom == .pad {
            content.fullScreenCover(item: $item, content: boardContent)
        } else {
            content.sheet(item: $item) { value in
                boardContent(value)
                    .presentationDetents([.large])
                    .presentationDragIndicator(.visible)
            }
        }
    }
}

/// Presents interactive UI plugin boards (both `SidecarBrowserSheet` and `GlobalMcpAppSheet`)
/// full-screen on iPad for unobstructed workspace inspection, and as a `.large` sheet on iPhone.
/// Uses a `ViewModifier` rather than `@ViewBuilder if/else` on `Self` so chaining multiple calls
/// never duplicates the wrapped view's generic type tree inside `_ConditionalContent`.
extension View {
    func mgyPresentPluginBoard<Item: Identifiable, Content: View>(
        item: Binding<Item?>,
        @ViewBuilder content: @escaping (Item) -> Content
    ) -> ModifiedContent<Self, MgyPresentPluginBoardModifier<Item, Content>> {
        modifier(MgyPresentPluginBoardModifier(item: item, boardContent: content))
    }
}

/// Standalone full-page container for launching an Antigravity MCP App via its `global` entrypoint
/// (`_meta["com.google.antigravity/ui"].entrypoints` with `type == "global"`).
/// Launches the tool with `{}` and no `cascadeId`, fetches its `ui://` HTML document, and hosts it
/// inside `AgentEmbedWebView(isGlobalSurface: true)` (exposing `serverTools` + `openLinks` only).
public struct GlobalMcpAppSheet: View {
    public let target: HomeBottomPluginTarget

    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @State private var settings = AppSettings.shared
    @State private var htmlContent: String? = nil
    @State private var mcpContext: AgentEmbedMcpContext? = nil
    @State private var detectedTitle: String? = nil
    @State private var isLoading: Bool = true
    @State private var errorMessage: String? = nil
    @State private var reloadKey: Int = 0

    public init(target: HomeBottomPluginTarget) {
        self.target = target
    }

    private var resolvedTitle: String {
        if let detectedTitle, !detectedTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return detectedTitle
        }
        return target.title
    }

    private var effectiveEmbedSrc: String {
        let base = target.resourceUri.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !base.isEmpty else { return "" }
        if !target.serverName.isEmpty && !base.contains("serverName=") {
            let sep = base.contains("?") ? "&" : "?"
            let encoded = target.serverName.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? target.serverName
            return "\(base)\(sep)serverName=\(encoded)"
        }
        return base
    }

    public var body: some View {
        NavigationStack {
            Group {
                if settings.isDemoMode {
                    demoGlobalBoardView
                } else if isLoading && htmlContent == nil {
                    VStack(spacing: 12) {
                        ProgressView()
                        Text(String(localized: "正在启动全局插件视图…"))
                            .font(.system(size: 13.5))
                            .foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color(uiColor: .systemBackground))
                } else if let errorMessage, htmlContent == nil {
                    VStack(spacing: 12) {
                        Image(systemName: "exclamationmark.triangle")
                            .font(.system(size: 32))
                            .foregroundStyle(.orange)
                        Text(String(localized: "全局插件视图加载失败"))
                            .font(.system(size: 15, weight: .semibold))
                        Text(errorMessage)
                            .font(.system(size: 12.5))
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 28)
                        Button {
                            Task { await loadGlobalApp() }
                        } label: {
                            Text(String(localized: "重试"))
                                .font(.system(size: 13.5, weight: .semibold))
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color(uiColor: .systemBackground))
                } else if let htmlContent {
                    AgentEmbedWebView(
                        htmlContent: htmlContent,
                        isDark: colorScheme == .dark,
                        baseURL: URL(string: "about:blank"),
                        reloadKey: reloadKey,
                        embedSrc: effectiveEmbedSrc,
                        boundCascadeId: "",
                        mcpContext: mcpContext,
                        isGlobalSurface: true,
                        onTitleDetected: { title in
                            if let title, !title.isEmpty {
                                detectedTitle = title
                            }
                        }
                    )
                    .ignoresSafeArea(edges: .bottom)
                }
            }
            .navigationTitle(resolvedTitle)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        dismiss()
                    } label: {
                        Image(systemName: "xmark")
                    }
                    .tint(.primary)
                    .accessibilityLabel(String(localized: "关闭"))
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        reloadKey += 1
                        Task { await loadGlobalApp() }
                    } label: {
                        Image(systemName: "arrow.clockwise")
                    }
                    .tint(.primary)
                    .disabled(isLoading)
                    .accessibilityLabel(String(localized: "刷新"))
                }
            }
        }
        .task(id: target.id) {
            if !settings.isDemoMode {
                await loadGlobalApp()
            } else {
                isLoading = false
            }
        }
    }

    @MainActor
    private func loadGlobalApp() async {
        guard let baseURL = settings.serverURL else {
            errorMessage = String(localized: "未连接网关")
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        do {
            // 1. Per Antigravity MCP App spec, global entrypoints invoke the tool with `{}` and no cascadeId.
            var toolResultJSON = ""
            if !target.serverName.isEmpty && !target.toolName.isEmpty {
                let rawLaunch = try await APIClient.shared.launchMcpApp(
                    serverName: target.serverName,
                    toolName: target.toolName,
                    arguments: .object([:]),
                    cascadeId: "",
                    baseURL: baseURL
                )
                toolResultJSON = Self.extractCallToolResultJSON(from: rawLaunch)
            }

            // 2. Fetch the `ui://` HTML resource directly from the plugin MCP server.
            let rawResource = try await APIClient.shared.getMcpAppResource(
                uri: target.resourceUri,
                serverName: target.serverName,
                baseURL: baseURL
            )
            guard let html = Self.extractResourceHTML(from: rawResource), !html.isEmpty else {
                throw APIError.serverError(statusCode: 502, message: String(localized: "插件未返回有效的 HTML 界面"))
            }

            self.mcpContext = AgentEmbedMcpContext(
                serverName: target.serverName,
                toolName: target.toolName,
                toolInput: "{}",
                toolResult: toolResultJSON
            )
            self.htmlContent = html
            self.reloadKey += 1
        } catch {
            self.errorMessage = error.localizedDescription
        }
    }

    private static func extractCallToolResultJSON(from raw: String) -> String {
        guard let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return raw
        }
        if let inner = obj["callToolResultJson"] as? String, !inner.isEmpty {
            return inner
        }
        if let inner = obj["call_tool_result_json"] as? String, !inner.isEmpty {
            return inner
        }
        if obj["structuredContent"] != nil || obj["content"] != nil {
            return raw
        }
        return ""
    }

    private static func extractResourceHTML(from raw: String) -> String? {
        guard let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        for key in ["content", "html", "text"] {
            if let s = obj[key] as? String, !s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                return s
            }
        }
        if let contents = obj["contents"] as? [[String: Any]] {
            for item in contents {
                for key in ["text", "html", "content"] {
                    if let s = item[key] as? String, !s.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        return s
                    }
                }
            }
        }
        return nil
    }

    @ViewBuilder
    private var demoGlobalBoardView: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack(spacing: 8) {
                    Image(systemName: target.symbolName)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(.teal)
                    Text(String(localized: "已通过 global 入口独立启动（无会话上下文）"))
                        .font(.caption.weight(.medium))
                        .foregroundStyle(.secondary)
                    Spacer()
                    Text("ui://")
                        .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                        .foregroundStyle(.indigo)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(Color.indigo.opacity(0.14), in: Capsule())
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))

                VStack(alignment: .leading, spacing: 10) {
                    Text(target.title)
                        .font(.headline)
                    Text(String(localized: "演示模式预览：配对真实网关后，此处会直接加载该插件的实时交互页面。"))
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(16)
                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            }
            .padding(16)
        }
        .background(Color(uiColor: .systemGroupedBackground))
    }
}
