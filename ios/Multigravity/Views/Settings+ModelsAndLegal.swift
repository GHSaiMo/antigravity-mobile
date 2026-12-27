import ActivityKit
import AVFoundation
import SwiftUI
import UIKit
import UserNotifications

// MARK: - 模型

struct FavoriteModelMenuItem: Equatable, Identifiable {
    let id: String
    let label: String
}

struct FavoriteModelMenuSection: Equatable, Identifiable {
    let id: String
    let title: String
    let items: [FavoriteModelMenuItem]
}

struct FavoriteModelMenuSnapshot: Equatable {
    let selectedID: String
    let missingSelectedLabel: String?
    let sections: [FavoriteModelMenuSection]
}

/// 隔离于 SettingsSheet.body 的模型选择行：
/// 1. `Equatable` 拦截与菜单内容无关的父视图刷新；
/// 2. 底层使用原生 `UIButton(showsMenuAsPrimaryAction = true)` 并固定 `preferredMenuElementOrder = .fixed`；
/// 3. 在 `UIMenu` 展开期间严格冻结 `button.menu` 重建（延后至关闭后再应用），彻底杜绝滚动中跳回顶部。
struct FavoriteModelPickerRow: View, Equatable {
    let title: String
    let subtitle: String?
    let selectedDisplayLabel: String
    let snapshot: FavoriteModelMenuSnapshot
    let isDisabled: Bool
    let onMenuWillDisplay: (() -> Void)?
    let onSelect: (String) -> Void

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.title == rhs.title
            && lhs.subtitle == rhs.subtitle
            && lhs.selectedDisplayLabel == rhs.selectedDisplayLabel
            && lhs.snapshot == rhs.snapshot
            && lhs.isDisabled == rhs.isDisabled
    }

    var body: some View {
        HStack(spacing: 6) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .lineLimit(1)
                    .minimumScaleFactor(0.84)
                if let subtitle {
                    Text(subtitle)
                        .font(.caption)
                        .foregroundColor(.secondary)
                }
            }
            .layoutPriority(1)

            Spacer(minLength: 6)

            StableModelMenuButton(
                accessibilityRowTitle: title,
                selectedDisplayLabel: selectedDisplayLabel,
                snapshot: snapshot,
                isDisabled: isDisabled,
                onMenuWillDisplay: onMenuWillDisplay,
                onSelect: onSelect
            )
        }
    }
}

final class StableMenuUIButton: UIButton {
    private(set) var isMenuPresented: Bool = false
    private var presentationGeneration: UInt64 = 0
    private var appliedTitle: String?
    private var appliedSnapshot: FavoriteModelMenuSnapshot?
    private var pendingSnapshot: FavoriteModelMenuSnapshot?
    var onMenuWillDisplay: (() -> Void)?
    var onSelect: ((String) -> Void)?

    override init(frame: CGRect) {
        super.init(frame: frame)
        showsMenuAsPrimaryAction = true
        changesSelectionAsPrimaryAction = false
        preferredMenuElementOrder = .fixed
        contentHorizontalAlignment = .trailing
        setContentHuggingPriority(.required, for: .horizontal)
        setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        setContentHuggingPriority(.required, for: .vertical)
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        let expanded = bounds.inset(by: UIEdgeInsets(top: -10, left: -16, bottom: -10, right: -8))
        return expanded.contains(point)
    }

