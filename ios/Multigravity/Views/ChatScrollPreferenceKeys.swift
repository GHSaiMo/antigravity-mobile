import SwiftUI
import Observation
import UIKit

/// 会话滚动控制器的单一状态机：防止入口对齐、流式追底、浮卡/键盘伸缩与用户手动翻阅互相抢控制权。
enum ChatScrollMode: Equatable {
    /// 自动跟底态：流式增长、新消息到达、键盘或浮卡改变视口高度时保持贴底。
    case followingBottom
    /// 入口定位到本轮开头（后台产生未读新回复）：维持阅读起点，不自动拉回底部。
    case pinnedToTurnStart
    /// 用户主动接管滚动（上滑翻阅历史、加载更早历史、目录跳轮、或恢复上次离开时的阅读高度）：
    /// 绝不自动拉回底部，直到用户主动滑回最底端、点回底钮或发新消息。
    case userBrowsing
}

/// 进场目标位置（统一收口规则 1~4）：
enum ChatEntryScrollTarget: Equatable {
    /// 规则 1（从未点开）、规则 2（运行中/流式）、默认兜底：落最底部。
    case bottom
    /// 规则 3（已访问会话在后台产生未读新回复）：对齐本轮最后一条用户消息（或截断时的最后一条 Agent 结论）顶部。
    case turnStart(messageId: String)
    /// 规则 4（已访问会话无新回复且离开时手动停在非底部位置）：恢复至离开时的锚点与偏移。
    case bookmark(messageId: String, offsetFromTop: CGFloat, fallbackContentOffsetY: CGFloat?)
}

@Observable
@MainActor
final class ChatScrollHUDState {
    var stepperOpacity: Double = 0.0
    var currentVisibleTurnIndex: Int = 1
    var isNearBottom: Bool = true
    @ObservationIgnored var messagesContentHeight: CGFloat = 0
    /// 单一权威滚动模式（替代分散的多布尔锁）。
    @ObservationIgnored var mode: ChatScrollMode = .followingBottom
    /// 首次进入会话后的稳定期：在此期间若处于自动跟底态且未处于逐字播放，
    /// 缓存→网络快照更新或首帧布局收敛直接同帧原子贴底，杜绝先上跳再慢爬回底。
    @ObservationIgnored var isSettlingInitialEntry: Bool = false
    /// 本次进入会话后，用户是否**亲手**触摸/拖动/跳轮干预过滚动（区分于程序化规则 3/4 对齐）。
    @ObservationIgnored var hasUserManuallyScrolledThisVisit: Bool = false
    /// 本次进场已应用的目标（用于网络同步返回新未读消息时判断是否需要从旧缓存目标升级）。
    @ObservationIgnored var activeEntryTarget: ChatEntryScrollTarget? = nil
    @ObservationIgnored var isUserDragging: Bool = false
    @ObservationIgnored var isScrollMoving: Bool = false
    @ObservationIgnored var lastRowMaterialized: Bool = false
    @ObservationIgnored var isBottomAnchorMaterialized: Bool = false
    @ObservationIgnored var materializedMessageIds: Set<String> = []
    @ObservationIgnored var isPacingActive: Bool = false

    var isAutoFollowing: Bool {
        mode == .followingBottom
    }

    var hasUserInteracted: Bool {
        mode != .followingBottom
    }

    func enterFollowingBottom(clearEntrySettle: Bool = false) {
        mode = .followingBottom
        wasScrollingDownward = false
        if clearEntrySettle {
            cancelInitialEntrySettle()
        }
    }

    func enterPinnedToTurnStart() {
        mode = .pinnedToTurnStart
        wasScrollingDownward = false
        cancelInitialEntrySettle()
        bottomPinner?.stopAllAnimations()
    }

    func enterUserBrowsing(userInitiated: Bool = true) {
        mode = .userBrowsing
        wasScrollingDownward = false
        cancelInitialEntrySettle()
        bottomPinner?.stopAllAnimations()
        if userInitiated {
            hasUserManuallyScrolledThisVisit = true
            cancelScrollHealAndJumpTasks()
        } else {
            entryHealTask?.cancel()
            entryHealTask = nil
            blankHealTask?.cancel()
            blankHealTask = nil
            midScrollBlankHealTask?.cancel()
            midScrollBlankHealTask = nil
            cancelKeyboardBottomPin()
        }
    }

