import Observation
import SwiftUI
import UIKit
import UIKit.UIGestureRecognizerSubclass
import UniformTypeIdentifiers

struct ConversationOrderDragSource: Equatable {
    let id: String
    let folderID: String
    let isPinned: Bool
    let epoch: UInt64
}

struct FolderOrderDragSource: Equatable {
    let id: String
    let isPinned: Bool
    let epoch: UInt64
}

enum ReorderDragSubject: Equatable {
    case conversation(ConversationOrderDragSource)
    case folder(FolderOrderDragSource)
}

@Observable
@MainActor
final class ConversationOrderDragState {
    var activeSubject: ReorderDragSubject?

    var activeConversationSource: ConversationOrderDragSource? {
        if case .conversation(let src) = activeSubject { return src }
        return nil
    }

    var activeFolderSource: FolderOrderDragSource? {
        if case .folder(let src) = activeSubject { return src }
        return nil
    }

    func reset() {
        activeSubject = nil
    }
}

enum MultigravityReorderUTType {
    static let dragTypes: [UTType] = [.utf8PlainText, .plainText, .text]

    static func makeInProcessProvider(id: String) -> NSItemProvider {
        NSItemProvider(object: id as NSString)
    }
}

/// 会话卡片排序辅助容器（无障碍上/下移操作；实际拖拽排序由 List 原生 `.onMove` 120Hz 驱动，兼容 `.contextMenu` 与 `.swipeActions`）。
struct ConversationOrderDrop<Card: View>: View {
    let item: ConversationItem
    let canReorder: Bool
    let dragState: ConversationOrderDragState
    let card: Card
    let onDropConversation: (ConversationOrderDragSource, Bool) -> Bool
    let onMove: (Bool) -> Void

    var body: some View {
        if canReorder {
            card
                .accessibilityActions {
                    Button(String(localized: "上移")) { onMove(false) }
                    Button(String(localized: "下移")) { onMove(true) }
                }
        } else {
            card
        }
    }
}

/// 工作区文件夹标题容器（保留定位高亮描边、菜单预览圆角与拖拽识别标记；拖拽排序由 List 原生 `.onMove` 驱动）。
struct WorkspaceFolderOrderDrop<Header: View>: View {
    let source: FolderOrderDragSource?
    let folderID: String
    let isHighlighted: Bool
    let dragState: ConversationOrderDragState
    let header: Header
    let onDropFolder: (FolderOrderDragSource, Bool) -> Bool

    var body: some View {
        header
            .background(FolderHeaderCellMarkerView(folderID: folderID))
            .overlay {
                if isHighlighted {
                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                        .stroke(Color.indigo.opacity(0.75), lineWidth: 1.6)
                        .allowsHitTesting(false)
                }
            }
            .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 11, style: .continuous))
    }
}

final class FolderHeaderMarkerUIView: UIView {
    static let markerTag: Int = 0x6D677946
    var folderID: String = ""

    override init(frame: CGRect) {
        super.init(frame: frame)
        tag = Self.markerTag
        isUserInteractionEnabled = false
        backgroundColor = .clear
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }
}

struct FolderHeaderCellMarkerView: UIViewRepresentable {
    let folderID: String

    func makeUIView(context: Context) -> FolderHeaderMarkerUIView {
        let v = FolderHeaderMarkerUIView()
        v.folderID = folderID
        return v
    }

    func updateUIView(_ uiView: FolderHeaderMarkerUIView, context: Context) {
        uiView.folderID = folderID
    }
}

/// 透明转发 `UICollectionViewDragDelegate` 代理：仅在开始/结束拖拽工作区文件夹标题行时发出回调，
/// 不破坏 SwiftUI List 原生 `.onMove`、`.contextMenu`、`.swipeActions` 及普通会话卡片拖拽。
@MainActor
final class FolderDragDelegateProxy: NSObject, UICollectionViewDragDelegate {
    weak var originalDelegate: (any UICollectionViewDragDelegate)?
    var onFolderDragBegin: ((String) -> Void)?
    var onFolderDragEnd: ((String) -> Void)?
    private var activeFolderID: String?

    private static func findFolderMarker(in root: UIView?) -> FolderHeaderMarkerUIView? {
        guard let root else { return nil }
        if let marker = root as? FolderHeaderMarkerUIView {
            return marker
        }
        if let tagged = root.viewWithTag(FolderHeaderMarkerUIView.markerTag) as? FolderHeaderMarkerUIView {
            return tagged
        }
        return nil
    }

    override func responds(to aSelector: Selector!) -> Bool {
        if super.responds(to: aSelector) { return true }
        return originalDelegate?.responds(to: aSelector) ?? false
    }

    override func forwardingTarget(for aSelector: Selector!) -> Any? {
        if let orig = originalDelegate, orig.responds(to: aSelector) {
            return orig
        }
        return super.forwardingTarget(for: aSelector)
    }

    func collectionView(
        _ collectionView: UICollectionView,
        itemsForBeginning session: any UIDragSession,
        at indexPath: IndexPath
    ) -> [UIDragItem] {
        guard let orig = originalDelegate else { return [] }
        let items = orig.collectionView(collectionView, itemsForBeginning: session, at: indexPath)
        if !items.isEmpty, let cell = collectionView.cellForItem(at: indexPath),
           let marker = Self.findFolderMarker(in: cell) {
            activeFolderID = marker.folderID
        } else {
            activeFolderID = nil
        }
        return items
    }

    func collectionView(
        _ collectionView: UICollectionView,
        itemsForAddingTo session: any UIDragSession,
        at indexPath: IndexPath,
        point: CGPoint
    ) -> [UIDragItem] {
        originalDelegate?.collectionView?(collectionView, itemsForAddingTo: session, at: indexPath, point: point) ?? []
    }

    func collectionView(
        _ collectionView: UICollectionView,
        dragPreviewParametersForItemAt indexPath: IndexPath
    ) -> UIDragPreviewParameters? {
        originalDelegate?.collectionView?(collectionView, dragPreviewParametersForItemAt: indexPath)
    }

    func collectionView(_ collectionView: UICollectionView, dragSessionWillBegin session: any UIDragSession) {
        originalDelegate?.collectionView?(collectionView, dragSessionWillBegin: session)
        if let fid = activeFolderID {
            DispatchQueue.main.async { [weak self] in
                self?.onFolderDragBegin?(fid)
            }
        }
    }

    func collectionView(_ collectionView: UICollectionView, dragSessionDidEnd session: any UIDragSession) {
        originalDelegate?.collectionView?(collectionView, dragSessionDidEnd: session)
        if let fid = activeFolderID {
            activeFolderID = nil
            DispatchQueue.main.async { [weak self] in
                self?.onFolderDragEnd?(fid)
            }
        }
    }

    func collectionView(_ collectionView: UICollectionView, dragSessionAllowsMoveOperation session: any UIDragSession) -> Bool {
        originalDelegate?.collectionView?(collectionView, dragSessionAllowsMoveOperation: session) ?? true
    }

    func collectionView(_ collectionView: UICollectionView, dragSessionIsRestrictedToDraggingApplication session: any UIDragSession) -> Bool {
        originalDelegate?.collectionView?(collectionView, dragSessionIsRestrictedToDraggingApplication: session) ?? true
    }
}

