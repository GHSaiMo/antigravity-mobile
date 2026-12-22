import QuartzCore
import UIKit

/// Native 120Hz "Multigravity Rainbow Phantom Convergence" pull-to-refresh control for the home list.
///
/// Four-stage choreography synced across iOS, Android, and Web PWA:
/// 1. Pulling (Multi-Device Split): Elastic horizon wave rises into a soft crest cradling the steady,
///    full-color Multigravity double-arch "M". As pull deepens, 7 feather-light translucent rainbow
///    wireframe M phantoms (Red -> Orange -> Yellow -> Green -> Cyan -> Blue -> Indigo-Violet, with
///    Red closest to the main logo) unfurl upward like a spectral prism of connected devices.
/// 2. Converging (Rebound to Unity): On release, the horizon rebounds into a damped cosine ripple
///    while the 7 rainbow hairlines cascade downward (Violet first -> Red last) and fuse into the
///    main M, triggering a subtle elastic pop, brief sheen, and one crisp brand confirmation outline.
/// 3. Refreshing (Weightless Hover): Unified main M floats gently above the calm flowing wave.
/// 4. Completing (Plan B · Prism Shimmer Lift-Off): A diagonal specular sheen glides left-to-right
///    across the M accompanied by a single delicate contour echo, then the M lifts weightlessly
///    upward and fades away as the horizon wave flattens cleanly.
@MainActor
final class AntigravityRefreshControl: UIRefreshControl {
    var onRefresh: (() async -> Void)?

    private let canvasView = AntigravityPullRefreshCanvasView()
    private var refreshTask: Task<Void, Never>?
    private var settleTask: Task<Void, Never>?
    private var lastPullDistance: CGFloat = 0
    private var didFireThresholdHaptic = false
    private let haptic = UIImpactFeedbackGenerator(style: .light)

    /// Pull distance (pt) mapped to progress = 1.0 before UIKit fires `.valueChanged`.
    private let pullThreshold: CGFloat = 94
    /// Minimum visible duration for convergence + hover so ultra-fast LAN refreshes feel fluid.
    private let minActiveDuration: CFTimeInterval = 0.78
    /// Plan B Prism Shimmer Lift-Off beat before calling `super.endRefreshing()`.
    private let exitDuration: CFTimeInterval = 0.36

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

        canvasView.isUserInteractionEnabled = false
        canvasView.backgroundColor = .clear
        canvasView.clipsToBounds = false
        canvasView.isHidden = true
        addSubview(canvasView)

        addTarget(self, action: #selector(handleValueChanged), for: .valueChanged)
    }

