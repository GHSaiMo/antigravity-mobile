import SwiftUI

/// Upgraded full-screen error state with plain-language diagnosis, numbered checks,
/// optional 1-click 4-hop link probe, recovery actions, and collapsible technical details.
public struct ErrorDiagnosticStateView: View {
    let rawError: String
    let headerOverride: String?
    let actionContext: String?
    let isTrajectoryError: Bool
    let trajectoryErrorKind: String?
    let onRetry: (() -> Void)?
    let onSmartProbe: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onOpenSettings: (() -> Void)?
    let onSwitchGateway: (() -> Void)?

    @State private var showTechnicalDetail = false
    @State private var copiedDiagnostic = false
    @State private var isProbing = false
    @State private var probeResults: [DiagnosticHopResult] = []
    @State private var launchCapabilityOverride: Bool?
    @State private var launchTargetOverride: String?
    @State private var isLaunchingUpstream = false
    @State private var launchStatusText: String?
    @State private var launchFeedbackError: String?
    @State private var launchTask: Task<Void, Never>?

    public init(
        rawError: String,
        headerOverride: String? = nil,
        actionContext: String? = nil,
        isTrajectoryError: Bool = false,
        trajectoryErrorKind: String? = nil,
        onRetry: (() -> Void)? = nil,
        onSmartProbe: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onOpenSettings: (() -> Void)? = nil,
        onSwitchGateway: (() -> Void)? = nil
    ) {
        self.rawError = rawError
        self.headerOverride = headerOverride
        self.actionContext = actionContext
        self.isTrajectoryError = isTrajectoryError
        self.trajectoryErrorKind = trajectoryErrorKind
        self.onRetry = onRetry
        self.onSmartProbe = onSmartProbe
        self.onStartNewSession = onStartNewSession
        self.onOpenSettings = onOpenSettings
        self.onSwitchGateway = onSwitchGateway
    }

    private var guide: FriendlyErrorGuide {
        ErrorDiagnostics.diagnoseChatError(
            message: rawError,
            isTrajectoryError: isTrajectoryError,
            errorKind: trajectoryErrorKind,
            action: actionContext
        )
    }

    private var effectiveLaunchTarget: String? {
        launchTargetOverride ?? guide.launchTarget
    }

    private var canOfferUpstreamLaunch: Bool {
        guard !AppSettings.shared.isDemoMode,
              guide.category == .upstreamNotConnected else { return false }
        let reason = guide.upstreamReason ?? ""
        guard reason.isEmpty || reason == "antigravity_not_running" else { return false }
        return guide.canLaunchUpstream || (launchCapabilityOverride == true)
    }

    private var launchButtonLabel: String {
        if isLaunchingUpstream {
            return launchStatusText ?? String(localized: "正在启动电脑端 Antigravity...")
        }
        if effectiveLaunchTarget == "cli" {
            return String(localized: "启动电脑端 Antigravity CLI")
        }
        return String(localized: "启动电脑端 Antigravity")
    }

    private var accentColor: Color {
        guide.severity == .critical ? .red : .orange
    }

