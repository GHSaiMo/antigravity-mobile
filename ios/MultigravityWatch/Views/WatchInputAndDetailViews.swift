import SwiftUI
import WatchKit

// MARK: - Screen 05: Quick Reply View (Native Dictation / Scribble + Preset Chips)

struct WatchQuickReplyView: View {
    let cascadeId: String

    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?
    @State private var isSending = false

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 6.5) {
                    WatchTopHeader(
                        title: String(localized: "快捷回复"),
                        icon: "checkmark.circle.fill",
                        iconColor: MgyWatchColors.green
                    )

                    Text(resolvedDetail.latestAgentText)
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(Color.white.opacity(0.84))
                        .lineLimit(2)
                        .padding(.horizontal, 2)

                    HStack(spacing: 6) {
                        TextFieldLink(prompt: Text("语音听写回复")) {
                            HStack(spacing: 4.5) {
                                Image(systemName: "mic.fill")
                                    .font(.system(size: 11.5, weight: .bold))
                                Text("听写")
                                    .font(.system(size: 12, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 6)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                            .background(Capsule().fill(MgyWatchColors.indigo))
                        } onSubmit: { text in
                            submitReply(text)
                        }
                        .buttonStyle(.plain)

                        TextFieldLink(prompt: Text("手写或键入回复")) {
                            HStack(spacing: 4.5) {
                                Image(systemName: "scribble")
                                    .font(.system(size: 11.5, weight: .bold))
                                Text("手写")
                                    .font(.system(size: 12, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 6)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                            .background(Capsule().fill(MgyWatchColors.surfaceElevated))
                        } onSubmit: { text in
                            submitReply(text)
                        }
                        .buttonStyle(.plain)
                    }
                    .disabled(isSending)

                    VStack(spacing: 5.5) {
                        ForEach(WatchDemoData.presetQuickReplies, id: \.self) { chip in
                            Button {
                                submitReply(chip)
                            } label: {
                                HStack(spacing: 6) {
                                    Text(chip)
                                        .font(.system(size: 11.5, weight: .medium))
                                        .foregroundStyle(Color.white.opacity(0.92))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                    Spacer(minLength: 2)
                                    Image(systemName: "arrow.up.circle.fill")
                                        .font(.system(size: 14))
                                        .foregroundStyle(MgyWatchColors.indigoBright)
                                }
                                .padding(.horizontal, 10)
                                .padding(.vertical, 7.5)
                                .background(
                                    Capsule()
                                        .fill(MgyWatchColors.surface)
                                        .overlay(Capsule().strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.7))
                                )
                            }
                            .buttonStyle(.plain)
                            .disabled(isSending)
                        }
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
        }
        .task {
            if model.forcedScreenArg == nil {
                detail = await model.loadDetail(cascadeId: cascadeId)
            }
        }
    }

    private func submitReply(_ text: String) {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, !isSending, model.forcedScreenArg == nil else { return }
        isSending = true
        Task {
            let ok = await model.sendQuickReply(cascadeId: cascadeId, text: clean)
            isSending = false
            if ok { dismiss() }
        }
    }
}

// MARK: - Screen 06: Voice-to-Prompt View

struct WatchVoicePromptView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared
    @State private var selectedWorkspaceIndex: Int = 0
    @State private var draftText: String
    @State private var isSending = false

    private static let waveformHeights: [CGFloat] = [8, 15, 22, 16, 28, 19, 25, 13, 21, 15, 9]

    init(initialDraft: String = "") {
        self._draftText = State(initialValue: initialDraft)
    }

    private var workspaces: [WatchWorkspaceItem] {
        model.workspaces.isEmpty ? WatchDemoData.workspaces : model.workspaces
    }

    private var currentWorkspace: WatchWorkspaceItem {
        workspaces[selectedWorkspaceIndex % workspaces.count]
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.24)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: String(localized: "语音指令"),
                        icon: "waveform",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    Button {
                        guard workspaces.count > 1 else { return }
                        selectedWorkspaceIndex = (selectedWorkspaceIndex + 1) % workspaces.count
                        WKInterfaceDevice.current().play(.click)
                    } label: {
                        HStack(spacing: 5.5) {
                            Circle()
                                .fill(MgyWatchColors.green)
                                .frame(width: 5.5, height: 5.5)
                            Text("\(currentWorkspace.hostName) · \(currentWorkspace.name)")
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundStyle(.white)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Spacer(minLength: 2)
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.system(size: 9.5, weight: .bold))
                                .foregroundStyle(MgyWatchColors.muted)
                        }
                        .padding(.horizontal, 9)
                        .padding(.vertical, 6.5)
                        .background(
                            Capsule()
                                .fill(MgyWatchColors.surface)
                                .overlay(Capsule().strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.8))
                        )
                    }
                    .buttonStyle(.plain)

                    TextFieldLink(prompt: Text("听写或输入新任务指令")) {
                        VStack(spacing: 8) {
                            HStack(spacing: 4) {
                                ForEach(Array(Self.waveformHeights.enumerated()), id: \.offset) { idx, h in
                                    Capsule()
                                        .fill(
                                            LinearGradient(
                                                colors: idx % 2 == 0
                                                    ? [MgyWatchColors.indigoBright, MgyWatchColors.blue]
                                                    : [MgyWatchColors.blue, MgyWatchColors.indigo],
                                                startPoint: .top,
                                                endPoint: .bottom
                                            )
                                        )
                                        .frame(width: 3.2, height: h)
                                }
                            }
                            .frame(height: 28)

                            Text(draftText.isEmpty ? String(localized: "轻点开始语音听写新任务...") : "“\(draftText)”")
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(draftText.isEmpty ? MgyWatchColors.muted : Color.white.opacity(0.92))
                                .multilineTextAlignment(.center)
                                .lineLimit(3)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.horizontal, 9)
                        .padding(.vertical, 9)
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(MgyWatchColors.surface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                        .strokeBorder(MgyWatchColors.indigo.opacity(0.45), lineWidth: 0.9)
                                )
                        )
                    } onSubmit: { text in
                        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
                        if !clean.isEmpty {
                            draftText = clean
                        }
                    }
                    .buttonStyle(.plain)

                    HStack(spacing: 6) {
                        Button {
                            if model.forcedScreenArg == nil {
                                if draftText.isEmpty {
                                    dismiss()
                                } else {
                                    draftText = ""
                                }
                            }
                        } label: {
                            Image(systemName: "xmark")
                                .font(.system(size: 12.5, weight: .bold))
                                .foregroundStyle(Color.white.opacity(0.76))
                                .frame(width: 34, height: 34)
                                .background(Circle().fill(MgyWatchColors.surfaceElevated))
                        }
                        .buttonStyle(.plain)

                        Button {
                            sendPrompt()
                        } label: {
                            HStack(spacing: 5) {
                                if isSending {
                                    ProgressView()
                                        .tint(.white)
                                        .scaleEffect(0.72)
                                } else {
                                    Image(systemName: "paperplane.fill")
                                        .font(.system(size: 11.5, weight: .bold))
                                }
                                Text("发送任务")
                                    .font(.system(size: 12.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 9)
                            .background(
                                Capsule().fill(draftText.isEmpty ? MgyWatchColors.indigo.opacity(0.45) : MgyWatchColors.indigo)
                            )
                        }
                        .buttonStyle(.plain)
                        .disabled(draftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isSending)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
        }
    }

    private func sendPrompt() {
        let clean = draftText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, !isSending, model.forcedScreenArg == nil else { return }
        isSending = true
        Task {
            let ok = await model.sendNewVoicePrompt(workspace: currentWorkspace, text: clean)
            isSending = false
            if ok { dismiss() }
        }
    }
}

