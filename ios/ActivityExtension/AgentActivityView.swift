import SwiftUI
import Foundation
import WidgetKit
import ActivityKit
import AppIntents

private enum LiveActivityRegex {
    static let redactionPatterns: [(regex: NSRegularExpression, template: String)] = {
        let specs: [(String, String)] = [
            (#"(?i)(Bearer\s+)[A-Za-z0-9._\-~+/=]+"#, "$1***"),
            (#"(?i)((?:token|api[_-]?key|password|passwd|secret|auth_token)=)[^\s&"']+"#, "$1***"),
            (#"(-w\s+)[^\s"']+"#, "$1***")
        ]
        return specs.compactMap { pat, repl in
            guard let regex = try? NSRegularExpression(pattern: pat) else { return nil }
            return (regex, repl)
        }
    }()

    static let headingMarker = try? NSRegularExpression(pattern: #"(?m)^#{1,6}\s+"#)
    static let quoteMarker = try? NSRegularExpression(pattern: #"(?m)^>\s+"#)
    static let listMarker = try? NSRegularExpression(pattern: #"(?m)^[-*+]\s+"#)
    static let multiNewline = try? NSRegularExpression(pattern: #"\n{2,}"#)
}

private func redactLiveActivityCommand(_ raw: String) -> String {
    var out = raw
    for entry in LiveActivityRegex.redactionPatterns {
        let range = NSRange(out.startIndex..<out.endIndex, in: out)
        out = entry.regex.stringByReplacingMatches(in: out, options: [], range: range, withTemplate: entry.template)
    }
    return out
}

private func agentActivityDeepLinkURL(for attributes: AgentActivityAttributes) -> URL? {
    if let gw = attributes.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty {
        return URL(string: "antigravity://cascade/\(attributes.cascadeId)?gw=\(gw)")
    }
    return URL(string: "antigravity://cascade/\(attributes.cascadeId)")
}

@available(iOS 18.0, *)
public struct AgentActivityWidget: Widget {
    public init() {}

    public var body: some WidgetConfiguration {
        AgentActivityWidgetLegacy.makeConfiguration()
            .supplementalActivityFamilies([.small])
    }
}

public struct AgentActivityWidgetLegacy: Widget {
    public init() {}

    public var body: some WidgetConfiguration {
        Self.makeConfiguration()
    }

    static func makeConfiguration() -> some WidgetConfiguration {
        ActivityConfiguration(for: AgentActivityAttributes.self) { context in
            // Routes .small (CarPlay Dashboard / Apple Watch Smart Stack) on iOS 18+ vs iPhone Lock Screen
            Group {
                if #available(iOS 18.0, *) {
                    AgentActivityPresentationView(context: context)
                } else {
                    AgentLockScreenView(context: context)
                }
            }
            .environment(\.layoutDirection, isWidgetRTLLocale() ? .rightToLeft : .leftToRight)
            .applyWidgetWesternDigits()
            .widgetURL(agentActivityDeepLinkURL(for: context.attributes))
        } dynamicIsland: { context in
            let widgetDirection: LayoutDirection = isWidgetRTLLocale() ? .rightToLeft : .leftToRight
            return DynamicIsland {
                // Expanded UI
                DynamicIslandExpandedRegion(.leading, priority: 1) {
                    AgentExpandedLeadingView(context: context)
                        .environment(\.layoutDirection, widgetDirection)
                        .applyWidgetWesternDigits()
                }
                
                DynamicIslandExpandedRegion(.trailing) {
                    expandedTrailingView(context: context)
                        .environment(\.layoutDirection, widgetDirection)
                        .applyWidgetWesternDigits()
                }
                
                DynamicIslandExpandedRegion(.bottom) {
                    AgentExpandedBottomView(context: context)
                        .environment(\.layoutDirection, widgetDirection)
                        .applyWidgetWesternDigits()
                }
            } compactLeading: {
                AgentCompactLeadingHost(context: context)
            } compactTrailing: {
                AgentCompactTrailingHost(context: context, widgetDirection: widgetDirection)
            } minimal: {
                AgentCompactMinimalHost(context: context)
            }
            .keylineTint(AgentDynamicIslandStyle.keylineTint(for: context))
            .widgetURL(agentActivityDeepLinkURL(for: context.attributes))
        }
    }
    
    // MARK: - Dynamic Island Subviews
    
    @ViewBuilder
    fileprivate static func standardCompactLeadingView(status: DynamicIslandCompactStatus) -> some View {
        switch status {
        case .stale:
            Image(systemName: "clock")
                .font(.system(size: 16, weight: .medium))
                .foregroundColor(.secondary)
        case .pendingApproval:
            Image(systemName: "exclamationmark.circle.fill")
                .font(.system(size: 18))
                .foregroundColor(AgentDynamicIslandStyle.pendingAmber)
        case .failed:
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: 18))
                .foregroundColor(AgentDynamicIslandStyle.errorRed)
        case .cancelled:
            Image(systemName: "stop.circle.fill")
                .font(.system(size: 16, weight: .medium))
                .foregroundColor(.secondary)
        case .runningTasks:
            Image(systemName: "terminal.fill")
                .font(.system(size: 14))
                .foregroundColor(AgentDynamicIslandStyle.taskCyanIcon)
        case .completed:
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 18))
                .foregroundColor(AgentDynamicIslandStyle.doneGreen)
        case .running:
            Image("AppLogoTransparent")
                .renderingMode(.original)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .frame(width: 22, height: 14)
        }
    }
    
    @ViewBuilder
    fileprivate static func standardCompactTrailingView(status: DynamicIslandCompactStatus) -> some View {
        switch status {
        case .stale:
            Text("等待中")
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundColor(.secondary)
        case .pendingApproval:
            Text("待确认")
                .font(.system(size: 13, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.pendingAmber)
        case .failed:
            Text("失败")
                .font(.system(size: 13, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.errorRed)
        case .cancelled:
            Text("已停止")
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundColor(.secondary)
        case .completed:
            Text("已完成")
                .font(.system(size: 13, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.doneGreen)
        case .runningTasks(let count):
            HStack(spacing: 3) {
                Image(systemName: "bolt.fill")
                    .font(.system(size: 10))
                Text("\(count) 任务")
                    .font(.system(size: 12.5, weight: .bold))
            }
            .foregroundColor(Color(red: 0.35, green: 0.88, blue: 1.0))
        case .running(let stepCount):
            Text("第 \(stepCount) 步")
                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                .foregroundColor(.white)
        }
    }

    /// Limited-width leading view (iOS 27 iPhone Duo side-edge vertical Dynamic Island,
    /// landscape Dynamic Island, or dual-activity width contention): keeps the Multigravity
    /// logo anchored with a crisp color-coded status dot and black halo stroke.
    @ViewBuilder
    fileprivate static func narrowCompactLeadingView(status: DynamicIslandCompactStatus) -> some View {
        let isMuted = (status == .stale || status == .cancelled)
        ZStack(alignment: .bottomTrailing) {
            Image("AppLogoTransparent")
                .renderingMode(.original)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .frame(width: 23, height: 15)
                .opacity(isMuted ? 0.50 : 1.0)

            Circle()
                .fill(AgentDynamicIslandStyle.statusDotColor(for: status))
                .frame(width: 6.5, height: 6.5)
                .overlay(
                    Circle()
                        .stroke(Color.black, lineWidth: 1.4)
                )
                .offset(x: 2.5, y: 2.5)
        }
        .padding(.horizontal, 2)
        .environment(\.layoutDirection, .leftToRight)
    }

    /// Limited-width trailing view: locale-independent ultra-compact metrics and semantic SF
    /// Symbols so narrow vertical pills never clip localized strings (e.g. `Schritt 5` -> `Sc...`).
    @ViewBuilder
    fileprivate static func narrowCompactTrailingView(status: DynamicIslandCompactStatus) -> some View {
        switch status {
        case .stale:
            Image(systemName: "clock")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(AgentDynamicIslandStyle.staleGray)
        case .cancelled:
            Image(systemName: "stop.circle.fill")
                .font(.system(size: 15, weight: .semibold))
                .foregroundColor(AgentDynamicIslandStyle.staleGray)
        case .pendingApproval:
            Image(systemName: "exclamationmark.circle.fill")
                .font(.system(size: 16, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.pendingAmber)
        case .failed:
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: 16, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.errorRed)
        case .completed:
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 16, weight: .bold))
                .foregroundColor(AgentDynamicIslandStyle.doneGreen)
        case .runningTasks(let count):
            HStack(spacing: 2) {
                Image(systemName: "bolt.fill")
                    .font(.system(size: 10, weight: .bold))
                Text("\(count)")
                    .font(.system(size: 13, weight: .bold, design: .rounded))
                    .monospacedDigit()
            }
            .foregroundColor(AgentDynamicIslandStyle.taskCyan)
            .lineLimit(1)
            .minimumScaleFactor(0.75)
            .environment(\.layoutDirection, .leftToRight)
            .applyWidgetWesternDigits()
        case .running(let stepCount):
            HStack(spacing: 0.5) {
                Text("#")
                    .font(.system(size: 11, weight: .semibold, design: .rounded))
                    .foregroundColor(AgentDynamicIslandStyle.runningBlue.opacity(0.9))
                Text("\(stepCount)")
                    .font(.system(size: 13, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(.white)
            }
            .lineLimit(1)
            .minimumScaleFactor(0.72)
            .environment(\.layoutDirection, .leftToRight)
            .applyWidgetWesternDigits()
        }
    }
    
    @ViewBuilder
    private static func expandedTrailingView(context: ActivityViewContext<AgentActivityAttributes>) -> some View {
        if LiveActivityStalePolicy.isStaleNonTerminal(isStale: context.isStale, status: context.state.status) {
            Text("等待中")
                .font(.system(size: 11.5, weight: .bold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundColor(Color.white.opacity(0.75))
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color.white.opacity(0.14))
                .cornerRadius(5)
        } else if context.state.hasPendingAction {
            Text("待审批")
                .font(.system(size: 11.5, weight: .bold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundColor(.orange)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color.orange.opacity(0.25))
                .cornerRadius(5)
        } else if context.state.runningTaskCount > 0 {
            Text("\(context.state.runningTaskCount) 任务运行中")
                .font(.system(size: 11, weight: .bold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundColor(.cyan)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color.cyan.opacity(0.25))
                .cornerRadius(5)
        } else {
            let badge = Self.expandedStatusBadgeStyle(for: context.state.status)
            Text(badge.label)
                .font(.system(size: 11.5, weight: .bold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundColor(badge.fg)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(badge.bg)
                .cornerRadius(5)
        }
    }

    private static func expandedStatusBadgeStyle(for status: String) -> (label: String, fg: Color, bg: Color) {
        switch status.uppercased() {
        case "COMPLETED":
            return (String(localized: "已完成"), AgentDynamicIslandStyle.doneGreen, Color.green.opacity(0.25))
        case "FAILED":
            return (String(localized: "失败"), AgentDynamicIslandStyle.errorRed, Color.red.opacity(0.25))
        case "CANCELLED":
            return (String(localized: "已停止"), Color.white.opacity(0.75), Color.white.opacity(0.14))
        case "RUNNING", "TASK_RUNNING":
            return (String(localized: "Agent 执行中"), Color(red: 0.6, green: 0.72, blue: 1.0), Color.indigo.opacity(0.25))
        default:
            return (String(localized: "已就绪"), .green, Color.green.opacity(0.25))
        }
    }
}

// MARK: - Dynamic Island Compact Hosts & Semantic Palette (Option B)

private enum AgentDynamicIslandStyle {
    static let runningGreen = Color(red: 0.20, green: 0.85, blue: 0.52)
    static let runningBlue  = Color(red: 0.38, green: 0.58, blue: 0.98)
    static let taskCyan     = Color(red: 0.18, green: 0.84, blue: 0.98)
    static let taskCyanIcon = Color(red: 0.0,  green: 0.65, blue: 0.90)
    static let pendingAmber = Color(red: 1.0,  green: 0.62, blue: 0.16)
    static let errorRed     = Color(red: 0.98, green: 0.34, blue: 0.34)
    static let doneGreen    = Color(red: 0.22, green: 0.86, blue: 0.50)
    static let staleGray    = Color.white.opacity(0.50)

    static func compactStatus(for context: ActivityViewContext<AgentActivityAttributes>) -> DynamicIslandCompactStatus {
        DynamicIslandCompactStatus.resolve(
            isStale: context.isStale,
            status: context.state.status,
            hasPendingAction: context.state.hasPendingAction,
            runningTaskCount: context.state.runningTaskCount,
            stepCount: context.state.stepCount
        )
    }

    static func statusDotColor(for status: DynamicIslandCompactStatus) -> Color {
        switch status {
        case .stale, .cancelled:
            return staleGray
        case .pendingApproval:
            return pendingAmber
        case .failed:
            return errorRed
        case .completed:
            return doneGreen
        case .runningTasks:
            return taskCyan
        case .running:
            return runningGreen
        }
    }

    static func keylineTint(for context: ActivityViewContext<AgentActivityAttributes>) -> Color {
        switch compactStatus(for: context) {
        case .stale, .cancelled:
            return Color.white.opacity(0.28)
        case .pendingApproval:
            return pendingAmber
        case .failed:
            return errorRed
        case .completed:
            return doneGreen
        case .runningTasks:
            return taskCyan
        case .running:
            return runningBlue
        }
    }
}

private struct AgentCompactLeadingHost: View {
    let context: ActivityViewContext<AgentActivityAttributes>

    var body: some View {
        let status = AgentDynamicIslandStyle.compactStatus(for: context)
        #if compiler(>=6.4.4)
        if #available(iOS 27.0, *) {
            AgentCompactLeadingAdaptive(status: status)
        } else {
            AgentActivityWidgetLegacy.standardCompactLeadingView(status: status)
        }
        #else
        AgentActivityWidgetLegacy.standardCompactLeadingView(status: status)
        #endif
    }
}

#if compiler(>=6.4.4)
@available(iOS 27.0, *)
private struct AgentCompactLeadingAdaptive: View {
    let status: DynamicIslandCompactStatus
    @Environment(\.isDynamicIslandLimitedInWidth) private var isLimitedInWidth

    var body: some View {
        if isLimitedInWidth {
            AgentActivityWidgetLegacy.narrowCompactLeadingView(status: status)
        } else {
            AgentActivityWidgetLegacy.standardCompactLeadingView(status: status)
        }
    }
}
#endif

private struct AgentCompactTrailingHost: View {
    let context: ActivityViewContext<AgentActivityAttributes>
    let widgetDirection: LayoutDirection

    var body: some View {
        let status = AgentDynamicIslandStyle.compactStatus(for: context)
        #if compiler(>=6.4.4)
        if #available(iOS 27.0, *) {
            AgentCompactTrailingAdaptive(status: status, widgetDirection: widgetDirection)
        } else {
            AgentActivityWidgetLegacy.standardCompactTrailingView(status: status)
                .environment(\.layoutDirection, widgetDirection)
                .applyWidgetWesternDigits()
        }
        #else
        AgentActivityWidgetLegacy.standardCompactTrailingView(status: status)
            .environment(\.layoutDirection, widgetDirection)
            .applyWidgetWesternDigits()
        #endif
    }
}

#if compiler(>=6.4.4)
@available(iOS 27.0, *)
private struct AgentCompactTrailingAdaptive: View {
    let status: DynamicIslandCompactStatus
    let widgetDirection: LayoutDirection
    @Environment(\.isDynamicIslandLimitedInWidth) private var isLimitedInWidth

    var body: some View {
        if isLimitedInWidth {
            AgentActivityWidgetLegacy.narrowCompactTrailingView(status: status)
        } else {
            AgentActivityWidgetLegacy.standardCompactTrailingView(status: status)
                .environment(\.layoutDirection, widgetDirection)
                .applyWidgetWesternDigits()
        }
    }
}
#endif

private struct AgentCompactMinimalHost: View {
    let context: ActivityViewContext<AgentActivityAttributes>

    var body: some View {
        AgentCompactLeadingHost(context: context)
    }
}

// MARK: - Dynamic Island Expanded Subviews (Privacy-Aware)

private struct AgentExpandedLeadingView: View {
    let context: ActivityViewContext<AgentActivityAttributes>

    private var shouldHideSummary: Bool {
        currentLiveActivitySummaryVisibility().hidesDynamicIslandDetails
    }

    var body: some View {
        HStack(spacing: 8) {
            if LiveActivityStalePolicy.isStaleNonTerminal(isStale: context.isStale, status: context.state.status) {
                Image(systemName: "clock")
                    .font(.system(size: 17, weight: .medium))
                    .foregroundColor(.secondary)
            } else if context.state.hasPendingAction {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 19))
                    .foregroundColor(.orange)
            } else if context.state.runningTaskCount > 0 {
                Image(systemName: "terminal.fill")
                    .font(.system(size: 15))
                    .foregroundColor(Color(red: 0.0, green: 0.65, blue: 0.9))
            } else if context.state.status == "COMPLETED" {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 19))
                    .foregroundColor(.green)
            } else {
                Image("AppLogoTransparent")
                    .renderingMode(.original)
                    .resizable()
                    .aspectRatio(contentMode: .fit)
                    .frame(width: 24, height: 15)
            }
            
            Text(shouldHideSummary ? "Multigravity Agent" : resolvedTitle(context: context))
                .font(.system(size: 15, weight: .bold))
                .foregroundColor(.white)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .allowsTightening(true)
        }
        .padding(.leading, 4)
    }
}

private struct LiveActivityTimeBadge: View {
    let state: AgentActivityAttributes.ContentState
    let color: Color
    let alignment: Alignment
    let shadowColor: Color?
    let isStale: Bool

    init(
        state: AgentActivityAttributes.ContentState,
        color: Color,
        alignment: Alignment = .leading,
        shadowColor: Color? = nil,
        isStale: Bool = false
    ) {
        self.state = state
        self.color = color
        self.alignment = alignment
        self.shadowColor = shadowColor
        self.isStale = isStale
    }

    var body: some View {
        if LiveActivityStalePolicy.shouldShowLiveTimer(
            isStale: isStale,
            isActiveRunningState: state.isActiveRunningState
        ), let startDate = state.startedAt {
            let isOverHour = Date().timeIntervalSince(startDate) >= 3600
            Text(isOverHour ? "0:00:00" : "00:00")
                .font(.system(size: 11.5))
                .monospacedDigit()
                .hidden()
                .overlay(
                    Text(startDate, style: .timer)
                        .font(.system(size: 11.5))
                        .monospacedDigit()
                        .foregroundColor(color)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .shadow(color: shadowColor ?? .clear, radius: shadowColor == nil ? 0 : 1.2, x: 0, y: shadowColor == nil ? 0 : 0.5)
                        .applyWidgetWesternDigits()
                        .environment(\.layoutDirection, .leftToRight),
                    alignment: alignment
                )
        } else {
            Text(state.lastUpdated, style: .relative)
                .font(.system(size: 11.5))
                .foregroundColor(color)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .shadow(color: shadowColor ?? .clear, radius: shadowColor == nil ? 0 : 1.2, x: 0, y: shadowColor == nil ? 0 : 0.5)
                .applyWidgetWesternDigits()
        }
    }
}

private struct AgentExpandedBottomView: View {
    let context: ActivityViewContext<AgentActivityAttributes>

    private var shouldHideSummary: Bool {
        currentLiveActivitySummaryVisibility().hidesDynamicIslandDetails
    }

    private var showStopButton: Bool {
        currentLiveActivityShowStopButton()
    }

    private var showApprovalButtons: Bool {
        currentLiveActivityShowApprovalButtons()
    }

    private var isStaleNonTerminal: Bool {
        LiveActivityStalePolicy.isStaleNonTerminal(isStale: context.isStale, status: context.state.status)
    }

    private var showInteractiveActions: Bool {
        LiveActivityStalePolicy.shouldShowInteractiveActions(isStale: context.isStale, status: context.state.status)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text("当前第 \(context.state.stepCount) 步")
                    .font(.system(size: 11.5, weight: .bold, design: .monospaced))
                    .foregroundColor(Color(red: 0.45, green: 0.75, blue: 1.0))
                Spacer()
                LiveActivityTimeBadge(
                    state: context.state,
                    color: .secondary,
                    alignment: .trailing,
                    isStale: context.isStale
                )
            }
            
            if shouldHideSummary {
                let iconInfo = hiddenLiveActivitySummaryIcon(for: context.state, isDark: true, isStale: context.isStale)
                HStack(alignment: .center, spacing: 6) {
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(iconInfo.color)
                    Text(hiddenLiveActivitySummaryText(for: context.state, isStale: context.isStale))
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(Color.white.opacity(0.75))
                        .lineLimit(1)
                }
                .padding(.vertical, 2)
            } else if !isStaleNonTerminal && context.state.runningTaskCount > 0 {
                let islandTasks: [AgentTaskSnapshot] = !context.state.runningTasks.isEmpty
                    ? Array(context.state.runningTasks.prefix(2))
                    : [AgentTaskSnapshot(id: "fallback", title: context.state.activeTaskTitle ?? String(localized: "后台任务"), command: context.state.activeTaskCommand)]
                
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(islandTasks) { task in
                        HStack(spacing: 6) {
                            Image(systemName: task.isWaiting ? "hourglass" : "terminal.fill")
                                .font(.system(size: 10))
                                .foregroundColor(task.isWaiting ? .orange : .cyan)
                            
                            if let cmd = task.command, !cmd.isEmpty {
                                Text(redactLiveActivityCommand(cmd))
                                    .font(.system(size: 11, design: .monospaced))
                                    .lineLimit(1)
                                    .foregroundColor(.cyan.opacity(0.95))
                            } else {
                                Text(task.title)
                                    .font(.system(size: 11))
                                    .lineLimit(1)
                                    .foregroundColor(.white)
                            }
                            
                            Spacer()
                        }
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3.5)
                        .background(Color.white.opacity(0.1))
                        .cornerRadius(5)
                    }
                    
                    let islandRemaining = max(0, context.state.runningTaskCount - islandTasks.count)
                    if islandRemaining > 0 {
                        HStack {
                            Spacer()
                            Text("+\(islandRemaining) 个任务排队中")
                                .font(.system(size: 9.5, weight: .medium))
                                .foregroundColor(.secondary)
                        }
                    }
                }
            } else {
                HStack(alignment: .top, spacing: 6) {
                    let iconInfo = isStaleNonTerminal
                        ? (name: "clock", color: Color.white.opacity(0.68))
                        : dynamicActionIcon(for: context.state.latestAction, hasPendingAction: context.state.hasPendingAction, hasRunningTasks: false)
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(iconInfo.color)
                        .padding(.top, 1)
                    
                    let displayAction = LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: context.isStale, status: context.state.status)
                        ? String(localized: "点击打开 App 同步最近活跃对话与任务状态")
                        : context.state.latestAction
                    Text(renderMarkdownText(displayAction, defaultColor: isStaleNonTerminal ? Color.white.opacity(0.72) : Color.white.opacity(0.92), isDark: true))
                        .font(.system(size: 13, weight: .medium))
                        .lineLimit(2)
                        .lineSpacing(2)
                }
                .padding(.vertical, 2)
            }
            
            if showInteractiveActions && context.state.hasPendingAction {
                if showApprovalButtons {
                    if context.state.requiresInAppReview || shouldHideSummary {
                        HStack(spacing: 5) {
                            Image(systemName: "arrow.up.forward.app")
                                .font(.system(size: 10.5, weight: .semibold))
                            Text("轻点进入 App 查看详情并确认")
                                .font(.system(size: 11.5, weight: .semibold))
                        }
                        .foregroundColor(.orange)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 5)
                        .background(Color.orange.opacity(0.18))
                        .clipShape(Capsule())
                        .padding(.top, 2)
                    } else {
                        let stepIdx = context.state.pendingStepIndex ?? -1
                        let actionKind = context.state.pendingActionKind ?? ""
                        HStack(spacing: 8) {
                            Button(intent: ApproveAgentActionIntent(cascadeId: context.attributes.cascadeId, expectedStepIndex: stepIdx, gatewayId: context.attributes.gatewayId ?? "", expectedActionKind: actionKind)) {
                                HStack(spacing: 4) {
                                    Image(systemName: "checkmark")
                                        .font(.system(size: 10, weight: .bold))
                                    Text("允许")
                                        .font(.system(size: 11.5, weight: .bold))
                                }
                                .foregroundColor(.white)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 5)
                                .background(Color.green.opacity(0.82))
                                .clipShape(Capsule())
                            }
                            .buttonStyle(.plain)
                            
                            Button(intent: RejectAgentActionIntent(cascadeId: context.attributes.cascadeId, expectedStepIndex: stepIdx, gatewayId: context.attributes.gatewayId ?? "", expectedActionKind: actionKind)) {
                                HStack(spacing: 4) {
                                    Image(systemName: "xmark")
                                        .font(.system(size: 10, weight: .bold))
                                    Text("拒绝")
                                        .font(.system(size: 11.5, weight: .bold))
                                }
                                .foregroundColor(.white)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 5)
                                .background(Color.red.opacity(0.75))
                                .clipShape(Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.top, 2)
                    }
                }
            } else if showInteractiveActions && context.state.status == "RUNNING" {
                if showStopButton {
                    HStack {
                        Spacer()
                        Button(intent: StopAgentRunIntent(cascadeId: context.attributes.cascadeId, gatewayId: context.attributes.gatewayId ?? "")) {
                            HStack(spacing: 4) {
                                Image(systemName: "stop.fill")
                                    .font(.system(size: 8.5, weight: .bold))
                                    .foregroundColor(Color(red: 1.0, green: 0.34, blue: 0.32))
                                Text("停止")
                                    .font(.system(size: 11, weight: .bold))
                                    .foregroundColor(Color(red: 1.0, green: 0.92, blue: 0.92))
                                    .lineLimit(1)
                            }
                            .fixedSize(horizontal: true, vertical: false)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 4.5)
                            .background(
                                Capsule()
                                    .fill(Color(red: 0.44, green: 0.08, blue: 0.10).opacity(0.76))
                            )
                            .overlay(
                                Capsule()
                                    .strokeBorder(Color(red: 1.0, green: 0.42, blue: 0.40).opacity(0.78), lineWidth: 1.0)
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 4)
    }
}

// MARK: - Activity Family Router (iPhone Lock Screen vs CarPlay / Apple Watch .small)

@available(iOS 18.0, *)
private struct AgentActivityPresentationView: View {
    let context: ActivityViewContext<AgentActivityAttributes>
    @Environment(\.activityFamily) private var activityFamily

    var body: some View {
        switch activityFamily {
        case .small:
            AgentSmallActivityView(context: context)
        default:
            AgentLockScreenView(context: context)
        }
    }
}

/// Glancable 2-row high-contrast Live Activity view shared by CarPlay Dashboard (iOS 26+)
/// and Apple Watch Smart Stack. Pure informational (no interactive buttons for driving safety).
private struct AgentSmallActivityView: View {
    let context: ActivityViewContext<AgentActivityAttributes>
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.isLuminanceReduced) private var isLuminanceReduced

    private var shouldHideSummary: Bool {
        currentLiveActivitySummaryVisibility().hidesLockScreenDetails
    }

    private var isDark: Bool { colorScheme == .dark || isLuminanceReduced }

    private var primaryColor: Color {
        isDark ? Color(red: 0.98, green: 0.98, blue: 0.99) : Color(red: 0.08, green: 0.09, blue: 0.12)
    }

    private var secondaryColor: Color {
        isDark ? Color(red: 0.86, green: 0.88, blue: 0.92) : Color(red: 0.22, green: 0.24, blue: 0.29)
    }

    private var accentColor: Color {
        isDark ? Color(red: 0.45, green: 0.72, blue: 1.0) : Color(red: 0.12, green: 0.36, blue: 0.88)
    }

    private var isStaleNonTerminal: Bool {
        LiveActivityStalePolicy.isStaleNonTerminal(isStale: context.isStale, status: context.state.status)
    }

    private var statusBadgeLabel: String {
        if isStaleNonTerminal {
            return String(localized: "等待中")
        }
        if context.state.hasPendingAction {
            return String(localized: "待审批")
        }
        switch context.state.status {
        case "COMPLETED":
            return String(localized: "已完成")
        case "FAILED":
            return String(localized: "失败")
        case "CANCELLED":
            return String(localized: "已停止")
        default:
            return String(localized: "第 \(context.state.stepCount) 步", locale: widgetWesternDigitLocale())
        }
    }

    private var statusBadgeColor: Color {
        if isStaleNonTerminal {
            return .secondary
        }
        if context.state.hasPendingAction {
            return .orange
        }
        switch context.state.status {
        case "COMPLETED":
            return Color(red: 0.20, green: 0.78, blue: 0.40)
        case "FAILED":
            return .red
        case "CANCELLED":
            return .secondary
        default:
            return accentColor
        }
    }

    private var detailText: String {
        if LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: context.isStale, status: context.state.status) {
            return String(localized: "点击打开 App 同步最近活跃对话与任务状态")
        }
        let trimmedAction = context.state.latestAction.trimmingCharacters(in: .whitespacesAndNewlines)
        if context.state.hasPendingAction {
            if !trimmedAction.isEmpty {
                return trimmedAction
            }
            return String(localized: "请在手机上确认审批")
        }
        if context.state.runningTaskCount > 0 {
            let taskTitle = (context.state.activeTaskTitle ?? context.state.runningTasks.first?.title ?? "")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            if !taskTitle.isEmpty {
                if context.state.runningTaskCount > 1 {
                    return "\(taskTitle) (+\(context.state.runningTaskCount - 1))"
                }
                return taskTitle
            }
        }
        if !trimmedAction.isEmpty {
            return trimmedAction
        }
        if context.state.status == "COMPLETED" {
            return String(localized: "任务已完成 · 共 \(context.state.stepCount) 步", locale: widgetWesternDigitLocale())
        }
        return String(localized: "正在执行第 \(context.state.stepCount) 步", locale: widgetWesternDigitLocale())
    }