    public var body: some View {
        ScrollView {
            VStack(spacing: 14) {
                Circle()
                    .fill(accentColor.opacity(0.14))
                    .frame(width: 56, height: 56)
                    .overlay(
                        Image(systemName: guide.severity == .critical ? "wifi.exclamationmark" : "exclamationmark.triangle.fill")
                            .font(.system(size: 24, weight: .semibold))
                            .foregroundColor(accentColor)
                    )
                    .padding(.top, 20)

                VStack(spacing: 6) {
                    Text(headerOverride ?? guide.title)
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundColor(.primary)
                        .multilineTextAlignment(.center)

                    if headerOverride != nil && headerOverride != guide.title {
                        Text(guide.title)
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(accentColor)
                            .multilineTextAlignment(.center)
                    }

                    Text(guide.summary)
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                        .multilineTextAlignment(.center)
                }
                .padding(.horizontal, 24)

                // Numbered troubleshooting checklist
                if !guide.checks.isEmpty {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("建议排查步骤")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.secondary)

                        ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, item in
                            HStack(alignment: .top, spacing: 8) {
                                Text("\(idx + 1)")
                                    .font(.system(size: 11, weight: .bold, design: .rounded))
                                    .foregroundColor(.indigo)
                                    .frame(width: 18, height: 18)
                                    .background(Color.indigo.opacity(0.12))
                                    .clipShape(Circle())
                                Text(item)
                                    .font(.system(size: 13))
                                    .foregroundColor(.primary.opacity(0.9))
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(14)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .padding(.horizontal, 20)
                }

                // Live 4-hop probe results
                if !probeResults.isEmpty || isProbing {
                    DiagnosticProbeCard(hops: probeResults, isProbing: isProbing)
                        .padding(.horizontal, 20)
                }

                if let feedback = launchFeedbackError, !feedback.isEmpty {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "info.circle.fill")
                            .font(.system(size: 13))
                            .foregroundColor(.orange)
                            .padding(.top, 1)
                        Text(feedback)
                            .font(.system(size: 12.5))
                            .foregroundColor(.primary.opacity(0.9))
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(12)
                    .background(Color.orange.opacity(0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .padding(.horizontal, 20)
                }

                // Primary & secondary action buttons
                VStack(spacing: 10) {
                    let primaryShowsLaunch = canOfferUpstreamLaunch
                    let primaryShowsSettings = !primaryShowsLaunch && (guide.primaryAction == .openSettings && onOpenSettings != nil)
                    let primaryShowsSmartProbe = !primaryShowsLaunch && !primaryShowsSettings && onSmartProbe != nil

                    HStack(spacing: 10) {
                        if primaryShowsLaunch {
                            Button {
                                triggerUpstreamLaunch()
                            } label: {
                                HStack(spacing: 6) {
                                    if isLaunchingUpstream {
                                        ProgressView()
                                            .controlSize(.small)
                                            .tint(.white)
                                    }
                                    Text(launchButtonLabel)
                                }
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)
                            .disabled(isLaunchingUpstream)
                        } else if primaryShowsSettings, let onOpenSettings {
                            Button("打开连接设置") { onOpenSettings() }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                        } else if primaryShowsSmartProbe, let onSmartProbe {
                            Button("智能重测端点") { onSmartProbe() }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                        } else if guide.primaryAction == .newSession, let onStartNewSession {
                            Button("新建对话测试") { onStartNewSession() }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                        } else if let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                        }

                        if primaryShowsLaunch {
                            if let onRetry {
                                Button("重试") { onRetry() }
                                    .buttonStyle(.bordered)
                                    .disabled(isLaunchingUpstream)
                            } else if let onSmartProbe {
                                Button("智能重测端点") { onSmartProbe() }
                                    .buttonStyle(.bordered)
                                    .disabled(isLaunchingUpstream)
                            }
                        } else if primaryShowsSettings {
                            if let onSmartProbe {
                                Button("智能重测端点") { onSmartProbe() }
                                    .buttonStyle(.bordered)
                            } else if let onRetry {
                                Button("重试") { onRetry() }
                                    .buttonStyle(.bordered)
                            }
                        } else if primaryShowsSmartProbe, let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(.bordered)
                        } else if guide.primaryAction == .newSession, let onRetry {
                            Button("重试") { onRetry() }
                                .buttonStyle(.bordered)
                        } else if guide.primaryAction != .newSession, let onStartNewSession,
                                  (guide.category == .requestRejected || guide.category == .contextOverflow || guide.category == .notFound || guide.category == .upstreamStreamTimeout) {
                            Button("新建对话") { onStartNewSession() }
                                .buttonStyle(.bordered)
                        }
                    }

                    HStack(spacing: 18) {
                        if guide.showsLinkDiagnostics {
                            Button {
                                runProbe()
                            } label: {
                                Label(
                                    isProbing ? String(localized: "检测中...") : String(localized: "一键链路自检"),
                                    systemImage: "stethoscope"
                                )
                                .font(.system(size: 13.5, weight: .medium))
                            }
                            .foregroundColor(.indigo)
                            .disabled(isProbing)
                        }

                        if let onSwitchGateway {
                            Button("切换其他主机") { onSwitchGateway() }
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundColor(.indigo)
                        }

                        if let onOpenSettings, !primaryShowsSettings {
                            Button("打开设置") { onOpenSettings() }
                                .font(.system(size: 13.5))
                                .foregroundColor(.secondary)
                        }
                    }
                    .padding(.top, 2)
                }
                .padding(.top, 2)

                // Collapsible technical detail + copy
                TechnicalDetailDisclosure(
                    detail: guide.technicalDetail,
                    isExpanded: $showTechnicalDetail,
                    copied: $copiedDiagnostic
                ) {
                    copyDiagnostic()
                }
                .padding(.horizontal, 20)
                .padding(.bottom, 20)
            }
            .frame(maxWidth: 460)
            .frame(maxWidth: .infinity)
        }
        .task(id: rawError) {
            await probeLaunchCapabilityIfNeeded()
        }
        .onDisappear {
            launchTask?.cancel()
            launchTask = nil
        }
    }

    private func probeLaunchCapabilityIfNeeded() async {
        guard !AppSettings.shared.isDemoMode,
              guide.category == .upstreamNotConnected else { return }
        let reason = guide.upstreamReason ?? ""
        guard reason.isEmpty || reason == "antigravity_not_running" else { return }
        if guide.canLaunchUpstream { return }
        let cap = await UpstreamLaunchRunner.probeCapability()
        guard !Task.isCancelled else { return }
        if cap.alreadyConnected {
            onRetry?()
            return
        }
        launchCapabilityOverride = cap.canLaunch
        launchTargetOverride = cap.target
    }

    private func triggerUpstreamLaunch() {
        guard !isLaunchingUpstream else { return }
        isLaunchingUpstream = true
        launchFeedbackError = nil
        launchStatusText = nil
        launchTask?.cancel()
        let targetHint = effectiveLaunchTarget
        launchTask = Task { @MainActor in
            let outcome = await UpstreamLaunchRunner.launchAndWait(targetHint: targetHint) { msg in
                launchStatusText = msg
            }
            isLaunchingUpstream = false
            launchStatusText = nil
            switch outcome {
            case .connected:
                onRetry?()
            case .failed(let msg), .timedOut(let msg):
                launchFeedbackError = msg
            case .cancelled:
                break
            }
        }
    }

    private func runProbe() {
        guard !isProbing else { return }
        isProbing = true
        Task { @MainActor in
            probeResults = await LinkDiagnosticRunner.runFullProbe()
            isProbing = false
        }
    }

    private func copyDiagnostic() {
        UIPasteboard.general.string = LinkDiagnosticRunner.formatReport(guide: guide, hops: probeResults)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedDiagnostic = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            copiedDiagnostic = false
        }
    }
}

