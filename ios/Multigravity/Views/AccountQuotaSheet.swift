import SwiftUI

public struct AccountQuotaSheet: View {
    @Environment(\.dismiss) var dismiss
    @Environment(\.colorScheme) var colorScheme
    @Environment(\.displayScale) var displayScale
    @Environment(\.scenePhase) var scenePhase
    @AppStorage("cockpit_email_masked") var isMasked: Bool = false
    @AppStorage("cockpit_quota_summary_family") var summaryFamilyRaw: String = QuotaSummaryFamily.gemini.rawValue
    @AppStorage("cockpit_tier_summary_mode") var tierSummaryModeRaw: String = TierQuotaSummaryDisplayMode.compact.rawValue
    @State var isTierSummaryStripExpanded: Bool = false
    @State var isTierSummarySettingExpanded: Bool = false
    @State var switchingAccountId: String? = nil
    @State var pendingSwitch: CockpitAccountQuota? = nil
    @State var showSwitchConfirm: Bool = false
    @State var isRefreshing: Bool = false
    @State var isSharingTokenHistory: Bool = false
    @State var errorMessage: String? = nil
    @State var alertTitle: String = String(localized: "操作失败")
    @State var paceDetailItem: WeeklyPaceDetailItem? = nil
    @State var selectedTab: Int = 0
    @State var selectedHeatmapDate: String? = nil
    @State var selectedChartType: TokenHistoryChartType
    @State var hasInitializedChartType: Bool
    @State var suppressNextChartPersist: Bool = false
    @State var showTokenHistoryShareSheet: Bool = false
    @State var showTokenPosterShareSheet: Bool = false
    @State var showAllModelsSheet: Bool = false
    @State var expandedInspectorModel: String? = nil
    @State var isCockpitGuideExpanded: Bool = false
    @State var copiedFeedbackText: String? = nil
    @State var autoSwitchResponse: AutoSwitchResponse? = nil
    @State var isAutoSwitchExpanded: Bool = false
    @State var isSavingAutoSwitch: Bool = false
    @State var quotaWarmupResponse: QuotaWarmupResponse? = nil
    @State var isQuotaWarmupExpanded: Bool = false
    @State var isSavingQuotaWarmup: Bool = false
    @State var isTriggeringQuotaWarmup: Bool = false
    @State var warmupManualFeedback: String? = nil
    @State var isAddingWarmupSlot: Bool = false
    @State var newWarmupSlotDate: Date = AccountQuotaSheet.dateFromHHMM("09:00")
    @State var pendingBankedResetAccount: CockpitAccountQuota? = nil
    @State var pendingBankedReset: BankedQuotaReset? = nil
    @State var pendingBankedResetTotalCount: Int = 0
    @State var pendingBankedResetRequestId: String = ""
    @State var isClaimingBankedReset: Bool = false
    @State var bankedResetClaimError: String? = nil
    @State var bankedResetRedeemedMessage: String? = nil
    @Binding public var quotaResponse: CockpitQuotaResponse?
    public let tokenHistory: TokenHistoryResponse?
    public let isLoadingTokenHistory: Bool
    public let onLoadTokenHistory: ((Bool) async -> Void)?
    public let onSwitch: ((String) async throws -> Void)?
    public let onClaimBankedReset: ((String, String) async throws -> CockpitQuotaResponse)?
    public let onRefresh: (() async throws -> Void)?
    public let onLazyRefresh: (() async -> Void)?
    public let onAppearFetch: (() async -> Void)?
    
    /// 是否显示账号切换按钮。网关会先退出电脑上的 Antigravity 再注入新账号。
    public let enableSwitchButton: Bool
    
    public init(
        quotaResponse: Binding<CockpitQuotaResponse?>,
        tokenHistory: TokenHistoryResponse? = nil,
        isLoadingTokenHistory: Bool = false,
        onLoadTokenHistory: ((Bool) async -> Void)? = nil,
        onSwitch: ((String) async throws -> Void)? = nil,
        onClaimBankedReset: ((String, String) async throws -> CockpitQuotaResponse)? = nil,
        onRefresh: (() async throws -> Void)? = nil,
        onLazyRefresh: (() async -> Void)? = nil,
        onAppearFetch: (() async -> Void)? = nil,
        enableSwitchButton: Bool = true,
        initialTab: Int = 0
    ) {
        self._quotaResponse = quotaResponse
        self.tokenHistory = tokenHistory
        self.isLoadingTokenHistory = isLoadingTokenHistory
        self.onLoadTokenHistory = onLoadTokenHistory
        self.onSwitch = onSwitch
        self.onClaimBankedReset = onClaimBankedReset
        self.onRefresh = onRefresh
        self.onLazyRefresh = onLazyRefresh
        self.onAppearFetch = onAppearFetch
        self.enableSwitchButton = enableSwitchButton
        self._selectedTab = State(initialValue: initialTab)
        if let history = tokenHistory {
            let resolved = TokenHistoryChartType.resolveDefault(
                savedRawValue: AppSettings.shared.tokenHistoryChartType,
                activeDays: history.summary.activeDays
            )
            self._selectedChartType = State(initialValue: resolved)
            self._hasInitializedChartType = State(initialValue: true)
        } else {
            let fallback = TokenHistoryChartType(rawValue: AppSettings.shared.tokenHistoryChartType) ?? .dailyBars
            self._selectedChartType = State(initialValue: fallback)
            self._hasInitializedChartType = State(initialValue: false)
        }
    }
    
    var currentAccount: CockpitAccountQuota? {
        quotaResponse?.currentAccount
    }
    
    var otherAccounts: [CockpitAccountQuota] {
        guard let all = quotaResponse?.accounts else { return [] }
        if let cur = currentAccount {
            return all.filter { $0.id != cur.id }
        }
        return all
    }

    var summaryFamily: QuotaSummaryFamily {
        QuotaSummaryFamily(rawValue: summaryFamilyRaw) ?? .gemini
    }

    var tierSummaryDisplayMode: TierQuotaSummaryDisplayMode {
        TierQuotaSummaryDisplayMode(rawValue: tierSummaryModeRaw) ?? .compact
    }

    var tierQuotaSummaries: [TierQuotaSummary] {
        quotaResponse?.tierQuotaSummaries(family: summaryFamily) ?? []
    }

    var hasMultiAccountTierSummary: Bool {
        quotaResponse?.hasMultiAccountTierSummary == true && !tierQuotaSummaries.isEmpty
    }
    
