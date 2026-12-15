import SwiftUI

public struct McpSkillsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @State private var settings = AppSettings.shared
    
    @State private var selectedTab: Tab = .mcp
    @State private var searchText: String = ""
    @State private var isLoading: Bool = false
    @State private var errorMessage: String? = nil
    
    @State private var mcpServers: [McpServerState] = []
    @State private var skills: [SkillInfo] = []
    @State private var plugins: [CascadePluginItem] = []
    @State private var pluginUpdates: [PluginUpdateItem] = []
    @State private var pluginProviders: [PluginAuthProviderItem] = []
    @State private var pluginPermissionGrants: [PluginPermissionGrantItem] = []
    @State private var revokingGrantIds: Set<String> = []
    @State private var upgradingPluginIds: Set<String> = []
    @State private var dismissingUpdateIds: Set<String> = []
    @State private var automations: [AutomationSidecarItem] = []
    @State private var automationEvents: [AutomationEventItem] = []
    @State private var backgroundTasks: [GlobalBackgroundTaskItem] = []
    
    @State private var expandedServerNames: Set<String> = []
    @State private var expandedErrorServerNames: Set<String> = []
    @State private var expandedToolIds: Set<String> = []
    @State private var viewingSkill: SkillInfo? = nil
    @State private var installingPluginIds: Set<String> = []
    @State private var managingAutomationNames: Set<String> = []
    
    @State private var expandedLogTaskIds: Set<String> = []
    @State private var taskLogs: [String: String] = [:]
    @State private var loadingLogTaskIds: Set<String> = []
    @State private var stoppingTaskIds: Set<String> = []
    @State private var copiedTaskId: String? = nil

    // Phase 3 State (MCP toggle, Agent Memories CRUD, Automation CRUD)
    @State private var togglingMcpNames: Set<String> = []
    @State private var memories: [MemoryRuleItem] = []
    @State private var showMemoryEditor: Bool = false
    @State private var editingMemory: MemoryRuleItem? = nil
    @State private var pendingDeleteMemory: MemoryRuleItem? = nil
    @State private var memScope: String = "memory"
    @State private var memTitle: String = ""
    @State private var memContent: String = ""
    @State private var isSavingMemory: Bool = false
    @State private var showCreateAutomation: Bool = false
    @State private var pendingDeleteAutomation: AutomationSidecarItem? = nil
    private struct AutomationNavSelection: Hashable {
        let sidecarId: String
        let openPromptEditor: Bool
    }
    @State private var selectedAutomation: AutomationNavSelection? = nil
    @State private var showStopAllTasksConfirm: Bool = false
    @State private var pendingStopTask: GlobalBackgroundTaskItem? = nil
    @State private var actionErrorMessage: String? = nil
    @State private var noticeToastMessage: String? = nil
    @State private var noticeToastSeq: Int = 0

    // Phase 4 State (Marketplace search, Plugin uninstall, Plugin/MCP OAuth)
    private struct OAuthSheetContext: Identifiable {
        let id = UUID()
        let title: String
        let authUrl: String
        let isLoopbackCallback: Bool
        let mcpServerName: String?
    }
    @State private var marketplaceItems: [MarketplaceItem] = []
    @State private var isLoadingMarketplace: Bool = false
    @State private var hasLoadedMarketplace: Bool = false
    @State private var marketplaceDisabledReason: String? = nil
    @State private var pendingDeletePlugin: CascadePluginItem? = nil
    @State private var deletingPluginIds: Set<String> = []
    @State private var oauthSheetContext: OAuthSheetContext? = nil
    @State private var busyAuthKeys: Set<String> = []
    
    private let currentConversationId: String?
    private let hasActiveSwarm: Bool
    private let onSelectConversation: ((String) -> Void)?
    private let onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)?
    private let onOpenSwarm: (() -> Void)?
    
    public enum Tab: String, CaseIterable, Identifiable {
        case mcp = "MCP"
        case skills = "技能"
        case plugins = "插件"
        case automations = "定时"
        case tasks = "任务"
        public var id: String { rawValue }
    }
    
    public init(
        initialTab: Tab = .mcp,
        currentConversationId: String? = nil,
        hasActiveSwarm: Bool = false,
        onSelectConversation: ((String) -> Void)? = nil,
        onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)? = nil,
        onOpenSwarm: (() -> Void)? = nil
    ) {
        self._selectedTab = State(initialValue: initialTab)
        self._mcpServers = State(initialValue: CacheManager.shared.loadMcpServers())
        self._skills = State(initialValue: CacheManager.shared.loadSkills())
        self.currentConversationId = currentConversationId
        self.hasActiveSwarm = hasActiveSwarm
        self.onSelectConversation = onSelectConversation
        self.onTasksChanged = onTasksChanged
        self.onOpenSwarm = onOpenSwarm
    }
    
    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                // Segmented control
                Picker("类别", selection: $selectedTab) {
                    Text("MCP").tag(Tab.mcp)
                    Text("技能").tag(Tab.skills)
                    Text("插件").tag(Tab.plugins)
                    Text("定时").tag(Tab.automations)
                    Text("任务").tag(Tab.tasks)
                }
                .pickerStyle(.segmented)
                .onChange(of: selectedTab) { _, newTab in
                    if newTab == .plugins && !hasLoadedMarketplace && !isLoadingMarketplace {
                        Task { await loadMarketplace(query: searchText) }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 10)
                .padding(.bottom, 8)
                
                // Content
                if isLoading && mcpServers.isEmpty && skills.isEmpty && backgroundTasks.isEmpty {
                    Spacer()
                    ProgressView("正在检测已连接服务与后台任务...")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                    Spacer()
                } else if let error = errorMessage, mcpServers.isEmpty && skills.isEmpty && plugins.isEmpty && automations.isEmpty && backgroundTasks.isEmpty {
                    errorStateView(error)
                } else {
                    List {
                        switch selectedTab {
                        case .mcp:
                            mcpServersSection
                        case .skills:
                            skillsSection
                        case .plugins:
                            pluginsSection
                        case .automations:
                            automationsSection
                        case .tasks:
                            backgroundTasksSection
                        }
                    }
                    .listStyle(.insetGrouped)
                    .searchable(text: $searchText, prompt: searchPrompt)
                    .refreshable {
                        if selectedTab == .mcp, !settings.isDemoMode, let url = settings.gatewayURL {
                            try? await APIClient.shared.refreshMcpServers(baseURL: url)
                        }
                        await loadData()
                    }
                }
            }
            .navigationTitle("工具与任务看板")
            .navigationBarTitleDisplayMode(.inline)
            .presentationDragIndicator(.visible)
            .navigationDestination(item: $selectedAutomation) { nav in
                if let sidecar = automations.first(where: { $0.id == nav.sidecarId }) {
                    AutomationDetailView(
                        sidecar: sidecar,
                        allEvents: automationEvents,
                        initialEditPrompt: nav.openPromptEditor,
                        onRefresh: {
                            await refreshAutomations()
                        },
                        onDeleted: {
                            selectedAutomation = nil
                        },
                        onSelectConversation: { cid in
                            dismiss()
                            onSelectConversation?(cid)
                        }
                    )
                } else {
                    Text("任务不存在或已删除")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
            }
            .sheet(item: $viewingSkill) { skill in
                skillDetailSheet(skill)
            }
            .sheet(isPresented: $showMemoryEditor) {
                memoryEditorSheet
            }
            .sheet(isPresented: $showCreateAutomation) {
                CreateAutomationSheet(
                    existingIds: Set(automations.map(\.id)),
                    onCreated: {
                        await refreshAutomations()
                    }
                )
            }
            .sheet(item: $oauthSheetContext) { ctx in
                OAuthHybridSheet(
                    title: ctx.title,
                    authUrl: ctx.authUrl,
                    isLoopbackCallback: ctx.isLoopbackCallback,
                    mcpServerName: ctx.mcpServerName,
                    onCompleted: {
                        PluginCardCatalogCache.shared.invalidate()
                        Task { await loadData() }
                    }
                )
            }
            .confirmationDialog(
                "确认卸载插件？",
                isPresented: Binding(
                    get: { pendingDeletePlugin != nil },
                    set: { if !$0 { pendingDeletePlugin = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingDeletePlugin
            ) { plugin in
                Button("卸载", role: .destructive) {
                    uninstallPlugin(plugin)
                    pendingDeletePlugin = nil
                }
                Button("取消", role: .cancel) {
                    pendingDeletePlugin = nil
                }
            } message: { plugin in
                Text("将从电脑端移除插件「\(plugin.name)」。")
            }
            .alert(
                "确认删除记忆条目？",
                isPresented: Binding(
                    get: { pendingDeleteMemory != nil },
                    set: { if !$0 { pendingDeleteMemory = nil } }
                ),
                presenting: pendingDeleteMemory
            ) { item in
                Button("取消", role: .cancel) {
                    pendingDeleteMemory = nil
                }
                Button("删除", role: .destructive) {
                    deleteMemoryItem(item)
                    pendingDeleteMemory = nil
                }
            } message: { item in
                Text("确定要删除「\(item.title)」吗？这会同时删除电脑端对应的规则或记忆文件。")
            }
            .confirmationDialog(
                "确认删除定时任务？",
                isPresented: Binding(
                    get: { pendingDeleteAutomation != nil },
                    set: { if !$0 { pendingDeleteAutomation = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingDeleteAutomation
            ) { item in
                Button("删除", role: .destructive) {
                    deleteAutomationItem(item)
                    pendingDeleteAutomation = nil
                }
                Button("取消", role: .cancel) {
                    pendingDeleteAutomation = nil
                }
            } message: { item in
                Text("确定要删除定时任务「\(item.name)」吗？删除后将停止调度并移除该任务配置。")
            }
            .confirmationDialog(
                "停止全部后台任务？",
                isPresented: $showStopAllTasksConfirm,
                titleVisibility: .visible
            ) {
                Button("全部停止", role: .destructive) {
                    let list = filteredBackgroundTasks
                    Task { await stopAllBackgroundTasks(list) }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("将终止当前列表中所有会话的运行命令与常驻守护进程，未保存的运行状态可能会中断。")
            }
            .confirmationDialog(
                pendingStopTask?.isDaemon == true ? String(localized: "停止常驻服务？") : String(localized: "停止后台任务？"),
                isPresented: Binding(
                    get: { pendingStopTask != nil },
                    set: { if !$0 { pendingStopTask = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingStopTask
            ) { task in
                Button(task.isDaemon ? String(localized: "停止服务") : String(localized: "确认停止"), role: .destructive) {
                    Task { await stopSingleTask(task) }
                    pendingStopTask = nil
                }
                Button("取消", role: .cancel) {
                    pendingStopTask = nil
                }
            } message: { task in
                if task.isDaemon {
                    Text("「\(task.displayTitle)」为常驻守护任务，终止后对应本地服务或监听端口将下线。")
                } else {
                    Text("确定要终止「\(task.displayTitle)」吗？")
                }
            }
            .alert("操作失败", isPresented: Binding(
                get: { actionErrorMessage != nil },
                set: { if !$0 { actionErrorMessage = nil } }
            )) {
                Button("确定", role: .cancel) { actionErrorMessage = nil }
            } message: {
                Text(actionErrorMessage ?? "")
            }
            .task {
                await loadData()
            }
        }
        .overlay(alignment: .center) {
            if let msg = noticeToastMessage {
                HStack(spacing: 8) {
                    Image(systemName: "info.circle.fill")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.orange)
                    Text(msg)
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(.ultraThinMaterial)
                .clipShape(Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.1), lineWidth: 0.7)
                )
                .shadow(color: Color.black.opacity(0.18), radius: 14, x: 0, y: 6)
                .padding(.horizontal, 24)
                .allowsHitTesting(false)
                .transition(.scale(scale: 0.88).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.3, dampingFraction: 0.82), value: noticeToastMessage)
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
    }
    
    private var searchPrompt: String {
        switch selectedTab {
        case .mcp: return String(localized: "搜索 MCP 服务或工具名称")
        case .skills: return String(localized: "搜索技能名称或描述")
        case .plugins: return String(localized: "搜索插件名称或描述")
        case .automations: return String(localized: "搜索定时任务或表达式")
        case .tasks: return String(localized: "搜索命令、会话标题或工作区")
        }
    }
    
    // MARK: - MCP Servers Section
    
    private var filteredMcpServers: [McpServerState] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return mcpServers }
        return mcpServers.filter { server in
            server.spec.serverName.lowercased().contains(q) ||
            (server.spec.pluginName?.lowercased().contains(q) == true) ||
            (server.spec.serverUrl?.lowercased().contains(q) == true) ||
            (server.primaryErrorText?.lowercased().contains(q) == true) ||
            (server.serverInfo?.name?.lowercased().contains(q) == true) ||
            (server.instructions?.lowercased().contains(q) == true) ||
            (server.tools?.contains { tool in
                tool.name.lowercased().contains(q) || (tool.description?.lowercased().contains(q) == true)
            } == true)
        }
    }

    private func mcpBadgeColor(for kind: McpServerState.HealthKind) -> Color {
        switch kind {
        case .ready: return .green
        case .pending: return .indigo
        case .needsAuth, .error: return .orange
        case .disabled, .disabledByAdmin: return .secondary
        }
    }

    @ViewBuilder
    private var mcpServersSection: some View {
        if filteredMcpServers.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("未找到匹配的 MCP 服务或工具")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            ForEach(filteredMcpServers) { server in
                let badgeColor = mcpBadgeColor(for: server.healthKind)
                let isErrExpanded = expandedErrorServerNames.contains(server.spec.serverName)
                Section {
                    // Server summary row
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            Text(server.spec.serverName)
                                .font(.system(size: 16, weight: .bold))
                                .foregroundColor(.primary)
                                .lineLimit(2)
                                .fixedSize(horizontal: false, vertical: true)
                            
                            if let ver = server.serverInfo?.version, !ver.isEmpty {
                                Text("v\(ver)")
                                    .font(.system(size: 11, design: .monospaced))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(Color(.secondarySystemBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 4))
                                    .foregroundColor(.secondary)
                            }
                            
                            Spacer(minLength: 4)
                            
                            HStack(spacing: 4) {
                                Circle()
                                    .fill(badgeColor)
                                    .frame(width: 7, height: 7)
                                Text(server.statusTitle)
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                                    .foregroundColor(badgeColor)
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .layoutPriority(1)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 3)
                            .background(badgeColor.opacity(0.12))
                            .clipShape(Capsule())

                            if server.canToggle {
                                Toggle("", isOn: Binding(
                                    get: { !server.isDisabled },
                                    set: { nextEnabled in
                                        toggleMcp(server.spec.serverName, enabled: nextEnabled)
                                    }
                                ))
                                .labelsHidden()
                                .scaleEffect(0.85)
                                .disabled(togglingMcpNames.contains(server.spec.serverName))
                            }
                        }
                        
                        if let instructions = server.instructions, !instructions.isEmpty {
                            Text(instructions)
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }

                        if let plugin = server.spec.pluginName?.trimmingCharacters(in: .whitespacesAndNewlines), !plugin.isEmpty {
                            let endpointSuffix = server.spec.displayEndpoint.map { " · \($0)" } ?? ""
                            Text("\(String(localized: "插件")) · \(plugin)\(endpointSuffix)")
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(Color(.tertiaryLabel))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        } else if let endpoint = server.spec.displayEndpoint, !endpoint.isEmpty {
                            Text(endpoint)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(Color(.tertiaryLabel))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }

                        if let tools = server.tools, !tools.isEmpty,
                           !server.isDisabled, !server.isDisabledByAdmin,
                           let err = server.primaryErrorText, !err.isEmpty {
                            Text(err)
                                .font(.system(size: 12))
                                .foregroundColor(.orange)
                                .lineLimit(isErrExpanded ? nil : 2)
                                .onTapGesture {
                                    if isErrExpanded {
                                        expandedErrorServerNames.remove(server.spec.serverName)
                                    } else {
                                        expandedErrorServerNames.insert(server.spec.serverName)
                                    }
                                }
                        }
                    }
                    .padding(.vertical, 4)
                    .contextMenu {
                        if server.needsPluginSignIn == true || server.spec.isPluginManaged {
                            Button {
                                selectedTab = .plugins
                            } label: {
                                Label(server.needsPluginSignIn == true ? String(localized: "前往插件登录") : String(localized: "前往插件管理"), systemImage: "puzzlepiece.extension")
                            }
                        }
                        Button {
                            startMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("OAuth 授权 / 重连", systemImage: "key.fill")
                        }
                        Button(role: .destructive) {
                            disconnectMcpOAuthFlow(serverName: server.spec.serverName)
                        } label: {
                            Label("断开 OAuth", systemImage: "xmark.shield")
                        }
                    }
                    
                    // Tools list or status / diagnostic row
                    if let tools = server.tools, !tools.isEmpty {
                        DisclosureGroup(
                            isExpanded: Binding(
                                get: { expandedServerNames.contains(server.spec.serverName) || !searchText.isEmpty },
                                set: { expanded in
                                    if expanded {
                                        expandedServerNames.insert(server.spec.serverName)
                                    } else {
                                        expandedServerNames.remove(server.spec.serverName)
                                    }
                                }
                            )
                        ) {
                            ForEach(tools) { tool in
                                toolItemView(tool)
                            }
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "wrench.and.screwdriver.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.indigo)
                                Text("可用工具清单 (\(tools.count))")
                                    .font(.system(size: 14, weight: .medium))
                                    .foregroundColor(.indigo)
                            }
                            .padding(.vertical, 2)
                        }
                    } else if server.isDisabledByAdmin {
                        Text("管理员策略已禁用此 MCP 服务")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.isDisabled {
                        Text("服务已停用")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.healthKind == .pending {
                        Text("正在连接服务并加载工具…")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    } else if server.healthKind == .needsAuth || server.primaryErrorText != nil {
                        VStack(alignment: .leading, spacing: 8) {
                            let detailText: String = {
                                if let err = server.primaryErrorText, !err.isEmpty {
                                    return err
                                }
                                if server.needsPluginSignIn == true {
                                    return String(localized: "需要插件账号登录后才能加载工具")
                                }
                                return String(localized: "需要完成 OAuth 授权后才能加载工具")
                            }()
                            Text(detailText)
                                .font(.system(size: 12.5))
                                .foregroundColor(.orange)
                                .lineLimit(isErrExpanded ? nil : 3)
                                .fixedSize(horizontal: false, vertical: true)
                                .onTapGesture {
                                    if isErrExpanded {
                                        expandedErrorServerNames.remove(server.spec.serverName)
                                    } else {
                                        expandedErrorServerNames.insert(server.spec.serverName)
                                    }
                                }

                            if server.needsPluginSignIn == true {
                                Button {
                                    selectedTab = .plugins
                                } label: {
                                    Label("前往插件登录", systemImage: "person.badge.key.fill")
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.small)
                                .tint(.indigo)
                            } else if let auth = server.authUrl?.trimmingCharacters(in: .whitespacesAndNewlines), !auth.isEmpty {
                                Button {
                                    startMcpOAuthFlow(serverName: server.spec.serverName)
                                } label: {
                                    Label("OAuth 授权", systemImage: "key.fill")
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.small)
                                .tint(.indigo)
                            }
                        }
                        .padding(.vertical, 2)
                    } else {
                        Text("暂无注册工具")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    }
                }
            }
        }
    }
    
    // MARK: - Tool Item View
    
    private func toolItemView(_ tool: McpToolDefinition) -> some View {
        let isExpanded = expandedToolIds.contains(tool.id)
        let params = tool.parsedParameters
        
        return VStack(alignment: .leading, spacing: 6) {
            Button(action: {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if isExpanded {
                    expandedToolIds.remove(tool.id)
                } else {
                    expandedToolIds.insert(tool.id)
                }
            }) {
                HStack(alignment: .top, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(tool.name)
                                .font(.system(size: 13.5, weight: .semibold, design: .monospaced))
                                .foregroundColor(.primary)
                            
                            if !params.isEmpty {
                                Text("\(params.count) 参数")
                                    .font(.system(size: 10, weight: .medium))
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(Color.indigo.opacity(0.1))
                                    .foregroundColor(.indigo)
                                    .clipShape(Capsule())
                            }
                        }
                        
                        if let desc = tool.description, !desc.isEmpty {
                            Text(desc)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(isExpanded ? nil : 2)
                        }
                    }
                    
                    Spacer()
                    
                    Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(Color(.tertiaryLabel))
                        .padding(.top, 4)
                }
            }
            .buttonStyle(.plain)
            
            // Expanded Parameters List
            if isExpanded {
                if params.isEmpty {
                    Text("无输入参数（直接调用）")
                        .font(.system(size: 12))
                        .foregroundColor(Color(.tertiaryLabel))
                        .padding(.leading, 8)
                        .padding(.vertical, 4)
                } else {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("参数定义：")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.secondary)
                        
                        ForEach(params, id: \.name) { param in
                            HStack(alignment: .top, spacing: 6) {
                                Text(param.name)
                                    .font(.system(size: 12, weight: .medium, design: .monospaced))
                                    .foregroundColor(.primary)
                                
                                if param.isRequired {
                                    Text("必填")
                                        .font(.system(size: 9.5, weight: .bold))
                                        .padding(.horizontal, 4)
                                        .padding(.vertical, 0.5)
                                        .background(Color.red.opacity(0.12))
                                        .foregroundColor(.red)
                                        .clipShape(RoundedRectangle(cornerRadius: 3))
                                }
                                
                                Text("(\(param.type))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                
                                Spacer()
                                
                                if let def = param.defaultValue {
                                    Text("默认: \(def)")
                                        .font(.system(size: 10.5))
                                        .foregroundColor(Color(.tertiaryLabel))
                                }
                            }
                            
                            if !param.description.isEmpty {
                                Text(param.description)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.secondary)
                                    .padding(.leading, 8)
                            }
                            
                            Divider()
                                .opacity(0.5)
                        }
                    }
                    .padding(8)
                    .background(Color(.secondarySystemBackground).opacity(0.6))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                }
            }
        }
        .padding(.vertical, 4)
    }
    
    // MARK: - Skills Section
    
    private var filteredSkills: [SkillInfo] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return skills }
        return skills.filter {
            $0.name.lowercased().contains(q) ||
            ($0.description?.lowercased().contains(q) == true)
        }
    }
    
    @ViewBuilder
    private var skillsSection: some View {
        Section {
            HStack {
                Label("Agent 记忆与规则库 (\(memories.count))", systemImage: "brain.head.profile")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.indigo)
                Spacer()
                Button("+ 添加") {
                    editingMemory = nil
                    memScope = "memory"
                    memTitle = ""
                    memContent = ""
                    showMemoryEditor = true
                }
                .font(.system(size: 12.5, weight: .semibold))
                .buttonStyle(.bordered)
                .tint(.indigo)
            }
            if memories.isEmpty {
                Text("暂无全局或记忆条目，可点击「+ 添加」创建")
                    .font(.system(size: 12.5))
                    .foregroundColor(.secondary)
            } else {
                ForEach(memories) { item in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 6) {
                            Text(item.scope)
                                .font(.system(size: 10, weight: .semibold))
                                .padding(.horizontal, 5)
                                .padding(.vertical, 2)
                                .background(Color.indigo.opacity(0.12))
                                .foregroundColor(.indigo)
                                .clipShape(Capsule())
                            Text(item.title)
                                .font(.system(size: 13.5, weight: .semibold))
                                .lineLimit(1)
                            Spacer()
                            if !item.isReadOnly {
                                Button("编辑") {
                                    editingMemory = item
                                    memScope = item.scope
                                    memTitle = item.title
                                    memContent = item.content
                                    showMemoryEditor = true
                                }
                                .font(.system(size: 11.5))
                                .buttonStyle(.borderless)
                                Button("删除", role: .destructive) {
                                    pendingDeleteMemory = item
                                }
                                .font(.system(size: 11.5))
                                .buttonStyle(.borderless)
                            }
                        }
                        if !item.content.isEmpty {
                            Text(item.content)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(3)
                        }
                    }
                    .padding(.vertical, 3)
                }
            }
        }

        if filteredSkills.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("未找到匹配的技能")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            ForEach(filteredSkills) { skill in
                Section {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewingSkill = skill
                    }) {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(alignment: .center, spacing: 8) {
                                Text(skill.name)
                                    .font(.system(size: 15, weight: .bold))
                                    .foregroundColor(.primary)
                                
                                Text(skill.locationCategory)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(skill.isBuiltin ? Color.gray.opacity(0.12) : Color.indigo.opacity(0.12))
                                    .foregroundColor(skill.isBuiltin ? .secondary : .indigo)
                                    .clipShape(Capsule())
                                
                                Spacer()
                                
                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundColor(Color(.tertiaryLabel))
                            }
                            
                            if let desc = skill.description, !desc.isEmpty {
                                Text(desc)
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                                    .lineLimit(3)
                            }
                            
                            if let path = skill.path, !path.isEmpty {
                                Text(path)
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(Color(.tertiaryLabel))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .padding(.vertical, 4)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }
    
    // MARK: - Skill Detail Sheet
    
    private func skillDetailSheet(_ skill: SkillInfo) -> some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 8) {
                            Text(skill.name)
                                .font(.system(size: 20, weight: .bold))
                            
                            Text(skill.locationCategory)
                                .font(.system(size: 11, weight: .medium))
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(skill.isBuiltin ? Color.gray.opacity(0.12) : Color.indigo.opacity(0.12))
                                .foregroundColor(skill.isBuiltin ? .secondary : .indigo)
                                .clipShape(Capsule())
                        }
                        
                        if let path = skill.path {
                            Text(path)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.secondary)
                        }
                    }
                    
                    if let desc = skill.description, !desc.isEmpty {
                        VStack(alignment: .leading, spacing: 4) {
                            Text("概述")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)
                            Text(desc)
                                .font(.system(size: 14))
                                .foregroundColor(.primary)
                        }
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                    }
                    
                    if let content = skill.content, !content.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("SKILL.md 规则指令")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.secondary)
                            
                            Text(content)
                                .font(.system(size: 12.5, design: .monospaced))
                                .foregroundColor(.primary)
                                .padding(12)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(Color(.tertiarySystemBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 10))
                        }
                    }
                }
                .padding(16)
            }
            .navigationTitle("技能详情")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
    
    // MARK: - Plugins Section

    private var filteredPlugins: [CascadePluginItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return plugins }
        return plugins.filter { p in
            p.id.lowercased().contains(q) ||
            p.name.lowercased().contains(q) ||
            p.description.lowercased().contains(q)
        }
    }

    @ViewBuilder
    private var pluginsSection: some View {
        if !pluginUpdates.isEmpty {
            Section(header: Text("可用插件更新 (\(pluginUpdates.count))")) {
                ForEach(pluginUpdates) { item in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(item.name)
                                    .font(.system(size: 14, weight: .semibold))
                                    .lineLimit(1)
                                let versionText = [item.installedVersion, item.availableVersion]
                                    .compactMap { $0?.isEmpty == false ? "v\($0!)" : nil }
                                    .joined(separator: " → ")
                                if !versionText.isEmpty {
                                    Text(versionText)
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundColor(.indigo)
                                }
                            }
                            Spacer(minLength: 6)
                            Button {
                                upgradePlugin(item)
                            } label: {
                                if upgradingPluginIds.contains(item.id) {
                                    ProgressView().scaleEffect(0.7)
                                } else {
                                    Text("更新")
                                        .font(.system(size: 12, weight: .semibold))
                                }
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                            .controlSize(.small)
                            .disabled(upgradingPluginIds.contains(item.id) || dismissingUpdateIds.contains(item.id))

                            Button {
                                dismissPluginUpdate(item)
                            } label: {
                                if dismissingUpdateIds.contains(item.id) {
                                    ProgressView().scaleEffect(0.7)
                                } else {
                                    Text("忽略")
                                        .font(.system(size: 12, weight: .medium))
                                }
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .disabled(upgradingPluginIds.contains(item.id) || dismissingUpdateIds.contains(item.id))
                        }
                        if !item.description.isEmpty {
                            Text(item.description)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }

        if !pluginProviders.isEmpty {
            Section(header: Text("已授权服务账号")) {
                ForEach(pluginProviders) { provider in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Image(systemName: (provider.signedIn && !provider.needsAuth) ? "checkmark.seal.fill" : "exclamationmark.circle")
                                .foregroundColor((provider.signedIn && !provider.needsAuth) ? .green : .orange)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(provider.name)
                                    .font(.system(size: 14, weight: .medium))
                                if let ident = provider.identity, !ident.isEmpty {
                                    Text(ident)
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                }
                            }
                            Spacer()
                            if busyAuthKeys.contains(provider.id) {
                                ProgressView().scaleEffect(0.75)
                            } else {
                                Button(provider.signedIn && !provider.needsAuth ? String(localized: "重连") : String(localized: "登录")) {
                                    startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                                .tint(provider.signedIn && !provider.needsAuth ? .secondary : .indigo)
                            }
                        }

                        if !provider.accounts.isEmpty {
                            ForEach(provider.accounts) { acc in
                                HStack(spacing: 6) {
                                    Image(systemName: acc.isDefault == true ? "checkmark.circle.fill" : "person.circle")
                                        .font(.system(size: 12))
                                        .foregroundColor(acc.isDefault == true ? .green : .secondary)
                                    Text(acc.displayLabel)
                                        .font(.system(size: 12))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                    Spacer()
                                    if acc.isDefault != true {
                                        Button("设为默认") {
                                            setDefaultPluginAccount(provider: provider, accountId: acc.accountId)
                                        }
                                        .font(.system(size: 11, weight: .medium))
                                        .buttonStyle(.borderless)
                                    }
                                }
                                .padding(.leading, 22)
                            }
                        }
                    }
                    .padding(.vertical, 2)
                    .contextMenu {
                        Button {
                            startPluginAuthFlow(provider: provider, accountId: nil, addAccount: false)
                        } label: {
                            Label("OAuth 重新授权", systemImage: "key.fill")
                        }
                        Button {
                            startPluginAuthFlow(provider: provider, accountId: nil, addAccount: true)
                        } label: {
                            Label("添加新账号", systemImage: "person.badge.plus")
                        }
                        if provider.signedIn {
                            Button(role: .destructive) {
                                signOutPluginAuthFlow(provider: provider, accountId: nil)
                            } label: {
                                Label("退出登录", systemImage: "rectangle.portrait.and.arrow.right")
                            }
                        }
                    }
                }
            }
        }

        if !pluginPermissionGrants.isEmpty {
            Section(header: Text("已授权插件权限 (\(pluginPermissionGrants.count))")) {
                ForEach(pluginPermissionGrants) { item in
                    HStack(alignment: .center, spacing: 10) {
                        VStack(alignment: .leading, spacing: 3) {
                            HStack(spacing: 6) {
                                Text(item.displayTitle)
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .lineLimit(2)
                                Text(item.scopeLabel)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.indigo.opacity(0.12))
                                    .clipShape(Capsule())
                            }
                            if let res = item.resourceName, !res.isEmpty {
                                Text(res)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            } else if item.anyResource {
                                Text("全部资源")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                            }
                        }
                        Spacer(minLength: 8)
                        Button(role: .destructive) {
                            revokePluginGrant(item)
                        } label: {
                            if revokingGrantIds.contains(item.id) {
                                ProgressView().scaleEffect(0.7)
                            } else {
                                Text("撤销")
                                    .font(.system(size: 12, weight: .semibold))
                            }
                        }
                        .buttonStyle(.bordered)
                        .disabled(revokingGrantIds.contains(item.id))
                    }
                    .padding(.vertical, 2)
                }
            }
        }

        if filteredPlugins.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "puzzlepiece.extension")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("暂无插件或未找到匹配项")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            Section(header: Text("已装载插件 (\(filteredPlugins.count))")) {
                ForEach(filteredPlugins) { plugin in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(alignment: .center, spacing: 8) {
                            Text(plugin.name)
                                .font(.system(size: 15, weight: .bold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.9)

                            Spacer(minLength: 8)

                            if !plugin.installed {
                                Button(action: { installPlugin(plugin.id, autoResume: true) }) {
                                    if installingPluginIds.contains(plugin.id) {
                                        ProgressView().scaleEffect(0.7)
                                    } else {
                                        Text("安装")
                                            .font(.system(size: 12, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                                .disabled(installingPluginIds.contains(plugin.id))
                            } else if (plugin.id.lowercased() == "swarm" || plugin.name.lowercased() == "swarm"),
                                      hasActiveSwarm,
                                      let onOpenSwarm {
                                Button(action: {
                                    dismiss()
                                    onOpenSwarm()
                                }) {
                                    Text("打开看板")
                                        .font(.system(size: 12, weight: .semibold))
                                        .lineLimit(1)
                                }
                                .buttonStyle(.borderedProminent)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                            }
                        }

                        HStack(spacing: 6) {
                            if plugin.installed {
                                Text(plugin.enabled ? String(localized: "已启用") : String(localized: "已停用"))
                                    .font(.system(size: 10.5, weight: .medium))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(plugin.enabled ? .green : .secondary)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 1.5)
                                    .background((plugin.enabled ? Color.green : Color.secondary).opacity(0.12))
                                    .clipShape(Capsule())
                            }

                            if let ver = plugin.version, !ver.isEmpty {
                                Text("v\(ver)")
                                    .font(.system(size: 10.5, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: true, vertical: false)
                            }

                            if let availVer = plugin.updateAvailableVersion, !availVer.isEmpty {
                                Text("\(String(localized: "有更新")) v\(availVer)")
                                    .font(.system(size: 10.5, weight: .medium))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 1.5)
                                    .background(Color.indigo.opacity(0.14))
                                    .clipShape(Capsule())
                            }

                            Text(plugin.id)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }

                        if !plugin.description.isEmpty {
                            Text(plugin.description)
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                                .lineLimit(3)
                        }
                    }
                    .padding(.vertical, 4)
                    .contextMenu {
                        if plugin.installed && plugin.kind != "builtin" {
                            Button(role: .destructive) {
                                pendingDeletePlugin = plugin
                            } label: {
                                Label("卸载插件", systemImage: "trash")
                            }
                        }
                    }
                }
            }
        }

        // Agent Marketplace Discovery & Search
        Section(header: HStack {
            Text(searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? String(localized: "插件市场推荐") : String(localized: "插件市场搜索结果"))
            Spacer()
            Button(isLoadingMarketplace ? String(localized: "加载中...") : String(localized: "搜索市场")) {
                Task { await loadMarketplace(query: searchText) }
            }
            .font(.system(size: 11.5, weight: .medium))
            .disabled(isLoadingMarketplace)
        }) {
            if let disabledMsg = marketplaceDisabledReason {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: "lock.shield")
                        .font(.system(size: 14))
                        .foregroundColor(.orange)
                    Text(disabledMsg)
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .padding(.vertical, 4)
            } else if isLoadingMarketplace && marketplaceItems.isEmpty {
                HStack {
                    ProgressView().scaleEffect(0.8)
                    Text("正在查询官方插件市场...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
            } else if marketplaceItems.isEmpty {
                Button {
                    Task { await loadMarketplace(query: searchText) }
                } label: {
                    Label(
                        searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                            ? String(localized: "点击浏览官方精选插件")
                            : String(localized: "在官方市场中搜索「\(searchText)」"),
                        systemImage: "bag.badge.plus"
                    )
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(.indigo)
                }
            } else {
                ForEach(marketplaceItems) { item in
                    VStack(alignment: .leading, spacing: 5) {
                        HStack(spacing: 8) {
                            Text(item.name)
                                .font(.system(size: 14.5, weight: .semibold))
                                .lineLimit(1)
                            Spacer()
                            if item.isInstalled {
                                Text("已安装")
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundColor(.green)
                            } else {
                                Button {
                                    installPlugin(item.id, autoResume: false)
                                } label: {
                                    if installingPluginIds.contains(item.id) {
                                        ProgressView().scaleEffect(0.7)
                                    } else {
                                        Text("安装")
                                            .font(.system(size: 12, weight: .semibold))
                                    }
                                }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.mini)
                                .tint(.indigo)
                                .disabled(installingPluginIds.contains(item.id))
                            }
                        }
                        if let desc = item.description, !desc.isEmpty {
                            Text(desc)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                        }
                        HStack(spacing: 8) {
                            if let author = item.author, !author.isEmpty {
                                Text(author).font(.system(size: 11)).foregroundColor(.secondary)
                            }
                            Text(item.id)
                                .font(.system(size: 10.5, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                    }
                    .padding(.vertical, 3)
                }
            }
        }
    }

    @MainActor
    private func loadMarketplace(query: String) async {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        isLoadingMarketplace = true
        defer { isLoadingMarketplace = false; hasLoadedMarketplace = true }
        do {
            marketplaceDisabledReason = nil
            marketplaceItems = try await APIClient.shared.searchMarketplace(query: query, baseURL: url)
        } catch {
            let desc = error.localizedDescription
            let guide = ErrorDiagnostics.diagnose(message: desc)
            let lower = desc.lowercased()
            let isPolicyBlocked = guide.category == .policyBlocked
                || lower.contains("marketplace_disabled")
                || lower.contains("admin_policy_blocked")
                || lower.contains("administrator")
                || lower.contains("禁用插件市场")
                || lower.contains("停用外掛市場")
                || lower.contains("policy")
            if isPolicyBlocked {
                marketplaceDisabledReason = guide.category == .policyBlocked ? guide.summary : desc
                marketplaceItems = []
            } else if case APIError.serverError(let sc, _) = error, sc == 403 {
                marketplaceDisabledReason = String(localized: "管理员策略已禁用官方插件市场")
                marketplaceItems = []
            } else {
                actionErrorMessage = desc
            }
        }
    }

    private func uninstallPlugin(_ plugin: CascadePluginItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        deletingPluginIds.insert(plugin.id)
        Task { @MainActor in
            defer { deletingPluginIds.remove(plugin.id) }
            do {
                try await APIClient.shared.deletePlugin(pluginId: plugin.id, baseURL: url)
                PluginCardCatalogCache.shared.invalidate()
                plugins.removeAll { $0.id == plugin.id }
                if hasLoadedMarketplace || !marketplaceItems.isEmpty {
                    await loadMarketplace(query: searchText)
                }
                showNoticeToast(String(localized: "已卸载插件 \(plugin.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func startPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?, addAccount: Bool) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                let resp = try await APIClient.shared.startPluginAuthSignIn(
                    plugin: pluginKey,
                    provider: providerKey,
                    accountId: accountId,
                    addAccount: addAccount,
                    baseURL: url
                )
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: provider.name,
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: nil
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到插件授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func signOutPluginAuthFlow(provider: PluginAuthProviderItem, accountId: String?) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.signOutPluginAuth(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                PluginCardCatalogCache.shared.invalidate()
                await loadData()
                showNoticeToast(String(localized: "已退出 \(provider.name)"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func setDefaultPluginAccount(provider: PluginAuthProviderItem, accountId: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        let pluginKey = provider.plugin.isEmpty ? provider.id : provider.plugin
        let providerKey = provider.provider.isEmpty ? provider.id : provider.provider
        busyAuthKeys.insert(provider.id)
        Task { @MainActor in
            defer { busyAuthKeys.remove(provider.id) }
            do {
                try await APIClient.shared.setDefaultPluginAuthAccount(plugin: pluginKey, provider: providerKey, accountId: accountId, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已切换默认账号"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func startMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.startMcpOAuth(serverName: serverName, baseURL: url)
                if let authUrl = resp.authUrl, !authUrl.isEmpty {
                    oauthSheetContext = OAuthSheetContext(
                        title: "MCP: \(serverName)",
                        authUrl: authUrl,
                        isLoopbackCallback: resp.isLoopbackCallback ?? false,
                        mcpServerName: serverName
                    )
                } else {
                    actionErrorMessage = String(localized: "未获取到 MCP 授权链接，请点击重试。")
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func disconnectMcpOAuthFlow(serverName: String) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        Task { @MainActor in
            do {
                try await APIClient.shared.disconnectMcpOAuth(serverName: serverName, baseURL: url)
                await loadData()
                showNoticeToast(String(localized: "已断开 \(serverName) OAuth"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func installPlugin(_ id: String, autoResume: Bool = false) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        installingPluginIds.insert(id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task { @MainActor in
            defer { installingPluginIds.remove(id) }
            do {
                let resp = try await APIClient.shared.installPlugin(
                    id: id,
                    conversationId: autoResume ? currentConversationId : nil,
                    autoResume: autoResume,
                    baseURL: url
                )
                guard resp.isSuccess else {
                    let msg = resp.message?.trimmingCharacters(in: .whitespacesAndNewlines)
                    actionErrorMessage = (msg?.isEmpty == false) ? msg : String(localized: "安装插件失败")
                    return
                }
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                PluginCardCatalogCache.shared.invalidate()
                if let refreshed = try? await APIClient.shared.fetchPlugins(baseURL: url) {
                    self.plugins = refreshed.plugins
                    self.pluginUpdates = refreshed.updates
                    self.pluginProviders = refreshed.providers
                    self.pluginPermissionGrants = refreshed.permissionGrants
                }
                if hasLoadedMarketplace || !marketplaceItems.isEmpty {
                    await loadMarketplace(query: searchText)
                }
                showNoticeToast(String(localized: "插件安装成功。"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func upgradePlugin(_ item: PluginUpdateItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        upgradingPluginIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task { @MainActor in
            defer { upgradingPluginIds.remove(item.id) }
            do {
                let resp = try await APIClient.shared.installPlugin(
                    id: item.upgradeTargetId,
                    conversationId: nil,
                    autoResume: false,
                    isUpgrade: true,
                    baseURL: url
                )
                guard resp.isSuccess else {
                    let msg = resp.message?.trimmingCharacters(in: .whitespacesAndNewlines)
                    actionErrorMessage = (msg?.isEmpty == false) ? msg : String(localized: "更新失败")
                    return
                }
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                PluginCardCatalogCache.shared.invalidate()
                if let refreshed = try? await APIClient.shared.fetchPlugins(baseURL: url) {
                    self.plugins = refreshed.plugins
                    self.pluginUpdates = refreshed.updates
                    self.pluginProviders = refreshed.providers
                    self.pluginPermissionGrants = refreshed.permissionGrants
                } else {
                    self.pluginUpdates.removeAll { $0.id == item.id }
                }
                showNoticeToast(String(localized: "插件已更新"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func dismissPluginUpdate(_ item: PluginUpdateItem) {
        guard let url = settings.gatewayURL ?? settings.serverURL else { return }
        dismissingUpdateIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        Task { @MainActor in
            defer { dismissingUpdateIds.remove(item.id) }
            do {
                try await APIClient.shared.dismissPluginUpdates(ids: [item.id], baseURL: url)
                self.pluginUpdates.removeAll { $0.id == item.id }
                showNoticeToast(String(localized: "已忽略此更新"))
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func revokePluginGrant(_ item: PluginPermissionGrantItem) {
        guard let url = settings.serverURL else { return }
        revokingGrantIds.insert(item.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            do {
                try await APIClient.shared.revokePluginPermissionGrant(item, baseURL: url)
                self.pluginPermissionGrants.removeAll { $0.id == item.id }
            } catch {
                self.errorMessage = error.localizedDescription
            }
            revokingGrantIds.remove(item.id)
        }
    }

    // MARK: - Automations Section

    private var filteredAutomations: [AutomationSidecarItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return automations }
        return automations.filter { a in
            a.name.lowercased().contains(q) ||
            (a.description?.lowercased().contains(q) == true) ||
            (a.cronExpression?.lowercased().contains(q) == true) ||
            (a.prompt?.lowercased().contains(q) == true)
        }
    }

    private var scheduledAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { $0.isRunning }
            .sorted { a, b in
                let da = a.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                let db = b.nextRunAt.flatMap(AutomationCronHelper.parseDate) ?? .distantFuture
                if da != db { return da < db }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    private var pausedAutomations: [AutomationSidecarItem] {
        filteredAutomations
            .filter { !$0.isRunning }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    @ViewBuilder
    private var automationsSection: some View {
        // Desktop-aligned dual creation bar: Create with Prompt (primary) + Manual New
        Section {
            HStack(spacing: 10) {
                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    dismiss()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                        NotificationCenter.default.post(name: .startAutomationPromptSession, object: nil)
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 13.5, weight: .semibold))
                        Text("通过提示词创建")
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 9)
                    .padding(.horizontal, 10)
                    .background(Color.indigo.opacity(0.14))
                    .foregroundColor(.indigo)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.borderless)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showCreateAutomation = true
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "plus")
                            .font(.system(size: 13, weight: .semibold))
                        Text("手动新建")
                            .font(.system(size: 13.5, weight: .medium))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.vertical, 9)
                    .padding(.horizontal, 12)
                    .background(Color(.tertiarySystemFill))
                    .foregroundColor(.primary)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.borderless)
            }
            .padding(.vertical, 2)
        }

        if filteredAutomations.isEmpty && automationEvents.isEmpty {
            Section {
                VStack(spacing: 8) {
                    Image(systemName: "clock.arrow.2.circlepath")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text("暂无定时自动化任务或未找到匹配项")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
        } else {
            if !scheduledAutomations.isEmpty {
                Section(header: Text("计划运行 (\(scheduledAutomations.count))")) {
                    ForEach(scheduledAutomations) { sidecar in
                        automationRow(sidecar)
                    }
                }
            }

            if !pausedAutomations.isEmpty {
                Section(header: Text("已暂停 (\(pausedAutomations.count))")) {
                    ForEach(pausedAutomations) { sidecar in
                        automationRow(sidecar)
                    }
                }
            }

            if !automationEvents.isEmpty {
                Section(header: Text("最近触发记录")) {
                    ForEach(automationEvents) { ev in
                        Button(action: {
                            handleAutomationEventTap(ev)
                        }) {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack(spacing: 6) {
                                    Circle()
                                        .fill(ev.effectiveRunStatus == "failed" ? Color.red : (ev.effectiveRunStatus == "needs_input" ? Color.orange : (ev.effectiveRunStatus == "running" ? Color.indigo : Color.green)))
                                        .frame(width: 7, height: 7)
                                    Text(ev.scheduleId)
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                    Spacer()
                                    if !ev.timestamp.isEmpty {
                                        Text(AutomationCronHelper.formatTimestamp(ev.timestamp))
                                            .font(.system(size: 11, design: .monospaced))
                                            .foregroundColor(.secondary)
                                    }
                                }
                                let sub = (ev.conversationTitle?.isEmpty == false ? ev.conversationTitle : ev.message) ?? ""
                                if !sub.isEmpty {
                                    Text(sub)
                                        .font(.system(size: 12))
                                        .foregroundColor(ev.effectiveRunStatus == "failed" ? .red : .secondary)
                                        .lineLimit(2)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                        .disabled(ev.conversationId?.isEmpty != false)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func automationRow(_ sidecar: AutomationSidecarItem) -> some View {
        let isBusy = managingAutomationNames.contains(sidecar.id)
        let hasError = sidecar.status.uppercased() == "ERROR" || (sidecar.lastError?.isEmpty == false)
        let previewText = [sidecar.description, sidecar.prompt]
            .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first { !$0.isEmpty }

        HStack(alignment: .center, spacing: 8) {
            // Full tappable content button with native press feedback (zero dead zones)
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 6) {
                        Text(sidecar.name)
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(2)
                            .fixedSize(horizontal: false, vertical: true)
                        if hasError {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12))
                                .foregroundColor(.red)
                        }
                    }

                    HStack(spacing: 6) {
                        if let cron = sidecar.cronExpression, !cron.isEmpty {
                            HStack(spacing: 3) {
                                Image(systemName: "clock")
                                    .font(.system(size: 10))
                                Text(AutomationCronHelper.humanSummary(cron))
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                            .foregroundColor(.secondary)
                        }
                        if let projectName = sidecar.projectName, !projectName.isEmpty {
                            Text("· \(projectName)")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }

                    if let lastErr = sidecar.lastError?.trimmingCharacters(in: .whitespacesAndNewlines), !lastErr.isEmpty {
                        Text(lastErr)
                            .font(.system(size: 11.5))
                            .foregroundColor(.red)
                            .lineLimit(2)
                    }

                    if (!hasError && sidecar.isRunning && sidecar.nextRunAt?.isEmpty == false) || sidecar.lastRunAt?.isEmpty == false {
                        HStack(spacing: 6) {
                            if !hasError && sidecar.isRunning, let next = sidecar.nextRunAt, !next.isEmpty {
                                Text("下次: \(AutomationCronHelper.formatTimestamp(next))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            if let last = sidecar.lastRunAt, !last.isEmpty {
                                Text("上次: \(AutomationCronHelper.formatTimestamp(last))")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary.opacity(0.8))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                        }
                    }

                    if let preview = previewText {
                        Text(preview)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(2)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            HStack(spacing: 6) {
                if sidecar.isRunning {
                    Button {
                        runNowAutomation(sidecar)
                    } label: {
                        Image(systemName: "play.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .frame(width: 28, height: 28)
                            .background(Color.indigo.opacity(0.12))
                            .foregroundColor(.indigo)
                            .clipShape(Circle())
                    }
                    .buttonStyle(.borderless)
                    .accessibilityLabel(String(localized: "立即运行 \(sidecar.name)"))
                    .disabled(isBusy)
                }

                if isBusy {
                    ProgressView().scaleEffect(0.75)
                        .frame(width: 44)
                } else {
                    Toggle("", isOn: Binding(
                        get: { sidecar.isRunning },
                        set: { _ in toggleAutomation(sidecar) }
                    ))
                    .labelsHidden()
                    .scaleEffect(0.82)
                    .frame(width: 44)
                }

                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.secondary.opacity(0.65))
            }
        }
        .padding(.vertical, 4)
        .contextMenu {
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: true)
            } label: {
                Label("编辑执行指令", systemImage: "pencil")
            }
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: false)
            } label: {
                Label("任务详情", systemImage: "info.circle")
            }
            if sidecar.isRunning {
                Button {
                    runNowAutomation(sidecar)
                } label: {
                    Label("立即运行", systemImage: "play.fill")
                }
            }
            Divider()
            Button(role: .destructive) {
                pendingDeleteAutomation = sidecar
            } label: {
                Label("删除任务", systemImage: "trash")
            }
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
            Button(role: .destructive) {
                pendingDeleteAutomation = sidecar
            } label: {
                Label("删除", systemImage: "trash")
            }
            Button {
                selectedAutomation = AutomationNavSelection(sidecarId: sidecar.id, openPromptEditor: true)
            } label: {
                Label("编辑", systemImage: "pencil")
            }
            .tint(.indigo)
        }
    }

    private func handleAutomationEventTap(_ ev: AutomationEventItem) {
        guard let cid = ev.conversationId, !cid.isEmpty else { return }
        if ev.conversationExists == false {
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
            showNoticeToast(String(localized: "该触发记录对应的会话已删除"))
            return
        }
        dismiss()
        onSelectConversation?(cid)
    }

    private func showNoticeToast(_ msg: String) {
        noticeToastSeq += 1
        let seq = noticeToastSeq
        withAnimation(.spring(response: 0.3, dampingFraction: 0.82)) {
            noticeToastMessage = msg
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.2) {
            if noticeToastSeq == seq {
                withAnimation(.easeOut(duration: 0.2)) {
                    noticeToastMessage = nil
                }
            }
        }
    }

    private func toggleAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        let action = sidecar.isRunning ? "stop" : "start"
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: action, sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func runNowAutomation(_ sidecar: AutomationSidecarItem) {
        guard let url = settings.serverURL else { return }
        managingAutomationNames.insert(sidecar.id)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { managingAutomationNames.remove(sidecar.id) }
            do {
                _ = try await APIClient.shared.manageAutomation(action: "run_now", sidecarId: sidecar.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    self.automations = refreshed.automations
                    self.automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    // MARK: - Background Tasks Section

    private var filteredBackgroundTasks: [GlobalBackgroundTaskItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if q.isEmpty { return backgroundTasks }
        return backgroundTasks.filter { t in
            t.displayTitle.lowercased().contains(q) ||
            t.commandLine.lowercased().contains(q) ||
            t.conversationTitle.lowercased().contains(q) ||
            (t.workspaceName?.lowercased().contains(q) == true)
        }
    }

    @ViewBuilder
    private var backgroundTasksSection: some View {
        let list = filteredBackgroundTasks
        if isLoading && backgroundTasks.isEmpty {
            Section {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在同步后台任务...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 28)
            }
        } else if list.isEmpty {
            Section {
                VStack(spacing: 10) {
                    Image(systemName: "terminal")
                        .font(.system(size: 32))
                        .foregroundColor(.secondary)
                    Text(searchText.isEmpty ? String(localized: "当前没有正在运行的后台任务") : String(localized: "未找到匹配的后台任务"))
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(.secondary)
                    if searchText.isEmpty {
                        Text("各会话中执行的后台终端命令、常驻开发服务器与定时任务会实时汇总在此处")
                            .font(.system(size: 12))
                            .foregroundColor(Color(.tertiaryLabel))
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 24)
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 28)
            }
        } else {
            if list.count > 1 {
                Section {
                    Button(role: .destructive) {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        showStopAllTasksConfirm = true
                    } label: {
                        HStack {
                            Image(systemName: "stop.circle.fill")
                            Text("一键停止全部后台任务 (\(list.count))")
                                .font(.system(size: 14, weight: .semibold))
                            Spacer()
                        }
                    }
                }
            }

            let currentTasks = list.filter { $0.conversationId == currentConversationId }
            let otherTasks = list.filter { $0.conversationId != currentConversationId }

            if !currentTasks.isEmpty {
                Section(header: Text("当前会话任务 (\(currentTasks.count))")) {
                    ForEach(currentTasks) { task in
                        backgroundTaskRow(task, isCurrentSession: true)
                    }
                }
            }

            if !otherTasks.isEmpty {
                Section(header: Text(currentConversationId != nil ? String(localized: "其他会话任务 (\(otherTasks.count))", locale: AppUILanguage.westernDigitLocale) : String(localized: "正在运行的后台任务 (\(otherTasks.count))", locale: AppUILanguage.westernDigitLocale))) {
                    ForEach(otherTasks) { task in
                        backgroundTaskRow(task, isCurrentSession: false)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func backgroundTaskRow(_ task: GlobalBackgroundTaskItem, isCurrentSession: Bool) -> some View {
        let isStopping = stoppingTaskIds.contains(task.id)
        let isLogExpanded = expandedLogTaskIds.contains(task.id)
        let isLoadingLog = loadingLogTaskIds.contains(task.id)
        let isCopied = copiedTaskId == task.id

        VStack(alignment: .leading, spacing: 8) {
            // 1. Header: Type Badge + Title + Elapsed + Stop Button
            HStack(alignment: .center, spacing: 6) {
                let badgeTitle = task.isDaemon ? String(localized: "常驻守护") : (task.toolName == "schedule" ? String(localized: "定时任务") : String(localized: "后台命令"))
                let badgeColor: Color = task.isDaemon ? .blue : (task.toolName == "schedule" ? .orange : .indigo)

                Text(badgeTitle)
                    .font(.system(size: 10.5, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(badgeColor)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(badgeColor.opacity(0.12))
                    .clipShape(Capsule())

                Text(task.displayTitle)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                if let elapsed = task.elapsedText {
                    Text(elapsed)
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color(.tertiarySystemFill))
                        .clipShape(Capsule())
                }

                Spacer()

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if task.isDaemon || settings.confirmBeforeStop {
                        pendingStopTask = task
                    } else {
                        Task { await stopSingleTask(task) }
                    }
                } label: {
                    if isStopping {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "stop.circle.fill")
                            .font(.system(size: 20))
                            .foregroundColor(.red.opacity(0.9))
                    }
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "停止任务 \(task.displayTitle)"))
                .disabled(isStopping)
            }

            // 2. Session & Workspace Bar (Clickable to jump when not current session)
            Button {
                guard !isCurrentSession, let onSelect = onSelectConversation else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                dismiss()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
                    onSelect(task.conversationId)
                }
            } label: {
                HStack(spacing: 5) {
                    Image(systemName: isCurrentSession ? "bubble.left.fill" : "folder.fill")
                        .font(.system(size: 11))
                        .foregroundColor(.indigo)
                    if let ws = task.workspaceName, !ws.isEmpty {
                        Text(ws)
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.indigo)
                        Text("·")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                    }
                    Text(task.conversationTitle)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                    Spacer()
                    if !isCurrentSession && onSelectConversation != nil {
                        HStack(spacing: 2) {
                            Text("跳转会话")
                                .font(.system(size: 11, weight: .medium))
                                .lineLimit(1)
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 9.5, weight: .bold))
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.indigo)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 5)
                .background(Color(.secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            }
            .buttonStyle(.plain)

            // 3. Command Line + Copy + Log Toggle
            if !task.commandLine.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text(task.commandLine)
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.primary.opacity(0.88))
                        .lineLimit(3)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(8)
                        .background(Color(.tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                    HStack(spacing: 12) {
                        Button {
                            UIPasteboard.general.string = task.commandLine
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            copiedTaskId = task.id
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                if copiedTaskId == task.id { copiedTaskId = nil }
                            }
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                    .font(.system(size: 11))
                                Text(isCopied ? String(localized: "已复制命令") : String(localized: "复制命令"))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                            }
                            .foregroundColor(isCopied ? .green : .secondary)
                        }
                        .buttonStyle(.plain)

                        if let logUri = task.logUri, !logUri.isEmpty {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                if isLogExpanded {
                                    expandedLogTaskIds.remove(task.id)
                                } else {
                                    expandedLogTaskIds.insert(task.id)
                                    Task { await fetchTaskLog(task) }
                                }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "text.alignleft")
                                        .font(.system(size: 11))
                                    Text(isLogExpanded ? String(localized: "收起终端日志") : String(localized: "查看最新终端日志"))
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                }
                                .foregroundColor(.indigo)
                            }
                            .buttonStyle(.plain)
                        }

                        if isLogExpanded {
                            Spacer(minLength: 4)
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await fetchTaskLog(task) }
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "arrow.clockwise")
                                        .font(.system(size: 10.5, weight: .semibold))
                                    Text("刷新")
                                        .font(.system(size: 11, weight: .medium))
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .foregroundColor(.secondary)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }

            // 4. Expanded Log Output Tail
            if isLogExpanded {
                VStack(alignment: .leading, spacing: 4) {
                    if isLoadingLog && taskLogs[task.id] == nil {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text("正在读取日志尾部...")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                        }
                        .padding(8)
                    } else {
                        let logText = (taskLogs[task.id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        ScrollView(.vertical, showsIndicators: true) {
                            Text(logText.isEmpty ? String(localized: "（暂无终端日志输出）") : logText)
                                .font(.system(size: 11, design: .monospaced))
                                .foregroundColor(.primary.opacity(0.85))
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .textSelection(.enabled)
                        }
                        .frame(maxHeight: 160)
                        .padding(8)
                        .background(Color(.secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    }
                }
            }
        }
        .padding(.vertical, 4)
    }

    private func fetchTaskLog(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        loadingLogTaskIds.insert(task.id)
        defer { loadingLogTaskIds.remove(task.id) }
        if let resp = try? await APIClient.shared.fetchBackgroundTaskLog(
            conversationId: task.conversationId,
            taskId: task.taskId,
            logUri: task.logUri,
            baseURL: url
        ) {
            taskLogs[task.id] = resp.content
        }
    }

    private func stopSingleTask(_ task: GlobalBackgroundTaskItem) async {
        guard let url = settings.serverURL else { return }
        stoppingTaskIds.insert(task.id)
        defer { stoppingTaskIds.remove(task.id) }
        do {
            try await APIClient.shared.stopTask(
                cascadeId: task.conversationId,
                stepIndex: task.stepIndex,
                taskId: task.taskId,
                baseURL: url
            )
            backgroundTasks.removeAll { $0.id == task.id }
            onTasksChanged?(backgroundTasks)
            if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
                backgroundTasks = refreshed
                onTasksChanged?(refreshed)
            }
        } catch {
            actionErrorMessage = error.localizedDescription
        }
    }

    private func stopAllBackgroundTasks(_ tasks: [GlobalBackgroundTaskItem]) async {
        guard let url = settings.serverURL else { return }
        for t in tasks {
            stoppingTaskIds.insert(t.id)
        }
        var firstError: Error? = nil
        for t in tasks {
            do {
                try await APIClient.shared.stopTask(
                    cascadeId: t.conversationId,
                    stepIndex: t.stepIndex,
                    taskId: t.taskId,
                    baseURL: url
                )
            } catch {
                if firstError == nil { firstError = error }
            }
        }
        stoppingTaskIds.removeAll()
        if let refreshed = try? await APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url) {
            backgroundTasks = refreshed
            onTasksChanged?(refreshed)
        } else if firstError == nil {
            backgroundTasks.removeAll()
            onTasksChanged?([])
        }
        if let firstError {
            actionErrorMessage = firstError.localizedDescription
        }
    }

    // MARK: - Error View
    
    private func errorStateView(_ msg: String) -> some View {
        VStack(spacing: 12) {
            Spacer()
            Image(systemName: "exclamationmark.triangle")
                .font(.system(size: 40))
                .foregroundColor(.orange)
            Text("加载工具与技能失败")
                .font(.system(size: 16, weight: .semibold))
            Text(msg)
                .font(.system(size: 13))
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 32)
            
            Button("重试") {
                Task {
                    await loadData()
                }
            }
            .buttonStyle(.borderedProminent)
            .padding(.top, 8)
            Spacer()
        }
    }
    
    // MARK: - Data Loading
    
    private func loadData() async {
        isLoading = true
        errorMessage = nil
        
        // Offline Fallback when serverURL is missing
        if settings.serverURL == nil {
            applyDemoData()
            isLoading = false
            return
        }
        
        guard let url = settings.serverURL else {
            if mcpServers.isEmpty && skills.isEmpty {
                errorMessage = String(localized: "未连接网关")
            }
            isLoading = false
            return
        }
        
        async let fetchTasks = try? APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url)
        async let fetchMcp = try? APIClient.shared.fetchMcpServerStates(baseURL: url)
        async let fetchSkills = try? APIClient.shared.fetchAllSkills(baseURL: url)
        async let fetchPlugins = try? APIClient.shared.fetchPlugins(baseURL: url)
        async let fetchAutomations = try? APIClient.shared.fetchAutomations(baseURL: url)
        async let fetchMemories = try? APIClient.shared.fetchMemories(baseURL: url)
        
        let (tasksResult, mcpResult, skillsResult, pluginsResult, automationsResult, memoriesResult) = await (fetchTasks, fetchMcp, fetchSkills, fetchPlugins, fetchAutomations, fetchMemories)
        
        if let tasksResult {
            self.backgroundTasks = tasksResult
            self.onTasksChanged?(tasksResult)
        }
        if let mcpResult {
            self.mcpServers = mcpResult
            CacheManager.shared.saveMcpServers(mcpResult)
        }
        if let skillsResult {
            self.skills = skillsResult
            CacheManager.shared.saveSkills(skillsResult)
        }
        if let pluginsResult {
            self.plugins = pluginsResult.plugins
            self.pluginUpdates = pluginsResult.updates
            self.pluginProviders = pluginsResult.providers
            self.pluginPermissionGrants = pluginsResult.permissionGrants
        }
        if let automationsResult {
            self.automations = automationsResult.automations
            self.automationEvents = automationsResult.events
        }
        if let memoriesResult {
            self.memories = memoriesResult
        }
        
        if mcpResult == nil && skillsResult == nil && mcpServers.isEmpty && skills.isEmpty {
            if settings.isDemoMode {
                applyDemoData()
            } else if backgroundTasks.isEmpty {
                errorMessage = String(localized: "无法获取 MCP 服务与技能清单，请检查网关连接")
            }
        }
        isLoading = false
    }
    
    private static func demoT(
        _ zh: String,
        _ zhHant: String,
        _ en: String,
        _ ja: String,
        _ tr: String,
        _ vi: String,
        _ ko: String,
        _ ptBR: String,
        _ ru: String,
        _ es: String,
        _ de: String,
        _ fr: String,
        _ id: String,
        _ th: String,
        _ it: String,
        _ pl: String,
        _ ar: String,
        _ uk: String,
        _ he: String,
        _ ms: String
    ) -> String {
        switch AppUILanguage.current {
        case .zhHans: return zh
        case .zhHant: return zhHant
        case .ja: return ja
        case .tr: return tr
        case .vi: return vi
        case .ko: return ko
        case .ptBR: return ptBR
        case .ru: return ru
        case .es: return es
        case .de: return de
        case .fr: return fr
        case .id: return id
        case .th: return th
        case .it: return it
        case .pl: return pl
        case .ar: return ar
        case .uk: return uk
        case .he: return he
        case .ms: return ms
        case .en: return en
        }
    }

    private func applyDemoData() {
        self.mcpServers = [
            McpServerState(
                spec: McpServerSpec(serverName: "github", command: "npx -y @modelcontextprotocol/server-github"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "search_repositories",
                        description: Self.demoT(
                            "检索 GitHub 开源仓库、Issue 与 Pull Request 上下文",
                            "檢索 GitHub 開源儲存庫、Issue 與 Pull Request 上下文",
                            "Search GitHub repositories, issues, and pull requests",
                            "GitHub リポジトリ・Issue・Pull Request のコンテキストを検索",
                            "GitHub depolarında, Issue ve PR bağlamında arama yapar",
                            "Tìm kiếm kho lưu trữ, Issue và Pull Request trên GitHub",
                            "GitHub 저장소, 이슈 및 Pull Request 컨텍스트 검색",
                            "Pesquisar repositórios, issues e pull requests no GitHub",
                            "Поиск репозиториев, задач и Pull Request на GitHub",
                            "Buscar repositorios, issues y pull requests en GitHub",
                            "GitHub-Repos, Issues und Pull Requests durchsuchen",
                            "Rechercher dépôts, issues et pull requests sur GitHub",
                            "Cari repositori, issue, dan pull request di GitHub",
                            "ค้นหารีโพซิทอรี Issue และ Pull Request บน GitHub",
                            "Cerca repository, issue e pull request su GitHub",
                            "Przeszukuj repozytoria, zgłoszenia i pull requesty na GitHubie",
                            "البحث في مستودعات GitHub والمشكلات وطلبات السحب",
                            "Пошук репозиторіїв, проблем і pull request на GitHub",
                            "חיפוש מאגרים, תקלות ובקשות משיכה ב-GitHub",
                            "Cari repositori, isu dan permintaan tarik di GitHub"
                        ),
                        serverName: "github",
                        jsonSchemaString: "{\"properties\":{\"query\":{\"type\":\"string\",\"description\":\"Search query\"}},\"required\":[\"query\"]}"
                    ),
                    McpToolDefinition(
                        name: "get_file_contents",
                        description: Self.demoT(
                            "按分支与路径读取仓库源码文件内容",
                            "依分支與路徑讀取儲存庫原始碼檔案內容",
                            "Read file contents by branch and path from a repository",
                            "ブランチとパスを指定してリポジトリのソースファイルを読み取り",
                            "Depodaki kaynak dosya içeriğini branch ve yola göre okur",
                            "Đọc nội dung tệp mã nguồn theo nhánh và đường dẫn trong kho lưu trữ",
                            "브랜치와 경로를 지정해 저장소 소스 파일 내용 읽기",
                            "Ler conteúdo de arquivos por branch e caminho em um repositório",
                            "Чтение исходных файлов репозитория по ветке и пути",
                            "Leer archivos de un repositorio por rama y ruta",
                            "Dateiinhalte nach Branch und Pfad aus einem Repository lesen",
                            "Lire le contenu d'un fichier par branche et chemin dans un dépôt",
                            "Baca isi file sumber berdasarkan branch dan path di repositori",
                            "อ่านเนื้อหาไฟล์ซอร์สโค้ดตาม branch และ path ในรีโพซิทอรี",
                            "Leggi il contenuto di un file per Branch e percorso nel repository",
                            "Odczytaj zawartość pliku według Branch i ścieżki w repozytorium",
                            "قراءة محتوى ملف حسب Branch والمسار في المستودع",
                            "Читання вмісту файлу за гілкою та шляхом у репозиторії",
                            "קריאת תוכן קובץ לפי Branch ונתיב במאגר",
                            "Baca kandungan fail mengikut cabang dan laluan dalam repositori"
                        ),
                        serverName: "github",
                        jsonSchemaString: "{\"properties\":{\"owner\":{\"type\":\"string\"},\"repo\":{\"type\":\"string\"},\"path\":{\"type\":\"string\"}},\"required\":[\"owner\",\"repo\",\"path\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "github-mcp", version: "2.4.0"),
                instructions: Self.demoT(
                    "GitHub 仓库检索与 PR 协作工具集",
                    "GitHub 儲存庫檢索與 PR 協作工具組",
                    "GitHub repository search and pull request integration",
                    "GitHub リポジトリ検索および PR 連携ツールセット",
                    "GitHub depo arama ve PR entegrasyon araç seti",
                    "Bộ công cụ tìm kiếm kho lưu trữ và tích hợp PR trên GitHub",
                    "GitHub 저장소 검색 및 PR 연동 도구 모음",
                    "Conjunto de ferramentas de busca e integração de PR no GitHub",
                    "Инструменты поиска по GitHub и работы с Pull Request",
                    "Herramientas de búsqueda e integración de PR en GitHub",
                    "GitHub-Suche und Pull-Request-Werkzeuge",
                    "Outils de recherche GitHub et d'intégration des PR",
                    "Perangkat pencarian repositori dan integrasi PR GitHub",
                    "ชุดเครื่องมือค้นหารีโพและทำงานร่วมกับ PR บน GitHub",
                    "Strumenti di ricerca repository e integrazione PR su GitHub",
                    "Narzędzia wyszukiwania repozytoriów i integracji PR na GitHubie",
                    "أدوات البحث في مستودعات GitHub وتكامل PR",
                    "Інструменти пошуку репозиторіїв та інтеграції PR на GitHub",
                    "כלי חיפוש מאגרים ושילוב PR ב-GitHub",
                    "Alat carian repositori dan integrasi PR GitHub"
                )
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "weather", command: "uv run weather-server"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "get_current_weather",
                        description: Self.demoT(
                            "获取指定城市的当前实时天气情况",
                            "取得指定城市的目前即時天氣狀況",
                            "Fetch current weather conditions for a city",
                            "指定した都市の現在の天気情報を取得",
                            "Belirtilen şehir için anlık hava durumunu getirir",
                            "Lấy thông tin thời tiết hiện tại của thành phố được chỉ định",
                            "지정한 도시의 현재 실시간 날씨 정보 조회",
                            "Obter as condições climáticas atuais de uma cidade",
                            "Получение текущей погоды для указанного города",
                            "Consultar el clima actual de una ciudad",
                            "Aktuelle Wetterdaten für eine Stadt abrufen",
                            "Obtenir la météo en temps réel pour une ville donnée",
                            "Ambil informasi cuaca terkini untuk kota tertentu",
                            "ดึงข้อมูลสภาพอากาศแบบเรียลไทม์ของเมืองที่ระบุ",
                            "Ottieni le condizioni meteo attuali per una città",
                            "Pobierz aktualną pogodę dla wybranego miasta",
                            "جلب حالة الطقس الحالية لمدينة محددة",
                            "Отримати поточну погоду для вибраного міста",
                            "קבלת מזג האוויר הנוכחי עבור עיר נבחרת",
                            "Dapatkan cuaca semasa bagi bandar tertentu"
                        ),
                        serverName: "weather",
                        jsonSchemaString: "{\"properties\":{\"city\":{\"type\":\"string\",\"description\":\"City name\"}},\"required\":[\"city\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "weather-service", version: "1.2.0"),
                instructions: Self.demoT(
                    "全球实时与未来天气查询",
                    "全球即時與未來天氣查詢",
                    "Global real-time and forecast weather service",
                    "世界のリアルタイム天気・予報検索サービス",
                    "Küresel anlık hava durumu ve tahmin servisi",
                    "Dịch vụ tra cứu thời tiết trực tiếp và dự báo toàn cầu",
                    "글로벌 실시간 날씨 및 예보 조회 서비스",
                    "Serviço global de clima em tempo real e previsão",
                    "Глобальный сервис текущей погоды и прогнозов",
                    "Servicio global de clima en tiempo real y pronóstico",
                    "Globaler Echtzeit-Wetter- und Vorhersagedienst",
                    "Service mondial de météo en direct et prévisions",
                    "Layanan cuaca real-time dan prakiraan global",
                    "บริการตรวจสอบสภาพอากาศเรียลไทม์และพยากรณ์ทั่วโลก",
                    "Servizio globale meteo in tempo reale e previsioni",
                    "Globalna usługa aktualnej pogody i prognoz",
                    "خدمة عالمية للطقس الفوري والتوقعات",
                    "Глобальний сервіс поточної погоди та прогнозів",
                    "שירות עולמי למזג אוויר ותחזיות בזמן אמת",
                    "Perkhidmatan cuaca masa nyata dan ramalan global"
                )
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "postgres", command: "uvx mcp-postgres-readonly"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(
                        name: "explain_query",
                        description: Self.demoT(
                            "执行只读 EXPLAIN ANALYZE 查询计划诊断",
                            "執行唯讀 EXPLAIN ANALYZE 查詢計畫診斷",
                            "Run read-only EXPLAIN ANALYZE query plan diagnostics",
                            "読み取り専用の EXPLAIN ANALYZE 実行計画診断を実行",
                            "Salt okunur EXPLAIN ANALYZE sorgu planı tanılama çalıştırır",
                            "Chạy chẩn đoán kế hoạch truy vấn EXPLAIN ANALYZE chỉ đọc",
                            "읽기 전용 EXPLAIN ANALYZE 쿼리 실행 계획 진단 실행",
                            "Executar diagnóstico somente leitura de plano de consulta EXPLAIN ANALYZE",
                            "Диагностика плана запроса EXPLAIN ANALYZE только для чтения",
                            "Ejecutar diagnóstico de solo lectura EXPLAIN ANALYZE",
                            "Schreibgeschützte EXPLAIN-ANALYZE-Abfrageanalyse ausführen",
                            "Exécuter un diagnostic EXPLAIN ANALYZE en lecture seule",
                            "Jalankan diagnostik rencana kueri EXPLAIN ANALYZE baca-saja",
                            "รันการวิเคราะห์แผนคิวรี EXPLAIN ANALYZE แบบอ่านอย่างเดียว",
                            "Esegui diagnostica piano di query EXPLAIN ANALYZE in sola lettura",
                            "Uruchom diagnostykę planu zapytania EXPLAIN ANALYZE tylko do odczytu",
                            "تشغيل تشخيص خطة الاستعلام EXPLAIN ANALYZE للقراءة فقط",
                            "Запустити діагностику плану запиту EXPLAIN ANALYZE лише для читання",
                            "הרצת אבחון תוכנית שאילתה EXPLAIN ANALYZE לקריאה בלבד",
                            "Jalankan diagnostik pelan pertanyaan EXPLAIN ANALYZE baca sahaja"
                        ),
                        serverName: "postgres",
                        jsonSchemaString: "{\"properties\":{\"sql\":{\"type\":\"string\"}},\"required\":[\"sql\"]}"
                    )
                ],
                serverInfo: McpServerInfoDetail(name: "postgres-mcp", version: "1.8.0"),
                instructions: Self.demoT(
                    "PostgreSQL 只读 Schema 与执行计划排查",
                    "PostgreSQL 唯讀 Schema 與執行計畫排查",
                    "Read-only PostgreSQL schema and query-plan inspector",
                    "PostgreSQL 読み取り専用スキーマ＆実行計画インスペクター",
                    "Salt okunur PostgreSQL şema ve sorgu planı inceleyici",
                    "Trình kiểm tra schema và kế hoạch truy vấn PostgreSQL chỉ đọc",
                    "읽기 전용 PostgreSQL 스키마 및 실행 계획 점검기",
                    "Inspetor somente leitura de schema e plano de consulta PostgreSQL",
                    "Инспектор схем и планов запросов PostgreSQL (только чтение)",
                    "Inspector de solo lectura de esquemas y planes de consulta PostgreSQL",
                    "Schreibgeschützter PostgreSQL-Schema- und Abfrageplan-Inspektor",
                    "Inspecteur en lecture seule de schémas et plans PostgreSQL",
                    "Inspektor skema dan rencana kueri PostgreSQL baca-saja",
                    "ตัวตรวจสอบสคีมาและแผนคิวรี PostgreSQL แบบอ่านอย่างเดียว",
                    "Ispettore in sola lettura di schemi e piani di query PostgreSQL",
                    "Inspektor schematów i planów zapytań PostgreSQL tylko do odczytu",
                    "فاحص مخططات وخطط استعلام PostgreSQL للقراءة فقط",
                    "Інспектор схем і планів запитів PostgreSQL лише для читання",
                    "בודק סכימות ותוכניות שאילתה של PostgreSQL לקריאה בלבד",
                    "Pemeriksa skema dan pelan pertanyaan PostgreSQL baca sahaja"
                )
            )
        ]
        self.skills = [
            SkillInfo(
                name: "chart-generator",
                description: Self.demoT(
                    "自动化图表生成与多维度可视化分析",
                    "自動化圖表產生與多維度視覺化分析",
                    "Automated data visualization and chart rendering",
                    "自動グラフ生成と多次元データ可視化",
                    "Otomatik veri görselleştirme ve grafik oluşturma",
                    "Trực quan hóa dữ liệu và tạo biểu đồ tự động",
                    "자동 데이터 시각화 및 차트 생성",
                    "Visualização automatizada de dados e geração de gráficos",
                    "Автоматическая визуализация данных и построение графиков",
                    "Visualización automatizada de datos y creación de gráficos",
                    "Automatisierte Datenvisualisierung und Diagrammerstellung",
                    "Visualisation automatique de données et création de graphiques",
                    "Visualisasi data otomatis dan pembuatan grafik",
                    "สร้างกราฟและแสดงผลข้อมูลหลายมิติอัตโนมัติ",
                    "Visualizzazione automatica dei dati e creazione di grafici",
                    "Automatyczna wizualizacja danych i generowanie wykresów",
                    "تصور تلقائي للبيانات وإنشاء الرسوم البيانية",
                    "Автоматична візуалізація даних і побудова графіків",
                    "הדמיית נתונים אוטומטית ויצירת תרשימים",
                    "Visualisasi data automatik dan penjanaan carta"
                ),
                path: "builtin/skills/chart-generator/SKILL.md",
                content: Self.demoT(
                    "# Chart Generator\n自动根据输入数据渲染交互图表",
                    "# Chart Generator\n自動根據輸入資料繪製互動圖表",
                    "# Chart Generator\nRender interactive charts directly from structured datasets.",
                    "# Chart Generator\n構造化データからインタラクティブなグラフを自動描画します。",
                    "# Chart Generator\nYapılandırılmış veri kümelerinden doğrudan etkileşimli grafikler oluşturur.",
                    "# Chart Generator\nTự động kết xuất biểu đồ tương tác trực tiếp từ tập dữ liệu có cấu trúc.",
                    "# Chart Generator\n구조화된 데이터셋에서 인터랙티브 차트를 직접 렌더링합니다.",
                    "# Chart Generator\nRenderiza gráficos interativos diretamente a partir de dados estruturados.",
                    "# Chart Generator\nСоздаёт интерактивные графики напрямую из структурированных данных.",
                    "# Chart Generator\nGenera gráficos interactivos directamente desde datos estructurados.",
                    "# Chart Generator\nErzeugt interaktive Diagramme direkt aus strukturierten Daten.",
                    "# Chart Generator\nGénère des graphiques interactifs directement depuis des données structurées.",
                    "# Chart Generator\nMerender grafik interaktif langsung dari kumpulan data terstruktur.",
                    "# Chart Generator\nสร้างกราฟแบบโต้ตอบโดยตรงจากชุดข้อมูลที่มีโครงสร้าง",
                    "# Chart Generator\nGenera grafici interattivi direttamente da dataset strutturati.",
                    "# Chart Generator\nRenderuje interaktywne wykresy bezpośrednio ze zbiorów danych strukturalnych.",
                    "# Chart Generator\nعرض رسوم بيانية تفاعلية مباشرة من مجموعات البيانات المهيكلة.",
                    "# Chart Generator\nБудує інтерактивні графіки безпосередньо зі структурованих наборів даних.",
                    "# Chart Generator\nמציג תרשימים אינטראקטיביים ישירות מתוך מערכי נתונים מובנים.",
                    "# Chart Generator\nMemaparkan carta interaktif terus daripada set data berstruktur."
                )
            ),
            SkillInfo(
                name: "sql-inspector",
                description: Self.demoT(
                    "SQL 查询调优与执行计划诊断",
                    "SQL 查詢調校與執行計畫診斷",
                    "SQL query tuning and execution plan diagnostics",
                    "SQL クエリチューニングと実行計画診断",
                    "SQL sorgu optimizasyonu ve yürütme planı tanılama",
                    "Tối ưu hóa truy vấn SQL và chẩn đoán kế hoạch thực thi",
                    "SQL 쿼리 튜닝 및 실행 계획 진단",
                    "Otimização de consultas SQL e diagnóstico de planos de execução",
                    "Оптимизация SQL-запросов и анализ планов выполнения",
                    "Optimización de consultas SQL y diagnóstico de planes de ejecución",
                    "SQL-Abfrageoptimierung und Ausführungsplan-Diagnose",
                    "Optimisation de requêtes SQL et diagnostic des plans d'exécution",
                    "Optimasi kueri SQL dan diagnostik rencana eksekusi",
                    "ปรับแต่งคิวรี SQL และวินิจฉัยแผนการทำงาน",
                    "Ottimizzazione query SQL e diagnostica dei piani di esecuzione",
                    "Optymalizacja zapytań SQL i diagnostyka planów wykonania",
                    "تحسين استعلامات SQL وتشخيص خطط التنفيذ",
                    "Оптимізація запитів SQL і діагностика планів виконання",
                    "כוונון שאילתות SQL ואבחון תוכניות ביצוע",
                    "Penalaan pertanyaan SQL dan diagnostik pelan pelaksanaan"
                ),
                path: "builtin/skills/sql-inspector/SKILL.md",
                content: Self.demoT(
                    "# SQL Inspector\n分析 SQL 慢查询并提出索引优化方案",
                    "# SQL Inspector\n分析 SQL 慢查詢並提出索引最佳化方案",
                    "# SQL Inspector\nAnalyze slow SQL queries and recommend safe indexing strategies.",
                    "# SQL Inspector\nスロークエリを解析し、安全なインデックス最適化案を提案します。",
                    "# SQL Inspector\nYavaş SQL sorgularını analiz eder ve güvenli indeks stratejileri önerir.",
                    "# SQL Inspector\nPhân tích truy vấn SQL chậm và đề xuất chiến lược đánh chỉ mục an toàn.",
                    "# SQL Inspector\n느린 SQL 쿼리를 분석하고 안전한 인덱스 전략을 제안합니다.",
                    "# SQL Inspector\nAnalisa consultas SQL lentas e recomenda estratégias seguras de indexação.",
                    "# SQL Inspector\nАнализирует медленные SQL-запросы и предлагает безопасные индексы.",
                    "# SQL Inspector\nAnaliza consultas SQL lentas y recomienda estrategias seguras de indexación.",
                    "# SQL Inspector\nAnalysiert langsame SQL-Abfragen und empfiehlt sichere Indizes.",
                    "# SQL Inspector\nAnalyse les requêtes SQL lentes et recommande des index sûrs.",
                    "# SQL Inspector\nMenganalisis kueri SQL lambat dan menyarankan strategi indeks yang aman.",
                    "# SQL Inspector\nวิเคราะห์คิวรี SQL ที่ช้าและแนะนำแนวทางสร้างดัชนีอย่างปลอดภัย",
                    "# SQL Inspector\nAnalizza le query SQL lente e consiglia strategie di indicizzazione sicure.",
                    "# SQL Inspector\nAnalizuje wolne zapytania SQL i rekomenduje bezpieczne strategie indeksowania.",
                    "# SQL Inspector\nتحليل استعلامات SQL البطيئة واقتراح استراتيجيات فهرسة آمنة.",
                    "# SQL Inspector\nАналізує повільні SQL-запити та пропонує безпечні стратегії індексування.",
                    "# SQL Inspector\nמנתח שאילתות SQL איטיות ומציע אסטרטגיות אינדוקס בטוחות.",
                    "# SQL Inspector\nMenganalisis pertanyaan SQL perlahan dan mencadangkan strategi pengindeksan selamat."
                )
            ),
            SkillInfo(
                name: "swift-concurrency-audit",
                description: Self.demoT(
                    "Swift 6 并发模型与 Actor 隔离静态审查",
                    "Swift 6 並行模型與 Actor 隔離靜態審查",
                    "Swift 6 concurrency and actor-isolation audit workflow",
                    "Swift 6 並行処理モデルと Actor 分離の静的監査",
                    "Swift 6 eşzamanlılık ve Actor izolasyon denetimi",
                    "Kiểm tra tĩnh đồng thời Swift 6 và cô lập Actor",
                    "Swift 6 동시성 모델 및 Actor 격리 정적 감사",
                    "Auditoria estática de concorrência Swift 6 e isolamento de Actors",
                    "Статический аудит многопоточности Swift 6 и изоляции акторов",
                    "Auditoría estática de concurrencia Swift 6 y aislamiento de actores",
                    "Statisches Audit für Swift-6-Nebenläufigkeit und Actor-Isolation",
                    "Audit statique de la concurrence Swift 6 et de l'isolation des acteurs",
                    "Audit statis konkurensi Swift 6 dan isolasi Actor",
                    "ตรวจสอบความพร้อมกันของ Swift 6 และการแยก Actor แบบคงที่",
                    "Audit statico della concorrenza Swift 6 e isolamento degli Actor",
                    "Statyczny audyt współbieżności Swift 6 i izolacji aktorów",
                    "تدقيق ساكن لتزامن Swift 6 وعزل Actor",
                    "Статичний аудит конкурентності Swift 6 та ізоляції Actor",
                    "ביקורת סטטית של מקביליות Swift 6 ובידוד Actor",
                    "Audit statik keserentakan Swift 6 dan pengasingan Actor"
                ),
                path: "config/skills/swift-concurrency-audit/SKILL.md",
                content: Self.demoT(
                    "# Swift Concurrency Audit\n检查 @MainActor 隔离、Sendable 合规性与取消传递",
                    "# Swift Concurrency Audit\n檢查 @MainActor 隔離、Sendable 合規性與取消傳遞",
                    "# Swift Concurrency Audit\nVerify @MainActor isolation, Sendable conformance, and task cancellation.",
                    "# Swift Concurrency Audit\n@MainActor 分離・Sendable 準拠・キャンセル伝播を検証します。",
                    "# Swift Concurrency Audit\n@MainActor izolasyonunu, Sendable uyumluluğunu ve görev iptalini doğrular.",
                    "# Swift Concurrency Audit\nKiểm tra cô lập @MainActor, tuân thủ Sendable và lan truyền hủy tác vụ.",
                    "# Swift Concurrency Audit\n@MainActor 격리, Sendable 준수 및 작업 취소 전파를 검증합니다.",
                    "# Swift Concurrency Audit\nVerifica isolamento @MainActor, conformidade Sendable e cancelamento de tarefas.",
                    "# Swift Concurrency Audit\nПроверяет изоляцию @MainActor, соответствие Sendable и отмену задач.",
                    "# Swift Concurrency Audit\nVerifica aislamiento @MainActor, conformidad Sendable y cancelación de tareas.",
                    "# Swift Concurrency Audit\nPrüft @MainActor-Isolation, Sendable-Konformität und Task-Abbruch.",
                    "# Swift Concurrency Audit\nVérifie l'isolation @MainActor, la conformité Sendable et l'annulation des tâches.",
                    "# Swift Concurrency Audit\nMemverifikasi isolasi @MainActor, kepatuhan Sendable, dan pembatalan tugas.",
                    "# Swift Concurrency Audit\nตรวจสอบการแยก @MainActor ความสอดคล้องของ Sendable และการส่งต่อการยกเลิกงาน",
                    "# Swift Concurrency Audit\nVerifica isolamento @MainActor, conformità Sendable e cancellazione dei task.",
                    "# Swift Concurrency Audit\nWeryfikuje izolację @MainActor, zgodność z Sendable i propagację anulowania zadań.",
                    "# Swift Concurrency Audit\nالتحقق من عزل @MainActor وتوافق Sendable وانتشار إلغاء المهام.",
                    "# Swift Concurrency Audit\nПеревіряє ізоляцію @MainActor, сумісність із Sendable і поширення скасування завдань.",
                    "# Swift Concurrency Audit\nמאמת בידוד @MainActor, תאימות Sendable והתפשטות ביטול משימות.",
                    "# Swift Concurrency Audit\nMengesahkan pengasingan @MainActor, pematuhan Sendable dan penyebaran pembatalan tugas."
                )
            )
        ]
    }

    // MARK: - Phase 3 Helpers & Sheets

    private func toggleMcp(_ name: String, enabled: Bool) {
        guard let url = settings.gatewayURL else { return }
        togglingMcpNames.insert(name)
        Task {
            defer { togglingMcpNames.remove(name) }
            do {
                try await APIClient.shared.toggleMcpServer(serverName: name, enabled: enabled, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchMcpServerStates(baseURL: url) {
                    self.mcpServers = refreshed
                    CacheManager.shared.saveMcpServers(refreshed)
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func deleteMemoryItem(_ item: MemoryRuleItem) {
        guard let url = settings.gatewayURL else { return }
        Task {
            do {
                let updated = try await APIClient.shared.deleteMemory(path: item.path, item: item, baseURL: url)
                memories = updated
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func saveMemoryEditor() {
        guard let url = settings.gatewayURL else { return }
        let title = memTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        let content = memContent.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, !content.isEmpty else { return }
        isSavingMemory = true
        Task {
            defer { isSavingMemory = false }
            do {
                let updated = try await APIClient.shared.upsertMemory(
                    scope: memScope,
                    title: title,
                    content: content,
                    path: editingMemory?.path,
                    existingItem: editingMemory,
                    baseURL: url
                )
                memories = updated
                showMemoryEditor = false
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private func refreshAutomations() async {
        guard let url = settings.serverURL else { return }
        if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
            self.automations = refreshed.automations
            self.automationEvents = refreshed.events
        }
    }

    private func deleteAutomationItem(_ item: AutomationSidecarItem) {
        guard let url = settings.gatewayURL else { return }
        managingAutomationNames.insert(item.id)
        Task {
            defer { managingAutomationNames.remove(item.id) }
            do {
                try await APIClient.shared.deleteAutomation(sidecarId: item.id, baseURL: url)
                if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
                    automations = refreshed.automations
                    automationEvents = refreshed.events
                }
            } catch {
                actionErrorMessage = error.localizedDescription
            }
        }
    }

    private var memoryEditorSheet: some View {
        NavigationStack {
            Form {
                if editingMemory == nil {
                    Picker("作用域", selection: $memScope) {
                        Text("Agent 记忆").tag("memory")
                        Text("全局规则").tag("global")
                    }
                }
                Section("标题") {
                    TextField("规则或记忆标题", text: $memTitle)
                }
                Section("内容") {
                    TextEditor(text: $memContent)
                        .frame(minHeight: 160)
                }
            }
            .navigationTitle(editingMemory == nil ? String(localized: "新建记忆条目") : String(localized: "编辑记忆条目"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { showMemoryEditor = false }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(isSavingMemory ? String(localized: "保存中...") : String(localized: "保存")) {
                        saveMemoryEditor()
                    }
                    .disabled(isSavingMemory || memTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || memContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
        .presentationDetents([.medium, .large])
    }
}