/// Half/large sheet opened when tapping the compact in-chat error banner.
public struct ErrorTroubleshootSheet: View {
    @Environment(\.dismiss) private var dismiss
    let rawError: String
    let isTrajectoryError: Bool
    let trajectoryErrorKind: String?
    let onRetry: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onOpenSettings: (() -> Void)?

    @State private var showTechnicalDetail = false
    @State private var copiedDiagnostic = false
    @State private var isProbing = false
    @State private var probeResults: [DiagnosticHopResult] = []
    @State private var launchCapabilityOverride: Bool?
    @State private var launchTargetOverride: String?
    @State private var isLaunchingUpstream = false
    @State private var launchStatusText: String?
    @State private var launchFeedbackError: String?
    @State private var launchTask: Task<Void, Never>?

    public init(
        rawError: String,
        isTrajectoryError: Bool = false,
        trajectoryErrorKind: String? = nil,
        onRetry: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onOpenSettings: (() -> Void)? = nil
    ) {
        self.rawError = rawError
        self.isTrajectoryError = isTrajectoryError
        self.trajectoryErrorKind = trajectoryErrorKind
        self.onRetry = onRetry
        self.onStartNewSession = onStartNewSession
        self.onOpenSettings = onOpenSettings
    }

    private var guide: FriendlyErrorGuide {
        ErrorDiagnostics.diagnoseChatError(
            message: rawError,
            isTrajectoryError: isTrajectoryError,
            errorKind: trajectoryErrorKind
        )
    }

    private var effectiveLaunchTarget: String? {
        launchTargetOverride ?? guide.launchTarget
    }

