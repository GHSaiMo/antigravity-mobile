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
    static let dragTypes: [UTType] = [.utf8PlainText]

    static func makeInProcessProvider(id: String) -> NSItemProvider {
        let provider = NSItemProvider()
        let payload = Data(id.utf8)
        provider.registerDataRepresentation(for: .utf8PlainText, visibility: .ownProcess) { completion in
            completion(payload, nil)
            return nil
        }
        return provider
    }
}

/// 非响应式的行高存储盒：供拖拽命中半区判断读取，避免 `.onGeometryChange` 写 `@State` 在列表滚动复用时触发每个卡片二次重绘。
private final class DropTargetHeightBox {
    var value: CGFloat = 0
}

/// 原生会话卡片拖拽排序容器：
/// 结合系统原生 `.contextMenu`（原汁原味的 iOS Liquid Glass 弹窗与系统级舒适触感震动）与 `.onDrag` / `.onDrop`
/// （UIKit 原生协调 `UIContextMenuInteraction` 与 `UIDragInteraction`：慢滑零误触，震动后可拖，菜单弹出后不松手依然可直接拖走排序）。
struct ConversationOrderDrop<Card: View>: View {
    let item: ConversationItem
    let canReorder: Bool
    let dragState: ConversationOrderDragState
    let card: Card
    let onDropConversation: (ConversationOrderDragSource, Bool) -> Bool
    let onMove: (Bool) -> Void

    @State private var rowHeightBox = DropTargetHeightBox()
    @State private var dropAfter: Bool? = nil

    var body: some View {
        if canReorder {
            reorderableBody
        } else {
            card
        }
    }

    private var reorderableBody: some View {
        card
            .contentShape(.dragPreview, RoundedRectangle(cornerRadius: 14, style: .continuous))
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.height.rounded()
            } action: { newHeight in
                if abs(rowHeightBox.value - newHeight) > 0.5 {
                    rowHeightBox.value = newHeight
                }
            }
            .overlay(alignment: dropAfter == true ? .bottom : .top) {
                if let after = dropAfter {
                    HStack(spacing: 0) {
                        Circle()
                            .fill(Color.indigo)
                            .frame(width: 7, height: 7)
                        Rectangle()
                            .fill(Color.indigo)
                            .frame(height: 2.5)
                            .clipShape(Capsule())
                    }
                    .offset(y: after ? 5 : -5)
                    .allowsHitTesting(false)
                    .transition(.opacity)
                }
            }
            .onDrag {
                dragState.activeSubject = .conversation(
                    ConversationOrderDragSource(
                        id: item.id,
                        folderID: item.manualFolderID,
                        isPinned: item.isPinned,
                        epoch: GatewayRuntimeState.shared.epoch
                    )
                )
                return MultigravityReorderUTType.makeInProcessProvider(id: item.id)
            }
            .onDrop(
                of: MultigravityReorderUTType.dragTypes,
                delegate: ReorderRowDropDelegate(
                    isAllowed: {
                        guard let source = dragState.activeConversationSource,
                              source.id != item.id,
                              source.epoch == GatewayRuntimeState.shared.epoch else {
                            return false
                        }
                        guard source.isPinned == item.isPinned else { return false }
                        return source.isPinned ? true : (source.folderID == item.manualFolderID)
                    },
                    onUpdateLocation: { location in
                        let next = location.map { $0.y >= max(rowHeightBox.value, 1) * 0.5 }
                        if dropAfter != next {
                            if next != nil {
                                UISelectionFeedbackGenerator().selectionChanged()
                            }
                            dropAfter = next
                        }
                    },
                    onPerform: { point in
                        let after = point.y >= max(rowHeightBox.value, 1) * 0.5
                        dropAfter = nil
                        guard let source = dragState.activeConversationSource else { return false }
                        dragState.reset()
                        return onDropConversation(source, after)
                    }
                )
            )
            .accessibilityActions {
                Button(String(localized: "上移")) { onMove(false) }
                Button(String(localized: "下移")) { onMove(true) }
            }
    }
}

