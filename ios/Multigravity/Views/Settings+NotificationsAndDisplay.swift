import ActivityKit
import AVFoundation
import SwiftUI
import UIKit
import UserNotifications

// MARK: - 提醒内容二级页

struct NotificationAlertsSettingsView: View {
    @State private var pushManager = PushNotificationManager.shared
    @State private var settings = AppSettings.shared
    @State private var pushChannelsStore = ExternalPushChannelsStore.shared
    @State private var aiAssist = AIAssistManager.shared

    private static let presetDesktopIdleSeconds: [Int] = [30, 60, 120, 300, 600]

    private var stallThresholdMinutes: Int {
        let m = pushManager.alertPreferences.stallMinutes
        return m > 0 ? m : 8
    }

    private var effectiveDesktopIdleSeconds: Int {
        let s = pushManager.alertPreferences.desktopIdleSeconds
        return s > 0 ? s : 60
    }

    private var desktopIdleOptions: [Int] {
        let current = effectiveDesktopIdleSeconds
        if Self.presetDesktopIdleSeconds.contains(current) {
            return Self.presetDesktopIdleSeconds
        }
        return (Self.presetDesktopIdleSeconds + [current]).sorted()
    }

    private var isDesktopMuteHostUnsupported: Bool {
        !settings.isDemoMode && !pushManager.alertPreferences.desktopPresenceSupported
    }

    private var supportsApprovalDelayPicker: Bool {
        settings.isDemoMode || pushManager.alertPreferences.supportsDesktopApprovalDelay
    }

    private func quietHoursDateBinding(
        get rawClock: @escaping () -> String,
        fallbackHour: Int,
        fallbackMinute: Int,
        onCommit: @escaping (String) -> Void
    ) -> Binding<Date> {
        Binding(
            get: {
                let parts = rawClock().split(separator: ":")
                let h = (parts.count == 2 ? Int(parts[0]) : nil) ?? fallbackHour
                let m = (parts.count == 2 ? Int(parts[1]) : nil) ?? fallbackMinute
                var comps = Calendar.current.dateComponents([.year, .month, .day], from: Date())
                comps.hour = min(max(h, 0), 23)
                comps.minute = min(max(m, 0), 59)
                return Calendar.current.date(from: comps) ?? Date()
            },
            set: { newDate in
                let comps = Calendar.current.dateComponents([.hour, .minute], from: newDate)
                let h = min(max(comps.hour ?? fallbackHour, 0), 23)
                let m = min(max(comps.minute ?? fallbackMinute, 0), 59)
                let formatted = String(format: "%02d:%02d", locale: Locale(identifier: "en_US_POSIX"), h, m)
                onCommit(formatted)
            }
        )
    }

    private var currentApprovalStrategySummary: String {
        if !pushManager.alertPreferences.desktopActiveMuteApprovals {
            return String(localized: "立即提醒")
        }
        let delay = pushManager.alertPreferences.desktopApprovalDelaySeconds
        if delay <= 0 {
            return String(localized: "始终静默")
        }
        return Self.approvalDelaySummaryLabel(for: delay)
    }

