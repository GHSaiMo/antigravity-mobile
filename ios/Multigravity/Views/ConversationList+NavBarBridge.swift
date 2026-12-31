import AVFoundation
import Observation
import QuartzCore
import SwiftUI



extension UIColor {
    static var systemSlateGrayCompatible: UIColor {
        UIColor(red: 0.39, green: 0.45, blue: 0.55, alpha: 1.0)
    }
}

enum SwipeActionAdjuster {
    static let activateOnce: Void = {
        // Center swipe action button in card's vacated area by shifting 16pt (compensating for 16pt card margin).
        // Always add/replace `layoutSubviews` strictly on the target private swipe-action class via `class_addMethod`
        // so we NEVER mutate `UIButton.layoutSubviews` / `UIView.layoutSubviews` when the subclass inherits it
        // (on iOS 18, `UISwipeActionButton` inherits `layoutSubviews` directly from `UIButton`).
        if let dynamicCls = NSClassFromString("_UISwipeActionDynamicButtonView") {
            swizzleLayoutSubviews(on: dynamicCls)
        } else if let actionBtnCls = NSClassFromString("UISwipeActionButton") {
            swizzleLayoutSubviews(on: actionBtnCls)
        }
    }()

    private static func swizzleLayoutSubviews(on targetClass: AnyClass) {
        let selector = #selector(UIView.layoutSubviews)
        guard let existingMethod = class_getInstanceMethod(targetClass, selector) else { return }
        let originalIMP = method_getImplementation(existingMethod)
        let typeEncoding = method_getTypeEncoding(existingMethod)

        typealias LayoutSubviewsIMP = @convention(c) (AnyObject, Selector) -> Void
        let originalFunc = unsafeBitCast(originalIMP, to: LayoutSubviewsIMP.self)

        let block: @convention(block) (UIView) -> Void = { view in
            originalFunc(view, selector)
            MainActor.assumeIsolated {
                guard view.isKind(of: targetClass) else { return }
                let offset = view.agy_computeSwipeButtonOffset()
                guard offset != 0 else { return }
                let targetTransform = CGAffineTransform(translationX: offset, y: 0)
                if view.transform != targetTransform {
                    view.transform = targetTransform
                }
            }
        }
        let newIMP = imp_implementationWithBlock(block)

        if !class_addMethod(targetClass, selector, newIMP, typeEncoding) {
            method_setImplementation(existingMethod, newIMP)
        }
    }
}

extension UIView {
    func agy_computeSwipeButtonOffset() -> CGFloat {
        // Find ancestor swipe PullView; never shift views outside a swipe-action container.
        var sawSwipeContainer = false
        var current: UIView? = self.superview
        while let v = current {
            // Layer 1: Check cellEdge property on pull view
            // UIRectEdge.left (2) -> leading (+16), UIRectEdge.right (8) -> trailing (-16)
            if v.responds(to: NSSelectorFromString("cellEdge")) {
                sawSwipeContainer = true
                if let edge = v.value(forKey: "cellEdge") as? UInt {
                    if edge == 2 {
                        return 16
                    } else if edge == 8 {
                        return -16
                    }
                }
            }
            
            // Layer 2: Check pull view frame relative to its superview / cell
            let className = String(describing: type(of: v))
            if className.contains("PullView") || className.contains("SwipeAction") {
                sawSwipeContainer = true
                if let parent = v.superview {
                    let midX = v.frame.midX
                    let parentMidX = parent.bounds.midX
                    if parentMidX > 0 {
                        return midX < parentMidX ? 16 : -16
                    }
                }
            }
            
            current = v.superview
        }
        
        // Layer 3: Window fallback only when confirmed inside a swipe-action container
        if sawSwipeContainer, let window = self.window {
            let midX = self.convert(self.bounds, to: window).midX
            let winMidX = window.bounds.midX
            if winMidX > 0 {
                return midX < winMidX ? 16 : -16
            }
        }
        
        return 0
    }
    
    var agy_nearestNavigationController: UINavigationController? {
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

    var agy_nearestViewController: UIViewController? {
        var responder: UIResponder? = self
        while let next = responder?.next {
            if let vc = next as? UIViewController {
                return vc
            }
            responder = next
        }
        return nil
    }
}

class NavigationBarTapGestureRecognizer: UITapGestureRecognizer {}
class NavigationBarLongPressGestureRecognizer: UILongPressGestureRecognizer {}
class NavigationBarHorizontalPanGestureRecognizer: UIPanGestureRecognizer {}

/// Dedicated touch target mounted directly inside the collapsed centered `[Host ▾]` principal title item.
/// On iOS 26/27 Liquid Glass navigation bars, empty/non-interactive bar areas pass touches through to the
/// underlying scroll view; hosting tap, 0.22s long-press-drag, and horizontal swipe recognizers directly
/// on an interactive UIView guarantees reliable hit-testing without interfering with expanded large titles.
final class CollapsedHostTitleGestureView: UIView {
    var onPressChanged: ((Bool) -> Void)?

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesBegan(touches, with: event)
        onPressChanged?(true)
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesEnded(touches, with: event)
        onPressChanged?(false)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesCancelled(touches, with: event)
        onPressChanged?(false)
    }
}

