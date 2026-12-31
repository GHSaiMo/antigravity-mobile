import AVFoundation
import Observation
import QuartzCore
import SwiftUI


/// Animatable top-anchored vertical reveal layout: expands strictly downward and collapses strictly upward
/// while keeping its top edge welded to the header above with zero vertical centering drift.
struct VerticalRevealLayout: Layout, Animatable {
    var progress: CGFloat

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else {
            return CGSize(width: proposal.width ?? 0, height: 0)
        }
        let childSize = child.sizeThatFits(ProposedViewSize(width: proposal.width, height: nil))
        let clamped = max(0, min(1, progress))
        return CGSize(width: proposal.width ?? childSize.width, height: childSize.height * clamped)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: CGPoint(x: bounds.minX, y: bounds.minY),
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: nil)
        )
    }
}

/// Draws only the left, bottom (with smooth rounded corners), and right borders of the recessed branch drawer tray.
struct DrawerTraySideBottomBorder: Shape {
    var bottomRadius: CGFloat = 12
    var inset: CGFloat = 0.375

    func path(in rect: CGRect) -> Path {
        let minX = rect.minX + inset
        let maxX = rect.maxX - inset
        let maxY = rect.maxY - inset
        let r = min(bottomRadius, (maxX - minX) / 2, maxY - rect.minY)
        var path = Path()
        path.move(to: CGPoint(x: minX, y: rect.minY))
        path.addLine(to: CGPoint(x: minX, y: maxY - r))
        path.addQuadCurve(
            to: CGPoint(x: minX + r, y: maxY),
            control: CGPoint(x: minX, y: maxY)
        )
        path.addLine(to: CGPoint(x: maxX - r, y: maxY))
        path.addQuadCurve(
            to: CGPoint(x: maxX, y: maxY - r),
            control: CGPoint(x: maxX, y: maxY)
        )
        path.addLine(to: CGPoint(x: maxX, y: rect.minY))
        return path
    }
}

/// Continuous unbroken internal tree connector drawn in the same coordinate space as each embedded child slot.
struct BranchInternalTreeConnector: Shape {
    let continuesBelow: Bool
    let bottomPadding: CGFloat
    var spineX: CGFloat = 16
    var endX: CGFloat = 27
    var cornerRadius: CGFloat = 6

    func path(in rect: CGRect) -> Path {
        let cardHeight = max(rect.height - bottomPadding, 1)
        let midY = cardHeight / 2
        let r = min(cornerRadius, max(midY - 1, 0), max(endX - spineX, 0))
        var path = Path()

        // Unbroken vertical spine + smooth rounded elbow (no overlapping vertical double-stroke)
        if continuesBelow {
            path.move(to: CGPoint(x: spineX, y: -0.5))
            path.addLine(to: CGPoint(x: spineX, y: rect.height + 0.5))

            path.move(to: CGPoint(x: spineX, y: max(0, midY - r)))
            path.addQuadCurve(
                to: CGPoint(x: spineX + r, y: midY),
                control: CGPoint(x: spineX, y: midY)
            )
            path.addLine(to: CGPoint(x: endX, y: midY))
        } else {
            path.move(to: CGPoint(x: spineX, y: -0.5))
            path.addLine(to: CGPoint(x: spineX, y: max(0, midY - r)))
            path.addQuadCurve(
                to: CGPoint(x: spineX + r, y: midY),
                control: CGPoint(x: spineX, y: midY)
            )
            path.addLine(to: CGPoint(x: endX, y: midY))
        }
        return path
    }
}

/// Direction-gated UIKit pan recognizer for embedded swipe cards inside SwiftUI List so vertical scrolling stays 100% native.
@available(iOS 18.0, *)
struct HorizontalSwipePanGesture: UIGestureRecognizerRepresentable {
    var canSwipeRight: () -> Bool = { true }
    var onBegan: () -> Void
    var onChanged: (CGFloat) -> Void
    var onEnded: (CGFloat, CGFloat) -> Void

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator {
        Coordinator(canSwipeRight: canSwipeRight)
    }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = true
        pan.delegate = context.coordinator
        return pan
    }

    func updateUIGestureRecognizer(_ recognizer: UIPanGestureRecognizer, context: Context) {
        context.coordinator.canSwipeRight = canSwipeRight
    }

    func handleUIGestureRecognizerAction(_ recognizer: UIPanGestureRecognizer, context: Context) {
        let coordView = recognizer.view?.window ?? recognizer.view
        let tx = recognizer.translation(in: coordView).x
        let vx = recognizer.velocity(in: coordView).x
        switch recognizer.state {
        case .began:
            onBegan()
        case .changed:
            onChanged(tx)
        case .ended, .cancelled, .failed:
            onEnded(tx, vx)
        default:
            break
        }
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var canSwipeRight: () -> Bool

        init(canSwipeRight: @escaping () -> Bool) {
            self.canSwipeRight = canSwipeRight
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let pan = gestureRecognizer as? UIPanGestureRecognizer,
                  let view = pan.view else {
                return false
            }
            let coordView = view.window ?? view
            let vel = pan.velocity(in: coordView)
            let trans = pan.translation(in: coordView)
            let absVX = abs(vel.x)
            let absVY = abs(vel.y)
            let isHorizontal: Bool
            let isRightward: Bool
            if absVX > 10 || absVY > 10 {
                isHorizontal = absVX > absVY * 1.4
                isRightward = vel.x > 0
            } else {
                isHorizontal = abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
                isRightward = trans.x > 0
            }
            guard isHorizontal else { return false }
            if isRightward && !canSwipeRight() {
                return false
            }
            return true
        }
    }
}

struct BranchChildHorizontalSwipeModifier: ViewModifier {
    var canSwipeRight: () -> Bool
    var onBegan: () -> Void
    var onChanged: (CGFloat) -> Void
    var onEnded: (CGFloat, CGFloat) -> Void

