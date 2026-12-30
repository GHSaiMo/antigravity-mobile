import ActivityKit
import AVFoundation
import SwiftUI
import UIKit
import UserNotifications

// MARK: - 网络连接与诊断二级页

struct NetworkStatusSummary: Equatable {
    let dotColor: Color
    let text: String
    let textColor: Color
}

struct NetworkStatusSummaryRowContent: View, Equatable {
    let summary: NetworkStatusSummary

    var body: some View {
        HStack(spacing: 8) {
            Text("连接状态")
                .lineLimit(1)
                .layoutPriority(1)
            Spacer(minLength: 8)
            HStack(spacing: 6) {
                Circle()
                    .fill(summary.dotColor)
                    .frame(width: 8, height: 8)
                Text(summary.text)
                    .font(.subheadline)
                    .foregroundColor(summary.textColor)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
            }
        }
    }
}

struct NetworkStatusEntryRow: View {
    let settings: AppSettings
    let connectionManager: ConnectionManager
    let linkMonitor: ConversationEventsClient?

    var body: some View {
        let dates = nextTransitionDates()
        TimelineView(.explicit(dates)) { context in
            NetworkStatusSummaryRowContent(summary: resolvedSummary(at: context.date))
                .equatable()
        }
    }

    /// 仅在连接状态可能发生离散跃迁的时间点唤醒刷新（10s 连接宽限 / 12s 不稳 / 30s 断连），
    /// 避免 Form 内每 1 秒无效刷新连带重置打开中的菜单滚动位置。
    /// 注意：必须以当前时间 `now` 作为首项锚点，否则 `TimelineView(.explicit)` 在所有日期
    /// 均晚于当前时间时会直接拿第一个未来阈值（如 `lastBeatAt + 12.1s`）作为 `context.date`
    /// 渲染当下画面，导致正常连接被误判为「连接不稳」。
    private func nextTransitionDates() -> [Date] {
        guard !settings.isDemoMode, settings.isPaired,
              let monitor = linkMonitor, monitor.isStarted else {
            return []
        }
        let now = Date()
        var dates: [Date] = [now]
        if !monitor.isConnected {
            if let started = monitor.startedAt {
                let deadline = started.addingTimeInterval(LinkHealthState.connectingGrace + 0.1)
                if deadline > now {
                    dates.append(deadline)
                }
            }
        } else if monitor.supportsBeat, let last = monitor.lastBeatAt {
            let warn = last.addingTimeInterval(LinkHealthState.attentionAfter + 0.1)
            let drop = last.addingTimeInterval(LinkHealthState.disconnectedAfter + 0.1)
            if warn > now { dates.append(warn) }
            if drop > now { dates.append(drop) }
        }
        return dates
    }

    private func resolvedSummary(at now: Date) -> NetworkStatusSummary {
        if settings.isDemoMode {
            return NetworkStatusSummary(dotColor: .green, text: String(localized: "演示模式"), textColor: .secondary)
        }
        guard settings.isPaired else {
            return NetworkStatusSummary(dotColor: .gray, text: String(localized: "未配对"), textColor: .secondary)
        }

        let activeURL = settings.serverURL
        let route = activeURL.map {
            AppSettings.classifyRoute(
                url: $0,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
        }
        let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
        let latencySuffix: String = {
            guard let st = activeStatus, st.isReachable, st.latencyMs > 0 else { return "" }
            return " · \(max(1, Int(st.latencyMs.rounded())))ms"
        }()

        if let monitor = linkMonitor {
            let state = monitor.linkState(at: now)
            switch state {
            case .connected:
                let base = route?.shortLabel ?? String(localized: "已连接电脑")
                return NetworkStatusSummary(dotColor: .green, text: "\(base)\(latencySuffix)", textColor: .secondary)
            case .attention:
                if monitor.desktopState == "down" {
                    return NetworkStatusSummary(dotColor: .orange, text: String(localized: "电脑端未就绪"), textColor: .orange)
                }
                if !monitor.isConnected {
                    return NetworkStatusSummary(dotColor: .orange, text: String(localized: "重连中"), textColor: .orange)
                }
                return NetworkStatusSummary(dotColor: .orange, text: String(localized: "连接不稳"), textColor: .orange)
            case .disconnected:
                return NetworkStatusSummary(dotColor: .red, text: String(localized: "未连接"), textColor: .red)
            case .unknown:
                if connectionManager.isProbing {
                    return NetworkStatusSummary(dotColor: .gray, text: String(localized: "测速中..."), textColor: .secondary)
                }
                if let st = activeStatus, st.isReachable, let route {
                    return NetworkStatusSummary(dotColor: .green, text: "\(route.shortLabel)\(latencySuffix)", textColor: .secondary)
                }
                return NetworkStatusSummary(dotColor: .gray, text: String(localized: "连接中"), textColor: .secondary)
            }
        }

        if connectionManager.isProbing {
            return NetworkStatusSummary(dotColor: .gray, text: String(localized: "测速中..."), textColor: .secondary)
        }
        if let st = activeStatus {
            if st.isReachable {
                let base = route?.shortLabel ?? String(localized: "已连接电脑")
                return NetworkStatusSummary(dotColor: .green, text: "\(base)\(latencySuffix)", textColor: .secondary)
            }
            return NetworkStatusSummary(dotColor: .red, text: String(localized: "未连接"), textColor: .red)
        }
        return NetworkStatusSummary(dotColor: .gray, text: route?.shortLabel ?? String(localized: "连接中"), textColor: .secondary)
    }
}

struct NetworkCandidateRowModel: Identifiable {
    let id: String
    let title: String
    let urlString: String
    let hostDisplay: String
    let isActive: Bool
    let isLanOnly: Bool
}

struct NetworkDiagnosticsSettingsView: View {
    @Environment(\.openURL) private var openURL
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    let linkMonitor: ConversationEventsClient?
    var onUpstreamLaunched: (() -> Void)? = nil