struct CollapsedHostTitleGestureOverlay: UIViewRepresentable {
    let isEnabled: Bool
    let onPressChanged: (Bool) -> Void
    let onTap: (CGRect, CGSize) -> Void
    let canBeginLongPress: () -> Bool
    let onLongPressBegan: (CGRect, CGSize) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let canHorizontalSwipe: () -> Bool
    let onHorizontalSwipe: (Int) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            onPressChanged: onPressChanged,
            onTap: onTap,
            canBeginLongPress: canBeginLongPress,
            onLongPressBegan: onLongPressBegan,
            onLongPressChanged: onLongPressChanged,
            onLongPressEnded: onLongPressEnded,
            onLongPressCancelled: onLongPressCancelled,
            canHorizontalSwipe: canHorizontalSwipe,
            onHorizontalSwipe: onHorizontalSwipe
        )
    }

    func makeUIView(context: Context) -> CollapsedHostTitleGestureView {
        let view = CollapsedHostTitleGestureView()
        view.backgroundColor = .clear
        view.isUserInteractionEnabled = isEnabled
        view.onPressChanged = onPressChanged

        let coordinator = context.coordinator

        let tap = UITapGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleTap(_:)))
        tap.cancelsTouchesInView = false
        tap.delegate = coordinator
        view.addGestureRecognizer(tap)

        let lp = UILongPressGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        lp.minimumPressDuration = 0.22
        lp.allowableMovement = 12
        lp.cancelsTouchesInView = true
        lp.delegate = coordinator
        view.addGestureRecognizer(lp)

        let pan = UIPanGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleHorizontalPan(_:)))
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = true
        pan.delegate = coordinator
        view.addGestureRecognizer(pan)

        coordinator.tapGesture = tap
        coordinator.longPressGesture = lp
        coordinator.panGesture = pan

        return view
    }

    func updateUIView(_ uiView: CollapsedHostTitleGestureView, context: Context) {
        let wasEnabled = uiView.isUserInteractionEnabled
        if wasEnabled != isEnabled {
            uiView.isUserInteractionEnabled = isEnabled
            if !isEnabled {
                DispatchQueue.main.async {
                    onPressChanged(false)
                }
            }
        }
        uiView.onPressChanged = onPressChanged
        context.coordinator.onPressChanged = onPressChanged
        context.coordinator.onTap = onTap
        context.coordinator.canBeginLongPress = canBeginLongPress
        context.coordinator.onLongPressBegan = onLongPressBegan
        context.coordinator.onLongPressChanged = onLongPressChanged
        context.coordinator.onLongPressEnded = onLongPressEnded
        context.coordinator.onLongPressCancelled = onLongPressCancelled
        context.coordinator.canHorizontalSwipe = canHorizontalSwipe
        context.coordinator.onHorizontalSwipe = onHorizontalSwipe
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        weak var tapGesture: UITapGestureRecognizer?
        weak var longPressGesture: UILongPressGestureRecognizer?
        weak var panGesture: UIPanGestureRecognizer?

        var onPressChanged: (Bool) -> Void
        var onTap: (CGRect, CGSize) -> Void
        var canBeginLongPress: () -> Bool
        var onLongPressBegan: (CGRect, CGSize) -> Void
        var onLongPressChanged: (CGPoint) -> Void
        var onLongPressEnded: () -> Void
        var onLongPressCancelled: () -> Void
        var canHorizontalSwipe: () -> Bool
        var onHorizontalSwipe: (Int) -> Void

        private var suppressNextTap = false
        private var hasTriggeredHorizontalSwitch = false

        init(
            onPressChanged: @escaping (Bool) -> Void,
            onTap: @escaping (CGRect, CGSize) -> Void,
            canBeginLongPress: @escaping () -> Bool,
            onLongPressBegan: @escaping (CGRect, CGSize) -> Void,
            onLongPressChanged: @escaping (CGPoint) -> Void,
            onLongPressEnded: @escaping () -> Void,
            onLongPressCancelled: @escaping () -> Void,
            canHorizontalSwipe: @escaping () -> Bool,
            onHorizontalSwipe: @escaping (Int) -> Void
        ) {
            self.onPressChanged = onPressChanged
            self.onTap = onTap
            self.canBeginLongPress = canBeginLongPress
            self.onLongPressBegan = onLongPressBegan
            self.onLongPressChanged = onLongPressChanged
            self.onLongPressEnded = onLongPressEnded
            self.onLongPressCancelled = onLongPressCancelled
            self.canHorizontalSwipe = canHorizontalSwipe
            self.onHorizontalSwipe = onHorizontalSwipe
        }

        @objc func handleTap(_ gesture: UITapGestureRecognizer) {
            guard gesture.state == .ended else { return }
            onPressChanged(false)
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            guard let view = gesture.view else { return }
            let window = view.window
            let windowSize = window?.bounds.size ?? view.bounds.size
            let anchorInWindow = view.convert(view.bounds, to: window)
            onTap(anchorInWindow, windowSize)
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            guard let view = gesture.view else { return }
            let window = view.window
            let pointInWindow = gesture.location(in: window)
            let windowSize = window?.bounds.size ?? view.bounds.size

            switch gesture.state {
            case .began:
                suppressNextTap = true
                onPressChanged(false)
                let anchorInWindow = view.convert(view.bounds, to: window)
                onLongPressBegan(anchorInWindow, windowSize)
            case .changed:
                onLongPressChanged(pointInWindow)
            case .ended:
                onLongPressEnded()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                onPressChanged(false)
                onLongPressCancelled()
                suppressNextTap = false
            default:
                break
            }
        }

        @objc func handleHorizontalPan(_ gesture: UIPanGestureRecognizer) {
            guard let view = gesture.view else { return }
            let tx = gesture.translation(in: view).x
            let vx = gesture.velocity(in: view).x

            switch gesture.state {
            case .began:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = true
                onPressChanged(false)
            case .changed:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 36 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
            case .ended:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 18 && abs(vx) >= 300 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
                hasTriggeredHorizontalSwitch = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = false
                onPressChanged(false)
            default:
                break
            }
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer === longPressGesture {
                return canBeginLongPress()
            }
            if gestureRecognizer === panGesture, let pan = gestureRecognizer as? UIPanGestureRecognizer {
                guard canHorizontalSwipe(), let view = pan.view else { return false }
                let vel = pan.velocity(in: view)
                let trans = pan.translation(in: view)
                let absVX = abs(vel.x)
                let absVY = abs(vel.y)
                if absVX > 10 || absVY > 10 {
                    return absVX > absVY * 1.4
                }
                return abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
            }
            return true
        }

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            if otherGestureRecognizer === tapGesture
                || otherGestureRecognizer === longPressGesture
                || otherGestureRecognizer === panGesture {
                return false
            }
            let otherName = String(describing: type(of: otherGestureRecognizer))
            if otherName.contains("ResponderGestureRecognizer") {
                return true
            }
            return false
        }
    }
}

