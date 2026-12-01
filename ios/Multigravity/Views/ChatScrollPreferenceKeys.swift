import SwiftUI
import Observation
import UIKit

/// 会话滚动控制器的单一二态机：防止进场落位、流式追底、浮卡/键盘伸缩与用户手动翻阅互相抢控制权。
enum ChatScrollMode: Equatable {
    /// 自动跟底态：默认落底、流式增长、新消息到达、键盘或浮卡改变视口高度时保持贴底。
    case followingBottom
    /// 用户自主阅读态（上滑翻阅历史、加载更早历史、目录跳轮、或恢复上次离开时的停留高度）：
    /// 绝不自动拉回底部，直到用户主动滑回最底端、点回底钮或发新消息。
    case userBrowsing
}

/// 进场定位生命周期（单向推进；用户触屏或进入 `.settled` 后永不回退重新定位）：
enum ChatEntryPhase: Equatable {
    /// 尚未挂载或等待首份可渲染消息到达。
    case waitingData
    /// 进场目标为最底部：首帧与极短初始排版窗口内同帧原子贴底。
    case settlingBottom
    /// 进场目标为用户记忆书签：等待锚点行坐标到达后同帧原子落位，并在极短排版期保持该锚点像素不动。
    case anchoringBookmark
    /// 进场定位已完结，由用户自由浏览或常规流式跟底接管。
    case settled
}

/// 进场目标位置（极简二元规则：有书签且锚点存在 → 恢复用户停留高度；否则一律落最底部）。
enum ChatEntryScrollTarget: Equatable {
    case bottom
    case bookmark(ChatScrollBookmark)
}

/// 消息行在 ScrollView 内容坐标系 (`ChatScrollContentSpace`) 内的静态纵向区间。
/// 常规滚动过程中不变化，零 SwiftUI 重绘开销，用于亚像素级书签保存与单步恢复。
nonisolated struct RowVerticalSpan: Equatable, Sendable {
    let minY: CGFloat
    let maxY: CGFloat
}

@Observable
@MainActor
final class ChatScrollHUDState {
    var stepperOpacity: Double = 0.0
    var currentVisibleTurnIndex: Int = 1
    var isNearBottom: Bool = true
    @ObservationIgnored var messagesContentHeight: CGFloat = 0
    /// 单一权威滚动模式（仅 followingBottom / userBrowsing 二态）。
    @ObservationIgnored var mode: ChatScrollMode = .followingBottom
    /// 单向进场阶段状态机。
    @ObservationIgnored var entryPhase: ChatEntryPhase = .waitingData
    /// 进场待恢复的书签（仅在 `.anchoringBookmark` 阶段有效）。
    @ObservationIgnored var pendingBookmark: ChatScrollBookmark? = nil
    /// 是否已经至少成功按真实锚点坐标落位过一次书签。
    @ObservationIgnored var hasAppliedBookmarkOnce: Bool = false
    /// 是否已经触发过 LazyVStack 的单次锚点唤醒（防止重复调用 proxy.scrollTo）。
    @ObservationIgnored var hasTriggeredLazyBookmarkWake: Bool = false
    /// 本次进入会话后，用户是否**亲手**触摸/拖动/跳轮干预过滚动。
    @ObservationIgnored var hasUserManuallyScrolledThisVisit: Bool = false
    /// 各消息行在 `ChatScrollContentSpace` 内的精确纵向坐标。
    @ObservationIgnored var rowFramesInContent: [String: RowVerticalSpan] = [:]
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

    var isSettlingInitialEntry: Bool {
        entryPhase == .settlingBottom
    }