    @State private var isReconnecting = false
    @State private var isRunningDiagnostic = false
    @State private var isCopyingDiagnostic = false
    @State private var diagnosticHops: [DiagnosticHopResult] = []
    @State private var copiedDiagnostic = false
    @State private var copiedFixedWebURL = false
    @State private var fixedWebCopyTask: Task<Void, Never>?
    @State private var canLaunchUpstream = false
    @State private var launchTarget: String? = nil
    @State private var isLaunchingUpstream = false
    @State private var launchStatusText: String? = nil
    @State private var launchErrorText: String? = nil
    @State private var launchTask: Task<Void, Never>?
    @State private var canStopUpstream = false
    @State private var stopTarget: String? = nil
    @State private var isStoppingUpstream = false
    @State private var stopStatusText: String? = nil
    @State private var stopErrorText: String? = nil
    @State private var stopTask: Task<Void, Never>?
    @State private var showStopConfirm = false
    @State private var launchProbeTick = 0
    @State private var nowDate = Date()

    private static func normalizedKey(_ raw: String?) -> String? {
        guard let trimmed = raw?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            .lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private func beatAgeText(_ date: Date?, now: Date) -> String {
        guard let date else { return "—" }
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        return seconds < 2 ? String(localized: "刚刚") : String(localized: "\(seconds) 秒前", locale: AppUILanguage.westernDigitLocale)
    }

    private var deviceNetworkText: String {
        if !connectionManager.isConnectedToNetwork {
            return String(localized: "无网络连接")
        }
        if connectionManager.isWifi {
            return connectionManager.isVpnActive ? "Wi-Fi (VPN)" : "Wi-Fi"
        }
        if connectionManager.isCellular {
            return connectionManager.isVpnActive
                ? String(localized: "蜂窝网络 (VPN)")
                : String(localized: "蜂窝网络")
        }
        if connectionManager.isVpnActive {
            return "VPN"
        }
        return String(localized: "已联网")
    }

    private func desktopStatusPresentation(desktopState: String?) -> (text: String, color: Color) {
        switch desktopState {
        case "ok":
            return (String(localized: "已就绪"), .green)
        case "down":
            return (String(localized: "未就绪（请确认桌面端已打开）"), .orange)
        default:
            return (String(localized: "未知"), .secondary)
        }
    }

    private func candidateRoutes(activeURL: URL?) -> [NetworkCandidateRowModel] {
        let activeKey = Self.normalizedKey(activeURL?.absoluteString)
        var seen = Set<String>()
        var items: [NetworkCandidateRowModel] = []

        func appendCandidate(idPrefix: String, title: String, raw: String?) {
            guard let rawTrimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !rawTrimmed.isEmpty,
                  let normalizedURL = AppSettings.normalize(raw: rawTrimmed) else {
                return
            }
            let normalizedStr = normalizedURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            guard let key = Self.normalizedKey(normalizedStr), seen.insert(key).inserted else {
                return
            }
            let desc = AppSettings.classifyRoute(
                url: normalizedURL,
                lanURL: settings.lanServerURL,
                customURL: settings.customServerURL
            )
            items.append(
                NetworkCandidateRowModel(
                    id: "\(idPrefix):\(key)",
                    title: title,
                    urlString: normalizedStr,
                    hostDisplay: desc.hostDisplay,
                    isActive: activeKey != nil && activeKey == key,
                    isLanOnly: NetworkTransport.isLanOnlyHost(normalizedStr)
                )
            )
        }

        appendCandidate(idPrefix: "lan", title: String(localized: "局域网"), raw: settings.lanServerURL)
        appendCandidate(idPrefix: "custom", title: String(localized: "自定义"), raw: settings.customServerURL)
        let cloudRaw = settings.primaryCloudURL ?? settings.relayServerURL
        appendCandidate(idPrefix: "cloud", title: String(localized: "云端中继"), raw: cloudRaw)
        if let activeURL {
            appendCandidate(idPrefix: "active", title: String(localized: "当前网关"), raw: activeURL.absoluteString)
        } else if items.isEmpty {
            appendCandidate(idPrefix: "raw", title: String(localized: "默认网关"), raw: settings.rawServerURL)
        }
        return items
    }

    private func candidateStatusBadge(
        for item: NetworkCandidateRowModel,
        strictlyAvoidLan: Bool,
        activeIsReachableLan: Bool
    ) -> (text: String, color: Color) {
        if strictlyAvoidLan && item.isLanOnly && !connectionManager.isVerifiedLanEndpoint(item.urlString) {
            return (String(localized: "蜂窝已跳过"), .secondary)
        }
        if let status = connectionManager.endpointStatus(for: item.urlString) {
            if status.isReachable {
                let ms = max(1, Int(status.latencyMs.rounded()))
                if item.isActive {
                    return ("\(ms) ms", .green)
                }
                return (String(localized: "备用 · \(ms) ms", locale: AppUILanguage.westernDigitLocale), .secondary)
            }
            let detail: String
            let mismatchLabel = String(localized: "网关身份不匹配")
            let cfAccessLabel = String(localized: "Cloudflare Access 鉴权失败")
            if let err = status.errorMessage, err.hasPrefix("HTTP ") || err == mismatchLabel || err == cfAccessLabel {
                detail = err
            } else {
                detail = String(localized: "不可达")
            }
            return (detail, item.isActive ? .red : .orange)
        }
        if connectionManager.isProbing {
            return (String(localized: "测速中..."), .secondary)
        }
        if !item.isActive && activeIsReachableLan {
            return (String(localized: "待命"), .secondary)
        }
        return (item.isActive ? String(localized: "待测速") : String(localized: "备用"), .secondary)
    }

    private func candidateNonSelectionReasonLabel(for item: NetworkCandidateRowModel) -> String? {
        guard !item.isActive,
              let status = connectionManager.endpointStatus(for: item.urlString),
              status.isReachable,
              let key = Self.normalizedKey(item.urlString),
              let reason = connectionManager.lastElectionReasons[key] else {
            return nil
        }
        switch reason {
        case .slowerDirect, .higherLatency:
            return String(localized: "延迟较高")
        case .directPreferredOverPublic:
            return String(localized: "直连优先")
        case .stickyDirectTieKept, .stickyPublicKept:
            return String(localized: "记忆锁定")
        case .lowerPriorityFallback:
            return nil
        }
    }

    var body: some View {
        Form {
            if settings.isDemoMode {
                Section(
                    header: Text("当前连接"),
                    footer: Text("当前为演示模式，所有会话与心跳状态均为本地模拟，未连接真实电脑网关。")
                ) {
                    HStack(spacing: 8) {
                        Circle().fill(Color.green).frame(width: 9, height: 9)
                        Text("演示模式")
                            .font(.system(size: 15, weight: .semibold))
                        Spacer()
                        Text("本地模拟")
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                }
            } else if !settings.isPaired {
                Section(
                    header: Text("当前连接"),
                    footer: Text("请先完成与电脑端网关的扫码或手动配对。")
                ) {
                    HStack(spacing: 8) {
                        Circle().fill(Color.gray).frame(width: 9, height: 9)
                        Text("未配对")
                            .font(.system(size: 15, weight: .semibold))
                    }
                }
            } else {
                let activeURL = settings.serverURL
                let route = activeURL.map {
                    AppSettings.classifyRoute(
                        url: $0,
                        lanURL: settings.lanServerURL,
                        customURL: settings.customServerURL
                    )
                }
                let activeStatus = connectionManager.endpointStatus(for: activeURL?.absoluteString)
                let strictlyAvoidLanNow = connectionManager.strictlyAvoidLan
                let activeIsReachableDirect = (route?.kind == .lan || route?.kind == .tailscale) && (activeStatus?.isReachable == true)
                let linkState: LinkHealthState = {
                    if let monitor = linkMonitor {
                        return monitor.linkState(at: nowDate)
                    }
                    if let st = activeStatus {
                        return st.isReachable ? .connected : .disconnected
                    }
                    return .unknown
                }()
                let desktop = desktopStatusPresentation(desktopState: linkMonitor?.desktopState)

                Section(
                    header: Text("当前连接"),
                    footer: Text("每 5 秒同步一次网关心跳；切换 Wi-Fi 与蜂窝网络时会自动重新选举最优链路。")
                ) {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(linkState.dotColor)
                            .frame(width: 9, height: 9)
                        Text(linkState.title)
                            .font(.system(size: 15, weight: .semibold))
                        Spacer()
                        if isReconnecting || connectionManager.isProbing {
                            ProgressView()
                                .controlSize(.small)
                        }
                    }

                    if let route {
                        HStack(spacing: 8) {
                            Text("当前链路")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.shortLabel)
                                .font(.subheadline)
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }

                        HStack(spacing: 8) {
                            Text("目标地址")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.hostDisplay)
                                .font(.system(size: 13, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                                .environment(\.layoutDirection, .leftToRight)
                        }

                        HStack(spacing: 8) {
                            Text("传输安全")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(route.securityLabel)
                                .font(.subheadline)
                                .foregroundColor(route.isE2EEActive ? .green : .secondary)
                                .lineLimit(1)
                        }
                    }

                    HStack(spacing: 8) {
                        Text("本机网络")
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(deviceNetworkText)
                            .font(.subheadline)
                            .foregroundColor(connectionManager.isConnectedToNetwork ? .secondary : .red)
                    }

                    if let monitor = linkMonitor {
                        HStack(spacing: 8) {
                            Text("最近心跳")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(beatAgeText(monitor.lastBeatAt, now: nowDate))
                                .font(.subheadline)
                                .monospacedDigit()
                                .foregroundColor(.secondary)
                        }

                        HStack(spacing: 8) {
                            Text("电脑端状态")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(desktop.text)
                                .font(.subheadline)
                                .foregroundColor(desktop.color)
                                .multilineTextAlignment(.trailing)
                        }
                    }

                    if let st = activeStatus, st.isReachable, st.latencyMs > 0 {
                        HStack(spacing: 8) {
                            Text("探活延迟")
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text("\(max(1, Int(st.latencyMs.rounded()))) ms")
                                .font(.system(size: 13, design: .monospaced))
                                .monospacedDigit()
                                .foregroundColor(.secondary)
                        }
                    }

                    if linkMonitor?.desktopState != "ok" && (canLaunchUpstream || isLaunchingUpstream) {
                        let launchLabel: String = {
                            if isLaunchingUpstream {
                                return launchStatusText
                                    ?? (launchTarget == "cli"
                                        ? String(localized: "正在唤醒电脑端 Antigravity CLI...")
                                        : String(localized: "正在启动电脑端 Antigravity..."))
                            }
                            return launchTarget == "cli"
                                ? String(localized: "启动电脑端 Antigravity CLI")
                                : String(localized: "启动电脑端 Antigravity")
                        }()
                        Button {
                            triggerLaunchUpstream()
                        } label: {
                            HStack(spacing: 6) {
                                Spacer()
                                if isLaunchingUpstream {
                                    ProgressView()
                                        .controlSize(.small)
                                    Text(launchLabel)
                                        .foregroundColor(.secondary)
                                        .lineLimit(2)
                                        .multilineTextAlignment(.center)
                                        .minimumScaleFactor(0.85)
                                } else {
                                    Image(systemName: "play.fill")
                                        .font(.system(size: 12.5, weight: .semibold))
                                    Text(launchLabel)
                                        .fontWeight(.semibold)
                                        .lineLimit(2)
                                        .multilineTextAlignment(.center)
                                        .minimumScaleFactor(0.85)
                                }
                                Spacer()
                            }
                            .foregroundColor(.indigo)
                        }
                        .disabled(isLaunchingUpstream)

                        if let err = launchErrorText, !err.isEmpty {
                            HStack(alignment: .top, spacing: 8) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.orange)
                                    .padding(.top, 2)
                                Text(err)
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.primary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .padding(.vertical, 2)
                        }
                    }

                    if (linkMonitor?.desktopState == "ok" || isStoppingUpstream) && (canStopUpstream || isStoppingUpstream) {
                        let stopLabel: String = {
                            if isStoppingUpstream {
                                return stopStatusText
                                    ?? (stopTarget == "cli"
                                        ? String(localized: "正在退出电脑端 Antigravity CLI...")
                                        : String(localized: "正在退出电脑端 Antigravity..."))
                            }
                            return stopTarget == "cli"
                                ? String(localized: "退出电脑端 Antigravity CLI")
                                : String(localized: "退出电脑端 Antigravity")
                        }()
                        Button(role: .destructive) {
                            showStopConfirm = true
                        } label: {
                            HStack(spacing: 6) {
                                Spacer()
                                if isStoppingUpstream {
                                    ProgressView()
                                        .controlSize(.small)
                                    Text(stopLabel)
                                        .foregroundColor(.secondary)
                                        .lineLimit(2)
                                        .multilineTextAlignment(.center)
                                        .minimumScaleFactor(0.85)
                                } else {
                                    Image(systemName: "power")
                                        .font(.system(size: 12.5, weight: .semibold))
                                    Text(stopLabel)
                                        .fontWeight(.semibold)
                                        .lineLimit(2)
                                        .multilineTextAlignment(.center)
                                        .minimumScaleFactor(0.85)
                                }
                                Spacer()
                            }
                            .foregroundColor(isStoppingUpstream ? .secondary : .red)
                        }
                        .disabled(isStoppingUpstream)

                        if let err = stopErrorText, !err.isEmpty {
                            HStack(alignment: .top, spacing: 8) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.system(size: 13))
                                    .foregroundColor(.orange)
                                    .padding(.top, 2)
                                Text(err)
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.primary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .padding(.vertical, 2)
                        }
                    }

                    Button {
                        triggerReconnectAndProbe()
                    } label: {
                        HStack(spacing: 6) {
                            Spacer()
                            if isReconnecting {
                                ProgressView()
                                    .controlSize(.small)
                                Text("测速重连中...")
                                    .foregroundColor(.secondary)
                            } else {
                                Image(systemName: "arrow.clockwise")
                                    .font(.system(size: 13.5, weight: .semibold))
                                Text("重新测速并重连")
                                    .fontWeight(.medium)
                            }
                            Spacer()
                        }
                        .foregroundColor(.indigo)
                    }
                    .disabled(isReconnecting)
                }

                let fixedWebLink = AppSettings.resolveFixedWebAccessLink(
                    primaryCloudURL: settings.primaryCloudURL,
                    relayURL: settings.relayServerURL,
                    customURL: settings.customServerURL,
                    lanURL: settings.lanServerURL,
                    activeURL: activeURL?.absoluteString,
                    rawURL: settings.rawServerURL
                )
                if let fixedWebLink {
                    Section(
                        header: Text("网页工作台与 PWA"),
                        footer: Text(
                            fixedWebLink.isPermanentPortal
                                ? String(localized: "固定专属公网入口，切换中继节点免重配；电脑浏览器打开进入桌面工作台，手机或平板浏览器打开进入 PWA。")
                                : String(localized: "使用此地址可在电脑浏览器打开桌面工作台，或在手机或平板浏览器打开 PWA。")
                        )
                    ) {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Image(systemName: "globe")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundColor(.indigo)
                                Text("固定访问链接")
                                    .font(.system(size: 15, weight: .medium))
                            }
                            Text(fixedWebLink.urlString)
                                .font(.system(size: 13, design: .monospaced))
                                .foregroundColor(.secondary)
                                .lineLimit(2)
                                .textSelection(.enabled)
                                .environment(\.layoutDirection, .leftToRight)
                        }
                        .padding(.vertical, 2)

                        HStack(spacing: 0) {
                            Button {
                                copyFixedWebLink(fixedWebLink.urlString)
                            } label: {
                                HStack(spacing: 6) {
                                    Spacer()
                                    Image(systemName: copiedFixedWebURL ? "checkmark" : "doc.on.doc")
                                        .font(.system(size: 13.5, weight: .semibold))
                                    Text(copiedFixedWebURL ? String(localized: "已复制") : String(localized: "复制链接"))
                                        .font(.system(size: 14.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                    Spacer()
                                }
                                .foregroundColor(copiedFixedWebURL ? .green : .indigo)
                                .padding(.vertical, 2)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.borderless)

                            Divider()
                                .frame(height: 20)

                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                openURL(fixedWebLink.url)
                            } label: {
                                HStack(spacing: 6) {
                                    Spacer()
                                    Image(systemName: "safari")
                                        .font(.system(size: 13.5, weight: .semibold))
                                    Text("浏览器打开")
                                        .font(.system(size: 14.5, weight: .medium))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.85)
                                    Spacer()
                                }
                                .foregroundColor(.indigo)
                                .padding(.vertical, 2)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.borderless)
                            .accessibilityIdentifier("mgy_external_link_open_browser")
                        }
                    }
                }

