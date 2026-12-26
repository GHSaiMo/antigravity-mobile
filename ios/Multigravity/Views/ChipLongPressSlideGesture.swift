import SwiftUI
import UIKit

/// Lightweight non-interactive UIView placed inside the exact overlay container of a SwiftUI
/// `.coordinateSpace(name:)` root so chips inside nested `ScrollView(.horizontal)` can resolve
/// their live frame on demand via `UIView.convert(_:to:)` without per-frame `.onGeometryChange`
/// updates during horizontal scrolling.
public struct CoordinateSpaceAnchorView: UIViewRepresentable {
    let onViewAttached: (UIView) -> Void

    public init(onViewAttached: @escaping (UIView) -> Void) {
        self.onViewAttached = onViewAttached
    }

    public func makeUIView(context: Context) -> AnchorUIView {
        let view = AnchorUIView()
        view.backgroundColor = .clear
        view.isUserInteractionEnabled = false
        view.onWindowAttached = onViewAttached
        onViewAttached(view)
        return view
    }

    public func updateUIView(_ uiView: AnchorUIView, context: Context) {
        uiView.onWindowAttached = onViewAttached
        if uiView.window != nil {
            onViewAttached(uiView)
        }
    }

    public static func dismantleUIView(_ uiView: AnchorUIView, coordinator: ()) {
        uiView.onWindowAttached = nil
    }

    public final class AnchorUIView: UIView {
        var onWindowAttached: ((UIView) -> Void)?

        public override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                onWindowAttached?(self)
            }
        }
    }
}

/// UIKit-backed tap + long-press-then-drag overlay for quick-action chips inside `ScrollView(.horizontal)`.
///
/// Unlike SwiftUI's `.gesture(LongPressGesture.sequenced(before: DragGesture(minimumDistance: 0)))`,
/// this lets the enclosing `UIScrollView`'s pan gesture win immediately whenever the user drags
/// horizontally across a chip, while preserving instant taps and continuous drag tracking once
/// the long-press threshold (`minimumPressDuration`) is reached.
public struct ChipLongPressSlideGestureOverlay: UIViewRepresentable {
    let isLongPressEnabled: Bool
    let isPanEnabled: Bool
    let deferPressFeedbackInScrollView: Bool
    let minimumPressDuration: TimeInterval
    let anchorRectProvider: () -> CGRect
    let coordinateSpaceViewProvider: (() -> UIView?)?
    let onHostViewAttached: ((UIView) -> Void)?
    let onLongPressAnchorResolved: ((CGRect) -> Void)?
    let onPressingChanged: (Bool) -> Void
    let onTap: () -> Void
    let onLongPressBegan: (CGPoint) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let onPanBegan: (() -> Void)?
    let onPanChanged: ((CGSize) -> Void)?
    let onPanEnded: ((CGSize) -> Void)?
    let onPanCancelled: (() -> Void)?

    public init(
        isLongPressEnabled: Bool = true,
        isPanEnabled: Bool = false,
        deferPressFeedbackInScrollView: Bool = false,
        minimumPressDuration: TimeInterval = 0.22,
        anchorRectProvider: @escaping () -> CGRect,
        coordinateSpaceViewProvider: (() -> UIView?)? = nil,
        onHostViewAttached: ((UIView) -> Void)? = nil,
        onLongPressAnchorResolved: ((CGRect) -> Void)? = nil,
        onPressingChanged: @escaping (Bool) -> Void = { _ in },
        onTap: @escaping () -> Void,
        onLongPressBegan: @escaping (CGPoint) -> Void,
        onLongPressChanged: @escaping (CGPoint) -> Void,
        onLongPressEnded: @escaping () -> Void,
        onLongPressCancelled: @escaping () -> Void,
        onPanBegan: (() -> Void)? = nil,
        onPanChanged: ((CGSize) -> Void)? = nil,
        onPanEnded: ((CGSize) -> Void)? = nil,
        onPanCancelled: (() -> Void)? = nil
    ) {
        self.isLongPressEnabled = isLongPressEnabled
        self.isPanEnabled = isPanEnabled
        self.deferPressFeedbackInScrollView = deferPressFeedbackInScrollView
        self.minimumPressDuration = minimumPressDuration
        self.anchorRectProvider = anchorRectProvider
        self.coordinateSpaceViewProvider = coordinateSpaceViewProvider
        self.onHostViewAttached = onHostViewAttached
        self.onLongPressAnchorResolved = onLongPressAnchorResolved
        self.onPressingChanged = onPressingChanged
        self.onTap = onTap
        self.onLongPressBegan = onLongPressBegan
        self.onLongPressChanged = onLongPressChanged
        self.onLongPressEnded = onLongPressEnded
        self.onLongPressCancelled = onLongPressCancelled
        self.onPanBegan = onPanBegan
        self.onPanChanged = onPanChanged
        self.onPanEnded = onPanEnded
        self.onPanCancelled = onPanCancelled
    }