    @State private var isHorizontalDrag: Bool? = nil

    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            content.gesture(
                HorizontalSwipePanGesture(
                    canSwipeRight: canSwipeRight,
                    onBegan: onBegan,
                    onChanged: onChanged,
                    onEnded: onEnded
                )
            )
        } else {
            content.simultaneousGesture(
                DragGesture(minimumDistance: 14, coordinateSpace: .global)
                    .onChanged { value in
                        let dx = value.translation.width
                        let dy = value.translation.height
                        if isHorizontalDrag == nil {
                            let isHoriz = abs(dx) > abs(dy) * 1.4 && abs(dx) > 4
                            if isHoriz && (dx < 0 || canSwipeRight()) {
                                isHorizontalDrag = true
                                onBegan()
                            } else if abs(dy) > 8 || abs(dx) > 12 {
                                isHorizontalDrag = false
                            }
                        }
                        if isHorizontalDrag == true {
                            onChanged(dx)
                        }
                    }
                    .onEnded { value in
                        let wasHorizontal = isHorizontalDrag == true
                        isHorizontalDrag = nil
                        guard wasHorizontal else { return }
                        let tx = value.translation.width
                        let estimatedVelocity = (value.predictedEndTranslation.width - tx) * 4.0
                        onEnded(tx, estimatedVelocity)
                    }
            )
        }
    }
}

/// 隔离管理抽屉内旁路子卡片的单开互斥状态：
/// 避免作为 `ConversationListView.@State` 在开合/切行瞬间触发整张首页会话列表重建。
@Observable
@MainActor
final class BranchChildSwipeCoordinator {
    var openRowId: String? = nil

    var hasOpenRow: Bool {
        openRowId != nil
    }

    func setOpen(_ id: String) {
        if openRowId != id {
            openRowId = id
        }
    }

    func closeIfMatching(_ id: String) {
        if openRowId == id {
            openRowId = nil
        }
    }

    func closeOtherThan(_ id: String) {
        if let current = openRowId, current != id {
            openRowId = nil
        }
    }

    func closeAll() {
        if openRowId != nil {
            openRowId = nil
        }
    }
}

@Observable
@MainActor
private final class BranchChildSwipeRowMotionState {
    var offsetX: CGFloat = 0
    @ObservationIgnored var dragStartOffset: CGFloat = 0
}

private struct BranchChildSwipeForegroundOffsetView<Content: View>: View {
    let motion: BranchChildSwipeRowMotionState
    let content: Content

    var body: some View {
        content
            .offset(x: motion.offsetX)
    }
}

/// 常驻底层删除动作层：避免跨 `-0.5pt` 时结构插删引发外层 `VerticalRevealLayout` 与 `List` self-sizing 重排。
private struct BranchChildSwipeTrailingActionView: View {
    let motion: BranchChildSwipeRowMotionState
    let maxTrailingReveal: CGFloat
    let onDelete: () -> Void

    var body: some View {
        let revealed = max(0, -motion.offsetX)
        let progress = min(1, revealed / maxTrailingReveal)
        HStack(spacing: 0) {
            Spacer(minLength: 0)
            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                onDelete()
            } label: {
                Image(systemName: "trash.fill")
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundColor(.white)
                    .frame(width: 30, height: 30)
                    .background(Color.red)
                    .clipShape(Circle())
            }
            .buttonStyle(.plain)
            .scaleEffect(0.72 + 0.28 * progress)
            .opacity(revealed > 0.5 ? Double(min(1, progress * 1.4)) : 0)
            .allowsHitTesting(revealed > 12)
            .frame(width: maxTrailingReveal)
        }
    }
}

private struct BranchChildSwipeExternalCloseObserver: View {
    let rowId: String
    let coordinator: BranchChildSwipeCoordinator
    let motion: BranchChildSwipeRowMotionState

    var body: some View {
        let isOpen = coordinator.openRowId == rowId
        Color.clear
            .allowsHitTesting(false)
            .onChange(of: isOpen) { _, open in
                if !open && motion.offsetX != 0 {
                    withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                        motion.offsetX = 0
                    }
                }
            }
    }
}

/// Embedded child side-question card inside the recessed branch drawer with Tap, Long-Press Context Menu (Copy ID / Delete), and trailing Delete swipe.
/// Isolates high-frequency drag `offsetX` into leaf offset/action subviews so dragging never re-evaluates card content, `statusBadge()`, or `.contextMenu`.
struct BranchChildSwipeRow<StatusBadge: View>: View {
    @Environment(\.colorScheme) private var colorScheme

    let item: ConversationItem
    let hasDraft: Bool
    let isSelected: Bool
    var isRecentlyReturned: Bool = false
    let swipeCoordinator: BranchChildSwipeCoordinator
    let onTap: () -> Void
    let onCopyId: () -> Void
    let onDelete: () -> Void
    let isSplit: Bool
    @ViewBuilder let statusBadge: () -> StatusBadge

    @State private var motion = BranchChildSwipeRowMotionState()

    private let maxTrailingReveal: CGFloat = 52

    var body: some View {
        let cardShape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        let cardBackground = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground)
            : Color(uiColor: .systemBackground)
        let cardBorder = colorScheme == .dark
            ? Color.white.opacity(0.08)
            : Color.black.opacity(0.065)

        let cardForeground = HStack(alignment: .center, spacing: 5) {
            Text(item.title)
                .font(.system(size: 13.5, weight: .medium))
                .lineLimit(1)
                .truncationMode(.tail)
                .foregroundColor(.primary)

            Spacer(minLength: 4)

            if !item.relativeTimeString.isEmpty {
                Text(item.relativeTimeString)
                    .font(.system(size: 11))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }

            statusBadge()
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8.5)
        .background {
            ZStack {
                if colorScheme == .dark {
                    cardShape.fill(cardBackground)
                } else {
                    cardShape
                        .fill(cardBackground)
                        .shadow(color: Color.black.opacity(0.035), radius: 1.5, x: 0, y: 0.5)
                }
                if !isSelected && isRecentlyReturned {
                    cardShape.fill(RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme))
                }
            }
        }
        .overlay(
            cardShape.strokeBorder(
                (!isSelected && isRecentlyReturned)
                    ? RecentlyReturnedCardStyle.borderColor(for: colorScheme)
                    : cardBorder,
                lineWidth: (!isSelected && isRecentlyReturned) ? 0.75 : 0.5
            )
        )
        .overlay {
            if isSelected {
                cardShape.fill(Color.accentColor.opacity(0.10))
                cardShape.stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
            }
        }
        .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
        .contentShape(cardShape)
        .onTapGesture {
            if abs(motion.offsetX) > 1 {
                closeSwipe()
            } else {
                onTap()
            }
        }
        .modifier(
            BranchChildHorizontalSwipeModifier(
                canSwipeRight: { motion.offsetX < -0.5 },
                onBegan: {
                    swipeCoordinator.closeOtherThan(item.id)
                    motion.dragStartOffset = motion.offsetX
                },
                onChanged: { tx in
                    let raw = motion.dragStartOffset + tx
                    if raw > 0 {
                        motion.offsetX = 0
                    } else if raw < -maxTrailingReveal {
                        motion.offsetX = -maxTrailingReveal + (raw + maxTrailingReveal) * 0.22
                    } else {
                        motion.offsetX = raw
                    }
                },
                onEnded: { _, vx in
                    let target: CGFloat
                    if vx < -420 || motion.offsetX < -maxTrailingReveal * 0.45 {
                        target = -maxTrailingReveal
                    } else {
                        target = 0
                    }
                    if target != 0 && motion.dragStartOffset == 0 {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                        motion.offsetX = target
                    }
                    if target != 0 {
                        swipeCoordinator.setOpen(item.id)
                    } else {
                        swipeCoordinator.closeIfMatching(item.id)
                    }
                }
            )
        )
        .modifier(RowActions(
            isSplit: isSplit,
            item: item,
            onCopyId: onCopyId,
            onDelete: onDelete
        ))
        .contentShape(.hoverEffect, cardShape)
        .hoverEffect(.highlight)

        ZStack {
            BranchChildSwipeTrailingActionView(
                motion: motion,
                maxTrailingReveal: maxTrailingReveal,
                onDelete: {
                    closeSwipe()
                    onDelete()
                }
            )

            BranchChildSwipeForegroundOffsetView(
                motion: motion,
                content: cardForeground
            )
        }
        .clipShape(cardShape)
        .background(
            BranchChildSwipeExternalCloseObserver(
                rowId: item.id,
                coordinator: swipeCoordinator,
                motion: motion
            )
        )
    }

    private func closeSwipe() {
        withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
            motion.offsetX = 0
        }
        swipeCoordinator.closeIfMatching(item.id)
    }
}