/// 挂载在首页 `List` 背景上的轻量观察器，用于捕捉原生 `.onMove` 文件夹拖拽开始/结束事件以临时折叠所有文件夹。
struct FolderDragCollapseInstaller: UIViewRepresentable {
    let isEnabled: Bool
    let onFolderDragBegin: (String) -> Void
    let onFolderDragEnd: (String) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    func makeUIView(context: Context) -> ProbeView {
        let v = ProbeView()
        v.isUserInteractionEnabled = false
        v.backgroundColor = .clear
        v.onHierarchyReady = { [weak coordinator = context.coordinator] probe in
            coordinator?.attachIfNeeded(from: probe)
        }
        return v
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        let c = context.coordinator
        c.isEnabled = isEnabled
        c.proxy.onFolderDragBegin = onFolderDragBegin
        c.proxy.onFolderDragEnd = onFolderDragEnd
        c.attachIfNeeded(from: uiView)
    }

    static func dismantleUIView(_ uiView: ProbeView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class ProbeView: UIView {
        var onHierarchyReady: ((ProbeView) -> Void)?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                onHierarchyReady?(self)
                DispatchQueue.main.async { [weak self] in
                    guard let self, self.window != nil else { return }
                    self.onHierarchyReady?(self)
                }
            }
        }
    }

    @MainActor
    final class Coordinator {
        var isEnabled: Bool = true
        let proxy = FolderDragDelegateProxy()
        private weak var attachedCollectionView: UICollectionView?

        func attachIfNeeded(from probe: UIView) {
            guard isEnabled else {
                detach()
                return
            }
            guard let cv = findTargetCollectionView(from: probe) else { return }
            if attachedCollectionView !== cv {
                detach()
                attachedCollectionView = cv
            }
            if cv.dragDelegate !== proxy, let orig = cv.dragDelegate {
                proxy.originalDelegate = orig
                cv.dragDelegate = proxy
            }
        }

        func detach() {
            if let cv = attachedCollectionView, cv.dragDelegate === proxy {
                cv.dragDelegate = proxy.originalDelegate
            }
            proxy.originalDelegate = nil
            attachedCollectionView = nil
        }

        private func findTargetCollectionView(from view: UIView) -> UICollectionView? {
            var cur: UIView? = view.superview
            var depth = 0
            while let node = cur, depth < 6 {
                if let cv = node as? UICollectionView {
                    return cv
                }
                if let found = findCollectionViewBFS(in: node) {
                    return found
                }
                cur = node.superview
                depth += 1
            }
            return nil
        }

        private func findCollectionViewBFS(in root: UIView) -> UICollectionView? {
            var queue: [UIView] = root.subviews
            var fallback: UICollectionView?
            var visited = 0
            while !queue.isEmpty && visited < 80 {
                let v = queue.removeFirst()
                visited += 1
                if let cv = v as? UICollectionView {
                    if cv.dragDelegate != nil {
                        return cv
                    }
                    if fallback == nil {
                        fallback = cv
                    }
                } else {
                    queue.append(contentsOf: v.subviews)
                }
            }
            return fallback
        }
    }
}

enum WorkspaceDrawerRowBadge: Equatable {
    case none
    case action(String)
    case error(String)
    case working(Int)
    case draft(String)
    case unread(Int)
}

struct WorkspaceDrawerRowItem: Equatable {
    let id: String
    let title: String
    let subtitle: String?
    let isPinned: Bool
    let isPureChat: Bool
    let isScheduledTask: Bool
    let isCollapsed: Bool
    let totalConversationCount: Int
    let badge: WorkspaceDrawerRowBadge
}

struct WorkspaceDrawerSnapshot: Equatable {
    let rows: [WorkspaceDrawerRowItem]
    let isGroupedByWorkspace: Bool
    let allCollapsed: Bool
    let headerTitle: String
    let expandAllTitle: String
    let collapseAllTitle: String
    let closeAccessibilityLabel: String
}

/// 纯 UIKit 驱动的工作区抽屉控制器（非 `@Observable`，开关与拖动期间 `ConversationListView` 零重绘）。
@MainActor
final class NativeWorkspaceDrawerController {
    fileprivate weak var presenter: NativeWorkspaceDrawerPresenter?

    var isPresented: Bool {
        presenter?.isPresented ?? false
    }

    func open(animated: Bool = true) {
        presenter?.open(animated: animated)
    }

    func close(animated: Bool = true) {
        presenter?.close(animated: animated)
    }
}

/// 纯 UIKit 原生左滑工作区抽屉安装器：
/// - 抽屉遮罩、圆角面板、标题栏与 `UITableView` 列表常驻在宿主 `UINavigationController.view` / `UIViewController.view` 上（关闭态 `isHidden = true`，零 GPU 开销）；
/// - 跟手拖动时仅更新 `panelView.transform` 与 `scrimView.alpha`，零 SwiftUI AttributeGraph diff、零实时毛玻璃离屏渲染，锁定 120Hz 跟手；
/// - 松手采用 `UIViewPropertyAnimator` + `UISpringTimingParameters` 保留手指离手速度，原生物理回弹；
/// - 左边缘手势严格限定 `<= 28pt`、仅排斥 `UIPanGestureRecognizer` 子类且静止按住 180ms 自动 fail，绝不阻断长按菜单与行拖拽排序。
struct NativeWorkspaceDrawerInstaller: UIViewRepresentable {
    let controller: NativeWorkspaceDrawerController
    let drawerWidth: CGFloat
    let useWindowOverlay: Bool
    let canOpenDrawer: () -> Bool
    let snapshot: WorkspaceDrawerSnapshot
    let onToggleAllCollapse: () -> Void
    let onJumpToFolderID: (String) -> Void
    let onStartNewConversationID: (String) -> Void

    func makeCoordinator() -> NativeWorkspaceDrawerPresenter {
        let presenter = NativeWorkspaceDrawerPresenter(
            drawerWidth: drawerWidth,
            useWindowOverlay: useWindowOverlay,
            canOpenDrawer: canOpenDrawer,
            snapshot: snapshot,
            onToggleAllCollapse: onToggleAllCollapse,
            onJumpToFolderID: onJumpToFolderID,
            onStartNewConversationID: onStartNewConversationID
        )
        controller.presenter = presenter
        return presenter
    }

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.onHierarchyReady = { [weak presenter = context.coordinator] probe in
            presenter?.attachIfNeeded(from: probe)
        }
        return view
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        let presenter = context.coordinator
        controller.presenter = presenter
        presenter.update(
            drawerWidth: drawerWidth,
            useWindowOverlay: useWindowOverlay,
            canOpenDrawer: canOpenDrawer,
            snapshot: snapshot,
            onToggleAllCollapse: onToggleAllCollapse,
            onJumpToFolderID: onJumpToFolderID,
            onStartNewConversationID: onStartNewConversationID
        )
        presenter.attachIfNeeded(from: uiView)
    }

    static func dismantleUIView(_ uiView: ProbeView, coordinator: NativeWorkspaceDrawerPresenter) {
        coordinator.detach()
    }

    final class ProbeView: UIView {
        var onHierarchyReady: ((ProbeView) -> Void)?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                onHierarchyReady?(self)
                DispatchQueue.main.async { [weak self] in
                    guard let self, self.window != nil else { return }
                    self.onHierarchyReady?(self)
                }
            }
        }

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            if superview != nil {
                onHierarchyReady?(self)
            }
        }
    }
}