    private var canOfferUpstreamLaunch: Bool {
        guard !AppSettings.shared.isDemoMode,
              guide.category == .upstreamNotConnected else { return false }
        let reason = guide.upstreamReason ?? ""
        guard reason.isEmpty || reason == "antigravity_not_running" else { return false }
        return guide.canLaunchUpstream || (launchCapabilityOverride == true)
    }

    private var launchButtonLabel: String {
        if isLaunchingUpstream {
            return launchStatusText ?? String(localized: "正在启动电脑端 Antigravity...")
        }
        if effectiveLaunchTarget == "cli" {
            return String(localized: "启动电脑端 Antigravity CLI")
        }
        return String(localized: "启动电脑端 Antigravity")
    }

    private var accentColor: Color {
        guide.severity == .critical ? .red : .orange
    }

    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    HStack(alignment: .top, spacing: 12) {
                        Circle()
                            .fill(accentColor.opacity(0.15))
                            .frame(width: 40, height: 40)
                            .overlay(
                                Image(systemName: guide.severity == .critical ? "wifi.exclamationmark" : "exclamationmark.triangle.fill")
                                    .font(.system(size: 18, weight: .semibold))
                                    .foregroundColor(accentColor)
                            )
                        VStack(alignment: .leading, spacing: 4) {
                            Text(guide.title)
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(.primary)
                            Text(guide.summary)
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }

                    if !guide.checks.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            Text("建议排查步骤")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                            ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, step in
                                HStack(alignment: .top, spacing: 8) {
                                    Text("\(idx + 1)")
                                        .font(.system(size: 11, weight: .bold, design: .rounded))
                                        .foregroundColor(.indigo)
                                        .frame(width: 18, height: 18)
                                        .background(Color.indigo.opacity(0.12))
                                        .clipShape(Circle())
                                    Text(step)
                                        .font(.system(size: 13.5))
                                        .foregroundColor(.primary)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                            }
                        }
                        .padding(14)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }

                    if !probeResults.isEmpty || isProbing {
                        DiagnosticProbeCard(hops: probeResults, isProbing: isProbing)
                    }

                    if let feedback = launchFeedbackError, !feedback.isEmpty {
                        HStack(alignment: .top, spacing: 8) {
                            Image(systemName: "info.circle.fill")
                                .font(.system(size: 13))
                                .foregroundColor(.orange)
                                .padding(.top, 1)
                            Text(feedback)
                                .font(.system(size: 12.5))
                                .foregroundColor(.primary.opacity(0.9))
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(12)
                        .background(Color.orange.opacity(0.10))
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }

                    if canOfferUpstreamLaunch {
                        Button {
                            triggerUpstreamLaunch()
                        } label: {
                            HStack(spacing: 6) {
                                if isLaunchingUpstream {
                                    ProgressView()
                                        .controlSize(.small)
                                        .tint(.white)
                                }
                                Text(launchButtonLabel)
                            }
                            .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .disabled(isLaunchingUpstream)

                        HStack(spacing: 10) {
                            if let onRetry {
                                Button {
                                    dismiss()
                                    onRetry()
                                } label: {
                                    Text("重试")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.76)
                                        .allowsTightening(true)
                                        .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.bordered)
                                .disabled(isLaunchingUpstream)
                            }

                            if guide.showsLinkDiagnostics {
                                Button {
                                    runProbe()
                                } label: {
                                    Label(
                                        isProbing ? String(localized: "检测中...") : String(localized: "链路自检"),
                                        systemImage: "stethoscope"
                                    )
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.76)
                                    .allowsTightening(true)
                                    .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.bordered)
                                .disabled(isProbing || isLaunchingUpstream)
                            }
                        }
                    } else {
                        HStack(spacing: 10) {
                            if guide.primaryAction == .newSession, let onStartNewSession {
                                Button {
                                    dismiss()
                                    onStartNewSession()
                                } label: {
                                    Text("新建对话测试")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.76)
                                        .allowsTightening(true)
                                        .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                            } else if let onRetry {
                                Button {
                                    dismiss()
                                    onRetry()
                                } label: {
                                    Text("重试")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.76)
                                        .allowsTightening(true)
                                        .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)
                            }

                            if guide.showsLinkDiagnostics {
                                Button {
                                    runProbe()
                                } label: {
                                    Label(
                                        isProbing ? String(localized: "检测中...") : String(localized: "链路自检"),
                                        systemImage: "stethoscope"
                                    )
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.76)
                                    .allowsTightening(true)
                                    .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.bordered)
                                .disabled(isProbing)
                            } else if guide.primaryAction != .newSession, let onStartNewSession,
                                      (guide.category == .requestRejected || guide.category == .contextOverflow || guide.category == .upstreamStreamTimeout) {
                                Button {
                                    dismiss()
                                    onStartNewSession()
                                } label: {
                                    Text("新建对话")
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.76)
                                        .allowsTightening(true)
                                        .frame(maxWidth: .infinity, minHeight: 24)
                                }
                                .buttonStyle(.bordered)
                            }
                        }
                    }

                    if let onOpenSettings {
                        Button {
                            dismiss()
                            onOpenSettings()
                        } label: {
                            Label("打开连接与网关设置", systemImage: "gearshape")
                                .font(.system(size: 13.5))
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                    }

                    TechnicalDetailDisclosure(
                        detail: guide.technicalDetail,
                        isExpanded: $showTechnicalDetail,
                        copied: $copiedDiagnostic
                    ) {
                        copyDiagnostic()
                    }
                }
                .padding(16)
            }
            .navigationTitle("排查建议")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("完成") { dismiss() }
                }
            }
        }
        .task(id: rawError) {
            await probeLaunchCapabilityIfNeeded()
        }
        .onDisappear {
            launchTask?.cancel()
            launchTask = nil
        }
    }

    private func probeLaunchCapabilityIfNeeded() async {
        guard !AppSettings.shared.isDemoMode,
              guide.category == .upstreamNotConnected else { return }
        let reason = guide.upstreamReason ?? ""
        guard reason.isEmpty || reason == "antigravity_not_running" else { return }
        if guide.canLaunchUpstream { return }
        let cap = await UpstreamLaunchRunner.probeCapability()
        guard !Task.isCancelled else { return }
        if cap.alreadyConnected {
            dismiss()
            onRetry?()
            return
        }
        launchCapabilityOverride = cap.canLaunch
        launchTargetOverride = cap.target
    }

    private func triggerUpstreamLaunch() {
        guard !isLaunchingUpstream else { return }
        isLaunchingUpstream = true
        launchFeedbackError = nil
        launchStatusText = nil
        launchTask?.cancel()
        let targetHint = effectiveLaunchTarget
        launchTask = Task { @MainActor in
            let outcome = await UpstreamLaunchRunner.launchAndWait(targetHint: targetHint) { msg in
                launchStatusText = msg
            }
            isLaunchingUpstream = false
            launchStatusText = nil
            switch outcome {
            case .connected:
                dismiss()
                onRetry?()
            case .failed(let msg), .timedOut(let msg):
                launchFeedbackError = msg
            case .cancelled:
                break
            }
        }
    }

    private func runProbe() {
        guard !isProbing else { return }
        isProbing = true
        Task { @MainActor in
            probeResults = await LinkDiagnosticRunner.runFullProbe()
            isProbing = false
        }
    }

    private func copyDiagnostic() {
        UIPasteboard.general.string = LinkDiagnosticRunner.formatReport(guide: guide, hops: probeResults)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        copiedDiagnostic = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            copiedDiagnostic = false
        }
    }
}

