import SwiftUI
import UIKit
import ObjectiveC.runtime

// MARK: - iPhone Duo / Vertical-Bar Navigation Guard & Transition Fallback

/// Dual-layer workaround for an iOS 27.x UIKit `_UINavigationParallaxTransition` layout
/// non-convergence loop observed on iPhone Duo (`iPhone19,4`) in compact `NavigationStack`s:
/// UIKit's Solarium pre-layout (`[toCardView layoutIfNeeded]`) shifts the incoming card off-screen
/// before freezing `safeAreaInsets`, flipping `_verticalBarEligibleEdges` (`10 -> 2 -> 10`)
/// and spinning `CA::Layer::update_if_needed_` at 100% CPU until Watchdog `0x8BADF00D`.
///
/// Layer 1 (SwiftUI + Gesture):
/// - Wraps programmatic pops in `Transaction(disablesAnimations = true)` paired with a GPU-side
///   window snapshot slide (`afterScreenUpdates: false`, zero UIKit layout pass).
/// - Disables UIKit's parallax interactive pop gestures (`interactivePopGestureRecognizer` /
///   `interactiveContentPopGestureRecognizer`) on affected vertical-bar windows and replaces them
///   with a snapshot-driven edge-pan gesture that tracks the finger smoothly and commits via a
///   non-animated pop.
///
/// Layer 2 (Scoped UIKit `UINavigationController` Guard):
/// - Only installed on iPhone Duo (`iPhone19,4`) or iOS 27.1+ portrait vertical-bar windows
///   (never installed on regular iPhones or iPads).
/// - Clamps any escaping `animated: true` push/pop/setViewControllers call on compact SwiftUI
///   `UINavigationController`s to `animated: false` using public `UINavigationController`
///   selectors only — never replacing `nav.delegate` (which SwiftUI casts to its internal
///   `UIKitNavigationControllerDelegate` protocol) and never touching system pickers.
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

    private enum OverlayKind {
        case pop
        case push
        case interactiveSwipe
    }

    private final class TransitionOverlay {
        let kind: OverlayKind
        let container: UIView
        let backdrop: UIView?
        let scrim: UIView
        let card: UIView
        let clipWidth: CGFloat
        let isRTL: Bool
        let exitTranslationX: CGFloat
        let reduceMotion: Bool
        var currentProgress: CGFloat = 0
        var isCommitArmed: Bool = false

        init(
            kind: OverlayKind,
            container: UIView,
            backdrop: UIView?,
            scrim: UIView,
            card: UIView,
            clipWidth: CGFloat,
            isRTL: Bool,
            exitTranslationX: CGFloat,
            reduceMotion: Bool
        ) {
            self.kind = kind
            self.container = container
            self.backdrop = backdrop
            self.scrim = scrim
            self.card = card
            self.clipWidth = clipWidth
            self.isRTL = isRTL
            self.exitTranslationX = exitTranslationX
            self.reduceMotion = reduceMotion
        }
    }

    @MainActor
    private static var activeOverlay: TransitionOverlay?

    @MainActor
    private static var activeAnimator: UIViewPropertyAnimator?

    @MainActor
    private static var activeCleanupWorkItem: DispatchWorkItem?

    @MainActor
    private static var interactiveCommitSafetyItem: DispatchWorkItem?

    @MainActor
    private static var didInstallUIKitTransitionGuard = false

    @MainActor
    fileprivate static var isInsideGuardedUIKitTransition = false

    @MainActor
    static var isInteractiveSwipeActive: Bool {
        activeOverlay?.kind == .interactiveSwipe
    }

    @MainActor
    fileprivate static var hasActivePopOverlay: Bool {
        guard let overlay = activeOverlay else { return false }
        return overlay.kind == .pop || overlay.kind == .interactiveSwipe
    }

    @MainActor
    private static func activeKeyWindow() -> UIWindow? {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        return scenes
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)
            ?? scenes.flatMap(\.windows).first(where: \.isKeyWindow)
    }

    @MainActor
    internal static func hasActivePortraitVerticalBarSafeAreaInset(in window: UIWindow? = nil) -> Bool {
        guard #available(iOS 27.1, *) else { return false }
        guard let targetWindow = window ?? activeKeyWindow() else { return false }
        // In portrait, regular iPhones/iPads have zero horizontal safe-area insets;
        // iOS 27.1+ vertical side-bar windows (e.g. iPhone Duo outer screen) reserve ~84pt on one side.
        guard targetWindow.bounds.height > targetWindow.bounds.width else { return false }
        return max(targetWindow.safeAreaInsets.left, targetWindow.safeAreaInsets.right) >= 60
    }

    @MainActor
    static func shouldDisableAnimatedPop(usesSplitLayout: Bool) -> Bool {
        guard !usesSplitLayout else { return false }
        guard #available(iOS 27.0, *) else { return false }
        let affected = isPhoneDuoHardware || hasActivePortraitVerticalBarSafeAreaInset()
        if affected {
            installUIKitTransitionGuardIfNeeded()
        }
        return affected
    }

    @MainActor
    static func shouldClampAnimatedTransition(on nav: UINavigationController) -> Bool {
        guard #available(iOS 27.0, *) else { return false }
        let className = NSStringFromClass(type(of: nav))
        // Scope strictly to UINavigationController and SwiftUI.UIKitNavigationController;
        // never alter system pickers such as UIImagePickerController.
        guard className == "UINavigationController" || className.contains("SwiftUI") else {
            return false
        }
        guard let window = nav.viewIfLoaded?.window ?? activeKeyWindow() else {
            return isPhoneDuoHardware
        }
        // Two-column wide split disables vertical toolbars via `.toolbarVerticalBehavior(.disabled)`.
        let isWideSplit = nav.traitCollection.horizontalSizeClass == .regular && window.bounds.width >= 700
        if isWideSplit {
            return false
        }
        if isPhoneDuoHardware {
            return true
        }
        return hasActivePortraitVerticalBarSafeAreaInset(in: window)
    }

    /// Installs the scoped UIKit `UINavigationController` transition guard once on iPhone Duo
    /// or iOS 27.1+ vertical-bar windows. No-op on regular iPhones and iPads.
    @MainActor
    static func installUIKitTransitionGuardIfNeeded() {
        guard !didInstallUIKitTransitionGuard else { return }
        guard #available(iOS 27.0, *) else { return }
        guard isPhoneDuoHardware || hasActivePortraitVerticalBarSafeAreaInset() else { return }
        didInstallUIKitTransitionGuard = true

        let cls: AnyClass = UINavigationController.self
        let pairs: [(Selector, Selector)] = [
            (#selector(UINavigationController.popViewController(animated:)),
             #selector(UINavigationController.mgy_duo_popViewController(animated:))),
            (#selector(UINavigationController.popToViewController(_:animated:)),
             #selector(UINavigationController.mgy_duo_popToViewController(_:animated:))),
            (#selector(UINavigationController.popToRootViewController(animated:)),
             #selector(UINavigationController.mgy_duo_popToRootViewController(animated:))),
            (#selector(UINavigationController.setViewControllers(_:animated:)),
             #selector(UINavigationController.mgy_duo_setViewControllers(_:animated:))),
            (#selector(UINavigationController.pushViewController(_:animated:)),
             #selector(UINavigationController.mgy_duo_pushViewController(_:animated:))),
        ]
        for (originalSel, swizzledSel) in pairs {
            guard let originalMethod = class_getInstanceMethod(cls, originalSel),
                  let swizzledMethod = class_getInstanceMethod(cls, swizzledSel) else {
                continue
            }
            method_exchangeImplementations(originalMethod, swizzledMethod)
        }
        DiagnosticLogStore.shared.record(
            tag: "Nav",
            message: "duoUIKitGuard installed model=\(hardwareModelIdentifier)"
        )
    }

    @MainActor
    fileprivate static func disableSystemParallaxPopGestures(on nav: UINavigationController) {
        if let edgePop = nav.interactivePopGestureRecognizer, edgePop.isEnabled {
            edgePop.isEnabled = false
        }
        if #available(iOS 26.0, *),
           let contentPop = nav.interactiveContentPopGestureRecognizer,
           contentPop.isEnabled {
            contentPop.isEnabled = false
        }
    }

    /// Immediately removes any in-flight snapshot overlay (e.g., on modal presentation or fold change).
    @MainActor
    static func cancelActiveTransition() {
        interactiveCommitSafetyItem?.cancel()
        interactiveCommitSafetyItem = nil
        activeCleanupWorkItem?.cancel()
        activeCleanupWorkItem = nil
        if let animator = activeAnimator {
            animator.stopAnimation(true)
            activeAnimator = nil
        }
        if let overlay = activeOverlay {
            let container = overlay.container
            container.layer.removeAllAnimations()
            container.subviews.forEach { $0.layer.removeAllAnimations() }
            container.removeFromSuperview()
            activeOverlay = nil
        }
    }

    /// Cancels only an in-flight pop/swipe overlay (used when a new push begins so a newly
    /// created push fade overlay is never prematurely stripped).
    @MainActor
    static func cancelActivePopTransition() {
        guard let overlay = activeOverlay, overlay.kind != .push else { return }
        cancelActiveTransition()
    }

    @MainActor
    private static func buildOverlay(
        kind: OverlayKind,
        in targetWindow: UIWindow? = nil,
        includeOpaqueBackdrop: Bool = false
    ) -> TransitionOverlay? {
        guard let window = targetWindow ?? activeKeyWindow(),
              window.bounds.width >= 1,
              window.bounds.height >= 1,
              window.rootViewController?.presentedViewController == nil else {
            return nil
        }
        // `afterScreenUpdates: false` reuses the already-composited GPU buffer with zero UIKit layout pass.
        guard let snapshot = window.snapshotView(afterScreenUpdates: false) else {
            return nil
        }

        let bounds = window.bounds
        let safeInsets = window.safeAreaInsets
        let hasVerticalSideBar = bounds.height > bounds.width && max(safeInsets.left, safeInsets.right) >= 60
        let clipRect: CGRect = {
            guard hasVerticalSideBar else { return bounds }
            let width = bounds.width - safeInsets.left - safeInsets.right
            guard width >= 1 else { return bounds }
            return CGRect(x: safeInsets.left, y: 0, width: width, height: bounds.height)
        }()

        let isRTL = window.effectiveUserInterfaceLayoutDirection == .rightToLeft
        let reduceMotion = UIAccessibility.isReduceMotionEnabled

        let container = UIView(frame: clipRect)
        container.backgroundColor = .clear
        container.isUserInteractionEnabled = false
        container.clipsToBounds = true
        container.autoresizingMask = [.flexibleWidth, .flexibleHeight]

        let backdrop: UIView?
        if includeOpaqueBackdrop {
            let bg = UIView(frame: container.bounds)
            bg.backgroundColor = .systemBackground
            bg.isUserInteractionEnabled = false
            bg.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            container.addSubview(bg)
            backdrop = bg
        } else {
            backdrop = nil
        }

        let scrim = UIView(frame: container.bounds)
        let scrimAlpha: CGFloat = (kind == .push || reduceMotion) ? 0.0 : 0.14
        scrim.backgroundColor = UIColor.black.withAlphaComponent(scrimAlpha)
        scrim.isUserInteractionEnabled = false
        scrim.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        container.addSubview(scrim)

        let card = UIView(frame: container.bounds)
        card.backgroundColor = .clear
        card.isUserInteractionEnabled = false
        card.autoresizingMask = [.flexibleWidth, .flexibleHeight]

        let snapshotClip = UIView(frame: card.bounds)
        snapshotClip.backgroundColor = .clear
        snapshotClip.isUserInteractionEnabled = false
        snapshotClip.clipsToBounds = true
        snapshotClip.autoresizingMask = [.flexibleWidth, .flexibleHeight]

        snapshot.frame = CGRect(
            x: -clipRect.minX,
            y: -clipRect.minY,
            width: bounds.width,
            height: bounds.height
        )
        snapshot.isUserInteractionEnabled = false
        snapshotClip.addSubview(snapshot)
        card.addSubview(snapshotClip)

        if kind != .push && !reduceMotion {
            card.layer.shadowColor = UIColor.black.cgColor
            card.layer.shadowOpacity = 0.22
            card.layer.shadowRadius = 12
            card.layer.shadowOffset = CGSize(width: isRTL ? 4 : -4, height: 0)
            card.layer.shadowPath = UIBezierPath(rect: card.bounds).cgPath
        }

        container.addSubview(card)
        window.addSubview(container)

        let overlay = TransitionOverlay(
            kind: kind,
            container: container,
            backdrop: backdrop,
            scrim: scrim,
            card: card,
            clipWidth: clipRect.width,
            isRTL: isRTL,
            exitTranslationX: isRTL ? -clipRect.width : clipRect.width,
            reduceMotion: reduceMotion
        )
        activeOverlay = overlay
        return overlay
    }

    @MainActor
    private static func animatePopOverlay(_ overlay: TransitionOverlay, fromCurrentPosition: Bool = false) {
        let container = overlay.container
        // Strip any opaque drag backdrop now that the destination view is live underneath.
        overlay.backdrop?.removeFromSuperview()

        let cleanup: () -> Void = {
            MainActor.assumeIsolated {
                guard activeOverlay?.container === container else { return }
                cancelActiveTransition()
            }
        }

        // Hard safety net in case UIKit drops the animation completion (e.g. app backgrounded mid-flight).
        let safetyItem = DispatchWorkItem(block: cleanup)
        activeCleanupWorkItem = safetyItem
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.55, execute: safetyItem)

        let animator: UIViewPropertyAnimator
        if overlay.reduceMotion {
            animator = UIViewPropertyAnimator(duration: 0.18, curve: .easeOut) {
                overlay.card.alpha = 0
                overlay.scrim.alpha = 0
            }
        } else {
            let remaining = fromCurrentPosition ? max(0.25, 1.0 - overlay.currentProgress) : 1.0
            let duration = fromCurrentPosition ? max(0.14, 0.28 * remaining) : 0.32
            let timing = UICubicTimingParameters(
                controlPoint1: CGPoint(x: 0.22, y: 0.84),
                controlPoint2: CGPoint(x: 0.36, y: 1.0)
            )
            animator = UIViewPropertyAnimator(duration: duration, timingParameters: timing)
            animator.addAnimations {
                overlay.card.transform = CGAffineTransform(translationX: overlay.exitTranslationX, y: 0)
                overlay.scrim.alpha = 0
            }
        }
        animator.isUserInteractionEnabled = true
        animator.addCompletion { _ in
            cleanup()
        }
        activeAnimator = animator
        animator.startAnimation()
    }

    @MainActor
    fileprivate static func preparePushFadeOverlay(in window: UIWindow?) -> AnyObject? {
        cancelActiveTransition()
        return buildOverlay(kind: .push, in: window, includeOpaqueBackdrop: false)
    }

    @MainActor
    fileprivate static func animatePushFadeOverlay(_ token: AnyObject?) {
        guard let overlay = token as? TransitionOverlay else { return }
        let container = overlay.container
        let cleanup: () -> Void = {
            MainActor.assumeIsolated {
                guard activeOverlay?.container === container else { return }
                cancelActiveTransition()
            }
        }

        let safetyItem = DispatchWorkItem(block: cleanup)
        activeCleanupWorkItem = safetyItem
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.40, execute: safetyItem)

        let duration: TimeInterval = overlay.reduceMotion ? 0.14 : 0.18
        let driftX: CGFloat = overlay.reduceMotion ? 0 : (overlay.isRTL ? 18 : -18)
        let animator = UIViewPropertyAnimator(duration: duration, curve: .easeOut) {
            overlay.card.alpha = 0
            if driftX != 0 {
                overlay.card.transform = CGAffineTransform(translationX: driftX, y: 0)
            }
        }
        animator.isUserInteractionEnabled = true
        animator.addCompletion { _ in
            cleanup()
        }
        activeAnimator = animator
        animator.startAnimation()
    }

    @MainActor
    fileprivate static func prepareAutoPopOverlayIfNeeded(in window: UIWindow?) -> AnyObject? {
        if let existing = activeOverlay, existing.kind == .interactiveSwipe {
            // Adopt an already-armed interactive swipe overlay instead of double-capturing.
            interactiveCommitSafetyItem?.cancel()
            interactiveCommitSafetyItem = nil
            return existing
        }
        guard !hasActivePopOverlay else { return nil }
        cancelActiveTransition()
        return buildOverlay(kind: .pop, in: window, includeOpaqueBackdrop: false)
    }

    @MainActor
    fileprivate static func finishAutoPopOverlay(_ token: AnyObject?) {
        guard let overlay = token as? TransitionOverlay else { return }
        animatePopOverlay(overlay, fromCurrentPosition: overlay.kind == .interactiveSwipe)
    }

    // MARK: Interactive Safe Swipe-Back Overlay Lifecycle

    @MainActor
    @discardableResult
    static func beginInteractiveSwipe(in window: UIWindow?) -> Bool {
        cancelActiveTransition()
        return buildOverlay(kind: .interactiveSwipe, in: window, includeOpaqueBackdrop: true) != nil
    }

    @MainActor
    static func updateInteractiveSwipe(forwardTranslation: CGFloat) {
        guard let overlay = activeOverlay, overlay.kind == .interactiveSwipe else { return }
        let clamped = max(0, min(overlay.clipWidth, forwardTranslation))
        let progress = overlay.clipWidth > 0 ? (clamped / overlay.clipWidth) : 0
        overlay.currentProgress = progress
        if overlay.reduceMotion {
            overlay.card.alpha = max(0.35, 1.0 - progress * 0.65)
            overlay.scrim.alpha = 0
        } else {
            let signedX = overlay.isRTL ? -clamped : clamped
            overlay.card.transform = CGAffineTransform(translationX: signedX, y: 0)
            overlay.scrim.alpha = max(0, 1.0 - progress)
        }
    }

    @MainActor
    static func cancelInteractiveSwipe(animated: Bool) {
        guard let overlay = activeOverlay, overlay.kind == .interactiveSwipe else { return }
        interactiveCommitSafetyItem?.cancel()
        interactiveCommitSafetyItem = nil
        guard animated else {
            cancelActiveTransition()
            return
        }
        let container = overlay.container
        let cleanup: () -> Void = {
            MainActor.assumeIsolated {
                guard activeOverlay?.container === container else { return }
                cancelActiveTransition()
            }
        }
        let safetyItem = DispatchWorkItem(block: cleanup)
        activeCleanupWorkItem = safetyItem
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.45, execute: safetyItem)

        let animator = UIViewPropertyAnimator(duration: 0.20, dampingRatio: 0.92) {
            overlay.card.transform = .identity
            overlay.card.alpha = 1
            overlay.scrim.alpha = overlay.reduceMotion ? 0 : 1
        }
        animator.isUserInteractionEnabled = true
        animator.addCompletion { _ in
            cleanup()
        }
        activeAnimator = animator
        animator.startAnimation()
    }

    @MainActor
    static func armInteractiveSwipeCommit(fallbackPop: @escaping @MainActor () -> Void) {
        guard let overlay = activeOverlay, overlay.kind == .interactiveSwipe else {
            fallbackPop()
            return
        }
        overlay.isCommitArmed = true
        let container = overlay.container
        interactiveCommitSafetyItem?.cancel()
        let safety = DispatchWorkItem {
            MainActor.assumeIsolated {
                guard let current = activeOverlay,
                      current.container === container,
                      current.kind == .interactiveSwipe,
                      current.isCommitArmed else {
                    return
                }
                interactiveCommitSafetyItem = nil
                fallbackPop()
                if activeOverlay?.container === container {
                    animatePopOverlay(current, fromCurrentPosition: true)
                }
            }
        }
        interactiveCommitSafetyItem = safety
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.30, execute: safety)
    }

    @MainActor
    static func performPop(
        usesSplitLayout: Bool,
        animateVisualFallback: Bool = true,
        _ action: () -> Void
    ) {
        if shouldDisableAnimatedPop(usesSplitLayout: usesSplitLayout) {
            let adoptedInteractive: TransitionOverlay?
            if let existing = activeOverlay, existing.kind == .interactiveSwipe {
                adoptedInteractive = existing
                interactiveCommitSafetyItem?.cancel()
                interactiveCommitSafetyItem = nil
            } else {
                adoptedInteractive = nil
                cancelActiveTransition()
            }

            let overlay: TransitionOverlay? = adoptedInteractive
                ?? (animateVisualFallback ? buildOverlay(kind: .pop, includeOpaqueBackdrop: false) : nil)

            var transaction = Transaction()
            transaction.disablesAnimations = true
            withTransaction(transaction) {
                action()
            }

            if let overlay {
                animatePopOverlay(overlay, fromCurrentPosition: adoptedInteractive != nil)
            }
        } else {
            action()
        }
    }
}

