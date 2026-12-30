import SwiftUI
import Observation

/// 统一自绘 24×24 矢量图标路径（与 Android / Web 端像素级对齐，替代星形为 Xcode 编译锤子，Bug 对齐昆虫甲虫）。
enum WorkflowTemplateStyle {
    struct IconOption: Identifiable {
        let key: String
        let pathData: String
        let label: String
        var id: String { key }
    }

    struct ColorOption: Identifiable {
        let key: String
        let color: Color
        let label: String
        var id: String { key }
    }

    static let icons: [IconOption] = [
        IconOption(
            key: "workflow",
            pathData: "M 6 3.3 C 7.5 3.3 8.7 4.5 8.7 6 C 8.7 7.5 7.5 8.7 6 8.7 C 4.5 8.7 3.3 7.5 3.3 6 C 3.3 4.5 4.5 3.3 6 3.3 Z M 18 3.3 C 19.5 3.3 20.7 4.5 20.7 6 C 20.7 7.5 19.5 8.7 18 8.7 C 16.5 8.7 15.3 7.5 15.3 6 C 15.3 4.5 16.5 3.3 18 3.3 Z M 12 15.3 C 13.5 15.3 14.7 16.5 14.7 18 C 14.7 19.5 13.5 20.7 12 20.7 C 10.5 20.7 9.3 19.5 9.3 18 C 9.3 16.5 10.5 15.3 12 15.3 Z M 8.7 6 L 15.3 6 M 7.3 8.4 L 10.7 15.6 M 16.7 8.4 L 13.3 15.6",
            label: String(localized: "工作流")
        ),
        IconOption(
            key: "security",
            pathData: "M 12 2.5 L 19.5 5.8 L 19.5 11.5 C 19.5 16.5 16.2 20.0 12 21.5 C 7.8 20.0 4.5 16.5 4.5 11.5 L 4.5 5.8 L 12 2.5 Z M 9 12 L 11.2 14.2 L 15.4 9.8",
            label: String(localized: "安全审查")
        ),
        IconOption(
            key: "bug",
            pathData: "M 9 7.5 L 9 6.5 C 9 4.84 10.34 3.5 12 3.5 C 13.66 3.5 15 4.84 15 6.5 L 15 7.5 M 8.2 2.5 L 10 4.2 M 15.8 2.5 L 14 4.2 M 8.5 7.5 L 15.5 7.5 C 16.88 7.5 18 8.62 18 10 L 18 14 C 18 17.31 15.31 20 12 20 C 8.69 20 6 17.31 6 14 L 6 10 C 6 8.62 7.12 7.5 8.5 7.5 Z M 12 11 L 12 20 M 6 9.5 L 3.2 7.5 M 6 13.2 L 2.5 13.2 M 6.4 16.8 L 3.2 19.2 M 18 9.5 L 20.8 7.5 M 18 13.2 L 21.5 13.2 M 17.6 16.8 L 20.8 19.2",
            label: String(localized: "测试修复")
        ),
        IconOption(
            key: "search",
            pathData: "M 10.8 4 C 14.56 4 17.6 7.04 17.6 10.8 C 17.6 14.56 14.56 17.6 10.8 17.6 C 7.04 17.6 4 14.56 4 10.8 C 4 7.04 7.04 4 10.8 4 Z M 15.8 15.8 L 20.5 20.5",
            label: String(localized: "调研分析")
        ),
        IconOption(
            key: "bolt",
            pathData: "M 13.2 2.5 L 4.5 13.5 L 11.5 13.5 L 10.2 21.5 L 19.5 10.5 L 12.5 10.5 L 13.2 2.5 Z",
            label: String(localized: "快捷执行")
        ),
        IconOption(
            key: "code",
            pathData: "M 7.5 7.5 L 3 12 L 7.5 16.5 M 16.5 7.5 L 21 12 L 16.5 16.5 M 13.8 5 L 10.2 19",
            label: String(localized: "代码开发")
        ),
        IconOption(
            key: "terminal",
            pathData: "M 5.5 4 L 18.5 4 C 19.88 4 21 5.12 21 6.5 L 21 17.5 C 21 18.88 19.88 20 18.5 20 L 5.5 20 C 4.12 20 3 18.88 3 17.5 L 3 6.5 C 3 5.12 4.12 4 5.5 4 Z M 7 9.5 L 10.5 12.5 L 7 15.5 M 12.5 15.5 L 17 15.5",
            label: String(localized: "终端脚本")
        ),
        IconOption(
            key: "doc",
            pathData: "M 14 2.5 L 6.5 2.5 C 5.4 2.5 4.5 3.4 4.5 4.5 L 4.5 19.5 C 4.5 20.6 5.4 21.5 6.5 21.5 L 17.5 21.5 C 18.6 21.5 19.5 20.6 19.5 19.5 L 19.5 8 L 14 2.5 Z M 14 2.5 L 14 8 L 19.5 8 M 8.5 13 L 15.5 13 M 8.5 17 L 13.5 17",
            label: String(localized: "文档总结")
        ),
        IconOption(
            key: "build",
            pathData: "M 9 3.2 C 12.0 2.7 14.8 3.7 16.8 5.7 L 21 9.9 L 18.2 12.7 L 14 8.5 C 12.5 7.0 10.8 6.4 9 6.7 L 9 3.2 Z M 13.5 8.1 L 3.4 18.2 C 2.6 19.0 2.6 20.3 3.4 21.1 C 4.2 21.9 5.5 21.9 6.3 21.1 L 16.4 11.0",
            label: String(localized: "编译构建")
        ),
        IconOption(
            key: "sparkles",
            pathData: "M 11 4 L 12.8 9.7 L 18.5 11.5 L 12.8 13.3 L 11 19 L 9.2 13.3 L 3.5 11.5 L 9.2 9.7 L 11 4 Z M 18.5 2.8 L 18.5 7.2 M 16.3 5 L 20.7 5",
            label: String(localized: "AI 增强")
        ),
        IconOption(
            key: "git",
            pathData: "M 6 3.5 C 7.38 3.5 8.5 4.62 8.5 6 C 8.5 7.38 7.38 8.5 6 8.5 C 4.62 8.5 3.5 7.38 3.5 6 C 3.5 4.62 4.62 3.5 6 3.5 Z M 6 15.5 C 7.38 15.5 8.5 16.62 8.5 18 C 8.5 19.38 7.38 20.5 6 20.5 C 4.62 20.5 3.5 19.38 3.5 18 C 3.5 16.62 4.62 15.5 6 15.5 Z M 18 5.5 C 19.38 5.5 20.5 6.62 20.5 8 C 20.5 9.38 19.38 10.5 18 10.5 C 16.62 10.5 15.5 9.38 15.5 8 C 15.5 6.62 16.62 5.5 18 5.5 Z M 6 8.5 L 6 15.5 M 18 10.5 C 18 14.5 14.5 15.5 8.5 15.5",
            label: String(localized: "Git 分支")
        ),
        IconOption(
            key: "merge",
            pathData: "M 6 3.5 C 7.38 3.5 8.5 4.62 8.5 6 C 8.5 7.38 7.38 8.5 6 8.5 C 4.62 8.5 3.5 7.38 3.5 6 C 3.5 4.62 4.62 3.5 6 3.5 Z M 6 15.5 C 7.38 15.5 8.5 16.62 8.5 18 C 8.5 19.38 7.38 20.5 6 20.5 C 4.62 20.5 3.5 19.38 3.5 18 C 3.5 16.62 4.62 15.5 6 15.5 Z M 18 15.5 C 19.38 15.5 20.5 16.62 20.5 18 C 20.5 19.38 19.38 20.5 18 20.5 C 16.62 20.5 15.5 19.38 15.5 18 C 15.5 16.62 16.62 15.5 18 15.5 Z M 6 8.5 L 6 15.5 M 6 8.5 C 6 13.5 11 18 15.5 18",
            label: String(localized: "分支合并")
        ),
        IconOption(
            key: "pipeline",
            pathData: "M 4.5 11 C 5.0 6.8 8.6 3.8 12.8 4.0 C 15.8 4.1 18.4 5.8 19.6 8.5 M 20 4.5 L 20 8.8 L 15.7 8.8 M 19.5 13 C 19.0 17.2 15.4 20.2 11.2 20.0 C 8.2 19.9 5.6 18.2 4.4 15.5 M 4 19.5 L 4 15.2 L 8.3 15.2",
            label: String(localized: "流水线")
        ),
        IconOption(
            key: "checklist",
            pathData: "M 3.5 7.5 L 5.8 9.8 L 9.8 5.5 M 13 7.8 L 20.5 7.8 M 3.5 16.5 L 5.8 18.8 L 9.8 14.5 M 13 16.8 L 20.5 16.8",
            label: String(localized: "流程清单")
        ),
        IconOption(
            key: "report",
            pathData: "M 3.5 4 L 3.5 20 L 20.5 20 M 8 16.5 L 8 12 M 12.8 16.5 L 12.8 8.5 M 17.6 16.5 L 17.6 5.5",
            label: String(localized: "分析报告")
        )
    ]