// MARK: - Screen 07: Quota & Gateway Health View (Aligned with iOS Quota Bar + Pace Cursor)

struct WatchQuotaGatewayView: View {
    @State private var model = WatchAppModel.shared
    @State private var selectedProvider: Int = 0 // 0 = Gemini, 1 = Claude
    @State private var showUnpairConfirm = false

    private var connectionStatusText: String {
        if !model.snapshot.isOnline {
            return String(localized: "离线")
        }
        let raw = model.snapshot.connectionLabel
        let shortTransport: String
        if raw == String(localized: "5G 直连") {
            shortTransport = "5G"
        } else if raw == String(localized: "Wi-Fi 直连") {
            shortTransport = "Wi-Fi"
        } else {
            shortTransport = raw
        }
        if let ms = model.snapshot.latencyMs {
            return "\(shortTransport.isEmpty ? "5G" : shortTransport) · \(ms)ms"
        }
        return raw
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.20)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(title: String(localized: "账户与配额"), showLogo: true)

                    // Gateway Connection & Multi-Host Switcher Pill
                    Button {
                        if model.forcedScreenArg != nil { return }
                        Task { await model.cycleHost() }
                    } label: {
                        HStack(spacing: 5) {
                            Circle()
                                .fill(model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange)
                                .frame(width: 5.5, height: 5.5)
                            Text(model.snapshot.hostName)
                                .font(.system(size: 11.5, weight: .bold))
                                .foregroundStyle(.white)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                            Spacer(minLength: 2)
                            Text(connectionStatusText)
                                .font(.system(size: 11, weight: .bold, design: .monospaced))
                                .foregroundStyle(model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                        }
                        .padding(.horizontal, 9)
                        .padding(.vertical, 6.5)
                        .background(
                            Capsule()
                                .fill(MgyWatchColors.surface)
                                .overlay(
                                    Capsule().strokeBorder(
                                        (model.snapshot.isOnline ? MgyWatchColors.green : MgyWatchColors.orange).opacity(0.45),
                                        lineWidth: 0.8
                                    )
                                )
                        )
                    }
                    .buttonStyle(.plain)

                    // Gemini 5h/7d Card (iOS Apple Green + Pace Cursor)
                    quotaCard(
                        title: "Gemini · 5h",
                        bucket: model.snapshot.geminiShort,
                        weeklyPercent: model.snapshot.geminiWeeklyPercent,
                        isSelected: selectedProvider == 0
                    )
                    .onTapGesture {
                        selectedProvider = 0
                        WKInterfaceDevice.current().play(.click)
                    }

                    // Claude 5h/7d Card
                    quotaCard(
                        title: "Claude · 5h",
                        bucket: model.snapshot.claudeShort,
                        weeklyPercent: model.snapshot.claudeWeeklyPercent,
                        isSelected: selectedProvider == 1
                    )
                    .onTapGesture {
                        selectedProvider = 1
                        WKInterfaceDevice.current().play(.click)
                    }

                    // Below-the-fold Watch Settings (scrolled via Digital Crown)
                    if model.forcedScreenArg == nil {
                        Button {
                            model.navigationPath.append(.complicationsPreview)
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "applewatch.watchface")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.indigoBright)
                                Text("表盘组件预览")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 9.5, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.muted)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 8)
                            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(MgyWatchColors.surface))
                        }
                        .buttonStyle(.plain)

                        if model.isStandalonePaired || model.isDemoMode {
                            Toggle(isOn: Binding(
                                get: { model.standalonePushEnabled },
                                set: { model.setStandalonePushEnabled($0) }
                            )) {
                                Text("独立蜂窝推送")
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(.white)
                                    .lineLimit(2)
                                    .minimumScaleFactor(0.8)
                            }
                            .tint(MgyWatchColors.indigo)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 6)
                            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(MgyWatchColors.surface))

                            Button(role: .destructive) {
                                showUnpairConfirm = true
                            } label: {
                                HStack(spacing: 5) {
                                    Image(systemName: "link.badge.minus")
                                        .font(.system(size: 11, weight: .bold))
                                    Text(model.isDemoMode ? String(localized: "退出演示模式") : String(localized: "解除手表配对"))
                                        .font(.system(size: 11.5, weight: .bold))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.72)
                                }
                                .foregroundStyle(MgyWatchColors.redLight)
                                .padding(.horizontal, 8)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 8)
                                .background(
                                    Capsule()
                                        .fill(MgyWatchColors.red.opacity(0.16))
                                        .overlay(Capsule().strokeBorder(MgyWatchColors.red.opacity(0.42), lineWidth: 0.8))
                                )
                            }
                            .buttonStyle(.plain)
                        } else {
                            HStack(spacing: 6) {
                                Image(systemName: "iphone.and.arrow.forward")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.indigoBright)
                                Text("通过 iPhone 自动连接")
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.muted)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                Spacer(minLength: 0)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 7)
                            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(MgyWatchColors.surface))
                        }
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 8)
            }
            .refreshable {
                await model.refreshDashboard()
            }
        }
        .confirmationDialog(
            model.isDemoMode ? String(localized: "退出演示模式？") : String(localized: "解除当前主机配对？"),
            isPresented: $showUnpairConfirm
        ) {
            Button(model.isDemoMode ? String(localized: "退出") : String(localized: "确认解绑"), role: .destructive) {
                Task { await model.unpairActiveHost() }
            }
            Button("取消", role: .cancel) {}
        }
    }

    private func quotaCard(title: String, bucket: WatchQuotaBucket, weeklyPercent: Int, isSelected: Bool) -> some View {
        let tint = MgyWatchColors.quotaTint(percent: bucket.remainingPercent)
        return VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(title)
                    .font(.system(size: 12, weight: .bold))
                    .foregroundStyle(.white)
                Spacer()
                Text("\(bucket.intPercent)%")
                    .font(.system(size: 12.5, weight: .bold, design: .rounded))
                    .foregroundStyle(tint)
            }

            WatchPaceProgressBar(
                progress: bucket.remainingPercent / 100.0,
                pacePosition: bucket.pacePosition,
                tint: tint
            )

            HStack(spacing: 4) {
                Text("7d \(weeklyPercent)%")
                    .font(.system(size: 10.5, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                Spacer(minLength: 2)
                Text("\(Self.localizedResetText(bucket.resetText)) 后重置")
                    .font(.system(size: 10.5, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
                    .lineLimit(1)
                    .minimumScaleFactor(0.72)
            }
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 13, style: .continuous)
                .fill(MgyWatchColors.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                        .strokeBorder(
                            isSelected ? MgyWatchColors.blue.opacity(0.80) : MgyWatchColors.surfaceBorder,
                            lineWidth: isSelected ? 1.15 : 0.8
                        )
                )
        )
    }

    private static let compactDurationRegex = try? NSRegularExpression(
        pattern: #"(?:<)?(\d+)\s*([dhm])(?![A-Za-z])"#
    )

    private static func localizedResetText(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let regex = compactDurationRegex else { return trimmed }
        let preferred = (Bundle.main.preferredLocalizations.first ?? Locale.preferredLanguages.first ?? "en").lowercased()
        if preferred.hasPrefix("en") { return trimmed }
        let ns = trimmed as NSString
        let matches = regex.matches(in: trimmed, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else { return trimmed }
        var out = trimmed
        for match in matches.reversed() {
            let fullRange = match.range
            let token = ns.substring(with: fullRange)
            let isLessThan = token.hasPrefix("<")
            let num = ns.substring(with: match.range(at: 1))
            let unit = ns.substring(with: match.range(at: 2))
            let localizedUnit: String
            if preferred.hasPrefix("zh-hant") || preferred.hasPrefix("zh-tw") || preferred.hasPrefix("zh-hk") {
                localizedUnit = unit == "d" ? "天" : (unit == "h" ? "小時" : "分")
            } else if preferred.hasPrefix("zh") {
                localizedUnit = unit == "d" ? "天" : (unit == "h" ? "小时" : "分")
            } else if preferred.hasPrefix("ja") {
                localizedUnit = unit == "d" ? "日" : (unit == "h" ? "時間" : "分")
            } else if preferred.hasPrefix("ko") {
                localizedUnit = unit == "d" ? "일" : (unit == "h" ? "시간" : "분")
            } else if preferred.hasPrefix("ru") {
                localizedUnit = unit == "d" ? "д" : (unit == "h" ? "ч" : "м")
            } else if preferred.hasPrefix("uk") {
                localizedUnit = unit == "d" ? "д" : (unit == "h" ? "год" : "хв")
            } else if preferred.hasPrefix("de") {
                localizedUnit = unit == "d" ? "T" : unit
            } else if preferred.hasPrefix("fr") {
                localizedUnit = unit == "d" ? "j" : unit
            } else if preferred.hasPrefix("it") {
                localizedUnit = unit == "d" ? "g" : unit
            } else if preferred.hasPrefix("tr") {
                localizedUnit = unit == "d" ? "g" : (unit == "h" ? "sa" : "dk")
            } else if preferred.hasPrefix("vi") {
                localizedUnit = unit == "d" ? "ng" : (unit == "h" ? "g" : "p")
            } else if preferred.hasPrefix("th") {
                localizedUnit = unit == "d" ? "วัน" : (unit == "h" ? "ชม." : "น.")
            } else if preferred.hasPrefix("id") || preferred.hasPrefix("ms") {
                localizedUnit = unit == "d" ? "hr" : (unit == "h" ? "j" : "m")
            } else if preferred.hasPrefix("ar") {
                localizedUnit = unit == "d" ? "ي" : (unit == "h" ? "س" : "د")
            } else if preferred.hasPrefix("he") {
                localizedUnit = unit == "d" ? "י'" : (unit == "h" ? "ש'" : "ד'")
            } else {
                localizedUnit = unit
            }
            let replacement = "\(isLessThan ? "<" : "")\(num)\(localizedUnit)"
            if let swiftRange = Range(fullRange, in: out) {
                out.replaceSubrange(swiftRange, with: replacement)
            }
        }
        return out
    }
}

/// Progress bar matching iOS Multigravity's quota tint gradient + Pace Cursor marker.
struct WatchPaceProgressBar: View {
    let progress: Double
    let pacePosition: Double
    let tint: Color

    var body: some View {
        GeometryReader { geo in
            let w = max(1, geo.size.width)
            let clampedProgress = max(0.02, min(1.0, progress))
            let clampedPace = max(0.06, min(0.94, pacePosition))
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.14))
                    .frame(height: 6)
                Capsule()
                    .fill(
                        LinearGradient(
                            colors: [tint.opacity(0.75), tint],
                            startPoint: .leading,
                            endPoint: .trailing
                        )
                    )
                    .frame(width: w * clampedProgress, height: 6)
                RoundedRectangle(cornerRadius: 1)
                    .fill(MgyWatchColors.orange)
                    .frame(width: 2.2, height: 10)
                    .offset(x: w * clampedPace - 1.1)
            }
            .frame(height: 10)
        }
        .frame(height: 10)
    }
}