    @ViewBuilder
    private var leadingIcon: some View {
        if isStaleNonTerminal {
            Image(systemName: "clock")
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(.secondary)
        } else if context.state.hasPendingAction {
            Image(systemName: "exclamationmark.circle.fill")
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(.orange)
        } else if context.state.status == "COMPLETED" {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(Color(red: 0.20, green: 0.78, blue: 0.40))
        } else if context.state.status == "FAILED" {
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: 16, weight: .semibold))
                .foregroundColor(.red)
        } else {
            Image("AppLogoTransparent")
                .renderingMode(.original)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .frame(width: 20, height: 14)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            // Row 1: Brand/status icon + Conversation Title + Step/Status pill
            HStack(alignment: .center, spacing: 6) {
                leadingIcon

                Text(shouldHideSummary ? "Multigravity Agent" : resolvedTitle(context: context))
                    .font(.system(size: 14.5, weight: .bold))
                    .foregroundColor(primaryColor)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)

                Spacer(minLength: 4)

                Text(statusBadgeLabel)
                    .font(.system(size: 11.5, weight: .bold, design: .rounded))
                    .foregroundColor(statusBadgeColor)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2.5)
                    .background(statusBadgeColor.opacity(isDark ? 0.22 : 0.14))
                    .clipShape(Capsule())
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }

            // Row 2: Concrete current step / active background task (up to 2 lines, high legibility)
            if shouldHideSummary {
                HStack(alignment: .center, spacing: 6) {
                    let iconInfo = hiddenLiveActivitySummaryIcon(for: context.state, isDark: isDark, isStale: context.isStale)
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(iconInfo.color)

                    Text(hiddenLiveActivitySummaryText(for: context.state, isStale: context.isStale))
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(secondaryColor)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                }
            } else {
                HStack(alignment: .top, spacing: 6) {
                    let iconInfo = isStaleNonTerminal
                        ? (name: "clock", color: secondaryColor)
                        : dynamicActionIcon(
                            for: detailText,
                            hasPendingAction: context.state.hasPendingAction,
                            hasRunningTasks: context.state.runningTaskCount > 0,
                            isDark: isDark
                        )
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(iconInfo.color)
                        .padding(.top, 2)

                    Text(renderMarkdownText(detailText, defaultColor: secondaryColor, isDark: isDark))
                        .font(.system(size: 13.5, weight: .medium))
                        .lineLimit(2)
                        .lineSpacing(1.5)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
    }
}