    deinit {
        refreshTask?.cancel()
        settleTask?.cancel()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        // Hide UIKit's default spinner subviews cleanly without relying on private view class names.
        for subview in subviews where subview !== canvasView {
            if !subview.isHidden { subview.isHidden = true }
            if subview.alpha != 0 { subview.alpha = 0 }
        }
        canvasView.frame = bounds
        if canvasView.superview === self {
            bringSubviewToFront(canvasView)
        }
        canvasView.syncContainerBounds(bounds)
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            cancelAndReset()
        }
    }

    /// Called on every scroll-offset change from `ListScrollMetricsBridge`.
    func updatePullDistance(_ distance: CGFloat) {
        let clamped = max(0, distance)
        lastPullDistance = clamped

        if isRefreshing || canvasView.isActiveCycle {
            if clamped > 0 {
                canvasView.updateLivePullHeight(max(bounds.height, clamped))
            }
            return
        }

        if clamped <= 1.0 {
            didFireThresholdHaptic = false
            canvasView.resetToIdle()
            return
        }

        let progress = clamped / pullThreshold
        if progress >= 1.0 && !didFireThresholdHaptic {
            didFireThresholdHaptic = true
            haptic.prepare()
            haptic.impactOccurred(intensity: 0.72)
        } else if progress < 0.72 {
            didFireThresholdHaptic = false
        }

        canvasView.updatePulling(pullHeight: clamped, progress: progress)
    }

    func cancelAndReset() {
        refreshTask?.cancel()
        refreshTask = nil
        settleTask?.cancel()
        settleTask = nil
        didFireThresholdHaptic = false
        if isRefreshing {
            super.endRefreshing()
        }
        canvasView.resetToIdle()
    }

    @objc private func handleValueChanged() {
        guard refreshTask == nil else { return }
        settleTask?.cancel()
        settleTask = nil

        if !didFireThresholdHaptic {
            didFireThresholdHaptic = true
            haptic.prepare()
            haptic.impactOccurred(intensity: 0.85)
        }

        let startTime = CACurrentMediaTime()
        let initialProgress = max(1.0, lastPullDistance / pullThreshold)
        canvasView.beginConverge(
            fromPullProgress: initialProgress,
            currentHeight: max(bounds.height, lastPullDistance, 64)
        )

        let action = onRefresh
        refreshTask = Task { @MainActor [weak self] in
            if let action {
                await action()
            }
            guard let self, !Task.isCancelled else { return }

            let elapsed = CACurrentMediaTime() - startTime
            if elapsed < self.minActiveDuration {
                let remainingNs = UInt64((self.minActiveDuration - elapsed) * 1_000_000_000)
                try? await Task.sleep(nanoseconds: remainingNs)
            }
            guard !Task.isCancelled else { return }

            self.canvasView.beginLiftOffExit(duration: self.exitDuration)
            // Keep the refresh header open during the specular sheen & weightless lift-off,
            // then hand off to UIKit's smooth collapse right as the logo fades away.
            try? await Task.sleep(nanoseconds: UInt64((self.exitDuration * 0.82) * 1_000_000_000))
            guard !Task.isCancelled else { return }

            self.refreshTask = nil
            self.finishRefreshingAndSettle()
        }
    }

    private func finishRefreshingAndSettle() {
        if isRefreshing {
            super.endRefreshing()
        }
        settleTask?.cancel()
        settleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 240_000_000)
            guard let self, !Task.isCancelled else { return }
            self.settleTask = nil
            if !self.isRefreshing && self.lastPullDistance <= 1.0 {
                self.didFireThresholdHaptic = false
                self.canvasView.resetToIdle()
            }
        }
    }
}

// MARK: - 120Hz Vector Canvas

@MainActor
private final class AntigravityPullRefreshCanvasView: UIView {
    enum Phase {
        case idle
        case pulling
        case converging
        case refreshing
        case completing
    }

    private struct RainbowPhantomSpec {
        let emergeStart: CGFloat
        let emergeEnd: CGFloat
        let maxLift: CGFloat
        let scale: CGFloat
        let lineWidth: CGFloat
        let convergeDelay: CGFloat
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

    private var phase: Phase = .idle
    private var pullHeight: CGFloat = 0
    private var pullProgress: CGFloat = 0
    private var convergeStartProgress: CGFloat = 1.0
    private var phaseStartTime: CFTimeInterval = 0
    private var convergeOriginTime: CFTimeInterval = 0
    private var exitDuration: CFTimeInterval = 0.36
    private var nowTime: CFTimeInterval = 0
    private nonisolated(unsafe) var displayLink: CADisplayLink?

    private let convergeDuration: CFTimeInterval = 0.48
    /// Normalized unit Multigravity double-arch "M" path in [0, 1] x [0, 1].
    private static let unitMPath: CGPath = AntigravityMVector.makeUnitPath()
    private static let mAspectRatio: CGFloat = 1.6370

