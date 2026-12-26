import SwiftUI
import WatchKit

// MARK: - Screen 05: Quick Reply View (Native Dictation / Scribble + Preset Chips)

struct WatchQuickReplyView: View {
    let cascadeId: String

    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?
    @State private var isLoading = false
    @State private var loadFailed = false
    @State private var isSending = false

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.placeholderDetail(for: cascadeId)
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 6.5) {
                    WatchTopHeader(
                        title: WatchL10n.tr("快捷回复"),
                        icon: "checkmark.circle.fill",
                        iconColor: MgyWatchColors.green
                    )

                    let previewText = resolvedDetail.latestAgentText.trimmingCharacters(in: .whitespacesAndNewlines)
                    if isLoading && previewText.isEmpty {
                        HStack(spacing: 6) {
                            ProgressView()
                                .tint(MgyWatchColors.indigoBright)
                                .scaleEffect(0.7)
                            Text(WatchL10n.tr("加载中..."))
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(MgyWatchColors.muted)
                        }
                        .padding(.horizontal, 2)
                    } else if !previewText.isEmpty {
                        Text(previewText)
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(Color.white.opacity(0.86))
                            .lineLimit(4)
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.horizontal, 2)
                    } else if loadFailed {
                        Button {
                            Task { await reloadDetail() }
                        } label: {
                            Text(WatchL10n.tr("加载失败，轻点重试"))
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(MgyWatchColors.orange)
                                .padding(.horizontal, 2)
                        }
                        .buttonStyle(.plain)
                    }

                    HStack(spacing: 6) {
                        TextFieldLink(prompt: Text(WatchL10n.tr("语音听写回复"))) {
                            HStack(spacing: 4.5) {
                                Image(systemName: "mic.fill")
                                    .font(.system(size: 11.5, weight: .bold))
                                Text(WatchL10n.tr("听写"))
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

                        TextFieldLink(prompt: Text(WatchL10n.tr("手写或键入回复"))) {
                            HStack(spacing: 4.5) {
                                Image(systemName: "scribble")
                                    .font(.system(size: 11.5, weight: .bold))
                                Text(WatchL10n.tr("手写"))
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
        .task(id: cascadeId) {
            if model.forcedScreenArg == nil {
                await reloadDetail()
            }
        }
    }

    private func reloadDetail() async {
        isLoading = true
        loadFailed = false
        let res = await model.loadDetailWithStatus(cascadeId: cascadeId)
        detail = res.detail
        loadFailed = !res.didLoadLive
        isLoading = false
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
        if model.isDemoMode || model.forcedScreenArg != nil {
            return model.workspaces.isEmpty ? WatchDemoData.workspaces : model.workspaces
        }
        return model.workspaces
    }

    private var currentWorkspace: WatchWorkspaceItem? {
        guard !workspaces.isEmpty else { return nil }
        return workspaces[selectedWorkspaceIndex % workspaces.count]
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.24)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: WatchL10n.tr("语音指令"),
                        icon: "waveform",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    if let ws = currentWorkspace {
                        Button {
                            guard workspaces.count > 1 else { return }
                            selectedWorkspaceIndex = (selectedWorkspaceIndex + 1) % workspaces.count
                            WKInterfaceDevice.current().play(.click)
                        } label: {
                            HStack(spacing: 5.5) {
                                Circle()
                                    .fill(MgyWatchColors.green)
                                    .frame(width: 5.5, height: 5.5)
                                Text("\(ws.hostName) · \(ws.name)")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                Spacer(minLength: 2)
                                if workspaces.count > 1 {
                                    Image(systemName: "chevron.up.chevron.down")
                                        .font(.system(size: 9.5, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.muted)
                                }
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
                    } else {
                        Button {
                            Task { await model.refreshDashboard() }
                        } label: {
                            HStack(spacing: 5.5) {
                                if model.isRefreshing {
                                    ProgressView()
                                        .tint(MgyWatchColors.indigoBright)
                                        .scaleEffect(0.68)
                                } else {
                                    Circle()
                                        .fill(MgyWatchColors.orange)
                                        .frame(width: 5.5, height: 5.5)
                                }
                                Text(model.isRefreshing ? WatchL10n.tr("加载中...") : WatchL10n.tr("暂无可用工作区"))
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.muted)
                                    .lineLimit(1)
                                Spacer(minLength: 2)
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
                    }

                    TextFieldLink(prompt: Text(WatchL10n.tr("听写或输入新任务指令"))) {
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

                            Text(draftText.isEmpty ? WatchL10n.tr("轻点开始语音听写新任务...") : "“\(draftText)”")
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
                                Text(WatchL10n.tr("发送任务"))
                                    .font(.system(size: 12.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 9)
                            .background(
                                Capsule().fill((draftText.isEmpty || currentWorkspace == nil) ? MgyWatchColors.indigo.opacity(0.45) : MgyWatchColors.indigo)
                            )
                        }
                        .buttonStyle(.plain)
                        .disabled(draftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || currentWorkspace == nil || isSending)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 6)
            }
        }
        .task {
            if model.forcedScreenArg == nil && !model.isDemoMode && model.workspaces.isEmpty {
                await model.refreshDashboard()
            }
        }
    }

    private func sendPrompt() {
        let clean = draftText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, let ws = currentWorkspace, !isSending, model.forcedScreenArg == nil else { return }
        isSending = true
        Task {
            let ok = await model.sendNewVoicePrompt(workspace: ws, text: clean)
            isSending = false
            if ok { dismiss() }
        }
    }
}

// MARK: - Screen 07: Quota & Gateway Health View (5h + 7d Dual-Bar + Multi-Account + Language)

struct WatchQuotaGatewayView: View {
    @State private var model = WatchAppModel.shared
    @State private var selectedAccountId: String? = nil
    @State private var showUnpairConfirm = false

    private var connectionStatusText: String {
        if !model.snapshot.isOnline {
            return WatchL10n.tr("离线")
        }
        let raw = model.snapshot.connectionLabel
        let shortTransport: String
        if raw == WatchL10n.tr("5G 直连") {
            shortTransport = "5G"
        } else if raw == WatchL10n.tr("Wi-Fi 直连") {
            shortTransport = "Wi-Fi"
        } else {
            shortTransport = raw
        }
        if let ms = model.snapshot.latencyMs {
            return "\(shortTransport.isEmpty ? "5G" : shortTransport) · \(ms)ms"
        }
        return raw
    }

    private var displayedAccount: WatchAccountQuotaSummary? {
        if let sid = selectedAccountId,
           let matched = model.snapshot.accounts.first(where: { $0.id == sid }) {
            return matched
        }
        return model.snapshot.currentAccount
    }

    private var displayedGemini5h: WatchQuotaBucket? {
        displayedAccount?.gemini5h ?? (model.snapshot.accounts.isEmpty ? model.snapshot.resolvedGemini5h : nil)
    }

    private var displayedGemini7d: WatchQuotaBucket? {
        displayedAccount?.geminiWeekly ?? (model.snapshot.accounts.isEmpty ? model.snapshot.resolvedGeminiWeekly : nil)
    }

    private var displayedClaude5h: WatchQuotaBucket? {
        displayedAccount?.claude5h ?? (model.snapshot.accounts.isEmpty ? model.snapshot.resolvedClaude5h : nil)
    }

    private var displayedClaude7d: WatchQuotaBucket? {
        displayedAccount?.claudeWeekly ?? (model.snapshot.accounts.isEmpty ? model.snapshot.resolvedClaudeWeekly : nil)
    }

    private var languageSummaryText: String {
        switch model.languagePreference {
        case WatchL10n.followPhonePreference:
            return WatchL10n.nativeName(for: model.effectiveLanguageCode)
        case WatchL10n.systemPreference:
            return WatchL10n.tr("跟随手表系统")
        default:
            return WatchL10n.nativeName(for: model.languagePreference)
        }
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.20)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(title: WatchL10n.tr("账户与配额"), showLogo: true)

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

                    // Selected / Active Account Header Pill (when account info is available)
                    if let acct = displayedAccount {
                        HStack(spacing: 5) {
                            Circle()
                                .fill(acct.isCurrent ? MgyWatchColors.green : MgyWatchColors.blue)
                                .frame(width: 5.5, height: 5.5)
                            Text(acct.shortLabel)
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(Color.white.opacity(0.92))
                                .lineLimit(1)
                                .minimumScaleFactor(0.78)
                            Spacer(minLength: 2)
                            if acct.isCurrent {
                                Text(WatchL10n.tr("当前"))
                                    .font(.system(size: 9.5, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.green)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(Capsule().fill(MgyWatchColors.green.opacity(0.18)))
                            } else if let tier = acct.subscriptionTier, !tier.isEmpty {
                                Text(tier)
                                    .font(.system(size: 9.5, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.muted)
                                    .lineLimit(1)
                            }
                        }
                        .padding(.horizontal, 4)
                    }

                    // Gemini 5h & 7d Dual-Bar Card
                    dualQuotaCard(
                        provider: "Gemini",
                        bucket5h: displayedGemini5h,
                        bucket7d: displayedGemini7d
                    )

                    // Claude 5h & 7d Dual-Bar Card
                    dualQuotaCard(
                        provider: "Claude",
                        bucket5h: displayedClaude5h,
                        bucket7d: displayedClaude7d
                    )

                    // Multi-Account Overview List (shown automatically when 2+ accounts exist)
                    if model.snapshot.accounts.count > 1 {
                        VStack(alignment: .leading, spacing: 5) {
                            Text(WatchL10n.trFormat("全部账号 (%lld)", Int64(model.snapshot.accounts.count)))
                                .font(.system(size: 10.5, weight: .bold))
                                .foregroundStyle(MgyWatchColors.muted)
                                .padding(.horizontal, 4)
                                .padding(.top, 2)

                            ForEach(model.snapshot.accounts) { acct in
                                let isViewing = displayedAccount?.id == acct.id
                                Button {
                                    selectedAccountId = acct.id
                                    WKInterfaceDevice.current().play(.click)
                                } label: {
                                    accountOverviewRow(acct: acct, isSelected: isViewing)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }

                    // Below-the-fold Watch Settings (scrolled via Digital Crown)
                    if model.forcedScreenArg == nil {
                        Button {
                            model.navigationPath.append(.languageSettings)
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "globe")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.indigoBright)
                                Text(WatchL10n.tr("语言"))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(.white)
                                    .lineLimit(1)
                                Spacer(minLength: 4)
                                Text(languageSummaryText)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.muted)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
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

                        Button {
                            model.navigationPath.append(.complicationsPreview)
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "applewatch.watchface")
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.indigoBright)
                                Text(WatchL10n.tr("表盘组件预览"))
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
                                Text(WatchL10n.tr("独立蜂窝推送"))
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
                                    Text(model.isDemoMode ? WatchL10n.tr("退出演示模式") : WatchL10n.tr("解除手表配对"))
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
                                    .flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(MgyWatchColors.indigoBright)
                                Text(WatchL10n.tr("通过 iPhone 自动连接"))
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
            model.isDemoMode ? WatchL10n.tr("退出演示模式？") : WatchL10n.tr("解除当前主机配对？"),
            isPresented: $showUnpairConfirm
        ) {
            Button(model.isDemoMode ? WatchL10n.tr("退出") : WatchL10n.tr("确认解绑"), role: .destructive) {
                Task { await model.unpairActiveHost() }
            }
            Button(WatchL10n.tr("取消"), role: .cancel) {}
        }
    }

    private func formattedResetFooter(_ raw: String) -> String {
        let localized = WatchL10n.localizedResetText(raw, code: model.effectiveLanguageCode)
        if WatchL10n.isStatusKeywordReset(raw) {
            return localized
        }
        return WatchL10n.trFormat("%@ 后重置", code: model.effectiveLanguageCode, localized)
    }

    private func dualQuotaCard(provider: String, bucket5h: WatchQuotaBucket?, bucket7d: WatchQuotaBucket?) -> some View {
        let tightestPercent: Double? = {
            switch (bucket5h, bucket7d) {
            case let (b5?, b7?): return min(b5.remainingPercent, b7.remainingPercent)
            case let (b5?, nil): return b5.remainingPercent
            case let (nil, b7?): return b7.remainingPercent
            case (nil, nil): return nil
            }
        }()
        let borderColor: Color = {
            guard let t = tightestPercent else { return MgyWatchColors.surfaceBorder }
            if t <= 20 { return MgyWatchColors.red.opacity(0.65) }
            if t < 50 { return MgyWatchColors.orange.opacity(0.50) }
            return MgyWatchColors.surfaceBorder
        }()

        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 4) {
                Text(provider)
                    .font(.system(size: 12, weight: .bold))
                    .foregroundStyle(.white)
                Spacer(minLength: 2)
                if let b5 = bucket5h, let b7 = bucket7d {
                    let tightIs7d = b7.remainingPercent < b5.remainingPercent
                    Text(tightIs7d ? "7d" : "5h")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundStyle(MgyWatchColors.muted)
                    Text(WatchL10n.formatPercent(tightIs7d ? b7.remainingPercent : b5.remainingPercent, code: model.effectiveLanguageCode))
                        .font(.system(size: 12, weight: .bold, design: .rounded))
                        .foregroundStyle(MgyWatchColors.quotaTint(percent: tightIs7d ? b7.remainingPercent : b5.remainingPercent))
                } else if let only = bucket7d ?? bucket5h {
                    Text(bucket7d != nil && bucket5h == nil ? "7d" : "5h")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundStyle(MgyWatchColors.muted)
                    Text(WatchL10n.formatPercent(only.remainingPercent, code: model.effectiveLanguageCode))
                        .font(.system(size: 12, weight: .bold, design: .rounded))
                        .foregroundStyle(MgyWatchColors.quotaTint(percent: only.remainingPercent))
                } else {
                    Text("--")
                        .font(.system(size: 12, weight: .bold, design: .rounded))
                        .foregroundStyle(MgyWatchColors.muted)
                }
            }

            if let b5 = bucket5h {
                quotaBucketRow(windowLabel: "5h", bucket: b5)
            }
            if let b7 = bucket7d {
                quotaBucketRow(windowLabel: "7d", bucket: b7)
            }
            if bucket5h == nil && bucket7d == nil {
                WatchPaceProgressBar(progress: 0, pacePosition: nil, tint: MgyWatchColors.muted)
                Text("--")
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
            }
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 13, style: .continuous)
                .fill(MgyWatchColors.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                        .strokeBorder(borderColor, lineWidth: tightestPercent.map { $0 <= 20 ? 1.1 : 0.8 } ?? 0.8)
                )
        )
    }

    private func quotaBucketRow(windowLabel: String, bucket: WatchQuotaBucket) -> some View {
        let tint = MgyWatchColors.quotaTint(percent: bucket.remainingPercent)
        return VStack(alignment: .leading, spacing: 3.5) {
            HStack(spacing: 4) {
                Text(windowLabel)
                    .font(.system(size: 10, weight: .bold, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(0.84))
                Text(WatchL10n.formatPercent(bucket.remainingPercent, code: model.effectiveLanguageCode))
                    .font(.system(size: 10.5, weight: .bold, design: .rounded))
                    .foregroundStyle(tint)
                Spacer(minLength: 2)
                Text(formattedResetFooter(bucket.resetText))
                    .font(.system(size: 9.5, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
                    .lineLimit(1)
                    .minimumScaleFactor(0.70)
            }

            WatchPaceProgressBar(
                progress: bucket.remainingPercent / 100.0,
                pacePosition: bucket.pacePosition,
                tint: tint
            )
        }
    }

    private func accountOverviewRow(acct: WatchAccountQuotaSummary, isSelected: Bool) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 4) {
                Circle()
                    .fill(acct.isCurrent ? MgyWatchColors.green : MgyWatchColors.muted.opacity(0.6))
                    .frame(width: 5, height: 5)
                Text(acct.shortLabel)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundStyle(.white)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                Spacer(minLength: 2)
                if acct.isCurrent {
                    Text(WatchL10n.tr("当前"))
                        .font(.system(size: 9, weight: .bold))
                        .foregroundStyle(MgyWatchColors.green)
                }
            }

            HStack(spacing: 6) {
                compactProviderPill(prefix: "G", b5: acct.gemini5h, b7: acct.geminiWeekly)
                Spacer(minLength: 2)
                compactProviderPill(prefix: "C", b5: acct.claude5h, b7: acct.claudeWeekly)
            }
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 7)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(MgyWatchColors.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .strokeBorder(
                            isSelected ? MgyWatchColors.blue.opacity(0.80) : MgyWatchColors.surfaceBorder,
                            lineWidth: isSelected ? 1.1 : 0.75
                        )
                )
        )
    }

    private func compactProviderPill(prefix: String, b5: WatchQuotaBucket?, b7: WatchQuotaBucket?) -> some View {
        HStack(spacing: 2.5) {
            Text(prefix)
                .font(.system(size: 9.5, weight: .bold, design: .monospaced))
                .foregroundStyle(MgyWatchColors.muted)
            if let b5 {
                Text(WatchL10n.formatPercent(b5.remainingPercent, code: model.effectiveLanguageCode))
                    .font(.system(size: 10, weight: .bold, design: .rounded))
                    .foregroundStyle(MgyWatchColors.quotaTint(percent: b5.remainingPercent))
            }
            if b5 != nil && b7 != nil {
                Text("/")
                    .font(.system(size: 9, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
            }
            if let b7 {
                Text(WatchL10n.formatPercent(b7.remainingPercent, code: model.effectiveLanguageCode))
                    .font(.system(size: 10, weight: .bold, design: .rounded))
                    .foregroundStyle(MgyWatchColors.quotaTint(percent: b7.remainingPercent))
            }
            if b5 == nil && b7 == nil {
                Text("--")
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(MgyWatchColors.muted)
            }
        }
        .lineLimit(1)
        .minimumScaleFactor(0.75)
    }
}

// MARK: - Watch Language Selector View

struct WatchLanguageSettingsView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 5.5) {
                    WatchTopHeader(
                        title: WatchL10n.tr("语言"),
                        icon: "globe",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    languageRow(
                        title: WatchL10n.tr("跟随 iPhone"),
                        subtitle: model.syncedPhoneLanguage.map { WatchL10n.nativeName(for: $0) },
                        isSelected: model.languagePreference == WatchL10n.followPhonePreference
                    ) {
                        model.setLanguagePreference(WatchL10n.followPhonePreference)
                        dismiss()
                    }

                    languageRow(
                        title: WatchL10n.tr("跟随手表系统"),
                        subtitle: WatchL10n.nativeName(for: WatchL10n.systemLanguageCode()),
                        isSelected: model.languagePreference == WatchL10n.systemPreference
                    ) {
                        model.setLanguagePreference(WatchL10n.systemPreference)
                        dismiss()
                    }

                    ForEach(WatchL10n.supportedLanguages) { lang in
                        languageRow(
                            title: lang.nativeName,
                            subtitle: nil,
                            isSelected: model.languagePreference == lang.code
                        ) {
                            model.setLanguagePreference(lang.code)
                            dismiss()
                        }
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 8)
            }
        }
    }

    private func languageRow(title: String, subtitle: String?, isSelected: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 6) {
                VStack(alignment: .leading, spacing: 1.5) {
                    Text(title)
                        .font(.system(size: 11.5, weight: isSelected ? .bold : .medium))
                        .foregroundStyle(.white)
                        .lineLimit(1)
                        .minimumScaleFactor(0.78)
                    if let subtitle, !subtitle.isEmpty {
                        Text(subtitle)
                            .font(.system(size: 9.5, weight: .medium))
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                    }
                }
                Spacer(minLength: 4)
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12.5, weight: .bold))
                        .foregroundStyle(MgyWatchColors.indigoBright)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 7.5)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(isSelected ? MgyWatchColors.indigo.opacity(0.22) : MgyWatchColors.surface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .strokeBorder(
                                isSelected ? MgyWatchColors.indigo.opacity(0.65) : MgyWatchColors.surfaceBorder,
                                lineWidth: 0.8
                            )
                    )
            )
        }
        .buttonStyle(.plain)
    }
}

