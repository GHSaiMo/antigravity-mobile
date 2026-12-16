import SwiftUI

public struct AccountQuotaSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.displayScale) private var displayScale
    @Environment(\.scenePhase) private var scenePhase
    @AppStorage("cockpit_email_masked") private var isMasked: Bool = false
    @State private var switchingAccountId: String? = nil
    @State private var pendingSwitch: CockpitAccountQuota? = nil
    @State private var showSwitchConfirm: Bool = false
    @State private var isRefreshing: Bool = false
    @State private var isSavingTokenHistory: Bool = false
    @State private var isSharingTokenHistory: Bool = false
    @State private var errorMessage: String? = nil
    @State private var alertTitle: String = String(localized: "操作失败")
    @State private var paceDetailItem: WeeklyPaceDetailItem? = nil
    @State private var selectedTab: Int = 0
    @State private var selectedHeatmapDate: String? = nil
    @State private var selectedChartType: TokenHistoryChartType
    @State private var hasInitializedChartType: Bool
    @State private var suppressNextChartPersist: Bool = false
    @State private var showTokenHistoryShareSheet: Bool = false
    @State private var showAllModelsSheet: Bool = false
    @State private var expandedInspectorModel: String? = nil
    @State private var isCockpitGuideExpanded: Bool = false
    @State private var copiedFeedbackText: String? = nil
    @State private var autoSwitchResponse: AutoSwitchResponse? = nil
    @State private var isAutoSwitchExpanded: Bool = false
    @State private var isSavingAutoSwitch: Bool = false
    @State private var pendingBankedResetAccount: CockpitAccountQuota? = nil
    @State private var pendingBankedReset: BankedQuotaReset? = nil
    @State private var pendingBankedResetTotalCount: Int = 0
    @State private var pendingBankedResetRequestId: String = ""
    @State private var isClaimingBankedReset: Bool = false
    @State private var bankedResetClaimError: String? = nil
    @State private var bankedResetRedeemedMessage: String? = nil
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
    
    private var currentAccount: CockpitAccountQuota? {
        quotaResponse?.currentAccount
    }
    
    private var otherAccounts: [CockpitAccountQuota] {
        guard let all = quotaResponse?.accounts else { return [] }
        if let cur = currentAccount {
            return all.filter { $0.id != cur.id }
        }
        return all
    }
    
    private var cockpitInstallHintCard: some View {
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
    
    private func maskEmail(_ email: String) -> String {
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

                ScrollView {
                    VStack(spacing: 18) {
                        if selectedTab == 1 {
                            tokenHistorySection
                        } else {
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

                                    autoSwitchSectionCard
                                }
                            }
                            
                            if let updated = quotaResponse?.updatedAt, updated > 0 {
                                let date = Date(timeIntervalSince1970: Double(updated) / 1000.0)
                                let timeStr = date.formatted(Date.FormatStyle(date: .omitted, time: .standard, locale: AppUILanguage.westernDigitLocale))
                                Text("配额数据更新于 \(timeStr)")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary.opacity(0.7))
                                    .padding(.top, 4)
                            }
                        }
                    }
                    .padding(16)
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
                            Task {
                                await saveTokenHistory()
                            }
                        }) {
                            if isSavingTokenHistory {
                                ProgressView()
                                    .controlSize(.small)
                            } else {
                                Image(systemName: "square.and.arrow.down")
                                    .font(.system(size: 15, weight: .semibold))
                            }
                        }
                        .accessibilityLabel("保存到相册")
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSavingTokenHistory || isSharingTokenHistory)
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
                        .disabled(tokenHistory == nil || isLoadingTokenHistory || isSavingTokenHistory || isSharingTokenHistory)
                    }
                }
            }
            .presentationDragIndicator(.visible)
            .task {
                await loadAutoSwitchConfig()
                guard let onAppearFetch = onAppearFetch else { return }
                await onAppearFetch()
                while !Task.isCancelled {
                    try? await Task.sleep(nanoseconds: 30_000_000_000)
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
                    .presentationDetents([.fraction(0.48), .medium])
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
    
    private static func stripRedundantAlertTitlePrefix(_ message: String, title: String) -> String {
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

    private func performRefresh() async {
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
    
    private func performSwitch(to acc: CockpitAccountQuota) async {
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
    
    @ViewBuilder
    private func accountCard(for acc: CockpitAccountQuota, isCurrent: Bool) -> some View {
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

    private struct BankedResetTicketShape: Shape {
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

    private struct BankedResetPerforationLine: Shape {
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
    private func bankedResetsSection(_ resets: [BankedQuotaReset]) -> some View {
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
    private func bankedResetConfirmOverlay(account: CockpitAccountQuota, reset: BankedQuotaReset) -> some View {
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
            ? String(localized: "剩余 \(remAfter) 张")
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
    private func performClaimBankedReset(reset: BankedQuotaReset, scopeLabel: String) async {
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
    
    private func carbonAuroraGradientColors(isDark: Bool) -> [Color] {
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
    private func tierBadge(for rawTier: String?) -> some View {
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
    private func metricCell(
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

    private static let usdFormatter: NumberFormatter = {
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

    private func resetCountdownDisplay(for bucket: CockpitQuotaBucket?) -> String {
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
    
    private static let isoFractionFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoStandardFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let fallbackISOParser: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyy-MM-dd'T'HH:mm:ssZ"
        return df
    }()

    private static let resetOutputFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.timeZone = .autoupdatingCurrent
        df.dateFormat = "MM/dd HH:mm"
        return df
    }()

    private func formatEstimatedResetTime(_ resetTimeStr: String?) -> String? {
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
    
    private func colorForPercent(_ p: Double) -> Color {
        if p >= 50 {
            return .green
        } else if p > 20 {
            return .orange
        } else {
            return .red
        }
    }

    // MARK: - Threshold Auto-Switch (Collapsed by default, shown only when backup accounts exist)

    @ViewBuilder
    private var autoSwitchSectionCard: some View {
        let cfg = autoSwitchResponse?.config
        let st = autoSwitchResponse?.status
        let isEnabled = cfg?.enabled == true
        let statusLabel: String = {
            switch st?.state ?? "disabled" {
            case "watching": return String(localized: "监控中")
            case "pending_debounce": return String(localized: "阈值确认中")
            case "waiting_idle": return String(localized: "等待生成结束")
            case "cooldown": return String(localized: "冷却中")
            case "no_candidates": return String(localized: "无充足备用号")
            case "switched": return String(localized: "已切号")
            case "error": return String(localized: "切号失败")
            default: return String(localized: "未开启")
            }
        }()

        VStack(alignment: .leading, spacing: 0) {
            Button(action: {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isAutoSwitchExpanded.toggle()
                }
            }) {
                HStack(spacing: 8) {
                    Image(systemName: "arrow.triangle.2.circlepath")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(isEnabled ? .blue : .secondary)
                    Text("阈值自动切号")
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(.primary)
                    Spacer()
                    Text(statusLabel)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(isEnabled ? .blue : .secondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background((isEnabled ? Color.blue : Color.secondary).opacity(0.12))
                        .clipShape(Capsule())
                    AccordionChevronImage(isExpanded: isAutoSwitchExpanded, size: 11, weight: .semibold)
                        .foregroundColor(.secondary)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isAutoSwitchExpanded {
                VStack(alignment: .leading, spacing: 12) {
                    Toggle(isOn: Binding(
                        get: { cfg?.enabled ?? false },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await updateAutoSwitch(["enabled": newVal]) }
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("额度低于阈值自动切号")
                                .font(.system(size: 13, weight: .medium))
                            Text("默认等当前生成空闲后再切换，避免打断运行中的任务")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                        }
                    }
                    .padding(.trailing, 2)
                    .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)

                    if let cfg {
                        Divider()
                        HStack {
                            Text("监控池窗")
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                            Spacer()
                            Picker("监控池窗", selection: Binding(
                                get: { cfg.targetBucket },
                                set: { val in Task { await updateAutoSwitch(["target_bucket": val]) } }
                            )) {
                                Text("Gemini · 5h").tag("gemini_5h")
                                Text("Gemini · Weekly").tag("gemini_weekly")
                                Text("Claude · 5h").tag("claude_5h")
                                Text("Claude · Weekly").tag("claude_weekly")
                            }
                            .pickerStyle(.menu)
                            .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)
                        }

                        HStack {
                            Text("触发阈值")
                                .font(.system(size: 12.5))
                                .foregroundColor(.secondary)
                            Spacer()
                            Text("≤ \(Int(cfg.thresholdPercent.rounded()))%")
                                .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                                .monospacedDigit()
                            Stepper("", value: Binding(
                                get: { Int(cfg.thresholdPercent.rounded()) },
                                set: { val in Task { await updateAutoSwitch(["threshold_percent": Double(val)]) } }
                            ), in: 5...30, step: 5)
                            .labelsHidden()
                            .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)
                        }

                        Toggle(isOn: Binding(
                            get: { cfg.waitUntilIdle },
                            set: { val in Task { await updateAutoSwitch(["wait_until_idle": val]) } }
                        )) {
                            Text("等本轮生成空闲再切")
                                .font(.system(size: 12.5))
                        }
                        .padding(.trailing, 2)
                        .disabled(isSavingAutoSwitch || AppSettings.shared.isDemoMode)

                        if let toEmail = st?.lastToEmail, !toEmail.isEmpty, let ts = st?.lastSwitchAt, ts > 0 {
                            let d = Date(timeIntervalSince1970: Double(ts) / 1000.0)
                            Text("最近切号：\(d.formatted(Date.FormatStyle(date: .omitted, time: .shortened, locale: AppUILanguage.westernDigitLocale))) → \(isMasked ? Self.maskEmailForDisplay(toEmail) : toEmail)")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                        }
                    }
                }
                .padding(.top, 12)
                .transition(.opacity)
            }
        }
        .padding(14)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    private static func maskEmailForDisplay(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let prefix = local.count <= 2 ? String(local.prefix(1)) : String(local.prefix(2))
        return "\(prefix)***@\(parts[1])"
    }

    @MainActor
    private func loadAutoSwitchConfig() async {
        guard !AppSettings.shared.isDemoMode, let baseURL = AppSettings.shared.serverURL else { return }
        if let resp = try? await APIClient.shared.fetchAutoSwitchConfig(baseURL: baseURL) {
            autoSwitchResponse = resp
        }
    }

    @MainActor
    private func updateAutoSwitch(_ patch: [String: Any]) async {
        guard !AppSettings.shared.isDemoMode, let baseURL = AppSettings.shared.serverURL else { return }
        isSavingAutoSwitch = true
        defer { isSavingAutoSwitch = false }
        if let resp = try? await APIClient.shared.updateAutoSwitchConfig(baseURL: baseURL, body: patch) {
            autoSwitchResponse = resp
        }
    }
}

public struct WeeklyPaceDetailItem: Identifiable, Sendable {
    public let id = UUID()
    public let title: String
    public let info: WeeklyPaceInfo
    public let bucket: CockpitQuotaBucket?

    public init(title: String, info: WeeklyPaceInfo, bucket: CockpitQuotaBucket? = nil) {
        self.title = title
        self.info = info
        self.bucket = bucket
    }
}

private struct WeeklyPaceDetailSheet: View {
    let item: WeeklyPaceDetailItem
    
    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 16) {
                // 状态卡片
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 6) {
                        Image(systemName: item.info.isOverPacing ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                            .font(.system(size: 14, weight: .semibold))
                        Text(item.info.isOverPacing ? String(localized: "消耗偏快（超速透支）") : String(localized: "节奏健康（额度充裕）"))
                            .font(.system(size: 15, weight: .bold))
                    }
                    .foregroundColor(item.info.isOverPacing ? .orange : .green)
                    .fixedSize(horizontal: false, vertical: true)
                    Text(item.info.isOverPacing
                         ? String(localized: "当前额度已消耗 \(String(format: "%.1f%%", item.info.usedPercent))，快于 \(item.info.windowLabel)时间匀速基准线 (\(String(format: "%.1f%%", item.info.expectedUsedPercent)))。若保持此速率可能在周期结束前提前耗尽。")
                         : String(localized: "当前额度已消耗 \(String(format: "%.1f%%", item.info.usedPercent))，低于或符合 \(item.info.windowLabel)时间匀速基准线 (\(String(format: "%.1f%%", item.info.expectedUsedPercent)))。剩余额度充足，无需担心断粮。"))
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                        .lineSpacing(2)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(
                    (item.info.isOverPacing ? Color.orange : Color.green).opacity(0.12)
                )
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .stroke((item.info.isOverPacing ? Color.orange : Color.green).opacity(0.3), lineWidth: 1)
                )
                
                // 明细指标
                VStack(spacing: 10) {
                    detailRow(label: String(localized: "当前实际剩余"), value: String(format: "%.1f%%", item.info.actualRemainingPercent), isPrimary: true)
                    detailRow(label: String(localized: "当前实际已用"), value: String(format: "%.1f%%", item.info.usedPercent), isPrimary: true)
                    if let b = item.bucket, (b.estCycleUsedTokens ?? 0) > 0 || b.estReliable == true {
                        Divider()
                        if let used = b.estCycleUsedTokens, used > 0 {
                            detailRow(
                                label: String(localized: "本周期观测已耗"),
                                value: "~\(AccountQuotaSheet.formatTokensCompact(used))",
                                isPrimary: false
                            )
                        }
                        if b.estReliable == true, let rem = b.estRemainingTokens, rem > 0 {
                            detailRow(
                                label: String(localized: "本周期估算约剩"),
                                value: "~\(AccountQuotaSheet.formatTokensCompact(rem))",
                                isPrimary: true,
                                color: .blue
                            )
                        }
                    }
                    Divider()
                    detailRow(label: String(localized: "\(item.info.windowLabel)匀速应剩 (游标位)"), value: String(format: "%.1f%%", item.info.expectedRemainingPercent), isPrimary: false)
                    detailRow(label: String(localized: "\(item.info.windowLabel)匀速应耗基准"), value: String(format: "%.1f%%", item.info.expectedUsedPercent), isPrimary: false)
                    Divider()
                    detailRow(
                        label: String(localized: "节奏差值 (实际 - 理论)"),
                        value: (item.info.paceDeltaPercent >= 0 ? "+" : "") + String(format: "%.1f%%", item.info.paceDeltaPercent),
                        color: item.info.isOverPacing ? .orange : .green
                    )
                    detailRow(label: String(localized: "重置倒计时"), value: item.info.resetCountdownDisplay, isPrimary: false)
                }
                .padding(14)
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                
                Spacer()
            }
            .padding(.horizontal, 20)
            .padding(.top, 16)
            .navigationTitle(String(localized: "\(item.title) 消耗节奏"))
            .navigationBarTitleDisplayMode(.inline)
        }
    }
    
    private func detailRow(label: String, value: String, isPrimary: Bool = false, color: Color? = nil) -> some View {
        HStack {
            Text(label)
                .font(.system(size: 13))
                .foregroundColor(.secondary)
            Spacer()
            Text(value)
                .font(.system(size: 13, weight: isPrimary ? .semibold : .medium))
                .foregroundColor(color ?? (isPrimary ? .primary : .secondary))
        }
    }
}

extension AccountQuotaSheet {
    @ViewBuilder
    var tokenHistorySection: some View {
        if tokenHistory == nil && isLoadingTokenHistory {
            VStack(spacing: 12) {
                ProgressView()
                Text("正在统计本地 Transcript Token 历史...")
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 48)
        } else if let history = tokenHistory {
            let s = history.summary
            let matrix = history.dailyMatrix
            let activeDate = selectedHeatmapDate
                ?? matrix.last(where: { $0.total > 0 })?.date
                ?? matrix.last?.date
            let selectedRec = matrix.first(where: { $0.date == activeDate })

            VStack(spacing: 14) {
                LazyVGrid(columns: [GridItem(.flexible(), spacing: 8), GridItem(.flexible(), spacing: 8)], spacing: 8) {
                    tokenKpiCard(
                        title: String(localized: "今日消耗"),
                        value: Self.formatTokensCompact(s.todayTokens),
                        numericValue: Double(s.todayTokens),
                        sub: String(localized: "\(s.activeDays) 活跃日", locale: AppUILanguage.westernDigitLocale)
                    )
                    tokenKpiCard(
                        title: String(localized: "近 7 日"),
                        value: Self.formatTokensCompact(s.last7dTokens),
                        numericValue: Double(s.last7dTokens),
                        sub: String(localized: "\(s.totalSteps) 轮采样", locale: AppUILanguage.westernDigitLocale)
                    )
                    tokenKpiCard(
                        title: String(localized: "累计总 Token"),
                        value: Self.formatTokensCompact(s.totalTokens),
                        numericValue: Double(s.totalTokens),
                        sub: "IDE \(Self.formatTokensCompact(s.desktopTokens)) · CLI \(Self.formatTokensCompact(s.cliTokens))"
                    )
                    let curPref = AppSettings.shared.displayCurrency
                    let costDisplay = DisplayCurrencyFormatter.summaryDisplay(history: history, preference: curPref)
                    Menu {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            AppSettings.shared.displayCurrency = "auto"
                        } label: {
                            let autoLabel = "\(String(localized: "跟随语言")) (\(DisplayCurrencyFormatter.defaultCurrencyForCurrentLanguage()))"
                            if curPref == "auto" {
                                Label(autoLabel, systemImage: "checkmark")
                            } else {
                                Text(autoLabel)
                            }
                        }
                        Divider()
                        ForEach(DisplayCurrencyFormatter.supported) { meta in
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                AppSettings.shared.displayCurrency = meta.code
                            } label: {
                                let label = "\(meta.code) (\(meta.symbol))"
                                if curPref == meta.code {
                                    Label(label, systemImage: "checkmark")
                                } else {
                                    Text(label)
                                }
                            }
                        }
                    } label: {
                        tokenKpiCard(
                            title: String(localized: "API 折算"),
                            value: costDisplay.primaryText,
                            numericValue: costDisplay.primaryNum,
                            sub: costDisplay.secondaryText
                        )
                    }
                    .buttonStyle(.plain)
                }

                if let eq = TokenBookEquivalent.resolve(from: history) {
                    HStack(spacing: 10) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 9, style: .continuous)
                                .fill(Color.indigo.opacity(0.14))
                                .frame(width: 32, height: 32)
                            Image(systemName: "books.vertical.fill")
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundColor(.indigo)
                        }
                        VStack(alignment: .leading, spacing: 2) {
                            Text(eq.sentence)
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.primary)
                                .lineLimit(2)
                                .contentTransition(.numericText())
                                .animation(.easeOut(duration: 0.45), value: eq.sentence)
                            Text(eq.authorOrigin)
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                        Spacer(minLength: 4)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .background(Color.indigo.opacity(0.08))
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .stroke(Color.indigo.opacity(0.18), lineWidth: 0.8)
                    )
                }

                let totalSrc = max(Int64(1), s.desktopTokens + s.cliTokens)
                let desktopPct = Int((Double(s.desktopTokens) * 100.0) / Double(totalSrc))
                let cliPct = s.cliTokens > 0 ? (100 - desktopPct) : 0
                HStack(spacing: 8) {
                    Text("桌面客户端 \(desktopPct)% · CLI \(cliPct)%")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.82)
                        .contentTransition(.numericText())
                        .animation(.easeOut(duration: 0.45), value: "\(desktopPct)-\(cliPct)")
                    Spacer(minLength: 6)
                    Text(selectedChartType.statusBarLabel)
                        .font(.system(size: 11))
                        .foregroundColor(.secondary.opacity(0.75))
                        .lineLimit(1)
                        .minimumScaleFactor(0.82)
                        .contentTransition(.numericText())
                        .animation(.easeInOut(duration: 0.18), value: selectedChartType)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 10))

                let allModels = history.resolvedModelSummary
                TokenHistoryChartCarouselCard(
                    matrix: matrix,
                    modelSummary: allModels,
                    selectedDate: activeDate,
                    selectedChart: $selectedChartType,
                    onSelectDate: { date in
                        selectedHeatmapDate = date
                        expandedInspectorModel = nil
                    },
                    onUserSelectChart: { chart in
                        AppSettings.shared.tokenHistoryChartType = chart.rawValue
                    },
                    onOpenAllModels: allModels.isEmpty ? nil : {
                        showAllModelsSheet = true
                    }
                )
                .onAppear {
                    if !hasInitializedChartType {
                        let resolved = TokenHistoryChartType.resolveDefault(
                            savedRawValue: AppSettings.shared.tokenHistoryChartType,
                            activeDays: s.activeDays
                        )
                        hasInitializedChartType = true
                        if resolved != selectedChartType {
                            suppressNextChartPersist = true
                            selectedChartType = resolved
                        }
                    }
                }
                .onChange(of: selectedChartType) { _, newValue in
                    if suppressNextChartPersist {
                        suppressNextChartPersist = false
                        return
                    }
                    if hasInitializedChartType {
                        AppSettings.shared.tokenHistoryChartType = newValue.rawValue
                    }
                }

                if let rec = selectedRec {
                    tokenInspectorCard(record: rec, history: history)
                }

                if history.updatedAt > 0 {
                    Text("本地历史扫描于 \(history.updatedAtDate.formatted(Date.FormatStyle(date: .omitted, time: .standard, locale: AppUILanguage.westernDigitLocale)))")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary.opacity(0.7))
                        .contentTransition(.numericText())
                        .animation(.easeOut(duration: 0.4), value: history.updatedAt)
                        .padding(.top, 2)
                }
            }
        } else {
            VStack(spacing: 12) {
                Text("暂无 Token 历史数据")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(.secondary)
                Button("点击加载") {
                    Task { await onLoadTokenHistory?(true) }
                }
                .buttonStyle(.bordered)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 44)
        }
    }

    private func tokenKpiCard(title: String, value: String, numericValue: Double, sub: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.system(size: 11))
                .foregroundColor(.secondary)
                .lineLimit(1)
            OdometerText(
                value,
                numericValue: numericValue,
                font: .system(size: 18, weight: .bold, design: .monospaced),
                color: .primary
            )
            Text(sub)
                .font(.system(size: 11))
                .foregroundColor(.secondary.opacity(0.8))
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .allowsTightening(true)
                .contentTransition(.numericText())
                .animation(.easeOut(duration: 0.45), value: sub)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12))
    }

    private func tokenInspectorCard(record: DailyTokenRecord, history: TokenHistoryResponse) -> some View {
        let activeCode = DisplayCurrencyFormatter.effectivePrimaryCode(preference: AppSettings.shared.displayCurrency)
        let formattedDayCost = DisplayCurrencyFormatter.format(
            usdAmount: record.costUsd,
            code: activeCode,
            fxRates: history.fxRates,
            summary: history.summary,
            fine: true
        )
        let allDayModels = record.models.sorted { lhs, rhs in
            if lhs.value != rhs.value { return lhs.value > rhs.value }
            return lhs.key < rhs.key
        }
        return VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("\(record.date) 用量明细")
                    .font(.system(size: 13, weight: .semibold))
                Spacer()
                HStack(alignment: .firstTextBaseline, spacing: 0) {
                    OdometerText(
                        Self.formatTokensCompact(record.total),
                        numericValue: Double(record.total),
                        font: .system(size: 12, weight: .semibold, design: .monospaced),
                        color: .blue
                    )
                    Text(" · ")
                        .font(.system(size: 12, weight: .semibold, design: .monospaced))
                        .foregroundColor(.blue)
                    OdometerText(
                        formattedDayCost.text,
                        numericValue: formattedDayCost.numeric,
                        font: .system(size: 12, weight: .semibold, design: .monospaced),
                        color: .blue
                    )
                }
                .environment(\.layoutDirection, .leftToRight)
            }
            Divider()
            HStack {
                inspectorCell(String(localized: "Input"), Self.formatTokensCompact(record.input), numericValue: Double(record.input))
                Spacer()
                inspectorCell(String(localized: "Cache Hit"), Self.formatTokensCompact(record.cacheRead), numericValue: Double(record.cacheRead))
                Spacer()
                inspectorCell(String(localized: "Output"), Self.formatTokensCompact(record.output), numericValue: Double(record.output))
                Spacer()
                inspectorCell(String(localized: "Thinking"), Self.formatTokensCompact(record.thinking), numericValue: Double(record.thinking))
            }
            if !allDayModels.isEmpty {
                Divider()
                VStack(spacing: 5) {
                    ForEach(allDayModels, id: \.key) { pair in
                        let detail = record.modelDetails?[pair.key]
                        let canExpand = detail.map { $0.input > 0 || $0.output > 0 || $0.cacheRead > 0 || $0.thinking > 0 } ?? false
                        let isExpanded = canExpand && expandedInspectorModel == pair.key
                        VStack(alignment: .leading, spacing: 4) {
                            HStack {
                                Text(pair.key)
                                    .font(.system(size: 11, weight: isExpanded ? .medium : .regular))
                                    .foregroundColor(isExpanded ? .primary : .secondary)
                                    .lineLimit(1)
                                Spacer()
                                OdometerText(
                                    Self.formatTokensCompact(pair.value),
                                    numericValue: Double(pair.value),
                                    font: .system(size: 11, design: .monospaced),
                                    color: .primary
                                )
                            }
                            if isExpanded, let detail {
                                HStack(spacing: 4) {
                                    Text("\(String(localized: "Input")) \(Self.formatTokensCompact(detail.input))")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.78)
                                    Spacer(minLength: 2)
                                    Text("\(String(localized: "缓存")) \(Self.formatTokensCompact(detail.cacheRead))")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.78)
                                    Spacer(minLength: 2)
                                    Text("\(String(localized: "Output")) \(Self.formatTokensCompact(detail.output))")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.78)
                                    if detail.thinking > 0 {
                                        Spacer(minLength: 2)
                                        Text("\(String(localized: "Thinking")) \(Self.formatTokensCompact(detail.thinking))")
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.78)
                                    }
                                }
                                .font(.system(size: 10, design: .monospaced))
                                .foregroundColor(.secondary)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 5)
                                .background(Color(uiColor: .systemGroupedBackground).opacity(0.75))
                                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            }
                        }
                        .contentShape(Rectangle())
                        .onTapGesture {
                            guard canExpand else { return }
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.16)) {
                                expandedInspectorModel = isExpanded ? nil : pair.key
                            }
                        }
                    }
                }
            }
        }
        .padding(12)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12))
    }

    private func inspectorCell(_ label: String, _ value: String, numericValue: Double) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.system(size: 10)).foregroundColor(.secondary)
            OdometerText(
                value,
                numericValue: numericValue,
                font: .system(size: 12, weight: .semibold, design: .monospaced),
                color: .primary
            )
        }
    }

    public static func formatTokensCompact(_ tokens: Int64) -> String {
        if tokens >= 1_000_000_000 { return String(format: "%.2fB", Double(tokens) / 1_000_000_000.0) }
        if tokens >= 1_000_000 { return String(format: "%.2fM", Double(tokens) / 1_000_000.0) }
        if tokens >= 1_000 { return String(format: "%.1fK", Double(tokens) / 1_000.0) }
        return "\(tokens)"
    }

    @MainActor
    private func renderTokenHistoryImage(failureTitle: String) -> UIImage? {
        guard let history = tokenHistory else { return nil }

        let matrix = history.dailyMatrix
        let activeDate = selectedHeatmapDate
            ?? matrix.last(where: { $0.total > 0 })?.date
            ?? matrix.last?.date
        let selectedRec = matrix.first(where: { $0.date == activeDate })

        let card = TokenHistoryShareCardView(
            history: history,
            selectedRecord: selectedRec,
            chartType: selectedChartType,
            colorScheme: colorScheme,
            skin: AppSettings.shared.resolvedShareCardSkin(for: colorScheme),
            exportDate: Date()
        )

        guard let image = card.renderImage(displayScale: displayScale) else {
            alertTitle = failureTitle
            errorMessage = String(localized: "长图生成失败，请稍后重试")
            return nil
        }

        return image
    }

    @MainActor
    private func saveTokenHistory() async {
        guard !isSavingTokenHistory, !isSharingTokenHistory else { return }
        isSavingTokenHistory = true
        defer { isSavingTokenHistory = false }

        guard let image = renderTokenHistoryImage(failureTitle: String(localized: "保存失败")) else {
            return
        }

        if case .saved = await ImageActions.saveWithFeedback(image) {
            AppReviewManager.shared.recordHighValueDelight(.shareCardExported, deferUntilDismiss: true)
        }
    }

    @MainActor
    private func shareTokenHistory() {
        guard tokenHistory != nil, !isSavingTokenHistory, !isSharingTokenHistory else { return }
        showTokenHistoryShareSheet = true
    }
}

