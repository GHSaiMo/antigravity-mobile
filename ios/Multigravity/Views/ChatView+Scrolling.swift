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

    /// 返回当前实际渲染在 ScrollView 内的消息切片（仅 /btw 旁路分支折叠共享前文时过滤分支外消息）。
    var visibleRenderedMessages: [ChatMessage] {
        guard let origin = viewModel.branchOrigin,
              origin.isSideQuestion,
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

    /// 统一进场目标解析（三档极简确定性规则）：
    /// 0. 运行中 / 流式输出 → 最底部；
    /// 1. 有新未读对话且第一次点进来 → 最新一轮 Agent 回复开头（优先于旧书签）；
    /// 2. 上次手动滑动停留在非底部位置（书签）且锚点仍在当前渲染列表内 → 恢复该书签高度；
    /// 3. 默认兜底 → 最底部。
    func resolveEntryScrollTarget() -> ChatEntryScrollTarget {
        let rendered = visibleRenderedMessages
        guard !rendered.isEmpty else { return .bottom }

        // 容器切换重挂同一活跃会话（如 iPhone Duo 折叠/展开/旋转）时，
        // 即使 Agent 仍在流式输出，只要用户此前已主动上滑停在历史阅读位置，必须保留实时阅读锚点、绝不强拉回底。
        if restoredFromSessionStore,
           let bm = entryBookmark,
           rendered.contains(where: { $0.id == bm.anchorMessageId }) {
            return .bookmark(bm)
        }

        let isActivelyRunning = viewModel.isActivelyRunning || (initialStatus?.isRunning == true)
        if isActivelyRunning {
            return .bottom
        }

        if entryIsUnread, let agentId = viewModel.latestAgentMessageId(in: rendered) {
            return .unreadAgentStart(messageId: agentId)
        }

        if let bm = entryBookmark,
           rendered.contains(where: { $0.id == bm.anchorMessageId }) {
            return .bookmark(bm)
        }

        return .bottom
    }

    /// 实时采集/清除当前会话阅读书签（每次滚动停稳 `.idle` 及离开会话前调用）。
    /// 铁律：
    /// 1. 仅在用户**本次亲手手动滑动/跳轮打断跟底**（`mode == .userBrowsing && hasUserManuallyScrolledThisVisit`）
    ///    且底层 `UIScrollView` 仍挂载在活跃窗口上（`sv.window != nil`）时，才写入书签；
    /// 2. 自动跟底态绝不写入任何书签（彻底杜绝因布局测高/异步图片/LazyVStack 偏移产生的幽灵书签）；
    /// 3. LazyVStack 下仅从当前已挂载（`materializedMessageIds`）的行中选取锚点，杜绝读到离屏陈旧坐标跳回早期消息。
    func captureLiveBookmarkIfNeeded(allowWhenNotSettled: Bool = false) {
        let cid = viewModel.cascadeId
        guard hasInitiallyAligned,
              !cid.isEmpty,
              !viewModel.isDraftConversation,
              !viewModel.messages.isEmpty else {
            return
        }
        guard let sv = scrollHUD.underlyingScrollView,
              sv.window != nil,
              sv.bounds.height > 1,
              sv.contentSize.height > 0 else {
            return
        }

        let distFromBottom = liveDistanceFromBottom()
        let isAtBottomNow = isScrollContentFitting() || distFromBottom <= 48

        // 未被用户手动打断：绝不写入书签；若已处于跟底态且本身无待保护旧书签，确保持久层干净
        guard scrollHUD.mode == .userBrowsing && scrollHUD.hasUserManuallyScrolledThisVisit else {
            if isAtBottomNow && scrollHUD.mode == .followingBottom && scrollHUD.entryPhase == .settled {
                ChatScrollBookmarkStore.shared.clear(for: cid)
            }
            return
        }

        if !allowWhenNotSettled && scrollHUD.entryPhase != .settled && !scrollHUD.hasUserManuallyScrolledThisVisit {
            return
        }

        if isAtBottomNow {
            ChatScrollBookmarkStore.shared.clear(for: cid)
            return
        }

        let originY = scrollHUD.bottomPinner?.contentOriginYInScrollView() ?? 0
        let visibleTopContentY = sv.contentOffset.y + sv.adjustedContentInset.top - originY
        let rendered = visibleRenderedMessages

        var topAnchor: (id: String, span: RowVerticalSpan)? = nil
        var nearestFallback: (id: String, span: RowVerticalSpan, dist: CGFloat)? = nil
        for msg in rendered {
            if useLazyMessagesStack && !scrollHUD.materializedMessageIds.contains(msg.id) {
                continue
            }
            guard let span = scrollHUD.liveRowSpan(for: msg.id) else { continue }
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
            ChatScrollBookmarkStore.shared.save(
                ChatScrollBookmark(
                    anchorMessageId: chosen.id,
                    offsetFromTop: clampedOffset,
                    fallbackContentOffsetY: sv.contentOffset.y
                ),
                for: cid
            )
        }
    }

    /// 进场单次落位入口（幂等、无定时器轮询打架）：
    /// - 用户一旦触屏（`hasUserManuallyScrolledThisVisit`）立即永久让位；
    /// - `isPostNetworkRefresh == true` 用于首包网络快照回包后的精确收口（缓存漏掉的新消息/新未读回复补齐，或确认清理失效旧书签）。
    func commitEntryAlignmentIfNeeded(proxy: ScrollViewProxy, isPostNetworkRefresh: Bool = false) {
        ensureFreshVisitPrepared()
        guard !viewModel.messages.isEmpty else { return }
        guard !preserveScrollOnReturn,
              !scrollHUD.hasUserManuallyScrolledThisVisit,
              !scrollHUD.isUserDragging else {
            return
        }

        // 进场若需从 VStack 升级为 LazyVStack，先完成容器切换再执行落位，
        // 杜绝 onAppear 与 isLoading / messages.last?.id 并发竞态导致先在 VStack 标定 hasInitiallyAligned 再切容器重跳。
        if !hasInitiallyAligned && !useLazyMessagesStack && ChatView.shouldUseLazyStack(for: viewModel.messages) {
            useLazyMessagesStack = true
            sessionStore.updateUseLazyMessagesStack(true, for: sessionKey)
            DispatchQueue.main.async {
                commitEntryAlignmentIfNeeded(proxy: proxy, isPostNetworkRefresh: isPostNetworkRefresh)
            }
            return
        }

        let target = resolveEntryScrollTarget()

        if isPostNetworkRefresh {
            switch target {
            case .unreadAgentStart(let agentId):
                // 缓存阶段已精准落到同一条未读 Agent 气泡时不再二次跳动；仅当网络返回了更新的未读回复时升级落位
                if scrollHUD.hasAppliedEntryAnchorOnce && scrollHUD.lastAppliedEntryAnchorId == agentId {
                    return
                }
            case .bookmark:
                if scrollHUD.hasAppliedEntryAnchorOnce {
                    return
                }
            case .bottom:
                if entryBookmark != nil {
                    // 服务端最新快照仍无旧书签锚点：此时才安全清理失效书签
                    ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
                }
                if scrollHUD.hasAppliedEntryAnchorOnce && !scrollHUD.isAutoFollowing {
                    return
                }
            }
        } else {
            guard scrollHUD.entryPhase != .settled else { return }
        }

        switch target {
        case .unreadAgentStart(let agentId):
            // 新未读回复优先生效，顺手清掉旧轮次留下的过时书签
            ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
            scrollHUD.mode = .userBrowsing
            scrollHUD.entryPhase = .anchoringTarget
            scrollHUD.pendingAnchor = ChatPendingAnchor(
                messageId: agentId,
                offsetFromTop: 8,
                isUnreadReplyStart: true
            )
            if scrollHUD.lastAppliedEntryAnchorId != agentId {
                scrollHUD.hasTriggeredLazyAnchorWake = false
            }
            hasInitiallyAligned = true

            if let pinner = scrollHUD.bottomPinner, pinner.applyPendingAnchorIfReady() {
                syncPostEntryVisualState()
                return
            }

            if useLazyMessagesStack && !scrollHUD.hasTriggeredLazyAnchorWake {
                scrollHUD.hasTriggeredLazyAnchorWake = true
                scrollHUD.markProgrammaticScroll(duration: 0.2)
                proxy.scrollTo(agentId, anchor: .top)
            }

        case .bookmark(let bm):
            scrollHUD.mode = .userBrowsing
            scrollHUD.entryPhase = .anchoringTarget
            scrollHUD.pendingAnchor = ChatPendingAnchor(
                messageId: bm.anchorMessageId,
                offsetFromTop: bm.offsetFromTop,
                isUnreadReplyStart: false
            )
            hasInitiallyAligned = true

            if let pinner = scrollHUD.bottomPinner, pinner.applyPendingAnchorIfReady() {
                syncPostEntryVisualState()
                return
            }

            // LazyVStack 场景下若锚点尚未实例化，用 SwiftUI 唤醒该行一次；该行回报静态坐标后立即由单一控制器精确锁位。
            if useLazyMessagesStack && !scrollHUD.hasTriggeredLazyAnchorWake {
                scrollHUD.hasTriggeredLazyAnchorWake = true
                scrollHUD.markProgrammaticScroll(duration: 0.2)
                proxy.scrollTo(bm.anchorMessageId, anchor: .top)
            }

        case .bottom:
            scrollHUD.mode = .followingBottom
            scrollHUD.pendingAnchor = nil
            scrollHUD.isNearBottom = true
            hasInitiallyAligned = true
            if isPostNetworkRefresh {
                scrollHUD.rearmBottomEntrySettleIfUntouched(maxDuration: 0.45)
            } else {
                scrollHUD.entryPhase = .waitingData
                scrollHUD.beginBottomEntrySettle(maxDuration: 0.65)
            }
            hideStepperImmediately()
            let isBottomReady = scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(
                    lastMessageId: viewModel.messages.last?.id,
                    useLazyStack: useLazyMessagesStack
                )
            if !isPostNetworkRefresh || !isBottomReady || liveDistanceFromBottom() > 1 {
                scrollToBottom(proxy: proxy, animated: false)
            }
            if useLazyMessagesStack {
                scheduleLazyBottomEntryVerify(proxy: proxy)
            }
        }
    }

    /// LazyVStack 进场落底的单次安全校验（替代仅挂在 onAppear 的遗漏路径）：
    /// 若 LazyVStack 在首帧测高展开后将末行或 BOTTOM_ANCHOR 顶出视口，静默贴回最底部；用户触屏立即取消。
    func scheduleLazyBottomEntryVerify(proxy: ScrollViewProxy) {
        scrollHUD.entryHealTask?.cancel()
        scrollHUD.entryHealTask = Task { @MainActor in
            for delayNs: UInt64 in [140_000_000, 380_000_000] {
                try? await Task.sleep(nanoseconds: delayNs)
                guard !Task.isCancelled,
                      useLazyMessagesStack,
                      scrollHUD.isAutoFollowing,
                      !scrollHUD.hasUserManuallyScrolledThisVisit,
                      !scrollHUD.isUserDragging,
                      !preserveScrollOnReturn else {
                    return
                }
                let lastId = viewModel.messages.last?.id
                let isBottomReady = scrollHUD.isBottomAnchorMaterialized
                    || scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true)
                if !isBottomReady {
                    healUnmaterializedBottom(proxy: proxy)
                } else if liveDistanceFromBottom() > 4 {
                    scrollToBottom(proxy: proxy, animated: false)
                } else {
                    return
                }
            }
        }
    }

    func syncPostEntryVisualState() {
        let dist = liveDistanceFromBottom()
        let atBottom = isScrollContentFitting() || dist <= 48
        if scrollHUD.isNearBottom != atBottom {
            scrollHUD.isNearBottom = atBottom
        }
        if atBottom {
            hideStepperImmediately()
        }
        updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
    }

    // MARK: - Keyboard Bottom Pinning

    /// 键盘拉起或增高前（第三方输入法冷启动、候选/语音栏展开等）提前捕获用户是否处于底部附近，
    /// 避免视口刚缩小时被 `onScrollGeometryChange` 抢先翻成 `isNearBottom = false` 而错过贴底。
    func handleKeyboardWillChangeFrame(_ notification: Notification, proxy: ScrollViewProxy) {
        guard isViewAppeared, !expandedComposerState.isExpanded, !viewModel.showMentionPicker, !hasPresentedModalOverlay() else {
            return
        }
        let info = ChatBottomBarLayout.keyboardFrameInfo(from: notification)
        let prevOverlap = scrollHUD.lastKeyboardOverlapHeight
        scrollHUD.lastKeyboardOverlapHeight = info.overlapHeight

        if info.duration > 0.001 {
            scrollHUD.keyboardAnimationDuration = info.duration
            scrollHUD.keyboardAnimationOptions = info.animationOptions
            scrollHUD.lastKeyboardFrameEventAt = Date()
        }

        if info.overlapHeight <= 1 {
            scrollHUD.cancelKeyboardBottomPin()
            return
        }

        // 键盘新弹出，或高度继续增大（例如第三方输入法二次展开工具/语音条）
        guard info.overlapHeight > prevOverlap + 1 else { return }
        armKeyboardBottomPinIfNearBottom(proxy: proxy, settleDelay: max(info.duration, 0.24) + 0.08)
    }

    /// 键盘完全升起后兜底核验一次：消除第三方键盘 XPC 延迟超过动画时长导致的残留遮挡。
    func handleKeyboardDidShow(proxy: ScrollViewProxy) {
        guard isViewAppeared,
              !expandedComposerState.isExpanded,
              !viewModel.showMentionPicker,
              !hasPresentedModalOverlay(),
              hasInitiallyAligned,
              !preserveScrollOnReturn,
              !scrollHUD.isUserDragging,
              scrollHUD.isKeyboardPinningBottom else {
            return
        }
        if liveDistanceFromBottom() > 2 {
            scrollToBottom(proxy: proxy, animated: false)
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
                  !expandedComposerState.isExpanded,
                  !preserveScrollOnReturn,
                  !scrollHUD.isUserDragging,
                  scrollHUD.underlyingScrollView?.isDragging != true,
                  scrollHUD.underlyingScrollView?.isTracking != true else {
                return
            }
            if liveDistanceFromBottom() > 2 {
                scrollToBottom(proxy: proxy, animated: false)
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
            let isBottomReady = scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(
                    lastMessageId: viewModel.messages.last?.id,
                    useLazyStack: useLazyMessagesStack
                )

            // 仅在非进场期且末行已挂载时才把 maxY <= minY + 1 视为“内容完整容纳在视口内”，
            // 避免刚切换 LazyVStack 或刚填充消息、contentSize 尚未更新时误短路跳过 proxy.scrollTo。
            if maxY <= minY + 1 && scrollHUD.entryPhase == .settled && (!useLazyMessagesStack || isBottomReady) {
                return
            }

            // 已经精准停在底部且末行已挂载：直接短路，杜绝重复触发 SwiftUI proxy.scrollTo 引起抖动
            if isBottomReady && maxY > minY + 1 && abs(sv.contentOffset.y - maxY) < 0.8 {
                return
            }

            // VStack 主路径统一由唯一控制器 `bottomPinner` 驱动，绝不与 SwiftUI `proxy.scrollTo` 双向抢方向盘
            if !useLazyMessagesStack, let pinner = scrollHUD.bottomPinner {
                if !animated && maxY > minY + 1 {
                    _ = pinner.snapToBottomImmediately()
                    return
                }
                if pinner.hasPendingBoundsPin {
                    return
                }
                if maxY > minY + 1 && maxY > sv.contentOffset.y + 0.5 {
                    pinner.nudgeToBottomSmoothly()
                    return
                }
                if sv.contentOffset.y > maxY + 0.5 {
                    pinner.coalesceToBottom(allowDecrease: true)
                    return
                }
                if maxY > minY + 1 {
                    return
                }
            }
        } else if scrollHUD.entryPhase == .settled
            && !useLazyMessagesStack
            && scrollHUD.messagesContentHeight > 0
            && currentViewportHeight > 0
            && scrollHUD.messagesContentHeight <= currentViewportHeight {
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

    /// 合并同一 runloop 周期内的多次自动回底触发（例如发送瞬间同时触发 `messages.last?.id` 与 `scrollToBottomTrigger`），
    /// 保证每拍仅发出一次回底动作，避免与键盘收起/视口重排双向抢滚。
    func scheduleCoalescedScrollToBottom(
        proxy: ScrollViewProxy,
        animated: Bool,
        refreshHUD: Bool = false
    ) {
        scrollHUD.pendingScrollToBottomWorkItem?.cancel()
        scrollHUD.pendingScrollToBottomAnimated = scrollHUD.pendingScrollToBottomAnimated || animated
        scrollHUD.pendingScrollToBottomRefreshHUD = scrollHUD.pendingScrollToBottomRefreshHUD || refreshHUD

        let work = DispatchWorkItem {
            let shouldAnimate = scrollHUD.pendingScrollToBottomAnimated
            let shouldRefreshHUD = scrollHUD.pendingScrollToBottomRefreshHUD
            scrollHUD.pendingScrollToBottomWorkItem = nil
            scrollHUD.pendingScrollToBottomAnimated = false
            scrollHUD.pendingScrollToBottomRefreshHUD = false

            guard scrollHUD.isAutoFollowing, !scrollHUD.isUserDragging, !preserveScrollOnReturn else {
                return
            }
            if shouldRefreshHUD {
                if !scrollHUD.isNearBottom {
                    scrollHUD.isNearBottom = true
                }
                hideStepperImmediately()
                updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
            }
            scrollToBottom(proxy: proxy, animated: shouldAnimate)
        }
        scrollHUD.pendingScrollToBottomWorkItem = work
        DispatchQueue.main.async(execute: work)
    }

    /// 底部浮卡（运行中任务、子代理、队列、审批卡）展开/折叠时，只通知单一 `boundsObservation` 控制器
    /// 匹配卡片动画节奏，不再叠加多阶段定时器重复抢滚。
    func handleFloatingCardToggle(isExpanded: Bool) {
        scrollHUD.lastCardToggleEventAt = Date()
        if scrollHUD.isAutoFollowing || scrollHUD.isNearBottom {
            scrollHUD.isNearBottom = true
        }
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

    /// 会话中途在 LazyVStack 里翻阅超长气泡后，若出现极端偏移失步导致真正零行挂载（整屏纯白），
    /// 仅在 `materializedMessageIds.isEmpty` 时才执行就地自愈，绝不因静态坐标偏差误将用户弹回早期历史消息。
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
        // 自动跟底态仅检查底部是否挂载；手动浏览态仅在真正零行挂载时才触发，彻底杜绝误弹到旧消息
        let needsHealNow: Bool = {
            if scrollHUD.isAutoFollowing {
                let lastId = viewModel.messages.last?.id
                return !scrollHUD.isBottomAnchorMaterialized
                    && !scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true)
            }
            return scrollHUD.materializedMessageIds.isEmpty
        }()
        guard needsHealNow else {
            scrollHUD.midScrollBlankHealTask?.cancel()
            scrollHUD.midScrollBlankHealTask = nil
            return
        }
        guard scrollHUD.midScrollBlankHealTask == nil else { return }
        scrollHUD.midScrollBlankHealTask = Task { @MainActor in
            defer { scrollHUD.midScrollBlankHealTask = nil }
            try? await Task.sleep(nanoseconds: 200_000_000)
            guard !Task.isCancelled,
                  useLazyMessagesStack,
                  hasInitiallyAligned,
                  !preserveScrollOnReturn,
                  !viewModel.isLoading,
                  !viewModel.messages.isEmpty,
                  !scrollHUD.isUserDragging,
                  !scrollHUD.isScrollMoving,
                  targetScrollTurnId == nil else { return }
            let now = Date()
            guard now.timeIntervalSince(scrollHUD.lastMidBlankHealAt) >= 1.2 else { return }

            if scrollHUD.isAutoFollowing {
                let lastId = viewModel.messages.last?.id
                guard !scrollHUD.isBottomAnchorMaterialized
                    && !scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true) else { return }
                scrollHUD.lastMidBlankHealAt = now
                if let lastId {
                    scrollHUD.markProgrammaticScroll()
                    proxy.scrollTo(lastId, anchor: .bottom)
                }
                DispatchQueue.main.async {
                    scrollToBottom(proxy: proxy, animated: false)
                }
            } else if scrollHUD.materializedMessageIds.isEmpty,
                      let anchorId = scrollHUD.lastKnownVisibleMessageId,
                      viewModel.messages.contains(where: { $0.id == anchorId }) {
                scrollHUD.lastMidBlankHealAt = now
                scrollHUD.markProgrammaticScroll()
                proxy.scrollTo(anchorId, anchor: .center)
            }
        }
    }
}