final class NavigationBarHookView: UIView {
    weak var coordinator: NavigationBarTapHelper.Coordinator?
    private weak var observedNavBar: UINavigationBar?
    private var boundsObservation: NSKeyValueObservation?
    private var lastReportedCollapsed: Bool? = nil
    private var isConfigureScheduled: Bool = false
    private let collapseCoalescer = NextFrameCoalescer(minInterval: 0.08)
    var lastHandledScrollToTopToken: Int = 0
    var lastHandledScrollToTopAnimatedToken: Int = 0
    var lastHandledScrollToBottomToken: Int = 0
    
    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            configure()
        } else {
            collapseCoalescer.cancel()
            boundsObservation?.invalidate()
            boundsObservation = nil
            observedNavBar = nil
        }
    }
    
    override func didMoveToSuperview() {
        super.didMoveToSuperview()
        if superview != nil {
            configure()
        }
    }

    deinit {
        boundsObservation?.invalidate()
    }

    private func scheduleCollapseEvaluation(nav: UINavigationController, navBar: UINavigationBar) {
        // Frame-fence rapid UINavigationBar bounds changes (e.g. iOS 27 Liquid Glass `.searchable`
        // activation or slow TSan frames) via CADisplayLink so `.toolbar` / `glassEffect()` never
        // updates twice per frame.
        collapseCoalescer.schedule(debounce: 0.06) { [weak self, weak nav, weak navBar] in
            guard let self, let nav, let navBar else { return }
            self.evaluateCollapsedState(nav: nav, navBar: navBar)
        }
    }
    
    func configure() {
        if window != nil,
           let nav = agy_nearestNavigationController,
           let coordinator = self.coordinator,
           observedNavBar === nav.navigationBar,
           boundsObservation != nil,
           coordinator.hookView === self,
           coordinator.navigationController === nav {
            let recognizers = nav.navigationBar.gestureRecognizers ?? []
            let hasTap = recognizers.contains { ($0 is NavigationBarTapGestureRecognizer) && $0.delegate === coordinator }
            let hasLP = recognizers.contains { ($0 is NavigationBarLongPressGestureRecognizer) && $0.delegate === coordinator }
            let hasPan = recognizers.contains { ($0 is NavigationBarHorizontalPanGestureRecognizer) && $0.delegate === coordinator }
            if hasTap && hasLP && hasPan {
                return
            }
        }
        guard !isConfigureScheduled else { return }
        isConfigureScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            self.isConfigureScheduled = false
            guard let nav = self.agy_nearestNavigationController else { return }
            let navBar = nav.navigationBar
            let recognizers = navBar.gestureRecognizers ?? []
            guard let coordinator = self.coordinator else { return }
            coordinator.hookView = self
            coordinator.navigationController = nav

            let existingTap = recognizers.first(where: { $0 is NavigationBarTapGestureRecognizer })
            if existingTap?.delegate !== coordinator {
                if let old = existingTap { navBar.removeGestureRecognizer(old) }
                let tap = NavigationBarTapGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleTap))
                tap.cancelsTouchesInView = false
                tap.delegate = coordinator
                navBar.addGestureRecognizer(tap)
            }
            let existingLP = recognizers.first(where: { $0 is NavigationBarLongPressGestureRecognizer })
            if existingLP?.delegate !== coordinator {
                if let old = existingLP { navBar.removeGestureRecognizer(old) }
                let lp = NavigationBarLongPressGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleLongPress))
                lp.minimumPressDuration = 0.22
                lp.allowableMovement = 12
                lp.cancelsTouchesInView = true
                lp.delegate = coordinator
                navBar.addGestureRecognizer(lp)
            }
            let existingPan = recognizers.first(where: { $0 is NavigationBarHorizontalPanGestureRecognizer })
            if existingPan?.delegate !== coordinator {
                if let old = existingPan { navBar.removeGestureRecognizer(old) }
                let pan = NavigationBarHorizontalPanGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleHorizontalPan))
                pan.maximumNumberOfTouches = 1
                pan.cancelsTouchesInView = true
                pan.delegate = coordinator
                navBar.addGestureRecognizer(pan)
            }

            if self.observedNavBar !== navBar {
                self.boundsObservation?.invalidate()
                self.observedNavBar = navBar
                self.boundsObservation = navBar.observe(\.bounds, options: [.initial, .new]) { [weak self, weak nav] bar, _ in
                    guard let self, let nav else { return }
                    self.scheduleCollapseEvaluation(nav: nav, navBar: bar)
                }
            } else {
                self.scheduleCollapseEvaluation(nav: nav, navBar: navBar)
            }
        }
    }

    func scrollListToTopIfNeeded(token: Int, animated: Bool = false) {
        if animated {
            guard token != lastHandledScrollToTopAnimatedToken else { return }
            lastHandledScrollToTopAnimatedToken = token
        } else {
            guard token != lastHandledScrollToTopToken else { return }
            lastHandledScrollToTopToken = token
        }
        DispatchQueue.main.async { [weak self] in
            guard let self, let rootVC = self.agy_nearestViewController else { return }
            guard let scrollView = Self.findPrimaryScrollView(in: rootVC.view) else { return }
            let targetY = -scrollView.adjustedContentInset.top
            if scrollView.contentOffset.y > targetY + 1 {
                scrollView.setContentOffset(CGPoint(x: scrollView.contentOffset.x, y: targetY), animated: animated)
            }
        }
    }

    func scrollListToBottomIfNeeded(token: Int) {
        guard token != lastHandledScrollToBottomToken else { return }
        lastHandledScrollToBottomToken = token
        DispatchQueue.main.async { [weak self] in
            guard let self, let rootVC = self.agy_nearestViewController else { return }
            guard let scrollView = Self.findPrimaryScrollView(in: rootVC.view) else { return }
            let performJump: (Bool) -> Void = { animated in
                let minY = -scrollView.adjustedContentInset.top
                let maxY = max(minY, scrollView.contentSize.height + scrollView.adjustedContentInset.bottom - scrollView.bounds.height)
                if scrollView.contentOffset.y < maxY - 1 {
                    scrollView.setContentOffset(CGPoint(x: scrollView.contentOffset.x, y: maxY), animated: animated)
                }
            }
            performJump(true)
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.34) {
                performJump(false)
            }
        }
    }

    private func evaluateCollapsedState(nav: UINavigationController, navBar: UINavigationBar) {
        guard self.window != nil else { return }
        // Only track large-title collapse when the root list screen is the active top controller.
        let isRootTop = nav.viewControllers.count <= 1 || nav.topViewController === self.agy_nearestViewController
        guard isRootTop else { return }
        // Do not flip toolbar `.principal` collapse state mid-push/pop animation while UIKit is
        // morphing the navigation bar between inline ChatView and large-title ConversationListView.
        if let tc = nav.transitionCoordinator {
            tc.animate(alongsideTransition: nil) { [weak self, weak nav, weak navBar] _ in
                guard let self, let nav, let navBar else { return }
                self.scheduleCollapseEvaluation(nav: nav, navBar: navBar)
            }
            return
        }
        // Do not flip toolbar `.principal` collapse state while `.searchable` is actively presenting
        // or editing; iOS 27 Liquid Glass already drives the search bar / navigation bar chrome.
        if nav.topViewController?.navigationItem.searchController?.isActive == true {
            return
        }

        let rawHeight = navBar.bounds.height
        guard rawHeight > 1 else { return }

        let contentRowMaxY = navBar.agy_topContentRowMaxY()
        let effectiveHeight = navBar.agy_effectiveTitleBarHeight()
        let collapseEnter = max(58, contentRowMaxY + 4)
        let collapseExit = max(64, contentRowMaxY + 10)

        // Hysteresis thresholds between inline bar (~44–54pt) and expanded large title (~96–106pt),
        // excluding any embedded iOS 18 UISearchBar below the title row.
        let nextCollapsed: Bool
        if let prev = lastReportedCollapsed {
            if prev {
                nextCollapsed = effectiveHeight < collapseExit
            } else {
                nextCollapsed = effectiveHeight <= collapseEnter
            }
        } else {
            nextCollapsed = effectiveHeight <= collapseEnter
        }

        if nextCollapsed != lastReportedCollapsed {
            lastReportedCollapsed = nextCollapsed
            coordinator?.onTitleCollapsedChanged(nextCollapsed)
        }
        if let title = coordinator?.expectedLargeTitle {
            applyAdaptiveLargeTitle(to: navBar, title: title)
        }
    }

    private var lastAppliedLargeTitleKey: String = ""

    func applyAdaptiveLargeTitleIfNeeded(title: String) {
        DispatchQueue.main.async { [weak self] in
            guard let self, let navBar = self.agy_nearestNavigationController?.navigationBar else { return }
            self.applyAdaptiveLargeTitle(to: navBar, title: title)
        }
    }

    private static func adaptiveLargeTitleFontSize(for title: String, maxWidth: CGFloat) -> CGFloat {
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, maxWidth > 120 else { return 34 }
        let baseSize: CGFloat = 34
        let baseWidth = (trimmed as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: baseSize, weight: .bold)]).width
        if baseWidth <= maxWidth { return baseSize }
        var size = max(20, floor(baseSize * (maxWidth / max(baseWidth, 1))))
        while size > 20 {
            let w = (trimmed as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: size, weight: .bold)]).width
            if w <= maxWidth { break }
            size -= 1
        }
        return max(20, min(baseSize, size))
    }

    private func applyAdaptiveLargeTitle(to navBar: UINavigationBar, title: String) {
        let barW = navBar.bounds.width > 120 ? navBar.bounds.width : 390
        let maxTextW = max(180, barW - 38)
        let targetSize = Self.adaptiveLargeTitleFontSize(for: title, maxWidth: maxTextW)
        let key = "\(title)|\(Int(barW))|\(Int(targetSize))"
        if key != lastAppliedLargeTitleKey {
            lastAppliedLargeTitleKey = key
            let font = UIFont.systemFont(ofSize: targetSize, weight: .bold)
            let applyToAppearance: (UINavigationBarAppearance) -> UINavigationBarAppearance = { base in
                let copy = base.copy()
                var attrs = copy.largeTitleTextAttributes
                attrs[.font] = font
                copy.largeTitleTextAttributes = attrs
                return copy
            }
            navBar.standardAppearance = applyToAppearance(navBar.standardAppearance)
            if let scrollEdge = navBar.scrollEdgeAppearance {
                navBar.scrollEdgeAppearance = applyToAppearance(scrollEdge)
            } else {
                let fresh = UINavigationBarAppearance()
                fresh.configureWithTransparentBackground()
                fresh.largeTitleTextAttributes = [.font: font]
                navBar.scrollEdgeAppearance = fresh
            }
            if let topItem = navBar.topItem {
                if let itemStd = topItem.standardAppearance { topItem.standardAppearance = applyToAppearance(itemStd) }
                if let itemScroll = topItem.scrollEdgeAppearance { topItem.scrollEdgeAppearance = applyToAppearance(itemScroll) }
            }
        }
        Self.tuneLargeTitleLabels(in: navBar, targetTitle: title, targetSize: targetSize)
    }

    private static func tuneLargeTitleLabels(in view: UIView, targetTitle: String, targetSize: CGFloat, insideLarge: Bool = false) {
        let cls = NSStringFromClass(type(of: view))
        let inLarge = insideLarge || cls.contains("NavigationBarLargeTitleView")
        if let label = view as? UILabel,
           let txt = label.text?.trimmingCharacters(in: .whitespacesAndNewlines),
           !txt.isEmpty,
           (inLarge || txt == targetTitle) {
            if abs(label.font.pointSize - targetSize) > 0.5 {
                label.font = UIFont.systemFont(ofSize: targetSize, weight: .bold)
            }
            label.adjustsFontSizeToFitWidth = true
            label.minimumScaleFactor = 0.62
            label.allowsDefaultTighteningForTruncation = true
        }
        for sub in view.subviews {
            tuneLargeTitleLabels(in: sub, targetTitle: targetTitle, targetSize: targetSize, insideLarge: inLarge)
        }
    }

    private static func findPrimaryScrollView(in view: UIView) -> UIScrollView? {
        if let scroll = view as? UIScrollView,
           scroll.isScrollEnabled,
           scroll.bounds.height > 120 {
            return scroll
        }
        for sub in view.subviews {
            if let found = findPrimaryScrollView(in: sub) {
                return found
            }
        }
        return nil
    }
}

