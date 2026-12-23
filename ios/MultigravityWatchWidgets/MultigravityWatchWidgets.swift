import SwiftUI
import WidgetKit

// MARK: - Shared Widget Entry & Timeline Provider

nonisolated struct WatchComplicationEntry: TimelineEntry {
    let date: Date
    let snapshot: WatchDashboardSnapshot
}

nonisolated struct WatchComplicationProvider: TimelineProvider {
    func placeholder(in context: Context) -> WatchComplicationEntry {
        WatchComplicationEntry(date: Date(), snapshot: .demoPlaceholder())
    }

    func getSnapshot(in context: Context, completion: @escaping (WatchComplicationEntry) -> Void) {
        let snap = WatchSharedStore.shared.loadSnapshot() ?? .demoPlaceholder()
        completion(WatchComplicationEntry(date: Date(), snapshot: snap))
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<WatchComplicationEntry>) -> Void) {
        let now = Date()
        let snap = WatchSharedStore.shared.loadSnapshot() ?? .demoPlaceholder(now: now)
        let entry = WatchComplicationEntry(date: now, snapshot: snap)
        let nextRefresh = Calendar.current.date(byAdding: .minute, value: 15, to: now) ?? now.addingTimeInterval(900)
        completion(Timeline(entries: [entry], policy: .after(nextRefresh)))
    }
}

// MARK: - Widget Palette (No-Magenta Aligned with iOS & watchOS App)

private enum WatchWidgetColors {
    static let indigo = Color(red: 94/255, green: 92/255, blue: 230/255)
    static let green = Color(red: 48/255, green: 209/255, blue: 88/255)
    static let orange = Color(red: 255/255, green: 159/255, blue: 10/255)
    static let red = Color(red: 255/255, green: 69/255, blue: 58/255)

    static func quotaTint(_ percent: Double) -> Color {
        if percent >= 50 { return green }
        if percent > 20 { return orange }
        return red
    }
}

// MARK: - 1. Quota & Live Status Complication (Rectangular, Circular, Inline, Corner)

struct WatchQuotaComplicationView: View {
    @Environment(\.widgetFamily) private var family
    let entry: WatchComplicationEntry

    private var langCode: String { WatchL10n.currentLanguageCode }
    private var primary: WatchComplicationQuotaDisplay? { entry.snapshot.complicationPrimaryQuota }
    private var hasQuota: Bool { primary != nil }
    private var providerName: String { primary?.providerName ?? "Gemini" }
    private var windowLabel: String { primary?.windowLabel ?? "5h" }
    private var bucket: WatchQuotaBucket? { primary?.bucket }
    private var percent: Double { bucket?.remainingPercent ?? 0 }
    private var tint: Color { hasQuota ? WatchWidgetColors.quotaTint(percent) : .secondary }

    var body: some View {
        content
            .environment(\.locale, WatchL10n.locale(for: langCode))
            .environment(\.layoutDirection, WatchL10n.isRTL(code: langCode) ? .rightToLeft : .leftToRight)
    }