    /// 7 feather-light translucent rainbow wireframe layers stacked upward from the main M
    /// (Red -> Orange -> Yellow -> Green -> Cyan -> Blue -> Indigo-Violet; Red closest, zero magenta).
    private static let rainbowPhantoms: [RainbowPhantomSpec] = [
        // 1 (closest): Coral Red
        RainbowPhantomSpec(
            emergeStart: 0.14, emergeEnd: 0.48, maxLift: 7.5, scale: 0.97, lineWidth: 0.95,
            convergeDelay: 0.144,
            lightRGB: (0.902, 0.282, 0.310), darkRGB: (1.000, 0.388, 0.420),
            lightAlpha: 0.48, darkAlpha: 0.54
        ),
        // 2: Warm Orange
        RainbowPhantomSpec(
            emergeStart: 0.22, emergeEnd: 0.58, maxLift: 14.5, scale: 0.93, lineWidth: 0.90,
            convergeDelay: 0.120,
            lightRGB: (0.918, 0.463, 0.133), darkRGB: (1.000, 0.588, 0.259),
            lightAlpha: 0.42, darkAlpha: 0.48
        ),
        // 3: Solar Gold Yellow
        RainbowPhantomSpec(
            emergeStart: 0.30, emergeEnd: 0.68, maxLift: 21.5, scale: 0.89, lineWidth: 0.85,
            convergeDelay: 0.096,
            lightRGB: (0.851, 0.620, 0.031), darkRGB: (0.984, 0.827, 0.302),
            lightAlpha: 0.37, darkAlpha: 0.42
        ),
        // 4: Emerald Green
        RainbowPhantomSpec(
            emergeStart: 0.38, emergeEnd: 0.78, maxLift: 28.5, scale: 0.85, lineWidth: 0.80,
            convergeDelay: 0.072,
            lightRGB: (0.071, 0.659, 0.424), darkRGB: (0.165, 0.878, 0.588),
            lightAlpha: 0.32, darkAlpha: 0.36
        ),
        // 5: Teal Cyan
        RainbowPhantomSpec(
            emergeStart: 0.46, emergeEnd: 0.88, maxLift: 35.0, scale: 0.81, lineWidth: 0.75,
            convergeDelay: 0.048,
            lightRGB: (0.031, 0.620, 0.722), darkRGB: (0.141, 0.831, 0.933),
            lightAlpha: 0.26, darkAlpha: 0.30
        ),
        // 6: Sky Blue
        RainbowPhantomSpec(
            emergeStart: 0.54, emergeEnd: 0.98, maxLift: 41.5, scale: 0.77, lineWidth: 0.70,
            convergeDelay: 0.024,
            lightRGB: (0.145, 0.482, 0.910), darkRGB: (0.298, 0.639, 1.000),
            lightAlpha: 0.20, darkAlpha: 0.24
        ),
        // 7 (topmost): Indigo-Violet (restrained cool indigo, zero magenta; dives first on rebound)
        RainbowPhantomSpec(
            emergeStart: 0.62, emergeEnd: 1.08, maxLift: 47.5, scale: 0.73, lineWidth: 0.65,
            convergeDelay: 0.000,
            lightRGB: (0.357, 0.361, 0.902), darkRGB: (0.506, 0.514, 0.980),
            lightAlpha: 0.15, darkAlpha: 0.18
        ),
    ]

    var isActiveCycle: Bool {
        phase == .converging || phase == .refreshing || phase == .completing
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isOpaque = false
        contentMode = .redraw
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        displayLink?.invalidate()
    }

    func syncContainerBounds(_ rect: CGRect) {
        if phase != .idle && rect.width > 0 {
            setNeedsDisplay()
        }
    }

    func updatePulling(pullHeight: CGFloat, progress: CGFloat) {
        stopDisplayLink()
        phase = .pulling
        self.pullHeight = pullHeight
        self.pullProgress = min(1.55, max(0, progress))
        isHidden = false
        setNeedsDisplay()
    }

    func updateLivePullHeight(_ height: CGFloat) {
        pullHeight = max(height, 60)
    }

