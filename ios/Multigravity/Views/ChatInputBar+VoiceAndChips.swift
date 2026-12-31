import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit
import ImageIO

struct NarrationPlayerBar: View {
    let player: NarrationAudioPlayer

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "speaker.wave.2.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.indigo)
            Text(player.statusLabel.isEmpty ? String(localized: "正在语音播报...") : player.statusLabel)
                .font(.system(size: 12, weight: .medium))
                .foregroundColor(.primary)
            Spacer()
            Button("停止") {
                player.stop()
            }
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundColor(.red)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(Color.indigo.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .padding(.horizontal, 16)
    }
}

struct VoiceModeButton: View {
    var diameter: CGFloat = 44
    let isDictating: Bool
    let onStartVoiceCall: () -> Void
    let onStartDictation: () -> Void
    let onStopDictation: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var isPressing = false
    @State private var hasTriggeredDictation = false
    @State private var didStopDictationInCurrentPress = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    private var buttonFillColor: Color {
        if isDictating {
            return Color.indigo
        }
        if isPressing {
            return Color.indigo.opacity(colorScheme == .dark ? 0.32 : 0.22)
        }
        return Color.indigo.opacity(colorScheme == .dark ? 0.20 : 0.12)
    }

    private var buttonBorderColor: Color {
        if isDictating {
            return Color.white.opacity(0.35)
        }
        if isPressing {
            return Color.indigo.opacity(colorScheme == .dark ? 0.45 : 0.30)
        }
        return Color.indigo.opacity(colorScheme == .dark ? 0.30 : 0.18)
    }

    private var iconForegroundColor: Color {
        if isDictating {
            return .white
        }
        if colorScheme == .dark {
            return isPressing
                ? .white
                : Color(red: 165/255.0, green: 166/255.0, blue: 246/255.0)
        }
        return Color.indigo
    }

    var body: some View {
        ZStack {
            Circle()
                .fill(buttonFillColor)
                .frame(width: diameter, height: diameter)
                .overlay(
                    Circle()
                        .stroke(buttonBorderColor, lineWidth: isDictating ? 1.5 : 0.8)
                )
                .shadow(color: isDictating ? Color.indigo.opacity(0.4) : .clear, radius: isDictating ? 6 : 0, x: 0, y: isDictating ? 2 : 0)
                .scaleEffect(isDictating ? 1.08 : (isPressing ? 0.94 : 1.0))
                .animation(.spring(response: 0.25, dampingFraction: 0.7), value: isDictating)
                .animation(.spring(response: 0.2, dampingFraction: 0.7), value: isPressing)

            AntigravityVoiceShape()
                .fill(iconForegroundColor)
                .frame(width: round(diameter * 0.5), height: round(diameter * 0.5))
                .scaleEffect(isDictating ? 1.1 : 1.0)
        }
        .contentShape(Circle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .global)
                .updating($isGestureActive) { _, state, _ in
                    state = true
                }
                .onChanged { _ in
                    if !isPressing {
                        isPressing = true
                        hasTriggeredDictation = false
                        didStopDictationInCurrentPress = false
                        holdTask?.cancel()
                        holdTask = Task { @MainActor in
                            try? await Task.sleep(nanoseconds: 350_000_000)
                            if !Task.isCancelled && isPressing {
                                hasTriggeredDictation = true
                                UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                onStartDictation()
                            }
                        }
                    }
                }
                .onEnded { _ in
                    holdTask?.cancel()
                    holdTask = nil
                    let wasDictating = isDictating || hasTriggeredDictation
                    let alreadyStopped = didStopDictationInCurrentPress
                    isPressing = false
                    hasTriggeredDictation = false
                    didStopDictationInCurrentPress = false

                    if wasDictating {
                        // 按住说话，松手结束
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    } else if !alreadyStopped {
                        // 短按 Tap (<350ms) -> 进入实时语音通话
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStartVoiceCall()
                    }
                }
        )
        .onChange(of: isGestureActive) { wasActive, nowActive in
            // 兜底：若系统/布局中断导致 DragGesture 被取消而未触发 onEnded，
            // @GestureState 仍会重置为 false，确保听写状态不会滞留。
            if wasActive && !nowActive {
                holdTask?.cancel()
                holdTask = nil
                if isPressing {
                    let wasDictating = isDictating || hasTriggeredDictation
                    isPressing = false
                    hasTriggeredDictation = false
                    if wasDictating {
                        didStopDictationInCurrentPress = true
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    }
                }
            }
        }
        .onDisappear {
            holdTask?.cancel()
            holdTask = nil
            if isPressing && (isDictating || hasTriggeredDictation) {
                onStopDictation()
            }
            isPressing = false
            hasTriggeredDictation = false
            didStopDictationInCurrentPress = false
        }
        .accessibilityLabel(isDictating ? String(localized: "正在流式听写，松开结束") : String(localized: "实时语音对话，按住流式听写"))
        .accessibilityHint("短按开始实时语音对话，按住说话可进行流式听写")
        .accessibilityAction(named: String(localized: "实时语音对话")) {
            onStartVoiceCall()
        }
        .accessibilityAction(named: isDictating ? String(localized: "停止语音听写") : String(localized: "开始语音听写")) {
            if isDictating {
                onStopDictation()
            } else {
                onStartDictation()
            }
        }
    }
}

struct HoldToDictateInputOverlay: View {
    let dictationManager: AudioDictationManager
    @Binding var isHoldingLocal: Bool
    let onTapFocus: () -> Void
    let onStartDictation: () -> Void

    var body: some View {
        HoldToDictateTouchCatcherRepresentable(
            dictationManager: dictationManager,
            onHoldingChanged: { holding in
                if isHoldingLocal != holding {
                    isHoldingLocal = holding
                }
            },
            onTapFocus: onTapFocus,
            onStartDictation: onStartDictation
        )
        .accessibilityElement()
        .accessibilityLabel(String(localized: "可按住 转文字"))
        .accessibilityHint(String(localized: "正在转文字，松手完成 · 上滑取消"))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction {
            onTapFocus()
        }
    }
}

/// 纯 UIKit 原生触摸拦截层：解决 SwiftUI Color.clear 浮层无法阻断底层 UITextView 抢焦点弹出键盘的问题。
/// 短按 (<280ms 且未滑动) 回调 onTapFocus 拉起键盘；长按 ≥280ms 触发实时听写，上滑 -96pt 取消。
private struct HoldToDictateTouchCatcherRepresentable: UIViewRepresentable {
    let dictationManager: AudioDictationManager
    let onHoldingChanged: (Bool) -> Void
    let onTapFocus: () -> Void
    let onStartDictation: () -> Void

    func makeUIView(context: Context) -> HoldToDictateTouchCatcherView {
        let view = HoldToDictateTouchCatcherView()
        sync(view)
        return view
    }

    func updateUIView(_ uiView: HoldToDictateTouchCatcherView, context: Context) {
        sync(uiView)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: HoldToDictateTouchCatcherView, context: Context) -> CGSize? {
        if let w = proposal.width, let h = proposal.height, w.isFinite, h.isFinite, w > 0, h > 0 {
            return CGSize(width: w, height: h)
        }
        return nil
    }

    private func sync(_ view: HoldToDictateTouchCatcherView) {
        view.dictationManager = dictationManager
        view.onHoldingChanged = onHoldingChanged
        view.onTapFocus = onTapFocus
        view.onStartDictation = onStartDictation
    }
}

private final class HoldToDictateTouchCatcherView: UIView {
    private let holdTriggerDelay: TimeInterval = 0.28
    private let preTriggerMoveSlop: CGFloat = 16
    private let cancelDragThreshold: CGFloat = -96

    private let heavyHaptic = UIImpactFeedbackGenerator(style: .heavy)
    private let mediumHaptic = UIImpactFeedbackGenerator(style: .medium)
    private let lightHaptic = UIImpactFeedbackGenerator(style: .light)

    weak var dictationManager: AudioDictationManager?
    var onHoldingChanged: ((Bool) -> Void)?
    var onTapFocus: (() -> Void)?
    var onStartDictation: (() -> Void)?

    private weak var activeTouch: UITouch?
    private var startGlobalPoint: CGPoint = .zero
    private var hasTriggeredHold = false
    private var cancelledBeforeTrigger = false
    private var holdWorkItem: DispatchWorkItem?

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        isOpaque = false
        isUserInteractionEnabled = true
        isMultipleTouchEnabled = false
        isExclusiveTouch = true
        NotificationCenter.default.addObserver(
            self,
            selector: #selector(applicationWillResignActive(_:)),
            name: UIApplication.willResignActiveNotification,
            object: nil
        )
    }

    deinit {
        NotificationCenter.default.removeObserver(self)
    }

    @objc private func applicationWillResignActive(_ notification: Notification) {
        cancelActiveGestureIfNeeded(cancelDictation: true, deferStateReset: false)
    }

    override func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        // 手指按下期间禁止外层滑动返回/滚动手势劫持触摸，确保长按与上滑取消完整交付给当前拦截层。
        activeTouch == nil
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    private func isActivelyDictatingFromInputBox() -> Bool {
        guard let manager = dictationManager else { return false }
        return manager.isDictating && manager.triggerSource == .inputBox
    }

    private func notifyHoldingCleared(deferAsync: Bool) {
        guard let callback = onHoldingChanged else { return }
        if deferAsync {
            DispatchQueue.main.async {
                callback(false)
            }
        } else {
            callback(false)
        }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard activeTouch == nil, let touch = touches.first else { return }
        activeTouch = touch
        startGlobalPoint = touch.location(in: nil)
        hasTriggeredHold = false
        cancelledBeforeTrigger = false
        holdWorkItem?.cancel()

        heavyHaptic.prepare()
        lightHaptic.prepare()

        let work = DispatchWorkItem { [weak self] in
            guard let self, self.activeTouch != nil, !self.cancelledBeforeTrigger else { return }
            self.hasTriggeredHold = true
            self.onHoldingChanged?(true)
            self.heavyHaptic.impactOccurred()
            self.onStartDictation?()
        }
        holdWorkItem = work
        DispatchQueue.main.asyncAfter(deadline: .now() + holdTriggerDelay, execute: work)
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        let current = touch.location(in: nil)
        let dx = current.x - startGlobalPoint.x
        let dy = current.y - startGlobalPoint.y

        if !hasTriggeredHold {
            if hypot(dx, dy) > preTriggerMoveSlop {
                cancelledBeforeTrigger = true
                holdWorkItem?.cancel()
                holdWorkItem = nil
            }
        } else if let manager = dictationManager,
                  manager.isDictating,
                  manager.triggerSource == .inputBox {
            let shouldCancel = dy < cancelDragThreshold
            if manager.isCancellingHold != shouldCancel {
                lightHaptic.impactOccurred()
                manager.isCancellingHold = shouldCancel
            }
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        finishGesture(touch: touch, cancelledBySystem: false)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        finishGesture(touch: touch, cancelledBySystem: true)
    }

    override func willMove(toWindow newWindow: UIWindow?) {
        if newWindow == nil {
            cancelActiveGestureIfNeeded(cancelDictation: true, deferStateReset: true)
        }
        super.willMove(toWindow: newWindow)
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        guard window == nil else { return }
        cancelActiveGestureIfNeeded(cancelDictation: true, deferStateReset: true)
    }

    private func cancelActiveGestureIfNeeded(cancelDictation: Bool, deferStateReset: Bool) {
        holdWorkItem?.cancel()
        holdWorkItem = nil
        guard activeTouch != nil || hasTriggeredHold else { return }
        let isDictatingHere = isActivelyDictatingFromInputBox()
        let wasHold = hasTriggeredHold || isDictatingHere
        activeTouch = nil
        hasTriggeredHold = false
        cancelledBeforeTrigger = false
        notifyHoldingCleared(deferAsync: deferStateReset)
        guard cancelDictation && wasHold else { return }
        if isDictatingHere {
            // System interruptions / backgrounding / view teardown must always cancel
            // instead of committing partial speech or ignoring an active slide-to-cancel state.
            dictationManager?.cancel()
        } else if dictationManager?.isCancellingHold == true {
            dictationManager?.isCancellingHold = false
        }
    }

    private func finishGesture(touch: UITouch, cancelledBySystem: Bool) {
        holdWorkItem?.cancel()
        holdWorkItem = nil

        let isDictatingHere = isActivelyDictatingFromInputBox()
        let wasHold = hasTriggeredHold || isDictatingHere
        let wasMovedBeforeTrigger = cancelledBeforeTrigger
        let dy = touch.location(in: nil).y - startGlobalPoint.y
        let shouldCancel = cancelledBySystem
            || (dictationManager?.isCancellingHold == true)
            || (wasHold && dy < cancelDragThreshold)

        activeTouch = nil
        hasTriggeredHold = false
        cancelledBeforeTrigger = false
        onHoldingChanged?(false)

        if wasHold {
            if isDictatingHere {
                if !cancelledBySystem {
                    mediumHaptic.impactOccurred()
                }
                if shouldCancel {
                    dictationManager?.cancel()
                } else {
                    dictationManager?.stop()
                }
            } else if dictationManager?.isCancellingHold == true {
                dictationManager?.isCancellingHold = false
            }
        } else if !cancelledBySystem && !wasMovedBeforeTrigger {
            onTapFocus?()
        }
    }
}

