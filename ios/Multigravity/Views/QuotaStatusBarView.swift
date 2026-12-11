import SwiftUI

public struct QuotaStatusBarView: View {
    @ObservedObject private var settings = AppSettings.shared
    public let account: CockpitAccountQuota?
    public let onTap: () -> Void
    /// When set, a small connection-heartbeat dot is drawn at the far right of the bar.
    public let linkMonitor: ConversationEventsClient?
    
    public init(account: CockpitAccountQuota?, linkMonitor: ConversationEventsClient? = nil, onTap: @escaping () -> Void) {
        self.account = account
        self.linkMonitor = linkMonitor
        self.onTap = onTap
    }
    
    private var resolvedDisplay: (kind: QuotaBucketKind, bucket: CockpitQuotaBucket)? {
        account?.resolvedQuotaDisplay(preferred: settings.selectedQuotaBucket)
    }

    private var resolvedKind: QuotaBucketKind {
        resolvedDisplay?.kind ?? .gemini5h
    }

    private var isWeekly: Bool {
        resolvedKind == .geminiWeekly || resolvedKind == .claudeWeekly
    }
    
    private var bucket: CockpitQuotaBucket? {
        resolvedDisplay?.bucket
    }
    
    private var titleText: String {
        switch resolvedKind {
        case .auto: return String(localized: "自动最紧")
        case .gemini5h: return "Gemini · 5h"
        case .claude5h: return "Claude · 5h"
        case .geminiWeekly: return "Gemini"
        case .claudeWeekly: return "Claude"
        }
    }
    
    private var percent: Double {
        bucket?.remainingPercent ?? 0.0
    }
    
    private var progressColor: Color {
        if percent >= 50 {
            return .green
        } else if percent > 20 {
            return .orange
        } else {
            return .red
        }
    }
    
    private static let isoFractionFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoStandardFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let fallbackISOParser: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyy-MM-dd'T'HH:mm:ssZ"
        return df
    }()

    private static let resetClockFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "MM/dd HH:mm"
        return df
    }()

    private var formattedResetClockTime: String? {
        guard let resetTimeStr = bucket?.resetTime, !resetTimeStr.isEmpty else {
            return nil
        }

        let date = Self.isoFractionFormatter.date(from: resetTimeStr)
            ?? Self.isoStandardFormatter.date(from: resetTimeStr)
            ?? Self.fallbackISOParser.date(from: resetTimeStr)

        guard let validDate = date else {
            return nil
        }

        let outputFormatter = Self.resetClockFormatter
        outputFormatter.timeZone = TimeZone.current
        return "(\(outputFormatter.string(from: validDate)))"
    }
    
    private static func isStatusResetFriendly(_ raw: String, resolved: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        return trimmed == "已就绪" || trimmed == "就绪" || trimmed == "已就緒" || trimmed == "就緒"
            || lower == "ready"
            || trimmed == "未知" || lower == "unknown"
            || trimmed == "配额充足" || trimmed == "配額充足"
            || resolved == String(localized: "已就绪")
            || resolved == String(localized: "未知")
            || resolved == String(localized: "配额充足")
    }

    private var resetCountdownDisplay: String? {
        if isWeekly {
            if let clock = formattedResetClockTime {
                return clock
            }
            if let friendly = bucket?.resetFriendly {
                let compact = CockpitQuotaBucket.compactResetFriendly(friendly)
                if Self.isStatusResetFriendly(friendly, resolved: compact) {
                    return compact
                }
            }
            return nil
        }
        guard let friendly = bucket?.resetFriendly, !friendly.isEmpty else {
            return nil
        }
        let compact = CockpitQuotaBucket.compactResetFriendly(friendly)
        if Self.isStatusResetFriendly(friendly, resolved: compact) {
            return compact
        }
        if let clock = formattedResetClockTime {
            return "\(compact) \(clock)"
        }
        return compact
    }
    
    public var body: some View {
        guard let _ = bucket else { return AnyView(EmptyView()) }
        
        return AnyView(
            Button(action: onTap) {
                HStack(spacing: 6) {
                    Image(systemName: "bolt.fill")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(progressColor)
                    
                    Text(titleText)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .layoutPriority(1)
                    
                    // Mini progress bar - stretched to fill available width with pace needle
                    let paceInfo = bucket?.calculatePace(for: resolvedKind)
                    let showCursor = settings.shouldShowWeeklyPaceCursor && paceInfo != nil

                    GeometryReader { geo in
                        ZStack(alignment: .leading) {
                            Capsule()
                                .fill(Color.primary.opacity(0.08))
                            Capsule()
                                .fill(progressColor)
                                .frame(width: max(0, min(geo.size.width, geo.size.width * CGFloat(percent / 100.0))))

                            if showCursor, let info = paceInfo {
                                let expectedFrac = CGFloat(info.expectedRemainingPercent / 100.0)
                                let needleOffset = max(0, min(geo.size.width - 1.5, geo.size.width * expectedFrac - 0.75))
                                let needleColor = info.isOverPacing ? Color.orange : Color.white.opacity(0.92)

                                RoundedRectangle(cornerRadius: 0.75, style: .continuous)
                                    .fill(needleColor)
                                    .frame(width: 1.5, height: 9.0)
                                    .shadow(color: Color.black.opacity(0.35), radius: 1, x: 0, y: 0.5)
                                    .offset(x: needleOffset, y: (6.0 - 9.0) / 2.0)
                            }
                        }
                    }
                    .frame(height: 6)
                    .frame(minWidth: 24)
                    
                    Text(AppUILanguage.formatPercent(percent, decimals: 0))
                        .font(.system(size: 12, weight: .semibold, design: .monospaced))
                        .monospacedDigit()
                        .foregroundColor(progressColor)
                        .lineLimit(1)
                        .layoutPriority(1)
                    
                    if let countdownText = resetCountdownDisplay {
                        Text(countdownText)
                            .font(.system(size: 10))
                            .monospacedDigit()
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                            .layoutPriority(1)
                    }
                    
                    if let monitor = linkMonitor {
                        LinkHealthDot(monitor: monitor)
                    }
                }
                .environment(\.layoutDirection, .leftToRight)
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(Color(uiColor: .secondarySystemGroupedBackground))
                        .shadow(color: Color.black.opacity(0.04), radius: 3, x: 0, y: 1)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .stroke(Color.primary.opacity(0.06), lineWidth: 0.5)
                )
            }
            .buttonStyle(.plain)
            .frame(maxWidth: .infinity)
        )
    }
}