                let candidates = candidateRoutes(activeURL: activeURL)
                if !candidates.isEmpty {
                    Section(
                        header: Text("候选路由"),
                        footer: Text("优先级顺序：局域网（Wi-Fi / VPN）→ 自定义 → 云端中继。命中局域网时会跳过公网测速以节省耗时。")
                    ) {
                        ForEach(candidates) { item in
                            let badge = candidateStatusBadge(
                                for: item,
                                strictlyAvoidLan: strictlyAvoidLanNow,
                                activeIsReachableLan: activeIsReachableDirect
                            )
                            let reasonLabel = candidateNonSelectionReasonLabel(for: item)
                            HStack(alignment: .center, spacing: 10) {
                                VStack(alignment: .leading, spacing: 3) {
                                    HStack(spacing: 6) {
                                        Text(item.title)
                                            .font(.system(size: 15))
                                        if item.isActive {
                                            Text("当前生效")
                                                .font(.system(size: 10.5, weight: .semibold))
                                                .foregroundColor(.indigo)
                                                .lineLimit(1)
                                                .fixedSize(horizontal: true, vertical: false)
                                                .padding(.horizontal, 6)
                                                .padding(.vertical, 2)
                                                .background(Color.indigo.opacity(0.12))
                                                .clipShape(Capsule())
                                        }
                                    }
                                    Text(item.hostDisplay)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                        .environment(\.layoutDirection, .leftToRight)
                                }
                                Spacer(minLength: 8)
                                VStack(alignment: .trailing, spacing: 2) {
                                    Text(badge.text)
                                        .font(.system(size: 12.5, weight: item.isActive ? .semibold : .regular, design: .monospaced))
                                        .foregroundColor(badge.color)
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.8)
                                    if let reasonLabel, !reasonLabel.isEmpty {
                                        Text(reasonLabel)
                                            .font(.system(size: 11))
                                            .foregroundColor(.secondary.opacity(0.85))
                                            .lineLimit(2)
                                            .multilineTextAlignment(.trailing)
                                            .minimumScaleFactor(0.85)
                                    }
                                }
                            }
                            .padding(.vertical, 2)
                        }
                    }
                }

