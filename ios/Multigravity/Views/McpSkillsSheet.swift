import SwiftUI

public struct McpSkillsSheet: View {
    @Environment(\.dismiss) var dismiss
    @State var settings = AppSettings.shared
    
    @State var selectedTab: Tab = .mcp
    @State var searchText: String = ""
    @State var isLoading: Bool = false
    @State var errorMessage: String? = nil
    
    @State var mcpServers: [McpServerState] = []
    @State var skills: [SkillInfo] = []
    @State var plugins: [CascadePluginItem] = []
    @State var pluginUpdates: [PluginUpdateItem] = []
    @State var pluginProviders: [PluginAuthProviderItem] = []
    @State var pluginPermissionGrants: [PluginPermissionGrantItem] = []
    @State var revokingGrantIds: Set<String> = []
    @State var upgradingPluginIds: Set<String> = []
    @State var dismissingUpdateIds: Set<String> = []
    @State var automations: [AutomationSidecarItem] = []
    @State var automationEvents: [AutomationEventItem] = []
    @State var backgroundTasks: [GlobalBackgroundTaskItem] = []
    
    @State var expandedServerNames: Set<String> = []
    @State var expandedErrorServerNames: Set<String> = []
    @State var expandedToolIds: Set<String> = []
    @State var viewingSkill: SkillInfo? = nil
    @State var activeSidecarLaunch: SidecarPanelLaunch? = nil
    @State var activeGlobalMcpAppTarget: HomeBottomPluginTarget? = nil
    @State var activeDevPreviewLaunch: DevPreviewLaunch? = nil
    @State var devPreviewPorts: [DevPreviewPortInfo] = []
    @State var isLoadingDevPreviewPorts: Bool = false
    @State var manualPreviewPortInput: String = ""
    @State var installingPluginIds: Set<String> = []
    @State var managingAutomationNames: Set<String> = []
    
    @State var expandedLogTaskIds: Set<String> = []
    @State var taskLogs: [String: String] = [:]
    @State var loadingLogTaskIds: Set<String> = []
    @State var stoppingTaskIds: Set<String> = []
    @State var copiedTaskId: String? = nil

    // Phase 3 State (MCP toggle, Agent Memories CRUD, Automation CRUD)
    @State var togglingMcpNames: Set<String> = []
    @State var memories: [MemoryRuleItem] = []
    @State var showMemoryEditor: Bool = false
    @State var editingMemory: MemoryRuleItem? = nil
    @State var pendingDeleteMemory: MemoryRuleItem? = nil
    @State var memScope: String = "memory"
    @State var memTitle: String = ""
    @State var memContent: String = ""
    @State var isSavingMemory: Bool = false
    @State var showCreateAutomation: Bool = false
    @State var pendingDeleteAutomation: AutomationSidecarItem? = nil
    struct AutomationNavSelection: Hashable {
        let sidecarId: String
        let openPromptEditor: Bool
    }
    @State var selectedAutomation: AutomationNavSelection? = nil
    @State var showStopAllTasksConfirm: Bool = false
    @State var pendingStopTask: GlobalBackgroundTaskItem? = nil
    @State var actionErrorMessage: String? = nil
    @State var noticeToastMessage: String? = nil
    @State var noticeToastSeq: Int = 0

    // Phase 4 State (Marketplace search, Plugin uninstall, Plugin/MCP OAuth)
    struct OAuthSheetContext: Identifiable {
        let id = UUID()
        let title: String
        let authUrl: String
        let isLoopbackCallback: Bool
        let mcpServerName: String?
    }
    @State var marketplaceItems: [MarketplaceItem] = []
    @State var isLoadingMarketplace: Bool = false
    @State var hasLoadedMarketplace: Bool = false
    @State var lastMarketplaceQuery: String? = nil
    @State var marketplaceErrorMessage: String? = nil
    @State var marketplaceDisabledReason: String? = nil
    @State var marketplaceDisabledFromPlugins: Bool = false
    @State var marketplaceRequestSeq: Int = 0
    @State var pendingDeletePlugin: CascadePluginItem? = nil
    @State var deletingPluginIds: Set<String> = []
    @State var oauthSheetContext: OAuthSheetContext? = nil
    @State var busyAuthKeys: Set<String> = []
    