    fileprivate static func approvalDelaySummaryLabel(for seconds: Int) -> String {
        switch seconds {
        case 15: return String(localized: "15 秒后补推")
        case 30: return String(localized: "30 秒后补推")
        case 60: return String(localized: "1 分钟后补推")
        case 120: return String(localized: "2 分钟后补推")
        case 300: return String(localized: "5 分钟后补推")
        default:
            if seconds >= 60 && seconds % 60 == 0 {
                let mins = seconds / 60
                return String(localized: "\(mins) 分钟后补推", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(seconds) 秒后补推", locale: AppUILanguage.westernDigitLocale)
        }
    }

    private var showsTaskApprovalToggle: Bool {
        settings.isDemoMode || pushManager.alertPreferences.supportsTaskApproval
    }

    private var showsSplitTaskErrorToggle: Bool {
        settings.isDemoMode || pushManager.alertPreferences.supportsTaskError
    }

    private var taskSectionFooterText: String {
        let prefs = pushManager.alertPreferences
        if showsTaskApprovalToggle && !prefs.taskApproval {
            return String(localized: "已关闭审批与提问提醒，Agent 等待授权或提问时不会推送通知，请留意会话进度避免长时间挂起。")
        }
        if prefs.desktopActiveMute && prefs.desktopActiveMuteApprovals {
            if supportsApprovalDelayPicker && prefs.desktopApprovalDelaySeconds > 0 {
                let summary = Self.approvalDelaySummaryLabel(for: prefs.desktopApprovalDelaySeconds)
                return String(localized: "已开启在席待审批延时补推（\(summary)），Antigravity 在前台时暂缓，超时未批或离席自动补推。")
            }
            return String(localized: "已开启「待审批也一起静默」，人在电脑前时审批与提问也会暂停推送，锁屏或离席后自动恢复。")
        }
        if showsTaskApprovalToggle && showsSplitTaskErrorToggle {
            return String(localized: "可按需关闭「任务完成」，仅在需要审批、提问或任务失败时接收推送。")
        }
        return String(localized: "审批请求与 Agent 提问在推送开启时始终提醒，确保离席不漏批。")
    }

    private func desktopIdleLabel(for seconds: Int) -> String {
        switch seconds {
        case 30: return String(localized: "30 秒")
        case 60: return String(localized: "1 分钟")
        case 120: return String(localized: "2 分钟")
        case 300: return String(localized: "5 分钟")
        case 600: return String(localized: "10 分钟")
        default:
            if seconds >= 60 && seconds % 60 == 0 {
                let mins = seconds / 60
                return String(localized: "\(mins) 分钟", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(seconds) 秒", locale: AppUILanguage.westernDigitLocale)
        }
    }

    var body: some View {
        Form {
            Section(
                header: Text("任务与会话提醒"),
                footer: Text(taskSectionFooterText)
            ) {
                if showsTaskApprovalToggle {
                    alertToggleRow(
                        title: String(localized: "审批与提问"),
                        subtitle: String(localized: "命令审批、方案确认或 Agent 提问时提醒"),
                        key: "task_approval",
                        isOn: pushManager.alertPreferences.taskApproval
                    )
                }
                if showsSplitTaskErrorToggle {
                    alertToggleRow(
                        title: String(localized: "任务完成"),
                        subtitle: String(localized: "任务正常执行完毕时提醒"),
                        key: "task_completion",
                        isOn: pushManager.alertPreferences.taskCompletion
                    )
                    alertToggleRow(
                        title: String(localized: "任务失败与异常"),
                        subtitle: String(localized: "任务执行失败或异常终止时提醒"),
                        key: "task_error",
                        isOn: pushManager.alertPreferences.taskError
                    )
                } else {
                    alertToggleRow(
                        title: String(localized: "任务完成与失败"),
                        subtitle: String(localized: "任务执行完毕或异常终止时提醒"),
                        key: "task_completion",
                        isOn: pushManager.alertPreferences.taskCompletion
                    )
                }
                alertToggleRow(
                    title: String(localized: "长任务疑似卡死"),
                    subtitle: String(localized: "连续 \(stallThresholdMinutes) 分钟无新输出或步骤推进时提醒", locale: AppUILanguage.westernDigitLocale),
                    key: "task_stall",
                    isOn: pushManager.alertPreferences.taskStall
                )
                if pushManager.alertPreferences.isCacheMissLive {
                    alertToggleRow(
                        title: String(localized: "缓存连续未命中"),
                        subtitle: String(localized: "长任务连续 3 步大上下文未命中缓存时提醒"),
                        key: "cache_miss",
                        isOn: pushManager.alertPreferences.cacheMiss
                    )
                }
                NavigationLink {
                    AutoCompactSettingsView()
                } label: {
                    VStack(alignment: .leading, spacing: 3) {
                        ViewThatFits(in: .horizontal) {
                            HStack(spacing: 8) {
                                Text(String(localized: "上下文压缩建议"))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                Spacer(minLength: 8)
                                Text(aiAssist.prefs.autoCompactSummaryText)
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                            }
                            VStack(alignment: .leading, spacing: 2) {
                                Text(String(localized: "上下文压缩建议"))
                                    .fixedSize(horizontal: false, vertical: true)
                                Text(aiAssist.prefs.autoCompactSummaryText)
                                    .font(.subheadline)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                            }
                        }
                        Text(String(localized: "上下文达阈值或闲置冷却时提醒，点击配置模式与阈值"))
                            .font(.caption)
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.vertical, 1)
                }
                .disabled(settings.isDemoMode)
            }

            Section(
                header: Text("额度与配额提醒"),
                footer: Text(
                    pushManager.alertPreferencesSyncError
                        ?? (settings.isDemoMode
                            ? String(localized: "演示模式下仅预览开关状态，配对网关后实时生效。")
                            : String(localized: "开关实时同步至本机网关并跨设备生效。"))
                )
            ) {
                alertToggleRow(
                    title: String(localized: "低额度预警"),
                    subtitle: String(localized: "任一额度池降至 20% 或 5% 以下时提醒"),
                    key: "quota_low",
                    isOn: pushManager.alertPreferences.quotaLow
                )
                alertToggleRow(
                    title: String(localized: "额度提前重置提醒"),
                    subtitle: String(localized: "检测到官方非周期提前回满额度时提醒"),
                    key: "quota_bonus_reset",
                    isOn: pushManager.alertPreferences.quotaBonusReset
                )
                alertToggleRow(
                    title: String(localized: "异常骤降与静默扣额"),
                    subtitle: String(localized: "短时骤降或无活跃会话却发生扣额时提醒"),
                    key: "quota_anomaly",
                    isOn: pushManager.alertPreferences.quotaAnomaly
                )
            }

            if settings.isDemoMode || pushManager.alertPreferences.supportsDesktopActiveMute {
                Section(
                    header: Text(String(localized: "电脑在席静音")),
                    footer: Text(
                        pushManager.alertPreferencesSyncError
                            ?? (isDesktopMuteHostUnsupported
                                ? String(localized: "当前宿主机不支持桌面活跃检测（如无头 Linux 服务器），开启后将自动保持正常推送。")
                                : (supportsApprovalDelayPicker
                                    ? String(localized: "电脑未锁屏且有键鼠操作时自动静默；待审批仅在 Antigravity 位于前台时暂缓，超时未批、切离窗口或锁屏将立即补推。")
                                    : String(localized: "电脑未锁屏且最近有键鼠操作时自动静默；锁屏或离开超时后自动恢复。")))
                    )
                ) {
                    alertToggleRow(
                        title: String(localized: "电脑活跃时静默手机推送"),
                        subtitle: String(localized: "人在电脑前时暂停手机推送"),
                        key: "desktop_active_mute",
                        isOn: pushManager.alertPreferences.desktopActiveMute
                    )
                    .disabled(isDesktopMuteHostUnsupported && !pushManager.alertPreferences.desktopActiveMute)

                    if pushManager.alertPreferences.desktopActiveMute {
                        Picker(
                            String(localized: "离开判定时长"),
                            selection: Binding(
                                get: { effectiveDesktopIdleSeconds },
                                set: { newValue in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task {
                                        await pushManager.updateAlertPreference(key: "desktop_idle_seconds", intValue: newValue)
                                    }
                                }
                            )
                        ) {
                            ForEach(desktopIdleOptions, id: \.self) { seconds in
                                Text(desktopIdleLabel(for: seconds)).tag(seconds)
                            }
                        }

                        if supportsApprovalDelayPicker {
                            NavigationLink {
                                DesktopApprovalStrategySettingsView()
                            } label: {
                                HStack(spacing: 10) {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(String(localized: "在席待审批"))
                                        Text(String(localized: "仅 Antigravity 在前台时暂缓，切离或锁屏立即提醒"))
                                            .font(.caption)
                                            .foregroundColor(.secondary)
                                    }
                                    Spacer(minLength: 8)
                                    Text(currentApprovalStrategySummary)
                                        .font(.subheadline)
                                        .foregroundColor(.secondary)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                            }
                        } else {
                            alertToggleRow(
                                title: String(localized: "待审批也一起静默"),
                                subtitle: String(localized: "开启后全部静默；关闭则仍会推送待审批提醒"),
                                key: "desktop_active_mute_approvals",
                                isOn: pushManager.alertPreferences.desktopActiveMuteApprovals
                            )
                        }
                    }
                }
            }

            if settings.isDemoMode || pushManager.alertPreferences.supportsQuietHours {
                Section(
                    header: Text(String(localized: "夜间免打扰")),
                    footer: Text(String(localized: "支持跨午夜时段（如 23:00 至 08:00）；自动按当前设备时区生效，审批消除等静默控制消息不受影响。"))
                ) {
                    Toggle(isOn: Binding(
                        get: { pushManager.alertPreferences.quietHoursEnabled },
                        set: { newVal in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await pushManager.updateQuietHours(enabled: newVal) }
                        }
                    )) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(String(localized: "夜间免打扰时段"))
                            Text(String(localized: "指定时段内静音推送（同时覆盖 App 与外部推送渠道）"))
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }

                    if pushManager.alertPreferences.quietHoursEnabled {
                        DatePicker(
                            String(localized: "开始时间"),
                            selection: quietHoursDateBinding(
                                get: { pushManager.alertPreferences.quietHoursStart },
                                fallbackHour: 23,
                                fallbackMinute: 0,
                                onCommit: { formatted in
                                    Task { await pushManager.updateQuietHours(start: formatted) }
                                }
                            ),
                            displayedComponents: .hourAndMinute
                        )

                        DatePicker(
                            String(localized: "结束时间"),
                            selection: quietHoursDateBinding(
                                get: { pushManager.alertPreferences.quietHoursEnd },
                                fallbackHour: 8,
                                fallbackMinute: 0,
                                onCommit: { formatted in
                                    Task { await pushManager.updateQuietHours(end: formatted) }
                                }
                            ),
                            displayedComponents: .hourAndMinute
                        )

                        Picker(
                            String(localized: "免打扰期间放行"),
                            selection: Binding(
                                get: { pushManager.alertPreferences.quietHoursAllow },
                                set: { newVal in
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await pushManager.updateQuietHours(allow: newVal) }
                                }
                            )
                        ) {
                            Text(String(localized: "仅放行高危审批")).tag("high_risk_only")
                            Text(String(localized: "放行所有待审批")).tag("approvals")
                            Text(String(localized: "全部静默")).tag("none")
                        }
                    }
                }
            }

            Section(
                header: Text("外部推送"),
                footer: Text("配置保存在本机网关，支持与 APNs / FCM 并行送达；未配置时完全不影响既有推送。")
            ) {
                NavigationLink {
                    ExternalPushChannelsView()
                } label: {
                    HStack(spacing: 10) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("外部推送渠道")
                            Text(
                                ExternalPushChannelType.isSimplifiedChineseLocale
                                    ? String(localized: "Bark、飞书、钉钉与 Webhook")
                                    : String(localized: "Telegram、Discord、Slack 与 Webhook")
                            )
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                        Spacer(minLength: 8)
                        if !pushChannelsStore.entrySummary.isEmpty {
                            Text(pushChannelsStore.entrySummary)
                                .font(.caption.weight(.medium))
                                .foregroundColor(pushChannelsStore.isSupported ? .indigo : .orange)
                                .lineLimit(1)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background((pushChannelsStore.isSupported ? Color.indigo : Color.orange).opacity(0.12))
                                .clipShape(Capsule())
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                }
            }
        }
        .navigationTitle("提醒内容")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            async let prefsRefresh: Void = pushManager.fetchAlertPreferences()
            async let channelsRefresh: Void = pushChannelsStore.refreshIfNeeded()
            async let aiAssistRefresh: Void = aiAssist.fetchStatus()
            _ = await (prefsRefresh, channelsRefresh, aiAssistRefresh)
        }
    }

    private func alertToggleRow(title: String, subtitle: String, key: String, isOn: Bool) -> some View {
        Toggle(isOn: Binding(
            get: { isOn },
            set: { newValue in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                Task {
                    await pushManager.updateAlertPreference(key: key, value: newValue)
                }
            }
        )) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(subtitle)
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
        }
    }
}

struct DesktopApprovalStrategySettingsView: View {
    @State private var pushManager = PushNotificationManager.shared

    private struct StrategyOption: Identifiable {
        let id: String
        let muteApprovals: Bool
        let delaySeconds: Int?
        let title: String
        let subtitle: String
        let isRecommended: Bool
    }

    private static let presetDelaySeconds: [Int] = [15, 30, 60, 120, 300]