@MainActor
final class NativeWorkspaceDrawerPresenter: NSObject, UIGestureRecognizerDelegate, UITableViewDataSource, UITableViewDelegate {
    private(set) var isPresented: Bool = false
    private var isDragging: Bool = false
    private var progress: CGFloat = 0
    private var drawerWidth: CGFloat
    private var useWindowOverlay: Bool
    private var canOpenDrawer: () -> Bool
    private var snapshot: WorkspaceDrawerSnapshot
    private var onToggleAllCollapse: () -> Void
    private var onJumpToFolderID: (String) -> Void
    private var onStartNewConversationID: (String) -> Void

    private weak var attachedHostView: UIView?
    private weak var attachedOverlayParent: UIView?
    private var edgeRecognizer: LeftEdgeDrawerPanRecognizer?
    private var closePanRecognizer: UIPanGestureRecognizer?
    private var closeDragStartProgress: CGFloat = 1.0
    private var animator: UIViewPropertyAnimator?

    private var overlayView: DrawerOverlayContainerView?
    private var scrimView: UIView?
    private var panelView: UIView?
    private var clipView: UIView?
    private var borderView: UIView?
    private var headerTitleLabel: UILabel?
    private var headerCountLabel: UILabel?
    private var headerCountBadge: UIView?
    private var toggleAllButton: UIButton?
    private var closeButton: UIButton?
    private var tableView: UITableView?

    init(
        drawerWidth: CGFloat,
        useWindowOverlay: Bool,
        canOpenDrawer: @escaping () -> Bool,
        snapshot: WorkspaceDrawerSnapshot,
        onToggleAllCollapse: @escaping () -> Void,
        onJumpToFolderID: @escaping (String) -> Void,
        onStartNewConversationID: @escaping (String) -> Void
    ) {
        self.drawerWidth = max(240, drawerWidth)
        self.useWindowOverlay = useWindowOverlay
        self.canOpenDrawer = canOpenDrawer
        self.snapshot = snapshot
        self.onToggleAllCollapse = onToggleAllCollapse
        self.onJumpToFolderID = onJumpToFolderID
        self.onStartNewConversationID = onStartNewConversationID
    }

    func update(
        drawerWidth: CGFloat,
        useWindowOverlay: Bool,
        canOpenDrawer: @escaping () -> Bool,
        snapshot: WorkspaceDrawerSnapshot,
        onToggleAllCollapse: @escaping () -> Void,
        onJumpToFolderID: @escaping (String) -> Void,
        onStartNewConversationID: @escaping (String) -> Void
    ) {
        let widthChanged = abs(self.drawerWidth - max(240, drawerWidth)) > 0.5
        let modeChanged = self.useWindowOverlay != useWindowOverlay
        self.drawerWidth = max(240, drawerWidth)
        self.useWindowOverlay = useWindowOverlay
        self.canOpenDrawer = canOpenDrawer
        self.onToggleAllCollapse = onToggleAllCollapse
        self.onJumpToFolderID = onJumpToFolderID
        self.onStartNewConversationID = onStartNewConversationID

        if self.snapshot != snapshot {
            self.snapshot = snapshot
            applySnapshotToUI()
        }
        if modeChanged {
            ensureOverlayMountedOnPreferredParent()
        }
        if widthChanged || modeChanged {
            layoutDrawerGeometry()
        }
    }

    func detach() {
        animator?.stopAnimation(true)
        animator = nil
        if let recognizer = edgeRecognizer, let host = attachedHostView {
            host.removeGestureRecognizer(recognizer)
        }
        overlayView?.removeFromSuperview()
        edgeRecognizer = nil
        closePanRecognizer = nil
        overlayView = nil
        scrimView = nil
        panelView = nil
        clipView = nil
        borderView = nil
        headerTitleLabel = nil
        headerCountLabel = nil
        headerCountBadge = nil
        toggleAllButton = nil
        closeButton = nil
        tableView = nil
        attachedHostView = nil
        attachedOverlayParent = nil
        isPresented = false
        isDragging = false
        progress = 0
    }

    private func preferredOverlayParent(for hostView: UIView) -> UIView {
        if useWindowOverlay, let window = hostView.window {
            return window
        }
        return hostView
    }

    private func ensureOverlayMountedOnPreferredParent() {
        guard let hostView = attachedHostView, let overlay = overlayView else { return }
        let targetParent = preferredOverlayParent(for: hostView)
        if overlay.superview !== targetParent {
            overlay.removeFromSuperview()
            overlay.frame = targetParent.bounds
            targetParent.addSubview(overlay)
        }
        attachedOverlayParent = targetParent
    }

    func attachIfNeeded(from probe: UIView) {
        guard let hostView = Self.resolveHostContainerView(from: probe) else {
            return
        }
        if attachedHostView === hostView {
            ensureOverlayMountedOnPreferredParent()
            layoutDrawerGeometry()
            return
        }

        detach()
        attachedHostView = hostView

        let recognizer = LeftEdgeDrawerPanRecognizer(
            target: self,
            action: #selector(handleEdgePan(_:))
        )
        recognizer.delegate = self
        recognizer.cancelsTouchesInView = true
        recognizer.delaysTouchesBegan = false
        recognizer.delaysTouchesEnded = false
        hostView.addGestureRecognizer(recognizer)
        edgeRecognizer = recognizer

        let targetParent = preferredOverlayParent(for: hostView)
        attachedOverlayParent = targetParent
        buildOverlayHierarchy(in: targetParent)
        applySnapshotToUI()
        layoutDrawerGeometry()
        applyVisualProgress(0)
        setOverlayVisible(false)
    }

    private static func resolveHostContainerView(from start: UIView) -> UIView? {
        var responder: UIResponder? = start
        var fallbackVCView: UIView?
        while let current = responder {
            if let vc = current as? UIViewController,
               !(vc is UINavigationController),
               !(vc is UISplitViewController),
               !(vc is UITabBarController) {
                if let nav = vc.parent as? UINavigationController {
                    return nav.view
                }
                fallbackVCView = vc.view
            }
            responder = current.next
        }
        if let fallbackVCView {
            return fallbackVCView
        }
        var candidate: UIView? = start.superview
        var best: UIView?
        var depth = 0
        while let view = candidate, depth < 10 {
            if view.bounds.width > 120 && view.bounds.height > 120 {
                best = view
            }
            candidate = view.superview
            depth += 1
        }
        return best
    }

