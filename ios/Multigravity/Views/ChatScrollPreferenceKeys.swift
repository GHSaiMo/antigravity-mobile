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
    /// 进场目标为最底部：首帧与初始排版窗口内同帧原子贴底。
    case settlingBottom
    /// 进场目标为指定锚点（新未读 Agent 回复开头，或用户上次离开的手动停留位置）：
    /// 等待锚点行坐标到达后同帧原子落位，并在极短排版期保持该锚点像素不动。
    case anchoringTarget
    /// 进场定位已完结，由用户自由浏览或常规流式跟底接管。
    case settled
}

/// 进场待对齐的单一消息锚点（新未读 Agent 回复开头与用户手动书签共用同一原子落位引擎）。
struct ChatPendingAnchor: Equatable {
    let messageId: String
    /// 锚点顶边相对可见视口顶边（扣除 adjustedContentInset.top 后）的目标偏移量（pt）。
    let offsetFromTop: CGFloat
    /// 是否是「新未读 Agent 回复开头」（短回复自然贴底时自动切回跟底态，且不写入书签）。
    let isUnreadReplyStart: Bool
    var mediaAnchor: ChatMediaAnchor?
    /// `true` when this anchor is an explicit programmatic jump (e.g. turn navigator) that has not
    /// yet been applied to `UIScrollView.contentOffset`.
    var needsInitialAlignment: Bool = false
    /// Last clamped `contentOffset.y` aligned or observed at rest for this anchor.
    /// Once settled, `alignReadingPosition` only moves `contentOffset.y` when the anchor row's own
    /// content position shifts due to reflow above the reader, never fighting external scrolls
    /// (such as iOS status-bar scroll-to-top).
    var lastAlignedTargetOffsetY: CGFloat? = nil
    /// Short `CACurrentMediaTime()` deadline for an explicit turn/message jump to absorb layout settle.
    var explicitJumpGraceUntil: CFTimeInterval = 0
}

extension ChatPendingAnchor {
    init(bookmark: ChatScrollBookmark, liveAlignedOffsetY: CGFloat? = nil) {
        self.init(
            messageId: bookmark.anchorMessageId,
            offsetFromTop: bookmark.offsetFromTop,
            isUnreadReplyStart: false,
            mediaAnchor: bookmark.mediaAnchor,
            needsInitialAlignment: false,
            lastAlignedTargetOffsetY: liveAlignedOffsetY,
            explicitJumpGraceUntil: 0
        )
    }

    var bookmark: ChatScrollBookmark {
        var result = ChatScrollBookmark(anchorMessageId: messageId, offsetFromTop: offsetFromTop)
        result.mediaAnchor = mediaAnchor
        return result
    }
}

/// 进场目标位置（三档极简确定性规则）：
/// 1. 正在运行 / 流式输出 → `.bottom`
/// 2. 新未读对话首次点进来 → `.unreadAgentStart`（本轮 Agent 回复开头）
/// 3. 上次手动打断停留位置（书签）→ `.bookmark`
/// 4. 默认兜底 → `.bottom`
enum ChatEntryScrollTarget: Equatable {
    case bottom
    case unreadAgentStart(messageId: String)
    case bookmark(ChatScrollBookmark)
}

final class WeakUIViewBox {
    weak var view: UIView?
    init(_ view: UIView) {
        self.view = view
    }
}

/// 消息行在 ScrollView 内容坐标系 (`ChatScrollContentSpace`) 内的静态纵向区间。
/// 常规滚动过程中不变化，零 SwiftUI 重绘开销，用于亚像素级书签保存与单步恢复。
nonisolated struct RowVerticalSpan: Equatable, Sendable {
    let minY: CGFloat
    let maxY: CGFloat
}

/// Isolated 120Hz horizontal swipe state for revealing per-message timestamps on the trailing edge.
/// Kept as a separate `@Observable` object behind `@ObservationIgnored` on `ChatScrollHUDState` so
/// leftward drag updates ONLY the lightweight swipe row wrappers without invalidating `ChatView` or `LazyVStack`.
@Observable
@MainActor
final class MessageTimestampRevealState {
    /// Primary reveal distance for right-aligned user bubbles and full-width cards (Todolist, tools, subagents).
    static let maxReveal: CGFloat = 58
    /// Asymptotic rubber-band allowance beyond `maxReveal` (hard ceiling = 64pt).
    static let overscrollCap: CGFloat = 6
    /// Differential parallax ratio for left-aligned Agent bubbles and compact tool/thinking rows that already
    /// have ~44pt trailing breathing space: 58pt * (28/58) = 28pt, aligning right edges flush beside the rail
    /// while keeping Agent reply text completely unclipped on the leading edge.
    static let leftPaddedFactor: CGFloat = 28.0 / 58.0

    var dragOffset: CGFloat = 0
    var isDragging: Bool = false

    func reset() {
        dragOffset = 0
        isDragging = false
    }
}

/// Non-observed gesture freeze coordinator injected once into the chat environment.
/// Because its object identity never changes across renders, toggling `isActive` on
/// touch-begin / scroll-idle NEVER invalidates `ChatView.body`, `EquatableMessageRow`,
/// or completed historical rows; only views with active dynamic height (streaming pacer,
/// in-flight async image, or HTML embed) subscribe locally.
@MainActor
final class ChatGestureFreezeCoordinator {
    private(set) var isActive: Bool = false
    private var observers: [UUID: (Bool) -> Void] = [:]

    @discardableResult
    func register(_ handler: @escaping (Bool) -> Void) -> UUID {
        let id = UUID()
        observers[id] = handler
        return id
    }

    func unregister(_ id: UUID) {
        observers.removeValue(forKey: id)
    }

    func setActive(_ active: Bool) {
        guard isActive != active else { return }
        isActive = active
        let snapshot = Array(observers.values)
        for handler in snapshot {
            handler(active)
        }
    }

    func reset() {
        isActive = false
        observers.removeAll()
    }
}

/// One-shot observer token for leaf views that only need to defer a dynamic layout
/// change (in-flight image decode or embed resize) until the active gesture settles.
@MainActor
final class ChatGestureFreezeToken {
    private weak var coordinator: ChatGestureFreezeCoordinator?
    private var observerId: UUID?

    func waitForIdle(on coordinator: ChatGestureFreezeCoordinator?, action: @escaping @MainActor () -> Void) {
        cancel()
        guard let coordinator, coordinator.isActive else {
            action()
            return
        }
        self.coordinator = coordinator
        self.observerId = coordinator.register { [weak self] active in
            guard !active else { return }
            self?.cancel()
            action()
        }
    }

    func cancel() {
        if let id = observerId {
            coordinator?.unregister(id)
        }
        observerId = nil
        coordinator = nil
    }

    deinit {
        if let coordinator, let id = observerId {
            Task { @MainActor in
                coordinator.unregister(id)
            }
        }
    }
}

extension EnvironmentValues {
    @Entry var chatGestureFreeze: ChatGestureFreezeCoordinator? = nil
}

/// Stable reference box passed to `UnboundedVerticalStackLayout` so `placeSubviews`
/// can notify the scroll coordinator after moving subview frames (even when a row's
/// `bounds.size` and overall `contentSize` stay unchanged during a mid-history refill)
/// without breaking `Layout` identity or triggering spurious cache invalidations.
final class ChatLayoutPlacementNotifier: Equatable, @unchecked Sendable {
    weak var scrollHUD: ChatScrollHUDState?

    static func == (lhs: ChatLayoutPlacementNotifier, rhs: ChatLayoutPlacementNotifier) -> Bool {
        lhs === rhs
    }

    func notifyDidPlaceSubviews() {
        guard Thread.isMainThread else { return }
        MainActor.assumeIsolated {
            guard let hud = scrollHUD, !hud.isPoppingBack else { return }
            if hud.layoutAnchor != nil || hud.pendingRefillCompensation != nil {
                hud.bottomPinner?.alignReadingPosition(fromSyncLayoutOrKVO: true)
                hud.bottomPinner?.scheduleReadingAlignment()
            } else if hud.isAutoFollowing, let pinner = hud.bottomPinner, pinner.isImmediateBottomSnapArmed {
                pinner.alignBottomPositionBeforeDisplayIfArmed()
                pinner.scheduleEntryBottomPin()
            }
        }
    }
}

@Observable
@MainActor
final class ChatScrollHUDState {
    var stepperOpacity: Double = 0.0
    var currentVisibleTurnIndex: Int = 1
    var isNearBottom: Bool = true
    @ObservationIgnored let timestampReveal = MessageTimestampRevealState()
    @ObservationIgnored let gestureFreeze = ChatGestureFreezeCoordinator()
    @ObservationIgnored let layoutPlacementNotifier: ChatLayoutPlacementNotifier = ChatLayoutPlacementNotifier()
    /// Last rendered `ChatMessageWindow` snapshot (non-observed).
    @ObservationIgnored var lastRenderedWindow: ChatMessageWindow? = nil
    /// Frozen window held while touch tracking / panning / deceleration is active (non-observed:
    /// setting or clearing never invalidates `ChatView.body`).
    @ObservationIgnored var frozenGestureWindow: ChatMessageWindow? = nil
    /// Whether `messagesScrollCore` actually re-evaluated while `frozenGestureWindow` was held.
    @ObservationIgnored var didSuppressRenderDuringGesture: Bool = false
    var isGestureFrozen: Bool { frozenGestureWindow != nil }
    /// Armed when a window refill or bootstrap expansion shifts rows in user-browsing mode so
    /// even if the user touches/drags before layout finishes committing (or SwiftUI's
    /// `HostingScrollView.updateContext` resets `contentOffset`), the anchor row stays
    /// pixel-locked rather than exposing a multi-thousand-point scroll jump.
    struct PendingRefillCompensation {
        let anchor: ChatPendingAnchor
        var lastObservedRowMinY: CGFloat
        let baselinePanTranslationY: CGFloat
        var didCompensateRefill: Bool
        let deadline: CFTimeInterval
    }
    @ObservationIgnored var pendingRefillCompensation: PendingRefillCompensation? = nil
    @ObservationIgnored var messagesContentHeight: CGFloat = 0
    /// 单一权威滚动模式（仅 followingBottom / userBrowsing 二态）。
    @ObservationIgnored var mode: ChatScrollMode = .followingBottom
    /// 单向进场阶段状态机。
    @ObservationIgnored var entryPhase: ChatEntryPhase = .waitingData
    /// Unlike the one-shot entry request this tracks an actual reading position until the next gesture.
    @ObservationIgnored var readingAnchor: ChatPendingAnchor?
    /// 进场待定位的锚点（仅在 `.anchoringTarget` 阶段有效）。
    @ObservationIgnored var pendingAnchor: ChatPendingAnchor? = nil
    /// 是否已经至少成功按真实锚点坐标落位过一次进场锚点（书签或未读 Agent 回复开头）。
    @ObservationIgnored var hasAppliedEntryAnchorOnce: Bool = false
    /// 本次进场已成功落位的锚点消息 ID（用于区分“缓存里旧 Agent”与“网络新拉回的最新未读 Agent”）。
    @ObservationIgnored var lastAppliedEntryAnchorId: String? = nil
    /// A short unread reply follows the bottom while its anchor is still settling.
    /// Until the anchor is released it blocks the normal bottom snap, so keep its
    /// measured top (clamped to the bottom) through the same layout pass as a refill.
    var layoutAnchor: ChatPendingAnchor? {
        if !isAutoFollowing { return readingAnchor }
        guard entryPhase == .anchoringTarget, let pendingAnchor,
              pendingAnchor.isUnreadReplyStart,
              pendingAnchor.messageId == lastAppliedEntryAnchorId else { return nil }
        return pendingAnchor
    }
    /// 本次进入会话后，用户是否**亲手**触摸/拖动/滚轮/目录跳轮干预过滚动。
    @ObservationIgnored var hasUserManuallyScrolledThisVisit: Bool = false
    /// 各消息行挂载的轻量 UIKit 位置探针：按需直接用 `UIView.convert(_:to:)` 读取坐标，
    /// 彻底避免在 `LazyVStack` 每一行挂载 SwiftUI `.onGeometryChange` 引发同帧几何循环告警。
    @ObservationIgnored var rowProbeViews: [String: WeakUIViewBox] = [:]
    @ObservationIgnored let mediaProbes = NSHashTable<ChatMediaFrameProbe.Marker>.weakObjects()
    /// Monotonic appear/disappear counter guarding deferred disappear resets against rapid re-appear.
    @ObservationIgnored var viewLifecycleEpoch: UInt64 = 0
    /// Wall-clock `CACurrentMediaTime()` when `ChatView` appeared, ensuring bootstrap expansion never
    /// collapses into frame 0 if a transition coordinator completes synchronously before initial layout.
    @ObservationIgnored var viewAppearTimestamp: CFTimeInterval = 0
    /// Non-observed flag set synchronously when leaving ChatView for a subpage (e.g. subagent)
    /// so returning within the pop-settle window still preserves scroll position without mutating `@State` mid-disappear.
    @ObservationIgnored var pendingPreserveScrollOnReturn: Bool = false
    /// Non-observed flag mirrored from `ChatView.isPoppingBack` so UIKit scroll bridges
    /// immediately stop synchronous layout/KVO `contentOffset` writes while popping out.
    @ObservationIgnored var isPoppingBack: Bool = false

