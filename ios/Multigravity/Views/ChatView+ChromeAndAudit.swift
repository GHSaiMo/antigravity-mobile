import Foundation
import SwiftUI
import UIKit
import PhotosUI
import AVFoundation

struct ChatPermissionAlertsModifier: ViewModifier {
    @Binding var showCameraUnavailableAlert: Bool
    @Binding var showCameraPermissionAlert: Bool
    @Binding var showMicrophonePermissionAlert: Bool
    @Binding var showOtherSessionRecordingAlert: Bool
    let audioRecorder: AudioRecorderManager

    func body(content: Content) -> some View {
        content
            .alert("无法使用相机", isPresented: $showCameraUnavailableAlert) {
                Button("好", role: .cancel) {}
            } message: {
                Text("当前设备或模拟器未检测到可用相机。")
            }
            .alert("需要相机权限", isPresented: $showCameraPermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 Multigravity 访问相机以拍照。")
            }
            .alert("需要麦克风权限", isPresented: $showMicrophonePermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 Multigravity 访问麦克风以录制语音。")
            }
            .alert("已有会话正在录音", isPresented: $showOtherSessionRecordingAlert) {
                Button("前往该会话") {
                    let targetId = audioRecorder.currentCascadeId
                    if !targetId.isEmpty, let url = URL(string: "antigravity://cascade/\(targetId)") {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("当前已有另一个会话正在使用麦克风录音，请先结束该录音后再开启新录音。")
            }
    }
}


// MARK: - iPad split view support

struct SplitDetailKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    /// True when the chat is shown in the detail column of the iPad split view.
    var isSplitDetail: Bool {
        get { self[SplitDetailKey.self] }
        set { self[SplitDetailKey.self] = newValue }
    }
}

/// Maximum width of chat content on wide screens (keeps lines readable, like Messages / Notes on iPad).
let chatReadableMaxWidth: CGFloat = 820

struct ReadableChatWidthModifier: ViewModifier {
    let enabled: Bool

    func body(content: Content) -> some View {
        if enabled {
            content
                .frame(maxWidth: chatReadableMaxWidth)
                .frame(maxWidth: .infinity)
        } else {
            content
        }
    }
}

extension View {
    /// Caps the content at the readable chat width and centers it (no-op on compact widths).
    func readableChatWidth(_ enabled: Bool) -> ModifiedContent<Self, ReadableChatWidthModifier> {
        modifier(ReadableChatWidthModifier(enabled: enabled))
    }
}

private struct ChatOuterRailLayoutEnvironmentKey: EnvironmentKey {
    static let defaultValue: ChatOuterRailLayoutMetrics = .standard
}

extension EnvironmentValues {
    var chatOuterRailLayout: ChatOuterRailLayoutMetrics {
        get { self[ChatOuterRailLayoutEnvironmentKey.self] }
        set { self[ChatOuterRailLayoutEnvironmentKey.self] = newValue }
    }
}

/// Reads the iOS 27.1+ vertical system toolbar rail (`toolbarVerticalEdge`) together with
/// `horizontalSizeClass` and injects resolved `ChatOuterRailLayoutMetrics` into the chat subtree.
struct ChatOuterRailLayoutReaderModifier: ViewModifier {
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass

    func body(content: Content) -> some View {
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *) {
            ChatOuterRailLayoutReaderV27(isRegularHorizontalSizeClass: horizontalSizeClass == .regular) {
                content
            }
        } else {
            content
        }
        #else
        content
        #endif
    }
}

#if compiler(>=6.4.1)
@available(iOS 27.1, *)
private struct ChatOuterRailLayoutReaderV27<Content: View>: View {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge
    let isRegularHorizontalSizeClass: Bool
    let content: () -> Content

    var body: some View {
        let metrics = ChatOuterRailLayoutPolicy.resolve(
            hasVerticalToolbarEdge: toolbarVerticalEdge != nil,
            isRegularHorizontalSizeClass: isRegularHorizontalSizeClass
        )
        content().environment(\.chatOuterRailLayout, metrics)
    }
}
#endif

nonisolated struct ChatOuterSafeAreaGeometry: Equatable, Sendable {
    let width: CGFloat
    let height: CGFloat
    let proxyBottomSafeArea: CGFloat
}

/// Shared bottom bar spacing rules aligned with native iOS 27 Messages (~22pt on curved/home-indicator
/// edges when resting, tightening to 12pt above a docked keyboard or on flat zero-safe-area windows).
enum ChatBottomBarLayout {
    static let restingSafeAreaPadding: CGFloat = 22
    static let compactPadding: CGFloat = 12

    @MainActor
    static func initialWindowBottomSafeArea() -> CGFloat {
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        let keyWindow = windows.first(where: \.isKeyWindow) ?? windows.first
        return (keyWindow?.safeAreaInsets.bottom ?? 0).rounded()
    }

    /// `Color.clear` inside a safe-area-bounded `ZStack` reports `proxy.safeAreaInsets.bottom == 0`
    /// even on Face ID iPhones because it does not overlap the bottom container safe area.
    /// Fall back to the active window's hardware bottom safe area inset so the resting bottom bar
    /// padding stays at `restingSafeAreaPadding` (22pt) instead of dropping to `compactPadding` (12pt).
    static func resolvedOuterBottomSafeArea(
        proxyBottomSafeArea: CGFloat,
        windowBottomSafeArea: CGFloat
    ) -> CGFloat {
        if proxyBottomSafeArea > 0 {
            return proxyBottomSafeArea
        }
        return max(0, windowBottomSafeArea)
    }