// MARK: - Lock Screen Live Activity View (Unified Pure Liquid Glass)

struct AgentLockScreenView: View {
    let context: ActivityViewContext<AgentActivityAttributes>
    @Environment(\.isLuminanceReduced) private var isLuminanceReduced

    private var shouldHideSummary: Bool {
        currentLiveActivitySummaryVisibility().hidesLockScreenDetails
    }

    private var showStopButton: Bool {
        currentLiveActivityShowStopButton()
    }

    private var showApprovalButtons: Bool {
        currentLiveActivityShowApprovalButtons()
    }

    private var isStaleNonTerminal: Bool {
        LiveActivityStalePolicy.isStaleNonTerminal(isStale: context.isStale, status: context.state.status)
    }

    private var showInteractiveActions: Bool {
        LiveActivityStalePolicy.shouldShowInteractiveActions(isStale: context.isStale, status: context.state.status)
    }

    /// Always uses the high-contrast luminous dark-glass foreground palette over
    /// `.activityBackgroundTint(.clear)` Liquid Glass (iOS 26+) / translucent dark frosted
    /// platter (iOS 18), ensuring Light, Dark, and Always-On `chronod` archives are 100%
    /// identical and never leak a white platter edge in collapsed Lock Screen stacks.
    private var isDark: Bool { true }

