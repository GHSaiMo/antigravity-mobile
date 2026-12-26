import SwiftUI

extension AccountQuotaSheet {
    // MARK: - 5h Quota Auto-Warmup (Bottom of Quota Sheet · Default OFF · Progressive Disclosure)

    private var warmupTealAccent: Color {
        colorScheme == .dark
            ? Color(red: 20.0 / 255.0, green: 184.0 / 255.0, blue: 166.0 / 255.0)
            : Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
    }

    private var warmupAmberAccent: Color {
        colorScheme == .dark
            ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
    }

    private var warmupGreenAccent: Color {
        colorScheme == .dark
            ? Color(red: 74.0 / 255.0, green: 222.0 / 255.0, blue: 128.0 / 255.0)
            : Color(red: 22.0 / 255.0, green: 163.0 / 255.0, blue: 74.0 / 255.0)
    }

    private func warmupStatusPill(cfg: QuotaWarmupConfig, st: QuotaWarmupStatus) -> (label: String, tint: Color) {
        if !cfg.enabled {
            return (String(localized: "未开启"), .secondary)
        }
        switch st.state {
        case "running":
            return (String(localized: "预热中…"), warmupAmberAccent)
        case "window_active":
            return (String(localized: "窗口运行中"), warmupTealAccent)
        case "triggered":
            return (String(localized: "已触发 \(st.triggersToday)/\(cfg.maxTriggersPerDay)"), warmupGreenAccent)
        case "outside_window":
            return (String(localized: "时段外"), .secondary)
        case "daily_cap_reached":
            return (String(localized: "今日达上限"), warmupAmberAccent)
        case "weekly_low":
            return (String(localized: "周额度偏低"), warmupAmberAccent)
        case "free_tier":
            return (String(localized: "无 5h 窗口"), .secondary)
        case "cooldown":
            return (String(localized: "冷却中"), warmupTealAccent)
        case "error":
            return (String(localized: "预热异常"), .red)
        default:
            return (cfg.mode == "scheduled" ? String(localized: "定时守候") : String(localized: "智能守候"), warmupTealAccent)
        }
    }

