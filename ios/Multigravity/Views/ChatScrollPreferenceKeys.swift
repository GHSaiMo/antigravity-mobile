import SwiftUI
import Observation
import UIKit

@Observable
@MainActor
final class ChatScrollHUDState {
    var stepperOpacity: Double = 0.0
    var currentVisibleTurnIndex: Int = 1
    var isNearBottom: Bool = true
    @ObservationIgnored var messagesContentHeight: CGFloat = 0
    /// `true` 表示用户已主动接管滚动（中断自动跟底）；只有手动滑回真正底端、点回底按钮或发新消息才重置为 `false`。
    @ObservationIgnored var hasUserInteracted: Bool = false
    @ObservationIgnored var isUserDragging: Bool = false
    @ObservationIgnored var isScrollMoving: Bool = false
    @ObservationIgnored var lastRowMaterialized: Bool = false
    @ObservationIgnored var isBottomAnchorMaterialized: Bool = false
    @ObservationIgnored var materializedMessageIds: Set<String> = []
    @ObservationIgnored var isPacingActive: Bool = false

    func isLastRowMaterialized(lastMessageId: String?, useLazyStack: Bool) -> Bool {
        guard useLazyStack, let lastId = lastMessageId else { return true }
        return materializedMessageIds.contains(lastId)
    }
    @ObservationIgnored weak var underlyingScrollView: UIScrollView? = nil
    @ObservationIgnored weak var bottomPinner: ChatScrollBottomPinner.Coordinator? = nil
    @ObservationIgnored var lastFollowScrollAt: Date = .distantPast
    @ObservationIgnored var programmaticScrollGuardUntil: Date = .distantPast
    @ObservationIgnored var lastKnownVisibleMessageId: String? = nil
    @ObservationIgnored var lastMidBlankHealAt: Date = .distantPast
    @ObservationIgnored var lastAnchorMaxY: CGFloat = 0
    @ObservationIgnored var lastQuantizedOffsetY: CGFloat = -1
    @ObservationIgnored var lastQuantizedDistanceFromBottom: CGFloat = 0
    @ObservationIgnored var wasScrollingDownward: Bool = false
    @ObservationIgnored var isKeyboardPinningBottom: Bool = false
    @ObservationIgnored var lastKeyboardOverlapHeight: CGFloat = 0
    @ObservationIgnored var keyboardAnimationDuration: Double = 0.25
    @ObservationIgnored var keyboardAnimationOptions: UIView.AnimationOptions = UIView.AnimationOptions(rawValue: 7 << 16)
    @ObservationIgnored var lastKeyboardFrameEventAt: Date = .distantPast
    @ObservationIgnored var lastStepperScheduleAt: Date = .distantPast
    @ObservationIgnored var stepperDimTask: Task<Void, Never>? = nil
    @ObservationIgnored var stepperHideTask: Task<Void, Never>? = nil
    @ObservationIgnored var blankHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var midScrollBlankHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var turnJumpTask: Task<Void, Never>? = nil
    @ObservationIgnored var keyboardScrollSettleTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastVisibleMessageGeometries: [VisibleMessageGeometry] = []
    @ObservationIgnored var lockedTurnIndex: Int? = nil

    var isAutoFollowing: Bool {
        !hasUserInteracted
    }

    func markProgrammaticScroll(duration: TimeInterval = 0.25) {
        let candidate = Date().addingTimeInterval(max(0.25, duration + 0.12))
        if candidate > programmaticScrollGuardUntil {
            programmaticScrollGuardUntil = candidate
        }
    }

    var isRecentlyProgrammaticScrolling: Bool {
        if bottomPinner?.isAnimatingFollow == true {
            return true
        }
        return Date() < programmaticScrollGuardUntil
    }

    func cancelKeyboardBottomPin() {
        isKeyboardPinningBottom = false
        keyboardScrollSettleTask?.cancel()
        keyboardScrollSettleTask = nil
    }

