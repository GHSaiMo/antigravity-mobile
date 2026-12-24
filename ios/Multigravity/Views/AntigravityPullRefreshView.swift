import QuartzCore
import UIKit

/// Native 120Hz "Multigravity 7-Color Rainbow Spring" pull-to-refresh control for the home list.
///
/// Architecture note (iOS 18 / 26 / 27 Large Title NavigationBar compatibility):
/// UIKit's `_UINavigationBarRefreshControlHost` reparents/clips custom subviews inside `UIRefreshControl`
/// whenever a large-title `UINavigationBar` is present, making in-control custom views invisible during
/// live pull-down. Therefore `AntigravityRefreshControl` acts purely as the invisible native refresh
/// trigger & scroll-inset holder (with default system spinner subviews hidden), while its companion
/// `overlayCanvas` is mounted directly on the scroll view's host container (above `UICollectionView`,
/// below `UINavigationBar`) tracking the exact live gap between the top toolbar row and the moving
/// large title.
///
/// Four-stage choreography synced across iOS, Android, and Web PWA (zero horizontal wave line):
/// 1. Pulling (Rainbow Spring Stretch): Solid full-color brand "M" rides near the bottom of the open
///    pull gap while 7 feather-light translucent rainbow wireframe M coils (Red closest -> Orange ->
///    Yellow -> Green -> Cyan -> Blue -> Indigo-Violet topmost, zero magenta) stretch upward like a
///    real damped spring with subtle inertial lag as you drag and over-pull.
/// 2. Releasing / Converging (Elastic Spring Rebound): Releasing above threshold fires a staggered
///    top-down underdamped spring recoil — the 7 rainbow coils snap back into the solid brand M with
///    genuine elastic overshoot & squash-and-bounce, blooming one crisp brand confirmation ring.
/// 3. Refreshing (Weightless Hover): Unified main M floats weightlessly in clean negative space with
///    a subtle periodic translucent contour breath.
/// 4. Completing (Plan B · Prism Shimmer Lift-Off): Diagonal white-gold specular sheen glides across
///    the M with one delicate outer echo contour, then lifts weightlessly upward and dissolves cleanly.
@MainActor
final class AntigravityRefreshControl: UIRefreshControl {
    var onRefresh: (() async -> Void)?

    private let overlayCanvas = AntigravityPullRefreshCanvasView()
    private weak var hostView: UIView?
    private weak var trackedScrollView: UIScrollView?
    private var refreshTask: Task<Void, Never>?
    private var exitTask: Task<Void, Never>?
    private var settleTask: Task<Void, Never>?
    private var lastPullDistance: CGFloat = 0
    private var lastRawPullDistance: CGFloat = 0
    private var lastSlotHeight: CGFloat = 0
    private var lastSignedSlotGap: CGFloat = 0
    private var lastReleaseVelocityY: CGFloat = 0
    private var isUserDragging = false
    private var pendingRefreshOnRelease = false
    private var needsEndRefreshingAfterDrag = false
    private var lastEndRefreshingTime: CFTimeInterval = 0
    private var didFireThresholdHaptic = false
    private let haptic = UIImpactFeedbackGenerator(style: .light)

    /// Pull distance (pt) mapped to progress = 1.0 (armed threshold; tuned for both slow pulls & quick flicks).
    private let pullThreshold: CGFloat = 80
    /// Minimum visible duration for fast-flick bloom + elastic rebound + hover.
    private let minActiveDuration: CFTimeInterval = 0.88
    /// Anti-gravity weightless upward float + slow frosted dissolve duration.
    private let exitDuration: CFTimeInterval = 0.62

    var isActiveCycle: Bool {
        overlayCanvas.isActiveCycle
    }

    var isCompleting: Bool {
        overlayCanvas.isCompleting
    }

    var isHoldingRefresh: Bool {
        isRefreshing || pendingRefreshOnRelease || refreshTask != nil || exitTask != nil || overlayCanvas.isActiveCycle
    }

    /// True briefly right after `endRefreshing()` while UIKit animates `adjustedContentInset.top` back down.
    var isRecentlyEnded: Bool {
        lastEndRefreshingTime > 0 && (CACurrentMediaTime() - lastEndRefreshingTime) < 0.55
    }

    override init() {
        super.init()
        configure()
    }

    required init?(coder: NSCoder) {
        super.init(coder: coder)
        configure()
    }

    private func configure() {
        tintColor = .clear
        attributedTitle = nil
        backgroundColor = .clear
        clipsToBounds = false

        overlayCanvas.isUserInteractionEnabled = false
        overlayCanvas.backgroundColor = .clear
        overlayCanvas.clipsToBounds = true
        overlayCanvas.isHidden = true

        addTarget(self, action: #selector(handleValueChanged), for: .valueChanged)
    }

    deinit {
        refreshTask?.cancel()
        exitTask?.cancel()
        settleTask?.cancel()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        // Hide UIKit's default spinner subviews cleanly without relying on private view class names.
        for subview in subviews {
            if !subview.isHidden { subview.isHidden = true }
            if subview.alpha != 0 { subview.alpha = 0 }
        }
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            cancelAndReset()
        }
    }