    public func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    public func makeUIView(context: Context) -> ChipGestureHostView {
        let view = ChipGestureHostView()
        view.backgroundColor = .clear
        view.isMultipleTouchEnabled = false
        view.deferPressFeedbackInScrollView = deferPressFeedbackInScrollView
        view.onPressingChanged = { pressing in
            context.coordinator.parent.onPressingChanged(pressing)
        }
        view.onWindowAttached = { hostView in
            context.coordinator.parent.onHostViewAttached?(hostView)
        }

        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tap.cancelsTouchesInView = false
        tap.delegate = context.coordinator

        let lp = UILongPressGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        lp.minimumPressDuration = minimumPressDuration
        lp.allowableMovement = 10
        lp.cancelsTouchesInView = false
        lp.delegate = context.coordinator
        lp.isEnabled = isLongPressEnabled

        let pan = UIPanGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handlePan(_:)))
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = false
        pan.delegate = context.coordinator
        pan.isEnabled = isPanEnabled

        view.addGestureRecognizer(tap)
        view.addGestureRecognizer(lp)
        view.addGestureRecognizer(pan)
        context.coordinator.hostView = view
        context.coordinator.tapRecognizer = tap
        context.coordinator.longPressRecognizer = lp
        context.coordinator.panRecognizer = pan
        return view
    }

    public func updateUIView(_ uiView: ChipGestureHostView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.hostView = uiView
        context.coordinator.longPressRecognizer?.isEnabled = isLongPressEnabled
        context.coordinator.longPressRecognizer?.minimumPressDuration = minimumPressDuration
        context.coordinator.panRecognizer?.isEnabled = isPanEnabled
        uiView.deferPressFeedbackInScrollView = deferPressFeedbackInScrollView
        uiView.onPressingChanged = { pressing in
            context.coordinator.parent.onPressingChanged(pressing)
        }
        uiView.onWindowAttached = { hostView in
            context.coordinator.parent.onHostViewAttached?(hostView)
        }
    }

    public final class ChipGestureHostView: UIView {
        var deferPressFeedbackInScrollView: Bool = false
        var onPressingChanged: ((Bool) -> Void)?
        var onWindowAttached: ((UIView) -> Void)?
        private var touchDownLocation: CGPoint?
        private var pendingPressWorkItem: DispatchWorkItem?
        private var isPressFeedbackActive: Bool = false
        private weak var lastReportedWindow: UIWindow?

        private func enclosingScrollView() -> UIScrollView? {
            var current = superview
            while let v = current {
                if let sv = v as? UIScrollView {
                    return sv
                }
                current = v.superview
            }
            return nil
        }

        func cancelPressFeedback() {
            pendingPressWorkItem?.cancel()
            pendingPressWorkItem = nil
            touchDownLocation = nil
            if isPressFeedbackActive {
                isPressFeedbackActive = false
                onPressingChanged?(false)
            }
        }

        public override func didMoveToWindow() {
            super.didMoveToWindow()
            if let win = window {
                if lastReportedWindow !== win {
                    lastReportedWindow = win
                    onWindowAttached?(self)
                }
            } else {
                cancelPressFeedback()
            }
        }

        public override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesBegan(touches, with: event)
            pendingPressWorkItem?.cancel()
            pendingPressWorkItem = nil
            touchDownLocation = touches.first?.location(in: self)

            if deferPressFeedbackInScrollView {
                // Skip press-scale SwiftUI invalidation while scrolling or during the initial
                // horizontal pan takeover window so dragging across a chip stays 120Hz jank-free.
                if let sv = enclosingScrollView(), sv.isDragging || sv.isDecelerating {
                    return
                }
                let work = DispatchWorkItem { [weak self] in
                    guard let self else { return }
                    self.pendingPressWorkItem = nil
                    guard self.touchDownLocation != nil else { return }
                    if let sv = self.enclosingScrollView(), sv.isDragging || sv.isDecelerating {
                        return
                    }
                    if !self.isPressFeedbackActive {
                        self.isPressFeedbackActive = true
                        self.onPressingChanged?(true)
                    }
                }
                pendingPressWorkItem = work
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.055, execute: work)
            } else if !isPressFeedbackActive {
                isPressFeedbackActive = true
                onPressingChanged?(true)
            }
        }

        public override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesMoved(touches, with: event)
            guard pendingPressWorkItem != nil,
                  let down = touchDownLocation,
                  let current = touches.first?.location(in: self) else {
                return
            }
            if hypot(current.x - down.x, current.y - down.y) > 6 {
                pendingPressWorkItem?.cancel()
                pendingPressWorkItem = nil
            }
        }

        public override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesEnded(touches, with: event)
            cancelPressFeedback()
        }

        public override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesCancelled(touches, with: event)
            cancelPressFeedback()
        }
    }

    public final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var parent: ChipLongPressSlideGestureOverlay
        weak var hostView: ChipGestureHostView?
        weak var tapRecognizer: UITapGestureRecognizer?
        weak var longPressRecognizer: UILongPressGestureRecognizer?
        weak var panRecognizer: UIPanGestureRecognizer?
        private var isLongPressActive = false
        private var isPanActive = false

        init(parent: ChipLongPressSlideGestureOverlay) {
            self.parent = parent
        }

        private func enclosingScrollView(of view: UIView?) -> UIScrollView? {
            var current = view?.superview
            while let v = current {
                if let sv = v as? UIScrollView {
                    return sv
                }
                current = v.superview
            }
            return nil
        }

        private func resolveAnchorRect(for view: UIView?) -> CGRect? {
            guard let view,
                  let rootView = parent.coordinateSpaceViewProvider?(),
                  view.window != nil,
                  rootView.window != nil else {
                return nil
            }
            let r = view.convert(view.bounds, to: rootView)
            return CGRect(
                x: r.origin.x.rounded(),
                y: r.origin.y.rounded(),
                width: r.size.width.rounded(),
                height: r.size.height.rounded()
            )
        }

        private func rootPoint(from recognizer: UIGestureRecognizer) -> CGPoint {
            if let rootView = parent.coordinateSpaceViewProvider?(),
               recognizer.view?.window != nil,
               rootView.window != nil {
                return recognizer.location(in: rootView)
            }
            let local = recognizer.location(in: recognizer.view)
            let anchor = parent.anchorRectProvider()
            return CGPoint(x: anchor.minX + local.x, y: anchor.minY + local.y)
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            guard recognizer.state == .ended, !isLongPressActive, !isPanActive else { return }
            hostView?.cancelPressFeedback()
            parent.onTap()
        }

        @objc func handlePan(_ recognizer: UIPanGestureRecognizer) {
            let coordinateView = recognizer.view?.window ?? recognizer.view
            let raw = recognizer.translation(in: coordinateView)
            let translation = CGSize(width: raw.x, height: raw.y)
            switch recognizer.state {
            case .began:
                isPanActive = true
                hostView?.cancelPressFeedback()
                parent.onPanBegan?()
                parent.onPanChanged?(translation)
            case .changed:
                guard isPanActive else { return }
                parent.onPanChanged?(translation)
            case .ended:
                guard isPanActive else { return }
                isPanActive = false
                parent.onPanEnded?(translation)
            case .cancelled, .failed:
                guard isPanActive else { return }
                isPanActive = false
                parent.onPanCancelled?()
            default:
                break
            }
        }

        @objc func handleLongPress(_ recognizer: UILongPressGestureRecognizer) {
            switch recognizer.state {
            case .began:
                isLongPressActive = true
                hostView?.cancelPressFeedback()
                // Cancel any in-flight horizontal pan on the enclosing ScrollView so upward/sideways
                // dragging into the slide picker menu never jitters the chip strip.
                if let sv = enclosingScrollView(of: recognizer.view) {
                    let pan = sv.panGestureRecognizer
                    if pan.isEnabled {
                        pan.isEnabled = false
                        pan.isEnabled = true
                    }
                }
                if let resolved = resolveAnchorRect(for: recognizer.view) {
                    parent.onLongPressAnchorResolved?(resolved)
                }
                parent.onLongPressBegan(rootPoint(from: recognizer))
            case .changed:
                guard isLongPressActive else { return }
                parent.onLongPressChanged(rootPoint(from: recognizer))
            case .ended:
                guard isLongPressActive else { return }
                isLongPressActive = false
                parent.onLongPressEnded()
            case .cancelled, .failed:
                guard isLongPressActive else { return }
                isLongPressActive = false
                parent.onLongPressCancelled()
            default:
                break
            }
        }

        public func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer === longPressRecognizer {
                guard parent.isLongPressEnabled, !isPanActive else { return false }
                if let sv = enclosingScrollView(of: gestureRecognizer.view),
                   sv.isDragging || sv.isDecelerating {
                    return false
                }
            }
            if gestureRecognizer === panRecognizer {
                guard parent.isPanEnabled, !isLongPressActive else { return false }
            }
            return true
        }

        public func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            // Never let our tap, long-press, and reposition pan recognize simultaneously.
            let isOwnFirst = (gestureRecognizer === tapRecognizer
                || gestureRecognizer === longPressRecognizer
                || gestureRecognizer === panRecognizer)
            let isOwnSecond = (otherGestureRecognizer === tapRecognizer
                || otherGestureRecognizer === longPressRecognizer
                || otherGestureRecognizer === panRecognizer)
            if isOwnFirst && isOwnSecond {
                return false
            }
            // Cooperate with enclosing UIScrollView pan gesture so horizontal drags scroll freely
            // when our own reposition pan is disabled.
            if otherGestureRecognizer is UIPanGestureRecognizer, otherGestureRecognizer.view is UIScrollView {
                return !isLongPressActive && !isPanActive
            }
            return false
        }
    }
}