struct InlineMicDictationButton: View {
    let dictationManager: AudioDictationManager
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var isPressing = false
    @State private var hasTriggeredHold = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    private let cancelDragThreshold: CGFloat = -96

    private var isActiveHere: Bool {
        dictationManager.isDictating && dictationManager.triggerSource == .inlineMic
    }

    var body: some View {
        let cancelling = isActiveHere && dictationManager.isCancellingHold
        ZStack {
            Circle()
                .fill(
                    cancelling
                        ? Color.red
                        : (isActiveHere ? Color.indigo : (isPressing ? Color.primary.opacity(0.08) : Color.clear))
                )
                .frame(width: 30, height: 30)
                .scaleEffect(isActiveHere ? 1.08 : (isPressing ? 0.92 : 1.0))
                .animation(.spring(response: 0.22, dampingFraction: 0.72), value: isActiveHere)
                .animation(.spring(response: 0.18, dampingFraction: 0.75), value: isPressing)

            Image(systemName: cancelling ? "xmark" : (isActiveHere ? "mic.fill" : "mic"))
                .font(.system(size: isActiveHere ? 14 : 16, weight: .medium))
                .foregroundStyle(isActiveHere ? Color.white : Color.secondary)
        }
        .frame(width: 30, height: 30)
        .contentShape(Circle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .global)
                .updating($isGestureActive) { _, state, _ in
                    state = true
                }
                .onChanged { value in
                    if !isPressing {
                        isPressing = true
                        hasTriggeredHold = false
                        holdTask?.cancel()
                        if !dictationManager.isDictating {
                            holdTask = Task { @MainActor in
                                try? await Task.sleep(nanoseconds: 280_000_000)
                                if !Task.isCancelled && isPressing {
                                    hasTriggeredHold = true
                                    UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                    onStartDictation(.inlineMic, true)
                                }
                            }
                        }
                    } else if hasTriggeredHold {
                        let shouldCancel = value.translation.height < cancelDragThreshold
                        if dictationManager.isCancellingHold != shouldCancel {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            dictationManager.isCancellingHold = shouldCancel
                        }
                    }
                }
                .onEnded { _ in
                    holdTask?.cancel()
                    holdTask = nil
                    let wasHold = hasTriggeredHold
                    let shouldCancel = dictationManager.isCancellingHold
                    isPressing = false
                    hasTriggeredHold = false

                    if wasHold {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        if shouldCancel {
                            dictationManager.cancel()
                        } else {
                            dictationManager.stop()
                        }
                    } else {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if dictationManager.isDictating {
                            dictationManager.stop()
                        } else {
                            onStartDictation(.inlineMic, false)
                        }
                    }
                }
        )
        .onChange(of: isGestureActive) { wasActive, nowActive in
            if wasActive && !nowActive {
                holdTask?.cancel()
                holdTask = nil
                if isPressing {
                    let wasHold = hasTriggeredHold
                    let shouldCancel = dictationManager.isCancellingHold
                    isPressing = false
                    hasTriggeredHold = false
                    if wasHold && dictationManager.isDictating {
                        if shouldCancel {
                            dictationManager.cancel()
                        } else {
                            dictationManager.stop()
                        }
                    }
                }
            }
        }
        .onDisappear {
            holdTask?.cancel()
            holdTask = nil
            if isPressing && hasTriggeredHold && dictationManager.isDictating {
                if dictationManager.isCancellingHold {
                    dictationManager.cancel()
                } else {
                    dictationManager.stop()
                }
            }
            isPressing = false
            hasTriggeredHold = false
        }
        .accessibilityLabel(String(localized: "语音输入"))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction {
            if dictationManager.isDictating {
                dictationManager.stop()
            } else {
                onStartDictation(.inlineMic, false)
            }
        }
    }
}

/// 微信同款「语音 / 键盘」一键切换圆钮（原生 UIControl + 禁用隐式图层动画，
/// 消除键盘收起或状态动画事务期间 SF Symbol 脱离圆框残留/重影的问题）。
struct WeChatVoiceToggleButton: View {
    let isVoiceBarActive: Bool
    var size: CGFloat = 34
    var isDisabled: Bool = false
    let onToggle: () -> Void

    var body: some View {
        WeChatVoiceToggleButtonRepresentable(
            isVoiceBarActive: isVoiceBarActive,
            size: size,
            isDisabled: isDisabled,
            onToggle: onToggle
        )
        .frame(width: size, height: size)
    }
}

private struct WeChatVoiceToggleButtonRepresentable: UIViewRepresentable {
    let isVoiceBarActive: Bool
    let size: CGFloat
    let isDisabled: Bool
    let onToggle: () -> Void

    func makeUIView(context: Context) -> WeChatVoiceToggleControlView {
        let view = WeChatVoiceToggleControlView()
        view.configure(
            isVoiceBarActive: isVoiceBarActive,
            size: size,
            isDisabled: isDisabled,
            onToggle: onToggle
        )
        return view
    }

    func updateUIView(_ uiView: WeChatVoiceToggleControlView, context: Context) {
        uiView.configure(
            isVoiceBarActive: isVoiceBarActive,
            size: size,
            isDisabled: isDisabled,
            onToggle: onToggle
        )
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: WeChatVoiceToggleControlView, context: Context) -> CGSize? {
        CGSize(width: size, height: size)
    }
}

private final class WeChatVoiceToggleControlView: UIControl {
    private let iconView = UIImageView()
    private let haptic = UIImpactFeedbackGenerator(style: .light)

    private var isVoiceBarActive = false
    private var controlSize: CGFloat = 34
    private var isToggleDisabled = false
    private var onToggle: (() -> Void)?
    private var cachedSymbolPointSize: CGFloat = 0
    private var cachedMicImage: UIImage?
    private var cachedKeyboardImage: UIImage?

    override var isHighlighted: Bool {
        didSet {
            guard oldValue != isHighlighted else { return }
            applyHighlightState()
        }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        setupView()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    private func setupView() {
        isMultipleTouchEnabled = false
        isExclusiveTouch = true
        isAccessibilityElement = true
        clipsToBounds = true
        layer.cornerCurve = .circular

        iconView.contentMode = .center
        iconView.isUserInteractionEnabled = false
        iconView.translatesAutoresizingMaskIntoConstraints = false
        addSubview(iconView)

        NSLayoutConstraint.activate([
            iconView.leadingAnchor.constraint(equalTo: leadingAnchor),
            iconView.trailingAnchor.constraint(equalTo: trailingAnchor),
            iconView.topAnchor.constraint(equalTo: topAnchor),
            iconView.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])

        addTarget(self, action: #selector(handleTouchUpInside), for: .touchUpInside)

        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (self: WeChatVoiceToggleControlView, _) in
            self.applyAppearance()
        }
        applyAppearance()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let radius = min(bounds.width, bounds.height) * 0.5
        if abs(layer.cornerRadius - radius) > 0.25 {
            layer.cornerRadius = radius
        }
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            haptic.prepare()
            applyAppearance()
        }
    }

    func configure(
        isVoiceBarActive: Bool,
        size: CGFloat,
        isDisabled: Bool,
        onToggle: @escaping () -> Void
    ) {
        self.isVoiceBarActive = isVoiceBarActive
        self.controlSize = size
        self.isToggleDisabled = isDisabled
        self.onToggle = onToggle
        self.isEnabled = !isDisabled
        if isDisabled && isHighlighted {
            isHighlighted = false
        }
        applyAppearance()
    }

    @objc private func handleTouchUpInside() {
        guard !isToggleDisabled else { return }
        haptic.impactOccurred()
        haptic.prepare()
        onToggle?()
    }

    private func ensureSymbolImages(pointSize: CGFloat) {
        guard abs(cachedSymbolPointSize - pointSize) > 0.1 || cachedMicImage == nil || cachedKeyboardImage == nil else {
            return
        }
        cachedSymbolPointSize = pointSize
        let config = UIImage.SymbolConfiguration(pointSize: pointSize, weight: .semibold)
        cachedMicImage = UIImage(systemName: "mic", withConfiguration: config)?.withRenderingMode(.alwaysTemplate)
        cachedKeyboardImage = UIImage(systemName: "keyboard", withConfiguration: config)?.withRenderingMode(.alwaysTemplate)
    }

    private func applyHighlightState() {
        UIView.performWithoutAnimation {
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            iconView.alpha = (isHighlighted && !isToggleDisabled) ? 0.55 : 1.0
            CATransaction.commit()
        }
    }

    private func applyAppearance() {
        let isDark = traitCollection.userInterfaceStyle == .dark
        let pointSize = controlSize * 0.44
        ensureSymbolImages(pointSize: pointSize)

        let bg: UIColor = isDark ? .tertiarySystemBackground : .secondarySystemBackground
        let border = UIColor.label.withAlphaComponent(isDark ? 0.12 : 0.08)
        let fg: UIColor = isToggleDisabled ? .tertiaryLabel : .label
        let image = isVoiceBarActive ? cachedKeyboardImage : cachedMicImage

        UIView.performWithoutAnimation {
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            backgroundColor = bg
            layer.borderColor = border.resolvedColor(with: traitCollection).cgColor
            layer.borderWidth = 0.8
            layer.cornerRadius = controlSize * 0.5
            iconView.layer.removeAllAnimations()
            if iconView.image !== image {
                iconView.image = image
            }
            iconView.tintColor = fg
            iconView.alpha = (isHighlighted && !isToggleDisabled) ? 0.55 : 1.0
            CATransaction.commit()
        }

        accessibilityTraits = isToggleDisabled ? [.button, .notEnabled] : .button
        accessibilityLabel = isToggleDisabled
            ? String(localized: "语音通话中")
            : (isVoiceBarActive ? String(localized: "切换为键盘输入") : String(localized: "切换为按住说话"))
    }
}

/// 微信同款「按住 说话」底部大长条（纯 UIKit 原生 touchesBegan 底座，0ms 响应、零手势仲裁延迟；支持上滑取消与松手转文字/直发）
struct WeChatHoldToTalkBar: View {
    let dictationManager: AudioDictationManager
    let autoSendOnRelease: Bool
    var barHeight: CGFloat = 42
    var cornerRadius: CGFloat = 21
    var isVisible: Bool = true
    let onStartDictation: () -> Void
    let onFinishDictation: (_ cancelled: Bool) -> Void

    var body: some View {
        WeChatHoldToTalkBarRepresentable(
            isExternalDictating: dictationManager.isDictating && dictationManager.triggerSource == .inputBox,
            isExternalCancelling: dictationManager.isCancellingHold,
            isFinalizing: dictationManager.isFinalizing,
            autoSendOnRelease: autoSendOnRelease,
            barHeight: barHeight,
            cornerRadius: cornerRadius,
            isVisible: isVisible,
            onStartDictation: {
                dictationManager.isCancellingHold = false
                onStartDictation()
            },
            onCancelStateChanged: { cancelling in
                dictationManager.isCancellingHold = cancelling
            },
            onFinishDictation: { cancelled in
                dictationManager.isCancellingHold = false
                onFinishDictation(cancelled)
            }
        )
        .frame(maxWidth: .infinity)
        .frame(height: barHeight)
        .allowsHitTesting(isVisible)
        .accessibilityHidden(!isVisible)
    }
}