    private func buildOverlayHierarchy(in hostView: UIView) {
        let overlay = DrawerOverlayContainerView(frame: hostView.bounds)
        overlay.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        overlay.backgroundColor = .clear
        overlay.isHidden = true
        overlay.isUserInteractionEnabled = false
        overlay.onLayoutNeeded = { [weak self] in
            self?.layoutDrawerGeometry()
        }
        overlay.onTraitStyleChanged = { [weak self] in
            self?.updateThemeColors()
        }

        let scrim = UIView(frame: overlay.bounds)
        scrim.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        scrim.backgroundColor = .black
        scrim.alpha = 0
        let tapScrim = UITapGestureRecognizer(target: self, action: #selector(handleScrimTap))
        scrim.addGestureRecognizer(tapScrim)
        overlay.addSubview(scrim)

        let panel = UIView()
        panel.backgroundColor = .clear
        panel.layer.shadowColor = UIColor.black.cgColor
        panel.layer.shadowOpacity = 0.22
        panel.layer.shadowRadius = 12
        panel.layer.shadowOffset = CGSize(width: 4, height: 0)
        overlay.addSubview(panel)

        let clip = UIView()
        clip.clipsToBounds = true
        clip.layer.cornerRadius = 24
        clip.layer.cornerCurve = .continuous
        clip.layer.maskedCorners = [.layerMaxXMinYCorner, .layerMaxXMaxYCorner]
        clip.backgroundColor = Self.panelBackgroundColor
        panel.addSubview(clip)

        let border = UIView()
        border.isUserInteractionEnabled = false
        border.backgroundColor = .clear
        border.layer.cornerRadius = 24
        border.layer.cornerCurve = .continuous
        border.layer.maskedCorners = [.layerMaxXMinYCorner, .layerMaxXMaxYCorner]
        border.layer.borderWidth = 0.8
        panel.addSubview(border)

        let headerContainer = UIView()
        headerContainer.translatesAutoresizingMaskIntoConstraints = false
        clip.addSubview(headerContainer)

        let titleLabel = UILabel()
        titleLabel.translatesAutoresizingMaskIntoConstraints = false
        titleLabel.font = .systemFont(ofSize: 18, weight: .bold)
        titleLabel.textColor = .label
        titleLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        let countBadge = UIView()
        countBadge.translatesAutoresizingMaskIntoConstraints = false
        countBadge.backgroundColor = UIColor.label.withAlphaComponent(0.08)
        countBadge.layer.cornerRadius = 9
        countBadge.layer.cornerCurve = .continuous

        let countLabel = UILabel()
        countLabel.translatesAutoresizingMaskIntoConstraints = false
        countLabel.font = .monospacedDigitSystemFont(ofSize: 11.5, weight: .semibold)
        countLabel.textColor = .secondaryLabel
        countBadge.addSubview(countLabel)

        let toggleBtn = UIButton(type: .system)
        toggleBtn.translatesAutoresizingMaskIntoConstraints = false
        var toggleCfg = UIButton.Configuration.plain()
        toggleCfg.contentInsets = NSDirectionalEdgeInsets(top: 5, leading: 9, bottom: 5, trailing: 9)
        toggleCfg.imagePadding = 4
        toggleCfg.baseForegroundColor = .secondaryLabel
        toggleCfg.background.backgroundColor = UIColor.label.withAlphaComponent(0.07)
        toggleCfg.background.cornerRadius = 12
        toggleBtn.configuration = toggleCfg
        toggleBtn.addTarget(self, action: #selector(handleToggleAllTap), for: .touchUpInside)

        let closeBtn = UIButton(type: .system)
        closeBtn.translatesAutoresizingMaskIntoConstraints = false
        let closeSym = UIImage.SymbolConfiguration(pointSize: 11.5, weight: .bold)
        closeBtn.setImage(UIImage(systemName: "xmark", withConfiguration: closeSym), for: .normal)
        closeBtn.tintColor = .secondaryLabel
        closeBtn.backgroundColor = UIColor.label.withAlphaComponent(0.08)
        closeBtn.layer.cornerRadius = 14
        closeBtn.addTarget(self, action: #selector(handleCloseTap), for: .touchUpInside)

        headerContainer.addSubview(titleLabel)
        headerContainer.addSubview(countBadge)
        headerContainer.addSubview(toggleBtn)
        headerContainer.addSubview(closeBtn)

        let table = UITableView(frame: .zero, style: .plain)
        table.translatesAutoresizingMaskIntoConstraints = false
        table.backgroundColor = .clear
        table.separatorStyle = .none
        table.showsVerticalScrollIndicator = false
        table.alwaysBounceVertical = true
        table.rowHeight = 56
        table.estimatedRowHeight = 56
        table.contentInset = UIEdgeInsets(top: 2, left: 0, bottom: 20, right: 0)
        table.dataSource = self
        table.delegate = self
        table.register(WorkspaceDrawerTableCell.self, forCellReuseIdentifier: WorkspaceDrawerTableCell.reuseID)
        clip.addSubview(table)

        NSLayoutConstraint.activate([
            headerContainer.topAnchor.constraint(equalTo: clip.safeAreaLayoutGuide.topAnchor, constant: 10),
            headerContainer.leadingAnchor.constraint(equalTo: clip.leadingAnchor, constant: 16),
            headerContainer.trailingAnchor.constraint(equalTo: clip.trailingAnchor, constant: -14),
            headerContainer.heightAnchor.constraint(equalToConstant: 36),

            titleLabel.leadingAnchor.constraint(equalTo: headerContainer.leadingAnchor),
            titleLabel.centerYAnchor.constraint(equalTo: headerContainer.centerYAnchor),

            countBadge.leadingAnchor.constraint(equalTo: titleLabel.trailingAnchor, constant: 8),
            countBadge.centerYAnchor.constraint(equalTo: headerContainer.centerYAnchor),

            countLabel.topAnchor.constraint(equalTo: countBadge.topAnchor, constant: 2),
            countLabel.bottomAnchor.constraint(equalTo: countBadge.bottomAnchor, constant: -2),
            countLabel.leadingAnchor.constraint(equalTo: countBadge.leadingAnchor, constant: 7),
            countLabel.trailingAnchor.constraint(equalTo: countBadge.trailingAnchor, constant: -7),

            closeBtn.trailingAnchor.constraint(equalTo: headerContainer.trailingAnchor),
            closeBtn.centerYAnchor.constraint(equalTo: headerContainer.centerYAnchor),
            closeBtn.widthAnchor.constraint(equalToConstant: 28),
            closeBtn.heightAnchor.constraint(equalToConstant: 28),

            toggleBtn.trailingAnchor.constraint(equalTo: closeBtn.leadingAnchor, constant: -8),
            toggleBtn.centerYAnchor.constraint(equalTo: headerContainer.centerYAnchor),
            toggleBtn.leadingAnchor.constraint(greaterThanOrEqualTo: countBadge.trailingAnchor, constant: 8),

            table.topAnchor.constraint(equalTo: headerContainer.bottomAnchor, constant: 8),
            table.leadingAnchor.constraint(equalTo: clip.leadingAnchor),
            table.trailingAnchor.constraint(equalTo: clip.trailingAnchor),
            table.bottomAnchor.constraint(equalTo: clip.bottomAnchor)
        ])

        let closePan = UIPanGestureRecognizer(target: self, action: #selector(handleClosePan(_:)))
        closePan.delegate = self
        closePan.cancelsTouchesInView = true
        overlay.addGestureRecognizer(closePan)

        hostView.addSubview(overlay)

        self.overlayView = overlay
        self.scrimView = scrim
        self.panelView = panel
        self.clipView = clip
        self.borderView = border
        self.headerTitleLabel = titleLabel
        self.headerCountLabel = countLabel
        self.headerCountBadge = countBadge
        self.toggleAllButton = toggleBtn
        self.closeButton = closeBtn
        self.tableView = table
        self.closePanRecognizer = closePan

        updateThemeColors()
    }

    private static var panelBackgroundColor: UIColor {
        UIColor { traits in
            traits.userInterfaceStyle == .dark
                ? UIColor(red: 0.085, green: 0.09, blue: 0.11, alpha: 1.0)
                : .systemBackground
        }
    }

    private var maxScrimAlpha: CGFloat {
        let isDark = (overlayView?.traitCollection.userInterfaceStyle ?? .dark) == .dark
        return isDark ? 0.44 : 0.24
    }

    private func updateThemeColors() {
        let isDark = (overlayView?.traitCollection.userInterfaceStyle ?? .dark) == .dark
        borderView?.layer.borderColor = (isDark ? UIColor.white.withAlphaComponent(0.10) : UIColor.black.withAlphaComponent(0.08)).cgColor
        if !isDragging {
            scrimView?.alpha = maxScrimAlpha * progress
        }
    }

    private func layoutDrawerGeometry() {
        guard let parentView = attachedOverlayParent ?? attachedHostView,
              let overlay = overlayView,
              let panel = panelView,
              let clip = clipView,
              let border = borderView else {
            return
        }
        let bounds = parentView.bounds
        guard bounds.width > 0, bounds.height > 0 else { return }
        let width = min(drawerWidth, max(240, floor(bounds.width * 0.84)))
        if overlay.frame != bounds {
            overlay.frame = bounds
        }
        let savedTransform = panel.transform
        panel.transform = .identity
        let panelFrame = CGRect(x: 0, y: 0, width: width, height: bounds.height)
        panel.frame = panelFrame
        clip.frame = panel.bounds
        border.frame = panel.bounds
        panel.layer.shadowPath = UIBezierPath(
            roundedRect: panel.bounds,
            byRoundingCorners: [.topRight, .bottomRight],
            cornerRadii: CGSize(width: 24, height: 24)
        ).cgPath
        panel.transform = savedTransform
        if !isDragging && animator == nil {
            applyVisualProgress(isPresented ? 1.0 : 0.0)
        }
    }

    private func applySnapshotToUI() {
        headerTitleLabel?.text = snapshot.headerTitle
        headerCountLabel?.text = "\(snapshot.rows.count)"
        closeButton?.accessibilityLabel = snapshot.closeAccessibilityLabel

        if let toggleBtn = toggleAllButton {
            let showToggle = snapshot.rows.count > 1 && snapshot.isGroupedByWorkspace
            toggleBtn.isHidden = !showToggle
            if showToggle {
                var cfg = toggleBtn.configuration ?? .plain()
                let title = snapshot.allCollapsed ? snapshot.expandAllTitle : snapshot.collapseAllTitle
                cfg.attributedTitle = AttributedString(
                    title,
                    attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 11.5, weight: .medium)])
                )
                let sym = UIImage.SymbolConfiguration(pointSize: 9.5, weight: .bold)
                cfg.image = UIImage(systemName: snapshot.allCollapsed ? "chevron.down.2" : "chevron.up.2", withConfiguration: sym)
                toggleBtn.configuration = cfg
            }
        }
        tableView?.reloadData()
    }

    private func setOverlayVisible(_ visible: Bool) {
        guard let overlay = overlayView else { return }
        if visible {
            ensureOverlayMountedOnPreferredParent()
            overlay.superview?.bringSubviewToFront(overlay)
            overlay.isHidden = false
            overlay.isUserInteractionEnabled = true
            overlay.accessibilityViewIsModal = true
        } else {
            overlay.isHidden = true
            overlay.isUserInteractionEnabled = false
            overlay.accessibilityViewIsModal = false
        }
    }

    private func applyVisualProgress(_ raw: CGFloat) {
        let clamped = min(1.0, max(0.0, raw))
        progress = clamped
        let width = max(panelView?.bounds.width ?? drawerWidth, 1)
        panelView?.transform = CGAffineTransform(translationX: -width * (1.0 - clamped), y: 0)
        scrimView?.alpha = maxScrimAlpha * clamped
    }

    func open(animated: Bool = true) {
        guard let hostView = attachedHostView else { return }
        animator?.stopAnimation(true)
        animator = nil
        isDragging = false
        isPresented = true
        layoutDrawerGeometry()
        setOverlayVisible(true)
        if animated {
            applyVisualProgress(progress)
            animate(toOpen: true, velocityX: 0)
        } else {
            applyVisualProgress(1.0)
        }
        _ = hostView
    }

    func close(animated: Bool = true) {
        animator?.stopAnimation(true)
        animator = nil
        isDragging = false
        isPresented = false
        guard overlayView?.isHidden == false else {
            progress = 0
            return
        }
        if animated {
            animate(toOpen: false, velocityX: 0)
        } else {
            applyVisualProgress(0.0)
            setOverlayVisible(false)
        }
    }

    private func animate(toOpen: Bool, velocityX: CGFloat) {
        animator?.stopAnimation(true)
        animator = nil
        isPresented = toOpen
        let width = max(panelView?.bounds.width ?? drawerWidth, 1)
        let targetProgress: CGFloat = toOpen ? 1.0 : 0.0
        let remainingPx = abs(targetProgress - progress) * width

        var normalizedVel: CGFloat = 0
        if remainingPx > 4 {
            let signedTowardTarget = toOpen ? velocityX : -velocityX
            normalizedVel = min(14.0, max(0.0, signedTowardTarget / remainingPx))
        }

        let timing: UITimingCurveProvider
        if normalizedVel > 0.1 {
            timing = UISpringTimingParameters(
                dampingRatio: 0.92,
                initialVelocity: CGVector(dx: normalizedVel, dy: 0)
            )
        } else {
            timing = UISpringTimingParameters(dampingRatio: 0.94, initialVelocity: .zero)
        }

        let anim = UIViewPropertyAnimator(duration: 0.25, timingParameters: timing)
        anim.isInterruptible = true
        anim.addAnimations { [weak self] in
            self?.applyVisualProgress(targetProgress)
        }
        anim.addCompletion { [weak self] position in
            guard let self else { return }
            if self.animator === anim {
                self.animator = nil
            }
            if position == .end && !self.isPresented && !self.isDragging {
                self.applyVisualProgress(0.0)
                self.setOverlayVisible(false)
            }
        }
        animator = anim
        anim.startAnimation()
    }

    // MARK: - Actions

    @objc private func handleScrimTap() {
        close(animated: true)
    }

    @objc private func handleCloseTap() {
        close(animated: true)
    }

    @objc private func handleToggleAllTap() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        onToggleAllCollapse()
    }

