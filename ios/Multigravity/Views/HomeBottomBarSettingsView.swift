import SwiftUI
import UIKit

extension Notification.Name {
    static let openArchivedConversationsFromSettings = Notification.Name("antigravity.open_archived_conversations_from_settings")
}

// MARK: - Localized Display Helpers for 3-Slot Home Bottom Bar

public extension HomeBottomCenterItem {
    var localizedTitle: String {
        switch self {
        case .searchBar: return String(localized: "搜索框")
        case .newChat: return String(localized: "新建对话")
        }
    }
}

public extension HomeBottomSideItem {
    var localizedTitle: String {
        switch self {
        case .none: return String(localized: "关闭")
        case .homeMenu: return String(localized: "首页功能开关")
        case .customPlugin: return String(localized: "自定义插件入口")
        case .plugins: return String(localized: "插件")
        case .skills: return String(localized: "技能")
        case .archived: return String(localized: "已归档")
        case .automations: return String(localized: "定时")
        case .tasks: return String(localized: "任务")
        case .mcp: return String(localized: "MCP")
        case .notificationCenter: return String(localized: "通知中心")
        case .hostNetwork: return String(localized: "主机与网络")
        case .compactNewChat: return String(localized: "新对话（小）")
        case .compactSearch: return String(localized: "搜索（小）")
        }
    }
}

public extension HomeBottomBarPresetDescriptor {
    var localizedTitle: String {
        switch id {
        case "classic": return String(localized: "经典搜索（默认）")
        case "newchat_tri": return String(localized: "新对话三元")
        case "plugin_direct": return String(localized: "插件直达")
        case "skill_archive": return String(localized: "技能与归档")
        case "duo_ops": return String(localized: "运维双翼")
        case "minimal_newchat": return String(localized: "纯净新对话")
        default: return id
        }
    }

    var localizedSubtitle: String {
        switch id {
        case "classic": return String(localized: "左开关 + 长搜索框")
        case "newchat_tri": return String(localized: "左开关 + 等宽新对话 + 右搜索")
        case "plugin_direct": return String(localized: "左开关 + 新对话 + 右自定义插件")
        case "skill_archive": return String(localized: "左技能 + 新对话 + 右已归档")
        case "duo_ops": return String(localized: "左通知 + 新对话 + 右主机网络")
        case "minimal_newchat": return String(localized: "全宽新对话胶囊")
        default: return ""
        }
    }
}

// MARK: - 首页底栏设置页

struct HomeBottomBarSettingsView: View {
    @State private var settings = AppSettings.shared
    @State private var entrypointStore = PluginUIEntrypointStore.shared

    private var rightOptions: [HomeBottomSideItem] {
        HomeBottomBarPolicy.rightOptions(center: settings.homeBottomCenter, left: settings.homeBottomLeft)
    }

    private func resolvedSymbol(for item: HomeBottomSideItem, isRight: Bool) -> String {
        if item == .customPlugin {
            return (isRight ? settings.homeBottomRightPluginTarget?.symbolName : settings.homeBottomLeftPluginTarget?.symbolName)
                ?? item.defaultSystemImage
        }
        return item.defaultSystemImage
    }

    private var centerGeometryHint: String {
        if settings.homeBottomLeft == .none {
            return String(localized: "全宽居中")
        }
        if settings.effectiveHomeBottomRight == .none {
            return String(localized: "自动延伸至最右")
        }
        return String(localized: "等宽三元对称")
    }

    private var slotFooterText: String {
        if UIDevice.current.userInterfaceIdiom == .pad {
            return String(localized: "三槽位底栏布局面向 iPhone 竖屏；在 iPad 分屏模式下，你配置的插件、技能或已归档快捷按钮会自动同步至侧栏顶部。")
        }
        if settings.homeBottomLeft == .none {
            return String(localized: "左侧已关闭：中间主按钮将全宽居中铺满，右侧槽位已锁定关闭。")
        }
        if settings.effectiveHomeBottomRight == .none {
            return String(localized: "右侧未配置按钮：中间「\(settings.homeBottomCenter.localizedTitle)」将自动向右延伸至最右边。")
        }
        return String(localized: "支持绑定技能、已归档（直出归档页）以及声明了 global 全局入口的自定义插件；左右槽可绑定不同插件，仅 aux_pane 插件需在对话内打开。")
    }

