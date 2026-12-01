import SwiftUI
import PhotosUI
import AVFoundation

extension ChatView {
    func scheduleAutoFocus(delay: Double = 0.45) {
        guard !hasAutoFocused else { return }
        autoFocusTask?.cancel()
        autoFocusTask = Task { @MainActor in
            if delay > 0 {
                try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
            }
            guard !Task.isCancelled, isViewAppeared, !hasAutoFocused, viewModel.messages.isEmpty, viewModel.pendingInteraction == nil else { return }
            hasAutoFocused = true
            isInputFocused = true
        }
    }

    /// 返回当前实际渲染在 ScrollView 内的消息切片（分支会话折叠共享前文时仅包含分支内消息）。
    var visibleRenderedMessages: [ChatMessage] {
        guard let origin = viewModel.branchOrigin,
              origin.forkStepIndex >= 0,
              !showSharedBranchContext else {
            return viewModel.messages
        }
        let branchStepOf: (ChatMessage) -> Int? = { msg in
            if let si = msg.effectiveStepIndex { return si }
            if let toolStep = msg.toolDetails?.compactMap(\.stepIndex).max() { return toolStep }
            if let anchor = msg.stepPlan?.anchorStepIndex { return anchor }
            return nil
        }
        var firstBranchIdx: Int? = nil
        var lastSharedIdx: Int? = nil
        for (idx, msg) in viewModel.messages.enumerated() {
            guard let si = branchStepOf(msg) else { continue }
            if si > origin.forkStepIndex {
                if firstBranchIdx == nil { firstBranchIdx = idx }
            } else {
                lastSharedIdx = idx
            }
        }
        if let split = firstBranchIdx {
            return Array(viewModel.messages[split...])
        }
        if let lastShared = lastSharedIdx {
            return Array(viewModel.messages[(lastShared + 1)...])
        }
        return viewModel.messages
    }

    /// 统一进场滚动目标解析（严格执行规则 1~4 及边界 1~4）：
    /// 1. 运行中 / 流式输出（规则 2）→ 最底部
    /// 2. 本机从未点开过（规则 1）→ 最底部
    /// 3. 本机访问过 + 后台产生新未读回复且最后非用户消息（规则 3，优先级高于规则 4）→ 最后一条用户消息顶部（尾窗截断时降级最后一条 Agent 结论，绝不跳到窗口第一条）
    /// 4. 本机访问过 + 无新回复 + 有非底部阅读书签且锚点仍在列表内（规则 4）→ 恢复上次离开时的消息锚点与偏移
    /// 5. 默认兜底 → 最底部
    func resolveEntryScrollTarget() -> ChatEntryScrollTarget {
        let rendered = visibleRenderedMessages
        guard !rendered.isEmpty else { return .bottom }

        // 规则 2：后台仍在运行或流式输出时，一律贴底看实时进度
        let isActivelyRunning = viewModel.isActivelyRunning || (initialStatus?.isRunning == true)
        if isActivelyRunning {
            return .bottom
        }

        // 规则 1：从未在本机点开过的会话（即便桌面端带未读标），首次进入一律落最底部
        guard hasVisitedLocallyOnEntry else {
            return .bottom
        }

        // 规则 3（优先级高于规则 4）：判断离开后后台是否产生了新的未读回复/待审批/报错
        let currentMaxStep = viewModel.confirmedMaxStepIndex
        let currentLastConfirmedId = viewModel.lastConfirmedMessageId ?? rendered.last?.id
        let hasNewerThanBookmark: Bool = {
            guard let bm = initialBookmark else { return false }
            if bm.lastSeenMaxStep >= 0 && currentMaxStep > bm.lastSeenMaxStep {
                return true
            }
            if let curId = currentLastConfirmedId,
               let seenId = bm.lastSeenLastMessageId,
               curId != seenId,
               viewModel.messages.count > bm.lastSeenMessageCount {
                return true
            }
            return false
        }()
        let hasNewerModThanLocalView: Bool = {
            guard let mod = initialConversation?.lastModified,
                  let viewed = localViewDateOnEntry else { return false }
            return mod > viewed
        }()
        let isActionOrError = (initialStatus?.isError == true)
            || (initialStatus?.needsAction == true)
            || viewModel.hasErrorState
            || viewModel.hasActionState

        let hasUnreadBackgroundReply = initialIsUnread
            || hasNewerThanBookmark
            || (isActionOrError && hasNewerModThanLocalView)

        if hasUnreadBackgroundReply && rendered.last?.sender != .user {
            if let anchorId = viewModel.turnStartAnchorMessageId(in: rendered) {
                return .turnStart(messageId: anchorId)
            }
            return .bottom
        }

        // 规则 4：无新回复时，若上次离开停在手动调整的非底部位置且锚点仍在当前列表中，精确恢复
        if let bm = initialBookmark,
           !bm.wasAtBottom,
           let anchorId = bm.anchorMessageId,
           rendered.contains(where: { $0.id == anchorId }) {
            return .bookmark(
                messageId: anchorId,
                offsetFromTop: bm.offsetFromTop,
                fallbackContentOffsetY: bm.fallbackContentOffsetY
            )
        }

        return .bottom
    }

