import SwiftUI
import UIKit

struct AIAssistTranslationLogsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @State private var manager = AIAssistManager.shared
    @State private var selectedModule: String = ""
    @State private var onlyErrors: Bool = false

    private var sortedModules: [(String, Int)] {
        manager.translationLogsByModule.sorted { lhs, rhs in
            if lhs.value != rhs.value { return lhs.value > rhs.value }
            return lhs.key < rhs.key
        }
    }

    var body: some View {
        NavigationStack {
            List {
                if !sortedModules.isEmpty {
                    Section(header: Text(String(localized: "按触发模块筛选"))) {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 6) {
                                moduleChip(label: String(localized: "全部 (\(manager.translationLogsTotal))", locale: AppUILanguage.westernDigitLocale), module: "")
                                ForEach(sortedModules, id: \.0) { mod, cnt in
                                    moduleChip(label: "\(mod) (\(cnt))", module: mod)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                        Toggle(String(localized: "仅看失败记录"), isOn: $onlyErrors)
                            .onChange(of: onlyErrors) { _, _ in
                                reload()
                            }
                    }
                }

                Section(header: Text(String(localized: "最近记录 (\(manager.translationLogs.count))", locale: AppUILanguage.westernDigitLocale))) {
                    if manager.isLoadingTranslationLogs && manager.translationLogs.isEmpty {
                        HStack {
                            Spacer()
                            ProgressView()
                            Spacer()
                        }
                    } else if manager.translationLogs.isEmpty {
                        Text(String(localized: "暂无翻译日志记录"))
                            .foregroundColor(.secondary)
                            .font(.footnote)
                    } else {
                        ForEach(manager.translationLogs) { entry in
                            VStack(alignment: .leading, spacing: 5) {
                                HStack(spacing: 6) {
                                    Text(entry.module)
                                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                        .foregroundColor(.indigo)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 2)
                                        .background(Color.indigo.opacity(0.14), in: RoundedRectangle(cornerRadius: 5))

                                    Text(entry.client)
                                        .font(.system(size: 10.5, weight: .medium))
                                        .foregroundColor(.secondary)
                                        .padding(.horizontal, 5)
                                        .padding(.vertical, 1.5)
                                        .background(Color(uiColor: .tertiarySystemFill), in: RoundedRectangle(cornerRadius: 4))

                                    if let kind = entry.kind, !kind.isEmpty {
                                        Text(kind)
                                            .font(.system(size: 10.5))
                                            .foregroundColor(.secondary)
                                    }

                                    Spacer()

                                    Text(statusText(entry.status))
                                        .font(.system(size: 10.5, weight: .semibold))
                                        .foregroundColor(statusColor(entry.status))
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(statusColor(entry.status).opacity(0.14), in: RoundedRectangle(cornerRadius: 5))
                                }

                                let providerPart = (entry.provider ?? entry.engineMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                let rawModelPart = (entry.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                                let modelPart = providerPart.lowercased() == rawModelPart.lowercased() ? "" : rawModelPart
                                let meta = [
                                    providerPart,
                                    modelPart,
                                    entry.targetLang ?? "",
                                    "\(entry.durationMs)ms",
                                    "\(entry.translated)/\(entry.requested)" + (entry.cacheHits > 0 ? " (\(String(localized: "缓存")) \(entry.cacheHits))" : ""),
                                    shortTime(entry.timestamp)
                                ].filter { !$0.isEmpty }.joined(separator: " · ")

                                Text(meta)
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)

                                if let err = entry.error, !err.isEmpty {
                                    Text(err)
                                        .font(.system(size: 11))
                                        .foregroundColor(.red)
                                        .fixedSize(horizontal: false, vertical: true)
                                }

                                if let samples = entry.samples, !samples.isEmpty {
                                    VStack(alignment: .leading, spacing: 3) {
                                        ForEach(Array(samples.enumerated()), id: \.offset) { _, s in
                                            Group {
                                                if let tr = s.translated, !tr.isEmpty {
                                                    Text("\(s.source) → \(tr)")
                                                } else {
                                                    Text(s.source)
                                                }
                                            }
                                            .font(.system(size: 11))
                                            .foregroundColor(.primary.opacity(0.85))
                                            .lineLimit(3)
                                        }
                                    }
                                    .padding(.top, 2)
                                }
                            }
                            .padding(.vertical, 3)
                        }
                    }
                }
            }
            .navigationTitle(String(localized: "翻译日志"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "关闭")) { dismiss() }
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    Button {
                        reload()
                    } label: {
                        Image(systemName: "arrow.clockwise")
                    }
                    Button(role: .destructive) {
                        Task {
                            await manager.clearTranslationLogs()
                        }
                    } label: {
                        Image(systemName: "trash")
                    }
                }
            }
            .task {
                reload()
            }
        }
    }

    private func moduleChip(label: String, module: String) -> some View {
        Button {
            selectedModule = module
            reload()
        } label: {
            Text(label)
                .font(.system(size: 11.5, weight: selectedModule == module ? .semibold : .regular, design: .monospaced))
                .foregroundColor(selectedModule == module ? .indigo : .secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    Capsule().fill(selectedModule == module ? Color.indigo.opacity(0.15) : Color(uiColor: .tertiarySystemFill))
                )
        }
        .buttonStyle(.plain)
    }

    private func reload() {
        Task {
            await manager.fetchTranslationLogs(
                limit: 80,
                module: selectedModule,
                status: onlyErrors ? "error" : ""
            )
        }
    }

    private func statusText(_ st: String) -> String {
        switch st {
        case "ok": return String(localized: "成功")
        case "fallback_ok": return String(localized: "兜底成功")
        case "cache_hit": return String(localized: "命中缓存")
        case "skipped": return String(localized: "已跳过")
        case "error": return String(localized: "失败")
        default: return st
        }
    }

    private func statusColor(_ st: String) -> Color {
        switch st {
        case "ok", "fallback_ok": return .green
        case "cache_hit": return .blue
        case "skipped": return .orange
        case "error": return .red
        default: return .secondary
        }
    }

    private static let isoParser: ISO8601DateFormatter = {
        let fmt = ISO8601DateFormatter()
        return fmt
    }()

    private static let clockFormatter: DateFormatter = {
        let out = DateFormatter()
        out.locale = Locale(identifier: "en_US_POSIX")
        out.dateFormat = "HH:mm:ss"
        return out
    }()

    private func shortTime(_ iso: String) -> String {
        if let d = Self.isoParser.date(from: iso) {
            return Self.clockFormatter.string(from: d)
        }
        return iso
    }
}