    func cancelScrollHealAndJumpTasks() {
        blankHealTask?.cancel()
        blankHealTask = nil
        midScrollBlankHealTask?.cancel()
        midScrollBlankHealTask = nil
        turnJumpTask?.cancel()
        turnJumpTask = nil
        cancelKeyboardBottomPin()
    }
}

/// 挂在消息列表内部的轻量 UIKit 桥接：
/// 1. 直接给外层 `UIScrollView.panGestureRecognizer` 挂接非侵入式监听，在用户手指上滑（> 6pt）的同一帧毫秒级中断自动跟底；
/// 2. 监听 `UIScrollView.contentSize` KVO，仅在内容增高且处于自动跟底态时，交由对齐 60/120Hz VSync 的 `CADisplayLink`
///    做亚像素指数阻尼平滑追底（严格单向只增不减，绝不因高度微缩反向拽屏，消除上下跳动与硬跳）；
/// 3. 监听 `UIScrollView.bounds` 高度收缩（键盘弹起/增高、多行输入框撑高、浮卡展开），在收缩前原本处于底部附近时
///    按键盘动画曲线与时长同步上推 `contentOffset`，消除键盘盖住气泡与 `0.1s` 延时竞态。
struct ChatScrollBottomPinner: UIViewRepresentable {
    let scrollHUD: ChatScrollHUDState
    let canPin: Bool
    let isStreamRunning: Bool
    let isKeyboardActive: Bool
    let hasScrollableContent: Bool
    let useLazyStack: Bool
    let lastMessageId: String?
    let onUserInterruptFollow: () -> Void
    let onNeedLazyBottomSync: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            scrollHUD: scrollHUD,
            canPin: canPin,
            isStreamRunning: isStreamRunning,
            isKeyboardActive: isKeyboardActive,
            hasScrollableContent: hasScrollableContent,
            useLazyStack: useLazyStack,
            lastMessageId: lastMessageId,
            onUserInterruptFollow: onUserInterruptFollow,
            onNeedLazyBottomSync: onNeedLazyBottomSync
        )
    }

    func makeUIView(context: Context) -> ScrollPinAnchorView {
        let view = ScrollPinAnchorView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        return view
    }

    func updateUIView(_ uiView: ScrollPinAnchorView, context: Context) {
        context.coordinator.scrollHUD = scrollHUD
        context.coordinator.canPin = canPin
        context.coordinator.isStreamRunning = isStreamRunning
        context.coordinator.isKeyboardActive = isKeyboardActive
        context.coordinator.hasScrollableContent = hasScrollableContent
        context.coordinator.useLazyStack = useLazyStack
        context.coordinator.lastMessageId = lastMessageId
        context.coordinator.onUserInterruptFollow = onUserInterruptFollow
        context.coordinator.onNeedLazyBottomSync = onNeedLazyBottomSync
        if context.coordinator.scrollView == nil {
            uiView.attachIfNeeded()
        }
        if !canPin || scrollHUD.hasUserInteracted {
            context.coordinator.stopFollowAnimation()
        }
    }

    static func dismantleUIView(_ uiView: ScrollPinAnchorView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class ScrollPinAnchorView: UIView {
        weak var coordinator: Coordinator?

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            attachIfNeeded()
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            attachIfNeeded()
        }

        func attachIfNeeded() {
            guard window != nil else { return }
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView {
                    coordinator?.attach(to: sv)
                    return
                }
                cursor = current.superview
            }
        }
    }

    @MainActor
    final class Coordinator: NSObject {
        var scrollHUD: ChatScrollHUDState
        var canPin: Bool
        var isStreamRunning: Bool
        var isKeyboardActive: Bool
        var hasScrollableContent: Bool
        var useLazyStack: Bool
        var lastMessageId: String?
        var onUserInterruptFollow: () -> Void
        var onNeedLazyBottomSync: () -> Void
        weak var scrollView: UIScrollView?
        private var contentSizeObservation: NSKeyValueObservation?
        private var boundsObservation: NSKeyValueObservation?
        private var pendingBoundsPinWorkItem: DispatchWorkItem?
        private var displayLink: CADisplayLink?
        private var targetOffsetY: CGFloat = 0
        private var isApplyingOffset = false
        private var lastTickTimestamp: CFTimeInterval = 0

        var isAnimatingFollow: Bool {
            displayLink != nil
        }

        var hasPendingBoundsPin: Bool {
            pendingBoundsPinWorkItem != nil
        }

        init(
            scrollHUD: ChatScrollHUDState,
            canPin: Bool,
            isStreamRunning: Bool,
            isKeyboardActive: Bool,
            hasScrollableContent: Bool,
            useLazyStack: Bool,
            lastMessageId: String?,
            onUserInterruptFollow: @escaping () -> Void,
            onNeedLazyBottomSync: @escaping () -> Void
        ) {
            self.scrollHUD = scrollHUD
            self.canPin = canPin
            self.isStreamRunning = isStreamRunning
            self.isKeyboardActive = isKeyboardActive
            self.hasScrollableContent = hasScrollableContent
            self.useLazyStack = useLazyStack
            self.lastMessageId = lastMessageId
            self.onUserInterruptFollow = onUserInterruptFollow
            self.onNeedLazyBottomSync = onNeedLazyBottomSync
        }

        func attach(to sv: UIScrollView) {
            guard scrollView !== sv else { return }
            detach()
            scrollView = sv
            scrollHUD.underlyingScrollView = sv
            scrollHUD.bottomPinner = self
            sv.panGestureRecognizer.addTarget(self, action: #selector(handlePanGesture(_:)))
            contentSizeObservation = sv.observe(\.contentSize, options: [.old, .new]) { [weak self] scrollView, change in
                guard Thread.isMainThread, let oldSize = change.oldValue, let newSize = change.newValue else { return }
                MainActor.assumeIsolated {
                    self?.handleContentSizeChange(scrollView: scrollView, oldSize: oldSize, newSize: newSize)
                }
            }
            boundsObservation = sv.observe(\.bounds, options: [.old, .new]) { [weak self] scrollView, change in
                guard Thread.isMainThread,
                      let oldBounds = change.oldValue,
                      let newBounds = change.newValue else { return }
                let oldH = oldBounds.height
                let newH = newBounds.height
                guard oldH > 1, newH > 1, newH < oldH - 0.5 else { return }
                MainActor.assumeIsolated {
                    self?.handleBoundsHeightShrink(scrollView: scrollView, oldHeight: oldH, newHeight: newH)
                }
            }
        }

        func detach() {
            stopFollowAnimation()
            pendingBoundsPinWorkItem?.cancel()
            pendingBoundsPinWorkItem = nil
            contentSizeObservation?.invalidate()
            contentSizeObservation = nil
            boundsObservation?.invalidate()
            boundsObservation = nil
            if let sv = scrollView {
                sv.panGestureRecognizer.removeTarget(self, action: #selector(handlePanGesture(_:)))
                if scrollHUD.underlyingScrollView === sv {
                    scrollHUD.underlyingScrollView = nil
                }
            }
            if scrollHUD.bottomPinner === self {
                scrollHUD.bottomPinner = nil
            }
            scrollView = nil
        }

        func stopFollowAnimation() {
            displayLink?.invalidate()
            displayLink = nil
            lastTickTimestamp = 0
        }

        /// 主动恢复自动跟底并平滑追至最新底部（如点击回底钮、发新消息）。
        func nudgeToBottomSmoothly() {
            guard let sv = scrollView,
                  canPin,
                  !scrollHUD.hasUserInteracted,
                  !sv.isTracking,
                  !sv.isDragging else {
                return
            }
            let boundsH = sv.bounds.height
            guard boundsH > 0, sv.contentSize.height > 0 else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - boundsH + sv.adjustedContentInset.bottom)
            guard maxY > sv.contentOffset.y + 0.5 else { return }
            targetOffsetY = maxY
            startFollowAnimationIfNeeded()
        }

        private func handleBoundsHeightShrink(scrollView: UIScrollView, oldHeight: CGFloat, newHeight: CGFloat) {
            guard !isApplyingOffset,
                  canPin,
                  hasScrollableContent,
                  !scrollHUD.isUserDragging,
                  !scrollView.isTracking,
                  !scrollView.isDragging,
                  scrollView.contentSize.height > 0 else {
                return
            }
            let minY = -scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let contentH = scrollView.contentSize.height
            let oldMaxY = max(minY, contentH - oldHeight + bottomInset)
            let newMaxY = max(minY, contentH - newHeight + bottomInset)
            guard newMaxY > minY + 1 else { return }

            let currentY = scrollView.contentOffset.y
            let distBeforeShrink = (oldMaxY <= minY + 1) ? 0 : (oldMaxY - currentY)
            let isLastRowReady = scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(lastMessageId: lastMessageId, useLazyStack: useLazyStack)
            let wasNearBottomBeforeShrink = (oldMaxY <= minY + 1)
                || (isLastRowReady && distBeforeShrink <= 72)
            let isRecentKeyboardFrame = Date().timeIntervalSince(scrollHUD.lastKeyboardFrameEventAt) < 0.45
            let isKeyboardOrComposerShrink = isKeyboardActive || scrollHUD.isKeyboardPinningBottom || isRecentKeyboardFrame

            let shouldPin = !scrollHUD.hasUserInteracted
                || scrollHUD.isKeyboardPinningBottom
                || (isKeyboardOrComposerShrink && wasNearBottomBeforeShrink)
            guard shouldPin else { return }
            guard newMaxY > currentY + 0.5 else { return }

            if isKeyboardOrComposerShrink {
                scrollHUD.hasUserInteracted = false
                if !scrollHUD.isNearBottom {
                    scrollHUD.isNearBottom = true
                }
            }

            stopFollowAnimation()
            pendingBoundsPinWorkItem?.cancel()

            let work = DispatchWorkItem { [weak self, weak scrollView] in
                guard let self, let sv = scrollView else { return }
                self.pendingBoundsPinWorkItem = nil
                guard self.canPin,
                      self.hasScrollableContent,
                      !self.scrollHUD.isUserDragging,
                      !sv.isTracking,
                      !sv.isDragging,
                      sv.bounds.height > 1,
                      sv.contentSize.height > 0 else {
                    return
                }
                let liveMinY = -sv.adjustedContentInset.top
                let liveMaxY = max(liveMinY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
                guard liveMaxY > liveMinY + 1, liveMaxY > sv.contentOffset.y + 0.5 else { return }

                let useKeyboardCurve = Date().timeIntervalSince(self.scrollHUD.lastKeyboardFrameEventAt) < 0.45
                let duration = useKeyboardCurve ? max(self.scrollHUD.keyboardAnimationDuration, 0.2) : 0.2
                let curveOptions: UIView.AnimationOptions = useKeyboardCurve ? self.scrollHUD.keyboardAnimationOptions : .curveEaseOut

                if sv.isDecelerating {
                    self.isApplyingOffset = true
                    sv.setContentOffset(sv.contentOffset, animated: false)
                    self.isApplyingOffset = false
                }
                self.scrollHUD.markProgrammaticScroll(duration: duration)
                UIView.animate(
                    withDuration: duration,
                    delay: 0,
                    options: [curveOptions, .beginFromCurrentState, .allowUserInteraction]
                ) {
                    self.isApplyingOffset = true
                    sv.contentOffset = CGPoint(x: sv.contentOffset.x, y: liveMaxY)
                    self.isApplyingOffset = false
                }

                if self.useLazyStack {
                    self.onNeedLazyBottomSync()
                }
            }
            pendingBoundsPinWorkItem = work
            DispatchQueue.main.async(execute: work)
        }

        @objc private func handlePanGesture(_ gesture: UIPanGestureRecognizer) {
            guard let sv = scrollView else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let canScrollVertically = maxY > minY + 1
            switch gesture.state {
            case .began:
                // 手指刚贴上屏幕：立即暂停程序化追底与键盘贴底，避免与手指争抢偏移
                stopFollowAnimation()
                pendingBoundsPinWorkItem?.cancel()
                pendingBoundsPinWorkItem = nil
                scrollHUD.isUserDragging = true
                scrollHUD.cancelScrollHealAndJumpTasks()
            case .changed:
                let translationY = gesture.translation(in: sv).y
                if translationY > 6 {
                    // 手指向下拖动内容 = 向上翻阅前文：仅在存在可滚动溢出内容时中断自动跟底
                    stopFollowAnimation()
                    pendingBoundsPinWorkItem?.cancel()
                    pendingBoundsPinWorkItem = nil
                    scrollHUD.isUserDragging = true
                    scrollHUD.isScrollMoving = true
                    scrollHUD.cancelScrollHealAndJumpTasks()
                    guard canScrollVertically else { return }
                    let wasFollowing = !scrollHUD.hasUserInteracted
                    scrollHUD.hasUserInteracted = true
                    scrollHUD.wasScrollingDownward = false
                    if scrollHUD.lockedTurnIndex != nil {
                        scrollHUD.lockedTurnIndex = nil
                    }
                    if wasFollowing {
                        onUserInterruptFollow()
                    }
                } else if translationY < -6 {
                    // 手指主动向上拖动内容 = 滑向底部
                    scrollHUD.wasScrollingDownward = true
                }
            case .ended, .cancelled, .failed:
                let velocityY = gesture.velocity(in: sv).y
                if velocityY > 60 && canScrollVertically {
                    // 快速向上惯性抛滑同样中断跟底
                    stopFollowAnimation()
                    let wasFollowing = !scrollHUD.hasUserInteracted
                    scrollHUD.hasUserInteracted = true
                    scrollHUD.wasScrollingDownward = false
                    if wasFollowing {
                        onUserInterruptFollow()
                    }
                } else if velocityY < -60 {
                    scrollHUD.wasScrollingDownward = true
                }
                scrollHUD.isUserDragging = false
            default:
                break
            }
        }

        private func handleContentSizeChange(scrollView: UIScrollView, oldSize: CGSize, newSize: CGSize) {
            guard !isApplyingOffset else { return }
            guard canPin, isStreamRunning || scrollHUD.isPacingActive else { return }

            if scrollView.isDragging {
                let translationY = scrollView.panGestureRecognizer.translation(in: scrollView).y
                if translationY > 4 {
                    stopFollowAnimation()
                    let wasFollowing = !scrollHUD.hasUserInteracted
                    scrollHUD.hasUserInteracted = true
                    scrollHUD.wasScrollingDownward = false
                    if wasFollowing {
                        onUserInterruptFollow()
                    }
                }
                return
            }
            guard !scrollHUD.hasUserInteracted,
                  !scrollHUD.isUserDragging,
                  !scrollView.isTracking,
                  !scrollView.isDecelerating,
                  scrollView.refreshControl?.isRefreshing != true else {
                stopFollowAnimation()
                return
            }

            let oldH = oldSize.height
            let newH = newSize.height
            // 严格单向追底：仅在内容高度净增长时推进目标，绝不因高度微缩反向拽回整屏文字
            guard oldH > 0, newH > oldH + 0.5 else { return }

            let boundsH = scrollView.bounds.height
            guard boundsH > 0 else { return }

            let topInset = scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let minY = -topInset
            let oldMaxY = max(minY, oldH - boundsH + bottomInset)
            let newMaxY = max(minY, newH - boundsH + bottomInset)
            guard newMaxY > minY + 1 else { return }

            let currentY = scrollView.contentOffset.y
            let distFromOldBottom = oldMaxY - currentY
            // 仅在原本处于底部跟随窗口（或已经在平滑追底中）才继续推进；若用户停在历史区域绝不强拉
            guard distFromOldBottom <= 160 || displayLink != nil else { return }
            guard newMaxY > currentY + 0.5 else { return }

            targetOffsetY = max(targetOffsetY, newMaxY)
            startFollowAnimationIfNeeded()
        }

        private func startFollowAnimationIfNeeded() {
            guard displayLink == nil else { return }
            let link = CADisplayLink(target: self, selector: #selector(stepFollow(_:)))
            if #available(iOS 15.0, *) {
                link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 120, preferred: 120)
            }
            lastTickTimestamp = 0
            link.add(to: .main, forMode: .common)
            displayLink = link
        }

        @objc private func stepFollow(_ link: CADisplayLink) {
            guard let sv = scrollView,
                  canPin,
                  !scrollHUD.hasUserInteracted,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.refreshControl?.isRefreshing != true else {
                stopFollowAnimation()
                return
            }

            let boundsH = sv.bounds.height
            guard boundsH > 0, sv.contentSize.height > 0 else {
                stopFollowAnimation()
                return
            }

            let minY = -sv.adjustedContentInset.top
            let liveMaxY = max(minY, sv.contentSize.height - boundsH + sv.adjustedContentInset.bottom)
            // 单向目标：取 liveMaxY，但绝不小于当前 contentOffset.y（永不反向回拉）
            let effectiveTarget = min(max(targetOffsetY, liveMaxY), liveMaxY)
            let currentY = sv.contentOffset.y
            let remaining = effectiveTarget - currentY
            guard remaining > 0.35 else {
                if remaining > 0.05 {
                    applyOffsetY(effectiveTarget, on: sv)
                }
                targetOffsetY = effectiveTarget
                stopFollowAnimation()
                return
            }

            let dt: Double
            if lastTickTimestamp > 0 {
                dt = min(max(link.timestamp - lastTickTimestamp, 1.0 / 120.0), 1.0 / 24.0)
            } else {
                dt = 1.0 / 60.0
            }
            lastTickTimestamp = link.timestamp

            // 帧率无关指数平滑阻尼（时间常数 90ms）：换行增长时丝滑上推而非 0ms 硬跳
            let nextY: CGFloat
            if remaining <= 0.8 {
                nextY = effectiveTarget
            } else {
                let alpha = CGFloat(1.0 - exp(-dt / 0.09))
                let step = max(0.5, remaining * alpha)
                nextY = min(effectiveTarget, currentY + step)
            }

            applyOffsetY(nextY, on: sv)
            if effectiveTarget - nextY <= 0.35 {
                targetOffsetY = effectiveTarget
                stopFollowAnimation()
            }
        }

        private func applyOffsetY(_ y: CGFloat, on sv: UIScrollView) {
            isApplyingOffset = true
            scrollHUD.markProgrammaticScroll()
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            sv.contentOffset = CGPoint(x: sv.contentOffset.x, y: y)
            CATransaction.commit()
            isApplyingOffset = false
        }
    }
}

struct ChatScrollMetrics: Equatable {
    let quantizedDistanceFromBottom: CGFloat
    let quantizedOffsetY: CGFloat
    let viewportHeight: CGFloat
    let contentHeight: CGFloat
    let overshoot: CGFloat
}

struct VisibleMessageGeometry: Equatable {
    let id: String
    let minY: CGFloat
    let maxY: CGFloat
}

struct ChatVisibleMessagesPreferenceKey: PreferenceKey {
    static var defaultValue: [VisibleMessageGeometry] = []
    static func reduce(value: inout [VisibleMessageGeometry], nextValue: () -> [VisibleMessageGeometry]) {
        value.append(contentsOf: nextValue())
    }
}