private struct ModelUsageBreakdownSheet: View {
    let models: [ModelTokenBreakdown]
    let fxRates: [String: Double]?
    let summary: TokenHistorySummary?
    let displayCurrency: String

    private var grandTotal: Int64 {
        max(1, models.reduce(Int64(0)) { $0 + $1.total })
    }

    private func dotColor(for idx: Int) -> Color {
        switch idx % 4 {
        case 0: return .blue
        case 1: return Color(red: 0.22, green: 0.74, blue: 0.42)
        case 2: return Color(red: 0.96, green: 0.62, blue: 0.04)
        default: return Color(red: 0.08, green: 0.72, blue: 0.65)
        }
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 10) {
                    ForEach(Array(models.enumerated()), id: \.element.id) { idx, item in
                        let pct = Double(item.total) * 100.0 / Double(grandTotal)
                        let hasDetail = item.input > 0 || item.output > 0 || item.cacheRead > 0 || item.thinking > 0
                        VStack(alignment: .leading, spacing: 8) {
                            HStack(spacing: 6) {
                                Circle()
                                    .fill(dotColor(for: idx))
                                    .frame(width: 7, height: 7)
                                Text(item.model)
                                    .font(.system(size: 12.5, weight: .semibold))
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                                Spacer(minLength: 6)
                                Text(AccountQuotaSheet.formatTokensCompact(item.total))
                                    .font(.system(size: 12, weight: .bold, design: .monospaced))
                                    .foregroundColor(.blue)
                                Text(String(format: "%.1f%%", pct))
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                            }
                            if hasDetail {
                                Divider()
                                HStack {
                                    detailCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(item.input))
                                    Spacer()
                                    detailCell(String(localized: "Cache Hit"), AccountQuotaSheet.formatTokensCompact(item.cacheRead))
                                    Spacer()
                                    detailCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(item.output))
                                    Spacer()
                                    detailCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(item.thinking))
                                }
                                if item.steps > 0 || item.costUsd > 0 || (item.medianTps ?? 0) > 0 {
                                    HStack {
                                        Text("\(item.steps) 轮采样")
                                            .font(.system(size: 10.5))
                                            .foregroundColor(.secondary)
                                        if let tps = item.medianTps, tps > 0 {
                                            let ttftPart = (item.medianTtftSec ?? 0) > 0
                                                ? String(format: " · %.1fs", item.medianTtftSec ?? 0)
                                                : ""
                                            Text("· \(String(format: "%.1f", tps)) t/s\(ttftPart)")
                                                .font(.system(size: 10.5, design: .monospaced))
                                                .monospacedDigit()
                                                .foregroundColor(.secondary)
                                        }
                                        Spacer()
                                        let activeCode = DisplayCurrencyFormatter.effectivePrimaryCode(preference: displayCurrency)
                                        let modelCost = DisplayCurrencyFormatter.format(
                                            usdAmount: item.costUsd,
                                            code: activeCode,
                                            fxRates: fxRates,
                                            summary: summary,
                                            fine: true
                                        )
                                        Text(modelCost.text)
                                            .font(.system(size: 10.5, design: .monospaced))
                                            .monospacedDigit()
                                            .foregroundColor(.secondary)
                                    }
                                }
                            }
                        }
                        .padding(12)
                        .background(Color(uiColor: .secondarySystemGroupedBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .navigationTitle("模型用量明细")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private func detailCell(_ label: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.system(size: 10)).foregroundColor(.secondary)
            Text(value).font(.system(size: 12, weight: .semibold, design: .monospaced))
        }
    }
}

