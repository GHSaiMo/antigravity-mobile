import SwiftUI
import WidgetKit
import ActivityKit

public struct AudioRecordingActivityWidget: Widget {
    public init() {}
    
    public var body: some WidgetConfiguration {
        ActivityConfiguration(for: AudioRecordingActivityAttributes.self) { context in
            AudioRecordingLockScreenView(context: context)
                .environment(\.layoutDirection, isWidgetRTLLocale() ? .rightToLeft : .leftToRight)
                .applyWidgetWesternDigits()
                .widgetURL(URL(string: "antigravity://cascade/\(context.attributes.cascadeId)"))
        } dynamicIsland: { context in
            let widgetDirection: LayoutDirection = isWidgetRTLLocale() ? .rightToLeft : .leftToRight
            return DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    expandedLeadingView(context: context)
                        .environment(\.layoutDirection, widgetDirection)
                        .applyWidgetWesternDigits()
                }
                DynamicIslandExpandedRegion(.trailing) {
                    expandedTrailingView(context: context)
                        .environment(\.layoutDirection, .leftToRight)
                        .applyWidgetWesternDigits()
                }
                DynamicIslandExpandedRegion(.bottom) {
                    expandedBottomView(context: context)
                        .environment(\.layoutDirection, widgetDirection)
                        .applyWidgetWesternDigits()
                }
            } compactLeading: {
                compactLeadingView(context: context)
            } compactTrailing: {
                AudioRecordingCompactTrailingHost(state: context.state)
            } minimal: {
                minimalView(context: context)
            }
            .widgetURL(URL(string: "antigravity://cascade/\(context.attributes.cascadeId)"))
        }
    }
    
    // MARK: - Dynamic Island Views
    
    @ViewBuilder
    private func compactLeadingView(context: ActivityViewContext<AudioRecordingActivityAttributes>) -> some View {
        Image("AppLogoTransparent")
            .renderingMode(.original)
            .resizable()
            .aspectRatio(contentMode: .fit)
            .frame(width: 20, height: 13)
    }
    
    @ViewBuilder
    private func minimalView(context: ActivityViewContext<AudioRecordingActivityAttributes>) -> some View {
        Image("AppLogoTransparent")
            .renderingMode(.original)
            .resizable()
            .aspectRatio(contentMode: .fit)
            .frame(width: 18, height: 12)
    }
    
    @ViewBuilder
    private func expandedLeadingView(context: ActivityViewContext<AudioRecordingActivityAttributes>) -> some View {
        HStack(spacing: 8) {
            ZStack {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(Color.white.opacity(0.12))
                Image("AppLogoTransparent")
                    .renderingMode(.original)
                    .resizable()
                    .aspectRatio(contentMode: .fit)
                    .frame(width: 18, height: 12)
            }
            .frame(width: 28, height: 28)
            
            let hideTitle = QuotaWidgetStore.shared.loadLiveActivitySummaryVisibility().hidesDynamicIslandDetails
            Text(hideTitle ? String(localized: "录音中") : resolvedRecordingTitle(context.state.conversationTitle))
                .font(.system(size: 15, weight: .bold))
                .foregroundColor(.white)
                .lineLimit(1)
        }
        .padding(.leading, 4)
    }
    
    @ViewBuilder
    private func expandedTrailingView(context: ActivityViewContext<AudioRecordingActivityAttributes>) -> some View {
        Group {
            if context.state.isPaused {
                Text(formatRecordingDuration(context.state.pausedDuration))
                    .font(.system(size: 15, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(.orange)
            } else {
                Text(context.state.recordingStartDate, style: .timer)
                    .font(.system(size: 15, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(Color.white.opacity(0.95))
                    .applyWidgetWesternDigits()
            }
        }
        .padding(.trailing, 4)
    }
    
    @ViewBuilder
    private func expandedBottomView(context: ActivityViewContext<AudioRecordingActivityAttributes>) -> some View {
        HStack(spacing: 12) {
            Link(destination: recordingActionURL(action: "stop", cascadeId: context.state.cascadeId, actionToken: context.state.actionToken)) {
                HStack(spacing: 6) {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 15, weight: .semibold))
                    Text("结束录音")
                        .font(.system(size: 14.5, weight: .semibold))
                }
                .foregroundColor(.white)
                .frame(maxWidth: .infinity)
                .frame(height: 42)
                .background(Color.white.opacity(0.18))
                .clipShape(Capsule())
            }
            
            Link(destination: recordingActionURL(action: "send", cascadeId: context.state.cascadeId, actionToken: context.state.actionToken)) {
                HStack(spacing: 6) {
                    Image(systemName: "arrow.up.circle.fill")
                        .font(.system(size: 15, weight: .semibold))
                    Text("结束并发送")
                        .font(.system(size: 14.5, weight: .semibold))
                }
                .foregroundColor(.white)
                .frame(maxWidth: .infinity)
                .frame(height: 42)
                .background(Color.white.opacity(0.24))
                .clipShape(Capsule())
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 6)
        .padding(.bottom, 2)
    }
}

// MARK: - Audio Recording Compact Trailing Adaptive Host

private struct AudioRecordingCompactTrailingHost: View {
    let state: AudioRecordingActivityAttributes.ContentState

    var body: some View {
        #if compiler(>=6.4.4)
        if #available(iOS 27.0, *) {
            AudioRecordingCompactTrailingAdaptive(state: state)
        } else {
            AudioRecordingCompactTrailingContent(state: state, isLimitedInWidth: false)
        }
        #else
        AudioRecordingCompactTrailingContent(state: state, isLimitedInWidth: false)
        #endif
    }
}

#if compiler(>=6.4.4)
@available(iOS 27.0, *)
private struct AudioRecordingCompactTrailingAdaptive: View {
    let state: AudioRecordingActivityAttributes.ContentState
    @Environment(\.isDynamicIslandLimitedInWidth) private var isLimitedInWidth

    var body: some View {
        AudioRecordingCompactTrailingContent(state: state, isLimitedInWidth: isLimitedInWidth)
    }
}
#endif

private struct AudioRecordingCompactTrailingContent: View {
    let state: AudioRecordingActivityAttributes.ContentState
    let isLimitedInWidth: Bool

    var body: some View {
        Group {
            if isLimitedInWidth {
                if state.isPaused {
                    Text(formatRecordingDuration(state.pausedDuration))
                        .font(.system(size: 12, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(.orange)
                        .lineLimit(1)
                        .minimumScaleFactor(0.62)
                } else {
                    Text(state.recordingStartDate, style: .timer)
                        .font(.system(size: 12, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(.white)
                        .lineLimit(1)
                        .minimumScaleFactor(0.62)
                        .multilineTextAlignment(.center)
                }
            } else if state.isPaused {
                Text(formatRecordingDuration(state.pausedDuration))
                    .font(.system(size: 13, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .foregroundColor(.orange)
                    .frame(width: state.pausedDuration >= 3600 ? 62 : 44, alignment: .trailing)
            } else {
                let isOverHour = Date().timeIntervalSince(state.recordingStartDate) >= 3600
                Text(isOverHour ? "0:00:00" : "00:00")
                    .font(.system(size: 13, weight: .semibold, design: .rounded))
                    .monospacedDigit()
                    .hidden()
                    .overlay(
                        Text(state.recordingStartDate, style: .timer)
                            .font(.system(size: 13, weight: .semibold, design: .rounded))
                            .monospacedDigit()
                            .foregroundColor(.white)
                            .applyWidgetWesternDigits(),
                        alignment: .trailing
                    )
                    .frame(width: isOverHour ? 62 : 44, alignment: .trailing)
            }
        }
        .environment(\.layoutDirection, .leftToRight)
        .applyWidgetWesternDigits()
    }
}

// MARK: - Lock Screen Live Activity View (Unified Pure Liquid Glass)

public struct AudioRecordingLockScreenView: View {
    let context: ActivityViewContext<AudioRecordingActivityAttributes>
    @Environment(\.isLuminanceReduced) private var isLuminanceReduced

    private var textShadowColor: Color {
        Color.black.opacity(0.28)
    }
    
    public init(context: ActivityViewContext<AudioRecordingActivityAttributes>) {
        self.context = context
    }
    
    public var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            // Top Row: Logo badge + Title + Live Timer
            HStack(alignment: .center, spacing: 10) {
                ZStack {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(Color.black.opacity(0.28))
                        .overlay(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .stroke(Color.white.opacity(0.18), lineWidth: 0.8)
                        )
                    Image("AppLogoTransparent")
                        .renderingMode(.original)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                        .frame(width: 24, height: 16)
                }
                .frame(width: 36, height: 36)
                
                let hideTitle = QuotaWidgetStore.shared.loadLiveActivitySummaryVisibility().hidesLockScreenDetails
                Text(hideTitle ? String(localized: "录音中") : resolvedRecordingTitle(context.state.conversationTitle))
                    .font(.system(size: 16, weight: .bold))
                    .foregroundColor(isLuminanceReduced ? Color.white.opacity(0.88) : .white)
                    .lineLimit(1)
                    .shadow(color: textShadowColor, radius: 1.5, x: 0, y: 0.5)
                
                Spacer(minLength: 8)
                
                if context.state.isPaused {
                    Text(formatRecordingDuration(context.state.pausedDuration))
                        .font(.system(size: 16, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(Color(red: 1.0, green: 0.78, blue: 0.42))
                        .shadow(color: textShadowColor, radius: 1.5, x: 0, y: 0.5)
                        .environment(\.layoutDirection, .leftToRight)
                } else {
                    Text(context.state.recordingStartDate, style: .timer)
                        .font(.system(size: 16, weight: .semibold, design: .rounded))
                        .monospacedDigit()
                        .foregroundColor(isLuminanceReduced ? Color.white.opacity(0.82) : Color.white.opacity(0.95))
                        .shadow(color: textShadowColor, radius: 1.5, x: 0, y: 0.5)
                        .applyWidgetWesternDigits()
                        .environment(\.layoutDirection, .leftToRight)
                }
            }
            
            // Bottom Row: Two buttons side by side (Dark-glass + Indigo-glass capsules for crisp Clear Liquid Glass legibility)
            HStack(spacing: 12) {
                Link(destination: recordingActionURL(action: "stop", cascadeId: context.state.cascadeId, actionToken: context.state.actionToken)) {
                    HStack(spacing: 6) {
                        Image(systemName: "stop.circle.fill")
                            .font(.system(size: 16, weight: .semibold))
                        Text("结束录音")
                            .font(.system(size: 15, weight: .semibold))
                    }
                    .foregroundColor(.white)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(Color.black.opacity(0.32))
                    .overlay(
                        Capsule()
                            .stroke(Color.white.opacity(0.20), lineWidth: 0.8)
                    )
                    .clipShape(Capsule())
                }
                
                Link(destination: recordingActionURL(action: "send", cascadeId: context.state.cascadeId, actionToken: context.state.actionToken)) {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.up.circle.fill")
                            .font(.system(size: 16, weight: .semibold))
                        Text("结束并发送")
                            .font(.system(size: 15, weight: .semibold))
                    }
                    .foregroundColor(.white)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(Color(red: 0.22, green: 0.42, blue: 0.94).opacity(0.76))
                    .overlay(
                        Capsule()
                            .stroke(Color.white.opacity(0.24), lineWidth: 0.8)
                    )
                    .clipShape(Capsule())
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .mgyLiveActivityLiquidGlassPlatter()
    }
}

// MARK: - Helpers

private func resolvedRecordingTitle(_ title: String) -> String {
    let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
    if trimmed.isEmpty {
        return String(localized: "录音中")
    }
    return String(localized: "录音中 · \(trimmed)")
}

private func recordingActionURL(action: String, cascadeId: String, actionToken: String?) -> URL {
    var comps = URLComponents()
    comps.scheme = "antigravity"
    comps.host = "recording"
    var items = [
        URLQueryItem(name: "action", value: action),
        URLQueryItem(name: "cascadeId", value: cascadeId)
    ]
    if let token = actionToken, !token.isEmpty {
        items.append(URLQueryItem(name: "token", value: token))
    }
    comps.queryItems = items
    return comps.url ?? URL(string: "antigravity://recording")!
}

private func formatRecordingDuration(_ duration: TimeInterval) -> String {
    let totalSeconds = max(0, Int(duration))
    let seconds = totalSeconds % 60
    if totalSeconds >= 3600 {
        let hours = totalSeconds / 3600
        let minutes = (totalSeconds % 3600) / 60
        return String(format: "%02d:%02d:%02d", hours, minutes, seconds)
    }
    let minutes = totalSeconds / 60
    return String(format: "%02d:%02d", minutes, seconds)
}