    static func bottomPadding(outerBottomSafeArea: CGFloat, isDockedKeyboardVisible: Bool) -> CGFloat {
        if isDockedKeyboardVisible {
            return compactPadding
        }
        return (outerBottomSafeArea > 0 && outerBottomSafeArea < 50)
            ? restingSafeAreaPadding
            : compactPadding
    }

    struct KeyboardFrameInfo {
        let overlapHeight: CGFloat
        let isDocked: Bool
        let duration: Double
        let animationOptions: UIView.AnimationOptions
    }

    @MainActor
    static func keyboardFrameInfo(from notification: Notification) -> KeyboardFrameInfo {
        let duration = max(0, (notification.userInfo?[UIResponder.keyboardAnimationDurationUserInfoKey] as? Double) ?? 0.25)
        let rawCurve = (notification.userInfo?[UIResponder.keyboardAnimationCurveUserInfoKey] as? UInt) ?? 7
        let animationOptions = UIView.AnimationOptions(rawValue: rawCurve << 16)
        guard let endFrame = notification.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect,
              endFrame.height > 1 else {
            return KeyboardFrameInfo(
                overlapHeight: 0,
                isDocked: false,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        guard let window = windows.first(where: \.isKeyWindow) ?? windows.first else {
            return KeyboardFrameInfo(
                overlapHeight: endFrame.height,
                isDocked: endFrame.height > 20,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let frameInWindow = window.convert(endFrame, from: nil)
        let overlap = window.bounds.intersection(frameInWindow)
        let overlapHeight = overlap.isNull ? 0 : max(0, overlap.height)
        let isDocked = overlapHeight > 20
            && abs(overlap.maxY - window.bounds.maxY) < 4
            && overlap.width >= window.bounds.width * 0.5
        return KeyboardFrameInfo(
            overlapHeight: overlapHeight,
            isDocked: isDocked,
            duration: duration,
            animationOptions: animationOptions
        )
    }

    @MainActor
    static func isKeyboardDocked(from notification: Notification) -> Bool {
        keyboardFrameInfo(from: notification).isDocked
    }
}

struct ContextRingCapsuleView: View {
    let meter: ContextMeterItem
    let isRunning: Bool
    var hasPendingInteraction: Bool = false
    let onTap: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.colorScheme) private var colorScheme

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var shouldPulse: Bool {
        !reduceMotion && isRunning && (meter.isOverflow == true || clampedPct >= 90)
    }

    private var ringColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 {
            return colorScheme == .light ? Color(red: 0.78, green: 0.12, blue: 0.12) : .red
        }
        if clampedPct >= 70 || hasCacheWarning {
            return colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
        }
        return colorScheme == .light ? Color(red: 0.08, green: 0.52, blue: 0.22) : .green
    }

    private var accentWarningColor: Color {
        colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
    }

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 4) {
                ZStack {
                    Circle()
                        .stroke(ringColor.opacity(colorScheme == .light ? 0.26 : 0.22), lineWidth: 2)
                    Circle()
                        .trim(from: 0, to: clampedPct / 100.0)
                        .stroke(ringColor, style: StrokeStyle(lineWidth: 2, lineCap: .round))
                        .rotationEffect(.degrees(-90))
                }
                .frame(width: 12, height: 12)

                Text("\(Int(clampedPct))%")
                    .font(.system(size: 10, weight: .bold, design: .monospaced))
                    .monospacedDigit()
                    .foregroundColor(ringColor)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)

                if meter.isCacheMissStreak {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 8.5, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                } else if staleIdleMinutes != nil {
                    Image(systemName: "snowflake")
                        .font(.system(size: 8.5, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                }

                if let tps = meter.tokensPerSecond, tps > 0.1,
                   (isRunning || (meter.streamingDurationSec ?? 0) > 0) {
                    HStack(spacing: 1) {
                        Image(systemName: "bolt.fill")
                            .font(.system(size: 8.5))
                            .foregroundColor(accentWarningColor)
                        Text(String(format: "%.0f t/s", tps))
                            .font(.system(size: 10, weight: .semibold, design: .monospaced))
                            .monospacedDigit()
                            .foregroundColor(colorScheme == .light ? .primary.opacity(0.75) : .secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 1.5)
            .background(ringColor.opacity(colorScheme == .light ? 0.14 : 0.12))
            .overlay(
                Capsule().stroke(ringColor.opacity(colorScheme == .light ? 0.42 : 0.35), lineWidth: 0.6)
            )
            .clipShape(Capsule())
            .pulsingOpacity(isActive: shouldPulse, minOpacity: 0.55, period: 1.4)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "上下文占用 \(Int(clampedPct))%，点击查看详情与压缩", locale: AppUILanguage.westernDigitLocale))
    }
}

/// 客户端风格的上下收缩双箭头图标（一键压缩）
public struct CompactChevronsIcon: View {
    var size: CGFloat = 8
    var weight: Font.Weight = .bold

    public init(size: CGFloat = 8, weight: Font.Weight = .bold) {
        self.size = size
        self.weight = weight
    }

    public var body: some View {
        VStack(spacing: 1.5) {
            Image(systemName: "chevron.down")
                .font(.system(size: size, weight: weight))
            Image(systemName: "chevron.up")
                .font(.system(size: size, weight: weight))
        }
    }
}

struct ContextAuditSheetView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var isBreakdownExpanded: Bool = false
    @State private var collapsedDetentHeight: CGFloat
    @State private var selectedDetent: PresentationDetent
    let meter: ContextMeterItem
    var configuredModelName: String? = nil
    var isRunning: Bool = false
    var hasPendingInteraction: Bool = false
    let canCompact: Bool
    let onCompact: () -> Void
    let onStartNewSession: () -> Void
    var onJumpToMessage: ((String) -> Void)? = nil

    init(
        meter: ContextMeterItem,
        configuredModelName: String? = nil,
        isRunning: Bool = false,
        hasPendingInteraction: Bool = false,
        canCompact: Bool,
        onCompact: @escaping () -> Void,
        onStartNewSession: @escaping () -> Void,
        onJumpToMessage: ((String) -> Void)? = nil
    ) {
        self.meter = meter
        self.configuredModelName = configuredModelName
        self.isRunning = isRunning
        self.hasPendingInteraction = hasPendingInteraction
        self.canCompact = canCompact
        self.onCompact = onCompact
        self.onStartNewSession = onStartNewSession
        self.onJumpToMessage = onJumpToMessage
        let initialHeight = Self.estimatedCollapsedHeight(
            meter: meter,
            configuredModelName: configuredModelName,
            isRunning: isRunning,
            hasPendingInteraction: hasPendingInteraction
        )
        _collapsedDetentHeight = State(initialValue: initialHeight)
        _selectedDetent = State(initialValue: .height(initialHeight))
    }

    private static func hasBreakdownContent(_ breakdown: ContextBreakdownSummary?) -> Bool {
        guard let breakdown else { return false }
        return !(breakdown.categories ?? []).isEmpty || !(breakdown.topConsumers ?? []).isEmpty
    }

    private static func estimatedCollapsedHeight(
        meter: ContextMeterItem,
        configuredModelName: String?,
        isRunning: Bool,
        hasPendingInteraction: Bool
    ) -> CGFloat {
        let hasNotice = meter.hasCacheWarning(
            isRunning: isRunning,
            hasPendingInteraction: hasPendingInteraction
        ) || meter.isNearCompactionCeiling
        var height: CGFloat = 372
        if meter.formattedModelRoute(configuredModelName: configuredModelName) != nil { height += 26 }
        if meter.hasSessionTotals { height += 78 }
        if hasNotice { height += 88 }
        if hasBreakdownContent(meter.breakdown) { height += 68 }
        return height
    }

    private var breakdownExpandedBinding: Binding<Bool> {
        Binding(
            get: { isBreakdownExpanded },
            set: { newValue in
                withAnimation(.easeInOut(duration: 0.28)) {
                    isBreakdownExpanded = newValue
                    if newValue {
                        selectedDetent = .large
                    }
                }
            }
        )
    }

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var accentColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 { return .red }
        if clampedPct >= 70 || hasCacheWarning { return .orange }
        return .green
    }