// MARK: - Option C: Official 2.40.0 3D Banked Resets Vault Card

private struct BankedResetsVaultSectionView: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    let resets: [BankedQuotaReset]
    let isClaiming: Bool
    let onTapUseReset: (BankedQuotaReset, Int) -> Void

    @State private var isOpen: Bool = false
    @State private var handleSpin: Bool = false
    @State private var coinPopped: Bool = false
    @State private var coinFloating: Bool = false
    @State private var rippleActive: Bool = false
    @State private var rowFlashOpacity: Double = 0
    @State private var lastAutoKey: String = ""

    private var totalCount: Int {
        resets.reduce(0) { $0 + max(0, $1.remainingCount) }
    }

    private var nextClaimable: BankedQuotaReset? {
        resets.first(where: { $0.effectiveClaimable })
    }

    private var highlightId: String {
        nextClaimable?.resetId ?? resets.first?.resetId ?? ""
    }

    private var vaultKey: String {
        if let claimable = nextClaimable {
            return "claim:\(claimable.resetId)"
        }
        return "__locked__"
    }

    private var accentColor: Color {
        let isDark = colorScheme == .dark
        let isSoon = nextClaimable?.isExpiringSoon == true
        if isSoon {
            return isDark
                ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
                : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
        }
        return isDark
            ? Color(red: 20.0 / 255.0, green: 184.0 / 255.0, blue: 166.0 / 255.0)
            : Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
    }

    private var amberWarn: Color {
        colorScheme == .dark
            ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
    }

    private var ineligibleNote: String? {
        guard nextClaimable == nil, let first = resets.first else { return nil }
        if first.isUsageBelowThreshold {
            return String(localized: "当前覆盖额度已满 100%，暂无需重置")
        }
        if first.isPlanManagerOnly {
            return String(localized: "仅 Google One 家庭组管理员可核销重置券")
        }
        return String(localized: "当前暂不可使用重置券")
    }

    var body: some View {
        let isDark = colorScheme == .dark
        VStack(alignment: .leading, spacing: 7) {
            HStack(alignment: .firstTextBaseline) {
                Text("额度重置保险库")
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(.primary)
                Spacer(minLength: 6)
                Text("优先消耗最早过期")
                    .font(.system(size: 11))
                    .foregroundColor(.secondary)
            }

            VStack(spacing: 0) {
                HStack(spacing: 14) {
                    vaultDoorStage(isDark: isDark)
                        .frame(width: 144, height: 128)
                        .background(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .fill(accentColor.opacity(isDark ? 0.16 : 0.12))
                        )
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        .contentShape(Rectangle())
                        .onTapGesture {
                            let gen = UIImpactFeedbackGenerator(style: .light)
                            gen.impactOccurred()
                            setVaultOpen(!isOpen, animated: !reduceMotion)
                        }
                        .accessibilityLabel(Text("额度重置保险库"))
                        .accessibilityAddTraits(.isButton)

                    VStack(alignment: .leading, spacing: 0) {
                        Text("\(totalCount)")
                            .font(.system(size: 40, weight: .semibold, design: .rounded))
                            .monospacedDigit()
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        Text("可用")
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .padding(.top, 2)
                            .padding(.bottom, 12)

                        Button {
                            if let target = nextClaimable {
                                onTapUseReset(target, totalCount)
                            }
                        } label: {
                            HStack(spacing: 5) {
                                if isClaiming {
                                    ProgressView()
                                        .tint(.white)
                                        .scaleEffect(0.75)
                                }
                                Text(isClaiming ? String(localized: "重置中...") : String(localized: "使用重置"))
                                    .font(.system(size: 12.5, weight: .semibold))
                                    .foregroundColor(.white)
                                    .lineLimit(1)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 7)
                            .background(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .fill(accentColor.opacity((nextClaimable == nil || isClaiming) ? 0.42 : 1.0))
                            )
                        }
                        .buttonStyle(.plain)
                        .disabled(nextClaimable == nil || isClaiming)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(10)

                if let note = ineligibleNote {
                    Divider().opacity(0.6)
                    HStack(spacing: 6) {
                        Image(systemName: "info.circle")
                            .font(.system(size: 12.5))
                            .foregroundColor(.secondary)
                        Text(note)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 11)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }

                Divider().opacity(0.6)

                VStack(spacing: 0) {
                    ForEach(Array(resets.enumerated()), id: \.offset) { idx, card in
                        let isNext = card.resetId == highlightId
                        let descParts: [String] = [card.formattedBuckets, card.formattedLongExpireLabel].compactMap { $0 }
                        if idx > 0 {
                            Divider().opacity(0.55)
                        }
                        ZStack(alignment: .leading) {
                            if isNext {
                                accentColor.opacity(rowFlashOpacity)
                            }
                            VStack(alignment: .leading, spacing: 2.5) {
                                HStack(spacing: 6) {
                                    Text(card.resolvedTitle)
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                        .truncationMode(.tail)
                                    Spacer(minLength: 4)
                                    if card.remainingCount > 1 {
                                        Text("剩 \(card.remainingCount) 张")
                                            .font(.system(size: 10.5, weight: .semibold))
                                            .foregroundColor(.primary)
                                            .padding(.horizontal, 7)
                                            .padding(.vertical, 2)
                                            .background(Color(uiColor: .tertiarySystemFill))
                                            .clipShape(Capsule())
                                    }
                                }
                                if !descParts.isEmpty {
                                    Text(descParts.joined(separator: " · "))
                                        .font(.system(size: 11.5, weight: card.isExpiringSoon ? .semibold : .regular))
                                        .foregroundColor(card.isExpiringSoon ? amberWarn : .secondary)
                                        .lineLimit(2)
                                }
                            }
                            .padding(.horizontal, 11)
                            .padding(.vertical, 8)
                        }
                    }
                }
            }
            .background(Color(uiColor: .tertiarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(
                        nextClaimable != nil ? accentColor.opacity(isDark ? 0.34 : 0.28) : Color.primary.opacity(isDark ? 0.08 : 0.09),
                        lineWidth: 0.8
                    )
            )
        }
        .onAppear {
            triggerAutoOpenIfNeeded()
        }
        .onChange(of: vaultKey) { _, _ in
            triggerAutoOpenIfNeeded()
        }
    }

    private func triggerAutoOpenIfNeeded() {
        guard lastAutoKey != vaultKey else { return }
        lastAutoKey = vaultKey
        if nextClaimable != nil {
            if reduceMotion {
                setVaultOpen(true, animated: false)
            } else {
                setVaultOpen(false, animated: false)
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.42) {
                    guard lastAutoKey == vaultKey else { return }
                    setVaultOpen(true, animated: true)
                }
            }
        } else {
            setVaultOpen(false, animated: !reduceMotion)
        }
    }

    private func setVaultOpen(_ open: Bool, animated: Bool) {
        if !animated {
            isOpen = open
            handleSpin = open
            coinPopped = open
            coinFloating = false
            rippleActive = false
            rowFlashOpacity = 0
            return
        }
        if open {
            withAnimation(.easeInOut(duration: 0.48)) {
                handleSpin = true
            }
            withAnimation(.spring(response: 0.72, dampingFraction: 0.72).delay(0.36)) {
                isOpen = true
            }
            withAnimation(.spring(response: 0.58, dampingFraction: 0.62).delay(0.75)) {
                coinPopped = true
            }
            rippleActive = false
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.82) {
                guard isOpen else { return }
                withAnimation(.easeOut(duration: 0.85)) {
                    rippleActive = true
                }
                withAnimation(.easeIn(duration: 0.32)) {
                    rowFlashOpacity = 0.14
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.45) {
                    withAnimation(.easeOut(duration: 0.9)) {
                        rowFlashOpacity = 0
                    }
                }
                withAnimation(.easeInOut(duration: 1.7).repeatForever(autoreverses: true)) {
                    coinFloating = true
                }
            }
        } else {
            coinFloating = false
            rippleActive = false
            rowFlashOpacity = 0
            withAnimation(.easeIn(duration: 0.22)) {
                coinPopped = false
            }
            withAnimation(.easeInOut(duration: 0.52).delay(0.08)) {
                isOpen = false
            }
            withAnimation(.easeInOut(duration: 0.42).delay(0.5)) {
                handleSpin = false
            }
        }
    }

    @ViewBuilder
    private func vaultDoorStage(isDark: Bool) -> some View {
        let doorFill = isDark
            ? Color(red: 36/255, green: 39/255, blue: 48/255)
            : Color(red: 236/255, green: 239/255, blue: 244/255)
        let doorStroke = Color.primary.opacity(isDark ? 0.24 : 0.22)
        let insideFill = isDark
            ? Color(red: 18/255, green: 21/255, blue: 28/255)
            : Color(red: 210/255, green: 218/255, blue: 226/255)
        let deepFill = isDark
            ? Color(red: 12/255, green: 15/255, blue: 22/255)
            : Color(red: 194/255, green: 204/255, blue: 215/255)

        ZStack {
            // Left hinges
            VStack(spacing: 22) {
                RoundedRectangle(cornerRadius: 3, style: .continuous)
                    .fill(doorFill)
                    .overlay(RoundedRectangle(cornerRadius: 3, style: .continuous).stroke(doorStroke, lineWidth: 1))
                    .frame(width: 14, height: 15)
                RoundedRectangle(cornerRadius: 3, style: .continuous)
                    .fill(doorFill)
                    .overlay(RoundedRectangle(cornerRadius: 3, style: .continuous).stroke(doorStroke, lineWidth: 1))
                    .frame(width: 14, height: 15)
            }
            .offset(x: -48)

            // Vault chamber depth + frame + interior glow
            Circle()
                .fill(Color.black.opacity(isDark ? 0.45 : 0.14))
                .frame(width: 96, height: 96)
                .offset(x: 3.5, y: 3.5)
            Circle()
                .fill(doorFill)
                .overlay(Circle().stroke(doorStroke, lineWidth: 1.4))
                .frame(width: 96, height: 96)
            Circle()
                .fill(insideFill)
                .overlay(Circle().stroke(doorStroke, lineWidth: 1))
                .frame(width: 78, height: 78)
            Circle()
                .fill(deepFill)
                .frame(width: 58, height: 58)
            Circle()
                .fill(accentColor)
                .frame(width: 76, height: 76)
                .opacity(isOpen ? 0.28 : 0)

            // Expanding ripple ring
            Circle()
                .stroke(accentColor, lineWidth: 1.8)
                .frame(width: 52, height: 52)
                .scaleEffect(rippleActive ? 1.75 : 0.8)
                .opacity(rippleActive ? 0 : (coinPopped ? 0.65 : 0))

            // Secondary stacked coin (when totalCount > 1)
            if totalCount > 1 {
                vaultCoinView(showLabel: false)
                    .scaleEffect(coinPopped ? 0.56 : 0.42)
                    .offset(x: coinPopped ? 16 : 9, y: coinPopped ? -14 : -8)
                    .brightness(coinPopped ? -0.18 : -0.35)
            }

            // Primary floating 100% coin
            vaultCoinView(showLabel: true)
                .scaleEffect(coinPopped ? 1.08 : 0.52)
                .offset(y: coinPopped ? (coinFloating ? -3 : 0.5) : 3)
                .brightness(coinPopped ? 0 : -0.32)

            // 3D swinging vault door (hinged on leading edge)
            ZStack {
                // Rim thickness shadow
                Circle()
                    .fill(Color.primary.opacity(isDark ? 0.10 : 0.18))
                    .frame(width: 96, height: 96)
                    .offset(x: 2.5, y: 1.5)

                // Door face
                Circle()
                    .fill(doorFill)
                    .overlay(Circle().stroke(doorStroke, lineWidth: 1.4))
                    .frame(width: 96, height: 96)

                // 8 perimeter locking bolts
                ForEach(0..<8, id: \.self) { idx in
                    Circle()
                        .fill(Color.primary.opacity(0.30))
                        .frame(width: 4.5, height: 4.5)
                        .offset(y: -41)
                        .rotationEffect(.degrees(Double(idx) * 45))
                }

                // Inner dial plate + dashed ticks + accent ring
                Circle()
                    .fill(Color(uiColor: .secondarySystemGroupedBackground))
                    .overlay(Circle().stroke(Color.primary.opacity(0.14), lineWidth: 1))
                    .frame(width: 68, height: 68)
                Circle()
                    .stroke(Color.primary.opacity(0.32), style: StrokeStyle(lineWidth: 3.2, dash: [1.4, 8.2]))
                    .frame(width: 60, height: 60)
                Circle()
                    .stroke(accentColor, lineWidth: 6.5)
                    .frame(width: 43, height: 43)

                // 3-spoke rotating handle wheel
                ZStack {
                    ForEach(0..<3, id: \.self) { idx in
                        Capsule()
                            .fill(Color.primary.opacity(0.82))
                            .frame(width: 3, height: 15)
                            .offset(y: -7)
                            .rotationEffect(.degrees(Double(idx) * 120))
                    }
                    Circle()
                        .fill(Color.primary.opacity(0.85))
                        .frame(width: 9.5, height: 9.5)
                }
                .rotationEffect(.degrees(handleSpin ? -210 : 0))
            }
            .rotation3DEffect(
                .degrees(isOpen ? -112 : 0),
                axis: (x: 0, y: 1, z: 0),
                anchor: .leading,
                perspective: 0.45
            )
            .opacity(isOpen ? 0.92 : 1.0)

            // Twinkling stars when opened
            if coinPopped {
                Image(systemName: "sparkle")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: 42, y: -38)
                    .opacity(coinFloating ? 1.0 : 0.35)
                Image(systemName: "sparkle")
                    .font(.system(size: 8, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: 50, y: 26)
                    .opacity(coinFloating ? 0.4 : 0.95)
                Image(systemName: "sparkle")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: -36, y: 40)
                    .opacity(coinFloating ? 0.9 : 0.3)
            }
        }
        .offset(x: isOpen ? 10 : 0)
    }

    @ViewBuilder
    private func vaultCoinView(showLabel: Bool) -> some View {
        ZStack {
            Circle()
                .fill(accentColor.opacity(0.62))
                .frame(width: 52, height: 52)
                .offset(x: 2, y: 2)
            Circle()
                .fill(accentColor)
                .frame(width: 52, height: 52)
            Circle()
                .stroke(Color.black.opacity(0.22), style: StrokeStyle(lineWidth: 2, dash: [1.4, 3]))
                .frame(width: 47, height: 47)
            Circle()
                .stroke(Color.white.opacity(0.42), lineWidth: 1.3)
                .frame(width: 39, height: 39)
            if showLabel {
                HStack(alignment: .firstTextBaseline, spacing: 0.5) {
                    Text("100")
                        .font(.system(size: 13.5, weight: .bold, design: .rounded))
                    Text("%")
                        .font(.system(size: 9, weight: .bold, design: .rounded))
                }
                .foregroundColor(.white)
            }
        }
    }
}