    /// 挂起入口稳定期（不设过短超时），直到 `loadMessages()` 完成且调用 `finishInitialEntrySettle` 或用户手动触摸。
    func holdInitialEntrySettle() {
        entrySettleTask?.cancel()
        entrySettleTask = nil
        isSettlingInitialEntry = true
    }

    func beginInitialEntrySettle(maxDuration: TimeInterval = 4.0) {
        entrySettleTask?.cancel()
        isSettlingInitialEntry = true
        let delayNs = UInt64(max(0.2, maxDuration) * 1_000_000_000)
        entrySettleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled, let self else { return }
            self.isSettlingInitialEntry = false
            self.entrySettleTask = nil
        }
    }

    func finishInitialEntrySettle(after delay: TimeInterval = 0.45) {
        guard isSettlingInitialEntry else { return }
        entrySettleTask?.cancel()
        let delayNs = UInt64(max(0.05, delay) * 1_000_000_000)
        entrySettleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled, let self else { return }
            self.isSettlingInitialEntry = false
            self.entrySettleTask = nil
        }
    }

    func cancelInitialEntrySettle() {
        isSettlingInitialEntry = false
        entrySettleTask?.cancel()
        entrySettleTask = nil
    }

    func isLastRowMaterialized(lastMessageId: String?, useLazyStack: Bool) -> Bool {
        guard useLazyStack, let lastId = lastMessageId else { return true }
        return materializedMessageIds.contains(lastId)
    }

    @ObservationIgnored weak var underlyingScrollView: UIScrollView? = nil
    @ObservationIgnored weak var bottomPinner: ChatScrollBottomPinner.Coordinator? = nil
    @ObservationIgnored var lastFollowScrollAt: Date = .distantPast
    @ObservationIgnored var programmaticScrollGuardUntil: Date = .distantPast
    @ObservationIgnored var lastKnownVisibleMessageId: String? = nil
    @ObservationIgnored var lastGeometrySnapshotOffsetY: CGFloat? = nil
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
    @ObservationIgnored var lastCardToggleEventAt: Date = .distantPast
    @ObservationIgnored var lastStepperScheduleAt: Date = .distantPast
    @ObservationIgnored var stepperDimTask: Task<Void, Never>? = nil
    @ObservationIgnored var stepperHideTask: Task<Void, Never>? = nil
    @ObservationIgnored var entrySettleTask: Task<Void, Never>? = nil
    @ObservationIgnored var entryAlignTask: Task<Void, Never>? = nil
    @ObservationIgnored var entryHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var blankHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var midScrollBlankHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var turnJumpTask: Task<Void, Never>? = nil
    @ObservationIgnored var keyboardScrollSettleTask: Task<Void, Never>? = nil
    @ObservationIgnored var lastVisibleMessageGeometries: [VisibleMessageGeometry] = []
    @ObservationIgnored var lockedTurnIndex: Int? = nil

    func markProgrammaticScroll(duration: TimeInterval = 0.25) {
        let candidate = Date().addingTimeInterval(max(0.25, duration + 0.12))
        if candidate > programmaticScrollGuardUntil {
            programmaticScrollGuardUntil = candidate
        }
    }

    var isRecentlyProgrammaticScrolling: Bool {
        if bottomPinner?.isAnimatingFollow == true || bottomPinner?.hasPendingBoundsPin == true {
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
        entryAlignTask?.cancel()
        entryAlignTask = nil
        entryHealTask?.cancel()
        entryHealTask = nil
        blankHealTask?.cancel()
        blankHealTask = nil
        midScrollBlankHealTask?.cancel()
        midScrollBlankHealTask = nil
        turnJumpTask?.cancel()
        turnJumpTask = nil
        cancelKeyboardBottomPin()
    }

    func resetForFreshMount() {
        hasUserManuallyScrolledThisVisit = false
        activeEntryTarget = nil
        isUserDragging = false
        isScrollMoving = false
        lastRowMaterialized = false
        isBottomAnchorMaterialized = false
        materializedMessageIds.removeAll()
        lastGeometrySnapshotOffsetY = nil
        lastVisibleMessageGeometries = []
        lastQuantizedOffsetY = -1
        lastQuantizedDistanceFromBottom = 0
        wasScrollingDownward = false
        cancelScrollHealAndJumpTasks()
    }

    func resetForUnmount() {
        mode = .followingBottom
        isNearBottom = true
        hasUserManuallyScrolledThisVisit = false
        activeEntryTarget = nil
        isBottomAnchorMaterialized = false
        materializedMessageIds.removeAll()
        messagesContentHeight = 0
        lastKnownVisibleMessageId = nil
        lastGeometrySnapshotOffsetY = nil
        lastVisibleMessageGeometries = []
        cancelInitialEntrySettle()
        cancelScrollHealAndJumpTasks()
    }
}