struct NavigationBarTapHelper: UIViewRepresentable {
    let expectedLargeTitle: String
    let scrollToTopToken: Int
    let scrollToTopAnimatedToken: Int
    let scrollToBottomToken: Int
    let onTap: () -> Void
    let canOpenTitleDropdown: () -> Bool
    let onTitleTap: (CGRect, CGSize, CGRect) -> Void
    let canBeginLongPress: () -> Bool
    let onLongPressBegan: (CGRect, CGSize, CGRect, Bool) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let canHorizontalSwipe: () -> Bool
    let onHorizontalSwipe: (Int) -> Void
    let onTitleCollapsedChanged: (Bool) -> Void
    
    func makeCoordinator() -> Coordinator {
        Coordinator(
            expectedLargeTitle: expectedLargeTitle,
            onTap: onTap,
            canOpenTitleDropdown: canOpenTitleDropdown,
            onTitleTap: onTitleTap,
            canBeginLongPress: canBeginLongPress,
            onLongPressBegan: onLongPressBegan,
            onLongPressChanged: onLongPressChanged,
            onLongPressEnded: onLongPressEnded,
            onLongPressCancelled: onLongPressCancelled,
            canHorizontalSwipe: canHorizontalSwipe,
            onHorizontalSwipe: onHorizontalSwipe,
            onTitleCollapsedChanged: onTitleCollapsedChanged
        )
    }
    