                Section(
                    header: Text("四步链路自检"),
                    footer: Text("依次检测本机网络、网关连通性、加密凭证与电脑端 Antigravity 上游服务状态。")
                ) {
                    Button {
                        runFullDiagnostic()
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "stethoscope")
                                .font(.system(size: 14, weight: .semibold))
                            Text(
                                isRunningDiagnostic
                                    ? String(localized: "检测中...")
                                    : (diagnosticHops.isEmpty
                                       ? String(localized: "开始链路自检")
                                       : String(localized: "重新自检"))
                            )
                            .fontWeight(.medium)
                            Spacer()
                            if isRunningDiagnostic {
                                ProgressView()
                                    .controlSize(.small)
                            }
                        }
                        .foregroundColor(.indigo)
                    }
                    .disabled(isRunningDiagnostic)

                    if !diagnosticHops.isEmpty || isRunningDiagnostic {
                        DiagnosticProbeCard(hops: diagnosticHops, isProbing: isRunningDiagnostic)
                            .listRowInsets(EdgeInsets(top: 8, leading: 12, bottom: 8, trailing: 12))
                    }

                    if !diagnosticHops.isEmpty && !isRunningDiagnostic {
                        Button {
                            exportDiagnosticReport(route: route)
                        } label: {
                            HStack(spacing: 6) {
                                if isCopyingDiagnostic {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: copiedDiagnostic ? "checkmark" : "square.and.arrow.up")
                                        .font(.system(size: 13.5, weight: .medium))
                                }
                                Text(copiedDiagnostic ? String(localized: "已导出诊断报告") : String(localized: "导出诊断报告 (.md)"))
                                Spacer()
                            }
                            .foregroundColor(copiedDiagnostic ? .green : (isCopyingDiagnostic ? .secondary : .indigo))
                        }
                        .disabled(isCopyingDiagnostic)
                    }
                }
            }
        }
        .navigationTitle("网络连接与诊断")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            DiagnosticLogStore.shared.setCurrentScreen("NetworkDiagnostics")
            let vpnChanged = connectionManager.refreshVpnStateIfChanged()
            if vpnChanged, settings.isPaired, !settings.isDemoMode {
                Task {
                    _ = await connectionManager.probeEndpoints()
                }
            }
        }
        .onDisappear {
            fixedWebCopyTask?.cancel()
            fixedWebCopyTask = nil
            launchTask?.cancel()
            launchTask = nil
            stopTask?.cancel()
            stopTask = nil
        }
        .alert(
            stopTarget == "cli"
                ? String(localized: "退出电脑端 Antigravity CLI")
                : String(localized: "退出电脑端 Antigravity"),
            isPresented: $showStopConfirm
        ) {
            Button(String(localized: "取消"), role: .cancel) {}
            Button(String(localized: "确认退出"), role: .destructive) {
                triggerStopUpstream()
            }
        } message: {
            Text(
                stopTarget == "cli"
                    ? String(localized: "确定要停止电脑端 Antigravity CLI 吗？网关会保持运行，稍后可随时重新启动。")
                    : String(localized: "确定要退出电脑端 Antigravity 吗？网关会保持运行，如存在运行中的 Agent 任务或未保存弹窗将自动中止退出以保护数据。")
            )
        }
        .task(id: "\(settings.isPaired)|\(settings.isDemoMode)|\(settings.serverURL?.absoluteString ?? "")|\(linkMonitor?.desktopState ?? "")|\(launchProbeTick)") {
            guard settings.isPaired, !settings.isDemoMode else {
                canLaunchUpstream = false
                launchTarget = nil
                canStopUpstream = false
                stopTarget = nil
                return
            }
            if linkMonitor?.desktopState == "ok" {
                let wasLaunching = isLaunchingUpstream
                launchTask?.cancel()
                launchTask = nil
                isLaunchingUpstream = false
                launchStatusText = nil
                canLaunchUpstream = false
                launchTarget = nil
                launchErrorText = nil
                if wasLaunching {
                    onUpstreamLaunched?()
                }
                let cap = await UpstreamLaunchRunner.probeCapability()
                guard !Task.isCancelled else { return }
                canStopUpstream = cap.canStop
                stopTarget = cap.stopTarget
                return
            }
            canStopUpstream = false
            stopTarget = nil
            if !isStoppingUpstream {
                stopErrorText = nil
            }
            let cap = await UpstreamLaunchRunner.probeCapability()
            guard !Task.isCancelled else { return }
            if cap.alreadyConnected {
                canLaunchUpstream = false
                launchTarget = nil
                launchErrorText = nil
                canStopUpstream = cap.canStop
                stopTarget = cap.stopTarget
            } else {
                canLaunchUpstream = cap.canLaunch
                launchTarget = cap.target
                canStopUpstream = false
                stopTarget = nil
            }
        }
        .task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                guard !Task.isCancelled else { break }
                nowDate = Date()
            }
        }
        .task {
            guard settings.isPaired, !settings.isDemoMode else { return }
            let stale = connectionManager.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
            if stale {
                _ = await connectionManager.probeEndpoints()
            }
        }
    }

    private func copyFixedWebLink(_ urlString: String) {
        UIPasteboard.general.string = urlString
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        fixedWebCopyTask?.cancel()
        withAnimation(.easeInOut(duration: 0.15)) {
            copiedFixedWebURL = true
        }
        fixedWebCopyTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.2)) {
                copiedFixedWebURL = false
            }
        }
    }

    private func triggerLaunchUpstream() {
        guard !isLaunchingUpstream else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isLaunchingUpstream = true
        launchStatusText = nil
        launchErrorText = nil
        let targetHint = launchTarget
        launchTask?.cancel()
        launchTask = Task { @MainActor in
            let outcome = await UpstreamLaunchRunner.launchAndWait(targetHint: targetHint) { msg in
                launchStatusText = msg
            }
            guard !Task.isCancelled else { return }
            isLaunchingUpstream = false
            launchStatusText = nil
            switch outcome {
            case .connected:
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                canLaunchUpstream = false
                launchErrorText = nil
                linkMonitor?.reconnect()
                onUpstreamLaunched?()
            case .failed(let msg), .timedOut(let msg):
                launchErrorText = msg
            case .cancelled:
                break
            }
        }
    }

    private func triggerStopUpstream() {
        guard !isStoppingUpstream else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isStoppingUpstream = true
        stopStatusText = nil
        stopErrorText = nil
        let targetHint = stopTarget
        stopTask?.cancel()
        stopTask = Task { @MainActor in
            let outcome = await UpstreamLaunchRunner.stopAndWait(targetHint: targetHint) { msg in
                stopStatusText = msg
            }
            guard !Task.isCancelled else { return }
            isStoppingUpstream = false
            stopStatusText = nil
            switch outcome {
            case .stopped:
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                canStopUpstream = false
                stopTarget = nil
                stopErrorText = nil
                linkMonitor?.reconnect()
                launchProbeTick += 1
            case .failed(let msg), .timedOut(let msg):
                stopErrorText = msg
            case .cancelled:
                break
            }
        }
    }

    private func triggerReconnectAndProbe() {
        guard !isReconnecting else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isReconnecting = true
        connectionManager.invalidatePreferredEndpointForCurrentNetwork()
        Task {
            await AcceleratedConnectionPool.shared.evictAll()
            _ = await connectionManager.probeEndpoints(forceLanProbe: true, ignoreRememberedPreference: true)
            linkMonitor?.reconnect()
            launchProbeTick += 1
            isReconnecting = false
        }
    }

    private func runFullDiagnostic() {
        guard !isRunningDiagnostic else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isRunningDiagnostic = true
        Task {
            diagnosticHops = await LinkDiagnosticRunner.runFullProbe()
            launchProbeTick += 1
            isRunningDiagnostic = false
        }
    }

    private func exportDiagnosticReport(route: GatewayRouteDescriptor?) {
        guard !isCopyingDiagnostic else { return }
        let routeSummary = route.map { "\($0.shortLabel) (\($0.hostDisplay)) · \($0.securityLabel)" } ?? ""
        isCopyingDiagnostic = true
        Task { @MainActor in
            let res = await DiagnosticLogStore.shared.exportFieldDiagnosticMarkdownFile(
                routeSummaryOverride: routeSummary,
                probeHops: diagnosticHops
            )
            isCopyingDiagnostic = false
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            copiedDiagnostic = true
            NativeSharePresenter.shareURL(
                res.fileURL,
                title: res.fileURL.lastPathComponent,
                subject: "Multigravity Diagnostic Report"
            )
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            copiedDiagnostic = false
        }
    }
}