    /// 每次真正全新挂载一个 ChatView 时调用一次（严禁在 `ChatView.init` 中调用）。
    func prepareForFreshVisit(bookmark: ChatScrollBookmark?) {
        bottomPinner?.stopAllAnimations()
        cancelEntryPhaseTask()
        cancelScrollHealAndJumpTasks()
        hasUserManuallyScrolledThisVisit = false
        hasAppliedBookmarkOnce = false
        hasTriggeredLazyBookmarkWake = false
        isUserDragging = false
        isScrollMoving = false
        lastRowMaterialized = false
        isBottomAnchorMaterialized = false
        materializedMessageIds.removeAll()
        lastVisibleMessageGeometries = []
        lastQuantizedOffsetY = -1
        lastQuantizedDistanceFromBottom = 0
        wasScrollingDownward = false
        lockedTurnIndex = nil
        if let bm = bookmark {
            mode = .userBrowsing
            entryPhase = .anchoringBookmark
            pendingBookmark = bm
            isNearBottom = false
        } else {
            mode = .followingBottom
            entryPhase = .waitingData
            pendingBookmark = nil
            isNearBottom = true
        }
    }

    func enterFollowingBottom(clearEntrySettle: Bool = false) {
        mode = .followingBottom
        wasScrollingDownward = false
        if clearEntrySettle {
            finishEntryPhase()
        }
    }

    func enterUserBrowsing(userInitiated: Bool = true) {
        mode = .userBrowsing
        wasScrollingDownward = false
        bottomPinner?.stopAllAnimations()
        if userInitiated {
            markUserManualControl()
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

    /// 用户手指触屏、拖动、滚轮或目录跳轮：最高优先级永久终止一切进场定位与自动校准。
    func markUserManualControl() {
        hasUserManuallyScrolledThisVisit = true
        finishEntryPhase()
        cancelScrollHealAndJumpTasks()
    }

    /// 启动极短的进场落底排版稳定窗（仅用于首帧与初始图片/Markdown 排版收口，用户触屏立即终止）。
    func beginBottomEntrySettle(maxDuration: TimeInterval = 0.35) {
        guard !hasUserManuallyScrolledThisVisit,
              mode == .followingBottom,
              entryPhase == .waitingData || entryPhase == .settlingBottom else {
            return
        }
        entryPhase = .settlingBottom
        pendingBookmark = nil
        entrySettleTask?.cancel()
        let delayNs = UInt64(max(0.1, maxDuration) * 1_000_000_000)
        entrySettleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled, let self else { return }
            if self.entryPhase == .settlingBottom {
                self.entryPhase = .settled
            }
            self.entrySettleTask = nil
        }
    }

    /// 书签首次精准落位后开启极短的排版补偿窗口（若上方气泡异步排版变高，保持锚点视觉不动；超时后永久收口）。
    func beginBookmarkSettleWindowIfNeeded(maxDuration: TimeInterval = 0.35) {
        guard entryPhase == .anchoringBookmark,
              entrySettleTask == nil,
              !hasUserManuallyScrolledThisVisit else {
            return
        }
        let delayNs = UInt64(max(0.1, maxDuration) * 1_000_000_000)
        entrySettleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled, let self else { return }
            if self.entryPhase == .anchoringBookmark {
                self.entryPhase = .settled
                self.pendingBookmark = nil
            }
            self.entrySettleTask = nil
        }
    }

    func finishEntryPhase() {
        entryPhase = .settled
        pendingBookmark = nil
        cancelEntryPhaseTask()
    }