    func liveRowSpan(for messageId: String) -> RowVerticalSpan? {
        if let probe = rowProbeViews[messageId]?.view,
           probe.window != nil,
           let sv = underlyingScrollView,
           sv.window != nil {
            let originY = bottomPinner?.contentOriginYInScrollView() ?? 0
            let rect = probe.convert(probe.bounds, to: sv)
            if rect.height > 0 && probe.isDescendant(of: sv) {
                return RowVerticalSpan(minY: rect.minY - originY, maxY: rect.maxY - originY)
            }
        }
        return nil
    }
    @ObservationIgnored var isUserDragging: Bool = false
    @ObservationIgnored var isScrollMoving: Bool = false
    @ObservationIgnored weak var activePacer: PacedDisplayLinkDriver?
    var isPacingActive: Bool { activePacer?.isRunning == true }
    @ObservationIgnored var includesTail = true

    /// Strictly read-only snapshot of the current visible anchor message and top offset.
    /// Safe to call from `ChatView.init` during container layout transitions (e.g. iPhone Duo fold/unfold)
    /// without mutating `self` or triggering SwiftUI state-modification warnings.
    func peekLiveBookmark(for messages: [ChatMessage]) -> ChatScrollBookmark? {
        guard mode == .userBrowsing else { return nil }
        if !hasUserManuallyScrolledThisVisit && !hasAppliedEntryAnchorOnce {
            if let pending = pendingAnchor {
                return pending.bookmark
            }
            return nil
        }
        guard let sv = underlyingScrollView,
              sv.window != nil,
              sv.bounds.height > 1,
              sv.contentSize.height > 0 else {
            return nil
        }
        let minY = -sv.adjustedContentInset.top
        let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
        let distFromBottom = max(0, maxY - sv.contentOffset.y)
        guard ChatScrollBottomPolicy.shouldPreserveBookmark(
            distanceFromBottom: distFromBottom,
            includesTail: includesTail,
            isContentFitting: maxY <= minY + 1
        ) else {
            return nil
        }
        let originY = bottomPinner?.contentOriginYInScrollView() ?? 0
        let visibleTopContentY = sv.contentOffset.y + sv.adjustedContentInset.top - originY

        var topAnchor: (id: String, span: RowVerticalSpan)? = nil
        var nearestFallback: (id: String, span: RowVerticalSpan, dist: CGFloat)? = nil
        for msg in messages {
            guard let span = liveRowSpan(for: msg.id) else { continue }
            if span.maxY > visibleTopContentY + 4 {
                if let existing = topAnchor {
                    if span.minY < existing.span.minY {
                        topAnchor = (msg.id, span)
                    }
                } else {
                    topAnchor = (msg.id, span)
                }
            }
            let d = abs(span.minY - visibleTopContentY)
            if nearestFallback == nil || d < nearestFallback!.dist {
                nearestFallback = (msg.id, span, d)
            }
        }

        if let chosen = topAnchor ?? nearestFallback.map({ ($0.id, $0.span) }) {
            let exactOffsetFromTop = chosen.span.minY - visibleTopContentY
            let rowHeight = max(chosen.span.maxY - chosen.span.minY, 40)
            let clampedOffset = min(max(exactOffsetFromTop, -rowHeight), sv.bounds.height)
            var bookmark = ChatScrollBookmark(
                anchorMessageId: chosen.id,
                offsetFromTop: clampedOffset,
                fallbackContentOffsetY: sv.contentOffset.y
            )
            // A row's top stays fixed when a web view or image inside it grows.
            // Only use a block already fully above the viewport. A block below
            // the reader (or the one being viewed) must not push the text away.
            if clampedOffset < 0 {
                let top = sv.contentOffset.y + sv.adjustedContentInset.top
                for marker in mediaProbes.allObjects where marker.messageId == chosen.id {
                    guard let bottom = marker.bottom(in: sv) else { continue }
                    let offset = bottom - top
                    guard offset <= 0, offset >= clampedOffset,
                          offset > (bookmark.mediaAnchor?.bottomFromTop ?? -.greatestFiniteMagnitude) else { continue }
                    bookmark.mediaAnchor = ChatMediaAnchor(blockID: marker.blockID, bottomFromTop: offset)
                }
            }
            return bookmark
        }
        return nil
    }

    var isAutoFollowing: Bool {
        mode == .followingBottom
    }

    var hasUserInteracted: Bool {
        mode != .followingBottom
    }

    var isSettlingInitialEntry: Bool {
        entryPhase == .settlingBottom
    }

    func beginGestureFreeze(fallbackWindow: ChatMessageWindow? = nil) {
        if frozenGestureWindow == nil, let snapshot = lastRenderedWindow ?? fallbackWindow {
            frozenGestureWindow = snapshot
            didSuppressRenderDuringGesture = false
        }
        gestureFreeze.setActive(true)
    }

    @discardableResult
    func endGestureFreeze() -> (heldWindow: ChatMessageWindow?, didSuppressRender: Bool) {
        let held = frozenGestureWindow
        let suppressed = didSuppressRenderDuringGesture
        frozenGestureWindow = nil
        didSuppressRenderDuringGesture = false
        gestureFreeze.setActive(false)
        return (held, suppressed)
    }

    /// 每次真正全新挂载一个 ChatView 时调用一次（严禁在 `ChatView.init` 中调用）。
    func prepareForFreshVisit(
        bookmark: ChatScrollBookmark?,
        preferUnreadReplyStart: Bool = false,
        hasInitialMessages: Bool = false,
        initialUnreadAgentId: String? = nil
    ) {
        readingAnchor = nil
        pendingRefillCompensation = nil
        isPoppingBack = false
        frozenGestureWindow = nil
        didSuppressRenderDuringGesture = false
        gestureFreeze.setActive(false)
        bottomPinner?.stopAllAnimations()
        cancelEntryPhaseTask()
        cancelScrollHealAndJumpTasks()
        hasUserManuallyScrolledThisVisit = false
        hasAppliedEntryAnchorOnce = false
        lastAppliedEntryAnchorId = nil
        isUserDragging = false
        isScrollMoving = false
        rowProbeViews.removeAll()
        lastTurnCheckOffsetY = -.greatestFiniteMagnitude
        timestampReveal.reset()
        lastQuantizedOffsetFromTop = nil
        lastQuantizedDistanceFromBottom = 0
        lastKnownContentHeight = 0
        animatedProgrammaticScrollGuardUntil = 0
        pendingGeometryMetrics = nil
        pendingGeometryWakeStepper = false
        hasScheduledGeometryCommit = false
        wasScrollingDownward = false
        lockedTurnIndex = nil
        if preferUnreadReplyStart {
            mode = .userBrowsing
            if let unreadId = initialUnreadAgentId, !unreadId.isEmpty {
                entryPhase = .anchoringTarget
                pendingAnchor = ChatPendingAnchor(
                    messageId: unreadId,
                    offsetFromTop: 8,
                    isUnreadReplyStart: true
                )
            } else {
                entryPhase = .waitingData
                pendingAnchor = nil
            }
            isNearBottom = false
        } else if let bm = bookmark {
            mode = .userBrowsing
            entryPhase = .anchoringTarget
            pendingAnchor = ChatPendingAnchor(bookmark: bm)
            isNearBottom = false
        } else {
            mode = .followingBottom
            entryPhase = hasInitialMessages ? .settlingBottom : .waitingData
            pendingAnchor = nil
            isNearBottom = true
        }
    }

    func enterFollowingBottom(clearEntrySettle: Bool = false) {
        readingAnchor = nil
        pendingRefillCompensation = nil
        mode = .followingBottom
        wasScrollingDownward = false
        if clearEntrySettle {
            finishEntryPhase()
        }
    }

    func enterUserBrowsing(userInitiated: Bool = true) {
        mode = .userBrowsing
        wasScrollingDownward = false
        bottomPinner?.clearImmediateBottomSnap()
        bottomPinner?.stopAllAnimations()
        if userInitiated {
            markUserManualControl()
        } else {
            blankHealTask?.cancel()
            blankHealTask = nil
            cancelKeyboardBottomPin()
        }
    }

    /// 用户手指触屏、拖动、滚轮或目录跳轮：最高优先级永久终止一切进场定位与自动校准。
    func markUserManualControl() {
        readingAnchor = nil
        hasUserManuallyScrolledThisVisit = true
        bottomPinner?.clearImmediateBottomSnap()
        finishEntryPhase()
        cancelScrollHealAndJumpTasks()
    }