// MARK: - 已配对主机二级管理页

struct PairedHostsSettingsView: View {
    @State private var store = GatewayProfileStore.shared
    @State private var settings = AppSettings.shared
    @State private var connectionManager = ConnectionManager.shared
    @State private var watchBridge = WatchPairingBridge.shared
    let linkMonitor: ConversationEventsClient?
    let onAddGateway: () -> Void
    let onDismissSettings: () -> Void

    init(
        linkMonitor: ConversationEventsClient? = nil,
        onAddGateway: @escaping () -> Void,
        onDismissSettings: @escaping () -> Void
    ) {
        self.linkMonitor = linkMonitor
        self.onAddGateway = onAddGateway
        self.onDismissSettings = onDismissSettings
    }

    @State private var gatewayToRename: GatewayProfile? = nil
    @State private var gatewayRenameText: String = ""
    @State private var showRenameAlert: Bool = false
    @State private var gatewayToRemove: GatewayProfile? = nil
    @State private var showRemoveAlert: Bool = false
    @State private var sharePairTarget: GatewayProfile? = nil
    @State private var copiedToastText: String? = nil
    @State private var toastTask: Task<Void, Never>? = nil

    private enum HostPairReachability: Equatable {
        case online
        case checking
        case offline
    }

    private var isActiveHostConnected: Bool {
        guard settings.isPaired, !settings.isDemoMode, let activeURL = settings.serverURL else {
            return false
        }
        if let monitor = linkMonitor, monitor.isStarted {
            if monitor.linkState(at: Date()) == .connected {
                return true
            }
        }
        if let st = connectionManager.endpointStatus(for: activeURL.absoluteString), st.isReachable {
            return true
        }
        return false
    }