    func beginConverge(fromPullProgress progress: CGFloat, currentHeight: CGFloat) {
        let now = CACurrentMediaTime()
        convergeStartProgress = min(1.45, max(0.85, progress))
        pullHeight = max(currentHeight, 60)
        phaseStartTime = now
        convergeOriginTime = now
        nowTime = now
        phase = UIAccessibility.isReduceMotionEnabled ? .refreshing : .converging
        isHidden = false
        startDisplayLink()
        setNeedsDisplay()
    }

    func beginLiftOffExit(duration: CFTimeInterval) {
        let now = CACurrentMediaTime()
        exitDuration = max(0.20, duration)
        phaseStartTime = now
        nowTime = now
        phase = .completing
        isHidden = false
        startDisplayLink()
        setNeedsDisplay()
    }

    func resetToIdle() {
        stopDisplayLink()
        phase = .idle
        pullHeight = 0
        pullProgress = 0
        isHidden = true
    }

    private func startDisplayLink() {
        guard displayLink == nil else { return }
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
        nowTime = CACurrentMediaTime()
        if phase == .converging && (nowTime - phaseStartTime) >= convergeDuration {
            phase = .refreshing
            phaseStartTime = nowTime
        } else if phase == .completing && (nowTime - phaseStartTime) >= exitDuration + 0.16 {
            stopDisplayLink()
        }
        setNeedsDisplay()
    }

    // MARK: - CoreGraphics Drawing

    override func draw(_ rect: CGRect) {
        guard phase != .idle, bounds.width > 10, bounds.height > 4 else { return }
        guard let ctx = UIGraphicsGetCurrentContext() else { return }

        let isDark = traitCollection.userInterfaceStyle == .dark
        let reduceMotion = UIAccessibility.isReduceMotionEnabled

        // Visible strip between the bottom of the navigation bar and the top of the list.
        let visibleH: CGFloat = (phase == .pulling)
            ? min(bounds.height, max(0, pullHeight))
            : max(bounds.height, 60)
        guard visibleH > 2 else { return }

        let visibleTop = bounds.height - visibleH
        let width = bounds.width
        let centerX = width * 0.5
        let horizonY = bounds.height - 6.5

        let baseH: CGFloat = 21.5
        let baseW: CGFloat = baseH * Self.mAspectRatio

        if reduceMotion {
            drawReduceMotion(
                ctx: ctx,
                centerX: centerX,
                visibleTop: visibleTop,
                visibleH: visibleH,
                baseW: baseW,
                baseH: baseH
            )
            return
        }

        switch phase {
        case .idle:
            return

        case .pulling:
            let p = pullProgress
            let waveAlpha = Self.clamp(p * 1.45, 0, 1) * (isDark ? 0.32 : 0.36)
            let bumpH = Self.smoothstep(0.06, 1.0, p) * min(11.5, visibleH * 0.18)

            if waveAlpha > 0.005 {
                drawHorizonWave(
                    ctx: ctx, width: width, centerX: centerX, horizonY: horizonY,
                    mode: .pullBump(height: bumpH), alpha: waveAlpha, isDark: isDark
                )
            }

            // Main brand M stays crisp and stable in its true proportions above the wave crest.
            let reveal = Self.smoothstep(0.08, 0.38, p)
            let mainScale = Self.lerp(0.84, 1.0, reveal)
            let mainAlpha = Self.smoothstep(0.08, 0.30, p)
            let crestY = horizonY - bumpH
            let rawMainY = crestY - (baseH * mainScale) * 0.56 - 2.0
            let mainCenterY = max(visibleTop + (baseH * mainScale) * 0.5 + 3.0, rawMainY)

            // Draw 7 feather-light rainbow wireframe phantoms back-to-front (topmost Indigo-Violet -> bottommost Red).
            let availableHeadroom = max(0, mainCenterY - (visibleTop + 7.0))
            let liftScale = min(1.0, availableHeadroom / 48.0)
            for spec in Self.rainbowPhantoms.reversed() {
                let k = Self.smoothstep(spec.emergeStart, spec.emergeEnd, p)
                guard k > 0.01 else { continue }
                let lift = spec.maxLift * liftScale * Self.easeOutCubic(k)
                let py = mainCenterY - lift
                guard py > visibleTop + 5.0 else { continue }
                let s = Self.lerp(0.98, spec.scale, Self.easeOutCubic(k))
                let rgb = isDark ? spec.darkRGB : spec.lightRGB
                let maxA = isDark ? spec.darkAlpha : spec.lightAlpha
                drawColoredOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: py),
                    width: baseW * s,
                    height: baseH * s,
                    rgb: rgb,
                    alpha: k * maxA,
                    lineWidth: spec.lineWidth
                )
            }