/// 挂在消息列表内部的单一权威 UIKit 滚动控制器（唯一方向盘）：
/// 1. 监听外层 `UIScrollView.panGestureRecognizer`，用户手指上滑（> 6pt）或向上惯性抛滑的同一帧毫秒级切换为 `.userBrowsing` 并中止一切自动跟随；
/// 2. 监听 `UIScrollView.contentSize` KVO：
///    - 进入稳定期（非逐字播放）内直接同帧原子贴底，彻底消除进入时的跳动与回爬；
///    - 正常流式增长与新消息到达时，交由 120Hz `CADisplayLink` 做严格单向的亚像素指数阻尼平滑追底；
///    - 非逐字播放期间若内容收缩导致 `contentOffset.y` 悬空在底部留白之外，平滑收敛回底部边界；
/// 3. 监听 `UIScrollView.bounds` 高度变化（键盘弹起/收起、多行输入撑高、底部运行中/队列/子代理/审批浮卡显隐与折叠），
///    在同一路径内按键盘或卡片动画曲线合并为单次平滑对齐，彻底替代多重分散定时器与重复 `proxy.scrollTo`。
struct ChatScrollBottomPinner: UIViewRepresentable {
    let scrollHUD: ChatScrollHUDState
    let canPin: Bool
    let preserveScrollOnReturn: Bool
    let allowsEntryBottomPin: Bool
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
            preserveScrollOnReturn: preserveScrollOnReturn,
            allowsEntryBottomPin: allowsEntryBottomPin,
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
        let coord = context.coordinator
        coord.scrollHUD = scrollHUD
        coord.canPin = canPin
        coord.preserveScrollOnReturn = preserveScrollOnReturn
        coord.allowsEntryBottomPin = allowsEntryBottomPin
        coord.isKeyboardActive = isKeyboardActive
        coord.hasScrollableContent = hasScrollableContent
        coord.useLazyStack = useLazyStack
        coord.lastMessageId = lastMessageId
        coord.onUserInterruptFollow = onUserInterruptFollow
        coord.onNeedLazyBottomSync = onNeedLazyBottomSync
        if coord.scrollView == nil {
            uiView.attachIfNeeded()
        }
        if preserveScrollOnReturn || !scrollHUD.isAutoFollowing {
            coord.stopAllAnimations()
        } else {
            // 消除 contentSize KVO 早于 updateUIView 更新 hasScrollableContent 的时序竞态：
            // 在入口稳定期且允许贴底时，若底层 UIScrollView 已有有效尺寸但尚未贴底，立即同帧原子锁底。
            coord.snapBottomDuringInitialSettleIfNeeded()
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
        var preserveScrollOnReturn: Bool
        var allowsEntryBottomPin: Bool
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
        private var pendingBoundsPinAllowsDecrease: Bool = false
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
            preserveScrollOnReturn: Bool,
            allowsEntryBottomPin: Bool,
            isKeyboardActive: Bool,
            hasScrollableContent: Bool,
            useLazyStack: Bool,
            lastMessageId: String?,
            onUserInterruptFollow: @escaping () -> Void,
            onNeedLazyBottomSync: @escaping () -> Void
        ) {
            self.scrollHUD = scrollHUD
            self.canPin = canPin
            self.preserveScrollOnReturn = preserveScrollOnReturn
            self.allowsEntryBottomPin = allowsEntryBottomPin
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
                guard abs(newH - oldH) > 0.5 else { return }
                MainActor.assumeIsolated {
                    self?.handleBoundsHeightChange(scrollView: scrollView, oldHeight: oldH, newHeight: newH)
                }
            }

