import SwiftUI
import UIKit
import ObjectiveC.runtime

// MARK: - iPhone Duo / Vertical-Bar Pop Workaround

/// Workaround for an iOS 27.x UIKit `_UINavigationParallaxTransition` layout non-convergence loop
/// observed on iPhone Duo (`iPhone19,4`) when popping back into a compact `NavigationStack`:
/// UIKit's Solarium pre-layout (`[toCardView layoutIfNeeded]`) shifts the incoming card off-screen
/// and back before freezing `safeAreaInsets`, flipping `_verticalBarEligibleEdges` (`10 -> 2 -> 10`)
/// and spinning `CA::Layer::update_if_needed_` at 100% CPU until Watchdog/user SIGKILL.
///
/// Wrapping programmatic pops in SwiftUI's public `Transaction(disablesAnimations = true)` on
/// iPhone Duo (or any iOS 27.1+ portrait window with an active side vertical bar safe-area inset)
/// bypasses `_UINavigationParallaxTransition` cleanly without affecting regular iPhones or split mode.
enum NavigationPopWorkaround {
    private static let hardwareModelIdentifier: String = {
        #if targetEnvironment(simulator)
        if let simModel = ProcessInfo.processInfo.environment["SIMULATOR_MODEL_IDENTIFIER"],
           !simModel.isEmpty {
            return simModel
        }
        #endif
        var sysinfo = utsname()
        uname(&sysinfo)
        let data = Data(bytes: &sysinfo.machine, count: Int(_SYS_NAMELEN))
        return String(bytes: data, encoding: .ascii)?
            .trimmingCharacters(in: .controlCharacters) ?? ""
    }()

    /// True on iPhone Duo (`iPhone19,4`) hardware or iPhone Duo Simulator.
    static let isPhoneDuoHardware: Bool = (hardwareModelIdentifier == "iPhone19,4")

    @MainActor
    private static func hasActivePortraitVerticalBarSafeAreaInset() -> Bool {
        guard #available(iOS 27.1, *) else { return false }
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let activeWindow = scenes
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)
            ?? scenes.flatMap(\.windows).first(where: \.isKeyWindow)
        guard let window = activeWindow else { return false }
        // In portrait, regular iPhones/iPads have zero horizontal safe-area insets;
        // iOS 27.1+ vertical side-bar windows (e.g. iPhone Duo outer screen) reserve ~84pt on one side.
        guard window.bounds.height > window.bounds.width else { return false }
        return max(window.safeAreaInsets.left, window.safeAreaInsets.right) >= 60
    }

    @MainActor
    static func shouldDisableAnimatedPop(usesSplitLayout: Bool) -> Bool {
        guard !usesSplitLayout else { return false }
        guard #available(iOS 27.0, *) else { return false }
        return isPhoneDuoHardware || hasActivePortraitVerticalBarSafeAreaInset()
    }

    @MainActor
    static func performPop(usesSplitLayout: Bool, _ action: () -> Void) {
        if shouldDisableAnimatedPop(usesSplitLayout: usesSplitLayout) {
            var transaction = Transaction()
            transaction.disablesAnimations = true
            withTransaction(transaction) {
                action()
            }
        } else {
            action()
        }
    }
}

// MARK: - Interactive Swipe-Back Support

private var systemEdgePopDelegateKey: UInt8 = 0
private var systemContentPopDelegateKey: UInt8 = 0

private final class WeakGestureDelegateBox: NSObject {
    weak var delegate: UIGestureRecognizerDelegate?

    init(_ delegate: UIGestureRecognizerDelegate) {
        self.delegate = delegate
    }
}