    @ViewBuilder
    var quotaWarmupSectionCard: some View {
        let cfg = quotaWarmupResponse?.config ?? QuotaWarmupConfig()
        let st = quotaWarmupResponse?.status ?? QuotaWarmupStatus()
        let isEnabled = cfg.enabled
        let isFree = currentAccount?.isFreeTier == true
        let pill = warmupStatusPill(cfg: cfg, st: st)

        VStack(alignment: .leading, spacing: 0) {
            // Level 0: Compact, quiet collapsed header row
            Button(action: {
                let willExpand = !isQuotaWarmupExpanded
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.22)) {
                    isQuotaWarmupExpanded = willExpand
                }
                if willExpand && quotaWarmupResponse == nil {
                    Task { await loadQuotaWarmupConfig() }
                }
            }) {
                HStack(spacing: 8) {
                    Image(systemName: isEnabled ? "flame.fill" : "flame")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(isEnabled ? warmupAmberAccent : .secondary)
                    Text("5h 额度自动预热")
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.80)
                        .allowsTightening(true)
                    Spacer(minLength: 6)
                    Text(pill.label)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(pill.tint)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .fixedSize(horizontal: true, vertical: false)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(pill.tint.opacity(0.12))
                        .clipShape(Capsule())
                    AccordionChevronImage(isExpanded: isQuotaWarmupExpanded, size: 11, weight: .semibold)
                        .foregroundColor(.secondary)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            // Level 1: Master switch + brief explanation (always minimal when OFF)
            if isQuotaWarmupExpanded {
                VStack(alignment: .leading, spacing: 12) {
                    Divider().opacity(0.55)

                    Toggle(isOn: Binding(
                        get: { cfg.enabled },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.24)) {
                                isAddingWarmupSlot = false
                            }
                            Task { await updateQuotaWarmup(["enabled": newVal]) }
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2.5) {
                            Text("开启 5h 额度自动预热")
                                .font(.system(size: 13, weight: .medium))
                                .foregroundColor(.primary)
                            Text("5h 倒计时未启动时，自动发 1 条极轻请求开表并立即清理临时会话")
                                .font(.system(size: 11))
                                .foregroundColor(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .tint(warmupTealAccent)
                    .padding(.trailing, 2)
                    .disabled(isSavingQuotaWarmup || isFree)

                    if isFree {
                        Text("当前免费版账号无 5h 滚动窗口，暂不适用")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary)
                    } else if !isEnabled {
                        Text("默认关闭 · 开启后可配置智能接续时段、定时打卡与每日上限")
                            .font(.system(size: 11))
                            .foregroundColor(.secondary.opacity(0.85))
                            .fixedSize(horizontal: false, vertical: true)
                    } else {
                        // Level 2: Progressively revealed configuration controls when ON
                        VStack(alignment: .leading, spacing: 12) {
                            Divider().opacity(0.55)

                            // 1. Trigger Mode segmented control
                            VStack(alignment: .leading, spacing: 6) {
                                Text("触发模式")
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundColor(.secondary)
                                Picker("触发模式", selection: Binding(
                                    get: { cfg.mode },
                                    set: { val in
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        withAnimation(.easeInOut(duration: 0.2)) {
                                            isAddingWarmupSlot = false
                                        }
                                        Task { await updateQuotaWarmup(["mode": val]) }
                                    }
                                )) {
                                    Text("智能接续").tag("smart")
                                    Text("定时打卡").tag("scheduled")
                                }
                                .pickerStyle(.segmented)
                                .disabled(isSavingQuotaWarmup)

                                Text(cfg.mode == "scheduled"
                                     ? String(localized: "到点时若 Gemini 5h 尚未激活则自动开表；已在倒计时中则自动跳过")
                                     : String(localized: "在生效时段内，只要 Gemini 5h 满额且未倒计时即自动开表；运行中自动跳过"))
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }

                            // 2. Mode-specific schedule editor
                            if cfg.mode == "smart" {
                                HStack(spacing: 8) {
                                    Text("生效时段")
                                        .font(.system(size: 12.5))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.80)
                                    Spacer(minLength: 4)
                                    DatePicker(
                                        "",
                                        selection: Binding(
                                            get: { Self.dateFromHHMM(cfg.activeStart) },
                                            set: { date in
                                                let str = Self.hhmmFromDate(date)
                                                Task { await updateQuotaWarmup(["active_start": str]) }
                                            }
                                        ),
                                        displayedComponents: .hourAndMinute
                                    )
                                    .labelsHidden()
                                    .datePickerStyle(.compact)
                                    .environment(\.locale, AppUILanguage.westernDigitLocale)
                                    .disabled(isSavingQuotaWarmup)

                                    Text("–")
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(.secondary)

                                    DatePicker(
                                        "",
                                        selection: Binding(
                                            get: { Self.dateFromHHMM(cfg.activeEnd) },
                                            set: { date in
                                                let str = Self.hhmmFromDate(date)
                                                Task { await updateQuotaWarmup(["active_end": str]) }
                                            }
                                        ),
                                        displayedComponents: .hourAndMinute
                                    )
                                    .labelsHidden()
                                    .datePickerStyle(.compact)
                                    .environment(\.locale, AppUILanguage.westernDigitLocale)
                                    .disabled(isSavingQuotaWarmup)
                                }
                            } else {
                                VStack(alignment: .leading, spacing: 8) {
                                    HStack {
                                        Text("打卡时间点")
                                            .font(.system(size: 12.5))
                                            .foregroundColor(.secondary)
                                        Spacer()
                                        Text("\(cfg.scheduledTimes.count)/4")
                                            .font(.system(size: 11, weight: .medium, design: .monospaced))
                                            .foregroundColor(.secondary)
                                        if cfg.scheduledTimes.count < 4 {
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                withAnimation(.easeInOut(duration: 0.18)) {
                                                    isAddingWarmupSlot.toggle()
                                                }
                                            } label: {
                                                HStack(spacing: 3) {
                                                    Image(systemName: isAddingWarmupSlot ? "xmark" : "plus")
                                                        .font(.system(size: 10, weight: .bold))
                                                    Text(isAddingWarmupSlot ? String(localized: "取消") : String(localized: "添加"))
                                                        .font(.system(size: 11, weight: .semibold))
                                                }
                                                .foregroundColor(warmupTealAccent)
                                                .padding(.horizontal, 8)
                                                .padding(.vertical, 3.5)
                                                .background(warmupTealAccent.opacity(0.12))
                                                .clipShape(Capsule())
                                            }
                                            .buttonStyle(.plain)
                                            .disabled(isSavingQuotaWarmup)
                                        }
                                    }

                                    LazyVGrid(
                                        columns: [GridItem(.adaptive(minimum: 76), spacing: 8)],
                                        alignment: .leading,
                                        spacing: 8
                                    ) {
                                        ForEach(cfg.scheduledTimes, id: \.self) { slot in
                                            HStack(spacing: 5) {
                                                Text(slot)
                                                    .font(.system(size: 12, weight: .semibold, design: .monospaced))
                                                    .monospacedDigit()
                                                    .foregroundColor(.primary)
                                                if cfg.scheduledTimes.count > 1 {
                                                    Button {
                                                        let next = cfg.scheduledTimes.filter { $0 != slot }
                                                        Task { await updateQuotaWarmup(["scheduled_times": next]) }
                                                    } label: {
                                                        Image(systemName: "xmark.circle.fill")
                                                            .font(.system(size: 12))
                                                            .foregroundColor(.secondary.opacity(0.75))
                                                    }
                                                    .buttonStyle(.plain)
                                                    .disabled(isSavingQuotaWarmup)
                                                }
                                            }
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 6)
                                            .background(Color(uiColor: .tertiarySystemGroupedBackground))
                                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                    .stroke(warmupTealAccent.opacity(0.28), lineWidth: 0.7)
                                            )
                                        }
                                    }

                                    if isAddingWarmupSlot {
                                        HStack(spacing: 8) {
                                            DatePicker(
                                                "",
                                                selection: $newWarmupSlotDate,
                                                displayedComponents: .hourAndMinute
                                            )
                                            .labelsHidden()
                                            .datePickerStyle(.compact)
                                            .environment(\.locale, AppUILanguage.westernDigitLocale)
                                            Spacer()
                                            Button {
                                                let nextSlot = Self.hhmmFromDate(newWarmupSlotDate)
                                                var merged = cfg.scheduledTimes
                                                if !merged.contains(nextSlot) {
                                                    merged.append(nextSlot)
                                                }
                                                withAnimation(.easeInOut(duration: 0.18)) {
                                                    isAddingWarmupSlot = false
                                                }
                                                Task { await updateQuotaWarmup(["scheduled_times": merged]) }
                                            } label: {
                                                Text("确认添加")
                                                    .font(.system(size: 12, weight: .semibold))
                                                    .foregroundColor(.white)
                                                    .padding(.horizontal, 10)
                                                    .padding(.vertical, 5)
                                                    .background(warmupTealAccent)
                                                    .clipShape(Capsule())
                                            }
                                            .buttonStyle(.plain)
                                            .disabled(isSavingQuotaWarmup)
                                        }
                                        .padding(8)
                                        .background(Color(uiColor: .tertiarySystemGroupedBackground))
                                        .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                                    }
                                }
                            }

                            // 3. Daily cap selector
                            HStack(spacing: 8) {
                                Text("每日最多触发")
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.80)
                                Spacer(minLength: 6)
                                HStack(spacing: 6) {
                                    ForEach([1, 2, 3], id: \.self) { count in
                                        let selected = cfg.maxTriggersPerDay == count
                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            Task { await updateQuotaWarmup(["max_triggers_per_day": count]) }
                                        } label: {
                                            Text("\(count) 次")
                                                .font(.system(size: 11.5, weight: selected ? .semibold : .medium, design: .monospaced))
                                                .monospacedDigit()
                                                .lineLimit(1)
                                                .minimumScaleFactor(0.85)
                                                .fixedSize(horizontal: true, vertical: false)
                                                .foregroundColor(selected ? warmupTealAccent : .secondary)
                                                .padding(.horizontal, 10)
                                                .padding(.vertical, 5)
                                                .background(
                                                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                        .fill(selected ? warmupTealAccent.opacity(0.14) : Color(uiColor: .tertiarySystemGroupedBackground))
                                                )
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                                                        .stroke(selected ? warmupTealAccent.opacity(0.55) : Color.primary.opacity(0.06), lineWidth: 0.8)
                                                )
                                        }
                                        .buttonStyle(.plain)
                                        .disabled(isSavingQuotaWarmup)
                                    }
                                }
                            }

                            // 4. Built-in guardrails summary (read-only clarity, zero switch clutter)
                            VStack(alignment: .leading, spacing: 5) {
                                warmupGuardrailRow(
                                    icon: "cpu",
                                    text: String(localized: "轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池")
                                )
                                warmupGuardrailRow(
                                    icon: "trash",
                                    text: String(localized: "无痕清理：收到回复后即删临时会话，零历史残留")
                                )
                                warmupGuardrailRow(
                                    icon: "shield.lefthalf.filled",
                                    text: String(localized: "安全护栏：周额度 ≤5% 或任务运行中自动跳过")
                                )
                            }
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color(uiColor: .tertiarySystemGroupedBackground))
                            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))

                            // 5. Status & manual test trigger row
                            HStack(alignment: .center, spacing: 8) {
                                VStack(alignment: .leading, spacing: 2) {
                                    if let feedback = warmupManualFeedback {
                                        Text(feedback)
                                            .font(.system(size: 11.5, weight: .medium))
                                            .foregroundColor(warmupGreenAccent)
                                            .fixedSize(horizontal: false, vertical: true)
                                    } else if let ts = st.lastTriggerAt, ts > 0 {
                                        let d = Date(timeIntervalSince1970: Double(ts) / 1000.0)
                                        let tStr = d.formatted(Date.FormatStyle(date: .omitted, time: .shortened, locale: AppUILanguage.westernDigitLocale))
                                        let durStr = st.lastTriggerDurationMs.map { String(format: "%.1fs", locale: Locale(identifier: "en_US_POSIX"), Double($0) / 1000.0) } ?? ""
                                        Text(durStr.isEmpty
                                             ? String(localized: "上次预热：\(tStr) · 今日 \(st.triggersToday)/\(cfg.maxTriggersPerDay)")
                                             : String(localized: "上次预热：\(tStr)（\(durStr)）· 今日 \(st.triggersToday)/\(cfg.maxTriggersPerDay)"))
                                            .font(.system(size: 11))
                                            .foregroundColor(.secondary)
                                    } else {
                                        Text(st.nextCheckHint.map { String(localized: "今日 \(st.triggersToday)/\(cfg.maxTriggersPerDay) · 下次检查 \($0)") }
                                             ?? String(localized: "今日已触发 \(st.triggersToday)/\(cfg.maxTriggersPerDay)"))
                                            .font(.system(size: 11))
                                            .foregroundColor(.secondary)
                                    }
                                    if let err = st.lastTriggerError, !err.isEmpty {
                                        Text(err)
                                            .font(.system(size: 10.5))
                                            .foregroundColor(.red)
                                            .lineLimit(2)
                                    }
                                }
                                Spacer(minLength: 6)
                                Button {
                                    Task { await performManualQuotaWarmup() }
                                } label: {
                                    HStack(spacing: 5) {
                                        if isTriggeringQuotaWarmup {
                                            ProgressView()
                                                .controlSize(.mini)
                                                .tint(warmupTealAccent)
                                        } else {
                                            Image(systemName: "bolt.fill")
                                                .font(.system(size: 10.5, weight: .semibold))
                                        }
                                        Text(isTriggeringQuotaWarmup ? String(localized: "预热中…") : String(localized: "立即测试"))
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .lineLimit(1)
                                            .fixedSize(horizontal: true, vertical: false)
                                    }
                                    .foregroundColor(warmupTealAccent)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(warmupTealAccent.opacity(0.12))
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule()
                                            .stroke(warmupTealAccent.opacity(0.32), lineWidth: 0.7)
                                    )
                                }
                                .buttonStyle(.plain)
                                .disabled(isTriggeringQuotaWarmup || isSavingQuotaWarmup)
                            }

                            // 6. Subtle risk & disclaimer strip (only visible when enabled)
                            HStack(alignment: .top, spacing: 7) {
                                Image(systemName: "exclamationmark.triangle")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundColor(warmupAmberAccent)
                                    .padding(.top, 1)
                                Text("主动向模型发请求会消耗极少量周额度；电脑休眠或退出 Antigravity 时不会触发。请按需开启并自行评估上游策略风险。")
                                    .font(.system(size: 11))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .fill(warmupAmberAccent.opacity(colorScheme == .dark ? 0.11 : 0.08))
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .stroke(warmupAmberAccent.opacity(0.26), lineWidth: 0.7)
                            )
                        }
                        .transition(.opacity.combined(with: .move(edge: .top)))
                    }
                }
                .padding(.top, 12)
                .transition(.opacity)
            }
        }
        .padding(14)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(isEnabled ? warmupTealAccent.opacity(colorScheme == .dark ? 0.30 : 0.24) : Color.clear, lineWidth: 0.8)
        )
    }

    @ViewBuilder
    private func warmupGuardrailRow(icon: String, text: String) -> some View {
        HStack(alignment: .top, spacing: 7) {
            Image(systemName: icon)
                .font(.system(size: 10.5, weight: .semibold))
                .foregroundColor(warmupTealAccent)
                .frame(width: 14, alignment: .center)
                .padding(.top, 1.5)
            Text(text)
                .font(.system(size: 11))
                .foregroundColor(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    static func dateFromHHMM(_ raw: String) -> Date {
        let parts = raw.split(separator: ":")
        let h = parts.count == 2 ? (Int(parts[0]) ?? 7) : 7
        let m = parts.count == 2 ? (Int(parts[1]) ?? 30) : 30
        var comps = Calendar.current.dateComponents([.year, .month, .day], from: Date())
        comps.hour = max(0, min(23, h))
        comps.minute = max(0, min(59, m))
        return Calendar.current.date(from: comps) ?? Date()
    }

    static func hhmmFromDate(_ date: Date) -> String {
        let comps = Calendar.current.dateComponents([.hour, .minute], from: date)
        return String(format: "%02d:%02d", comps.hour ?? 7, comps.minute ?? 30)
    }

    @MainActor
    func loadQuotaWarmupConfig() async {
        guard let baseURL = AppSettings.shared.serverURL else { return }
        if let resp = try? await APIClient.shared.fetchQuotaWarmupConfig(baseURL: baseURL) {
            quotaWarmupResponse = resp
        }
    }

    @MainActor
    func updateQuotaWarmup(_ patch: [String: Any]) async {
        guard let baseURL = AppSettings.shared.serverURL else { return }
        isSavingQuotaWarmup = true
        defer { isSavingQuotaWarmup = false }
        do {
            let resp = try await APIClient.shared.updateQuotaWarmupConfig(baseURL: baseURL, body: patch)
            withAnimation(.easeInOut(duration: 0.22)) {
                quotaWarmupResponse = resp
            }
        } catch {
            alertTitle = String(localized: "操作失败")
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    func performManualQuotaWarmup() async {
        guard let baseURL = AppSettings.shared.serverURL, !isTriggeringQuotaWarmup else { return }
        isTriggeringQuotaWarmup = true
        warmupManualFeedback = nil
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        defer { isTriggeringQuotaWarmup = false }
        do {
            let resp = try await APIClient.shared.triggerQuotaWarmupNow(baseURL: baseURL)
            withAnimation(.easeInOut(duration: 0.2)) {
                quotaWarmupResponse = resp
            }
            if let dur = resp.triggerResult?.durationMs {
                let sec = String(format: "%.1fs", locale: Locale(identifier: "en_US_POSIX"), Double(dur) / 1000.0)
                warmupManualFeedback = resp.triggerResult?.cleanupOk == true
                    ? String(localized: "预热成功（\(sec)）· 临时会话已清理")
                    : String(localized: "预热已发送（\(sec)）")
            } else {
                warmupManualFeedback = String(localized: "预热成功 · 临时会话已清理")
            }
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            await onAppearFetch?()
        } catch {
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            alertTitle = String(localized: "预热失败")
            errorMessage = Self.stripRedundantAlertTitlePrefix(error.localizedDescription, title: alertTitle)
            await loadQuotaWarmupConfig()
        }
    }
}