    func makeUIView(context: Context) -> NavigationBarHookView {
        let view = NavigationBarHookView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        view.lastHandledScrollToTopToken = scrollToTopToken
        view.lastHandledScrollToTopAnimatedToken = scrollToTopAnimatedToken
        view.lastHandledScrollToBottomToken = scrollToBottomToken
        return view
    }
    
    func updateUIView(_ uiView: NavigationBarHookView, context: Context) {
        context.coordinator.expectedLargeTitle = expectedLargeTitle
        context.coordinator.onTap = onTap
        context.coordinator.canOpenTitleDropdown = canOpenTitleDropdown
        context.coordinator.onTitleTap = onTitleTap
        context.coordinator.canBeginLongPress = canBeginLongPress
        context.coordinator.onLongPressBegan = onLongPressBegan
        context.coordinator.onLongPressChanged = onLongPressChanged
        context.coordinator.onLongPressEnded = onLongPressEnded
        context.coordinator.onLongPressCancelled = onLongPressCancelled
        context.coordinator.canHorizontalSwipe = canHorizontalSwipe
        context.coordinator.onHorizontalSwipe = onHorizontalSwipe
        context.coordinator.onTitleCollapsedChanged = onTitleCollapsedChanged
        uiView.coordinator = context.coordinator
        uiView.configure()
        uiView.applyAdaptiveLargeTitleIfNeeded(title: expectedLargeTitle)
        uiView.scrollListToTopIfNeeded(token: scrollToTopToken, animated: false)
        uiView.scrollListToTopIfNeeded(token: scrollToTopAnimatedToken, animated: true)
        uiView.scrollListToBottomIfNeeded(token: scrollToBottomToken)
    }
    
    class Coordinator: NSObject, UIGestureRecognizerDelegate {
        weak var hookView: NavigationBarHookView?
        weak var navigationController: UINavigationController?

        var expectedLargeTitle: String
        var onTap: () -> Void
        var canOpenTitleDropdown: () -> Bool
        var onTitleTap: (CGRect, CGSize, CGRect) -> Void
        var canBeginLongPress: () -> Bool
        var onLongPressBegan: (CGRect, CGSize, CGRect, Bool) -> Void
        var onLongPressChanged: (CGPoint) -> Void
        var onLongPressEnded: () -> Void
        var onLongPressCancelled: () -> Void
        var canHorizontalSwipe: () -> Bool
        var onHorizontalSwipe: (Int) -> Void
        var onTitleCollapsedChanged: (Bool) -> Void

        private var suppressNextTap = false
        private var hasTriggeredHorizontalSwitch = false