    private var targetSummaryText: String {
        settings.quickNewChatTargetSummary(from: ProjectCacheManager.shared.loadProjects())
    }

    var body: some View {
        Form {
            Section {
                VStack(alignment: .leading, spacing: 12) {
                    HStack {
                        Text(String(localized: "底栏实时预览"))
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Spacer()
                        if !settings.homeBottomHasAnySearch {
                            HStack(spacing: 4) {
                                Image(systemName: "magnifyingglass")
                                    .font(.system(size: 10, weight: .semibold))
                                Text(String(localized: "搜索已自动补至右上角"))
                                    .font(.system(size: 11, weight: .medium))
                            }
                            .foregroundStyle(.secondary)
                        }
                    }

                    HomeBottom3SlotMiniPreview(
                        left: settings.homeBottomLeft,
                        leftSymbol: resolvedSymbol(for: settings.homeBottomLeft, isRight: false),
                        center: settings.homeBottomCenter,
                        right: settings.effectiveHomeBottomRight,
                        rightSymbol: resolvedSymbol(for: settings.effectiveHomeBottomRight, isRight: true),
                        targetSummary: targetSummaryText
                    )

                    VStack(alignment: .leading, spacing: 6) {
                        Text(String(localized: "常用布局预设"))
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundStyle(.secondary)
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                ForEach(HomeBottomBarPolicy.presets) { preset in
                                    let isSelected = (
                                        settings.homeBottomLeft == preset.left
                                        && settings.homeBottomCenter == preset.center
                                        && settings.effectiveHomeBottomRight == preset.right
                                    )
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        withAnimation(.snappy(duration: 0.24)) {
                                            settings.applyHomeBottomPreset(preset)
                                            autoSeedCustomPluginIfNeeded(isRight: true)
                                            autoSeedCustomPluginIfNeeded(isRight: false)
                                        }
                                    } label: {
                                        VStack(alignment: .leading, spacing: 2) {
                                            Text(preset.localizedTitle)
                                                .font(.system(size: 12, weight: .semibold))
                                                .foregroundStyle(isSelected ? .white : .primary)
                                            Text(preset.localizedSubtitle)
                                                .font(.system(size: 10, weight: .medium))
                                                .foregroundStyle(isSelected ? .white.opacity(0.85) : .secondary)
                                        }
                                        .padding(.horizontal, 11)
                                        .padding(.vertical, 7)
                                        .background(
                                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                                .fill(isSelected ? Color.indigo : Color.primary.opacity(0.06))
                                        )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                    }
                }
                .padding(.vertical, 4)
            }

            Section(
                header: Text(String(localized: "三槽位自定义（最多 3 项）")),
                footer: Text(slotFooterText)
            ) {
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        Text(String(localized: "中间主按钮（大）"))
                            .font(.body)
                        Spacer()
                        Text(centerGeometryHint)
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(.secondary)
                    }
                    Picker(String(localized: "中间主按钮"), selection: $settings.homeBottomCenter) {
                        Text(HomeBottomCenterItem.searchBar.localizedTitle).tag(HomeBottomCenterItem.searchBar)
                        Text(HomeBottomCenterItem.newChat.localizedTitle).tag(HomeBottomCenterItem.newChat)
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: settings.homeBottomCenter) { _, _ in
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                }
                .padding(.vertical, 3)

                HStack(spacing: 10) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(String(localized: "左侧小按钮"))
                            .font(.body)
                        Text(String(localized: "关闭后中间主按钮全宽居中"))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 8)
                    Menu {
                        ForEach(HomeBottomBarPolicy.leftOptions) { item in
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                settings.homeBottomLeft = item
                                if item == .customPlugin {
                                    autoSeedCustomPluginIfNeeded(isRight: false)
                                }
                            } label: {
                                Label(
                                    item.localizedTitle,
                                    systemImage: settings.homeBottomLeft == item ? "checkmark" : item.defaultSystemImage
                                )
                            }
                        }
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: resolvedSymbol(for: settings.homeBottomLeft, isRight: false))
                                .font(.system(size: 13, weight: .semibold))
                            Text(settings.homeBottomLeft.localizedTitle)
                                .font(.subheadline.weight(.medium))
                                .lineLimit(1)
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(.tertiary)
                        }
                        .foregroundStyle(settings.homeBottomLeft == .none ? Color.secondary : Color.indigo)
                    }
                    .buttonStyle(.plain)
                    .fixedSize()
                }
                .padding(.vertical, 2)

                if settings.homeBottomLeft == .customPlugin {
                    NavigationLink {
                        HomeBottomPluginEntrypointPickerView(
                            slotTitle: String(localized: "左侧槽位"),
                            isRightSlot: false
                        )
                    } label: {
                        customPluginBindingRow(
                            target: settings.homeBottomLeftPluginTarget,
                            label: String(localized: "左侧已绑定插件")
                        )
                    }
                }

                HStack(spacing: 10) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(String(localized: "右侧小按钮"))
                            .font(.body)
                            .foregroundStyle(settings.homeBottomLeft == .none ? .secondary : .primary)
                        Text(settings.homeBottomLeft == .none
                             ? String(localized: "需先开启左侧小按钮")
                             : String(localized: "关闭时中间主按钮自动右延"))
                            .font(.caption)
                            .foregroundStyle(settings.homeBottomLeft == .none ? .tertiary : .secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 8)
                    if settings.homeBottomLeft == .none {
                        Text(String(localized: "已锁定关闭"))
                            .font(.subheadline)
                            .foregroundStyle(.tertiary)
                            .fixedSize()
                    } else {
                        Menu {
                            ForEach(rightOptions) { item in
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    settings.homeBottomRight = item
                                    if item == .customPlugin {
                                        autoSeedCustomPluginIfNeeded(isRight: true)
                                    }
                                } label: {
                                    Label(
                                        item.localizedTitle,
                                        systemImage: settings.effectiveHomeBottomRight == item ? "checkmark" : item.defaultSystemImage
                                    )
                                }
                            }
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: resolvedSymbol(for: settings.effectiveHomeBottomRight, isRight: true))
                                    .font(.system(size: 13, weight: .semibold))
                                Text(settings.effectiveHomeBottomRight.localizedTitle)
                                    .font(.subheadline.weight(.medium))
                                    .lineLimit(1)
                                Image(systemName: "chevron.up.chevron.down")
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundStyle(.tertiary)
                            }
                            .foregroundStyle(settings.effectiveHomeBottomRight == .none ? Color.secondary : Color.indigo)
                        }
                        .buttonStyle(.plain)
                        .fixedSize()
                    }
                }
                .padding(.vertical, 2)

                if settings.homeBottomLeft != .none && settings.effectiveHomeBottomRight == .customPlugin {
                    NavigationLink {
                        HomeBottomPluginEntrypointPickerView(
                            slotTitle: String(localized: "右侧槽位"),
                            isRightSlot: true
                        )
                    } label: {
                        customPluginBindingRow(
                            target: settings.homeBottomRightPluginTarget,
                            label: String(localized: "右侧已绑定插件")
                        )
                    }
                }
            }

            Section(String(localized: "快捷新建目标")) {
                NavigationLink {
                    QuickNewChatTargetSettingsView()
                } label: {
                    HStack(spacing: 8) {
                        Text(String(localized: "默认新建目标"))
                        Spacer()
                        Text(targetSummaryText)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "首页底栏"))
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await entrypointStore.refreshIfNeeded()
        }
    }

    private func autoSeedCustomPluginIfNeeded(isRight: Bool) {
        let current = isRight ? settings.homeBottomRightPluginTarget : settings.homeBottomLeftPluginTarget
        guard current == nil else { return }
        let otherId = isRight ? settings.homeBottomLeftPluginTarget?.id : settings.homeBottomRightPluginTarget?.id
        let otherActive = isRight ? (settings.homeBottomLeft == .customPlugin) : (settings.effectiveHomeBottomRight == .customPlugin)
        guard let candidate = entrypointStore.globalEntrypoints.first(where: { !otherActive || $0.id != otherId }),
              let target = candidate.toHomeBottomTarget() else {
            return
        }
        if isRight {
            settings.homeBottomRightPluginTarget = target
        } else {
            settings.homeBottomLeftPluginTarget = target
        }
    }

    @ViewBuilder
    private func customPluginBindingRow(target: HomeBottomPluginTarget?, label: String) -> some View {
        let isUnavail = target.map { !entrypointStore.isTargetAvailable($0) } ?? false
        HStack(spacing: 10) {
            Image(systemName: target?.symbolName ?? "macwindow")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(isUnavail ? Color.orange : Color.indigo)
                .frame(width: 26, height: 26)
                .background(
                    (isUnavail ? Color.orange : Color.indigo).opacity(0.14),
                    in: RoundedRectangle(cornerRadius: 7, style: .continuous)
                )
            VStack(alignment: .leading, spacing: 2) {
                Text(label)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                HStack(spacing: 6) {
                    Text(target?.title ?? String(localized: "请选择全局插件"))
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(target == nil ? .secondary : .primary)
                    if isUnavail {
                        Text(String(localized: "当前主机未启用"))
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.orange)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(Color.orange.opacity(0.14), in: Capsule())
                    } else if let target {
                        Text(target.kind == .sidecarWebUI ? "Web UI" : "global")
                            .font(.system(size: 10, weight: .semibold, design: .monospaced))
                            .foregroundStyle(.teal)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(Color.teal.opacity(0.14), in: Capsule())
                    }
                }
            }
            Spacer()
        }
        .padding(.vertical, 2)
    }
}