private struct WeChatHoldToTalkBarRepresentable: UIViewRepresentable {
    let isExternalDictating: Bool
    let isExternalCancelling: Bool
    let isFinalizing: Bool
    let autoSendOnRelease: Bool
    let barHeight: CGFloat
    let cornerRadius: CGFloat
    let isVisible: Bool
    let onStartDictation: () -> Void
    let onCancelStateChanged: (Bool) -> Void
    let onFinishDictation: (_ cancelled: Bool) -> Void

    func makeUIView(context: Context) -> WeChatHoldToTalkControlView {
        let view = WeChatHoldToTalkControlView()
        let semantic: UISemanticContentAttribute = context.environment.layoutDirection == .rightToLeft ? .forceRightToLeft : .forceLeftToRight
        view.semanticContentAttribute = semantic
        view.configure(
            cornerRadius: cornerRadius,
            autoSendOnRelease: autoSendOnRelease,
            externalDictating: isExternalDictating,
            externalCancelling: isExternalCancelling,
            isFinalizing: isFinalizing,
            isVisible: isVisible,
            onStartDictation: onStartDictation,
            onCancelStateChanged: onCancelStateChanged,
            onFinishDictation: onFinishDictation
        )
        return view
    }

    func updateUIView(_ uiView: WeChatHoldToTalkControlView, context: Context) {
        let semantic: UISemanticContentAttribute = context.environment.layoutDirection == .rightToLeft ? .forceRightToLeft : .forceLeftToRight
        if uiView.semanticContentAttribute != semantic {
            uiView.semanticContentAttribute = semantic
        }
        uiView.configure(
            cornerRadius: cornerRadius,
            autoSendOnRelease: autoSendOnRelease,
            externalDictating: isExternalDictating,
            externalCancelling: isExternalCancelling,
            isFinalizing: isFinalizing,
            isVisible: isVisible,
            onStartDictation: onStartDictation,
            onCancelStateChanged: onCancelStateChanged,
            onFinishDictation: onFinishDictation
        )
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: WeChatHoldToTalkControlView, context: Context) -> CGSize? {
        CGSize(width: proposal.width ?? UIView.noIntrinsicMetric, height: barHeight)
    }
}

private final class WeChatHoldToTalkControlView: UIView {
    private enum PressState: Equatable {
        case idle
        case recording
        case cancelling
        case finalizing
    }

    private let cancelDragThreshold: CGFloat = -96
    private let contentStack = UIStackView()
    private let iconView = UIImageView()
    private let spinner = UIActivityIndicatorView(style: .medium)
    private let titleLabel = UILabel()

    private let startHaptic = UIImpactFeedbackGenerator(style: .medium)
    private let lightHaptic = UIImpactFeedbackGenerator(style: .light)
    private let cancelHaptic = UINotificationFeedbackGenerator()

    private var pressState: PressState = .idle
    private weak var activeTouch: UITouch?
    private var startGlobalY: CGFloat = 0

    private var autoSendOnRelease = false
    private var externalDictating = false
    private var externalCancelling = false
    private var isFinalizing = false
    private var onStartDictation: (() -> Void)?
    private var onCancelStateChanged: ((Bool) -> Void)?
    private var onFinishDictation: ((Bool) -> Void)?

    private static let iconConfig = UIImage.SymbolConfiguration(pointSize: 14, weight: .semibold)
    private static let micImage = UIImage(systemName: "mic.fill", withConfiguration: iconConfig)
    private static let waveformImage = UIImage(systemName: "waveform", withConfiguration: iconConfig)
    private static let cancelImage = UIImage(systemName: "xmark.circle.fill", withConfiguration: iconConfig)

    override init(frame: CGRect) {
        super.init(frame: frame)
        setupView()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        NotificationCenter.default.removeObserver(self)
    }

    private func setupView() {
        isMultipleTouchEnabled = false
        isExclusiveTouch = true
        isAccessibilityElement = true
        accessibilityTraits = .button
        accessibilityHint = String(localized: "按住说话，松开完成语音转文字，向上滑动取消")

        layer.cornerCurve = .continuous
        clipsToBounds = true

        contentStack.axis = .horizontal
        contentStack.alignment = .center
        contentStack.spacing = 7
        contentStack.isUserInteractionEnabled = false
        contentStack.translatesAutoresizingMaskIntoConstraints = false

        iconView.contentMode = .scaleAspectFit
        iconView.isUserInteractionEnabled = false
        iconView.setContentHuggingPriority(.required, for: .horizontal)

        spinner.hidesWhenStopped = true
        spinner.transform = CGAffineTransform(scaleX: 0.78, y: 0.78)
        spinner.isUserInteractionEnabled = false

        titleLabel.font = .systemFont(ofSize: 15, weight: .semibold)
        titleLabel.numberOfLines = 1
        titleLabel.adjustsFontSizeToFitWidth = true
        titleLabel.minimumScaleFactor = 0.68
        titleLabel.isUserInteractionEnabled = false

        contentStack.addArrangedSubview(spinner)
        contentStack.addArrangedSubview(iconView)
        contentStack.addArrangedSubview(titleLabel)
        addSubview(contentStack)

        NSLayoutConstraint.activate([
            contentStack.centerXAnchor.constraint(equalTo: centerXAnchor),
            contentStack.centerYAnchor.constraint(equalTo: centerYAnchor),
            contentStack.leadingAnchor.constraint(greaterThanOrEqualTo: leadingAnchor, constant: 12),
            contentStack.trailingAnchor.constraint(lessThanOrEqualTo: trailingAnchor, constant: -12)
        ])

        NotificationCenter.default.addObserver(
            self,
            selector: #selector(applicationWillResignActive(_:)),
            name: UIApplication.willResignActiveNotification,
            object: nil
        )
        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (self: WeChatHoldToTalkControlView, _) in
            self.applyAppearance()
        }
        applyAppearance()
    }

    @objc private func applicationWillResignActive(_ notification: Notification) {
        cancelActivePressIfNeeded(deferCallback: false)
    }

    override func willMove(toWindow newWindow: UIWindow?) {
        if newWindow == nil {
            cancelActivePressIfNeeded(deferCallback: true)
        }
        super.willMove(toWindow: newWindow)
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            prepareHaptics()
            applyAppearance()
        } else {
            cancelActivePressIfNeeded(deferCallback: true)
        }
    }

    private func cancelActivePressIfNeeded(deferCallback: Bool) {
        guard activeTouch != nil || pressState != .idle else { return }
        let finish = onFinishDictation
        activeTouch = nil
        pressState = .idle
        applyAppearance()
        guard let finish else { return }
        if deferCallback {
            DispatchQueue.main.async {
                finish(true)
            }
        } else {
            finish(true)
        }
    }

    private func prepareHaptics() {
        startHaptic.prepare()
        lightHaptic.prepare()
        cancelHaptic.prepare()
    }

    func configure(
        cornerRadius: CGFloat,
        autoSendOnRelease: Bool,
        externalDictating: Bool,
        externalCancelling: Bool,
        isFinalizing: Bool,
        isVisible: Bool,
        onStartDictation: @escaping () -> Void,
        onCancelStateChanged: @escaping (Bool) -> Void,
        onFinishDictation: @escaping (Bool) -> Void
    ) {
        self.autoSendOnRelease = autoSendOnRelease
        self.externalDictating = externalDictating
        self.externalCancelling = externalCancelling
        self.isFinalizing = isFinalizing
        self.onStartDictation = onStartDictation
        self.onCancelStateChanged = onCancelStateChanged
        self.onFinishDictation = onFinishDictation
        if !isVisible && (activeTouch != nil || pressState != .idle) {
            cancelActivePressIfNeeded(deferCallback: true)
        }
        UIView.performWithoutAnimation {
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            layer.cornerRadius = cornerRadius
            isHidden = !isVisible
            isUserInteractionEnabled = isVisible
            CATransaction.commit()
        }
        applyAppearance()
    }

    override func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        // Keep active hold-to-talk immune from enclosing pan/tap/swipe gesture hijacking.
        return pressState == .idle && !isFinalizing
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard !isFinalizing, activeTouch == nil, let touch = touches.first else { return }
        activeTouch = touch
        startGlobalY = touch.location(in: nil).y
        pressState = .recording
        // Synchronously paint pressed state and fire haptic inside touchesBegan before any SwiftUI pass.
        applyAppearance()
        startHaptic.impactOccurred()
        startHaptic.prepare()
        onStartDictation?()
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let activeTouch, touches.contains(activeTouch), pressState != .idle else { return }
        let deltaY = activeTouch.location(in: nil).y - startGlobalY
        let nextState: PressState = deltaY < cancelDragThreshold ? .cancelling : .recording
        guard nextState != pressState else { return }
        pressState = nextState
        applyAppearance()
        let cancelling = (nextState == .cancelling)
        if cancelling {
            cancelHaptic.notificationOccurred(.warning)
            cancelHaptic.prepare()
        } else {
            lightHaptic.impactOccurred()
            lightHaptic.prepare()
        }
        onCancelStateChanged?(cancelling)
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let activeTouch, touches.contains(activeTouch) else { return }
        let deltaY = activeTouch.location(in: nil).y - startGlobalY
        let shouldCancel = (pressState == .cancelling) || (deltaY < cancelDragThreshold)
        finishCurrentPress(cancelled: shouldCancel, fireReleaseHaptic: !shouldCancel)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let activeTouch, touches.contains(activeTouch) else { return }
        // System interruptions (mic permission dialog, incoming call, control center, edge swipe)
        // must always cancel instead of committing or auto-sending partial audio/drafts.
        finishCurrentPress(cancelled: true, fireReleaseHaptic: false)
    }

    private func finishCurrentPress(cancelled: Bool, fireReleaseHaptic: Bool) {
        let wasActive = (pressState != .idle) || externalDictating
        activeTouch = nil
        pressState = .idle
        applyAppearance()
        guard wasActive else { return }
        if fireReleaseHaptic {
            startHaptic.impactOccurred()
            startHaptic.prepare()
        }
        onFinishDictation?(cancelled)
    }

    private var effectiveState: PressState {
        if pressState != .idle {
            return pressState
        }
        if externalDictating {
            return externalCancelling ? .cancelling : .recording
        }
        if isFinalizing {
            return .finalizing
        }
        return .idle
    }

    private func applyAppearance() {
        let isDark = traitCollection.userInterfaceStyle == .dark
        let state = effectiveState

        let bg: UIColor
        let border: UIColor
        let fg: UIColor
        let icon: UIImage?
        let title: String
        let showSpinner: Bool

        switch state {
        case .cancelling:
            bg = Self.opaqueTinted(.systemRed, alpha: isDark ? 0.26 : 0.14, traits: traitCollection)
            border = UIColor.systemRed.withAlphaComponent(0.55)
            fg = .systemRed
            icon = Self.cancelImage
            title = String(localized: "松开手指，取消发送")
            showSpinner = false
        case .recording:
            bg = Self.opaqueTinted(.systemIndigo, alpha: isDark ? 0.28 : 0.14, traits: traitCollection)
            border = UIColor.systemIndigo.withAlphaComponent(0.45)
            fg = .systemIndigo
            icon = Self.waveformImage
            title = autoSendOnRelease
                ? String(localized: "松开 发送 · 上滑取消")
                : String(localized: "松开 转文字 · 上滑取消")
            showSpinner = false
        case .finalizing:
            bg = Self.opaqueTinted(.systemIndigo, alpha: isDark ? 0.16 : 0.08, traits: traitCollection)
            border = UIColor.systemIndigo.withAlphaComponent(0.32)
            fg = .systemIndigo
            icon = nil
            title = String(localized: "正在整理语音…")
            showSpinner = true
        case .idle:
            bg = isDark ? .tertiarySystemBackground : .secondarySystemBackground
            border = UIColor.label.withAlphaComponent(isDark ? 0.12 : 0.08)
            fg = .label
            icon = Self.micImage
            title = String(localized: "按住 说话")
            showSpinner = false
        }

        backgroundColor = bg
        layer.borderColor = border.resolvedColor(with: traitCollection).cgColor
        layer.borderWidth = (state == .idle) ? 0.8 : 1.2
        if showSpinner {
            iconView.isHidden = true
            spinner.color = fg
            if !spinner.isAnimating {
                spinner.startAnimating()
            }
        } else {
            if spinner.isAnimating {
                spinner.stopAnimating()
            }
            iconView.isHidden = false
            iconView.image = icon
            iconView.tintColor = fg
        }
        titleLabel.text = title
        titleLabel.textColor = fg
        accessibilityLabel = title
    }

    private static func opaqueTinted(_ tint: UIColor, alpha: CGFloat, traits: UITraitCollection) -> UIColor {
        let base = UIColor.systemBackground.resolvedColor(with: traits)
        let fg = tint.resolvedColor(with: traits)
        var br: CGFloat = 0, bg: CGFloat = 0, bb: CGFloat = 0, ba: CGFloat = 1
        var fr: CGFloat = 0, fgG: CGFloat = 0, fb: CGFloat = 0, fa: CGFloat = 1
        base.getRed(&br, green: &bg, blue: &bb, alpha: &ba)
        fg.getRed(&fr, green: &fgG, blue: &fb, alpha: &fa)
        let inv = 1 - alpha
        return UIColor(red: br * inv + fr * alpha, green: bg * inv + fgG * alpha, blue: bb * inv + fb * alpha, alpha: 1.0)
    }
}