    @ViewBuilder
    private var content: some View {
        switch family {
        case .accessoryRectangular:
            if let primary, let b5 = primary.bucket5h, let b7 = primary.bucket7d {
                // Dual-window compact bars: always keep BOTH 5h and 7d visible even when approvals are pending.
                VStack(alignment: .leading, spacing: 3.5) {
                    HStack(spacing: 4) {
                        Image("AppLogoTransparent")
                            .renderingMode(.original)
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: 14, height: 9.5)
                        Text(providerName)
                            .font(.system(size: 11.5, weight: .bold))
                            .lineLimit(1)
                        Spacer(minLength: 2)
                        rectangularStatusBadge
                    }

                    compactQuotaBarRow(label: "5h", bucket: b5, isPrimary: primary.windowLabel == "5h")
                    compactQuotaBarRow(label: "7d", bucket: b7, isPrimary: primary.windowLabel == "7d")
                }
                .widgetURL(URL(string: "multigravity-watch://quota"))
            } else {
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 4) {
                        Image("AppLogoTransparent")
                            .renderingMode(.original)
                            .resizable()
                            .aspectRatio(contentMode: .fit)
                            .frame(width: 15, height: 10)
                        Text("\(providerName) · \(windowLabel)")
                            .font(.system(size: 11.5, weight: .bold))
                            .lineLimit(1)
                        Spacer()
                        Text(hasQuota ? WatchL10n.formatPercent(percent, code: langCode) : "--")
                            .font(.system(size: 11.5, weight: .bold, design: .rounded))
                            .foregroundStyle(tint)
                    }

                    quotaProgressBar(bucket: bucket, tint: tint, barHeight: 5, markerHeight: 8)
                        .frame(height: 8)

                    HStack(spacing: 4) {
                        Label(WatchL10n.trFormat("%lld 运行中", code: langCode, Int64(entry.snapshot.runningCount)), systemImage: "circle.fill")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.72)
                        Spacer(minLength: 2)
                        if entry.snapshot.pendingApprovalCount > 0 {
                            Text(WatchL10n.trFormat("%lld 待审批", code: langCode, Int64(entry.snapshot.pendingApprovalCount)))
                                .font(.system(size: 10, weight: .bold))
                                .foregroundStyle(WatchWidgetColors.orange)
                                .lineLimit(1)
                                .minimumScaleFactor(0.72)
                        } else if let secWin = primary?.secondaryWindowLabel, let secPct = primary?.secondaryPercent {
                            Text("\(secWin) \(WatchL10n.formatPercentInt(secPct, code: langCode))")
                                .font(.system(size: 10, weight: .medium))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                        } else {
                            Text("--")
                                .font(.system(size: 10, weight: .medium))
                                .foregroundStyle(.secondary)
                        }
                    }
                }
                .widgetURL(URL(string: "multigravity-watch://quota"))
            }

        case .accessoryCircular:
            if let primary, let b5 = primary.bucket5h, let b7 = primary.bucket7d {
                let trimFraction = percent > 0 ? max(0.03, min(1.0, percent / 100.0)) : 0.0
                ZStack {
                    AccessoryWidgetBackground()
                    Circle()
                        .inset(by: 1.8)
                        .stroke(Color.white.opacity(0.16), lineWidth: 3.0)
                    if trimFraction > 0 {
                        Circle()
                            .inset(by: 1.8)
                            .trim(from: 0, to: trimFraction)
                            .stroke(tint, style: StrokeStyle(lineWidth: 3.0, lineCap: .round))
                            .rotationEffect(.degrees(-90))
                    }
                    VStack(spacing: -0.5) {
                        circularWindowLine(label: "5h", bucket: b5)
                        circularWindowLine(label: "7d", bucket: b7)
                    }
                    .padding(.horizontal, 5)
                }
                .widgetURL(URL(string: "multigravity-watch://quota"))
            } else {
                Gauge(value: percent, in: 0...100) {
                    Text(windowLabel)
                        .font(.system(size: 9, weight: .semibold))
                } currentValueLabel: {
                    Text(hasQuota ? "\(Int(percent.rounded()))" : "--")
                        .font(.system(size: 14, weight: .bold, design: .rounded))
                }
                .gaugeStyle(.accessoryCircularCapacity)
                .tint(tint)
                .widgetURL(URL(string: "multigravity-watch://quota"))
            }

        case .accessoryCorner:
            Text(hasQuota ? WatchL10n.formatPercent(percent, code: langCode) : "--")
                .font(.system(size: 15, weight: .bold, design: .rounded))
                .foregroundStyle(tint)
                .widgetCurvesContent()
                .widgetLabel {
                    if let secWin = primary?.secondaryWindowLabel, let secPct = primary?.secondaryPercent {
                        Text("\(windowLabel) · \(secWin) \(WatchL10n.formatPercentInt(secPct, code: langCode))")
                            .foregroundStyle(tint)
                    } else {
                        Gauge(value: percent, in: 0...100) {
                            Text(windowLabel)
                        }
                        .tint(tint)
                    }
                }
                .widgetURL(URL(string: "multigravity-watch://quota"))

        case .accessoryInline:
            if hasQuota {
                if let secWin = primary?.secondaryWindowLabel, let secPct = primary?.secondaryPercent {
                    let primaryPctText = WatchL10n.formatPercent(percent, code: langCode)
                    let secondaryPctText = WatchL10n.formatPercentInt(secPct, code: langCode)
                    if entry.snapshot.pendingApprovalCount > 0 {
                        Text("\(windowLabel) \(primaryPctText) · \(secWin) \(secondaryPctText) · \(WatchL10n.trFormat("%lld 待审批", code: langCode, Int64(entry.snapshot.pendingApprovalCount)))")
                            .widgetURL(URL(string: "multigravity-watch://quota"))
                    } else {
                        Text("\(providerName) \(windowLabel) \(primaryPctText) · \(secWin) \(secondaryPctText)")
                            .widgetURL(URL(string: "multigravity-watch://quota"))
                    }
                } else {
                    Text(
                        WatchL10n.trFormat(
                            "%@ %@ %lld%% · %lld 待批",
                            code: langCode,
                            providerName,
                            windowLabel,
                            Int64(percent.rounded()),
                            Int64(entry.snapshot.pendingApprovalCount)
                        )
                    )
                    .widgetURL(URL(string: "multigravity-watch://quota"))
                }
            } else {
                Text("\(providerName) --")
                    .widgetURL(URL(string: "multigravity-watch://quota"))
            }

        default:
            Text(hasQuota ? "\(windowLabel) \(WatchL10n.formatPercent(percent, code: langCode))" : "--")
                .widgetURL(URL(string: "multigravity-watch://quota"))
        }
    }

    @ViewBuilder
    private var rectangularStatusBadge: some View {
        if entry.snapshot.pendingApprovalCount > 0 {
            Text(WatchL10n.trFormat("%lld 待审批", code: langCode, Int64(entry.snapshot.pendingApprovalCount)))
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(WatchWidgetColors.orange)
                .lineLimit(1)
                .minimumScaleFactor(0.72)
        } else {
            HStack(spacing: 3) {
                Circle()
                    .fill(entry.snapshot.runningCount > 0 ? WatchWidgetColors.green : Color.secondary.opacity(0.75))
                    .frame(width: 5, height: 5)
                Text(WatchL10n.trFormat("%lld 运行中", code: langCode, Int64(entry.snapshot.runningCount)))
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(entry.snapshot.runningCount > 0 ? .primary : .secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.72)
            }
        }
    }

    private func compactQuotaBarRow(label: String, bucket: WatchQuotaBucket, isPrimary: Bool) -> some View {
        let rowTint = WatchWidgetColors.quotaTint(bucket.remainingPercent)
        return HStack(spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: isPrimary ? .bold : .semibold, design: .monospaced))
                .foregroundStyle(isPrimary ? .primary : .secondary)
                .frame(width: 16, alignment: .leading)
                .lineLimit(1)
                .minimumScaleFactor(0.8)

            quotaProgressBar(bucket: bucket, tint: rowTint, barHeight: 4.5, markerHeight: 7.5)
                .frame(height: 8)

            Text(WatchL10n.formatPercent(bucket.remainingPercent, code: langCode))
                .font(.system(size: 10.5, weight: .bold, design: .rounded))
                .monospacedDigit()
                .foregroundStyle(rowTint)
                .frame(width: 33, alignment: .trailing)
                .lineLimit(1)
                .minimumScaleFactor(0.76)
        }
    }

    private func quotaProgressBar(bucket: WatchQuotaBucket?, tint: Color, barHeight: CGFloat, markerHeight: CGFloat) -> some View {
        let pct = bucket?.remainingPercent ?? 0
        let hasValue = bucket != nil
        return GeometryReader { geo in
            let w = max(1, geo.size.width)
            let fillFraction = hasValue && pct > 0 ? max(0.03, min(1.0, pct / 100.0)) : 0.0
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.18))
                    .frame(height: barHeight)
                if fillFraction > 0 {
                    Capsule()
                        .fill(tint)
                        .frame(width: w * fillFraction, height: barHeight)
                }
                if let pace = bucket?.pacePosition {
                    let clampedPace = max(0.06, min(0.94, pace))
                    RoundedRectangle(cornerRadius: 1)
                        .fill(WatchWidgetColors.orange)
                        .frame(width: 2, height: markerHeight)
                        .offset(x: w * clampedPace - 1)
                }
            }
            .frame(height: markerHeight)
        }
    }

    private func circularWindowLine(label: String, bucket: WatchQuotaBucket) -> some View {
        let rowTint = WatchWidgetColors.quotaTint(bucket.remainingPercent)
        return HStack(spacing: 2) {
            Text(label)
                .font(.system(size: 8.5, weight: .semibold, design: .monospaced))
                .foregroundStyle(.secondary)
            Text("\(bucket.intPercent)")
                .font(.system(size: 10.5, weight: .bold, design: .rounded))
                .monospacedDigit()
                .foregroundStyle(rowTint)
        }
        .lineLimit(1)
        .minimumScaleFactor(0.68)
    }
}

