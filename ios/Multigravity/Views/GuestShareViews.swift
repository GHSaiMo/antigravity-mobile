import SwiftUI
import UIKit

/// Refined Variant A single-row host share control bar (persistent permission display,
/// equal-sized Copy Link & Revoke buttons, live countdown, and 2h expiry One-Tap Renew).
public struct GuestShareControlBar: View {
    public let share: GuestShareState
    public let livePermissionMode: String
    public let effectiveGlobalPermissionMode: String
    public let isPermissionOverridden: Bool
    public let showSandboxLabels: Bool
    public let isTurnRunning: Bool
    public let isBusy: Bool
    public let onSelectCollaborate: () -> Void
    public let onSelectReadOnly: () -> Void
    public let onSelectPermissionMode: ((String) -> Void)?
    public let onCopyLink: () -> Void
    public let onRenew: () -> Void
    public let onRevoke: () -> Void

    @State private var copiedRecently: Bool = false

    public init(
        share: GuestShareState,
        livePermissionMode: String,
        effectiveGlobalPermissionMode: String = "strict",
        isPermissionOverridden: Bool = false,
        showSandboxLabels: Bool = true,
        isTurnRunning: Bool = false,
        isBusy: Bool = false,
        onSelectCollaborate: @escaping () -> Void,
        onSelectReadOnly: @escaping () -> Void,
        onSelectPermissionMode: ((String) -> Void)? = nil,
        onCopyLink: @escaping () -> Void,
        onRenew: @escaping () -> Void,
        onRevoke: @escaping () -> Void
    ) {
        self.share = share
        self.livePermissionMode = livePermissionMode
        self.effectiveGlobalPermissionMode = effectiveGlobalPermissionMode
        self.isPermissionOverridden = isPermissionOverridden
        self.showSandboxLabels = showSandboxLabels
        self.isTurnRunning = isTurnRunning
        self.isBusy = isBusy
        self.onSelectCollaborate = onSelectCollaborate
        self.onSelectReadOnly = onSelectReadOnly
        self.onSelectPermissionMode = onSelectPermissionMode
        self.onCopyLink = onCopyLink
        self.onRenew = onRenew
        self.onRevoke = onRevoke
    }

    private var effectivePerm: String {
        let p = livePermissionMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if p == "auto" || p == "smart_auto" { return "auto" }
        if p == "turbo" { return "turbo" }
        if p == "strict" || p == "default" || p == "sandbox" { return "strict" }
        return share.normalizedPermissionMode
    }