// MARK: - Screen 08: Session Detail & Cancel View

struct WatchSessionDetailView: View {
    let cascadeId: String

    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.detailsByCascade[cascadeId] ?? WatchDemoData.detail(for: cascadeId)
    }

    private var statusBadge: (text: String, color: Color) {
        switch resolvedDetail.status.uppercased() {
        case "RUNNING": return (String(localized: "运行中"), MgyWatchColors.green)
        case "WAITING_APPROVAL": return (String(localized: "待审批"), MgyWatchColors.orange)
        case "FAILED", "CANCELLED": return (String(localized: "已停止"), MgyWatchColors.red)
        default: return (String(localized: "已完成"), MgyWatchColors.indigoBright)
        }
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: resolvedDetail.title,
                        icon: "terminal.fill",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    HStack(spacing: 6) {
                        Text(statusBadge.text)
                            .font(.system(size: 11, weight: .bold))
                            .foregroundStyle(statusBadge.color)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Capsule().fill(statusBadge.color.opacity(0.18)))

                        Text("第 \(resolvedDetail.stepCount) 步 · \(resolvedDetail.elapsedText)")
                            .font(.system(size: 11, weight: .medium, design: .monospaced))
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 2)

                    VStack(alignment: .leading, spacing: 6.5) {
                        ForEach(resolvedDetail.recentSteps.prefix(4)) { step in
                            HStack(spacing: 6) {
                                stepIcon(for: step.kind)
                                Text(step.text)
                                    .font(.system(size: 11.5, weight: step.kind == "running" ? .semibold : .medium, design: step.kind == "running" ? .monospaced : .default))
                                    .foregroundStyle(step.kind == "queued" ? MgyWatchColors.muted : Color.white.opacity(0.92))
                                    .lineLimit(1)
                                Spacer(minLength: 0)
                            }
                        }
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, 8.5)
                    .background(
                        RoundedRectangle(cornerRadius: 13, style: .continuous)
                            .fill(MgyWatchColors.surface)
                            .overlay(
                                RoundedRectangle(cornerRadius: 13, style: .continuous)
                                    .strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.8)
                            )
                    )

                    HStack(spacing: 6) {
                        Button {
                            if model.forcedScreenArg == nil {
                                model.navigationPath.append(.quickReply(cascadeId: cascadeId))
                            }
                        } label: {
                            HStack(spacing: 4.5) {
                                Image(systemName: "bubble.left.fill")
                                    .font(.system(size: 11, weight: .bold))
                                Text("插话")
                                    .font(.system(size: 12.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 6)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8.5)
                            .background(Capsule().fill(MgyWatchColors.indigo))
                        }
                        .buttonStyle(.plain)

                        Button {
                            if model.forcedScreenArg == nil {
                                Task {
                                    await model.cancelSession(cascadeId: cascadeId)
                                    detail = await model.loadDetail(cascadeId: cascadeId)
                                }
                            }
                        } label: {
                            HStack(spacing: 4.5) {
                                Image(systemName: "stop.fill")
                                    .font(.system(size: 9.5, weight: .bold))
                                Text("停止")
                                    .font(.system(size: 12.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 6)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8.5)
                            .background(Capsule().fill(MgyWatchColors.red))
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
            .refreshable {
                detail = await model.loadDetail(cascadeId: cascadeId)
            }
        }
        .task {
            if model.forcedScreenArg == nil {
                detail = await model.loadDetail(cascadeId: cascadeId)
            }
        }
    }

    @ViewBuilder
    private func stepIcon(for kind: String) -> some View {
        switch kind {
        case "done":
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 11.5))
                .foregroundStyle(MgyWatchColors.green)
        case "running":
            Image(systemName: "terminal.fill")
                .font(.system(size: 11))
                .foregroundStyle(MgyWatchColors.indigoBright)
        default:
            Image(systemName: "hourglass")
                .font(.system(size: 11))
                .foregroundStyle(MgyWatchColors.orange)
        }
    }
}