/// 独立观察 dictationManager.isDictating，避免按住说话首帧触发 ChatView.body 整页重绘。
struct DictationActiveBarHost: View {
    let dictationManager: AudioDictationManager
    var horizontalInset: CGFloat = 16
    @State private var settings = AppSettings.shared

    private var isWeChatHoldOverlay: Bool {
        settings.isWeChatHoldToTalkEnabled && settings.wechatVoiceBarActive && dictationManager.triggerSource == .inputBox
    }

    private var shouldShow: Bool {
        if dictationManager.triggerSource == .alwaysMic {
            return false
        }
        if dictationManager.isDictating {
            return true
        }
        if isWeChatHoldOverlay && settings.dictationHoldToTalkAutoSend && dictationManager.isFinalizing {
            return true
        }
        return false
    }

    var body: some View {
        if shouldShow {
            DictationActiveBar(
                dictationManager: dictationManager,
                showLiveTranscript: isWeChatHoldOverlay,
                autoSendOnRelease: settings.dictationHoldToTalkAutoSend,
                horizontalInset: horizontalInset
            )
        }
    }
}

/// Telegram-style always-visible microphone button backed by a native UIKit touch catcher.
/// Keeps touch tracking alive smoothly across the in-composer morph without SwiftUI gesture drops:
/// - Single tap (< 140ms, or <= 260ms without drag/recognized speech): starts or promotes into hands-free locked dictation.
/// - Hold & release in place: commits and auto-sends via `onFinishAutoSend`.
/// - Slide up (>= 56pt): locks hands-free recording (`dictationManager.lockHoldDictation()`).
/// - Slide inward (>= 96pt fixed physical distance on both iPhone and iPad, RTL-mirrored): cancels and restores draft.
struct AlwaysVisibleMicHoldButton: View {
    let dictationManager: AudioDictationManager
    var diameter: CGFloat = 32
    let onStartDictation: () -> Void
    let onFinishAutoSend: () -> Void
    let onCancelDictation: () -> Void
    let onStartLockedDictation: () -> Void

    @Environment(\.layoutDirection) private var layoutDirection

    var body: some View {
        AlwaysVisibleMicTouchRepresentable(
            dictationManager: dictationManager,
            diameter: diameter,
            isRTL: layoutDirection == .rightToLeft,
            onStartDictation: onStartDictation,
            onFinishAutoSend: onFinishAutoSend,
            onCancelDictation: onCancelDictation,
            onStartLockedDictation: onStartLockedDictation
        )
        .frame(width: diameter, height: diameter)
        .accessibilityElement(children: .ignore)
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(String(localized: "按住说话"))
        .accessibilityHint(String(localized: "轻点锁定听写，或按住说话松手即发、上滑锁定、左滑删除"))
        .accessibilityAction {
            onStartLockedDictation()
        }
    }
}

private struct AlwaysVisibleMicTouchRepresentable: UIViewRepresentable {
    let dictationManager: AudioDictationManager
    let diameter: CGFloat
    let isRTL: Bool
    let onStartDictation: () -> Void
    let onFinishAutoSend: () -> Void
    let onCancelDictation: () -> Void
    let onStartLockedDictation: () -> Void

    func makeUIView(context: Context) -> AlwaysVisibleMicTouchView {
        let view = AlwaysVisibleMicTouchView()
        sync(view)
        return view
    }

    func updateUIView(_ uiView: AlwaysVisibleMicTouchView, context: Context) {
        sync(uiView)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: AlwaysVisibleMicTouchView, context: Context) -> CGSize? {
        CGSize(width: diameter, height: diameter)
    }

    private func sync(_ view: AlwaysVisibleMicTouchView) {
        view.dictationManager = dictationManager
        view.controlDiameter = diameter
        view.isRTLLayout = isRTL
        view.onStartDictation = onStartDictation
        view.onFinishAutoSend = onFinishAutoSend
        view.onCancelDictation = onCancelDictation
        view.onStartLockedDictation = onStartLockedDictation
        view.applyAppearance()
    }
}

private final class AlwaysVisibleMicTouchView: UIView {
    private let iconView = UIImageView()
    private let mediumHaptic = UIImpactFeedbackGenerator(style: .medium)
    private let lightHaptic = UIImpactFeedbackGenerator(style: .light)
    private let warnHaptic = UINotificationFeedbackGenerator()

    weak var dictationManager: AudioDictationManager?
    var controlDiameter: CGFloat = 32
    var isRTLLayout: Bool = false
    var onStartDictation: (() -> Void)?
    var onFinishAutoSend: (() -> Void)?
    var onCancelDictation: (() -> Void)?
    var onStartLockedDictation: (() -> Void)?

    private weak var activeTouch: UITouch?
    private var startGlobalPoint: CGPoint = .zero
    private var pressStartUptime: TimeInterval = 0
    private var hasTriggeredHold = false
    private var didLockInPress = false
    private var cancelledBeforeTrigger = false
    private var dragAxis: AlwaysMicDragAxis = .none
    private var holdWorkItem: DispatchWorkItem?
    private var cachedSymbolSize: CGFloat = 0

    override init(frame: CGRect) {
        super.init(frame: frame)
        setupView()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    deinit {
        NotificationCenter.default.removeObserver(self)
    }

    private func setupView() {
        isMultipleTouchEnabled = false
        isExclusiveTouch = true
        isUserInteractionEnabled = true
        clipsToBounds = true
        layer.cornerCurve = .circular

        iconView.contentMode = .center
        iconView.isUserInteractionEnabled = false
        iconView.translatesAutoresizingMaskIntoConstraints = false
        addSubview(iconView)
        NSLayoutConstraint.activate([
            iconView.leadingAnchor.constraint(equalTo: leadingAnchor),
            iconView.trailingAnchor.constraint(equalTo: trailingAnchor),
            iconView.topAnchor.constraint(equalTo: topAnchor),
            iconView.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])

        NotificationCenter.default.addObserver(
            self,
            selector: #selector(applicationWillResignActive(_:)),
            name: UIApplication.willResignActiveNotification,
            object: nil
        )
        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (self: AlwaysVisibleMicTouchView, _) in
            self.applyAppearance()
        }
        applyAppearance()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let radius = min(bounds.width, bounds.height) * 0.5
        if abs(layer.cornerRadius - radius) > 0.25 {
            layer.cornerRadius = radius
        }
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            mediumHaptic.prepare()
            lightHaptic.prepare()
            warnHaptic.prepare()
            applyAppearance()
        } else {
            cancelUncommittedHoldIfNeeded(deferCallback: true)
        }
    }

    override func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        activeTouch == nil
    }

    @objc private func applicationWillResignActive(_ notification: Notification) {
        cancelUncommittedHoldIfNeeded(deferCallback: false)
    }

    func applyAppearance() {
        let isDark = traitCollection.userInterfaceStyle == .dark
        let pressed = activeTouch != nil
        let pointSize = max(13, round(controlDiameter * 0.48))
        if abs(cachedSymbolSize - pointSize) > 0.1 || iconView.image == nil {
            cachedSymbolSize = pointSize
            let cfg = UIImage.SymbolConfiguration(pointSize: pointSize, weight: .semibold)
            iconView.image = UIImage(systemName: "mic", withConfiguration: cfg)?.withRenderingMode(.alwaysTemplate)
        }
        let indigoLight = UIColor(red: 165/255.0, green: 166/255.0, blue: 246/255.0, alpha: 1.0)
        let fg: UIColor = isDark ? indigoLight : .systemIndigo
        let bgAlpha: CGFloat = isDark ? (pressed ? 0.36 : 0.24) : (pressed ? 0.22 : 0.12)
        UIView.performWithoutAnimation {
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            backgroundColor = UIColor.systemIndigo.withAlphaComponent(bgAlpha)
            layer.cornerRadius = controlDiameter * 0.5
            iconView.tintColor = fg
            CATransaction.commit()
        }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard activeTouch == nil, let touch = touches.first else { return }
        if let manager = dictationManager, manager.isHoldLocked || manager.isAutoSendingHoldResult {
            return
        }
        activeTouch = touch
        startGlobalPoint = touch.location(in: nil)
        pressStartUptime = ProcessInfo.processInfo.systemUptime
        hasTriggeredHold = false
        didLockInPress = false
        cancelledBeforeTrigger = false
        dragAxis = .none
        holdWorkItem?.cancel()
        applyAppearance()

        mediumHaptic.prepare()
        lightHaptic.prepare()
        warnHaptic.prepare()

        let work = DispatchWorkItem { [weak self] in
            guard let self, self.activeTouch != nil, !self.cancelledBeforeTrigger else { return }
            self.hasTriggeredHold = true
            self.mediumHaptic.impactOccurred()
            self.mediumHaptic.prepare()
            self.onStartDictation?()
        }
        holdWorkItem = work
        DispatchQueue.main.asyncAfter(
            deadline: .now() + VoiceDictationGesturePolicy.shortTapGuardSeconds,
            execute: work
        )
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        let current = touch.location(in: nil)
        let dx = Double(current.x - startGlobalPoint.x)
        let dy = Double(current.y - startGlobalPoint.y)

        if !hasTriggeredHold {
            // If user starts sliding intentionally before 140ms, start recording immediately so fast slide-to-lock never feels sluggish.
            let inward = isRTLLayout ? dx : -dx
            let upward = -dy
            if max(inward, upward) >= VoiceDictationGesturePolicy.axisCommitThreshold {
                holdWorkItem?.cancel()
                holdWorkItem = nil
                hasTriggeredHold = true
                mediumHaptic.impactOccurred()
                onStartDictation?()
            } else if hypot(dx, dy) > 22 {
                cancelledBeforeTrigger = true
                holdWorkItem?.cancel()
                holdWorkItem = nil
                return
            } else {
                return
            }
        }

        guard !didLockInPress, let manager = dictationManager, manager.isDictating, manager.triggerSource == .alwaysMic else {
            return
        }

        let eval = VoiceDictationGesturePolicy.evaluateDrag(
            dx: dx,
            dy: dy,
            currentAxis: dragAxis,
            isCurrentlyDeleting: manager.isCancellingHold,
            isRTL: isRTLLayout
        )
        dragAxis = eval.axis
        manager.holdDragOffsetX = CGFloat(eval.dragOffsetX)
        manager.holdDragOffsetY = CGFloat(eval.dragOffsetY)

        if eval.shouldLock {
            didLockInPress = true
            mediumHaptic.impactOccurred()
            manager.lockHoldDictation()
            return
        }

        if manager.isCancellingHold != eval.shouldDelete {
            if eval.shouldDelete {
                warnHaptic.notificationOccurred(.warning)
                warnHaptic.prepare()
            } else {
                lightHaptic.impactOccurred()
                lightHaptic.prepare()
            }
            manager.isCancellingHold = eval.shouldDelete
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        finishPress(touch: touch, cancelledBySystem: false)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        guard let touch = activeTouch, touches.contains(touch) else { return }
        finishPress(touch: touch, cancelledBySystem: true)
    }

    private func cancelUncommittedHoldIfNeeded(deferCallback: Bool = false) {
        holdWorkItem?.cancel()
        holdWorkItem = nil
        guard activeTouch != nil else { return }
        let wasLocked = didLockInPress || (dictationManager?.isHoldLocked == true)
        let wasHolding = hasTriggeredHold
        let cancelCallback = onCancelDictation
        resetTouchState()
        if wasHolding && !wasLocked {
            if deferCallback {
                DispatchQueue.main.async {
                    cancelCallback?()
                }
            } else {
                cancelCallback?()
            }
        }
    }

    private func resetTouchState() {
        activeTouch = nil
        pressStartUptime = 0
        hasTriggeredHold = false
        didLockInPress = false
        cancelledBeforeTrigger = false
        dragAxis = .none
        applyAppearance()
    }

    private func finishPress(touch: UITouch, cancelledBySystem: Bool) {
        holdWorkItem?.cancel()
        holdWorkItem = nil

        let wasLocked = didLockInPress || (dictationManager?.isHoldLocked == true)
        let wasHolding = hasTriggeredHold
        let wasMovedBeforeTrigger = cancelledBeforeTrigger
        let holdDuration = pressStartUptime > 0
            ? max(0, ProcessInfo.processInfo.systemUptime - pressStartUptime)
            : 0
        let current = touch.location(in: nil)
        let dx = Double(current.x - startGlobalPoint.x)
        let dy = Double(current.y - startGlobalPoint.y)
        let travelDistance = hypot(dx, dy)
        let finalEval = VoiceDictationGesturePolicy.evaluateDrag(
            dx: dx,
            dy: dy,
            currentAxis: dragAxis,
            isCurrentlyDeleting: dictationManager?.isCancellingHold == true,
            isRTL: isRTLLayout
        )
        let isDeleting = (dictationManager?.isCancellingHold == true) || finalEval.shouldDelete
        let didRecognizeSpeech = dictationManager?.didReceiveTranscriptInSession == true

        let action = VoiceDictationGesturePolicy.resolveReleaseAction(
            wasLocked: wasLocked,
            wasHolding: wasHolding,
            wasMovedBeforeTrigger: wasMovedBeforeTrigger,
            cancelledBySystem: cancelledBySystem,
            isDeleting: isDeleting,
            dragAxis: finalEval.axis,
            holdDuration: holdDuration,
            travelDistance: travelDistance,
            didRecognizeSpeech: didRecognizeSpeech
        )

        resetTouchState()

        switch action {
        case .keepLocked, .ignore:
            return
        case .startLocked:
            mediumHaptic.impactOccurred()
            onStartLockedDictation?()
        case .promoteToLocked:
            if let manager = dictationManager, manager.isDictating {
                mediumHaptic.impactOccurred()
                manager.lockHoldDictation()
            }
        case .cancel:
            dictationManager?.holdDragOffsetX = 0
            dictationManager?.holdDragOffsetY = 0
            if !cancelledBySystem {
                lightHaptic.impactOccurred()
            }
            onCancelDictation?()
        case .autoSend:
            dictationManager?.holdDragOffsetX = 0
            dictationManager?.holdDragOffsetY = 0
            mediumHaptic.impactOccurred()
            onFinishAutoSend?()
        }
    }
}