    func attachOverlay(to scrollView: UIScrollView) {
        guard let container = scrollView.superview else { return }
        if trackedScrollView !== scrollView {
            trackedScrollView?.panGestureRecognizer.removeTarget(self, action: #selector(handlePanGesture(_:)))
            trackedScrollView = scrollView
            scrollView.panGestureRecognizer.addTarget(self, action: #selector(handlePanGesture(_:)))
        }
        if overlayCanvas.superview !== container {
            overlayCanvas.removeFromSuperview()
            container.insertSubview(overlayCanvas, aboveSubview: scrollView)
            hostView = container
        } else {
            hostView = container
            if let svIdx = container.subviews.firstIndex(of: scrollView),
               let cIdx = container.subviews.firstIndex(of: overlayCanvas),
               cIdx < svIdx {
                container.insertSubview(overlayCanvas, aboveSubview: scrollView)
            }
        }
    }

    func detachOverlay() {
        trackedScrollView?.panGestureRecognizer.removeTarget(self, action: #selector(handlePanGesture(_:)))
        trackedScrollView = nil
        cancelAndReset()
        overlayCanvas.removeFromSuperview()
        hostView = nil
    }

    /// Preempts any winding-down `.completing` exit so consecutive pulls always respond instantaneously.
    private func preemptCompletingIfNeeded() {
        guard refreshTask == nil, overlayCanvas.isCompleting else { return }
        exitTask?.cancel()
        exitTask = nil
        settleTask?.cancel()
        settleTask = nil
        pendingRefreshOnRelease = false
        didFireThresholdHaptic = false
        if isRefreshing {
            if isUserDragging {
                // Defer `endRefreshing()` until drag ends so UIKit never yanks `adjustedContentInset` mid-drag.
                needsEndRefreshingAfterDrag = true
            } else {
                needsEndRefreshingAfterDrag = false
                lastEndRefreshingTime = CACurrentMediaTime()
                super.endRefreshing()
            }
        }
        overlayCanvas.resetToIdle()
    }

    /// Called on every scroll-offset / navBar-bounds update from `ListScrollMetricsBridge`.
    func updateScrollState(
        pullDistance: CGFloat,
        rawPullDistance: CGFloat = 0,
        signedSlotGap: CGFloat? = nil,
        slotFrame: CGRect,
        isDragging: Bool,
        suppressDisplay: Bool
    ) {
        if suppressDisplay {
            isUserDragging = false
            pendingRefreshOnRelease = false
            if !isRefreshing && refreshTask == nil {
                exitTask?.cancel()
                exitTask = nil
                settleTask?.cancel()
                settleTask = nil
                overlayCanvas.resetToIdle()
            } else {
                overlayCanvas.isHidden = true
            }
            return
        }

        // Auto-expire any finished `.completing` state before inspecting active cycle.
        overlayCanvas.resetIfExitExpired()

        let wasDragging = isUserDragging
        isUserDragging = isDragging

        let clampedPull = max(0, pullDistance)
        let clampedRawPull = max(0, rawPullDistance)
        lastPullDistance = clampedPull
        lastRawPullDistance = clampedRawPull
        let clampedSlotH = max(0, slotFrame.height)
        let resolvedSignedGap = signedSlotGap ?? clampedSlotH
        lastSlotHeight = clampedSlotH
        lastSignedSlotGap = resolvedSignedGap

        var activeTopBleed: CGFloat = 0
        if slotFrame.width > 10 {
            // Keep top frosted fade corridor clear of the status bar / Dynamic Island on every device
            // (Dynamic Island, notch, notchless SE, and iPad all have ~44–54pt open toolbar center).
            // Use window top safe-area converted into `hostView` coordinates (status bar / Dynamic Island)
            // rather than `hostView.safeAreaInsets.top` (which includes the entire `UINavigationBar` height
            // inside `NavigationStack` and would otherwise crush `topBleed` to 0).
            // Always update `overlayCanvas.frame` even when `clampedSlotH` shrinks to 0 so the canvas
            // bottom stays flush with the list top and can never linger floating over scrolled cards.
            let safeTopInHost: CGFloat = {
                if let host = hostView, let window = host.window {
                    return max(0, host.convert(CGPoint(x: 0, y: window.safeAreaInsets.top), from: window).y)
                }
                return trackedScrollView?.window?.safeAreaInsets.top ?? 54.0
            }()
            let topBleed = PullRefreshGeometry.computeTopBleed(
                slotTopInHost: slotFrame.minY,
                safeTopInHost: safeTopInHost,
                maxBleed: AntigravityPullRefreshCanvasView.topBleedHeight
            )
            activeTopBleed = topBleed
            let expandedFrame = CGRect(
                x: slotFrame.minX,
                y: slotFrame.minY - topBleed,
                width: slotFrame.width,
                height: clampedSlotH + topBleed
            )
            if PullRefreshGeometry.shouldUpdateCanvasFrame(current: overlayCanvas.frame, target: expandedFrame) {
                overlayCanvas.frame = expandedFrame
            }
            overlayCanvas.updateTopBleed(topBleed)
        }

        let scrolledCompletelyOutOfView = resolvedSignedGap <= -(activeTopBleed + 24.0)

        // If the user starts a deliberate downward pull while the previous exit is still floating away,
        // immediately preempt `.completing` so the rainbow spring maps 1:1 to their pull without delay.
        let deliberateNewPull = isRefreshing ? (clampedRawPull > 5.0) : (clampedPull > 5.0)
        if isDragging && deliberateNewPull && refreshTask == nil && overlayCanvas.isCompleting {
            preemptCompletingIfNeeded()
        }

        // Handle finger release detected via scroll state transition (fallback if pan callback didn't fire first).
        if wasDragging && !isDragging {
            handleDragEnded()
            if overlayCanvas.isActiveCycle {
                overlayCanvas.isHidden = scrolledCompletelyOutOfView
                overlayCanvas.updateActiveScroll(
                    signedSlotGap: resolvedSignedGap,
                    overPull: clampedRawPull,
                    isDragging: false
                )
                return
            }
        }

        // While actively converging / refreshing / completing, keep tracking the live signed list gap
        // so the brand M rides 1:1 with the list Y-axis (hiding above the nav bar when scrolled up)
        // and still stretches the rainbow spring when over-pulled downward during `.refreshing`.
        if overlayCanvas.isActiveCycle {
            if overlayCanvas.isHidden != scrolledCompletelyOutOfView {
                overlayCanvas.isHidden = scrolledCompletelyOutOfView
            }
            overlayCanvas.updateActiveScroll(
                signedSlotGap: resolvedSignedGap,
                overPull: clampedRawPull,
                isDragging: isDragging
            )
            return
        }

        // Flush any deferred `endRefreshing()` once the finger is up and no new refresh started.
        if needsEndRefreshingAfterDrag && !isDragging && refreshTask == nil && exitTask == nil && !pendingRefreshOnRelease {
            needsEndRefreshingAfterDrag = false
            if isRefreshing {
                lastEndRefreshingTime = CACurrentMediaTime()
                super.endRefreshing()
            }
        }

        // Self-heal stale UIKit `isRefreshing == true` if scroll is not dragging and no refresh task is active.
        // Deferred by one main-queue turn so a same-runloop `.valueChanged` trigger always runs first.
        if isRefreshing && !isDragging && !pendingRefreshOnRelease && refreshTask == nil && exitTask == nil {
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                if self.isRefreshing
                    && !self.isUserDragging
                    && self.trackedScrollView?.isDragging != true
                    && !self.pendingRefreshOnRelease
                    && self.refreshTask == nil
                    && self.exitTask == nil
                    && !self.overlayCanvas.isActiveCycle {
                    self.lastEndRefreshingTime = CACurrentMediaTime()
                    self.endRefreshing()
                    self.didFireThresholdHaptic = false
                    self.overlayCanvas.resetToIdle()
                }
            }
            return
        }

        // A new pull-to-refresh gesture can ONLY begin while the user is actively dragging.
        // Passive scroll-view rebounds (e.g. UIKit collapsing after `endRefreshing()` or top momentum bounce)
        // must never resurrect `.pulling` out of `.idle` (which caused the mid-exit flash/jump).
        if overlayCanvas.isIdle && !isDragging {
            didFireThresholdHaptic = false
            pendingRefreshOnRelease = false
            return
        }

        if clampedPull <= 1.0 && clampedSlotH <= 1.0 && !isDragging {
            didFireThresholdHaptic = false
            pendingRefreshOnRelease = false
            overlayCanvas.resetToIdle()
            return
        }

        if scrolledCompletelyOutOfView {
            didFireThresholdHaptic = false
            if !overlayCanvas.isIdle {
                overlayCanvas.resetToIdle()
            }
            return
        }

        let progress = clampedPull / pullThreshold
        if progress >= 1.0 && !didFireThresholdHaptic {
            didFireThresholdHaptic = true
            haptic.prepare()
            haptic.impactOccurred(intensity: 0.72)
        } else if progress < 0.72 {
            didFireThresholdHaptic = false
        }

        overlayCanvas.updatePulling(
            signedSlotGap: resolvedSignedGap,
            progress: progress,
            isDragging: isDragging
        )
    }

    @objc private func handlePanGesture(_ gesture: UIPanGestureRecognizer) {
        switch gesture.state {
        case .began:
            isUserDragging = true
            overlayCanvas.resetIfExitExpired()
        case .changed:
            isUserDragging = true
        case .ended, .cancelled, .failed:
            lastReleaseVelocityY = trackedScrollView.map { gesture.velocity(in: $0).y } ?? 0
            isUserDragging = false
            handleDragEnded()
        default:
            break
        }
    }

    private func handleDragEnded() {
        overlayCanvas.resetIfExitExpired()
        guard refreshTask == nil, !overlayCanvas.isActiveCycle else { return }

        if pendingRefreshOnRelease {
            pendingRefreshOnRelease = false
            needsEndRefreshingAfterDrag = false
            let releaseVelY = lastReleaseVelocityY
            lastReleaseVelocityY = 0
            // If user dragged far back up or flicked upward before lifting finger, abort cleanly instead of refreshing.
            if lastPullDistance < pullThreshold * 0.55 || releaseVelY < -200 {
                if isRefreshing {
                    lastEndRefreshingTime = CACurrentMediaTime()
                    super.endRefreshing()
                }
                didFireThresholdHaptic = false
                overlayCanvas.resetToIdle()
                return
            }
            startConvergeAndRefresh()
            return
        }

        // User pulled past our spring threshold (80pt) or executed a deliberate brisk downward flick
        // at the top of the list (>= 48pt rubber-band pull with strong downward release velocity).
        // If we preempted a still-inset `.completing` cycle, require a deliberate downward tug (`rawPull >= 36pt`)
        // so a tiny accidental touch doesn't re-trigger an unwanted loop.
        let isFastDownwardFlick = needsEndRefreshingAfterDrag
            ? (lastRawPullDistance >= 28 && lastReleaseVelocityY >= 420)
            : (lastPullDistance >= 48 && lastReleaseVelocityY >= 420)
        let passedThreshold = needsEndRefreshingAfterDrag
            ? (lastPullDistance >= max(pullThreshold, 96) && lastRawPullDistance >= 36 && lastReleaseVelocityY > -200)
            : (lastPullDistance >= pullThreshold && lastReleaseVelocityY > -200)
        lastReleaseVelocityY = 0
        if passedThreshold || isFastDownwardFlick {
            needsEndRefreshingAfterDrag = false
            if !isRefreshing {
                super.beginRefreshing()
            }
            if let sv = trackedScrollView {
                let targetY = -sv.adjustedContentInset.top
                if sv.contentOffset.y > targetY + 2 {
                    sv.setContentOffset(CGPoint(x: sv.contentOffset.x, y: targetY), animated: true)
                }
            }
            startConvergeAndRefresh()
            return
        }

        // If a previous refresh deferred `endRefreshing()` because the user dragged again, flush it now.
        if needsEndRefreshingAfterDrag {
            needsEndRefreshingAfterDrag = false
            if isRefreshing {
                lastEndRefreshingTime = CACurrentMediaTime()
                super.endRefreshing()
            }
        }
    }

    func cancelAndReset() {
        refreshTask?.cancel()
        refreshTask = nil
        exitTask?.cancel()
        exitTask = nil
        settleTask?.cancel()
        settleTask = nil
        isUserDragging = false
        pendingRefreshOnRelease = false
        needsEndRefreshingAfterDrag = false
        didFireThresholdHaptic = false
        if isRefreshing {
            lastEndRefreshingTime = CACurrentMediaTime()
            super.endRefreshing()
        }
        overlayCanvas.resetToIdle()
    }

    @objc private func handleValueChanged() {
        overlayCanvas.resetIfExitExpired()
        if refreshTask == nil && overlayCanvas.isCompleting {
            preemptCompletingIfNeeded()
        }
        guard refreshTask == nil, !overlayCanvas.isActiveCycle else { return }
        exitTask?.cancel()
        exitTask = nil
        settleTask?.cancel()
        settleTask = nil
        needsEndRefreshingAfterDrag = false

        // Do not snap back while the user's finger is still pulling the spring — wait for release!
        if isUserDragging || trackedScrollView?.isDragging == true {
            pendingRefreshOnRelease = true
            if !didFireThresholdHaptic {
                didFireThresholdHaptic = true
                haptic.prepare()
                haptic.impactOccurred(intensity: 0.78)
            }
            return
        }

        startConvergeAndRefresh()
    }

    private func startConvergeAndRefresh() {
        guard refreshTask == nil else { return }
        exitTask?.cancel()
        exitTask = nil
        settleTask?.cancel()
        settleTask = nil
        pendingRefreshOnRelease = false
        needsEndRefreshingAfterDrag = false

        if !didFireThresholdHaptic {
            didFireThresholdHaptic = true
            haptic.prepare()
            haptic.impactOccurred(intensity: 0.85)
        }

        let startTime = CACurrentMediaTime()
        let initialProgress = max(1.0, lastPullDistance / pullThreshold)
        let initialGap = lastSignedSlotGap > 1.0 ? lastSignedSlotGap : max(lastSlotHeight, lastPullDistance, 62)
        let bloomExtraSec = overlayCanvas.beginElasticRebound(
            fromPullProgress: initialProgress,
            currentSignedSlotGap: initialGap
        )
        let requiredActiveDuration = max(self.minActiveDuration, bloomExtraSec + 0.80)

        let action = onRefresh
        refreshTask = Task { @MainActor [weak self] in
            if let action {
                await action()
            }
            guard let self, !Task.isCancelled else { return }

            let elapsed = CACurrentMediaTime() - startTime
            if elapsed < requiredActiveDuration {
                let remainingNs = UInt64((requiredActiveDuration - elapsed) * 1_000_000_000)
                try? await Task.sleep(nanoseconds: remainingNs)
            }
            guard !Task.isCancelled else { return }

            // Refresh work is finished: release `refreshTask` immediately so any new downward pull
            // during the exit float can preempt `.completing` without delay.
            self.refreshTask = nil
            self.beginCompletingExit()
        }
    }

    private func beginCompletingExit() {
        exitTask?.cancel()
        settleTask?.cancel()
        settleTask = nil

        let duration = self.exitDuration
        overlayCanvas.beginLiftOffExit(duration: duration)

        exitTask = Task { @MainActor [weak self] in
            // Let the prism sheen sweep and the M lift clear of the title first,
            // then trigger UIKit's smooth collapse while M keeps floating upward into the top frosted mist.
            try? await Task.sleep(nanoseconds: UInt64((duration * 0.36) * 1_000_000_000))
            guard let self, !Task.isCancelled else { return }
            self.exitTask = nil
            self.finishRefreshingAndSettle()
        }
    }

    private func finishRefreshingAndSettle() {
        // Avoid calling UIKit `endRefreshing()` while the user is actively pulling downward on a new drag;
        // defer until drag ends so UIKit never wedges its internal refresh inset state.
        if isRefreshing {
            if isUserDragging && (lastRawPullDistance > 4.0 || lastPullDistance > 4.0) {
                needsEndRefreshingAfterDrag = true
            } else {
                needsEndRefreshingAfterDrag = false
                lastEndRefreshingTime = CACurrentMediaTime()
                super.endRefreshing()
            }
        }
        settleTask?.cancel()
        let remainingExitSec = (exitDuration * 0.64) + 0.08
        settleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(remainingExitSec * 1_000_000_000))
            guard let self, !Task.isCancelled else { return }
            self.settleTask = nil
            if self.refreshTask == nil && self.exitTask == nil && self.overlayCanvas.isCompleting {
                self.didFireThresholdHaptic = false
                self.overlayCanvas.resetToIdle()
            }
        }
    }
}