    private var cacheHitDisplay: String {
        let base = AccountQuotaSheet.formatTokensCompact(meter.cacheReadTokens ?? 0)
        guard let rate = meter.effectiveCacheHitRate else { return base }
        return "\(base) (\(Int(rate.rounded()))%)"
    }

    private var sessionCacheHitDisplay: String {
        let base = AccountQuotaSheet.formatTokensCompact(meter.sessionCacheReadTokens ?? 0)
        guard let rate = meter.effectiveSessionCacheHitRate else { return base }
        return "\(base) (\(Int(rate.rounded()))%)"
    }

    private var sessionHeaderTitle: String {
        if let steps = meter.sessionSteps, steps > 0 {
            return String(localized: "本会话累计 · \(steps) 步", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "本会话累计")
    }

    private var sessionCostBadge: String? {
        guard let cost = meter.sessionCostUsd, cost >= 0.01 else { return nil }
        return String(format: "≈ $%.2f", cost)
    }

    private var cacheHitValueColor: Color {
        if meter.isCacheMissStreak {
            return .orange
        }
        if let rate = meter.effectiveCacheHitRate, meter.usedTokens >= 24_000, rate < 20 {
            return .orange
        }
        return .primary
    }

    private static func formatIdleDuration(_ minutes: Int) -> String {
        if minutes < 60 {
            return String(localized: "\(minutes) 分钟", locale: AppUILanguage.westernDigitLocale)
        }
        let hours = minutes / 60
        let rem = minutes % 60
        if rem == 0 {
            return String(localized: "\(hours) 小时", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "\(hours) 小时 \(rem) 分钟", locale: AppUILanguage.westernDigitLocale)
    }

    private static func formatCountdown(_ seconds: Int) -> String {
        let clamped = max(0, seconds)
        return String(format: "%d:%02d", clamped / 60, clamped % 60)
    }

    private static func formatCooledElapsed(_ seconds: Int) -> String {
        let mins = max(1, seconds / 60)
        if mins < 60 {
            return String(localized: "\(mins)m 前", locale: AppUILanguage.westernDigitLocale)
        }
        let h = mins / 60
        let rem = mins % 60
        if rem == 0 {
            return String(localized: "\(h)h 前", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "\(h)h \(rem)m 前", locale: AppUILanguage.westernDigitLocale)
    }

    @ViewBuilder
    private func cacheWarmPill(now: Date) -> some View {
        if let state = meter.promptCacheWarmState(isRunning: isRunning, now: now) {
            let (icon, label, tint): (String, String, Color) = {
                switch state {
                case .warm(let rem):
                    return (
                        "flame.fill",
                        String(localized: "缓存温热 · 剩余 \(Self.formatCountdown(rem))", locale: AppUILanguage.westernDigitLocale),
                        .green
                    )
                case .cooling(let rem):
                    return (
                        "flame",
                        String(localized: "即将冷却 · 剩余 \(Self.formatCountdown(rem))", locale: AppUILanguage.westernDigitLocale),
                        .orange
                    )
                case .cooled(let elapsed):
                    return (
                        "snowflake",
                        String(localized: "缓存已冷却 · \(Self.formatCooledElapsed(elapsed))", locale: AppUILanguage.westernDigitLocale),
                        .secondary
                    )
                }
            }()
            HStack(spacing: 3) {
                Image(systemName: icon)
                    .font(.system(size: 9.5, weight: .semibold))
                Text(label)
                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                    .monospacedDigit()
                    .lineLimit(1)
            }
            .foregroundColor(tint)
            .padding(.horizontal, 7)
            .padding(.vertical, 2.5)
            .background(tint == .secondary ? Color(uiColor: .tertiarySystemFill) : tint.opacity(0.13))
            .clipShape(Capsule())
        }
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 6) {
                            Text("实时上下文")
                                .font(.system(size: 17, weight: .bold))
                            if meter.compacted == true {
                                Text("已压缩")
                                    .font(.system(size: 10.5, weight: .semibold))
                                    .foregroundColor(.green)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.green.opacity(0.14))
                                    .clipShape(Capsule())
                            }
                        }
                        Text("\(AccountQuotaSheet.formatTokensCompact(meter.usedTokens)) / \(AccountQuotaSheet.formatTokensCompact(meter.maxTokens)) Tokens")
                            .font(.system(size: 12, design: .monospaced))
                            .monospacedDigit()
                            .foregroundColor(.secondary)
                        if let route = meter.formattedModelRoute(configuredModelName: configuredModelName) {
                            HStack(spacing: 4) {
                                Image(systemName: route.isRouted ? "arrow.triangle.branch" : "cpu")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(route.text)
                                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .foregroundColor(route.isRouted ? .indigo : .secondary)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(route.isRouted ? Color.indigo.opacity(0.12) : Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                            .padding(.top, 2)
                        }
                    }
                    Spacer()
                    Text(String(format: "%.1f%%", clampedPct))
                        .font(.system(size: 14, weight: .bold, design: .monospaced))
                        .monospacedDigit()
                        .foregroundColor(accentColor)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 4)
                        .background(accentColor.opacity(0.14))
                        .clipShape(Capsule())
                }

                ProgressView(value: clampedPct, total: 100)
                    .tint(accentColor)

                let secUnit = (AppUILanguage.current == .ru || AppUILanguage.current == .uk) ? " с" : "s"
                HStack(spacing: 8) {
                    auditTile(title: String(localized: "输出速度"), value: (meter.tokensPerSecond ?? 0) > 0 ? String(format: "%.1f t/s", meter.tokensPerSecond ?? 0) : "--")
                    auditTile(title: String(localized: "首字延迟 (TTFT)"), value: (meter.timeToFirstTokenSec ?? 0) > 0 ? String(format: "%.2f%@", meter.timeToFirstTokenSec ?? 0, secUnit) : "--")
                    auditTile(title: String(localized: "流式耗时"), value: (meter.streamingDurationSec ?? 0) > 0 ? String(format: "%.1f%@", meter.streamingDurationSec ?? 0, secUnit) : "--")
                }

                VStack(alignment: .leading, spacing: 8) {
                    HStack(spacing: 6) {
                        Text("最近一步 Token 构成")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.secondary)
                        Spacer(minLength: 4)
                        TimelineView(.periodic(from: .now, by: 1.0)) { timeline in
                            cacheWarmPill(now: timeline.date)
                        }
                    }
                    HStack {
                        auditCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(meter.inputTokens ?? 0))
                        Spacer()
                        auditCell(String(localized: "Cache Hit"), cacheHitDisplay, valueColor: cacheHitValueColor)
                        Spacer()
                        auditCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(meter.outputTokens ?? 0))
                        Spacer()
                        auditCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(meter.thinkingTokens ?? 0))
                    }

                    if meter.hasSessionTotals {
                        Divider()
                            .padding(.vertical, 2)
                        HStack(spacing: 6) {
                            Text(sessionHeaderTitle)
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                            Spacer(minLength: 4)
                            if let costText = sessionCostBadge {
                                Text(costText)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                            }
                        }
                        HStack {
                            auditCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(meter.sessionInputTokens ?? 0))
                            Spacer()
                            auditCell(String(localized: "Cache Hit"), sessionCacheHitDisplay)
                            Spacer()
                            auditCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(meter.sessionOutputTokens ?? 0))
                            Spacer()
                            auditCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(meter.sessionThinkingTokens ?? 0))
                        }
                        if (meter.subagentCount ?? 0) > 0 || (meter.subagentTotalTokens ?? 0) > 0 {
                            let subCnt = max(1, meter.subagentCount ?? 1)
                            let subTok = meter.subagentTotalTokens ?? 0
                            let mainTok = meter.mainSessionTotalTokens ?? max(0, (meter.sessionTotalTokens ?? 0) - subTok)
                            let mainSteps = meter.mainSessionSteps ?? 0
                            let subSteps = meter.subagentSteps ?? 0
                            VStack(spacing: 4) {
                                Divider()
                                    .padding(.vertical, 2)
                                HStack {
                                    Text(mainSteps > 0 ? String(localized: "主对话（\(mainSteps) 步）", locale: AppUILanguage.westernDigitLocale) : String(localized: "主对话"))
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Text(AccountQuotaSheet.formatTokensCompact(mainTok))
                                        .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
                                        .monospacedDigit()
                                }
                                HStack {
                                    Text(subSteps > 0 ? String(localized: "子智能体 ×\(subCnt)（\(subSteps) 步）", locale: AppUILanguage.westernDigitLocale) : String(localized: "子智能体 ×\(subCnt)", locale: AppUILanguage.westernDigitLocale))
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Text(AccountQuotaSheet.formatTokensCompact(subTok))
                                        .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
                                        .monospacedDigit()
                                }
                            }
                        }
                    }
                }
                .padding(14)
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 12))

                if meter.isCacheMissStreak {
                    let streak = max(meter.cacheMissStreak ?? 2, 2)
                    let uncached = AccountQuotaSheet.formatTokensCompact(meter.cacheMissTokens ?? (meter.inputTokens ?? 0))
                    cacheNoticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        text: String(localized: "近 \(streak) 步均未命中缓存（累计重算 \(uncached)），可能正在加速消耗周额度，建议压缩或开启新会话。", locale: AppUILanguage.westernDigitLocale)
                    )
                } else if let idleMins = staleIdleMinutes {
                    let idleText = Self.formatIdleDuration(idleMins)
                    let usedText = AccountQuotaSheet.formatTokensCompact(meter.usedTokens)
                    cacheNoticeBanner(
                        icon: "snowflake",
                        text: String(localized: "已闲置 \(idleText)，约 \(usedText) 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。")
                    )
                } else if meter.isOverflow == true || clampedPct >= 95 {
                    let pctInt = Int(clampedPct.rounded())
                    cacheNoticeBanner(
                        icon: "exclamationmark.circle.fill",
                        text: String(localized: "上下文窗口已接近上限（\(pctInt)%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。", locale: AppUILanguage.westernDigitLocale)
                    )
                } else if clampedPct >= 75 {
                    let pctInt = Int(clampedPct.rounded())
                    cacheNoticeBanner(
                        icon: "arrow.down.right.and.arrow.up.left",
                        text: String(localized: "上下文已用 \(pctInt)%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。", locale: AppUILanguage.westernDigitLocale)
                    )
                }

                HStack(spacing: 10) {
                    if canCompact {
                        Button(action: {
                            dismiss()
                            onCompact()
                        }) {
                            HStack(spacing: 6) {
                                CompactChevronsIcon(size: 8, weight: .bold)
                                Text("一键压缩")
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.8)
                            }
                            .font(.system(size: 13, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.orange)
                    }
                    Button(action: {
                        dismiss()
                        onStartNewSession()
                    }) {
                        Label("开启新会话", systemImage: "plus.circle")
                            .font(.system(size: 13, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                    }
                    .buttonStyle(.bordered)
                }

                if let breakdown = meter.breakdown,
                   Self.hasBreakdownContent(breakdown) {
                    DisclosureGroup(isExpanded: breakdownExpandedBinding) {
                        VStack(alignment: .leading, spacing: 10) {
                            if let cats = breakdown.categories, !cats.isEmpty {
                                GeometryReader { geo in
                                    let gap: CGFloat = 2
                                    let usable = max(1, geo.size.width - gap * CGFloat(max(0, cats.count - 1)))
                                    HStack(spacing: gap) {
                                        ForEach(cats) { cat in
                                            RoundedRectangle(cornerRadius: 3, style: .continuous)
                                                .fill(Self.breakdownColor(for: cat.key))
                                                .frame(width: max(4, usable * CGFloat(cat.percent / 100.0)), height: 8)
                                        }
                                    }
                                }
                                .frame(height: 8)
                                .clipShape(Capsule())

                                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 6) {
                                    ForEach(cats) { cat in
                                        HStack(spacing: 5) {
                                            Circle()
                                                .fill(Self.breakdownColor(for: cat.key))
                                                .frame(width: 6, height: 6)
                                            Text(Self.breakdownLabel(for: cat.key))
                                                .font(.system(size: 11))
                                                .foregroundColor(.secondary)
                                            Spacer(minLength: 2)
                                            Text("\(AccountQuotaSheet.formatTokensCompact(cat.tokens)) (\(Int(cat.percent.rounded()))%)")
                                                .font(.system(size: 10.5, design: .monospaced))
                                                .monospacedDigit()
                                                .foregroundColor(.primary)
                                        }
                                    }
                                }
                            }

                            if let top = breakdown.topConsumers, !top.isEmpty {
                                Divider()
                                Text("占用最高步骤（前 \(top.count) 项）")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.secondary)
                                ForEach(top) { item in
                                    Button(action: {
                                        guard let msgId = item.messageId, !msgId.isEmpty else { return }
                                        dismiss()
                                        onJumpToMessage?(msgId)
                                    }) {
                                        HStack(spacing: 8) {
                                            Text("S\(item.stepIndex)")
                                                .font(.system(size: 10, weight: .semibold, design: .monospaced))
                                                .foregroundColor(.secondary)
                                                .padding(.horizontal, 5)
                                                .padding(.vertical, 2)
                                                .background(Color.primary.opacity(0.06))
                                                .clipShape(RoundedRectangle(cornerRadius: 4))
                                            Text(item.label)
                                                .font(.system(size: 12))
                                                .foregroundColor(.primary)
                                                .lineLimit(1)
                                                .truncationMode(.tail)
                                            Spacer(minLength: 4)
                                            Text("~\(AccountQuotaSheet.formatTokensCompact(item.tokens))")
                                                .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                                .monospacedDigit()
                                                .foregroundColor(.orange)
                                            if item.messageId != nil {
                                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                                    .font(.system(size: 10, weight: .semibold))
                                                    .foregroundColor(.secondary.opacity(0.6))
                                            }
                                        }
                                        .padding(.vertical, 3)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                        .padding(.top, 8)
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "chart.bar.xaxis")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                            Text("上下文占用分布")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.primary)
                            Spacer(minLength: 0)
                        }
                        .contentShape(Rectangle())
                    }
                    .padding(14)
                    .background(Color(uiColor: .secondarySystemGroupedBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 12))
                }
            }
            .padding(.horizontal, 20)
            .padding(.top, 52)
            .padding(.bottom, 28)
            .onGeometryChange(for: CGFloat.self) { proxy in
                ceil(proxy.size.height)
            } action: { newHeight in
                guard !isBreakdownExpanded, selectedDetent != .large, newHeight > 100 else { return }
                let target = max(newHeight, 280)
                guard abs(target - collapsedDetentHeight) >= 2 else { return }
                DispatchQueue.main.async {
                    guard !isBreakdownExpanded, selectedDetent != .large else { return }
                    if abs(target - collapsedDetentHeight) >= 2 {
                        collapsedDetentHeight = target
                        selectedDetent = .height(target)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(Color(uiColor: .systemGroupedBackground))
        .presentationDetents([.height(collapsedDetentHeight), .large], selection: $selectedDetent)
        .presentationDragIndicator(.visible)
    }

    private static func breakdownColor(for key: String) -> Color {
        switch key {
        case "tools": return .orange
        case "conversation": return .blue
        case "thinking": return .indigo
        default: return .secondary
        }
    }

    private static func breakdownLabel(for key: String) -> String {
        switch key {
        case "tools": return String(localized: "工具返回")
        case "conversation": return String(localized: "对话正文")
        case "thinking": return String(localized: "深度思考")
        default: return String(localized: "系统与附件")
        }
    }

    private func cacheNoticeBanner(icon: String, text: String) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.orange)
                .padding(.top, 1)
            Text(text)
                .font(.system(size: 12))
                .foregroundColor(.primary.opacity(0.88))
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Color.orange.opacity(0.11))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.orange.opacity(0.28), lineWidth: 0.7)
        )
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private func auditTile(title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title).font(.system(size: 10)).foregroundColor(.secondary).lineLimit(1)
            Text(value).font(.system(size: 14, weight: .bold, design: .monospaced)).lineLimit(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 10))
    }

    private func auditCell(_ label: String, _ value: String, valueColor: Color = .primary) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.system(size: 10)).foregroundColor(.secondary)
            Text(value)
                .font(.system(size: 13, weight: .semibold, design: .monospaced))
                .foregroundColor(valueColor)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
    }
}