    func applyTitle(_ title: String, accessibilityRowTitle: String, isDisabled: Bool) {
        isEnabled = !isDisabled
        alpha = isDisabled ? 0.5 : 1.0
        accessibilityLabel = "\(accessibilityRowTitle), \(title)"
        guard appliedTitle != title else { return }
        appliedTitle = title

        var config = UIButton.Configuration.plain()
        config.contentInsets = .zero
        config.imagePlacement = .trailing
        config.imagePadding = 4
        config.titleLineBreakMode = .byTruncatingTail
        config.baseForegroundColor = .secondaryLabel
        config.title = title
        config.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer { incoming in
            var out = incoming
            out.font = UIFont.preferredFont(forTextStyle: .body)
            out.foregroundColor = UIColor.secondaryLabel
            return out
        }
        let symbolConfig = UIImage.SymbolConfiguration(pointSize: 11, weight: .semibold)
        config.image = UIImage(systemName: "chevron.up.chevron.down", withConfiguration: symbolConfig)
        config.imageColorTransformer = UIConfigurationColorTransformer { _ in
            UIColor.secondaryLabel.withAlphaComponent(0.75)
        }
        configuration = config

        titleLabel?.numberOfLines = 1
        titleLabel?.adjustsFontForContentSizeCategory = true
        titleLabel?.adjustsFontSizeToFitWidth = true
        titleLabel?.minimumScaleFactor = 0.8
        titleLabel?.lineBreakMode = .byTruncatingTail
        invalidateIntrinsicContentSize()
    }

    func applyMenuSnapshot(_ snapshot: FavoriteModelMenuSnapshot) {
        guard snapshot != appliedSnapshot else {
            pendingSnapshot = nil
            return
        }
        if isMenuPresented {
            // 菜单展开期间绝不替换 `self.menu`，防止 UIKit 触发 updateVisibleMenu 导致列表跳回顶部。
            pendingSnapshot = snapshot
            return
        }
        commitMenuSnapshot(snapshot)
    }

    private func commitMenuSnapshot(_ snapshot: FavoriteModelMenuSnapshot) {
        appliedSnapshot = snapshot
        pendingSnapshot = nil
        menu = buildMenu(from: snapshot)
    }

    private func flushPendingMenuIfNeeded() {
        guard !isMenuPresented, let pending = pendingSnapshot else { return }
        pendingSnapshot = nil
        if pending != appliedSnapshot {
            commitMenuSnapshot(pending)
        }
    }

    private func buildMenu(from snapshot: FavoriteModelMenuSnapshot) -> UIMenu {
        var topChildren: [UIMenuElement] = []
        if let missingLabel = snapshot.missingSelectedLabel {
            let selectedID = snapshot.selectedID
            topChildren.append(
                UIAction(title: missingLabel, state: .on) { [weak self] _ in
                    self?.onSelect?(selectedID)
                }
            )
        }
        for section in snapshot.sections {
            let actions: [UIAction] = section.items.map { item in
                let itemID = item.id
                let isSelected = (itemID == snapshot.selectedID)
                return UIAction(title: item.label, state: isSelected ? .on : .off) { [weak self] _ in
                    self?.onSelect?(itemID)
                }
            }
            topChildren.append(
                UIMenu(title: section.title, options: .displayInline, children: actions)
            )
        }
        return UIMenu(title: "", children: topChildren)
    }

    override func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        willDisplayMenuFor configuration: UIContextMenuConfiguration,
        animator: (any UIContextMenuInteractionAnimating)?
    ) {
        super.contextMenuInteraction(interaction, willDisplayMenuFor: configuration, animator: animator)
        presentationGeneration &+= 1
        isMenuPresented = true
        onMenuWillDisplay?()
    }

    override func contextMenuInteraction(
        _ interaction: UIContextMenuInteraction,
        willEndFor configuration: UIContextMenuConfiguration,
        animator: (any UIContextMenuInteractionAnimating)?
    ) {
        super.contextMenuInteraction(interaction, willEndFor: configuration, animator: animator)
        let endGen = presentationGeneration
        let finishDismissal: @MainActor () -> Void = { [weak self] in
            guard let self, self.presentationGeneration == endGen else { return }
            self.isMenuPresented = false
            self.flushPendingMenuIfNeeded()
        }
        if let animator {
            animator.addCompletion {
                Task { @MainActor in
                    finishDismissal()
                }
            }
        } else {
            DispatchQueue.main.async {
                finishDismissal()
            }
        }
    }
}