    static let colors: [ColorOption] = [
        ColorOption(key: "indigo", color: .indigo, label: String(localized: "靛蓝")),
        ColorOption(key: "green", color: .green, label: String(localized: "翠绿")),
        ColorOption(key: "blue", color: .blue, label: String(localized: "湛蓝")),
        ColorOption(key: "cyan", color: .cyan, label: String(localized: "天青")),
        ColorOption(key: "orange", color: .orange, label: String(localized: "活力橙")),
        ColorOption(key: "red", color: .red, label: String(localized: "珊瑚红")),
        ColorOption(key: "teal", color: .teal, label: String(localized: "青碧"))
    ]

    static func normalizedIconKey(_ key: String) -> String {
        if key == "star" { return "build" }
        if let slashKey = WorkflowTemplateDefaults.slashIconKey(from: key) {
            return "\(WorkflowTemplateDefaults.slashIconPrefix)\(slashKey)"
        }
        return icons.contains(where: { $0.key == key }) ? key : "workflow"
    }

    static func slashIconLabel(for slashKey: String) -> String {
        switch slashKey {
        case "swarm_bee": return "/swarm"
        case "chat_add_on": return "/btw"
        case "ballot": return "/plan"
        case "forum": return "/grill-me"
        case "timer": return "/goal"
        case "collapse_all": return "/compact"
        case "schedule": return "/automation"
        case "language": return "/browser"
        case "graph_2": return "/teamwork"
        case "lightbulb_2": return "/learn"
        case "bolt": return "/boost"
        case "code_blocks": return String(localized: "技能")
        default: return String(localized: "系统")
        }
    }

    static func pathData(for key: String) -> String {
        let normalized = normalizedIconKey(key)
        return icons.first(where: { $0.key == normalized })?.pathData ?? icons[0].pathData
    }

    static func color(for key: String) -> Color {
        colors.first(where: { $0.key == key })?.color ?? .indigo
    }

    private static let cgPathCache = NSCache<NSString, CGPathBox>()

    private final class CGPathBox: NSObject {
        let path: CGPath
        init(path: CGPath) { self.path = path }
    }

    static func cachedCGPath(for key: String) -> CGPath {
        let resolved = normalizedIconKey(key)
        if let hit = cgPathCache.object(forKey: resolved as NSString) {
            return hit.path
        }
        let parsed = parseSVGPath(pathData(for: resolved))
        cgPathCache.setObject(CGPathBox(path: parsed), forKey: resolved as NSString)
        return parsed
    }

    private static func parseSVGPath(_ d: String) -> CGPath {
        let path = CGMutablePath()
        let scanner = Scanner(string: d)
        scanner.charactersToBeSkipped = CharacterSet.whitespacesAndNewlines.union(CharacterSet(charactersIn: ","))
        let cmdSet = CharacterSet(charactersIn: "MLCQZmlcqz")
        var cmd = ""

        while !scanner.isAtEnd {
            if let scannedCmd = scanner.scanCharacters(from: cmdSet) {
                for ch in scannedCmd {
                    cmd = String(ch)
                    if cmd.uppercased() == "Z" {
                        path.closeSubpath()
                    }
                }
                continue
            }
            switch cmd.uppercased() {
            case "M":
                if let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.move(to: CGPoint(x: x, y: y))
                    cmd = "L"
                } else {
                    return path
                }
            case "L":
                if let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addLine(to: CGPoint(x: x, y: y))
                } else {
                    return path
                }
            case "C":
                if let x1 = scanner.scanDouble(), let y1 = scanner.scanDouble(),
                   let x2 = scanner.scanDouble(), let y2 = scanner.scanDouble(),
                   let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addCurve(
                        to: CGPoint(x: x, y: y),
                        control1: CGPoint(x: x1, y: y1),
                        control2: CGPoint(x: x2, y: y2)
                    )
                } else {
                    return path
                }
            case "Q":
                if let x1 = scanner.scanDouble(), let y1 = scanner.scanDouble(),
                   let x = scanner.scanDouble(), let y = scanner.scanDouble() {
                    path.addQuadCurve(to: CGPoint(x: x, y: y), control: CGPoint(x: x1, y: y1))
                } else {
                    return path
                }
            default:
                return path
            }
        }
        return path
    }
}

private struct WorkflowVectorIconShape: Shape {
    let iconKey: String

    func path(in rect: CGRect) -> Path {
        let base = WorkflowTemplateStyle.cachedCGPath(for: iconKey)
        let scale = min(rect.width, rect.height) / 24.0
        var transform = CGAffineTransform(scaleX: scale, y: scale)
        let offsetX = (rect.width - 24.0 * scale) / 2.0
        let offsetY = (rect.height - 24.0 * scale) / 2.0
        transform = transform.concatenating(CGAffineTransform(translationX: offsetX, y: offsetY))
        if let transformed = base.copy(using: &transform) {
            return Path(transformed)
        }
        return Path()
    }
}

struct WorkflowVectorIconView: View {
    let iconKey: String
    var size: CGFloat = 18
    var color: Color = .primary

    var body: some View {
        if let slashKey = WorkflowTemplateDefaults.slashIconKey(from: iconKey) {
            if slashKey == "swarm_bee" {
                SwarmPixelBeeSpriteView(
                    name: "coordinator",
                    pose: .landed,
                    width: size * 1.22,
                    height: size
                )
            } else {
                SlashCommandShape(iconKey: slashKey)
                    .fill(style: FillStyle(eoFill: false))
                    .foregroundColor(color)
                    .frame(width: size, height: size)
            }
        } else {
            WorkflowVectorIconShape(iconKey: iconKey)
                .stroke(
                    color,
                    style: StrokeStyle(
                        lineWidth: max(1.4, size * (2.1 / 24.0)),
                        lineCap: .round,
                        lineJoin: .round
                    )
                )
                .frame(width: size, height: size)
        }
    }
}

/// 混合模式模板仓库：本地 UserDefaults 毫秒级兜底 + Go 网关跨端同步。
@MainActor
@Observable
public final class WorkflowTemplateStore {
    public static let shared = WorkflowTemplateStore()
    private static let cacheKey = "agy_workflow_templates_v1"

    public private(set) var templates: [WorkflowTemplateRecord]
    public private(set) var isSyncing = false
    public var syncError: String?
    private var mutationGeneration: Int = 0

    private init() {
        let cached = Self.loadCache() ?? WorkflowTemplateDefaults.canonicalAll
        self.templates = WorkflowTemplateRecord.partitioned(cached)
    }

    private static func loadCache() -> [WorkflowTemplateRecord]? {
        guard let data = UserDefaults.standard.data(forKey: cacheKey) else { return nil }
        return try? JSONDecoder().decode([WorkflowTemplateRecord].self, from: data)
    }

    private static func saveCache(_ list: [WorkflowTemplateRecord]) {
        if let data = try? JSONEncoder().encode(list) {
            UserDefaults.standard.set(data, forKey: cacheKey)
        }
    }

    public func refresh() async {
        guard let baseURL = AppSettings.shared.serverURL else { return }
        let startGen = mutationGeneration
        do {
            let resp = try await APIClient.shared.fetchWorkflowTemplates(baseURL: baseURL)
            guard mutationGeneration == startGen else { return }
            let partitioned = WorkflowTemplateRecord.partitioned(resp.templates)
            if partitioned != templates {
                templates = partitioned
                Self.saveCache(partitioned)
            }
            if syncError != nil { syncError = nil }
        } catch {
            // 离线兜底：保留本地缓存，不打断使用
        }
    }

    public func applyAndSync(_ next: [WorkflowTemplateRecord]) {
        mutationGeneration &+= 1
        let gen = mutationGeneration
        let partitioned = WorkflowTemplateRecord.partitioned(next)
        templates = partitioned
        Self.saveCache(partitioned)
        syncError = nil

        guard let baseURL = AppSettings.shared.serverURL else { return }
        isSyncing = true
        Task {
            defer {
                if mutationGeneration == gen {
                    isSyncing = false
                }
            }
            do {
                let resp = try await APIClient.shared.saveWorkflowTemplates(partitioned, baseURL: baseURL)
                guard mutationGeneration == gen else { return }
                let serverPartitioned = WorkflowTemplateRecord.partitioned(resp.templates)
                if serverPartitioned != templates {
                    templates = serverPartitioned
                    Self.saveCache(serverPartitioned)
                }
            } catch {
                guard mutationGeneration == gen else { return }
                syncError = String(localized: "已保存本机缓存，网关同步失败：\(error.localizedDescription)")
            }
        }
    }

    public func upsert(_ item: WorkflowTemplateRecord) {
        let next = WorkflowSwipePolicy.upserted(
            templates,
            item: item,
            id: \.id,
            inQuickMenu: \.inQuickMenu
        )
        applyAndSync(next)
    }

    public func delete(id: String) {
        let next = templates.filter { $0.id != id }
        applyAndSync(next)
    }

    public func resetToDefaults() {
        mutationGeneration &+= 1
        let gen = mutationGeneration
        let defaults = WorkflowTemplateRecord.partitioned(WorkflowTemplateDefaults.canonicalAll)
        templates = defaults
        Self.saveCache(defaults)
        syncError = nil

        guard let baseURL = AppSettings.shared.serverURL else { return }
        isSyncing = true
        Task {
            defer {
                if mutationGeneration == gen {
                    isSyncing = false
                }
            }
            do {
                let resp = try await APIClient.shared.resetWorkflowTemplates(baseURL: baseURL)
                guard mutationGeneration == gen else { return }
                let serverPartitioned = WorkflowTemplateRecord.partitioned(resp.templates)
                if serverPartitioned != templates {
                    templates = serverPartitioned
                    Self.saveCache(serverPartitioned)
                }
            } catch {
                guard mutationGeneration == gen else { return }
                syncError = String(localized: "已重置本机列表，网关同步失败：\(error.localizedDescription)")
            }
        }
    }
}