    private var options: [StrategyOption] {
        var list: [StrategyOption] = [
            StrategyOption(
                id: "immediate",
                muteApprovals: false,
                delaySeconds: nil,
                title: String(localized: "立即提醒"),
                subtitle: String(localized: "在电脑前也照常实时推送审批与提问，零延迟"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_15",
                muteApprovals: true,
                delaySeconds: 15,
                title: String(localized: "15 秒后补推"),
                subtitle: String(localized: "适合盯着屏幕快速确认，15 秒未点即通知手机"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_30",
                muteApprovals: true,
                delaySeconds: 30,
                title: String(localized: "30 秒后补推"),
                subtitle: String(localized: "足够读完命令并点击允许，漏看半分钟内兜底提醒"),
                isRecommended: true
            ),
            StrategyOption(
                id: "delay_60",
                muteApprovals: true,
                delaySeconds: 60,
                title: String(localized: "1 分钟后补推"),
                subtitle: String(localized: "适合细看代码改动或审阅长命令后再审批"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_120",
                muteApprovals: true,
                delaySeconds: 120,
                title: String(localized: "2 分钟后补推"),
                subtitle: String(localized: "允许短暂切去查资料，减少短时中断"),
                isRecommended: false
            ),
            StrategyOption(
                id: "delay_300",
                muteApprovals: true,
                delaySeconds: 300,
                title: String(localized: "5 分钟后补推"),
                subtitle: String(localized: "深度专注模式，仅在长时间未处理时兜底提醒"),
                isRecommended: false
            ),
        ]
        let curDelay = pushManager.alertPreferences.desktopApprovalDelaySeconds
        if pushManager.alertPreferences.desktopActiveMuteApprovals,
           curDelay > 0,
           !Self.presetDelaySeconds.contains(curDelay) {
            list.append(
                StrategyOption(
                    id: "delay_custom_\(curDelay)",
                    muteApprovals: true,
                    delaySeconds: curDelay,
                    title: NotificationAlertsSettingsView.approvalDelaySummaryLabel(for: curDelay),
                    subtitle: String(localized: "来自宿主机自定义配置的延时补推间隔"),
                    isRecommended: false
                )
            )
        }
        list.append(
            StrategyOption(
                id: "always_mute",
                muteApprovals: true,
                delaySeconds: 0,
                title: String(localized: "始终静默（不补推）"),
                subtitle: String(localized: "在席期间不补推审批，仅锁屏或离席后恢复提醒"),
                isRecommended: false
            )
        )
        return list
    }

    private func isSelected(_ opt: StrategyOption) -> Bool {
        if !opt.muteApprovals {
            return !pushManager.alertPreferences.desktopActiveMuteApprovals
        }
        guard pushManager.alertPreferences.desktopActiveMuteApprovals,
              let targetDelay = opt.delaySeconds else {
            return false
        }
        return pushManager.alertPreferences.desktopApprovalDelaySeconds == targetDelay
    }

    var body: some View {
        Form {
            Section(
                header: Text(String(localized: "延时补推间隔")),
                footer: Text(
                    pushManager.alertPreferencesSyncError
                        ?? String(localized: "仅在 Antigravity 位于桌面最前台时暂缓推送；若在电脑端完成审批则静默取消，若切离窗口、锁屏或离开电脑则立即补推，绝不漏批。")
                )
            ) {
                ForEach(options) { opt in
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task {
                            await pushManager.updateDesktopApprovalStrategy(
                                muteApprovals: opt.muteApprovals,
                                delaySeconds: opt.delaySeconds
                            )
                        }
                    } label: {
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 3) {
                                HStack(spacing: 6) {
                                    Text(opt.title)
                                        .foregroundColor(.primary)
                                    if opt.isRecommended {
                                        Text(String(localized: "推荐"))
                                            .font(.caption2.weight(.medium))
                                            .foregroundColor(.indigo)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color.indigo.opacity(0.12))
                                            .clipShape(Capsule())
                                    }
                                }
                                Text(opt.subtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                            Spacer(minLength: 8)
                            if isSelected(opt) {
                                Image(systemName: "checkmark")
                                    .font(.body.weight(.semibold))
                                    .foregroundColor(.indigo)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "在席待审批"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

private extension LiveActivitySummaryVisibility {
    var displayName: String {
        switch self {
        case .always:
            return String(localized: "全部显示")
        case .lockScreenHidden:
            return String(localized: "锁屏隐藏")
        case .never:
            return String(localized: "全部隐藏")
        }
    }

    var footerDescription: String {
        switch self {
        case .always:
            return String(localized: "锁屏实时活动与灵动岛均显示会话标题、命令与操作进度（默认）。仅在本机生效，切换后立即刷新。")
        case .lockScreenHidden:
            return String(localized: "锁屏卡片仅展示通用状态与步数并收起审批按钮，隐藏会话标题与详情；使用手机时长按顶部灵动岛仍可查看完整进展。仅在本机生效。")
        case .never:
            return String(localized: "锁屏实时活动与灵动岛均仅展示通用状态与步数，隐藏会话标题、命令与摘要，待审批操作需进入 App 确认。仅在本机生效。")
        }
    }
}

// MARK: - 灵动岛与实时活动二级页

/// Shared System Settings redirect row for Push Notifications and Live Activities.
/// Keeps a single horizontal line when both title and CTA fit untruncated (e.g. CJK / wide widths),
/// and automatically falls back to a clean two-line stack in longer locales (e.g. EN / DE / FR).
struct SystemSettingsRedirectRow: View {
    let title: LocalizedStringKey
    let actionLabel: LocalizedStringKey

    init(
        title: LocalizedStringKey,
        actionLabel: LocalizedStringKey = "前往系统设置开启"
    ) {
        self.title = title
        self.actionLabel = actionLabel
    }

    var body: some View {
        Button {
            if let url = URL(string: UIApplication.openSettingsURLString) {
                UIApplication.shared.open(url)
            }
        } label: {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) {
                    Text(title)
                        .foregroundColor(.primary)
                        .fixedSize(horizontal: true, vertical: false)
                    Spacer(minLength: 8)
                    Text(actionLabel)
                        .font(.subheadline)
                        .foregroundColor(.indigo)
                        .fixedSize(horizontal: true, vertical: false)
                }

                VStack(alignment: .leading, spacing: 3) {
                    Text(title)
                        .foregroundColor(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                    Text(actionLabel)
                        .font(.subheadline)
                        .foregroundColor(.indigo)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .contentShape(Rectangle())
        }
    }
}

struct LiveActivitySettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var pushManager = PushNotificationManager.shared

    var body: some View {
        let isSystemDisabled = PushPermissionSyncPolicy.shouldShowLiveActivitySystemSettingsPrompt(
            isDemoMode: settings.isDemoMode,
            systemEnabled: pushManager.liveActivityAuthorizationEnabled
        )

        Form {
            Section(
                footer: Text("在灵动岛和锁屏上显示任务进展及后台命令。")
            ) {
                if isSystemDisabled {
                    SystemSettingsRedirectRow(title: "灵动岛与实时活动")
                } else {
                    Toggle(isOn: $settings.enableLiveActivities) {
                        Text("灵动岛与实时活动")
                            .lineLimit(1)
                            .minimumScaleFactor(0.84)
                    }
                    .onChange(of: settings.enableLiveActivities) { _, enabled in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if enabled {
                            pushManager.syncAllTokensIfPaired(force: true)
                        } else {
                            ActivityManager.shared.endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
                            pushManager.syncPreferencesWithGateway()
                        }
                    }
                }
            }

            if !isSystemDisabled && settings.enableLiveActivities {
                Section(
                    footer: Text(settings.liveActivitySummaryVisibility.footerDescription)
                ) {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack(spacing: 6) {
                            Text("标题与摘要显示")
                            Spacer()
                            if settings.liveActivitySummaryVisibility == .always {
                                Text("默认")
                                    .font(.caption2.weight(.medium))
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.indigo.opacity(0.12))
                                    .clipShape(Capsule())
                            }
                        }

                        Picker("标题与摘要显示", selection: $settings.liveActivitySummaryVisibility) {
                            ForEach(LiveActivitySummaryVisibility.allCases) { mode in
                                Text(mode.displayName).tag(mode)
                            }
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        .onChange(of: settings.liveActivitySummaryVisibility) { _, _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                        }
                    }
                    .padding(.vertical, 2)
                }

                Section(
                    header: Text("快捷操作按钮"),
                    footer: Text("关闭后，锁屏实时活动与灵动岛将不显示对应按钮也无法快捷操作，轻点卡片直接进入会话。")
                ) {
                    Toggle(isOn: $settings.liveActivityShowStopButton) {
                        Text("显示停止按钮")
                    }
                    .onChange(of: settings.liveActivityShowStopButton) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                    }

                    Toggle(isOn: $settings.liveActivityShowApprovalButtons) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("显示审批按钮")
                            if settings.liveActivitySummaryVisibility == .never {
                                Text("当前已隐藏全部摘要，待审批将统一进入 App 确认。")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            } else if settings.liveActivitySummaryVisibility == .lockScreenHidden {
                                Text("当前已隐藏锁屏摘要，审批按钮仅在灵动岛展开态显示。")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                        }
                    }
                    .onChange(of: settings.liveActivityShowApprovalButtons) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        ActivityManager.shared.refreshActiveActivitiesForDisplayPreference()
                    }
                }
            }
        }
        .navigationTitle(String(localized: "灵动岛与实时活动"))
        .navigationBarTitleDisplayMode(.inline)
        .task {
            ActivityManager.shared.reconcileActiveActivities()
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
            ActivityManager.shared.reconcileActiveActivities()
        }
    }
}

// MARK: - 通知提示音二级页

struct NotificationSoundSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var pushManager = PushNotificationManager.shared

    var body: some View {
        Form {
            Section(
                header: Text("任务完成"),
                footer: Text("AI 完成全部步骤时播放。点击任意选项可立即试听并自动同步至网关。")
            ) {
                ForEach(NotificationSoundOption.completeOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationCompleteSound == option.id
                    ) {
                        selectCompleteSound(option.id)
                    }
                }
            }

            Section(
                header: Text("需要确认"),
                footer: Text("命令审批、文件权限或计划待确认时播放，建议使用辨识度较高的提醒音。")
            ) {
                ForEach(NotificationSoundOption.actionOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationActionSound == option.id
                    ) {
                        selectActionSound(option.id)
                    }
                }
            }

            Section(
                header: Text("失败与异常"),
                footer: Text("任务执行失败、长时间卡顿或服务离线异常时播放。")
            ) {
                ForEach(NotificationSoundOption.errorOptions) { option in
                    soundRow(
                        option: option,
                        isSelected: settings.notificationErrorSound == option.id
                    ) {
                        selectErrorSound(option.id)
                    }
                }
            }

            if settings.notificationCompleteSound != "glass"
                || settings.notificationActionSound != "alarm"
                || settings.notificationErrorSound != "suspense" {
                Section {
                    Button {
                        settings.notificationActionSound = "alarm"
                        settings.notificationErrorSound = "suspense"
                        selectCompleteSound("glass")
                    } label: {
                        HStack {
                            Spacer()
                            Text("恢复默认提示音")
                                .foregroundColor(.indigo)
                            Spacer()
                        }
                    }
                }
            }
        }
        .navigationTitle("通知提示音")
        .navigationBarTitleDisplayMode(.inline)
    }

    @ViewBuilder
    private func soundRow(
        option: NotificationSoundOption,
        isSelected: Bool,
        onTap: @escaping () -> Void
    ) -> some View {
        Button(action: onTap) {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(option.displayName)
                        .font(.system(size: 15))
                        .foregroundColor(.primary)
                    Text(option.subtitle)
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                }

                Spacer()

                if option.id != "silence" {
                    Image(systemName: isSelected ? "speaker.wave.2.fill" : "speaker.wave.2")
                        .font(.system(size: 13))
                        .foregroundColor(isSelected ? .indigo : .secondary.opacity(0.65))
                }

                Image(systemName: "checkmark")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.indigo)
                    .opacity(isSelected ? 1 : 0)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func selectCompleteSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationCompleteSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }

    private func selectActionSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationActionSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }

    private func selectErrorSound(_ soundId: String) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.notificationErrorSound = soundId
        pushManager.previewNotificationSound(soundId)
        pushManager.syncPreferencesWithGateway()
    }
}

// MARK: - 界面显示二级页

@ViewBuilder
private func settingsDisplayToggle(
    title: LocalizedStringKey,
    subtitle: LocalizedStringKey,
    isOn: Binding<Bool>
) -> some View {
    Toggle(isOn: Binding(
        get: { isOn.wrappedValue },
        set: { newValue in
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            isOn.wrappedValue = newValue
        }
    )) {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
            Text(subtitle)
                .font(.caption)
                .foregroundColor(.secondary)
        }
    }
}

struct FilesAndStorageSettingsView: View {
    @State private var settings = AppSettings.shared
    @Binding var maxPreviewMB: Int
    @Binding var maxDownloadMB: Int
    @Binding var maxUploadMB: Int
    @Binding var localCacheBytes: Int64?

    private static let uploadPresetMBs = [64, 200, 500, 1024, 2048]

    var body: some View {
        Form {
            if settings.isPaired && !settings.isDemoMode {
                Section(
                    header: Text("文件传输限额"),
                    footer: Text("与桌面端和网页端共享同一套限额。超过在线预览上限的文件将提示直接下载；E2EE 中继链路单文件硬上限 64 MB，局域网直连可按需放宽。")
                ) {
                    Picker("在线预览上限", selection: $maxPreviewMB) {
                        Text("20 MB").tag(20)
                        Text("50 MB").tag(50)
                        Text("100 MB (仅局域网)").tag(100)
                        Text("200 MB (仅局域网)").tag(200)
                        Text("500 MB (仅局域网)").tag(500)
                    }
                    .onChange(of: maxPreviewMB) { _, newValue in
                        guard let gwUrl = settings.gatewayURL else { return }
                        Task {
                            if let updated = try? await APIClient.shared.updateFileTransferLimits(maxPreviewMB: newValue, baseURL: gwUrl) {
                                await MainActor.run {
                                    maxPreviewMB = updated.maxPreviewMB
                                    maxDownloadMB = updated.maxDownloadMB
                                    maxUploadMB = updated.maxUploadMB
                                }
                            }
                        }
                    }

                    Picker("单文件下载上限", selection: $maxDownloadMB) {
                        Text("64 MB (Relay 上限)").tag(64)
                        Text("200 MB (仅局域网)").tag(200)
                        Text("500 MB (仅局域网)").tag(500)
                        Text("1 GB (仅局域网)").tag(1024)
                        Text("2 GB (仅局域网)").tag(2048)
                        Text("不限制 (仅局域网)").tag(0)
                    }
                    .onChange(of: maxDownloadMB) { _, newValue in
                        guard let gwUrl = settings.gatewayURL else { return }
                        Task {
                            if let updated = try? await APIClient.shared.updateFileTransferLimits(maxDownloadMB: newValue, baseURL: gwUrl) {
                                await MainActor.run {
                                    maxPreviewMB = updated.maxPreviewMB
                                    maxDownloadMB = updated.maxDownloadMB
                                    maxUploadMB = updated.maxUploadMB
                                }
                            }
                        }
                    }

                    Picker("单文件上传上限", selection: $maxUploadMB) {
                        if !Self.uploadPresetMBs.contains(maxUploadMB) {
                            Text(verbatim: "\(maxUploadMB) MB").tag(maxUploadMB)
                        }
                        Text("64 MB (Relay 上限)").tag(64)
                        Text("200 MB (仅局域网)").tag(200)
                        Text("500 MB (仅局域网)").tag(500)
                        Text("1 GB (仅局域网)").tag(1024)
                        Text("2 GB (仅局域网)").tag(2048)
                    }
                    .onChange(of: maxUploadMB) { _, newValue in
                        ShareExtensionHandoff.saveConfiguredMaxUploadMB(newValue)
                        guard let gwUrl = settings.gatewayURL else { return }
                        Task {
                            if let updated = try? await APIClient.shared.updateFileTransferLimits(maxUploadMB: newValue, baseURL: gwUrl) {
                                await MainActor.run {
                                    maxPreviewMB = updated.maxPreviewMB
                                    maxDownloadMB = updated.maxDownloadMB
                                    maxUploadMB = updated.maxUploadMB
                                }
                            }
                        }
                    }
                }
            }

            Section(
                header: Text("本地滚动缓存"),
                footer: Text("历史对话与发送/查看过的图片、视频将按设定天数与上限自动时间滚动清理，无需重复请求网关。")
            ) {
                Picker(String(localized: "缓存保留时长"), selection: $settings.cacheRetentionDays) {
                    Text(String(localized: "1 天")).tag(1)
                    Text(String(localized: "2 天（默认）")).tag(2)
                    Text(String(localized: "3 天")).tag(3)
                    Text(String(localized: "7 天")).tag(7)
                    Text(String(localized: "14 天")).tag(14)
                    Text(String(localized: "30 天")).tag(30)
                }

                Picker(String(localized: "媒体缓存上限"), selection: $settings.mediaCacheMaxMB) {
                    Text("300 MB").tag(300)
                    Text("512 MB").tag(512)
                    Text(String(localized: "1 GB（默认）")).tag(1024)
                    Text("2 GB").tag(2048)
                }

                HStack {
                    Text(String(localized: "当前本地缓存"))
                    Spacer()
                    if let bytes = localCacheBytes {
                        Text(AppUILanguage.formatByteCount(bytes))
                            .foregroundColor(.secondary)
                            .monospacedDigit()
                    } else {
                        ProgressView()
                            .controlSize(.small)
                    }
                }
            }
        }
        .navigationTitle("文件与存储")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            let bytes = await Task.detached(priority: .utility) {
                CacheManager.shared.totalLocalCacheBytes()
            }.value
            localCacheBytes = bytes
        }
    }
}

// MARK: - 首页界面二级页

struct HomeListSettingsView: View {
    @State private var settings = AppSettings.shared