            if mainAlpha > 0.01 {
                drawBrandM(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mainCenterY),
                    width: baseW * mainScale,
                    height: baseH * mainScale,
                    alpha: mainAlpha
                )
            }

        case .converging:
            let elapsed = max(0, nowTime - phaseStartTime)
            let t = Self.clamp(CGFloat(elapsed / convergeDuration), 0, 1)

            // Elastic horizon rebounds into a damped cosine ripple.
            let waveAlpha: CGFloat = isDark ? 0.32 : 0.36
            let rippleAmp = 4.6 * exp(-CGFloat(elapsed) * 2.0)
            drawHorizonWave(
                ctx: ctx, width: width, centerX: centerX, horizonY: horizonY,
                mode: .ripple(age: CGFloat(elapsed), amplitude: rippleAmp),
                alpha: waveAlpha, isDark: isDark
            )

            // Main M rises gently from the wave crest to centered hover height.
            let startMainY = horizonY - 22.0
            let settleMainY = visibleTop + (horizonY - visibleTop) * 0.50
            let baseMainY = Self.lerp(startMainY, settleMainY, Self.easeOutCubic(Self.clamp(t / 0.72, 0, 1)))

            // Subtle elastic pop right as the 4 rainbow phantoms fuse into unity (t ≈ 0.50..0.92).
            let mergeImpulse = Self.clamp((t - 0.50) / 0.42, 0, 1)
            let popWave = sin(mergeImpulse * .pi) * exp(-mergeImpulse * 1.1)
            let mainScale = 1.0 + popWave * 0.095
            let mainCenterY = baseMainY + popWave * 1.8