struct RehydrateScopeSettingsView: View {
    @State private var manager = AIAssistManager.shared
    @State private var settings = AppSettings.shared
    @State private var projects: [ProjectItem] = []
    @State private var isLoading: Bool = false
    @State private var loadError: String?

    private var currentScope: String { manager.prefs.normalizedRehydrateScope }
    private var selectedPaths: [String] { manager.prefs.rehydrateScopePaths }

    private var orphanSelectedPaths: [String] {
        let known = Set(projects.map(\.path))
        return selectedPaths.filter { !known.contains($0) }
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "生效范围")),
                footer: Text(String(localized: "过滤规则仅保存在当前主机网关配置中，不会向代码仓库写入 .agents/hooks.json，也不会跨主机广播；Git Worktree 会自动归并匹配其主仓库。"))
            ) {
                Picker(String(localized: "过滤模式"), selection: Binding(
                    get: { currentScope },
                    set: { newScope in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await manager.setPostCompactRehydrateScope(newScope, paths: selectedPaths) }
                    }
                )) {
                    Text(String(localized: "全部项目")).tag("all")
                    Text(String(localized: "仅选中项目")).tag("include")
                    Text(String(localized: "排除选中项目")).tag("exclude")
                }
                .pickerStyle(.inline)
                .labelsHidden()
            }

            if let syncErr = manager.syncError, !syncErr.isEmpty {
                Section {
                    Label(syncErr, systemImage: "exclamationmark.triangle")
                        .font(.caption)
                        .foregroundColor(.red)
                }
            }

            if currentScope != "all" {
                Section(
                    header: Text(currentScope == "include" ? String(localized: "允许自动回灌的项目") : String(localized: "跳过自动回灌的项目")),
                    footer: Text(currentScope == "include"
                        ? String(localized: "未勾选任何项目时将暂停所有会话的压缩回灌。")
                        : String(localized: "未勾选任何项目时对所有本地项目生效。"))
                ) {
                    if isLoading && projects.isEmpty {
                        HStack(spacing: 8) {
                            ProgressView()
                            Text(String(localized: "正在加载项目列表…"))
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                        }
                    }

                    if let loadError, !isLoading {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(String(localized: "加载项目列表失败"))
                                .font(.subheadline.weight(.medium))
                                .foregroundColor(.primary)
                            Text(loadError)
                                .font(.caption)
                                .foregroundColor(.secondary)
                            Button(String(localized: "重试加载")) {
                                Task { await loadProjects() }
                            }
                            .font(.caption.weight(.medium))
                        }
                    }

                    if !isLoading && loadError == nil && projects.isEmpty && orphanSelectedPaths.isEmpty {
                        Text(String(localized: "暂无本地工作区项目"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    } else {
                        ForEach(projects) { item in
                            projectToggleRow(title: item.displayName, path: item.path)
                        }
                        ForEach(orphanSelectedPaths, id: \.self) { path in
                            projectToggleRow(title: Self.orphanDisplayTitle(for: path), path: path)
                        }
                    }
                }
            }
        }
        .navigationTitle(String(localized: "回灌生效范围"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadProjects() }
    }

    private static func isRemoteHubProject(_ item: ProjectItem) -> Bool {
        if let rawId = item.rawId, rawId.hasPrefix("mgy-node:") {
            return true
        }
        if !item.uri.isEmpty,
           let comps = URLComponents(string: item.uri),
           comps.queryItems?.contains(where: { $0.name == "mgy_node" && !($0.value ?? "").isEmpty }) == true {
            return true
        }
        return item.uri.contains("?mgy_node=") || item.uri.contains("&mgy_node=")
    }

    private static func orphanDisplayTitle(for path: String) -> String {
        let trimmed = path.trimmingCharacters(in: CharacterSet(charactersIn: "/\\"))
        if let last = trimmed.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last, !last.isEmpty {
            return String(last)
        }
        return path
    }

    @ViewBuilder
    private func projectToggleRow(title: String, path: String) -> some View {
        let isSelected = selectedPaths.contains(path)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            var next = selectedPaths
            if let idx = next.firstIndex(of: path) {
                next.remove(at: idx)
            } else {
                next.append(path)
            }
            Task { await manager.setPostCompactRehydrateScope(currentScope, paths: next) }
        } label: {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    Text(path)
                        .font(.caption2.monospaced())
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Spacer(minLength: 8)
                Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                    .foregroundColor(isSelected ? .accentColor : .secondary.opacity(0.5))
                    .imageScale(.medium)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func loadProjects() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            let fetched = try await APIClient.shared.fetchProjects(baseURL: baseURL)
            var seen = Set<String>()
            projects = fetched.filter { item in
                !item.isCloud
                    && !item.isVirtual
                    && !item.isPureChat
                    && !Self.isRemoteHubProject(item)
                    && !item.path.isEmpty
                    && seen.insert(item.path).inserted
            }
        } catch {
            loadError = error.localizedDescription
        }
    }
}

