import QuartzCore
import UIKit

/// Native 120Hz "Antigravity M Lift-Off" pull-to-refresh control for the home conversation list.
///
/// Four-stage choreography synced across iOS, Android, and Web PWA:
/// 1. Pulling: Elastic horizon membrane lifts into a Gaussian crest while the Multigravity brand
///    gradient double-arch "M" stretches vertically out of the wave with subtle concentric echoes.
/// 2. Launching: Brief squash anticipation followed by an upward elastic launch, trailing two
///    expanding hollow M contour echoes while a damped cosine ripple radiates across the horizon.
/// 3. Refreshing: Weightless hover with gentle vertical float, subtle breathing scale, periodic
///    soft contour pulse, and a calm flowing horizon wave.
/// 4. Completing (Warp-Out): 8-ray tapered starburst + soft radial halo blooms behind the M as its
///    lower legs feather-fade upward into the navigation bar before the refresh header collapses.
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
    /// Minimum total visible duration for launch + hover so ultra-fast LAN refreshes feel fluid.
    private let minActiveDuration: CFTimeInterval = 0.72
    /// Starburst warp-out beat before calling `super.endRefreshing()`.
    private let warpOutDuration: CFTimeInterval = 0.34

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

        // Once triggered or warping out, timeline physics drive the canvas.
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
        canvasView.beginLaunch(fromPullProgress: initialProgress, currentHeight: max(bounds.height, lastPullDistance, 60))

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

            self.canvasView.beginWarpOut(duration: self.warpOutDuration)
            // Keep the refresh header open during the core starburst bloom & upward warp,
            // then hand off to UIKit's spring collapse right as the logo dissolves.
            try? await Task.sleep(nanoseconds: UInt64((self.warpOutDuration * 0.82) * 1_000_000_000))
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
        case launching
        case refreshing
        case completing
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
    private var launchStartProgress: CGFloat = 1.0
    private var phaseStartTime: CFTimeInterval = 0
    private var launchOriginTime: CFTimeInterval = 0
    private var warpDuration: CFTimeInterval = 0.34
    private var nowTime: CFTimeInterval = 0
    private nonisolated(unsafe) var displayLink: CADisplayLink?

    private let launchDuration: CFTimeInterval = 0.44
    /// Normalized unit Multigravity double-arch "M" path in [0, 1] x [0, 1].
    private static let unitMPath: CGPath = AntigravityMVector.makeUnitPath()
    private static let mAspectRatio: CGFloat = 1.6370

    var isActiveCycle: Bool {
        phase == .launching || phase == .refreshing || phase == .completing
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

    func beginLaunch(fromPullProgress progress: CGFloat, currentHeight: CGFloat) {
        let now = CACurrentMediaTime()
        launchStartProgress = min(1.45, max(0.85, progress))
        pullHeight = max(currentHeight, 60)
        phaseStartTime = now
        launchOriginTime = now
        nowTime = now
        phase = UIAccessibility.isReduceMotionEnabled ? .refreshing : .launching
        isHidden = false
        startDisplayLink()
        setNeedsDisplay()
    }

    func beginWarpOut(duration: CFTimeInterval) {
        let now = CACurrentMediaTime()
        warpDuration = max(0.18, duration)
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
        if phase == .launching && (nowTime - phaseStartTime) >= launchDuration {
            phase = .refreshing
            phaseStartTime = nowTime
        } else if phase == .completing && (nowTime - phaseStartTime) >= warpDuration + 0.16 {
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

        let baseH: CGFloat = 22.0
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

        // Compute kinematic state for the current phase.
        var scaleX: CGFloat = 1.0
        var scaleY: CGFloat = 1.0
        var mCenterY: CGFloat = visibleTop + visibleH * 0.48
        var mAlpha: CGFloat = 1.0
        var featherProgress: CGFloat = 0.0

        var waveAlpha: CGFloat = 0.0
        var waveMode: WaveMode = .flat

        struct EchoSpec {
            let sx: CGFloat
            let sy: CGFloat
            let offsetY: CGFloat
            let alpha: CGFloat
            let lineWidth: CGFloat
        }
        var echoes: [EchoSpec] = []
        var starburstStrength: CGFloat = 0.0
        var starburstProgress: CGFloat = 0.0

        switch phase {
        case .idle:
            return

        case .pulling:
            let p = pullProgress
            waveAlpha = Self.clamp(p * 1.45, 0, 1) * (isDark ? 0.30 : 0.34)
            let bumpH = Self.smoothstep(0.06, 1.0, p) * min(14.0, visibleH * 0.24)
            waveMode = .pullBump(height: bumpH)

            let reveal = Self.smoothstep(0.10, 0.45, p)
            let tension = Self.smoothstep(0.25, 1.35, p)
            scaleX = Self.lerp(0.84, 0.68, tension) * Self.lerp(0.65, 1.0, reveal)
            scaleY = Self.lerp(0.55, 1.46, tension) * Self.lerp(0.55, 1.0, reveal)
            let drawnH = baseH * scaleY
            let crestY = horizonY - bumpH
            let detachLift = Self.smoothstep(0.75, 1.35, p) * 6.0
            let rawCenterY = crestY - drawnH * 0.46 - detachLift
            mCenterY = max(visibleTop + drawnH * 0.5 + 3.0, rawCenterY)
            mAlpha = Self.smoothstep(0.10, 0.34, p)

            if p > 0.50 {
                let e1 = Self.smoothstep(0.50, 1.10, p)
                echoes.append(EchoSpec(
                    sx: scaleX * Self.lerp(1.08, 1.24, e1),
                    sy: scaleY * Self.lerp(1.08, 1.24, e1),
                    offsetY: 0,
                    alpha: e1 * (isDark ? 0.44 : 0.38),
                    lineWidth: 1.35
                ))
            }
            if p > 0.74 {
                let e2 = Self.smoothstep(0.74, 1.30, p)
                echoes.append(EchoSpec(
                    sx: scaleX * Self.lerp(1.20, 1.46, e2),
                    sy: scaleY * Self.lerp(1.20, 1.44, e2),
                    offsetY: 0,
                    alpha: e2 * (isDark ? 0.26 : 0.22),
                    lineWidth: 1.1
                ))
            }

        case .launching:
            let elapsed = max(0, nowTime - phaseStartTime)
            let u = Self.clamp(CGFloat(elapsed / launchDuration), 0, 1)
            let baseCenterY = visibleTop + (horizonY - visibleTop) * 0.48

            // Horizon line snaps down & ripples outward.
            waveAlpha = (isDark ? 0.30 : 0.34)
            waveMode = .ripple(age: CGFloat(elapsed), amplitude: 4.8 * exp(-CGFloat(elapsed) * 2.1))

            // 0.00..0.32: Squash anticipation; 0.32..1.00: Elastic upward rocket launch & settle.
            let squashEnd: CGFloat = 0.32
            if u < squashEnd {
                let s = Self.easeInOutCubic(u / squashEnd)
                let startSX: CGFloat = Self.lerp(0.74, 0.68, Self.clamp(launchStartProgress - 0.8, 0, 1))
                let startSY: CGFloat = Self.lerp(1.32, 1.48, Self.clamp(launchStartProgress - 0.8, 0, 1))
                scaleX = Self.lerp(startSX, 1.24, s)
                scaleY = Self.lerp(startSY, 0.62, s)
                mCenterY = baseCenterY + Self.lerp(1.0, 5.5, s)
            } else {
                let k = (u - squashEnd) / (1.0 - squashEnd)
                // Overshoot upward stretch at k ≈ 0.28, then spring cleanly to (1, 1).
                let rocketPeak = sin(k * .pi) * exp(-k * 2.15)
                let settle = Self.easeOutBack(k, overshoot: 0.9)
                scaleX = Self.lerp(1.24, 1.0, Self.clamp(settle, 0, 1.15)) - rocketPeak * 0.34
                scaleY = Self.lerp(0.62, 1.0, Self.clamp(settle, 0, 1.15)) + rocketPeak * 0.58
                mCenterY = baseCenterY + Self.lerp(5.5, 0.0, Self.easeOutCubic(k)) - rocketPeak * 11.5
            }

            // Two delayed expanding concentric hollow M echo rings (reference zoom_04 -> zoom_07).
            let echo1U = Self.clamp((u - 0.08) / 0.82, 0, 1)
            if echo1U > 0 && echo1U < 1 {
                let grow = Self.easeOutCubic(echo1U)
                let fade = sin(echo1U * .pi) * (1.0 - echo1U * 0.32)
                echoes.append(EchoSpec(
                    sx: scaleX * (1.06 + grow * 0.34),
                    sy: scaleY * (1.06 + grow * 0.32),
                    offsetY: 1.5 * grow,
                    alpha: fade * (isDark ? 0.48 : 0.42),
                    lineWidth: 1.4
                ))
            }
            let echo2U = Self.clamp((u - 0.22) / 0.78, 0, 1)
            if echo2U > 0 && echo2U < 1 {
                let grow = Self.easeOutCubic(echo2U)
                let fade = sin(echo2U * .pi) * (1.0 - echo2U * 0.38)
                echoes.append(EchoSpec(
                    sx: scaleX * (1.10 + grow * 0.56),
                    sy: scaleY * (1.10 + grow * 0.54),
                    offsetY: 2.5 * grow,
                    alpha: fade * (isDark ? 0.30 : 0.25),
                    lineWidth: 1.1
                ))
            }

        case .refreshing:
            let hoverAge = max(0, nowTime - phaseStartTime)
            let totalRippleAge = max(0, nowTime - launchOriginTime)
            let baseCenterY = visibleTop + (horizonY - visibleTop) * 0.48

            // Gentle continuous anti-gravity hover + subtle alive breath.
            let floatWave = sin(CGFloat(hoverAge) * 3.6)
            let breathWave = sin(CGFloat(hoverAge) * 3.6 - 0.75)
            scaleX = 1.0 + breathWave * 0.028
            scaleY = 1.0 + breathWave * 0.032
            mCenterY = baseCenterY + floatWave * 2.4

            // Calm traveling horizon energy wave.
            waveAlpha = isDark ? 0.25 : 0.28
            let residualAmp = 2.0 + 1.8 * exp(-CGFloat(hoverAge) * 1.6)
            waveMode = .ripple(age: CGFloat(totalRippleAge), amplitude: residualAmp)

            // Periodic soft outward contour echo every 1.35s so long refreshes feel alive.
            let cycle = CGFloat(hoverAge.truncatingRemainder(dividingBy: 1.35)) / 1.35
            if cycle < 0.75 {
                let eu = cycle / 0.75
                let grow = Self.easeOutCubic(eu)
                let fade = sin(eu * .pi) * (1.0 - eu * 0.4)
                echoes.append(EchoSpec(
                    sx: 1.03 + grow * 0.46,
                    sy: 1.03 + grow * 0.44,
                    offsetY: 0,
                    alpha: fade * (isDark ? 0.24 : 0.20),
                    lineWidth: 1.15
                ))
            }

        case .completing:
            let elapsed = max(0, nowTime - phaseStartTime)
            let u = Self.clamp(CGFloat(elapsed / warpDuration), 0, 1)
            let totalRippleAge = max(0, nowTime - launchOriginTime)
            let baseCenterY = visibleTop + (horizonY - visibleTop) * 0.48

            // Horizon line dampens and fades cleanly.
            waveAlpha = (1.0 - Self.smoothstep(0.15, 0.90, u)) * (isDark ? 0.25 : 0.28)
            waveMode = .ripple(age: CGFloat(totalRippleAge), amplitude: 1.8 * (1.0 - u))

            // 8-ray starburst blooms rapidly and fades smoothly (reference end_02..end_05).
            starburstProgress = u
            starburstStrength = pow(sin(u * .pi), 0.72)

            // M narrows slightly, feathers out from bottom feet, and warps upward into the nav bar.
            let climb = Self.easeInQuad(u)
            scaleX = Self.lerp(1.0, 0.80, climb)
            scaleY = Self.lerp(1.0, 1.15, Self.easeOutCubic(u))
            mCenterY = baseCenterY - climb * 22.0
            featherProgress = Self.smoothstep(0.08, 0.95, u)
            mAlpha = 1.0 - Self.smoothstep(0.55, 1.0, u)
        }

        // 1. Elastic Horizon Membrane
        if waveAlpha > 0.005 {
            drawHorizonWave(
                ctx: ctx,
                width: width,
                centerX: centerX,
                horizonY: horizonY,
                mode: waveMode,
                alpha: waveAlpha,
                isDark: isDark
            )
        }

        // 2. Starburst Warp-Out Glow & 8 Tapered Light Beams
        if starburstStrength > 0.01 {
            drawStarburst(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mCenterY),
                strength: starburstStrength,
                progress: starburstProgress,
                isDark: isDark
            )
        }

        // 3. Concentric Echo M Contour Outlines
        for echo in echoes where echo.alpha > 0.01 {
            drawEchoOutline(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mCenterY + echo.offsetY),
                width: baseW * echo.sx,
                height: baseH * echo.sy,
                alpha: echo.alpha,
                lineWidth: echo.lineWidth,
                isDark: isDark
            )
        }

        // 4. Multigravity Brand Gradient Double-Arch M
        if mAlpha > 0.01 {
            drawBrandM(
                ctx: ctx,
                center: CGPoint(x: centerX, y: mCenterY),
                width: baseW * scaleX,
                height: baseH * scaleY,
                alpha: mAlpha,
                featherProgress: featherProgress
            )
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
        case .launching, .refreshing:
            let age = max(0, nowTime - phaseStartTime)
            alpha = 0.72 + 0.28 * sin(CGFloat(age) * 3.0)
        case .completing:
            let u = Self.clamp(CGFloat((nowTime - phaseStartTime) / warpDuration), 0, 1)
            alpha = 1.0 - u
        }
        guard alpha > 0.01 else { return }
        drawBrandM(
            ctx: ctx,
            center: CGPoint(x: centerX, y: visibleTop + visibleH * 0.5),
            width: baseW,
            height: baseH,
            alpha: alpha,
            featherProgress: 0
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
                // Symmetric traveling cosine ripple radiating outward from center.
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

    private func drawStarburst(
        ctx: CGContext,
        center: CGPoint,
        strength: CGFloat,
        progress: CGFloat,
        isDark: Bool
    ) {
        let colorSpace = CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()

        // Soft 3-stop Gaussian-like radial halo behind the M (zero circular edge cutoff).
        let haloRadius: CGFloat = 44.0 + progress * 20.0
        let haloCoreAlpha = strength * (isDark ? 0.24 : 0.14)
        let haloCore = isDark
            ? UIColor(red: 0.48, green: 0.72, blue: 0.98, alpha: haloCoreAlpha).cgColor
            : UIColor(red: 0.37, green: 0.55, blue: 0.88, alpha: haloCoreAlpha).cgColor
        let haloMid = isDark
            ? UIColor(red: 0.48, green: 0.72, blue: 0.98, alpha: haloCoreAlpha * 0.32).cgColor
            : UIColor(red: 0.37, green: 0.55, blue: 0.88, alpha: haloCoreAlpha * 0.32).cgColor
        let haloEdge = UIColor(red: 0.45, green: 0.65, blue: 0.95, alpha: 0).cgColor
        if let haloGrad = CGGradient(colorsSpace: colorSpace, colors: [haloCore, haloMid, haloEdge] as CFArray, locations: [0, 0.42, 1]) {
            ctx.drawRadialGradient(
                haloGrad,
                startCenter: center,
                startRadius: 0,
                endCenter: center,
                endRadius: haloRadius,
                options: []
            )
        }

        // 8 tapered rays: long horizontal primary beam + vertical beam + 4 diagonal accents.
        let stretch = 0.68 + 0.52 * Self.easeOutCubic(progress)
        let rays: [(angleDeg: CGFloat, length: CGFloat, width: CGFloat, alphaScale: CGFloat)] = [
            (0, 102 * stretch, 1.5, 0.58),
            (180, 102 * stretch, 1.5, 0.58),
            (-90, 42 * stretch, 1.15, 0.38),
            (90, 38 * stretch, 1.15, 0.36),
            (-30, 42 * stretch, 0.95, 0.28),
            (30, 42 * stretch, 0.95, 0.28),
            (-150, 42 * stretch, 0.95, 0.28),
            (150, 42 * stretch, 0.95, 0.28),
        ]

        let beamRGB: (CGFloat, CGFloat, CGFloat) = isDark
            ? (0.78, 0.88, 1.00)
            : (0.42, 0.49, 0.60)

        for ray in rays {
            let rad = ray.angleDeg * .pi / 180.0
            let dx = cos(rad)
            let dy = sin(rad)
            let start = CGPoint(x: center.x + dx * 4.0, y: center.y + dy * 4.0)
            let end = CGPoint(x: center.x + dx * ray.length, y: center.y + dy * ray.length)
            let a = strength * ray.alphaScale

            let c0 = UIColor(red: beamRGB.0, green: beamRGB.1, blue: beamRGB.2, alpha: a).cgColor
            let c1 = UIColor(red: beamRGB.0, green: beamRGB.1, blue: beamRGB.2, alpha: a * 0.42).cgColor
            let c2 = UIColor(red: beamRGB.0, green: beamRGB.1, blue: beamRGB.2, alpha: 0).cgColor
            guard let grad = CGGradient(colorsSpace: colorSpace, colors: [c0, c1, c2] as CFArray, locations: [0, 0.38, 1]) else {
                continue
            }

            ctx.saveGState()
            let linePath = CGMutablePath()
            linePath.move(to: start)
            linePath.addLine(to: end)
            let stroked = linePath.copy(
                strokingWithWidth: ray.width,
                lineCap: .round,
                lineJoin: .round,
                miterLimit: 2
            )
            ctx.addPath(stroked)
            ctx.clip()
            ctx.drawLinearGradient(grad, start: start, end: end, options: [])
            ctx.restoreGState()
        }

        ctx.restoreGState()
    }

    private func drawEchoOutline(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        alpha: CGFloat,
        lineWidth: CGFloat,
        isDark: Bool
    ) {
        guard width > 2, height > 2 else { return }
        ctx.saveGState()
        var transform = CGAffineTransform(translationX: center.x - width * 0.5, y: center.y - height * 0.5)
            .scaledBy(x: width, y: height)
        if let path = Self.unitMPath.copy(using: &transform) {
            let color = isDark
                ? UIColor(red: 0.72, green: 0.82, blue: 0.96, alpha: alpha)
                : UIColor(red: 0.45, green: 0.50, blue: 0.58, alpha: alpha)
            ctx.setStrokeColor(color.cgColor)
            ctx.setLineWidth(lineWidth)
            ctx.setLineJoin(.round)
            ctx.setLineCap(.round)
            ctx.addPath(path)
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    private func drawBrandM(
        ctx: CGContext,
        center: CGPoint,
        width: CGFloat,
        height: CGFloat,
        alpha: CGFloat,
        featherProgress: CGFloat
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

        if featherProgress > 0.01 {
            ctx.beginTransparencyLayer(in: drawRect.insetBy(dx: -4, dy: -4), auxiliaryInfo: nil)
        }

        // Clip to the exact Multigravity double-arch M silhouette and paint the 3-layer brand gradient.
        ctx.saveGState()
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

        // Layer 2 (gBot): Vertical sky-blue -> cool-indigo wash across lower legs & valley (keeps both arch peaks luminous)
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

        ctx.restoreGState()

        // During Stage 4 Warp-Out, feather-dissolve the lower legs upward as the logo climbs.
        if featherProgress > 0.01 {
            let clearStop = Self.lerp(1.05, 0.22, featherProgress)
            let opaqueStop = max(0.0, clearStop - 0.42)
            let maskColors: [CGColor] = [
                UIColor(white: 1, alpha: 1).cgColor,
                UIColor(white: 1, alpha: 1).cgColor,
                UIColor(white: 1, alpha: 0).cgColor,
            ]
            if let maskGrad = CGGradient(
                colorsSpace: colorSpace,
                colors: maskColors as CFArray,
                locations: [0.0, opaqueStop, min(1.0, clearStop)]
            ) {
                ctx.saveGState()
                ctx.setBlendMode(.destinationIn)
                ctx.drawLinearGradient(
                    maskGrad,
                    start: CGPoint(x: drawRect.midX, y: drawRect.minY),
                    end: CGPoint(x: drawRect.midX, y: drawRect.maxY),
                    options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
                )
                ctx.restoreGState()
            }
            ctx.endTransparencyLayer()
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

    private static func easeInOutCubic(_ t: CGFloat) -> CGFloat {
        t < 0.5 ? 4.0 * t * t * t : 1.0 - pow(-2.0 * t + 2.0, 3.0) / 2.0
    }

    private static func easeOutBack(_ t: CGFloat, overshoot c1: CGFloat = 1.2) -> CGFloat {
        let c3 = c1 + 1.0
        let u = t - 1.0
        return 1.0 + c3 * u * u * u + c1 * u * u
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