/// Unified in-composer dictation card for Telegram-style always-visible mic mode (Holding / Deleting / Finalizing / Locked)
/// and Shortcuts `action=dictate` locked sessions.
/// On wide iPad layouts (`isWidePad == true`), anchors the slide-to-delete cue right beside the right-hand thumb (~120pt)
/// to match the fixed 96pt physical cancellation distance without any cross-screen drag feel.
struct AlwaysVisibleMicGestureCard: View {
    let dictationManager: AudioDictationManager
    let isWidePad: Bool
    let onDelete: () -> Void
    let onStopToEdit: () -> Void
    let onSend: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.layoutDirection) private var layoutDirection
    @State private var transcriptContentHeight: CGFloat = 0

    private var maxTranscriptHeight: CGFloat {
        isWidePad ? 156 : 128
    }

    private var isDeleting: Bool {
        !dictationManager.isHoldLocked && dictationManager.isCancellingHold
    }

    private var isLocked: Bool {
        dictationManager.isHoldLocked && !dictationManager.isAutoSendingHoldResult
    }

    private var isFinalizingSend: Bool {
        dictationManager.isAutoSendingHoldResult || (!dictationManager.isDictating && dictationManager.isFinalizing)
    }

    private var isHoldingActive: Bool {
        !isLocked && !isFinalizingSend && !isDeleting
    }

    private var cardBackground: Color {
        if isDeleting {
            return colorScheme == .dark
                ? Color(red: 0.15, green: 0.10, blue: 0.11)
                : Color(red: 1.0, green: 0.985, blue: 0.985)
        }
        return colorScheme == .dark
            ? Color(red: 0.115, green: 0.12, blue: 0.145)
            : Color(uiColor: .systemBackground)
    }

    private var cardBorderColor: Color {
        if isDeleting {
            return Color.red.opacity(colorScheme == .dark ? 0.80 : 0.72)
        }
        return Color.indigo.opacity(colorScheme == .dark ? 0.65 : 0.55)
    }

    private var accentIndigo: Color {
        colorScheme == .dark
            ? Color(red: 152/255.0, green: 154/255.0, blue: 248/255.0)
            : Color.indigo
    }

    private var displayedLevels: [CGFloat] {
        let raw = dictationManager.soundLevels
        guard !raw.isEmpty else { return Array(repeating: 0.12, count: isWidePad ? 24 : 16) }
        if !isWidePad {
            return raw
        }
        // Expand 16 samples smoothly to 24 balanced bars for wide iPad layout.
        var expanded: [CGFloat] = []
        expanded.reserveCapacity(24)
        for i in 0..<24 {
            let pos = Double(i) * Double(raw.count - 1) / 23.0
            let lo = Int(floor(pos))
            let hi = min(raw.count - 1, lo + 1)
            let frac = CGFloat(pos - Double(lo))
            expanded.append(raw[lo] * (1 - frac) + raw[hi] * frac)
        }
        return expanded
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 22, style: .continuous)
        VStack(alignment: .leading, spacing: 12) {
            transcriptPreviewRow
            controlRow
        }
        .padding(.horizontal, 14)
        .padding(.top, 13)
        .padding(.bottom, 12)
        .background(cardBackground, in: shape)
        .overlay(
            shape.strokeBorder(cardBorderColor, lineWidth: 1.35)
        )
        .shadow(
            color: (isDeleting ? Color.red : Color.indigo)
                .opacity(colorScheme == .dark ? 0.22 : 0.12),
            radius: 14,
            x: 0,
            y: 4
        )
        .overlay(alignment: .topTrailing) {
            if isHoldingActive {
                slideUpLockCue
                    .offset(x: -14, y: -54 + dictationManager.holdDragOffsetY * 0.25)
                    .transition(.opacity.combined(with: .scale(scale: 0.88, anchor: .bottom)))
            }
        }
        .animation(.easeOut(duration: 0.14), value: isDeleting)
        .animation(.easeOut(duration: 0.16), value: isLocked)
        .animation(.easeOut(duration: 0.14), value: isFinalizingSend)
    }

    @ViewBuilder
    private var transcriptPreviewRow: some View {
        let base = dictationManager.sessionInitialText
        let committed = dictationManager.liveCommittedText
        let interim = dictationManager.liveInterimText
        let hasLiveSpeech = !committed.isEmpty || !interim.isEmpty
        let hasExistingDraft = !base.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let maxHeight = maxTranscriptHeight
        let isOverflowing = transcriptContentHeight > maxHeight + 1
        let scrollKey = "\(base.count)|\(committed)|\(interim)|\(isDeleting)|\(isLocked)"

        Group {
            if isOverflowing {
                ScrollViewReader { proxy in
                    ScrollView(.vertical, showsIndicators: isLocked) {
                        VStack(alignment: .leading, spacing: 0) {
                            measuredTranscriptPreview(
                                base: base,
                                committed: committed,
                                interim: interim,
                                hasLiveSpeech: hasLiveSpeech,
                                hasExistingDraft: hasExistingDraft
                            )
                            Color.clear
                                .frame(height: 1)
                                .id("always-mic-transcript-bottom")
                        }
                    }
                    .defaultScrollAnchor(.bottom)
                    .frame(height: maxHeight)
                    .onAppear {
                        proxy.scrollTo("always-mic-transcript-bottom", anchor: .bottom)
                    }
                    .onChange(of: scrollKey) { _, _ in
                        proxy.scrollTo("always-mic-transcript-bottom", anchor: .bottom)
                    }
                    .onChange(of: transcriptContentHeight) { _, _ in
                        proxy.scrollTo("always-mic-transcript-bottom", anchor: .bottom)
                    }
                }
            } else {
                measuredTranscriptPreview(
                    base: base,
                    committed: committed,
                    interim: interim,
                    hasLiveSpeech: hasLiveSpeech,
                    hasExistingDraft: hasExistingDraft
                )
            }
        }
        .padding(.trailing, isHoldingActive ? 48 : 0)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func measuredTranscriptPreview(
        base: String,
        committed: String,
        interim: String,
        hasLiveSpeech: Bool,
        hasExistingDraft: Bool
    ) -> some View {
        transcriptPreviewContent(
            base: base,
            committed: committed,
            interim: interim,
            hasLiveSpeech: hasLiveSpeech,
            hasExistingDraft: hasExistingDraft
        )
        .font(.system(size: 15.5, weight: .regular))
        .lineSpacing(3)
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
        .fixedSize(horizontal: false, vertical: true)
        .onGeometryChange(for: CGFloat.self) { proxy in
            ceil(proxy.size.height)
        } action: { newHeight in
            if newHeight > 0, abs(transcriptContentHeight - newHeight) > 0.5 {
                transcriptContentHeight = newHeight
            }
        }
    }

    @ViewBuilder
    private func transcriptPreviewContent(
        base: String,
        committed: String,
        interim: String,
        hasLiveSpeech: Bool,
        hasExistingDraft: Bool
    ) -> some View {
        if hasLiveSpeech {
            if isDeleting {
                let trimmedBase = base.trimmingCharacters(in: .whitespacesAndNewlines)
                let matchedPrefix: String? = hasExistingDraft
                    ? (committed.hasPrefix(base) ? base : (committed.hasPrefix(trimmedBase) ? trimmedBase : nil))
                    : nil
                if let prefix = matchedPrefix {
                    let addedCommitted = String(committed.dropFirst(prefix.count))
                    (Text(prefix).foregroundColor(.primary.opacity(0.76))
                        + Text(addedCommitted).foregroundColor(.red.opacity(0.42))
                        + Text(interim).foregroundColor(.red.opacity(0.36)))
                } else {
                    (Text(committed).foregroundColor(.primary.opacity(0.38))
                        + Text(interim).foregroundColor(.secondary.opacity(0.38)))
                }
            } else {
                (Text(committed).foregroundColor(.primary)
                    + Text(interim).foregroundColor(.secondary.opacity(0.82)))
            }
        } else if hasExistingDraft {
            VStack(alignment: .leading, spacing: 4) {
                Text(base)
                    .foregroundColor(isDeleting ? .primary.opacity(0.76) : .primary)
                Text(listeningStatusText)
                    .font(.system(size: 13, weight: .regular))
                    .foregroundColor(isDeleting ? Color.red.opacity(0.75) : Color.secondary.opacity(0.78))
            }
        } else {
            Text(listeningStatusText)
                .foregroundColor(isDeleting ? Color.red.opacity(0.70) : Color.secondary)
        }
    }

    private var listeningStatusText: String {
        if isDeleting {
            return String(localized: "松开手指即可丢弃本次录音")
        }
        return isLocked
            ? String(localized: "已锁定录音，正在聆听...")
            : String(localized: "正在聆听，请说话...")
    }

    private var slideUpLockCue: some View {
        let pullProgress = min(1.0, max(0.0, Double(-dictationManager.holdDragOffsetY) / VoiceDictationGesturePolicy.lockTriggerDistance))
        return VStack(spacing: 6) {
            Image(systemName: pullProgress >= 0.75 ? "lock.fill" : "lock")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(accentIndigo)
            Image(systemName: "chevron.up")
                .font(.system(size: 11, weight: .bold))
                .foregroundStyle(accentIndigo.opacity(0.85))
        }
        .frame(width: 40, height: 64)
        .scaleEffect(1.0 + CGFloat(pullProgress) * 0.08)
        .background(
            Capsule()
                .fill(colorScheme == .dark ? Color(red: 0.17, green: 0.18, blue: 0.22) : Color(uiColor: .systemBackground))
                .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.45 : 0.14), radius: 10, x: 0, y: 3)
        )
        .overlay(
            Capsule()
                .strokeBorder(Color.indigo.opacity(colorScheme == .dark ? 0.40 : 0.22), lineWidth: 0.9)
        )
        .allowsHitTesting(false)
    }

    @ViewBuilder
    private var controlRow: some View {
        if isFinalizingSend {
            HStack(spacing: 10) {
                ProgressView()
                    .controlSize(.small)
                    .tint(.indigo)
                Text(String(localized: "正在定稿发送…"))
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundStyle(.secondary)
                Spacer(minLength: 0)
            }
            .frame(height: 40)
        } else if isLocked {
            HStack(spacing: 10) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onDelete()
                } label: {
                    ZStack {
                        Circle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.06))
                            .frame(width: 36, height: 36)
                        Image(systemName: "trash")
                            .font(.system(size: 15, weight: .medium))
                            .foregroundStyle(.secondary)
                    }
                    .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "删除本次语音"))

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onStopToEdit()
                } label: {
                    ZStack {
                        Circle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.12 : 0.08))
                            .frame(width: 36, height: 36)
                        RoundedRectangle(cornerRadius: 3.5, style: .continuous)
                            .fill(Color.primary.opacity(0.85))
                            .frame(width: 12, height: 12)
                    }
                    .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "停止录音并编辑文字"))

                Image(systemName: "lock.fill")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(accentIndigo)
                    .padding(.leading, 2)

                Spacer(minLength: 4)

                liveWaveformBars(levels: displayedLevels, color: accentIndigo)

                Spacer(minLength: 4)

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    onSend()
                } label: {
                    ZStack {
                        Circle()
                            .fill(Color.indigo)
                            .frame(width: 40, height: 40)
                        Image(systemName: "arrow.up")
                            .font(.system(size: 16.5, weight: .bold))
                            .foregroundStyle(.white)
                    }
                    .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "发送"))
            }
        } else if isDeleting {
            // Deleting state: on wide iPad, keep the red trash target & label anchored on the right side near the thumb
            // so the gesture feels crisp and local (96pt fixed distance) rather than stretching across 700pt.
            HStack(spacing: 12) {
                if isWidePad {
                    Spacer(minLength: 16)
                }

                ZStack {
                    Circle()
                        .fill(Color.red.opacity(colorScheme == .dark ? 0.24 : 0.12))
                        .frame(width: 40, height: 40)
                        .overlay(
                            Circle()
                                .strokeBorder(Color.red, lineWidth: 1.5)
                        )
                    Image(systemName: "trash")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(.red)
                }

                deletingWaveformBars(count: isWidePad ? 14 : 11)

                if !isWidePad {
                    Spacer(minLength: 4)
                }

                Circle()
                    .strokeBorder(
                        Color.red.opacity(0.75),
                        style: StrokeStyle(lineWidth: 1.4, dash: [4, 3])
                    )
                    .frame(width: 38, height: 38)

                Text(String(localized: "松手删除"))
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(.red)
                    .lineLimit(1)
            }
            .frame(height: 40)
        } else {
            // Holding state (release in place to send, slide up 56pt to lock, slide inward 96pt to delete).
            let dragX = dictationManager.holdDragOffsetX
            let visualThumbShift = dragX * 0.45
            let slideHintChevron = layoutDirection == .rightToLeft ? "chevron.right" : "chevron.left"

            if isWidePad {
                // iPad Telegram-style near-thumb layout: waveform & release hint on left;
                // compact slide-to-cancel cue anchored right beside the right-hand thumb (~110pt away).
                HStack(spacing: 12) {
                    liveWaveformBars(levels: displayedLevels, color: accentIndigo)

                    Text(String(localized: "松开立即发送"))
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)

                    Spacer(minLength: 12)

                    HStack(spacing: 6) {
                        Image(systemName: "trash")
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundStyle(.secondary)
                        Image(systemName: slideHintChevron)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.secondary.opacity(0.75))
                        Text(String(localized: "左滑删除"))
                            .font(.system(size: 13, weight: .medium))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                    .padding(.horizontal, 11)
                    .padding(.vertical, 6)
                    .background(
                        Capsule()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.05))
                    )
                    .offset(x: dragX * 0.18)

                    ZStack {
                        Circle()
                            .fill(Color.indigo)
                            .frame(width: 40, height: 40)
                            .shadow(color: Color.indigo.opacity(0.35), radius: 6, x: 0, y: 2)
                        Image(systemName: "arrow.up")
                            .font(.system(size: 16.5, weight: .bold))
                            .foregroundStyle(.white)
                    }
                    .offset(x: visualThumbShift)
                }
                .frame(height: 40)
            } else {
                // iPhone compact layout: trash + slide-left cue on left, waveform in center, send circle on right.
                HStack(spacing: 10) {
                    ZStack {
                        Circle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.06))
                            .frame(width: 34, height: 34)
                        Image(systemName: "trash")
                            .font(.system(size: 14.5, weight: .medium))
                            .foregroundStyle(.secondary)
                    }

                    HStack(spacing: 4) {
                        if abs(dragX) > 12 {
                            Image(systemName: slideHintChevron)
                                .font(.system(size: 10.5, weight: .semibold))
                                .foregroundStyle(.secondary.opacity(0.75))
                        }
                        Text(abs(dragX) > 12 ? String(localized: "左滑删除") : String(localized: "松开立即发送"))
                            .font(.system(size: 13, weight: .medium))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                    }
                    .offset(x: dragX * 0.15)

                    Spacer(minLength: 4)

                    liveWaveformBars(levels: displayedLevels, color: accentIndigo)

                    ZStack {
                        Circle()
                            .fill(Color.indigo)
                            .frame(width: 40, height: 40)
                            .shadow(color: Color.indigo.opacity(0.35), radius: 6, x: 0, y: 2)
                        Image(systemName: "arrow.up")
                            .font(.system(size: 16.5, weight: .bold))
                            .foregroundStyle(.white)
                    }
                    .offset(x: visualThumbShift)
                }
                .frame(height: 40)
            }
        }
    }

    private func liveWaveformBars(levels: [CGFloat], color: Color) -> some View {
        let minHeight: CGFloat = 4.0
        let maxHeight: CGFloat = 22.0
        return HStack(spacing: 2.8) {
            ForEach(0..<levels.count, id: \.self) { index in
                let level = min(1.0, max(0.0, levels[index]))
                let barHeight = minHeight + level * (maxHeight - minHeight)
                RoundedRectangle(cornerRadius: 1.5, style: .continuous)
                    .fill(color)
                    .frame(width: 2.8, height: barHeight)
                    .animation(.easeOut(duration: 0.065), value: level)
            }
        }
        .frame(height: maxHeight)
    }

    private func deletingWaveformBars(count: Int) -> some View {
        let raw = dictationManager.soundLevels
        let minHeight: CGFloat = 4.5
        let maxHeight: CGFloat = 20.0
        return HStack(spacing: 2.8) {
            ForEach(0..<count, id: \.self) { idx in
                let sample = idx < raw.count ? min(1.0, max(0.15, raw[idx])) : 0.25
                let progress = Double(idx) / Double(max(1, count - 1))
                let opacity = max(0.22, 0.92 - progress * 0.68)
                let height = minHeight + sample * (maxHeight - minHeight) * CGFloat(1.0 - progress * 0.35)
                RoundedRectangle(cornerRadius: 1.5, style: .continuous)
                    .fill(Color.red.opacity(opacity))
                    .frame(width: 2.8, height: height)
            }
        }
        .frame(height: maxHeight)
    }
}

private struct LiveTranscriptHeightPreferenceKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

struct DictationActiveBar: View {
    let dictationManager: AudioDictationManager
    var showLiveTranscript: Bool = false
    var autoSendOnRelease: Bool = false
    var horizontalInset: CGFloat = 16
    @State private var transcriptContentHeight: CGFloat = 0

    private static let maxTranscriptHeight: CGFloat = 112

    private var shouldShowTranscriptCard: Bool {
        showLiveTranscript && dictationManager.hasLivePreviewText
    }

    var body: some View {
        let isCancelling = dictationManager.isCancellingHold
        let isFinalizingOnly = !dictationManager.isDictating && dictationManager.isFinalizing

        Group {
            if shouldShowTranscriptCard {
                liveTranscriptCard(isCancelling: isCancelling, isFinalizingOnly: isFinalizingOnly)
            } else {
                compactStatusBar(isCancelling: isCancelling, isFinalizingOnly: isFinalizingOnly)
            }
        }
        .padding(.horizontal, horizontalInset)
        .animation(.easeOut(duration: 0.14), value: isCancelling)
        .animation(.easeOut(duration: 0.16), value: shouldShowTranscriptCard)
        .onChange(of: shouldShowTranscriptCard) { _, shown in
            if !shown {
                transcriptContentHeight = 0
            }
        }
    }