    /// 启动进场落底排版稳定窗（覆盖推入动画与初始图片/Markdown 测高，用户触屏立即终止）。
    func beginBottomEntrySettle(maxDuration: TimeInterval = 0.65) {
        guard !hasUserManuallyScrolledThisVisit,
              mode == .followingBottom,
              entryPhase == .waitingData || entryPhase == .settlingBottom else {
            return
        }
        entryPhase = .settlingBottom
        pendingAnchor = nil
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

    /// 仅在用户本次进场从未触屏且处于自动跟底态时，为首包实时同步回包后的布局重排续期原子贴底窗口，
    /// 避免实时数据抵达时 `entryPhase` 已过时或被提前清零而退化为可见的动画滚屏与越界回弹。
    func rearmBottomEntrySettleIfUntouched(maxDuration: TimeInterval = 0.45) {
        guard !hasUserManuallyScrolledThisVisit,
              mode == .followingBottom,
              pendingAnchor == nil else {
            return
        }
        entryPhase = .settlingBottom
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

    /// 进场锚点首次精准落位后开启短排版补偿窗口（上方气泡异步排版变高时保持锚点像素不动；超时后永久收口）。
    func beginAnchorSettleWindowIfNeeded(maxDuration: TimeInterval = 0.6) {
        guard entryPhase == .anchoringTarget,
              entrySettleTask == nil,
              !hasUserManuallyScrolledThisVisit else {
            return
        }
        let delayNs = UInt64(max(0.1, maxDuration) * 1_000_000_000)
        entrySettleTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled, let self else { return }
            if self.entryPhase == .anchoringTarget {
                self.entryPhase = .settled
                self.pendingAnchor = nil
            }
            self.entrySettleTask = nil
        }
    }

    func finishEntryPhase() {
        entryPhase = .settled
        pendingAnchor = nil
        bottomPinner?.clearImmediateBottomSnap()
        cancelEntryPhaseTask()
    }

    func cancelEntryPhaseTask() {
        entrySettleTask?.cancel()
        entrySettleTask = nil
    }

    @ObservationIgnored weak var underlyingScrollView: UIScrollView? = nil
    @ObservationIgnored weak var bottomPinner: ChatScrollBottomPinner.Coordinator? = nil
    @ObservationIgnored var lastFollowScrollAt: Date = .distantPast
    @ObservationIgnored var programmaticScrollGuardUntil: Date = .distantPast
    @ObservationIgnored var animatedProgrammaticScrollGuardUntil: CFTimeInterval = 0
    @ObservationIgnored var lastAnchorMaxY: CGFloat = 0
    @ObservationIgnored var lastQuantizedOffsetFromTop: CGFloat? = nil
    @ObservationIgnored var lastQuantizedDistanceFromBottom: CGFloat = 0
    @ObservationIgnored var lastKnownContentHeight: CGFloat = 0
    @ObservationIgnored var pendingGeometryMetrics: ChatScrollMetrics? = nil
    @ObservationIgnored var pendingGeometryWakeStepper: Bool = false
    @ObservationIgnored var hasScheduledGeometryCommit: Bool = false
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
    @ObservationIgnored var blankHealTask: Task<Void, Never>? = nil
    @ObservationIgnored var keyboardScrollSettleTask: Task<Void, Never>? = nil
    @ObservationIgnored var pendingScrollToBottomWorkItem: DispatchWorkItem? = nil
    @ObservationIgnored var pendingScrollToBottomAnimated: Bool = false
    @ObservationIgnored var pendingScrollToBottomRefreshHUD: Bool = false
    @ObservationIgnored var lastTurnCheckOffsetY: CGFloat = -.greatestFiniteMagnitude
    @ObservationIgnored var lockedTurnIndex: Int? = nil

    func markProgrammaticScroll(duration: TimeInterval = 0.25) {
        let candidate = Date().addingTimeInterval(max(0.25, duration + 0.12))
        if candidate > programmaticScrollGuardUntil {
            programmaticScrollGuardUntil = candidate
        }
    }

    /// Marks an animated programmatic scroll (`proxy.scrollTo` / `UIView.animate`) that may emit
    /// asynchronous `contentOffset` KVO ticks after `isApplyingOffset` returns to `false`.
    /// Instant synchronous `applyOffsetY` writes intentionally do NOT set this guard so a status-bar
    /// scroll-to-top right after an instant alignment is detected immediately on frame 1.
    func markAnimatedProgrammaticScroll(duration: TimeInterval = 0.25) {
        markProgrammaticScroll(duration: duration)
        let candidate = CACurrentMediaTime() + max(0.25, duration + 0.12)
        if candidate > animatedProgrammaticScrollGuardUntil {
            animatedProgrammaticScrollGuardUntil = candidate
        }
    }

    var isAnimatedProgrammaticScrolling: Bool {
        CACurrentMediaTime() < animatedProgrammaticScrollGuardUntil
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
        blankHealTask?.cancel()
        blankHealTask = nil
        pendingScrollToBottomWorkItem?.cancel()
        pendingScrollToBottomWorkItem = nil
        pendingScrollToBottomAnimated = false
        pendingScrollToBottomRefreshHUD = false
        cancelKeyboardBottomPin()
    }

    func resetForUnmount() {
        readingAnchor = nil
        pendingRefillCompensation = nil
        lastRenderedWindow = nil
        frozenGestureWindow = nil
        didSuppressRenderDuringGesture = false
        gestureFreeze.reset()
        mode = .followingBottom
        entryPhase = .waitingData
        pendingAnchor = nil
        hasAppliedEntryAnchorOnce = false
        lastAppliedEntryAnchorId = nil
        isNearBottom = true
        hasUserManuallyScrolledThisVisit = false
        rowProbeViews.removeAll()
        messagesContentHeight = 0
        lastKnownContentHeight = 0
        lastQuantizedOffsetFromTop = nil
        animatedProgrammaticScrollGuardUntil = 0
        lastTurnCheckOffsetY = -.greatestFiniteMagnitude
        timestampReveal.reset()
        cancelEntryPhaseTask()
        cancelScrollHealAndJumpTasks()
    }
}

/// 挂在消息列表内部的单一权威 UIKit 滚动控制器（唯一方向盘）：
/// 1. 监听外层 `UIScrollView.panGestureRecognizer`，用户手指触屏立刻中止一切进场定位与自动跟底；
/// 2. 监听 `UIScrollView.contentSize` KVO：
///    - 进场锚定期（`.anchoringTarget`）内按真实内容坐标同帧原子对齐新未读 Agent 回复或用户书签，零双跳；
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
    let includesTail: Bool
    let onAttachScrollView: () -> Void
    let onUserTouchScrollBegan: () -> Void
    let onUserInterruptFollow: () -> Void
    let onScrollMetricsChange: (ChatScrollMetrics) -> Void
    var onLegacyScrollIdle: (() -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator(
            scrollHUD: scrollHUD,
            canPin: canPin,
            preserveScrollOnReturn: preserveScrollOnReturn,
            isKeyboardActive: isKeyboardActive,
            hasScrollableContent: hasScrollableContent,
            onAttachScrollView: onAttachScrollView,
            onUserTouchScrollBegan: onUserTouchScrollBegan,
            onUserInterruptFollow: onUserInterruptFollow,
            onScrollMetricsChange: onScrollMetricsChange,
            onLegacyScrollIdle: onLegacyScrollIdle
        )
    }

    func makeUIView(context: Context) -> ScrollPinAnchorView {
        scrollHUD.includesTail = includesTail
        let view = ScrollPinAnchorView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        return view
    }

    func updateUIView(_ uiView: ScrollPinAnchorView, context: Context) {
        let coord = context.coordinator
        coord.scrollHUD = scrollHUD
        coord.scrollHUD.includesTail = includesTail
        coord.canPin = canPin
        coord.preserveScrollOnReturn = preserveScrollOnReturn
        coord.isKeyboardActive = isKeyboardActive
        coord.hasScrollableContent = hasScrollableContent
        coord.onAttachScrollView = onAttachScrollView
        coord.onUserTouchScrollBegan = onUserTouchScrollBegan
        coord.onUserInterruptFollow = onUserInterruptFollow
        coord.onScrollMetricsChange = onScrollMetricsChange
        coord.onLegacyScrollIdle = onLegacyScrollIdle
        if coord.scrollView == nil {
            uiView.attachIfNeeded(allowImmediateSnap: false)
        }
        if preserveScrollOnReturn {
            coord.stopAllAnimations()
        } else if scrollHUD.entryPhase == .anchoringTarget {
            coord.stopAllAnimations()
            coord.schedulePendingAnchorApply()
        } else if !scrollHUD.isAutoFollowing {
            coord.stopAllAnimations()
            coord.scheduleReadingAlignment()
        } else {
            coord.scheduleEntryBottomPin()
        }
    }