    public var body: some View {
        TimelineView(.periodic(from: .now, by: 1.0)) { context in
            let expired = share.isEffectivelyExpired(at: context.date)
            let isRO = share.isReadOnly
            let perm = effectivePerm
            let borderAccent: Color = {
                if expired { return Color.orange }
                if isRO { return Color.teal }
                if perm == "turbo" { return Color.red }
                if perm == "auto" { return Color.orange }
                return Color.indigo
            }()

            Group {
                if expired {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 6) {
                            expiredBadge(fixed: true)
                            Spacer(minLength: 4)
                            renewButton(fixed: true)
                            revokeButton(fixed: true)
                        }
                        HStack(spacing: 5) {
                            expiredBadge(fixed: false)
                            Spacer(minLength: 2)
                            renewButton(fixed: false)
                            revokeButton(fixed: false)
                        }
                        VStack(spacing: 6) {
                            HStack(spacing: 6) {
                                expiredBadge(fixed: false)
                                Spacer(minLength: 4)
                            }
                            HStack(spacing: 6) {
                                renewButton(fixed: false, fullWidth: true)
                                revokeButton(fixed: false, fullWidth: true)
                            }
                        }
                    }
                } else {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 6) {
                            modeSegmentedControl(isRO: isRO, perm: perm, fixed: true)
                            countdownLabel(at: context.date)
                            Spacer(minLength: 2)
                            copyLinkButton(fixed: true)
                            revokeButton(fixed: true)
                        }
                        HStack(spacing: 4) {
                            modeSegmentedControl(isRO: isRO, perm: perm, fixed: false)
                            countdownLabel(at: context.date)
                            Spacer(minLength: 2)
                            copyLinkButton(fixed: false)
                            revokeButton(fixed: false)
                        }
                        VStack(spacing: 6) {
                            HStack(spacing: 6) {
                                modeSegmentedControl(isRO: isRO, perm: perm, fixed: false)
                                Spacer(minLength: 4)
                                countdownLabel(at: context.date)
                            }
                            HStack(spacing: 6) {
                                copyLinkButton(fixed: false, fullWidth: true)
                                revokeButton(fixed: false, fullWidth: true)
                            }
                        }
                    }
                }
            }
            .padding(.horizontal, 9)
            .padding(.vertical, 6)
            .background(Color(.secondarySystemBackground).opacity(0.95), in: RoundedRectangle(cornerRadius: 13, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 13, style: .continuous)
                    .stroke(borderAccent.opacity(0.44), lineWidth: 0.8)
            )
        }
    }

    private func expiredBadge(fixed: Bool) -> some View {
        HStack(spacing: 5) {
            Image(systemName: "clock.badge.exclamationmark")
                .font(.system(size: 12, weight: .semibold))
            Text("已到期暂停")
                .font(.system(size: 12, weight: .semibold))
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .fixedSize(horizontal: fixed, vertical: false)
        }
        .foregroundStyle(Color.orange)
        .padding(.horizontal, 9)
        .frame(height: 30)
        .background(Color.orange.opacity(0.16), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .stroke(Color.orange.opacity(0.36), lineWidth: 0.6)
        )
    }

    private func renewButton(fixed: Bool, fullWidth: Bool = false) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onRenew()
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 11.5, weight: .bold))
                Text("一键延续 +2h")
                    .font(.system(size: 12.5, weight: .semibold))
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                    .fixedSize(horizontal: fixed, vertical: false)
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 10)
            .frame(maxWidth: fullWidth ? .infinity : nil)
            .frame(height: 30)
            .background(Color.indigo, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
        }
        .buttonStyle(.plain)
        .disabled(isBusy)
    }

    private func collaborateSegmentLabel(isRO: Bool, perm: String, fixed: Bool, showChevron: Bool) -> some View {
        HStack(spacing: 3.5) {
            Image(systemName: permIcon(perm))
                .font(.system(size: 10.5, weight: .semibold))
            Text(isRO ? permShortLabel(perm) : permCollabLabel(perm))
                .font(.system(size: 12, weight: isRO ? .medium : .semibold))
                .lineLimit(1)
                .minimumScaleFactor(0.76)
                .fixedSize(horizontal: fixed, vertical: false)
            if showChevron {
                Image(systemName: "chevron.down")
                    .font(.system(size: 8.5, weight: .bold))
                    .opacity(0.86)
            }
        }
        .foregroundStyle(isRO ? Color.secondary : .white)
        .padding(.horizontal, fixed ? 8 : 6.5)
        .frame(height: 26)
        .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .fill(isRO ? Color.clear : permActiveFill(perm))
        )
    }

    private func modeSegmentedControl(isRO: Bool, perm: String, fixed: Bool) -> some View {
        HStack(spacing: 2) {
            if !isRO, let onSelectPerm = onSelectPermissionMode {
                let curCompact = PermissionStateResponse.compactChipLabel(forMode: perm)
                let runningPermSuffix = isTurnRunning ? String(localized: " · 下轮生效") : ""
                let globalCompact = PermissionStateResponse.compactChipLabel(forMode: effectiveGlobalPermissionMode)
                Menu {
                    Section(String(localized: "当前对话审核模式 (\(curCompact))\(runningPermSuffix)")) {
                        Button {
                            onSelectPerm("inherit")
                        } label: {
                            Label(
                                String(localized: "跟随全局默认 (\(globalCompact))"),
                                systemImage: !isPermissionOverridden ? "checkmark" : "arrow.triangle.branch"
                            )
                        }
                        Button {
                            onSelectPerm("strict")
                        } label: {
                            Label(
                                PermissionStateResponse.localizedLabel(forMode: "strict", showSandbox: showSandboxLabels),
                                systemImage: (isPermissionOverridden && perm == "strict") ? "checkmark" : "lock.shield"
                            )
                        }
                        Button {
                            onSelectPerm("auto")
                        } label: {
                            Label(
                                PermissionStateResponse.localizedLabel(forMode: "auto", showSandbox: showSandboxLabels),
                                systemImage: (isPermissionOverridden && perm == "auto") ? "checkmark" : "sparkles"
                            )
                        }
                        Button {
                            onSelectPerm("turbo")
                        } label: {
                            Label(
                                PermissionStateResponse.localizedLabel(forMode: "turbo", showSandbox: showSandboxLabels),
                                systemImage: (isPermissionOverridden && perm == "turbo") ? "checkmark" : "bolt.shield"
                            )
                        }
                    }
                } label: {
                    collaborateSegmentLabel(isRO: false, perm: perm, fixed: fixed, showChevron: true)
                }
                .disabled(isBusy)
            } else {
                Button {
                    if isRO {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onSelectCollaborate()
                    }
                } label: {
                    collaborateSegmentLabel(isRO: isRO, perm: perm, fixed: fixed, showChevron: false)
                }
                .buttonStyle(.plain)
                .disabled(isBusy)
            }

            Button {
                if !isRO {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onSelectReadOnly()
                }
            } label: {
                HStack(spacing: 3) {
                    if isRO {
                        Image(systemName: "eye.fill")
                            .font(.system(size: 10.5, weight: .semibold))
                    }
                    Text(isRO ? "仅围观" : "围观")
                        .font(.system(size: 12, weight: isRO ? .semibold : .medium))
                        .lineLimit(1)
                        .minimumScaleFactor(0.76)
                        .fixedSize(horizontal: fixed, vertical: false)
                }
                .foregroundStyle(isRO ? .white : Color.secondary)
                .padding(.horizontal, fixed ? 8 : 6.5)
                .frame(height: 26)
                .background(
                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                        .fill(isRO ? Color.teal : Color.clear)
                )
            }
            .buttonStyle(.plain)
            .disabled(isBusy)
        }
        .padding(2)
        .background(Color.primary.opacity(0.07), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
    }

    private func countdownLabel(at date: Date) -> some View {
        Text(verbatim: share.formattedCountdown(at: date))
            .font(.system(size: 12, weight: .medium).monospacedDigit())
            .foregroundStyle(.secondary)
            .lineLimit(1)
            .fixedSize(horizontal: true, vertical: false)
            .environment(\.layoutDirection, .leftToRight)
    }

    private func copyLinkButton(fixed: Bool, fullWidth: Bool = false) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onCopyLink()
            copiedRecently = true
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                copiedRecently = false
            }
        } label: {
            Text(copiedRecently ? "✓ 已复制" : "复制链接")
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundStyle(copiedRecently ? Color.green : Color.indigo)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .fixedSize(horizontal: fixed, vertical: false)
                .padding(.horizontal, fixed ? 9.5 : 7.5)
                .frame(maxWidth: fullWidth ? .infinity : nil)
                .frame(height: 30)
                .background(
                    (copiedRecently ? Color.green : Color.indigo).opacity(0.20),
                    in: RoundedRectangle(cornerRadius: 9, style: .continuous)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke((copiedRecently ? Color.green : Color.indigo).opacity(0.45), lineWidth: 0.6)
                )
        }
        .buttonStyle(.plain)
    }

    private func revokeButton(fixed: Bool, fullWidth: Bool = false) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onRevoke()
        } label: {
            Text("撤销")
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundStyle(Color.red)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
                .fixedSize(horizontal: fixed, vertical: false)
                .padding(.horizontal, fixed ? 9.5 : 7.5)
                .frame(maxWidth: fullWidth ? .infinity : nil)
                .frame(height: 30)
                .background(Color.red.opacity(0.16), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke(Color.red.opacity(0.40), lineWidth: 0.6)
                )
        }
        .buttonStyle(.plain)
        .disabled(isBusy)
    }

    private func permIcon(_ perm: String) -> String {
        switch perm {
        case "auto": return "sparkles"
        case "turbo": return "bolt.shield.fill"
        default: return "lock.shield.fill"
        }
    }

    private func permShortLabel(_ perm: String) -> LocalizedStringKey {
        switch perm {
        case "auto": return "Auto"
        case "turbo": return "Turbo"
        default: return "审批"
        }
    }

    private func permCollabLabel(_ perm: String) -> LocalizedStringKey {
        switch perm {
        case "auto": return "Auto协作"
        case "turbo": return "Turbo协作"
        default: return "审批协作"
        }
    }

    private func permActiveFill(_ perm: String) -> Color {
        switch perm {
        case "auto": return Color.orange
        case "turbo": return Color.red
        default: return Color.indigo
        }
    }
}

