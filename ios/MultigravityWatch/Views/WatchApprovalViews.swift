import SwiftUI
import WatchKit

// MARK: - Screen 03: Standard Approval View

/// Standard non-high-risk approval prompt with TOCTOU step-index guard.
struct WatchStandardApprovalView: View {
    let cascadeId: String

    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?
    @State private var isLoading = false
    @State private var loadFailed = false
    @State private var isSubmitting = false

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.placeholderDetail(for: cascadeId)
    }

    private var hasResolvedContext: Bool {
        if model.isDemoMode || model.forcedScreenArg != nil { return true }
        return resolvedDetail.pendingInteraction != nil || !commandText.isEmpty
    }

    private var stepIndex: Int {
        resolvedDetail.pendingInteraction?.stepIndex ?? resolvedDetail.stepCount
    }

    private var actionTitle: String {
        resolvedDetail.pendingInteraction?.title ?? WatchL10n.tr("运行终端命令")
    }

    private var commandText: String {
        let primary = resolvedDetail.pendingInteraction?.commandOrTarget.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !primary.isEmpty { return primary }
        return resolvedDetail.latestAgentText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var hostName: String {
        let raw = model.activeProfile?.displayName ?? model.snapshot.hostName
        return raw == WatchL10n.tr("直连主机") ? WatchL10n.tr("开发主机") : raw
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.indigo, strength: 0.22)

            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    WatchTopHeader(
                        title: WatchL10n.tr("执行审批"),
                        icon: "terminal.fill",
                        iconColor: MgyWatchColors.indigoBright
                    )

                    HStack(spacing: 4) {
                        Text("\(hostName) ·")
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        Text(WatchL10n.trFormat("第 %lld 步", Int64(stepIndex)))
                            .foregroundStyle(MgyWatchColors.indigoBright)
                            .fontWeight(.bold)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        Spacer(minLength: 0)
                    }
                    .font(.system(size: 11.5))
                    .padding(.horizontal, 2)

                    VStack(alignment: .leading, spacing: 4) {
                        Text(actionTitle)
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundStyle(MgyWatchColors.muted)
                            .lineLimit(1)
                        if isLoading && !hasResolvedContext {
                            HStack(spacing: 6) {
                                ProgressView()
                                    .tint(MgyWatchColors.indigoBright)
                                    .scaleEffect(0.72)
                                Text(WatchL10n.tr("加载中..."))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.muted)
                            }
                        } else if loadFailed && !hasResolvedContext {
                            Button {
                                Task { await reloadDetail() }
                            } label: {
                                Text(WatchL10n.tr("加载失败，轻点重试"))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.orange)
                            }
                            .buttonStyle(.plain)
                        } else {
                            Text(commandText.isEmpty ? resolvedDetail.title : commandText)
                                .font(.system(size: 12, weight: .medium, design: .monospaced))
                                .foregroundStyle(.white)
                                .lineLimit(4)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 13, style: .continuous)
                            .fill(MgyWatchColors.surface)
                            .overlay(
                                RoundedRectangle(cornerRadius: 13, style: .continuous)
                                    .strokeBorder(MgyWatchColors.surfaceBorder, lineWidth: 0.9)
                            )
                    )

                    Button {
                        guard !isSubmitting else { return }
                        if model.forcedScreenArg != nil { return }
                        isSubmitting = true
                        Task {
                            let ok = await model.submitApproval(cascadeId: cascadeId, allow: true)
                            isSubmitting = false
                            if ok { dismiss() }
                        }
                    } label: {
                        HStack(spacing: 5) {
                            if isSubmitting {
                                ProgressView()
                                    .tint(.white)
                                    .scaleEffect(0.75)
                            } else {
                                Image(systemName: "checkmark.circle.fill")
                                    .font(.system(size: 12.5, weight: .bold))
                            }
                            Text(WatchL10n.tr("允许本次执行"))
                                .font(.system(size: 12.5, weight: .bold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                        }
                        .foregroundStyle(.white)
                        .padding(.horizontal, 8)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 9)
                        .background(Capsule().fill((isLoading && !hasResolvedContext) ? MgyWatchColors.indigo.opacity(0.45) : MgyWatchColors.indigo))
                    }
                    .buttonStyle(.plain)
                    .disabled(isSubmitting || (isLoading && !hasResolvedContext))

                    HStack(spacing: 6) {
                        Button {
                            guard !isSubmitting else { return }
                            if model.forcedScreenArg != nil { return }
                            isSubmitting = true
                            Task {
                                let ok = await model.submitApproval(cascadeId: cascadeId, allow: false)
                                isSubmitting = false
                                if ok { dismiss() }
                            }
                        } label: {
                            Text(WatchL10n.tr("拒绝"))
                                .font(.system(size: 12, weight: .bold))
                                .foregroundStyle(MgyWatchColors.redLight)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                                .padding(.horizontal, 6)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 7.5)
                                .background(
                                    Capsule()
                                        .fill(MgyWatchColors.red.opacity(0.20))
                                        .overlay(Capsule().strokeBorder(MgyWatchColors.red.opacity(0.48), lineWidth: 0.9))
                                )
                        }
                        .buttonStyle(.plain)
                        .disabled(isSubmitting || (isLoading && !hasResolvedContext))

                        Button {
                            if model.forcedScreenArg == nil {
                                dismiss()
                            }
                        } label: {
                            Text(WatchL10n.tr("稍后"))
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundStyle(Color.white.opacity(0.86))
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                                .padding(.horizontal, 6)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 7.5)
                                .background(Capsule().fill(MgyWatchColors.surfaceElevated))
                        }
                        .buttonStyle(.plain)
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
}