    let currentConversationId: String?
    let browserConversationId: String?
    let hasActiveSwarm: Bool
    let swarmBrief: SwarmBrief?
    let isSwarmBannerVisible: Bool
    let onSelectConversation: ((String) -> Void)?
    let onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)?
    let onOpenSwarm: (() -> Void)?
    let onToggleSwarmBanner: (() -> Void)?
    let onAddElementQuote: ((String) -> Void)?

    var effectiveBrowserConversationId: String? {
        browserConversationId ?? currentConversationId
    }
    
    public enum Tab: String, CaseIterable, Identifiable {
        case mcp = "MCP"
        case skills = "技能"
        case plugins = "插件"
        case automations = "定时"
        case tasks = "任务"
        public var id: String { rawValue }

        var localizedTitle: LocalizedStringKey {
            switch self {
            case .mcp: return "MCP"
            case .skills: return "技能"
            case .plugins: return "插件"
            case .automations: return "定时"
            case .tasks: return "任务"
            }
        }
    }
    
    public init(
        initialTab: Tab = .mcp,
        currentConversationId: String? = nil,
        browserConversationId: String? = nil,
        hasActiveSwarm: Bool = false,
        swarmBrief: SwarmBrief? = nil,
        isSwarmBannerVisible: Bool = true,
        onSelectConversation: ((String) -> Void)? = nil,
        onTasksChanged: (([GlobalBackgroundTaskItem]) -> Void)? = nil,
        onOpenSwarm: (() -> Void)? = nil,
        onToggleSwarmBanner: (() -> Void)? = nil,
        onAddElementQuote: ((String) -> Void)? = nil
    ) {
        self._selectedTab = State(initialValue: initialTab)
        self._mcpServers = State(initialValue: CacheManager.shared.loadMcpServers())
        self._skills = State(initialValue: CacheManager.shared.loadSkills())
        self.currentConversationId = currentConversationId
        self.browserConversationId = browserConversationId
        self.hasActiveSwarm = hasActiveSwarm
        self.swarmBrief = swarmBrief
        self.isSwarmBannerVisible = isSwarmBannerVisible
        self.onSelectConversation = onSelectConversation
        self.onTasksChanged = onTasksChanged
        self.onOpenSwarm = onOpenSwarm
        self.onToggleSwarmBanner = onToggleSwarmBanner
        self.onAddElementQuote = onAddElementQuote
    }
    
    @ViewBuilder
    private func tabBarButton(_ tab: Tab, expandEqualWidth: Bool) -> some View {
        let isSelected = (selectedTab == tab)
        Button {
            if selectedTab != tab {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.18)) {
                    selectedTab = tab
                }
            }
        } label: {
            Text(tab.localizedTitle)
                .font(.system(size: 13, weight: isSelected ? .semibold : .medium))
                .foregroundColor(isSelected ? .primary : .secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .padding(.horizontal, expandEqualWidth ? 8 : 11)
                .padding(.vertical, 6)
                .frame(maxWidth: expandEqualWidth ? .infinity : nil)
                .background(
                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                        .fill(isSelected ? Color(uiColor: .systemBackground) : Color.clear)
                        .shadow(color: isSelected ? Color.black.opacity(0.08) : .clear, radius: 1.5, x: 0, y: 0.5)
                )
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .id(tab)
    }

    private var adaptiveTabBar: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 2) {
                ForEach(Tab.allCases) { tab in
                    tabBarButton(tab, expandEqualWidth: true)
                }
            }
            .padding(2.5)
            .background(
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .fill(Color(uiColor: .tertiarySystemFill))
            )

            ScrollViewReader { proxy in
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 2) {
                        ForEach(Tab.allCases) { tab in
                            tabBarButton(tab, expandEqualWidth: false)
                        }
                    }
                    .padding(2.5)
                    .background(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .fill(Color(uiColor: .tertiarySystemFill))
                    )
                }
                .onChange(of: selectedTab) { _, newTab in
                    withAnimation(.easeInOut(duration: 0.2)) {
                        proxy.scrollTo(newTab, anchor: .center)
                    }
                }
                .onAppear {
                    proxy.scrollTo(selectedTab, anchor: .center)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text("类别"))
    }

    private enum ActiveConfirmationDialog {
        case deletePlugin(CascadePluginItem)
        case deleteAutomation(AutomationSidecarItem)
        case stopAllTasks
        case stopTask(GlobalBackgroundTaskItem)
    }

    private enum ActiveAlert {
        case deleteMemory(MemoryRuleItem)
        case actionError(String)
    }

    private var activeConfirmationDialog: ActiveConfirmationDialog? {
        if let plugin = pendingDeletePlugin { return .deletePlugin(plugin) }
        if let item = pendingDeleteAutomation { return .deleteAutomation(item) }
        if showStopAllTasksConfirm { return .stopAllTasks }
        if let task = pendingStopTask { return .stopTask(task) }
        return nil
    }

    private var activeConfirmationTitle: String {
        switch activeConfirmationDialog {
        case .deletePlugin:
            return String(localized: "确认卸载插件？")
        case .deleteAutomation:
            return String(localized: "确认删除定时任务？")
        case .stopAllTasks:
            return String(localized: "停止全部后台任务？")
        case .stopTask(let task):
            return task.isDaemon ? String(localized: "停止常驻服务？") : String(localized: "停止后台任务？")
        case nil:
            return ""
        }
    }

    private var activeAlert: ActiveAlert? {
        if let item = pendingDeleteMemory { return .deleteMemory(item) }
        if let msg = actionErrorMessage { return .actionError(msg) }
        return nil
    }

    private var activeAlertTitle: String {
        switch activeAlert {
        case .deleteMemory:
            return String(localized: "确认删除记忆条目？")
        case .actionError:
            return String(localized: "操作失败")
        case nil:
            return ""
        }
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                // Adaptive segmented / scrollable tab strip (prevents 5-tab truncation in verbose locales)
                adaptiveTabBar
                .onChange(of: selectedTab) { _, newTab in
                    if newTab == .plugins && !hasLoadedMarketplace && !isLoadingMarketplace && marketplaceDisabledReason == nil {
                        Task { await loadMarketplace(query: searchText) }
                    } else if newTab == .tasks {
                        Task { await refreshDevPreviewPorts(forceRefresh: false) }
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
                    .refreshable {
                        if selectedTab == .mcp, !settings.isDemoMode, let url = settings.gatewayURL {
                            try? await APIClient.shared.refreshMcpServers(baseURL: url)
                        }
                        if selectedTab == .plugins {
                            marketplaceDisabledReason = nil
                            marketplaceDisabledFromPlugins = false
                        }
                        await loadData()
                        if selectedTab == .plugins && marketplaceDisabledReason == nil {
                            await loadMarketplace(query: searchText)
                        }
                    }
                }
            }
            // Detach the NavigationStack root VC's `.top` contentScrollView tracking so UIKit's
            // `_UINavigationControllerRefreshControlHost` does not reparent `List`'s `UIRefreshControl`
            // into `UINavigationBar` above the pinned `adaptiveTabBar` (which otherwise expands the
            // nav bar by 60pt, shoves the tab bar down with a blank white gap, and flickers/hides
            // the spinner while refreshing). Leave `.bottom` untouched for Liquid Glass search bar.
            .background(
                McpTopNavRefreshDetachBridge(selectedTab: selectedTab, isListVisible: !(isLoading && mcpServers.isEmpty && skills.isEmpty && backgroundTasks.isEmpty))
                    .frame(width: 0, height: 0)
                    .accessibilityHidden(true)
            )
            .modifier(McpSheetSearchableModifier(text: $searchText, prompt: searchPrompt))
            .onSubmit(of: .search) {
                if selectedTab == .plugins && marketplaceDisabledReason == nil {
                    Task { await loadMarketplace(query: searchText) }
                }
            }
            .onChange(of: searchText) { _, newValue in
                if selectedTab == .plugins,
                   marketplaceDisabledReason == nil,
                   newValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                   let prev = lastMarketplaceQuery, !prev.isEmpty {
                    Task { await loadMarketplace(query: "") }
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
            .mgyPresentPluginBoard(item: $activeSidecarLaunch) { launch in
                SidecarBrowserSheet(launch: launch)
            }
            .mgyPresentPluginBoard(item: $activeGlobalMcpAppTarget) { target in
                GlobalMcpAppSheet(target: target)
            }
            .sheet(item: $activeDevPreviewLaunch, onDismiss: {
                Task { await refreshDevPreviewPorts(forceRefresh: true) }
            }) { launch in
                DevPreviewSheet(
                    launch: launch,
                    onAddElementQuote: onAddElementQuote.map { callback in
                        { snippet in
                            activeDevPreviewLaunch = nil
                            dismiss()
                            callback(snippet)
                        }
                    }
                )
                    .presentationDetents([.large])
                    .presentationDragIndicator(.visible)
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
                    cascadeId: effectiveBrowserConversationId,
                    onCompleted: {
                        PluginCardCatalogCache.shared.invalidate()
                        Task { await loadData() }
                    }
                )
            }
            .confirmationDialog(
                activeConfirmationTitle,
                isPresented: Binding(
                    get: { activeConfirmationDialog != nil },
                    set: { presented in
                        if !presented {
                            switch activeConfirmationDialog {
                            case .deletePlugin:
                                pendingDeletePlugin = nil
                            case .deleteAutomation:
                                pendingDeleteAutomation = nil
                            case .stopAllTasks:
                                showStopAllTasksConfirm = false
                            case .stopTask:
                                pendingStopTask = nil
                            case nil:
                                break
                            }
                        }
                    }
                ),
                titleVisibility: .visible,
                presenting: activeConfirmationDialog
            ) { dialog in
                switch dialog {
                case .deletePlugin(let plugin):
                    Button("卸载", role: .destructive) {
                        uninstallPlugin(plugin)
                        pendingDeletePlugin = nil
                    }
                    Button("取消", role: .cancel) {
                        pendingDeletePlugin = nil
                    }
                case .deleteAutomation(let item):
                    Button("删除", role: .destructive) {
                        deleteAutomationItem(item)
                        pendingDeleteAutomation = nil
                    }
                    Button("取消", role: .cancel) {
                        pendingDeleteAutomation = nil
                    }
                case .stopAllTasks:
                    Button("全部停止", role: .destructive) {
                        let list = filteredBackgroundTasks
                        Task { await stopAllBackgroundTasks(list) }
                    }
                    Button("取消", role: .cancel) {}
                case .stopTask(let task):
                    Button(task.isDaemon ? String(localized: "停止服务") : String(localized: "确认停止"), role: .destructive) {
                        Task { await stopSingleTask(task) }
                        pendingStopTask = nil
                    }
                    Button("取消", role: .cancel) {
                        pendingStopTask = nil
                    }
                }
            } message: { dialog in
                switch dialog {
                case .deletePlugin(let plugin):
                    Text("将从电脑端移除插件「\(plugin.name)」。")
                case .deleteAutomation(let item):
                    Text("确定要删除定时任务「\(item.name)」吗？删除后将停止调度并移除该任务配置。")
                case .stopAllTasks:
                    Text("将终止当前列表中所有会话的运行命令与常驻守护进程，未保存的运行状态可能会中断。")
                case .stopTask(let task):
                    if task.isDaemon {
                        Text("「\(task.displayTitle)」为常驻守护任务，终止后对应本地服务或监听端口将下线。")
                    } else {
                        Text("确定要终止「\(task.displayTitle)」吗？")
                    }
                }
            }
            .task {
                await loadData()
                if selectedTab == .plugins && !hasLoadedMarketplace && !isLoadingMarketplace && marketplaceDisabledReason == nil {
                    await loadMarketplace(query: searchText)
                }
            }
        }
        .alert(
            activeAlertTitle,
            isPresented: Binding(
                get: { activeAlert != nil },
                set: { presented in
                    if !presented {
                        switch activeAlert {
                        case .deleteMemory:
                            pendingDeleteMemory = nil
                        case .actionError:
                            actionErrorMessage = nil
                        case nil:
                            break
                        }
                    }
                }
            ),
            presenting: activeAlert
        ) { alert in
            switch alert {
            case .deleteMemory(let item):
                Button("取消", role: .cancel) {
                    pendingDeleteMemory = nil
                }
                Button("删除", role: .destructive) {
                    deleteMemoryItem(item)
                    pendingDeleteMemory = nil
                }
            case .actionError:
                Button("确定", role: .cancel) {
                    actionErrorMessage = nil
                }
            }
        } message: { alert in
            switch alert {
            case .deleteMemory(let item):
                Text("确定要删除「\(item.title)」吗？这会同时删除电脑端对应的规则或记忆文件。")
            case .actionError(let msg):
                Text(msg)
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
    
    var searchPrompt: String {
        switch selectedTab {
        case .mcp: return String(localized: "搜索 MCP 服务或工具名称")
        case .skills: return String(localized: "搜索技能名称或描述")
        case .plugins: return String(localized: "搜索插件名称或描述")
        case .automations: return String(localized: "搜索定时任务或表达式")
        case .tasks: return String(localized: "搜索命令、会话标题或工作区")
        }
    }
    
    // MARK: - Error View
    
    func errorStateView(_ msg: String) -> some View {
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
    
    func loadData() async {
        isLoading = true
        defer { isLoading = false }
        errorMessage = nil
        
        // Offline Fallback when serverURL is missing
        if settings.serverURL == nil {
            applyDemoData()
            return
        }
        
        guard let url = settings.serverURL else {
            if mcpServers.isEmpty && skills.isEmpty {
                errorMessage = String(localized: "未连接网关")
            }
            return
        }
        
        let scopedCid: String? = {
            let trimmed = currentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            guard !trimmed.isEmpty, !trimmed.hasPrefix("local_draft_"), !trimmed.hasPrefix("draft_") else { return nil }
            return trimmed
        }()
        async let fetchTasks = try? APIClient.shared.fetchGlobalBackgroundTasks(baseURL: url)
        async let fetchMcp = try? APIClient.shared.fetchMcpServerStates(baseURL: url)
        async let fetchSkills = try? APIClient.shared.fetchAllSkills(baseURL: url, cascadeId: scopedCid)
        async let fetchPlugins = try? APIClient.shared.fetchPlugins(baseURL: url)
        async let fetchAutomations = try? APIClient.shared.fetchAutomations(baseURL: url)
        async let fetchMemories = try? APIClient.shared.fetchMemories(baseURL: url)
        
        let (tasksResult, mcpResult, skillsResult, pluginsResult, automationsResult, memoriesResult) = await (fetchTasks, fetchMcp, fetchSkills, fetchPlugins, fetchAutomations, fetchMemories)
        
        if let tasksResult {
            self.backgroundTasks = tasksResult
            self.onTasksChanged?(tasksResult)
        }
        Task { await refreshDevPreviewPorts(forceRefresh: true) }
        if let mcpResult {
            self.mcpServers = mcpResult
            CacheManager.shared.saveMcpServers(mcpResult)
        }
        if let skillsResult {
            self.skills = skillsResult
            if scopedCid == nil {
                CacheManager.shared.saveSkills(skillsResult)
            }
        }
        if let pluginsResult {
            applyPluginsResponse(pluginsResult)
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
    }
    
    static func demoT(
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

    func applyDemoData() {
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

    func toggleMcp(_ name: String, enabled: Bool) {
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

    func deleteMemoryItem(_ item: MemoryRuleItem) {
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

    func saveMemoryEditor() {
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

    func refreshAutomations() async {
        guard let url = settings.serverURL else { return }
        if let refreshed = try? await APIClient.shared.fetchAutomations(baseURL: url) {
            self.automations = refreshed.automations
            self.automationEvents = refreshed.events
        }
    }

    func deleteAutomationItem(_ item: AutomationSidecarItem) {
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

    var memoryEditorSheet: some View {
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

private struct McpSheetSearchableModifier: ViewModifier {
    @Binding var text: String
    let prompt: String

    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            content.searchable(text: $text, prompt: prompt)
        } else {
            // On iOS 17/18, the search bar lives in the top navigation bar. Keeping it always
            // displayed ensures it remains reachable when top contentScrollView tracking is detached.
            content.searchable(
                text: $text,
                placement: .navigationBarDrawer(displayMode: .always),
                prompt: prompt
            )
        }
    }
}

private struct McpTopNavRefreshDetachBridge: UIViewControllerRepresentable {
    let selectedTab: McpSkillsSheet.Tab
    let isListVisible: Bool

    final class DetachViewController: UIViewController {
        private var didDetachTopScrollView = false

        override func didMove(toParent parent: UIViewController?) {
            super.didMove(toParent: parent)
            detachTopContentScrollViewIfNeeded()
        }

        override func viewWillAppear(_ animated: Bool) {
            super.viewWillAppear(animated)
            detachTopContentScrollViewIfNeeded()
        }

        override func viewDidAppear(_ animated: Bool) {
            super.viewDidAppear(animated)
            detachTopContentScrollViewIfNeeded()
        }

        override func viewDidLayoutSubviews() {
            super.viewDidLayoutSubviews()
            detachTopContentScrollViewIfNeeded()
        }

        func detachTopContentScrollViewIfNeeded() {
            var cursor = parent
            while let hostVC = cursor {
                if let nav = hostVC.navigationController, nav.viewControllers.contains(hostVC) {
                    if !didDetachTopScrollView || hostVC.contentScrollView(for: .top) != nil {
                        hostVC.setContentScrollView(nil, for: .top)
                        didDetachTopScrollView = true
                    }
                    break
                }
                cursor = hostVC.parent
            }
        }
    }

    func makeUIViewController(context: Context) -> DetachViewController {
        let vc = DetachViewController()
        vc.view.isUserInteractionEnabled = false
        vc.view.backgroundColor = .clear
        return vc
    }

    func updateUIViewController(_ uiViewController: DetachViewController, context: Context) {
        uiViewController.detachTopContentScrollViewIfNeeded()
        DispatchQueue.main.async { [weak uiViewController] in
            uiViewController?.detachTopContentScrollViewIfNeeded()
        }
    }
}