/// 扩展点击热区的导航栏原生按钮，兼顾 iOS 18 与 iOS 26/27 Liquid Glass 圆形胶囊点击体验。
final class ToolbarHitExpandedButton: UIButton {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        bounds.insetBy(dx: -8, dy: -8).contains(point)
    }
}

/// 导航栏单点 + 长按原生按钮公共封装：
/// - 基于真实 UIButton（UIControl），天然避开 NavigationBarTapHelper 拦截并适配 Liquid Glass 药丸样式；
/// - 每次 .touchDown 自动重置长按抑制标志，长按触发后在下一轮主线程立即清除，避免吞掉紧随其后的正常单击。
struct ToolbarIconActionControl: UIViewRepresentable {
    let systemImage: String
    let symbolWeight: UIImage.SymbolWeight
    var pointSize: CGFloat = 16
    var tintColor: UIColor = .systemIndigo
    let accessibilityLabel: String
    let accessibilityHint: String
    var minimumPressDuration: TimeInterval = 0.35
    let onTap: () -> Void
    let onLongPress: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onTap: onTap, onLongPress: onLongPress)
    }

    func makeUIView(context: Context) -> ToolbarHitExpandedButton {
        let button = ToolbarHitExpandedButton(type: .system)
        let config = UIImage.SymbolConfiguration(pointSize: pointSize, weight: symbolWeight)
        button.setImage(UIImage(systemName: systemImage, withConfiguration: config), for: .normal)
        button.tintColor = tintColor
        button.backgroundColor = .clear
        button.isOpaque = false
        button.accessibilityLabel = accessibilityLabel
        button.accessibilityHint = accessibilityHint
        button.addTarget(context.coordinator, action: #selector(Coordinator.handleTouchDown), for: .touchDown)
        button.addTarget(context.coordinator, action: #selector(Coordinator.handleTap), for: .touchUpInside)

        let lp = UILongPressGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        lp.minimumPressDuration = minimumPressDuration
        lp.cancelsTouchesInView = true
        button.addGestureRecognizer(lp)
        return button
    }

    func updateUIView(_ uiView: ToolbarHitExpandedButton, context: Context) {
        context.coordinator.onTap = onTap
        context.coordinator.onLongPress = onLongPress
        if uiView.tintColor != tintColor {
            uiView.tintColor = tintColor
        }
        if uiView.accessibilityLabel != accessibilityLabel {
            uiView.accessibilityLabel = accessibilityLabel
        }
        if uiView.accessibilityHint != accessibilityHint {
            uiView.accessibilityHint = accessibilityHint
        }
    }

    final class Coordinator: NSObject {
        var onTap: () -> Void
        var onLongPress: () -> Void
        private var suppressNextTap = false

        init(onTap: @escaping () -> Void, onLongPress: @escaping () -> Void) {
            self.onTap = onTap
            self.onLongPress = onLongPress
        }

        @objc func handleTouchDown() {
            suppressNextTap = false
        }

        @objc func handleTap() {
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            onTap()
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            switch gesture.state {
            case .began:
                suppressNextTap = true
                if let btn = gesture.view as? UIButton {
                    btn.isHighlighted = false
                    btn.cancelTracking(with: nil)
                }
                onLongPress()
            case .ended, .cancelled, .failed:
                DispatchQueue.main.async { [weak self] in
                    self?.suppressNextTap = false
                }
            default:
                break
            }
        }
    }
}

func workspaceDisplayFontDesign(for text: String, preferDefault: Bool) -> Font.Design {
    if preferDefault { return .default }
    // iOS SF Mono lacks native Hebrew/Arabic glyphs and falls back to stretched wide cells.
    for scalar in text.unicodeScalars {
        let v = scalar.value
        if (v >= 0x0590 && v <= 0x05FF)
            || (v >= 0x0600 && v <= 0x06FF)
            || (v >= 0x0750 && v <= 0x077F)
            || (v >= 0xFB50 && v <= 0xFDFF)
            || (v >= 0xFE70 && v <= 0xFEFF) {
            return .default
        }
    }
    return .monospaced
}


@Observable
@MainActor
final class FirstCardPeekState {
    var offset: CGFloat = 0
}

struct FirstCardPeekOffsetModifier: ViewModifier {
    let state: FirstCardPeekState
    let isEnabled: Bool

    func body(content: Content) -> some View {
        if isEnabled {
            content
                .offset(x: state.offset)
                .animation(.spring(response: 0.38, dampingFraction: 0.74), value: state.offset)
        } else {
            content
        }
    }
}

/// 隔离追踪「展开较早会话」行可见性：仅由底部悬浮条观察，绝不触发 `ConversationListView.body` 重绘，保持 120Hz 满帧滚动。
@Observable
@MainActor
final class OverflowCollapseBarState {
    @ObservationIgnored private var visibleOverflowRows: [String: Set<String>] = [:]
    @ObservationIgnored private let coalescer = NextFrameCoalescer()
    private(set) var activeFolderID: String? = nil

    func rowAppeared(folderID: String, rowID: String) {
        var set = visibleOverflowRows[folderID] ?? []
        guard set.insert(rowID).inserted else { return }
        visibleOverflowRows[folderID] = set
        scheduleRecomputeActive()
    }

    func rowDisappeared(folderID: String, rowID: String) {
        guard var set = visibleOverflowRows[folderID] else { return }
        guard set.remove(rowID) != nil else { return }
        if set.isEmpty {
            visibleOverflowRows.removeValue(forKey: folderID)
        } else {
            visibleOverflowRows[folderID] = set
        }
        scheduleRecomputeActive()
    }

    func clear(folderID: String) {
        guard visibleOverflowRows.removeValue(forKey: folderID) != nil else { return }
        scheduleRecomputeActive()
    }

    func clearAll() {
        coalescer.cancel()
        guard !visibleOverflowRows.isEmpty || activeFolderID != nil else { return }
        visibleOverflowRows.removeAll()
        coalescer.schedule { [weak self] in
            guard let self, self.visibleOverflowRows.isEmpty, self.activeFolderID != nil else { return }
            self.activeFolderID = nil
        }
    }

    private func scheduleRecomputeActive() {
        coalescer.schedule { [weak self] in
            self?.recomputeActive()
        }
    }

    private func recomputeActive() {
        let next = visibleOverflowRows.first(where: { !$0.value.isEmpty })?.key
        if activeFolderID != next {
            activeFolderID = next
        }
    }
}

struct OptionalOverflowVisibilityModifier: ViewModifier {
    let overflowFolderID: String?
    let rowID: String
    let tracker: OverflowCollapseBarState

    func body(content: Content) -> some View {
        content.background {
            if let folderID = overflowFolderID {
                Color.clear
                    .allowsHitTesting(false)
                    .onAppear { tracker.rowAppeared(folderID: folderID, rowID: rowID) }
                    .onDisappear { tracker.rowDisappeared(folderID: folderID, rowID: rowID) }
            }
        }
    }
}

struct ListScrollMetrics: Equatable {
    let distFromTop: CGFloat
    let distFromBottom: CGFloat
    let maxScroll: CGFloat
}

/// UIKit `UIScrollView` KVO bridge for the sidebar/home `List`, replacing SwiftUI's
/// `.onScrollGeometryChange` so animated split-column resizes and collection-view self-sizing
/// never trigger `Geometry action is cycling between duplicate values.` or per-frame faults.
struct ListScrollMetricsBridge: UIViewRepresentable {
    let state: ListEdgeJumpState
    let workbenchPinState: WorkbenchChromePinState
    let workbenchRowIndex: Int?
    var onPullRefresh: (() async -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator(
            state: state,
            workbenchPinState: workbenchPinState,
            workbenchRowIndex: workbenchRowIndex,
            onPullRefresh: onPullRefresh
        )
    }

    func makeUIView(context: Context) -> BridgeView {
        let view = BridgeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        return view
    }

    func updateUIView(_ uiView: BridgeView, context: Context) {
        let rowIndexChanged = context.coordinator.workbenchRowIndex != workbenchRowIndex
        context.coordinator.state = state
        context.coordinator.workbenchPinState = workbenchPinState
        context.coordinator.workbenchRowIndex = workbenchRowIndex
        context.coordinator.updatePullRefreshHandler(onPullRefresh)
        uiView.coordinator = context.coordinator
        uiView.scheduleAttachIfNeeded()
        context.coordinator.ensureRefreshControlInstalledIfAttached()
        if rowIndexChanged {
            context.coordinator.scheduleRecomputePinStateIfAttached()
        }
    }

    static func dismantleUIView(_ uiView: BridgeView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class BridgeView: UIView {
        weak var coordinator: Coordinator?
        private var isAttachScheduled = false

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                scheduleAttachIfNeeded()
            } else {
                coordinator?.detach()
            }
        }

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            if superview != nil && window != nil {
                scheduleAttachIfNeeded()
            }
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            if coordinator?.needsAttach == true && window != nil {
                scheduleAttachIfNeeded()
            }
        }

        func scheduleAttachIfNeeded() {
            guard window != nil, coordinator?.needsAttach == true, !isAttachScheduled else { return }
            isAttachScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isAttachScheduled = false
                guard self.window != nil, let coordinator = self.coordinator else { return }
                if let sv = self.resolveListScrollView() {
                    coordinator.attach(to: sv)
                }
            }
        }

        private func resolveListScrollView() -> UIScrollView? {
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView, sv.isScrollEnabled, sv.bounds.height > 120 {
                    return sv
                }
                cursor = current.superview
            }
            guard let rootView = agy_nearestViewController?.view else { return nil }
            if let cv = Self.findCollectionView(in: rootView) {
                return cv
            }
            return Self.findVerticalScrollView(in: rootView)
        }

        private static func findCollectionView(in view: UIView) -> UICollectionView? {
            if let cv = view as? UICollectionView, cv.isScrollEnabled, cv.bounds.height > 120 {
                return cv
            }
            for sub in view.subviews {
                if let found = findCollectionView(in: sub) {
                    return found
                }
            }
            return nil
        }

        private static func findVerticalScrollView(in view: UIView) -> UIScrollView? {
            if let sv = view as? UIScrollView, sv.isScrollEnabled, sv.bounds.height > 120 {
                return sv
            }
            for sub in view.subviews {
                if let found = findVerticalScrollView(in: sub) {
                    return found
                }
            }
            return nil
        }
    }

    @MainActor
    final class Coordinator {
        var state: ListEdgeJumpState
        var workbenchPinState: WorkbenchChromePinState
        var workbenchRowIndex: Int?
        private var onPullRefresh: (() async -> Void)?
        private var refreshControl: AntigravityRefreshControl?
        private weak var scrollView: UIScrollView?
        private weak var observedNavBar: UINavigationBar?
        private var contentOffsetObs: NSKeyValueObservation?
        private var contentSizeObs: NSKeyValueObservation?
        private var boundsObs: NSKeyValueObservation?
        private var navBarBoundsObs: NSKeyValueObservation?
        private var lastMetrics: ListScrollMetrics? = nil
        private var lastPinned: Bool = false
        private var restingTopInset: CGFloat = 0
        private var isRefreshInstallScheduled: Bool = false
        private var isTransitionCompletionScheduled: Bool = false
        private let recomputeCoalescer = NextFrameCoalescer()

        init(
            state: ListEdgeJumpState,
            workbenchPinState: WorkbenchChromePinState,
            workbenchRowIndex: Int?,
            onPullRefresh: (() async -> Void)?
        ) {
            self.state = state
            self.workbenchPinState = workbenchPinState
            self.workbenchRowIndex = workbenchRowIndex
            self.onPullRefresh = onPullRefresh
        }

        func updatePullRefreshHandler(_ handler: (() async -> Void)?) {
            onPullRefresh = handler
            refreshControl?.onRefresh = handler
        }

        func ensureRefreshControlInstalledIfAttached() {
            guard let sv = scrollView, sv.window != nil else { return }
            if let nav = sv.agy_nearestViewController?.navigationController,
               let tc = nav.transitionCoordinator {
                schedulePostTransitionReconcile(for: tc)
                return
            }
            installRefreshControlIfNeeded(on: sv)
        }

        private func scheduleRefreshControlSync() {
            guard !isRefreshInstallScheduled else { return }
            isRefreshInstallScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isRefreshInstallScheduled = false
                self.ensureRefreshControlInstalledIfAttached()
            }
        }

        private func schedulePostTransitionReconcile(for tc: UIViewControllerTransitionCoordinator) {
            guard !isTransitionCompletionScheduled else { return }
            isTransitionCompletionScheduled = true
            tc.animate(alongsideTransition: nil) { [weak self] _ in
                guard let self else { return }
                self.isTransitionCompletionScheduled = false
                self.scheduleRecomputePinStateIfAttached()
            }
        }

        private func installRefreshControlIfNeeded(on sv: UIScrollView) {
            guard let handler = onPullRefresh else {
                if let rc = refreshControl {
                    rc.detachOverlay()
                    if sv.refreshControl === rc {
                        sv.refreshControl = nil
                    }
                    refreshControl = nil
                }
                return
            }
            let rc: AntigravityRefreshControl
            if let existing = refreshControl {
                rc = existing
            } else {
                rc = AntigravityRefreshControl()
                refreshControl = rc
            }
            rc.onRefresh = handler
            if sv.refreshControl !== rc {
                sv.refreshControl = rc
            }
            rc.attachOverlay(to: sv)
        }

        func scheduleRecomputePinStateIfAttached() {
            recomputeCoalescer.schedule { [weak self] in
                self?.recomputePinStateIfAttached()
            }
        }

        private func recomputePinStateIfAttached() {
            if workbenchRowIndex == nil && lastPinned {
                lastPinned = false
                workbenchPinState.update(isPinned: false)
            }
            guard let sv = scrollView, sv.window != nil else { return }
            if let nav = sv.agy_nearestViewController?.navigationController,
               let tc = nav.transitionCoordinator {
                schedulePostTransitionReconcile(for: tc)
                return
            }
            installRefreshControlIfNeeded(on: sv)
            emitMetrics(from: sv)
        }

        var needsAttach: Bool {
            scrollView == nil || scrollView?.window == nil
        }

        func attach(to sv: UIScrollView) {
            if scrollView === sv {
                installRefreshControlIfNeeded(on: sv)
                attachNavBarIfNeeded(for: sv)
                emitMetrics(from: sv)
                return
            }
            detach()
            scrollView = sv
            installRefreshControlIfNeeded(on: sv)
            contentOffsetObs = sv.observe(\.contentOffset, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            contentSizeObs = sv.observe(\.contentSize, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            boundsObs = sv.observe(\.bounds, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            attachNavBarIfNeeded(for: sv)
            emitMetrics(from: sv)
        }

        private func attachNavBarIfNeeded(for sv: UIScrollView) {
            guard let navBar = sv.agy_nearestViewController?.navigationController?.navigationBar else { return }
            guard observedNavBar !== navBar else { return }
            navBarBoundsObs?.invalidate()
            observedNavBar = navBar
            navBarBoundsObs = navBar.observe(\.bounds, options: [.new]) { [weak self] _, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    guard let self, let sv = self.scrollView else { return }
                    self.emitMetrics(from: sv)
                }
            }
        }

        func detach() {
            recomputeCoalescer.cancel()
            isRefreshInstallScheduled = false
            isTransitionCompletionScheduled = false
            if let rc = refreshControl {
                rc.detachOverlay()
                if scrollView?.refreshControl === rc {
                    scrollView?.refreshControl = nil
                }
                refreshControl = nil
            }
            contentOffsetObs?.invalidate()
            contentSizeObs?.invalidate()
            boundsObs?.invalidate()
            navBarBoundsObs?.invalidate()
            contentOffsetObs = nil
            contentSizeObs = nil
            boundsObs = nil
            navBarBoundsObs = nil
            observedNavBar = nil
            scrollView = nil
            lastMetrics = nil
            lastPinned = false
            restingTopInset = 0
            workbenchPinState.reset()
        }

        private func emitMetrics(from sv: UIScrollView) {
            let visibleH = sv.bounds.height
            guard visibleH > 1 else { return }
            // Never mutate refreshControl, host-container subviews, or overlayCanvas.frame synchronously
            // inside KVO while UINavigationController is executing a push/pop transition (`layoutIfNeeded`).
            if let nav = sv.agy_nearestViewController?.navigationController,
               let tc = nav.transitionCoordinator {
                schedulePostTransitionReconcile(for: tc)
                return
            }
            let needsRefreshSync: Bool = {
                if onPullRefresh == nil {
                    return refreshControl != nil
                }
                guard let rc = refreshControl else { return true }
                return sv.refreshControl !== rc || rc.needsOverlayAttachment(in: sv)
            }()
            if needsRefreshSync {
                scheduleRefreshControlSync()
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height + sv.adjustedContentInset.bottom - visibleH)
            let rawY = sv.contentOffset.y

            if let rc = refreshControl {
                let nav = sv.agy_nearestViewController?.navigationController
                let isSearchActive = nav?.topViewController?.navigationItem.searchController?.isActive == true
                let isNotRootTop = (nav != nil) && (nav!.viewControllers.count > 1) && (nav!.topViewController !== sv.agy_nearestViewController)
                let suppressDisplay = isSearchActive || isNotRootTop

                if !rc.isHoldingRefresh && !rc.isRecentlyEnded {
                    restingTopInset = sv.adjustedContentInset.top
                }

                let rawPull = max(0, minY - rawY)
                let baseTopInset = restingTopInset > 0 ? restingTopInset : sv.adjustedContentInset.top
                let signedScrollPull = rc.isHoldingRefresh ? (-baseTopInset - rawY) : (minY - rawY)

                let (slotFrame, signedSlotGap): (CGRect, CGFloat) = {
                    guard let host = sv.superview else { return (.zero, 0) }
                    let navBar = observedNavBar ?? nav?.navigationBar
                    let slotTop: CGFloat
                    var signedLargeTitleGap: CGFloat? = nil
                    if let navBar, navBar.window != nil, navBar.bounds.height > 1 {
                        let contentRowMaxY = navBar.agy_topContentRowMaxY()
                        slotTop = max(0, navBar.convert(CGPoint(x: 0, y: contentRowMaxY), to: host).y)
                        if let ltFrame = navBar.agy_visibleLargeTitleContainerFrame(minY: contentRowMaxY) {
                            let ltTopInHost = navBar.convert(ltFrame, to: host).minY
                            signedLargeTitleGap = ltTopInHost - slotTop
                        }
                    } else {
                        slotTop = sv.safeAreaInsets.top
                    }

                    // Signed vertical gap from the top toolbar row (`slotTop`) to the list's real visual top:
                    // positive when pulled down / holding refresh space, 0 at resting top, negative as the list
                    // scrolls upward past the nav bar so the brand M tracks the list Y-axis 1:1 and hides cleanly.
                    let contentGap = (sv.frame.minY - rawY) - slotTop
                    let resolvedSignedGap = PullRefreshGeometry.resolveSignedSlotGap(
                        signedScrollPull: signedScrollPull,
                        signedLargeTitleGap: signedLargeTitleGap,
                        contentGap: contentGap
                    )

                    let visibleSlotH = max(0, resolvedSignedGap)
                    return (
                        CGRect(x: sv.frame.minX, y: slotTop, width: sv.bounds.width, height: visibleSlotH),
                        resolvedSignedGap
                    )
                }()

                let effectivePull = max(0, signedSlotGap)
                rc.updateScrollState(
                    pullDistance: effectivePull,
                    rawPullDistance: rawPull,
                    signedSlotGap: signedSlotGap,
                    slotFrame: slotFrame,
                    isDragging: sv.isDragging,
                    suppressDisplay: suppressDisplay
                )
            }

            updateWorkbenchPinState(for: sv, rawY: rawY, minY: minY)

            let distTop = max(0, ((rawY - minY) / 4).rounded() * 4)
            let distBottom = max(0, ((maxY - rawY) / 4).rounded() * 4)
            let maxS = max(0, ((maxY - minY) / 4).rounded() * 4)
            let next = ListScrollMetrics(distFromTop: distTop, distFromBottom: distBottom, maxScroll: maxS)
            if let prev = lastMetrics {
                guard prev != next else { return }
                lastMetrics = next
                state.update(oldMetrics: prev, newMetrics: next)
            } else {
                lastMetrics = next
                state.update(oldMetrics: next, newMetrics: next)
            }
        }

        private func updateWorkbenchPinState(for sv: UIScrollView, rawY: CGFloat, minY: CGFloat) {
            if refreshControl?.isRefreshing == true {
                if lastPinned {
                    lastPinned = false
                    workbenchPinState.update(isPinned: false)
                }
                return
            }
            guard let rowIndex = workbenchRowIndex else {
                if lastPinned {
                    lastPinned = false
                    workbenchPinState.update(isPinned: false)
                }
                return
            }

            attachNavBarIfNeeded(for: sv)
            if let nav = sv.agy_nearestViewController?.navigationController {
                let isRootTop = nav.viewControllers.count <= 1 || nav.topViewController === sv.agy_nearestViewController
                guard isRootTop else { return }
                if let tc = nav.transitionCoordinator {
                    tc.animate(alongsideTransition: nil) { [weak self] _ in
                        self?.scheduleRecomputePinStateIfAttached()
                    }
                    return
                }
                if nav.topViewController?.navigationItem.searchController?.isActive == true {
                    return
                }
            }
            let isNavBarCollapsed: Bool
            if let navBar = observedNavBar ?? sv.agy_nearestViewController?.navigationController?.navigationBar,
               navBar.bounds.height > 1 {
                let contentRowMaxY = navBar.agy_topContentRowMaxY()
                let effectiveHeight = navBar.agy_effectiveTitleBarHeight()
                let largeTitleVisible = navBar.agy_visibleLargeTitleContainerFrame(minY: contentRowMaxY) != nil
                isNavBarCollapsed = !largeTitleVisible && effectiveHeight <= contentRowMaxY + 6
            } else {
                isNavBarCollapsed = true
            }

            guard let cv = sv as? UICollectionView,
                  cv.numberOfSections > 0,
                  rowIndex >= 0,
                  rowIndex < cv.numberOfItems(inSection: 0),
                  let attrs = cv.layoutAttributesForItem(at: IndexPath(item: rowIndex, section: 0)) else {
                return
            }
            let inlineRowTopY = attrs.frame.minY

            // Position of the inline workbench chrome row relative to `sv`'s top safe area
            // (where the pinned overlay sits). Negative means the inline row has scrolled
            // above the collapsed navigation bar's bottom edge.
            let inlineTopRelativeToSafeTop = inlineRowTopY - (rawY - minY)
            let nextPinned: Bool
            if lastPinned {
                nextPinned = isNavBarCollapsed && inlineTopRelativeToSafeTop <= 0.5
            } else {
                nextPinned = isNavBarCollapsed && inlineTopRelativeToSafeTop < -0.5
            }

            if nextPinned != lastPinned {
                lastPinned = nextPinned
                workbenchPinState.update(isPinned: nextPinned)
            }
        }
    }
}