    @objc private func handleEdgePan(_ recognizer: LeftEdgeDrawerPanRecognizer) {
        guard let hostView = attachedHostView, let window = hostView.window else { return }
        let dx = max(0, recognizer.translationInWindow(in: window).x)
        let vx = recognizer.velocityInWindow(in: window).x
        let width = max(panelView?.bounds.width ?? drawerWidth, 1)

        switch recognizer.state {
        case .began:
            animator?.stopAnimation(true)
            animator = nil
            isDragging = true
            layoutDrawerGeometry()
            setOverlayVisible(true)
            applyVisualProgress(dx / width)
        case .changed:
            applyVisualProgress(dx / width)
        case .ended:
            isDragging = false
            let shouldOpen = dx > width * 0.20 || vx > 300
            if shouldOpen {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            }
            animate(toOpen: shouldOpen, velocityX: vx)
        case .cancelled, .failed:
            isDragging = false
            animate(toOpen: false, velocityX: 0)
        default:
            break
        }
    }

    @objc private func handleClosePan(_ recognizer: UIPanGestureRecognizer) {
        guard let overlay = overlayView else { return }
        let width = max(panelView?.bounds.width ?? drawerWidth, 1)
        let tx = recognizer.translation(in: overlay).x
        let vx = recognizer.velocity(in: overlay).x

        switch recognizer.state {
        case .began:
            animator?.stopAnimation(true)
            animator = nil
            isDragging = true
            closeDragStartProgress = progress
        case .changed:
            let nextP = closeDragStartProgress + (tx / width)
            applyVisualProgress(nextP)
        case .ended:
            isDragging = false
            let shouldClose = progress < 0.78 || vx < -300
            animate(toOpen: !shouldClose, velocityX: vx)
        case .cancelled, .failed:
            isDragging = false
            animate(toOpen: true, velocityX: 0)
        default:
            break
        }
    }