    // MARK: - Semantic Colors (Tuned for Clear Liquid Glass over Light & Dark Wallpapers)

    private var titleColor: Color {
        isLuminanceReduced ? Color.white.opacity(0.88) : Color.white
    }

    private var actionTextColor: Color {
        isLuminanceReduced ? Color.white.opacity(0.80) : Color.white.opacity(0.94)
    }

    private var accentColor: Color {
        Color(red: 0.62, green: 0.80, blue: 1.0)
    }

    private var secondaryTextColor: Color {
        isLuminanceReduced ? Color.white.opacity(0.62) : Color.white.opacity(0.76)
    }

    private var textShadowColor: Color {
        Color.black.opacity(0.28)
    }
    
    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            // 1. Left Avatar / Brand Badge (JD Delivery Style 44x44)
            avatarBadge
            
            // 2. Center-Right Main Info Column
            VStack(alignment: .leading, spacing: 5) {
                // Headline row: Title + Status Capsule
                HStack(alignment: .center, spacing: 8) {
                    Text(shouldHideSummary ? "Multigravity Agent" : resolvedTitle(context: context))
                        .font(.system(size: 16, weight: .bold))
                        .foregroundColor(titleColor)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .shadow(color: textShadowColor, radius: 1.5, x: 0, y: 0.5)
                    
                    Spacer(minLength: 6)
                    
                    statusBadge
                }
                
                // Middle row: Current Action / Subtask
                if shouldHideSummary {
                    let iconInfo = hiddenLiveActivitySummaryIcon(for: context.state, isDark: isDark, isStale: context.isStale)
                    HStack(alignment: .center, spacing: 6) {
                        Image(systemName: iconInfo.name)
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(iconInfo.color)
                        
                        Text(hiddenLiveActivitySummaryText(for: context.state, isStale: context.isStale))
                            .font(.system(size: 13, weight: .medium))
                            .foregroundColor(secondaryTextColor)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                            .shadow(color: textShadowColor, radius: 1.2, x: 0, y: 0.5)
                    }
                    .padding(.vertical, 2)
                } else if !isStaleNonTerminal && context.state.runningTaskCount > 0 {
                    compositeRunningTasksBlock
                } else {
                    HStack(alignment: .top, spacing: 6) {
                        let iconInfo = isStaleNonTerminal
                            ? (name: "clock", color: secondaryTextColor)
                            : dynamicActionIcon(for: context.state.latestAction, hasPendingAction: context.state.hasPendingAction, hasRunningTasks: false, isDark: isDark)
                        Image(systemName: iconInfo.name)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(iconInfo.color)
                            .padding(.top, 1.5)
                        
                        let displayAction = LiveActivityStalePolicy.shouldShowStaleSyncPrompt(isStale: context.isStale, status: context.state.status)
                            ? String(localized: "点击打开 App 同步最近活跃对话与任务状态")
                            : context.state.latestAction
                        Text(renderMarkdownText(displayAction, defaultColor: isStaleNonTerminal ? secondaryTextColor : actionTextColor, isDark: isDark))
                            .font(.system(size: 13.5, weight: .medium))
                            .lineLimit(2)
                            .lineSpacing(2)
                            .shadow(color: textShadowColor, radius: 1.2, x: 0, y: 0.5)
                    }
                    .padding(.vertical, 1)
                }
                
                // Footer row: Step Count + Elapsed Time + Task count
                HStack(spacing: 6) {
                    Text("当前第 \(context.state.stepCount) 步")
                        .font(.system(size: 11.5, weight: .bold, design: .monospaced))
                        .foregroundColor(accentColor)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .fixedSize(horizontal: true, vertical: false)
                        .shadow(color: textShadowColor, radius: 1.2, x: 0, y: 0.5)
                    
                    Text("·")
                        .font(.system(size: 11.5))
                        .foregroundColor(secondaryTextColor)
                    
                    LiveActivityTimeBadge(
                        state: context.state,
                        color: secondaryTextColor,
                        alignment: .leading,
                        shadowColor: textShadowColor,
                        isStale: context.isStale
                    )
                    
                    if !isStaleNonTerminal && context.state.runningTaskCount > 0 {
                        Text("·")
                            .font(.system(size: 11.5))
                            .foregroundColor(secondaryTextColor)
                        Text("\(context.state.runningTaskCount) 个任务")
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(secondaryTextColor)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                            .shadow(color: textShadowColor, radius: 1.2, x: 0, y: 0.5)
                    }
                    
                    Spacer(minLength: 4)
                    
                    if showInteractiveActions && context.state.hasPendingAction {
                        if showApprovalButtons {
                            if context.state.requiresInAppReview || shouldHideSummary {
                                HStack(spacing: 3) {
                                    Image(systemName: "arrow.up.forward.app")
                                        .font(.system(size: 9.5, weight: .semibold))
                                    Text("进 App 确认")
                                        .font(.system(size: 10.5, weight: .bold))
                                        .lineLimit(1)
                                        .minimumScaleFactor(0.8)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(2)
                                .foregroundColor(Color(red: 1.0, green: 0.78, blue: 0.42))
                                .padding(.horizontal, 9)
                                .padding(.vertical, 3.5)
                                .background(Color(red: 0.28, green: 0.14, blue: 0.02).opacity(0.60))
                                .clipShape(Capsule())
                            } else {
                                let stepIdx = context.state.pendingStepIndex ?? -1
                                let actionKind = context.state.pendingActionKind ?? ""
                                HStack(spacing: 6) {
                                    Button(intent: ApproveAgentActionIntent(cascadeId: context.attributes.cascadeId, expectedStepIndex: stepIdx, gatewayId: context.attributes.gatewayId ?? "", expectedActionKind: actionKind)) {
                                        Text("允许")
                                            .font(.system(size: 11, weight: .bold))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.8)
                                            .fixedSize(horizontal: true, vertical: false)
                                            .foregroundColor(.white)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 3.5)
                                            .background(Color(red: 0.12, green: 0.68, blue: 0.34))
                                            .clipShape(Capsule())
                                    }
                                    .buttonStyle(.plain)
                                    
                                    Button(intent: RejectAgentActionIntent(cascadeId: context.attributes.cascadeId, expectedStepIndex: stepIdx, gatewayId: context.attributes.gatewayId ?? "", expectedActionKind: actionKind)) {
                                        Text("拒绝")
                                            .font(.system(size: 11, weight: .bold))
                                            .lineLimit(1)
                                            .minimumScaleFactor(0.8)
                                            .fixedSize(horizontal: true, vertical: false)
                                            .foregroundColor(Color(red: 1.0, green: 0.64, blue: 0.64))
                                            .padding(.horizontal, 9)
                                            .padding(.vertical, 3.5)
                                            .background(Color(red: 0.32, green: 0.06, blue: 0.08).opacity(0.64))
                                            .clipShape(Capsule())
                                    }
                                    .buttonStyle(.plain)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(2)
                            }
                        }
                    } else if showInteractiveActions && context.state.status == "RUNNING" {
                        if showStopButton {
                            Button(intent: StopAgentRunIntent(cascadeId: context.attributes.cascadeId, gatewayId: context.attributes.gatewayId ?? "")) {
                                HStack(spacing: 4) {
                                    Image(systemName: "stop.fill")
                                        .font(.system(size: 8.5, weight: .bold))
                                        .foregroundColor(Color(red: 1.0, green: 0.34, blue: 0.32))
                                    Text("停止")
                                        .font(.system(size: 11, weight: .bold))
                                        .foregroundColor(Color(red: 1.0, green: 0.92, blue: 0.92))
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 4.5)
                                .background(
                                    Capsule()
                                        .fill(Color(red: 0.44, green: 0.08, blue: 0.10).opacity(0.76))
                                )
                                .overlay(
                                    Capsule()
                                        .strokeBorder(Color(red: 1.0, green: 0.42, blue: 0.40).opacity(0.78), lineWidth: 1.0)
                                )
                                .shadow(color: Color.black.opacity(0.28), radius: 3, x: 0, y: 1.5)
                            }
                            .buttonStyle(.plain)
                            .layoutPriority(2)
                        }
                    }
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .mgyLiveActivityLiquidGlassPlatter()
    }
    
    // MARK: - Avatar Badge (Frameless Floating Logo)
    @ViewBuilder
    private var avatarBadge: some View {
        ZStack {
            if isStaleNonTerminal {
                Image("AppLogoTransparent")
                    .renderingMode(.original)
                    .resizable()
                    .aspectRatio(contentMode: .fit)
                    .frame(width: 40, height: 26)
                    .opacity(0.7)
                    .shadow(color: Color.black.opacity(0.22), radius: 2, x: 0, y: 1)
            } else if context.state.hasPendingAction {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 26))
                    .foregroundColor(.orange)
                    .shadow(color: textShadowColor, radius: 2, x: 0, y: 1)
            } else if context.state.status == "COMPLETED" {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 26))
                    .foregroundColor(Color(red: 0.48, green: 0.96, blue: 0.60))
                    .shadow(color: textShadowColor, radius: 2, x: 0, y: 1)
            } else if context.state.status == "FAILED" {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 26))
                    .foregroundColor(Color(red: 1.0, green: 0.42, blue: 0.42))
                    .shadow(color: textShadowColor, radius: 2, x: 0, y: 1)
            } else if context.state.status == "CANCELLED" {
                Image(systemName: "stop.circle.fill")
                    .font(.system(size: 24))
                    .foregroundColor(Color.white.opacity(0.76))
                    .shadow(color: textShadowColor, radius: 2, x: 0, y: 1)
            } else {
                Image("AppLogoTransparent")
                    .renderingMode(.original)
                    .resizable()
                    .aspectRatio(contentMode: .fit)
                    .frame(width: 40, height: 26)
                    .shadow(color: Color.black.opacity(0.22), radius: 2, x: 0, y: 1)
            }
        }
        .frame(width: 44, height: 44)
    }
    
    // MARK: - Status Badge
    @ViewBuilder
    private var statusBadge: some View {
        if isStaleNonTerminal {
            Text("等待中")
                .font(.system(size: 11.5, weight: .bold))
                .foregroundColor(Color.white.opacity(0.78))
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color.white.opacity(0.14))
                .cornerRadius(5)
        } else if context.state.hasPendingAction {
            Text("待审批")
                .font(.system(size: 11.5, weight: .bold))
                .foregroundColor(Color(red: 1.0, green: 0.78, blue: 0.42))
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color(red: 0.28, green: 0.14, blue: 0.02).opacity(0.58))
                .cornerRadius(5)
        } else if context.state.runningTaskCount > 0 {
            Text("\(context.state.runningTaskCount) 任务运行中")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.42, green: 0.88, blue: 1.0))
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Color(red: 0.04, green: 0.20, blue: 0.30).opacity(0.58))
                .cornerRadius(5)
        } else {
            let badge = lockScreenStatusBadgeStyle(for: context.state.status)
            Text(badge.label)
                .font(.system(size: 11.5, weight: .bold))
                .foregroundColor(badge.fg)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(badge.bg)
                .cornerRadius(5)
        }
    }

    private func lockScreenStatusBadgeStyle(for status: String) -> (label: String, fg: Color, bg: Color) {
        switch status.uppercased() {
        case "COMPLETED":
            return (String(localized: "已完成"), Color(red: 0.48, green: 0.96, blue: 0.60), Color(red: 0.04, green: 0.22, blue: 0.11).opacity(0.58))
        case "FAILED":
            return (String(localized: "失败"), Color(red: 1.0, green: 0.56, blue: 0.56), Color(red: 0.32, green: 0.06, blue: 0.08).opacity(0.62))
        case "CANCELLED":
            return (String(localized: "已停止"), Color.white.opacity(0.78), Color.white.opacity(0.14))
        case "RUNNING", "TASK_RUNNING":
            return (String(localized: "Agent 执行中"), Color(red: 0.68, green: 0.80, blue: 1.0), Color(red: 0.10, green: 0.14, blue: 0.34).opacity(0.58))
        default:
            return (String(localized: "已就绪"), Color(red: 0.48, green: 0.96, blue: 0.60), Color(red: 0.04, green: 0.22, blue: 0.11).opacity(0.58))
        }
    }
    
    // MARK: - Composite Running Tasks + Agent Action Block
    @ViewBuilder
    private var compositeRunningTasksBlock: some View {
        let displayedTask: AgentTaskSnapshot = context.state.runningTasks.first
            ?? AgentTaskSnapshot(id: "fallback", title: context.state.activeTaskTitle ?? String(localized: "后台任务"), command: context.state.activeTaskCommand)
        let extraCount = max(0, context.state.runningTaskCount - 1)
        
        VStack(alignment: .leading, spacing: 3.5) {
            // Row 1: Compact Task Chip (Dark-tinted glass recess for crisp command legibility on Clear Liquid Glass)
            HStack(spacing: 5) {
                Image(systemName: displayedTask.isWaiting ? "hourglass" : "terminal.fill")
                    .font(.system(size: 9.5))
                    .foregroundColor(
                        displayedTask.isWaiting
                            ? Color(red: 1.0, green: 0.78, blue: 0.42)
                            : Color(red: 0.42, green: 0.88, blue: 1.0)
                    )
                
                if let cmd = displayedTask.command, !cmd.isEmpty {
                    Text(redactLiveActivityCommand(cmd))
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .lineLimit(1)
                        .foregroundColor(titleColor)
                } else {
                    Text(displayedTask.title)
                        .font(.system(size: 11, weight: .medium))
                        .lineLimit(1)
                        .foregroundColor(titleColor)
                }
                
                Spacer(minLength: 4)
                
                if extraCount > 0 {
                    Text("+\(extraCount)")
                        .font(.system(size: 9, weight: .bold, design: .monospaced))
                        .foregroundColor(Color.white.opacity(0.88))
                        .padding(.horizontal, 4)
                        .padding(.vertical, 1)
                        .background(Color.white.opacity(0.14))
                        .cornerRadius(3)
                }
                
                Text(displayedTask.isWaiting ? String(localized: "等待") : String(localized: "运行中"))
                    .font(.system(size: 9, weight: .bold, design: .monospaced))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(
                        displayedTask.isWaiting
                            ? Color(red: 1.0, green: 0.78, blue: 0.42)
                            : Color(red: 0.42, green: 0.88, blue: 1.0)
                    )
                    .padding(.horizontal, 4.5)
                    .padding(.vertical, 1.5)
                    .background(
                        displayedTask.isWaiting
                            ? Color(red: 0.30, green: 0.16, blue: 0.02).opacity(0.62)
                            : Color(red: 0.04, green: 0.22, blue: 0.32).opacity(0.62)
                    )
                    .cornerRadius(3)
            }
            .padding(.horizontal, 7)
            .padding(.vertical, 3.5)
            .background(Color.black.opacity(0.28))
            .overlay(
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .stroke(Color.white.opacity(0.18), lineWidth: 0.6)
            )
            .cornerRadius(6)
            
            // Row 2: Agent Thought / Action with Markdown
            if !context.state.latestAction.isEmpty {
                HStack(alignment: .center, spacing: 5) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundColor(accentColor)
                    
                    Text(renderMarkdownText(context.state.latestAction, defaultColor: actionTextColor, isDark: isDark))
                        .font(.system(size: 12, weight: .medium))
                        .lineLimit(1)
                        .shadow(color: textShadowColor, radius: 1.2, x: 0, y: 0.5)
                }
                .padding(.leading, 2)
            }
        }
    }
}