/// Coalesces UIKit/KVO/geometry-driven SwiftUI state mutations across CoreAnimation VSync
/// boundaries using `CADisplayLink`, ensuring at most ONE state write per rendered display
/// frame even when TSan or heavy layout stalls a frame beyond 50ms.
@MainActor
final class NextFrameCoalescer {
    private final class WeakProxy: NSObject {
        weak var owner: NextFrameCoalescer?
        init(_ owner: NextFrameCoalescer) { self.owner = owner }
        @objc func handleVSync(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated { owner.onVSync(link) }
            } else {
                link.invalidate()
            }
        }
    }

    private nonisolated(unsafe) var displayLink: CADisplayLink?
    private nonisolated(unsafe) var delayWorkItem: DispatchWorkItem?
    private var pendingAction: (() -> Void)?
    private let minInterval: CFTimeInterval
    private var readyAt: CFTimeInterval = 0
    private var lastCommitAt: CFTimeInterval = 0
    private var lastAppearHandledAt: CFTimeInterval = 0

    init(minInterval: CFTimeInterval = 0) {
        self.minInterval = minInterval
    }

    func markAppearHandled() {
        lastAppearHandledAt = CACurrentMediaTime()
    }

    var elapsedSinceAppearHandled: CFTimeInterval {
        CACurrentMediaTime() - lastAppearHandledAt
    }

    deinit {
        delayWorkItem?.cancel()
        displayLink?.invalidate()
    }

    func schedule(debounce: CFTimeInterval = 0, _ action: @escaping () -> Void) {
        pendingAction = action
        let now = CACurrentMediaTime()
        let nextAllowed = minInterval > 0 ? (lastCommitAt + minInterval) : 0
        readyAt = max(now + debounce, nextAllowed)
        let remaining = readyAt - now
        if remaining > 0.12 {
            // Long settle delays (e.g. ~0.42s navigation pop transition): wait on a cancellable
            // GCD timer instead of waking CADisplayLink every VSync, then land on one final VSync.
            displayLink?.invalidate()
            displayLink = nil
            delayWorkItem?.cancel()
            let item = DispatchWorkItem { [weak self] in
                MainActor.assumeIsolated {
                    guard let self else { return }
                    self.delayWorkItem = nil
                    guard self.pendingAction != nil else { return }
                    self.armDisplayLinkIfNeeded()
                }
            }
            delayWorkItem = item
            DispatchQueue.main.asyncAfter(deadline: .now() + remaining, execute: item)
            return
        }
        delayWorkItem?.cancel()
        delayWorkItem = nil
        armDisplayLinkIfNeeded()
    }

    private func armDisplayLinkIfNeeded() {
        guard displayLink == nil else { return }
        let link = CADisplayLink(target: WeakProxy(self), selector: #selector(WeakProxy.handleVSync(_:)))
        link.add(to: .main, forMode: .common)
        displayLink = link
    }

    func cancel() {
        pendingAction = nil
        delayWorkItem?.cancel()
        delayWorkItem = nil
        displayLink?.invalidate()
        displayLink = nil
    }

    private func onVSync(_ link: CADisplayLink) {
        guard let action = pendingAction else {
            link.invalidate()
            if displayLink === link { displayLink = nil }
            return
        }
        let now = CACurrentMediaTime()
        if now + 0.001 < readyAt {
            return
        }
        pendingAction = nil
        lastCommitAt = now
        link.invalidate()
        if displayLink === link { displayLink = nil }
        action()
    }
}