    static func dismantleUIView(_ uiView: ScrollPinAnchorView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class ScrollPinAnchorView: UIView {
        weak var coordinator: Coordinator?

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            attachIfNeeded(allowImmediateSnap: false)
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            attachIfNeeded(allowImmediateSnap: true)
        }

        override func safeAreaInsetsDidChange() {
            super.safeAreaInsetsDidChange()
            coordinator?.handleSafeAreaOrLayoutSettling()
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            coordinator?.handleSafeAreaOrLayoutSettling()
            coordinator?.alignReadingPosition(fromSyncLayoutOrKVO: true)
            coordinator?.alignBottomPositionBeforeDisplayIfArmed()
        }

        func attachIfNeeded(allowImmediateSnap: Bool = false) {
            guard window != nil else { return }
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView {
                    coordinator?.attach(to: sv, anchorView: self, allowImmediateSnap: allowImmediateSnap)
                    return
                }
                cursor = current.superview
            }
        }
    }

    @MainActor
    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var scrollHUD: ChatScrollHUDState
        var canPin: Bool
        var preserveScrollOnReturn: Bool
        var isKeyboardActive: Bool
        var hasScrollableContent: Bool
        var onAttachScrollView: () -> Void
        var onUserTouchScrollBegan: () -> Void
        var onUserInterruptFollow: () -> Void
        var onScrollMetricsChange: (ChatScrollMetrics) -> Void
        var onLegacyScrollIdle: (() -> Void)?
        weak var scrollView: UIScrollView?
        weak var anchorView: UIView?
        private var timestampRevealPan: UIPanGestureRecognizer?
        private var contentOffsetObservation: NSKeyValueObservation?
        private var contentSizeObservation: NSKeyValueObservation?
        private var boundsObservation: NSKeyValueObservation?
        private var lastEmittedScrollMetrics: ChatScrollMetrics? = nil
        private var pendingBoundsPinWorkItem: DispatchWorkItem?
        private var legacyScrollIdleWorkItem: DispatchWorkItem?
        private var externalScrollIdleWorkItem: DispatchWorkItem?
        private var pendingBoundsPinAllowsDecrease: Bool = false
        private var pendingBoundsPinInheritedDuration: Double = 0
        private var displayLink: CADisplayLink?
        private var targetOffsetY: CGFloat = 0
        private var isApplyingOffset = false
        private var isInSyncLayoutMutation = false
        private var lastTickTimestamp: CFTimeInterval = 0
        private var isEntryPinScheduled: Bool = false
        private var isAnchorApplyScheduled: Bool = false
        private var isBottomLayoutScheduled: Bool = false
        private var bottomSnapGuard = ChatBottomSnapGuard()
        private var syncOffsetCircuitBreaker = ChatSyncOffsetCircuitBreaker()
        private var lastObservedAdjustedInsets: UIEdgeInsets = .zero
        private var lastObservedOffsetY: CGFloat? = nil
        private var lastObservedOffsetContentHeight: CGFloat = 0
        private var lastObservedOffsetBoundsHeight: CGFloat = 0
        private var lastObservedOffsetInsets: UIEdgeInsets = .zero
        private var lastGeometryChangeAt: CFTimeInterval = 0
        private var isExternalScrollActive: Bool = false
        private var lastExternalScrollTickAt: CFTimeInterval = 0

        var isActivelyExternalScrolling: Bool {
            isExternalScrollActive && (CACurrentMediaTime() - lastExternalScrollTickAt) < 0.08
        }

        func cancelExternalScrollTracking() {
            externalScrollIdleWorkItem?.cancel()
            externalScrollIdleWorkItem = nil
            isExternalScrollActive = false
            lastExternalScrollTickAt = 0
        }

        func armImmediateBottomSnapForWindowExpansion(
            duration: CFTimeInterval = ChatScrollBottomPolicy.expansionSnapWindowDuration
        ) {
            bottomSnapGuard.arm(now: CACurrentMediaTime(), duration: duration)
        }

        var isImmediateBottomSnapArmed: Bool {
            bottomSnapGuard.isArmed(now: CACurrentMediaTime())
        }

        func clearImmediateBottomSnap() {
            bottomSnapGuard.clear()
        }

        /// Returns `true` when this chat screen is actively popping / sliding off-screen or already
        /// behind another view controller in its enclosing `UINavigationController`.
        /// Incoming pushes (`toVC === myVC`, non-interactive) return `false` so frame-1 alignment still lands.
        private func isLeavingInNavigationTransition(for sv: UIScrollView) -> Bool {
            if scrollHUD.isPoppingBack {
                return true
            }
            guard let myVC = sv.agy_nearestViewController,
                  let nav = myVC.navigationController else {
                return false
            }
            if let tc = nav.transitionCoordinator {
                if tc.viewController(forKey: .from) === myVC || tc.isInteractive {
                    return true
                }
            }
            if nav.topViewController !== myVC {
                return true
            }
            return false
        }

        /// Applies `contentOffset.y = y` synchronously from a `layoutSubviews` / `placeSubviews` / KVO
        /// hook behind re-entrancy, pop-transition, and burst/oscillation circuit-breaker protection.
        /// If UIKit/SwiftUI (`HostingScrollView`) fights the write in a tight loop, the breaker trips
        /// after a few iterations and falls back to a single deferred async RunLoop turn, preventing
        /// `CA::Layer::layout_if_needed` from ever spinning 100% CPU into a `0x8BADF00D` Watchdog kill.
        @discardableResult
        private func applyOffsetYFromSyncLayoutOrKVO(
            _ y: CGFloat,
            on sv: UIScrollView,
            fallbackSchedule: () -> Void
        ) -> Bool {
            guard !isApplyingOffset,
                  !isInSyncLayoutMutation,
                  !isLeavingInNavigationTransition(for: sv) else {
                return false
            }
            let currentY = sv.contentOffset.y
            guard abs(currentY - y) >= 0.5 else {
                return true
            }
            let decision = syncOffsetCircuitBreaker.evaluateSyncWrite(
                now: CACurrentMediaTime(),
                currentOffsetY: currentY,
                targetY: y
            )
            switch decision {
            case .allow:
                isInSyncLayoutMutation = true
                applyOffsetY(y, on: sv)
                isInSyncLayoutMutation = false
                return true
            case .tripped(let reason, let writesInBurst, let sameTargetReplays):
                clearImmediateBottomSnap()
                DiagnosticLogStore.shared.record(
                    tag: "Scroll",
                    message: "Sync offset circuit breaker tripped reason=\(reason) writes=\(writesInBurst) replays=\(sameTargetReplays) curY=\(Int(currentY.rounded())) targetY=\(Int(y.rounded()))",
                    level: "WARN"
                )
                fallbackSchedule()
                return false
            case .suppressedInCooldown:
                return false
            }
        }

        /// Synchronously aligns to the bottom edge before Core Animation composites a frame
        /// when the bootstrap message window expands into the full history slice or during
        /// initial `.bottom` entry commits (also guarding against iOS 26 HostingScrollView
        /// overwriting `contentOffset` after `contentSize` has already settled).
        func alignBottomPositionBeforeDisplayIfArmed() {
            guard isImmediateBottomSnapArmed,
                  !isApplyingOffset,
                  !isInSyncLayoutMutation,
                  !syncOffsetCircuitBreaker.isInCooldown(now: CACurrentMediaTime()),
                  scrollHUD.bottomPinner === self,
                  scrollHUD.isAutoFollowing,
                  scrollHUD.pendingAnchor == nil,
                  !preserveScrollOnReturn,
                  !scrollHUD.isPacingActive,
                  !scrollHUD.isKeyboardPinningBottom,
                  !hasPendingBoundsPin,
                  !scrollHUD.isUserDragging,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  let sv = scrollView,
                  sv.window != nil,
                  !isLeavingInNavigationTransition(for: sv),
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.refreshControl?.isRefreshing != true,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return
            }
            _ = snapToBottomImmediately(fromSyncLayoutOrKVO: true)
        }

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
            onAttachScrollView: @escaping () -> Void,
            onUserTouchScrollBegan: @escaping () -> Void,
            onUserInterruptFollow: @escaping () -> Void,
            onScrollMetricsChange: @escaping (ChatScrollMetrics) -> Void,
            onLegacyScrollIdle: (() -> Void)? = nil
        ) {
            self.scrollHUD = scrollHUD
            self.canPin = canPin
            self.preserveScrollOnReturn = preserveScrollOnReturn
            self.isKeyboardActive = isKeyboardActive
            self.hasScrollableContent = hasScrollableContent
            self.onAttachScrollView = onAttachScrollView
            self.onUserTouchScrollBegan = onUserTouchScrollBegan
            self.onUserInterruptFollow = onUserInterruptFollow
            self.onScrollMetricsChange = onScrollMetricsChange
            self.onLegacyScrollIdle = onLegacyScrollIdle
        }

        func attach(to sv: UIScrollView, anchorView: UIView, allowImmediateSnap: Bool = false) {
            scrollHUD.layoutPlacementNotifier.scrollHUD = scrollHUD
            if scrollView === sv {
                self.anchorView = anchorView
                return
            }
            detach()
            scrollView = sv
            self.anchorView = anchorView
            lastObservedAdjustedInsets = sv.adjustedContentInset
            lastObservedOffsetY = sv.contentOffset.y
            lastObservedOffsetContentHeight = sv.contentSize.height
            lastObservedOffsetBoundsHeight = sv.bounds.height
            lastObservedOffsetInsets = sv.adjustedContentInset
            lastGeometryChangeAt = 0
            cancelExternalScrollTracking()
            scrollHUD.underlyingScrollView = sv
            scrollHUD.bottomPinner = self
            onAttachScrollView()
            sv.panGestureRecognizer.addTarget(self, action: #selector(handlePanGesture(_:)))
            let revealPan = UIPanGestureRecognizer(target: self, action: #selector(handleTimestampSwipePan(_:)))
            revealPan.delegate = self
            revealPan.cancelsTouchesInView = false
            revealPan.maximumNumberOfTouches = 1
            sv.addGestureRecognizer(revealPan)
            timestampRevealPan = revealPan
            contentOffsetObservation = sv.observe(\.contentOffset, options: [.old, .new]) { [weak self] scrollView, change in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    guard let self else { return }
                    let newY = scrollView.contentOffset.y
                    let oldY = self.lastObservedOffsetY ?? change.oldValue?.y ?? newY
                    let prevContentH = self.lastObservedOffsetContentHeight
                    let prevBoundsH = self.lastObservedOffsetBoundsHeight
                    let prevInsets = self.lastObservedOffsetInsets
                    let curContentH = scrollView.contentSize.height
                    let curBoundsH = scrollView.bounds.height
                    let curInsets = scrollView.adjustedContentInset
                    let now = CACurrentMediaTime()
                    if abs(curContentH - prevContentH) >= 0.5
                        || abs(curBoundsH - prevBoundsH) >= 0.5
                        || abs(curInsets.top - prevInsets.top) >= 0.5
                        || abs(curInsets.bottom - prevInsets.bottom) >= 0.5 {
                        self.lastGeometryChangeAt = now
                    }
                    self.lastObservedOffsetY = newY
                    self.lastObservedOffsetContentHeight = curContentH
                    self.lastObservedOffsetBoundsHeight = curBoundsH
                    self.lastObservedOffsetInsets = curInsets

                    if !self.isApplyingOffset,
                       !self.isInSyncLayoutMutation,
                       !self.isLeavingInNavigationTransition(for: scrollView),
                       !scrollView.isDragging,
                       !scrollView.isDecelerating {
                        if self.scrollHUD.pendingRefillCompensation != nil {
                            _ = self.applyPendingRefillDeltaIfNeeded(fromSyncLayoutOrKVO: true)
                        } else if !scrollView.isTracking, self.isImmediateBottomSnapArmed {
                            self.alignBottomPositionBeforeDisplayIfArmed()
                        } else if !scrollView.isTracking,
                                  !self.scrollHUD.isUserDragging,
                                  !self.hasPendingBoundsPin,
                                  scrollView.refreshControl?.isRefreshing != true {
                            let minY = -curInsets.top
                            let maxY = max(minY, curContentH - curBoundsH + curInsets.bottom)
                            let decision = ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                                oldOffsetY: oldY,
                                newOffsetY: newY,
                                minOffsetY: minY,
                                maxOffsetY: maxY,
                                oldContentHeight: prevContentH,
                                newContentHeight: curContentH,
                                oldBoundsHeight: prevBoundsH,
                                newBoundsHeight: curBoundsH,
                                oldTopInset: prevInsets.top,
                                newTopInset: curInsets.top,
                                oldBottomInset: prevInsets.bottom,
                                newBottomInset: curInsets.bottom,
                                isSettled: self.scrollHUD.entryPhase == .settled,
                                isAlreadyExternalScrolling: self.isExternalScrollActive,
                                isAnimatingFollow: self.isAnimatingFollow,
                                isAnimatedProgrammaticScrolling: self.scrollHUD.isAnimatedProgrammaticScrolling,
                                secondsSinceLastGeometryChange: self.lastGeometryChangeAt > 0
                                    ? (now - self.lastGeometryChangeAt)
                                    : .greatestFiniteMagnitude
                            )
                            if decision != .ignore {
                                self.handleExternalScrollOffsetChange(decision, on: scrollView, now: now)
                            }
                        }
                    }
                    self.emitScrollMetricsIfChanged(for: scrollView)
                    self.handleLegacyScrollOffsetChanged(for: scrollView)
                }
            }
            contentSizeObservation = sv.observe(\.contentSize, options: [.old, .new]) { [weak self] scrollView, change in
                guard Thread.isMainThread, let oldSize = change.oldValue, let newSize = change.newValue else { return }
                MainActor.assumeIsolated {
                    guard let self else { return }
                    if abs(newSize.height - oldSize.height) >= 0.5 {
                        self.lastGeometryChangeAt = CACurrentMediaTime()
                        self.lastObservedOffsetContentHeight = newSize.height
                    }
                    self.emitScrollMetricsIfChanged(for: scrollView)
                    self.handleContentSizeChange(scrollView: scrollView, oldSize: oldSize, newSize: newSize)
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
                    guard let self else { return }
                    self.lastGeometryChangeAt = CACurrentMediaTime()
                    self.lastObservedOffsetBoundsHeight = newH
                    self.emitScrollMetricsIfChanged(for: scrollView)
                    self.handleBoundsHeightChange(scrollView: scrollView, oldHeight: oldH, newHeight: newH)
                }
            }
            DispatchQueue.main.async { [weak self, weak sv] in
                guard let self, let sv else { return }
                self.emitScrollMetricsIfChanged(for: sv)
            }

            // 首帧挂接：didMoveToWindow 阶段若尺寸已就绪则同帧无动画归位，减少推入首帧错位闪现，
            // 并补一次下一主循环复核，吸收首帧安全区与行高最终收敛。
            if scrollHUD.entryPhase == .anchoringTarget {
                if allowImmediateSnap {
                    _ = applyPendingAnchorIfReady()
                }
                schedulePendingAnchorApply()
            } else {
                if scrollHUD.isAutoFollowing
                    && scrollHUD.pendingAnchor == nil
                    && !scrollHUD.hasUserManuallyScrolledThisVisit
                    && (scrollHUD.entryPhase == .waitingData || scrollHUD.entryPhase == .settlingBottom) {
                    armImmediateBottomSnapForWindowExpansion(
                        duration: ChatScrollBottomPolicy.entryBottomSnapWindowDuration
                    )
                }
                if allowImmediateSnap {
                    snapBottomDuringInitialSettleIfNeeded()
                }
                scheduleEntryBottomPin()
            }
        }

        func handleSafeAreaOrLayoutSettling() {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  !preserveScrollOnReturn,
                  !isLeavingInNavigationTransition(for: sv) else { return }
            let insets = sv.adjustedContentInset
            let insetChanged = abs(insets.top - lastObservedAdjustedInsets.top) > 0.5
                || abs(insets.bottom - lastObservedAdjustedInsets.bottom) > 0.5
            scheduleReadingAlignment()
            guard insetChanged else { return }
            lastObservedAdjustedInsets = insets
            lastObservedOffsetInsets = insets
            lastGeometryChangeAt = CACurrentMediaTime()
            emitScrollMetricsIfChanged(for: sv)
            if scrollHUD.entryPhase == .anchoringTarget {
                schedulePendingAnchorApply()
            } else if scrollHUD.isAutoFollowing
                && scrollHUD.pendingAnchor == nil
                && (scrollHUD.entryPhase == .waitingData || scrollHUD.entryPhase == .settlingBottom)
                && !scrollHUD.hasUserManuallyScrolledThisVisit {
                scheduleEntryBottomPin()
            }
        }

        func scheduleEntryBottomPin() {
            guard !isEntryPinScheduled else { return }
            isEntryPinScheduled = true
            // Defer entry pinning by one runloop tick so mutating `sv.contentOffset`
            // never re-enters SwiftUI's active layout pass and triggers `<OnScrollGeometryChange Modifier>`
            // multiple-times-per-frame faults.
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isEntryPinScheduled = false
                self.snapBottomDuringInitialSettleIfNeeded()
            }
        }

        // A resize above the reader changes the row's content Y even after the entry
        // timers have ended. Re-read its actual frame after layout. SwiftUI may have
        // compensated already, or the height change may be entirely below the reader.
        private var readingAlignmentScheduled = false

        func armPendingRefillCompensation(for anchor: ChatPendingAnchor, duration: CFTimeInterval = 2.0) {
            guard let sv = scrollView, sv.window != nil,
                  let row = scrollHUD.rowProbeViews[anchor.messageId]?.view,
                  row.window === sv.window, row.isDescendant(of: sv), row.bounds.height > 0 else {
                scrollHUD.pendingRefillCompensation = nil
                return
            }
            let rect = row.convert(row.bounds, to: sv)
            let basePanY = sv.isDragging ? sv.panGestureRecognizer.translation(in: sv).y : 0
            scrollHUD.pendingRefillCompensation = .init(
                anchor: anchor,
                lastObservedRowMinY: rect.minY,
                baselinePanTranslationY: basePanY,
                didCompensateRefill: false,
                deadline: CACurrentMediaTime() + duration
            )
        }

        func scheduleReadingAlignment() {
            guard scrollHUD.layoutAnchor != nil || scrollHUD.pendingRefillCompensation != nil,
                  !readingAlignmentScheduled else { return }
            readingAlignmentScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.readingAlignmentScheduled = false
                self.alignReadingPosition(fromSyncLayoutOrKVO: false)
            }
        }

        /// Apply before display when the new row frames are already available.
        /// The coalesced call also covers a size notification preceding placement.
        func alignReadingPosition(fromSyncLayoutOrKVO: Bool = false) {
            guard !isApplyingOffset,
                  !isInSyncLayoutMutation,
                  !isExternalScrollActive,
                  scrollHUD.bottomPinner === self,
                  !preserveScrollOnReturn else { return }
            if let sv = scrollView, isLeavingInNavigationTransition(for: sv) {
                return
            }
            if fromSyncLayoutOrKVO && syncOffsetCircuitBreaker.isInCooldown(now: CACurrentMediaTime()) {
                return
            }
            if !scrollHUD.isScrollMoving,
               let anchor = scrollHUD.layoutAnchor,
               let sv = scrollView, sv.window != nil,
               !scrollHUD.isUserDragging,
               !sv.isTracking,
               !sv.isDragging,
               !sv.isDecelerating,
               sv.bounds.height > 1,
               sv.contentSize.height > 0,
               let row = scrollHUD.rowProbeViews[anchor.messageId]?.view,
               row.window === sv.window, row.isDescendant(of: sv), row.bounds.height > 0 {
                let rect = row.convert(row.bounds, to: sv)
                let rawDesiredY = targetOffset(for: anchor, row: rect, in: sv)
                let minY = -sv.adjustedContentInset.top
                let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
                let clampedDesiredY = min(max(rawDesiredY, minY), maxY)
                let now = CACurrentMediaTime()
                let isEntryAnchoring = scrollHUD.entryPhase == .anchoringTarget
                let hasPendingRefill = scrollHUD.pendingRefillCompensation != nil
                let isWithinJumpGrace = anchor.explicitJumpGraceUntil > 0 && now <= anchor.explicitJumpGraceUntil

                let action = ChatScrollBottomPolicy.evaluateReadingAlignment(
                    currentOffsetY: sv.contentOffset.y,
                    clampedDesiredY: clampedDesiredY,
                    lastAlignedTargetOffsetY: anchor.lastAlignedTargetOffsetY,
                    needsInitialAlignment: anchor.needsInitialAlignment,
                    isEntryAnchoring: isEntryAnchoring,
                    hasPendingRefillCompensation: hasPendingRefill,
                    isWithinExplicitJumpGrace: isWithinJumpGrace
                )
                switch action {
                case .align:
                    let allowFallback = isEntryAnchoring || hasPendingRefill || anchor.needsInitialAlignment || isWithinJumpGrace
                    if applyClampedOffsetY(
                        clampedDesiredY,
                        fromSyncLayoutOrKVO: fromSyncLayoutOrKVO,
                        allowAsyncFallbackOnTrip: allowFallback,
                        relinquishAnchorIdOnTrip: allowFallback ? nil : anchor.messageId
                    ) {
                        if scrollHUD.readingAnchor?.messageId == anchor.messageId {
                            scrollHUD.readingAnchor?.needsInitialAlignment = false
                            scrollHUD.readingAnchor?.lastAlignedTargetOffsetY = clampedDesiredY
                        }
                        if scrollHUD.pendingRefillCompensation?.anchor.messageId == anchor.messageId {
                            scrollHUD.pendingRefillCompensation?.lastObservedRowMinY = rect.minY
                            scrollHUD.pendingRefillCompensation?.didCompensateRefill = true
                        }
                        return
                    }
                case .alreadyAligned:
                    if scrollHUD.readingAnchor?.messageId == anchor.messageId {
                        scrollHUD.readingAnchor?.needsInitialAlignment = false
                        scrollHUD.readingAnchor?.lastAlignedTargetOffsetY = clampedDesiredY
                    }
                    if scrollHUD.pendingRefillCompensation?.anchor.messageId == anchor.messageId {
                        scrollHUD.pendingRefillCompensation?.lastObservedRowMinY = rect.minY
                        scrollHUD.pendingRefillCompensation?.didCompensateRefill = true
                    }
                    return
                case .relinquishStaleAnchor:
                    if scrollHUD.readingAnchor?.messageId == anchor.messageId {
                        scrollHUD.readingAnchor = nil
                    }
                    return
                }
            }
            _ = applyPendingRefillDeltaIfNeeded(fromSyncLayoutOrKVO: fromSyncLayoutOrKVO)
        }

        /// Compensates an in-flight window refill synchronously even if the user began touching
        /// or panning before the layout transaction finished committing (or SwiftUI's
        /// `HostingScrollView.updateContext` jumped `contentOffset` during slice replacement),
        /// keeping the anchor row pixel-locked under the finger.
        @discardableResult
        func applyPendingRefillDeltaIfNeeded(fromSyncLayoutOrKVO: Bool = false) -> Bool {
            guard !isApplyingOffset,
                  !isInSyncLayoutMutation,
                  scrollHUD.bottomPinner === self,
                  !preserveScrollOnReturn,
                  !scrollHUD.isAutoFollowing,
                  var pending = scrollHUD.pendingRefillCompensation else {
                return false
            }
            if CACurrentMediaTime() > pending.deadline {
                scrollHUD.pendingRefillCompensation = nil
                return false
            }
            guard let sv = scrollView, sv.window != nil,
                  !isLeavingInNavigationTransition(for: sv),
                  sv.bounds.height > 1, sv.contentSize.height > 0,
                  let row = scrollHUD.rowProbeViews[pending.anchor.messageId]?.view,
                  row.window === sv.window, row.isDescendant(of: sv), row.bounds.height > 0 else {
                return false
            }
            if fromSyncLayoutOrKVO && syncOffsetCircuitBreaker.isInCooldown(now: CACurrentMediaTime()) {
                return false
            }
            let rect = row.convert(row.bounds, to: sv)
            let rowShifted = abs(rect.minY - pending.lastObservedRowMinY) >= 0.5
            let panDeltaY = sv.isDragging
                ? (sv.panGestureRecognizer.translation(in: sv).y - pending.baselinePanTranslationY)
                : 0
            let desiredRawY = targetOffset(for: pending.anchor, row: rect, in: sv) - panDeltaY
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let clamped = min(max(desiredRawY, minY), maxY)
            let offsetDrifted = abs(sv.contentOffset.y - clamped) >= 0.5
            guard rowShifted || (!sv.isDragging && !sv.isDecelerating && offsetDrifted) else {
                return false
            }

            stopAllAnimations()
            if offsetDrifted {
                if fromSyncLayoutOrKVO {
                    let applied = applyOffsetYFromSyncLayoutOrKVO(clamped, on: sv) { [weak self] in
                        self?.scheduleReadingAlignment()
                    }
                    guard applied else { return false }
                } else {
                    applyOffsetY(clamped, on: sv)
                }
            }
            pending.lastObservedRowMinY = rect.minY
            pending.didCompensateRefill = true
            scrollHUD.pendingRefillCompensation = pending
            return true
        }

        private func targetOffset(for anchor: ChatPendingAnchor, row: CGRect, in sv: UIScrollView) -> CGFloat {
            var top = row.minY - anchor.offsetFromTop
            if let media = anchor.mediaAnchor {
                for marker in scrollHUD.mediaProbes.allObjects
                    where marker.messageId == anchor.messageId && marker.blockID == media.blockID {
                    guard let bottom = marker.bottom(in: sv), bottom >= row.minY, bottom <= row.maxY + 1 else { continue }
                    top = bottom - media.bottomFromTop
                    break
                }
            }
            return min(top, row.maxY - 1) - sv.adjustedContentInset.top
        }

        func schedulePendingAnchorApply() {
            guard !isAnchorApplyScheduled else { return }
            isAnchorApplyScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isAnchorApplyScheduled = false
                _ = self.applyPendingAnchorIfReady()
            }
        }

        /// 返回 `messagesList` 顶边在底层 `UIScrollView` 内容坐标系内的精确 Y 起点（不随滚动偏移变化）。
        func contentOriginYInScrollView() -> CGFloat {
            guard let sv = scrollView, let av = anchorView, av.window != nil, sv.window != nil else {
                return 0
            }
            return av.convert(CGPoint.zero, to: sv).y
        }

        /// 单步原子对齐进场锚点（新未读 Agent 回复开头或用户手动书签）：
        /// 完全基于同源内容坐标一次算出目标 `contentOffset.y`，严禁使用失真的估算 fallback 偏移误跳。
        @discardableResult
        func applyPendingAnchorIfReady(using spanOverride: RowVerticalSpan? = nil) -> Bool {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  !preserveScrollOnReturn,
                  !isLeavingInNavigationTransition(for: sv),
                  scrollHUD.entryPhase == .anchoringTarget,
                  let anchor = scrollHUD.pendingAnchor,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }

            guard let span = spanOverride ?? scrollHUD.liveRowSpan(for: anchor.messageId) else {
                return false
            }

            let originY = contentOriginYInScrollView()
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let row = CGRect(x: 0, y: originY + span.minY, width: 0, height: span.maxY - span.minY)
            let desiredY = targetOffset(for: anchor, row: row, in: sv)
            let clamped = min(max(desiredY, minY), maxY)
            stopAllAnimations()
            let offsetDelta = abs(sv.contentOffset.y - clamped)
            if offsetDelta >= 0.5 { applyOffsetY(clamped, on: sv) }

            // 若是新未读 Agent 回复开头且该回复短到对齐后已自然触底，直接归位跟底态、不弹回底按钮
            let targetNearBottom: Bool
            if anchor.isUnreadReplyStart && scrollHUD.includesTail && (maxY <= minY + 1 || maxY - clamped <= ChatScrollBottomPolicy.unreadShortReplyBottomThreshold) {
                scrollHUD.mode = .followingBottom
                targetNearBottom = true
            } else {
                scrollHUD.mode = .userBrowsing
                targetNearBottom = ChatScrollBottomPolicy.isAtBottom(
                    distanceFromBottom: max(0, maxY - clamped),
                    includesTail: scrollHUD.includesTail,
                    isContentFitting: maxY <= minY + 1
                )
            }
            if scrollHUD.isNearBottom != targetNearBottom {
                DispatchQueue.main.async { [weak self] in
                    guard let self else { return }
                    if !self.scrollHUD.hasUserManuallyScrolledThisVisit,
                       self.scrollHUD.isNearBottom != targetNearBottom {
                        self.scrollHUD.isNearBottom = targetNearBottom
                    }
                }
            }

            if !scrollHUD.isAutoFollowing {
                var settledAnchor = anchor
                settledAnchor.needsInitialAlignment = false
                settledAnchor.lastAlignedTargetOffsetY = clamped
                scrollHUD.readingAnchor = settledAnchor
            }
            scrollHUD.hasAppliedEntryAnchorOnce = true
            scrollHUD.lastAppliedEntryAnchorId = anchor.messageId
            scrollHUD.beginAnchorSettleWindowIfNeeded(maxDuration: 0.6)
            return true
        }

        func snapBottomDuringInitialSettleIfNeeded() {
            guard let sv = scrollView,
                  !isApplyingOffset,
                  !isLeavingInNavigationTransition(for: sv),
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  scrollHUD.isAutoFollowing,
                  scrollHUD.pendingAnchor == nil,
                  (scrollHUD.entryPhase == .waitingData
                      || scrollHUD.entryPhase == .settlingBottom
                      || isImmediateBottomSnapArmed),
                  !scrollHUD.isPacingActive,
                  !scrollHUD.isKeyboardPinningBottom,
                  !hasPendingBoundsPin,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.refreshControl?.isRefreshing != true,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let needsSnap = (maxY > minY + 1 && abs(sv.contentOffset.y - maxY) >= 0.5)
                || (maxY <= minY + 1 && sv.contentOffset.y > minY + 0.5)
            if needsSnap {
                stopAllAnimations()
                applyOffsetY(maxY, on: sv)
            }
        }

        private func emitScrollMetricsIfChanged(for sv: UIScrollView) {
            let vh = sv.bounds.height
            let ch = sv.contentSize.height
            let offsetY = sv.contentOffset.y
            let topInset = sv.adjustedContentInset.top
            let bottomInset = sv.adjustedContentInset.bottom
            let minOffsetY = -topInset
            let maxOffsetY = max(minOffsetY, ch - vh + bottomInset)
            let dist: CGFloat = (maxOffsetY <= minOffsetY + 1) ? 0 : (maxOffsetY - offsetY)
            let qDist = (dist / 8).rounded() * 8
            let qOffsetY = (offsetY / 8).rounded() * 8
            let qOffsetFromTop = ((offsetY - minOffsetY) / 8).rounded() * 8
            let overshoot: CGFloat = (maxOffsetY > minOffsetY + 1) ? max(0, -dist) : 0
            let qOvershoot: CGFloat = overshoot > 64 ? (overshoot / 16).rounded() * 16 : 0
            let metrics = ChatScrollMetrics(
                quantizedDistanceFromBottom: qDist,
                quantizedOffsetY: qOffsetY,
                quantizedOffsetFromTop: qOffsetFromTop,
                viewportHeight: (vh / 2).rounded() * 2,
                contentHeight: (ch / 4).rounded() * 4,
                overshoot: qOvershoot
            )
            guard metrics != lastEmittedScrollMetrics else { return }
            lastEmittedScrollMetrics = metrics
            onScrollMetricsChange(metrics)
        }

        func detach() {
            stopAllAnimations()
            cancelLegacyScrollIdleCheck()
            cancelExternalScrollTracking()
            isEntryPinScheduled = false
            isAnchorApplyScheduled = false
            isBottomLayoutScheduled = false
            isInSyncLayoutMutation = false
            clearImmediateBottomSnap()
            syncOffsetCircuitBreaker.reset()
            lastObservedAdjustedInsets = .zero
            lastObservedOffsetY = nil
            lastObservedOffsetContentHeight = 0
            lastObservedOffsetBoundsHeight = 0
            lastObservedOffsetInsets = .zero
            lastGeometryChangeAt = 0
            lastEmittedScrollMetrics = nil
            contentOffsetObservation?.invalidate()
            contentOffsetObservation = nil
            contentSizeObservation?.invalidate()
            contentSizeObservation = nil
            boundsObservation?.invalidate()
            boundsObservation = nil
            if let sv = scrollView {
                sv.panGestureRecognizer.removeTarget(self, action: #selector(handlePanGesture(_:)))
                if let revealPan = timestampRevealPan {
                    sv.removeGestureRecognizer(revealPan)
                }
                if scrollHUD.underlyingScrollView === sv {
                    scrollHUD.underlyingScrollView = nil
                }
            }
            timestampRevealPan = nil
            scrollHUD.timestampReveal.reset()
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
            pendingBoundsPinInheritedDuration = 0
        }

        func stopAllAnimations() {
            stopFollowAnimation()
            cancelPendingBoundsPin()
        }

        /// 同帧原子贴底（无动画、零跳变）：用于入口对齐、宽窄屏切换等非流式校准。
        @discardableResult
        func snapToBottomImmediately(fromSyncLayoutOrKVO: Bool = false) -> Bool {
            guard let sv = scrollView,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !isLeavingInNavigationTransition(for: sv),
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            guard maxY > minY + 1 else { return true }
            stopAllAnimations()
            if abs(sv.contentOffset.y - maxY) >= 0.5 {
                if fromSyncLayoutOrKVO {
                    return applyOffsetYFromSyncLayoutOrKVO(maxY, on: sv) { [weak self] in
                        self?.scheduleEntryBottomPin()
                    }
                }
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
            // If a coalesced bounds-change pin (e.g. keyboard dismiss on send) is already queued for
            // this runloop turn, let that single pin read the fresh liveMaxY instead of canceling it
            // and starting a competing CADisplayLink animation.
            if pendingBoundsPinWorkItem != nil {
                return
            }
            let boundsH = sv.bounds.height
            guard boundsH > 1, sv.contentSize.height > 0 else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - boundsH + sv.adjustedContentInset.bottom)
            guard maxY > minY + 1 else { return }
            guard maxY > sv.contentOffset.y + 0.5 else { return }
            targetOffsetY = maxY
            startFollowAnimationIfNeeded()
        }

        /// 将越界留白收敛或视口变化贴底统一交由单一合批控制器，避免回退至 SwiftUI `proxy.scrollTo` 双向抢滚。
        func coalesceToBottom(allowDecrease: Bool) {
            guard let sv = scrollView,
                  canPin,
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return
            }
            scheduleCoalescedBoundsPin(on: sv, allowDecrease: allowDecrease)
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
                  !isLeavingInNavigationTransition(for: scrollView),
                  hasScrollableContent,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  !scrollView.isTracking,
                  !scrollView.isDragging,
                  !scrollView.isDecelerating,
                  scrollView.contentSize.height > 0 else {
                return
            }

            // 锚定期内视口高度就绪或变化时，只做锚点单步补偿，绝不拉回底部。
            if scrollHUD.entryPhase == .anchoringTarget {
                if newHeight > 1 {
                    schedulePendingAnchorApply()
                }
                return
            }

            let minY = -scrollView.adjustedContentInset.top
            let bottomInset = scrollView.adjustedContentInset.bottom
            let contentH = scrollView.contentSize.height
            let newMaxY = max(minY, contentH - newHeight + bottomInset)
            let currentY = scrollView.contentOffset.y

            // 进场落底稳定期内（含 waitingData 首帧）：延后一拍合并贴底，避免在 bounds KVO / SwiftUI 布局事务内同帧重入。
            if scrollHUD.isAutoFollowing
                && scrollHUD.pendingAnchor == nil
                && (scrollHUD.entryPhase == .waitingData || scrollHUD.entryPhase == .settlingBottom)
                && !scrollHUD.isPacingActive
                && !scrollHUD.hasUserManuallyScrolledThisVisit
                && newHeight > 1 {
                scheduleEntryBottomPin()
                return
            }

            guard canPin, oldHeight > 1, newHeight > 1 else { return }

            let oldMaxY = max(minY, contentH - oldHeight + bottomInset)

            if newHeight < oldHeight - 0.5 {
                // 视口收缩（键盘弹起/增高、多行输入撑高、队列/浮卡/审批卡/附件条/建议回复出现或展开）：
                // 只要用户在底部或紧贴底部，就在当前同一帧立刻同步推进 contentOffset 到 newMaxY，
                // 彻底消除「浮卡先盖住消息，聊天内容再滞后慢慢顶上来」的脱节感。
                guard newMaxY > minY + 1 else { return }
                let distBeforeShrink = (oldMaxY <= minY + 1) ? 0 : (oldMaxY - currentY)
                let wasNearBottomBeforeShrink = (oldMaxY <= minY + 1)
                    || distBeforeShrink <= 96

                let shouldPin = scrollHUD.isAutoFollowing
                    || scrollHUD.isKeyboardPinningBottom
                    || (wasNearBottomBeforeShrink && scrollHUD.includesTail && scrollHUD.readingAnchor == nil)
                guard shouldPin else { return }
                guard newMaxY > currentY + 0.5 else { return }

                scrollHUD.enterFollowingBottom(clearEntrySettle: true)
                if !scrollHUD.isNearBottom {
                    DispatchQueue.main.async { [weak self] in
                        guard let self, self.scrollHUD.isAutoFollowing else { return }
                        if !self.scrollHUD.isNearBottom {
                            self.scrollHUD.isNearBottom = true
                        }
                    }
                }
                stopAllAnimations()
                // Always defer contentOffset mutation out of the bounds KVO / SwiftUI layout transaction
                // to prevent synchronous `<OnScrollGeometryChange Modifier>` re-entrancy freezes on iOS 26.
                let inheritedDur = UIView.inheritedAnimationDuration
                scheduleCoalescedBoundsPin(on: scrollView, allowDecrease: false, inheritedDuration: inheritedDur)
                return
            } else if newHeight > oldHeight + 0.5 {
                // 视口扩张（键盘收起、队列/浮卡折叠或消失、附件移除）：
                // 只要 currentY 超过 newMaxY（底部出现无效越界留白），无论是否处于自动跟底态，
                // 都必须收敛回 newMaxY，彻底消除「收起队列后消息悬在半空留下大片黑区」的脱节问题。
                let isOverscrolledPastBottom = currentY > newMaxY + 0.5
                guard isOverscrolledPastBottom || (scrollHUD.isAutoFollowing && abs(currentY - newMaxY) > 0.5) else { return }
                stopAllAnimations()
                let inheritedDur = UIView.inheritedAnimationDuration
                scheduleCoalescedBoundsPin(on: scrollView, allowDecrease: true, inheritedDuration: inheritedDur)
                return
            }
        }

        private func scheduleCoalescedBoundsPin(
            on scrollView: UIScrollView,
            allowDecrease: Bool,
            inheritedDuration: Double = 0
        ) {
            stopFollowAnimation()
            pendingBoundsPinWorkItem?.cancel()
            pendingBoundsPinAllowsDecrease = pendingBoundsPinAllowsDecrease || allowDecrease
            if inheritedDuration > pendingBoundsPinInheritedDuration {
                pendingBoundsPinInheritedDuration = inheritedDuration
            }

            let work = DispatchWorkItem { [weak self, weak scrollView] in
                guard let self, let sv = scrollView else { return }
                let canDecrease = self.pendingBoundsPinAllowsDecrease
                let capturedInheritedDur = self.pendingBoundsPinInheritedDuration
                self.pendingBoundsPinWorkItem = nil
                self.pendingBoundsPinAllowsDecrease = false
                self.pendingBoundsPinInheritedDuration = 0

                guard self.canPin,
                      self.hasScrollableContent,
                      !self.preserveScrollOnReturn,
                      !self.scrollHUD.isUserDragging,
                      !sv.isTracking,
                      !sv.isDragging,
                      !sv.isDecelerating,
                      sv.bounds.height > 1,
                      sv.contentSize.height > 0 else {
                    return
                }

                let liveMinY = -sv.adjustedContentInset.top
                let liveMaxY = max(liveMinY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
                let currentY = sv.contentOffset.y
                let isOverscrolledPastBottom = canDecrease && currentY > liveMaxY + 0.5
                guard isOverscrolledPastBottom || self.scrollHUD.isAutoFollowing || self.scrollHUD.isKeyboardPinningBottom else {
                    return
                }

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
                } else if capturedInheritedDur > 0.001 {
                    duration = max(capturedInheritedDur, 0.18)
                    curveOptions = .curveEaseOut
                } else if isRecentCardToggle {
                    duration = 0.28
                    curveOptions = .curveEaseOut
                } else {
                    duration = 0.22
                    curveOptions = .curveEaseOut
                }

                self.animateOffsetY(liveMaxY, duration: duration, options: curveOptions, on: sv)

            }
            pendingBoundsPinWorkItem = work
            DispatchQueue.main.async(execute: work)
        }

        func cancelLegacyScrollIdleCheck() {
            legacyScrollIdleWorkItem?.cancel()
            legacyScrollIdleWorkItem = nil
        }

        private func handleExternalScrollOffsetChange(
            _ decision: ChatExternalOffsetChangeDecision,
            on sv: UIScrollView,
            now: CFTimeInterval
        ) {
            let wasActive = isExternalScrollActive
            isExternalScrollActive = true
            lastExternalScrollTickAt = now
            clearImmediateBottomSnap()
            syncOffsetCircuitBreaker.reset()
            stopAllAnimations()
            cancelLegacyScrollIdleCheck()
            scrollHUD.readingAnchor = nil
            scrollHUD.pendingRefillCompensation = nil
            scrollHUD.isScrollMoving = true
            scrollHUD.markUserManualControl()
            if scrollHUD.lockedTurnIndex != nil {
                scrollHUD.lockedTurnIndex = nil
            }
            if !wasActive {
                onUserTouchScrollBegan()
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            switch decision {
            case .externalScrollUp:
                if maxY > minY + 1 {
                    interruptFollowFromUserGesture()
                }
            case .externalScrollDown:
                scrollHUD.wasScrollingDownward = true
            case .continueExternalScroll, .ignore:
                break
            }
            scheduleExternalScrollIdleCheck()
        }

        private func scheduleExternalScrollIdleCheck() {
            externalScrollIdleWorkItem?.cancel()
            let work = DispatchWorkItem { [weak self] in
                guard let self else { return }
                self.externalScrollIdleWorkItem = nil
                guard self.isExternalScrollActive else { return }
                guard let sv = self.scrollView, sv.window != nil else {
                    self.isExternalScrollActive = false
                    return
                }
                if sv.isDragging || sv.isTracking || sv.isDecelerating || self.isAnimatingFollow {
                    self.isExternalScrollActive = false
                    return
                }
                let elapsed = CACurrentMediaTime() - self.lastExternalScrollTickAt
                if elapsed < ChatScrollBottomPolicy.externalScrollIdleSettleDelay * 0.8 {
                    self.scheduleExternalScrollIdleCheck()
                    return
                }
                self.isExternalScrollActive = false
                self.scrollHUD.isUserDragging = false
                self.scrollHUD.isScrollMoving = false
                self.onLegacyScrollIdle?()
            }
            externalScrollIdleWorkItem = work
            DispatchQueue.main.asyncAfter(
                deadline: .now() + ChatScrollBottomPolicy.externalScrollIdleSettleDelay,
                execute: work
            )
        }

        private func handleLegacyScrollOffsetChanged(for sv: UIScrollView) {
            if #available(iOS 18.0, *) { return }
            guard !isApplyingOffset else { return }
            if sv.isDecelerating {
                scrollHUD.isScrollMoving = true
            }
            if !isAnimatingFollow {
                scheduleLegacyScrollIdleCheck()
            }
        }

        private func scheduleLegacyScrollIdleCheck() {
            if #available(iOS 18.0, *) { return }
            legacyScrollIdleWorkItem?.cancel()
            let work = DispatchWorkItem { [weak self] in
                guard let self else { return }
                self.legacyScrollIdleWorkItem = nil
                guard let sv = self.scrollView, sv.window != nil else { return }
                if sv.isDragging || sv.isTracking || sv.isDecelerating || self.isAnimatingFollow {
                    if sv.isDecelerating {
                        self.scheduleLegacyScrollIdleCheck()
                    }
                    return
                }
                self.scrollHUD.isUserDragging = false
                self.scrollHUD.isScrollMoving = false
                self.onLegacyScrollIdle?()
            }
            legacyScrollIdleWorkItem = work
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.12, execute: work)
        }

        @objc private func handlePanGesture(_ gesture: UIPanGestureRecognizer) {
            guard let sv = scrollView else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let canScrollVertically = maxY > minY + 1
            switch gesture.state {
            case .began:
                // 手指刚触屏拖动：立即中止一切程序化追底与进场定位，绝对不和手指抢方向盘
                clearImmediateBottomSnap()
                syncOffsetCircuitBreaker.reset()
                stopAllAnimations()
                cancelLegacyScrollIdleCheck()
                cancelExternalScrollTracking()
                scrollHUD.markUserManualControl()
                scrollHUD.isUserDragging = true
                if #available(iOS 18.0, *) {} else {
                    scrollHUD.isScrollMoving = true
                }
                if scrollHUD.lockedTurnIndex != nil {
                    scrollHUD.lockedTurnIndex = nil
                }
                onUserTouchScrollBegan()
            case .changed:
                if #available(iOS 18.0, *) {} else {
                    cancelLegacyScrollIdleCheck()
                    scrollHUD.isScrollMoving = true
                }
                let translationY = gesture.translation(in: sv).y
                if abs(translationY) > 4, scrollHUD.pendingRefillCompensation?.didCompensateRefill == true {
                    scrollHUD.pendingRefillCompensation = nil
                }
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
                scheduleLegacyScrollIdleCheck()
            default:
                break
            }
        }

        private func handleContentSizeChange(scrollView: UIScrollView, oldSize: CGSize, newSize: CGSize) {
            guard !isApplyingOffset, !isInSyncLayoutMutation else { return }
            guard hasScrollableContent,
                  !preserveScrollOnReturn,
                  !isLeavingInNavigationTransition(for: scrollView) else { return }

            alignReadingPosition(fromSyncLayoutOrKVO: true)
            scheduleReadingAlignment()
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

            // 锚定期内：仅负责维持锚点精确对齐，绝不进入跟底分支。
            if scrollHUD.entryPhase == .anchoringTarget {
                stopFollowAnimation()
                if !scrollHUD.isUserDragging && !scrollView.isTracking && !scrollView.isDecelerating {
                    schedulePendingAnchorApply()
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

            // 0. 首帧精简窗口扩充为完整窗口或进场落底期的同帧原子贴底（先于 Core Animation 合成，杜绝 1 帧闪跳）。
            //    严禁在首次 `newH > oldH` 时提前撤防：长对话扩窗后 Markdown/代码块/折叠卡/图片常分多轮收敛，
            //    且 iOS 26 HostingScrollView 可能在布局尾声回写旧 contentOffset，须由时间窗 + 触摸即撤防统一兜底。
            if isImmediateBottomSnapArmed
                && scrollHUD.isAutoFollowing
                && scrollHUD.pendingAnchor == nil
                && !scrollHUD.isPacingActive
                && !scrollHUD.isKeyboardPinningBottom
                && !hasPendingBoundsPin
                && !scrollHUD.hasUserManuallyScrolledThisVisit {
                if newMaxY > minY + 1 && abs(scrollView.contentOffset.y - newMaxY) >= 0.5 {
                    stopAllAnimations()
                    _ = applyOffsetYFromSyncLayoutOrKVO(newMaxY, on: scrollView) { [weak self] in
                        self?.scheduleEntryBottomPin()
                    }
                }
                scheduleEntryBottomPin()
                return
            }

            // 1. 进场落底稳定期（含 waitingData 首帧且非逐字流式播放）：延后一拍合并贴底，
            //    避免在 contentSize KVO（SwiftUI 活跃布局事务）内同步写 contentOffset 触发 OnScrollGeometryChange 同帧重入。
            if (scrollHUD.entryPhase == .waitingData || scrollHUD.entryPhase == .settlingBottom)
                && scrollHUD.pendingAnchor == nil
                && !scrollHUD.isPacingActive
                && !scrollHUD.hasUserManuallyScrolledThisVisit {
                scheduleEntryBottomPin()
                return
            }

            guard canPin else { return }

            // 若当前 runloop 已有视口伸缩动画排队，让它统一读取最新 liveMaxY，避免双动画争抢
            if pendingBoundsPinWorkItem != nil {
                return
            }

            // Outside token streaming a size change is a layout correction. Don't
            // animate through old content when an image or embed finishes loading.
            if !scrollHUD.isPacingActive || newH < oldH {
                scheduleBottomLayoutAlignment()
                return
            }

            // 2. 当前活跃回复逐字增长。
            //    只要仍处于自动跟底态且未被用户打断，无论增长幅度多大都严格追底。
            if newH > oldH + 0.5 {
                guard newMaxY > minY + 1 else { return }
                guard newMaxY > currentY + 0.5 else { return }
                targetOffsetY = max(targetOffsetY, newMaxY)
                startFollowAnimationIfNeeded()
                return
            }

        }

        private func scheduleBottomLayoutAlignment() {
            guard !isBottomLayoutScheduled else { return }
            isBottomLayoutScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isBottomLayoutScheduled = false
                guard let sv = self.scrollView, self.scrollHUD.bottomPinner === self,
                      self.scrollHUD.isAutoFollowing, !self.scrollHUD.isScrollMoving,
                      !sv.isDecelerating, !self.hasPendingBoundsPin else { return }
                _ = self.snapToBottomImmediately()
            }
        }

        private final class WeakDisplayLinkProxy: NSObject {
            weak var owner: Coordinator?
            init(_ owner: Coordinator) { self.owner = owner }
            @objc func stepFollow(_ link: CADisplayLink) {
                if let owner {
                    MainActor.assumeIsolated {
                        owner.stepFollow(link)
                    }
                } else {
                    link.invalidate()
                }
            }
        }

        deinit {
            displayLink?.invalidate()
            legacyScrollIdleWorkItem?.cancel()
            externalScrollIdleWorkItem?.cancel()
        }

        private func startFollowAnimationIfNeeded() {
            guard displayLink == nil else { return }
            let proxy = WeakDisplayLinkProxy(self)
            let link = CADisplayLink(target: proxy, selector: #selector(WeakDisplayLinkProxy.stepFollow(_:)))
            if #available(iOS 15.0, *) {
                link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 120, preferred: 120)
            }
            lastTickTimestamp = 0
            link.add(to: .main, forMode: .common)
            displayLink = link
        }

        private func stepFollow(_ link: CADisplayLink) {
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

            // 帧率无关指数平滑阻尼（时间常数 115ms）：新步骤与新消息出现时丝滑上推而非终端式硬跳
            let nextY: CGFloat
            if remaining <= 0.8 {
                nextY = liveMaxY
            } else {
                let alpha = CGFloat(1.0 - exp(-dt / 0.115))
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
            guard !sv.isDecelerating, !sv.isDragging, !sv.isTracking else { return }
            scrollHUD.markAnimatedProgrammaticScroll(duration: duration)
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
        func applyClampedOffsetY(
            _ rawY: CGFloat,
            fromSyncLayoutOrKVO: Bool = false,
            allowAsyncFallbackOnTrip: Bool = true,
            relinquishAnchorIdOnTrip: String? = nil
        ) -> Bool {
            guard let sv = scrollView,
                  !preserveScrollOnReturn,
                  !isLeavingInNavigationTransition(for: sv),
                  !scrollHUD.isUserDragging,
                  !sv.isTracking,
                  !sv.isDragging,
                  !sv.isDecelerating,
                  sv.bounds.height > 1,
                  sv.contentSize.height > 0 else {
                return false
            }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            let clamped = min(max(rawY, minY), maxY)
            stopAllAnimations()
            if abs(sv.contentOffset.y - clamped) >= 0.5 {
                if fromSyncLayoutOrKVO {
                    return applyOffsetYFromSyncLayoutOrKVO(clamped, on: sv) { [weak self] in
                        guard let self else { return }
                        if let anchorId = relinquishAnchorIdOnTrip,
                           self.scrollHUD.readingAnchor?.messageId == anchorId {
                            self.scrollHUD.readingAnchor = nil
                        }
                        if allowAsyncFallbackOnTrip {
                            self.scheduleReadingAlignment()
                        }
                    }
                }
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

        // MARK: - iMessage-style Left-Swipe Timestamp Reveal Gesture

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard gestureRecognizer === timestampRevealPan,
                  let pan = gestureRecognizer as? UIPanGestureRecognizer,
                  let sv = scrollView else {
                return true
            }
            // Protect iOS interactive edge pop-back gesture on the leading 44pt edge and extreme trailing 16pt edge.
            let locInSelf = pan.location(in: sv)
            let locInWindow = sv.convert(locInSelf, to: sv.window)
            if locInWindow.x < 44 {
                return false
            }
            if let winWidth = sv.window?.bounds.width, winWidth > 0, locInWindow.x > winWidth - 16 {
                return false
            }
            // Only claim clearly horizontal leftward drags so vertical 120Hz scrolling is never delayed.
            let velocity = pan.velocity(in: sv)
            guard velocity.x < -18, abs(velocity.x) > abs(velocity.y) * 1.4 else {
                return false
            }
            // Never steal drags that originate inside a horizontally scrollable subview (code blocks, tables, image rows).
            var hit = sv.hitTest(locInSelf, with: nil)
            while let cur = hit, cur !== sv {
                if let innerSV = cur as? UIScrollView,
                   innerSV.isScrollEnabled,
                   innerSV.contentSize.width > innerSV.bounds.width + 2 {
                    return false
                }
                hit = cur.superview
            }
            return true
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            if gestureRecognizer === timestampRevealPan || otherGestureRecognizer === timestampRevealPan {
                return false
            }
            return false
        }

        @objc private func handleTimestampSwipePan(_ pan: UIPanGestureRecognizer) {
            guard let sv = scrollView else { return }
            let maxReveal = MessageTimestampRevealState.maxReveal
            let overscrollCap = MessageTimestampRevealState.overscrollCap
            switch pan.state {
            case .began, .changed:
                let dx = max(0, -pan.translation(in: sv).x)
                let clamped: CGFloat
                if dx <= maxReveal {
                    clamped = dx
                } else {
                    clamped = maxReveal + overscrollCap * (1.0 - exp(-(dx - maxReveal) / 28.0))
                }
                scrollHUD.timestampReveal.isDragging = true
                scrollHUD.timestampReveal.dragOffset = clamped
            case .ended, .cancelled, .failed:
                scrollHUD.timestampReveal.isDragging = false
                withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                    scrollHUD.timestampReveal.dragOffset = 0
                }
            default:
                break
            }
        }
    }
}