// MARK: - Shared Liquid Glass Platter Modifier

extension View {
    /// Unified Lock Screen Live Activity platter shared by Agent & Audio Recording activities:
    /// - iOS 26+: Pure native Liquid Glass (`.activityBackgroundTint(.clear)`, system-managed action foreground)
    ///   with zero opaque inner background so Light, Dark, and Always-On `chronod` archives are 100% identical
    ///   and collapsed Lock Screen stacks never leak a white platter behind dark cards.
    /// - iOS 18 fallback: Unified translucent dark frosted platter so text remains legible without Liquid Glass.
    @ViewBuilder
    func mgyLiveActivityLiquidGlassPlatter() -> some View {
        if #available(iOS 26.0, *) {
            self
                .environment(\.colorScheme, .dark)
                .activityBackgroundTint(.clear)
                .activitySystemActionForegroundColor(nil)
        } else {
            self
                .environment(\.colorScheme, .dark)
                .activityBackgroundTint(Color(red: 0.08, green: 0.09, blue: 0.12).opacity(0.68))
                .activitySystemActionForegroundColor(.white)
        }
    }
}

// MARK: - Helper Functions

private func currentLiveActivitySummaryVisibility() -> LiveActivitySummaryVisibility {
    QuotaWidgetStore.shared.loadLiveActivitySummaryVisibility()
}