/// Batches `layoutGeometry` and `homeOverlayGlobalOrigin` updates from separate `.onGeometryChange`
/// modifiers into a single next-VSync commit so root `NavigationStack` / `splitLayout` never
/// re-evaluates twice within the same frame.
@MainActor
final class RootGeometryCoalescer {
    private let coalescer = NextFrameCoalescer()
    private var pendingGeometry: AdaptiveLayoutGeometry? = nil
    private var pendingOrigin: CGPoint? = nil

    func enqueueGeometry(
        _ geometry: AdaptiveLayoutGeometry,
        commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void
    ) {
        pendingGeometry = geometry
        scheduleCommit(commit)
    }

    func enqueueOrigin(
        _ origin: CGPoint,
        commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void
    ) {
        pendingOrigin = origin
        scheduleCommit(commit)
    }

    private func scheduleCommit(_ commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void) {
        coalescer.schedule { [weak self] in
            guard let self else { return }
            let geo = self.pendingGeometry
            let origin = self.pendingOrigin
            self.pendingGeometry = nil
            self.pendingOrigin = nil
            commit(geo, origin)
        }
    }
}

/// Isolated pin state for the home workbench chrome (workspace toolbar + optional status filter).
/// Only observed by `InlineWorkbenchChromeRow` and `PinnedWorkbenchChromeOverlay` so scrolling
/// never triggers `ConversationListView.body` recomputation.
@Observable
@MainActor
final class WorkbenchChromePinState {
    private(set) var isPinned: Bool = false
    @ObservationIgnored private var pendingPinned: Bool? = nil
    @ObservationIgnored private let coalescer = NextFrameCoalescer(minInterval: 0.032)