    /// 当前进场目标是否允许 `ChatScrollBottomPinner` 在稳定期内自动原子贴底。
    var allowsEntryBottomPin: Bool {
        resolveEntryScrollTarget() == .bottom
    }

    /// 离开会话时保存内存级阅读位置书签（规则 4）并在已读完贴底时刷新本地已读时间（规则 2）。
    func saveCurrentScrollBookmarkAndReadState() {
        let cid = viewModel.cascadeId
        guard hasInitiallyAligned,
              !cid.isEmpty,
              !viewModel.isDraftConversation,
              !viewModel.messages.isEmpty else {
            return
        }

        let maxStep = viewModel.confirmedMaxStepIndex
        let msgCount = viewModel.messages.count
        let lastConfirmedId = viewModel.lastConfirmedMessageId ?? viewModel.messages.last?.id

        let distFromBottom = liveDistanceFromBottom()
        let isAtBottomNow = scrollHUD.isAutoFollowing || isScrollContentFitting() || distFromBottom <= 48

        if isAtBottomNow && !viewModel.isActivelyRunning {
            CacheManager.shared.markConversationAsRead(cascadeId: cid)
        }

        if isAtBottomNow {
            ChatScrollBookmarkStore.shared.save(
                ChatScrollBookmark(
                    wasAtBottom: true,
                    anchorMessageId: nil,
                    offsetFromTop: 0,
                    fallbackContentOffsetY: nil,
                    lastSeenMaxStep: maxStep,
                    lastSeenMessageCount: msgCount,
                    lastSeenLastMessageId: lastConfirmedId
                ),
                for: cid
            )
            return
        }

        let sv = scrollHUD.underlyingScrollView
        let liveOffsetY = sv?.contentOffset.y
        let snapOffsetY = scrollHUD.lastGeometrySnapshotOffsetY
        let scrollDelta: CGFloat = {
            if let live = liveOffsetY, let snap = snapOffsetY {
                return live - snap
            }
            return 0
        }()
        let visibleGeos = scrollHUD.lastVisibleMessageGeometries
        let topCandidate = visibleGeos
            .filter { ($0.rawMaxY - scrollDelta) > 8 }
            .min { ($0.rawMinY - scrollDelta) < ($1.rawMinY - scrollDelta) }
            ?? visibleGeos.min { abs($0.rawMinY - scrollDelta) < abs($1.rawMinY - scrollDelta) }

        if let top = topCandidate {
            let exactMinY = top.rawMinY - scrollDelta
            let rowHeight = max(top.rawMaxY - top.rawMinY, 40)
            let vh = currentViewportHeight > 0 ? currentViewportHeight : (sv?.bounds.height ?? 600)
            let clampedOffset = min(max(exactMinY, -rowHeight), vh)
            ChatScrollBookmarkStore.shared.save(
                ChatScrollBookmark(
                    wasAtBottom: false,
                    anchorMessageId: top.id,
                    offsetFromTop: clampedOffset,
                    fallbackContentOffsetY: liveOffsetY,
                    lastSeenMaxStep: maxStep,
                    lastSeenMessageCount: msgCount,
                    lastSeenLastMessageId: lastConfirmedId
                ),
                for: cid
            )
        } else if let fallbackAnchor = scrollHUD.lastKnownVisibleMessageId {
            ChatScrollBookmarkStore.shared.save(
                ChatScrollBookmark(
                    wasAtBottom: false,
                    anchorMessageId: fallbackAnchor,
                    offsetFromTop: 0,
                    fallbackContentOffsetY: liveOffsetY,
                    lastSeenMaxStep: maxStep,
                    lastSeenMessageCount: msgCount,
                    lastSeenLastMessageId: lastConfirmedId
                ),
                for: cid
            )
        }
    }