// MARK: - Screen 09: Watch Face Complications Preview View

struct WatchComplicationsPreviewView: View {
    @State private var model = WatchAppModel.shared

    private var pendingCount: Int {
        model.snapshot.pendingApprovalCount
    }

    private var runningCount: Int {
        model.snapshot.runningCount
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: String(localized: "表盘组件"),
                        icon: "applewatch.watchface",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    HStack(spacing: 4) {
                        Text("Modular 矩形 + 圆形")
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        Spacer(minLength: 2)
                        Text("5G 实时")
                            .font(.system(size: 10.5, weight: .bold))
                            .foregroundStyle(MgyWatchColors.green)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                    }
                    .padding(.horizontal, 2)

                    // Rectangular Modular Complication Preview
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 5) {
                            MgyWatchLogo(width: 17, height: 11.5)
                            Text("Gemini · 5h")
                                .font(.system(size: 12, weight: .bold))
                                .foregroundStyle(.white)
                            Spacer()
                            Text("\(model.snapshot.geminiShort.intPercent)%")
                                .font(.system(size: 12, weight: .bold, design: .rounded))
                                .foregroundStyle(MgyWatchColors.quotaTint(percent: model.snapshot.geminiShort.remainingPercent))
                        }

                        WatchPaceProgressBar(
                            progress: model.snapshot.geminiShort.remainingPercent / 100.0,
                            pacePosition: model.snapshot.geminiShort.pacePosition,
                            tint: MgyWatchColors.quotaTint(percent: model.snapshot.geminiShort.remainingPercent)
                        )