// MARK: - Scoped UIKit UINavigationController Guard (iPhone Duo / Vertical-Bar Only)

private extension UINavigationController {
    @objc func mgy_duo_popViewController(animated: Bool) -> UIViewController? {
        guard animated,
              viewControllers.count > 1,
              !NavigationPopWorkaround.isInsideGuardedUIKitTransition,
              NavigationPopWorkaround.shouldClampAnimatedTransition(on: self) else {
            let effectiveAnimated = NavigationPopWorkaround.isInsideGuardedUIKitTransition ? false : animated
            return mgy_duo_popViewController(animated: effectiveAnimated)
        }

        let depth = viewControllers.count
        let hadOverlay = NavigationPopWorkaround.hasActivePopOverlay
        let autoOverlay = NavigationPopWorkaround.prepareAutoPopOverlayIfNeeded(in: viewIfLoaded?.window)
        DiagnosticLogStore.shared.record(
            tag: "Nav",
            message: "duoGuard clamped popViewController depth=\(depth) overlay=\(hadOverlay ? "existing" : "auto")"
        )
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = true
        let popped = mgy_duo_popViewController(animated: false)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = false
        NavigationPopWorkaround.finishAutoPopOverlay(autoOverlay)
        return popped
    }

    @objc func mgy_duo_popToViewController(_ viewController: UIViewController, animated: Bool) -> [UIViewController]? {
        guard animated,
              viewControllers.count > 1,
              topViewController !== viewController,
              !NavigationPopWorkaround.isInsideGuardedUIKitTransition,
              NavigationPopWorkaround.shouldClampAnimatedTransition(on: self) else {
            let effectiveAnimated = NavigationPopWorkaround.isInsideGuardedUIKitTransition ? false : animated
            return mgy_duo_popToViewController(viewController, animated: effectiveAnimated)
        }

        let depth = viewControllers.count
        let hadOverlay = NavigationPopWorkaround.hasActivePopOverlay
        let autoOverlay = NavigationPopWorkaround.prepareAutoPopOverlayIfNeeded(in: viewIfLoaded?.window)
        DiagnosticLogStore.shared.record(
            tag: "Nav",
            message: "duoGuard clamped popToViewController depth=\(depth) overlay=\(hadOverlay ? "existing" : "auto")"
        )
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = true
        let popped = mgy_duo_popToViewController(viewController, animated: false)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = false
        NavigationPopWorkaround.finishAutoPopOverlay(autoOverlay)
        return popped
    }