struct HookHandlerSummaryDTO: Codable, Hashable {
    let event: String
    let matcher: String?
    let type: String
    let commandPreview: String
    let timeoutSec: Int?
}

struct HooksGatewayErrorDTO: Decodable {
    let error: String?
}

struct HookEntrySummaryDTO: Codable, Identifiable, Hashable {
    var id: String { "\(scope)|\(sourceDir ?? "")|\(name)" }
    let name: String
    let scope: String
    let sourceDir: String?
    let pluginName: String?
    let filePath: String
    let enabled: Bool
    let managed: Bool?
    let readOnly: Bool?
    let failMode: String?
    let events: [String]
    let handlers: [HookHandlerSummaryDTO]

    enum CodingKeys: String, CodingKey {
        case name, scope, sourceDir, pluginName, filePath, enabled, managed, readOnly, failMode, events, handlers
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decode(String.self, forKey: .name)
        scope = try c.decode(String.self, forKey: .scope)
        sourceDir = try c.decodeIfPresent(String.self, forKey: .sourceDir)
        pluginName = try c.decodeIfPresent(String.self, forKey: .pluginName)
        filePath = try c.decodeIfPresent(String.self, forKey: .filePath) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? true
        managed = try c.decodeIfPresent(Bool.self, forKey: .managed)
        readOnly = try c.decodeIfPresent(Bool.self, forKey: .readOnly)
        failMode = try c.decodeIfPresent(String.self, forKey: .failMode)
        events = try c.decodeIfPresent([String].self, forKey: .events) ?? []
        handlers = try c.decodeIfPresent([HookHandlerSummaryDTO].self, forKey: .handlers) ?? []
    }
}

