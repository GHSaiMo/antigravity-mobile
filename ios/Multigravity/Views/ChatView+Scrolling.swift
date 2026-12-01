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

    /// 进入会话时是否应停在最新一轮 Agent 回复开头（仅未读/报错/待交互且非运行中）。
    var wantsTurnStartOnEntry: Bool {
        let isActivelyRunning = viewModel.isActivelyRunning || (initialStatus?.isRunning == true)
        guard !isActivelyRunning else { return false }
        guard viewModel.messages.last?.sender != .user, viewModel.latestAgentMessageId != nil else {
            return false
        }
        return viewModel.shouldScrollToTurnStartOnEntry
            || initialIsUnread
            || (initialStatus?.isError == true)
            || (initialStatus?.needsAction == true)
    }

    func alignMessages(proxy: ScrollViewProxy, animated: Bool = false) {
        guard !viewModel.messages.isEmpty else { return }
        guard scrollHUD.isAutoFollowing, !preserveScrollOnReturn else { return }
        hasInitiallyAligned = true
        smartScroll(proxy: proxy, animated: animated)
    }

    func smartScroll(proxy: ScrollViewProxy, animated: Bool = false) {
        if wantsTurnStartOnEntry {
            scrollHUD.enterPinnedToTurnStart()
            scrollToTurnStart(proxy: proxy, animated: animated)
            return
        }
        scrollHUD.enterFollowingBottom()
        scrollToBottom(proxy: proxy, animated: animated)
    }

    func scrollToTurnStart(proxy: ScrollViewProxy, animated: Bool = true) {
        guard let targetId = viewModel.latestAgentMessageId else {
            scrollHUD.enterFollowingBottom()
            scrollToBottom(proxy: proxy, animated: animated)
            return
        }
        scrollHUD.markProgrammaticScroll(duration: animated ? 0.25 : 0.15)
        if animated {
            withAnimation(.easeOut(duration: 0.22)) {
                proxy.scrollTo(targetId, anchor: .top)
            }
        } else {
            proxy.scrollTo(targetId, anchor: .top)
            DispatchQueue.main.async {
                guard scrollHUD.mode == .pinnedToTurnStart, !scrollHUD.isUserDragging else { return }
                scrollHUD.markProgrammaticScroll(duration: 0.12)
                proxy.scrollTo(targetId, anchor: .top)
            }
        }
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