// MARK: - 120Hz Rainbow Spring Vector Canvas

@MainActor
private final class AntigravityPullRefreshCanvasView: UIView {
    enum Phase {
        case idle
        case pulling
        case converging
        case refreshing
        case completing
    }

    private struct RainbowSpringCoil {
        let emergeStart: CGFloat
        let emergeEnd: CGFloat
        let coilFrac: CGFloat
        let scale: CGFloat
        let lineWidth: CGFloat
        let pullStiffness: CGFloat
        let reboundDelay: CFTimeInterval
        let lightRGB: (CGFloat, CGFloat, CGFloat)
        let darkRGB: (CGFloat, CGFloat, CGFloat)
        let lightAlpha: CGFloat
        let darkAlpha: CGFloat
    }

    private final class DisplayLinkProxy: NSObject {
        weak var owner: AntigravityPullRefreshCanvasView?
        init(_ owner: AntigravityPullRefreshCanvasView) { self.owner = owner }
        @objc func onTick(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated { owner.tick(link) }
            } else {
                link.invalidate()
            }
        }
    }

    static let topBleedHeight: CGFloat = 46.0

    private let featherMaskLayer = CAGradientLayer()
    private var topBleed: CGFloat = topBleedHeight

    private var phase: Phase = .idle
    private var slotHeight: CGFloat = 0
    private var signedSlotGap: CGFloat = 0
    private var settleReferenceGap: CGFloat = 62.0
    private var pullProgress: CGFloat = 0
    private var isDragging = false
    private var refreshingOverPull: CGFloat = 0
    private var convergeStartProgress: CGFloat = 1.0
    private var phaseStartTime: CFTimeInterval = 0
    private var exitDuration: CFTimeInterval = 0.62
    private var nowTime: CFTimeInterval = 0
    private var lastTickTime: CFTimeInterval = 0
    private nonisolated(unsafe) var displayLink: CADisplayLink?

    /// Captured live hover state at `.refreshing -> .completing` handoff for C1-continuous anti-gravity lift-off,
    /// paired with list-top anchoring so upward scrolls always carry the brand M upward off-screen with the list.
    private var lastRenderedMainY: CGFloat = 0
    private var hasLastRenderedMainY: Bool = false
    private var lastRenderedScaleX: CGFloat = 1.0
    private var lastRenderedScaleY: CGFloat = 1.0
    private var exitStartLocalY: CGFloat = 76.0
    private var exitStartSignedGap: CGFloat = 62.0
    private var exitMinSignedGap: CGFloat = 62.0
    private var exitAnchorAboveList: CGFloat = 30.0
    private var exitLiftDistance: CGFloat = 56.0
    private var exitStartScaleX: CGFloat = 1.0
    private var exitStartScaleY: CGFloat = 1.0

    /// Brief bloom-out beat ONLY for ultra-shallow rapid flicks where pull height barely opened before release.
    private var bloomExpandDuration: CFTimeInterval = 0
    private var bloomTargetSpan: CGFloat = 66.0

    /// Direct Y-axis target lifts + small bounded elastic micro-oscillators for zero-lag spring tracking,
    /// plus full free-flight lift/velocity used during `.converging` elastic rebound.
    private var directCoilLift: [CGFloat] = Array(repeating: 0, count: 7)
    private var coilOsc: [CGFloat] = Array(repeating: 0, count: 7)
    private var coilOscVel: [CGFloat] = Array(repeating: 0, count: 7)
    private var coilLift: [CGFloat] = Array(repeating: 0, count: 7)
    private var coilVel: [CGFloat] = Array(repeating: 0, count: 7)
    private var coilActive: [Bool] = Array(repeating: false, count: 7)
    private var mainReleaseOffsetAboveList: CGFloat = 24.0

    private let reboundDuration: CFTimeInterval = 0.54
    private static let unitMPath: CGPath = AntigravityMVector.makeUnitPath()
    private static let mAspectRatio: CGFloat = 1.6370
    private static let baseMHeight: CGFloat = 22.0

    /// 7 whisper-light translucent rainbow wireframe coils stacked upward from the main M
    /// (Red closest -> Orange -> Yellow -> Green -> Cyan -> Blue -> Indigo-Violet topmost; zero magenta).
    private static let rainbowCoils: [RainbowSpringCoil] = [
        // 1 (closest): Coral Red
        RainbowSpringCoil(
            emergeStart: 0.06, emergeEnd: 0.30, coilFrac: 0.15, scale: 0.97, lineWidth: 0.92,
            pullStiffness: 380, reboundDelay: 0.072,
            lightRGB: (0.902, 0.282, 0.310), darkRGB: (1.000, 0.388, 0.420),
            lightAlpha: 0.40, darkAlpha: 0.44
        ),
        // 2: Warm Orange
        RainbowSpringCoil(
            emergeStart: 0.12, emergeEnd: 0.40, coilFrac: 0.29, scale: 0.93, lineWidth: 0.86,
            pullStiffness: 350, reboundDelay: 0.060,
            lightRGB: (0.918, 0.463, 0.133), darkRGB: (1.000, 0.588, 0.259),
            lightAlpha: 0.34, darkAlpha: 0.38
        ),
        // 3: Solar Gold Yellow
        RainbowSpringCoil(
            emergeStart: 0.18, emergeEnd: 0.50, coilFrac: 0.43, scale: 0.89, lineWidth: 0.81,
            pullStiffness: 320, reboundDelay: 0.048,
            lightRGB: (0.839, 0.608, 0.024), darkRGB: (0.984, 0.827, 0.302),
            lightAlpha: 0.29, darkAlpha: 0.33
        ),
        // 4: Emerald Green
        RainbowSpringCoil(
            emergeStart: 0.24, emergeEnd: 0.60, coilFrac: 0.57, scale: 0.85, lineWidth: 0.76,
            pullStiffness: 292, reboundDelay: 0.036,
            lightRGB: (0.071, 0.659, 0.424), darkRGB: (0.165, 0.878, 0.588),
            lightAlpha: 0.24, darkAlpha: 0.28
        ),
        // 5: Teal Cyan
        RainbowSpringCoil(
            emergeStart: 0.30, emergeEnd: 0.70, coilFrac: 0.71, scale: 0.81, lineWidth: 0.70,
            pullStiffness: 266, reboundDelay: 0.024,
            lightRGB: (0.031, 0.620, 0.722), darkRGB: (0.141, 0.831, 0.933),
            lightAlpha: 0.20, darkAlpha: 0.23
        ),
        // 6: Sky Blue
        RainbowSpringCoil(
            emergeStart: 0.36, emergeEnd: 0.80, coilFrac: 0.85, scale: 0.77, lineWidth: 0.65,
            pullStiffness: 242, reboundDelay: 0.012,
            lightRGB: (0.145, 0.482, 0.910), darkRGB: (0.298, 0.639, 1.000),
            lightAlpha: 0.16, darkAlpha: 0.19
        ),
        // 7 (topmost): Indigo-Violet (restrained cool indigo, zero magenta; recoils first on release)
        RainbowSpringCoil(
            emergeStart: 0.42, emergeEnd: 0.90, coilFrac: 1.00, scale: 0.73, lineWidth: 0.60,
            pullStiffness: 220, reboundDelay: 0.000,
            lightRGB: (0.357, 0.361, 0.902), darkRGB: (0.506, 0.514, 0.980),
            lightAlpha: 0.12, darkAlpha: 0.15
        ),
    ]

    var isIdle: Bool {
        phase == .idle
    }

    var isCompleting: Bool {
        phase == .completing
    }

    var isActiveCycle: Bool {
        switch phase {
        case .converging, .refreshing:
            return true
        case .completing:
            return (CACurrentMediaTime() - phaseStartTime) < exitDuration + 0.02
        case .idle, .pulling:
            return false
        }
    }

    func resetIfExitExpired() {
        if phase == .completing && (CACurrentMediaTime() - phaseStartTime) >= exitDuration + 0.02 {
            resetToIdle()
        }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isOpaque = false
        contentMode = .redraw
        configureFeatherMask()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        displayLink?.invalidate()
    }

    private func configureFeatherMask() {
        featherMaskLayer.startPoint = CGPoint(x: 0.5, y: 0.0)
        featherMaskLayer.endPoint = CGPoint(x: 0.5, y: 1.0)
        // Smooth cosine S-curve frosted-glass top dissolve across the top bleed corridor + gentle bottom cushion.
        featherMaskLayer.colors = [
            UIColor.black.withAlphaComponent(0.00).cgColor,
            UIColor.black.withAlphaComponent(0.06).cgColor,
            UIColor.black.withAlphaComponent(0.25).cgColor,
            UIColor.black.withAlphaComponent(0.62).cgColor,
            UIColor.black.withAlphaComponent(0.90).cgColor,
            UIColor.black.withAlphaComponent(1.00).cgColor,
            UIColor.black.withAlphaComponent(1.00).cgColor,
            UIColor.black.withAlphaComponent(0.45).cgColor,
            UIColor.black.withAlphaComponent(0.00).cgColor,
        ]
        layer.mask = featherMaskLayer
    }

    func updateTopBleed(_ bleed: CGFloat) {
        let clamped = max(0, bleed)
        if abs(topBleed - clamped) > 0.25 {
            topBleed = clamped
            updateFeatherMaskLayout()
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        updateFeatherMaskLayout()
    }

    private func updateFeatherMaskLayout() {
        let h = max(bounds.height, 1.0)
        // Pin the top frosted-glass dissolve corridor to a fixed physical height (`topFadePt`) from the top edge
        // so the mist gradient NEVER shifts brightness while `bounds.height` collapses during exit.
        let topFadePt = min(topBleed * 0.72, 32.0)
        let topEnd = min(0.85, topFadePt / h)
        // Gentle bottom cushion right above Large Title (softens extreme overshoot while staying clear of floating M).
        let botFeather = min(8.0, max(0, h - topFadePt - 2.0))
        let botStart = max(topEnd + 0.02, 1.0 - botFeather / h)
        let botMid = botStart + (1.0 - botStart) * 0.52

        CATransaction.begin()
        CATransaction.setDisableActions(true)
        featherMaskLayer.frame = bounds
        featherMaskLayer.locations = [
            0.0,
            NSNumber(value: Double(topEnd * 0.20)),
            NSNumber(value: Double(topEnd * 0.42)),
            NSNumber(value: Double(topEnd * 0.66)),
            NSNumber(value: Double(topEnd * 0.86)),
            NSNumber(value: Double(topEnd)),
            NSNumber(value: Double(botStart)),
            NSNumber(value: Double(botMid)),
            1.0,
        ]
        CATransaction.commit()
    }

    func updatePulling(signedSlotGap: CGFloat, progress: CGFloat, isDragging: Bool) {
        let wasIdle = (phase == .idle)
        phase = .pulling
        self.signedSlotGap = signedSlotGap
        self.slotHeight = max(0, signedSlotGap)
        self.pullProgress = min(2.6, max(0, progress))
        self.isDragging = isDragging
        self.refreshingOverPull = 0
        isHidden = false

        let liveSlotH = max(max(0, bounds.height - topBleed), self.slotHeight)
        syncDirectPullTargets(slotH: liveSlotH, progress: self.pullProgress, resetOsc: wasIdle)
        if wasIdle {
            lastTickTime = CACurrentMediaTime()
        }
        if UIAccessibility.isReduceMotionEnabled {
            stopDisplayLink()
            setNeedsDisplay()
        } else {
            startDisplayLink()
            setNeedsDisplay()
        }
    }

    func updateActiveScroll(signedSlotGap: CGFloat, overPull: CGFloat, isDragging: Bool) {
        self.signedSlotGap = signedSlotGap
        self.slotHeight = max(0, signedSlotGap)
        self.isDragging = isDragging
        if phase == .refreshing {
            if !isDragging && overPull <= 1.5 && signedSlotGap >= 50.0 {
                settleReferenceGap = Self.clamp(signedSlotGap, 56.0, 76.0)
            }
            let clampedOver = max(0, overPull)
            let wasOverPulling = refreshingOverPull > 1.5
            refreshingOverPull = clampedOver
            if clampedOver > 1.5 || wasOverPulling {
                syncOverPullTargets(slotH: max(max(0, bounds.height - topBleed), self.slotHeight), overPull: clampedOver)
            }
        } else if phase == .completing {
            // Track the furthest upward scroll observed during exit so a dismissed M never drops back down.
            exitMinSignedGap = min(exitMinSignedGap, signedSlotGap)
        }
        if phase != .idle {
            setNeedsDisplay()
        }
    }

    /// Starts the release choreography directly from the live stretched rainbow spring.
    /// Only if the user executed an ultra-shallow rapid flick before the Y gap opened enough (`< 40pt`),
    /// inserts a short bloom-out beat so all 7 coils still fan cleanly before elastic rebound.
    @discardableResult
    func beginElasticRebound(fromPullProgress progress: CGFloat, currentSignedSlotGap: CGFloat) -> CFTimeInterval {
        let now = CACurrentMediaTime()
        convergeStartProgress = min(2.4, max(0.85, progress))
        signedSlotGap = currentSignedSlotGap
        let initialSlotH = max(currentSignedSlotGap, 64)
        slotHeight = max(0, currentSignedSlotGap)
        settleReferenceGap = Self.clamp(currentSignedSlotGap, 58.0, 72.0)

        let pullMainY = computePullMainCenterY(slotH: initialSlotH, progress: convergeStartProgress)
        let listTopAtRelease = topBleed + initialSlotH
        let minOffsetAboveList = 10.0 + Self.baseMHeight * 0.5
        mainReleaseOffsetAboveList = max(minOffsetAboveList, listTopAtRelease - pullMainY)

        // Ensure `coilLift` reflects at least the direct Y-axis span at release (never starts empty).
        let span = computePullSpringSpan(slotH: initialSlotH, mainCenterY: pullMainY)
        for (i, spec) in Self.rainbowCoils.enumerated() {
            let direct = span * spec.coilFrac
            if !coilActive[i] || coilLift[i] < direct * 0.78 {
                coilLift[i] = direct
                coilVel[i] = 0
            } else {
                coilVel[i] = coilOscVel[i] * 0.35
            }
            coilActive[i] = coilLift[i] > 0.5
        }

        let currentTopLift = coilLift.last ?? 0
        let minFullBloomLift: CGFloat = 44.0
        let deficit = Self.clamp((minFullBloomLift - currentTopLift) / minFullBloomLift, 0, 1)

        if !UIAccessibility.isReduceMotionEnabled && deficit > 0.18 {
            bloomExpandDuration = 0.16 + CFTimeInterval(deficit) * 0.08
            let lowMainY = topBleed + max(Self.baseMHeight * 0.5 + 4.0, initialSlotH - 10.0 - Self.baseMHeight * 0.5)
            bloomTargetSpan = min(max(50.0, lowMainY - (topBleed * 0.42)), 72.0)
            for (i, spec) in Self.rainbowCoils.enumerated() {
                coilActive[i] = true
                let desired = bloomTargetSpan * spec.coilFrac
                let gap = max(0, desired - coilLift[i])
                coilVel[i] = max(coilVel[i], gap * 7.8)
            }
        } else {
            bloomExpandDuration = 0
        }

        phaseStartTime = now
        nowTime = now
        lastTickTime = now
        phase = UIAccessibility.isReduceMotionEnabled ? .refreshing : .converging
        isHidden = false
        startDisplayLink()
        setNeedsDisplay()
        return bloomExpandDuration
    }

    func beginLiftOffExit(duration: CFTimeInterval) {
        let now = CACurrentMediaTime()
        exitDuration = max(0.32, duration)
        let currentListTopY = topBleed + signedSlotGap
        let defaultAnchor = PullRefreshGeometry.refreshAnchorAboveList(settleReferenceGap: settleReferenceGap)
        let fallbackY = currentListTopY - defaultAnchor
        exitStartSignedGap = signedSlotGap
        exitMinSignedGap = signedSlotGap
        exitStartLocalY = hasLastRenderedMainY ? min(lastRenderedMainY, currentListTopY - 14.0) : fallbackY
        exitAnchorAboveList = max(18.0, currentListTopY - exitStartLocalY)
        exitStartScaleX = lastRenderedScaleX
        exitStartScaleY = lastRenderedScaleY
        // Generous anti-gravity vertical float path gliding straight up into the open top frosted mist.
        exitLiftDistance = max(48.0, min(66.0, max(exitStartLocalY, topBleed) - topBleed * 0.20))

        refreshingOverPull = 0
        for i in 0..<Self.rainbowCoils.count {
            directCoilLift[i] = 0
            coilOsc[i] = 0
            coilOscVel[i] = 0
            coilLift[i] = 0
            coilVel[i] = 0
            coilActive[i] = false
        }

        phaseStartTime = now
        nowTime = now
        lastTickTime = now
        phase = .completing
        isHidden = signedSlotGap <= -(topBleed + 24.0)
        startDisplayLink()
        setNeedsDisplay()
    }

    func resetToIdle() {
        stopDisplayLink()
        phase = .idle
        slotHeight = 0
        signedSlotGap = 0
        settleReferenceGap = 62.0
        pullProgress = 0
        isDragging = false
        refreshingOverPull = 0
        bloomExpandDuration = 0
        lastRenderedMainY = 0
        hasLastRenderedMainY = false
        lastRenderedScaleX = 1.0
        lastRenderedScaleY = 1.0
        exitStartSignedGap = 62.0
        exitMinSignedGap = 62.0
        exitAnchorAboveList = 30.0
        for i in 0..<Self.rainbowCoils.count {
            directCoilLift[i] = 0
            coilOsc[i] = 0
            coilOscVel[i] = 0
            coilLift[i] = 0
            coilVel[i] = 0
            coilActive[i] = false
        }
        isHidden = true
    }

    private func startDisplayLink() {
        guard displayLink == nil else { return }
        lastTickTime = CACurrentMediaTime()
        let link = CADisplayLink(target: DisplayLinkProxy(self), selector: #selector(DisplayLinkProxy.onTick(_:)))
        if #available(iOS 15.0, *) {
            link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 120, preferred: 120)
        }
        link.add(to: .main, forMode: .common)
        displayLink = link
    }

    private func stopDisplayLink() {
        displayLink?.invalidate()
        displayLink = nil
    }

    private func tick(_ link: CADisplayLink) {
        let now = CACurrentMediaTime()
        let rawDt = lastTickTime > 0 ? (now - lastTickTime) : (1.0 / 60.0)
        let dt = min(max(rawDt, 1.0 / 240.0), 1.0 / 30.0)
        lastTickTime = now
        nowTime = now

        switch phase {
        case .idle:
            stopDisplayLink()
            return

        case .pulling:
            let settled = stepPullSpringOscillators(dt: CGFloat(dt))
            if settled && !isDragging {
                stopDisplayLink()
            }

        case .converging:
            let elapsed = now - phaseStartTime
            stepConvergeSprings(dt: CGFloat(dt), elapsed: elapsed)
            if elapsed >= bloomExpandDuration + reboundDuration {
                phase = .refreshing
                phaseStartTime = now
                bloomExpandDuration = 0
                refreshingOverPull = 0
                for i in 0..<Self.rainbowCoils.count {
                    directCoilLift[i] = 0
                    coilOsc[i] = 0
                    coilOscVel[i] = 0
                    coilLift[i] = 0
                    coilVel[i] = 0
                    coilActive[i] = false
                }
            }

        case .refreshing:
            if refreshingOverPull > 0.5 || coilActive.contains(true) {
                _ = stepPullSpringOscillators(dt: CGFloat(dt))
            }

        case .completing:
            if (now - phaseStartTime) >= exitDuration + 0.02 {
                resetToIdle()
                return
            }
        }

        setNeedsDisplay()
    }

    // MARK: - Direct Y-Axis Mapping & Damped Spring Integrators

    private func computePullMainCenterY(slotH: CGFloat, progress: CGFloat) -> CGFloat {
        let reveal = Self.smoothstep(0.05, 0.28, progress)
        let mainScale = Self.lerp(0.84, 1.0, reveal)
        let mH = Self.baseMHeight * mainScale
        // Stay anchored clear above `Multigravity` so when the page rebounds upward (`slotH` shrinks),
        // the brand M glides smoothly UP into the `topBleed` frosted feather mist instead of getting clipped at the bottom.
        let bottomMargin = min(14.0, max(7.0, slotH * 0.18))
        return topBleed + slotH - bottomMargin - mH * 0.5
    }

    private func computePullSpringSpan(slotH: CGFloat, mainCenterY: CGFloat) -> CGFloat {
        // Direct Y-axis correspondence: spring span tracks the open vertical pull gap immediately
        // at EVERY pull speed (slow, medium, or fast) with zero speed dead-zone and zero coil crossing.
        let effectiveY = max(0, slotH - 12.0)
        let headroom = max(0, mainCenterY - (topBleed * 0.34 + Self.baseMHeight * 0.36))
        let onset = Self.smoothstep(0.0, 12.0, effectiveY)
        let rawSpan = min(headroom * 0.92, effectiveY * 0.98) * onset
        if rawSpan <= 116.0 {
            return rawSpan
        }
        return 116.0 + (1.0 - exp(-(rawSpan - 116.0) / 52.0)) * 48.0
    }

    private func syncDirectPullTargets(slotH: CGFloat, progress: CGFloat, resetOsc: Bool) {
        let mainY = computePullMainCenterY(slotH: slotH, progress: progress)
        let targetSpan = computePullSpringSpan(slotH: slotH, mainCenterY: mainY)

        for (i, spec) in Self.rainbowCoils.enumerated() {
            let target = targetSpan * spec.coilFrac
            if resetOsc {
                directCoilLift[i] = target
                coilOsc[i] = 0
                coilOscVel[i] = 0
            } else {
                let delta = target - directCoilLift[i]
                directCoilLift[i] = target
                // Inject a strictly-bounded tactile micro-lag so fast speed changes still feel elastic
                // while guaranteeing >= 84% of the exact Y-axis stretch is ALWAYS present on frame 0.
                let rawOsc = coilOsc[i] - delta * (0.14 + spec.coilFrac * 0.10)
                let negBound = min(7.0, target * 0.16)
                let posBound = min(9.5, target * 0.22)
                coilOsc[i] = Self.clamp(rawOsc, -negBound, posBound)
            }
            coilLift[i] = max(0, directCoilLift[i] + coilOsc[i])
            coilActive[i] = target > 0.5 || coilLift[i] > 0.5
        }
    }

    private func syncOverPullTargets(slotH: CGFloat, overPull: CGFloat) {
        let effectiveOver = max(0, overPull - 3.0)
        let onset = Self.smoothstep(0.0, 12.0, effectiveOver)
        let rawSpan = effectiveOver * 0.94 * onset
        let targetSpan: CGFloat = rawSpan <= 104.0
            ? rawSpan
            : 104.0 + (1.0 - exp(-(rawSpan - 104.0) / 48.0)) * 42.0

        for (i, spec) in Self.rainbowCoils.enumerated() {
            let target = targetSpan * spec.coilFrac
            let delta = target - directCoilLift[i]
            directCoilLift[i] = target
            let rawOsc = coilOsc[i] - delta * (0.14 + spec.coilFrac * 0.10)
            let negBound = min(7.0, max(2.0, target * 0.16))
            let posBound = min(9.5, max(2.0, target * 0.22))
            coilOsc[i] = Self.clamp(rawOsc, -negBound, posBound)
            coilLift[i] = max(0, directCoilLift[i] + coilOsc[i])
            coilActive[i] = target > 0.5 || coilLift[i] > 0.5
        }
    }

    private func stepPullSpringOscillators(dt: CGFloat) -> Bool {
        let substeps = dt > (1.0 / 90.0) ? 2 : 1
        let subDt = dt / CGFloat(substeps)
        let zeta: CGFloat = 0.46 // Crisp, lively spring shimmer around the direct Y-axis target

        var allSettled = true
        for (i, spec) in Self.rainbowCoils.enumerated() {
            let target = directCoilLift[i]
            // High stiffness (600..880) ensures micro-oscillations snap crisply to Y height with subtle bounce.
            let stiffness = spec.pullStiffness * 2.35
            let damping = 2.0 * zeta * sqrt(stiffness)
            var o = coilOsc[i]
            var v = coilOscVel[i]
            for _ in 0..<substeps {
                let a = -stiffness * o - damping * v
                v += a * subDt
                o += v * subDt
            }
            let negBound = min(7.5, max(0, target * 0.18))
            let posBound = min(10.0, max(0, target * 0.24))
            o = Self.clamp(o, -negBound, posBound)
            coilOsc[i] = o
            coilOscVel[i] = v
            coilLift[i] = max(0, target + o)
            if target <= 0.4 && abs(o) < 0.15 && abs(v) < 0.8 {
                coilOsc[i] = 0
                coilOscVel[i] = 0
                coilLift[i] = 0
                coilActive[i] = false
            } else {
                coilActive[i] = true
            }

            if abs(o) > 0.08 || abs(v) > 0.6 {
                allSettled = false
            }
        }
        return allSettled
    }

    private func stepConvergeSprings(dt: CGFloat, elapsed: CFTimeInterval) {
        let substeps = dt > (1.0 / 90.0) ? 2 : 1
        let subDt = dt / CGFloat(substeps)

        if elapsed < bloomExpandDuration {
            // Beat 1 (Fast Flick Only): Spring coils rapidly bloom open upward to full rainbow fan!
            let stiffness: CGFloat = 440.0
            let zeta: CGFloat = 0.66
            let damping = 2.0 * zeta * sqrt(stiffness)
            for (i, spec) in Self.rainbowCoils.enumerated() {
                guard coilActive[i] else { continue }
                let target = bloomTargetSpan * spec.coilFrac
                var x = coilLift[i]
                var v = coilVel[i]
                for _ in 0..<substeps {
                    let a = stiffness * (target - x) - damping * v
                    v += a * subDt
                    x += v * subDt
                }
                coilLift[i] = x
                coilVel[i] = v
            }
            return
        }

        // Beat 2: Underdamped elastic rebound snapping top-down into the solid brand M!
        let reboundElapsed = elapsed - bloomExpandDuration
        let stiffness: CGFloat = 350.0
        let zeta: CGFloat = 0.42
        let damping = 2.0 * zeta * sqrt(stiffness)

        for (i, spec) in Self.rainbowCoils.enumerated() {
            guard coilActive[i], reboundElapsed >= spec.reboundDelay else { continue }
            var x = coilLift[i]
            var v = coilVel[i]
            for _ in 0..<substeps {
                let a = -stiffness * x - damping * v
                v += a * subDt
                x += v * subDt
            }
            coilLift[i] = x
            coilVel[i] = v
        }
    }

    // MARK: - CoreGraphics Drawing (Zero Wave + Frosted-Edge Feathered Dissolve)

    override func draw(_ rect: CGRect) {
        guard phase != .idle, bounds.width > 10, bounds.height > 4 else { return }
        guard let ctx = UIGraphicsGetCurrentContext() else { return }

        let isDark = traitCollection.userInterfaceStyle == .dark
        let reduceMotion = UIAccessibility.isReduceMotionEnabled

        let width = bounds.width
        let totalH = bounds.height
        let visibleSlotH = max(0, totalH - topBleed)
        let centerX = width * 0.5

        let baseH = Self.baseMHeight
        let baseW = baseH * Self.mAspectRatio
        let listTopLocalY = topBleed + signedSlotGap
        let refreshAnchorAboveList = PullRefreshGeometry.refreshAnchorAboveList(settleReferenceGap: settleReferenceGap)

        // Smooth fade-in while initially pulling open; once active, rely on 1:1 list-top anchoring
        // and smooth top-edge dissolve so scrolling up carries M smoothly upward into the nav bar mist.
        let pullCollapseAlpha: CGFloat = Self.smoothstep(4.0, 26.0, visibleSlotH)
        let pullCollapseFrost: CGFloat = 1.0 - Self.smoothstep(10.0, 42.0, visibleSlotH)

        func topEdgeVisibility(for centerY: CGFloat) -> CGFloat {
            if topBleed > 10.0 {
                return Self.smoothstep(2.0, max(14.0, topBleed * 0.85), centerY)
            }
            return Self.smoothstep(-baseH * 0.35, 14.0, centerY)
        }

        if reduceMotion {
            drawReduceMotion(
                ctx: ctx,
                centerX: centerX,
                listTopLocalY: listTopLocalY,
                refreshAnchorAboveList: refreshAnchorAboveList,
                baseW: baseW,
                baseH: baseH
            )
            return
        }

        switch phase {
        case .idle:
            return

        case .pulling:
            guard pullCollapseAlpha > 0.01 else { return }
            let p = pullProgress
            let reveal = Self.smoothstep(0.05, 0.28, p)
            let mainScale = Self.lerp(0.84, 1.0, reveal)
            let mainCenterY = computePullMainCenterY(slotH: visibleSlotH, progress: p) + min(0, signedSlotGap)
            guard mainCenterY + baseH * 0.70 > 0 else { return }
            let topVis = topEdgeVisibility(for: mainCenterY)
            let mainAlpha = Self.smoothstep(0.05, 0.22, p) * pullCollapseAlpha * topVis
            let liveSpan = computePullSpringSpan(slotH: visibleSlotH, mainCenterY: mainCenterY)

            let armedBoost: CGFloat = p >= 1.0 ? 1.06 : 1.0
            for i in stride(from: Self.rainbowCoils.count - 1, through: 0, by: -1) {
                let spec = Self.rainbowCoils[i]
                let direct = liveSpan * spec.coilFrac
                let lift = max(0, direct + coilOsc[i])
                guard lift > 0.8 else { continue }
                let py = mainCenterY - lift
                guard py > 2.0 && py < totalH - 2.0 else { continue }

                let revealK = Self.smoothstep(1.5, 10.0 + spec.coilFrac * 18.0, lift)
                guard revealK > 0.01 else { continue }

                let stretchRatio = Self.clamp((lift - spec.coilFrac * 42.0) / 95.0, 0, 1)
                let scaleK = Self.clamp(lift / max(12.0, spec.coilFrac * 56.0), 0, 1)
                let s = Self.lerp(0.98, spec.scale, Self.easeOutCubic(scaleK))
                let sx = s * (1.0 - stretchRatio * 0.045)
                let sy = s * (1.0 + stretchRatio * 0.055)
                let rgb = isDark ? spec.darkRGB : spec.lightRGB
                let maxA = (isDark ? spec.darkAlpha : spec.lightAlpha) * armedBoost
                let alpha = min(0.56, revealK * maxA) * pullCollapseAlpha * topVis

                drawColoredOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: py),
                    width: baseW * sx,
                    height: baseH * sy,
                    rgb: rgb,
                    alpha: alpha,
                    lineWidth: spec.lineWidth
                )
            }

            if mainAlpha > 0.01 {
                let topEdgeFrost = 1.0 - Self.smoothstep(topBleed * 0.20, topBleed + 22.0, mainCenterY)
                lastRenderedMainY = mainCenterY
                hasLastRenderedMainY = true
                lastRenderedScaleX = mainScale
                lastRenderedScaleY = mainScale
                drawBrandM(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mainCenterY),
                    width: baseW * mainScale,
                    height: baseH * mainScale,
                    alpha: mainAlpha,
                    frostBlur: max(pullCollapseFrost * 0.65, topEdgeFrost * 0.85)
                )
            }

        case .converging:
            let elapsed = max(0, nowTime - phaseStartTime)
            let isBlooming = elapsed < bloomExpandDuration
            let reboundElapsed = max(0, elapsed - bloomExpandDuration)
            let t = Self.clamp(CGFloat(reboundElapsed / reboundDuration), 0, 1)

            // Anchor every position strictly relative to `listTopLocalY` so upward list movement
            // immediately carries the entire converging choreography upward with the list.
            let lowOffsetAboveList = 10.0 + baseH * 0.5
            let settleOffsetAboveList = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: signedSlotGap,
                settleReferenceGap: settleReferenceGap
            )
            let startOffsetAboveList = max(lowOffsetAboveList, mainReleaseOffsetAboveList)

            let lowMainY = listTopLocalY - lowOffsetAboveList
            let settleMainY = listTopLocalY - settleOffsetAboveList
            let startMainY = listTopLocalY - startOffsetAboveList
            let baseMainY: CGFloat
            if isBlooming {
                let bu = Self.clamp(CGFloat(elapsed / max(bloomExpandDuration, 0.01)), 0, 1)
                baseMainY = Self.lerp(startMainY, lowMainY, Self.easeOutCubic(bu))
            } else {
                let reboundStartY = bloomExpandDuration > 0 ? lowMainY : startMainY
                baseMainY = Self.lerp(reboundStartY, settleMainY, Self.easeOutCubic(Self.clamp(t / 0.55, 0, 1)))
            }

            let impactT = isBlooming ? 0 : Self.clamp((t - 0.18) / 0.68, 0, 1)
            let bounceWave = sin(impactT * 2.5 * .pi) * exp(-impactT * 3.2)
            let mainScaleX = 1.0 + bounceWave * 0.115
            let mainScaleY = 1.0 - bounceWave * 0.095
            let mainCenterY = baseMainY + bounceWave * 4.0

            lastRenderedMainY = mainCenterY
            hasLastRenderedMainY = true
            lastRenderedScaleX = mainScaleX
            lastRenderedScaleY = mainScaleY

            guard mainCenterY + baseH * 0.85 > 0 else { return }
            let visibility = topEdgeVisibility(for: mainCenterY)
            guard visibility > 0.01 else { return }
            let topEdgeFrost = 1.0 - Self.smoothstep(topBleed * 0.18, topBleed + 18.0, mainCenterY)

            // Draw live blooming or underdamped-recoiling rainbow coils.
            let bloomVisibility = isBlooming
                ? Self.smoothstep(0.0, 0.35, CGFloat(elapsed / max(bloomExpandDuration, 0.01)))
                : 1.0
            for i in stride(from: Self.rainbowCoils.count - 1, through: 0, by: -1) {
                let spec = Self.rainbowCoils[i]
                guard coilActive[i] else { continue }
                let localRebound = max(0, reboundElapsed - spec.reboundDelay)
                let localT = Self.clamp(CGFloat(localRebound / (reboundDuration - spec.reboundDelay)), 0, 1)
                guard isBlooming || localT < 0.96 else { continue }

                let lift = coilLift[i]
                let py = mainCenterY - lift
                guard py > 1.0 && py < totalH - 1.0 else { continue }
                let proximity = Self.clamp(abs(lift) / max(18.0, spec.coilFrac * 70.0), 0, 1)
                let s = Self.lerp(1.0, spec.scale, proximity)
                let bloomStretch = isBlooming ? Self.clamp(lift / 90.0, 0, 1) : 0
                let sx = s * (1.0 - bloomStretch * 0.04)
                let sy = s * (1.0 + bloomStretch * 0.05)
                let rgb = isDark ? spec.darkRGB : spec.lightRGB
                let maxA = isDark ? spec.darkAlpha : spec.lightAlpha
                let alpha: CGFloat
                if isBlooming {
                    alpha = min(0.56, maxA * 1.06 * max(bloomVisibility, Self.clamp(lift / 16.0, 0, 1)))
                } else {
                    let boost = 1.0 + sin(Self.clamp(localT / 0.55, 0, 1) * .pi) * 0.16
                    let fade = 1.0 - Self.smoothstep(0.52, 0.94, localT)
                    alpha = min(0.56, maxA * boost * fade)
                }
                guard alpha > 0.01 else { continue }

                drawColoredOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: py),
                    width: baseW * sx,
                    height: baseH * sy,
                    rgb: rgb,
                    alpha: alpha * visibility,
                    lineWidth: spec.lineWidth
                )
            }

            // Crisp single brand-gradient confirmation ring blooming on spring slam-home.
            let ringU = isBlooming ? 0 : Self.clamp((t - 0.26) / 0.56, 0, 1)
            if ringU > 0.01 && ringU < 0.99 {
                let grow = Self.easeOutCubic(ringU)
                let fade = sin(ringU * .pi) * (1.0 - ringU * 0.30)
                drawBrandGradientOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mainCenterY),
                    width: baseW * (1.03 + grow * 0.46),
                    height: baseH * (1.03 + grow * 0.44),
                    alpha: fade * (isDark ? 0.64 : 0.58) * visibility,
                    lineWidth: 1.45
                )
            }

            let mergeSheen: CGFloat? = (!isBlooming && t > 0.28 && t < 0.72) ? Self.clamp((t - 0.28) / 0.44, 0, 1) : nil
            drawBrandM(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mainCenterY),
                width: baseW * mainScaleX,
                height: baseH * mainScaleY,
                alpha: visibility,
                shimmerProgress: mergeSheen,
                frostBlur: topEdgeFrost * 0.75
            )

        case .refreshing:
            let hoverAge = max(0, nowTime - phaseStartTime)
            let hoverAnchor = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: signedSlotGap,
                settleReferenceGap: settleReferenceGap
            )
            let hoverBaseY = listTopLocalY - hoverAnchor
            let pullMainY = computePullMainCenterY(slotH: visibleSlotH, progress: 1.0)
            let overBlend = Self.smoothstep(2.0, 28.0, refreshingOverPull)
            let baseCenterY = Self.lerp(hoverBaseY, pullMainY, overBlend)

            // Dampen idle bobbing when the user is pushing the list upward so Y-tracking feels crisp & rigid.
            let idleBobDamping = Self.smoothstep(settleReferenceGap - 22.0, settleReferenceGap - 4.0, signedSlotGap)
            let floatWave = sin(CGFloat(hoverAge) * 3.6) * (1.0 - overBlend * 0.85) * idleBobDamping
            let breathWave = sin(CGFloat(hoverAge) * 3.6 - 0.75) * (1.0 - overBlend * 0.6) * idleBobDamping
            let sx = 1.0 + breathWave * 0.026
            let sy = 1.0 + breathWave * 0.028
            let mCenterY = baseCenterY + floatWave * 2.4

            lastRenderedMainY = mCenterY
            hasLastRenderedMainY = true
            lastRenderedScaleX = sx
            lastRenderedScaleY = sy

            guard mCenterY + baseH * 0.85 > 0 else { return }
            let visibility = topEdgeVisibility(for: mCenterY)
            guard visibility > 0.01 else { return }
            let topEdgeFrost = 1.0 - Self.smoothstep(topBleed * 0.18, topBleed + 18.0, mCenterY)

            // If user pulls further down while already refreshing, immediately fan the rainbow spring coils!
            for i in stride(from: Self.rainbowCoils.count - 1, through: 0, by: -1) {
                let spec = Self.rainbowCoils[i]
                let lift = coilLift[i]
                guard lift > 0.8 else { continue }
                let py = mCenterY - lift
                guard py > 2.0 && py < totalH - 2.0 else { continue }
                let revealK = Self.smoothstep(1.5, 10.0 + spec.coilFrac * 18.0, lift)
                guard revealK > 0.01 else { continue }
                let stretchRatio = Self.clamp((lift - spec.coilFrac * 42.0) / 95.0, 0, 1)
                let scaleK = Self.clamp(lift / max(12.0, spec.coilFrac * 56.0), 0, 1)
                let s = Self.lerp(0.98, spec.scale, Self.easeOutCubic(scaleK))
                let rgb = isDark ? spec.darkRGB : spec.lightRGB
                let maxA = isDark ? spec.darkAlpha : spec.lightAlpha
                drawColoredOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: py),
                    width: baseW * s * (1.0 - stretchRatio * 0.045),
                    height: baseH * s * (1.0 + stretchRatio * 0.055),
                    rgb: rgb,
                    alpha: min(0.56, revealK * maxA) * visibility,
                    lineWidth: spec.lineWidth
                )
            }

            let cycle = CGFloat(hoverAge.truncatingRemainder(dividingBy: 1.35)) / 1.35
            if cycle < 0.72 && overBlend < 0.35 && idleBobDamping > 0.15 {
                let eu = cycle / 0.72
                let grow = Self.easeOutCubic(eu)
                let fade = sin(eu * .pi) * (1.0 - eu * 0.42) * (1.0 - overBlend / 0.35) * idleBobDamping
                drawNeutralOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * (1.04 + grow * 0.38),
                    height: baseH * (1.04 + grow * 0.36),
                    alpha: fade * (isDark ? 0.26 : 0.22) * visibility,
                    lineWidth: 1.15,
                    isDark: isDark
                )
            }

            drawBrandM(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mCenterY),
                width: baseW * sx,
                height: baseH * sy,
                alpha: visibility,
                frostBlur: topEdgeFrost * 0.75
            )

        case .completing:
            // Stage 4: Anti-Gravity Weightless Upward Float & Slow Frosted Dissolve,
            // constrained above the real moving list top (`maxYAnchoredToList`) so a rapid upward scroll
            // always carries M upward off-screen instead of letting it hover over scrolled conversation cards.
            let elapsed = max(0, nowTime - phaseStartTime)
            let t = Self.clamp(CGFloat(elapsed / exitDuration), 0, 1)

            // Smooth zero-gravity buoyancy ascent right from `t = 0` (C1 continuous from `.refreshing` hover).
            let lift = 0.35 * (t * t) + 0.65 * Self.smoothstep(0.0, 1.0, t)
            let naturalY = exitStartLocalY - lift * exitLiftDistance
            let anchoredListTopY = topBleed + min(exitMinSignedGap, signedSlotGap)
            let maxYAnchoredToList = anchoredListTopY - exitAnchorAboveList
            let mCenterY = min(naturalY, maxYAnchoredToList)

            guard mCenterY + baseH * 0.85 > 0 else { return }

            let launchBreath = sin(Self.clamp(t / 0.36, 0, 1) * .pi) * 0.032
            let sx = Self.lerp(exitStartScaleX, 0.86, lift) + launchBreath
            let sy = Self.lerp(exitStartScaleY, 0.88, lift) + launchBreath

            let shimmerU = Self.clamp(t / 0.42, 0, 1)
            let fadeU = Self.smoothstep(0.18, 0.96, t)
            let topVis = topEdgeVisibility(for: mCenterY)
            let mAlpha = pow(1.0 - fadeU, 1.25) * topVis
            let topEdgeFrost = 1.0 - Self.smoothstep(topBleed * 0.15, topBleed * 0.95, mCenterY)
            let frostAmount = max(topEdgeFrost, Self.smoothstep(0.24, 0.92, t)) * 0.85

            let eu = Self.clamp((t - 0.04) / 0.56, 0, 1)
            if eu > 0 && eu < 1 && topVis > 0.01 {
                let grow = Self.easeOutCubic(eu)
                let fade = sin(eu * .pi) * (1.0 - eu * 0.38) * topVis
                drawNeutralOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * (1.04 + grow * 0.42),
                    height: baseH * (1.04 + grow * 0.40),
                    alpha: fade * (isDark ? 0.36 : 0.30),
                    lineWidth: 1.25,
                    isDark: isDark
                )
            }

            if mAlpha > 0.008 {
                drawBrandM(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * sx,
                    height: baseH * sy,
                    alpha: mAlpha,
                    shimmerProgress: shimmerU > 0.01 && shimmerU < 0.99 ? shimmerU : nil,
                    frostBlur: frostAmount
                )
            }
        }
    }

    private func drawReduceMotion(
        ctx: CGContext,
        centerX: CGFloat,
        listTopLocalY: CGFloat,
        refreshAnchorAboveList: CGFloat,
        baseW: CGFloat,
        baseH: CGFloat
    ) {
        let mCenterY: CGFloat
        let alpha: CGFloat
        switch phase {
        case .idle:
            return
        case .pulling:
            mCenterY = listTopLocalY - min(refreshAnchorAboveList, max(12.0, slotHeight * 0.50))
            alpha = Self.smoothstep(0.15, 0.85, pullProgress)
        case .converging, .refreshing:
            let anchor = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: signedSlotGap,
                settleReferenceGap: settleReferenceGap
            )
            mCenterY = listTopLocalY - anchor
            let age = max(0, nowTime - phaseStartTime)
            alpha = 0.72 + 0.28 * sin(CGFloat(age) * 3.0)
        case .completing:
            let anchoredListTopY = topBleed + min(exitMinSignedGap, signedSlotGap)
            mCenterY = anchoredListTopY - exitAnchorAboveList
            let u = Self.clamp(CGFloat((nowTime - phaseStartTime) / exitDuration), 0, 1)
            alpha = 1.0 - u
        }
        guard mCenterY + baseH * 0.70 > 0 else { return }
        let topVis = topBleed > 10.0
            ? Self.smoothstep(2.0, max(14.0, topBleed * 0.85), mCenterY)
            : Self.smoothstep(-baseH * 0.35, 14.0, mCenterY)
        let finalAlpha = alpha * topVis
        guard finalAlpha > 0.01 else { return }
        drawBrandM(
            ctx: ctx,
            center: CGPoint(x: centerX, y: mCenterY),
            width: baseW,
            height: baseH,
            alpha: finalAlpha
        )
    }

    // MARK: - Sub-Primitives

    private func drawColoredOutline(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        rgb: (CGFloat, CGFloat, CGFloat),
        alpha: CGFloat,
        lineWidth: CGFloat
    ) {
        guard width > 2, height > 2, alpha > 0.008 else { return }
        ctx.saveGState()
        var transform = CGAffineTransform(translationX: center.x - width * 0.5, y: center.y - height * 0.5)
            .scaledBy(x: width, y: height)
        if let path = Self.unitMPath.copy(using: &transform) {
            ctx.setStrokeColor(UIColor(red: rgb.0, green: rgb.1, blue: rgb.2, alpha: alpha).cgColor)
            ctx.setLineWidth(lineWidth)
            ctx.setLineJoin(.round)
            ctx.setLineCap(.round)
            ctx.addPath(path)
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    private func drawNeutralOutline(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        alpha: CGFloat,
        lineWidth: CGFloat,
        isDark: Bool
    ) {
        let rgb: (CGFloat, CGFloat, CGFloat) = isDark ? (0.76, 0.84, 0.96) : (0.45, 0.50, 0.58)
        drawColoredOutline(
            ctx: ctx,
            center: center,
            width: width,
            height: height,
            rgb: rgb,
            alpha: alpha,
            lineWidth: lineWidth
        )
    }

    private func drawBrandGradientOutline(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        alpha: CGFloat,
        lineWidth: CGFloat
    ) {
        guard width > 2, height > 2, alpha > 0.008 else { return }
        let drawRect = CGRect(
            x: center.x - width * 0.5,
            y: center.y - height * 0.5,
            width: width,
            height: height
        )
        var transform = CGAffineTransform(translationX: drawRect.minX, y: drawRect.minY)
            .scaledBy(x: width, y: height)
        guard let mPath = Self.unitMPath.copy(using: &transform) else { return }
        let stroked = mPath.copy(strokingWithWidth: lineWidth, lineCap: .round, lineJoin: .round, miterLimit: 2)
        let colorSpace = CGColorSpaceCreateDeviceRGB()

        ctx.saveGState()
        ctx.setAlpha(alpha)
        ctx.addPath(stroked)
        ctx.clip()
        let colors: [CGColor] = [
            UIColor(red: 0.000, green: 0.827, blue: 0.565, alpha: 1.0).cgColor,
            UIColor(red: 0.180, green: 0.651, blue: 0.984, alpha: 1.0).cgColor,
            UIColor(red: 0.973, green: 0.800, blue: 0.275, alpha: 1.0).cgColor,
            UIColor(red: 0.984, green: 0.573, blue: 0.357, alpha: 1.0).cgColor,
            UIColor(red: 0.471, green: 0.549, blue: 0.941, alpha: 1.0).cgColor,
        ]
        if let grad = CGGradient(colorsSpace: colorSpace, colors: colors as CFArray, locations: [0.0, 0.28, 0.52, 0.76, 1.0]) {
            ctx.drawLinearGradient(
                grad,
                start: CGPoint(x: drawRect.minX, y: drawRect.minY),
                end: CGPoint(x: drawRect.maxX, y: drawRect.maxY),
                options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
            )
        }
        ctx.restoreGState()
    }

    private func drawBrandM(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        alpha: CGFloat,
        shimmerProgress: CGFloat? = nil,
        frostBlur: CGFloat = 0
    ) {
        guard width > 2, height > 2 else { return }
        let drawRect = CGRect(
            x: center.x - width * 0.5,
            y: center.y - height * 0.5,
            width: width,
            height: height
        )

        var transform = CGAffineTransform(translationX: drawRect.minX, y: drawRect.minY)
            .scaledBy(x: width, y: height)
        guard let mPath = Self.unitMPath.copy(using: &transform) else { return }

        // Soft frosted-glass edge halo when dissolving upward or collapsing so edges melt instead of cutting.
        if frostBlur > 0.03 {
            let f = Self.clamp(frostBlur, 0, 1)
            ctx.saveGState()
            ctx.setAlpha(alpha * f * 0.42)
            ctx.setShadow(
                offset: .zero,
                blur: 5.0 + f * 9.0,
                color: UIColor(red: 0.42, green: 0.62, blue: 0.95, alpha: 0.55).cgColor
            )
            ctx.addPath(mPath)
            ctx.setFillColor(UIColor(red: 0.42, green: 0.62, blue: 0.95, alpha: 0.18).cgColor)
            ctx.fillPath()
            ctx.restoreGState()
        }

        let colorSpace = CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        ctx.setAlpha(alpha)
        ctx.addPath(mPath)
        ctx.clip()

        // Layer 1 (gTop): Vivid brand spectrum across both arches (Emerald -> Lime -> Solar Gold -> Coral -> Crimson)
        let topColors: [CGColor] = [
            UIColor(red: 0.000, green: 0.827, blue: 0.565, alpha: 1.0).cgColor, // #00D390
            UIColor(red: 0.565, green: 0.847, blue: 0.455, alpha: 1.0).cgColor, // #90D874
            UIColor(red: 0.973, green: 0.800, blue: 0.275, alpha: 1.0).cgColor, // #F8CC46
            UIColor(red: 0.984, green: 0.573, blue: 0.357, alpha: 1.0).cgColor, // #FB925B
            UIColor(red: 0.890, green: 0.263, blue: 0.396, alpha: 1.0).cgColor, // #E34365
        ]
        if let gTop = CGGradient(colorsSpace: colorSpace, colors: topColors as CFArray, locations: [0.0, 0.26, 0.50, 0.72, 1.0]) {
            ctx.drawLinearGradient(
                gTop,
                start: CGPoint(x: drawRect.minX, y: drawRect.minY + height * 0.20),
                end: CGPoint(x: drawRect.maxX, y: drawRect.minY + height * 0.25),
                options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
            )
        }

        // Layer 2 (gBot): Vertical sky-blue -> cool-indigo wash across lower legs & valley
        let botColors: [CGColor] = [
            UIColor(red: 0.180, green: 0.651, blue: 0.984, alpha: 0.00).cgColor, // #2EA6FB (0%)
            UIColor(red: 0.180, green: 0.651, blue: 0.984, alpha: 0.74).cgColor, // #2EA6FB
            UIColor(red: 0.357, green: 0.529, blue: 0.910, alpha: 0.90).cgColor, // #5B87E8
            UIColor(red: 0.471, green: 0.549, blue: 0.941, alpha: 0.94).cgColor, // #788CF0
        ]
        if let gBot = CGGradient(colorsSpace: colorSpace, colors: botColors as CFArray, locations: [0.0, 0.48, 0.80, 1.0]) {
            ctx.drawLinearGradient(
                gBot,
                start: CGPoint(x: drawRect.minX + width * 0.50, y: drawRect.minY + height * 0.38),
                end: CGPoint(x: drawRect.minX + width * 0.56, y: drawRect.minY + height * 1.02),
                options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
            )
        }

        // Layer 3 (gLeftBlue): Radial sky-blue glow grounding the lower-left arch leg & center valley
        let leftBlueColors: [CGColor] = [
            UIColor(red: 0.184, green: 0.651, blue: 0.988, alpha: 0.96).cgColor, // #2FA6FC
            UIColor(red: 0.157, green: 0.639, blue: 0.965, alpha: 0.48).cgColor, // #28A3F6
            UIColor(red: 0.157, green: 0.639, blue: 0.965, alpha: 0.00).cgColor,
        ]
        if let gLeft = CGGradient(colorsSpace: colorSpace, colors: leftBlueColors as CFArray, locations: [0.0, 0.55, 1.0]) {
            let radialCenter = CGPoint(x: drawRect.minX + width * 0.32, y: drawRect.minY + height * 0.94)
            ctx.drawRadialGradient(
                gLeft,
                startCenter: radialCenter,
                startRadius: 0,
                endCenter: radialCenter,
                endRadius: width * 0.46,
                options: []
            )
        }

        // Optional diagonal white-gold specular sheen (convergence flash & Plan B exit)
        if let shU = shimmerProgress {
            let sweepX = Self.lerp(drawRect.minX - width * 0.45, drawRect.maxX + width * 0.45, shU)
            let bandW = width * 0.34
            let sheenAlpha = sin(shU * .pi) * 0.78
            let sColors: [CGColor] = [
                UIColor(white: 1.0, alpha: 0.0).cgColor,
                UIColor(white: 1.0, alpha: sheenAlpha).cgColor,
                UIColor(white: 1.0, alpha: 0.0).cgColor,
            ]
            if let sGrad = CGGradient(colorsSpace: colorSpace, colors: sColors as CFArray, locations: [0.0, 0.5, 1.0]) {
                ctx.saveGState()
                ctx.setBlendMode(.screen)
                ctx.drawLinearGradient(
                    sGrad,
                    start: CGPoint(x: sweepX - bandW, y: drawRect.minY - height * 0.2),
                    end: CGPoint(x: sweepX + bandW, y: drawRect.maxY + height * 0.2),
                    options: []
                )
                ctx.restoreGState()
            }
        }

        ctx.restoreGState()
    }

    // MARK: - Easing Helpers

    private static func clamp(_ v: CGFloat, _ lo: CGFloat, _ hi: CGFloat) -> CGFloat {
        min(hi, max(lo, v))
    }

    private static func lerp(_ a: CGFloat, _ b: CGFloat, _ t: CGFloat) -> CGFloat {
        a + (b - a) * t
    }

    private static func smoothstep(_ edge0: CGFloat, _ edge1: CGFloat, _ x: CGFloat) -> CGFloat {
        let t = clamp((x - edge0) / (edge1 - edge0), 0, 1)
        return t * t * (3.0 - 2.0 * t)
    }

    private static func easeInQuad(_ t: CGFloat) -> CGFloat {
        t * t
    }

    private static func easeOutCubic(_ t: CGFloat) -> CGFloat {
        let u = 1.0 - t
        return 1.0 - u * u * u
    }
}

// MARK: - Exact Multigravity Brand Double-Arch "M" Vector Path

private enum AntigravityMVector {
    /// 42 cubic Bezier segments normalized to [0, 1] x [0, 1] directly from `web/icons/icon.svg`.
    static func makeUnitPath() -> CGPath {
        let p = CGMutablePath()
        p.move(to: CGPoint(x: 0.50089, y: 0.39744))
        let segs: [(CGFloat, CGFloat, CGFloat, CGFloat, CGFloat, CGFloat)] = [
            (0.49923, 0.39655, 0.49751, 0.39705, 0.49581, 0.39571),
            (0.48780, 0.38938, 0.48283, 0.37304, 0.47868, 0.36090),
            (0.46852, 0.33127, 0.46174, 0.29831, 0.45470, 0.26645),
            (0.43859, 0.19352, 0.41953, 0.09783, 0.38326, 0.04503),
            (0.37453, 0.03231, 0.36436, 0.02240, 0.35365, 0.01481),
            (0.34880, 0.01137, 0.34392, 0.00767, 0.33877, 0.00564),
            (0.32842, 0.00159, 0.31815, 0.00063, 0.30753, 0.00128),
            (0.29467, 0.00208, 0.28210, 0.00749, 0.27026, 0.01563),
            (0.22912, 0.04393, 0.20510, 0.11936, 0.18864, 0.18296),
            (0.18115, 0.21194, 0.17518, 0.24132, 0.16936, 0.27129),
            (0.14594, 0.39195, 0.13175, 0.51676, 0.10825, 0.63737),
            (0.09553, 0.70261, 0.08076, 0.76867, 0.05820, 0.82676),
            (0.05067, 0.84614, 0.04238, 0.86479, 0.03331, 0.88233),
            (0.02651, 0.89544, 0.01898, 0.90760, 0.01296, 0.92177),
            (0.00318, 0.94476, 0.00000, 0.97642, 0.01850, 0.99034),
            (0.03132, 1.00000, 0.04539, 0.99552, 0.05810, 0.98800),
            (0.08239, 0.97365, 0.10319, 0.94575, 0.12110, 0.91588),
            (0.16721, 0.83903, 0.19313, 0.74214, 0.22531, 0.64993),
            (0.24082, 0.60551, 0.26472, 0.54127, 0.29543, 0.52292),
            (0.33530, 0.49914, 0.35896, 0.56866, 0.37235, 0.61743),
            (0.39405, 0.69656, 0.40652, 0.78180, 0.43412, 0.85653),
            (0.44842, 0.89523, 0.47052, 0.93110, 0.49972, 0.93233),
            (0.52753, 0.93351, 0.54852, 0.89959, 0.56308, 0.86465),
            (0.58522, 0.81150, 0.59736, 0.74894, 0.61071, 0.68897),
            (0.61567, 0.66667, 0.62112, 0.64454, 0.62665, 0.62260),
            (0.63705, 0.58118, 0.65748, 0.51667, 0.68952, 0.51761),
            (0.72244, 0.51859, 0.74768, 0.57448, 0.76353, 0.61621),
            (0.80205, 0.71760, 0.82905, 0.83114, 0.88108, 0.91733),
            (0.89981, 0.94834, 0.92169, 0.97617, 0.94723, 0.98995),
            (0.95994, 0.99681, 0.97596, 0.99882, 0.98715, 0.98466),
            (1.00000, 0.96838, 0.99491, 0.94128, 0.98716, 0.92266),
            (0.97833, 0.90142, 0.96664, 0.88400, 0.95727, 0.86341),
            (0.94048, 0.82650, 0.92700, 0.78666, 0.91583, 0.74446),
            (0.86949, 0.56950, 0.85854, 0.37520, 0.81585, 0.20018),
            (0.79636, 0.12027, 0.77000, 0.03001, 0.71452, 0.00614),
            (0.70368, 0.00147, 0.69273, 0.00000, 0.68154, 0.00085),
            (0.66939, 0.00177, 0.65794, 0.00657, 0.64679, 0.01453),
            (0.63979, 0.01953, 0.63276, 0.02515, 0.62656, 0.03253),
            (0.58429, 0.08279, 0.56244, 0.18994, 0.54559, 0.26783),
            (0.53890, 0.29872, 0.53162, 0.33558, 0.52112, 0.36342),
            (0.51705, 0.37422, 0.51272, 0.38871, 0.50569, 0.39512),
            (0.50413, 0.39655, 0.50243, 0.39640, 0.50089, 0.39744),
        ]
        for s in segs {
            p.addCurve(
                to: CGPoint(x: s.4, y: s.5),
                control1: CGPoint(x: s.0, y: s.1),
                control2: CGPoint(x: s.2, y: s.3)
            )
        }
        p.closeSubpath()
        return p.copy() ?? p
    }
}