        init(
            expectedLargeTitle: String,
            onTap: @escaping () -> Void,
            canOpenTitleDropdown: @escaping () -> Bool,
            onTitleTap: @escaping (CGRect, CGSize, CGRect) -> Void,
            canBeginLongPress: @escaping () -> Bool,
            onLongPressBegan: @escaping (CGRect, CGSize, CGRect, Bool) -> Void,
            onLongPressChanged: @escaping (CGPoint) -> Void,
            onLongPressEnded: @escaping () -> Void,
            onLongPressCancelled: @escaping () -> Void,
            canHorizontalSwipe: @escaping () -> Bool,
            onHorizontalSwipe: @escaping (Int) -> Void,
            onTitleCollapsedChanged: @escaping (Bool) -> Void
        ) {
            self.expectedLargeTitle = expectedLargeTitle
            self.onTap = onTap
            self.canOpenTitleDropdown = canOpenTitleDropdown
            self.onTitleTap = onTitleTap
            self.canBeginLongPress = canBeginLongPress
            self.onLongPressBegan = onLongPressBegan
            self.onLongPressChanged = onLongPressChanged
            self.onLongPressEnded = onLongPressEnded
            self.onLongPressCancelled = onLongPressCancelled
            self.canHorizontalSwipe = canHorizontalSwipe
            self.onHorizontalSwipe = onHorizontalSwipe
            self.onTitleCollapsedChanged = onTitleCollapsedChanged
        }

        private func isRootHomeVisible() -> Bool {
            guard let hookView, hookView.window != nil,
                  let nav = navigationController ?? hookView.agy_nearestNavigationController else {
                return false
            }
            if nav.viewControllers.count <= 1 {
                return true
            }
            return nav.topViewController === hookView.agy_nearestViewController
        }
        
        @objc func handleTap(_ gesture: UITapGestureRecognizer) {
            guard gesture.state == .ended else { return }
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            guard isRootHomeVisible(), let navBar = gesture.view as? UINavigationBar else { return }
            let point = gesture.location(in: navBar)
            guard let hit = titleHitTarget(for: point, in: navBar) else { return }

            if canOpenTitleDropdown() {
                let window = navBar.window
                let windowSize = window?.bounds.size ?? navBar.bounds.size
                let anchorInWindow = navBar.convert(hit.rect, to: window)
                let navBarFrameInWindow = navBar.convert(navBar.bounds, to: window)
                onTitleTap(anchorInWindow, windowSize, navBarFrameInWindow)
            } else {
                onTap()
            }
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            guard let navBar = gesture.view as? UINavigationBar else { return }
            let window = navBar.window
            let pointInWindow = gesture.location(in: window)
            let windowSize = window?.bounds.size ?? navBar.bounds.size

            switch gesture.state {
            case .began:
                let pointInNav = gesture.location(in: navBar)
                guard isRootHomeVisible(),
                      canBeginLongPress(),
                      let hit = titleHitTarget(for: pointInNav, in: navBar) else {
                    gesture.isEnabled = false
                    gesture.isEnabled = true
                    return
                }
                suppressNextTap = true
                let anchorInWindow = navBar.convert(hit.rect, to: window)
                let navBarFrameInWindow = navBar.convert(navBar.bounds, to: window)
                onLongPressBegan(anchorInWindow, windowSize, navBarFrameInWindow, hit.isCollapsedInline)
            case .changed:
                onLongPressChanged(pointInWindow)
            case .ended:
                onLongPressEnded()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                onLongPressCancelled()
                suppressNextTap = false
            default:
                break
            }
        }

        @objc func handleHorizontalPan(_ gesture: UIPanGestureRecognizer) {
            guard let navBar = gesture.view as? UINavigationBar else { return }
            let tx = gesture.translation(in: navBar).x
            let vx = gesture.velocity(in: navBar).x

            switch gesture.state {
            case .began:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = true
            case .changed:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 38 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
            case .ended:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 20 && abs(vx) >= 320 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
                hasTriggeredHorizontalSwitch = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = false
            default:
                break
            }
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard isRootHomeVisible() else { return false }
            if let pan = gestureRecognizer as? NavigationBarHorizontalPanGestureRecognizer {
                guard canHorizontalSwipe(), let navBar = pan.view as? UINavigationBar else {
                    return false
                }
                let vel = pan.velocity(in: navBar)
                let trans = pan.translation(in: navBar)
                let absVX = abs(vel.x)
                let absVY = abs(vel.y)
                if absVX > 10 || absVY > 10 {
                    return absVX > absVY * 1.4
                }
                return abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
            }
            return true
        }
        
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer is NavigationBarLongPressGestureRecognizer
                || otherGestureRecognizer is NavigationBarLongPressGestureRecognizer
                || gestureRecognizer is NavigationBarHorizontalPanGestureRecognizer
                || otherGestureRecognizer is NavigationBarHorizontalPanGestureRecognizer {
                return false
            }
            return true
        }
        
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
            guard isRootHomeVisible(), let navBar = gestureRecognizer.view as? UINavigationBar else {
                return false
            }
            if gestureRecognizer is NavigationBarLongPressGestureRecognizer, !canBeginLongPress() {
                return false
            }
            if gestureRecognizer is NavigationBarHorizontalPanGestureRecognizer, !canHorizontalSwipe() {
                return false
            }
            