            // 首帧挂接：若已有内容且处于入口自动贴底态，立即同帧原子定位到底部，避免看到历史顶部闪动。
            snapBottomDuringInitialSettleIfNeeded()
        }

        func snapBottomDuringInitialSettleIfNeeded() {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  allowsEntryBottomPin,
                  !useLazyStack,
                  scrollHUD.isAutoFollowing,
                  scrollHUD.isSettlingInitialEntry,
                  !scrollHUD.isPacingActive,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            if maxY > minY + 1 && abs(sv.contentOffset.y - maxY) >= 0.5 {
                stopAllAnimations()
                applyOffsetY(maxY, on: sv)
            }
        }

        func detach() {
            stopAllAnimations()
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

        func cancelPendingBoundsPin() {
            pendingBoundsPinWorkItem?.cancel()
            pendingBoundsPinWorkItem = nil
            pendingBoundsPinAllowsDecrease = false
        }

        func stopAllAnimations() {
            stopFollowAnimation()
            cancelPendingBoundsPin()
        }

        /// 同帧原子贴底（无动画、零跳变）：用于入口对齐、宽窄屏切换等非流式校准。
        @discardableResult
        func snapToBottomImmediately() -> Bool {
            guard let sv = scrollView,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            guard maxY > minY + 1 else { return true }
            stopAllAnimations()
            if abs(sv.contentOffset.y - maxY) >= 0.5 {
                applyOffsetY(maxY, on: sv)
            }
            return true
        }

        /// 主动平滑追至最新底部（如发送新消息、点击回底钮）。
        func nudgeToBottomSmoothly() {
            guard let sv = scrollView,
                  canPin,
                  !preserveScrollOnReturn,
                  scrollHUD.isAutoFollowing,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging else {
                return
            }
            let boundsH = sv.bounds.height
            guard boundsH > 1, sv.contentSize.height > 0 else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - boundsH + sv.adjustedContentInset.bottom)
            guard maxY > minY + 1 else { return }
            guard maxY > sv.contentOffset.y + 0.5 else { return }
            cancelPendingBoundsPin()
            targetOffsetY = maxY
            startFollowAnimationIfNeeded()
        }

        private func isBottomReady(for sv: UIScrollView) -> Bool {
            scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(lastMessageId: lastMessageId, useLazyStack: useLazyStack)
        }

        private func interruptFollowFromUserGesture() {
            let wasFollowing = scrollHUD.isAutoFollowing
            scrollHUD.enterUserBrowsing()
            if scrollHUD.lockedTurnIndex != nil {
                scrollHUD.lockedTurnIndex = nil
            }
            if wasFollowing {
                onUserInterruptFollow()
            }
        }

        private func handleBoundsHeightChange(scrollView: UIScrollView, oldHeight: CGFloat, newHeight: CGFloat) {
            guard !isApplyingOffset,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  !scrollView.isTracking,
                  !scrollView.isDragging,
                  scrollView.contentSize.height > 0 else {
                return
            }

            let minY = -scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let contentH = scrollView.contentSize.height
            let newMaxY = max(minY, contentH - newHeight + bottomInset)
            let currentY = scrollView.contentOffset.y

            // 首次布局完成（oldHeight <= 1）或入口稳定期内：同帧原子贴底，不产生任何可见漂移。
            if scrollHUD.isAutoFollowing
                && scrollHUD.isSettlingInitialEntry
                && allowsEntryBottomPin
                && !scrollHUD.isPacingActive
                && !scrollHUD.hasUserManuallyScrolledThisVisit
                && newHeight > 1 {
                if !useLazyStack || isBottomReady(for: scrollView) {
                    stopAllAnimations()
                    if newMaxY > minY + 1 {
                        if abs(currentY - newMaxY) >= 0.5 {
                            applyOffsetY(newMaxY, on: scrollView)
                        }
                    } else if contentH > 1 && currentY > minY + 0.5 {
                        applyOffsetY(minY, on: scrollView)
                    }
                    return
                }
            }

            guard canPin, oldHeight > 1, newHeight > 1 else { return }

            let oldMaxY = max(minY, contentH - oldHeight + bottomInset)
            if newHeight < oldHeight - 0.5 {
                // 视口收缩（键盘弹起/增高、多行输入撑高、浮卡出现或展开）
                guard newMaxY > minY + 1 else { return }
                let distBeforeShrink = (oldMaxY <= minY + 1) ? 0 : (oldMaxY - currentY)
                let wasNearBottomBeforeShrink = (oldMaxY <= minY + 1)
                    || (isBottomReady(for: scrollView) && distBeforeShrink <= 72)
                let isRecentKeyboardFrame = Date().timeIntervalSince(scrollHUD.lastKeyboardFrameEventAt) < 0.45
                let isKeyboardOrComposerShrink = isKeyboardActive || scrollHUD.isKeyboardPinningBottom || isRecentKeyboardFrame

                let shouldPin = scrollHUD.isAutoFollowing
                    || scrollHUD.isKeyboardPinningBottom
                    || (isKeyboardOrComposerShrink && wasNearBottomBeforeShrink)
                guard shouldPin else { return }
                guard newMaxY > currentY + 0.5 else { return }

                if isKeyboardOrComposerShrink {
                    scrollHUD.enterFollowingBottom()
                    if !scrollHUD.isNearBottom {
                        scrollHUD.isNearBottom = true
                    }
                }

                scheduleCoalescedBoundsPin(on: scrollView, allowDecrease: false)
            } else if newHeight > oldHeight + 0.5 {
                // 视口扩张（键盘收起、浮卡折叠或消失）：仅在自动跟底且底部产生留白时平滑贴合
                guard scrollHUD.isAutoFollowing else { return }
                guard currentY > newMaxY + 0.5 else { return }
                scheduleCoalescedBoundsPin(on: scrollView, allowDecrease: true)
            }
        }

        private func scheduleCoalescedBoundsPin(on scrollView: UIScrollView, allowDecrease: Bool) {
            stopFollowAnimation()
            pendingBoundsPinWorkItem?.cancel()
            pendingBoundsPinAllowsDecrease = pendingBoundsPinAllowsDecrease || allowDecrease

            let work = DispatchWorkItem { [weak self, weak scrollView] in
                guard let self, let sv = scrollView else { return }
                let canDecrease = self.pendingBoundsPinAllowsDecrease
                self.pendingBoundsPinWorkItem = nil
                self.pendingBoundsPinAllowsDecrease = false

                guard self.canPin,
                      self.hasScrollableContent,
                      !self.preserveScrollOnReturn,
                      self.scrollHUD.isAutoFollowing || self.scrollHUD.isKeyboardPinningBottom,
                      !self.scrollHUD.isUserDragging,
                      !sv.isTracking,
                      !sv.isDragging,
                      sv.bounds.height > 1,
                      sv.contentSize.height > 0 else {
                    return
                }

                let liveMinY = -sv.adjustedContentInset.top
                let liveMaxY = max(liveMinY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
                let currentY = sv.contentOffset.y

                if !canDecrease {
                    guard liveMaxY > liveMinY + 1, liveMaxY > currentY + 0.5 else { return }
                } else {
                    guard abs(liveMaxY - currentY) > 0.5 else { return }
                    if liveMaxY < currentY - 0.5 {
                        // 视口变大后向上收敛留白
                    } else if liveMaxY <= liveMinY + 1 {
                        return
                    }
                }

                let now = Date()
                let useKeyboardCurve = now.timeIntervalSince(self.scrollHUD.lastKeyboardFrameEventAt) < 0.45
                let isRecentCardToggle = now.timeIntervalSince(self.scrollHUD.lastCardToggleEventAt) < 0.4
                let duration: Double
                let curveOptions: UIView.AnimationOptions
                if useKeyboardCurve {
                    duration = max(self.scrollHUD.keyboardAnimationDuration, 0.2)
                    curveOptions = self.scrollHUD.keyboardAnimationOptions
                } else if isRecentCardToggle {
                    duration = 0.28
                    curveOptions = .curveEaseOut
                } else {
                    duration = 0.22
                    curveOptions = .curveEaseOut
                }

                self.animateOffsetY(liveMaxY, duration: duration, options: curveOptions, on: sv)

                // 仅在 LazyVStack 且底部行尚未挂载时补一次 SwiftUI 锚点同步，避免已挂载时与 UIView.animate 双向打架。
                if self.useLazyStack && !self.isBottomReady(for: sv) {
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
                // 手指刚触屏拖动：立即中止一切程序化追底、入口校准与稳定期，绝对不和手指抢方向盘
                stopAllAnimations()
                scrollHUD.hasUserManuallyScrolledThisVisit = true
                scrollHUD.cancelInitialEntrySettle()
                scrollHUD.isUserDragging = true
                scrollHUD.cancelScrollHealAndJumpTasks()
            case .changed:
                let translationY = gesture.translation(in: sv).y
                if translationY > 6 {
                    // 手指向下拖动内容 = 向上翻阅历史：仅在存在可滚动溢出内容时中断自动跟底
                    stopAllAnimations()
                    scrollHUD.hasUserManuallyScrolledThisVisit = true
                    scrollHUD.cancelInitialEntrySettle()
                    scrollHUD.isUserDragging = true
                    scrollHUD.isScrollMoving = true
                    scrollHUD.cancelScrollHealAndJumpTasks()
                    guard canScrollVertically else { return }
                    interruptFollowFromUserGesture()
                } else if translationY < -6 {
                    // 手指主动向上拖动内容 = 滑向底部
                    scrollHUD.hasUserManuallyScrolledThisVisit = true
                    scrollHUD.wasScrollingDownward = true
                }
            case .ended, .cancelled, .failed:
                let velocityY = gesture.velocity(in: sv).y
                if velocityY > 60 && canScrollVertically {
                    // 快速向上惯性抛滑同样中断跟底
                    interruptFollowFromUserGesture()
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
            guard hasScrollableContent, !preserveScrollOnReturn else { return }

            if scrollView.isDragging {
                let translationY = scrollView.panGestureRecognizer.translation(in: scrollView).y
                if translationY > 4 {
                    let minY = -scrollView.adjustedContentInset.top
                    let maxY = max(minY, newSize.height - scrollView.bounds.height + scrollView.adjustedContentInset.bottom)
                    if maxY > minY + 1 {
                        interruptFollowFromUserGesture()
                    }
                }
                return
            }

            guard scrollHUD.isAutoFollowing,
                  !scrollHUD.isUserDragging,
                  !scrollView.isTracking,
                  !scrollView.isDecelerating,
                  scrollView.refreshControl?.isRefreshing != true else {
                stopFollowAnimation()
                return
            }

            let oldH = oldSize.height
            let newH = newSize.height
            guard abs(newH - oldH) > 0.5 else { return }

            let boundsH = scrollView.bounds.height
            guard boundsH > 1, newH > 0 else { return }

            let topInset = scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let minY = -topInset
            let newMaxY = max(minY, newH - boundsH + bottomInset)
            let currentY = scrollView.contentOffset.y

            // 1. 入口稳定期（且非逐字流式播放、目标为底部）：
            //    缓存→服务端快照合并、图片/Markdown 首次测高统一同帧原子贴底，彻底杜绝进场后先上跳再慢爬。
            if scrollHUD.isSettlingInitialEntry
                && !scrollHUD.isPacingActive
                && allowsEntryBottomPin
                && !scrollHUD.hasUserManuallyScrolledThisVisit {
                if !useLazyStack || (canPin && isBottomReady(for: scrollView)) {
                    stopAllAnimations()
                    if newMaxY > minY + 1 {
                        if abs(currentY - newMaxY) >= 0.5 {
                            applyOffsetY(newMaxY, on: scrollView)
                        }
                    } else if newH > 1 && currentY > minY + 0.5 {
                        applyOffsetY(minY, on: scrollView)
                    }
                    return
                }
            }

            guard canPin else { return }

            // 若当前 runloop 已有视口伸缩动画排队，让它统一读取最新 liveMaxY，避免双动画争抢
            if pendingBoundsPinWorkItem != nil {
                return
            }

            // 修正首帧 oldH <= 1 的边界：之前误把 oldMaxY 算成 newMaxY，导致慢网加载超稳定期后
            // distFromOldBottom > 180 直接丢弃、页面永远停在最顶部。
            let oldMaxY = oldH > 1 ? max(minY, oldH - boundsH + bottomInset) : minY
            let distFromOldBottom = oldMaxY - currentY

            // 2. 内容净增长（流式吐字、新消息气泡、步骤计划/思考行增高）：
            //    120Hz CADisplayLink 严格单向亚像素平滑追底。
            if newH > oldH + 0.5 {
                guard newMaxY > minY + 1 else { return }
                let wasFittingBefore = oldMaxY <= minY + 1
                guard wasFittingBefore || distFromOldBottom <= 180 || displayLink != nil else { return }
                guard newMaxY > currentY + 0.5 else { return }

                targetOffsetY = max(targetOffsetY, newMaxY)
                startFollowAnimationIfNeeded()
                return
            }

            // 3. 内容净收缩（如步骤卡片从清单折叠成胶囊、运行态提示行收起）：
            //    逐字播放期间严格不回拉；非播放期间仅当偏移已越过底部边界形成空白时平滑收拢。
            if !scrollHUD.isPacingActive && currentY > newMaxY + 4 {
                stopFollowAnimation()
                animateOffsetY(max(minY, newMaxY), duration: 0.2, options: .curveEaseOut, on: scrollView)
            }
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
                  !preserveScrollOnReturn,
                  scrollHUD.isAutoFollowing,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.refreshControl?.isRefreshing != true else {
                stopFollowAnimation()
                return
            }

            let boundsH = sv.bounds.height
            guard boundsH > 1, sv.contentSize.height > 0 else {
                stopFollowAnimation()
                return
            }

            let minY = -sv.adjustedContentInset.top
            let liveMaxY = max(minY, sv.contentSize.height - boundsH + sv.adjustedContentInset.bottom)
            // 单向目标：取 liveMaxY，永不反向回拉
            let currentY = sv.contentOffset.y
            let remaining = liveMaxY - currentY
            guard remaining > 0.35 else {
                if remaining > 0.05 {
                    applyOffsetY(liveMaxY, on: sv)
                }
                targetOffsetY = liveMaxY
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
                nextY = liveMaxY
            } else {
                let alpha = CGFloat(1.0 - exp(-dt / 0.09))
                let step = max(0.5, remaining * alpha)
                nextY = min(liveMaxY, currentY + step)
            }

            applyOffsetY(nextY, on: sv)
            if liveMaxY - nextY <= 0.35 {
                targetOffsetY = liveMaxY
                stopFollowAnimation()
            }
        }

        private func animateOffsetY(
            _ y: CGFloat,
            duration: Double,
            options: UIView.AnimationOptions,
            on sv: UIScrollView
        ) {
            if sv.isDecelerating {
                isApplyingOffset = true
                sv.setContentOffset(sv.contentOffset, animated: false)
                isApplyingOffset = false
            }
            scrollHUD.markProgrammaticScroll(duration: duration)
            UIView.animate(
                withDuration: duration,
                delay: 0,
                options: [options, .beginFromCurrentState, .allowUserInteraction]
            ) {
                self.isApplyingOffset = true
                sv.contentOffset = CGPoint(x: sv.contentOffset.x, y: y)
                self.isApplyingOffset = false
            }
        }

        /// 无动画精准定位到指定内容偏移（自动钳制在合法 `[minY, maxY]` 内），用于规则 4 恢复离开时的阅读高度。
        @discardableResult
        func applyClampedOffsetY(_ rawY: CGFloat) -> Bool {
            guard let sv = scrollView,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let clamped = min(max(rawY, minY), maxY)
            stopAllAnimations()
            if abs(sv.contentOffset.y - clamped) >= 0.5 {
                applyOffsetY(clamped, on: sv)
            }
            return true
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
    /// 未量化的原始视口坐标（不参与 Equatable 比较，避免高频触发 PreferenceKey 重算，但供离开时精确捕获锚点偏移）。
    let rawMinY: CGFloat
    let rawMaxY: CGFloat

    init(id: String, minY: CGFloat, maxY: CGFloat, rawMinY: CGFloat? = nil, rawMaxY: CGFloat? = nil) {
        self.id = id
        self.minY = minY
        self.maxY = maxY
        self.rawMinY = rawMinY ?? minY
        self.rawMaxY = rawMaxY ?? maxY
    }

    static func == (lhs: VisibleMessageGeometry, rhs: VisibleMessageGeometry) -> Bool {
        lhs.id == rhs.id && lhs.minY == rhs.minY && lhs.maxY == rhs.maxY
    }
}

struct ChatVisibleMessagesPreferenceKey: PreferenceKey {
    static var defaultValue: [VisibleMessageGeometry] = []
    static func reduce(value: inout [VisibleMessageGeometry], nextValue: () -> [VisibleMessageGeometry]) {
        value.append(contentsOf: nextValue())
    }
}