/// 原生工作区文件夹标题拖拽排序容器：
/// 同样采用系统原生 `.contextMenu` + `.onDrag` / `.onDrop`，保留原汁原味的系统触觉反馈与毛玻璃菜单，支持弹出菜单后继续拖动排序。
struct WorkspaceFolderOrderDrop<Header: View>: View {
    let source: FolderOrderDragSource?
    let isHighlighted: Bool
    let dragState: ConversationOrderDragState
    let header: Header
    let onDropFolder: (FolderOrderDragSource, Bool) -> Bool

    @State private var headerHeightBox = DropTargetHeightBox()
    @State private var dropAfter: Bool? = nil

    var body: some View {
        let styledHeader = header
            .overlay {
                if isHighlighted {
                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                        .stroke(Color.indigo.opacity(0.75), lineWidth: 1.6)
                        .allowsHitTesting(false)
                }
            }
            .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 11, style: .continuous))
            .contentShape(.dragPreview, RoundedRectangle(cornerRadius: 11, style: .continuous))

        if let folderSource = source {
            styledHeader
                .onGeometryChange(for: CGFloat.self) { proxy in
                    proxy.size.height.rounded()
                } action: { newHeight in
                    if abs(headerHeightBox.value - newHeight) > 0.5 {
                        headerHeightBox.value = newHeight
                    }
                }
                .overlay(alignment: dropAfter == true ? .bottom : .top) {
                    if let after = dropAfter {
                        HStack(spacing: 0) {
                            RoundedRectangle(cornerRadius: 2)
                                .fill(Color.indigo)
                                .frame(width: 8, height: 8)
                            Rectangle()
                                .fill(Color.indigo)
                                .frame(height: 2.8)
                                .clipShape(Capsule())
                        }
                        .offset(y: after ? 5 : -5)
                        .allowsHitTesting(false)
                        .transition(.opacity)
                    }
                }
                .onDrag {
                    dragState.activeSubject = .folder(folderSource)
                    return MultigravityReorderUTType.makeInProcessProvider(id: folderSource.id)
                }
                .onDrop(
                    of: MultigravityReorderUTType.dragTypes,
                    delegate: ReorderRowDropDelegate(
                        isAllowed: {
                            guard let dragged = dragState.activeFolderSource,
                                  dragged.id != folderSource.id,
                                  dragged.epoch == GatewayRuntimeState.shared.epoch else {
                                return false
                            }
                            return dragged.isPinned == folderSource.isPinned
                        },
                        onUpdateLocation: { location in
                            let next = location.map { $0.y >= max(headerHeightBox.value, 1) * 0.5 }
                            if dropAfter != next {
                                if next != nil {
                                    UISelectionFeedbackGenerator().selectionChanged()
                                }
                                dropAfter = next
                            }
                        },
                        onPerform: { point in
                            let after = point.y >= max(headerHeightBox.value, 1) * 0.5
                            dropAfter = nil
                            guard let dragged = dragState.activeFolderSource else { return false }
                            dragState.reset()
                            return onDropFolder(dragged, after)
                        }
                    )
                )
        } else {
            styledHeader
        }
    }
}

private struct ReorderRowDropDelegate: DropDelegate {
    let isAllowed: () -> Bool
    let onUpdateLocation: (CGPoint?) -> Void
    let onPerform: (CGPoint) -> Bool

    func validateDrop(info: DropInfo) -> Bool {
        isAllowed()
    }

    func dropEntered(info: DropInfo) {
        guard isAllowed() else {
            onUpdateLocation(nil)
            return
        }
        onUpdateLocation(info.location)
    }

    func dropExited(info: DropInfo) {
        onUpdateLocation(nil)
    }

    func dropUpdated(info: DropInfo) -> DropProposal? {
        guard isAllowed() else {
            onUpdateLocation(nil)
            return DropProposal(operation: .forbidden)
        }
        onUpdateLocation(info.location)
        return DropProposal(operation: .move)
    }