            // Check if touch is on the dedicated collapsed host title overlay or an interactive control (gear, plus, search, etc.)
            var current: UIView? = touch.view
            var sawBarItemHost = false
            var isInsideTitleControl = false
            while let v = current, v !== navBar {
                if v is CollapsedHostTitleGestureView {
                    return false
                }
                let clsName = NSStringFromClass(type(of: v))
                if clsName.contains("NavigationBarTitleControl") {
                    isInsideTitleControl = true
                }
                if v is UIControl && !(v is UILabel) && !clsName.contains("NavigationBarTitleControl") {
                    return false
                }
                if clsName.contains("ButtonBarButton")
                    || clsName.contains("ButtonBarStackView")
                    || clsName.contains("NavigationButtonBar")
                    || clsName.contains("UIPlatformGlassInteraction")
                    || clsName.contains("NavigationBarPlatter")
                    || clsName.contains("Search") {
                    return false
                }
                if clsName.contains("UIKitBarItemHost") {
                    sawBarItemHost = true
                }
                current = v.superview
            }
            // Reject SwiftUI bar-item hosts (leading/trailing toolbar buttons) while keeping
            // the centered `.principal` title control eligible when collapsed.
            if sawBarItemHost && !isInsideTitleControl {
                return false
            }
            
            let point = touch.location(in: navBar)
            return titleHitTarget(for: point, in: navBar) != nil
        }

        private func titleHitTarget(for point: CGPoint, in navBar: UINavigationBar) -> (rect: CGRect, isCollapsedInline: Bool)? {
            let width = navBar.bounds.width
            let height = navBar.bounds.height
            let contentRowMaxY = navBar.agy_topContentRowMaxY()
            let searchMinY = navBar.agy_visibleEmbeddedSearchBarMinY(minY: contentRowMaxY)
            let effectiveHeight = searchMinY.map { min(height, $0) } ?? height
            let largeTitleContainer = navBar.agy_visibleLargeTitleContainerFrame(minY: contentRowMaxY)
            let isCollapsed = (effectiveHeight <= max(60, contentRowMaxY + 6)) && (largeTitleContainer == nil)

            if !isCollapsed {
                // Keep expanded large-title hit testing strictly below the top bar button row
                // (`_UINavigationBarContentView` = 44pt on iOS 18, `UIKit.NavigationBarContentView` = 54pt on iOS 26/27)
                // and strictly above any embedded search bar (iOS 18 `.searchable` at y = 96..<148).
                let minLargeTitleY = max(contentRowMaxY, largeTitleContainer?.minY ?? contentRowMaxY)
                let rawMaxLargeTitleY: CGFloat
                if let container = largeTitleContainer {
                    rawMaxLargeTitleY = container.maxY
                } else if let searchMinY {
                    rawMaxLargeTitleY = searchMinY
                } else {
                    rawMaxLargeTitleY = height
                }
                let maxLargeTitleY = max(minLargeTitleY, rawMaxLargeTitleY)
                guard point.y >= minLargeTitleY && point.y <= maxLargeTitleY + 4 else { return nil }

                // 1. Expanded large title: search for visible large title UILabel
                let labels = findLargeTitleLabels(in: navBar)
                for label in labels where isEffectivelyVisible(label, inside: navBar) {
                    let frameInNavBar = label.convert(label.bounds, to: navBar)
                    guard frameInNavBar.minY >= minLargeTitleY - 6 && frameInNavBar.maxY <= maxLargeTitleY + 8 else { continue }
                    let expanded = frameInNavBar.insetBy(dx: -20, dy: -12)
                    let clampedMinY = max(minLargeTitleY, expanded.minY)
                    let clampedMaxY = min(maxLargeTitleY + 4, expanded.maxY)
                    let hitRect = CGRect(
                        x: expanded.minX,
                        y: clampedMinY,
                        width: expanded.width,
                        height: max(0, clampedMaxY - clampedMinY)
                    )
                    if hitRect.contains(point) {
                        return (frameInNavBar, false)
                    }
                }
                // 2. Fallback geometry for expanded large title area (also covers iOS 26/27 where
                // UIKit.NavigationBarLargeTitleView may not expose a direct UILabel child).
                let largeTitleRect = CGRect(
                    x: 16,
                    y: minLargeTitleY,
                    width: min(280, width * 0.76),
                    height: max(28, maxLargeTitleY - minLargeTitleY - 4)
                )
                if largeTitleRect.insetBy(dx: -8, dy: 0).contains(point) {
                    return (largeTitleRect, false)
                }
                return nil
            }

            // Collapsed inline title bar:
            // 1. Prefer custom principal titleView (multi-gateway centered host header)
            if let titleView = navBar.topItem?.titleView,
               !titleView.isHidden,
               titleView.alpha > 0.05,
               titleView.bounds.width > 8 {
                let frameInNavBar = titleView.convert(titleView.bounds, to: navBar)
                let hitRect = frameInNavBar.insetBy(dx: -20, dy: -12)
                if hitRect.contains(point) {
                    return (frameInNavBar, true)
                }
            }

            // 2. Search for visible inline UILabel (single-gateway "Multigravity" or host text)
            let labels = findVisibleInlineLabels(in: navBar)
            for label in labels {
                let frameInNavBar = label.convert(label.bounds, to: navBar)
                let hitRect = frameInNavBar.insetBy(dx: -20, dy: -12)
                if hitRect.contains(point) {
                    return (frameInNavBar, true)
                }
            }

            // 3. Fallback centered inline zone (strictly clear of leading/trailing bar buttons and any embedded search bar)
            let inlineTitleRect = CGRect(x: width * 0.22, y: 0, width: width * 0.56, height: effectiveHeight)
            if inlineTitleRect.contains(point) {
                return (inlineTitleRect, true)
            }
            return nil
        }

        private func isEffectivelyVisible(_ view: UIView, inside ancestor: UIView) -> Bool {
            var current: UIView? = view
            while let v = current, v !== ancestor {
                if v.isHidden || v.alpha <= 0.05 || v.bounds.height <= 4 {
                    return false
                }
                current = v.superview
            }
            return true
        }

        private func findLargeTitleLabels(in view: UIView, insideLargeTitleContainer: Bool = false) -> [UILabel] {
            var results: [UILabel] = []
            let clsName = NSStringFromClass(type(of: view))
            let inLargeTitle = insideLargeTitleContainer || clsName.contains("NavigationBarLargeTitleView")
            if let label = view as? UILabel,
               let rawText = label.text?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawText.isEmpty {
                let target = expectedLargeTitle.trimmingCharacters(in: .whitespacesAndNewlines)
                if inLargeTitle || (!target.isEmpty && rawText == target) || rawText.contains("Multigravity") {
                    results.append(label)
                }
            }
            for subview in view.subviews {
                results.append(contentsOf: findLargeTitleLabels(in: subview, insideLargeTitleContainer: inLargeTitle))
            }
            return results
        }

        private func findVisibleInlineLabels(in navBar: UINavigationBar) -> [UILabel] {
            var results: [UILabel] = []
            let barMidX = navBar.bounds.midX
            let maxOffset = navBar.bounds.width * 0.26
            func walk(_ view: UIView) {
                if let label = view as? UILabel,
                   !label.isHidden,
                   label.alpha > 0.05,
                   let text = label.text,
                   !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    let frame = label.convert(label.bounds, to: navBar)
                    if frame.height > 8 && frame.height < 36 && abs(frame.midX - barMidX) <= maxOffset {
                        results.append(label)
                    }
                }
                for sub in view.subviews {
                    walk(sub)
                }
            }
            walk(navBar)
            return results
        }
    }
}