    // MARK: - UIGestureRecognizerDelegate

    func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        if gestureRecognizer === edgeRecognizer {
            return !isPresented && canOpenDrawer()
        }
        if gestureRecognizer === closePanRecognizer, let pan = gestureRecognizer as? UIPanGestureRecognizer, let overlay = overlayView {
            guard isPresented else { return false }
            let vel = pan.velocity(in: overlay)
            return vel.x < -10 && abs(vel.x) > abs(vel.y) * 1.15
        }
        return true
    }

    func gestureRecognizer(
        _ gestureRecognizer: UIGestureRecognizer,
        shouldReceive touch: UITouch
    ) -> Bool {
        guard gestureRecognizer === edgeRecognizer else { return true }
        guard !isPresented, canOpenDrawer(), let hostView = attachedHostView else {
            return false
        }
        let loc = touch.location(in: hostView)
        guard loc.y >= hostView.safeAreaInsets.top,
              loc.x >= -8.0,
              loc.x <= 28.0 else {
            return false
        }
        return true
    }

    func gestureRecognizer(
        _ gestureRecognizer: UIGestureRecognizer,
        shouldBeRequiredToFailBy otherGestureRecognizer: UIGestureRecognizer
    ) -> Bool {
        guard gestureRecognizer === edgeRecognizer,
              let hostView = attachedHostView,
              let otherView = otherGestureRecognizer.view else {
            return false
        }
        // CRITICAL: Only gate UIPanGestureRecognizer subclasses (List scroll / swipe-pin).
        // NEVER block UILongPressGestureRecognizer, _UIContextMenuGestureRecognizer, or _UIDragLiftGestureRecognizer!
        guard otherGestureRecognizer is UIPanGestureRecognizer else {
            return false
        }
        if otherView === hostView || otherView.isDescendant(of: hostView) {
            return true
        }
        return false
    }

    func gestureRecognizer(
        _ gestureRecognizer: UIGestureRecognizer,
        shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
    ) -> Bool {
        guard gestureRecognizer === edgeRecognizer else { return false }
        if otherGestureRecognizer is UIScreenEdgePanGestureRecognizer {
            return true
        }
        if let otherView = otherGestureRecognizer.view,
           let hostView = attachedHostView,
           hostView.isDescendant(of: otherView),
           otherView !== hostView {
            return true
        }
        return false
    }

    // MARK: - UITableViewDataSource / Delegate

    func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int {
        snapshot.rows.count
    }

    func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
        let cell = tableView.dequeueReusableCell(withIdentifier: WorkspaceDrawerTableCell.reuseID, for: indexPath) as! WorkspaceDrawerTableCell
        let row = snapshot.rows[indexPath.row]
        cell.configure(with: row) { [weak self] in
            self?.close(animated: true)
            self?.onStartNewConversationID(row.id)
        }
        return cell
    }

    func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
        tableView.deselectRow(at: indexPath, animated: false)
        guard indexPath.row < snapshot.rows.count else { return }
        let row = snapshot.rows[indexPath.row]
        onJumpToFolderID(row.id)
    }
}

private final class DrawerOverlayContainerView: UIView {
    var onLayoutNeeded: (() -> Void)?
    var onTraitStyleChanged: (() -> Void)?

    override func layoutSubviews() {
        super.layoutSubviews()
        onLayoutNeeded?()
    }

    override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
        super.traitCollectionDidChange(previousTraitCollection)
        if previousTraitCollection?.userInterfaceStyle != traitCollection.userInterfaceStyle {
            onTraitStyleChanged?()
        }
    }
}

private final class WorkspaceDrawerTableCell: UITableViewCell {
    static let reuseID = "WorkspaceDrawerTableCell"

    private let cardView = UIView()
    private let iconBox = UIView()
    private let iconView = UIImageView()
    private let textStack = UIStackView()
    private let titleRow = UIStackView()
    private let pinIcon = UIImageView()
    private let titleLabel = UILabel()
    private let alarmIcon = UIImageView()
    private let subtitleLabel = UILabel()
    private let badgeContainer = UIView()
    private let badgeDot = UIView()
    private let badgeLabel = UILabel()
    private let countContainer = UIView()
    private let countLabel = UILabel()
    private let plusButton = UIButton(type: .system)

    private var onPlusTap: (() -> Void)?