    @objc func mgy_duo_popToRootViewController(animated: Bool) -> [UIViewController]? {
        guard animated,
              viewControllers.count > 1,
              !NavigationPopWorkaround.isInsideGuardedUIKitTransition,
              NavigationPopWorkaround.shouldClampAnimatedTransition(on: self) else {
            let effectiveAnimated = NavigationPopWorkaround.isInsideGuardedUIKitTransition ? false : animated
            return mgy_duo_popToRootViewController(animated: effectiveAnimated)
        }

        let depth = viewControllers.count
        let hadOverlay = NavigationPopWorkaround.hasActivePopOverlay
        let autoOverlay = NavigationPopWorkaround.prepareAutoPopOverlayIfNeeded(in: viewIfLoaded?.window)
        DiagnosticLogStore.shared.record(
            tag: "Nav",
            message: "duoGuard clamped popToRoot depth=\(depth) overlay=\(hadOverlay ? "existing" : "auto")"
        )
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = true
        let popped = mgy_duo_popToRootViewController(animated: false)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = false
        NavigationPopWorkaround.finishAutoPopOverlay(autoOverlay)
        return popped
    }

    @objc func mgy_duo_setViewControllers(_ viewControllers: [UIViewController], animated: Bool) {
        let shouldClamp = NavigationPopWorkaround.shouldClampAnimatedTransition(on: self)
        if shouldClamp {
            NavigationPopWorkaround.disableSystemParallaxPopGestures(on: self)
        }
        guard animated,
              !NavigationPopWorkaround.isInsideGuardedUIKitTransition,
              shouldClamp else {
            let effectiveAnimated = NavigationPopWorkaround.isInsideGuardedUIKitTransition ? false : animated
            mgy_duo_setViewControllers(viewControllers, animated: effectiveAnimated)
            return
        }

        let oldCount = self.viewControllers.count
        let newCount = viewControllers.count
        let isPop = oldCount > 0 && newCount < oldCount
        let isPush = oldCount > 0 && newCount > oldCount
        let autoPopOverlay = isPop ? NavigationPopWorkaround.prepareAutoPopOverlayIfNeeded(in: viewIfLoaded?.window) : nil
        let autoPushOverlay = isPush ? NavigationPopWorkaround.preparePushFadeOverlay(in: viewIfLoaded?.window) : nil
        if isPop {
            DiagnosticLogStore.shared.record(
                tag: "Nav",
                message: "duoGuard clamped setViewControllers \(oldCount)->\(newCount)"
            )
        }
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = true
        mgy_duo_setViewControllers(viewControllers, animated: false)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = false
        if isPop {
            NavigationPopWorkaround.finishAutoPopOverlay(autoPopOverlay)
        } else if isPush {
            NavigationPopWorkaround.animatePushFadeOverlay(autoPushOverlay)
        }
    }