private struct EditorDraft: Identifiable {
    let id: String
    let isNew: Bool
    var record: WorkflowTemplateRecord
}

private struct RowFramePreferenceKey: PreferenceKey {
    static var defaultValue: [String: CGRect] { [:] }
    static func reduce(value: inout [String: CGRect], nextValue: () -> [String: CGRect]) {
        value.merge(nextValue(), uniquingKeysWith: { _, new in new })
    }
}

private struct MoreHeaderFrameKey: PreferenceKey {
    static var defaultValue: CGRect? { nil }
    static func reduce(value: inout CGRect?, nextValue: () -> CGRect?) {
        if let v = nextValue() { value = v }
    }
}

private struct WorkflowDragLayout {
    var rowDisplacements: [String: CGFloat] = [:]
    var moreSectionOffset: CGFloat = 0
    var footerOffset: CGFloat = 0
}

private final class WorkflowFrameCache {
    var rowFrames: [String: CGRect] = [:]
    var moreHeaderFrame: CGRect = .zero
}

/// 动态多智能体工作流模板选择与管理抽屉（直接满屏、双分区配置、编辑模式点击整卡编辑）。
public struct WorkflowTemplateSheet: View {
    private static let guideDismissedKey = "agy_wf_quick_guide_dismissed_v1"

    @Environment(\.dismiss) private var dismiss
    @Environment(\.layoutDirection) private var layoutDirection
    @Environment(\.scenePhase) private var scenePhase
    @State private var store = WorkflowTemplateStore.shared
    @State private var isEditing: Bool
    @State private var editorDraft: EditorDraft?
    @State private var pendingScrollToNewId: String?
    @State private var showResetConfirm = false
    @State private var guideDismissed: Bool = UserDefaults.standard.bool(forKey: guideDismissedKey)
    @State private var availableSlashCommands: [SlashCommandOption]
    @State private var isLoadingSlashCommands = false

    // Cross-section drag-and-drop state (edit mode only)
    @State private var draggingId: String?
    @State private var dragStartIndex: Int?
    @State private var dragStartGlobalY: CGFloat?
    @State private var dragTargetInQuickMenu: Bool?
    @State private var dragInsertInTargetSection: Int = 0
    @State private var dragOffsetY: CGFloat = 0
    @State private var dragBaseFrames: [String: CGRect] = [:]
    @State private var dragBaseMoreHeaderFrame: CGRect = .zero
    // Non-observable reference caches so frame & per-row swipe updates never invalidate the whole sheet.
    @State private var frameCache = WorkflowFrameCache()
    @State private var swipeController = WorkflowSwipeController()
    // Automatically resets to false if UIKit cancels an active reorder DragGesture without calling onEnded.
    @GestureState private var isReorderGestureActive = false

    private let cardSpacing: CGFloat = 10
    private let sectionSpacing: CGFloat = 14

    public let cascadeId: String?
    public let workspaceUri: String?
    public let projectId: String?
    public let onSelectTemplate: (String) -> Void

    public init(
        initialEditing: Bool = false,
        slashCommands: [SlashCommandOption] = [],
        cascadeId: String? = nil,
        workspaceUri: String? = nil,
        projectId: String? = nil,
        onSelectTemplate: @escaping (String) -> Void
    ) {
        self._isEditing = State(initialValue: initialEditing)
        self._availableSlashCommands = State(initialValue: slashCommands)
        self.cascadeId = cascadeId
        self.workspaceUri = workspaceUri
        self.projectId = projectId
        self.onSelectTemplate = onSelectTemplate
    }

    private var quickItems: [(index: Int, item: WorkflowTemplateRecord)] {
        store.templates.enumerated().compactMap { $0.element.inQuickMenu ? ($0.offset, $0.element) : nil }
    }

    private var moreItems: [(index: Int, item: WorkflowTemplateRecord)] {
        store.templates.enumerated().compactMap { !$0.element.inQuickMenu ? ($0.offset, $0.element) : nil }
    }

    private var draggingInQuickMenu: Bool? {
        guard let start = dragStartIndex, store.templates.indices.contains(start) else { return nil }
        return store.templates[start].inQuickMenu
    }