    func alignMessages(proxy: ScrollViewProxy, animated: Bool = false, allowUpgrade: Bool = false) {
        guard !viewModel.messages.isEmpty else { return }
        guard !preserveScrollOnReturn, !scrollHUD.hasUserManuallyScrolledThisVisit, !scrollHUD.isUserDragging else {
            return
        }
        if hasInitiallyAligned && !allowUpgrade {
            return
        }
        let target = resolveEntryScrollTarget()
        let previousTarget = scrollHUD.activeEntryTarget
        scrollHUD.activeEntryTarget = target
        hasInitiallyAligned = true

        switch target {
        case .bottom:
            scrollHUD.enterFollowingBottom()
            applyBottomEntryAlignment(proxy: proxy, animated: animated)
        case .turnStart(let messageId):
            scrollHUD.enterPinnedToTurnStart()
            let skipIfAlreadyAligned = (previousTarget == target)
            applyAnchoredEntryAlignment(
                targetId: messageId,
                offsetFromTop: 0,
                fallbackContentOffsetY: nil,
                expectedMode: .pinnedToTurnStart,
                proxy: proxy,
                animated: animated,
                skipIfAlreadyAligned: skipIfAlreadyAligned
            )
        case .bookmark(let messageId, let offsetFromTop, let fallbackY):
            scrollHUD.enterUserBrowsing(userInitiated: false)
            let skipIfAlreadyAligned = (previousTarget == target)
            applyAnchoredEntryAlignment(
                targetId: messageId,
                offsetFromTop: offsetFromTop,
                fallbackContentOffsetY: fallbackY,
                expectedMode: .userBrowsing,
                proxy: proxy,
                animated: false,
                skipIfAlreadyAligned: skipIfAlreadyAligned
            )
        }
    }

