import SwiftUI
import UIKit

// MARK: - 3. DesktopUpdateSheet (Host Updates: Antigravity Desktop + mgy Gateway)

public struct DesktopUpdateSheet: View {
    @Environment(\.colorScheme) private var colorScheme
    public let targetProfileId: String?
    public let initialStatus: DesktopUpdateStatus?
    public let initialGatewayStatus: GatewaySelfUpdateStatus?
    public let onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)?

    private enum PendingHostUpdateConfirm {
        case desktop
        case gateway
    }

    @State private var status: DesktopUpdateStatus?
    @State private var changelogMarkdown: String = ""
    @State private var isLoading: Bool = true
    @State private var isApplyingDesktop: Bool = false
    @State private var desktopMessageText: String? = nil
    @State private var desktopErrorText: String? = nil

    @State private var gatewayStatus: GatewaySelfUpdateStatus?
    @State private var selectedGatewayChannel: String
    @State private var loadedGatewayChannel: String?
    @State private var isApplyingGateway: Bool = false
    @State private var isWaitingGatewayReconnect: Bool = false
    @State private var pendingConfirmApply: PendingHostUpdateConfirm? = nil
    @State private var gatewayMessageText: String? = nil
    @State private var gatewayErrorText: String? = nil
    @State private var gatewayUnsupported: Bool = false
    @State private var copiedUpgradeCommand: Bool = false
    @State private var loadTask: Task<Void, Never>? = nil
    @State private var loadGeneration: UInt64 = 0
    @State private var isForcedLoadInFlight: Bool = false
    @State private var inFlightGatewayChannel: String? = nil
    @State private var gatewayPollTask: Task<Void, Never>? = nil
    @State private var pinnedBaseURL: URL? = nil
    @State private var targetHostName: String
    @State private var versionGuard = GatewayVersionGuard.shared

    public init(
        targetProfileId: String? = nil,
        initialStatus: DesktopUpdateStatus? = nil,
        initialGatewayStatus: GatewaySelfUpdateStatus? = nil,
        onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)? = nil
    ) {
        let resolvedTargetId = targetProfileId ?? GatewayProfileStore.shared.activeProfileId
        self.targetProfileId = resolvedTargetId
        self.initialStatus = initialStatus
        self.initialGatewayStatus = initialGatewayStatus
        self.onStatusUpdated = onStatusUpdated
        _status = State(initialValue: initialStatus)
        _gatewayStatus = State(initialValue: initialGatewayStatus)
        let resolvedName = resolvedTargetId.flatMap {
            GatewayProfileStore.shared.profile(for: $0)?.resolvedDisplayName
        } ?? AppSettings.shared.gatewayPlatformDisplayName
        _targetHostName = State(initialValue: resolvedName)
        let defaultCh = GatewayVersionGuard.shared.effectivePreferredGatewayChannel(
            initialChannel: initialGatewayStatus?.channel,
            gatewayVersion: initialGatewayStatus?.currentVersion
        )
        _selectedGatewayChannel = State(initialValue: defaultCh)
        _loadedGatewayChannel = State(initialValue: initialGatewayStatus?.channel)
    }

    private var isMultiGateway: Bool {
        GatewayProfileStore.shared.hasMultipleGateways
    }

    private var isTargetStillActive: Bool {
        guard let pid = targetProfileId else { return true }
        return GatewayProfileStore.shared.activeProfileId == pid
    }

    private var resolvedTargetHostName: String {
        if let pid = targetProfileId,
           let profile = GatewayProfileStore.shared.profile(for: pid) {
            return profile.resolvedDisplayName
        }
        return targetHostName
    }

    private func resolveTargetContext() -> GatewayRequestContext? {
        guard let pid = targetProfileId else { return nil }
        return GatewayProfileStore.shared.requestContext(for: pid)
    }

    private func candidateTargetURLs(context: GatewayRequestContext?) -> [URL] {
        let isCellular = !NetworkStatus.shared.isDirectWifi
        let allowVpnLan = NetworkStatus.shared.isVpnActive
        var out: [URL] = []
        var seen = Set<String>()
        func appendIfSafe(_ url: URL?) {
            guard let url else { return }
            if let pid = targetProfileId,
               GatewayRuntimeState.shared.isOriginOwnedByOtherProfile(url, excludingProfileId: pid) {
                return
            }
            let key = url.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            guard seen.insert(key).inserted else { return }
            out.append(url)
        }
        if let pinnedBaseURL {
            appendIfSafe(pinnedBaseURL)
        }
        if isTargetStillActive {
            appendIfSafe(AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL)
        }
        if let context {
            for candidate in context.candidateURLs(isCellular: isCellular, allowVpnLan: allowVpnLan) {
                appendIfSafe(candidate)
            }
        }
        return out
    }

    @MainActor
    private func resolveVerifiedTargetEndpoint(
        requireIdentityCheck: Bool = false
    ) async throws -> (baseURL: URL, context: GatewayRequestContext?) {
        if let pid = targetProfileId, GatewayProfileStore.shared.profile(for: pid) == nil {
            throw APIError.networkError(String(localized: "目标主机已被移除，请返回后重新选择"))
        }
        let context = resolveTargetContext()
        let candidates = candidateTargetURLs(context: context)
        guard let firstCandidate = candidates.first else {
            throw APIError.networkError(String(localized: "无法解析目标主机连接地址"))
        }

        // Single-gateway / Demo mode: direct resolution without extra /healthz probe overhead,
        // preserving full active-transport E2EE retry & relay auto-migration.
        guard GatewayProfileStore.shared.hasMultipleGateways,
              let pid = targetProfileId,
              let context else {
            pinnedBaseURL = firstCandidate
            return (firstCandidate, nil)
        }

        let expectedGwId = context.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        var sawIdentityMismatch = false
        var firstReachableWithoutId: URL? = nil
        for cand in candidates {
            if !requireIdentityCheck,
               let pinned = pinnedBaseURL,
               APIClient.isSameGatewayHost(cand, gateway: pinned) {
                return (pinned, context)
            }
            let probe = await ConnectionManager.testSingleEndpoint(
                urlString: cand.absoluteString,
                timeout: NetworkTransport.isLanOnlyHost(cand.host ?? "") ? 1.5 : 3.5,
                expectedGatewayId: expectedGwId,
                excludingProfileId: pid
            )
            if probe.isReachable {
                if let probedGwId = probe.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !probedGwId.isEmpty {
                    if let exp = expectedGwId, !exp.isEmpty, probedGwId != exp {
                        sawIdentityMismatch = true
                        continue
                    }
                    if GatewayRuntimeState.shared.isGatewayIdOwnedByOtherProfile(probedGwId, excludingProfileId: pid) {
                        sawIdentityMismatch = true
                        continue
                    }
                    pinnedBaseURL = cand
                    return (cand, context)
                } else if firstReachableWithoutId == nil {
                    firstReachableWithoutId = cand
                }
            } else if probe.errorMessage == String(localized: "网关身份不匹配") {
                sawIdentityMismatch = true
            }
        }
        if let fallback = firstReachableWithoutId {
            pinnedBaseURL = fallback
            return (fallback, context)
        }
        if sawIdentityMismatch {
            throw APIError.networkError(String(localized: "目标主机地址与网关身份不匹配，已阻止误发升级指令"))
        }
        return (firstCandidate, context)
    }

    private var desktopCurrentVersionDisplay: String {
        if let cur = status?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        return desktopErrorText != nil ? String(localized: "未连接") : String(localized: "未知")
    }

    private var desktopLatestVersionDisplay: String? {
        guard let latest = status?.latestVersion, !latest.isEmpty else { return nil }
        return "v\(latest)"
    }

    private var gatewayCurrentVersionDisplay: String {
        if let cur = gatewayStatus?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        if isTargetStillActive, let cached = versionGuard.lastKnownGatewayVersion, !cached.isEmpty {
            return "v\(cached)"
        }
        return String(localized: "未知")
    }

    private var gatewayStatusMatchesSelectedChannel: Bool {
        gatewayStatus != nil && loadedGatewayChannel == selectedGatewayChannel
    }

    private var matchedGatewayStatus: GatewaySelfUpdateStatus? {
        gatewayStatusMatchesSelectedChannel ? gatewayStatus : nil
    }

    private var gatewayHasMatchedUpdate: Bool {
        matchedGatewayStatus?.hasUpdate == true
    }

    private var gatewayLatestVersionDisplay: String? {
        guard let latest = matchedGatewayStatus?.latestVersion,
              !latest.isEmpty else {
            return nil
        }
        return "v\(latest)"
    }

    private var isGatewayBehindClient: Bool {
        let gwVer = gatewayStatus?.currentVersion ?? (isTargetStillActive ? versionGuard.lastKnownGatewayVersion : nil) ?? ""
        let clientVer = versionGuard.clientReleaseVersion
        let rawBehind = GatewayVersionGuard.isGatewayBehindClient(
            gatewayVersion: gwVer,
            clientVersion: clientVer
        )
        guard rawBehind else { return false }
        guard GatewayVersionGuard.isSameCorePrereleaseBehind(
            gatewayVersion: gwVer,
            clientVersion: clientVer
        ) else {
            return true
        }
        let knownBehind: Bool = {
            guard isTargetStillActive, let m = versionGuard.activeMismatch else { return false }
            return GatewayVersionGuard.normalizeVersion(m.gatewayVersion) == GatewayVersionGuard.normalizeVersion(gwVer)
                && GatewayVersionGuard.normalizeVersion(m.clientVersion) == GatewayVersionGuard.normalizeVersion(clientVer)
        }()
        if let matched = matchedGatewayStatus {
            return !GatewayVersionGuard.isSameCorePrereleaseSatisfied(
                gatewayStatus: matched,
                gatewayVersion: gwVer,
                clientVersion: clientVer,
                knownPrereleaseBehind: knownBehind
            )
        }
        if isLoading {
            return knownBehind
        }
        return true
    }

    private var isLegacyBetaChannelUnsupported: Bool {
        !isLoading
            && selectedGatewayChannel == "beta"
            && loadedGatewayChannel == "beta"
            && isGatewayBehindClient
            && matchedGatewayStatus != nil
            && matchedGatewayStatus?.channel != "beta"
            && !gatewayHasMatchedUpdate
    }

    private var effectiveInstallMethod: String {
        (matchedGatewayStatus?.installMethod ?? gatewayStatus?.installMethod ?? "").lowercased()
    }

    private var isHostManualOnlyInstall: Bool {
        effectiveInstallMethod == "container"
            || effectiveInstallMethod == "bind_mount"
            || effectiveInstallMethod == "noexec"
    }

    private var isHeadlessHubGateway: Bool {
        (matchedGatewayStatus?.hubHeadless ?? gatewayStatus?.hubHeadless) == true
    }

    private var shouldShowAgentFallback: Bool {
        guard !isGatewayBusy else { return false }
        if gatewayUnsupported { return true }
        if let err = gatewayErrorText, !err.isEmpty { return true }
        if let checkErr = matchedGatewayStatus?.checkError, !checkErr.isEmpty { return true }
        if gatewayHasMatchedUpdate && matchedGatewayStatus?.canSelfUpdate != true { return true }
        if isLegacyBetaChannelUnsupported { return true }
        return false
    }

    private var confirmApplyDialogTitle: String {
        switch pendingConfirmApply {
        case .desktop:
            return isMultiGateway && !resolvedTargetHostName.isEmpty
                ? String(localized: "确认更新并重启「\(resolvedTargetHostName)」的 Antigravity？")
                : String(localized: "确认更新并重启电脑端 Antigravity？")
        case .gateway, .none:
            return isMultiGateway && !resolvedTargetHostName.isEmpty
                ? String(localized: "确认更新并重启「\(resolvedTargetHostName)」的 mgy 网关？")
                : String(localized: "确认更新并重启 mgy 网关？")
        }
    }

    private var isGatewayBusy: Bool {
        isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    }

    private var anyHasUpdate: Bool {
        (status?.hasUpdate == true) || gatewayHasMatchedUpdate || isGatewayBehindClient
    }

    private var hasAnyLoadedData: Bool {
        status != nil || gatewayStatus != nil
    }

    private var bothFailed: Bool {
        !isLoading && !hasAnyLoadedData && (desktopErrorText != nil || gatewayErrorText != nil)
    }

    private var heroAccentColor: Color {
        if isLoading && !hasAnyLoadedData { return .secondary }
        if bothFailed { return .orange }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy { return .orange }
        if anyHasUpdate || isGatewayBusy { return .indigo }
        return .green
    }

    private var heroBadgeSymbol: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return "exclamationmark.circle.fill" }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy { return "exclamationmark.triangle.fill" }
        if anyHasUpdate || isGatewayBusy { return "arrow.down.circle.fill" }
        if hasAnyLoadedData { return "checkmark.circle.fill" }
        return nil
    }

    private var heroTitle: String {
        if isLoading && !hasAnyLoadedData {
            return String(localized: "正在检查更新...")
        }
        if bothFailed {
            return String(localized: "检查更新失败")
        }
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关...")
        }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate {
            return String(localized: "网关版本落后于手机端")
        }
        if anyHasUpdate {
            return String(localized: "发现新版本")
        }
        return String(localized: "已是最新版本")
    }

    private var baseHeroSubtitle: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return nil }
        if isWaitingGatewayReconnect {
            return String(localized: "mgy 网关正在重启并恢复连接，请稍候")
        }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate {
            return String(localized: "手机端 \(versionGuard.clientVersionDisplay) 高于当前网关 \(gatewayCurrentVersionDisplay)，版本不匹配可能导致部分新功能缺失或异常")
        }
        let dUp = status?.hasUpdate == true
        let gUp = gatewayHasMatchedUpdate
        if dUp && gUp {
            return String(localized: "Antigravity 桌面端与 mgy 网关均有新版本")
        }
        if dUp {
            if let latest = desktopLatestVersionDisplay {
                return String(localized: "桌面端可升级至 \(latest)")
            }
            return String(localized: "检测到可用的桌面端新版本")
        }
        if gUp {
            if let latest = gatewayLatestVersionDisplay {
                return String(localized: "mgy 网关可升级至 \(latest)")
            }
            return String(localized: "检测到可用的 mgy 网关新版本")
        }
        if status != nil && gatewayStatus != nil {
            return String(localized: "宿主机 Antigravity 与 mgy 网关均已是最新版本")
        }
        if gatewayStatus != nil {
            return String(localized: "宿主机 mgy 网关已是最新版本")
        }
        if status != nil {
            return String(localized: "宿主机 Antigravity 已是最新版本")
        }
        return nil
    }

    private var heroSubtitle: String? {
        let base = baseHeroSubtitle
        guard isMultiGateway else { return base }
        let host = resolvedTargetHostName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !host.isEmpty else { return base }
        if let base, !base.isEmpty {
            return "\(host) · \(base)"
        }
        return host
    }

    private var gatewayStageDisplayText: String {
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关并自动重连...")
        }
        if let msg = gatewayStatus?.stageMessage, !msg.isEmpty {
            return msg
        }
        switch gatewayStatus?.state {
        case "checking":
            return String(localized: "正在检查 mgy 最新版本...")
        case "downloading":
            return String(localized: "正在下载 mgy 新版本...")
        case "verifying":
            return String(localized: "正在校验文件完整性...")
        case "replacing":
            return String(localized: "正在替换网关程序...")
        case "restarting":
            return String(localized: "正在重启网关并自动重连...")
        default:
            return String(localized: "正在更新 mgy 网关...")
        }
    }

    private var cardBorderColor: Color {
        Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.05)
    }

    private var shouldCenterVertically: Bool {
        changelogMarkdown.isEmpty && !anyHasUpdate && !isGatewayBusy
    }

    public var body: some View {
        GeometryReader { proxy in
            ScrollView {
                VStack(spacing: 0) {
                    if shouldCenterVertically {
                        Spacer(minLength: 16)
                    }

                    VStack(spacing: 22) {
                        statusHeroSection

                        if hasAnyLoadedData || !isLoading {
                            desktopSection
                            gatewaySection
                        }

                        if !changelogMarkdown.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                Text("桌面端更新日志")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 4)
                                MarkdownContentView(content: changelogMarkdown)
                                    .padding(16)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(Color(uiColor: .secondarySystemGroupedBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                                            .stroke(cardBorderColor, lineWidth: 0.5)
                                    )
                            }
                        }
                    }
                    .frame(maxWidth: 520)

                    if shouldCenterVertically {
                        Spacer(minLength: 24)
                        Spacer(minLength: 16)
                    }
                }
                .padding(.horizontal, 20)
                .padding(.top, shouldCenterVertically ? 12 : 24)
                .padding(.bottom, 36)
                .frame(maxWidth: .infinity)
                .frame(minHeight: proxy.size.height)
                .animation(.easeInOut(duration: 0.22), value: shouldCenterVertically)
            }
            .refreshable {
                await runLoadAllUpdates(forceGatewayRefresh: true)
            }
        }
        .background(Color(uiColor: .systemGroupedBackground).ignoresSafeArea())
        .navigationTitle("宿主机更新")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            confirmApplyDialogTitle,
            isPresented: Binding(
                get: { pendingConfirmApply != nil },
                set: { shown in
                    if !shown { pendingConfirmApply = nil }
                }
            ),
            titleVisibility: .visible
        ) {
            switch pendingConfirmApply {
            case .desktop:
                Button("确认更新并重启") {
                    pendingConfirmApply = nil
                    Task { await triggerApplyDesktopUpdate() }
                }
                Button("取消", role: .cancel) {
                    pendingConfirmApply = nil
                }
            case .gateway:
                Button("确认升级并重启") {
                    pendingConfirmApply = nil
                    Task { await triggerApplyGatewayUpdate() }
                }
                Button("取消", role: .cancel) {
                    pendingConfirmApply = nil
                }
            case .none:
                EmptyView()
            }
        } message: {
            switch pendingConfirmApply {
            case .desktop:
                Text("电脑端将安装新版本并短暂停机重启，网关会自动重连。")
            case .gateway:
                if isMultiGateway && !resolvedTargetHostName.isEmpty {
                    Text(String(localized: "「\(resolvedTargetHostName)」将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。"))
                } else {
                    Text("电脑端将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。")
                }
            case .none:
                EmptyView()
            }
        }
        .task {
            if status == nil, let initialStatus { status = initialStatus }
            if gatewayStatus == nil, let initialGatewayStatus {
                gatewayStatus = initialGatewayStatus
                if loadedGatewayChannel == nil {
                    loadedGatewayChannel = initialGatewayStatus.channel
                }
            }
            await runLoadAllUpdates(forceGatewayRefresh: false)
        }
        .onDisappear {
            loadTask?.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
            inFlightGatewayChannel = nil
            gatewayPollTask?.cancel()
            gatewayPollTask = nil
        }
    }

    private var statusHeroSection: some View {
        VStack(spacing: 16) {
            ZStack(alignment: .bottomTrailing) {
                ZStack {
                    Circle()
                        .fill(heroAccentColor.opacity(colorScheme == .dark ? 0.16 : 0.11))
                        .frame(width: 76, height: 76)
                    Circle()
                        .stroke(heroAccentColor.opacity(colorScheme == .dark ? 0.24 : 0.16), lineWidth: 1)
                        .frame(width: 76, height: 76)

                    if (isLoading && !hasAnyLoadedData) || isGatewayBusy {
                        ProgressView()
                            .controlSize(.regular)
                    } else {
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 30, weight: .medium))
                            .foregroundStyle(anyHasUpdate ? Color.indigo : Color.primary.opacity(0.88))
                    }
                }

                if let badgeSymbol = heroBadgeSymbol, !isGatewayBusy {
                    Image(systemName: badgeSymbol)
                        .font(.system(size: 21, weight: .semibold))
                        .symbolRenderingMode(.palette)
                        .foregroundStyle(.white, heroAccentColor)
                        .background(
                            Circle()
                                .fill(Color(uiColor: .systemGroupedBackground))
                                .frame(width: 25, height: 25)
                        )
                        .offset(x: 2, y: 2)
                }
            }

            VStack(spacing: 8) {
                Text(heroTitle)
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)

                if let subtitle = heroSubtitle {
                    Text(subtitle)
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                        .multilineTextAlignment(.center)
                        .lineSpacing(3.5)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 12)
        }
        .frame(maxWidth: .infinity)
        .padding(.bottom, 4)
    }

    private var desktopSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "Antigravity 桌面端"),
                badgeText: status?.hasUpdate == true ? String(localized: "有新版") : nil
            )

            VStack(spacing: 0) {
                versionRow(
                    title: String(localized: "当前桌面端版本"),
                    value: desktopCurrentVersionDisplay,
                    valueColor: status != nil ? .primary : .secondary,
                    valueWeight: .semibold
                )
                if let latest = desktopLatestVersionDisplay {
                    Divider()
                        .padding(.leading, 18)
                    versionRow(
                        title: String(localized: "最新可用版本"),
                        value: latest,
                        valueColor: status?.hasUpdate == true ? .indigo : .secondary,
                        valueWeight: status?.hasUpdate == true ? .bold : .medium
                    )
                }
            }
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(cardBorderColor, lineWidth: 0.5)
            )

            if let running = status?.runningCount, running > 0, status?.hasUpdate == true {
                noticeBanner(
                    icon: "exclamationmark.triangle.fill",
                    color: .orange,
                    text: String(localized: "当前有 \(running) 个活跃会话正在运行。Antigravity 2.35.1+ 重启后会自动恢复会话，但仍建议等关键操作完成后更新。", locale: AppUILanguage.westernDigitLocale),
                    textColor: .secondary
                )
            }

            if let msg = desktopMessageText {
                noticeBanner(icon: "checkmark.circle.fill", color: .green, text: msg, textColor: .green)
            }

            if let err = desktopErrorText {
                noticeBanner(icon: "exclamationmark.circle.fill", color: status == nil ? .orange : .red, text: err, textColor: status == nil ? .secondary : .red)
            }

            if status?.hasUpdate == true {
                Button {
                    pendingConfirmApply = .desktop
                } label: {
                    HStack(spacing: 8) {
                        if isApplyingDesktop {
                            ProgressView().tint(.white)
                        }
                        Text(isApplyingDesktop ? String(localized: "正在通知桌面端...") : String(localized: "立即应用更新并重启桌面端"))
                            .font(.system(size: 15.5, weight: .semibold))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 5)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .tint(.indigo)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                .disabled(isApplyingDesktop)
            }
        }
    }

    private var gatewaySection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "mgy 网关"),
                badgeText: isGatewayBehindClient
                    ? String(localized: "版本落后")
                    : (gatewayHasMatchedUpdate ? String(localized: "有新版") : nil)
            )

            if gatewayUnsupported {
                VStack(spacing: 0) {
                    versionRow(
                        title: String(localized: "当前手机端版本"),
                        value: versionGuard.clientVersionDisplay,
                        valueColor: .primary,
                        valueWeight: .semibold
                    )
                    Divider().padding(.leading, 18)
                    versionRow(
                        title: String(localized: "当前网关版本"),
                        value: gatewayCurrentVersionDisplay,
                        valueColor: isGatewayBehindClient ? .orange : .secondary,
                        valueWeight: .semibold
                    )
                }
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .stroke(cardBorderColor, lineWidth: 0.5)
                )

                noticeBanner(
                    icon: "info.circle.fill",
                    color: .orange,
                    text: String(localized: "当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级，或一键转发给 Agent 协助升级。"),
                    textColor: .secondary
                )
            } else {
                VStack(spacing: 0) {
                    versionRow(
                        title: String(localized: "当前手机端版本"),
                        value: versionGuard.clientVersionDisplay,
                        valueColor: .primary,
                        valueWeight: .semibold
                    )
                    Divider()
                        .padding(.leading, 18)
                    versionRow(
                        title: String(localized: "当前网关版本"),
                        value: gatewayCurrentVersionDisplay,
                        valueColor: isGatewayBehindClient ? .orange : (gatewayStatus != nil ? .primary : .secondary),
                        valueWeight: .semibold
                    )
                    Divider()
                        .padding(.leading, 18)
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 12) {
                            Text("更新通道")
                                .font(.system(size: 15))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                            Spacer(minLength: 10)
                            Picker("更新通道", selection: $selectedGatewayChannel) {
                                Text("正式版").tag("stable")
                                Text("Beta").tag("beta")
                            }
                            .pickerStyle(.segmented)
                            .labelsHidden()
                            .fixedSize(horizontal: true, vertical: false)
                            .frame(minWidth: 152, alignment: .trailing)
                        }

                        VStack(alignment: .leading, spacing: 8) {
                            Text("更新通道")
                                .font(.system(size: 15))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                            Picker("更新通道", selection: $selectedGatewayChannel) {
                                Text("正式版").tag("stable")
                                Text("Beta").tag("beta")
                            }
                            .pickerStyle(.segmented)
                            .labelsHidden()
                        }
                    }
                    .disabled(isLoading || isGatewayBusy)
                    .onChange(of: selectedGatewayChannel) { _, _ in
                        guard !isGatewayBusy else { return }
                        isLoading = true
                        loadedGatewayChannel = nil
                        gatewayMessageText = nil
                        gatewayErrorText = nil
                        Task { await runLoadAllUpdates(forceGatewayRefresh: true, forceRestart: true) }
                    }
                    .padding(.horizontal, 18)
                    .padding(.vertical, 11)
                    if let latest = gatewayLatestVersionDisplay {
                        Divider()
                            .padding(.leading, 18)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: latest,
                            valueColor: gatewayHasMatchedUpdate ? .indigo : .secondary,
                            valueWeight: gatewayHasMatchedUpdate ? .bold : .medium
                        )
                    } else if let checkErr = matchedGatewayStatus?.checkError, !checkErr.isEmpty {
                        Divider()
                            .padding(.leading, 18)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: String(localized: "检测失败"),
                            valueColor: .orange,
                            valueWeight: .medium
                        )
                    }
                }
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .stroke(cardBorderColor, lineWidth: 0.5)
                )

                if isGatewayBehindClient && !isGatewayBusy {
                    noticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        color: .orange,
                        text: isLegacyBetaChannelUnsupported
                            ? String(localized: "当前网关版本落后于手机端，可能导致部分新功能缺失或接口异常；旧版网关暂不支持远程直切 Beta 通道，可点击下方按钮转发给 Agent 协助升级。")
                            : String(localized: "当前网关版本落后于手机端，版本不匹配可能导致部分新功能缺失或接口异常，建议升级至匹配版本。"),
                        textColor: .secondary
                    )
                }

                if isGatewayBusy {
                    HStack(spacing: 12) {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.indigo)
                        Text(gatewayStageDisplayText)
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundColor(.indigo)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                }

                if let running = matchedGatewayStatus?.runningCount, running > 0, gatewayHasMatchedUpdate, !isGatewayBusy {
                    noticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        color: .orange,
                        text: String(localized: "当前有 \(running) 个活跃会话正在运行。重启 mgy 网关会短暂断开重连，不会中断电脑端任务。", locale: AppUILanguage.westernDigitLocale),
                        textColor: .secondary
                    )
                }

                if let msg = gatewayMessageText {
                    noticeBanner(icon: "checkmark.circle.fill", color: .green, text: msg, textColor: .green)
                }

                if let err = gatewayErrorText {
                    noticeBanner(icon: "exclamationmark.circle.fill", color: .red, text: err, textColor: .red)
                }

                if gatewayHasMatchedUpdate && !isLoading && !isGatewayBusy {
                    if matchedGatewayStatus?.canSelfUpdate == true {
                        Button {
                            pendingConfirmApply = .gateway
                        } label: {
                            HStack(spacing: 8) {
                                Text(selectedGatewayChannel == "beta"
                                     ? String(localized: "升级并重启 mgy 网关 (Beta)")
                                     : String(localized: "升级并重启 mgy 网关"))
                                    .font(.system(size: 15.5, weight: .semibold))
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 5)
                        }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.large)
                        .tint(.indigo)
                        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    } else {
                        let reason = matchedGatewayStatus?.cannotUpdateReason?.trimmingCharacters(in: .whitespacesAndNewlines)
                        noticeBanner(
                            icon: "terminal.fill",
                            color: .orange,
                            text: (reason?.isEmpty == false ? reason! : String(localized: "当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。")),
                            textColor: .secondary
                        )
                    }
                }
            }

            if shouldShowAgentFallback && (!isHostManualOnlyInstall || !isHeadlessHubGateway) {
                let showAgentButton = !isHostManualOnlyInstall && !isHeadlessHubGateway
                let showCopyCommandButton = !isHostManualOnlyInstall
                if showAgentButton || showCopyCommandButton {
                    let cmd = versionGuard.recommendedUpgradeCommand(
                        gatewayStatus: gatewayStatus,
                        isBeta: selectedGatewayChannel == "beta"
                    )
                    VStack(spacing: 8) {
                        if showAgentButton {
                            Button {
                                handoffGatewayUpgradeToAgent()
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: "arrow.turn.up.right")
                                        .flipsForRightToLeftLayoutDirection(true)
                                        .font(.system(size: 14, weight: .semibold))
                                    Text(String(localized: "转发给 Agent 协助升级/排查"))
                                        .font(.system(size: 15, weight: .semibold))
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 5)
                            }
                            .buttonStyle(.borderedProminent)
                            .controlSize(.large)
                            .tint(.indigo)
                            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                        }

                        if showCopyCommandButton {
                            Button {
                                UIPasteboard.general.string = cmd
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                copiedUpgradeCommand = true
                                DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                                    copiedUpgradeCommand = false
                                }
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: copiedUpgradeCommand ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 12.5, weight: .medium))
                                    Text(copiedUpgradeCommand ? String(localized: "已复制命令：\(cmd)") : String(localized: "复制升级命令：\(cmd)"))
                                        .font(.system(size: 13, weight: .medium, design: .monospaced))
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                }
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 3)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.regular)
                            .tint(.secondary)
                            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                        }
                    }
                }
            }
        }
    }

    private func handoffGatewayUpgradeToAgent() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        if let pid = targetProfileId, pid != GatewayProfileStore.shared.activeProfileId {
            _ = GatewaySwitcher.shared.switchTo(profileId: pid, showToast: true)
        }
        let prompt = versionGuard.buildAgentUpgradePrompt(
            gatewayStatus: gatewayStatus,
            errorMessage: gatewayErrorText,
            unsupported: gatewayUnsupported,
            isBeta: selectedGatewayChannel == "beta"
        )
        NotificationCenter.default.post(
            name: .startGatewayUpgradeAgentSession,
            object: prompt
        )
    }

    private func sectionHeaderRow(title: String, badgeText: String?) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .font(.system(size: 13.5, weight: .semibold))
                .foregroundColor(.secondary)
            if let badge = badgeText {
                Text(badge)
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundColor(.white)
                    .padding(.horizontal, 6.5)
                    .padding(.vertical, 2)
                    .background(Color.indigo)
                    .clipShape(Capsule())
            }
            Spacer()
        }
        .padding(.horizontal, 4)
    }

    private func noticeBanner(icon: String, color: Color, text: String, textColor: Color) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 15))
                .foregroundColor(color)
                .padding(.top, 1)
            Text(text)
                .font(.system(size: 13.5, weight: textColor == .green ? .medium : .regular))
                .foregroundColor(textColor)
                .lineSpacing(3)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 13)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(color.opacity(colorScheme == .dark ? 0.14 : 0.10))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private func versionRow(
        title: String,
        value: String,
        valueColor: Color,
        valueWeight: Font.Weight
    ) -> some View {
        HStack(spacing: 12) {
            Text(title)
                .font(.system(size: 15))
                .foregroundColor(.secondary)
                .lineLimit(1)
                .minimumScaleFactor(0.85)
            Spacer(minLength: 12)
            Text(value)
                .font(.system(size: 15.5, weight: valueWeight, design: .monospaced))
                .foregroundColor(valueColor)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 15)
    }

    @MainActor
    private func runLoadAllUpdates(forceGatewayRefresh: Bool, forceRestart: Bool = false) async {
        let targetChannel = selectedGatewayChannel
        if let existing = loadTask {
            let channelChanged = (inFlightGatewayChannel != targetChannel)
            if !forceRestart && !channelChanged && (!forceGatewayRefresh || isForcedLoadInFlight) {
                await existing.value
                return
            }
            existing.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
            inFlightGatewayChannel = nil
        }

        let generation = loadGeneration &+ 1
        loadGeneration = generation
        isForcedLoadInFlight = forceGatewayRefresh
        inFlightGatewayChannel = targetChannel

        // Run inside an independent Task so SwiftUI cancelling `.refreshable` or transient
        // sheet/navigation gestures cannot abort in-flight host-update requests.
        let task = Task { @MainActor in
            await performLoadAllUpdates(
                forceGatewayRefresh: forceGatewayRefresh,
                gatewayChannel: targetChannel,
                generation: generation
            )
        }
        loadTask = task
        await task.value
    }

    @MainActor
    private func performLoadAllUpdates(forceGatewayRefresh: Bool, gatewayChannel: String, generation: UInt64) async {
        defer {
            if loadGeneration == generation {
                isLoading = false
                loadTask = nil
                isForcedLoadInFlight = false
                inFlightGatewayChannel = nil
            }
        }
        isLoading = true
        desktopErrorText = nil
        gatewayErrorText = nil

        let resolved: (baseURL: URL, context: GatewayRequestContext?)
        do {
            resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: forceGatewayRefresh)
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            gatewayErrorText = error.localizedDescription
            return
        }
        guard loadGeneration == generation, !Task.isCancelled else { return }

        async let desktopTask: Void = loadDesktopUpdate(gw: resolved.baseURL, context: resolved.context, generation: generation)
        async let gatewayTask: Void = loadGatewayUpdate(gw: resolved.baseURL, context: resolved.context, refresh: forceGatewayRefresh, channel: gatewayChannel, generation: generation)
        _ = await (desktopTask, gatewayTask)

        guard loadGeneration == generation, !Task.isCancelled else { return }
        onStatusUpdated?(status, gatewayStatus)
    }

    @MainActor
    private func loadDesktopUpdate(gw: URL, context: GatewayRequestContext?, generation: UInt64) async {
        do {
            let st = try await APIClient.shared.fetchDesktopUpdateStatus(baseURL: gw, context: context)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            status = st
            desktopErrorText = nil
            let targetVer = (st.latestVersion?.isEmpty == false ? st.latestVersion : st.currentVersion)
            if let cl = try? await APIClient.shared.fetchDesktopChangelog(version: targetVer, baseURL: gw, context: context),
               loadGeneration == generation,
               !Task.isCancelled,
               let md = cl.markdown, !md.isEmpty {
                changelogMarkdown = md
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func loadGatewayUpdate(gw: URL, context: GatewayRequestContext?, refresh: Bool, channel reqChannel: String, generation: UInt64) async {
        do {
            let gSt = try await APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: gw, refresh: refresh, channel: reqChannel, context: context)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            gatewayUnsupported = false
            gatewayStatus = gSt
            loadedGatewayChannel = reqChannel
            gatewayErrorText = nil
            if isTargetStillActive {
                versionGuard.observeSelfUpdateStatus(gSt, expectedProfileId: targetProfileId)
            }
            if gSt.state == "failed", let err = gSt.error, !err.isEmpty {
                gatewayErrorText = err
            }
            if gSt.isInProgress {
                startPollingGatewayUpdate(
                    gw: gw,
                    context: context,
                    previousVersion: gSt.currentVersion ?? "",
                    expectedVersion: gSt.targetVersion ?? gSt.latestVersion,
                    resumingActiveUpdate: true
                )
            }
        } catch let apiErr as APIError {
            if Task.isCancelled || loadGeneration != generation { return }
            if case .serverError(let code, _) = apiErr, code == 404 {
                gatewayUnsupported = true
                loadedGatewayChannel = nil
                if isTargetStillActive {
                    versionGuard.checkIfNeeded(force: false, allowAlert: false)
                }
            } else {
                gatewayErrorText = apiErr.localizedDescription
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyDesktopUpdate() async {
        isApplyingDesktop = true
        desktopErrorText = nil
        defer { isApplyingDesktop = false }
        do {
            let resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: true)
            let resp = try await APIClient.shared.applyDesktopUpdate(baseURL: resolved.baseURL, context: resolved.context)
            desktopMessageText = resp.message ?? String(localized: "已通知桌面端应用更新并重启")
        } catch {
            if isRequestCancellation(error) { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyGatewayUpdate() async {
        isApplyingGateway = true
        gatewayErrorText = nil
        gatewayMessageText = nil
        let prevVer = gatewayStatus?.currentVersion ?? ""
        let expectedVer = matchedGatewayStatus?.latestVersion
        let reqChannel = selectedGatewayChannel
        do {
            let resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: true)
            let resp = try await APIClient.shared.applyGatewaySelfUpdate(
                baseURL: resolved.baseURL,
                channel: reqChannel,
                context: resolved.context
            )
            if resp.ok == false {
                isApplyingGateway = false
                gatewayErrorText = resp.error ?? String(localized: "触发 mgy 网关更新失败")
                return
            }
            startPollingGatewayUpdate(
                gw: resolved.baseURL,
                context: resolved.context,
                previousVersion: prevVer,
                expectedVersion: expectedVer
            )
        } catch {
            isApplyingGateway = false
            if isRequestCancellation(error) { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func startPollingGatewayUpdate(
        gw: URL,
        context initialContext: GatewayRequestContext?,
        previousVersion: String,
        expectedVersion: String?,
        resumingActiveUpdate: Bool = false
    ) {
        gatewayPollTask?.cancel()
        gatewayPollTask = Task { @MainActor in
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var sawActiveUpdate = resumingActiveUpdate || isApplyingGateway || (gatewayStatus?.isInProgress == true)
            var sawDisconnectDuringUpdate = false
            var consecutiveIdleAfterUpdate = 0
            var consecutiveErrors = 0
            var errorStartedAt: Date? = nil
            let startedAt = Date()
            let baseTimeout: TimeInterval = 300 // 5 min base budget
            let maxTimeout: TimeInterval = 360  // extend up to 6 min while live progress keeps advancing
            let reconnectGrace: TimeInterval = 90 // 90s wall-clock reconnect grace during gateway restart
            var deadline = startedAt.addingTimeInterval(baseTimeout)
            var lastStageMsg = gatewayStatus?.stageMessage ?? ""
            var lastState = gatewayStatus?.state ?? ""

            while !Task.isCancelled && Date() < deadline {
                try? await Task.sleep(nanoseconds: 1_200_000_000)
                if Task.isCancelled { return }

                // Always stay pinned to targetProfileId's own endpoints & credentials so a gateway restart
                // or sibling profile switch can never cause polling or status updates to drift across hosts.
                let pollContext = isMultiGateway ? (resolveTargetContext() ?? initialContext) : nil
                let pollBaseURL = candidateTargetURLs(context: pollContext ?? resolveTargetContext()).first ?? gw
                let pollChannel = selectedGatewayChannel
                do {
                    let st = try await APIClient.shared.fetchGatewaySelfUpdateStatus(
                        baseURL: pollBaseURL,
                        refresh: false,
                        channel: pollChannel,
                        context: pollContext
                    )
                    consecutiveErrors = 0
                    errorStartedAt = nil
                    gatewayStatus = st
                    loadedGatewayChannel = pollChannel

                    let curStageMsg = st.stageMessage ?? ""
                    let curState = st.state ?? ""
                    if st.isInProgress && (curStageMsg != lastStageMsg || curState != lastState) {
                        lastStageMsg = curStageMsg
                        lastState = curState
                        let extended = min(startedAt.addingTimeInterval(maxTimeout), Date().addingTimeInterval(90))
                        if extended > deadline {
                            deadline = extended
                        }
                    }

                    if st.state == "restarting" {
                        sawRestarting = true
                        sawActiveUpdate = true
                        consecutiveIdleAfterUpdate = 0
                        isWaitingGatewayReconnect = true
                        continue
                    }

                    if st.isInProgress {
                        sawActiveUpdate = true
                        consecutiveIdleAfterUpdate = 0
                        continue
                    }

                    if st.state == "failed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = st.error ?? String(localized: "mgy 网关更新失败")
                        onStatusUpdated?(status, st)
                        return
                    }

                    let cur = st.currentVersion ?? ""
                    let versionChanged = !cur.isEmpty && !previousVersion.isEmpty && cur != previousVersion
                    let reachedExpected = !(expectedVersion ?? "").isEmpty && cur == expectedVersion
                    if sawRestarting || versionChanged || reachedExpected || st.state == "completed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        if !cur.isEmpty && (versionChanged || reachedExpected || sawRestarting) {
                            gatewayMessageText = String(localized: "mgy 网关已升级至 v\(cur)")
                        } else {
                            gatewayMessageText = st.stageMessage ?? String(localized: "mgy 网关更新完成")
                        }
                        let refreshContext = isMultiGateway ? (resolveTargetContext() ?? pollContext) : nil
                        let refreshBaseURL = candidateTargetURLs(context: refreshContext ?? resolveTargetContext()).first ?? pollBaseURL
                        if let refreshed = try? await APIClient.shared.fetchGatewaySelfUpdateStatus(
                            baseURL: refreshBaseURL,
                            refresh: true,
                            channel: pollChannel,
                            context: refreshContext
                        ) {
                            gatewayStatus = refreshed
                            loadedGatewayChannel = pollChannel
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(refreshed, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, refreshed)
                        } else {
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(st, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, st)
                        }
                        if isTargetStillActive && (sawRestarting || versionChanged || reachedExpected) {
                            NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                        }
                        return
                    }

                    let isIdleState = (st.state == "idle" || (st.state ?? "").isEmpty)
                    if isIdleState && (sawDisconnectDuringUpdate || (sawActiveUpdate && Date().timeIntervalSince(startedAt) >= 4.0)) {
                        consecutiveIdleAfterUpdate += 1
                        if consecutiveIdleAfterUpdate >= 2 {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            let refreshContext = isMultiGateway ? (resolveTargetContext() ?? pollContext) : nil
                            let refreshBaseURL = candidateTargetURLs(context: refreshContext ?? resolveTargetContext()).first ?? pollBaseURL
                            let finalStatus = (try? await APIClient.shared.fetchGatewaySelfUpdateStatus(
                                baseURL: refreshBaseURL,
                                refresh: true,
                                channel: pollChannel,
                                context: refreshContext
                            )) ?? st
                            gatewayStatus = finalStatus
                            loadedGatewayChannel = pollChannel
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(finalStatus, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, finalStatus)
                            let finalCur = finalStatus.currentVersion ?? ""
                            let finalChanged = !finalCur.isEmpty && !previousVersion.isEmpty && finalCur != previousVersion
                            let finalReached = !(expectedVersion ?? "").isEmpty && finalCur == expectedVersion
                            if finalChanged || finalReached {
                                gatewayMessageText = String(localized: "mgy 网关已升级至 v\(finalCur)")
                                if isTargetStillActive {
                                    NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                                }
                            } else if finalStatus.updateAvailable == false {
                                gatewayMessageText = finalStatus.stageMessage ?? String(localized: "mgy 网关更新完成")
                                if isTargetStillActive && sawDisconnectDuringUpdate {
                                    NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                                }
                            } else {
                                gatewayErrorText = finalStatus.error ?? String(localized: "mgy 网关更新失败")
                            }
                            return
                        }
                    }
                } catch {
                    if isRequestCancellation(error) { return }
                    consecutiveErrors += 1
                    let now = Date()
                    if errorStartedAt == nil { errorStartedAt = now }
                    if consecutiveErrors % 3 == 0 && isTargetStillActive {
                        _ = await ConnectionManager.shared.probeEndpoints()
                    }
                    // After entering restarting (or observing an active self-update before restart),
                    // brief network disconnects are expected while the host replaces & relaunches mgy.
                    if sawRestarting || isApplyingGateway || sawActiveUpdate {
                        sawDisconnectDuringUpdate = true
                        isWaitingGatewayReconnect = true
                        if now.timeIntervalSince(errorStartedAt ?? now) >= reconnectGrace && consecutiveErrors >= 15 {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorText = String(localized: "网关重启重连超时，请下拉刷新检查状态")
                            return
                        }
                    } else if consecutiveErrors >= 5 {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = error.localizedDescription
                        return
                    }
                }
            }

            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorText = String(localized: "等待更新超时，请下拉刷新检查当前版本")
        }
    }
}