    public var body: some View {
        let dragLayout = computeDragLayout()

        NavigationStack {
            ScrollViewReader { scrollProxy in
            ScrollView {
                VStack(alignment: .leading, spacing: sectionSpacing) {
                    if !guideDismissed {
                        WorkflowQuickGuideBanner(
                            isEditing: isEditing,
                            onEnterEdit: {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.easeInOut(duration: 0.2)) {
                                    isEditing = true
                                }
                            },
                            onDismiss: {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                UserDefaults.standard.set(true, forKey: Self.guideDismissedKey)
                                withAnimation(.easeOut(duration: 0.18)) {
                                    guideDismissed = true
                                }
                            }
                        )
                    }

                    if let errorMsg = store.syncError {
                        Text(errorMsg)
                            .font(.system(size: 12.5))
                            .foregroundColor(.red)
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.red.opacity(0.1))
                            .cornerRadius(10)
                    }

                    if store.templates.isEmpty {
                        VStack(spacing: 12) {
                            Text("暂无 Workflow 模板")
                                .font(.system(size: 14))
                                .foregroundColor(.secondary)
                            HStack(spacing: 12) {
                                Button("+ 新增模板") {
                                    openNewEditor(inQuickMenu: false)
                                }
                                .buttonStyle(.borderedProminent)
                                .tint(.indigo)

                                Button("恢复默认") {
                                    store.resetToDefaults()
                                }
                                .buttonStyle(.bordered)
                            }
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 28)
                    } else {
                        // Section 1: 长按快捷菜单
                        sectionHeader(
                            title: String(localized: "长按快捷菜单"),
                            subtitle: isEditing ? String(localized: "拖拽至此置入长按上滑菜单") : String(localized: "长按聊天栏 Workflow 上滑直达"),
                            count: quickItems.count
                        )

                        if quickItems.isEmpty {
                            let highlightDrop = draggingId != nil && dragTargetInQuickMenu == true
                            emptyQuickMenuDropZone(isHighlighted: highlightDrop)
                                .zIndex(0)
                        } else {
                            VStack(spacing: cardSpacing) {
                                ForEach(quickItems, id: \.item.id) { entry in
                                    templateRowView(
                                        index: entry.index,
                                        item: entry.item,
                                        displacement: dragLayout.rowDisplacements[entry.item.id] ?? 0
                                    )
                                }
                            }
                            .zIndex(draggingInQuickMenu == true ? 20 : 1)
                        }

                        // Section 2: 更多模板
                        sectionHeader(
                            title: String(localized: "更多模板"),
                            subtitle: isEditing ? String(localized: "点击卡片编辑，按住 ≡ 可拖入上方快捷菜单") : String(localized: "点击模板直接填入输入框"),
                            count: moreItems.count
                        )
                        .padding(.top, 4)
                        .background {
                            if isEditing {
                                GeometryReader { geo in
                                    Color.clear.preference(
                                        key: MoreHeaderFrameKey.self,
                                        value: geo.frame(in: .named("wfScrollContent"))
                                    )
                                }
                            }
                        }
                        .offset(y: dragLayout.moreSectionOffset)
                        .animation(draggingId == nil ? nil : .snappy(duration: 0.18), value: dragLayout.moreSectionOffset)
                        .zIndex(0)

                        if moreItems.isEmpty {
                            if isEditing {
                                let highlightDrop = draggingId != nil && dragTargetInQuickMenu == false
                                emptyMoreTemplatesDropZone(isHighlighted: highlightDrop)
                                    .offset(y: dragLayout.moreSectionOffset)
                                    .animation(draggingId == nil ? nil : .snappy(duration: 0.18), value: dragLayout.moreSectionOffset)
                                    .zIndex(0)
                            } else {
                                Text("全部模板已加入长按快捷菜单")
                                    .font(.system(size: 12.5))
                                    .foregroundColor(.secondary)
                                    .frame(maxWidth: .infinity, alignment: .center)
                                    .padding(.vertical, 16)
                            }
                        } else {
                            VStack(spacing: cardSpacing) {
                                ForEach(moreItems, id: \.item.id) { entry in
                                    templateRowView(
                                        index: entry.index,
                                        item: entry.item,
                                        displacement: dragLayout.rowDisplacements[entry.item.id] ?? 0
                                    )
                                }
                            }
                            .zIndex(draggingInQuickMenu == false ? 20 : 1)
                        }
                    }

                    if isEditing {
                        Button(role: .destructive) {
                            showResetConfirm = true
                        } label: {
                            Text("恢复默认模板")
                                .font(.system(size: 14, weight: .medium))
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 8)
                        }
                        .padding(.top, 4)
                        .offset(y: dragLayout.footerOffset)
                        .animation(draggingId == nil ? nil : .snappy(duration: 0.18), value: dragLayout.footerOffset)
                        .zIndex(0)
                    }
                }
                .padding(16)
                .padding(.bottom, max(0, dragLayout.footerOffset))
                .coordinateSpace(name: "wfScrollContent")
                .background {
                    WorkflowScrollSwipeBridge(
                        frameCache: frameCache,
                        swipeController: swipeController,
                        isEnabled: {
                            !WorkflowSwipePolicy.shouldScrollBeDisabled(
                                draggingId: draggingId,
                                isReorderGestureActive: isReorderGestureActive
                            )
                        },
                        isEditing: { isEditing },
                        isRTL: layoutDirection == .rightToLeft
                    )
                }
                .onPreferenceChange(RowFramePreferenceKey.self) { frames in
                    if draggingId == nil {
                        frameCache.rowFrames = frames
                    }
                }
                .onPreferenceChange(MoreHeaderFrameKey.self) { frame in
                    if draggingId == nil, let frame {
                        frameCache.moreHeaderFrame = frame
                    }
                }
            }
            .scrollDisabled(
                WorkflowSwipePolicy.shouldScrollBeDisabled(
                    draggingId: draggingId,
                    isReorderGestureActive: isReorderGestureActive
                )
            )
            .onChange(of: isReorderGestureActive) { _, active in
                if !active && draggingId != nil {
                    cancelActiveReorderDrag()
                }
            }
            .onChange(of: draggingId) { _, newDraggingId in
                if newDraggingId != nil && !isReorderGestureActive {
                    cancelActiveReorderDrag()
                }
            }
            .onChange(of: isEditing) { _, editing in
                if !editing && draggingId != nil {
                    cancelActiveReorderDrag()
                }
            }
            .onChange(of: scenePhase) { _, phase in
                if phase != .active && draggingId != nil {
                    cancelActiveReorderDrag()
                }
            }
            .onChange(of: store.templates.map(\.id)) { _, ids in
                let validIds = Set(ids)
                swipeController.prune(keeping: validIds)
                if let activeDragId = draggingId, !validIds.contains(activeDragId) {
                    cancelActiveReorderDrag()
                }
            }
            .onDisappear {
                swipeController.closeOpenRow(animated: false)
                if draggingId != nil {
                    cancelActiveReorderDrag()
                }
            }
            .navigationTitle("Workflow 模板")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        swipeController.closeOpenRow()
                        withAnimation(.easeInOut(duration: 0.2)) {
                            isEditing.toggle()
                        }
                    } label: {
                        Image(systemName: isEditing ? "checkmark" : "pencil")
                            .font(.system(size: 15, weight: .semibold))
                    }
                    .accessibilityLabel(isEditing ? String(localized: "完成") : String(localized: "编辑"))
                }

                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        swipeController.closeOpenRow()
                        if draggingId != nil {
                            cancelActiveReorderDrag()
                        }
                        openNewEditor(inQuickMenu: false)
                    } label: {
                        Image(systemName: "plus")
                            .font(.system(size: 16, weight: .semibold))
                    }
                    .accessibilityLabel("新增 Workflow 模板")
                }
            }
            .sheet(item: $editorDraft, onDismiss: {
                if let targetId = pendingScrollToNewId {
                    pendingScrollToNewId = nil
                    withAnimation(.snappy(duration: 0.28)) {
                        scrollProxy.scrollTo(targetId, anchor: .center)
                    }
                }
            }) { draft in
                WorkflowTemplateEditorSheet(
                    isNew: draft.isNew,
                    initial: draft.record,
                    slashCommands: availableSlashCommands,
                    isLoadingSlashCommands: isLoadingSlashCommands
                ) { saved in
                    let wasNew = draft.isNew
                    store.upsert(saved)
                    if wasNew {
                        pendingScrollToNewId = saved.id
                    }
                }
            }
            }
            .alert("恢复默认模板", isPresented: $showResetConfirm) {
                Button("取消", role: .cancel) {}
                Button("确认恢复", role: .destructive) {
                    store.resetToDefaults()
                }
            } message: {
                Text("将恢复为系统初始的 4 个模板，当前自定义模板、快捷菜单配置和排序会被替换。")
            }
            .task {
                async let refreshTask: Void = store.refresh()
                if availableSlashCommands.isEmpty, let url = AppSettings.shared.serverURL {
                    isLoadingSlashCommands = true
                    if let fetched = try? await APIClient.shared.fetchSlashCommands(
                        baseURL: url,
                        cascadeId: cascadeId,
                        workspaceUri: workspaceUri,
                        projectId: projectId
                    ), !fetched.isEmpty {
                        availableSlashCommands = fetched
                    }
                    isLoadingSlashCommands = false
                }
                await refreshTask
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
    }

    @ViewBuilder
    private func sectionHeader(title: String, subtitle: String, count: Int) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            Text(title)
                .font(.system(size: 13.5, weight: .bold))
                .foregroundColor(.primary)
                .lineLimit(1)
                .layoutPriority(1)
            Text("\(count)")
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundColor(.secondary)
                .padding(.horizontal, 6)
                .padding(.vertical, 1)
                .background(Color(uiColor: .tertiarySystemFill))
                .clipShape(Capsule())
                .layoutPriority(1)
            Spacer(minLength: 8)
            Text(subtitle)
                .font(.system(size: 11))
                .foregroundColor(.secondary)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
        .padding(.horizontal, 2)
    }

    @ViewBuilder
    private func emptyQuickMenuDropZone(isHighlighted: Bool) -> some View {
        let content = VStack(spacing: 5) {
            Text(isEditing ? String(localized: "按住下方模板左侧 ≡ 向上拖入此处") : String(localized: "暂未添加快捷模板"))
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(isHighlighted ? .indigo : .primary)
            Text(isEditing ? String(localized: "拖入后即可在聊天栏长按 Workflow 上滑直达") : String(localized: "点击进入编辑，或编辑单个模板开启「加入长按快捷菜单」"))
                .font(.system(size: 11.5))
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 14)
        .padding(.vertical, 18)
        .background(isHighlighted ? Color.indigo.opacity(0.10) : Color(uiColor: .secondarySystemBackground).opacity(0.55))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .strokeBorder(
                    isHighlighted ? Color.indigo : Color(uiColor: .separator),
                    style: StrokeStyle(lineWidth: isHighlighted ? 1.5 : 1, dash: [6, 4])
                )
        )

        if isEditing {
            content
        } else {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.2)) {
                    isEditing = true
                }
            } label: {
                content
            }
            .buttonStyle(.plain)
        }
    }

    @ViewBuilder
    private func emptyMoreTemplatesDropZone(isHighlighted: Bool) -> some View {
        VStack(spacing: 4) {
            Text("拖至此处可移出长按快捷菜单")
                .font(.system(size: 13, weight: .semibold))
                .foregroundColor(isHighlighted ? .indigo : .secondary)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 14)
        .padding(.vertical, 16)
        .background(isHighlighted ? Color.indigo.opacity(0.08) : Color.clear)
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .strokeBorder(
                    isHighlighted ? Color.indigo : Color(uiColor: .separator),
                    style: StrokeStyle(lineWidth: isHighlighted ? 1.5 : 1, dash: [6, 4])
                )
        )
    }

    @ViewBuilder
    private func templateRowView(index: Int, item: WorkflowTemplateRecord, displacement: CGFloat) -> some View {
        let isDragging = draggingId == item.id

        WorkflowSwipeableRow(
            item: item,
            isEditing: isEditing,
            isDragging: isDragging,
            swipeState: swipeController.offsetState(for: item.id),
            swipeController: swipeController,
            onSelect: {
                swipeController.closeOpenRow()
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                onSelectTemplate(item.localizedTemplatePrompt)
                dismiss()
            },
            onEdit: {
                swipeController.closeOpenRow()
                editorDraft = EditorDraft(id: item.id, isNew: false, record: item)
            },
            onDelete: {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                swipeController.closeRow(item.id, animated: false)
                withAnimation(.snappy(duration: 0.2)) {
                    store.delete(id: item.id)
                }
            },
            dragHandleGesture: dragGesture(for: item, index: index)
        )
        .id(item.id)
        .background {
            GeometryReader { geo in
                Color.clear.preference(
                    key: RowFramePreferenceKey.self,
                    value: [item.id: geo.frame(in: .named("wfScrollContent"))]
                )
            }
        }
        .offset(y: isDragging ? dragOffsetY : displacement)
        .zIndex(isDragging ? 50 : 0)
        .animation((isDragging || draggingId == nil) ? nil : .snappy(duration: 0.18), value: displacement)
    }

    private func quickSectionDelta(
        startInQuick: Bool,
        targetInQuick: Bool,
        origQuickCount: Int,
        draggedHeight: CGFloat
    ) -> CGFloat {
        if startInQuick == targetInQuick { return 0 }
        if targetInQuick {
            return origQuickCount == 0 ? 0 : (draggedHeight + cardSpacing)
        }
        return origQuickCount <= 1 ? -(draggedHeight + sectionSpacing) : -(draggedHeight + cardSpacing)
    }

    private func computeDragLayout() -> WorkflowDragLayout {
        guard let dId = draggingId,
              let start = dragStartIndex,
              let targetQuick = dragTargetInQuickMenu,
              store.templates.indices.contains(start) else {
            return WorkflowDragLayout()
        }

        let draggedItem = store.templates[start]
        let startInQuick = draggedItem.inQuickMenu
        let draggedHeight = dragBaseFrames[dId]?.height ?? 68
        let draggedStep = draggedHeight + cardSpacing

        let origQuick = store.templates.filter(\.inQuickMenu)
        let origMore = store.templates.filter { !$0.inQuickMenu }

        let deltaQuick = quickSectionDelta(
            startInQuick: startInQuick,
            targetInQuick: targetQuick,
            origQuickCount: origQuick.count,
            draggedHeight: draggedHeight
        )

        let deltaMore: CGFloat = {
            if startInQuick == targetQuick { return 0 }
            if targetQuick {
                return origMore.count <= 1 ? -(draggedHeight + sectionSpacing) : -draggedStep
            } else {
                return origMore.isEmpty ? 0 : draggedStep
            }
        }()

        var displacements: [String: CGFloat] = [:]

        func populateDisplacements(
            origSection: [WorkflowTemplateRecord],
            insertDragged: Bool,
            sectionTopShift: CGFloat
        ) {
            guard let firstId = origSection.first?.id,
                  let origTopY = dragBaseFrames[firstId]?.minY else {
                return
            }
            var preview = origSection.filter { $0.id != dId }
            if insertDragged {
                let slot = min(max(0, dragInsertInTargetSection), preview.count)
                preview.insert(draggedItem, at: slot)
            }
            var cursorY = origTopY + sectionTopShift
            for record in preview {
                let h = dragBaseFrames[record.id]?.height ?? 68
                if record.id != dId, let origY = dragBaseFrames[record.id]?.minY {
                    displacements[record.id] = cursorY - origY
                }
                cursorY += h + cardSpacing
            }
        }

        populateDisplacements(
            origSection: origQuick,
            insertDragged: targetQuick,
            sectionTopShift: 0
        )
        populateDisplacements(
            origSection: origMore,
            insertDragged: !targetQuick,
            sectionTopShift: deltaQuick
        )

        return WorkflowDragLayout(
            rowDisplacements: displacements,
            moreSectionOffset: deltaQuick,
            footerOffset: deltaQuick + deltaMore
        )
    }

    private func updateDragTarget(startIndex: Int, offsetY: CGFloat) {
        let list = store.templates
        guard list.indices.contains(startIndex) else { return }
        let draggedItem = list[startIndex]
        guard let baseFrame = dragBaseFrames[draggedItem.id],
              dragBaseMoreHeaderFrame != .zero else {
            return
        }

        let startInQuick = draggedItem.inQuickMenu
        let currentMidY = baseFrame.midY + offsetY
        let draggedHeight = baseFrame.height
        let origQuickCount = list.filter(\.inQuickMenu).count

        let currentMoreHeaderShift = quickSectionDelta(
            startInQuick: startInQuick,
            targetInQuick: dragTargetInQuickMenu ?? startInQuick,
            origQuickCount: origQuickCount,
            draggedHeight: draggedHeight
        )

        let visualMoreHeaderMinY = dragBaseMoreHeaderFrame.minY + currentMoreHeaderShift
        let visualMoreHeaderMaxY = dragBaseMoreHeaderFrame.maxY + currentMoreHeaderShift
        let wasInQuick = dragTargetInQuickMenu ?? startInQuick
        let nextInQuick = wasInQuick
            ? (currentMidY <= visualMoreHeaderMaxY)
            : (currentMidY < visualMoreHeaderMinY)

        let destSectionShift = nextInQuick
            ? 0
            : quickSectionDelta(
                startInQuick: startInQuick,
                targetInQuick: false,
                origQuickCount: origQuickCount,
                draggedHeight: draggedHeight
            )

        let destOthers = list.enumerated().filter {
            $0.offset != startIndex && $0.element.inQuickMenu == nextInQuick
        }
        var insertAt = 0
        for entry in destOthers {
            let mid = (dragBaseFrames[entry.element.id]?.midY ?? 0) + destSectionShift
            if currentMidY > mid {
                insertAt += 1
            } else {
                break
            }
        }

        if nextInQuick != dragTargetInQuickMenu || insertAt != dragInsertInTargetSection {
            dragTargetInQuickMenu = nextInQuick
            dragInsertInTargetSection = insertAt
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }
    }

    private func cancelActiveReorderDrag() {
        var tx = Transaction()
        tx.disablesAnimations = true
        withTransaction(tx) {
            draggingId = nil
            dragStartIndex = nil
            dragStartGlobalY = nil
            dragBaseFrames = [:]
            dragBaseMoreHeaderFrame = .zero
            dragTargetInQuickMenu = nil
            dragInsertInTargetSection = 0
            dragOffsetY = 0
        }
    }

    private func dragGesture(for item: WorkflowTemplateRecord, index: Int) -> some Gesture {
        DragGesture(minimumDistance: 1, coordinateSpace: .global)
            .updating($isReorderGestureActive) { _, state, _ in
                state = true
            }
            .onChanged { value in
                if draggingId == nil {
                    swipeController.closeOpenRow(animated: false)
                    draggingId = item.id
                    dragStartIndex = index
                    dragStartGlobalY = value.startLocation.y
                    dragBaseFrames = frameCache.rowFrames
                    dragBaseMoreHeaderFrame = frameCache.moreHeaderFrame
                    dragTargetInQuickMenu = item.inQuickMenu
                    let posInSection = store.templates[..<index].filter { $0.inQuickMenu == item.inQuickMenu }.count
                    dragInsertInTargetSection = posInSection
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
                let originY = dragStartGlobalY ?? value.startLocation.y
                dragOffsetY = value.location.y - originY
                if let start = dragStartIndex {
                    updateDragTarget(startIndex: start, offsetY: dragOffsetY)
                }
            }
            .onEnded { _ in
                let start = dragStartIndex
                let targetQuick = dragTargetInQuickMenu
                let insertSlot = dragInsertInTargetSection
                var tx = Transaction()
                tx.disablesAnimations = true
                withTransaction(tx) {
                    if let start, let targetQuick,
                       store.templates.indices.contains(start) {
                        var next = store.templates
                        var moved = next.remove(at: start)
                        let oldInQuick = moved.inQuickMenu
                        moved.inQuickMenu = targetQuick
                        let quickOthersCount = next.filter(\.inQuickMenu).count
                        let destGlobalIdx = targetQuick
                            ? min(max(0, insertSlot), quickOthersCount)
                            : min(max(quickOthersCount, quickOthersCount + insertSlot), next.count)
                        next.insert(moved, at: destGlobalIdx)
                        if targetQuick != oldInQuick || destGlobalIdx != start {
                            store.applyAndSync(next)
                        }
                    }
                    draggingId = nil
                    dragStartIndex = nil
                    dragStartGlobalY = nil
                    dragBaseFrames = [:]
                    dragBaseMoreHeaderFrame = .zero
                    dragTargetInQuickMenu = nil
                    dragInsertInTargetSection = 0
                    dragOffsetY = 0
                }
            }
    }

    private func openNewEditor(inQuickMenu: Bool) {
        let newRecord = WorkflowTemplateRecord(
            id: "wf_\(UUID().uuidString.lowercased())",
            title: "",
            subtitle: "",
            icon: "workflow",
            color: "indigo",
            templatePrompt: "",
            inQuickMenu: inQuickMenu
        )
        editorDraft = EditorDraft(id: newRecord.id, isNew: true, record: newRecord)
    }
}