    func performDrop(info: DropInfo) -> Bool {
        guard isAllowed() else {
            onUpdateLocation(nil)
            return false
        }
        return onPerform(info.location)
    }
}

/// 独立于 ConversationListView.body 的抽屉动画控制器：
/// - 拖动进度 `progress` 与开关状态完全被隔离在子视图观察，拖动与收起时 `List` 主体零重绘；
/// - 收起时保持 `isMounted = true` 直至弹簧动画完全落到 `progress == 0` 后再卸载，彻底消除收起卡帧与硬切闪烁。
@Observable
@MainActor
final class WorkspaceDrawerController {
    var isPresented: Bool = false
    var isDragging: Bool = false
    var isMounted: Bool = false
    var progress: CGFloat = 0

    @ObservationIgnored private var unmountTask: Task<Void, Never>?

    func open(animated: Bool = true) {
        unmountTask?.cancel()
        unmountTask = nil
        isDragging = false
        if !isMounted {
            progress = 0
            isMounted = true
            isPresented = true
            if animated {
                DispatchQueue.main.async { [weak self] in
                    guard let self, self.isPresented else { return }
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.90)) {
                        self.progress = 1.0
                    }
                }
            } else {
                progress = 1.0
            }
        } else {
            isPresented = true
            if animated {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.90)) {
                    progress = 1.0
                }
            } else {
                progress = 1.0
            }
        }
    }

    func updateDrag(progress raw: CGFloat) {
        unmountTask?.cancel()
        unmountTask = nil
        let clamped = min(1.0, max(0.0, raw))
        if !isMounted {
            isMounted = true
        }
        if !isDragging {
            isDragging = true
        }
        if abs(progress - clamped) > 0.001 {
            progress = clamped
        }
    }

    func endDrag(shouldOpen: Bool) {
        isDragging = false
        if shouldOpen {
            unmountTask?.cancel()
            unmountTask = nil
            isPresented = true
            withAnimation(.spring(response: 0.28, dampingFraction: 0.90)) {
                progress = 1.0
            }
        } else {
            close(animated: true)
        }
    }

    func close(animated: Bool = true) {
        unmountTask?.cancel()
        unmountTask = nil
        isPresented = false
        isDragging = false
        guard isMounted else {
            progress = 0
            return
        }
        if animated {
            withAnimation(.spring(response: 0.26, dampingFraction: 0.94)) {
                progress = 0.0
            }
            unmountTask = Task { @MainActor [weak self] in
                try? await Task.sleep(nanoseconds: 340_000_000)
                guard !Task.isCancelled, let self else { return }
                if !self.isPresented && !self.isDragging && self.progress <= 0.001 {
                    self.isMounted = false
                }
            }
        } else {
            progress = 0
            isMounted = false
        }
    }
}