private func currentLiveActivityShowStopButton() -> Bool {
    QuotaWidgetStore.shared.loadLiveActivityShowStopButton()
}

private func currentLiveActivityShowApprovalButtons() -> Bool {
    QuotaWidgetStore.shared.loadLiveActivityShowApprovalButtons()
}

private func hiddenLiveActivitySummaryText(
    for state: AgentActivityAttributes.ContentState,
    isStale: Bool = false
) -> String {
    if LiveActivityStalePolicy.isStaleNonTerminal(isStale: isStale, status: state.status) {
        return String(localized: "点击打开 App 同步最近活跃对话与任务状态")
    }
    if state.hasPendingAction {
        return String(localized: "有待确认操作 · 进入 App 处理")
    }
    if state.runningTaskCount > 1 {
        let count = state.runningTaskCount
        return String(localized: "\(count) 个后台任务运行中 · 轻点查看", locale: widgetWesternDigitLocale())
    }
    if state.runningTaskCount == 1 {
        return String(localized: "后台任务运行中 · 轻点查看")
    }
    if state.status == "COMPLETED" {
        return String(localized: "任务已完成 · 轻点查看结果")
    }
    if state.status == "FAILED" || state.status == "CANCELLED" {
        return String(localized: "执行已结束 · 轻点查看详情")
    }
    return String(localized: "任务执行中 · 轻点查看进度")
}