struct WatchQuotaComplication: Widget {
    let kind: String = WatchConstants.quotaWidgetKind

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: kind, provider: WatchComplicationProvider()) { entry in
            WatchQuotaComplicationView(entry: entry)
                .containerBackground(.black, for: .widget)
        }
        .configurationDisplayName("Multigravity 配额")
        .description("实时显示 Gemini 5h/7d 剩余配额、Pace 游标与运行状态。")
        .supportedFamilies([.accessoryRectangular, .accessoryCircular, .accessoryCorner, .accessoryInline])
    }
}

// MARK: - 2. Pending Approvals Complication

struct WatchPendingComplicationView: View {
    @Environment(\.widgetFamily) private var family
    let entry: WatchComplicationEntry

    private var langCode: String { WatchL10n.currentLanguageCode }
    private var count: Int { entry.snapshot.pendingApprovalCount }
    private var tint: Color { count > 0 ? WatchWidgetColors.orange : WatchWidgetColors.green }

    var body: some View {
        content
            .environment(\.locale, WatchL10n.locale(for: langCode))
            .environment(\.layoutDirection, WatchL10n.isRTL(code: langCode) ? .rightToLeft : .leftToRight)
    }

    @ViewBuilder
    private var content: some View {
        switch family {
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                VStack(spacing: 0) {
                    Text("\(count)")
                        .font(.system(size: 16, weight: .bold, design: .rounded))
                        .foregroundStyle(count > 0 ? WatchWidgetColors.orange : .white)
                    Text(count > 0 ? WatchL10n.tr("待批", code: langCode) : WatchL10n.tr("清空", code: langCode))
                        .font(.system(size: 9, weight: .bold))
                        .foregroundStyle(tint)
                        .lineLimit(1)
                        .minimumScaleFactor(0.55)
                        .padding(.horizontal, 3)
                }
            }
            .widgetURL(URL(string: "multigravity-watch://pending"))

        case .accessoryCorner:
            Text("\(count)")
                .font(.system(size: 16, weight: .bold, design: .rounded))
                .foregroundStyle(tint)
                .widgetCurvesContent()
                .widgetLabel {
                    Text(count > 0 ? WatchL10n.tr("待审批", code: langCode) : WatchL10n.tr("无待批", code: langCode))
                }
                .widgetURL(URL(string: "multigravity-watch://pending"))

        default:
            Text(count > 0 ? WatchL10n.trFormat("%lld 项待审批", code: langCode, Int64(count)) : WatchL10n.tr("全部已处理", code: langCode))
                .widgetURL(URL(string: "multigravity-watch://pending"))
        }
    }
}