struct ChatScrollMetrics: Equatable {
    let quantizedDistanceFromBottom: CGFloat
    let quantizedOffsetY: CGFloat
    let quantizedOffsetFromTop: CGFloat
    let viewportHeight: CGFloat
    let contentHeight: CGFloat
    let overshoot: CGFloat
}

struct ChatReadingRow {
    let messageId: String
    weak var hud: ChatScrollHUDState?
}

extension EnvironmentValues {
    @Entry var chatReadingRow: ChatReadingRow? = nil
}

/// Only dynamic blocks need a marker. Keep the same UIKit coordinate system as
/// the row probes, without registering every paragraph of a long reply.
struct ChatMediaFrameProbe: UIViewRepresentable {
    let row: ChatReadingRow
    let blockID: String

    func makeUIView(context: Context) -> Marker {
        let marker = Marker()
        marker.isUserInteractionEnabled = false
        return marker
    }

    func updateUIView(_ marker: Marker, context: Context) {
        if marker.hud !== row.hud {
            marker.hud?.mediaProbes.remove(marker)
            marker.hud = row.hud
            row.hud?.mediaProbes.add(marker)
        }
        marker.messageId = row.messageId
        marker.blockID = blockID
    }

    static func dismantleUIView(_ marker: Marker, coordinator: ()) {
        marker.hud?.mediaProbes.remove(marker)
    }