private func hiddenLiveActivitySummaryIcon(
    for state: AgentActivityAttributes.ContentState,
    isDark: Bool,
    isStale: Bool = false
) -> (name: String, color: Color) {
    if LiveActivityStalePolicy.isStaleNonTerminal(isStale: isStale, status: state.status) {
        return ("clock", isDark ? Color.white.opacity(0.68) : Color(red: 0.38, green: 0.41, blue: 0.46))
    }
    if state.hasPendingAction {
        return ("exclamationmark.circle.fill", isDark ? .orange : Color(red: 0.85, green: 0.35, blue: 0.0))
    }
    if state.runningTaskCount > 0 {
        return ("terminal.fill", isDark ? Color(red: 0.20, green: 0.78, blue: 1.0) : Color(red: 0.0, green: 0.44, blue: 0.75))
    }
    if state.status == "COMPLETED" {
        return ("checkmark.circle.fill", isDark ? Color(red: 0.25, green: 0.85, blue: 0.45) : Color(red: 0.08, green: 0.55, blue: 0.25))
    }
    if state.status == "FAILED" || state.status == "CANCELLED" {
        return ("info.circle.fill", isDark ? Color.white.opacity(0.68) : Color(red: 0.38, green: 0.41, blue: 0.46))
    }
    return ("sparkles", isDark ? Color(red: 0.52, green: 0.68, blue: 1.0) : Color(red: 0.14, green: 0.35, blue: 0.88))
}

private func dynamicActionIcon(for text: String, hasPendingAction: Bool, hasRunningTasks: Bool = false, isDark: Bool = true) -> (name: String, color: Color) {
    if hasPendingAction {
        return ("exclamationmark.circle.fill", isDark ? .orange : Color(red: 0.85, green: 0.35, blue: 0.0))
    }
    if hasRunningTasks {
        return ("bolt.fill", isDark ? Color(red: 0.20, green: 0.78, blue: 1.0) : Color(red: 0.0, green: 0.44, blue: 0.75))
    }
    let lower = text.lowercased()
    if lower.contains("error") || lower.contains("fail") || lower.contains("hata") || lower.contains("başarısız") || lower.contains("lỗi") || lower.contains("thất bại") || lower.contains("erro") || lower.contains("falh") || lower.contains("ошибк") || lower.contains("сбой") || lower.contains("не удал") || lower.contains("помилк") || lower.contains("збій") || lower.contains("не вдал") || lower.contains("fallo") || lower.contains("fehler") || lower.contains("fehlgeschlagen") || lower.contains("erreur") || lower.contains("échec") || lower.contains("échou") || lower.contains("gagal") || lower.contains("kesalahan") || lower.contains("galat") || lower.contains("ralat") || lower.contains("tidak berjaya") || lower.contains("fallit") || lower.contains("non riuscit") || lower.contains("błąd") || lower.contains("błęd") || lower.contains("nie powiod") || lower.contains("nie udało") || text.contains("خطأ") || text.contains("فشل") || text.contains("تعذر") || text.contains("שגיא") || text.contains("נכשל") || text.contains("כשל") || text.contains("ผิดพลาด") || text.contains("ล้มเหลว") || text.contains("오류") || text.contains("실패") || text.contains("에러") || text.contains("失败") || text.contains("错误") || text.contains("失敗") || text.contains("錯誤") || text.contains("エラー") {
        return ("xmark.circle.fill", isDark ? Color.red : Color(red: 0.82, green: 0.14, blue: 0.14))
    }
    if lower.contains("success") || lower.contains("finish") || lower.contains("tamamland") || lower.contains("başarılı") || lower.contains("düzeltildi") || lower.contains("hoàn thành") || lower.contains("thành công") || lower.contains("đã sửa") || lower.contains("concluíd") || lower.contains("sucesso") || lower.contains("corrigid") || lower.contains("finalizad") || lower.contains("готово") || lower.contains("завершен") || lower.contains("завершён") || lower.contains("успешн") || lower.contains("исправлен") || lower.contains("успішн") || lower.contains("виправлен") || lower.contains("completad") || lower.contains("éxito") || lower.contains("corregid") || lower.contains("erfolgreich") || lower.contains("abgeschlossen") || lower.contains("fertig") || lower.contains("behoben") || lower.contains("terminé") || lower.contains("réussi") || lower.contains("succès") || lower.contains("corrigé") || lower.contains("selesai") || lower.contains("berhasil") || lower.contains("berjaya") || lower.contains("diperbaiki") || lower.contains("dibaiki") || lower.contains("completat") || lower.contains("riuscit") || lower.contains("corrett") || lower.contains("ukończon") || lower.contains("zakończon") || lower.contains("gotowe") || lower.contains("naprawion") || lower.contains("sukces") || text.contains("مكتمل") || text.contains("اكتمل") || text.contains("نجح") || text.contains("تم الإصلاح") || text.contains("הושלם") || text.contains("הצליח") || text.contains("תוקן") || text.contains("מוכן") || text.contains("สำเร็จ") || text.contains("เสร็จสิ้น") || text.contains("แก้ไขแล้ว") || text.contains("완료") || text.contains("성공") || text.contains("수정") || text.contains("完成") || text.contains("修复") || text.contains("修復") || text.contains("成功") || text.contains("完了") || text.contains("修正") {
        return ("checkmark.circle.fill", isDark ? Color(red: 0.25, green: 0.85, blue: 0.45) : Color(red: 0.08, green: 0.55, blue: 0.25))
    }
    if lower.contains("build") || lower.contains("compile") || lower.contains("git") || lower.contains("derle") || lower.contains("komut") || lower.contains("terminal") || lower.contains("biên dịch") || lower.contains("lệnh") || lower.contains("compil") || lower.contains("comando") || lower.contains("сборк") || lower.contains("компил") || lower.contains("команд") || lower.contains("терминал") || lower.contains("збірк") || lower.contains("компіл") || lower.contains("термінал") || lower.contains("befehl") || lower.contains("commande") || lower.contains("perintah") || lower.contains("arahan") || lower.contains("kompil") || lower.contains("polecen") || lower.contains("budowan") || text.contains("بناء") || text.contains("ترجمة برمجية") || text.contains("طرفية") || text.contains("أمر") || text.contains("בנייה") || text.contains("קומפיל") || text.contains("פקוד") || text.contains("מסוף") || text.contains("คำสั่ง") || text.contains("เทอร์มินัล") || text.contains("คอมไพล์") || text.contains("บิลด์") || text.contains("빌드") || text.contains("컴파일") || text.contains("명령") || text.contains("터미널") || text.contains("编译") || text.contains("編譯") || text.contains("终端") || text.contains("終端") || text.contains("命令") || text.contains("指令") || text.contains("ビルド") || text.contains("コマンド") {
        return ("terminal.fill", isDark ? Color(red: 0.35, green: 0.75, blue: 1.0) : Color(red: 0.0, green: 0.44, blue: 0.75))
    }
    return ("sparkles", isDark ? Color(red: 0.42, green: 0.68, blue: 1.0) : Color(red: 0.14, green: 0.35, blue: 0.88))
}