/// Single-line start-anchor pill inserted right above the first shared user message.
public struct GuestShareStartDivider: View {
    public let share: GuestShareState
    public let livePermissionMode: String

    public init(share: GuestShareState, livePermissionMode: String) {
        self.share = share
        self.livePermissionMode = livePermissionMode
    }

    private var effectivePerm: String {
        let p = livePermissionMode.lowercased()
        if p == "auto" || p == "smart_auto" { return "auto" }
        if p == "turbo" { return "turbo" }
        return share.normalizedPermissionMode
    }

    private var tint: Color {
        if share.isExpired { return Color.secondary }
        if share.isReadOnly { return Color.teal }
        if effectivePerm == "turbo" { return Color.red }
        if effectivePerm == "auto" { return Color.orange }
        return Color.indigo
    }

    private var iconName: String {
        if share.isExpired { return "clock.badge.exclamationmark" }
        if share.isReadOnly { return "eye.fill" }
        if effectivePerm == "turbo" { return "bolt.shield.fill" }
        if effectivePerm == "auto" { return "sparkles" }
        return "link"
    }

    private var text: LocalizedStringKey {
        if share.isExpired { return "分享已到期暂停 · 访客已断开" }
        if share.isReadOnly { return "以下内容仅围观中 · 此前已隐藏" }
        if effectivePerm == "turbo" { return "以下内容 Turbo 协作中 · 此前已隐藏" }
        if effectivePerm == "auto" { return "以下内容 Auto 协作中 · 此前已隐藏" }
        return "以下内容公网分享中 · 此前已隐藏"
    }