// MARK: - 自定义插件入口选择器（global vs aux_pane 分层）

struct HomeBottomPluginEntrypointPickerView: View {
    let slotTitle: String
    let isRightSlot: Bool

    @State private var settings = AppSettings.shared
    @State private var entrypointStore = PluginUIEntrypointStore.shared
    @State private var showPluginsSheet: Bool = false

    private var selectedTarget: HomeBottomPluginTarget? {
        isRightSlot ? settings.homeBottomRightPluginTarget : settings.homeBottomLeftPluginTarget
    }

    private var otherSlotTargetId: String? {
        if isRightSlot && settings.homeBottomLeft == .customPlugin {
            return settings.homeBottomLeftPluginTarget?.id
        }
        if !isRightSlot && settings.effectiveHomeBottomRight == .customPlugin {
            return settings.homeBottomRightPluginTarget?.id
        }
        return nil
    }

    private func bindTarget(_ target: HomeBottomPluginTarget) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if isRightSlot {
            settings.homeBottomRightPluginTarget = target
        } else {
            settings.homeBottomLeftPluginTarget = target
        }
    }

    var body: some View {
        Form {
            if let current = selectedTarget {
                Section(
                    header: Text(String(localized: "底栏图标样式（\(slotTitle)）")),
                    footer: Text(String(localized: "底栏遵循苹果原生单色液态玻璃风格，可为不同插件挑选易区分图标；切主机或插件停用时仅降级提醒，不清空配置。"))
                ) {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 10) {
                            ForEach(HomeBottomPluginTarget.selectableSymbols, id: \.self) { sym in
                                let active = current.symbolName == sym
                                Button {
                                    var updated = current
                                    updated.symbolName = sym
                                    bindTarget(updated)
                                } label: {
                                    Image(systemName: sym)
                                        .font(.system(size: 17, weight: .semibold))
                                        .foregroundStyle(active ? Color.white : Color.primary)
                                        .frame(width: 40, height: 40)
                                        .background(
                                            Circle().fill(active ? Color.indigo : Color.primary.opacity(0.08))
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.vertical, 4)
                    }
                }
            }

            Section(
                header: HStack {
                    Text(String(localized: "可绑定至首页底栏 · 全局入口 (global)"))
                    Spacer()
                    if entrypointStore.isLoading {
                        ProgressView().controlSize(.small)
                    }
                },
                footer: Text(
                    entrypointStore.globalEntrypoints.isEmpty
                        ? String(localized: "当前连接主机尚未启用声明 global 入口的 MCP App 或全局 Web UI 插件。")
                        : String(localized: "仅支持声明了 global 全局入口的 MCP App 或独立 Web UI 插件；点击直接无会话全屏打开，长按可刷新或快速换绑。")
                )
            ) {
                if entrypointStore.globalEntrypoints.isEmpty && !entrypointStore.isLoading {
                    VStack(spacing: 10) {
                        Image(systemName: "puzzlepiece.extension")
                            .font(.system(size: 28, weight: .medium))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "当前主机暂无全局入口插件"))
                            .font(.subheadline.weight(.semibold))
                        Text(String(localized: "仅声明了 _meta.entrypoints.global 的 MCP App 或全局 Web UI 插件可绑定到首页底栏。"))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showPluginsSheet = true
                        } label: {
                            Label(String(localized: "前往插件管理与市场"), systemImage: "bag")
                                .font(.caption.weight(.semibold))
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .controlSize(.small)
                        .padding(.top, 2)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 14)
                } else {
                    ForEach(entrypointStore.globalEntrypoints) { item in
                        let isSelected = selectedTarget?.id == item.id
                        let usedOnOther = otherSlotTargetId == item.id
                        let displaySymbol = isSelected
                            ? (selectedTarget?.symbolName ?? HomeBottomPluginTarget.suggestedSymbol(for: item.pluginId ?? "", title: item.resolvedGlobalTitle, kind: item.isSidecarWebUI ? .sidecarWebUI : .mcpAppGlobal))
                            : HomeBottomPluginTarget.suggestedSymbol(for: item.pluginId ?? "", title: item.resolvedGlobalTitle, kind: item.isSidecarWebUI ? .sidecarWebUI : .mcpAppGlobal)
                        Button {
                            guard !usedOnOther else { return }
                            let keepSym = (selectedTarget?.id == item.id) ? selectedTarget?.symbolName : nil
                            if let target = item.toHomeBottomTarget(preservingSymbol: keepSym) {
                                bindTarget(target)
                            }
                        } label: {
                            HStack(spacing: 12) {
                                Image(systemName: displaySymbol)
                                    .font(.system(size: 16, weight: .semibold))
                                    .foregroundStyle(isSelected ? Color.white : (usedOnOther ? Color.secondary : Color.indigo))
                                    .frame(width: 34, height: 34)
                                    .background(
                                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                                            .fill(isSelected ? Color.indigo : (usedOnOther ? Color.primary.opacity(0.06) : Color.indigo.opacity(0.14)))
                                    )
                                VStack(alignment: .leading, spacing: 3) {
                                    HStack(spacing: 6) {
                                        Text(item.resolvedGlobalTitle)
                                            .font(.subheadline.weight(.semibold))
                                            .foregroundStyle(usedOnOther ? .secondary : .primary)
                                            .lineLimit(1)
                                        Text(item.isSidecarWebUI ? "Web UI" : "global")
                                            .font(.system(size: 10, weight: .semibold, design: .monospaced))
                                            .foregroundStyle(.teal)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 1.5)
                                            .background(Color.teal.opacity(0.14), in: Capsule())
                                        if item.hasAuxPane && !item.isSidecarWebUI {
                                            Text("aux_pane")
                                                .font(.system(size: 10, weight: .medium, design: .monospaced))
                                                .foregroundStyle(.secondary)
                                                .padding(.horizontal, 5)
                                                .padding(.vertical, 1.5)
                                                .background(Color.primary.opacity(0.07), in: Capsule())
                                        }
                                    }
                                    Text(usedOnOther ? String(localized: "已绑定至另一侧槽位（防重复）") : item.resolvedSubtitle)
                                        .font(.caption)
                                        .foregroundStyle(usedOnOther ? .orange : .secondary)
                                        .lineLimit(1)
                                }
                                Spacer()
                                if isSelected {
                                    Image(systemName: "checkmark.circle.fill")
                                        .font(.system(size: 18))
                                        .foregroundStyle(.indigo)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                        .buttonStyle(.plain)
                        .disabled(usedOnOther)
                    }
                }
            }

            if !entrypointStore.auxPaneOnlyEntrypoints.isEmpty {
                Section(
                    header: Text(String(localized: "仅会话辅助栏可用 (aux_pane) · 不可绑首页")),
                    footer: Text(String(localized: "根据 Antigravity MCP App 规范，仅声明 aux_pane 的插件强依赖对话上下文（发消息 / 注入上下文），会在对话调用该工具时自动侧开，或在对话顶部「+」辅助栏中打开。"))
                ) {
                    ForEach(entrypointStore.auxPaneOnlyEntrypoints) { item in
                        HStack(spacing: 12) {
                            Image(systemName: "rectangle.on.rectangle")
                                .font(.system(size: 15, weight: .medium))
                                .foregroundStyle(.secondary)
                                .frame(width: 34, height: 34)
                                .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
                            VStack(alignment: .leading, spacing: 3) {
                                HStack(spacing: 6) {
                                    Text(item.auxPaneTitle?.isEmpty == false ? item.auxPaneTitle! : item.title)
                                        .font(.subheadline.weight(.medium))
                                        .foregroundStyle(.secondary)
                                        .lineLimit(1)
                                    Text(String(localized: "仅会话内"))
                                        .font(.system(size: 10, weight: .semibold))
                                        .foregroundStyle(.orange)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(Color.orange.opacity(0.13), in: Capsule())
                                }
                                Text(item.description?.isEmpty == false ? item.description! : String(localized: "依赖当前对话上下文，请在对话辅助栏打开"))
                                    .font(.caption)
                                    .foregroundStyle(.tertiary)
                                    .lineLimit(2)
                            }
                            Spacer()
                        }
                        .padding(.vertical, 2)
                    }
                }
            }
        }
        .navigationTitle(String(localized: "选择自定义插件入口"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable {
            await entrypointStore.forceRefresh()
        }
        .task {
            await entrypointStore.forceRefresh()
        }
        .sheet(isPresented: $showPluginsSheet) {
            McpSkillsSheet(initialTab: .plugins)
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
        }
    }
}

// MARK: - 设置页底栏实时缩略预览

private struct HomeBottom3SlotMiniPreview: View {
    let left: HomeBottomSideItem
    let leftSymbol: String
    let center: HomeBottomCenterItem
    let right: HomeBottomSideItem
    let rightSymbol: String
    let targetSummary: String

    @Environment(\.colorScheme) private var colorScheme

    private var pillFill: Color {
        colorScheme == .dark ? Color.white.opacity(0.11) : Color.black.opacity(0.06)
    }
    private var pillStroke: Color {
        colorScheme == .dark ? Color.white.opacity(0.16) : Color.black.opacity(0.09)
    }

    @ViewBuilder
    private func miniCircle(_ item: HomeBottomSideItem, symbol: String) -> some View {
        ZStack(alignment: .topTrailing) {
            Circle()
                .fill(pillFill)
                .overlay(Circle().stroke(pillStroke, lineWidth: 0.8))
                .overlay(
                    Image(systemName: symbol)
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(.primary)
                )
                .frame(width: 36, height: 36)
            if item == .hostNetwork {
                Circle().fill(Color.green).frame(width: 7, height: 7).offset(x: -5, y: 6)
            } else if item == .notificationCenter {
                Circle().fill(Color.red).frame(width: 7, height: 7).offset(x: -5, y: 6)
            }
        }
    }

    var body: some View {
        ZStack {
            RoundedRectangle(cornerRadius: 15, style: .continuous)
                .fill(colorScheme == .dark ? Color.black.opacity(0.62) : Color(uiColor: .systemGroupedBackground))
                .overlay(
                    RoundedRectangle(cornerRadius: 15, style: .continuous)
                        .stroke(Color.primary.opacity(0.07), lineWidth: 0.7)
                )

            HStack(spacing: 10) {
                if left != .none {
                    miniCircle(left, symbol: leftSymbol)
                }
                if center == .searchBar {
                    HStack(spacing: 6) {
                        Image(systemName: "magnifyingglass")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "搜索会话或工作区..."))
                            .font(.system(size: 11.5))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 12)
                    .frame(maxWidth: .infinity)
                    .frame(height: 36)
                    .background(Capsule().fill(pillFill))
                    .overlay(Capsule().stroke(pillStroke, lineWidth: 0.8))
                } else {
                    HStack(spacing: 6) {
                        Spacer(minLength: 0)
                        Image(systemName: "square.and.pencil")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(.primary)
                        Text(String(localized: "新对话"))
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundStyle(.primary)
                            .lineLimit(1)
                        if !targetSummary.isEmpty {
                            Text("·").foregroundStyle(.tertiary)
                            Text(targetSummary)
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 12)
                    .frame(maxWidth: .infinity)
                    .frame(height: 36)
                    .background(Capsule().fill(pillFill))
                    .overlay(Capsule().stroke(pillStroke, lineWidth: 0.8))
                }
                if left != .none && right != .none {
                    miniCircle(right, symbol: rightSymbol)
                }
            }
            .padding(.horizontal, 12)
        }
        .frame(height: 54)
    }
}
