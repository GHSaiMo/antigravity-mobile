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

    private var bucket: WatchQuotaBucket { entry.snapshot.geminiShort }
    private var tint: Color { WatchWidgetColors.quotaTint(bucket.remainingPercent) }

    var body: some View {
        switch family {
        case .accessoryRectangular:
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 4) {
                    Image("AppLogoTransparent")
                        .renderingMode(.original)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                        .frame(width: 15, height: 10)
                    Text("Gemini · 5h")
                        .font(.system(size: 11.5, weight: .bold))
                        .lineLimit(1)
                    Spacer()
                    Text("\(bucket.intPercent)%")
                        .font(.system(size: 11.5, weight: .bold, design: .rounded))
                        .foregroundStyle(tint)
                }

                GeometryReader { geo in
                    let w = max(1, geo.size.width)
                    ZStack(alignment: .leading) {
                        Capsule()
                            .fill(Color.white.opacity(0.18))
                            .frame(height: 5)
                        Capsule()
                            .fill(tint)
                            .frame(width: w * max(0.03, min(1.0, bucket.remainingPercent / 100.0)), height: 5)
                        RoundedRectangle(cornerRadius: 1)
                            .fill(WatchWidgetColors.orange)
                            .frame(width: 2, height: 8)
                            .offset(x: w * bucket.pacePosition - 1)
                    }
                    .frame(height: 8)
                }
                .frame(height: 8)

                HStack(spacing: 4) {
                    Label("\(entry.snapshot.runningCount) 运行中", systemImage: "circle.fill")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.72)
                    Spacer(minLength: 2)
                    if entry.snapshot.pendingApprovalCount > 0 {
                        Text("\(entry.snapshot.pendingApprovalCount) 待审批")
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(WatchWidgetColors.orange)
                            .lineLimit(1)
                            .minimumScaleFactor(0.72)
                    } else {
                        Text("7d \(entry.snapshot.geminiWeeklyPercent)%")
                            .font(.system(size: 10, weight: .medium))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                    }
                }
            }
            .widgetURL(URL(string: "multigravity-watch://quota"))

        case .accessoryCircular:
            Gauge(value: bucket.remainingPercent, in: 0...100) {
                Text("5h")
                    .font(.system(size: 9, weight: .semibold))
            } currentValueLabel: {
                Text("\(bucket.intPercent)")
                    .font(.system(size: 14, weight: .bold, design: .rounded))
            }
            .gaugeStyle(.accessoryCircularCapacity)
            .tint(tint)
            .widgetURL(URL(string: "multigravity-watch://quota"))

        case .accessoryCorner:
            Text("\(bucket.intPercent)%")
                .font(.system(size: 15, weight: .bold, design: .rounded))
                .foregroundStyle(tint)
                .widgetCurvesContent()
                .widgetLabel {
                    Gauge(value: bucket.remainingPercent, in: 0...100) {
                        Text("5h")
                    }
                    .tint(tint)
                }
                .widgetURL(URL(string: "multigravity-watch://quota"))

        case .accessoryInline:
            Text("Gemini 5h \(bucket.intPercent)% · \(entry.snapshot.pendingApprovalCount) 待批")
                .widgetURL(URL(string: "multigravity-watch://quota"))

        default:
            Text("5h \(bucket.intPercent)%")
                .widgetURL(URL(string: "multigravity-watch://quota"))
        }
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

    private var count: Int { entry.snapshot.pendingApprovalCount }
    private var tint: Color { count > 0 ? WatchWidgetColors.orange : WatchWidgetColors.green }

    var body: some View {
        switch family {
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                VStack(spacing: 0) {
                    Text("\(count)")
                        .font(.system(size: 16, weight: .bold, design: .rounded))
                        .foregroundStyle(count > 0 ? WatchWidgetColors.orange : .white)
                    Text(count > 0 ? String(localized: "待批") : String(localized: "清空"))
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
                    Text(count > 0 ? String(localized: "待审批") : String(localized: "无待批"))
                }
                .widgetURL(URL(string: "multigravity-watch://pending"))

        default:
            Text(count > 0 ? String(localized: "\(count) 项待审批") : String(localized: "全部已处理"))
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