    public var body: some View {
        HStack(spacing: 8) {
            Rectangle().fill(tint.opacity(0.32)).frame(minWidth: 10, maxHeight: 0.8)
            HStack(spacing: 5) {
                Image(systemName: iconName)
                    .font(.system(size: 10, weight: .semibold))
                Text(text)
                    .font(.system(size: 11, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.72)
            }
            .foregroundStyle(tint)
            .padding(.horizontal, 10)
            .padding(.vertical, 4)
            .background(tint.opacity(0.13), in: Capsule())
            .overlay(Capsule().stroke(tint.opacity(0.32), lineWidth: 0.6))
            .layoutPriority(1)
            Rectangle().fill(tint.opacity(0.32)).frame(minWidth: 10, maxHeight: 0.8)
        }
        .padding(.horizontal, 14)
        .padding(.top, 10)
        .padding(.bottom, 6)
    }
}

/// Secondary confirmation modal shown when host taps "从此处分享对话" (30m / 1h / 2h default / 6h + prior-context warning).
public struct GuestShareCreateModal: View {
    public let prompt: GuestShareCreatePrompt
    public let isSubmitting: Bool
    public let onCancel: () -> Void
    public let onConfirm: (Int) -> Void

    @State private var selectedTTLSeconds: Int = 7200

    public init(
        prompt: GuestShareCreatePrompt,
        isSubmitting: Bool = false,
        onCancel: @escaping () -> Void,
        onConfirm: @escaping (Int) -> Void
    ) {
        self.prompt = prompt
        self.isSubmitting = isSubmitting
        self.onCancel = onCancel
        self.onConfirm = onConfirm
    }

