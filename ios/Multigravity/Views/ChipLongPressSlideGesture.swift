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
    let minimumPressDuration: TimeInterval
    let anchorRectProvider: () -> CGRect
    let onPressingChanged: (Bool) -> Void
    let onTap: () -> Void
    let onLongPressBegan: (CGPoint) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void

    public init(
        isLongPressEnabled: Bool = true,
        minimumPressDuration: TimeInterval = 0.22,
        anchorRectProvider: @escaping () -> CGRect,
        onPressingChanged: @escaping (Bool) -> Void = { _ in },
        onTap: @escaping () -> Void,
        onLongPressBegan: @escaping (CGPoint) -> Void,
        onLongPressChanged: @escaping (CGPoint) -> Void,
        onLongPressEnded: @escaping () -> Void,
        onLongPressCancelled: @escaping () -> Void
    ) {
        self.isLongPressEnabled = isLongPressEnabled
        self.minimumPressDuration = minimumPressDuration
        self.anchorRectProvider = anchorRectProvider
        self.onPressingChanged = onPressingChanged
        self.onTap = onTap
        self.onLongPressBegan = onLongPressBegan
        self.onLongPressChanged = onLongPressChanged
        self.onLongPressEnded = onLongPressEnded
        self.onLongPressCancelled = onLongPressCancelled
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

        view.addGestureRecognizer(tap)
        view.addGestureRecognizer(lp)
        context.coordinator.tapRecognizer = tap
        context.coordinator.longPressRecognizer = lp
        return view
    }

    public func updateUIView(_ uiView: ChipGestureHostView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.longPressRecognizer?.isEnabled = isLongPressEnabled
        context.coordinator.longPressRecognizer?.minimumPressDuration = minimumPressDuration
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
        private var isLongPressActive = false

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
            guard recognizer.state == .ended, !isLongPressActive else { return }
            parent.onPressingChanged(false)
            parent.onTap()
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
                guard parent.isLongPressEnabled else { return false }
                if let sv = enclosingScrollView(of: gestureRecognizer.view),
                   sv.isDragging || sv.isDecelerating {
                    return false
                }
            }
            return true
        }

        public func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            // Never let our tap and long-press recognize simultaneously.
            if (gestureRecognizer === tapRecognizer && otherGestureRecognizer === longPressRecognizer) ||
                (gestureRecognizer === longPressRecognizer && otherGestureRecognizer === tapRecognizer) {
                return false
            }
            // Cooperate with enclosing UIScrollView pan gesture so horizontal drags scroll freely.
            if otherGestureRecognizer is UIPanGestureRecognizer, otherGestureRecognizer.view is UIScrollView {
                return !isLongPressActive
            }
            return false
        }
    }
}