    func update(isPinned next: Bool) {
        if pendingPinned == next { return }
        if pendingPinned == nil && isPinned == next { return }
        pendingPinned = next
        coalescer.schedule { [weak self] in
            guard let self, let target = self.pendingPinned else { return }
            self.pendingPinned = nil
            if self.isPinned != target {
                self.isPinned = target
            }
        }
    }

    func reset() {
        coalescer.cancel()
        pendingPinned = nil
        if isPinned {
            coalescer.schedule { [weak self] in
                guard let self, self.pendingPinned == nil else { return }
                if self.isPinned {
                    self.isPinned = false
                }
            }
        }
    }
}

struct InlineWorkbenchChromeRow<Content: View>: View {
    let pinState: WorkbenchChromePinState
    @ViewBuilder let content: () -> Content

    var body: some View {
        content()
            .opacity(pinState.isPinned ? 0 : 1)
            .allowsHitTesting(!pinState.isPinned)
            .accessibilityHidden(pinState.isPinned)
    }
}

struct PinnedWorkbenchChromeOverlay<Content: View>: View {
    let pinState: WorkbenchChromePinState
    @ViewBuilder let content: () -> Content

    var body: some View {
        if pinState.isPinned {
            content()
                // Safe to extend behind the collapsed navigation bar because this overlay only
                // mounts after the large title has collapsed (`pinState.isPinned == true`).
                // Extending `.top` prevents scrolled cards from bleeding behind iOS 26/27's
                // translucent Liquid Glass navigation buttons above the pinned bar.
                .background(Color(uiColor: .systemBackground), ignoresSafeAreaEdges: [.top, .horizontal])
                .overlay(alignment: .bottom) {
                    Rectangle()
                        .fill(Color.primary.opacity(0.08))
                        .frame(height: 0.5)
                }
        }
    }
}