    final class Marker: UIView {
        weak var hud: ChatScrollHUDState?
        var messageId = ""
        var blockID = ""

        func bottom(in sv: UIScrollView) -> CGFloat? {
            guard window != nil, bounds.height > 0, isDescendant(of: sv) else { return nil }
            return convert(bounds, to: sv).maxY
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            if let hud, hud.readingAnchor?.messageId == messageId,
               hud.readingAnchor?.mediaAnchor?.blockID == blockID {
                hud.bottomPinner?.scheduleReadingAlignment()
            }
        }
    }
}

/// 零 SwiftUI AttributeGraph 几何开销的消息行位置探针：
/// 替代挂在每条 `LazyVStack` 消息行上的 `.onGeometryChange(for: RowVerticalSpan.self)`，
/// 杜绝 `proxy.scrollTo` 书签落位与多行并发测高时触发 SwiftUI `Geometry action is cycling between duplicate values.`。
struct ChatRowFrameProbe: UIViewRepresentable {
    let messageId: String
    let scrollHUD: ChatScrollHUDState
    let onPendingAnchorReady: (RowVerticalSpan) -> Void

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.messageId = messageId
        view.scrollHUD = scrollHUD
        view.onPendingAnchorReady = onPendingAnchorReady
        return view
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        if uiView.messageId != messageId {
            uiView.unregister()
            uiView.messageId = messageId
        }
        uiView.scrollHUD = scrollHUD
        uiView.onPendingAnchorReady = onPendingAnchorReady
        uiView.registerAndNotifyAnchorIfNeeded()
    }

    static func dismantleUIView(_ uiView: ProbeView, coordinator: ()) {
        uiView.unregister()
    }

    final class ProbeView: UIView {
        var messageId: String = ""
        weak var scrollHUD: ChatScrollHUDState?
        var onPendingAnchorReady: ((RowVerticalSpan) -> Void)?
        private var isAnchorNotifyScheduled = false

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                registerAndNotifyAnchorIfNeeded()
            } else {
                unregister()
            }
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            if window != nil {
                registerAndNotifyAnchorIfNeeded(allowSyncAlignment: true)
            }
        }

        func registerAndNotifyAnchorIfNeeded(allowSyncAlignment: Bool = false) {
            guard window != nil, !messageId.isEmpty, let hud = scrollHUD else { return }
            if hud.rowProbeViews[messageId]?.view !== self {
                hud.rowProbeViews[messageId] = WeakUIViewBox(self)
            }
            if hud.layoutAnchor?.messageId == messageId || hud.pendingRefillCompensation?.anchor.messageId == messageId {
                if allowSyncAlignment && !hud.isPoppingBack {
                    hud.bottomPinner?.alignReadingPosition(fromSyncLayoutOrKVO: true)
                }
                hud.bottomPinner?.scheduleReadingAlignment()
            }
            guard hud.entryPhase == .anchoringTarget,
                  hud.pendingAnchor?.messageId == messageId,
                  !hud.hasUserManuallyScrolledThisVisit,
                  !isAnchorNotifyScheduled else {
                return
            }
            isAnchorNotifyScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isAnchorNotifyScheduled = false
                guard self.window != nil,
                      let hud = self.scrollHUD,
                      hud.entryPhase == .anchoringTarget,
                      hud.pendingAnchor?.messageId == self.messageId,
                      !hud.hasUserManuallyScrolledThisVisit,
                      let span = hud.liveRowSpan(for: self.messageId) else {
                    return
                }
                self.onPendingAnchorReady?(span)
            }
        }

        func unregister() {
            guard !messageId.isEmpty, let hud = scrollHUD else { return }
            if hud.rowProbeViews[messageId]?.view === self {
                hud.rowProbeViews.removeValue(forKey: messageId)
            }
        }
    }
}

