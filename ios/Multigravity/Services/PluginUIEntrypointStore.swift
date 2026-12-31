import Foundation
import Observation

/// Lightweight live store for Antigravity UI plugin entrypoints (`global` & `aux_pane` MCP Apps
/// plus enabled Web UI Sidecars), scoped per active gateway host so switching hosts immediately
/// reflects availability without wiping user bottom-bar bindings.
@MainActor
@Observable
public final class PluginUIEntrypointStore {
    public static let shared = PluginUIEntrypointStore()

    public private(set) var allEntrypoints: [PluginUIEntrypointItem] = []
    public private(set) var isLoading: Bool = false
    public private(set) var hasLoadedOnce: Bool = false
    public private(set) var lastLoadedScopeKey: String = ""
    public private(set) var lastLoadedAt: Date? = nil
    public private(set) var lastError: String? = nil

    private var activeTask: Task<Void, Never>? = nil

    private init() {}

    public var globalEntrypoints: [PluginUIEntrypointItem] {
        allEntrypoints.filter { $0.hasGlobal }
    }

    public var auxPaneOnlyEntrypoints: [PluginUIEntrypointItem] {
        allEntrypoints.filter { !$0.hasGlobal && $0.hasAuxPane }
    }

    private var currentScopeKey: String {
        let s = AppSettings.shared
        if s.isDemoMode { return "demo" }
        return s.serverURL?.absoluteString ?? ""
    }

    public func resetForGatewaySwitch() {
        activeTask?.cancel()
        activeTask = nil
        allEntrypoints = []
        hasLoadedOnce = false
        lastLoadedScopeKey = ""
        lastLoadedAt = nil
        lastError = nil
    }

    /// Returns whether a previously bound bottom-bar plugin target is live on the current host.
    /// Before the first network probe finishes, returns `true` so bound buttons render cleanly
    /// without false warning flashes during cold launch.
    public func isTargetAvailable(_ target: HomeBottomPluginTarget) -> Bool {
        let scope = currentScopeKey
        guard hasLoadedOnce && lastLoadedScopeKey == scope else {
            return true
        }
        return resolvedLiveEntrypoint(for: target) != nil
    }

    public func resolvedLiveEntrypoint(for target: HomeBottomPluginTarget) -> PluginUIEntrypointItem? {
        if let exact = globalEntrypoints.first(where: { $0.id == target.id }) {
            return exact
        }
        if target.kind == .sidecarWebUI, !target.sidecarId.isEmpty {
            return globalEntrypoints.first(where: { $0.isSidecarWebUI && $0.sidecarId == target.sidecarId })
        }
        if !target.serverName.isEmpty && !target.toolName.isEmpty {
            return globalEntrypoints.first(where: {
                !$0.isSidecarWebUI && $0.serverName == target.serverName && $0.toolName == target.toolName
            })
        }
        return nil
    }

    public func update(from response: CascadePluginsResponse) {
        let scope = currentScopeKey
        var combined = response.uiEntrypoints
        // Backward-compat fallback for gateways older than uiEntrypoints support:
        // synthesize global Sidecar Web UI entrypoints directly from `plugins[].webUiSidecarId`.
        var seen = Set(combined.map(\.id))
        for pl in response.plugins where pl.enabled && !pl.blockedByOrgPolicy && !pl.needsReview {
            guard let sid = pl.webUiSidecarId?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !sid.isEmpty else { continue }
            let id = "sidecar:\(sid)"
            guard seen.insert(id).inserted else { continue }
            let title = (pl.webUiLabel?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
                ? pl.webUiLabel!
                : pl.name
            combined.append(
                PluginUIEntrypointItem(
                    id: id,
                    kind: "sidecar_web_ui",
                    pluginId: pl.id,
                    pluginName: pl.name,
                    sidecarId: sid,
                    title: title,
                    description: pl.description,
                    hasGlobal: true,
                    hasAuxPane: true,
                    globalTitle: title
                )
            )
        }
        self.allEntrypoints = combined
        self.hasLoadedOnce = true
        self.lastLoadedScopeKey = scope
        self.lastLoadedAt = Date()
        self.lastError = nil
    }

    public func refreshIfNeeded(minInterval: TimeInterval = 30) async {
        let scope = currentScopeKey
        if hasLoadedOnce && lastLoadedScopeKey == scope,
           let last = lastLoadedAt,
           Date().timeIntervalSince(last) < minInterval {
            return
        }
        await forceRefresh()
    }

    public func forceRefresh() async {
        let settings = AppSettings.shared
        let scope = currentScopeKey
        if settings.isDemoMode {
            self.allEntrypoints = Self.demoEntrypoints
            self.hasLoadedOnce = true
            self.lastLoadedScopeKey = "demo"
            self.lastLoadedAt = Date()
            self.lastError = nil
            return
        }
        guard settings.isPaired, let url = settings.serverURL else { return }
        if isLoading, let activeTask {
            await activeTask.value
            return
        }
        isLoading = true
        let task = Task { @MainActor [weak self] in
            defer { self?.isLoading = false }
            do {
                let resp = try await APIClient.shared.fetchPlugins(baseURL: url)
                guard !Task.isCancelled, self?.currentScopeKey == scope else { return }
                self?.update(from: resp)
            } catch {
                guard !Task.isCancelled, self?.currentScopeKey == scope else { return }
                self?.lastError = error.localizedDescription
            }
        }
        activeTask = task
        await task.value
        activeTask = nil
    }

    public static var demoEntrypoints: [PluginUIEntrypointItem] {
        [
            PluginUIEntrypointItem(
                id: "mcp:demo_tasks:open_tasks",
                kind: "mcp_app",
                pluginId: "tasks",
                pluginName: "Tasks",
                serverName: "demo_tasks",
                toolName: "open_tasks",
                resourceUri: "ui://tasks/app.html",
                title: String(localized: "任务看板"),
                description: String(localized: "全局待办与迭代追踪面板"),
                hasGlobal: true,
                hasAuxPane: true,
                globalTitle: String(localized: "任务看板"),
                auxPaneTitle: String(localized: "任务辅助栏")
            ),
            PluginUIEntrypointItem(
                id: "mcp:demo_triage:open_triage",
                kind: "mcp_app",
                pluginId: "triage-desk",
                pluginName: "Triage Desk",
                serverName: "demo_triage",
                toolName: "open_triage",
                resourceUri: "ui://triage/board.html",
                title: String(localized: "工单分诊台"),
                description: String(localized: "独立全局工单与告警处理面板"),
                hasGlobal: true,
                hasAuxPane: false,
                globalTitle: String(localized: "工单分诊台")
            ),
            PluginUIEntrypointItem(
                id: "mcp:demo_ppt:open_confirm_ui",
                kind: "mcp_app",
                pluginId: "ppt-master-app",
                pluginName: "PPT Master",
                serverName: "demo_ppt",
                toolName: "open_confirm_ui",
                resourceUri: "ui://ppt-master/confirm.html",
                title: String(localized: "PPT 方案确认"),
                description: String(localized: "依赖当前对话上下文，请在对话辅助栏打开"),
                hasGlobal: false,
                hasAuxPane: true,
                auxPaneTitle: String(localized: "PPT 方案确认")
            )
        ]
    }
}