/// 顶部可关闭的「微缩手势示意引导卡」
private struct WorkflowQuickGuideBanner: View {
    let isEditing: Bool
    let onEnterEdit: () -> Void
    let onDismiss: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            // 左侧：微缩长按上滑手势示意图
            VStack(spacing: 3) {
                VStack(spacing: 2) {
                    RoundedRectangle(cornerRadius: 2.5)
                        .fill(Color.primary.opacity(0.18))
                        .frame(width: 44, height: 6)
                    RoundedRectangle(cornerRadius: 2.5)
                        .fill(Color.indigo.opacity(0.55))
                        .frame(width: 44, height: 7)
                }
                .padding(4)
                .background(Color(uiColor: .systemBackground).opacity(0.85))
                .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.7)
                )

                Image(systemName: "arrow.up")
                    .font(.system(size: 8.5, weight: .bold))
                    .foregroundColor(.indigo)

                Text("工作流")
                    .font(.system(size: 7.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color(uiColor: .systemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 4, style: .continuous)
                            .stroke(Color.secondary.opacity(0.35), lineWidth: 0.7)
                    )
            }
            .padding(6)
            .background(Color.indigo.opacity(0.08))
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))

            VStack(alignment: .leading, spacing: 4) {
                HStack(alignment: .top) {
                    Text("长按上滑，快捷输入常用模板")
                        .font(.system(size: 13.5, weight: .bold))
                        .foregroundColor(.primary)
                    Spacer(minLength: 4)
                    Button(action: onDismiss) {
                        Image(systemName: "xmark")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                            .frame(width: 22, height: 22)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("关闭引导")
                }

                Text("聊天栏长按 Workflow 上滑松手即可填入；编辑后按住 ≡ 可拖入「长按快捷菜单」")
                    .font(.system(size: 11.5))
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)

                if !isEditing {
                    Button(action: onEnterEdit) {
                        Text("去配置 ›")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.indigo)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 4)
                            .background(Color.indigo.opacity(0.14))
                            .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .padding(.top, 2)
                }
            }
        }
        .padding(12)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .strokeBorder(Color.indigo.opacity(0.22), lineWidth: 0.8)
        )
    }
}