struct HookWarningDTO: Codable, Identifiable, Hashable {
    var id: String { "\(scope)|\(sourceDir ?? "")|\(code)|\(filePath)" }
    let scope: String
    let sourceDir: String?
    let filePath: String
    let code: String
    let message: String
}

struct HooksListResponseDTO: Codable {
    let globalPath: String?
    let workspacePath: String?
    let hooks: [HookEntrySummaryDTO]
    let warnings: [HookWarningDTO]?

    enum CodingKeys: String, CodingKey {
        case globalPath, workspacePath, hooks, warnings
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        globalPath = try c.decodeIfPresent(String.self, forKey: .globalPath)
        workspacePath = try c.decodeIfPresent(String.self, forKey: .workspacePath)
        hooks = try c.decodeIfPresent([HookEntrySummaryDTO].self, forKey: .hooks) ?? []
        warnings = try c.decodeIfPresent([HookWarningDTO].self, forKey: .warnings)
    }
}

struct LifecycleHooksViewerView: View {
    @State private var settings = AppSettings.shared
    @State private var projects: [ProjectItem] = []
    @State private var selectedProjectId: String = ""
    @State private var hooks: [HookEntrySummaryDTO] = []
    @State private var warnings: [HookWarningDTO] = []
    @State private var globalPath: String = "~/.gemini/config/hooks.json"
    @State private var expandedIds: Set<String> = []
    @State private var togglingIds: Set<String> = []
    @State private var isLoading: Bool = false
    @State private var errorMessage: String?
    @State private var fetchSeq: Int = 0

    private var selectedProject: ProjectItem? {
        guard !selectedProjectId.isEmpty else { return nil }
        return projects.first(where: { $0.id == selectedProjectId })
    }