    var body: some View {
        Form {
            Section("标题与配额") {
                settingsDisplayToggle(
                    title: "主机名大标题",
                    subtitle: "开启后，首页顶部大标题将直接显示当前主机名称；关闭则显示 Multigravity。",
                    isOn: $settings.showActiveHostAsHomeTitle
                )
                settingsDisplayToggle(
                    title: "配额匀速刻度针",
                    subtitle: "在首页与配额条上显示时间均速基准刻度针",
                    isOn: $settings.weeklyPaceCursorEnabled
                )
            }

            Section(
                header: Text("列表展示"),
                footer: Text("在首页点击左下角滑块按钮，也可快速开关标题、配额刻度与列表展示选项，或查看「已归档」。")
            ) {
                VStack(alignment: .leading, spacing: 4) {
                    Picker(String(localized: "列表分组"), selection: $settings.conversationGroupBy) {
                        ForEach(AppSettings.ConversationGroupBy.allCases) { mode in
                            Label(mode.displayName, systemImage: mode.iconName)
                                .tag(mode)
                        }
                    }
                    Text(String(localized: "选择「项目 / Repo / 环境 / 状态」时自动启用折叠分组、顶部工具胶囊与左侧快速定位抽屉"))
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.vertical, 2)

                settingsDisplayToggle(
                    title: "状态筛选",
                    subtitle: "在首页顶部显示全部、运行中、待处理、异常与已完成快捷筛选胶囊",
                    isOn: $settings.showHomeStatusFilterBar
                )
                settingsDisplayToggle(
                    title: "分支标签",
                    subtitle: "在首页会话卡片上显示当前所属分支（如 main）",
                    isOn: $settings.showConversationBranchBadge
                )
                settingsDisplayToggle(
                    title: "项目聚合",
                    subtitle: "开启后轻点卡片左下角项目图标可一键聚合筛选该项目的所有会话；关闭可避免打开对话时误触",
                    isOn: $settings.cardIconWorkspaceFilterEnabled
                )
            }

            Section(
                header: Text("快捷新建会话"),
                footer: Text("「默认新建目标」同时用于首页底栏中置「新对话」按钮（轻点直达，长按滑选其他工作区）以及可选的悬浮快捷新建按钮。")
            ) {
                NavigationLink {
                    QuickNewChatTargetSettingsView()
                } label: {
                    HStack(spacing: 8) {
                        Text("默认新建目标")
                            .lineLimit(1)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        Text(settings.quickNewChatTargetSummary(from: ProjectCacheManager.shared.loadProjects()))
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }

                settingsDisplayToggle(
                    title: "悬浮快捷新建按钮",
                    subtitle: "单手直达新建，支持自由拖动调整位置并吸边记住",
                    isOn: $settings.showFloatingQuickNewChatButton
                )
            }

            Section(
                header: Text(String(localized: "归档会话")),
                footer: Text(String(localized: "即使你在「首页底栏」中移除了左侧功能开关，仍可随时在此打开已归档会话。"))
            ) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    NotificationCenter.default.post(name: .openArchivedConversationsFromSettings, object: nil)
                } label: {
                    HStack(spacing: 10) {
                        Image(systemName: "archivebox")
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "查看已归档会话"))
                            .foregroundStyle(.primary)
                        Spacer()
                        Image(systemName: "chevron.right")
                            .flipsForRightToLeftLayoutDirection(true)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(.tertiary)
                    }
                }
            }
        }
        .navigationTitle("首页界面")
        .navigationBarTitleDisplayMode(.inline)
    }
}