/// Per-row `@Observable` horizontal swipe offset box so 120Hz swipe frames invalidate
/// only the single swiping card rather than the enclosing `WorkflowTemplateSheet`.
@MainActor
@Observable
private final class WorkflowRowSwipeOffset {
    var offsetX: CGFloat = 0
}

/// Non-observable coordinator holding per-row swipe boxes and swipe lifecycle state.
@MainActor
private final class WorkflowSwipeController {
    private var offsets: [String: WorkflowRowSwipeOffset] = [:]
    private(set) var openRowId: String?
    private(set) var activeSwipeRowId: String?
    private var lastSwipeEndUptime: TimeInterval = 0

    func offsetState(for id: String) -> WorkflowRowSwipeOffset {
        if let existing = offsets[id] {
            return existing
        }
        let created = WorkflowRowSwipeOffset()
        offsets[id] = created
        return created
    }

    func currentOffset(for id: String) -> CGFloat {
        offsets[id]?.offsetX ?? 0
    }

    func canSwipeToClose(rowId: String) -> Bool {
        currentOffset(for: rowId) < -0.5
    }

    func isRecentlySwiping(now: TimeInterval = ProcessInfo.processInfo.systemUptime) -> Bool {
        activeSwipeRowId != nil || (now - lastSwipeEndUptime) < WorkflowSwipePolicy.postSwipeTapSuppressionWindow
    }

    func beginSwipe(rowId: String) -> CGFloat {
        if let prev = openRowId, prev != rowId {
            closeRow(prev, animated: true)
        }
        activeSwipeRowId = rowId
        return offsetState(for: rowId).offsetX
    }

    func updateSwipe(rowId: String, dragStartOffset: CGFloat, effectiveTranslationX: CGFloat) {
        offsetState(for: rowId).offsetX = WorkflowSwipePolicy.clampedOffset(
            dragStartOffset: dragStartOffset,
            effectiveTranslationX: effectiveTranslationX
        )
    }

    func endSwipe(rowId: String, dragStartOffset: CGFloat, effectiveVelocityX: CGFloat) {
        let state = offsetState(for: rowId)
        let target = WorkflowSwipePolicy.resolvedTargetOffset(
            currentOffsetX: state.offsetX,
            effectiveVelocityX: effectiveVelocityX
        )
        if target != 0 && dragStartOffset == 0 {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }
        withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
            state.offsetX = target
        }
        if target != 0 {
            openRowId = rowId
        } else if openRowId == rowId {
            openRowId = nil
        }
        if activeSwipeRowId == rowId {
            activeSwipeRowId = nil
        }
        lastSwipeEndUptime = ProcessInfo.processInfo.systemUptime
    }

    func closeRow(_ rowId: String, animated: Bool = true) {
        if let state = offsets[rowId], state.offsetX != 0 {
            if animated {
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    state.offsetX = 0
                }
            } else {
                state.offsetX = 0
            }
        }
        if openRowId == rowId {
            openRowId = nil
        }
    }

    func closeOpenRow(animated: Bool = true) {
        if let prev = openRowId {
            closeRow(prev, animated: animated)
        }
        for (id, state) in offsets where state.offsetX != 0 {
            closeRow(id, animated: animated)
        }
        openRowId = nil
    }

    func prune(keeping validIds: Set<String>) {
        offsets = offsets.filter { validIds.contains($0.key) }
        if let open = openRowId, !validIds.contains(open) {
            openRowId = nil
        }
        if let active = activeSwipeRowId, !validIds.contains(active) {
            activeSwipeRowId = nil
        }
    }
}

/// Attaches ONE native `UIPanGestureRecognizer` directly to the enclosing `UIScrollView`
/// (identical to `ChatScrollPreferenceKeys`'s `timestampRevealPan`).
/// Intentionally does NOT implement `shouldBeRequiredToFailBy` so `UIScrollView.panGestureRecognizer`
/// and sheet pull-to-dismiss NEVER wait on row swipe recognizers and can never deadlock vertical scroll.
private struct WorkflowScrollSwipeBridge: UIViewRepresentable {
    let frameCache: WorkflowFrameCache
    let swipeController: WorkflowSwipeController
    let isEnabled: () -> Bool
    let isEditing: () -> Bool
    let isRTL: Bool

    func makeCoordinator() -> Coordinator {
        Coordinator(
            frameCache: frameCache,
            swipeController: swipeController,
            isEnabled: isEnabled,
            isEditing: isEditing,
            isRTL: isRTL
        )
    }

    func makeUIView(context: Context) -> AnchorView {
        let view = AnchorView()
        view.backgroundColor = .clear
        view.isUserInteractionEnabled = false
        view.coordinator = context.coordinator
        context.coordinator.anchorView = view
        return view
    }

    func updateUIView(_ uiView: AnchorView, context: Context) {
        let coordinator = context.coordinator
        coordinator.frameCache = frameCache
        coordinator.swipeController = swipeController
        coordinator.isEnabled = isEnabled
        coordinator.isEditing = isEditing
        coordinator.isRTL = isRTL
        coordinator.anchorView = uiView

        if coordinator.scrollView == nil {
            uiView.attachIfNeeded()
        }
        if !isEnabled() {
            coordinator.cancelActiveSwipe()
        }
    }

    static func dismantleUIView(_ uiView: AnchorView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class AnchorView: UIView {
        weak var coordinator: Coordinator?

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            attachIfNeeded()
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            attachIfNeeded()
        }

        func attachIfNeeded() {
            guard window != nil else { return }
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView {
                    coordinator?.attach(to: sv, anchorView: self)
                    return
                }
                cursor = current.superview
            }
        }
    }

    @MainActor
    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var frameCache: WorkflowFrameCache
        var swipeController: WorkflowSwipeController
        var isEnabled: () -> Bool
        var isEditing: () -> Bool
        var isRTL: Bool

        weak var scrollView: UIScrollView?
        weak var anchorView: UIView?
        private var swipePan: UIPanGestureRecognizer?

        private var pendingRowId: String?
        private var pendingRowFrame: CGRect = .zero
        private var activeRowId: String?
        private var dragStartOffset: CGFloat = 0

        init(
            frameCache: WorkflowFrameCache,
            swipeController: WorkflowSwipeController,
            isEnabled: @escaping () -> Bool,
            isEditing: @escaping () -> Bool,
            isRTL: Bool
        ) {
            self.frameCache = frameCache
            self.swipeController = swipeController
            self.isEnabled = isEnabled
            self.isEditing = isEditing
            self.isRTL = isRTL
        }

        func attach(to sv: UIScrollView, anchorView: UIView) {
            if scrollView === sv {
                self.anchorView = anchorView
                return
            }
            detach()
            scrollView = sv
            self.anchorView = anchorView
            sv.panGestureRecognizer.addTarget(self, action: #selector(handleScrollViewPan(_:)))
            let pan = UIPanGestureRecognizer(target: self, action: #selector(handleSwipePan(_:)))
            pan.maximumNumberOfTouches = 1
            pan.cancelsTouchesInView = true
            pan.delegate = self
            sv.addGestureRecognizer(pan)
            swipePan = pan
        }

        func detach() {
            cancelActiveSwipe()
            if let sv = scrollView {
                sv.panGestureRecognizer.removeTarget(self, action: #selector(handleScrollViewPan(_:)))
                if let pan = swipePan {
                    sv.removeGestureRecognizer(pan)
                }
            }
            swipePan?.delegate = nil
            swipePan = nil
            scrollView = nil
            anchorView = nil
        }

        func cancelActiveSwipe() {
            pendingRowId = nil
            pendingRowFrame = .zero
            if let rowId = activeRowId {
                activeRowId = nil
                swipeController.endSwipe(rowId: rowId, dragStartOffset: dragStartOffset, effectiveVelocityX: 0)
                if let pan = swipePan, pan.isEnabled {
                    pan.isEnabled = false
                    pan.isEnabled = true
                }
            }
        }

        @objc private func handleScrollViewPan(_ pan: UIPanGestureRecognizer) {
            if pan.state == .began {
                swipeController.closeOpenRow(animated: true)
            }
        }

        // MARK: - UIGestureRecognizerDelegate

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
            let isOwned = (gestureRecognizer === swipePan)
            guard WorkflowSwipePolicy.shouldAllowDelegateAction(
                isOwnedSwipePan: isOwned,
                hasScrollView: scrollView != nil,
                hasAnchorView: anchorView != nil
            ) else {
                pendingRowId = nil
                pendingRowFrame = .zero
                return false
            }
            guard isOwned,
                  let sv = scrollView,
                  let anchor = anchorView else {
                return true
            }
            let point = touch.location(in: anchor)
            guard let hit = WorkflowSwipePolicy.shouldReceiveTouch(
                point: point,
                rowFrames: frameCache.rowFrames,
                isRTL: isRTL,
                isEditing: isEditing(),
                isDraggingReorder: !isEnabled(),
                isScrollViewDragging: sv.isDragging,
                isScrollViewDecelerating: sv.isDecelerating
            ) else {
                pendingRowId = nil
                pendingRowFrame = .zero
                return false
            }
            pendingRowId = hit.id
            pendingRowFrame = hit.frame
            return true
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            let isOwned = (gestureRecognizer === swipePan)
            guard WorkflowSwipePolicy.shouldAllowDelegateAction(
                isOwnedSwipePan: isOwned,
                hasScrollView: scrollView != nil,
                hasAnchorView: anchorView != nil
            ) else {
                pendingRowId = nil
                pendingRowFrame = .zero
                activeRowId = nil
                return false
            }
            guard isOwned,
                  let pan = swipePan,
                  let sv = scrollView,
                  let anchor = anchorView else {
                return true
            }
            let referenceView = sv.window ?? sv
            let velocity = pan.velocity(in: referenceView)
            let translation = pan.translation(in: referenceView)

            let resolvedHit: (id: String, frame: CGRect)?
            if let pendingId = pendingRowId, pendingRowFrame != .zero {
                resolvedHit = (pendingId, pendingRowFrame)
            } else {
                let current = pan.location(in: anchor)
                let start = CGPoint(x: current.x - translation.x, y: current.y - translation.y)
                resolvedHit = WorkflowSwipePolicy.hitTestRow(at: start, in: frameCache.rowFrames)
            }
            guard let hit = resolvedHit else {
                pendingRowId = nil
                pendingRowFrame = .zero
                return false
            }

            let editing = isEditing()
            let currentInAnchor = pan.location(in: anchor)
            let startX = currentInAnchor.x - translation.x
            let inHandleZone = editing && WorkflowSwipePolicy.isInEditHandleZone(
                pointX: startX,
                rowFrame: hit.frame,
                isRTL: isRTL
            )

            let allowed = WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: velocity,
                translation: translation,
                isRTL: isRTL,
                isEditing: editing,
                isInEditHandleZone: inHandleZone,
                isDragging: !isEnabled(),
                canSwipeToClose: swipeController.canSwipeToClose(rowId: hit.id),
                isScrollViewDragging: sv.isDragging,
                isScrollViewDecelerating: sv.isDecelerating
            )
            if allowed {
                activeRowId = hit.id
            } else {
                pendingRowId = nil
                pendingRowFrame = .zero
            }
            return allowed
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            guard gestureRecognizer === swipePan else { return false }
            return WorkflowSwipePolicy.shouldRecognizeSimultaneously(
                isOtherPanGesture: otherGestureRecognizer is UIPanGestureRecognizer,
                isOtherTapGesture: otherGestureRecognizer is UITapGestureRecognizer
            )
        }

        // MARK: - Pan Handling

        @objc private func handleSwipePan(_ pan: UIPanGestureRecognizer) {
            guard let sv = scrollView else { return }
            let referenceView = sv.window ?? sv
            let rawTX = pan.translation(in: referenceView).x
            let rawVX = pan.velocity(in: referenceView).x
            let effectiveTX = WorkflowSwipePolicy.effectiveHorizontalDelta(rawTX, isRTL: isRTL)
            let effectiveVX = WorkflowSwipePolicy.effectiveHorizontalDelta(rawVX, isRTL: isRTL)

            switch pan.state {
            case .began:
                guard let rowId = activeRowId else { return }
                pan.setTranslation(.zero, in: referenceView)
                dragStartOffset = swipeController.beginSwipe(rowId: rowId)
            case .changed:
                guard let rowId = activeRowId else { return }
                swipeController.updateSwipe(
                    rowId: rowId,
                    dragStartOffset: dragStartOffset,
                    effectiveTranslationX: effectiveTX
                )
            case .ended, .cancelled, .failed:
                if let rowId = activeRowId {
                    activeRowId = nil
                    swipeController.endSwipe(
                        rowId: rowId,
                        dragStartOffset: dragStartOffset,
                        effectiveVelocityX: effectiveVX
                    )
                }
                pendingRowId = nil
                pendingRowFrame = .zero
            default:
                break
            }
        }
    }
}