// MARK: - Sticky Top Collapse Tracker for Expanded Tool / Thinking Blocks

struct ChatStickyCollapseEntry: Equatable {
    let id: String
    let title: String
    let scrollAnchorID: String?
    let depth: Int
    let minY: CGFloat
    let maxY: CGFloat
    let onCollapse: () -> Void

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.id == rhs.id && lhs.title == rhs.title && lhs.depth == rhs.depth
    }
}

@Observable
@MainActor
final class ChatStickyCollapseTracker {
    @ObservationIgnored private var entries: [String: ChatStickyCollapseEntry] = [:]
    @ObservationIgnored private var isRecomputeScheduled: Bool = false
    /// Unified fast-collapse hook provided by `ChatView` so both the top sticky pill and
    /// tapping directly inside a collapsible long-prompt bubble clear `readingAnchor`,
    /// dismiss the sticky pill synchronously, and run collapse + top-anchor alignment
    /// inside one single crisp animation transaction.
    @ObservationIgnored var onRequestFastCollapse: ((_ stickyID: String, _ scrollAnchorID: String?, _ forceScrollToTop: Bool, _ collapseMutation: @escaping () -> Void) -> Void)? = nil
    private(set) var activeEntry: ChatStickyCollapseEntry? = nil

    func isPinned(id: String) -> Bool {
        entries[id] != nil
    }