/// 顶栏右侧「概览」按钮视图：
/// 在 `TaskAssistMode.topBar` 下存在活跃终端/子智能体且未展开面板时，原地平滑切换为紧凑实心感计数徽标；
/// 空闲、已展开或 `floatingPill` 模式下维持原图标（+ 绿点）形态。
struct ChatTopBarOverviewLabelView: View {
    let isExpanded: Bool
    let isTurboPermission: Bool
    let hasLiveHubActivity: Bool
    let showCompactLiveBadge: Bool
    let activeTasksCount: Int
    let totalActiveCount: Int
    var showCompactSwarmBadge: Bool = false
    var swarmWorkingCount: Int = 0
    var swarmTotalCount: Int = 0
    var swarmAttentionCount: Int = 0

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if showCompactLiveBadge || showCompactSwarmBadge {
            let isSwarmOnly = !showCompactLiveBadge && showCompactSwarmBadge
            let hasAttention = isSwarmOnly && swarmAttentionCount > 0
            let tint: Color = hasAttention ? .orange : (isTurboPermission ? .orange : (isSwarmOnly ? .indigo : .green))
            let dotColor: Color = hasAttention ? .orange : .green
            let contentColor: Color = (isTurboPermission || hasAttention) ? .orange : .primary
            HStack(spacing: 4) {
                Circle()
                    .fill(dotColor)
                    .frame(width: 6.5, height: 6.5)
                    .pulsingOpacity(isActive: !reduceMotion, minOpacity: 0.42, period: 1.8)
                Image(systemName: isSwarmOnly ? "hexagon.fill" : (activeTasksCount > 0 ? "terminal" : "point.3.connected.trianglepath.dotted"))
                    .font(.system(size: isSwarmOnly ? 11 : 11.5, weight: .semibold))
                    .foregroundColor(isSwarmOnly ? (hasAttention ? .orange : .indigo) : contentColor)
                Text(isSwarmOnly ? (hasAttention ? "!\(swarmAttentionCount)" : "\(swarmWorkingCount)/\(swarmTotalCount)") : "\(totalActiveCount)")
                    .font(.system(size: 11.5, weight: .bold).monospacedDigit())
                    .foregroundColor(contentColor)
                    .lineLimit(1)
            }
            .padding(.horizontal, 8)
            .frame(height: 28)
            .background(
                Capsule().fill(tint.opacity(colorScheme == .light ? 0.14 : 0.16))
            )
            .overlay(
                Capsule().strokeBorder(
                    tint.opacity(colorScheme == .light ? (isTurboPermission ? 0.46 : 0.40) : (isTurboPermission ? 0.42 : 0.36)),
                    lineWidth: 0.8
                )
            )
            .fixedSize()
        } else {
            ZStack(alignment: .topTrailing) {
                Image(systemName: isExpanded ? "sidebar.trailing" : (isTurboPermission ? "bolt.shield.fill" : "sidebar.trailing"))
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(isExpanded ? .accentColor : (isTurboPermission ? .orange : .primary))
                    .frame(width: 28, height: 28)
                if hasLiveHubActivity && !isExpanded {
                    Circle()
                        .fill(Color.green)
                        .frame(width: 7, height: 7)
                        .overlay(
                            Circle().stroke(Color(uiColor: .systemBackground), lineWidth: 1.4)
                        )
                        .offset(x: 1, y: 2)
                }
            }
        }
    }
}

