import SwiftUI

/// Full-screen modal for creating or editing/rescheduling a gateway-managed one-shot scheduled prompt.
/// Matches the approved `iPhone 18 Pro` design (dark & light, zero magenta):
/// - Editable multi-line prompt + char count + scope / selectable model / locked attachment pills
/// - 2x2 quick presets (15m, 1h, Next 5h Quota Reset +1m or 3h fallback, Tomorrow 09:00)
/// - Spacious native Date & Time rows with live relative countdown pill
/// - Existing scheduled items summary for collision awareness
/// - Gateway persistence & 20-minute host-sleep grace window policy card
public struct SchedulePromptFullScreenView: View {
    public let presentation: SchedulePromptPresentation
    public let existingItems: [ScheduledPromptItem]
    public let quotaResetInfo: (date: Date, poolLabel: String)?
    public let onConfirm: @MainActor (String, Date, String, String, String) async -> String?

    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    @State private var promptText: String
    @State private var selectedDate: Date
    @State private var selectedTriggerKind: String
    @State private var selectedModelID: String
    @State private var selectedModelName: String
    @State private var isSubmitting: Bool = false
    @State private var errorText: String? = nil

    private var indigoAccent: Color {
        colorScheme == .dark
            ? Color(red: 129/255.0, green: 140/255.0, blue: 248/255.0)
            : Color(red: 94/255.0, green: 92/255.0, blue: 230/255.0)
    }

    private var tealAccent: Color {
        colorScheme == .dark
            ? Color(red: 20/255.0, green: 184/255.0, blue: 166/255.0)
            : Color(red: 13/255.0, green: 148/255.0, blue: 136/255.0)
    }

    private var amberAccent: Color {
        colorScheme == .dark
            ? Color(red: 245/255.0, green: 158/255.0, blue: 11/255.0)
            : Color(red: 217/255.0, green: 119/255.0, blue: 6/255.0)
    }

    private var blueAccent: Color {
        Color(red: 59/255.0, green: 130/255.0, blue: 246/255.0)
    }

    private var cardBg: Color {
        colorScheme == .dark
            ? Color(red: 0.11, green: 0.115, blue: 0.135)
            : Color(uiColor: .secondarySystemGroupedBackground)
    }

    private var pageBg: Color {
        colorScheme == .dark
            ? Color(red: 0.055, green: 0.06, blue: 0.075)
            : Color(uiColor: .systemGroupedBackground)
    }

    private var subtleBorder: Color {
        colorScheme == .dark ? Color.white.opacity(0.09) : Color.black.opacity(0.07)
    }

    private var isEditing: Bool {
        presentation.editingItem != nil
    }

    private var modelOptions: [ModelOption] {
        let live = ModelCatalogStore.shared.allOptions
        return live.isEmpty ? ModelDefaultsLogic.fallbackOptions : live
    }