/// Equatable leaf card body so 120Hz horizontal `offsetX` frames completely skip text layout,
/// localization lookup, and vector icon path evaluation.
private struct WorkflowTemplateCardContent: View, Equatable {
    let item: WorkflowTemplateRecord
    let isEditing: Bool

    var body: some View {
        let iconColor = WorkflowTemplateStyle.color(for: item.color)
        let displayTitle = item.localizedTitle
        let displaySubtitle = item.localizedSubtitle.isEmpty ? item.localizedTemplatePrompt : item.localizedSubtitle

        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 10)
                    .fill(iconColor.opacity(0.15))
                    .frame(width: 40, height: 40)
                WorkflowVectorIconView(iconKey: item.icon, size: 20, color: iconColor)
            }

            VStack(alignment: .leading, spacing: 3) {
                Text(displayTitle)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                Text(displaySubtitle)
                    .font(.system(size: 11.5))
                    .foregroundColor(.secondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            Spacer(minLength: 4)

            if !isEditing {
                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 12, weight: .bold))
                    .foregroundColor(Color(uiColor: .tertiaryLabel))
            }
        }
    }
}

/// 支持左滑删除与编辑模式短按直接编辑的单行卡片。
private struct WorkflowSwipeableRow<DragHandleGesture: Gesture>: View {
    let item: WorkflowTemplateRecord
    let isEditing: Bool
    let isDragging: Bool
    let swipeState: WorkflowRowSwipeOffset
    let swipeController: WorkflowSwipeController
    let onSelect: () -> Void
    let onEdit: () -> Void
    let onDelete: () -> Void
    let dragHandleGesture: DragHandleGesture

    private let maxRevealWidth: CGFloat = WorkflowSwipePolicy.maxRevealWidth

    var body: some View {
        let cardShape = RoundedRectangle(cornerRadius: 12, style: .continuous)
        let offsetX = swipeState.offsetX
        let revealProgress = WorkflowSwipePolicy.deleteRevealProgress(offsetX: offsetX)

        ZStack(alignment: .trailing) {
            if offsetX < -0.5 {
                Button(action: onDelete) {
                    ZStack {
                        Circle()
                            .fill(Color.red)
                            .frame(width: 38, height: 38)
                        Image(systemName: "trash")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundColor(.white)
                    }
                    .frame(width: maxRevealWidth)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .opacity(revealProgress)
                .scaleEffect(0.72 + 0.28 * revealProgress)
                .allowsHitTesting(offsetX <= -maxRevealWidth * 0.5)
                .accessibilityLabel(String(localized: "删除"))
            }

            HStack(spacing: 12) {
                if isEditing {
                    Image(systemName: "line.3.horizontal")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundColor(isDragging ? .indigo : .secondary)
                        .frame(width: 28, height: 36)
                        .contentShape(Rectangle())
                        .highPriorityGesture(dragHandleGesture)
                }

                WorkflowTemplateCardContent(item: item, isEditing: isEditing)
                    .equatable()
            }
            .padding(12)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(cardShape)
            .overlay(
                cardShape.strokeBorder(
                    isDragging ? Color.indigo.opacity(0.85) : Color(uiColor: .separator).opacity(0.4),
                    lineWidth: isDragging ? 1.5 : 0.5
                )
            )
            .contentShape(cardShape)
            .offset(x: offsetX)
            .onTapGesture {
                guard !swipeController.isRecentlySwiping() else { return }
                if abs(offsetX) > 1 {
                    swipeController.closeRow(item.id)
                } else if swipeController.openRowId != nil {
                    swipeController.closeOpenRow()
                } else if isEditing {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onEdit()
                } else {
                    onSelect()
                }
            }
        }
        .clipShape(cardShape)
        .scaleEffect(isDragging ? 1.015 : 1.0)
        .shadow(
            color: isDragging ? Color.black.opacity(0.12) : .clear,
            radius: isDragging ? 8 : 0,
            y: isDragging ? 4 : 0
        )
        .accessibilityAction(named: String(localized: "删除")) {
            onDelete()
        }
        .onChange(of: isDragging) { _, dragging in
            if dragging && swipeState.offsetX != 0 {
                swipeController.closeRow(item.id, animated: false)
            }
        }
    }
}

private struct WorkflowTemplateEditorSheet: View {
    @Environment(\.dismiss) private var dismiss

    let isNew: Bool
    let slashCommands: [SlashCommandOption]
    let isLoadingSlashCommands: Bool
    let onSave: (WorkflowTemplateRecord) -> Void

    @State private var id: String
    @State private var title: String
    @State private var subtitle: String
    @State private var icon: String
    @State private var color: String
    @State private var templatePrompt: String
    @State private var inQuickMenu: Bool
    @State private var showAllSlashPicker = false

    init(
        isNew: Bool,
        initial: WorkflowTemplateRecord,
        slashCommands: [SlashCommandOption] = [],
        isLoadingSlashCommands: Bool = false,
        onSave: @escaping (WorkflowTemplateRecord) -> Void
    ) {
        self.isNew = isNew
        self.slashCommands = slashCommands
        self.isLoadingSlashCommands = isLoadingSlashCommands
        self.onSave = onSave
        _id = State(initialValue: initial.id)
        _title = State(initialValue: initial.localizedTitle)
        _subtitle = State(initialValue: initial.localizedSubtitle)
        _icon = State(initialValue: WorkflowTemplateStyle.normalizedIconKey(initial.icon))
        _color = State(initialValue: initial.color)
        _templatePrompt = State(initialValue: initial.localizedTemplatePrompt)
        _inQuickMenu = State(initialValue: initial.inQuickMenu)
    }