    var cockpitInstallHintCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 6) {
                Text("备用账号")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.secondary)
                Text("多账号联动")
                    .font(.system(size: 11))
                    .foregroundColor(.secondary.opacity(0.8))
            }
            .padding(.horizontal, 4)
            
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Label("未检测到 Cockpit Tools", systemImage: "info.circle")
                        .font(.system(size: 14, weight: .semibold))
                    Spacer()
                    Text("可选功能")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 4))
                }
                
                VStack(alignment: .leading, spacing: 4) {
                    Text("• 单账号用户无需配置，当前额度已正常监控。")
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                    Text("• 若需管理多个 Antigravity 账号并在手机上一键切号，可配合开源工具 Cockpit Tools 与网关联动。")
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                }
                
                HStack(spacing: 12) {
                    Button(action: {
                        UIPasteboard.general.string = "https://github.com/jlcodes99/cockpit-tools"
                        let generator = UINotificationFeedbackGenerator()
                        generator.notificationOccurred(.success)
                        copiedFeedbackText = "github"
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                            if copiedFeedbackText == "github" {
                                copiedFeedbackText = nil
                            }
                        }
                    }) {
                        Label(copiedFeedbackText == "github" ? String(localized: "已复制链接") : String(localized: "复制 GitHub 链接"),
                              systemImage: copiedFeedbackText == "github" ? "checkmark" : "link")
                            .font(.system(size: 12, weight: .medium))
                    }
                    
                    Button(action: {
                        UIPasteboard.general.string = "mgy cockpit"
                        let generator = UINotificationFeedbackGenerator()
                        generator.notificationOccurred(.success)
                        copiedFeedbackText = "cmd"
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                            if copiedFeedbackText == "cmd" {
                                copiedFeedbackText = nil
                            }
                        }
                    }) {
                        Label(copiedFeedbackText == "cmd" ? String(localized: "已复制命令") : String(localized: "复制 mgy cockpit 命令"),
                              systemImage: copiedFeedbackText == "cmd" ? "checkmark" : "terminal")
                            .font(.system(size: 12, weight: .medium))
                    }
                }
                
                Button(action: {
                    withAnimation(.easeInOut(duration: 0.2)) {
                        isCockpitGuideExpanded.toggle()
                    }
                }) {
                    HStack(spacing: 4) {
                        Text(isCockpitGuideExpanded ? String(localized: "收起配置步骤") : String(localized: "查看详细配置步骤"))
                            .font(.system(size: 11, weight: .medium))
                        Image(systemName: isCockpitGuideExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .foregroundColor(.secondary)
                }
                .buttonStyle(.plain)
                
                if isCockpitGuideExpanded {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("1. 下载安装：从 GitHub Releases 下载 Cockpit Tools 桌面端，在应用中添加/登录备用账号；")
                        Text("2. 网关联动：在网关电脑终端运行 mgy cockpit，按回车一键开启 HTTP 报表服务与 Token 并重启；")
                        Text("3. 手机刷新：在手机端下拉刷新，即可查看到所有备用账号的实时额度并自由切换。")
                    }
                    .font(.system(size: 11))
                    .foregroundColor(.secondary)
                    .lineSpacing(2)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(uiColor: .tertiarySystemGroupedBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 14))
        }
    }
    
    func maskEmail(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let domain = String(parts[1])
        
        func maskPart(_ str: String) -> String {
            let chars = Array(str)
            guard chars.count > 0 else { return "" }
            if chars.count == 1 { return String(chars[0]) + "*" }
            if chars.count == 2 { return String(chars[0]) + "*" + String(chars[1]) }
            let middleCount = chars.count - 2
            return String(chars[0]) + String(repeating: "*", count: middleCount) + String(chars[chars.count - 1])
        }
        
        if let dotIdx = domain.lastIndex(of: ".") {
            let domainName = String(domain[..<dotIdx])
            let domainExt = String(domain[dotIdx...])
            return "\(maskPart(local))@\(maskPart(domainName))\(domainExt)"
        }
        return "\(maskPart(local))@\(maskPart(domain))"
    }
    
    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                Picker("视图模式", selection: $selectedTab) {
                    Text("实时配额").tag(0)
                    Text("Token 历史").tag(1)
                }
                .pickerStyle(.segmented)
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(Color(uiColor: .systemGroupedBackground))

                ScrollViewReader { scrollProxy in
                ScrollView {
                    VStack(spacing: 18) {
                        if selectedTab == 1 {
                            tokenHistorySection
                        } else {
                            if hasMultiAccountTierSummary {
                                switch tierSummaryDisplayMode {
                                case .compact:
                                    tierSummaryCompactStrip(summaries: tierQuotaSummaries)
                                case .expanded:
                                    tierQuotaSummaryCard(summaries: tierQuotaSummaries)
                                case .off:
                                    EmptyView()
                                }
                            }

                            if let current = currentAccount {
                                VStack(alignment: .leading, spacing: 10) {
                                    let activeTitle = Text("当前使用账号")
                                        .font(.system(size: 13, weight: .semibold))
                                        .foregroundColor(.secondary)
                                        .textCase(.uppercase)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.78)
                                        .layoutPriority(1)

                                    let isAutoTightest = AppSettings.shared.selectedQuotaBucket == .auto
                                    let topBarPill = Button(action: {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        withAnimation(.easeInOut(duration: 0.18)) {
                                            AppSettings.shared.selectedQuotaBucket = isAutoTightest ? .gemini5h : .auto
                                        }
                                    }) {
                                        HStack(spacing: 3) {
                                            Image(systemName: isAutoTightest ? "sparkles" : "scope")
                                                .font(.system(size: 9.5, weight: .semibold))
                                            Text(isAutoTightest ? String(localized: "顶栏：自动最紧") : String(localized: "顶栏：手动固定"))
                                                .font(.system(size: 10.5, weight: .semibold))
                                                .lineLimit(1)
                                                .fixedSize(horizontal: true, vertical: false)
                                        }
                                        .foregroundColor(isAutoTightest ? .blue : .secondary)
                                        .padding(.horizontal, 7)
                                        .padding(.vertical, 3)
                                        .background(isAutoTightest ? Color.blue.opacity(0.14) : Color(uiColor: .tertiarySystemFill))
                                        .clipShape(Capsule())
                                    }
                                    .buttonStyle(.plain)

                                    let inUsePill = HStack(spacing: 4) {
                                        Circle()
                                            .fill(Color.blue)
                                            .frame(width: 6, height: 6)
                                        Text("使用中")
                                            .font(.system(size: 11, weight: .semibold))
                                            .foregroundColor(.blue)
                                            .lineLimit(1)
                                            .fixedSize(horizontal: true, vertical: false)
                                    }
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 3)
                                    .background(Color.blue.opacity(0.12))
                                    .clipShape(Capsule())

                                    ViewThatFits(in: .horizontal) {
                                        HStack(spacing: 6) {
                                            activeTitle
                                                .fixedSize(horizontal: true, vertical: false)
                                            Spacer(minLength: 4)
                                            topBarPill
                                            inUsePill
                                        }
                                        VStack(alignment: .leading, spacing: 6) {
                                            HStack(spacing: 6) {
                                                activeTitle
                                                Spacer(minLength: 4)
                                                inUsePill
                                            }
                                            HStack {
                                                Spacer(minLength: 0)
                                                topBarPill
                                            }
                                        }
                                    }
                                    .padding(.horizontal, 4)
                                    
                                    if let redeemed = bankedResetRedeemedMessage {
                                        HStack(spacing: 8) {
                                            Image(systemName: "checkmark.circle.fill")
                                                .font(.system(size: 14, weight: .semibold))
                                            Text(redeemed)
                                                .font(.system(size: 12.5, weight: .medium))
                                                .fixedSize(horizontal: false, vertical: true)
                                            Spacer(minLength: 4)
                                            Button {
                                                withAnimation(.easeOut(duration: 0.2)) {
                                                    bankedResetRedeemedMessage = nil
                                                }
                                            } label: {
                                                Image(systemName: "xmark")
                                                    .font(.system(size: 11, weight: .bold))
                                                    .padding(4)
                                            }
                                            .buttonStyle(.plain)
                                        }
                                        .foregroundColor(colorScheme == .dark ? Color(red: 74/255, green: 222/255, blue: 128/255) : Color(red: 22/255, green: 163/255, blue: 74/255))
                                        .padding(.horizontal, 12)
                                        .padding(.vertical, 9)
                                        .background(
                                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                                .fill(Color.green.opacity(colorScheme == .dark ? 0.14 : 0.10))
                                        )
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                                .stroke(Color.green.opacity(0.32), lineWidth: 0.8)
                                        )
                                    }

                                    accountCard(for: current, isCurrent: true)
                                }
                            }
                            
                            if quotaResponse?.needsCockpitInstall == true {
                                cockpitInstallHintCard
                            } else if !otherAccounts.isEmpty {
                                VStack(alignment: .leading, spacing: 10) {
                                    Text("备用账号 (\(otherAccounts.count))")
                                        .font(.system(size: 13, weight: .semibold))
                                        .foregroundColor(.secondary)
                                        .textCase(.uppercase)
                                        .padding(.horizontal, 4)
                                    
                                    ForEach(otherAccounts) { acc in
                                        accountCard(for: acc, isCurrent: false)
                                    }
                                }
                            }

                            VStack(spacing: 10) {
                                if quotaResponse?.needsCockpitInstall != true && !otherAccounts.isEmpty {
                                    autoSwitchSectionCard
                                }

                                quotaWarmupSectionCard
                                    .id("quotaWarmupCard")

                                if hasMultiAccountTierSummary {
                                    tierSummaryBottomSettingCard
                                        .id("tierSummarySettingCard")
                                }
                            }
                            
                            if let updated = quotaResponse?.updatedAt, updated > 0 {
                                let date = Date(timeIntervalSince1970: Double(updated) / 1000.0)
                                let timeStr = date.formatted(Date.FormatStyle(date: .omitted, time: .standard, locale: AppUILanguage.westernDigitLocale))
                                Text("配额数据更新于 \(timeStr)")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary.opacity(0.7))
                                    .padding(.top, 4)
                                    .id("quotaWarmupBottom")
                            } else {
                                Color.clear
                                    .frame(height: 1)
                                    .id("quotaWarmupBottom")
                            }
                        }
                    }
                    .padding(16)
                }
                .onChange(of: isQuotaWarmupExpanded) { _, expanded in
                    if expanded {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                            withAnimation(.easeInOut(duration: 0.25)) {
                                scrollProxy.scrollTo("quotaWarmupBottom", anchor: .bottom)
                            }
                        }
                    }
                }
                .onChange(of: quotaWarmupResponse?.config.enabled) { oldVal, newVal in
                    if newVal == true && oldVal != true && isQuotaWarmupExpanded {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.16) {
                            withAnimation(.easeInOut(duration: 0.28)) {
                                scrollProxy.scrollTo("quotaWarmupBottom", anchor: .bottom)
                            }
                        }
                    }
                }
                .onChange(of: isTierSummarySettingExpanded) { _, expanded in
                    if expanded {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                            withAnimation(.easeInOut(duration: 0.25)) {
                                scrollProxy.scrollTo("quotaWarmupBottom", anchor: .bottom)
                            }
                        }
                    }
                }
                }
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .navigationTitle("账户与配额")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    if selectedTab == 0 {
                        Button(action: {
                            isMasked.toggle()
                            AppSettings.shared.syncWidgetConfiguration()
                            AppSettings.shared.pushCockpitEmailMaskedToGateway(isMasked)
                        }) {
                            Image(systemName: isMasked ? "eye.slash.fill" : "eye.slash")
                                .font(.system(size: 15, weight: .medium))
                                .foregroundColor(isMasked ? .blue : .secondary)
                        }
                    } else {
                        Button(action: {
                            shareTokenPoster()
                        }) {
                            Image(systemName: "sparkles.rectangle.stack")
                                .font(.system(size: 15, weight: .semibold))
                        }
                        .accessibilityLabel("分享 Token 海报")
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSharingTokenHistory)
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if selectedTab == 0 {
                        Button(action: {
                            Task {
                                await performRefresh()
                            }
                        }) {
                            if #available(iOS 18.0, *) {
                                Image(systemName: "arrow.clockwise")
                                    .font(.system(size: 15, weight: .semibold))
                                    .symbolEffect(.rotate.clockwise, isActive: isRefreshing)
                            } else {
                                Image(systemName: "arrow.clockwise")
                                    .font(.system(size: 15, weight: .semibold))
                                    .rotationEffect(.degrees(isRefreshing ? 360 : 0))
                                    .animation(
                                        isRefreshing
                                            ? .linear(duration: 1).repeatForever(autoreverses: false)
                                            : .default,
                                        value: isRefreshing
                                    )
                            }
                        }
                        .disabled(isRefreshing || switchingAccountId != nil)
                    } else {
                        Button(action: {
                            shareTokenHistory()
                        }) {
                            if isLoadingTokenHistory || isSharingTokenHistory {
                                ProgressView()
                                    .controlSize(.small)
                            } else {
                                Image(systemName: "square.and.arrow.up")
                                    .font(.system(size: 15, weight: .semibold))
                            }
                        }
                        .accessibilityLabel("分享")
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSharingTokenHistory)
                    }
                }
            }
            .presentationDragIndicator(.visible)
            .task {
                await loadAutoSwitchConfig()
                await loadQuotaWarmupConfig()
                guard let onAppearFetch = onAppearFetch else { return }
                await onAppearFetch()
                while !Task.isCancelled {
                    try? await Task.sleep(nanoseconds: 5_000_000_000)
                    guard !Task.isCancelled else { break }
                    if scenePhase == .active {
                        await onAppearFetch()
                    }
                }
            }
            .task(id: selectedTab) {
                if selectedTab == 0 {
                    await onLazyRefresh?()
                    return
                }
                guard selectedTab == 1 else { return }
                await onLoadTokenHistory?(false)
                while !Task.isCancelled {
                    try? await Task.sleep(nanoseconds: 60_000_000_000)
                    guard !Task.isCancelled else { break }
                    if scenePhase == .active {
                        await onLoadTokenHistory?(false)
                    }
                }
            }
            .onChange(of: scenePhase) { _, newPhase in
                if newPhase == .active && selectedTab == 1 {
                    Task { await onLoadTokenHistory?(false) }
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
                if selectedTab == 1 {
                    Task { await onLoadTokenHistory?(false) }
                }
            }
            .alert(alertTitle, isPresented: Binding(get: { errorMessage != nil }, set: { if !$0 { errorMessage = nil } })) {
                Button("好", role: .cancel) { errorMessage = nil }
            } message: {
                if let msg = errorMessage {
                    Text(msg)
                }
            }
            .confirmationDialog(
                "确认切换账号",
                isPresented: $showSwitchConfirm,
                titleVisibility: .visible
            ) {
                Button("切换并重启桌面端") {
                    if let acc = pendingSwitch {
                        Task { await performSwitch(to: acc) }
                    }
                    pendingSwitch = nil
                }
                Button("取消", role: .cancel) {
                    pendingSwitch = nil
                }
            } message: {
                if let acc = pendingSwitch {
                    Text("切换到 \(acc.email) 将关闭并重启电脑上的桌面客户端。")
                } else {
                    Text("切换账号将关闭并重启电脑上的桌面客户端。")
                }
            }
            .sheet(item: $paceDetailItem) { item in
                WeeklyPaceDetailSheet(item: item)
                    .presentationDetents([.height(item.preferredSheetHeight), .large])
                    .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: $showTokenHistoryShareSheet) {
                if let history = tokenHistory {
                    let activeDate = selectedHeatmapDate
                        ?? history.dailyMatrix.last(where: { $0.total > 0 })?.date
                        ?? history.dailyMatrix.last?.date
                    let selectedRec = history.dailyMatrix.first(where: { $0.date == activeDate })
                    TokenHistoryShareCardSheet(
                        history: history,
                        selectedRecord: selectedRec,
                        chartType: selectedChartType
                    )
                }
            }
            .sheet(isPresented: $showTokenPosterShareSheet) {
                if let history = tokenHistory {
                    TokenPosterShareSheet(history: history)
                }
            }
            .sheet(isPresented: $showAllModelsSheet) {
                if let history = tokenHistory {
                    let allModels = history.resolvedModelSummary
                    if !allModels.isEmpty {
                        ModelUsageBreakdownSheet(
                            models: allModels,
                            fxRates: history.fxRates,
                            summary: history.summary,
                            displayCurrency: AppSettings.shared.displayCurrency
                        )
                            .presentationDetents([.large])
                            .presentationDragIndicator(.visible)
                    }
                }
            }
            .overlay {
                if let reset = pendingBankedReset, let acc = pendingBankedResetAccount {
                    bankedResetConfirmOverlay(account: acc, reset: reset)
                }
            }
        }
    }
    
    static func stripRedundantAlertTitlePrefix(_ message: String, title: String) -> String {
        let trimmedMsg = message.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedMsg.isEmpty, !trimmedTitle.isEmpty else { return trimmedMsg }
        guard let range = trimmedMsg.range(of: trimmedTitle, options: [.anchored, .caseInsensitive]) else {
            return trimmedMsg
        }
        var rest = String(trimmedMsg[range.upperBound...])
        let separators: Set<Character> = [":", "：", ".", "。", ",", "，", "-", "—", "–"]
        if let first = rest.first, separators.contains(first) {
            rest.removeFirst()
            let cleaned = rest.trimmingCharacters(in: .whitespacesAndNewlines)
            if !cleaned.isEmpty {
                return cleaned
            }
        }
        return trimmedMsg
    }

    func performRefresh() async {
        guard !isRefreshing else { return }
        isRefreshing = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        do {
            if let onRefresh = onRefresh {
                try await onRefresh()
            }
            UINotificationFeedbackGenerator().notificationOccurred(.success)
        } catch {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            let title = String(localized: "刷新配额失败")
            alertTitle = title
            errorMessage = Self.stripRedundantAlertTitlePrefix(error.localizedDescription, title: title)
        }
        isRefreshing = false
    }
    
    func performSwitch(to acc: CockpitAccountQuota) async {
        guard let onSwitch = onSwitch else { return }
        switchingAccountId = acc.id
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        do {
            try await onSwitch(acc.id)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
        } catch {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            let title = String(localized: "切换账号失败")
            alertTitle = title
            errorMessage = Self.stripRedundantAlertTitlePrefix(error.localizedDescription, title: title)
        }
        switchingAccountId = nil
    }
    
    private struct SummaryCapsuleButtonStyle: ButtonStyle {
        func makeBody(configuration: Configuration) -> some View {
            configuration.label
                .scaleEffect(configuration.isPressed ? 0.96 : 1.0)
                .animation(.easeOut(duration: 0.12), value: configuration.isPressed)
        }
    }

    private var tierSummaryModeBinding: Binding<TierQuotaSummaryDisplayMode> {
        Binding(
            get: { tierSummaryDisplayMode },
            set: { next in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.2)) {
                    tierSummaryModeRaw = next.rawValue
                }
            }
        )
    }

    @ViewBuilder
    private func tierSummaryModeContextMenu() -> some View {
        Picker(String(localized: "顶部档位汇总"), selection: tierSummaryModeBinding) {
            ForEach(TierQuotaSummaryDisplayMode.allCases, id: \.self) { mode in
                Text(mode.shortTitle).tag(mode)
            }
        }
    }

    @ViewBuilder
    private func segmentedSummaryBar(values: [Double], average: Double?, height: CGFloat = 4.5) -> some View {
        if values.count >= 2 && values.count <= 6 {
            HStack(spacing: 3) {
                ForEach(Array(values.enumerated()), id: \.offset) { _, val in
                    let segColor = colorForPercent(val)
                    GeometryReader { geo in
                        ZStack(alignment: .leading) {
                            Capsule()
                                .fill(Color.primary.opacity(0.09))
                            Capsule()
                                .fill(segColor)
                                .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(val / 100.0))))
                        }
                    }
                    .frame(height: height)
                }
            }
            .environment(\.layoutDirection, .leftToRight)
        } else {
            let accentColor = average.map { colorForPercent($0) } ?? .secondary
            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule()
                        .fill(Color.primary.opacity(0.09))
                    if let avg = average {
                        let ratio = max(0, min(1, avg / 100.0))
                        Capsule()
                            .fill(accentColor)
                            .frame(width: geo.size.width * CGFloat(ratio))
                    }
                }
            }
            .frame(height: height)
            .environment(\.layoutDirection, .leftToRight)
        }
    }

    @ViewBuilder
    func tierSummaryCompactStrip(summaries: [TierQuotaSummary]) -> some View {
        let freeCount = quotaResponse?.excludedFreeAccountCount ?? 0
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.easeInOut(duration: 0.2)) {
                        isTierSummaryStripExpanded.toggle()
                    }
                } label: {
                    HStack(spacing: 8) {
                        Image(systemName: "square.stack.3d.up.fill")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(summaryFamily == .gemini ? .blue : .orange)

                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                ForEach(summaries) { item in
                                    HStack(spacing: 4) {
                                        tierBadge(for: item.tier.rawValue)
                                            .fixedSize()
                                        Text("×\(item.accountCount)")
                                            .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                                            .foregroundColor(.secondary)
                                            .environment(\.locale, AppUILanguage.westernDigitLocale)
                                        Text(item.shortCompactText)
                                            .font(.system(size: 12, weight: .bold, design: .monospaced))
                                            .foregroundColor(item.shortAverage.map { colorForPercent($0) } ?? .secondary)
                                    }
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 3.5)
                                    .background(Color(uiColor: .tertiarySystemGroupedBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                                }
                            }
                        }

                        Image(systemName: isTierSummaryStripExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundColor(.secondary)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.easeInOut(duration: 0.16)) {
                        summaryFamilyRaw = (summaryFamily == .gemini ? QuotaSummaryFamily.claude : .gemini).rawValue
                    }
                } label: {
                    HStack(spacing: 3) {
                        Text(summaryFamily.rawValue)
                            .font(.system(size: 10.5, weight: .semibold))
                        Image(systemName: "arrow.left.arrow.right")
                            .font(.system(size: 8.5, weight: .bold))
                    }
                    .foregroundColor(summaryFamily == .gemini
                        ? (colorScheme == .dark ? Color(red: 96.0 / 255.0, green: 165.0 / 255.0, blue: 250.0 / 255.0) : Color(red: 37.0 / 255.0, green: 99.0 / 255.0, blue: 235.0 / 255.0))
                        : (colorScheme == .dark ? Color(red: 251.0 / 255.0, green: 191.0 / 255.0, blue: 36.0 / 255.0) : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)))
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4.5)
                    .background(Color(uiColor: .tertiarySystemFill))
                    .clipShape(Capsule())
                }
                .buttonStyle(SummaryCapsuleButtonStyle())
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)

            if isTierSummaryStripExpanded {
                Divider()
                    .opacity(0.5)
                    .padding(.horizontal, 12)

                VStack(alignment: .leading, spacing: 10) {
                    ForEach(Array(summaries.enumerated()), id: \.element.id) { index, item in
                        if index > 0 {
                            Divider()
                                .opacity(0.45)
                        }
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 6) {
                                tierBadge(for: item.tier.rawValue)
                                    .fixedSize()
                                Text(String(localized: "×\(item.accountCount) 账号", locale: AppUILanguage.westernDigitLocale))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundColor(.secondary)
                                Spacer(minLength: 4)
                                if let sAvg = item.shortAverage {
                                    let avgStr = AppUILanguage.formatPercent(sAvg.rounded(), decimals: 0)
                                    Text(String(localized: "5h均 \(avgStr)"))
                                        .font(.system(size: 10.5, design: .monospaced))
                                        .foregroundColor(.secondary)
                                }
                            }
                            HStack(spacing: 8) {
                                summaryMetricTile(
                                    label: String(localized: "5小时合计"),
                                    text: item.shortText,
                                    values: item.shortValues,
                                    average: item.shortAverage
                                )
                                summaryMetricTile(
                                    label: String(localized: "每周合计"),
                                    text: item.weekText,
                                    values: item.weekValues,
                                    average: item.weekAverage
                                )
                            }
                        }
                    }

                    if freeCount > 0 {
                        Text(String(localized: "含当前账号 · 未计入 \(freeCount) 个 FREE 账号", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 10.5))
                            .foregroundColor(.secondary.opacity(0.75))
                    }
                }
                .padding(12)
                .transition(.opacity)
            }
        }
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Color(uiColor: .secondarySystemGroupedBackground))
                .shadow(color: Color.black.opacity(0.03), radius: 4, x: 0, y: 1)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Color.primary.opacity(0.06), lineWidth: 0.5)
        )
        .contextMenu {
            tierSummaryModeContextMenu()
        }
    }

    @ViewBuilder
    func tierQuotaSummaryCard(summaries: [TierQuotaSummary]) -> some View {
        let freeCount = quotaResponse?.excludedFreeAccountCount ?? 0
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(String(localized: "档位余量汇总"))
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.secondary)
                    .lineLimit(1)

                Spacer(minLength: 6)

                HStack(spacing: 2) {
                    ForEach(QuotaSummaryFamily.allCases, id: \.self) { family in
                        let isSelected = summaryFamily == family
                        let selectedTextColor: Color = {
                            switch family {
                            case .gemini:
                                return colorScheme == .dark
                                    ? Color(red: 96.0 / 255.0, green: 165.0 / 255.0, blue: 250.0 / 255.0)
                                    : Color(red: 37.0 / 255.0, green: 99.0 / 255.0, blue: 235.0 / 255.0)
                            case .claude:
                                return colorScheme == .dark
                                    ? Color(red: 251.0 / 255.0, green: 191.0 / 255.0, blue: 36.0 / 255.0)
                                    : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
                            }
                        }()
                        Button {
                            guard summaryFamily != family else { return }
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.16)) {
                                summaryFamilyRaw = family.rawValue
                            }
                        } label: {
                            Text(family.rawValue)
                                .font(.system(size: 11.5, weight: isSelected ? .semibold : .medium))
                                .foregroundColor(isSelected ? selectedTextColor : .secondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 4)
                                .background(
                                    Capsule(style: .continuous)
                                        .fill(
                                            isSelected
                                                ? (colorScheme == .dark
                                                    ? Color.white.opacity(0.14)
                                                    : Color(uiColor: .secondarySystemGroupedBackground))
                                                : Color.clear
                                        )
                                        .shadow(
                                            color: isSelected && colorScheme != .dark
                                                ? Color.black.opacity(0.08)
                                                : Color.clear,
                                            radius: 2,
                                            x: 0,
                                            y: 1
                                        )
                                )
                                .contentShape(Capsule(style: .continuous))
                        }
                        .buttonStyle(SummaryCapsuleButtonStyle())
                    }
                }
                .padding(2.5)
                .background(
                    Capsule(style: .continuous)
                        .fill(Color(uiColor: .tertiarySystemFill))
                )
                .fixedSize()
            }
            .padding(.horizontal, 4)

            VStack(alignment: .leading, spacing: 10) {
                ForEach(Array(summaries.enumerated()), id: \.element.id) { index, item in
                    if index > 0 {
                        Divider()
                            .opacity(0.5)
                    }
                    VStack(alignment: .leading, spacing: 7) {
                        HStack(spacing: 6) {
                            tierBadge(for: item.tier.rawValue)
                                .fixedSize()
                            Text("×\(item.accountCount)")
                                .font(.system(size: 12, weight: .semibold, design: .monospaced))
                                .foregroundColor(.secondary)
                                .environment(\.locale, AppUILanguage.westernDigitLocale)
                            Spacer(minLength: 4)
                            if let sAvg = item.shortAverage, let wAvg = item.weekAverage {
                                let sStr = AppUILanguage.formatPercent(sAvg.rounded(), decimals: 0)
                                let wStr = AppUILanguage.formatPercent(wAvg.rounded(), decimals: 0)
                                Text(String(localized: "均值 5h \(sStr) · 周 \(wStr)"))
                                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                    .foregroundColor(.secondary.opacity(0.85))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.8)
                            }
                        }

                        HStack(spacing: 8) {
                            summaryMetricTile(
                                label: String(localized: "5小时合计"),
                                text: item.shortText,
                                values: item.shortValues,
                                average: item.shortAverage
                            )
                            summaryMetricTile(
                                label: String(localized: "每周合计"),
                                text: item.weekText,
                                values: item.weekValues,
                                average: item.weekAverage
                            )
                        }
                    }
                }

                if freeCount > 0 {
                    Text(String(localized: "含当前账号 · 未计入 \(freeCount) 个 FREE 账号", locale: AppUILanguage.westernDigitLocale))
                        .font(.system(size: 10.5))
                        .foregroundColor(.secondary.opacity(0.75))
                }
            }
            .padding(12)
            .background(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Color(uiColor: .secondarySystemGroupedBackground))
                    .shadow(color: Color.black.opacity(0.03), radius: 4, x: 0, y: 1)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Color.primary.opacity(0.06), lineWidth: 0.5)
            )
            .contextMenu {
                tierSummaryModeContextMenu()
            }
        }
    }

    @ViewBuilder
    private func summaryMetricTile(label: String, text: String, values: [Double], average: Double?) -> some View {
        let accentColor = average.map { colorForPercent($0) } ?? .secondary
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 4) {
                Text(label)
                    .font(.system(size: 10.5, weight: .medium))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Spacer(minLength: 2)
                Text(text)
                    .font(.system(size: 13.5, weight: .bold, design: .monospaced))
                    .foregroundColor(accentColor)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }

            segmentedSummaryBar(values: values, average: average, height: 4.5)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7.5)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Color(uiColor: .tertiarySystemGroupedBackground))
        )
    }

    @ViewBuilder
    var tierSummaryBottomSettingCard: some View {
        let mode = tierSummaryDisplayMode
        let isOn = mode != .off
        VStack(alignment: .leading, spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.2)) {
                    isTierSummarySettingExpanded.toggle()
                }
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: isOn ? "square.stack.3d.up.fill" : "square.stack.3d.up")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(isOn ? .blue : .secondary)
                    Text(String(localized: "顶部档位汇总"))
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.80)
                        .allowsTightening(true)
                    Spacer(minLength: 6)
                    Text(mode.shortTitle)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(isOn ? .blue : .secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background((isOn ? Color.blue : Color.secondary).opacity(0.12))
                        .clipShape(Capsule())
                    AccordionChevronImage(isExpanded: isTierSummarySettingExpanded, size: 11, weight: .semibold)
                        .foregroundColor(.secondary)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isTierSummarySettingExpanded {
                VStack(alignment: .leading, spacing: 10) {
                    Divider()
                        .opacity(0.55)

                    Picker(String(localized: "顶部档位汇总"), selection: tierSummaryModeBinding) {
                        ForEach(TierQuotaSummaryDisplayMode.allCases, id: \.self) { option in
                            Text(option.shortTitle).tag(option)
                        }
                    }
                    .pickerStyle(.segmented)

                    Text(String(localized: "默认「摘要条」仅占一行且支持点按临时展开；选「展开卡片」则常驻显示完整 5h 与每周分段余量；单账号模式自动隐藏。"))
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.top, 12)
                .transition(.opacity)
            }
        }
        .padding(14)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    @ViewBuilder
    func accountCard(for acc: CockpitAccountQuota, isCurrent: Bool) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            // Header: Email + Tier Badge + Switch button for non-current accounts
            HStack(spacing: 6) {
                let displayEmail = isMasked ? maskEmail(acc.email) : acc.email
                Text(displayEmail)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                
                tierBadge(for: acc.subscriptionTier)
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)
                
                Spacer(minLength: 4)
                
                if !isCurrent && enableSwitchButton && onSwitch != nil {
                    Button(action: {
                        pendingSwitch = acc
                        showSwitchConfirm = true
                    }) {
                        if switchingAccountId == acc.id {
                            ProgressView()
                                .progressViewStyle(CircularProgressViewStyle())
                                .scaleEffect(0.7)
                                .frame(width: 44, height: 22)
                        } else {
                            Text("切换")
                                .font(.system(size: 11, weight: .semibold))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                                .foregroundColor(.white)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 4)
                                .background(Color.blue)
                                .clipShape(Capsule())
                        }
                    }
                    .buttonStyle(.plain)
                    .layoutPriority(1)
                    .disabled(switchingAccountId != nil)
                }
            }
            
            Divider()
                .opacity(0.6)
            
            let isFree = acc.isFreeTier
            let resolvedSelectedKind = isCurrent
                ? acc.resolvedQuotaDisplay(preferred: AppSettings.shared.selectedQuotaBucket)?.kind
                : nil
            
            VStack(spacing: 10) {
                if isFree {
                    // Free 账号仅展示两个 weekly 数值：左 Gemini · Weekly，右 Claude · Weekly
                    LazyVGrid(columns: [
                        GridItem(.flexible(), spacing: 10),
                        GridItem(.flexible(), spacing: 10)
                    ], spacing: 10) {
                        metricCell(
                            title: "Gemini · Weekly",
                            bucket: acc.geminiWeekly,
                            tier: acc.subscriptionTier,
                            kind: .geminiWeekly,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .geminiWeekly
                        )
                        metricCell(
                            title: "Claude · Weekly",
                            bucket: acc.claudeWeekly,
                            tier: acc.subscriptionTier,
                            kind: .claudeWeekly,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .claudeWeekly
                        )
                    }
                } else {
                    // 4 Metrics Grid: 5h in left, Weekly in right, Gemini on top, Claude on bottom
                    LazyVGrid(columns: [
                        GridItem(.flexible(), spacing: 10),
                        GridItem(.flexible(), spacing: 10)
                    ], spacing: 10) {
                        // Row 1: Left Gemini · 5h, Right Gemini · Weekly
                        metricCell(
                            title: "Gemini · 5h",
                            bucket: acc.gemini5h,
                            tier: acc.subscriptionTier,
                            kind: .gemini5h,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .gemini5h
                        )
                        metricCell(
                            title: "Gemini · Weekly",
                            bucket: acc.geminiWeekly,
                            tier: acc.subscriptionTier,
                            kind: .geminiWeekly,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .geminiWeekly
                        )
                        
                        // Row 2: Left Claude · 5h, Right Claude · Weekly
                        metricCell(
                            title: "Claude · 5h",
                            bucket: acc.claude5h,
                            tier: acc.subscriptionTier,
                            kind: .claude5h,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .claude5h
                        )
                        metricCell(
                            title: "Claude · Weekly",
                            bucket: acc.claudeWeekly,
                            tier: acc.subscriptionTier,
                            kind: .claudeWeekly,
                            isCurrentAccount: isCurrent,
                            isSelected: isCurrent && resolvedSelectedKind == .claudeWeekly
                        )
                    }
                }
            }

            let resets = acc.activeBankedResets
            if !resets.isEmpty {
                Divider()
                    .opacity(0.6)
                if isCurrent && onClaimBankedReset != nil {
                    BankedResetsVaultSectionView(
                        resets: resets,
                        isClaiming: isClaimingBankedReset,
                        onTapUseReset: { target, totalCount in
                            pendingBankedResetAccount = acc
                            pendingBankedReset = target
                            pendingBankedResetTotalCount = totalCount
                            pendingBankedResetRequestId = UUID().uuidString.lowercased()
                            bankedResetClaimError = nil
                        }
                    )
                } else {
                    bankedResetsSection(resets)
                }
            }
        }
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Color(uiColor: .secondarySystemGroupedBackground))
                .shadow(color: Color.black.opacity(0.03), radius: 4, x: 0, y: 1)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(isCurrent ? Color.blue.opacity(0.35) : Color.primary.opacity(0.06), lineWidth: isCurrent ? 1.5 : 0.5)
        )
    }

    struct BankedResetTicketShape: Shape {
        let cornerRadius: CGFloat
        let stubWidth: CGFloat
        let notchRadius: CGFloat

        func path(in rect: CGRect) -> Path {
            let r = min(cornerRadius, min(rect.width, rect.height) / 2)
            let nr = min(notchRadius, rect.height / 3)
            let minCutX = rect.minX + r + nr + 2
            let maxCutX = rect.maxX - r - nr - 2
            let cutX = min(max(rect.maxX - stubWidth, minCutX), maxCutX)

            var p = Path()
            p.move(to: CGPoint(x: rect.minX + r, y: rect.minY))
            p.addLine(to: CGPoint(x: cutX - nr, y: rect.minY))
            p.addArc(
                center: CGPoint(x: cutX, y: rect.minY),
                radius: nr,
                startAngle: .degrees(180),
                endAngle: .degrees(0),
                clockwise: true
            )
            p.addLine(to: CGPoint(x: rect.maxX - r, y: rect.minY))
            p.addArc(
                center: CGPoint(x: rect.maxX - r, y: rect.minY + r),
                radius: r,
                startAngle: .degrees(-90),
                endAngle: .degrees(0),
                clockwise: false
            )
            p.addLine(to: CGPoint(x: rect.maxX, y: rect.maxY - r))
            p.addArc(
                center: CGPoint(x: rect.maxX - r, y: rect.maxY - r),
                radius: r,
                startAngle: .degrees(0),
                endAngle: .degrees(90),
                clockwise: false
            )
            p.addLine(to: CGPoint(x: cutX + nr, y: rect.maxY))
            p.addArc(
                center: CGPoint(x: cutX, y: rect.maxY),
                radius: nr,
                startAngle: .degrees(0),
                endAngle: .degrees(180),
                clockwise: true
            )
            p.addLine(to: CGPoint(x: rect.minX + r, y: rect.maxY))
            p.addArc(
                center: CGPoint(x: rect.minX + r, y: rect.maxY - r),
                radius: r,
                startAngle: .degrees(90),
                endAngle: .degrees(180),
                clockwise: false
            )
            p.addLine(to: CGPoint(x: rect.minX, y: rect.minY + r))
            p.addArc(
                center: CGPoint(x: rect.minX + r, y: rect.minY + r),
                radius: r,
                startAngle: .degrees(180),
                endAngle: .degrees(270),
                clockwise: false
            )
            p.closeSubpath()
            return p
        }
    }

    struct BankedResetPerforationLine: Shape {
        let cornerRadius: CGFloat
        let stubWidth: CGFloat
        let notchRadius: CGFloat

        func path(in rect: CGRect) -> Path {
            let r = min(cornerRadius, min(rect.width, rect.height) / 2)
            let nr = min(notchRadius, rect.height / 3)
            let minCutX = rect.minX + r + nr + 2
            let maxCutX = rect.maxX - r - nr - 2
            let cutX = min(max(rect.maxX - stubWidth, minCutX), maxCutX)

            var p = Path()
            let topY = rect.minY + nr + 1
            let botY = max(topY, rect.maxY - nr - 1)
            p.move(to: CGPoint(x: cutX, y: topY))
            p.addLine(to: CGPoint(x: cutX, y: botY))
            return p
        }
    }

    @ViewBuilder
    func bankedResetsSection(_ resets: [BankedQuotaReset]) -> some View {
        let isDark = colorScheme == .dark
        let tealAccent = isDark
            ? Color(red: 20.0 / 255.0, green: 184.0 / 255.0, blue: 166.0 / 255.0)
            : Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
        let amberWarn = isDark
            ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
        let stubWidth: CGFloat = 80
        let notchRadius: CGFloat = 5
        let ticketShape = BankedResetTicketShape(
            cornerRadius: 10,
            stubWidth: stubWidth,
            notchRadius: notchRadius
        )
        let perforationLine = BankedResetPerforationLine(
            cornerRadius: 10,
            stubWidth: stubWidth,
            notchRadius: notchRadius
        )

        VStack(alignment: .leading, spacing: 6) {
            ForEach(Array(resets.enumerated()), id: \.offset) { _, card in
                let isReady = card.effectiveClaimable
                let isReadySoon = isReady && card.isExpiringSoon
                let stubAccent: Color = isReadySoon ? amberWarn : (isReady ? tealAccent : .secondary)
                let stubFill: Color = isReadySoon
                    ? amberWarn.opacity(isDark ? 0.15 : 0.12)
                    : (isReady ? tealAccent.opacity(isDark ? 0.15 : 0.11) : Color.clear)
                let borderColor: Color = isReadySoon
                    ? amberWarn.opacity(isDark ? 0.44 : 0.40)
                    : (isReady ? tealAccent.opacity(isDark ? 0.38 : 0.34) : Color.primary.opacity(isDark ? 0.08 : 0.09))
                let dashColor: Color = isReadySoon
                    ? amberWarn.opacity(0.45)
                    : (isReady ? tealAccent.opacity(isDark ? 0.42 : 0.36) : Color.primary.opacity(0.16))
                let pills = card.scopePills

                HStack(spacing: 0) {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(alignment: .center, spacing: 6) {
                            Text(card.resolvedTitle)
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .truncationMode(.tail)

                            Spacer(minLength: 4)

                            if let exp = card.formattedExpireLabel {
                                HStack(spacing: 2.5) {
                                    if card.isExpiringSoon {
                                        Image(systemName: "clock")
                                            .font(.system(size: 9.5, weight: .semibold))
                                    }
                                    Text(exp)
                                        .font(.system(size: 10, weight: card.isExpiringSoon ? .bold : .medium))
                                        .lineLimit(1)
                                }
                                .foregroundColor(card.isExpiringSoon ? amberWarn : .secondary)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(1)
                            }
                        }

                        if !pills.isEmpty {
                            HStack(spacing: 4) {
                                ForEach(Array(pills.enumerated()), id: \.offset) { idx, pill in
                                    Text(pill)
                                        .font(.system(size: 10, weight: idx == 0 ? .semibold : .medium))
                                        .foregroundColor(idx == 0 ? Color.primary.opacity(0.86) : .secondary)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(Color(uiColor: .tertiarySystemFill))
                                        .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                                }
                            }
                        }
                    }
                    .padding(.leading, 11)
                    .padding(.trailing, 10)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)

                    VStack(spacing: 2) {
                        Text("×\(card.remainingCount)")
                            .font(.system(size: 15.5, weight: .heavy, design: .rounded))
                            .monospacedDigit()
                            .foregroundColor(stubAccent)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)

                        Text(card.statusLabel)
                            .font(.system(size: 9.5, weight: .semibold))
                            .foregroundColor(stubAccent)
                            .lineLimit(1)
                            .minimumScaleFactor(0.68)
                            .allowsTightening(true)
                    }
                    .padding(.horizontal, 5)
                    .padding(.vertical, 7)
                    .frame(width: stubWidth)
                    .frame(maxHeight: .infinity)
                    .background(stubFill)
                }
                .fixedSize(horizontal: false, vertical: true)
                .background(Color(uiColor: .tertiarySystemGroupedBackground))
                .clipShape(ticketShape)
                .overlay(
                    perforationLine
                        .stroke(dashColor, style: StrokeStyle(lineWidth: 1, dash: [3, 2.5]))
                )
                .overlay(
                    ticketShape
                        .stroke(borderColor, lineWidth: isReady ? 0.9 : 0.6)
                )
            }
        }
    }

    @ViewBuilder
    func bankedResetConfirmOverlay(account: CockpitAccountQuota, reset: BankedQuotaReset) -> some View {
        let isDark = colorScheme == .dark
        let tealAccent = isDark
            ? Color(red: 20.0 / 255.0, green: 184.0 / 255.0, blue: 166.0 / 255.0)
            : Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
        let amberWarn = isDark
            ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
        let scopeLabel = reset.formattedBuckets ?? String(localized: "全部额度")
        let remAfter = max(0, pendingBankedResetTotalCount - 1)
        let hasSpare = reset.hasQuotaToSpare(in: account)
        let expClause: String = {
            if let mmdd = reset.formattedExpireDateOnly {
                return String(localized: "，\(mmdd) 过期")
            }
            return ""
        }()
        let remText = remAfter > 0
            ? String(localized: "剩余 \(remAfter) 张", locale: AppUILanguage.westernDigitLocale)
            : String(localized: "无剩余重置券")

        ZStack {
            Color.black.opacity(0.48)
                .ignoresSafeArea()
                .onTapGesture {
                    if !isClaimingBankedReset {
                        pendingBankedReset = nil
                        pendingBankedResetAccount = nil
                        bankedResetClaimError = nil
                    }
                }

            VStack(alignment: .leading, spacing: 12) {
                Text("使用 1 张额度重置券？")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundColor(.primary)

                Text("将消耗最早过期的「\(reset.resolvedTitle)」\(expClause)，把 \(scopeLabel) 立即恢复至 100%。核销后\(remText)。")
                    .font(.system(size: 13.5))
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)

                if hasSpare {
                    HStack(alignment: .top, spacing: 7) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 13))
                            .foregroundColor(amberWarn)
                            .padding(.top, 1)
                        Text("当前仍有 ≥20% 剩余额度，核销后未用完的额度不会结转。")
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundColor(amberWarn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .fill(amberWarn.opacity(isDark ? 0.14 : 0.10))
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .stroke(amberWarn.opacity(0.36), lineWidth: 0.8)
                    )
                }

                if let err = bankedResetClaimError {
                    Text(err)
                        .font(.system(size: 12.5))
                        .foregroundColor(.red)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(
                            RoundedRectangle(cornerRadius: 9, style: .continuous)
                                .fill(Color.red.opacity(0.10))
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 9, style: .continuous)
                                .stroke(Color.red.opacity(0.30), lineWidth: 0.8)
                        )
                }

                HStack(spacing: 10) {
                    Button {
                        pendingBankedReset = nil
                        pendingBankedResetAccount = nil
                        bankedResetClaimError = nil
                    } label: {
                        Text("取消")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isClaimingBankedReset)

                    Button {
                        Task {
                            await performClaimBankedReset(reset: reset, scopeLabel: scopeLabel)
                        }
                    } label: {
                        HStack(spacing: 6) {
                            if isClaimingBankedReset {
                                ProgressView()
                                    .tint(.white)
                                    .scaleEffect(0.8)
                            }
                            Text(isClaimingBankedReset ? String(localized: "重置中...") : String(localized: "确认重置"))
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundColor(.white)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                        .background(tealAccent.opacity(isClaimingBankedReset ? 0.65 : 1.0))
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isClaimingBankedReset)
                }
                .padding(.top, 2)
            }
            .padding(18)
            .background(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(Color(uiColor: .secondarySystemGroupedBackground))
                    .shadow(color: Color.black.opacity(0.28), radius: 20, x: 0, y: 8)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
            )
            .padding(.horizontal, 24)
        }
        .transition(.opacity)
    }

    @MainActor
    func performClaimBankedReset(reset: BankedQuotaReset, scopeLabel: String) async {
        guard let onClaimBankedReset, !isClaimingBankedReset else { return }
        isClaimingBankedReset = true
        bankedResetClaimError = nil
        defer { isClaimingBankedReset = false }

        do {
            let updated = try await onClaimBankedReset(reset.resetId, pendingBankedResetRequestId)
            quotaResponse = updated
            pendingBankedReset = nil
            pendingBankedResetAccount = nil
            bankedResetClaimError = nil
            bankedResetRedeemedMessage = String(localized: "已核销「\(reset.resolvedTitle)」，\(scopeLabel) 已恢复至 100%")
            let gen = UINotificationFeedbackGenerator()
            gen.notificationOccurred(.success)
        } catch {
            let raw = error.localizedDescription.trimmingCharacters(in: .whitespacesAndNewlines)
            bankedResetClaimError = raw.isEmpty ? String(localized: "暂时无法重置额度，请稍后重试。") : raw
            await onAppearFetch?()
        }
    }
    
    func carbonAuroraGradientColors(isDark: Bool) -> [Color] {
        // Aligned with Android AccountQuotaSheet & AGENTS.md §9 (Sky / Indigo / Teal, no magenta)
        isDark
            ? [
                Color(red: 56.0 / 255.0, green: 189.0 / 255.0, blue: 248.0 / 255.0),
                Color(red: 99.0 / 255.0, green: 102.0 / 255.0, blue: 241.0 / 255.0),
                Color(red: 45.0 / 255.0, green: 212.0 / 255.0, blue: 191.0 / 255.0)
            ]
            : [
                Color(red: 37.0 / 255.0, green: 99.0 / 255.0, blue: 235.0 / 255.0),
                Color(red: 79.0 / 255.0, green: 70.0 / 255.0, blue: 229.0 / 255.0),
                Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
            ]
    }
    
    @ViewBuilder
    func tierBadge(for rawTier: String?) -> some View {
        let tier = rawTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() ?? ""
        if tier == "ULTRA" {
            Text("ULTRA")
                .font(.system(size: 9.5, weight: .heavy))
                .tracking(0.5)
                .foregroundColor(.white)
                .shadow(color: Color(red: 124.0 / 255.0, green: 45.0 / 255.0, blue: 18.0 / 255.0).opacity(0.35), radius: 1, x: 0, y: 0.8)
                .padding(.horizontal, 6)
                .padding(.vertical, 2.5)
                .background(
                    LinearGradient(
                        colors: [
                            Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0),
                            Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0),
                            Color(red: 234.0 / 255.0, green: 88.0 / 255.0, blue: 12.0 / 255.0)
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
        } else if tier == "PRO" {
            Text("PRO")
                .font(.system(size: 9.5, weight: .bold))
                .tracking(0.4)
                .foregroundColor(.white)
                .padding(.horizontal, 6)
                .padding(.vertical, 2.5)
                .background(
                    LinearGradient(
                        colors: [
                            Color(red: 29.0 / 255.0, green: 78.0 / 255.0, blue: 216.0 / 255.0),
                            Color(red: 14.0 / 255.0, green: 165.0 / 255.0, blue: 165.0 / 255.0)
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
        } else if tier == "FREE" {
            Text("FREE")
                .font(.system(size: 9.5, weight: .bold))
                .tracking(0.4)
                .foregroundColor(.secondary)
                .padding(.horizontal, 6)
                .padding(.vertical, 2.5)
                .background(Color.secondary.opacity(0.16))
                .overlay(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .stroke(Color.secondary.opacity(0.32), lineWidth: 0.5)
                )
                .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
        }
    }
    
    @ViewBuilder
    func metricCell(
        title: String,
        bucket: CockpitQuotaBucket?,
        isArgon: Bool = false,
        isCarbon: Bool = false,
        tier: String? = nil,
        kind: QuotaBucketKind? = nil,
        isCurrentAccount: Bool = false,
        isSelected: Bool = false
    ) -> some View {
        let percent = bucket?.remainingPercent ?? 0.0
        let isDark = colorScheme == .dark
        let argonAccent = isDark
            ? Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
        let carbonAccent = isDark
            ? Color(red: 129.0 / 255.0, green: 140.0 / 255.0, blue: 248.0 / 255.0)
            : Color(red: 79.0 / 255.0, green: 70.0 / 255.0, blue: 229.0 / 255.0)
        let carbonAuroraColors = carbonAuroraGradientColors(isDark: isDark)
        let carbonTitleColors: [Color] = isDark
            ? [
                Color(red: 56.0 / 255.0, green: 189.0 / 255.0, blue: 248.0 / 255.0),
                Color(red: 129.0 / 255.0, green: 140.0 / 255.0, blue: 248.0 / 255.0),
                Color(red: 45.0 / 255.0, green: 212.0 / 255.0, blue: 191.0 / 255.0)
            ]
            : [
                Color(red: 37.0 / 255.0, green: 99.0 / 255.0, blue: 235.0 / 255.0),
                Color(red: 79.0 / 255.0, green: 70.0 / 255.0, blue: 229.0 / 255.0),
                Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
            ]
        let isSpecial = isArgon || isCarbon
        let color: Color = {
            if isCarbon {
                return percent <= 20.0 ? Color.red : carbonAccent
            } else if isArgon {
                return percent <= 20.0 ? Color.red : argonAccent
            } else {
                return colorForPercent(percent)
            }
        }()
        
        let isPaceSupported = title.localizedCaseInsensitiveContains("Weekly") ||
            title.localizedCaseInsensitiveContains("5h") ||
            isArgon ||
            isCarbon ||
            title.localizedCaseInsensitiveContains("Argon") ||
            title.localizedCaseInsensitiveContains("Carbon")
        let paceInfo = isPaceSupported ? bucket?.calculatePaceForTitle(title, tier: tier) : nil
        let showCursor = isPaceSupported && AppSettings.shared.shouldShowWeeklyPaceCursor && paceInfo != nil
        
        let displayTitle = Self.localizedMetricTitle(title)
        VStack(alignment: .leading, spacing: isSpecial ? 5 : 4) {
            HStack(spacing: 3) {
                if isCarbon {
                    Text(displayTitle)
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundStyle(
                            LinearGradient(
                                colors: carbonTitleColors,
                                startPoint: .leading,
                                endPoint: .trailing
                            )
                        )
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .allowsTightening(true)
                } else {
                    Text(displayTitle)
                        .font(.system(size: isSpecial ? 11.5 : 11, weight: isSpecial ? .semibold : .medium))
                        .foregroundColor(isArgon ? argonAccent : .secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .allowsTightening(true)
                }
                
                Spacer(minLength: 2)
                Text(AppUILanguage.formatPercent(percent, decimals: 1))
                    .font(.system(size: 12, weight: .bold, design: .monospaced))
                    .foregroundColor(color)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }
            
            // Mini progress bar with weekly pace cursor
            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule()
                        .fill(
                            isCarbon
                                ? Color(red: 99.0 / 255.0, green: 102.0 / 255.0, blue: 241.0 / 255.0).opacity(isDark ? 0.18 : 0.14)
                                : (isArgon
                                    ? Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0).opacity(isDark ? 0.16 : 0.18)
                                    : Color.primary.opacity(0.08))
                        )
                    if isCarbon && percent > 20.0 {
                        Capsule()
                            .fill(
                                LinearGradient(
                                    colors: carbonAuroraColors,
                                    startPoint: .leading,
                                    endPoint: .trailing
                                )
                            )
                            .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(percent / 100.0))))
                            .shadow(color: Color(red: 99.0 / 255.0, green: 102.0 / 255.0, blue: 241.0 / 255.0).opacity(isDark ? 0.42 : 0.30), radius: 3, x: 0, y: 0)
                    } else if isArgon && percent > 20.0 {
                        Capsule()
                            .fill(
                                LinearGradient(
                                    colors: [
                                        Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0),
                                        Color(red: 1.0, green: 214.0 / 255.0, blue: 10.0 / 255.0)
                                    ],
                                    startPoint: .leading,
                                    endPoint: .trailing
                                )
                            )
                            .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(percent / 100.0))))
                            .shadow(color: Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0).opacity(0.35), radius: 3, x: 0, y: 0)
                    } else {
                        Capsule()
                            .fill(color)
                            .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(percent / 100.0))))
                    }
                    
                    if showCursor, let info = paceInfo {
                        let expectedFrac = CGFloat(info.expectedRemainingPercent / 100.0)
                        let needleOffset = max(0, min(geo.size.width - 1.5, geo.size.width * expectedFrac - 0.75))
                        let needleColor = info.isOverPacing
                            ? Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0)
                            : Color.white.opacity(0.92)
                        
                        RoundedRectangle(cornerRadius: 0.75, style: .continuous)
                            .fill(needleColor)
                            .frame(width: 1.5, height: 7.5)
                            .shadow(color: Color.black.opacity(0.35), radius: 1, x: 0, y: 0.5)
                            .offset(x: needleOffset, y: (5.0 - 7.5) / 2.0)
                    }
                }
            }
            .frame(height: 5)
            .environment(\.layoutDirection, .leftToRight)
            
            let displayText = resetCountdownDisplay(for: bucket)
            Text(displayText)
                .font(.system(size: 9.5))
                .foregroundColor(displayText == String(localized: "配额充足") ? .secondary.opacity(0.6) : .secondary)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .environment(\.layoutDirection, .leftToRight)
        }
        .padding(.horizontal, isSpecial ? 11 : 9)
        .padding(.vertical, 9)
        .background(
            Group {
                if isCarbon {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(
                            LinearGradient(
                                colors: [
                                    Color(red: 56.0 / 255.0, green: 189.0 / 255.0, blue: 248.0 / 255.0).opacity(isDark ? 0.12 : 0.08),
                                    Color(red: 99.0 / 255.0, green: 102.0 / 255.0, blue: 241.0 / 255.0).opacity(isDark ? 0.10 : 0.07),
                                    Color(red: 45.0 / 255.0, green: 212.0 / 255.0, blue: 191.0 / 255.0).opacity(isDark ? 0.08 : 0.06)
                                ],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            )
                        )
                } else if isArgon {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(
                            LinearGradient(
                                colors: [
                                    Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0).opacity(isDark ? 0.13 : 0.11),
                                    Color(red: 249.0 / 255.0, green: 115.0 / 255.0, blue: 22.0 / 255.0).opacity(isDark ? 0.06 : 0.05)
                                ],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            )
                        )
                } else {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(Color(uiColor: .tertiarySystemGroupedBackground))
                }
            }
        )
        .overlay(
            Group {
                if isCarbon {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(
                            LinearGradient(
                                colors: [
                                    Color(red: 56.0 / 255.0, green: 189.0 / 255.0, blue: 248.0 / 255.0).opacity(isDark ? 0.45 : 0.42),
                                    Color(red: 99.0 / 255.0, green: 102.0 / 255.0, blue: 241.0 / 255.0).opacity(isDark ? 0.42 : 0.38),
                                    Color(red: 45.0 / 255.0, green: 212.0 / 255.0, blue: 191.0 / 255.0).opacity(isDark ? 0.38 : 0.36)
                                ],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            ),
                            lineWidth: 1
                        )
                } else if isArgon {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(
                            LinearGradient(
                                colors: [
                                    Color(red: 1.0, green: 202.0 / 255.0, blue: 40.0 / 255.0).opacity(isDark ? 0.42 : 0.48),
                                    Color(red: 1.0, green: 159.0 / 255.0, blue: 10.0 / 255.0).opacity(isDark ? 0.22 : 0.28)
                                ],
                                startPoint: .topLeading,
                                endPoint: .bottomTrailing
                            ),
                            lineWidth: 1
                        )
                } else if isSelected {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Color.blue.opacity(isDark ? 0.85 : 0.75), lineWidth: 1.5)
                }
            }
        )
        .contentShape(Rectangle())
        .onTapGesture {
            if isCurrentAccount, let kind, !isSelected {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.18)) {
                    AppSettings.shared.selectedQuotaBucket = kind
                }
                return
            }
            if isPaceSupported, let info = paceInfo {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                paceDetailItem = WeeklyPaceDetailItem(title: displayTitle, info: info, bucket: bucket)
            }
        }
    }
    
    static func localizedMetricTitle(_ raw: String) -> String {
        switch raw {
        case "Gemini · Weekly": return String(localized: "Gemini · Weekly")
        case "Claude · Weekly": return String(localized: "Claude · Weekly")
        case "Gemini · 5h": return String(localized: "Gemini · 5h")
        case "Claude · 5h": return String(localized: "Claude · 5h")
        default: return raw
        }
    }

    static let usdFormatter: NumberFormatter = {
        let f = NumberFormatter()
        f.numberStyle = .decimal
        f.locale = Locale(identifier: "en_US_POSIX")
        f.usesGroupingSeparator = true
        f.minimumFractionDigits = 2
        f.maximumFractionDigits = 2
        return f
    }()

    static func formatUSD(_ amount: Double) -> String {
        let formatted = usdFormatter.string(from: NSNumber(value: amount)) ?? String(format: "%.2f", amount)
        return "$\(formatted)"
    }

    static func formatSecondaryCost(cny: Double) -> String {
        if AppUILanguage.current == .zhHans {
            let formatted = usdFormatter.string(from: NSNumber(value: (cny * 10).rounded() / 10))
            if let formatted, formatted.hasSuffix("0") {
                return "≈ ¥\(String(formatted.dropLast()))"
            }
            return String(format: "≈ ¥%.1f", cny)
        }
        return String(localized: "API 估算 (USD)")
    }

    func resetCountdownDisplay(for bucket: CockpitQuotaBucket?) -> String {
        guard let friendly = bucket?.resetFriendly, !friendly.isEmpty else {
            return String(localized: "配额充足")
        }
        let localized = CockpitQuotaBucket.localizedResetFriendly(friendly)
        let lower = friendly.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if friendly == "已就绪" || friendly == "就绪" || lower == "ready"
            || friendly == "未知" || lower == "unknown"
            || friendly == "配额充足" {
            return localized
        }
        if let timeStr = formatEstimatedResetTime(bucket?.resetTime) {
            return "\(localized) \(timeStr)"
        }
        return localized
    }
    
    static let isoFractionFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    static let isoStandardFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    static let fallbackISOParser: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyy-MM-dd'T'HH:mm:ssZ"
        return df
    }()

    static let resetOutputFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.timeZone = .autoupdatingCurrent
        df.dateFormat = "MM/dd HH:mm"
        return df
    }()

    func formatEstimatedResetTime(_ resetTimeStr: String?) -> String? {
        guard let resetTimeStr = resetTimeStr, !resetTimeStr.isEmpty else {
            return nil
        }
        
        let date = Self.isoFractionFormatter.date(from: resetTimeStr)
            ?? Self.isoStandardFormatter.date(from: resetTimeStr)
            ?? Self.fallbackISOParser.date(from: resetTimeStr)
        
        guard let validDate = date else {
            return nil
        }
        
        return "(\(Self.resetOutputFormatter.string(from: validDate)))"
    }
    
    func colorForPercent(_ p: Double) -> Color {
        if p >= 50 {
            return .green
        } else if p > 20 {
            return .orange
        } else {
            return .red
        }
    }

}