/// Clamps the principal toolbar item's measured & placed width to `maxWidth` even when UIKit
/// re-measures `UIKitBarItemHost` with an `.unspecified` (`nil`) or `.infinity` width proposal
/// (e.g. after a cancelled interactive swipe-back, foreground resume, or dynamic title/subtitle
/// intrinsic-size invalidation on iOS 26/27). Always reports the full clamped slot width `cap`
/// on `.unspecified` proposals too so UIKit reserves the entire symmetric center slot instead of
/// shrinking `UIKitBarItemHost` to a narrow title width (which shifts short/medium titles toward
/// the leading edge whenever UIKit leading-aligns the title region or pins `UIKitBarItemHost` at
/// `x = 0` inside a wider wrapper). Zero-width probes still return `0` for compression, while
/// `maxWidth` caps `.unspecified` / `.infinity` probes so long titles never overflow behind the
/// trailing bar button or off-screen.
struct ClampedPrincipalLayout: Layout {
    let maxWidth: CGFloat

    private func clampedCap(for proposal: ProposedViewSize) -> CGFloat {
        let hardMax = (maxWidth.isFinite && maxWidth > 0) ? maxWidth : 240
        if let proposed = proposal.width, proposed.isFinite {
            return max(0, min(proposed, hardMax))
        }
        return hardMax
    }