final class SwipeBackHookView: UIView {
    weak var coordinator: SwipeBackEnabler.Coordinator?
    var isSplitDetail: Bool = false
    var onPushTransitionComplete: (() -> Void)?
    private var hasNotifiedPushComplete = false
    private var isConfigureScheduled = false
    
    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            configure()
            observePushTransitionIfNeeded()
        }
    }
    
    override func didMoveToSuperview() {
        super.didMoveToSuperview()
        if superview != nil {
            configure()
        }
    }

    private func observePushTransitionIfNeeded() {
        guard !hasNotifiedPushComplete, onPushTransitionComplete != nil else { return }
        if let tc = nearestViewController?.transitionCoordinator ?? nearestNavigationController?.transitionCoordinator {
            hasNotifiedPushComplete = true
            tc.animate(alongsideTransition: nil) { [weak self] context in
                guard !context.isCancelled else { return }
                DispatchQueue.main.async {
                    self?.onPushTransitionComplete?()
                }
            }
            return
        }
        // If SwiftUI attaches the view 1 tick before UIKit wires the transitionCoordinator, re-check once on next main turn.
        DispatchQueue.main.async { [weak self] in
            guard let self, !self.hasNotifiedPushComplete, self.window != nil, self.onPushTransitionComplete != nil else { return }
            self.hasNotifiedPushComplete = true
            if let tc = self.nearestViewController?.transitionCoordinator ?? self.nearestNavigationController?.transitionCoordinator {
                tc.animate(alongsideTransition: nil) { [weak self] context in
                    guard !context.isCancelled else { return }
                    DispatchQueue.main.async {
                        self?.onPushTransitionComplete?()
                    }
                }
            } else if self.isSplitDetail {
                self.onPushTransitionComplete?()
            } else {
                // Fallback for non-split push without an exposed coordinator: wait for standard 0.36s push curve.
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.36) { [weak self] in
                    self?.onPushTransitionComplete?()
                }
            }
        }
    }
    
    func configure() {
        // In iPad split detail mode the chat sits at the root of its own NavigationStack
        // (no back button and no interactive pop stack), so skip UIKit navBar/gesture mutations
        // that can contend with SwiftUI's NavigationRequestObserver during split column switches.
        guard !isSplitDetail else { return }
        guard !isConfigureScheduled else { return }
        isConfigureScheduled = true
        // Coalesce UIKit navigationBar / gesture-delegate updates onto the next main runloop turn
        // so updateUIView never mutates UINavigationItem synchronously inside SwiftUI's NavigationRequestObserver pass.
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.isConfigureScheduled = false
            guard self.window != nil,
                  let nav = self.nearestNavigationController,
                  let coordinator = self.coordinator else { return }
            coordinator.navigationController = nav
            coordinator.hostView = self
            guard nav.topViewController === self.nearestViewController else { return }
            if let tc = nav.transitionCoordinator {
                tc.animate(alongsideTransition: nil) { [weak self] _ in
                    self?.configure()
                }
                return
            }
            self.install(on: nav, coordinator: coordinator)
            if let topVC = self.nearestViewController {
                if !topVC.navigationItem.hidesBackButton {
                    topVC.navigationItem.hidesBackButton = true
                }
                if let topItem = topVC.navigationController?.navigationBar.topItem, !topItem.hidesBackButton {
                    topItem.hidesBackButton = true
                }
            }
        }
    }

    private func install(on nav: UINavigationController, coordinator: SwipeBackEnabler.Coordinator) {
        if let edgePop = nav.interactivePopGestureRecognizer {
            if let current = edgePop.delegate, current !== coordinator {
                if !(current is SwipeBackEnabler.Coordinator) {
                    objc_setAssociatedObject(
                        nav,
                        &systemEdgePopDelegateKey,
                        WeakGestureDelegateBox(current),
                        .OBJC_ASSOCIATION_RETAIN_NONATOMIC
                    )
                }
                coordinator.previousEdgeDelegate = current
            }
            edgePop.isEnabled = true
            edgePop.delegate = coordinator
        }

        if #available(iOS 26.0, *), let contentPop = nav.interactiveContentPopGestureRecognizer {
            if let current = contentPop.delegate, current !== coordinator {
                if !(current is SwipeBackEnabler.Coordinator) {
                    objc_setAssociatedObject(
                        nav,
                        &systemContentPopDelegateKey,
                        WeakGestureDelegateBox(current),
                        .OBJC_ASSOCIATION_RETAIN_NONATOMIC
                    )
                }
                coordinator.previousContentDelegate = current
            }
            contentPop.isEnabled = true
            contentPop.delegate = coordinator
        }
    }
}

struct SwipeBackEnabler: UIViewRepresentable {
    var isDisabled: Bool = false
    var isSplitDetail: Bool = false
    var onPushTransitionComplete: (() -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }
    
    func makeUIView(context: Context) -> SwipeBackHookView {
        let view = SwipeBackHookView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        context.coordinator.isDisabled = isDisabled
        view.coordinator = context.coordinator
        view.isSplitDetail = isSplitDetail
        view.onPushTransitionComplete = onPushTransitionComplete
        DispatchQueue.main.async {
            view.configure()
        }
        return view
    }
    