    @objc func mgy_duo_pushViewController(_ viewController: UIViewController, animated: Bool) {
        let shouldClamp = NavigationPopWorkaround.shouldClampAnimatedTransition(on: self)
        if shouldClamp {
            NavigationPopWorkaround.disableSystemParallaxPopGestures(on: self)
        }
        guard animated,
              !NavigationPopWorkaround.isInsideGuardedUIKitTransition,
              shouldClamp else {
            let effectiveAnimated = NavigationPopWorkaround.isInsideGuardedUIKitTransition ? false : animated
            mgy_duo_pushViewController(viewController, animated: effectiveAnimated)
            return
        }

        let pushOverlay = viewControllers.isEmpty
            ? nil
            : NavigationPopWorkaround.preparePushFadeOverlay(in: viewIfLoaded?.window)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = true
        mgy_duo_pushViewController(viewController, animated: false)
        NavigationPopWorkaround.isInsideGuardedUIKitTransition = false
        NavigationPopWorkaround.animatePushFadeOverlay(pushOverlay)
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
    var onRequestSafePop: (() -> Void)?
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
            } else if NavigationPopWorkaround.shouldDisableAnimatedPop(usesSplitLayout: self.isSplitDetail) {
                // Non-animated push with 0.18s GPU fade overlay on iPhone Duo settles faster than 0.36s parallax.
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) { [weak self] in
                    self?.onPushTransitionComplete?()
                }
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
        guard !isSplitDetail else {
            coordinator?.uninstallSafeDuoSwipeGesture()
            return
        }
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
            coordinator.onRequestSafePop = self.onRequestSafePop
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
        let useSafeDuoSwipe = NavigationPopWorkaround.shouldDisableAnimatedPop(usesSplitLayout: isSplitDetail)
        coordinator.usesSafeDuoSwipeMode = useSafeDuoSwipe