    private func applyBottomEntryAlignment(proxy: ScrollViewProxy, animated: Bool) {
        scrollToBottom(proxy: proxy, animated: animated)
        scrollHUD.entryAlignTask?.cancel()
        scrollHUD.entryAlignTask = Task { @MainActor in
            // 在首帧排版完成与 350ms NavigationStack 推入转场落定后各核验一次；
            // 若底层 bottomPinner 已经原子贴底（距底 < 0.8pt），scrollToBottom 会直接短路零闪烁；
            // 一旦用户触摸屏幕，hasUserManuallyScrolledThisVisit 立即中止校验。
            for delayNs: UInt64 in [40_000_000, 140_000_000, 380_000_000] {
                try? await Task.sleep(nanoseconds: delayNs)
                guard !Task.isCancelled,
                      !preserveScrollOnReturn,
                      !scrollHUD.hasUserManuallyScrolledThisVisit,
                      !scrollHUD.isUserDragging,
                      scrollHUD.isAutoFollowing else {
                    return
                }
                if useLazyMessagesStack,
                   let lastId = viewModel.messages.last?.id,
                   !scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true) {
                    scrollHUD.markProgrammaticScroll(duration: 0.15)
                    proxy.scrollTo(lastId, anchor: .bottom)
                }
                scrollToBottom(proxy: proxy, animated: false)
            }
        }
    }

    private func isAnchorCurrentlyAligned(
        targetId: String,
        expectedOffsetFromTop: CGFloat,
        fallbackContentOffsetY: CGFloat?
    ) -> Bool {
        let sv = scrollHUD.underlyingScrollView
        if let sv, sv.bounds.height > 1, sv.contentSize.height > 0 {
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            if maxY <= minY + 1 {
                return true
            }
            if let geo = scrollHUD.lastVisibleMessageGeometries.first(where: { $0.id == targetId }) {
                let delta: CGFloat = {
                    if let snap = scrollHUD.lastGeometrySnapshotOffsetY {
                        return sv.contentOffset.y - snap
                    }
                    return 0
                }()
                let liveMinY = geo.rawMinY - delta
                // 若目标已到达底部边界导致无法再往下滚，也视为已对齐
                let hitBottomClamp = (sv.contentOffset.y >= maxY - 1.5) && (liveMinY >= expectedOffsetFromTop - 12)
                if abs(liveMinY - expectedOffsetFromTop) <= 10 || hitBottomClamp {
                    return true
                }
            } else if let fbY = fallbackContentOffsetY, abs(sv.contentOffset.y - fbY) <= 4 {
                return true
            }
        }
        return false
    }

    private func applyAnchoredEntryAlignment(
        targetId: String,
        offsetFromTop: CGFloat,
        fallbackContentOffsetY: CGFloat?,
        expectedMode: ChatScrollMode,
        proxy: ScrollViewProxy,
        animated: Bool,
        skipIfAlreadyAligned: Bool
    ) {
        let executeOnce: (Bool) -> Void = { checkAlreadyAligned in
            guard scrollHUD.mode == expectedMode,
                  !scrollHUD.hasUserManuallyScrolledThisVisit,
                  !scrollHUD.isUserDragging,
                  !preserveScrollOnReturn else {
                return
            }
            if checkAlreadyAligned && isAnchorCurrentlyAligned(
                targetId: targetId,
                expectedOffsetFromTop: offsetFromTop,
                fallbackContentOffsetY: fallbackContentOffsetY
            ) {
                return
            }
            scrollHUD.markProgrammaticScroll(duration: animated ? 0.25 : 0.18)
            if animated {
                withAnimation(.easeOut(duration: 0.22)) {
                    proxy.scrollTo(targetId, anchor: .top)
                }
            } else {
                proxy.scrollTo(targetId, anchor: .top)
            }
            if abs(offsetFromTop) > 1 {
                DispatchQueue.main.async {
                    guard scrollHUD.mode == expectedMode,
                          !scrollHUD.hasUserManuallyScrolledThisVisit,
                          !scrollHUD.isUserDragging,
                          !preserveScrollOnReturn,
                          let sv = scrollHUD.underlyingScrollView,
                          sv.bounds.height > 1,
                          sv.contentSize.height > 0 else {
                        return
                    }
                    let desiredY = sv.contentOffset.y - offsetFromTop
                    _ = scrollHUD.bottomPinner?.applyClampedOffsetY(desiredY)
                }
            }
        }

        executeOnce(skipIfAlreadyAligned)

        scrollHUD.entryAlignTask?.cancel()
        scrollHUD.entryAlignTask = Task { @MainActor in
            for delayNs: UInt64 in [50_000_000, 160_000_000, 380_000_000] {
                try? await Task.sleep(nanoseconds: delayNs)
                guard !Task.isCancelled,
                      scrollHUD.mode == expectedMode,
                      !scrollHUD.hasUserManuallyScrolledThisVisit,
                      !scrollHUD.isUserDragging,
                      !preserveScrollOnReturn else {
                    return
                }
                executeOnce(true)
            }
            // 边界 3：若本轮内容不足一屏（对齐后已自然触底），标记为已贴底且不弹出回底按钮
            if !Task.isCancelled,
               scrollHUD.mode == expectedMode,
               !scrollHUD.hasUserManuallyScrolledThisVisit {
                let dist = liveDistanceFromBottom()
                if isScrollContentFitting() || dist <= 48 {
                    if !scrollHUD.isNearBottom {
                        scrollHUD.isNearBottom = true
                    }
                    hideStepperImmediately()
                } else {
                    if scrollHUD.isNearBottom {
                        scrollHUD.isNearBottom = false
                    }
                }
                updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
            }
        }
    }

    func scrollToTurnStart(proxy: ScrollViewProxy, animated: Bool = true) {
        let rendered = visibleRenderedMessages
        guard let targetId = viewModel.turnStartAnchorMessageId(in: rendered) else {
            scrollHUD.enterFollowingBottom()
            scrollToBottom(proxy: proxy, animated: animated)
            return
        }
        scrollHUD.enterPinnedToTurnStart()
        applyAnchoredEntryAlignment(
            targetId: targetId,
            offsetFromTop: 0,
            fallbackContentOffsetY: nil,
            expectedMode: .pinnedToTurnStart,
            proxy: proxy,
            animated: animated,
            skipIfAlreadyAligned: false
        )
    }

    // MARK: - Keyboard Bottom Pinning

    /// 键盘拉起或增高前（第三方输入法冷启动、候选/语音栏展开等）提前捕获用户是否处于底部附近，
    /// 避免视口刚缩小时被 `onScrollGeometryChange` 抢先翻成 `isNearBottom = false` 而错过贴底。
    func handleKeyboardWillChangeFrame(_ notification: Notification, proxy: ScrollViewProxy) {
        guard isViewAppeared, !isInputExpanded, !viewModel.showMentionPicker, !hasPresentedModalOverlay() else {
            return
        }
        let info = ChatBottomBarLayout.keyboardFrameInfo(from: notification)
        let prevOverlap = scrollHUD.lastKeyboardOverlapHeight
        scrollHUD.lastKeyboardOverlapHeight = info.overlapHeight

        if info.overlapHeight <= 1 {
            scrollHUD.cancelKeyboardBottomPin()
            return
        }

        scrollHUD.keyboardAnimationDuration = info.duration
        scrollHUD.keyboardAnimationOptions = info.animationOptions
        scrollHUD.lastKeyboardFrameEventAt = Date()

        // 键盘新弹出，或高度继续增大（例如第三方输入法二次展开工具/语音条）
        guard info.overlapHeight > prevOverlap + 1 else { return }
        armKeyboardBottomPinIfNearBottom(proxy: proxy, settleDelay: max(info.duration, 0.24) + 0.08)
    }

    /// 键盘完全升起后兜底核验一次：消除第三方键盘 XPC 延迟超过动画时长导致的残留遮挡。
    func handleKeyboardDidShow(proxy: ScrollViewProxy) {
        guard isViewAppeared,
              !isInputExpanded,
              !viewModel.showMentionPicker,
              !hasPresentedModalOverlay(),
              hasInitiallyAligned,
              !preserveScrollOnReturn,
              !scrollHUD.isUserDragging,
              scrollHUD.isKeyboardPinningBottom else {
            return
        }
        if liveDistanceFromBottom() > 2 {
            scrollToBottom(proxy: proxy, animated: true)
        }
    }

    func armKeyboardBottomPinIfNearBottom(proxy: ScrollViewProxy, settleDelay: Double) {
        guard hasInitiallyAligned,
              !preserveScrollOnReturn,
              !scrollHUD.isUserDragging,
              !viewModel.messages.isEmpty || shouldShowThinkingBubble else {
            return
        }

        let isContentFittingNow = isScrollContentFitting()
        let isLastRowReadyNow = scrollHUD.isBottomAnchorMaterialized
            || scrollHUD.isLastRowMaterialized(
                lastMessageId: viewModel.messages.last?.id,
                useLazyStack: useLazyMessagesStack
            )
        let distNow = liveDistanceFromBottom()
        let isNearBottomNow = isContentFittingNow || (isLastRowReadyNow && distNow <= 72)

        let shouldPin = scrollHUD.isAutoFollowing
            || scrollHUD.isKeyboardPinningBottom
            || scrollHUD.isNearBottom
            || isNearBottomNow

        guard shouldPin else { return }

        scrollHUD.isKeyboardPinningBottom = true
        scrollHUD.enterFollowingBottom(clearEntrySettle: true)
        if !scrollHUD.isNearBottom {
            scrollHUD.isNearBottom = true
        }
        hideStepperImmediately()
        scheduleKeyboardBottomSettle(proxy: proxy, delay: settleDelay)
    }

    private func scheduleKeyboardBottomSettle(proxy: ScrollViewProxy, delay: Double) {
        scrollHUD.keyboardScrollSettleTask?.cancel()
        let delayNs = UInt64(max(0.15, delay) * 1_000_000_000)
        scrollHUD.keyboardScrollSettleTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: delayNs)
            guard !Task.isCancelled else { return }
            defer {
                scrollHUD.isKeyboardPinningBottom = false
                scrollHUD.keyboardScrollSettleTask = nil
            }
            guard isViewAppeared,
                  !isInputExpanded,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  scrollHUD.underlyingScrollView?.isDragging != true,
                  scrollHUD.underlyingScrollView?.isTracking != true else {
                return
            }
            if liveDistanceFromBottom() > 2 {
                scrollToBottom(proxy: proxy, animated: true)
            }
        }
    }

    private func hasPresentedModalOverlay() -> Bool {
        if let sv = scrollHUD.underlyingScrollView {
            var responder: UIResponder? = sv
            while let current = responder {
                if let vc = current as? UIViewController, vc.presentedViewController != nil {
                    return true
                }
                responder = current.next
            }
        }
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        let keyWindow = windows.first(where: \.isKeyWindow) ?? windows.first
        return keyWindow?.rootViewController?.presentedViewController != nil
    }

    // MARK: - Unified Bottom Scroll Entry Point

    func scrollToBottom(proxy: ScrollViewProxy, animated: Bool = true) {
        let isThinkingActive = (viewModel.isAwaitingResponse || viewModel.isRunning) && (viewModel.messages.last?.isToolBatch != true)
        // 空会话且无活跃思考卡片时，无需强行滚动到底部，避免 emptyStateView 被挤出视口顶部
        if viewModel.messages.isEmpty && !isThinkingActive {
            return
        }

        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            // 内容完整容纳在视口内：禁止强滚 BOTTOM_ANCHOR 触发橡皮筋越界与抖动
            if maxY <= minY + 1 {
                return
            }

            let isBottomReady = scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(
                    lastMessageId: viewModel.messages.last?.id,
                    useLazyStack: useLazyMessagesStack
                )

            // 已经精准停在底部且末行已挂载：直接短路，杜绝重复触发 SwiftUI proxy.scrollTo 引起抖动
            if isBottomReady && abs(sv.contentOffset.y - maxY) < 0.8 {
                return
            }

            // VStack 主路径统一由唯一控制器 `bottomPinner` 驱动，绝不与 SwiftUI `proxy.scrollTo` 双向抢方向盘
            if !useLazyMessagesStack, let pinner = scrollHUD.bottomPinner {
                if !animated {
                    _ = pinner.snapToBottomImmediately()
                    return
                }
                if maxY > sv.contentOffset.y + 0.5 {
                    pinner.nudgeToBottomSmoothly()
                    return
                }
            }
        } else if scrollHUD.messagesContentHeight > 0 && currentViewportHeight > 0 && scrollHUD.messagesContentHeight <= currentViewportHeight {
            return
        }

        scrollHUD.markProgrammaticScroll(duration: animated ? 0.22 : 0.15)
        let target = "BOTTOM_ANCHOR"
        if animated {
            withAnimation(.easeOut(duration: 0.2)) {
                proxy.scrollTo(target, anchor: .bottom)
            }
        } else {
            proxy.scrollTo(target, anchor: .bottom)
        }
    }

    /// 底部浮卡（运行中任务、子代理、队列、审批卡）展开/折叠时，只通知单一 `boundsObservation` 控制器
    /// 匹配卡片动画节奏，不再叠加多阶段定时器重复抢滚。
    func handleFloatingCardToggle(isExpanded: Bool) {
        guard scrollHUD.isAutoFollowing else { return }
        scrollHUD.lastCardToggleEventAt = Date()
        scrollHUD.isNearBottom = true
    }

    /// 流式文本增长时的兜底跟随：正常情况下由 `ChatScrollBottomPinner` 的 `CADisplayLink` 平滑单向追底；
    /// 此处仅在无法挂接底层 ScrollView 时回退，并严格遵守单一状态机 `mode == .followingBottom`。
    func followStreamGrowth(proxy: ScrollViewProxy) {
        if scrollHUD.underlyingScrollView != nil { return }
        guard hasInitiallyAligned, !scrollHUD.isUserDragging, scrollHUD.isAutoFollowing else { return }
        let now = Date()
        guard now.timeIntervalSince(scrollHUD.lastFollowScrollAt) >= 0.08 else { return }
        scrollHUD.lastFollowScrollAt = now
        scrollToBottom(proxy: proxy, animated: false)
    }

    /// 长会话里 LazyVStack 用估算高度滚到底，随后真实行高落定，偏移可能停在内容末尾之后导致底部留白。
    /// 统一使用 ScrollGeometry 同源的越界量，且严格限定仅在自动跟底态且滚动已静止时执行底部贴合。
    func scheduleOvershootHeal(overshoot: CGFloat, proxy: ScrollViewProxy) {
        guard scrollHUD.isAutoFollowing, !preserveScrollOnReturn else {
            scrollHUD.blankHealTask?.cancel()
            scrollHUD.blankHealTask = nil
            return
        }
        guard overshoot > 64 else {
            scrollHUD.blankHealTask?.cancel()
            scrollHUD.blankHealTask = nil
            return
        }
        scrollHUD.blankHealTask?.cancel()
        scrollHUD.blankHealTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 220_000_000)
            guard !Task.isCancelled,
                  !scrollHUD.isUserDragging,
                  !scrollHUD.isScrollMoving,
                  scrollHUD.isAutoFollowing,
                  !preserveScrollOnReturn else { return }
            scrollToBottom(proxy: proxy, animated: false)
        }
    }

    /// 超长会话（LazyVStack）程序化滚到底后，底部的行有时不被创建，整屏空白。
    /// 稳定后若最后一行仍未出现，先滚到最后一行再贴底，逼它创建。
    func healUnmaterializedBottom(proxy: ScrollViewProxy) {
        guard useLazyMessagesStack,
              scrollHUD.isAutoFollowing,
              !scrollHUD.isUserDragging,
              !scrollHUD.isScrollMoving,
              !preserveScrollOnReturn,
              let lastId = viewModel.messages.last?.id,
              !scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true) else { return }
        scrollHUD.markProgrammaticScroll()
        proxy.scrollTo(lastId, anchor: .bottom)
        DispatchQueue.main.async {
            scrollToBottom(proxy: proxy, animated: false)
        }
    }

    /// 会话中途在 LazyVStack 里翻阅超长气泡后，若出现极端偏移失步导致视口内零可见消息（整屏纯白），
    /// 在滚动完全静止（idle）后就地唤醒刚才阅读的消息行，绝不篡改用户当前阅读轮次或强跳回底部。
    func scheduleMidScrollBlankHealIfNeeded(proxy: ScrollViewProxy, viewportHeight: CGFloat) {
        guard useLazyMessagesStack,
              hasInitiallyAligned,
              !preserveScrollOnReturn,
              !viewModel.isLoading,
              !viewModel.messages.isEmpty,
              !scrollHUD.isUserDragging,
              !scrollHUD.isScrollMoving,
              targetScrollTurnId == nil else {
            scrollHUD.midScrollBlankHealTask?.cancel()
            scrollHUD.midScrollBlankHealTask = nil
            return
        }
        let effectiveVH = viewportHeight > 0 ? viewportHeight : (currentViewportHeight > 0 ? currentViewportHeight : 600)
        let hasAnyRenderedInViewport = scrollHUD.lastVisibleMessageGeometries.contains {
            $0.maxY >= -80 && $0.minY <= effectiveVH + 80
        }
        guard !hasAnyRenderedInViewport else {
            scrollHUD.midScrollBlankHealTask?.cancel()
            scrollHUD.midScrollBlankHealTask = nil
            return
        }
        guard scrollHUD.midScrollBlankHealTask == nil else { return }
        scrollHUD.midScrollBlankHealTask = Task { @MainActor in
            defer { scrollHUD.midScrollBlankHealTask = nil }
            try? await Task.sleep(nanoseconds: 180_000_000)
            guard !Task.isCancelled,
                  useLazyMessagesStack,
                  hasInitiallyAligned,
                  !preserveScrollOnReturn,
                  !viewModel.isLoading,
                  !viewModel.messages.isEmpty,
                  !scrollHUD.isUserDragging,
                  !scrollHUD.isScrollMoving,
                  targetScrollTurnId == nil else { return }
            let vh = currentViewportHeight > 0 ? currentViewportHeight : effectiveVH
            let stillEmpty = !scrollHUD.lastVisibleMessageGeometries.contains {
                $0.maxY >= -80 && $0.minY <= vh + 80
            }
            guard stillEmpty else { return }
            let now = Date()
            guard now.timeIntervalSince(scrollHUD.lastMidBlankHealAt) >= 1.2 else { return }
            scrollHUD.lastMidBlankHealAt = now

            if scrollHUD.isAutoFollowing {
                if let lastId = viewModel.messages.last?.id {
                    scrollHUD.markProgrammaticScroll()
                    proxy.scrollTo(lastId, anchor: .bottom)
                }
                DispatchQueue.main.async {
                    scrollToBottom(proxy: proxy, animated: false)
                }
            } else if let anchorId = scrollHUD.lastKnownVisibleMessageId,
                      viewModel.messages.contains(where: { $0.id == anchorId }) {
                scrollHUD.markProgrammaticScroll()
                proxy.scrollTo(anchorId, anchor: .center)
            } else {
                let ch = max(scrollHUD.messagesContentHeight, 1)
                let ratio = min(max(scrollHUD.lastQuantizedOffsetY / ch, 0), 1)
                let approxIdx = min(max(Int((CGFloat(viewModel.messages.count - 1) * ratio).rounded()), 0), viewModel.messages.count - 1)
                let fallbackId = viewModel.messages[approxIdx].id
                scrollHUD.markProgrammaticScroll()
                proxy.scrollTo(fallbackId, anchor: .center)
            }
        }
    }
}