    public var body: some View {
        ZStack {
            Color.black.opacity(0.58)
                .ignoresSafeArea()
                .onTapGesture { if !isSubmitting { onCancel() } }

            VStack(alignment: .leading, spacing: 16) {
                HStack(spacing: 11) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .fill(Color.indigo.opacity(0.20))
                            .frame(width: 40, height: 40)
                        Image(systemName: "link.badge.plus")
                            .font(.system(size: 18, weight: .semibold))
                            .foregroundStyle(Color.indigo)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text("从此处分享对话")
                            .font(.system(size: 17, weight: .bold))
                            .fixedSize(horizontal: false, vertical: true)
                        if prompt.fromTurnNumber > 0 {
                            Text(String(localized: "仅对外展示第 \(prompt.fromTurnNumber) 轮及后续内容", locale: AppUILanguage.westernDigitLocale))
                                .font(.system(size: 12.5))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        } else {
                            Text("仅对外展示所选消息及后续内容")
                                .font(.system(size: 12.5))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }

                VStack(alignment: .leading, spacing: 8) {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 8) {
                            Text("授权有效时长")
                                .font(.system(size: 13, weight: .semibold))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                            Spacer(minLength: 6)
                            Text("到期自动暂停 · 可一键延续")
                                .font(.system(size: 11.5))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        VStack(alignment: .leading, spacing: 2) {
                            Text("授权有效时长")
                                .font(.system(size: 13, weight: .semibold))
                            Text("到期自动暂停 · 可一键延续")
                                .font(.system(size: 11.5))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    VStack(spacing: 8) {
                        HStack(spacing: 8) {
                            durationButton("30 分钟", seconds: 1800)
                            durationButton("1 小时", seconds: 3600)
                        }
                        HStack(spacing: 8) {
                            durationButton("2 小时 · 默认", seconds: 7200)
                            durationButton("6 小时", seconds: 21600)
                        }
                    }
                }

                VStack(alignment: .leading, spacing: 11) {
                    HStack(alignment: .top, spacing: 9) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 14))
                            .foregroundStyle(Color.orange)
                            .padding(.top, 1)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("AI 仍会记得本会话前文")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(Color.orange)
                            Text("前面的消息不会展示给访客，但模型上下文仍包含历史对话。若前文涉及密码、密钥或敏感隐私，建议新建对话后再分享。")
                                .font(.system(size: 12))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }

                    Divider()

                    HStack(alignment: .top, spacing: 9) {
                        Image(systemName: "lock.shield.fill")
                            .font(.system(size: 14))
                            .foregroundStyle(Color.indigo)
                            .padding(.top, 1)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("默认进入「请求审批」模式")
                                .font(.system(size: 13, weight: .semibold))
                            Text("本会话工具与终端操作均强制弹到你的 App 确认；分享期间可随时点击顶部「审批协作」调整权限，或切「仅围观」「撤销」。")
                                .font(.system(size: 12))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
                .padding(12)
                .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 13, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                        .stroke(Color.orange.opacity(0.28), lineWidth: 0.7)
                )

                HStack(spacing: 10) {
                    Button {
                        onCancel()
                    } label: {
                        Text("取消")
                            .font(.system(size: 15, weight: .medium))
                            .lineLimit(2)
                            .minimumScaleFactor(0.76)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .frame(height: 44)
                            .background(Color.primary.opacity(0.09), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isSubmitting)

                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onConfirm(selectedTTLSeconds)
                    } label: {
                        HStack(spacing: 6) {
                            if isSubmitting {
                                ProgressView().tint(.white).scaleEffect(0.8)
                            }
                            Text("创建并复制链接")
                                .font(.system(size: 15, weight: .semibold))
                                .lineLimit(2)
                                .minimumScaleFactor(0.76)
                                .multilineTextAlignment(.center)
                        }
                        .foregroundStyle(.white)
                        .padding(.horizontal, 8)
                        .frame(maxWidth: .infinity)
                        .frame(height: 44)
                        .background(Color.indigo, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isSubmitting)
                }
            }
            .padding(18)
            .frame(maxWidth: 356)
            .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 22, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 22, style: .continuous)
                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
            )
            .shadow(color: .black.opacity(0.45), radius: 28, y: 12)
            .padding(.horizontal, 20)
        }
    }

    private func durationButton(_ label: LocalizedStringKey, seconds: Int) -> some View {
        let selected = selectedTTLSeconds == seconds
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            selectedTTLSeconds = seconds
        } label: {
            Text(label)
                .font(.system(size: 12.5, weight: selected ? .semibold : .medium))
                .foregroundStyle(selected ? .white : .primary)
                .lineLimit(1)
                .minimumScaleFactor(0.62)
                .allowsTightening(true)
                .padding(.horizontal, 4)
                .frame(maxWidth: .infinity)
                .frame(height: 36)
                .background(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(selected ? Color.indigo : Color.primary.opacity(0.07))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(selected ? Color.indigo.opacity(0.7) : Color.primary.opacity(0.08), lineWidth: 0.7)
                )
        }
        .buttonStyle(.plain)
    }
}

/// Mandatory risk confirmation modal when elevating permission to Auto/Turbo while sharing,
/// or re-enabling collaborate mode while conversation permission is elevated (B3).
public struct GuestShareRiskConfirmModal: View {
    public let prompt: GuestShareElevatedRiskPrompt
    public let onCancelOrStrict: () -> Void
    public let onConfirmElevated: () -> Void