// MARK: - Screen 04: High-Risk 2-Step Approval View

/// Destructive / high-risk command approval with 10s auto-relocking 2-step confirmation.
/// Uses restrained warm amber glass styling (no heavy solid red fill) and offers phone handoff.
struct WatchHighRiskApprovalView: View {
    let cascadeId: String
    let initialArmed: Bool

    @Environment(\.dismiss) private var dismiss
    @State private var model = WatchAppModel.shared
    @State private var detail: WatchConversationDetail?
    @State private var isLoading = false
    @State private var loadFailed = false
    @State private var isArmed: Bool
    @State private var isSubmitting = false
    @State private var relockTask: Task<Void, Never>?

    init(cascadeId: String, initialArmed: Bool = false) {
        self.cascadeId = cascadeId
        self.initialArmed = initialArmed
        self._isArmed = State(initialValue: initialArmed)
    }

    private var resolvedDetail: WatchConversationDetail {
        detail ?? model.placeholderDetail(for: cascadeId)
    }

    private var hasResolvedContext: Bool {
        if model.isDemoMode || model.forcedScreenArg != nil { return true }
        return resolvedDetail.pendingInteraction != nil || !commandText.isEmpty
    }

    private var actionTitle: String {
        resolvedDetail.pendingInteraction?.title ?? WatchL10n.tr("高危终端操作")
    }