        if useSafeDuoSwipe {
            // Completely disable UIKit's parallax interactive pop gestures on iPhone Duo / vertical-bar
            // windows so left-edge drags never enter `_UINavigationParallaxTransition`.
            NavigationPopWorkaround.disableSystemParallaxPopGestures(on: nav)
            coordinator.installSafeDuoSwipeGesture(on: nav)
            return
        }

        coordinator.uninstallSafeDuoSwipeGesture()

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
    var onRequestSafePop: (() -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }
    
    func makeUIView(context: Context) -> SwipeBackHookView {
        let view = SwipeBackHookView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        context.coordinator.isDisabled = isDisabled
        context.coordinator.onRequestSafePop = onRequestSafePop
        view.coordinator = context.coordinator
        view.isSplitDetail = isSplitDetail
        view.onPushTransitionComplete = onPushTransitionComplete
        view.onRequestSafePop = onRequestSafePop
        DispatchQueue.main.async {
            view.configure()
        }
        return view
    }
    
    func updateUIView(_ uiView: SwipeBackHookView, context: Context) {
        context.coordinator.isDisabled = isDisabled
        context.coordinator.onRequestSafePop = onRequestSafePop
        uiView.coordinator = context.coordinator
        uiView.isSplitDetail = isSplitDetail
        uiView.onPushTransitionComplete = onPushTransitionComplete
        uiView.onRequestSafePop = onRequestSafePop
        guard !isSplitDetail else {
            context.coordinator.uninstallSafeDuoSwipeGesture()
            return
        }
        let wantSafeDuoSwipe = NavigationPopWorkaround.shouldDisableAnimatedPop(usesSplitLayout: isSplitDetail)
        if let nav = context.coordinator.navigationController {
            guard nav.topViewController === uiView.nearestViewController,
                  nav.transitionCoordinator == nil else { return }
            if wantSafeDuoSwipe {
                let needsSafeSetup = !context.coordinator.usesSafeDuoSwipeMode
                    || context.coordinator.duoSafePanGesture?.view !== nav.view
                    || nav.interactivePopGestureRecognizer?.isEnabled == true
                    || ({
                        if #available(iOS 26.0, *) {
                            return nav.interactiveContentPopGestureRecognizer?.isEnabled == true
                        }
                        return false
                    })()
                if needsSafeSetup {
                    uiView.configure()
                }
            } else {
                let edgeNeedsFix = context.coordinator.usesSafeDuoSwipeMode
                    || nav.interactivePopGestureRecognizer?.delegate !== context.coordinator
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
            }
        } else {
            uiView.configure()
        }
    }

    static func dismantleUIView(_ uiView: SwipeBackHookView, coordinator: Coordinator) {
        coordinator.uninstallSafeDuoSwipeGesture()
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
        /// Comfortable leading-edge hit zone (pt) for iOS 26/27 `interactiveContentPopGestureRecognizer`
        /// and the safe iPhone Duo GPU-snapshot edge-pan recognizer.
        /// On iOS 26/27, `interactivePopGestureRecognizer` only activates at the extreme bezel (~0-5pt),
        /// while touches at ~6-36pt fall through to `interactiveContentPopGestureRecognizer`.
        /// Scoping content-pop to the leading edge preserves mid-screen horizontal gestures (carousels,
        /// code/table scroll views, long-press slide pickers, and angled vertical chat scrolling).
        private static let leadingEdgeWidth: CGFloat = 36

        weak var navigationController: UINavigationController?
        weak var hostView: SwipeBackHookView?
        weak var previousEdgeDelegate: UIGestureRecognizerDelegate?
        weak var previousContentDelegate: UIGestureRecognizerDelegate?
        var onRequestSafePop: (() -> Void)?
        var isDisabled: Bool = false
        var usesSafeDuoSwipeMode: Bool = false
        private(set) var duoSafePanGesture: UIPanGestureRecognizer?
        private var contentTouchDownTime: CFTimeInterval = 0
        private var isTrackingDuoSafeSwipe: Bool = false

        @MainActor
        func installSafeDuoSwipeGesture(on nav: UINavigationController) {
            if let existing = duoSafePanGesture {
                if existing.view !== nav.view {
                    existing.view?.removeGestureRecognizer(existing)
                    nav.view.addGestureRecognizer(existing)
                }
                existing.isEnabled = true
                return
            }
            let pan = UIPanGestureRecognizer(target: self, action: #selector(handleDuoSafeSwipe(_:)))
            pan.maximumNumberOfTouches = 1
            pan.delegate = self
            nav.view.addGestureRecognizer(pan)
            duoSafePanGesture = pan
        }

        @MainActor
        func uninstallSafeDuoSwipeGesture() {
            if isTrackingDuoSafeSwipe {
                isTrackingDuoSafeSwipe = false
                NavigationPopWorkaround.cancelInteractiveSwipe(animated: false)
            }
            if let pan = duoSafePanGesture {
                pan.view?.removeGestureRecognizer(pan)
                duoSafePanGesture = nil
            }
        }

        @MainActor
        @objc private func handleDuoSafeSwipe(_ pan: UIPanGestureRecognizer) {
            guard let nav = navigationController,
                  let containerView = nav.view else {
                isTrackingDuoSafeSwipe = false
                NavigationPopWorkaround.cancelInteractiveSwipe(animated: false)
                return
            }

            let isRTL = containerView.effectiveUserInterfaceLayoutDirection == .rightToLeft
            let translation = pan.translation(in: containerView)
            let velocity = pan.velocity(in: containerView)
            let forwardTranslation = isRTL ? -translation.x : translation.x
            let forwardVelocity = isRTL ? -velocity.x : velocity.x

            switch pan.state {
            case .began:
                guard !isDisabled,
                      nav.viewControllers.count > 1,
                      nav.transitionCoordinator == nil else {
                    pan.isEnabled = false
                    pan.isEnabled = true
                    return
                }
                let started = NavigationPopWorkaround.beginInteractiveSwipe(in: containerView.window)
                isTrackingDuoSafeSwipe = started
                if started {
                    NavigationPopWorkaround.updateInteractiveSwipe(forwardTranslation: max(0, forwardTranslation))
                }

            case .changed:
                guard isTrackingDuoSafeSwipe else { return }
                NavigationPopWorkaround.updateInteractiveSwipe(forwardTranslation: forwardTranslation)

            case .ended:
                guard isTrackingDuoSafeSwipe else { return }
                isTrackingDuoSafeSwipe = false
                let width = max(1, containerView.bounds.width - (containerView.window?.safeAreaInsets.left ?? 0) - (containerView.window?.safeAreaInsets.right ?? 0))
                let progress = max(0, forwardTranslation) / width
                let shouldCommit = (progress >= 0.28 && forwardVelocity >= -150) || forwardVelocity >= 480
                if shouldCommit {
                    NavigationPopWorkaround.armInteractiveSwipeCommit { [weak nav] in
                        guard let nav, nav.viewControllers.count > 1 else { return }
                        _ = nav.popViewController(animated: false)
                    }
                    if let safePop = onRequestSafePop {
                        safePop()
                    } else {
                        NavigationPopWorkaround.performPop(usesSplitLayout: false) {
                            _ = nav.popViewController(animated: false)
                        }
                    }
                } else {
                    NavigationPopWorkaround.cancelInteractiveSwipe(animated: true)
                }

            case .cancelled, .failed:
                guard isTrackingDuoSafeSwipe else { return }
                isTrackingDuoSafeSwipe = false
                NavigationPopWorkaround.cancelInteractiveSwipe(animated: true)

            default:
                break
            }
        }

        private func isContentPop(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer === duoSafePanGesture {
                return true
            }
            if #available(iOS 26.0, *) {
                return gestureRecognizer === navigationController?.interactiveContentPopGestureRecognizer
            }
            return false
        }

        private func isSiblingPop(_ other: UIGestureRecognizer, of gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let nav = navigationController else { return false }
            if other === duoSafePanGesture && other !== gestureRecognizer {
                return true
            }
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
            if gestureRecognizer === duoSafePanGesture {
                guard nav.topViewController === hostView?.nearestViewController,
                      !NavigationPopWorkaround.isInteractiveSwipeActive else {
                    return false
                }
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
            if gestureRecognizer === duoSafePanGesture {
                guard nav.topViewController === hostView?.nearestViewController else {
                    return false
                }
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
            let gestureKind: String
            if gestureRecognizer === duoSafePanGesture {
                gestureKind = "duoSafe"
            } else if isContentPop(gestureRecognizer) {
                gestureKind = "contentPop"
            } else {
                gestureKind = "edgePop"
            }
            DiagnosticLogStore.shared.record(
                tag: "Nav",
                message: "interactivePop began kind=\(gestureKind) depth=\(nav.viewControllers.count)"
            )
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