    @ViewBuilder
    private var modelPickerMenu: some View {
        Menu {
            ForEach(modelOptions, id: \.id) { opt in
                Button {
                    selectedModelID = opt.id
                    selectedModelName = ModelCatalogStore.shared.compactDisplayName(forID: opt.id)
                } label: {
                    HStack {
                        Text(opt.name)
                        if opt.id == selectedModelID {
                            Image(systemName: "checkmark")
                        }
                    }
                }
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "sparkles")
                    .font(.system(size: 10.5, weight: .semibold))
                Text(selectedModelName.isEmpty ? String(localized: "当前模型") : selectedModelName)
                    .font(.system(size: 11.5, weight: .medium))
                    .lineLimit(1)
                Image(systemName: "chevron.down")
                    .font(.system(size: 8.5, weight: .bold))
            }
            .foregroundStyle(blueAccent)
            .padding(.horizontal, 9)
            .padding(.vertical, 4.5)
            .background(blueAccent.opacity(colorScheme == .dark ? 0.16 : 0.10), in: Capsule())
        }
    }

    public init(
        presentation: SchedulePromptPresentation,
        existingItems: [ScheduledPromptItem],
        quotaResetInfo: (date: Date, poolLabel: String)?,
        onConfirm: @escaping @MainActor (String, Date, String, String, String) async -> String?
    ) {
        self.presentation = presentation
        self.existingItems = existingItems
        self.quotaResetInfo = quotaResetInfo
        self.onConfirm = onConfirm

        let editing = presentation.editingItem
        _promptText = State(initialValue: editing?.text ?? presentation.initialText)
        _selectedModelID = State(initialValue: editing?.targetModel ?? presentation.initialModelID)
        _selectedModelName = State(initialValue: editing?.targetModelName ?? presentation.initialModelDisplayName)

        let now = Date()
        if let editing, editing.deliverDate > now.addingTimeInterval(60) {
            _selectedDate = State(initialValue: editing.deliverDate)
            _selectedTriggerKind = State(initialValue: editing.triggerKind ?? "custom")
        } else if let quotaResetInfo, quotaResetInfo.date > now.addingTimeInterval(60) {
            _selectedDate = State(initialValue: quotaResetInfo.date)
            _selectedTriggerKind = State(initialValue: "quota_reset_5h")
        } else {
            _selectedDate = State(initialValue: now.addingTimeInterval(3600))
            _selectedTriggerKind = State(initialValue: "preset_1h")
        }
    }

    private var minSelectableDate: Date {
        Date().addingTimeInterval(60)
    }

    private var maxSelectableDate: Date {
        Date().addingTimeInterval(30 * 24 * 3600)
    }

    private var canSubmit: Bool {
        let hasText = !promptText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let hasAtt = presentation.attachmentCount > 0 || (presentation.editingItem?.totalAttachmentCount ?? 0) > 0
        return !isSubmitting && (hasText || hasAtt) && selectedDate > Date().addingTimeInterval(30)
    }

    private var otherExistingScheduled: [ScheduledPromptItem] {
        existingItems.filter { $0.id != presentation.editingItem?.id && !$0.isError }
    }

    private func tomorrowNineAM(from now: Date = Date()) -> Date {
        let cal = Calendar.current
        let tomorrow = cal.date(byAdding: .day, value: 1, to: now) ?? now.addingTimeInterval(86400)
        var comps = cal.dateComponents([.year, .month, .day], from: tomorrow)
        comps.hour = 9
        comps.minute = 0
        comps.second = 0
        return cal.date(from: comps) ?? tomorrow
    }

    private func shortClock(_ date: Date) -> String {
        let fmt = DateFormatter()
        fmt.locale = Locale(identifier: "en_US_POSIX")
        fmt.dateFormat = "HH:mm"
        return fmt.string(from: date)
    }

    private func presetSubtitle(_ date: Date) -> String {
        let cal = Calendar.current
        let now = Date()
        let clock = shortClock(date)
        if cal.isDate(date, inSameDayAs: now) {
            return String(localized: "今天 \(clock)", locale: AppUILanguage.westernDigitLocale)
        }
        if let tomorrow = cal.date(byAdding: .day, value: 1, to: now),
           cal.isDate(date, inSameDayAs: tomorrow) {
            return String(localized: "明天 \(clock)", locale: AppUILanguage.westernDigitLocale)
        }
        let fmt = DateFormatter()
        fmt.locale = Locale(identifier: "en_US_POSIX")
        fmt.dateFormat = "MM/dd HH:mm"
        return fmt.string(from: date)
    }

    private var relativeTriggerSummary: String {
        let secs = Int(selectedDate.timeIntervalSinceNow)
        if secs <= 30 {
            return String(localized: "请选择晚于当前的时间")
        }
        let mins = max(1, (secs + 30) / 60)
        if mins < 60 {
            return String(localized: "约 \(mins) 分钟后触发", locale: AppUILanguage.westernDigitLocale)
        }
        let hours = mins / 60
        let remMins = mins % 60
        if hours < 24 {
            if remMins == 0 {
                return String(localized: "约 \(hours) 小时后触发", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "约 \(hours) 小时 \(remMins) 分钟后触发", locale: AppUILanguage.westernDigitLocale)
        }
        let days = hours / 24
        let remH = hours % 24
        if remH == 0 {
            return String(localized: "约 \(days) 天后触发", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "约 \(days) 天 \(remH) 小时后触发", locale: AppUILanguage.westernDigitLocale)
    }

    public var body: some View {
        let now = Date()
        let preset15m = now.addingTimeInterval(15 * 60)
        let preset1h = now.addingTimeInterval(60 * 60)
        let preset3h = now.addingTimeInterval(3 * 3600)
        let presetTomorrow = tomorrowNineAM(from: now)
        let lockedAttCount = presentation.editingItem?.totalAttachmentCount ?? presentation.attachmentCount

        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    if let editing = presentation.editingItem, editing.isError {
                        HStack(alignment: .top, spacing: 8) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(editing.isFailed ? Color.red : amberAccent)
                                .padding(.top, 1.5)
                            Text(editing.lastError ?? String(localized: "该定时任务已错过或失败，重新选择未来时间保存后即可恢复并消除异常状态。"))
                                .font(.system(size: 12.5))
                                .foregroundStyle(editing.isFailed ? Color.red : amberAccent)
                        }
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill((editing.isFailed ? Color.red : amberAccent).opacity(0.11))
                        )
                    }

                    if let errorText, !errorText.isEmpty {
                        HStack(spacing: 7) {
                            Image(systemName: "xmark.circle.fill")
                                .font(.system(size: 13))
                            Text(errorText)
                                .font(.system(size: 12.5))
                        }
                        .foregroundStyle(.red)
                        .padding(11)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.red.opacity(0.10), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }

                    // 1. Editable Prompt Content Card
                    VStack(alignment: .leading, spacing: 8) {
                        HStack {
                            Text("指令内容")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(.secondary)
                            Spacer()
                            Text(String(localized: "\(promptText.count) 字", locale: AppUILanguage.westernDigitLocale))
                                .font(.system(size: 11.5).monospacedDigit())
                                .foregroundStyle(.tertiary)
                        }
                        .padding(.horizontal, 4)

                        VStack(alignment: .leading, spacing: 10) {
                            ZStack(alignment: .topLeading) {
                                if promptText.isEmpty {
                                    Text("输入要定时发送给 Agent 的指令...")
                                        .font(.system(size: 15.5))
                                        .foregroundStyle(.tertiary)
                                        .padding(.top, 8)
                                        .padding(.leading, 5)
                                        .allowsHitTesting(false)
                                }
                                TextEditor(text: $promptText)
                                    .font(.system(size: 15.5))
                                    .scrollContentBackground(.hidden)
                                    .frame(minHeight: 88, maxHeight: 170)
                            }

                            Divider().opacity(0.35)

                            // Scope + Selectable Model + Locked Attachment Pills
                            ScheduleMetaFlowRow {
                                metaPill(
                                    icon: "bubble.left.and.text.bubble.right",
                                    text: String(localized: "当前对话单次定时"),
                                    fg: indigoAccent,
                                    bg: Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.10)
                                )

                                modelPickerMenu

                                if lockedAttCount > 0 {
                                    metaPill(
                                        icon: "paperclip",
                                        text: String(localized: "\(lockedAttCount) 个附件已锁定防过期", locale: AppUILanguage.westernDigitLocale),
                                        fg: tealAccent,
                                        bg: tealAccent.opacity(colorScheme == .dark ? 0.16 : 0.10)
                                    )
                                }
                            }
                        }
                        .padding(14)
                        .background(cardBg, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .stroke(subtleBorder, lineWidth: 0.8)
                        )
                    }

                    // 2. 2x2 Quick Presets Grid
                    VStack(alignment: .leading, spacing: 8) {
                        Text("快捷定时")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 4)

                        LazyVGrid(columns: [GridItem(.flexible(), spacing: 10), GridItem(.flexible(), spacing: 10)], spacing: 10) {
                            presetCard(
                                kind: "preset_15m",
                                icon: "timer",
                                iconColor: indigoAccent,
                                title: String(localized: "15 分钟后"),
                                subtitle: presetSubtitle(preset15m),
                                targetDate: preset15m
                            )
                            presetCard(
                                kind: "preset_1h",
                                icon: "clock",
                                iconColor: blueAccent,
                                title: String(localized: "1 小时后"),
                                subtitle: presetSubtitle(preset1h),
                                targetDate: preset1h
                            )
                            if let quotaResetInfo, quotaResetInfo.date > now.addingTimeInterval(60) {
                                presetCard(
                                    kind: "quota_reset_5h",
                                    icon: "gauge.with.dots.needle.67percent",
                                    iconColor: tealAccent,
                                    title: String(localized: "下次 5h 重置 +1m"),
                                    subtitle: "\(shortClock(quotaResetInfo.date)) · \(quotaResetInfo.poolLabel)",
                                    targetDate: quotaResetInfo.date
                                )
                            } else {
                                presetCard(
                                    kind: "preset_3h",
                                    icon: "clock.arrow.circlepath",
                                    iconColor: tealAccent,
                                    title: String(localized: "3 小时后"),
                                    subtitle: presetSubtitle(preset3h),
                                    targetDate: preset3h
                                )
                            }
                            presetCard(
                                kind: "tomorrow_morning",
                                icon: "sunrise.fill",
                                iconColor: amberAccent,
                                title: String(localized: "明早 09:00"),
                                subtitle: presetSubtitle(presetTomorrow),
                                targetDate: presetTomorrow
                            )
                        }
                    }

                    // 3. Custom Date & Time Picker Card
                    VStack(alignment: .leading, spacing: 8) {
                        HStack {
                            Text("自定义时间")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(.secondary)
                            Spacer()
                            HStack(spacing: 4) {
                                Image(systemName: "hourglass")
                                    .font(.system(size: 10.5, weight: .semibold))
                                Text(relativeTriggerSummary)
                                    .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                            }
                            .foregroundStyle(selectedDate > now.addingTimeInterval(30) ? tealAccent : .red)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background((selectedDate > now.addingTimeInterval(30) ? tealAccent : .red).opacity(colorScheme == .dark ? 0.16 : 0.10), in: Capsule())
                        }
                        .padding(.horizontal, 4)

                        VStack(spacing: 0) {
                            HStack {
                                Label(String(localized: "日期"), systemImage: "calendar")
                                    .font(.system(size: 15, weight: .medium))
                                    .foregroundStyle(.primary)
                                Spacer()
                                DatePicker(
                                    "",
                                    selection: Binding(
                                        get: { selectedDate },
                                        set: { newDate in
                                            selectedDate = newDate
                                            selectedTriggerKind = "custom"
                                        }
                                    ),
                                    in: minSelectableDate...maxSelectableDate,
                                    displayedComponents: [.date]
                                )
                                .labelsHidden()
                                .datePickerStyle(.compact)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 10)

                            Divider().padding(.leading, 44).opacity(0.45)

                            HStack {
                                Label(String(localized: "时间"), systemImage: "clock.fill")
                                    .font(.system(size: 15, weight: .medium))
                                    .foregroundStyle(.primary)
                                Spacer()
                                DatePicker(
                                    "",
                                    selection: Binding(
                                        get: { selectedDate },
                                        set: { newDate in
                                            selectedDate = newDate
                                            selectedTriggerKind = "custom"
                                        }
                                    ),
                                    displayedComponents: [.hourAndMinute]
                                )
                                .labelsHidden()
                                .datePickerStyle(.compact)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 10)
                        }
                        .background(cardBg, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .stroke(subtleBorder, lineWidth: 0.8)
                        )
                    }

                    // 4. Existing Schedules Hint (Collision Awareness)
                    if !otherExistingScheduled.isEmpty {
                        let summaryTimes = otherExistingScheduled.prefix(3).map { $0.displayTimeLabel() }.joined(separator: " · ")
                        HStack(spacing: 10) {
                            Image(systemName: "calendar.badge.clock")
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundStyle(indigoAccent)
                                .frame(width: 30, height: 30)
                                .background(Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.10), in: RoundedRectangle(cornerRadius: 8, style: .continuous))

                            VStack(alignment: .leading, spacing: 2) {
                                Text(String(localized: "本对话已有 \(otherExistingScheduled.count) 条待触发定时", locale: AppUILanguage.westernDigitLocale))
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundStyle(.primary)
                                Text(summaryTimes)
                                    .font(.system(size: 12).monospacedDigit())
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                            }
                            Spacer()
                        }
                        .padding(12)
                        .background(cardBg, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .stroke(subtleBorder, lineWidth: 0.8)
                        )
                    }

                    // 5. Gateway Hosting & Missed Grace Window Policy
                    HStack(alignment: .top, spacing: 9) {
                        Image(systemName: "info.circle")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(.secondary)
                            .padding(.top, 1.5)
                        Text("由电脑端 mgy 网关持久化调度，App 关闭或离线仍照常触发。若宿主机休眠超过 20 分钟宽限窗，条目将标记为「已错过」并归入异常列表等待人工确认，绝不静默迟发。")
                            .font(.system(size: 12.5))
                            .lineSpacing(3)
                            .foregroundStyle(.secondary)
                    }
                    .padding(13)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .fill(Color(uiColor: .tertiarySystemFill).opacity(colorScheme == .dark ? 0.45 : 0.65))
                    )
                }
                .padding(.horizontal, 16)
                .padding(.top, 12)
                .padding(.bottom, 28)
            }
            .scrollDismissesKeyboard(.interactively)
            .background(pageBg.ignoresSafeArea())
            .navigationTitle(isEditing ? String(localized: "编辑定时发送") : String(localized: "定时发送"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "取消")) {
                        dismiss()
                    }
                    .disabled(isSubmitting)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button {
                        submitSchedule()
                    } label: {
                        if isSubmitting {
                            ProgressView()
                                .controlSize(.small)
                        } else {
                            Text(isEditing ? String(localized: "保存") : String(localized: "预约"))
                                .font(.system(size: 15, weight: .semibold))
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(Color(red: 94/255.0, green: 92/255.0, blue: 230/255.0))
                    .disabled(!canSubmit)
                }
            }
        }
    }

    private func submitSchedule() {
        guard canSubmit else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        errorText = nil
        isSubmitting = true
        let text = promptText.trimmingCharacters(in: .whitespacesAndNewlines)
        let targetDate = selectedDate
        let kind = selectedTriggerKind
        let modelID = selectedModelID
        let modelName = selectedModelName
        Task { @MainActor in
            let err = await onConfirm(text, targetDate, kind, modelID, modelName)
            isSubmitting = false
            if let err, !err.isEmpty {
                errorText = err
            } else {
                dismiss()
            }
        }
    }

    private func presetCard(kind: String, icon: String, iconColor: Color, title: String, subtitle: String, targetDate: Date) -> some View {
        let isSelected = selectedTriggerKind == kind
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            selectedTriggerKind = kind
            selectedDate = targetDate
        } label: {
            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Image(systemName: icon)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(iconColor)
                    Spacer()
                    if isSelected {
                        Image(systemName: "checkmark.circle.fill")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundStyle(indigoAccent)
                    }
                }
                VStack(alignment: .leading, spacing: 2.5) {
                    Text(title)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.84)
                    Text(subtitle)
                        .font(.system(size: 12).monospacedDigit())
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.84)
                }
            }
            .padding(13)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: 15, style: .continuous)
                    .fill(isSelected ? Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.09) : cardBg)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 15, style: .continuous)
                    .stroke(isSelected ? indigoAccent.opacity(0.85) : subtleBorder, lineWidth: isSelected ? 1.5 : 0.8)
            )
        }
        .buttonStyle(.plain)
    }

    private func metaPill(icon: String, text: String, fg: Color, bg: Color) -> some View {
        HStack(spacing: 4.5) {
            Image(systemName: icon)
                .font(.system(size: 10.5, weight: .semibold))
            Text(text)
                .font(.system(size: 11.5, weight: .medium))
                .lineLimit(1)
        }
        .foregroundStyle(fg)
        .padding(.horizontal, 9)
        .padding(.vertical, 4.5)
        .background(bg, in: Capsule())
    }
}

private struct ScheduleMetaFlowRow<Content: View>: View {
    @ViewBuilder let content: () -> Content

    var body: some View {
        _ScheduleFlowLayout(spacing: 6) {
            content()
        }
    }
}

private struct _ScheduleFlowLayout: Layout {
    var spacing: CGFloat = 6

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let maxW = proposal.width ?? 340
        var x: CGFloat = 0
        var y: CGFloat = 0
        var rowH: CGFloat = 0
        for sub in subviews {
            let sz = sub.sizeThatFits(.unspecified)
            if x > 0 && x + sz.width > maxW {
                x = 0
                y += rowH + spacing
                rowH = 0
            }
            x += sz.width + spacing
            rowH = max(rowH, sz.height)
        }
        return CGSize(width: maxW, height: y + rowH)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX
        var y = bounds.minY
        var rowH: CGFloat = 0
        for sub in subviews {
            let sz = sub.sizeThatFits(.unspecified)
            if x > bounds.minX && x + sz.width > bounds.maxX {
                x = bounds.minX
                y += rowH + spacing
                rowH = 0
            }
            sub.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(sz))
            x += sz.width + spacing
            rowH = max(rowH, sz.height)
        }
    }
}
