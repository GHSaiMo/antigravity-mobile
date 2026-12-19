import SwiftUI
import UIKit

/// UIKit-backed tap + long-press-then-drag overlay for quick-action chips inside `ScrollView(.horizontal)`.
///
/// Unlike SwiftUI's `.gesture(LongPressGesture.sequenced(before: DragGesture(minimumDistance: 0)))`,
/// this lets the enclosing `UIScrollView`'s pan gesture win immediately whenever the user drags
/// horizontally across a chip, while preserving instant taps and continuous drag tracking once
/// the long-press threshold (`minimumPressDuration`) is reached.
public struct ChipLongPressSlideGestureOverlay: UIViewRepresentable {
    let isLongPressEnabled: Bool
    let isPanEnabled: Bool
    let minimumPressDuration: TimeInterval
    let anchorRectProvider: () -> CGRect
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
        minimumPressDuration: TimeInterval = 0.22,
        anchorRectProvider: @escaping () -> CGRect,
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
        self.minimumPressDuration = minimumPressDuration
        self.anchorRectProvider = anchorRectProvider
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
        view.onPressingChanged = { pressing in
            context.coordinator.parent.onPressingChanged(pressing)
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
        context.coordinator.tapRecognizer = tap
        context.coordinator.longPressRecognizer = lp
        context.coordinator.panRecognizer = pan
        return view
    }

    public func updateUIView(_ uiView: ChipGestureHostView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.longPressRecognizer?.isEnabled = isLongPressEnabled
        context.coordinator.longPressRecognizer?.minimumPressDuration = minimumPressDuration
        context.coordinator.panRecognizer?.isEnabled = isPanEnabled
        uiView.onPressingChanged = { pressing in
            context.coordinator.parent.onPressingChanged(pressing)
        }
    }

    public final class ChipGestureHostView: UIView {
        var onPressingChanged: ((Bool) -> Void)?

        public override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesBegan(touches, with: event)
            onPressingChanged?(true)
        }

        public override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesEnded(touches, with: event)
            onPressingChanged?(false)
        }

        public override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
            super.touchesCancelled(touches, with: event)
            onPressingChanged?(false)
        }
    }

    public final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var parent: ChipLongPressSlideGestureOverlay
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

        private func rootPoint(from recognizer: UIGestureRecognizer) -> CGPoint {
            let local = recognizer.location(in: recognizer.view)
            let anchor = parent.anchorRectProvider()
            return CGPoint(x: anchor.minX + local.x, y: anchor.minY + local.y)
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            guard recognizer.state == .ended, !isLongPressActive, !isPanActive else { return }
            parent.onPressingChanged(false)
            parent.onTap()
        }

        @objc func handlePan(_ recognizer: UIPanGestureRecognizer) {
            let coordinateView = recognizer.view?.window ?? recognizer.view
            let raw = recognizer.translation(in: coordinateView)
            let translation = CGSize(width: raw.x, height: raw.y)
            switch recognizer.state {
            case .began:
                isPanActive = true
                parent.onPressingChanged(false)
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
                parent.onPressingChanged(false)
                // Cancel any in-flight horizontal pan on the enclosing ScrollView so upward/sideways
                // dragging into the slide picker menu never jitters the chip strip.
                if let sv = enclosingScrollView(of: recognizer.view) {
                    let pan = sv.panGestureRecognizer
                    if pan.isEnabled {
                        pan.isEnabled = false
                        pan.isEnabled = true
                    }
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