    func cancelEntryPhaseTask() {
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

    func resetForUnmount() {
        mode = .followingBottom
        entryPhase = .waitingData
        pendingBookmark = nil
        hasAppliedBookmarkOnce = false
        hasTriggeredLazyBookmarkWake = false
        isNearBottom = true
        hasUserManuallyScrolledThisVisit = false
        isBottomAnchorMaterialized = false
        materializedMessageIds.removeAll()
        rowFramesInContent.removeAll()
        messagesContentHeight = 0
        lastKnownVisibleMessageId = nil
        lastVisibleMessageGeometries = []
        cancelEntryPhaseTask()
        cancelScrollHealAndJumpTasks()
    }
}

/// 挂在消息列表内部的单一权威 UIKit 滚动控制器（唯一方向盘）：
/// 1. 监听外层 `UIScrollView.panGestureRecognizer`，用户手指触屏立刻中止一切进场定位与自动跟底；
/// 2. 监听 `UIScrollView.contentSize` KVO：
///    - 进场书签锚定期（`.anchoringBookmark`）内按真实内容坐标同帧原子对齐书签，零双跳；
///    - 进场落底稳定期（`.settlingBottom`）内直接同帧原子贴底；
///    - 正常流式增长与新消息到达时，交由 120Hz `CADisplayLink` 做严格单向的亚像素指数阻尼平滑追底；
/// 3. 监听 `UIScrollView.bounds` 高度变化（键盘弹起/收起、多行输入撑高、浮卡显隐与折叠），
///    在同一路径内按键盘或卡片动画曲线合并为单次平滑对齐。
struct ChatScrollBottomPinner: UIViewRepresentable {
    let scrollHUD: ChatScrollHUDState
    let canPin: Bool
    let preserveScrollOnReturn: Bool
    let isKeyboardActive: Bool
    let hasScrollableContent: Bool
    let useLazyStack: Bool
    let lastMessageId: String?
    let onAttachScrollView: () -> Void
    let onUserInterruptFollow: () -> Void
    let onNeedLazyBottomSync: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            scrollHUD: scrollHUD,
            canPin: canPin,
            preserveScrollOnReturn: preserveScrollOnReturn,
            isKeyboardActive: isKeyboardActive,
            hasScrollableContent: hasScrollableContent,
            useLazyStack: useLazyStack,
            lastMessageId: lastMessageId,
            onAttachScrollView: onAttachScrollView,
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
        coord.isKeyboardActive = isKeyboardActive
        coord.hasScrollableContent = hasScrollableContent
        coord.useLazyStack = useLazyStack
        coord.lastMessageId = lastMessageId
        coord.onAttachScrollView = onAttachScrollView
        coord.onUserInterruptFollow = onUserInterruptFollow
        coord.onNeedLazyBottomSync = onNeedLazyBottomSync
        if coord.scrollView == nil {
            uiView.attachIfNeeded()
        }
        if preserveScrollOnReturn {
            coord.stopAllAnimations()
        } else if scrollHUD.entryPhase == .anchoringBookmark {
            coord.stopAllAnimations()
            _ = coord.applyPendingBookmarkIfReady()
        } else if !scrollHUD.isAutoFollowing {
            coord.stopAllAnimations()
        } else {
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
                    coordinator?.attach(to: sv, anchorView: self)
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
        var isKeyboardActive: Bool
        var hasScrollableContent: Bool
        var useLazyStack: Bool
        var lastMessageId: String?
        var onAttachScrollView: () -> Void
        var onUserInterruptFollow: () -> Void
        var onNeedLazyBottomSync: () -> Void
        weak var scrollView: UIScrollView?
        weak var anchorView: UIView?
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
            isKeyboardActive: Bool,
            hasScrollableContent: Bool,
            useLazyStack: Bool,
            lastMessageId: String?,
            onAttachScrollView: @escaping () -> Void,
            onUserInterruptFollow: @escaping () -> Void,
            onNeedLazyBottomSync: @escaping () -> Void
        ) {
            self.scrollHUD = scrollHUD
            self.canPin = canPin
            self.preserveScrollOnReturn = preserveScrollOnReturn
            self.isKeyboardActive = isKeyboardActive
            self.hasScrollableContent = hasScrollableContent
            self.useLazyStack = useLazyStack
            self.lastMessageId = lastMessageId
            self.onAttachScrollView = onAttachScrollView
            self.onUserInterruptFollow = onUserInterruptFollow
            self.onNeedLazyBottomSync = onNeedLazyBottomSync
        }

        func attach(to sv: UIScrollView, anchorView: UIView) {
            if scrollView === sv {
                self.anchorView = anchorView
                return
            }
            detach()
            scrollView = sv
            self.anchorView = anchorView
            scrollHUD.underlyingScrollView = sv
            scrollHUD.bottomPinner = self
            onAttachScrollView()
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

            // 首帧挂接：按当前唯一进场状态单次原子落位（书签优先；无书签则贴底）。
            if scrollHUD.entryPhase == .anchoringBookmark {
                _ = applyPendingBookmarkIfReady()
            } else {
                snapBottomDuringInitialSettleIfNeeded()
            }
        }