    private func liveTranscriptCard(isCancelling: Bool, isFinalizingOnly: Bool) -> some View {
        let committed = dictationManager.liveCommittedText
        let interim = dictationManager.liveInterimText
        let scrollKey = committed + "|" + interim
        let maxHeight = Self.maxTranscriptHeight
        let isOverflowing = transcriptContentHeight > maxHeight

        return VStack(alignment: .leading, spacing: 8) {
            Group {
                if isOverflowing {
                    ScrollViewReader { proxy in
                        ScrollView(.vertical, showsIndicators: false) {
                            VStack(alignment: .leading, spacing: 0) {
                                measuredTranscriptText(
                                    committed: committed,
                                    interim: interim,
                                    isCancelling: isCancelling
                                )
                                Color.clear
                                    .frame(height: 1)
                                    .id("live-transcript-bottom")
                            }
                        }
                        .defaultScrollAnchor(.bottom)
                        .frame(height: maxHeight)
                        .onChange(of: scrollKey) { _, _ in
                            proxy.scrollTo("live-transcript-bottom", anchor: .bottom)
                        }
                    }
                } else {
                    measuredTranscriptText(
                        committed: committed,
                        interim: interim,
                        isCancelling: isCancelling
                    )
                }
            }
            .onPreferenceChange(LiveTranscriptHeightPreferenceKey.self) { height in
                let normalized = ceil(height)
                if abs(transcriptContentHeight - normalized) > 0.5 {
                    transcriptContentHeight = normalized
                }
            }

            Divider()
                .opacity(0.45)

            statusFooterRow(isCancelling: isCancelling, isFinalizingOnly: isFinalizingOnly)
                .frame(height: 18)
        }
        .padding(.horizontal, 13)
        .padding(.vertical, 10)
        .background(
            isCancelling
                ? Color.red.opacity(0.11)
                : Color(uiColor: .secondarySystemBackground)
        )
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(
                    isCancelling ? Color.red.opacity(0.38) : Color.indigo.opacity(0.24),
                    lineWidth: 0.75
                )
        )
        .accessibilityElement(children: .combine)
        .accessibilityLabel(committed + interim)
    }

    private func measuredTranscriptText(committed: String, interim: String, isCancelling: Bool) -> some View {
        liveTranscriptText(committed: committed, interim: interim, isCancelling: isCancelling)
            .fixedSize(horizontal: false, vertical: true)
            .background(
                GeometryReader { geo in
                    Color.clear
                        .preference(key: LiveTranscriptHeightPreferenceKey.self, value: geo.size.height)
                }
            )
    }

    private func liveTranscriptText(committed: String, interim: String, isCancelling: Bool) -> some View {
        let primaryColor: Color = isCancelling ? .primary.opacity(0.45) : .primary
        let interimColor: Color = isCancelling
            ? .primary.opacity(0.40)
            : (committed.isEmpty ? .primary.opacity(0.84) : .primary.opacity(0.66))
        return (
            Text(committed).foregroundColor(primaryColor)
                + Text(interim).foregroundColor(interimColor)
        )
        .font(.system(size: 15, weight: .regular))
        .lineSpacing(3)
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func compactStatusBar(isCancelling: Bool, isFinalizingOnly: Bool) -> some View {
        statusFooterRow(isCancelling: isCancelling, isFinalizingOnly: isFinalizingOnly)
            .frame(height: 20)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(isCancelling ? Color.red.opacity(0.14) : Color.indigo.opacity(0.09))
            .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 11, style: .continuous)
                    .stroke(
                        isCancelling ? Color.red.opacity(0.30) : Color.indigo.opacity(0.20),
                        lineWidth: 0.75
                    )
            )
            .accessibilityElement(children: .combine)
            .accessibilityLabel(
                isCancelling
                    ? String(localized: "松手取消本次语音")
                    : (isFinalizingOnly
                        ? String(localized: "正在定稿发送…")
                        : (dictationManager.isHoldToTalkActive
                            ? holdPromptText
                            : String(localized: "语音输入")))
            )
    }

    private var holdPromptText: String {
        if showLiveTranscript && autoSendOnRelease {
            return String(localized: "松手发送 · 上滑取消")
        }
        return String(localized: "正在转文字，松手完成 · 上滑取消")
    }

    @ViewBuilder
    private func statusFooterRow(isCancelling: Bool, isFinalizingOnly: Bool) -> some View {
        let isHold = dictationManager.isHoldToTalkActive
        let levels = dictationManager.soundLevels

        HStack(spacing: 10) {
            if isCancelling {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundColor(.red)
                Text(String(localized: "松手取消本次语音"))
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.red)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                Spacer(minLength: 0)
            } else if isFinalizingOnly {
                ProgressView()
                    .controlSize(.mini)
                    .tint(.indigo)
                Text(String(localized: "正在定稿发送…"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                Spacer(minLength: 0)
            } else if isHold {
                waveformBars(levels: Array(levels.suffix(10)), barWidth: 2.5, spacing: 2, maxHeight: 16)
                Text(holdPromptText)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(shouldShowTranscriptCard ? .secondary : .primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.78)
                Spacer(minLength: 0)
            } else {
                Text(String(localized: "语音输入"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                waveformBars(levels: levels, barWidth: 3, spacing: 2.5, maxHeight: 19)
                    .frame(maxWidth: .infinity)
            }
        }
    }

    private func waveformBars(
        levels: [CGFloat],
        barWidth: CGFloat,
        spacing: CGFloat,
        maxHeight: CGFloat
    ) -> some View {
        let minHeight: CGFloat = 3.5
        return HStack(spacing: spacing) {
            ForEach(0..<levels.count, id: \.self) { index in
                let level = min(1.0, max(0.0, levels[index]))
                let barHeight = minHeight + level * (maxHeight - minHeight)
                RoundedRectangle(cornerRadius: barWidth / 2, style: .continuous)
                    .fill(Color.indigo)
                    .frame(width: barWidth, height: barHeight)
                    .animation(.easeOut(duration: 0.065), value: level)
            }
        }
        .frame(height: maxHeight)
    }
}

/// 在 ScrollView(.horizontal) 传入 unspecified 宽度时，将建议气泡最大宽度封顶为 maxWidth：
/// 短内容按实际宽度贴合，超长内容先占满首行 maxWidth，再原地向下折成多行完整展示。
struct ConstrainedMaxWidthLayout: Layout {
    let maxWidth: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else { return .zero }
        let safeMax = max(120, maxWidth)
        let limit = proposal.width.map { min($0, safeMax) } ?? safeMax
        let ideal = child.sizeThatFits(.unspecified)
        if ideal.width <= limit {
            return ideal
        }
        return child.sizeThatFits(ProposedViewSize(width: limit, height: nil))
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: bounds.origin,
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: bounds.height)
        )
    }
}

/// 独立子 View 隔离 viewModel.inputText 观察，避免打字时触发 ChatView.body 整页重绘
struct ChatSuggestedReplyChipsHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isInputFocused: Bool
    let maxChipWidth: CGFloat
    let onSendSuggestion: (String) -> Void

    private var visibleSuggestions: [String] {
        guard !viewModel.suggestedResponses.isEmpty,
              viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              viewModel.selectedFiles.isEmpty,
              viewModel.selectedImageData.isEmpty,
              viewModel.selectedSlashCommands.isEmpty,
              viewModel.selectedContextItems.isEmpty,
              !viewModel.isActivelyRunning,
              viewModel.pendingInteraction == nil,
              !viewModel.canProceed,
              !viewModel.isLatestMessageError,
              !viewModel.showMentionPicker else {
            return []
        }
        return viewModel.suggestedResponses.filter { text in
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                && text != viewModel.dismissedPredictedSuggestion
        }
    }

    var body: some View {
        let tapToSend = AppSettings.shared.suggestedReplyTapToSend && AIAssistManager.shared.prefs.nextPromptEnabled
        ForEach(visibleSuggestions, id: \.self) { text in
            ConstrainedMaxWidthLayout(maxWidth: maxChipWidth) {
                SuggestedReplyChipView(
                    text: text,
                    isPredicted: viewModel.isPredictedSuggestion,
                    tapToSend: tapToSend,
                    onTapFill: {
                        viewModel.dismissedPredictedSuggestion = text
                        viewModel.inputText = text
                        isInputFocused = true
                    },
                    onHoldSend: {
                        onSendSuggestion(text)
                    },
                    onDismiss: {
                        withAnimation(.easeInOut(duration: 0.15)) {
                            viewModel.dismissedPredictedSuggestion = text
                            if viewModel.suggestedResponses.count > 1 {
                                viewModel.suggestedResponses.removeAll { $0 == text }
                            }
                        }
                    }
                )
            }
            .transition(.scale(scale: 0.9).combined(with: .opacity))
        }
    }
}

/// 建议回复气泡按钮：优先沿首行向右延伸（可把模型胶囊挤出可视区），占满整行后再折成多行完整展示，右上角带小叉；
/// 默认短按填入输入框，长按 1.2 秒配合实时进度条防呆确认后直接发送；在智能辅助开启「轻点提示词直接发送」后支持轻点即发。
struct SuggestedReplyChipView: View {
    let text: String
    let isPredicted: Bool
    var tapToSend: Bool = false
    let onTapFill: () -> Void
    let onHoldSend: () -> Void
    let onDismiss: () -> Void

    @State private var isPressing = false
    @State private var holdEngaged = false
    @State private var didTriggerHoldSend = false
    @State private var holdProgress: CGFloat = 0
    @State private var holdGraceTask: Task<Void, Never>? = nil

    private static let totalHoldDuration: Double = 1.2
    private static let visualGraceDelay: Double = 0.18
    private static let fillAnimationDuration: Double = 1.02 // 0.18 + 1.02 = 1.20s

    private func resetHoldVisuals(animated: Bool) {
        holdGraceTask?.cancel()
        holdGraceTask = nil
        isPressing = false
        if animated {
            withAnimation(.easeOut(duration: 0.18)) {
                holdProgress = 0
            }
        } else {
            holdProgress = 0
        }
    }

    var body: some View {
        HStack(alignment: .top, spacing: 5) {
            if isPredicted {
                Image(systemName: "sparkles")
                    .font(.system(size: 11.5, weight: .semibold))
                    .opacity(0.95)
                    .padding(.top, 2.5)
                    .fixedSize()
            }
            Text(text)
                .font(.system(size: 13, weight: .medium))
                .lineSpacing(2)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
        }
        .foregroundColor(.indigo)
        .padding(.leading, 11)
        .padding(.trailing, 14)
        .padding(.vertical, 7)
        .frame(minHeight: 32, alignment: .leading)
        .background {
            ZStack(alignment: .leading) {
                Color.indigo.opacity(0.12)
                GeometryReader { geo in
                    let fillWidth = max(0, geo.size.width * holdProgress)
                    ZStack(alignment: .bottomLeading) {
                        Color.indigo.opacity(0.22)
                            .frame(width: fillWidth, height: geo.size.height)
                        Rectangle()
                            .fill(Color.indigo)
                            .frame(width: fillWidth, height: 2.5)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                }
                .allowsHitTesting(false)
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(
                    Color.indigo.opacity(holdEngaged ? 0.78 : 0.35),
                    lineWidth: holdEngaged ? 1.25 : 1
                )
        )
        .scaleEffect(holdEngaged ? 0.98 : 1.0)
        .animation(.easeOut(duration: 0.14), value: holdEngaged)
        .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .onTapGesture {
            if tapToSend {
                resetHoldVisuals(animated: false)
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                onHoldSend()
                return
            }
            guard !didTriggerHoldSend && !holdEngaged else { return }
            resetHoldVisuals(animated: false)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onTapFill()
        }
        .onLongPressGesture(minimumDuration: Self.totalHoldDuration, maximumDistance: 12) {
            guard !tapToSend else { return }
            holdGraceTask?.cancel()
            holdGraceTask = nil
            didTriggerHoldSend = true
            isPressing = false
            holdEngaged = false
            holdProgress = 1.0
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onHoldSend()
        } onPressingChanged: { pressing in
            guard !tapToSend else { return }
            if pressing {
                didTriggerHoldSend = false
                holdEngaged = false
                isPressing = true
                holdProgress = 0
                holdGraceTask?.cancel()
                holdGraceTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: UInt64(Self.visualGraceDelay * 1_000_000_000))
                    guard !Task.isCancelled, isPressing, !didTriggerHoldSend else { return }
                    holdEngaged = true
                    UIImpactFeedbackGenerator(style: .soft).impactOccurred(intensity: 0.65)
                    withAnimation(.linear(duration: Self.fillAnimationDuration)) {
                        holdProgress = 1.0
                    }
                }
            } else {
                let wasCompleted = didTriggerHoldSend
                let wasEngaged = holdEngaged
                resetHoldVisuals(animated: !wasCompleted)
                if wasCompleted {
                    holdEngaged = false
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 120_000_000)
                        didTriggerHoldSend = false
                    }
                } else if wasEngaged {
                    // 提前松手取消发送：短暂保留标记拦截随后的 onTapGesture，避免误填入输入框
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 80_000_000)
                        if !isPressing {
                            holdEngaged = false
                        }
                    }
                }
            }
        }
        .onDisappear {
            holdGraceTask?.cancel()
            holdGraceTask = nil
            isPressing = false
            holdEngaged = false
            didTriggerHoldSend = false
            holdProgress = 0
        }
        .accessibilityElement(children: .ignore)
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(text)
        .accessibilityHint(
            tapToSend
                ? String(localized: "轻点直接发送")
                : String(localized: "轻点填入输入框，长按 1.2 秒直接发送")
        )
        .accessibilityAction(named: String(localized: "填入输入框")) {
            onTapFill()
        }
        .accessibilityAction(named: String(localized: "直接发送")) {
            onHoldSend()
        }
        .overlay(alignment: .topTrailing) {
            Button {
                resetHoldVisuals(animated: false)
                holdEngaged = false
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onDismiss()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .systemBackground))
                        .frame(width: 16, height: 16)
                    Image(systemName: "xmark.circle.fill")
                        .font(.system(size: 14))
                        .foregroundStyle(.white, Color.indigo.opacity(0.85))
                }
                .frame(width: 24, height: 24)
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .offset(x: 9, y: -9)
            .accessibilityLabel("关闭建议")
        }
        .padding(.trailing, 4)
    }
}