    override init(style: UITableViewCell.CellStyle, reuseIdentifier: String?) {
        super.init(style: style, reuseIdentifier: reuseIdentifier)
        selectionStyle = .none
        backgroundColor = .clear
        contentView.backgroundColor = .clear

        cardView.translatesAutoresizingMaskIntoConstraints = false
        cardView.layer.cornerRadius = 14
        cardView.layer.cornerCurve = .continuous
        cardView.layer.borderWidth = 0.7
        contentView.addSubview(cardView)

        iconBox.translatesAutoresizingMaskIntoConstraints = false
        iconBox.layer.cornerRadius = 9
        iconBox.layer.cornerCurve = .continuous
        cardView.addSubview(iconBox)

        iconView.translatesAutoresizingMaskIntoConstraints = false
        iconView.contentMode = .scaleAspectFit
        iconBox.addSubview(iconView)

        pinIcon.translatesAutoresizingMaskIntoConstraints = false
        pinIcon.image = UIImage(systemName: "pin.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 9, weight: .bold))
        pinIcon.tintColor = .systemOrange
        pinIcon.setContentHuggingPriority(.required, for: .horizontal)
        pinIcon.setContentCompressionResistancePriority(.required, for: .horizontal)

        titleLabel.translatesAutoresizingMaskIntoConstraints = false
        titleLabel.textColor = .label
        titleLabel.lineBreakMode = .byTruncatingTail
        titleLabel.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        alarmIcon.translatesAutoresizingMaskIntoConstraints = false
        alarmIcon.image = UIImage(systemName: "alarm", withConfiguration: UIImage.SymbolConfiguration(pointSize: 10, weight: .semibold))
        alarmIcon.tintColor = .secondaryLabel
        alarmIcon.setContentHuggingPriority(.required, for: .horizontal)
        alarmIcon.setContentCompressionResistancePriority(.required, for: .horizontal)

        titleRow.axis = .horizontal
        titleRow.alignment = .center
        titleRow.spacing = 4
        titleRow.addArrangedSubview(pinIcon)
        titleRow.addArrangedSubview(titleLabel)
        titleRow.addArrangedSubview(alarmIcon)

        subtitleLabel.translatesAutoresizingMaskIntoConstraints = false
        subtitleLabel.font = .monospacedSystemFont(ofSize: 10.5, weight: .regular)
        subtitleLabel.textColor = .secondaryLabel
        subtitleLabel.lineBreakMode = .byTruncatingHead

        textStack.translatesAutoresizingMaskIntoConstraints = false
        textStack.axis = .vertical
        textStack.alignment = .leading
        textStack.spacing = 2
        textStack.addArrangedSubview(titleRow)
        textStack.addArrangedSubview(subtitleLabel)
        cardView.addSubview(textStack)

        badgeContainer.translatesAutoresizingMaskIntoConstraints = false
        badgeContainer.layer.cornerRadius = 9
        badgeContainer.layer.cornerCurve = .continuous
        badgeContainer.setContentHuggingPriority(.required, for: .horizontal)
        badgeContainer.setContentCompressionResistancePriority(.required, for: .horizontal)

        let badgeStack = UIStackView()
        badgeStack.translatesAutoresizingMaskIntoConstraints = false
        badgeStack.axis = .horizontal
        badgeStack.alignment = .center
        badgeStack.spacing = 3.5

        badgeDot.translatesAutoresizingMaskIntoConstraints = false
        badgeDot.layer.cornerRadius = 3
        NSLayoutConstraint.activate([
            badgeDot.widthAnchor.constraint(equalToConstant: 6),
            badgeDot.heightAnchor.constraint(equalToConstant: 6)
        ])

        badgeLabel.font = .monospacedDigitSystemFont(ofSize: 10, weight: .bold)
        badgeStack.addArrangedSubview(badgeDot)
        badgeStack.addArrangedSubview(badgeLabel)
        badgeContainer.addSubview(badgeStack)
        NSLayoutConstraint.activate([
            badgeStack.topAnchor.constraint(equalTo: badgeContainer.topAnchor, constant: 2.5),
            badgeStack.bottomAnchor.constraint(equalTo: badgeContainer.bottomAnchor, constant: -2.5),
            badgeStack.leadingAnchor.constraint(equalTo: badgeContainer.leadingAnchor, constant: 5.5),
            badgeStack.trailingAnchor.constraint(equalTo: badgeContainer.trailingAnchor, constant: -5.5)
        ])

        countContainer.translatesAutoresizingMaskIntoConstraints = false
        countContainer.backgroundColor = UIColor.label.withAlphaComponent(0.07)
        countContainer.layer.cornerRadius = 9
        countContainer.layer.cornerCurve = .continuous
        countContainer.setContentHuggingPriority(.required, for: .horizontal)
        countContainer.setContentCompressionResistancePriority(.required, for: .horizontal)

        countLabel.translatesAutoresizingMaskIntoConstraints = false
        countLabel.font = .monospacedDigitSystemFont(ofSize: 11, weight: .semibold)
        countLabel.textColor = .secondaryLabel
        countContainer.addSubview(countLabel)
        NSLayoutConstraint.activate([
            countLabel.topAnchor.constraint(equalTo: countContainer.topAnchor, constant: 2),
            countLabel.bottomAnchor.constraint(equalTo: countContainer.bottomAnchor, constant: -2),
            countLabel.leadingAnchor.constraint(equalTo: countContainer.leadingAnchor, constant: 6.5),
            countLabel.trailingAnchor.constraint(equalTo: countContainer.trailingAnchor, constant: -6.5)
        ])

        plusButton.translatesAutoresizingMaskIntoConstraints = false
        let plusSym = UIImage.SymbolConfiguration(pointSize: 11.5, weight: .bold)
        plusButton.setImage(UIImage(systemName: "plus", withConfiguration: plusSym), for: .normal)
        plusButton.tintColor = .secondaryLabel
        plusButton.backgroundColor = UIColor.label.withAlphaComponent(0.07)
        plusButton.layer.cornerRadius = 13.5
        plusButton.addTarget(self, action: #selector(handlePlusTap), for: .touchUpInside)

        let trailingStack = UIStackView(arrangedSubviews: [badgeContainer, countContainer, plusButton])
        trailingStack.translatesAutoresizingMaskIntoConstraints = false
        trailingStack.axis = .horizontal
        trailingStack.alignment = .center
        trailingStack.spacing = 6
        trailingStack.setContentHuggingPriority(.required, for: .horizontal)
        trailingStack.setContentCompressionResistancePriority(.required, for: .horizontal)
        cardView.addSubview(trailingStack)

        NSLayoutConstraint.activate([
            cardView.topAnchor.constraint(equalTo: contentView.topAnchor, constant: 3.5),
            cardView.bottomAnchor.constraint(equalTo: contentView.bottomAnchor, constant: -3.5),
            cardView.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: 12),
            cardView.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -12),

            iconBox.leadingAnchor.constraint(equalTo: cardView.leadingAnchor, constant: 10),
            iconBox.centerYAnchor.constraint(equalTo: cardView.centerYAnchor),
            iconBox.widthAnchor.constraint(equalToConstant: 30),
            iconBox.heightAnchor.constraint(equalToConstant: 30),

            iconView.centerXAnchor.constraint(equalTo: iconBox.centerXAnchor),
            iconView.centerYAnchor.constraint(equalTo: iconBox.centerYAnchor),
            iconView.widthAnchor.constraint(equalToConstant: 15),
            iconView.heightAnchor.constraint(equalToConstant: 15),

            textStack.leadingAnchor.constraint(equalTo: iconBox.trailingAnchor, constant: 10),
            textStack.centerYAnchor.constraint(equalTo: cardView.centerYAnchor),
            textStack.trailingAnchor.constraint(lessThanOrEqualTo: trailingStack.leadingAnchor, constant: -6),

            trailingStack.trailingAnchor.constraint(equalTo: cardView.trailingAnchor, constant: -9),
            trailingStack.centerYAnchor.constraint(equalTo: cardView.centerYAnchor),

            plusButton.widthAnchor.constraint(equalToConstant: 27),
            plusButton.heightAnchor.constraint(equalToConstant: 27)
        ])
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func setHighlighted(_ highlighted: Bool, animated: Bool) {
        super.setHighlighted(highlighted, animated: animated)
        cardView.alpha = highlighted ? 0.72 : 1.0
    }

    @objc private func handlePlusTap() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        onPlusTap?()
    }