/// 首页左侧屏幕边缘向右滑动呼出工作区抽屉的手势安装器：
/// - 向上攀爬响应链定位宿主 `UIViewController.view` 并直接挂载手势（彻底解决 SwiftUI `.background` 兄弟节点找不到 `List` 内部 `UIScrollView` 的问题）；
/// - 严格限定从屏幕左侧边缘（<= 36pt）发起右滑才接管为「拉出左侧工作区抽屉」；
/// - 从卡片内部（非边缘 > 36pt）发起右滑在 `shouldReceive` 阶段即刻（0ms）返回 `false`，完全保留原有的卡片右滑「置顶」体验。
struct LeftEdgeWorkspaceDrawerGestureInstaller: UIViewRepresentable {
    let canOpenDrawer: () -> Bool
    let onSwipeChanged: (CGFloat) -> Void
    let onSwipeEnded: (CGFloat, CGFloat) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            canOpenDrawer: canOpenDrawer,
            onSwipeChanged: onSwipeChanged,
            onSwipeEnded: onSwipeEnded
        )
    }

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.onHierarchyReady = { [weak coordinator = context.coordinator] probe in
            coordinator?.attachIfNeeded(from: probe)
        }
        return view
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        let coordinator = context.coordinator
        coordinator.canOpenDrawer = canOpenDrawer
        coordinator.onSwipeChanged = onSwipeChanged
        coordinator.onSwipeEnded = onSwipeEnded
        coordinator.attachIfNeeded(from: uiView)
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

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            if superview != nil {
                onHierarchyReady?(self)
            }
        }
    }

    @MainActor
    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var canOpenDrawer: () -> Bool
        var onSwipeChanged: (CGFloat) -> Void
        var onSwipeEnded: (CGFloat, CGFloat) -> Void

        private weak var attachedHostView: UIView?
        private var edgeRecognizer: LeftEdgeDrawerPanRecognizer?

        init(
            canOpenDrawer: @escaping () -> Bool,
            onSwipeChanged: @escaping (CGFloat) -> Void,
            onSwipeEnded: @escaping (CGFloat, CGFloat) -> Void
        ) {
            self.canOpenDrawer = canOpenDrawer
            self.onSwipeChanged = onSwipeChanged
            self.onSwipeEnded = onSwipeEnded
        }

        func detach() {
            if let recognizer = edgeRecognizer, let host = attachedHostView {
                host.removeGestureRecognizer(recognizer)
            }
            edgeRecognizer = nil
            attachedHostView = nil
        }

        func attachIfNeeded(from probe: UIView) {
            guard let hostView = Self.resolveHostContainerView(from: probe) else {
                return
            }
            guard attachedHostView !== hostView else { return }

            detach()

            let recognizer = LeftEdgeDrawerPanRecognizer(
                target: self,
                action: #selector(handleEdgePan(_:))
            )
            recognizer.delegate = self
            recognizer.cancelsTouchesInView = true
            recognizer.delaysTouchesBegan = false
            recognizer.delaysTouchesEnded = false
            hostView.addGestureRecognizer(recognizer)

            attachedHostView = hostView
            edgeRecognizer = recognizer
        }

        /// 向上查找当前页面直属 UINavigationController 的根 UIHostingController.view
        private static func resolveHostContainerView(from start: UIView) -> UIView? {
            var responder: UIResponder? = start
            var fallbackVCView: UIView?
            while let current = responder {
                if let vc = current as? UIViewController,
                   !(vc is UINavigationController),
                   !(vc is UISplitViewController),
                   !(vc is UITabBarController) {
                    if vc.parent is UINavigationController {
                        return vc.view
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

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            canOpenDrawer()
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldReceive touch: UITouch
        ) -> Bool {
            guard canOpenDrawer(), let hostView = attachedHostView else {
                return false
            }
            // Do not hijack touches targeting the floating quick-new-chat button when docked on the leading edge.
            var hitView = touch.view
            while let current = hitView {
                if current is ChipLongPressSlideGestureOverlay.ChipGestureHostView {
                    return false
                }
                if current === hostView { break }
                hitView = current.superview
            }
            let loc = touch.location(in: hostView)
            let isRTL = hostView.effectiveUserInterfaceLayoutDirection == .rightToLeft
            let leadingX = isRTL ? (hostView.bounds.width - loc.x) : loc.x
            // 避开顶部导航栏区域，且仅在领先边缘 36pt 内（兼顾带手机壳拇指边缘滑入）响应抽屉手势；
            // 卡片内部（> 36pt）按下直接返回 false，0ms 放行卡片滑动操作与列表滚动。
            guard loc.y >= hostView.safeAreaInsets.top,
                  leadingX >= -8.0,
                  leadingX <= 36.0 else {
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
            // 当确实从左边缘 <= 36pt 按下时，优先于 List 的右滑置顶 (_UISwipeActionPanGestureRecognizer) 与滚动手势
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
            // 在首页根控制器下，系统导航栏的空置边缘返回手势不应阻塞左侧工作区抽屉手势
            if let otherView = otherGestureRecognizer.view,
               let hostView = attachedHostView,
               hostView.isDescendant(of: otherView),
               otherView !== hostView {
                return true
            }
            return false
        }

        @objc private func handleEdgePan(_ recognizer: LeftEdgeDrawerPanRecognizer) {
            guard let hostView = attachedHostView, let window = hostView.window else { return }
            let isRTL = hostView.effectiveUserInterfaceLayoutDirection == .rightToLeft
            let rawDx = recognizer.translationInWindow(in: window).x
            let rawVx = recognizer.velocityInWindow(in: window).x
            let dx = max(0, isRTL ? -rawDx : rawDx)
            let vx = isRTL ? -rawVx : rawVx

            switch recognizer.state {
            case .began, .changed:
                onSwipeChanged(dx)
            case .ended:
                onSwipeEnded(dx, vx)
            case .cancelled, .failed:
                onSwipeEnded(0, 0)
            default:
                break
            }
        }
    }
}

/// 专用于左侧边缘向右拉出工作区抽屉的轻量手势识别器
final class LeftEdgeDrawerPanRecognizer: UIGestureRecognizer {
    private let edgeWidth: CGFloat = 36.0
    private let activationDx: CGFloat = 5.0

    private weak var trackedTouch: UITouch?
    private var startPointInWindow: CGPoint = .zero
    private var currentPointInWindow: CGPoint = .zero
    private var prevPointInWindow: CGPoint = .zero
    private var prevTimestamp: TimeInterval = 0
    private var velocityX: CGFloat = 0

    func translationInWindow(in window: UIWindow) -> CGPoint {
        CGPoint(
            x: currentPointInWindow.x - startPointInWindow.x,
            y: currentPointInWindow.y - startPointInWindow.y
        )
    }

    func velocityInWindow(in window: UIWindow) -> CGPoint {
        CGPoint(x: velocityX, y: 0)
    }

    override func reset() {
        super.reset()
        trackedTouch = nil
        startPointInWindow = .zero
        currentPointInWindow = .zero
        prevPointInWindow = .zero
        prevTimestamp = 0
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
        let isRTL = hostView.effectiveUserInterfaceLayoutDirection == .rightToLeft
        let leadingX = isRTL ? (hostView.bounds.width - localX) : localX
        guard leadingX <= edgeWidth else {
            state = .failed
            return
        }

        trackedTouch = touch
        let pt = touch.location(in: window)
        startPointInWindow = pt
        currentPointInWindow = pt
        prevPointInWindow = pt
        prevTimestamp = touch.timestamp
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesMoved(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch), let window = view?.window else { return }

        let pt = touch.location(in: window)
        let dt = touch.timestamp - prevTimestamp
        if dt > 0.001 {
            let instantVx = (pt.x - prevPointInWindow.x) / CGFloat(dt)
            velocityX = velocityX == 0 ? instantVx : (velocityX * 0.35 + instantVx * 0.65)
        }
        prevPointInWindow = pt
        prevTimestamp = touch.timestamp
        currentPointInWindow = pt

        let isRTL = (view?.effectiveUserInterfaceLayoutDirection == .rightToLeft)
        let rawDx = pt.x - startPointInWindow.x
        let dx = isRTL ? -rawDx : rawDx
        let dy = pt.y - startPointInWindow.y

        if state == .possible {
            // 若在领先边缘其实是上下滑列表，或向边缘外滑，立即失败放行
            if dx < -6 || (abs(dy) > 12 && abs(dy) > abs(dx)) {
                state = .failed
                return
            }
            if dx >= activationDx && abs(dx) >= abs(dy) * 1.15 {
                state = .began
            }
        } else if state == .began || state == .changed {
            state = .changed
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesEnded(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch) else { return }
        if state == .began || state == .changed {
            state = .ended
        } else {
            state = .failed
        }
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesCancelled(touches, with: event)
        guard let touch = trackedTouch, touches.contains(touch) else { return }
        if state == .began || state == .changed {
            state = .cancelled
        } else {
            state = .failed
        }
    }
}