    func sizeThatFits(
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) -> CGSize {
        let cap = clampedCap(for: proposal)
        guard let child = subviews.first else {
            return CGSize(width: cap, height: proposal.height ?? 0)
        }
        let childSize = child.sizeThatFits(ProposedViewSize(width: cap, height: proposal.height))
        return CGSize(width: cap, height: childSize.height)
    }

    func placeSubviews(
        in bounds: CGRect,
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) {
        guard let child = subviews.first else { return }
        let hardMax = (maxWidth.isFinite && maxWidth > 0) ? maxWidth : 240
        let cap = max(0, min(bounds.width, hardMax))
        child.place(
            at: CGPoint(x: bounds.midX, y: bounds.midY),
            anchor: .center,
            proposal: ProposedViewSize(width: cap, height: bounds.height)
        )
    }
}

/// Explicitly requests centered inline toolbar title alignment on iOS 27.2+ so
/// `ToolbarTitleAlignment.automatic` never falls back to leading alignment on `ChatView`.
struct CenterToolbarTitleIfAvailable: ViewModifier {
    func body(content: Content) -> some View {
        #if compiler(>=6.4.4)
        if #available(iOS 27.2, *) {
            content.toolbarTitleAlignment(.center)
        } else {
            content
        }
        #else
        content
        #endif
    }
}