    func updateUIView(_ uiView: SwipeBackHookView, context: Context) {
        context.coordinator.isDisabled = isDisabled
        uiView.coordinator = context.coordinator
        uiView.isSplitDetail = isSplitDetail
        uiView.onPushTransitionComplete = onPushTransitionComplete
        guard !isSplitDetail else { return }
        if let nav = context.coordinator.navigationController {
            guard nav.topViewController === uiView.nearestViewController,
                  nav.transitionCoordinator == nil else { return }
            let edgeNeedsFix = nav.interactivePopGestureRecognizer?.delegate !== context.coordinator
                || nav.interactivePopGestureRecognizer?.isEnabled != true
            let contentNeedsFix: Bool
            if #available(iOS 26.0, *) {
                contentNeedsFix = nav.interactiveContentPopGestureRecognizer?.delegate !== context.coordinator
                    || nav.interactiveContentPopGestureRecognizer?.isEnabled != true
            } else {
                contentNeedsFix = false
            }
            if edgeNeedsFix || contentNeedsFix {
                uiView.configure()
            }
        } else {
            uiView.configure()
        }
    }

    static func dismantleUIView(_ uiView: SwipeBackHookView, coordinator: Coordinator) {
        guard let nav = coordinator.navigationController else { return }
        if let edgePop = nav.interactivePopGestureRecognizer, edgePop.delegate === coordinator {
            edgePop.delegate = resolvedRestoreDelegate(
                previous: coordinator.previousEdgeDelegate,
                excluding: coordinator,
                systemKey: &systemEdgePopDelegateKey,
                on: nav
            )
        }
        if #available(iOS 26.0, *), let contentPop = nav.interactiveContentPopGestureRecognizer, contentPop.delegate === coordinator {
            contentPop.delegate = resolvedRestoreDelegate(
                previous: coordinator.previousContentDelegate,
                excluding: coordinator,
                systemKey: &systemContentPopDelegateKey,
                on: nav
            )
        }
    }

    private static func resolvedRestoreDelegate(
        previous: UIGestureRecognizerDelegate?,
        excluding coordinator: Coordinator,
        systemKey: UnsafeRawPointer,
        on nav: UINavigationController
    ) -> UIGestureRecognizerDelegate? {
        let systemDelegate = (objc_getAssociatedObject(nav, systemKey) as? WeakGestureDelegateBox)?.delegate
        guard let previous, previous !== coordinator else {
            return systemDelegate
        }
        if let prevCoord = previous as? Coordinator, prevCoord.hostView?.window == nil {
            return systemDelegate
        }
        return previous
    }
    
    class Coordinator: NSObject, UIGestureRecognizerDelegate {
        /// Comfortable leading-edge hit zone (pt) for iOS 26/27 `interactiveContentPopGestureRecognizer`.
        /// On iOS 26/27, `interactivePopGestureRecognizer` only activates at the extreme bezel (~0-5pt),
        /// while touches at ~6-36pt fall through to `interactiveContentPopGestureRecognizer`.
        /// Scoping content-pop to the leading edge preserves mid-screen horizontal gestures (carousels,
        /// code/table scroll views, long-press slide pickers, and angled vertical chat scrolling).
        private static let leadingEdgeWidth: CGFloat = 36

        weak var navigationController: UINavigationController?
        weak var hostView: SwipeBackHookView?
        weak var previousEdgeDelegate: UIGestureRecognizerDelegate?
        weak var previousContentDelegate: UIGestureRecognizerDelegate?
        var isDisabled: Bool = false
        private var contentTouchDownTime: CFTimeInterval = 0

        private func isContentPop(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            if #available(iOS 26.0, *) {
                return gestureRecognizer === navigationController?.interactiveContentPopGestureRecognizer
            }
            return false
        }

        private func isSiblingPop(_ other: UIGestureRecognizer, of gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let nav = navigationController else { return false }
            if other === nav.interactivePopGestureRecognizer && other !== gestureRecognizer {
                return true
            }
            if #available(iOS 26.0, *), other === nav.interactiveContentPopGestureRecognizer && other !== gestureRecognizer {
                return true
            }
            return false
        }

        private func hasBlockingInteractiveContainer(at point: CGPoint, in rootView: UIView) -> Bool {
            var current: UIView? = rootView.hitTest(point, with: nil)
            while let view = current, view !== rootView {
                if view is UITextView || view is UITextField || view is UISlider || view is UISwitch {
                    return true
                }
                let className = String(describing: type(of: view))
                if className.contains("WKWebView") || className.contains("WKContentView") {
                    return true
                }
                if let scrollView = view as? UIScrollView, scrollView.isScrollEnabled {
                    let canScrollHorizontally = scrollView.contentSize.width > scrollView.bounds.width + 1
                    let minOffsetX = -scrollView.adjustedContentInset.left
                    if canScrollHorizontally && scrollView.contentOffset.x > minOffsetX + 1 {
                        return true
                    }
                }
                current = view.superview
            }
            return false
        }

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
            guard !isDisabled,
                  let nav = navigationController,
                  nav.viewControllers.count > 1 else {
                return false
            }
            if isContentPop(gestureRecognizer) {
                let loc = touch.location(in: nav.view)
                let isRTL = nav.view.effectiveUserInterfaceLayoutDirection == .rightToLeft
                let leadingDistance = isRTL ? (nav.view.bounds.width - loc.x) : loc.x
                guard leadingDistance >= 0, leadingDistance <= Self.leadingEdgeWidth else {
                    return false
                }
                if nav.navigationBar.frame.contains(loc) {
                    return false
                }
                if hasBlockingInteractiveContainer(at: loc, in: nav.view) {
                    return false
                }
                contentTouchDownTime = CACurrentMediaTime()
            }
            return true
        }
        
        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard !isDisabled,
                  let nav = navigationController,
                  nav.viewControllers.count > 1,
                  nav.transitionCoordinator == nil else {
                return false
            }
            if isContentPop(gestureRecognizer),
               contentTouchDownTime > 0,
               CACurrentMediaTime() - contentTouchDownTime > 0.25 {
                // Ignore long-press-then-drag gestures (e.g. slide pickers or context menus near the left edge).
                return false
            }
            if let pan = gestureRecognizer as? UIPanGestureRecognizer {
                let isRTL = nav.view.effectiveUserInterfaceLayoutDirection == .rightToLeft
                let velocity = pan.velocity(in: nav.view)
                // Avoid triggering interactive pop during vertical chat scrolling near the left edge.
                if velocity != .zero {
                    let forwardVelocity = isRTL ? -velocity.x : velocity.x
                    if forwardVelocity <= 0 || abs(velocity.y) > forwardVelocity * 1.2 {
                        return false
                    }
                } else {
                    let translation = pan.translation(in: nav.view)
                    if translation != .zero {
                        let forwardTranslation = isRTL ? -translation.x : translation.x
                        if forwardTranslation <= 0 || abs(translation.y) > forwardTranslation * 1.2 {
                            return false
                        }
                    }
                }
            }
            return true
        }
        
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            if isSiblingPop(otherGestureRecognizer, of: gestureRecognizer) {
                return false
            }
            // Prevent UIScrollView from scrolling concurrently while an interactive pop is active.
            if otherGestureRecognizer is UIPanGestureRecognizer && otherGestureRecognizer.view is UIScrollView {
                return false
            }
            // Allow SwiftUI's internal responder/relationship recognizers (notably UIKitResponderGestureRecognizer,
            // which enters .began on touch-down before edge/content pop crosses its pan threshold).
            // Returning false unconditionally blocks interactive pop from starting on iOS 26/27.
            return true
        }

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldBeRequiredToFailBy otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            guard otherGestureRecognizer is UIPanGestureRecognizer,
                  let scrollView = otherGestureRecognizer.view as? UIScrollView else {
                return false
            }
            if !isContentPop(gestureRecognizer) {
                return true
            }
            let canScrollHorizontally = scrollView.contentSize.width > scrollView.bounds.width + 1
            return !canScrollHorizontally
        }
    }
}

private extension UIView {
    var nearestViewController: UIViewController? {
        var responder: UIResponder? = self
        while let next = responder?.next {
            if let vc = next as? UIViewController {
                return vc
            }
            responder = next
        }
        return nil
    }
    
    var nearestNavigationController: UINavigationController? {
        var responder: UIResponder? = self
        while let next = responder?.next {
            if let nav = next as? UINavigationController {
                return nav
            }
            if let vc = next as? UIViewController, let nav = vc.navigationController {
                return nav
            }
            responder = next
        }
        return nil
    }
}