/// 隔离追踪首页列表滚动距离与方向：仅由右下角「回到顶部/直达底部」悬浮按钮观察，
/// 绝不触发 `ConversationListView.body` 重绘，保持 120Hz 满帧滚动。
@Observable
@MainActor
final class ListEdgeJumpState {
    private(set) var jumpToTopActive: Bool = false
    private(set) var opacity: Double = 0.0
    @ObservationIgnored private var pendingPair: (old: ListScrollMetrics, new: ListScrollMetrics)? = nil
    @ObservationIgnored private let coalescer = NextFrameCoalescer(minInterval: 0.05)

    func update(oldMetrics: ListScrollMetrics, newMetrics: ListScrollMetrics) {
        if let existing = pendingPair {
            pendingPair = (existing.old, newMetrics)
        } else {
            pendingPair = (oldMetrics, newMetrics)
        }
        coalescer.schedule { [weak self] in
            guard let self, let pair = self.pendingPair else { return }
            self.pendingPair = nil
            self.commit(oldMetrics: pair.old, newMetrics: pair.new)
        }
    }

    private func commit(oldMetrics: ListScrollMetrics, newMetrics: ListScrollMetrics) {
        let canScroll = newMetrics.maxScroll >= 140
        var nextJumpToTop = jumpToTopActive
        if newMetrics.distFromTop <= 24 {
            nextJumpToTop = false
        } else if newMetrics.distFromBottom <= 24 {
            nextJumpToTop = true
        } else if newMetrics.distFromTop > oldMetrics.distFromTop + 4 {
            nextJumpToTop = false
        } else if newMetrics.distFromTop < oldMetrics.distFromTop - 4 {
            nextJumpToTop = true
        }

        let distanceToTarget: CGFloat = nextJumpToTop ? newMetrics.distFromTop : newMetrics.distFromBottom
        let rawOpacity: Double = canScroll
            ? min(1.0, max(0.0, Double(distanceToTarget - 24) / 260.0))
            : 0.0
        let nextOpacity: Double = rawOpacity <= 0.02
            ? 0.0
            : (rawOpacity >= 0.99 ? 1.0 : (rawOpacity * 50).rounded() / 50)

        if jumpToTopActive != nextJumpToTop {
            jumpToTopActive = nextJumpToTop
        }
        if opacity != nextOpacity {
            opacity = nextOpacity
        }
    }
}