private func autoCloseInlineMarkdown(_ text: String) -> String {
    var result = text
    let boldCount = result.components(separatedBy: "**").count - 1
    if boldCount % 2 != 0 {
        result += "**"
    }
    let codeCount = result.components(separatedBy: "`").count - 1
    if codeCount % 2 != 0 {
        result += "`"
    }
    let singleAsteriskCount = result.replacingOccurrences(of: "**", with: "").components(separatedBy: "*").count - 1
    if singleAsteriskCount % 2 != 0 {
        result += "*"
    }
    let strikeCount = result.components(separatedBy: "~~").count - 1
    if strikeCount % 2 != 0 {
        result += "~~"
    }
    return result
}

/// Escapes standalone single `~` characters outside inline code spans and `<http(s)://...>`
/// autolinks as `\~` so Apple's `cmark-gfm` Markdown parser (`AttributedString(markdown:)`)
/// does not render literal tildes (e.g. `~5K/d` or `~/config/app.yaml`) as strikethrough
/// while preserving `~~strikethrough~~` and multi-tilde sequences.
private func escapeStandaloneSingleTildes(in text: String) -> String {
    guard text.contains("~") else { return text }
    let chars = Array(text)
    var out = ""
    out.reserveCapacity(text.count + 4)
    var i = 0

    while i < chars.count {
        if chars[i] == "\\" && i + 1 < chars.count {
            out.append(chars[i])
            out.append(chars[i + 1])
            i += 2
            continue
        }

        // Preserve CommonMark inline code spans verbatim (single or multi-backtick).
        if chars[i] == "`" {
            var tickEnd = i
            while tickEnd < chars.count && chars[tickEnd] == "`" {
                tickEnd += 1
            }
            let tickCount = tickEnd - i
            var search = tickEnd
            var closeEnd: Int? = nil
            while search < chars.count {
                if chars[search] == "`" {
                    var runEnd = search
                    while runEnd < chars.count && chars[runEnd] == "`" {
                        runEnd += 1
                    }
                    if runEnd - search == tickCount {
                        closeEnd = runEnd
                        break
                    }
                    search = runEnd
                } else {
                    search += 1
                }
            }
            if let end = closeEnd {
                out.append(contentsOf: chars[i..<end])
                i = end
            } else {
                out.append(contentsOf: chars[i..<tickEnd])
                i = tickEnd
            }
            continue
        }

        // Preserve angle-bracket URL autolinks (`<https://example.com/~user>`), where
        // backslash escapes are not interpreted by CommonMark.
        if chars[i] == "<" {
            var k = i + 1
            while k < chars.count && chars[k] != ">" && !chars[k].isWhitespace {
                k += 1
            }
            if k < chars.count && chars[k] == ">" {
                let inner = String(chars[(i + 1)..<k]).lowercased()
                if inner.hasPrefix("http://") || inner.hasPrefix("https://") {
                    out.append(contentsOf: chars[i...k])
                    i = k + 1
                    continue
                }
            }
        }

        if chars[i] == "~" {
            var j = i
            while j < chars.count && chars[j] == "~" {
                j += 1
            }
            if j - i == 1 {
                out.append("\\")
                out.append("~")
            } else {
                out.append(contentsOf: chars[i..<j])
            }
            i = j
            continue
        }

        out.append(chars[i])
        i += 1
    }
    return out
}

private func renderMarkdownText(_ rawText: String, defaultColor: Color, isDark: Bool) -> AttributedString {
    let trimmed = rawText.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else {
        return AttributedString("")
    }
    
    // Clean block markers (titles, quotes, list bullets) using precompiled regexes
    var cleaned = trimmed
    if let r = LiveActivityRegex.headingMarker {
        cleaned = r.stringByReplacingMatches(in: cleaned, options: [], range: NSRange(cleaned.startIndex..<cleaned.endIndex, in: cleaned), withTemplate: "")
    }
    if let r = LiveActivityRegex.quoteMarker {
        cleaned = r.stringByReplacingMatches(in: cleaned, options: [], range: NSRange(cleaned.startIndex..<cleaned.endIndex, in: cleaned), withTemplate: "")
    }
    if let r = LiveActivityRegex.listMarker {
        cleaned = r.stringByReplacingMatches(in: cleaned, options: [], range: NSRange(cleaned.startIndex..<cleaned.endIndex, in: cleaned), withTemplate: "")
    }
    if let r = LiveActivityRegex.multiNewline {
        cleaned = r.stringByReplacingMatches(in: cleaned, options: [], range: NSRange(cleaned.startIndex..<cleaned.endIndex, in: cleaned), withTemplate: "\n")
    }
    cleaned = autoCloseInlineMarkdown(cleaned)
    let markdownInput = escapeStandaloneSingleTildes(in: cleaned)
    
    var options = AttributedString.MarkdownParsingOptions()
    options.interpretedSyntax = .inlineOnlyPreservingWhitespace
    
    guard var attr = try? AttributedString(markdown: markdownInput, options: options) else {
        var fallback = AttributedString(cleaned)
        fallback.foregroundColor = defaultColor
        return fallback
    }
    
    let codeBgColor = isDark ? Color.black.opacity(0.32) : Color(red: 0.92, green: 0.93, blue: 0.96)
    let codeFgColor = isDark ? Color(red: 1.0, green: 0.85, blue: 0.50) : Color(red: 0.75, green: 0.40, blue: 0.05)
    let boldFgColor = isDark ? Color(red: 0.98, green: 0.98, blue: 1.0) : Color(red: 0.05, green: 0.06, blue: 0.08)
    
    for run in attr.runs {
        let runRange = run.range
        if let intent = run.inlinePresentationIntent {
            if intent.contains(.code) {
                attr[runRange].foregroundColor = codeFgColor
                attr[runRange].backgroundColor = codeBgColor
                attr[runRange].font = .system(size: 12.5, weight: .medium, design: .monospaced)
            } else if intent.contains(.stronglyEmphasized) {
                attr[runRange].foregroundColor = boldFgColor
                attr[runRange].font = .system(size: 13.5, weight: .bold)
            } else if intent.contains(.emphasized) {
                attr[runRange].font = .system(size: 13.5).italic()
            }
        }
        if attr[runRange].foregroundColor == nil {
            attr[runRange].foregroundColor = defaultColor
        }
    }
    return attr
}

private func resolvedTitle(context: ActivityViewContext<AgentActivityAttributes>) -> String {
    let dynamicTitle = context.state.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
    if !dynamicTitle.isEmpty {
        return dynamicTitle
    }
    let attrTitle = context.attributes.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
    if !attrTitle.isEmpty {
        return attrTitle
    }
    return "Multigravity Agent"
}