struct QuickNewChatTargetSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var projects: [ProjectItem] = ProjectCacheManager.shared.loadProjects()
    @State private var isLoading: Bool = false

    private var workspaceProjects: [ProjectItem] {
        projects.filter { !$0.isPureChat && !$0.isCloud && !$0.archived }
    }

    private var resolvedWorkspaceID: String? {
        settings.selectedQuickNewChatWorkspace(from: projects)?.id
    }

    var body: some View {
        Form {
            Section(
                header: Text("快捷新建方式"),
                footer: Text("未手动指定工作区时，默认跟随你最近一次新建会话所用的工作区或独立对话；首次使用自动回退至首个可用工作区。")
            ) {
                modeRow(
                    mode: .lastUsed,
                    title: "记住上次使用的工作区",
                    subtitle: "自动跟随你最近一次新建会话所用的工作区或独立对话",
                    icon: "clock.arrow.circlepath",
                    color: .blue
                )
                modeRow(
                    mode: .pureChat,
                    title: "独立对话",
                    subtitle: "跳过工作区，直接发起无项目关联的独立对话",
                    icon: "bubble.left.and.bubble.right.fill",
                    color: .indigo
                )
                modeRow(
                    mode: .picker,
                    title: "每次弹出工作区列表",
                    subtitle: "轻点时直接打开完整工作区选择页",
                    icon: "square.grid.2x2",
                    color: .secondary
                )
            }

            Section(
                header: HStack {
                    Text("指定默认工作区")
                    Spacer()
                    if isLoading {
                        ProgressView()
                            .controlSize(.small)
                    }
                },
                footer: Text("轻点任意工作区即锁定为默认目标；之后在首页轻点底栏「新对话」（或悬浮「+」）会直接进入该工作区新开会话。")
            ) {
                if workspaceProjects.isEmpty {
                    Text(isLoading ? String(localized: "正在拉取工作区列表...") : String(localized: "暂未获取到工作区，可先返回首页刷新后再试"))
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                } else {
                    ForEach(workspaceProjects) { project in
                        let isSelected = settings.quickNewChatTargetMode == .workspace && resolvedWorkspaceID == project.id
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            settings.selectQuickNewChatDefaultWorkspace(project)
                        } label: {
                            HStack(spacing: 10) {
                                Image(systemName: "folder.fill")
                                    .font(.system(size: 15, weight: .semibold))
                                    .foregroundStyle(isSelected ? Color.indigo : Color.secondary)
                                    .frame(width: 22)

                                VStack(alignment: .leading, spacing: 2) {
                                    Text(project.displayName)
                                        .font(.body)
                                        .foregroundStyle(.primary)
                                        .lineLimit(1)
                                    if !project.path.isEmpty {
                                        Text(project.path)
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                            .lineLimit(1)
                                            .truncationMode(.head)
                                            .environment(\.layoutDirection, .leftToRight)
                                    }
                                }

                                Spacer(minLength: 8)

                                if isSelected {
                                    Image(systemName: "checkmark")
                                        .font(.system(size: 13, weight: .bold))
                                        .foregroundStyle(Color.indigo)
                                }
                            }
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
        .navigationTitle("默认新建目标")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Task { await refreshProjects() }
                } label: {
                    Image(systemName: "arrow.clockwise")
                }
                .disabled(isLoading)
            }
        }
        .task {
            await refreshProjects()
        }
    }

    private func modeRow(
        mode: AppSettings.QuickNewChatTargetMode,
        title: String,
        subtitle: String,
        icon: String,
        color: Color
    ) -> some View {
        let isSelected = settings.quickNewChatTargetMode == mode
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            settings.quickNewChatTargetMode = mode
        } label: {
            HStack(spacing: 10) {
                Image(systemName: icon)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(isSelected ? color : .secondary)
                    .frame(width: 22)

                VStack(alignment: .leading, spacing: 2) {
                    Text(String(localized: String.LocalizationValue(title)))
                        .font(.body)
                        .foregroundStyle(.primary)
                    Text(String(localized: String.LocalizationValue(subtitle)))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer(minLength: 8)

                if isSelected {
                    Image(systemName: "checkmark")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundStyle(Color.indigo)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @MainActor
    private func refreshProjects() async {
        guard let url = settings.gatewayURL, !isLoading else { return }
        isLoading = true
        defer { isLoading = false }
        let fetched = await ProjectCacheManager.shared.fetchAndCacheProjects(baseURL: url, force: true)
        if !fetched.isEmpty {
            projects = fetched
        }
    }
}

// MARK: - 对话界面二级页

struct ChatInterfaceSettingsView: View {
    @Environment(\.colorScheme) private var colorScheme
    @State private var settings = AppSettings.shared

    private var taskAssistFooter: String {
        switch settings.taskAssistMode {
        case .topBar:
            return String(localized: "将运行中任务与子代理状态融入顶栏右上角概览徽标，正文零遮挡，点击展开概览浮层。")
        case .floatingPill:
            return String(localized: "在聊天正文右上角悬浮显示运行状态胶囊，点击展开概览浮层，释放底部阅读空间。")
        case .bottomBar:
            return String(localized: "在输入框上方完整展示运行中的任务与子代理卡片，方便随时查看与终止。")
        }
    }

    var body: some View {
        Form {
            Section(
                header: Text("任务辅助"),
                footer: Text(taskAssistFooter)
            ) {
                Picker("任务辅助", selection: $settings.taskAssistMode) {
                    Text("顶栏徽标").tag(TaskAssistMode.topBar)
                    Text("悬浮胶囊").tag(TaskAssistMode.floatingPill)
                    Text("底部任务栏").tag(TaskAssistMode.bottomBar)
                }
                .pickerStyle(.segmented)
                .onChange(of: settings.taskAssistMode) { _, _ in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
            }

            Section("消息与顶栏") {
                HStack(spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("消息气泡配色")
                        Text("切换自己发出消息的气泡背景色（深浅模式自动适配）")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer(minLength: 8)
                    Menu {
                        Picker("消息气泡配色", selection: $settings.userBubbleStyle) {
                            ForEach(UserBubbleStyle.allCases) { style in
                                Label {
                                    Text(style.displayName)
                                } icon: {
                                    Image(uiImage: style.menuSwatchImage(for: colorScheme))
                                        .renderingMode(.original)
                                }
                                .tag(style)
                            }
                        }
                    } label: {
                        HStack(spacing: 6) {
                            UserBubbleSwatchBadge(style: settings.userBubbleStyle)
                            Text(settings.userBubbleStyle.displayName)
                                .font(.subheadline.weight(.medium))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(.secondary)
                        }
                        .padding(.vertical, 4)
                        .contentShape(Rectangle())
                    }
                    .accessibilityIdentifier("mgy.userBubbleStyleMenu")
                    .onChange(of: settings.userBubbleStyle) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                }
                .padding(.vertical, 2)

                settingsDisplayToggle(
                    title: "工具执行详情",
                    subtitle: "展开检索与命令步骤；关闭后收起为单行摘要",
                    isOn: $settings.showToolExecutionDetails
                )
                settingsDisplayToggle(
                    title: "常驻上下文胶囊",
                    subtitle: "顶栏始终显示占用比例；关闭后仅在 ≥ 70% 或预警时显示",
                    isOn: $settings.showAlwaysContextMeter
                )
                settingsDisplayToggle(
                    title: "新建对话启动台",
                    subtitle: "展示快捷指令与常用模板；关闭后切回空白态并自动拉起键盘",
                    isOn: $settings.newChatLaunchpadEnabled
                )
            }

            Section("模型余量") {
                settingsDisplayToggle(
                    title: "模型选择器余量",
                    subtitle: "长按模型胶囊上滑时，在各模型右侧显示剩余百分比（低于 20% 标红）",
                    isOn: $settings.modelPickerQuotaEnabled
                )

                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 8) {
                        Text("余量窗口")
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                        Spacer(minLength: 8)
                        Picker("余量窗口", selection: $settings.modelPickerQuotaWeekly) {
                            Text("5h").tag(false)
                            Text("每周").tag(true)
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                        .fixedSize(horizontal: true, vertical: false)
                        .frame(minWidth: 140)
                    }

                    VStack(alignment: .leading, spacing: 8) {
                        Text("余量窗口")
                            .lineLimit(1)
                        Picker("余量窗口", selection: $settings.modelPickerQuotaWeekly) {
                            Text("5h").tag(false)
                            Text("每周").tag(true)
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                    }
                }
                .onChange(of: settings.modelPickerQuotaWeekly) { _, _ in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
                .disabled(!settings.modelPickerQuotaEnabled)
                .opacity(settings.modelPickerQuotaEnabled ? 1.0 : 0.48)
            }
        }
        .navigationTitle("对话界面")
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: - 字号缩放实时预览二级页（9 档 5% 离散刻度滑块）

struct FontSizeSettingsView: View {
    @Environment(\.layoutDirection) private var layoutDirection
    @State private var settings = AppSettings.shared

    private var steps: [AppSettings.FontSizeScale] {
        AppSettings.FontSizeScale.allCases
    }

    private var baselineIndex: Int {
        AppSettings.FontSizeScale.standard.stepIndex
    }

    private func formatRoundedTenth(_ value: CGFloat) -> String {
        let rounded = (Double(value) * 10.0).rounded() / 10.0
        return String(format: "%.1f", locale: Locale(identifier: "en_US_POSIX"), rounded)
    }

    private var previewUserMessage: ChatMessage {
        ChatMessage(
            id: "font-preview-user",
            sender: .user,
            content: String(localized: "拖滑块或点刻度，实时预览不同字号在气泡里的换行与阅读观感。")
        )
    }

    private var previewAgentMessage: ChatMessage {
        let lead = String(localized: "当前字号兼顾单行字数与阅读呼吸感，正文与代码块按比例同步微调。")
        let bullet1 = String(localized: "- **平滑过渡**：在 `100%` 与 `115%` 之间细腻调节，避免一步放大后换行过密。")
        let bullet2 = String(localized: "- **代码联动**：等宽字号按比例缩放，查看日志与 Diff 时仍保持紧凑清晰。")
        let snippet = """
        ```swift
        let bodySize = 15.0 * bodyScale
        let codeSize = 12.0 * codeScale
        ```
        """
        return ChatMessage(
            id: "font-preview-agent",
            sender: .agent,
            content: "\(lead)\n\n\(bullet1)\n\(bullet2)\n\n\(snippet)"
        )
    }

    private func selectStep(_ index: Int) {
        let target = AppSettings.FontSizeScale.from(stepIndex: index)
        guard target != settings.fontSizeScale else { return }
        settings.fontSizeScale = target
        UISelectionFeedbackGenerator().selectionChanged()
    }

    var body: some View {
        let scale = settings.fontSizeScale
        let selectedIdx = scale.stepIndex
        let bodyPt = formatRoundedTenth(15.0 * scale.bodyScale)
        let codePt = formatRoundedTenth(12.0 * scale.codeScale)
        let bodyLabel = String(localized: "正文")
        let codeLabel = String(localized: "代码")

        GeometryReader { geo in
            let agentMarkdownWidth = max(geo.size.width - 88, 200)
            VStack(spacing: 0) {
                ScrollView {
                    VStack(spacing: 12) {
                        Text("实时预览 · 当前设备气泡行宽")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .padding(.top, 12)

                        MessageBubbleView(message: previewUserMessage)
                        MessageBubbleView(message: previewAgentMessage)
                    }
                    .padding(.bottom, 20)
                    .environment(\.markdownAvailableWidth, agentMarkdownWidth)
                    .environment(\.inlineSelectionEnabled, false)
                    .allowsHitTesting(false)
                }
                .background(Color(uiColor: .systemBackground))

                Divider()

                VStack(spacing: 12) {
                    ViewThatFits(in: .horizontal) {
                        HStack(alignment: .center, spacing: 8) {
                            HStack(alignment: .firstTextBaseline, spacing: 6) {
                                Text("\(scale.percent)%")
                                    .font(.title3.weight(.bold).monospacedDigit())
                                    .foregroundStyle(.primary)
                                    .fixedSize(horizontal: true, vertical: false)
                                Text("\(bodyLabel) \(bodyPt)pt · \(codeLabel) \(codePt)pt")
                                    .font(.caption.monospacedDigit())
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                            }
                            Spacer(minLength: 8)
                            if scale != .standard {
                                Button {
                                    settings.fontSizeScale = .standard
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                } label: {
                                    Text("恢复默认")
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(.indigo)
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 5)
                                        .background(Color.indigo.opacity(0.12), in: Capsule())
                                }
                                .buttonStyle(.plain)
                            }
                        }

                        VStack(alignment: .leading, spacing: 4) {
                            HStack(alignment: .center, spacing: 8) {
                                Text("\(scale.percent)%")
                                    .font(.title3.weight(.bold).monospacedDigit())
                                    .foregroundStyle(.primary)
                                    .fixedSize(horizontal: true, vertical: false)
                                Spacer(minLength: 8)
                                if scale != .standard {
                                    Button {
                                        settings.fontSizeScale = .standard
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    } label: {
                                        Text("恢复默认")
                                            .font(.caption.weight(.semibold))
                                            .foregroundStyle(.indigo)
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.82)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 5)
                                            .background(Color.indigo.opacity(0.12), in: Capsule())
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                            Text("\(bodyLabel) \(bodyPt)pt · \(codeLabel) \(codePt)pt")
                                .font(.caption.monospacedDigit())
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.80)
                        }
                    }

                    HStack(spacing: 10) {
                        Button {
                            selectStep(selectedIdx - 1)
                        } label: {
                            Text("A")
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundStyle(selectedIdx > 0 ? Color.secondary : Color.secondary.opacity(0.35))
                                .frame(width: 26, height: 32)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .disabled(selectedIdx <= 0)
                        .accessibilityLabel(Text("缩小字号"))

                        SteppedFontSizeSlider(
                            stepCount: steps.count,
                            selectedIndex: selectedIdx,
                            baselineIndex: baselineIndex,
                            onSelectIndex: { selectStep($0) }
                        )
                        .accessibilityLabel(Text("字号缩放"))
                        .accessibilityValue(Text("\(scale.percent)%"))
                        .accessibilityAdjustableAction { direction in
                            switch direction {
                            case .increment: selectStep(selectedIdx + 1)
                            case .decrement: selectStep(selectedIdx - 1)
                            @unknown default: break
                            }
                        }

                        Button {
                            selectStep(selectedIdx + 1)
                        } label: {
                            Text("A")
                                .font(.system(size: 21, weight: .medium))
                                .foregroundStyle(selectedIdx < steps.count - 1 ? Color.primary : Color.secondary.opacity(0.35))
                                .frame(width: 26, height: 32)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .disabled(selectedIdx >= steps.count - 1)
                        .accessibilityLabel(Text("放大字号"))
                    }

                    GeometryReader { labelGeo in
                        let thumbInset: CGFloat = 13
                        let usable = max(1, labelGeo.size.width - thumbInset * 2)
                        let maxStep = CGFloat(max(1, steps.count - 1))
                        let anchors: [(Int, String)] = [
                            (0, "90%"),
                            (baselineIndex, String(localized: "标准")),
                            (5, "115%"),
                            (steps.count - 1, "130%")
                        ]
                        ZStack(alignment: .topLeading) {
                            ForEach(anchors, id: \.0) { idx, label in
                                // SwiftUI automatically mirrors .position(x:) in RTL layoutDirection,
                                // so logical fraction [0..1] aligns 90% under small A and 130% under large A.
                                let frac = CGFloat(idx) / maxStep
                                let x = thumbInset + usable * frac
                                Text(label)
                                    .font(.system(size: 11, weight: idx == baselineIndex ? .semibold : .regular).monospacedDigit())
                                    .foregroundStyle(idx == baselineIndex ? Color.indigo : Color.secondary)
                                    .lineLimit(1)
                                    .fixedSize()
                                    .position(x: x, y: 7)
                                    .onTapGesture {
                                        selectStep(idx)
                                    }
                            }
                        }
                    }
                    .frame(height: 16)
                    .padding(.horizontal, 36)
                }
                .padding(.horizontal, 20)
                .padding(.top, 16)
                .padding(.bottom, 18)
                .background(
                    Color(uiColor: .secondarySystemGroupedBackground)
                        .ignoresSafeArea(edges: .bottom)
                )
            }
        }
        .navigationTitle("字号缩放")
        .navigationBarTitleDisplayMode(.inline)
    }
}

private struct SteppedFontSizeSlider: View {
    @Environment(\.layoutDirection) private var layoutDirection
    let stepCount: Int
    let selectedIndex: Int
    let baselineIndex: Int
    let onSelectIndex: (Int) -> Void

    var body: some View {
        GeometryReader { geo in
            let thumbSize: CGFloat = 26
            let horizontalInset = thumbSize / 2
            let trackWidth = max(1, geo.size.width - thumbSize)
            let maxStep = max(1, stepCount - 1)
            let fraction = CGFloat(selectedIndex) / CGFloat(maxStep)
            // SwiftUI mirrors visual layout (ZStack(.leading), .padding(.leading), .position(x:))
            // automatically in RTL, while DragGesture.value.location.x stays in physical LTR space.
            let thumbX = horizontalInset + trackWidth * fraction
            let activeWidth = max(4, trackWidth * fraction)

            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color(uiColor: .tertiarySystemFill))
                    .frame(height: 4)
                    .padding(.horizontal, horizontalInset)

                Capsule()
                    .fill(Color.indigo)
                    .frame(width: activeWidth, height: 4)
                    .padding(.leading, horizontalInset)

                ForEach(0..<stepCount, id: \.self) { idx in
                    let idxFrac = CGFloat(idx) / CGFloat(maxStep)
                    let x = horizontalInset + trackWidth * idxFrac
                    let isBaseline = (idx == baselineIndex)
                    let isPassed = (idx <= selectedIndex)
                    Capsule()
                        .fill(
                            isBaseline
                                ? Color.indigo.opacity(0.88)
                                : (isPassed ? Color.indigo.opacity(0.55) : Color.secondary.opacity(0.35))
                        )
                        .frame(width: isBaseline ? 2.5 : 1.5, height: isBaseline ? 14 : 9)
                        .position(x: x, y: geo.size.height / 2)
                }

                Circle()
                    .fill(Color.white)
                    .frame(width: thumbSize, height: thumbSize)
                    .shadow(color: Color.black.opacity(0.22), radius: 3.5, x: 0, y: 1.5)
                    .overlay(
                        Circle()
                            .stroke(Color.black.opacity(0.08), lineWidth: 0.5)
                    )
                    .position(x: thumbX, y: geo.size.height / 2)
            }
            .contentShape(Rectangle())
            .gesture(
                DragGesture(minimumDistance: 0)
                    .onChanged { value in
                        let logicalX = (layoutDirection == .rightToLeft)
                            ? (geo.size.width - value.location.x)
                            : value.location.x
                        let clampedX = min(max(logicalX - horizontalInset, 0), trackWidth)
                        let ratio = clampedX / trackWidth
                        let snapped = Int((ratio * CGFloat(maxStep)).rounded())
                        onSelectIndex(max(0, min(maxStep, snapped)))
                    }
            )
        }
        .frame(height: 36)
    }
}

// MARK: - 输入与交互二级页

struct InputInteractionSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var isSyncingQueueMerge = false
    @State private var isSyncingDeliveryStrategy = false
    @State private var gatewaySupportsDeliveryStrategy: Bool? = nil
    @State private var deliveryStrategyNotice: String? = nil
    @State private var deliveryStrategyNoticeIsWarning: Bool = false
    @State private var voiceSettingsSupported: Bool? = nil
    @State private var isSyncingVoiceName = false
    @State private var voiceNotice: String? = nil
    @State private var voiceNoticeIsError = false

    private var messageDeliveryStrategyBinding: Binding<String> {
        Binding(
            get: { settings.messageDeliveryStrategy },
            set: { newValue in
                let normalized = (newValue == "immediate") ? "immediate" : "queue"
                let previous = settings.messageDeliveryStrategy
                guard normalized != previous else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                deliveryStrategyNotice = nil
                withAnimation(.easeInOut(duration: 0.2)) {
                    settings.messageDeliveryStrategy = normalized
                }
                guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
                isSyncingDeliveryStrategy = true
                Task {
                    defer {
                        Task { @MainActor in isSyncingDeliveryStrategy = false }
                    }
                    do {
                        let confirmed = try await APIClient.shared.setMessageDeliveryStrategy(normalized, baseURL: gwUrl)
                        await MainActor.run {
                            gatewaySupportsDeliveryStrategy = confirmed.supportsDeliveryStrategy
                            withAnimation(.easeInOut(duration: 0.2)) {
                                deliveryStrategyNotice = nil
                                settings.messageDeliveryStrategy = confirmed.deliveryStrategy
                                settings.managedQueueMergeEnabled = confirmed.enabled
                            }
                        }
                    } catch {
                        let isUnsupported: Bool = {
                            if case let APIError.serverError(code, msg) = error,
                               code == 501 || msg == "deliveryStrategy_unsupported" {
                                return true
                            }
                            return gatewaySupportsDeliveryStrategy == false
                        }()
                        await MainActor.run {
                            UINotificationFeedbackGenerator().notificationOccurred(.warning)
                            if isUnsupported {
                                gatewaySupportsDeliveryStrategy = false
                            }
                            withAnimation(.easeInOut(duration: 0.2)) {
                                settings.messageDeliveryStrategy = previous
                                deliveryStrategyNoticeIsWarning = isUnsupported
                                deliveryStrategyNotice = isUnsupported
                                    ? String(localized: "当前电脑网关版本较旧，不支持切换「运行中发送消息」，请先运行 mgy update 升级网关。")
                                    : String(localized: "同步失败，请检查网关连接")
                            }
                        }
                    }
                }
            }
        )
    }

    private var voiceDictationModeSubtitle: String {
        switch settings.voiceDictationMode {
        case .off:
            return String(localized: "默认关闭，不额外占用输入栏空间；仍可通过快捷指令直接开启听写。")
        case .holdBar:
            return String(localized: "在输入框左侧显示语音/键盘切换键，按住长条零延迟说话并记住上次状态。")
        case .alwaysMic:
            return String(localized: "输入框仅用于打字；右侧常驻麦克风支持轻点锁定、按住即发、上滑锁定、左滑删除。")
        }
    }

    private var voiceModeBinding: Binding<Bool> {
        Binding(
            get: { settings.enableVoiceMode },
            set: { enabled in
                settings.enableVoiceMode = enabled
                if !enabled && VoiceCallManager.shared.isInCall {
                    VoiceCallManager.shared.endCall()
                }
            }
        )
    }

    private var managedQueueMergeBinding: Binding<Bool> {
        Binding(
            get: { settings.managedQueueMergeEnabled },
            set: { newValue in
                let previous = settings.managedQueueMergeEnabled
                guard newValue != previous else { return }
                settings.managedQueueMergeEnabled = newValue
                guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
                isSyncingQueueMerge = true
                Task {
                    defer {
                        Task { @MainActor in isSyncingQueueMerge = false }
                    }
                    do {
                        let confirmed = try await APIClient.shared.setManagedQueueEnabled(newValue, baseURL: gwUrl)
                        await MainActor.run {
                            settings.managedQueueMergeEnabled = confirmed
                        }
                    } catch {
                        await MainActor.run {
                            settings.managedQueueMergeEnabled = previous
                        }
                    }
                }
            }
        )
    }

    var body: some View {
        Form {
            Section("输入栏") {
                settingsDisplayToggle(
                    title: "底部悬浮输入框",
                    subtitle: "24pt 圆角悬浮输入卡片，并在待确认/异常状态提供「忽略」快捷操作",
                    isOn: $settings.useFloatingComposer
                )
                settingsDisplayToggle(
                    title: "轻量气泡附件菜单",
                    subtitle: "点 + 弹出轻巧玻璃气泡菜单，通过系统选择器选图，无需完整相册权限",
                    isOn: $settings.useGlassAttachmentPopover
                )
                VStack(alignment: .leading, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text("语音输入（听写）")
                        Text(voiceDictationModeSubtitle)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Picker("语音输入（听写）", selection: $settings.voiceDictationMode) {
                        Text("关闭").tag(VoiceDictationMode.off)
                        Text("按住长条").tag(VoiceDictationMode.holdBar)
                        Text("常驻麦克风").tag(VoiceDictationMode.alwaysMic)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                }
                .padding(.vertical, 2)
                if settings.voiceDictationMode == .holdBar {
                    settingsDisplayToggle(
                        title: "松手后直接发送",
                        subtitle: "默认关闭：松手后将识别文字填入输入框确认后再发；开启后松手定稿将自动发送。",
                        isOn: $settings.dictationHoldToTalkAutoSend
                    )
                }
                settingsDisplayToggle(
                    title: "实时语音对话",
                    subtitle: "开启后，输入框为空且空闲时右侧按钮支持实时双工语音通话（与语音输入独立）。",
                    isOn: voiceModeBinding
                )
                if settings.enableVoiceMode && settings.isPaired && !settings.isDemoMode && voiceSettingsSupported != false {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("语音音色")
                                Text("与桌面端同步，下次实时语音会话生效")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                            Spacer()
                            Menu {
                                ForEach(settings.availableVoices, id: \.self) { option in
                                    Button {
                                        selectVoiceName(option)
                                    } label: {
                                        if option.caseInsensitiveCompare(settings.voiceName) == .orderedSame {
                                            Label(option, systemImage: "checkmark")
                                        } else {
                                            Text(option)
                                        }
                                    }
                                }
                            } label: {
                                HStack(spacing: 4) {
                                    Text(settings.voiceName)
                                        .font(.subheadline.weight(.medium))
                                        .foregroundStyle(Color.indigo)
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                    Image(systemName: "chevron.up.chevron.down")
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundStyle(.secondary)
                                }
                            }
                            .disabled(isSyncingVoiceName)
                        }
                        if let voiceNotice, !voiceNotice.isEmpty {
                            HStack(alignment: .top, spacing: 6) {
                                Image(systemName: voiceNoticeIsError ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(voiceNoticeIsError ? Color.orange : Color.indigo)
                                    .padding(.top, 1)
                                Text(voiceNotice)
                                    .font(.caption)
                                    .foregroundStyle(voiceNoticeIsError ? Color.orange : Color.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            .transition(.opacity)
                        }
                    }
                    .padding(.vertical, 2)
                    .opacity(isSyncingVoiceName ? 0.65 : 1.0)
                }
            }

            Section("发送与停止") {
                VStack(alignment: .leading, spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text("运行中发送消息")
                        Text(
                            settings.messageDeliveryStrategy == "immediate"
                                ? String(localized: "与桌面端同步：在当前工具调用结束后立即发送，不进入队列")
                                : String(localized: "与桌面端同步：等当前回复全部完成后再发送")
                        )
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    }
                    Picker("运行中发送消息", selection: messageDeliveryStrategyBinding) {
                        Text("立即发送").tag("immediate")
                        Text("排队等待").tag("queue")
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .disabled(isSyncingDeliveryStrategy)

                    Text(
                        String(localized: "快捷操作：长按发送键上滑可任选立即发送、队列发送或定时发送，无需修改此设置")
                    )
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)

                    if let notice = deliveryStrategyNotice, !notice.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(deliveryStrategyNoticeIsWarning ? .orange : .red)
                                .padding(.top, 1)
                            Text(notice)
                                .font(.caption)
                                .foregroundColor(deliveryStrategyNoticeIsWarning ? .orange : .red)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .padding(.top, 2)
                        .transition(.opacity)
                    }
                }
                .padding(.vertical, 2)

                if settings.messageDeliveryStrategy != "immediate" {
                    settingsDisplayToggle(
                        title: "队列合并发送",
                        subtitle: "开启后支持多条排队消息合并发送与模式切换；关闭保持经典队列",
                        isOn: managedQueueMergeBinding
                    )
                    .disabled(isSyncingQueueMerge)
                }

                settingsDisplayToggle(
                    title: "点击停止时二次确认",
                    subtitle: "开启后，点击对话停止、终止工作流、后台任务或子代理等任意停止按钮时，均会先弹窗二次确认，防止误触中断任务。",
                    isOn: $settings.confirmBeforeStop
                )
            }
        }
        .navigationTitle("输入与交互")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
            async let queueTask = try? APIClient.shared.fetchQueueModeState(baseURL: gwUrl)
            async let voiceTask: Result<APIClient.VoiceSettingsState, Error> = {
                do {
                    return .success(try await APIClient.shared.fetchVoiceSettings(baseURL: gwUrl))
                } catch {
                    return .failure(error)
                }
            }()
            if let qState = await queueTask {
                gatewaySupportsDeliveryStrategy = qState.supportsDeliveryStrategy
                if settings.messageDeliveryStrategy != qState.deliveryStrategy {
                    settings.messageDeliveryStrategy = qState.deliveryStrategy
                }
                if settings.managedQueueMergeEnabled != qState.enabled {
                    settings.managedQueueMergeEnabled = qState.enabled
                }
            }
            switch await voiceTask {
            case .success(let vState):
                voiceSettingsSupported = vState.supported
                settings.voiceName = vState.voiceName
                settings.updateAvailableVoices(vState.availableVoices)
            case .failure(let err):
                if case let APIError.serverError(code, msg) = err,
                   code == 501 || msg == "voiceSettings_unsupported" {
                    voiceSettingsSupported = false
                }
            }
        }
    }

    private func selectVoiceName(_ option: String) {
        let previous = settings.voiceName
        guard option.caseInsensitiveCompare(previous) != .orderedSame else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.voiceName = option
        voiceNotice = nil
        voiceNoticeIsError = false
        guard settings.isPaired, !settings.isDemoMode, let gwUrl = settings.gatewayURL else { return }
        isSyncingVoiceName = true
        Task {
            defer {
                Task { @MainActor in isSyncingVoiceName = false }
            }
            do {
                let confirmed = try await APIClient.shared.setVoiceName(option, baseURL: gwUrl)
                await MainActor.run {
                    voiceSettingsSupported = confirmed.supported
                    settings.voiceName = confirmed.voiceName
                    settings.updateAvailableVoices(confirmed.availableVoices)
                    withAnimation(.easeInOut(duration: 0.2)) {
                        voiceNoticeIsError = false
                        voiceNotice = "\(confirmed.voiceName) · \(String(localized: "下次实时语音会话生效"))"
                    }
                }
            } catch {
                let isUnsupported: Bool = {
                    if case let APIError.serverError(code, msg) = error,
                       code == 501 || msg == "voiceSettings_unsupported" {
                        return true
                    }
                    return false
                }()
                await MainActor.run {
                    UINotificationFeedbackGenerator().notificationOccurred(.warning)
                    settings.voiceName = previous
                    if isUnsupported {
                        voiceSettingsSupported = false
                    }
                    withAnimation(.easeInOut(duration: 0.2)) {
                        voiceNoticeIsError = true
                        voiceNotice = isUnsupported
                            ? String(localized: "当前电脑网关版本较旧，不支持切换「语音音色」，请先运行 mgy update 升级网关。")
                            : String(localized: "同步失败，请检查网关连接")
                    }
                }
            }
        }
    }
}