/// Guided in-chat error bubble card for known upstream error kinds (400 / 429 / auth / 503 / network).
public struct GuidedBubbleErrorCard: View {
    let guide: FriendlyErrorGuide
    let badgeText: String
    let rawContent: String
    let onStartNewSession: (() -> Void)?

    @State private var showRawError = false
    @State private var copied = false

    private var accentColor: Color {
        guide.severity == .critical ? .red : .orange
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 8) {
                Circle()
                    .fill(accentColor.opacity(0.18))
                    .frame(width: 28, height: 28)
                    .overlay(
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(accentColor)
                    )
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 6) {
                        Text(badgeText)
                            .font(.system(size: 10, weight: .bold, design: .monospaced))
                            .textCase(.uppercase)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(accentColor.opacity(0.18))
                            .foregroundColor(accentColor)
                            .clipShape(Capsule())
                    }
                    Text(guide.title)
                        .font(.system(size: 14, weight: .bold))
                        .foregroundColor(accentColor)
                        .fixedSize(horizontal: false, vertical: true)
                    Text(guide.summary)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }

            if !guide.checks.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(Array(guide.checks.enumerated()), id: \.offset) { idx, check in
                        HStack(alignment: .top, spacing: 6) {
                            Text("\(idx + 1).")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(accentColor)
                            Text(check)
                                .font(.system(size: 12.5))
                                .foregroundColor(.primary.opacity(0.9))
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
            }

            HStack(spacing: 8) {
                if guide.primaryAction == .newSession, let onStartNewSession {
                    Button(action: onStartNewSession) {
                        Text("开启新会话")
                            .font(.system(size: 12, weight: .semibold))
                            .padding(.horizontal, 10)
                            .padding(.vertical, 5)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.indigo)
                }

                Button {
                    withAnimation(.easeInOut(duration: 0.18)) {
                        showRawError.toggle()
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text(showRawError ? String(localized: "收起原始报错") : String(localized: "查看原始报错"))
                        Image(systemName: showRawError ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundColor(.secondary)
                }
                .buttonStyle(.plain)

                Spacer()

                Button {
                    UIPasteboard.general.string = rawContent
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    copied = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copied = false
                    }
                } label: {
                    Label(copied ? String(localized: "已复制") : String(localized: "复制"), systemImage: copied ? "checkmark" : "doc.on.doc")
                        .font(.system(size: 11.5))
                        .foregroundColor(copied ? .green : .secondary)
                }
                .buttonStyle(.plain)
            }

            if showRawError && !rawContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text(rawContent)
                    .font(.system(size: 11.5, design: .monospaced))
                    .foregroundColor(.secondary)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                    .padding(8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(uiColor: .tertiarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
        }
        .padding(13)
        .background(accentColor.opacity(0.08))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(accentColor.opacity(0.28), lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }
}

struct DiagnosticProbeCard: View {
    let hops: [DiagnosticHopResult]
    let isProbing: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Text("链路自检结果")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.secondary)
                if isProbing {
                    ProgressView()
                        .scaleEffect(0.75)
                }
                Spacer()
            }

            ForEach(hops) { hop in
                HStack(alignment: .top, spacing: 8) {
                    hopIcon(for: hop.status)
                        .font(.system(size: 13))
                        .frame(width: 16, height: 18)
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 6) {
                            Text(hop.title)
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(.primary)
                            if let ms = hop.latencyMs {
                                Text("\(ms)ms")
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                            }
                        }
                        Text(hop.detail)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    @ViewBuilder
    private func hopIcon(for status: DiagnosticHopResult.Status) -> some View {
        switch status {
        case .ok:
            Image(systemName: "checkmark.circle.fill").foregroundColor(.green)
        case .warning:
            Image(systemName: "exclamationmark.circle.fill").foregroundColor(.orange)
        case .failed:
            Image(systemName: "xmark.circle.fill").foregroundColor(.red)
        case .running, .pending:
            Image(systemName: "circle.dotted").foregroundColor(.secondary)
        }
    }
}

private struct TechnicalDetailDisclosure: View {
    let detail: String
    @Binding var isExpanded: Bool
    @Binding var copied: Bool
    let onCopy: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Button {
                    withAnimation(.easeInOut(duration: 0.18)) {
                        isExpanded.toggle()
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text(isExpanded ? String(localized: "收起技术详情") : String(localized: "查看技术详情"))
                        Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                    }
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.secondary)
                }
                .buttonStyle(.plain)

                Spacer()

                Button(action: onCopy) {
                    Label(
                        copied ? String(localized: "已复制诊断信息") : String(localized: "复制诊断信息"),
                        systemImage: copied ? "checkmark" : "doc.on.doc"
                    )
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(copied ? .green : .indigo)
                }
                .buttonStyle(.plain)
            }

            if isExpanded && !detail.isEmpty {
                Text(detail)
                    .font(.system(size: 11.5, design: .monospaced))
                    .foregroundColor(.secondary)
                    .textSelection(.enabled)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
        }
    }
}