/// 独立观察 `scrollHUD.currentVisibleTurnIndex` 的顶部导航栏标题组件，
/// 避免滚动切换可见轮次时触发 `ChatView.body` 与整条消息列表重新求值。
struct ChatToolbarPrincipalView: View {
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let containerWidth: CGFloat
    let isOverviewHubExpanded: Bool
    let isSwarmBannerHidden: Bool
    let onOpenNavigator: () -> Void
    let onOpenContextAudit: () -> Void
    @Environment(\.isSplitDetail) private var isSplitDetail
    @State private var settings = AppSettings.shared

    private var hasCompactTrailingBadge: Bool {
        let hasHiddenLiveSwarm = isSwarmBannerHidden && (viewModel.swarmBrief?.isLive == true)
        return settings.useFloatingOverviewHub
            && settings.taskAssistMode == .topBar
            && !isOverviewHubExpanded
            && (!viewModel.runningTasks.isEmpty || viewModel.subagents.contains(where: \.isRunning) || hasHiddenLiveSwarm)
    }

    private var maxPrincipalWidth: CGFloat {
        let baseWidth = containerWidth > 0
            ? containerWidth
            : Self.initialFallbackContainerWidth(isSplitDetail: isSplitDetail)
        // On Plus/Pro Max widths (>= 428pt) UIKit uses 20pt horizontal bar margins (vs 16pt on
        // narrower phones), and the trailing Menu primaryAction glass pill (~48pt) is wider than
        // the leading back pill (~44pt). Reserving symmetric clearance for the wider trailing side
        // (160pt on >= 428pt, 152pt on < 428pt) keeps the full-slot principal view centered at
        // true screen midX without colliding with the trailing control; when the compact live task
        // badge is shown, reserve extra clearance for the wider pill.
        let edgeMargin: CGFloat = baseWidth >= 428 ? 20 : 16
        let horizontalReserve: CGFloat = hasCompactTrailingBadge
            ? (edgeMargin * 2 + 148)
            : (edgeMargin * 2 + 120)
        return max(120, floor(baseWidth - horizontalReserve))
    }