    func update(
        id: String,
        title: String,
        scrollAnchorID: String?,
        depth: Int,
        rectInViewport: CGRect,
        onCollapse: @escaping () -> Void
    ) {
        let shouldPin = rectInViewport.height > 72
            && rectInViewport.minY < -8
            && rectInViewport.maxY > 56
        if shouldPin {
            let nextEntry = ChatStickyCollapseEntry(
                id: id,
                title: title,
                scrollAnchorID: scrollAnchorID,
                depth: depth,
                minY: rectInViewport.minY,
                maxY: rectInViewport.maxY,
                onCollapse: onCollapse
            )
            let previous = entries[id]
            entries[id] = nextEntry
            if previous != nil && entries.count == 1 && previous == nextEntry {
                return
            }
        } else if entries.removeValue(forKey: id) == nil {
            return
        }
        scheduleRecomputeActive()
    }

    func remove(id: String) {
        guard entries.removeValue(forKey: id) != nil else { return }
        scheduleRecomputeActive()
    }

    /// Synchronously removes `id` and updates `activeEntry` on user-triggered taps
    /// (outside view-update / geometry callbacks) so the floating pill dismisses with 0-frame delay.
    func removeImmediately(id: String) {
        guard entries.removeValue(forKey: id) != nil else { return }
        isRecomputeScheduled = false
        recomputeActive()
    }

    func reset() {
        isRecomputeScheduled = false
        onRequestFastCollapse = nil
        guard !entries.isEmpty || activeEntry != nil else { return }
        entries.removeAll()
        activeEntry = nil
    }

    private func scheduleRecomputeActive() {
        guard !isRecomputeScheduled else { return }
        isRecomputeScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.isRecomputeScheduled = false
            self.recomputeActive()
        }
    }

    private func recomputeActive() {
        let next = entries.values.max { lhs, rhs in
            if lhs.depth != rhs.depth { return lhs.depth < rhs.depth }
            return lhs.minY < rhs.minY
        }
        if activeEntry != next {
            activeEntry = next
        }
    }
}

private struct ChatStickyCollapseTrackerKey: EnvironmentKey {
    static let defaultValue: ChatStickyCollapseTracker? = nil
}

extension EnvironmentValues {
    var chatStickyCollapseTracker: ChatStickyCollapseTracker? {
        get { self[ChatStickyCollapseTrackerKey.self] }
        set { self[ChatStickyCollapseTrackerKey.self] = newValue }
    }
}

private nonisolated struct StickyCollapsibleGeometry: Equatable, Sendable {
    let shouldPin: Bool
    let quantizedMinY: CGFloat
}

struct ChatStickyCollapsibleModifier: ViewModifier {
    @Environment(\.chatStickyCollapseTracker) private var tracker
    let id: String
    let title: String
    let scrollAnchorID: String?
    let depth: Int
    let isExpanded: Bool
    let onCollapse: () -> Void

    func body(content: Content) -> some View {
        // Keep `content` in a single invariant structural identity so toggling `isExpanded`
        // NEVER destroys/recreates child `@State` or cross-fades `AccordionRevealContainer`.
        content
            .background {
                if isExpanded {
                    Color.clear
                        .allowsHitTesting(false)
                        .onGeometryChange(for: StickyCollapsibleGeometry.self) { proxy in
                            let rect = proxy.frame(in: .named("ChatScrollViewportSpace"))
                            let shouldPin = rect.height > 72
                                && rect.minY < -8
                                && rect.maxY > 56
                            guard shouldPin else {
                                return StickyCollapsibleGeometry(shouldPin: false, quantizedMinY: 0)
                            }
                            return StickyCollapsibleGeometry(
                                shouldPin: true,
                                quantizedMinY: min(-12, (rect.minY / 32).rounded() * 32)
                            )
                        } action: { geom in
                            if geom.shouldPin {
                                tracker?.update(
                                    id: id,
                                    title: title,
                                    scrollAnchorID: scrollAnchorID,
                                    depth: depth,
                                    rectInViewport: CGRect(
                                        x: 0,
                                        y: geom.quantizedMinY,
                                        width: 100,
                                        height: max(80, 64 - geom.quantizedMinY)
                                    ),
                                    onCollapse: onCollapse
                                )
                            } else {
                                tracker?.remove(id: id)
                            }
                        }
                }
            }
            .onChange(of: isExpanded) { _, expanded in
                if !expanded {
                    tracker?.remove(id: id)
                }
            }
            .onDisappear {
                tracker?.remove(id: id)
            }
    }
}

extension View {
    func chatStickyCollapsible(
        id: String,
        title: String,
        scrollAnchorID: String? = nil,
        depth: Int = 0,
        isExpanded: Bool,
        onCollapse: @escaping () -> Void
    ) -> some View {
        modifier(ChatStickyCollapsibleModifier(
            id: id,
            title: title,
            scrollAnchorID: scrollAnchorID,
            depth: depth,
            isExpanded: isExpanded,
            onCollapse: onCollapse
        ))
    }
}

/// 隔离观察 `ChatStickyCollapseTracker` 的顶部悬浮收起条：
/// 当展开的工具批次或长终端输出顶部滚出视口时自动悬浮在顶部，点击一键折叠并平滑回到该块起点。
struct ChatStickyCollapseBarView: View {
    let tracker: ChatStickyCollapseTracker
    var topOffset: CGFloat = 0
    var isSuppressed: Bool = false
    var suppressingExpandedState: ChatExpandedComposerState? = nil
    let onTapCollapse: (ChatStickyCollapseEntry) -> Void

    var body: some View {
        if !isSuppressed, !(suppressingExpandedState?.isExpanded ?? false), let entry = tracker.activeEntry {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onTapCollapse(entry)
            } label: {
                HStack(spacing: 7) {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 10.5, weight: .bold))
                        .foregroundStyle(.secondary)
                    Text(entry.title)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(.primary.opacity(0.92))
                        .lineLimit(1)
                        .truncationMode(.tail)
                    Spacer(minLength: 4)
                    Text(String(localized: "收起"))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.indigo)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)
                        .background(Color.indigo.opacity(0.12), in: Capsule())
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 7)
                .background(.ultraThinMaterial, in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                )
                .shadow(color: Color.black.opacity(0.14), radius: 8, x: 0, y: 3)
                .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .padding(.horizontal, 14)
            .padding(.top, 6 + topOffset)
            .transition(.move(edge: .top).combined(with: .opacity))
            .animation(.snappy(duration: 0.2), value: entry)
            .animation(.snappy(duration: 0.2), value: topOffset)
        }
    }
}