    private var canSave: Bool {
        !title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
        !templatePrompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var quickSlashItems: [SlashCommandOption] {
        WorkflowTemplateDefaults.quickSlashCandidates(
            from: slashCommands,
            localUsageCounts: SlashUsageLocalStore.counts(),
            limit: 6
        )
    }

    private var displayedIcons: [WorkflowTemplateStyle.IconOption] {
        var dynamicKeys: [String] = []
        if let currentSlash = WorkflowTemplateDefaults.slashIconKey(from: icon) {
            dynamicKeys.append("\(WorkflowTemplateDefaults.slashIconPrefix)\(currentSlash)")
        }
        if let promptSlash = WorkflowTemplateDefaults.leadingSlashIconKey(
            from: templatePrompt,
            availableCommands: slashCommands
        ), !dynamicKeys.contains(promptSlash) {
            dynamicKeys.append(promptSlash)
        }
        guard !dynamicKeys.isEmpty else { return WorkflowTemplateStyle.icons }
        let prefix = dynamicKeys.compactMap { fullKey -> WorkflowTemplateStyle.IconOption? in
            guard let slashKey = WorkflowTemplateDefaults.slashIconKey(from: fullKey) else { return nil }
            return WorkflowTemplateStyle.IconOption(
                key: fullKey,
                pathData: "",
                label: WorkflowTemplateStyle.slashIconLabel(for: slashKey)
            )
        }
        return prefix + WorkflowTemplateStyle.icons
    }

    private func applyQuickSlash(_ cmd: SlashCommandOption) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let updated = WorkflowTemplateDefaults.applyQuickSlashToDraft(
            command: cmd,
            isNew: isNew,
            id: id,
            title: title,
            subtitle: subtitle,
            icon: icon,
            color: color,
            templatePrompt: templatePrompt,
            inQuickMenu: inQuickMenu
        )
        title = updated.title
        subtitle = updated.subtitle
        icon = WorkflowTemplateStyle.normalizedIconKey(updated.icon)
        color = updated.color
        templatePrompt = updated.templatePrompt
        inQuickMenu = updated.inQuickMenu
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("基本信息") {
                    TextField("标题（必填，例如：每日代码巡检）", text: $title)
                    TextField("简介（可选，方便快速辨识）", text: $subtitle)
                }

                Section {
                    Toggle("加入长按快捷菜单", isOn: $inQuickMenu)
                } footer: {
                    Text("开启后，在聊天栏长按 Workflow 按钮向上滑动即可直接快速填入该模板。")
                }

                Section("图标与主题色") {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 12) {
                            ForEach(WorkflowTemplateStyle.colors) { c in
                                let selected = color == c.key
                                Button {
                                    color = c.key
                                } label: {
                                    ZStack {
                                        if selected {
                                            Circle()
                                                .strokeBorder(Color.primary, lineWidth: 2.2)
                                                .frame(width: 34, height: 34)
                                        }
                                        Circle()
                                            .fill(c.color)
                                            .frame(width: 26, height: 26)
                                    }
                                    .frame(width: 36, height: 36)
                                    .contentShape(Circle())
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(c.label)
                            }
                        }
                        .padding(.horizontal, 4)
                        .padding(.vertical, 4)
                    }

                    let selectedColor = WorkflowTemplateStyle.color(for: color)
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 5), spacing: 10) {
                        ForEach(displayedIcons) { ic in
                            let active = icon == ic.key
                            Button {
                                icon = ic.key
                            } label: {
                                WorkflowVectorIconView(
                                    iconKey: ic.key,
                                    size: 20,
                                    color: active ? selectedColor : .secondary
                                )
                                .opacity(ic.key == "slash:swarm_bee" && !active ? 0.72 : 1.0)
                                .frame(maxWidth: .infinity)
                                .frame(height: 40)
                                .background(active ? selectedColor.opacity(0.16) : Color(uiColor: .tertiarySystemFill))
                                .cornerRadius(10)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 10)
                                        .strokeBorder(active ? selectedColor : .clear, lineWidth: 1.5)
                                )
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(ic.label)
                        }
                    }
                    .padding(.vertical, 4)
                }

                Section {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 7) {
                            ForEach(quickSlashItems) { cmd in
                                Button {
                                    applyQuickSlash(cmd)
                                } label: {
                                    HStack(spacing: 4) {
                                        SlashCommandIconView(name: cmd.name, icon: cmd.icon, kind: cmd.kind, size: 12)
                                        Text("/\(cmd.name)")
                                            .font(.system(size: 12, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                    .foregroundColor(.indigo)
                                    .padding(.horizontal, 9)
                                    .padding(.vertical, 5)
                                    .background(Color.indigo.opacity(0.11))
                                    .overlay(
                                        Capsule().strokeBorder(Color.indigo.opacity(0.22), lineWidth: 0.6)
                                    )
                                    .clipShape(Capsule())
                                }
                                .buttonStyle(.plain)
                            }
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                showAllSlashPicker = true
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "magnifyingglass")
                                        .font(.system(size: 10.5, weight: .semibold))
                                    Text("全部")
                                        .font(.system(size: 12, weight: .medium))
                                }
                                .foregroundColor(.secondary)
                                .padding(.horizontal, 9)
                                .padding(.vertical, 5)
                                .background(Color(uiColor: .tertiarySystemFill))
                                .clipShape(Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                        .padding(.vertical, 2)
                    }

                    ZStack(alignment: .topLeading) {
                        if templatePrompt.isEmpty {
                            Text("输入提示词或 /workflow、/plan 等命令模板...")
                                .font(.system(size: 14))
                                .foregroundColor(Color(uiColor: .placeholderText))
                                .padding(.top, 8)
                                .padding(.leading, 4)
                        }
                        TextEditor(text: $templatePrompt)
                            .font(.system(size: 14))
                            .frame(minHeight: 130)
                    }
                } header: {
                    Text("提示词 / 命令模板（必填）")
                } footer: {
                    Text("支持任意 Prompt 或斜杠命令，可用 [占位符] 提示自己在发送前补充参数。")
                }
            }
            .navigationTitle(isNew ? String(localized: "新增 Workflow") : String(localized: "编辑 Workflow"))
            .navigationBarTitleDisplayMode(.inline)
            .sheet(isPresented: $showAllSlashPicker) {
                WorkflowAllSlashPickerSheet(
                    commands: slashCommands,
                    isLoading: isLoadingSlashCommands
                ) { picked in
                    applyQuickSlash(picked)
                    showAllSlashPicker = false
                }
            }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("取消") {
                        dismiss()
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("保存") {
                        let saved = WorkflowTemplateDefaults.canonicalizeForPersistence(WorkflowTemplateRecord(
                            id: id,
                            title: title.trimmingCharacters(in: .whitespacesAndNewlines),
                            subtitle: subtitle.trimmingCharacters(in: .whitespacesAndNewlines),
                            icon: icon,
                            color: color,
                            templatePrompt: templatePrompt.trimmingCharacters(in: .whitespacesAndNewlines),
                            inQuickMenu: inQuickMenu
                        ))
                        onSave(saved)
                        dismiss()
                    }
                    .fontWeight(.semibold)
                    .disabled(!canSave)
                }
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
    }
}

private struct WorkflowAllSlashPickerSheet: View {
    @Environment(\.dismiss) private var dismiss

    let commands: [SlashCommandOption]
    let isLoading: Bool
    let onPick: (SlashCommandOption) -> Void

    @State private var query: String = ""

    private var filteredAll: [SlashCommandOption] {
        let base = WorkflowTemplateDefaults.allSlashPickerCommands(
            from: commands,
            localUsageCounts: SlashUsageLocalStore.counts()
        )
        return SlashCommandFilter.filter(base, query: query)
    }

    private var systemItems: [SlashCommandOption] {
        filteredAll.filter { $0.kind.lowercased() != "skill" }
    }

    private var skillItems: [SlashCommandOption] {
        filteredAll.filter { $0.kind.lowercased() == "skill" }
    }

    var body: some View {
        NavigationStack {
            List {
                if isLoading && commands.isEmpty {
                    HStack(spacing: 10) {
                        ProgressView()
                        Text("正在读取命令与技能...")
                            .font(.system(size: 14))
                            .foregroundColor(.secondary)
                    }
                    .padding(.vertical, 8)
                } else if filteredAll.isEmpty {
                    Text("没有匹配的命令或技能")
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.vertical, 20)
                } else {
                    if !systemItems.isEmpty {
                        Section("系统") {
                            ForEach(systemItems) { cmd in
                                slashRow(cmd)
                            }
                        }
                    }
                    if !skillItems.isEmpty {
                        Section("技能") {
                            ForEach(skillItems) { cmd in
                                slashRow(cmd)
                            }
                        }
                    }
                }
            }
            .listStyle(.insetGrouped)
            .searchable(text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: Text("搜索"))
            .navigationTitle("斜杠命令与技能")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { dismiss() }
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
    }

    @ViewBuilder
    private func slashRow(_ cmd: SlashCommandOption) -> some View {
        Button {
            onPick(cmd)
        } label: {
            HStack(spacing: 10) {
                SlashCommandIconView(name: cmd.name, icon: cmd.icon, kind: cmd.kind, size: 16)
                    .foregroundColor(.indigo)
                    .frame(width: 24, height: 24)
                    .background(Color.indigo.opacity(0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text("/\(cmd.name)")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundColor(.primary)
                        if !cmd.title.isEmpty && cmd.title.lowercased() != cmd.name.lowercased() {
                            Text(cmd.title)
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                        }
                    }
                    if !cmd.description.isEmpty {
                        Text(cmd.description)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(2)
                    }
                }
                Spacer(minLength: 0)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