    func configure(with row: WorkspaceDrawerRowItem, onPlusTap: @escaping () -> Void) {
        self.onPlusTap = onPlusTap
        let isDark = traitCollection.userInterfaceStyle == .dark
        let fillAlpha: CGFloat = row.isCollapsed ? (isDark ? 0.035 : 0.03) : (isDark ? 0.07 : 0.05)
        cardView.backgroundColor = UIColor.label.withAlphaComponent(fillAlpha)
        cardView.layer.borderColor = UIColor.label.withAlphaComponent(row.isCollapsed ? 0.04 : 0.08).cgColor

        iconBox.backgroundColor = row.isPinned
            ? UIColor.systemOrange.withAlphaComponent(0.15)
            : UIColor.label.withAlphaComponent(isDark ? 0.08 : 0.06)
        let symCfg = UIImage.SymbolConfiguration(pointSize: 12.5, weight: .semibold)
        iconView.image = UIImage(
            systemName: row.isPureChat ? "bubble.left.and.bubble.right.fill" : "folder.fill",
            withConfiguration: symCfg
        )
        iconView.tintColor = row.isPinned ? .systemOrange : .systemIndigo

        pinIcon.isHidden = !row.isPinned
        alarmIcon.isHidden = !row.isScheduledTask
        titleLabel.text = row.title
        titleLabel.font = row.isPureChat
            ? .systemFont(ofSize: 14, weight: .semibold)
            : .monospacedSystemFont(ofSize: 14, weight: .semibold)

        if let subtitle = row.subtitle, !subtitle.isEmpty {
            subtitleLabel.text = subtitle
            subtitleLabel.isHidden = false
        } else {
            subtitleLabel.isHidden = true
        }

        countLabel.text = "\(row.totalConversationCount)"
        plusButton.accessibilityLabel = String(localized: "在 \(row.title) 新建会话")

        switch row.badge {
        case .none:
            badgeContainer.isHidden = true
        case .action(let text):
            badgeContainer.isHidden = false
            badgeContainer.backgroundColor = UIColor.systemBlue.withAlphaComponent(0.15)
            badgeDot.isHidden = true
            badgeLabel.isHidden = false
            badgeLabel.text = text
            badgeLabel.textColor = .systemBlue
        case .error(let text):
            badgeContainer.isHidden = false
            badgeContainer.backgroundColor = UIColor.systemRed.withAlphaComponent(0.15)
            badgeDot.isHidden = true
            badgeLabel.isHidden = false
            badgeLabel.text = text
            badgeLabel.textColor = .systemRed
        case .working(let count):
            badgeContainer.isHidden = false
            badgeContainer.backgroundColor = count > 1 ? UIColor.systemGreen.withAlphaComponent(0.14) : .clear
            badgeDot.isHidden = false
            badgeDot.backgroundColor = .systemGreen
            badgeLabel.isHidden = count <= 1
            badgeLabel.text = "\(count)"
            badgeLabel.textColor = .systemGreen
        case .draft(let text):
            badgeContainer.isHidden = false
            badgeContainer.backgroundColor = UIColor.systemYellow.withAlphaComponent(0.15)
            badgeDot.isHidden = true
            badgeLabel.isHidden = false
            badgeLabel.text = text
            badgeLabel.textColor = .systemYellow
        case .unread(let count):
            badgeContainer.isHidden = false
            badgeContainer.backgroundColor = count > 1 ? UIColor.systemBlue.withAlphaComponent(0.12) : .clear
            badgeDot.isHidden = false
            badgeDot.backgroundColor = .systemBlue
            badgeLabel.isHidden = count <= 1
            badgeLabel.text = "\(count)"
            badgeLabel.textColor = .systemBlue
        }
    }
}

/// 专用于左侧边缘向右拉出工作区抽屉的轻量手势识别器：
/// - 严格限定左边缘 `<= 28pt` 触发，静止按住超过 180ms 自动 fail，绝不阻断长按/拖拽排序；
/// - 3pt 右滑即进入 `.began`，零延迟 120Hz 跟手。
final class LeftEdgeDrawerPanRecognizer: UIGestureRecognizer {
    private let edgeWidth: CGFloat = 28.0
    private let activationDx: CGFloat = 3.0

    private weak var trackedTouch: UITouch?
    private var startPointInWindow: CGPoint = .zero
    private var currentPointInWindow: CGPoint = .zero
    private var samples: [(x: CGFloat, t: TimeInterval)] = []
    private var velocityX: CGFloat = 0
    private var holdFailWorkItem: DispatchWorkItem?

    func translationInWindow(in window: UIWindow) -> CGPoint {
        CGPoint(
            x: currentPointInWindow.x - startPointInWindow.x,
            y: currentPointInWindow.y - startPointInWindow.y
        )
    }

    func velocityInWindow(in window: UIWindow) -> CGPoint {
        CGPoint(x: velocityX, y: 0)
    }

    private func cancelHoldFailTimer() {
        holdFailWorkItem?.cancel()
        holdFailWorkItem = nil
    }

    override func reset() {
        super.reset()
        cancelHoldFailTimer()
        trackedTouch = nil
        startPointInWindow = .zero
        currentPointInWindow = .zero
        samples.removeAll(keepingCapacity: true)
        velocityX = 0
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesBegan(touches, with: event)
        guard trackedTouch == nil,
              let touch = touches.first,
              let hostView = view,
              let window = hostView.window else {
            if trackedTouch != nil {
                for extra in touches where extra !== trackedTouch {
                    ignore(extra, for: event)
                }
            } else {
                state = .failed
            }
            return
        }

        let localX = touch.location(in: hostView).x
        guard localX <= edgeWidth else {
            state = .failed
            return
        }

        trackedTouch = touch
        let pt = touch.location(in: window)
        startPointInWindow = pt
        currentPointInWindow = pt
        samples.removeAll(keepingCapacity: true)
        samples.append((pt.x, touch.timestamp))
        velocityX = 0

        cancelHoldFailTimer()
        let work = DispatchWorkItem { [weak self] in
            guard let self, self.state == .possible else { return }
            let dx = self.currentPointInWindow.x - self.startPointInWindow.x
            let dy = self.currentPointInWindow.y - self.startPointInWindow.y
            if hypot(dx, dy) < 4.0 {
                self.state = .failed
            }
        }
        holdFailWorkItem = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.18, execute: work)
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesMoved(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch), let window = view?.window else { return }

        let pt = touch.location(in: window)
        let now = touch.timestamp
        samples.append((pt.x, now))
        while samples.count > 2, let oldest = samples.first, (now - oldest.t) > 0.06 {
            samples.removeFirst()
        }
        if let first = samples.first, (now - first.t) > 0.002 {
            velocityX = (pt.x - first.x) / CGFloat(now - first.t)
        }
        currentPointInWindow = pt

        let dx = pt.x - startPointInWindow.x
        let dy = pt.y - startPointInWindow.y

        if state == .possible {
            if dx < -5 || (abs(dy) > 10 && abs(dy) > abs(dx) * 1.1) {
                cancelHoldFailTimer()
                state = .failed
                return
            }
            if dx >= activationDx && abs(dx) >= abs(dy) * 1.05 {
                cancelHoldFailTimer()
                state = .began
            }
        } else if state == .began || state == .changed {
            state = .changed
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesEnded(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch) else { return }
        cancelHoldFailTimer()
        if state == .began || state == .changed {
            state = .ended
        } else {
            state = .failed
        }
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesCancelled(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch) else { return }
        cancelHoldFailTimer()
        if state == .began || state == .changed {
            state = .cancelled
        } else {
            state = .failed
        }
    }
}