struct ContextMentionsChipBar: View {
    let items: [ContextMentionItem]
    var horizontalPadding: CGFloat = 12
    let onRemove: (String) -> Void
    @State private var expandedQuoteItem: ContextMentionItem? = nil

    private var quoteItems: [ContextMentionItem] {
        items.filter(\.isQuote)
    }

    private var mentionItems: [ContextMentionItem] {
        items.filter { !$0.isQuote }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if !quoteItems.isEmpty {
                VStack(alignment: .leading, spacing: 5) {
                    ForEach(quoteItems) { item in
                        ComposerQuoteStripCard(
                            item: item,
                            onTap: { expandedQuoteItem = item },
                            onRemove: {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onRemove(item.id)
                            }
                        )
                    }
                }
                .padding(.horizontal, horizontalPadding)
            }

            if !mentionItems.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(mentionItems) { item in
                            HStack(spacing: 4) {
                                Image(systemName: item.type == "directory" ? "folder.fill" : (item.type == "conversation" ? "bubble.left.fill" : "doc.text.fill"))
                                    .font(.system(size: 10))
                                    .foregroundColor(.indigo)
                                Text("@\(item.label)")
                                    .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                Button {
                                    onRemove(item.id)
                                } label: {
                                    Image(systemName: "xmark.circle.fill")
                                        .font(.system(size: 11))
                                        .foregroundColor(.secondary)
                                }
                                .buttonStyle(.plain)
                            }
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Color.indigo.opacity(0.1))
                            .clipShape(Capsule())
                        }
                    }
                    .padding(.horizontal, horizontalPadding)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .sheet(item: $expandedQuoteItem) { quoteItem in
            NavigationStack {
                ScrollView {
                    Text(quoteItem.quoteText)
                        .font(.system(size: 15))
                        .foregroundColor(.primary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .textSelection(.enabled)
                        .padding(16)
                }
                .navigationTitle(String(localized: "引用内容"))
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button(String(localized: "移除"), role: .destructive) {
                            onRemove(quoteItem.id)
                            expandedQuoteItem = nil
                        }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(String(localized: "关闭")) {
                            expandedQuoteItem = nil
                        }
                    }
                }
            }
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
    }
}

/// Style A compact left-accent quote bar rendered above the composer input area.
/// Uses an overlay accent bar + vertical fixedSize so it never asks for infinite height in classicInputBar.
struct ComposerQuoteStripCard: View {
    let item: ContextMentionItem
    let onTap: () -> Void
    let onRemove: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 8) {
            Button(action: onTap) {
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "quote.opening")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.top, 2.5)
                    Text(item.quoteCompactPreview)
                        .font(.system(size: 12.5))
                        .foregroundColor(.primary.opacity(0.88))
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Button(action: onRemove) {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(.secondary.opacity(0.78))
                    .padding(2)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "移除引用"))
        }
        .padding(.leading, 17)
        .padding(.trailing, 8)
        .padding(.vertical, 7)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.indigo.opacity(0.09))
        .overlay(alignment: .leading) {
            Capsule(style: .continuous)
                .fill(Color.indigo)
                .frame(width: 3)
                .padding(.leading, 8)
                .padding(.vertical, 6)
        }
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.indigo.opacity(0.24), lineWidth: 0.75)
        )
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .fixedSize(horizontal: false, vertical: true)
    }
}

struct ChatFloatingMentionPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    var expandedComposerState: ChatExpandedComposerState? = nil
    let currentViewportHeight: CGFloat

    var body: some View {
        if !(expandedComposerState?.isExpanded ?? false), viewModel.showMentionPicker {
            let maxTotal: CGFloat = currentViewportHeight > 0
                ? min(max(currentViewportHeight - 12, 168), 500)
                : 380
            let maxList = max(maxTotal - 96, 72)
            MentionPickerView(
                viewModel: viewModel,
                maxListHeight: maxList
            )
            .padding(.horizontal, 10)
            .padding(.bottom, 8)
            .zIndex(101)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 8)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
        }
    }
}

struct MentionPickerView: View {
    @Environment(\.colorScheme) private var colorScheme
    @Bindable var viewModel: ChatViewModel
    var maxListHeight: CGFloat = 320

    @State private var contentHeight: CGFloat = 0

    private var effectiveListHeight: CGFloat {
        let clampedMax = max(maxListHeight, 72)
        let minComfortable = min(160, clampedMax)
        let fallback = CGFloat(max(viewModel.mentionCandidates.count, 1)) * 68
        let measured = contentHeight > 0 ? contentHeight : fallback
        return min(max(measured, minComfortable), clampedMax)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // 顶部标题栏 + 数量徽标 + 关闭按钮
            HStack(spacing: 8) {
                Image(systemName: "at.circle.fill")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundColor(.indigo)

                Text("引用文件或关联会话")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)

                if !viewModel.mentionCandidates.isEmpty {
                    Text("\(viewModel.mentionCandidates.count)")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.14))
                        .clipShape(Capsule())
                }

                Spacer(minLength: 8)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.closeMentionPicker(userDismissed: true)
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 11.5, weight: .bold))
                        .foregroundColor(.secondary)
                        .frame(width: 26, height: 26)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关闭引用选择浮窗")
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            // 搜索输入框
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(.secondary)
                TextField("搜索文件、目录或关联会话...", text: Binding(
                    get: { viewModel.mentionQuery },
                    set: { viewModel.scheduleMentionSearch(query: $0) }
                ))
                .font(.system(size: 14))
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                if viewModel.isLoadingMentions {
                    ProgressView().scaleEffect(0.8)
                } else if !viewModel.mentionQuery.isEmpty {
                    Button {
                        viewModel.scheduleMentionSearch(query: "")
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 14))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .tertiarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .padding(.horizontal, 12)
            .padding(.bottom, 10)

            Divider()
                .opacity(0.6)

            if viewModel.mentionCandidates.isEmpty {
                VStack(spacing: 10) {
                    if viewModel.isLoadingMentions {
                        ProgressView()
                            .scaleEffect(0.95)
                    } else {
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 24))
                            .foregroundColor(.secondary.opacity(0.7))
                    }
                    Text(viewModel.isLoadingMentions ? String(localized: "正在检索工作区上下文...") : String(localized: "暂无匹配的文件、目录或关联会话"))
                        .font(.system(size: 13.5))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .frame(height: min(200, max(maxListHeight, 72)))
            } else {
                ScrollViewReader { proxy in
                    ScrollView(.vertical, showsIndicators: true) {
                        LazyVStack(spacing: 0) {
                            ForEach(Array(viewModel.mentionCandidates.enumerated()), id: \.element.id) { index, item in
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    viewModel.selectMentionItem(item)
                                } label: {
                                    mentionRow(item, isHighlighted: viewModel.mentionHighlightedIndex == index)
                                }
                                .buttonStyle(.plain)
                                .id(index)

                                if index < viewModel.mentionCandidates.count - 1 {
                                    Divider()
                                        .padding(.leading, 60)
                                        .opacity(0.45)
                                }
                            }
                        }
                        .onGeometryChange(for: CGFloat.self) { proxy in
                            proxy.size.height.rounded()
                        } action: { newHeight in
                            guard newHeight > 0, abs(contentHeight - newHeight) > 1 else { return }
                            DispatchQueue.main.async {
                                if abs(contentHeight - newHeight) > 1 {
                                    contentHeight = newHeight
                                }
                            }
                        }
                    }
                    .scrollBounceBehavior(.basedOnSize)
                    .frame(height: effectiveListHeight)
                    .onChange(of: viewModel.mentionHighlightedIndex) { _, nextIdx in
                        guard let idx = nextIdx, idx >= 0, idx < viewModel.mentionCandidates.count else { return }
                        withAnimation(.easeOut(duration: 0.14)) {
                            proxy.scrollTo(idx)
                        }
                    }
                }
            }
        }
        .background(
            ZStack {
                Color(uiColor: .secondarySystemGroupedBackground)
                Rectangle().fill(.regularMaterial).opacity(0.55)
            }
        )
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Color.primary.opacity(0.14), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.32), radius: 18, x: 0, y: 6)
    }

    private func mentionRow(_ item: ContextMentionItem, isHighlighted: Bool) -> some View {
        let style = mentionStyle(for: item.type)
        let isAlreadySelected = viewModel.selectedContextItems.contains(where: { $0.id == item.id && $0.label == item.label })

        return HStack(alignment: .top, spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .fill(style.color.opacity(0.13))
                    .frame(width: 34, height: 34)
                Image(systemName: style.icon)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(style.color)
            }
            .padding(.top, 1)

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(item.label)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)

                    Text(style.tag)
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundColor(style.color)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(style.color.opacity(0.12))
                        .clipShape(Capsule())
                }

                if let detail = item.detail ?? item.path, !detail.isEmpty {
                    Text(detail)
                        .font(.system(size: 12, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(2)
                        .truncationMode(.middle)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }

            Spacer(minLength: 4)

            if isAlreadySelected {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(.indigo)
                    .padding(.top, 2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(
            isHighlighted
                ? Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.10)
                : Color.clear
        )
        .contentShape(Rectangle())
    }

    private func mentionStyle(for type: String) -> (icon: String, color: Color, tag: String) {
        switch type {
        case "directory":
            return ("folder.fill", .blue, String(localized: "目录"))
        case "conversation":
            return ("bubble.left.and.bubble.right.fill", .teal, String(localized: "会话"))
        default:
            return ("doc.text.fill", .indigo, String(localized: "file.singular", defaultValue: "文件"))
        }
    }
}

/// 1:1 对齐 Antigravity 桌面端（main.js tuc() 组件）的 3 波形条 + 4 芒星矢量图标
struct AntigravityVoiceShape: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        let w = rect.width
        let h = rect.height
        let ox = rect.minX
        let oy = rect.minY
        
        // Bar 1: x: 167.8, y: -575.2, width: 82, height: 350, rx: 41
        let bar1 = CGRect(x: ox + w * 0.21021, y: oy + h * 0.35083, width: w * 0.08542, height: h * 0.36458)
        let r1 = w * 0.04271
        path.addRoundedRect(in: bar1, cornerSize: CGSize(width: r1, height: r1))
        
        // Bar 2: x: 359.8, y: -662.7, width: 82, height: 525, rx: 41
        let bar2 = CGRect(x: ox + w * 0.41021, y: oy + h * 0.25969, width: w * 0.08542, height: h * 0.54688)
        let r2 = w * 0.04271
        path.addRoundedRect(in: bar2, cornerSize: CGSize(width: r2, height: r2))
        
        // Bar 3: x: 551.8, y: -512.7, width: 82, height: 225, rx: 41
        let bar3 = CGRect(x: ox + w * 0.61021, y: oy + h * 0.41594, width: w * 0.08542, height: h * 0.23438)
        let r3 = w * 0.04271
        path.addRoundedRect(in: bar3, cornerSize: CGSize(width: r3, height: r3))
        
        // Sparkle 4-point star (upper-right)
        path.move(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.36800), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.26750), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.30969))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.21008), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.22531))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20208), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20808))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.19408), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.19508))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.13666), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.17885))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.03016), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85538, y: oy + h * 0.13669), control: CGPoint(x: ox + w * 0.81343, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.19409), control: CGPoint(x: ox + w * 0.89733, y: oy + h * 0.17891))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20209), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.19509))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.21009), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20809))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85500, y: oy + h * 0.26751), control: CGPoint(x: ox + w * 0.89719, y: oy + h * 0.22532))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.36801), control: CGPoint(x: ox + w * 0.81281, y: oy + h * 0.30970))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37401), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.37401))
        path.closeSubpath()
        
        return path
    }
}