                        HStack(spacing: 4) {
                            HStack(spacing: 4) {
                                Circle()
                                    .fill(MgyWatchColors.green)
                                    .frame(width: 5.5, height: 5.5)
                                Text("\(runningCount) 运行中")
                                    .font(.system(size: 10.5, weight: .semibold))
                                    .foregroundStyle(Color.white.opacity(0.84))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            Spacer(minLength: 2)
                            Text("\(pendingCount) 待审批")
                                .font(.system(size: 10.5, weight: .bold))
                                .foregroundStyle(pendingCount > 0 ? MgyWatchColors.orange : MgyWatchColors.muted)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                        }
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .fill(MgyWatchColors.surface)
                            .overlay(
                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                    .strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.8)
                            )
                    )

                    // Circular Complications Trio
                    HStack(spacing: 8) {
                        // 1. Circular Quota Ring
                        ZStack {
                            Circle()
                                .stroke(Color.white.opacity(0.14), lineWidth: 4.5)
                            Circle()
                                .trim(from: 0, to: model.snapshot.geminiShort.remainingPercent / 100.0)
                                .stroke(
                                    MgyWatchColors.quotaTint(percent: model.snapshot.geminiShort.remainingPercent),
                                    style: StrokeStyle(lineWidth: 4.5, lineCap: .round)
                                )
                                .rotationEffect(.degrees(-90))
                            VStack(spacing: 0) {
                                Text("\(model.snapshot.geminiShort.intPercent)")
                                    .font(.system(size: 13.5, weight: .bold, design: .rounded))
                                    .foregroundStyle(.white)
                                Text("5h")
                                    .font(.system(size: 9.5, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.muted)
                            }
                        }
                        .frame(width: 48, height: 48)

                        // 2. Circular Pending Count Ring
                        ZStack {
                            Circle()
                                .fill(MgyWatchColors.orange.opacity(0.14))
                            Circle()
                                .stroke(MgyWatchColors.orange, lineWidth: 3.5)
                            VStack(spacing: 0) {
                                Text("\(pendingCount)")
                                    .font(.system(size: 14, weight: .bold, design: .rounded))
                                    .foregroundStyle(.white)
                                Text(pendingCount > 0 ? String(localized: "待批") : String(localized: "清空"))
                                    .font(.system(size: 9.5, weight: .bold))
                                    .foregroundStyle(pendingCount > 0 ? MgyWatchColors.orange : MgyWatchColors.green)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.55)
                                    .padding(.horizontal, 4)
                            }
                        }
                        .frame(width: 48, height: 48)

                        // 3. Circular Official Brand Launcher
                        ZStack {
                            Circle()
                                .fill(MgyWatchColors.indigo.opacity(0.24))
                            Circle()
                                .stroke(MgyWatchColors.indigo, lineWidth: 2.2)
                            MgyWatchLogo(width: 24, height: 16.5)
                        }
                        .frame(width: 48, height: 48)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.top, 2)
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
        }
    }
}