    public init(
        prompt: GuestShareElevatedRiskPrompt,
        onCancelOrStrict: @escaping () -> Void,
        onConfirmElevated: @escaping () -> Void
    ) {
        self.prompt = prompt
        self.onCancelOrStrict = onCancelOrStrict
        self.onConfirmElevated = onConfirmElevated
    }

    private var isTurbo: Bool { prompt.targetMode == "turbo" }
    private var accent: Color { isTurbo ? Color.red : Color.orange }

    public var body: some View {
        ZStack {
            Color.black.opacity(0.60)
                .ignoresSafeArea()
                .onTapGesture { onCancelOrStrict() }

            VStack(alignment: .leading, spacing: 15) {
                HStack(spacing: 11) {
                    ZStack {
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .fill(accent.opacity(0.18))
                            .frame(width: 40, height: 40)
                        Image(systemName: isTurbo ? "bolt.shield.fill" : "exclamationmark.shield.fill")
                            .font(.system(size: 19, weight: .semibold))
                            .foregroundStyle(accent)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(isTurbo ? "高危警告 · 分享中开启「Turbo」？" : "公网分享中 · 切为「智能自动」？")
                            .font(.system(size: 16.5, weight: .bold))
                            .fixedSize(horizontal: false, vertical: true)
                        Text(prompt.isReenablingCollaborate ? "恢复协作前的高权限二次确认" : "外链权限提权二次风险确认")
                            .font(.system(size: 12))
                            .foregroundStyle(accent)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }

                Text(
                    isTurbo
                        ? "当前对话正对外链访客开放！开启「Turbo 无沙箱」后，AI 可不经任何审批直接执行终端命令并访问工作区外本机文件，存在宿主机越权风险。"
                        : "当前会话正对外链访客开放。切换为「智能自动 (Auto)」后，AI 将在工作区沙箱内自主读写文件与运行常规命令，不再逐条弹到你的 App 审批。"
                )
                .font(.system(size: 13))
                .foregroundStyle(.primary.opacity(0.88))
                .fixedSize(horizontal: false, vertical: true)

                VStack(alignment: .leading, spacing: 9) {
                    riskRow(
                        icon: "person.2.fill",
                        color: Color.orange,
                        title: "请确认完全信任外链持有人",
                        detail: "仅在确认链接未外泄给陌生人时放宽权限"
                    )
                    riskRow(
                        icon: "eye.fill",
                        color: Color.teal,
                        title: "建议你本人在旁守护对话进展",
                        detail: "随时可点顶部「围观」禁言或「撤销」立即断链"
                    )
                    riskRow(
                        icon: "bolt.shield.fill",
                        color: Color.red,
                        title: "Turbo 无沙箱同样强制二次确认",
                        detail: "如需改回权限，随时点击顶部协作模式标签即可调整"
                    )
                }
                .padding(12)
                .background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 13, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                        .stroke(accent.opacity(0.32), lineWidth: 0.7)
                )

                HStack(spacing: 10) {
                    Button {
                        onCancelOrStrict()
                    } label: {
                        Text(prompt.isReenablingCollaborate ? "切回请求审批" : "保持请求审批")
                            .font(.system(size: 14.5, weight: .semibold))
                            .lineLimit(2)
                            .minimumScaleFactor(0.74)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .frame(height: 44)
                            .background(Color.primary.opacity(0.10), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .buttonStyle(.plain)

                    Button {
                        UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                        onConfirmElevated()
                    } label: {
                        Text(isTurbo ? "知晓风险，开 Turbo" : "信任对方，切 Auto")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(.white)
                            .lineLimit(2)
                            .minimumScaleFactor(0.74)
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity)
                            .frame(height: 44)
                            .background(accent, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(18)
            .frame(maxWidth: 356)
            .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 22, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 22, style: .continuous)
                    .stroke(accent.opacity(0.35), lineWidth: 0.8)
            )
            .shadow(color: .black.opacity(0.50), radius: 28, y: 12)
            .padding(.horizontal, 20)
        }
    }

    private func riskRow(icon: String, color: Color, title: LocalizedStringKey, detail: LocalizedStringKey) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundStyle(color)
                .frame(width: 16)
                .padding(.top, 2)
            VStack(alignment: .leading, spacing: 1.5) {
                Text(title)
                    .font(.system(size: 12.5, weight: .semibold))
                Text(detail)
                    .font(.system(size: 11.5))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}