    private var commandText: String {
        let primary = resolvedDetail.pendingInteraction?.commandOrTarget.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !primary.isEmpty { return primary }
        return resolvedDetail.latestAgentText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        ZStack {
            WatchBackdrop(accent: MgyWatchColors.orange, strength: 0.24)

            ScrollView {
                VStack(alignment: .leading, spacing: 6.5) {
                    WatchTopHeader(
                        title: WatchL10n.tr("高危操作"),
                        icon: "exclamationmark.shield.fill",
                        iconColor: MgyWatchColors.orange
                    )

                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 4) {
                            Text(actionTitle)
                                .font(.system(size: 12, weight: .bold))
                                .foregroundStyle(.white)
                                .lineLimit(1)
                            Spacer(minLength: 2)
                            Text(WatchL10n.tr("高危"))
                                .font(.system(size: 10, weight: .bold))
                                .foregroundStyle(MgyWatchColors.orange)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(Capsule().fill(MgyWatchColors.orange.opacity(0.22)))
                        }
                        if isLoading && !hasResolvedContext {
                            HStack(spacing: 6) {
                                ProgressView()
                                    .tint(MgyWatchColors.orange)
                                    .scaleEffect(0.72)
                                Text(WatchL10n.tr("加载中..."))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.muted)
                            }
                        } else if loadFailed && !hasResolvedContext {
                            Button {
                                Task { await reloadDetail() }
                            } label: {
                                Text(WatchL10n.tr("加载失败，轻点重试"))
                                    .font(.system(size: 11.5, weight: .medium))
                                    .foregroundStyle(MgyWatchColors.orange)
                            }
                            .buttonStyle(.plain)
                        } else {
                            Text(commandText.isEmpty ? resolvedDetail.title : commandText)
                                .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                                .foregroundStyle(Color.white.opacity(0.92))
                                .lineLimit(4)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 7.5)
                    .background(
                        RoundedRectangle(cornerRadius: 13, style: .continuous)
                            .fill(MgyWatchColors.surface)
                            .overlay(
                                RoundedRectangle(cornerRadius: 13, style: .continuous)
                                    .strokeBorder(MgyWatchColors.orange.opacity(0.58), lineWidth: 1.0)
                            )
                    )

                    HStack(spacing: 5) {
                        Image(systemName: isArmed ? "hand.tap.fill" : "lock.shield.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(MgyWatchColors.orange)
                        Text(isArmed ? WatchL10n.tr("已预解锁 · 防误触二步确认") : WatchL10n.tr("轻点下方预解锁 · 防误触确认"))
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Color.white.opacity(0.76))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .padding(.horizontal, 2)

                    Button {
                        handlePrimaryTap()
                    } label: {
                        HStack(spacing: 5.5) {
                            if isSubmitting {
                                ProgressView()
                                    .tint(.white)
                                    .scaleEffect(0.75)
                            } else {
                                Image(systemName: isArmed ? "lock.open.fill" : "lock.fill")
                                    .font(.system(size: 11.5, weight: .bold))
                                    .foregroundStyle(MgyWatchColors.orange)
                            }
                            Text(isArmed ? WatchL10n.tr("再次点击执行 (2/2)") : WatchL10n.tr("轻点预解锁 (1/2)"))
                                .font(.system(size: 12.5, weight: .bold))
                                .foregroundStyle(.white)
                                .lineLimit(2)
                                .multilineTextAlignment(.center)
                                .minimumScaleFactor(0.72)
                        }
                        .padding(.horizontal, 8)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 9)
                        .background(
                            Capsule()
                                .fill(isArmed ? MgyWatchColors.orange.opacity(0.24) : MgyWatchColors.surfaceElevated)
                                .overlay(
                                    Capsule()
                                        .strokeBorder(
                                            isArmed ? MgyWatchColors.orange.opacity(0.85) : MgyWatchColors.orange.opacity(0.45),
                                            lineWidth: isArmed ? 1.2 : 0.9
                                        )
                                )
                        )
                    }
                    .buttonStyle(.plain)
                    .disabled(isSubmitting || (isLoading && !hasResolvedContext))

                    HStack(spacing: 6) {
                        Button {
                            guard !isSubmitting else { return }
                            if model.forcedScreenArg != nil { return }
                            relockTask?.cancel()
                            isSubmitting = true
                            Task {
                                let ok = await model.submitApproval(cascadeId: cascadeId, allow: false)
                                isSubmitting = false
                                if ok { dismiss() }
                            }
                        } label: {
                            Text(WatchL10n.tr("拒绝"))
                                .font(.system(size: 12, weight: .bold))
                                .foregroundStyle(MgyWatchColors.redLight)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                                .padding(.horizontal, 6)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 7.5)
                                .background(Capsule().fill(MgyWatchColors.surface))
                        }
                        .buttonStyle(.plain)
                        .disabled(isSubmitting || (isLoading && !hasResolvedContext))

                        Button {
                            if model.forcedScreenArg == nil {
                                model.openCascadeOnPhone(cascadeId: cascadeId)
                            }
                        } label: {
                            HStack(spacing: 3.5) {
                                Image(systemName: "iphone")
                                    .font(.system(size: 10.5, weight: .semibold))
                                Text(WatchL10n.tr("手机核验"))
                                    .font(.system(size: 11.5, weight: .bold))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.72)
                            }
                            .foregroundStyle(MgyWatchColors.indigoBright)
                            .padding(.horizontal, 6)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 7.5)
                            .background(
                                Capsule()
                                    .fill(MgyWatchColors.indigo.opacity(0.18))
                                    .overlay(Capsule().strokeBorder(MgyWatchColors.indigo.opacity(0.45), lineWidth: 0.8))
                            )
                        }
                        .buttonStyle(.plain)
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
        .onDisappear {
            relockTask?.cancel()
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

    private func handlePrimaryTap() {
        guard !isSubmitting else { return }
        if model.forcedScreenArg != nil { return }
        if !isArmed {
            WKInterfaceDevice.current().play(.directionUp)
            withAnimation(.easeInOut(duration: 0.18)) {
                isArmed = true
            }
            relockTask?.cancel()
            relockTask = Task {
                try? await Task.sleep(nanoseconds: 10_000_000_000)
                if !Task.isCancelled {
                    await MainActor.run {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            isArmed = false
                        }
                    }
                }
            }
        } else {
            relockTask?.cancel()
            isSubmitting = true
            Task {
                let ok = await model.submitApproval(cascadeId: cascadeId, allow: true)
                isSubmitting = false
                if ok { dismiss() }
            }
        }
    }
}