struct StableModelMenuButton: UIViewRepresentable {
    let accessibilityRowTitle: String
    let selectedDisplayLabel: String
    let snapshot: FavoriteModelMenuSnapshot
    let isDisabled: Bool
    let onMenuWillDisplay: (() -> Void)?
    let onSelect: (String) -> Void

    func makeUIView(context: Context) -> StableMenuUIButton {
        let button = StableMenuUIButton(frame: .zero)
        button.onMenuWillDisplay = onMenuWillDisplay
        button.onSelect = onSelect
        button.applyTitle(selectedDisplayLabel, accessibilityRowTitle: accessibilityRowTitle, isDisabled: isDisabled)
        button.applyMenuSnapshot(snapshot)
        return button
    }

    func updateUIView(_ uiView: StableMenuUIButton, context: Context) {
        uiView.onMenuWillDisplay = onMenuWillDisplay
        uiView.onSelect = onSelect
        uiView.applyTitle(selectedDisplayLabel, accessibilityRowTitle: accessibilityRowTitle, isDisabled: isDisabled)
        uiView.applyMenuSnapshot(snapshot)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: StableMenuUIButton, context: Context) -> CGSize? {
        let maxW = proposal.width ?? .greatestFiniteMagnitude
        let maxH = proposal.height ?? .greatestFiniteMagnitude
        let fitting = uiView.sizeThatFits(CGSize(width: maxW, height: maxH))
        let width = proposal.width.map { min(fitting.width, $0) } ?? fitting.width
        return CGSize(width: max(0, width), height: max(22, fitting.height))
    }
}


// MARK: - 隐私政策与开源许可

struct PrivacyPolicySheet: View {
    let onOpenWeb: (URL) -> Void