    private var globalHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "global" } }
    private var workspaceHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "workspace" } }
    private var pluginHooks: [HookEntrySummaryDTO] { hooks.filter { $0.scope == "plugin" } }

    var body: some View {
        Form {
            Section(
                footer: Text(String(localized: "检查全局、工作区及 Agent Plugins 1.1.0 插件内置 hooks.json（插件钩子仅只读）。自 Antigravity 2.39 起，用户与工作区 PreToolUse 钩子异常默认放行（Fail-Open），凭据参数已自动脱敏。"))
            ) {
                Picker(String(localized: "工作区筛选"), selection: $selectedProjectId) {
                    Text(String(localized: "仅全局")).tag("")
                    ForEach(projects) { item in
                        Text(item.displayName).tag(item.id)
                    }
                }
                .onChange(of: selectedProjectId) { _, _ in
                    Task { await fetchHooks() }
                }
            }

            if let errorMessage {
                Section {
                    Text(errorMessage)
                        .font(.caption)
                        .foregroundColor(.orange)
                }
            }

            if !warnings.isEmpty {
                Section(header: Text(String(localized: "扫描告警"))) {
                    ForEach(warnings) { warn in
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.caption2)
                                    .foregroundColor(.orange)
                                Text(warn.sourceDir?.isEmpty == false ? "\(warn.scope) (\(warn.sourceDir!))" : warn.scope)
                                    .font(.caption.weight(.semibold))
                                Text(warn.code)
                                    .font(.caption2.monospaced())
                                    .foregroundColor(.secondary)
                            }
                            Text(warn.message)
                                .font(.caption2)
                                .foregroundColor(.secondary)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }

            Section(
                header: Text(String(localized: "全局 Hooks")),
                footer: Text(globalPath).font(.caption2.monospaced())
            ) {
                if isLoading && hooks.isEmpty {
                    HStack(spacing: 8) {
                        ProgressView()
                        Text(String(localized: "正在加载 Hooks…"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                } else if globalHooks.isEmpty {
                    Text(String(localized: "未配置全局 Hook"))
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                } else {
                    ForEach(globalHooks) { hook in
                        hookRow(hook)
                    }
                }
            }

            if selectedProject != nil {
                Section(header: Text(String(localized: "项目 Hooks"))) {
                    if workspaceHooks.isEmpty {
                        Text(String(localized: "当前项目未发现 .agents/hooks.json"))
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    } else {
                        ForEach(workspaceHooks) { hook in
                            hookRow(hook)
                        }
                    }
                }
            }

            if !pluginHooks.isEmpty {
                Section(header: Text(String(localized: "插件 Hooks (只读)"))) {
                    ForEach(pluginHooks) { hook in
                        hookRow(hook)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "生命周期 Hooks"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Task {
                        if projects.isEmpty {
                            await loadProjects()
                        }
                        await fetchHooks()
                    }
                } label: {
                    Image(systemName: "arrow.clockwise")
                }
                .disabled(isLoading)
            }
        }
        .task {
            await loadProjects()
            await fetchHooks()
        }
    }

    @ViewBuilder
    private func hookRow(_ hook: HookEntrySummaryDTO) -> some View {
        let isExpanded = expandedIds.contains(hook.id)
        let isBusy = togglingIds.contains(hook.id)
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        if isExpanded { expandedIds.remove(hook.id) } else { expandedIds.insert(hook.id) }
                    }
                } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Text(hook.name)
                                .font(.subheadline.weight(.semibold))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .layoutPriority(1)
                            if hook.managed == true {
                                Text("MGY")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.indigo)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                            }
                            if hook.readOnly == true || hook.scope == "plugin" {
                                Text(hook.pluginName?.isEmpty == false ? "\(String(localized: "插件")): \(hook.pluginName!)" : String(localized: "只读"))
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.indigo)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                            }
                            if hook.failMode == "fail_open" {
                                Text("Fail-Open")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.teal)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Capsule().fill(Color.teal.opacity(0.14)))
                            }
                            if let src = hook.sourceDir, !src.isEmpty, hook.scope != "plugin" {
                                Text(src)
                                    .font(.caption2.monospaced())
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }
                        if !hook.events.isEmpty {
                            Text(hook.events.joined(separator: " · "))
                                .font(.caption2)
                                .foregroundColor(.teal)
                                .lineLimit(2)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if hook.readOnly == true || hook.scope == "plugin" {
                    Text(hook.enabled ? String(localized: "已启用") : String(localized: "已停用"))
                        .font(.caption)
                        .foregroundColor(.secondary)
                } else {
                    Toggle("", isOn: Binding(
                        get: { hook.enabled },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await toggleHook(hook, enabled: newVal) }
                        }
                    ))
                    .labelsHidden()
                    .disabled(isBusy)
                }
            }

            if isExpanded {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(Array(hook.handlers.enumerated()), id: \.offset) { _, h in
                        VStack(alignment: .leading, spacing: 2) {
                            HStack(spacing: 6) {
                                Text(h.event)
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.blue)
                                if let matcher = h.matcher, !matcher.isEmpty {
                                    Text(verbatim: "matcher: \(matcher)")
                                        .font(.caption2.monospaced())
                                        .foregroundColor(.secondary)
                                }
                                if let timeout = h.timeoutSec, timeout > 0 {
                                    Text("\(timeout)s")
                                        .font(.caption2.monospaced())
                                        .foregroundColor(.secondary)
                                }
                            }
                            Text(h.commandPreview.isEmpty ? "—" : h.commandPreview)
                                .font(.caption2.monospaced())
                                .foregroundColor(.secondary)
                                .textSelection(.enabled)
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.08)))
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private static func serverErrorMessage(from data: Data, statusCode: Int, unsupportedFallback: String?, genericFallback: String?) -> String {
        if let unsupportedFallback, statusCode == 404 || statusCode == 405 || statusCode == 501 {
            return unsupportedFallback
        }
        if let decoded = try? JSONDecoder().decode(HooksGatewayErrorDTO.self, from: data),
           let msg = decoded.error?.trimmingCharacters(in: .whitespacesAndNewlines),
           !msg.isEmpty {
            return msg
        }
        return genericFallback ?? "HTTP \(statusCode)"
    }

    private func loadProjects() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        if let fetched = try? await APIClient.shared.fetchProjects(baseURL: baseURL) {
            var seen = Set<String>()
            projects = fetched.filter { !$0.isCloud && !$0.isVirtual && !$0.isPureChat && !$0.path.isEmpty && seen.insert($0.id).inserted }
        }
    }

    private func fetchHooks() async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        fetchSeq += 1
        let seq = fetchSeq
        isLoading = true
        errorMessage = nil
        defer {
            if seq == fetchSeq {
                isLoading = false
            }
        }
        var comps = URLComponents(url: baseURL.appendingPathComponent("gateway/hooks"), resolvingAgainstBaseURL: false)
        if let proj = selectedProject {
            var items = [URLQueryItem(name: "workspacePath", value: proj.path)]
            if !proj.uri.isEmpty {
                items.append(URLQueryItem(name: "workspaceUri", value: proj.uri))
            }
            if let rawId = proj.rawId, !rawId.isEmpty {
                items.append(URLQueryItem(name: "projectId", value: rawId))
            }
            comps?.queryItems = items
        }
        guard let url = comps?.url else { return }
        var req = URLRequest(url: url)
        req.httpMethod = "GET"
        req.timeoutInterval = 10
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            guard seq == fetchSeq else { return }
            guard let http = resp as? HTTPURLResponse else {
                errorMessage = String(localized: "网关暂不支持 Hooks 查看接口")
                return
            }
            guard (200...299).contains(http.statusCode) else {
                errorMessage = Self.serverErrorMessage(
                    from: data,
                    statusCode: http.statusCode,
                    unsupportedFallback: String(localized: "网关暂不支持 Hooks 查看接口"),
                    genericFallback: nil
                )
                return
            }
            let decoded = try JSONDecoder().decode(HooksListResponseDTO.self, from: data)
            if let gp = decoded.globalPath, !gp.isEmpty { globalPath = gp }
            hooks = decoded.hooks
            warnings = decoded.warnings ?? []
        } catch {
            guard seq == fetchSeq else { return }
            errorMessage = error.localizedDescription
        }
    }

    private func toggleHook(_ hook: HookEntrySummaryDTO, enabled: Bool) async {
        guard let baseURL = settings.serverURL, !settings.isDemoMode else { return }
        togglingIds.insert(hook.id)
        errorMessage = nil
        defer { togglingIds.remove(hook.id) }
        let reqProjectId = selectedProjectId
        let reqSeq = fetchSeq
        var req = URLRequest(url: baseURL.appendingPathComponent("gateway/hooks/toggle"))
        req.httpMethod = "POST"
        req.timeoutInterval = 10
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        var payload: [String: Any] = [
            "scope": hook.scope,
            "name": hook.name,
            "enabled": enabled,
        ]
        if let proj = selectedProject {
            payload["workspacePath"] = proj.path
            if !proj.uri.isEmpty { payload["workspaceUri"] = proj.uri }
            if let rawId = proj.rawId, !rawId.isEmpty { payload["projectId"] = rawId }
        }
        if let src = hook.sourceDir, !src.isEmpty { payload["sourceDir"] = src }
        req.httpBody = try? JSONSerialization.data(withJSONObject: payload)
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            guard let http = resp as? HTTPURLResponse else {
                if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                    errorMessage = String(localized: "切换 Hook 状态失败")
                }
                return
            }
            guard (200...299).contains(http.statusCode) else {
                if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                    errorMessage = Self.serverErrorMessage(
                        from: data,
                        statusCode: http.statusCode,
                        unsupportedFallback: nil,
                        genericFallback: String(localized: "切换 Hook 状态失败")
                    )
                }
                return
            }
            let decoded = try JSONDecoder().decode(HooksListResponseDTO.self, from: data)
            if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                if let gp = decoded.globalPath, !gp.isEmpty { globalPath = gp }
                hooks = decoded.hooks
                warnings = decoded.warnings ?? []
            }
            if hook.scope == "global" && hook.name == "mgy-post-compact-rehydrate" {
                await AIAssistManager.shared.fetchStatus()
            }
        } catch {
            if selectedProjectId == reqProjectId && fetchSeq == reqSeq {
                errorMessage = error.localizedDescription
            }
        }
    }
}