struct WatchPendingComplication: Widget {
    let kind: String = WatchConstants.pendingWidgetKind

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: kind, provider: WatchComplicationProvider()) { entry in
            WatchPendingComplicationView(entry: entry)
                .containerBackground(.black, for: .widget)
        }
        .configurationDisplayName("待审批提醒")
        .description("在表盘一眼查看当前待审批命令数量，轻点直达审批页。")
        .supportedFamilies([.accessoryCircular, .accessoryCorner, .accessoryInline])
    }
}

// MARK: - 3. Quick Brand Launcher Complication

struct WatchLauncherComplicationView: View {
    var body: some View {
        ZStack {
            Circle()
                .fill(WatchWidgetColors.indigo.opacity(0.25))
            Circle()
                .stroke(WatchWidgetColors.indigo, lineWidth: 2)
            Image("AppLogoTransparent")
                .renderingMode(.original)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .frame(width: 24, height: 17)
        }
        .widgetURL(URL(string: "multigravity-watch://home"))
    }
}

struct WatchLauncherComplication: Widget {
    let kind: String = WatchConstants.launcherWidgetKind

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: kind, provider: WatchComplicationProvider()) { _ in
            WatchLauncherComplicationView()
                .containerBackground(.black, for: .widget)
        }
        .configurationDisplayName("快速打开 Multigravity")
        .description("轻点表盘图标一键唤起 Multigravity 审批与语音指令。")
        .supportedFamilies([.accessoryCircular, .accessoryCorner])
    }
}

// MARK: - WidgetBundle Entry

@main
struct MultigravityWatchWidgetsBundle: WidgetBundle {
    var body: some Widget {
        WatchQuotaComplication()
        WatchPendingComplication()
        WatchLauncherComplication()
    }
}