    var body: some View {
        NavigationStack {
            List {
                Section(header: Text("数据收集与连接方式")) {
                    Text("Multigravity 不包含任何第三方广告 SDK、行为追踪或开发者云端遥测服务。所有会话消息、项目文件与终端输出仅在您的 iOS 设备与您手动配对的自托管网关之间直接传输。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("本地存储")) {
                    Text("设备仅在本地保存网关主机地址、TLS 选项、配对鉴权凭证以及会话/UI 偏好缓存。您可以随时在设置中清空缓存或解除配对。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("系统权限用途")) {
                    Text("相机仅用于扫描配对二维码；本地网络仅用于发现与连接局域网/VPN 网关；麦克风与语音识别仅用于语音输入；相册仅用于选取附件或保存图片。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section(header: Text("演示模式")) {
                    Text("开启演示模式时，所有示例工程与会话均在设备本地离线生成，不会发起网络请求。")
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                }

                Section {
                    Button {
                        if let url = URL(string: "https://github.com/GHSaiMo/antigravity-mobile/blob/main/PRIVACY.md") {
                            onOpenWeb(url)
                        }
                    } label: {
                        HStack {
                            Text("在浏览器中查看完整英文/中文隐私政策")
                            Spacer()
                            Image(systemName: "arrow.up.right.square")
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .flipsForRightToLeftLayoutDirection(true)
                        }
                    }
                    .accessibilityIdentifier("mgy_external_link_privacy_policy")
                }
            }
            .navigationTitle("隐私政策")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
}

struct OpenSourceLicensesSheet: View {
    private let items: [(name: String, license: String, summary: String)] = [
        ("Multigravity", "MIT License", "Copyright (c) 2026 Multigravity Contributors"),
        ("ZLPhotoBrowser", "MIT License", "Lightweight iOS photo picker framework used for attachment selection."),
        ("Mermaid", "MIT License", "Diagram and flowchart rendering engine bundled for offline preview."),
        ("highlight.js", "BSD-3-Clause License", "Syntax highlighting library used in code and file preview."),
        ("Bark Sounds", "MIT License", "Notification alert sound effects by Finb/Bark.")
    ]

    var body: some View {
        NavigationStack {
            List {
                ForEach(items, id: \.name) { item in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Text(item.name)
                                .font(.headline)
                            Spacer()
                            Text(item.license)
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 2)
                                .background(Color.secondary.opacity(0.12))
                                .clipShape(Capsule())
                        }
                        Text(item.summary)
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                    .padding(.vertical, 4)
                }
            }
            .navigationTitle("开源许可")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDragIndicator(.visible)
    }
}

struct AgentPermissionSettingsView: View {
    @Bindable var settings = AppSettings.shared
    @Binding var confirmedPermissionPreset: String
    var showSandboxLabels: Bool = true
    @State private var showTurboConfirm = false
    let onApplyPreset: (String) -> Void

    private struct PresetOption: Identifiable {
        let id: String
        let title: String
        let subtitle: String
        let icon: String
        let tint: Color
    }

    private var presetOptions: [PresetOption] {
        [
            PresetOption(
                id: "strict",
                title: PermissionStateResponse.localizedLabel(forMode: "strict", showSandbox: showSandboxLabels),
                subtitle: showSandboxLabels ? String(localized: "沙箱内自动运行命令，敏感操作前询问") : String(localized: "命令与文件修改前均需确认"),
                icon: "lock.shield",
                tint: .teal
            ),
            PresetOption(
                id: "auto",
                title: PermissionStateResponse.localizedLabel(forMode: "auto", showSandbox: showSandboxLabels),
                subtitle: showSandboxLabels ? String(localized: "在终端沙箱保护下自动推进") : String(localized: "自动判断并放行常规命令"),
                icon: "sparkles",
                tint: .indigo
            ),
            PresetOption(
                id: "turbo",
                title: PermissionStateResponse.localizedLabel(forMode: "turbo", showSandbox: showSandboxLabels),
                subtitle: String(localized: "关闭终端沙箱并自动放行命令与跨区写入"),
                icon: "bolt.shield",
                tint: .orange
            )
        ]
    }

    var body: some View {
        Form {
            Section(
                header: Text("全局默认权限"),
                footer: Text("同步作用于电脑端所有未单独覆盖权限的会话。进入单个对话后，长按右上角工具按钮可按需单独调整该对话权限。")
            ) {
                ForEach(presetOptions) { opt in
                    let normalizedConfirmed = (confirmedPermissionPreset == "default" || confirmedPermissionPreset == "sandbox") ? "strict" : confirmedPermissionPreset
                    let isSelected = normalizedConfirmed == opt.id
                    Button {
                        guard !isSelected else { return }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if opt.id == "turbo" {
                            showTurboConfirm = true
                        } else {
                            onApplyPreset(opt.id)
                        }
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: opt.icon)
                                .font(.system(size: 16, weight: .medium))
                                .foregroundColor(opt.tint)
                                .frame(width: 24)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(opt.title)
                                    .font(.body)
                                    .foregroundColor(opt.id == "turbo" && isSelected ? .orange : .primary)
                                Text(opt.subtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                            Spacer()
                            if isSelected {
                                Image(systemName: "checkmark")
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(opt.id == "turbo" ? .orange : .indigo)
                            }
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }

            Section(header: Text("单会话快捷入口")) {
                Toggle(isOn: $settings.showInputBarPermissionChip) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text("输入栏显示单会话权限胶囊")
                        Text("开启后在聊天底边栏模型胶囊旁显示当前对话权限胶囊，轻点循环切换三种权限，长按上滑可快速直选；关闭时保持底边栏简洁，仍可长按右上角工具按钮修改当前会话权限。")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                .tint(.indigo)
            }
        }
        .navigationTitle("Agent 权限模式")
        .navigationBarTitleDisplayMode(.inline)
        .alert("开启全自动 (无沙箱)？", isPresented: $showTurboConfirm) {
            Button("取消", role: .cancel) {}
            Button("确认开启", role: .destructive) {
                onApplyPreset("turbo")
            }
        } message: {
            Text("开启后 Agent 将关闭终端沙箱并自动执行命令与工作区外写入（同步作用于桌面端全部会话）。日常离席推荐改用「智能自动 (沙箱)」。")
        }
    }
}