struct ListEdgeJumpFloatingButtonView: View {
    let state: ListEdgeJumpState
    let isSuppressed: Bool
    var iconTheme: AppSettings.HomeIconTheme = .indigo
    let onJumpToTop: () -> Void
    let onJumpToBottom: () -> Void

    var body: some View {
        let computedOpacity: Double = isSuppressed ? 0.0 : state.opacity
        let showingTop = state.jumpToTopActive
        let iconColor = iconTheme.swiftUIColor
        let borderColor = (iconTheme == .indigo) ? Color.indigo.opacity(0.36) : Color.primary.opacity(0.18)

        if computedOpacity > 0.02 {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if showingTop {
                    onJumpToTop()
                } else {
                    onJumpToBottom()
                }
            } label: {
                Image(systemName: showingTop ? MgySymbol.jumpToTop : MgySymbol.jumpToBottom)
                    .font(.system(size: 14, weight: .bold))
                    .foregroundStyle(iconColor)
                    .frame(width: 40, height: 40)
                    .background(.regularMaterial)
                    .clipShape(Circle())
                    .overlay(
                        Circle()
                            .stroke(borderColor, lineWidth: 0.85)
                    )
                    .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
            }
            .buttonStyle(.plain)
            .opacity(computedOpacity)
            .allowsHitTesting(computedOpacity > 0.12)
            .padding(.trailing, 14)
            .padding(.bottom, 12)
            .accessibilityIdentifier(showingTop ? "mgy.listScrollToTopButton" : "mgy.listScrollToBottomButton")
            .accessibilityLabel(showingTop ? String(localized: "回到顶部") : String(localized: "直达底部"))
            .animation(.easeOut(duration: 0.14), value: showingTop)
        }
    }
}

/// 列表底部悬浮条（位于底部搜索栏正上方）：
/// - 列表同步中时显示轻量「同步中」胶囊（不降低列表透明度）；
/// - 仅当存在展开「较早会话」的文件夹在视口内时，显示「收起较早会话」胶囊。
struct ListBottomFloatingOverlayView: View {
    let tracker: OverflowCollapseBarState
    let viewModel: ConversationListViewModel
    let validOverflowFolderIDs: Set<String>
    let onCollapseOverflow: (String) -> Void

    var body: some View {
        let showSync = viewModel.isSyncingLive && viewModel.syncWarningMessage == nil
        let showJustSynced = !showSync && viewModel.showJustSyncedPill && viewModel.syncWarningMessage == nil
        let activeOverflowID: String? = {
            guard viewModel.isGroupedByWorkspace,
                  let id = tracker.activeFolderID,
                  validOverflowFolderIDs.contains(id) else {
                return nil
            }
            return id
        }()

        ZStack {
            if showSync || showJustSynced || activeOverflowID != nil {
                HStack(spacing: 8) {
                    if showSync || showJustSynced {
                        ZStack {
                            if showSync {
                                ProgressView()
                                    .controlSize(.mini)
                                    .scaleEffect(0.82)
                                    .tint(.secondary)
                            } else {
                                Image(systemName: "checkmark.circle.fill")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundStyle(Color.green)
                            }
                        }
                        .frame(width: 26, height: 26)
                        .background(.ultraThinMaterial, in: Circle())
                        .overlay(
                            Circle()
                                .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                        )
                        .shadow(color: Color.black.opacity(0.10), radius: 5, y: 2)
                        .accessibilityLabel(showSync ? (viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "同步中")) : String(localized: "已同步"))
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                    }

                    if let folderID = activeOverflowID {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onCollapseOverflow(folderID)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "chevron.up")
                                    .font(.system(size: 11, weight: .bold))
                                Text(String(localized: "收起较早会话"))
                                    .font(.system(size: 12, weight: .semibold))
                                    .lineLimit(1)
                            }
                            .foregroundStyle(.primary)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .background(.ultraThinMaterial, in: Capsule())
                            .overlay(
                                Capsule()
                                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                            )
                            .shadow(color: Color.black.opacity(0.12), radius: 6, y: 2)
                        }
                        .buttonStyle(.plain)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 8)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.snappy(duration: 0.24), value: showSync)
        .animation(.snappy(duration: 0.24), value: showJustSynced)
        .animation(.snappy(duration: 0.24), value: activeOverflowID)
    }
}