/// Progress bar matching iOS Multigravity's quota tint gradient + optional real Pace Cursor marker.
struct WatchPaceProgressBar: View {
    let progress: Double
    let pacePosition: Double?
    let tint: Color

    var body: some View {
        GeometryReader { geo in
            let w = max(1, geo.size.width)
            let clampedProgress = max(0.0, min(1.0, progress))
            let visualFill = clampedProgress > 0 ? max(0.03, clampedProgress) : 0.0
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.14))
                    .frame(height: 6)
                if visualFill > 0 {
                    Capsule()
                        .fill(
                            LinearGradient(
                                colors: [tint.opacity(0.75), tint],
                                startPoint: .leading,
                                endPoint: .trailing
                            )
                        )
                        .frame(width: w * visualFill, height: 6)
                }
                if let pacePosition {
                    let clampedPace = max(0.06, min(0.94, pacePosition))
                    RoundedRectangle(cornerRadius: 1)
                        .fill(MgyWatchColors.orange)
                        .frame(width: 2.2, height: 10)
                        .offset(x: w * clampedPace - 1.1)
                }
            }
            .frame(height: 10)
        }
        .frame(height: 10)
    }
}

// MARK: - Screen 08: Session Context & Control View

struct WatchSessionDetailView: View {
    let cascadeId: String

    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?
    @State private var isLoading = false
    @State private var loadFailed = false
    @State private var expandedMessageIds: Set<String> = []

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.placeholderDetail(for: cascadeId)
    }

    private var isRunning: Bool {
        resolvedDetail.status.uppercased() == "RUNNING"
    }

    private var statusBadge: (text: String, icon: String, color: Color) {
        switch resolvedDetail.status.uppercased() {
        case "RUNNING": return (WatchL10n.tr("运行中"), "terminal.fill", MgyWatchColors.green)
        case "WAITING_APPROVAL": return (WatchL10n.tr("待审批"), "exclamationmark.triangle.fill", MgyWatchColors.orange)
        case "FAILED", "CANCELLED": return (WatchL10n.tr("已停止"), "xmark.circle.fill", MgyWatchColors.red)
        default: return (WatchL10n.tr("已完成"), "checkmark.circle.fill", MgyWatchColors.indigoBright)
        }
    }

    private var displayedMessages: [WatchChatMessage] {
        resolvedDetail.resolvedMessages
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: resolvedDetail.title,
                        icon: statusBadge.icon,
                        iconColor: statusBadge.color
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

                        if resolvedDetail.stepCount > 0 {
                            Text(WatchL10n.trFormat("第 %lld 步 · %@", Int64(resolvedDetail.stepCount), resolvedDetail.elapsedText))
                                .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                .foregroundStyle(MgyWatchColors.muted)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                        }
                        Spacer(minLength: 0)
                        if isLoading && !displayedMessages.isEmpty {
                            ProgressView()
                                .tint(MgyWatchColors.indigoBright)
                                .scaleEffect(0.62)
                        }
                    }
                    .padding(.horizontal, 2)

                    if let pending = resolvedDetail.pendingInteraction, model.forcedScreenArg == nil {
                        Button {
                            let route: WatchRoute = pending.isHighRisk
                                ? .highRiskApproval(cascadeId: cascadeId)
                                : .standardApproval(cascadeId: cascadeId)
                            model.navigationPath.append(route)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.orange)
                                Text(pending.isHighRisk ? WatchL10n.tr("待审批 · 高危") : WatchL10n.tr("待审批"))
                                    .font(.system(size: 11.5, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.orange)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                                Spacer(minLength: 2)
                                Image(systemName: "chevron.right")
                                    .flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 10, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.orange)
                            }
                            .padding(.horizontal, 9)
                            .padding(.vertical, 7)
                            .background(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .fill(MgyWatchColors.orange.opacity(0.14))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                                            .strokeBorder(MgyWatchColors.orange.opacity(0.52), lineWidth: 0.9)
                                    )
                            )
                        }
                        .buttonStyle(.plain)
                    }

                    // Active running task steps (always kept compact for running sessions & preview)
                    if (isRunning || model.forcedScreenArg == "08_session_detail") && !resolvedDetail.recentSteps.isEmpty {
                        VStack(alignment: .leading, spacing: 5.5) {
                            ForEach(resolvedDetail.recentSteps.prefix(3)) { step in
                                HStack(spacing: 6) {
                                    stepIcon(for: step.kind)
                                    Text(step.text)
                                        .font(.system(size: 11, weight: step.kind == "running" ? .semibold : .medium, design: step.kind == "running" ? .monospaced : .default))
                                        .foregroundStyle(step.kind == "queued" ? MgyWatchColors.muted : Color.white.opacity(0.92))
                                        .lineLimit(1)
                                    Spacer(minLength: 0)
                                }
                            }
                        }
                        .padding(.horizontal, 9)
                        .padding(.vertical, 7.5)
                        .background(
                            RoundedRectangle(cornerRadius: 13, style: .continuous)
                                .fill(MgyWatchColors.surface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                                        .strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.8)
                                )
                        )
                    }

                    // Readable recent conversation context (last 4-6 user/agent/error messages)
                    if model.forcedScreenArg != "08_session_detail" {
                        if displayedMessages.isEmpty {
                            contextEmptyStateCard
                        } else {
                            VStack(alignment: .leading, spacing: 6) {
                                ForEach(Array(displayedMessages.enumerated()), id: \.element.id) { idx, msg in
                                    let isLast = (idx == displayedMessages.count - 1)
                                    messageBubbleCard(msg, isLatest: isLast)
                                }
                            }
                        }
                    }

                    // Primary Action Controls
                    if isRunning {
                        HStack(spacing: 6) {
                            Button {
                                if model.forcedScreenArg == nil {
                                    model.navigationPath.append(.quickReply(cascadeId: cascadeId))
                                }
                            } label: {
                                HStack(spacing: 4.5) {
                                    Image(systemName: "bubble.left.fill")
                                        .font(.system(size: 11, weight: .bold))
                                    Text(WatchL10n.tr("插话"))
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
                                        await reloadDetail()
                                    }
                                }
                            } label: {
                                HStack(spacing: 4.5) {
                                    Image(systemName: "stop.fill")
                                        .font(.system(size: 9.5, weight: .bold))
                                    Text(WatchL10n.tr("停止"))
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
                    } else {
                        Button {
                            if model.forcedScreenArg == nil {
                                model.navigationPath.append(.quickReply(cascadeId: cascadeId))
                            }
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "bubble.left.fill")
                                    .font(.system(size: 11.5, weight: .bold))
                                Text(WatchL10n.tr("回复"))
                                    .font(.system(size: 12.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .foregroundStyle(.white)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8.5)
                            .background(Capsule().fill(MgyWatchColors.indigo))
                        }
                        .buttonStyle(.plain)
                    }

                    // Handoff to iPhone for full markdown / diffs / media
                    if model.forcedScreenArg == nil {
                        Button {
                            model.openCascadeOnPhone(cascadeId: cascadeId)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "iphone")
                                    .font(.system(size: 11, weight: .semibold))
                                Text(WatchL10n.tr("在 iPhone 查看"))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
                            .foregroundStyle(MgyWatchColors.indigoBright)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 7.5)
                            .background(
                                Capsule()
                                    .fill(MgyWatchColors.indigo.opacity(0.16))
                                    .overlay(Capsule().strokeBorder(MgyWatchColors.indigo.opacity(0.42), lineWidth: 0.8))
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.bottom, 8)
            }
            .refreshable {
                await reloadDetail()
            }
        }
        .task(id: cascadeId) {
            if model.forcedScreenArg == nil {
                await reloadDetail()
            }
        }
    }

    private func reloadDetail() async {
        isLoading = true
        loadFailed = false
        let res = await model.loadDetailWithStatus(cascadeId: cascadeId)
        detail = res.detail
        loadFailed = !res.didLoadLive
        isLoading = false
    }

    @ViewBuilder
    private var contextEmptyStateCard: some View {
        Group {
            if isLoading {
                HStack(spacing: 6) {
                    ProgressView()
                        .tint(MgyWatchColors.indigoBright)
                        .scaleEffect(0.72)
                    Text(WatchL10n.tr("加载中..."))
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(MgyWatchColors.muted)
                    Spacer(minLength: 0)
                }
            } else if loadFailed {
                Button {
                    Task { await reloadDetail() }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 11, weight: .bold))
                            .foregroundStyle(MgyWatchColors.orange)
                        Text(WatchL10n.tr("加载失败，轻点重试"))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(MgyWatchColors.orange)
                            .fixedSize(horizontal: false, vertical: true)
                        Spacer(minLength: 0)
                    }
                }
                .buttonStyle(.plain)
            } else {
                HStack(spacing: 6) {
                    Text(isRunning ? WatchL10n.tr("运行中...") : WatchL10n.tr("暂无对话记录"))
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(MgyWatchColors.muted)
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
    }

    @ViewBuilder
    private func messageBubbleCard(_ msg: WatchChatMessage, isLatest: Bool) -> some View {
        let isUser = msg.role == "user"
        let isError = msg.role == "error"
        let isExpanded = isLatest || isError || expandedMessageIds.contains(msg.id)
        let lineLimitValue: Int? = isExpanded ? nil : (isUser ? 4 : 6)

        let bgColor: Color = isUser
            ? MgyWatchColors.indigo.opacity(0.20)
            : (isError ? MgyWatchColors.red.opacity(0.14) : MgyWatchColors.surface)
        let borderColor: Color = isUser
            ? MgyWatchColors.indigo.opacity(0.45)
            : (isError ? MgyWatchColors.red.opacity(0.48) : MgyWatchColors.surfaceBorder)

        Button {
            guard !isLatest && !isError else { return }
            if expandedMessageIds.contains(msg.id) {
                expandedMessageIds.remove(msg.id)
            } else {
                expandedMessageIds.insert(msg.id)
            }
            WKInterfaceDevice.current().play(.click)
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 4) {
                    if isUser {
                        Image(systemName: "person.fill")
                            .font(.system(size: 9.5, weight: .bold))
                            .foregroundStyle(MgyWatchColors.indigoBright)
                        Text(WatchL10n.tr("我"))
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(MgyWatchColors.indigoBright)
                    } else if isError {
                        Image(systemName: "exclamationmark.circle.fill")
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(MgyWatchColors.redLight)
                        Text("Error")
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(MgyWatchColors.redLight)
                    } else {
                        MgyWatchLogo(width: 13, height: 8.5)
                        Text("AI")
                            .font(.system(size: 10, weight: .bold, design: .rounded))
                            .foregroundStyle(MgyWatchColors.muted)
                    }
                    Spacer(minLength: 0)
                }

                Text(msg.text)
                    .font(.system(size: 11.5, weight: .regular))
                    .foregroundStyle(Color.white.opacity(isUser ? 0.94 : 0.90))
                    .multilineTextAlignment(.leading)
                    .lineLimit(lineLimitValue)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 9)
            .padding(.vertical, 7.5)
            .background(
                RoundedRectangle(cornerRadius: 13, style: .continuous)
                    .fill(bgColor)
                    .overlay(
                        RoundedRectangle(cornerRadius: 13, style: .continuous)
                            .strokeBorder(borderColor, lineWidth: 0.8)
                    )
            )
        }
        .buttonStyle(.plain)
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

    private var primaryQuota: WatchComplicationQuotaDisplay {
        model.snapshot.complicationPrimaryQuota
            ?? WatchComplicationQuotaDisplay(
                providerName: "Gemini",
                windowLabel: "5h",
                bucket: model.snapshot.geminiShort,
                secondaryWindowLabel: "7d",
                secondaryPercent: model.snapshot.geminiWeeklyPercent,
                secondaryBucket: WatchQuotaBucket(remainingPercent: Double(model.snapshot.geminiWeeklyPercent), resetText: "--", pacePosition: nil)
            )
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.18)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: WatchL10n.tr("表盘组件"),
                        icon: "applewatch.watchface",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    HStack(spacing: 4) {
                        Text(WatchL10n.tr("Modular 矩形 + 圆形"))
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        Spacer(minLength: 2)
                        Text(WatchL10n.tr("5G 实时"))
                            .font(.system(size: 10.5, weight: .bold))
                            .foregroundStyle(MgyWatchColors.green)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                    }
                    .padding(.horizontal, 2)

                    // Rectangular Modular Complication Preview (matches WatchQuotaComplicationView dual-bar layout)
                    VStack(alignment: .leading, spacing: 4.5) {
                        if let b5 = primaryQuota.bucket5h, let b7 = primaryQuota.bucket7d {
                            HStack(spacing: 5) {
                                MgyWatchLogo(width: 15, height: 10)
                                Text(primaryQuota.providerName)
                                    .font(.system(size: 11.5, weight: .bold))
                                    .foregroundStyle(.white)
                                Spacer(minLength: 2)
                                if pendingCount > 0 {
                                    Text(WatchL10n.trFormat("%lld 待审批", Int64(pendingCount)))
                                        .font(.system(size: 10, weight: .bold))
                                        .foregroundStyle(MgyWatchColors.orange)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.75)
                                } else {
                                    HStack(spacing: 3.5) {
                                        Circle()
                                            .fill(runningCount > 0 ? MgyWatchColors.green : MgyWatchColors.muted)
                                            .frame(width: 5, height: 5)
                                        Text(WatchL10n.trFormat("%lld 运行中", Int64(runningCount)))
                                            .font(.system(size: 10, weight: .semibold))
                                            .foregroundStyle(Color.white.opacity(0.84))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.75)
                                    }
                                }
                            }

                            previewCompactQuotaRow(label: "5h", bucket: b5, isPrimary: primaryQuota.windowLabel == "5h")
                            previewCompactQuotaRow(label: "7d", bucket: b7, isPrimary: primaryQuota.windowLabel == "7d")
                        } else {
                            HStack(spacing: 5) {
                                MgyWatchLogo(width: 17, height: 11.5)
                                Text("\(primaryQuota.providerName) · \(primaryQuota.windowLabel)")
                                    .font(.system(size: 12, weight: .bold))
                                    .foregroundStyle(.white)
                                Spacer()
                                Text(WatchL10n.formatPercent(primaryQuota.bucket.remainingPercent, code: model.effectiveLanguageCode))
                                    .font(.system(size: 12, weight: .bold, design: .rounded))
                                    .foregroundStyle(MgyWatchColors.quotaTint(percent: primaryQuota.bucket.remainingPercent))
                            }

                            WatchPaceProgressBar(
                                progress: primaryQuota.bucket.remainingPercent / 100.0,
                                pacePosition: primaryQuota.bucket.pacePosition,
                                tint: MgyWatchColors.quotaTint(percent: primaryQuota.bucket.remainingPercent)
                            )

                            HStack(spacing: 4) {
                                HStack(spacing: 4) {
                                    Circle()
                                        .fill(MgyWatchColors.green)
                                        .frame(width: 5.5, height: 5.5)
                                    Text(WatchL10n.trFormat("%lld 运行中", Int64(runningCount)))
                                        .font(.system(size: 10.5, weight: .semibold))
                                        .foregroundStyle(Color.white.opacity(0.84))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.75)
                                }
                                Spacer(minLength: 2)
                                Text(WatchL10n.trFormat("%lld 待审批", Int64(pendingCount)))
                                    .font(.system(size: 10.5, weight: .bold))
                                    .foregroundStyle(pendingCount > 0 ? MgyWatchColors.orange : MgyWatchColors.muted)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.75)
                            }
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
                        // 1. Circular Quota Ring (dual 5h/7d when both windows exist)
                        ZStack {
                            Circle()
                                .stroke(Color.white.opacity(0.14), lineWidth: 3.5)
                            Circle()
                                .trim(from: 0, to: max(0.03, primaryQuota.bucket.remainingPercent / 100.0))
                                .stroke(
                                    MgyWatchColors.quotaTint(percent: primaryQuota.bucket.remainingPercent),
                                    style: StrokeStyle(lineWidth: 3.5, lineCap: .round)
                                )
                                .rotationEffect(.degrees(-90))
                            if let b5 = primaryQuota.bucket5h, let b7 = primaryQuota.bucket7d {
                                VStack(spacing: -0.5) {
                                    HStack(spacing: 2) {
                                        Text("5h")
                                            .font(.system(size: 8.5, weight: .semibold, design: .monospaced))
                                            .foregroundStyle(MgyWatchColors.muted)
                                        Text("\(b5.intPercent)")
                                            .font(.system(size: 10.5, weight: .bold, design: .rounded))
                                            .monospacedDigit()
                                            .foregroundStyle(MgyWatchColors.quotaTint(percent: b5.remainingPercent))
                                    }
                                    HStack(spacing: 2) {
                                        Text("7d")
                                            .font(.system(size: 8.5, weight: .semibold, design: .monospaced))
                                            .foregroundStyle(MgyWatchColors.muted)
                                        Text("\(b7.intPercent)")
                                            .font(.system(size: 10.5, weight: .bold, design: .rounded))
                                            .monospacedDigit()
                                            .foregroundStyle(MgyWatchColors.quotaTint(percent: b7.remainingPercent))
                                    }
                                }
                                .lineLimit(1)
                                .minimumScaleFactor(0.68)
                                .padding(.horizontal, 4)
                            } else {
                                VStack(spacing: 0) {
                                    Text("\(primaryQuota.bucket.intPercent)")
                                        .font(.system(size: 13.5, weight: .bold, design: .rounded))
                                        .foregroundStyle(.white)
                                    Text(primaryQuota.windowLabel)
                                        .font(.system(size: 9.5, weight: .semibold))
                                        .foregroundStyle(MgyWatchColors.muted)
                                }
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
                                Text(pendingCount > 0 ? WatchL10n.tr("待批") : WatchL10n.tr("清空"))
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

    private func previewCompactQuotaRow(label: String, bucket: WatchQuotaBucket, isPrimary: Bool) -> some View {
        let tint = MgyWatchColors.quotaTint(percent: bucket.remainingPercent)
        return HStack(spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: isPrimary ? .bold : .semibold, design: .monospaced))
                .foregroundStyle(isPrimary ? .white : MgyWatchColors.muted)
                .frame(width: 16, alignment: .leading)
                .lineLimit(1)

            WatchPaceProgressBar(
                progress: bucket.remainingPercent / 100.0,
                pacePosition: bucket.pacePosition,
                tint: tint
            )

            Text(WatchL10n.formatPercent(bucket.remainingPercent, code: model.effectiveLanguageCode))
                .font(.system(size: 10.5, weight: .bold, design: .rounded))
                .monospacedDigit()
                .foregroundStyle(tint)
                .frame(width: 33, alignment: .trailing)
                .lineLimit(1)
                .minimumScaleFactor(0.76)
        }
    }
}