    @MainActor
    private static func initialFallbackContainerWidth(isSplitDetail: Bool) -> CGFloat {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let window = scenes
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)
            ?? scenes.flatMap(\.windows).first(where: \.isKeyWindow)
            ?? scenes.flatMap(\.windows).first
        guard let window else { return 390 }
        let usable = window.bounds.width - window.safeAreaInsets.left - window.safeAreaInsets.right
        guard usable > 0 else { return 390 }
        if isSplitDetail, usable >= 700 {
            return floor(usable * 0.62)
        }
        return usable.rounded()
    }

    var body: some View {
        // Bound both `idealWidth` (`.unspecified`) and `maxWidth` to the actual available slot
        // between leading/trailing bar items: on iOS 26/27, UIKit can re-measure `UIKitBarItemHost`
        // at its `idealWidth` without clamping (after cancelled swipe-back, foreground resume, or
        // dynamic title/subtitle updates), causing long unwrapped single-line titles to overflow
        // behind the trailing button and push the centered subtitle off-center.
        ClampedPrincipalLayout(maxWidth: maxPrincipalWidth) {
            principalContent
        }
        .clipped()
    }

    @ViewBuilder
    private var principalContent: some View {
        let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
        if let origin = viewModel.branchOrigin, origin.isSideQuestion {
            VStack(spacing: 2) {
                Text(viewModel.currentTitle)
                    .font(.system(size: 14.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                HStack(spacing: 8) {
                    Button {
                        if !origin.parentCascadeId.isEmpty {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            NotificationCenter.default.post(name: .openConversationById, object: origin.parentCascadeId)
                        }
                    } label: {
                        let parentLabel: String = {
                            if let pTitle = origin.parentTitle?.trimmingCharacters(in: .whitespacesAndNewlines), !pTitle.isEmpty {
                                return String(localized: "主对话 · \(pTitle)")
                            }
                            return String(localized: "旁路提问 · 回主会话")
                        }()
                        HStack(spacing: 3) {
                            Image(systemName: "arrow.uturn.backward")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 9, weight: .semibold))
                            Text(parentLabel)
                                .font(.system(size: 10, weight: .semibold))
                                .lineLimit(1)
                                .truncationMode(.tail)
                                .minimumScaleFactor(0.85)
                        }
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.11))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)

                    if let meter = viewModel.contextMeter,
                       settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                        ContextRingCapsuleView(
                            meter: meter,
                            isRunning: isRunning,
                            hasPendingInteraction: hasPending
                        ) {
                            onOpenContextAudit()
                        }
                        .layoutPriority(1)
                    }
                }
            }
        } else if viewModel.turnsCount >= 2 {
            VStack(spacing: 2) {
                Button(action: onOpenNavigator) {
                    Text(viewModel.currentTitle)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                }
                .buttonStyle(.plain)

                HStack(spacing: 10) {
                    Button(action: onOpenNavigator) {
                        HStack(spacing: 3) {
                            Text("第 \(scrollHUD.currentVisibleTurnIndex)/\(viewModel.turnsCount) 轮")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundColor(.indigo)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 7.5, weight: .bold))
                                .foregroundColor(.indigo.opacity(0.8))
                        }
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.09))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("当前第 \(scrollHUD.currentVisibleTurnIndex) 轮，共 \(viewModel.turnsCount) 轮，点击打开步骤大纲")

                    if let meter = viewModel.contextMeter,
                       settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                        ContextRingCapsuleView(
                            meter: meter,
                            isRunning: isRunning,
                            hasPendingInteraction: hasPending
                        ) {
                            onOpenContextAudit()
                        }
                    }
                }
            }
        } else {
            VStack(spacing: 2) {
                Text(viewModel.currentTitle)
                    .font(.system(size: 15.5, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                if let meter = viewModel.contextMeter,
                   settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                    ContextRingCapsuleView(
                        meter: meter,
                        isRunning: isRunning,
                        hasPendingInteraction: hasPending
                    ) {
                        onOpenContextAudit()
                    }
                }
            }
        }
    }
}