        /// 返回 `messagesList` 顶边在底层 `UIScrollView` 内容坐标系内的精确 Y 起点（不随滚动偏移变化）。
        func contentOriginYInScrollView() -> CGFloat {
            guard let sv = scrollView, let av = anchorView, av.window != nil, sv.window != nil else {
                return 0
            }
            return av.convert(CGPoint.zero, to: sv).y
        }

        /// 单步原子恢复用户书签位置：完全基于同源内容坐标一次算出目标 `contentOffset.y`，绝不做两段式异步跳动。
        @discardableResult
        func applyPendingBookmarkIfReady(using spanOverride: RowVerticalSpan? = nil) -> Bool {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  !preserveScrollOnReturn,
                  scrollHUD.entryPhase == .anchoringBookmark,
                  let bm = scrollHUD.pendingBookmark,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }

            if let span = spanOverride ?? scrollHUD.rowFramesInContent[bm.anchorMessageId] {
                let originY = contentOriginYInScrollView()
                let desiredY = originY + span.minY - bm.offsetFromTop - sv.adjustedContentInset.top
                _ = applyClampedOffsetY(desiredY)
                scrollHUD.hasAppliedBookmarkOnce = true
                scrollHUD.beginBookmarkSettleWindowIfNeeded(maxDuration: 0.35)
                return true
            }

            // LazyVStack 尚未挂载目标锚点行时，先用上次记录的 contentOffset 一次将视口带至锚点附近以唤醒挂载。
            if !scrollHUD.hasAppliedBookmarkOnce, let fbY = bm.fallbackContentOffsetY {
                _ = applyClampedOffsetY(fbY)
            }
            return false
        }

        func snapBottomDuringInitialSettleIfNeeded() {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !useLazyStack,
                  scrollHUD.isAutoFollowing,
                  scrollHUD.entryPhase == .settlingBottom,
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
            anchorView = nil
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

            // 书签锚定期内视口高度就绪或变化时，只做书签单步补偿，绝不拉回底部。
            if scrollHUD.entryPhase == .anchoringBookmark {
                if newHeight > 1 {
                    _ = applyPendingBookmarkIfReady()
                }
                return
            }

            let minY = -scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let contentH = scrollView.contentSize.height
            let newMaxY = max(minY, contentH - newHeight + bottomInset)
            let currentY = scrollView.contentOffset.y

            // 进场落底稳定期内：同帧原子贴底，不产生任何可见漂移。
            if scrollHUD.isAutoFollowing
                && scrollHUD.entryPhase == .settlingBottom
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
                    scrollHUD.enterFollowingBottom(clearEntrySettle: true)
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
                // 手指刚触屏拖动：立即中止一切程序化追底与进场定位，绝对不和手指抢方向盘
                stopAllAnimations()
                scrollHUD.markUserManualControl()
                scrollHUD.isUserDragging = true
            case .changed:
                let translationY = gesture.translation(in: sv).y
                if translationY > 6 {
                    // 手指向下拖动内容 = 向上翻阅历史：仅在存在可滚动溢出内容时中断自动跟底
                    stopAllAnimations()
                    scrollHUD.markUserManualControl()
                    scrollHUD.isUserDragging = true
                    scrollHUD.isScrollMoving = true
                    guard canScrollVertically else { return }
                    interruptFollowFromUserGesture()
                } else if translationY < -6 {
                    // 手指主动向上拖动内容 = 滑向底部
                    scrollHUD.markUserManualControl()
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

            // 书签锚定期内：仅负责维持锚点精确对齐，绝不进入跟底分支。
            if scrollHUD.entryPhase == .anchoringBookmark {
                stopFollowAnimation()
                if !scrollHUD.isUserDragging && !scrollView.isTracking && !scrollView.isDecelerating {
                    _ = applyPendingBookmarkIfReady()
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

            // 1. 进场落底稳定期（且非逐字流式播放）：首帧测高统一同帧原子贴底，零闪动。
            if scrollHUD.entryPhase == .settlingBottom
                && !scrollHUD.isPacingActive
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