extension UINavigationBar {
    /// Bottom Y (in `self` coordinates) of the top bar-button content row
    /// (`_UINavigationBarContentView` = 44pt on iOS 18 portrait, `UIKit.NavigationBarContentView` = 54pt on iOS 26/27).
    func agy_topContentRowMaxY() -> CGFloat {
        for subview in subviews where !subview.isHidden && subview.alpha > 0.05 {
            let clsName = NSStringFromClass(type(of: subview))
            if clsName.contains("NavigationBarContentView") {
                let frame = subview.convert(subview.bounds, to: self)
                if frame.height >= 24 && frame.maxY > 0 {
                    return frame.maxY
                }
            }
        }
        if #available(iOS 26.0, *) {
            return min(54, bounds.height)
        }
        return min(44, bounds.height)
    }

    /// Visible expanded large-title container rect in `self` coordinates
    /// (`_UINavigationBarLargeTitleView` on iOS 18, `UIKit.NavigationBarLargeTitleView` on iOS 26/27).
    func agy_visibleLargeTitleContainerFrame(minY: CGFloat) -> CGRect? {
        func find(in view: UIView, depth: Int) -> CGRect? {
            for subview in view.subviews where !subview.isHidden && subview.alpha > 0.05 {
                let clsName = NSStringFromClass(type(of: subview))
                if clsName.contains("NavigationBarLargeTitleView") {
                    let frame = subview.convert(subview.bounds, to: self)
                    if frame.height > 16 && frame.maxY > minY + 12 {
                        return frame
                    }
                }
                if depth < 2, let nested = find(in: subview, depth: depth + 1) {
                    return nested
                }
            }
            return nil
        }
        return find(in: self, depth: 0)
    }

    /// Top Y (in `self` coordinates) of any visible embedded search bar (e.g. `SwiftUI.UIKitSearchBar` on iOS 18 iPhone).
    func agy_visibleEmbeddedSearchBarMinY(minY: CGFloat) -> CGFloat? {
        var earliest: CGFloat?
        for subview in subviews where !subview.isHidden && subview.alpha > 0.05 {
            let clsName = NSStringFromClass(type(of: subview))
            if clsName.contains("SearchBar") {
                let frame = subview.convert(subview.bounds, to: self)
                if frame.height > 8 && frame.minY >= minY - 4 {
                    earliest = earliest.map { min($0, frame.minY) } ?? frame.minY
                }
            }
        }
        return earliest
    }

    /// Non-search navigation bar height (excludes an embedded iOS 18 search bar below the title row).
    func agy_effectiveTitleBarHeight() -> CGFloat {
        let contentMaxY = agy_topContentRowMaxY()
        if let searchMinY = agy_visibleEmbeddedSearchBarMinY(minY: contentMaxY) {
            return min(bounds.height, searchMinY)
        }
        return bounds.height
    }
}




/// Quantized window geometry and optional active vertical fold division (iPhone Duo Book posture).
nonisolated struct AdaptiveLayoutGeometry: Equatable, Sendable {
    var width: CGFloat = 0
    var height: CGFloat = 0
    var topSafeArea: CGFloat = 0
    var bottomSafeArea: CGFloat = 0
    var verticalDivision: CGRect? = nil

    static func measure(from proxy: GeometryProxy) -> AdaptiveLayoutGeometry {
        let w = proxy.size.width.rounded()
        let h = proxy.size.height.rounded()
        let topSafe = proxy.safeAreaInsets.top.rounded()
        let bottomSafe = proxy.safeAreaInsets.bottom.rounded()
        let divisionRect: CGRect?
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *),
           let region = proxy.reservedRegions(kind: .division).first(where: { region in
               region.isActive
                   && region.frame.height > region.frame.width
                   && region.frame.minX >= 280
                   && (proxy.size.width - region.frame.maxX) >= 340
           }) {
            let f = region.frame
            divisionRect = CGRect(
                x: f.origin.x.rounded(),
                y: f.origin.y.rounded(),
                width: f.size.width.rounded(),
                height: f.size.height.rounded()
            )
        } else {
            divisionRect = nil
        }
        #else
        divisionRect = nil
        #endif
        return AdaptiveLayoutGeometry(width: w, height: h, topSafeArea: topSafe, bottomSafeArea: bottomSafe, verticalDivision: divisionRect)
    }
}