    private func pairReachability(for profile: GatewayProfile) -> HostPairReachability {
        if store.activeProfileId == profile.id {
            return isActiveHostConnected ? .online : .offline
        }
        guard let summary = store.summaries[profile.id] else {
            return .checking
        }
        if summary.isRefreshing && summary.updatedAt == .distantPast {
            return .checking
        }
        return summary.isReachable ? .online : .offline
    }

    private func routeDescription(for profile: GatewayProfile) -> String {
        let isActive = (store.activeProfileId == profile.id)
        let candidateURL: URL? = isActive
            ? settings.serverURL
            : profile.candidateURLs(isCellular: !NetworkStatus.shared.isDirectWifi, allowVpnLan: NetworkStatus.shared.isVpnActive).first
        guard let url = candidateURL else {
            return String(localized: "已连接")
        }
        let route = AppSettings.classifyRoute(
            url: url,
            lanURL: profile.lanServerURL,
            customURL: profile.customServerURL
        )
        return "\(String(localized: "已连接")) · \(route.shortLabel)"
    }

    private var cameraRestricted: Bool {
        AVCaptureDevice.authorizationStatus(for: .video) == .restricted
    }

    private var watchEntryStatusText: String {
        if let devId = watchBridge.lastWatchDeviceId, !devId.isEmpty {
            return String(localized: "已独立配对")
        }
        if watchBridge.isCompanionModeAvailable {
            return String(localized: "通过 iPhone 连接")
        }
        if watchBridge.isWatchPaired {
            return String(localized: "离机独立直连")
        }
        return String(localized: "未配对")
    }

