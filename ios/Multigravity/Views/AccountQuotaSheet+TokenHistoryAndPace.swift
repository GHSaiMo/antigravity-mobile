import SwiftUI

extension AccountQuotaSheet {
    // MARK: - Threshold Auto-Switch (Collapsed by default, shown only when backup accounts exist)

    @ViewBuilder
    var autoSwitchSectionCard: some View {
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

    static func maskEmailForDisplay(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let prefix = local.count <= 2 ? String(local.prefix(1)) : String(local.prefix(2))
        return "\(prefix)***@\(parts[1])"
    }

    @MainActor
    func loadAutoSwitchConfig() async {
        guard !AppSettings.shared.isDemoMode, let baseURL = AppSettings.shared.serverURL else { return }
        if let resp = try? await APIClient.shared.fetchAutoSwitchConfig(baseURL: baseURL) {
            autoSwitchResponse = resp
        }
    }

    @MainActor
    func updateAutoSwitch(_ patch: [String: Any]) async {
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

struct WeeklyPaceDetailSheet: View {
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

    func tokenKpiCard(title: String, value: String, numericValue: Double, sub: String) -> some View {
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

    func tokenInspectorCard(record: DailyTokenRecord, history: TokenHistoryResponse) -> some View {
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

    func inspectorCell(_ label: String, _ value: String, numericValue: Double) -> some View {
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
    func renderTokenHistoryImage(failureTitle: String) -> UIImage? {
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
    func saveTokenHistory() async {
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
    func shareTokenHistory() {
        guard tokenHistory != nil, !isSavingTokenHistory, !isSharingTokenHistory else { return }
        showTokenHistoryShareSheet = true
    }
}

struct ModelUsageBreakdownSheet: View {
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