            // Cascade all 7 rainbow hairlines downward (Indigo-Violet -> Blue -> Cyan -> Green -> Gold -> Orange -> Red).
            let availableHeadroom = max(14.0, mainCenterY - (visibleTop + 6.0))
            let liftScale = min(1.0, availableHeadroom / 48.0)
            for spec in Self.rainbowPhantoms.reversed() {
                let startK = Self.smoothstep(spec.emergeStart, spec.emergeEnd, convergeStartProgress)
                guard startK > 0.01 else { continue }
                let localT = Self.clamp((t - spec.convergeDelay) / 0.50, 0, 1)
                guard localT < 0.99 else { continue }
                let dive = localT * localT * localT
                let remaining = (1.0 - dive) * startK
                let py = mainCenterY - spec.maxLift * liftScale * remaining
                let s = Self.lerp(spec.scale, 1.0, dive)
                let rgb = isDark ? spec.darkRGB : spec.lightRGB
                let maxA = isDark ? spec.darkAlpha : spec.lightAlpha
                let boost = 1.0 + sin(localT * .pi) * 0.22
                let fade = 1.0 - Self.smoothstep(0.74, 1.0, localT)
                drawColoredOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: py),
                    width: baseW * s,
                    height: baseH * s,
                    rgb: rgb,
                    alpha: min(0.72, maxA * startK * boost * fade),
                    lineWidth: spec.lineWidth
                )
            }

            // Crisp single brand-gradient confirmation ring blooming on unity fusion.
            let ringU = Self.clamp((t - 0.50) / 0.48, 0, 1)
            if ringU > 0.01 && ringU < 0.99 {
                let grow = Self.easeOutCubic(ringU)
                let fade = sin(ringU * .pi) * (1.0 - ringU * 0.30)
                drawBrandGradientOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mainCenterY),
                    width: baseW * (1.03 + grow * 0.44),
                    height: baseH * (1.03 + grow * 0.42),
                    alpha: fade * (isDark ? 0.64 : 0.56),
                    lineWidth: 1.45
                )
            }

            let mergeSheen: CGFloat? = (t > 0.52 && t < 0.92) ? Self.clamp((t - 0.52) / 0.40, 0, 1) : nil
            drawBrandM(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mainCenterY),
                width: baseW * mainScale,
                height: baseH * mainScale,
                alpha: 1.0,
                shimmerProgress: mergeSheen
            )

        case .refreshing:
            let hoverAge = max(0, nowTime - phaseStartTime)
            let totalRippleAge = max(0, nowTime - convergeOriginTime)
            let baseCenterY = visibleTop + (horizonY - visibleTop) * 0.50

            let floatWave = sin(CGFloat(hoverAge) * 3.6)
            let breathWave = sin(CGFloat(hoverAge) * 3.6 - 0.75)
            let sx = 1.0 + breathWave * 0.025
            let sy = 1.0 + breathWave * 0.028
            let mCenterY = baseCenterY + floatWave * 2.2

            let waveAlpha: CGFloat = isDark ? 0.28 : 0.31
            let residualAmp = 2.0 + 1.8 * exp(-CGFloat(hoverAge) * 1.6)
            drawHorizonWave(
                ctx: ctx, width: width, centerX: centerX, horizonY: horizonY,
                mode: .ripple(age: CGFloat(totalRippleAge), amplitude: residualAmp),
                alpha: waveAlpha, isDark: isDark
            )

            // Gentle periodic single contour pulse while syncing.
            let cycle = CGFloat(hoverAge.truncatingRemainder(dividingBy: 1.35)) / 1.35
            if cycle < 0.72 {
                let eu = cycle / 0.72
                let grow = Self.easeOutCubic(eu)
                let fade = sin(eu * .pi) * (1.0 - eu * 0.42)
                drawNeutralOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * (1.04 + grow * 0.38),
                    height: baseH * (1.04 + grow * 0.36),
                    alpha: fade * (isDark ? 0.26 : 0.22),
                    lineWidth: 1.15,
                    isDark: isDark
                )
            }

            drawBrandM(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mCenterY),
                width: baseW * sx,
                height: baseH * sy,
                alpha: 1.0
            )

        case .completing:
            // Stage 4: Plan B — Prism Shimmer + Weightless Lift-Off (流光扫掠 + 失重轻升)
            let elapsed = max(0, nowTime - phaseStartTime)
            let t = Self.clamp(CGFloat(elapsed / exitDuration), 0, 1)
            let totalRippleAge = max(0, nowTime - convergeOriginTime)
            let baseCenterY = visibleTop + (horizonY - visibleTop) * 0.50

            let shimmerU = Self.clamp(t / 0.54, 0, 1)
            let pop = sin(Self.clamp(t / 0.50, 0, 1) * .pi)
            let lift = Self.easeInQuad(Self.clamp((t - 0.34) / 0.66, 0, 1))

            let sx = 1.0 + pop * 0.075 - lift * 0.14
            let sy = 1.0 + pop * 0.075 - lift * 0.10
            let mCenterY = baseCenterY - pop * 2.5 - lift * 18.0
            let mAlpha = 1.0 - Self.smoothstep(0.56, 0.98, t)

            let waveAlpha = (1.0 - Self.smoothstep(0.26, 0.92, t)) * (isDark ? 0.28 : 0.31)
            if waveAlpha > 0.005 {
                drawHorizonWave(
                    ctx: ctx, width: width, centerX: centerX, horizonY: horizonY,
                    mode: .ripple(age: CGFloat(totalRippleAge), amplitude: 2.0 * (1.0 - t)),
                    alpha: waveAlpha, isDark: isDark
                )
            }

            // Crisp single outer echo contour timed with the shimmer peak.
            let eu = Self.clamp((t - 0.08) / 0.78, 0, 1)
            if eu > 0 && eu < 1 {
                let grow = Self.easeOutCubic(eu)
                let fade = sin(eu * .pi) * (1.0 - eu * 0.35)
                drawNeutralOutline(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * (1.05 + grow * 0.42),
                    height: baseH * (1.05 + grow * 0.40),
                    alpha: fade * (isDark ? 0.44 : 0.38),
                    lineWidth: 1.35,
                    isDark: isDark
                )
            }

            if mAlpha > 0.01 {
                drawBrandM(
                    ctx: ctx,
                    center: CGPoint(x: centerX, y: mCenterY),
                    width: baseW * sx,
                    height: baseH * sy,
                    alpha: mAlpha,
                    shimmerProgress: shimmerU > 0.01 && shimmerU < 0.99 ? shimmerU : nil
                )
            }
        }
    }

    private func drawReduceMotion(
        ctx: CGContext,
        centerX: CGFloat,
        visibleTop: CGFloat,
        visibleH: CGFloat,
        baseW: CGFloat,
        baseH: CGFloat
    ) {
        let alpha: CGFloat
        switch phase {
        case .idle:
            return
        case .pulling:
            alpha = Self.smoothstep(0.15, 0.85, pullProgress)
        case .converging, .refreshing:
            let age = max(0, nowTime - phaseStartTime)
            alpha = 0.72 + 0.28 * sin(CGFloat(age) * 3.0)
        case .completing:
            let u = Self.clamp(CGFloat((nowTime - phaseStartTime) / exitDuration), 0, 1)
            alpha = 1.0 - u
        }
        guard alpha > 0.01 else { return }
        drawBrandM(
            ctx: ctx,
            center: CGPoint(x: centerX, y: visibleTop + visibleH * 0.5),
            width: baseW,
            height: baseH,
            alpha: alpha
        )
    }

    // MARK: - Sub-Primitives

    private enum WaveMode {
        case flat
        case pullBump(height: CGFloat)
        case ripple(age: CGFloat, amplitude: CGFloat)
    }

    private func drawHorizonWave(
        ctx: CGContext,
        width: CGFloat,
        centerX: CGFloat,
        horizonY: CGFloat,
        mode: WaveMode,
        alpha: CGFloat,
        isDark: Bool
    ) {
        let path = CGMutablePath()
        let steps = 72
        let sigma = max(46.0, width * 0.165)

        for i in 0...steps {
            let t = CGFloat(i) / CGFloat(steps)
            let x = t * width
            let dx = x - centerX
            let yOffset: CGFloat

            switch mode {
            case .flat:
                yOffset = 0
            case .pullBump(let bumpH):
                let g = exp(-(dx * dx) / (2.0 * sigma * sigma))
                yOffset = -bumpH * g
            case .ripple(let age, let amplitude):
                let dist = abs(dx)
                let spatialDecay = exp(-dist / max(120.0, width * 0.42))
                let phaseVal = dist * 0.048 - age * 11.5
                yOffset = amplitude * cos(phaseVal) * spatialDecay
            }

            let pt = CGPoint(x: x, y: horizonY + yOffset)
            if i == 0 {
                path.move(to: pt)
            } else {
                path.addLine(to: pt)
            }
        }

        ctx.saveGState()
        let strokeColor = isDark
            ? UIColor(red: 0.80, green: 0.85, blue: 0.94, alpha: alpha)
            : UIColor(red: 0.48, green: 0.52, blue: 0.58, alpha: alpha)
        ctx.setStrokeColor(strokeColor.cgColor)
        ctx.setLineWidth(1.0)
        ctx.setLineCap(.round)
        ctx.addPath(path)
        ctx.strokePath()
        ctx.restoreGState()
    }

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
        shimmerProgress: CGFloat? = nil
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