    var body: some View {
        let profiles = store.profiles
        let isMulti = profiles.count > 1

        Form {
            let hostsHeader = isMulti
                ? String(localized: "已配对主机（\(profiles.count)）", locale: AppUILanguage.westernDigitLocale)
                : String(localized: "已配对主机")
            let hostsFooter = isMulti
                ? String(localized: "轻点主机即可切换当前连接；点击右侧「⋯」可重命名、复制设备 ID 或移除该主机。")
                : String(localized: "当前已连接此电脑。点击右侧「⋯」可重命名主机或复制设备 ID。")

            if profiles.isEmpty && settings.isPaired {
                Section(header: Text(hostsHeader), footer: Text(hostsFooter)) {
                    legacySingleHostRow
                }
            } else {
                ForEach(Array(profiles.enumerated()), id: \.element.id) { index, profile in
                    let isFirst = (index == 0)
                    let isLast = (index == profiles.count - 1)
                    Section {
                        hostRow(profile: profile)
                        if !settings.isDemoMode && profile.canDelegatePair {
                            delegatePairRow(for: profile)
                        }
                    } header: {
                        if isFirst {
                            Text(hostsHeader)
                        }
                    } footer: {
                        if isLast {
                            Text(hostsFooter)
                        }
                    }
                }
            }

            Section(
                footer: Text(
                    isMulti
                        ? String(localized: "绑定多台主机后，在首页长按或左右轻扫顶部标题也可快速切换主机。")
                        : String(localized: "一台手机可同时配对多台电脑。添加第 2 台主机后，在首页长按或左右轻扫顶部标题即可快速切换。")
                )
            ) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onAddGateway()
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "plus.circle.fill")
                            .font(.system(size: 18, weight: .semibold))
                            .foregroundColor(.indigo)
                        Text("添加新主机")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundColor(.indigo)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(cameraRestricted ? String(localized: "链接配对") : String(localized: "扫码或链接配对"))
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.vertical, 2)
                    .contentShape(Rectangle())
                }

                if watchBridge.isSupported {
                    NavigationLink {
                        WatchPairingSheetView()
                    } label: {
                        HStack(spacing: 10) {
                            Image(systemName: "applewatch")
                                .font(.system(size: 17, weight: .semibold))
                                .foregroundColor(.indigo)
                            Text("添加 Apple Watch")
                                .font(.system(size: 16, weight: .medium))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .layoutPriority(1)
                            Spacer(minLength: 8)
                            Text(watchEntryStatusText)
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }
        }
        .listSectionSpacing(.compact)
        .navigationTitle("已配对主机")
        .navigationBarTitleDisplayMode(.inline)
        .overlay(alignment: .bottom) {
            if let toast = copiedToastText {
                HStack(spacing: 6) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(.green)
                    Text(toast)
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(.primary)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .background(.ultraThinMaterial, in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.1), lineWidth: 0.75)
                )
                .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
                .padding(.bottom, 22)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copiedToastText)
        .onAppear {
            watchBridge.activate()
            if settings.isPaired, !settings.isDemoMode, let url = settings.serverURL {
                Task {
                    await APIClient.shared.refreshGatewayCompat(baseURL: url)
                }
            }
            if store.profiles.count > 1 {
                store.refreshInactiveSummaries(force: false, minInterval: 10.0)
            }
        }
        .onDisappear {
            toastTask?.cancel()
            toastTask = nil
        }
        .sheet(item: $sharePairTarget) { profile in
            ShareDevicePairingSheet(
                targetProfileId: profile.id,
                hostDisplayName: profile.resolvedDisplayName,
                hostPlatformIcon: profile.platformIconName,
                routeDescription: routeDescription(for: profile)
            )
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .alert("重命名主机", isPresented: $showRenameAlert) {
            TextField("输入主机名称", text: $gatewayRenameText)
            Button("取消", role: .cancel) {
                gatewayToRename = nil
            }
            Button("保存") {
                if let target = gatewayToRename {
                    store.renameProfile(id: target.id, newName: gatewayRenameText)
                }
                gatewayToRename = nil
            }
        }
        .alert("移除主机", isPresented: $showRemoveAlert) {
            Button("取消", role: .cancel) {
                gatewayToRemove = nil
            }
            Button("移除", role: .destructive) {
                if let target = gatewayToRemove {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if target.id == store.activeProfileId {
                        let hasRemaining = settings.unpairActiveProfile()
                        if !hasRemaining {
                            CacheManager.shared.clearCache()
                            DocumentCacheManager.shared.clearCache()
                            NotificationCenter.default.post(
                                name: .deviceTokenRevoked,
                                object: nil,
                                userInfo: ["epoch": GatewayRuntimeState.shared.epoch]
                            )
                            onDismissSettings()
                        }
                    } else {
                        store.removeProfile(id: target.id)
                    }
                }
                gatewayToRemove = nil
            }
        } message: {
            if let target = gatewayToRemove {
                Text(String(localized: "确定移除「\(target.resolvedDisplayName)」吗？将通知该网关解绑此设备并清除该主机的本地缓存。"))
            }
        }
    }

    @ViewBuilder
    private func hostRow(profile: GatewayProfile) -> some View {
        let isActive = store.activeProfileId == profile.id
        let summary = store.summaries[profile.id]
        let devId = resolvedDeviceId(for: profile, isActive: isActive)
        let subtitle = hostSubtitle(for: profile)

        HStack(spacing: 10) {
            Button {
                guard !isActive else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let switched = GatewaySwitcher.shared.switchTo(profileId: profile.id, showToast: true)
                if switched {
                    onDismissSettings()
                }
            } label: {
                HStack(spacing: 12) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .fill(isActive ? Color.indigo.opacity(0.16) : Color.primary.opacity(0.06))
                            .frame(width: 34, height: 34)
                        Image(systemName: profile.platformIconName)
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundColor(isActive ? .indigo : .secondary)
                    }

                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 5) {
                            Text(profile.resolvedDisplayName)
                                .font(.system(size: 15.5, weight: isActive ? .semibold : .medium))
                                .foregroundColor(.primary)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            if isActive {
                                Image(systemName: "checkmark")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundColor(.indigo)
                            }
                        }
                        if !subtitle.isEmpty {
                            Text(subtitle)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                        if let devId, !devId.isEmpty {
                            Text("\(String(localized: "设备 ID")): \(abbreviatedDeviceId(devId))")
                                .font(.system(size: 11.5, design: .monospaced))
                                .foregroundColor(.secondary.opacity(0.85))
                                .lineLimit(1)
                        }
                    }

                    Spacer(minLength: 4)

                    if isActive {
                        Text("当前")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.green)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Capsule().fill(Color.green.opacity(0.14)))
                            .fixedSize()
                    } else {
                        inactiveStatusView(summary: summary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Image(systemName: "ellipsis")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(.secondary)
                .frame(width: 28, height: 32)
                .accessibilityHidden(true)
                .overlay {
                    Menu {
                        Button {
                            gatewayToRename = profile
                            gatewayRenameText = profile.resolvedDisplayName
                            showRenameAlert = true
                        } label: {
                            Label(String(localized: "重命名主机"), systemImage: "pencil")
                        }

                        if let devId, !devId.isEmpty {
                            Button {
                                copyDeviceId(devId)
                            } label: {
                                Label(String(localized: "复制设备 ID"), systemImage: "doc.on.doc")
                            }
                        }

                        Divider()

                        Button(role: .destructive) {
                            gatewayToRemove = profile
                            showRemoveAlert = true
                        } label: {
                            Label(String(localized: "移除此主机"), systemImage: "trash")
                        }
                        .accessibilityIdentifier("mgy_destructive_remove_gateway")
                    } label: {
                        Color.primary.opacity(0.001)
                            .frame(width: 28, height: 32)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .frame(width: 28, height: 32)
                    .accessibilityLabel(String(localized: "更多操作"))
                }
                .frame(width: 28, height: 32)
                .fixedSize()
                .layoutPriority(1)
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private func delegatePairRow(for profile: GatewayProfile) -> some View {
        let reachability = pairReachability(for: profile)
        let isOnline = (reachability == .online)

        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            sharePairTarget = profile
        } label: {
            HStack(spacing: 12) {
                Image(systemName: "qrcode")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundColor(isOnline ? .indigo : .secondary)
                    .frame(width: 34)
                Text("配对其他设备")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(isOnline ? .primary : .secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                    .layoutPriority(1)
                Spacer(minLength: 8)
                if reachability == .checking {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.secondary)
                } else {
                    Text(isOnline ? String(localized: "生成二维码或链接") : String(localized: "主机离线"))
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
                if isOnline {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(Color(uiColor: .tertiaryLabel))
                }
            }
            .padding(.vertical, 2)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!isOnline)
    }

    @ViewBuilder
    private var legacySingleHostRow: some View {
        let devId = settings.deviceID
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(Color.indigo.opacity(0.16))
                    .frame(width: 34, height: 34)
                Image(systemName: "desktopcomputer")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(.indigo)
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(settings.gatewayPlatformDisplayName)
                    .font(.system(size: 15.5, weight: .semibold))
                    .foregroundColor(.primary)
                if let devId, !devId.isEmpty {
                    Text("\(String(localized: "设备 ID")): \(abbreviatedDeviceId(devId))")
                        .font(.system(size: 11.5, design: .monospaced))
                        .foregroundColor(.secondary.opacity(0.85))
                        .lineLimit(1)
                }
            }
            Spacer()
            if let devId, !devId.isEmpty {
                Button {
                    copyDeviceId(devId)
                } label: {
                    Image(systemName: "doc.on.doc")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(String(localized: "复制设备 ID"))
            }
        }
        .padding(.vertical, 3)
    }

    @ViewBuilder
    private func inactiveStatusView(summary: GatewaySummarySnapshot?) -> some View {
        if let summary {
            if !summary.isReachable {
                Text("离线")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Capsule().fill(Color.primary.opacity(0.06)))
                    .fixedSize()
            } else if summary.isRefreshing && summary.updatedAt == .distantPast {
                ProgressView()
                    .controlSize(.mini)
                    .tint(.secondary)
            } else if summary.actionCount > 0 {
                Text(String(localized: "\(summary.actionCount) 待确认", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.orange)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.orange.opacity(0.14)))
                    .fixedSize()
            } else if summary.runningCount > 0 {
                Text(String(localized: "\(summary.runningCount) 工作中", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.blue)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.blue.opacity(0.14)))
                    .fixedSize()
            } else if summary.unreadCount > 0 {
                Text(String(localized: "\(summary.unreadCount) 未读", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundColor(.indigo)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(Capsule().fill(Color.indigo.opacity(0.14)))
                    .fixedSize()
            } else if summary.updatedAt != .distantPast {
                Text("空闲")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(.secondary)
                    .fixedSize()
            }
        }
    }

    private func resolvedDeviceId(for profile: GatewayProfile, isActive: Bool) -> String? {
        if let id = KeychainHelper.shared.read(key: .deviceID, profileId: profile.id), !id.isEmpty {
            return id
        }
        return isActive ? settings.deviceID : nil
    }

    private func abbreviatedDeviceId(_ raw: String) -> String {
        guard raw.count > 18 else { return raw }
        return "\(raw.prefix(10))...\(raw.suffix(4))"
    }

    private func hostSubtitle(for profile: GatewayProfile) -> String {
        let platformLabel: String = {
            switch profile.platform?.lowercased() {
            case "darwin", "macos", "mac": return "macOS"
            case "windows", "win": return "Windows"
            case "linux": return "Linux"
            default: return ""
            }
        }()
        let hostText: String = {
            let candidates = [
                profile.lanServerURL,
                profile.customServerURL,
                profile.activeServerURL,
                profile.primaryCloudURL,
                profile.rawServerURL
            ]
            for raw in candidates {
                guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                      !trimmed.isEmpty,
                      let url = AppSettings.normalize(raw: trimmed),
                      let host = url.host,
                      !host.isEmpty else {
                    continue
                }
                return host
            }
            return ""
        }()
        if !platformLabel.isEmpty && !hostText.isEmpty {
            return "\(platformLabel) · \(hostText)"
        }
        return !platformLabel.isEmpty ? platformLabel : hostText
    }

    private func copyDeviceId(_ id: String) {
        UIPasteboard.general.string = id
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        toastTask?.cancel()
        copiedToastText = String(localized: "已复制设备 ID")
        toastTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            copiedToastText = nil
        }
    }
}

