import SwiftUI
import PhotosUI
import AVFoundation

extension ChatView {
    @ViewBuilder
    var contentArea: some View {
        VStack(spacing: 0) {
            if let trust = viewModel.trustStatus, !trust.isProjectTrusted {
                WorkspaceTrustBanner(
                    status: trust,
                    isUpdating: viewModel.isUpdatingTrust,
                    onTrust: {
                        Task { await viewModel.trustCurrentProject() }
                    }
                )
                .zIndex(1)
            }
            let loadingEmpty = viewModel.isLoading && viewModel.messages.isEmpty && !viewModel.isNewConversation
            ZStack {
                if loadingEmpty {
                    Color.clear
                } else if let err = viewModel.errorMessage, viewModel.messages.isEmpty && !viewModel.isNewConversation {
                    errorStateView(err: err)
                } else {
                GeometryReader { geometry in
                    ScrollViewReader { proxy in
                        ZStack(alignment: .bottomTrailing) {
                            makeMessagesScrollContainer(proxy: proxy, viewportWidth: geometry.size.width, viewportHeight: geometry.size.height)

                            if let jumpIdx = jumpingToTurnIndex {
                                HStack(spacing: 8) {
                                    ProgressView()
                                        .scaleEffect(0.85)
                                    Text("第 \(jumpIdx) 轮")
                                        .font(.system(size: 13, weight: .semibold))
                                        .foregroundColor(.primary)
                                }
                                .padding(.horizontal, 16)
                                .padding(.vertical, 10)
                                .background(.ultraThinMaterial, in: Capsule())
                                .shadow(color: .black.opacity(0.14), radius: 10, y: 4)
                                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
                                .transition(.opacity.combined(with: .scale(scale: 0.94)))
                                .allowsHitTesting(false)
                            }
                            
                            // 浮动快速定位导航条 (Prompt Jump Stepper)
                            ChatStepperOverlayView(
                                scrollHUD: scrollHUD,
                                totalTurns: viewModel.turnsCount,
                                isInputFocused: isInputFocused,
                                onJumpPrevious: {
                                    wakeStepper()
                                    jumpToPreviousTurn()
                                },
                                onJumpNextOrBottom: {
                                    jumpToNextTurnOrBottom()
                                },
                                onForceJumpBottom: {
                                    forceJumpToBottom()
                                },
                                onForceJumpTop: {
                                    forceJumpToTop()
                                }
                            )
                            .padding(.trailing, 14)
                            .padding(.bottom, 12)
                        }
                        .modifier(
                            ChatViewportMetricsModifier(
                                viewportSize: geometry.size,
                                onAppearHeight: { height in
                                    currentViewportHeight = height
                                },
                                onHeightChange: { oldHeight, newHeight in
                                    guard abs(newHeight - oldHeight) > 0.5 else { return }
                                    DispatchQueue.main.async {
                                        if abs(currentViewportHeight - newHeight) > 0.5 {
                                            currentViewportHeight = newHeight
                                        }
                                        if !hasInitiallyAligned {
                                            commitEntryAlignmentIfNeeded(proxy: proxy)
                                            return
                                        }
                                        // 底层 UIScrollView 已挂接时，视口高度变化（键盘、多行输入、浮卡伸缩）统一由
                                        // ChatScrollBottomPinner.boundsObservation 独家控制，此处仅作未挂接时的兜底。
                                        guard scrollHUD.underlyingScrollView == nil else { return }
                                        if !scrollHUD.isUserDragging && (scrollHUD.isAutoFollowing || scrollHUD.isKeyboardPinningBottom) {
                                            scrollToBottom(proxy: proxy, animated: !scrollHUD.isSettlingInitialEntry)
                                        }
                                    }
                                },
                                onWidthChange: { oldWidth, newWidth in
                                    // When folding/unfolding iPhone Duo or toggling the split sidebar,
                                    // message bubbles re-wrap; keep the latest message anchored at bottom.
                                    if abs(newWidth - oldWidth) > 1,
                                       hasInitiallyAligned,
                                       scrollHUD.isNearBottom,
                                       scrollHUD.isAutoFollowing {
                                        DispatchQueue.main.async {
                                            scrollToBottom(proxy: proxy, animated: false)
                                        }
                                    }
                                }
                            )
                        )
                    }
                }
                }
                // Keep the existing loader mounted while cold rows are measured behind it.
                // A warm cache that aligns immediately never flashes a spinner.
                if loadingEmpty || (keepEntryLoader && isAwaitingEntryReveal) {
                    loadingStateView
                        .allowsHitTesting(false)
                        .onAppear { keepEntryLoader = true }
                }
            }
        }
        .modifier(
            ChatContentAreaSheetsModifier(
                viewModel: viewModel,
                showErrorTroubleshootSheet: $showErrorTroubleshootSheet,
                selectedSubagentDetail: $selectedSubagentDetail,
                btwSheetPresentation: $btwSheetPresentation,
                showWorkflowTemplateSheet: $showWorkflowTemplateSheet,
                workflowSheetStartInEditMode: $workflowSheetStartInEditMode,
                showDraftWorkspaceSwitcher: $showDraftWorkspaceSwitcher,
                onInsertCommitAndPush: { insertCommitAndPush() },
                onFocusInput: { isInputFocused = true }
            )
        )
    }
    
    @ViewBuilder
    var loadingStateView: some View {
        VStack(spacing: 14) {
            ProgressView()
                .scaleEffect(1.15)
            Text(viewModel.loadingStageLabel)
                .font(.system(size: 13.5, weight: .medium))
                .foregroundColor(.secondary)
            VStack(spacing: 6) {
                ProgressView(value: Double(max(5, min(99, viewModel.loadingProgressPercent))), total: 100)
                    .progressViewStyle(.linear)
                    .tint(.indigo)
                    .frame(width: 210)
                HStack(spacing: 6) {
                    if let detail = viewModel.loadingStepDetail, !detail.isEmpty {
                        Text(detail)
                            .font(.system(size: 11.5).monospacedDigit())
                            .foregroundColor(.secondary.opacity(0.85))
                        Text("·")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary.opacity(0.6))
                    }
                    Text("\(max(5, min(99, viewModel.loadingProgressPercent)))%")
                        .font(.system(size: 11.5, weight: .medium).monospacedDigit())
                        .foregroundColor(.secondary.opacity(0.85))
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    @ViewBuilder
    func errorStateView(err: String) -> some View {
        ErrorDiagnosticStateView(
            rawError: err,
            actionContext: "loadMessages",
            onRetry: {
                Task { await viewModel.retryLiveSync() }
            },
            onStartNewSession: {
                NotificationCenter.default.post(
                    name: .startNewSessionForWorkspace,
                    object: viewModel.workspaceName
                )
            }
        )
    }

    var entryWait: ChatScrollBottomPolicy.EntryWait? {
        ChatScrollBottomPolicy.entryWait(
            hasRevealed: hasRevealedEntry,
            hasMessages: !viewModel.messages.isEmpty && !viewModel.isDraftConversation,
            cacheIsStale: viewModel.isEntryCacheKnownStale,
            needsAnchor: entryIsUnread || entryBookmark != nil
        )
    }

    var isAwaitingEntryReveal: Bool { entryWait != nil }

    var isSyncingCachedChat: Bool {
        // The sync pill already covers the first fetch. Don't dim the whole
        // viewport just as it becomes visible on a slower initial sync.
        viewModel.liveSyncCompletedTick > 0
            && !viewModel.messages.isEmpty
            && !viewModel.isDraftConversation
            && viewModel.isShowingCachedMessages
            && viewModel.isSyncingLive
            && !viewModel.syncFailureWhileCached
            && !viewModel.hasActiveSendDelivery
    }

    private func makeMessagesScrollContainer(proxy: ScrollViewProxy, viewportWidth: CGFloat, viewportHeight: CGFloat) -> ChatMessagesScrollContainerView {
        let _ = gestureReleaseTick
        let window = messageWindow
        scrollHUD.lastRenderedWindow = window
        if scrollHUD.frozenGestureWindow != nil {
            scrollHUD.didSuppressRenderDuringGesture = true
        }
        let resolvedListWidth = horizontalSizeClass == .regular ? min(viewportWidth, chatReadableMaxWidth) : viewportWidth
        let agentMarkdownWidth = CGFloat(outerRailLayout.agentMarkdownWidth(for: Double(resolvedListWidth)))
        stickyCollapseTracker.onRequestFastCollapse = { [weak stickyCollapseTracker, weak scrollHUD] stickyID, scrollAnchorID, forceScrollToTop, collapseMutation in
            guard let stickyCollapseTracker, let scrollHUD else {
                withAnimation(.easeInOut(duration: 0.2)) {
                    collapseMutation()
                }
                return
            }
            Self.performFastCollapse(
                stickyTracker: stickyCollapseTracker,
                scrollHUD: scrollHUD,
                stickyID: stickyID,
                scrollAnchorID: scrollAnchorID,
                forceScrollToTop: forceScrollToTop,
                proxy: proxy,
                collapseMutation: collapseMutation
            )
        }
        let listView = makeMessagesListView(proxy: proxy, viewportHeight: viewportHeight, window: window)
        let contentDecorations = ChatScrollContentDecorationsModifier(
            agentMarkdownWidth: agentMarkdownWidth,
            resolvedListWidth: resolvedListWidth,
            scrollHUD: scrollHUD,
            isAwaitingEntryReveal: isAwaitingEntryReveal,
            showDelayedCachedDim: showDelayedCachedDim,
            canPin: hasInitiallyAligned && !preserveScrollOnReturn,
            preserveScrollOnReturn: preserveScrollOnReturn,
            isKeyboardActive: isInputFocused || isDockedKeyboardVisible,
            hasScrollableContent: !viewModel.messages.isEmpty || shouldShowThinkingBubble,
            includesTail: window.atEnd,
            onAttachScrollView: {
                ensureFreshVisitPrepared()
            },
            onUserTouchScrollBegan: {
                if isAwaitingEntryReveal { hasRevealedEntry = true }
                // Freeze exactly the rows rendered before the touch without mutating @State.
                scrollHUD.beginGestureFreeze(fallbackWindow: window)
                if activeTurnJumpTask != nil || jumpTransitionDimmed || jumpingToTurnIndex != nil {
                    activeTurnJumpTask?.cancel()
                    activeTurnJumpTask = nil
                    jumpTransitionDimmed = false
                    jumpingToTurnIndex = nil
                }
                if !hasInitiallyAligned && !viewModel.messages.isEmpty {
                    hasInitiallyAligned = true
                }
            },
            onUserInterruptFollow: {
                if activeTurnJumpTask != nil || jumpTransitionDimmed || jumpingToTurnIndex != nil {
                    activeTurnJumpTask?.cancel()
                    activeTurnJumpTask = nil
                    jumpTransitionDimmed = false
                    jumpingToTurnIndex = nil
                }
                if !hasInitiallyAligned && !viewModel.messages.isEmpty {
                    hasInitiallyAligned = true
                }
                // 仅当真实距底已超过 72pt 时才视为脱离底部并唤醒跳轮/回底按钮，
                // 避免身处底部时轻微触摸抖动或回弹误弹出回底按钮。
                if liveDistanceFromBottom() >= ChatScrollBottomPolicy.interruptRevealThreshold {
                    if scrollHUD.isNearBottom {
                        scrollHUD.isNearBottom = false
                    }
                    wakeStepper()
                } else {
                    if !scrollHUD.isNearBottom {
                        scrollHUD.isNearBottom = true
                    }
                    hideStepperImmediately()
                }
            },
            onScrollMetricsChange: { metrics in
                handleScrollMetricsChange(metrics, proxy: proxy)
            },
            onLegacyScrollIdle: {
                handleScrollIdleSettled(proxy: proxy)
            }
        )
        let coreChrome = ChatScrollCoreChromeModifier(
            viewModel: viewModel,
            stickyCollapseTracker: stickyCollapseTracker,
            // 仅当进场目标为「最底边」时首帧使用 .bottom 初始锚点；
            // 存在历史书签或需直达新未读 Agent 回复开头时，取消底部初始锚点，避免 SwiftUI 贴底与单一控制器锚点对齐互相拉扯。
            initialAnchor: (entryBookmark == nil && !entryIsUnread) ? .bottom : nil,
            stickyTopOffset: showsCollapsedFloatingActivityPill ? 38 : 0,
            isOverviewHubExpanded: isOverviewHubExpanded,
            expandedComposerState: expandedComposerState,
            isAwaitingEntryReveal: isAwaitingEntryReveal,
            onCollapseStickyEntry: { entry in
                Self.performFastCollapse(
                    stickyTracker: stickyCollapseTracker,
                    scrollHUD: scrollHUD,
                    stickyID: entry.id,
                    scrollAnchorID: entry.scrollAnchorID,
                    forceScrollToTop: true,
                    proxy: proxy,
                    collapseMutation: entry.onCollapse
                )
            },
            onTurnsCountChange: {
                // Defer turn-index HUD sync past the active SwiftUI frame so mutating
                // `scrollHUD.currentVisibleTurnIndex` (observed by `ChatToolbarPrincipalView`)
                // never re-enters `.toolbar` / `NavigationRequestObserver` in the same frame.
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.032) {
                    updateCurrentVisibleTurn(viewportHeight: currentViewportHeight > 0 ? currentViewportHeight : viewportHeight)
                }
            }
        )
        let gesturesAndLifecycle = ChatScrollGesturesAndLifecycleModifier(
            onTapBackground: {
                let showingLaunchpad = viewModel.messages.isEmpty
                    && AppSettings.shared.shouldShowNewChatLaunchpad
                    && viewModel.branchOrigin == nil
                if isInputFocused && !showingLaunchpad {
                    isInputFocused = false
                }
            },
            onInteracting: {
                scrollHUD.beginGestureFreeze()
                scrollHUD.bottomPinner?.cancelExternalScrollTracking()
                scrollHUD.bottomPinner?.stopAllAnimations()
                scrollHUD.markUserManualControl()
                scrollHUD.isUserDragging = true
                scrollHUD.isScrollMoving = true
                if activeTurnJumpTask != nil || jumpTransitionDimmed || jumpingToTurnIndex != nil {
                    activeTurnJumpTask?.cancel()
                    activeTurnJumpTask = nil
                    jumpTransitionDimmed = false
                    jumpingToTurnIndex = nil
                }
                if !hasInitiallyAligned && !viewModel.messages.isEmpty {
                    hasInitiallyAligned = true
                }
                if scrollHUD.lockedTurnIndex != nil {
                    scrollHUD.lockedTurnIndex = nil
                }
            },
            onTracking: {
                scrollHUD.beginGestureFreeze()
                scrollHUD.bottomPinner?.cancelExternalScrollTracking()
                scrollHUD.bottomPinner?.stopAllAnimations()
                scrollHUD.isUserDragging = true
                scrollHUD.cancelScrollHealAndJumpTasks()
            },
            onDeceleratingOrAnimating: {
                scrollHUD.isUserDragging = false
                scrollHUD.isScrollMoving = true
            },
            onIdle: {
                if scrollHUD.bottomPinner?.isActivelyExternalScrolling == true {
                    return
                }
                handleScrollIdleSettled(proxy: proxy)
            },
            onUnknown: { isScrolling in
                scrollHUD.isUserDragging = false
                scrollHUD.isScrollMoving = isScrolling
            },
            onRefresh: {
                await viewModel.loadMessages()
            },
            onAppearAction: {
                ensureFreshVisitPrepared()
                if !viewModel.messages.isEmpty {
                    DispatchQueue.main.async {
                        commitEntryAlignmentIfNeeded(proxy: proxy)
                    }
                }
            }
        )
        let loadingAndTriggers = ChatScrollLoadingAndTriggersModifier(
            viewModel: viewModel,
            hasInitiallyAligned: hasInitiallyAligned,
            isSyncingCachedAndVisible: isSyncingCachedChat && !isAwaitingEntryReveal,
            entryWait: entryWait,
            initialLoadCompletedTick: initialLoadCompletedTick,
            onInitiallyAlignedChange: { aligned in
                if aligned && settledMessageIds == nil {
                    markCurrentMessagesSettled()
                }
            },
            onLoadingOlderChange: { wasLoading, isLoading in
                if wasLoading && !isLoading {
                    markCurrentMessagesSettled()
                }
            },
            onCachedSyncDimTask: {
                await runCachedSyncDimTask()
            },
            onEntryWaitTask: {
                await runEntryWaitTask(proxy: proxy)
            },
            onLiveSyncCompletedTickChange: {
                handleLiveSyncCompletedTick(proxy: proxy)
            },
            onInitialLoadCompletedTickChange: {
                // A restored session or failed initial fetch has no new live tick.
                // A successful fetch is handled exclusively by liveSyncCompletedTick.
                guard !viewModel.messages.isEmpty, !viewModel.isEntryCacheKnownStale,
                      restoredFromSessionStore || viewModel.liveSyncCompletedTick == 0 else { return }
                markCurrentMessagesSettled()
                commitEntryAlignmentIfNeeded(proxy: proxy, allowStaleFallback: true)
            },
            onIsLoadingChange: { loading in
                if !loading {
                    if !viewModel.messages.isEmpty {
                        DispatchQueue.main.async {
                            commitEntryAlignmentIfNeeded(proxy: proxy)
                        }
                    }
                    if canScheduleAutoFocus {
                        scheduleAutoFocus(delay: 0.2)
                    }
                }
            },
            onIsSyncingLiveChange: { wasSyncing, isSyncing in
                if !wasSyncing && isSyncing && scrollHUD.entryPhase == .settlingBottom {
                    scrollHUD.beginBottomEntrySettle(maxDuration: ChatScrollBottomPolicy.initialSyncSettleDuration)
                }
            },
            onScrollToBottomTriggerChange: {
                activeTurnJumpTask?.cancel()
                activeTurnJumpTask = nil
                jumpTransitionDimmed = false
                jumpingToTurnIndex = nil
                focusMessageId = nil
                scrollHUD.enterFollowingBottom(clearEntrySettle: true)
                scrollHUD.lockedTurnIndex = nil
                ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
                scheduleCoalescedScrollToBottom(proxy: proxy, animated: true, refreshHUD: true)
            }
        )
        let messageAndFocus = ChatScrollMessageAndFocusModifier(
            viewModel: viewModel,
            isInputFocused: isInputFocused,
            targetScrollTurnId: targetScrollTurnId,
            onLastMessageRenderIdChange: { lastId in
                guard lastId != nil else { return }
                if !hasInitiallyAligned {
                    DispatchQueue.main.async {
                        if !hasInitiallyAligned {
                            commitEntryAlignmentIfNeeded(proxy: proxy)
                        }
                    }
                    return
                }
                guard scrollHUD.isAutoFollowing else { return }
                guard !scrollHUD.isSettlingInitialEntry, !viewModel.isSyncingLive else { return }
                scheduleCoalescedScrollToBottom(proxy: proxy, animated: true)
            },
            onInputFocusedChange: { focused in
                if focused {
                    initialKeyboardLatch = false
                    if !scrollHUD.isNearBottom && liveDistanceFromBottom() >= ChatScrollBottomPolicy.stepperWakeThreshold && !viewModel.messages.isEmpty {
                        wakeStepper()
                    }
                    armKeyboardBottomPinIfNearBottom(proxy: proxy, settleDelay: 0.35)
                } else {
                    scrollHUD.cancelKeyboardBottomPin()
                    if !scrollHUD.isNearBottom && liveDistanceFromBottom() >= ChatScrollBottomPolicy.stepperWakeThreshold && !viewModel.messages.isEmpty {
                        wakeStepper()
                    }
                }
            },
            onKeyboardWillChangeFrame: { notif in
                handleKeyboardWillChangeFrame(notif, proxy: proxy)
            },
            onKeyboardDidShow: {
                handleKeyboardDidShow(proxy: proxy)
            },
            onKeyboardWillHide: {
                scrollHUD.lastKeyboardOverlapHeight = 0
                scrollHUD.cancelKeyboardBottomPin()
            },
            onFocusInputTriggerChange: {
                Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 100_000_000)
                    isInputFocused = true
                }
            },
            onTargetScrollTurnIdChange: { targetId in
                handleTargetScrollTurnIdChange(targetId, proxy: proxy)
            }
        )
        return ChatMessagesScrollContainerView(
            jumpTransitionDimmed: jumpTransitionDimmed,
            listView: listView,
            contentDecorations: contentDecorations,
            coreChrome: coreChrome,
            gesturesAndLifecycle: gesturesAndLifecycle,
            loadingAndTriggers: loadingAndTriggers,
            messageAndFocus: messageAndFocus
        )
    }

    @MainActor
    private static func performFastCollapse(
        stickyTracker: ChatStickyCollapseTracker,
        scrollHUD: ChatScrollHUDState,
        stickyID: String,
        scrollAnchorID: String?,
        forceScrollToTop: Bool,
        proxy: ScrollViewProxy,
        collapseMutation: @escaping () -> Void
    ) {
        let wasPinned = stickyTracker.isPinned(id: stickyID)
        stickyTracker.removeImmediately(id: stickyID)
        // 立即清除陈旧的 readingAnchor 与 refill 补偿，防止 UIScrollView.contentSize KVO
        // 在气泡收起瞬间调用 alignReadingPosition 反向拉扯 contentOffset、造成明显卡顿/延迟。
        scrollHUD.readingAnchor = nil
        scrollHUD.pendingRefillCompensation = nil
        scrollHUD.bottomPinner?.stopAllAnimations()

        let shouldScrollToTop: Bool = {
            guard let anchorID = scrollAnchorID else { return false }
            if forceScrollToTop { return true }
            if let sv = scrollHUD.underlyingScrollView,
               let row = scrollHUD.rowProbeViews[anchorID]?.view,
               row.window === sv.window,
               row.isDescendant(of: sv) {
                let visibleTop = sv.contentOffset.y + sv.adjustedContentInset.top
                let rowTopInScroll = row.convert(row.bounds, to: sv).minY
                return rowTopInScroll < visibleTop - 6
            }
            return wasPinned
        }()

        if shouldScrollToTop {
            scrollHUD.markAnimatedProgrammaticScroll(duration: 0.25)
        }

        withAnimation(.easeInOut(duration: 0.2)) {
            collapseMutation()
            if shouldScrollToTop, let anchorID = scrollAnchorID {
                proxy.scrollTo(anchorID, anchor: .top)
            }
        }
    }

    private func handleScrollIdleSettled(proxy: ScrollViewProxy) {
        scrollHUD.bottomPinner?.cancelExternalScrollTracking()
        scrollHUD.isUserDragging = false
        scrollHUD.isScrollMoving = false
        scrollHUD.pendingRefillCompensation = nil
        // Capture against the pre-update frames before releasing queued model / embed changes.
        let (heldWindow, _) = scrollHUD.endGestureFreeze()
        let focusBeforeIdle = focusMessageId
        let expandedBeforeIdle = hasExpandedInitialMessageWindow
        let settledDist = liveDistanceFromBottom()
        let isContentFittingIdle = isScrollContentFitting()
        let isLastRowReadyIdle = scrollHUD.includesTail
        if ChatScrollBottomPolicy.isAtBottom(
            distanceFromBottom: settledDist,
            includesTail: isLastRowReadyIdle,
            isContentFitting: isContentFittingIdle
        ) {
            if ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                distanceFromBottom: settledDist,
                includesTail: isLastRowReadyIdle,
                isContentFitting: isContentFittingIdle,
                hasUserManuallyScrolledThisVisit: scrollHUD.hasUserManuallyScrolledThisVisit,
                wasScrollingDownward: scrollHUD.wasScrollingDownward,
                isAnchoringTarget: scrollHUD.entryPhase == .anchoringTarget
            ) {
                focusMessageId = nil
                scrollHUD.enterFollowingBottom()
                ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
            }
            if !scrollHUD.isNearBottom {
                scrollHUD.isNearBottom = true
            }
            hideStepperImmediately()
        }
        updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
        // 滚动停稳时实时同步阅读位置书签（仅在真实用户手动打断态下生效）
        if hasInitiallyAligned && !preserveScrollOnReturn && scrollHUD.entryPhase == .settled {
            if !scrollHUD.isAutoFollowing, scrollHUD.readingAnchor == nil,
               let bookmark = scrollHUD.peekLiveBookmark(for: visibleRenderedMessages) {
                scrollHUD.readingAnchor = ChatPendingAnchor(
                    bookmark: bookmark,
                    liveAlignedOffsetY: bookmark.fallbackContentOffsetY
                )
            }
            scrollHUD.bottomPinner?.scheduleReadingAlignment()
            captureLiveBookmarkIfNeeded()
        }
        if !hasExpandedInitialMessageWindow {
            expandInitialMessageWindowIfNeeded()
        }
        if let heldWindow {
            refillMessageWindowIfNeeded(heldWindow)
            let didMutateWindowState = (focusMessageId != focusBeforeIdle) || (hasExpandedInitialMessageWindow != expandedBeforeIdle)
            if !didMutateWindowState {
                let freshWindow = computeLiveMessageWindow()
                if !heldWindow.hasSameLayoutPayload(as: freshWindow) {
                    if !scrollHUD.isAutoFollowing, let anchor = scrollHUD.readingAnchor {
                        scrollHUD.bottomPinner?.armPendingRefillCompensation(for: anchor)
                        scrollHUD.bottomPinner?.scheduleReadingAlignment()
                    }
                    gestureReleaseTick &+= 1
                }
            }
        }
        if scrollHUD.isAutoFollowing && heldWindow != nil {
            scheduleCoalescedScrollToBottom(proxy: proxy, animated: false)
        }
        if scrollHUD.isAutoFollowing, scrollHUD.lastQuantizedDistanceFromBottom < -64 {
            scheduleOvershootHeal(overshoot: -scrollHUD.lastQuantizedDistanceFromBottom, proxy: proxy)
        }
    }

    /// Driven directly from `ChatScrollBottomPinner`'s UIKit `UIScrollView` KVO (instead of SwiftUI's
    /// `.onScrollGeometryChange`, which emits `<OnScrollGeometryChange Modifier> tried to update multiple times per frame`
    /// when multiple rows resolve their heights within a single layout pass).
    private func handleScrollMetricsChange(_ metrics: ChatScrollMetrics, proxy: ScrollViewProxy) {
        if metrics.contentHeight > 0 && abs(scrollHUD.messagesContentHeight - metrics.contentHeight) > 1 {
            scrollHUD.messagesContentHeight = metrics.contentHeight
        }
        var shouldWakeStepper = false
        let prevOffsetFromTop = scrollHUD.lastQuantizedOffsetFromTop
        let prevContentH = scrollHUD.lastKnownContentHeight
        if let prevOffsetFromTop, !scrollHUD.isRecentlyProgrammaticScrolling {
            let offsetDelta = metrics.quantizedOffsetFromTop - prevOffsetFromTop
            let isUserDrivenMotion = scrollHUD.isUserDragging
                || (scrollHUD.isScrollMoving && scrollHUD.hasUserManuallyScrolledThisVisit)
            // Fallback for single-step status-bar jumps (animated status-bar scroll-to-top is
            // already handled on frame 1 inside ChatScrollBottomPinner's contentOffset KVO).
            let isStatusBarScrollToTop = scrollHUD.entryPhase == .settled
                && metrics.quantizedOffsetFromTop <= 8
                && prevOffsetFromTop > 120
                && prevContentH > 0
                && abs(metrics.contentHeight - prevContentH) < 6
            if isStatusBarScrollToTop && metrics.quantizedDistanceFromBottom > 48 {
                let wasFollowing = scrollHUD.isAutoFollowing
                scrollHUD.enterUserBrowsing()
                if wasFollowing {
                    shouldWakeStepper = true
                }
            } else if abs(offsetDelta) >= 8 && abs(offsetDelta) < 1200 {
                // 排除滑到底端时的橡皮筋过冲回弹（dist 从负值弹回 0）：
                // 回弹瞬间 offsetDelta < 0 且仍处于 .decelerating，若不排除会误把 hasUserInteracted 锁死为 true。
                let isBottomOverscrollBounceBack = scrollHUD.lastQuantizedDistanceFromBottom < 0
                    && metrics.quantizedDistanceFromBottom <= 8
                if offsetDelta < 0
                    && isUserDrivenMotion
                    && metrics.quantizedDistanceFromBottom > 0
                    && !isBottomOverscrollBounceBack {
                    let wasFollowing = scrollHUD.isAutoFollowing
                    scrollHUD.enterUserBrowsing()
                    if wasFollowing && metrics.quantizedDistanceFromBottom >= 72 {
                        shouldWakeStepper = true
                    }
                } else if offsetDelta > 0 && isUserDrivenMotion {
                    scrollHUD.wasScrollingDownward = true
                }
            }
        }
        scrollHUD.lastQuantizedOffsetFromTop = metrics.quantizedOffsetFromTop
        scrollHUD.lastQuantizedDistanceFromBottom = metrics.quantizedDistanceFromBottom
        if metrics.contentHeight > 0 {
            scrollHUD.lastKnownContentHeight = metrics.contentHeight
        }

        scrollHUD.pendingGeometryMetrics = metrics
        if shouldWakeStepper {
            scrollHUD.pendingGeometryWakeStepper = true
        }
        guard !scrollHUD.hasScheduledGeometryCommit else { return }
        scrollHUD.hasScheduledGeometryCommit = true
        DispatchQueue.main.async {
            scrollHUD.hasScheduledGeometryCommit = false
            guard let latest = scrollHUD.pendingGeometryMetrics else { return }
            scrollHUD.pendingGeometryMetrics = nil
            let wakeNeeded = scrollHUD.pendingGeometryWakeStepper
            scrollHUD.pendingGeometryWakeStepper = false

            if wakeNeeded {
                wakeStepper()
            }
            scheduleOvershootHeal(overshoot: latest.overshoot, proxy: proxy)
            guard latest.viewportHeight > 0, latest.contentHeight > 0 else { return }

            let effectiveVH = currentViewportHeight > 0 ? currentViewportHeight : latest.viewportHeight
            let anchorMaxY = effectiveVH + latest.quantizedDistanceFromBottom
            let isLastRowReady = scrollHUD.includesTail
            let isContentFitting = isLastRowReady && latest.contentHeight <= effectiveVH
            let isAtTrueBottom = ChatScrollBottomPolicy.isWithinRefollowZone(
                distanceFromBottom: latest.quantizedDistanceFromBottom,
                includesTail: isLastRowReady,
                isContentFitting: isContentFitting
            )
            // 视觉与逻辑统一的「已在底部」阈值（<= 64pt，含底端橡皮筋回弹负值）：
            // 与隐藏回底按钮、清理书签及下滑恢复跟底保持单一真源，消除 25~64pt 幽灵书签与僵尸态。
            let isVisuallyAtBottom = ChatScrollBottomPolicy.isAtBottom(
                distanceFromBottom: latest.quantizedDistanceFromBottom,
                includesTail: isLastRowReady,
                isContentFitting: isContentFitting
            )
            // 仅当用户主动手动向下滑回底部区间（<= 64pt）时，才恢复自动跟底并顺手清书签；绝不在上滑/停驻时误重置
            if isAtTrueBottom
                && !isContentFitting
                && scrollHUD.hasUserInteracted
                && scrollHUD.hasUserManuallyScrolledThisVisit
                && scrollHUD.wasScrollingDownward
                && !scrollHUD.isRecentlyProgrammaticScrolling
                && (scrollHUD.isUserDragging || scrollHUD.isScrollMoving) {
                focusMessageId = nil
                scrollHUD.enterFollowingBottom()
                ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
            }
            let suppressNearBottomDropForKeyboard = scrollHUD.isKeyboardPinningBottom
                && !scrollHUD.isUserDragging
                && !isVisuallyAtBottom
            let suppressNearBottomDropForProgrammaticBottom = scrollHUD.isAutoFollowing
                && scrollHUD.isRecentlyProgrammaticScrolling
                && !scrollHUD.isUserDragging
                && !isVisuallyAtBottom
            let suppressNearBottomDrop = suppressNearBottomDropForKeyboard || suppressNearBottomDropForProgrammaticBottom
            let didNearBottomChange = !suppressNearBottomDrop && isVisuallyAtBottom != scrollHUD.isNearBottom
            if didNearBottomChange {
                scrollHUD.isNearBottom = isVisuallyAtBottom
            }
            if isVisuallyAtBottom {
                hideStepperImmediately()
            }
            if didNearBottomChange || abs(latest.quantizedOffsetY - scrollHUD.lastTurnCheckOffsetY) >= 32 {
                scrollHUD.lastTurnCheckOffsetY = latest.quantizedOffsetY
                updateCurrentVisibleTurn(viewportHeight: effectiveVH)
            }
            handleStepperScrollProgress(anchorMaxY: anchorMaxY, isNear: suppressNearBottomDrop ? true : isVisuallyAtBottom)
        }
    }

    private func markCurrentMessagesSettled() {
        var next = settledMessageIds ?? Set<String>()
        for msg in viewModel.messages {
            next.insert(msg.id)
            next.insert(msg.stableRenderId)
        }
        settledMessageIds = next
    }

    private func runCachedSyncDimTask() async {
        guard isSyncingCachedChat && !isAwaitingEntryReveal else {
            if showDelayedCachedDim { showDelayedCachedDim = false }
            return
        }
        try? await Task.sleep(nanoseconds: UInt64(ChatScrollBottomPolicy.cachedSyncDimDelay * 1_000_000_000))
        guard !Task.isCancelled, isSyncingCachedChat, !isAwaitingEntryReveal else { return }
        showDelayedCachedDim = true
    }

    private func runEntryWaitTask(proxy: ScrollViewProxy) async {
        // A live snapshot replaces the stale-cache timeout with a new,
        // bounded measurement window. Never reveal on an old deadline.
        guard let wait = entryWait else { return }
        try? await Task.sleep(nanoseconds: UInt64(wait.timeout * 1_000_000_000))
        guard !Task.isCancelled, entryWait == wait else { return }
        if wait.shouldWaitForUnreadSync(
            isUnread: entryIsUnread,
            isSyncing: viewModel.isSyncingLive,
            isConnected: NetworkStatus.shared.isConnected
        ) {
            keepEntryLoader = true
            let remaining = ChatScrollBottomPolicy.initialSyncSettleDuration - wait.timeout
            try? await Task.sleep(nanoseconds: UInt64(remaining * 1_000_000_000))
            guard !Task.isCancelled, entryWait == wait else { return }
        }
        commitEntryAlignmentIfNeeded(
            proxy: proxy,
            isPostNetworkRefresh: viewModel.liveSyncCompletedTick > 0,
            allowStaleFallback: true
        )
        hasRevealedEntry = true
    }

    private func handleLiveSyncCompletedTick(proxy: ScrollViewProxy) {
        guard !viewModel.messages.isEmpty else { return }
        markCurrentMessagesSettled()
        let resolvedTarget = resolveEntryScrollTarget()
        let targetUnreadId: String? = {
            if case .unreadAgentStart(let id) = resolvedTarget { return id }
            return nil
        }()
        let shouldRearmBottom = ChatScrollBottomPolicy.shouldRearmBottomSnapOnSyncEnd(
            hasBookmark: entryBookmark != nil,
            isUnreadEntry: entryIsUnread,
            targetIsBottom: resolvedTarget == .bottom,
            targetUnreadAgentId: targetUnreadId,
            lastAppliedEntryAnchorId: scrollHUD.lastAppliedEntryAnchorId,
            isAutoFollowing: scrollHUD.isAutoFollowing
        )
        if shouldRearmBottom {
            scrollHUD.rearmBottomEntrySettleIfUntouched(maxDuration: 0.45)
            if !scrollHUD.hasUserManuallyScrolledThisVisit && scrollHUD.isAutoFollowing {
                scrollHUD.bottomPinner?.armImmediateBottomSnapForWindowExpansion(
                    duration: ChatScrollBottomPolicy.entryBottomSnapWindowDuration
                )
            }
        }
        commitEntryAlignmentIfNeeded(proxy: proxy, isPostNetworkRefresh: true)
    }

    private func handleTargetScrollTurnIdChange(_ targetId: String?, proxy: ScrollViewProxy) {
        guard let requested = targetId else { return }
        targetScrollTurnId = nil
        if !hasExpandedInitialMessageWindow {
            initialWindowExpandTask?.cancel()
            initialWindowExpandTask = nil
            hasExpandedInitialMessageWindow = true
        }
        let resolvedTargetId = renderedRowID(for: requested)
        scrollHUD.cancelScrollHealAndJumpTasks()
        scrollHUD.pendingRefillCompensation = nil
        if resolvedTargetId != "BOTTOM_ANCHOR", viewModel.branchOrigin?.isSideQuestion == true,
           !visibleRenderedMessages.contains(where: { $0.id == resolvedTargetId }) {
            showSharedBranchContext = true
        }
        focusMessageId = resolvedTargetId == "BOTTOM_ANCHOR" ? nil : resolvedTargetId
        if resolvedTargetId == "BOTTOM_ANCHOR" {
            scrollHUD.hasUserManuallyScrolledThisVisit = true
            scrollHUD.enterFollowingBottom(clearEntrySettle: true)
            scrollHUD.isNearBottom = true
            scrollHUD.markProgrammaticScroll()
            ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
            scrollHUD.bottomPinner?.stopAllAnimations()
            scheduleCoalescedScrollToBottom(proxy: proxy, animated: false, refreshHUD: true)
        } else {
            scrollHUD.enterUserBrowsing()
            scrollHUD.isNearBottom = false
            scrollHUD.readingAnchor = ChatPendingAnchor(
                messageId: resolvedTargetId,
                offsetFromTop: 0,
                isUnreadReplyStart: false,
                needsInitialAlignment: true,
                explicitJumpGraceUntil: CACurrentMediaTime() + ChatScrollBottomPolicy.explicitJumpAlignmentGraceDuration
            )
            scrollHUD.markProgrammaticScroll()
            scrollHUD.bottomPinner?.scheduleReadingAlignment()
        }
        highlightedTurnMessageId = resolvedTargetId
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            if highlightedTurnMessageId == resolvedTargetId {
                withAnimation(.easeOut(duration: 0.3)) {
                    highlightedTurnMessageId = nil
                }
            }
        }
    }
    
    var canScheduleAutoFocus: Bool {
        guard !hasAutoFocused, autoFocusTask == nil, !hasPendingInitialLaunchAction else { return false }
        return shouldAutoFocus && viewModel.messages.isEmpty
    }
    
    /// Keep a bounded, fully measured slice. Off-screen messages do not participate
    /// in layout, so no estimated prefix can change the offset under a finger.
    var messageWindow: ChatMessageWindow {
        if let frozen = scrollHUD.frozenGestureWindow { return frozen }
        return computeLiveMessageWindow()
    }

    private func computeLiveMessageWindow() -> ChatMessageWindow {
        let messages = visibleRenderedMessages
        let absorbed = viewModel.branchOrigin?.isSideQuestion == true
            ? [] : viewModel.cachedConsecutiveSubagentGrouping().absorbedIds
        let rows = absorbed.isEmpty ? messages : messages.filter { !absorbed.contains($0.id) }
        // A short unread reply or keyboard resize can resume following from
        // UIKit. An old focus must never hold subsequent replies off screen.
        let followsTail = hasInitiallyAligned && scrollHUD.isAutoFollowing
        let effectiveCenterId: String? = {
            if followsTail { return nil }
            if let focusMessageId { return focusMessageId }
            if !hasInitiallyAligned && entryIsUnread,
               let unreadAgentId = viewModel.latestAgentMessageId(in: rows) {
                return unreadAgentId
            }
            return nil
        }()
        let useBootstrapBudget = !hasExpandedInitialMessageWindow
        return ChatMessageWindow(
            rows,
            centeredOn: effectiveCenterId,
            retaining: followsTail ? nil : scrollHUD.readingAnchor?.messageId,
            thinking: shouldShowThinkingBubble
                ? .init(focus: viewModel.activeFocus, startedAt: viewModel.activeFocusStartedAt)
                : nil,
            capacity: useBootstrapBudget ? ChatMessageWindow.bootstrapCapacity : ChatMessageWindow.capacity,
            neighborByteBudget: useBootstrapBudget ? ChatMessageWindow.bootstrapNeighborByteBudget : ChatMessageWindow.neighborByteBudget
        )
    }

    func expandInitialMessageWindowIfNeeded(
        deferOneFrameForSplit: Bool = false,
        attempt: Int = 0,
        busyRetryCount: Int = 0
    ) {
        guard !hasExpandedInitialMessageWindow, !isPoppingBack else { return }
        initialWindowExpandTask?.cancel()
        initialWindowExpandTask = nil

        let currentWindow = messageWindow
        let willExpandRows = !(currentWindow.atStart && currentWindow.atEnd)

        if willExpandRows {
            let minBootstrapHold: CFTimeInterval = (isSplitDetail || deferOneFrameForSplit) ? 0.05 : 0.28
            let appearedAt = scrollHUD.viewAppearTimestamp
            let elapsed: CFTimeInterval = appearedAt > 0 ? max(0, CACurrentMediaTime() - appearedAt) : 0
            let remainingHold = minBootstrapHold - elapsed
            let bootstrapContentH = scrollHUD.underlyingScrollView?.contentSize.height ?? 0
            let waitingForBootstrapLayout = !viewModel.messages.isEmpty && bootstrapContentH <= 1 && attempt < 6

            if remainingHold > 0.005 || waitingForBootstrapLayout {
                let delaySec = max(remainingHold, waitingForBootstrapLayout ? 0.08 : 0.016)
                initialWindowExpandTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: UInt64(delaySec * 1_000_000_000))
                    guard !Task.isCancelled else { return }
                    expandInitialMessageWindowIfNeeded(
                        deferOneFrameForSplit: false,
                        attempt: waitingForBootstrapLayout ? attempt + 1 : attempt,
                        busyRetryCount: busyRetryCount
                    )
                }
                return
            }
        } else if deferOneFrameForSplit {
            initialWindowExpandTask = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 32_000_000)
                guard !Task.isCancelled else { return }
                expandInitialMessageWindowIfNeeded(
                    deferOneFrameForSplit: false,
                    attempt: attempt,
                    busyRetryCount: busyRetryCount
                )
            }
            return
        }

        let sv = scrollHUD.underlyingScrollView
        let isScrollingNow = scrollHUD.isGestureFrozen
            || scrollHUD.isUserDragging
            || scrollHUD.isScrollMoving
            || sv?.isTracking == true
            || sv?.isDragging == true
            || sv?.isDecelerating == true
        if isScrollingNow {
            if ChatScrollBottomPolicy.shouldRetryWindowExpansion(
                isScrollingNow: true,
                busyRetryCount: busyRetryCount
            ) {
                let retryDelayNs = UInt64(ChatScrollBottomPolicy.expansionBusyRetryDelay * 1_000_000_000)
                initialWindowExpandTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: retryDelayNs)
                    guard !Task.isCancelled else { return }
                    expandInitialMessageWindowIfNeeded(
                        deferOneFrameForSplit: false,
                        attempt: attempt,
                        busyRetryCount: busyRetryCount + 1
                    )
                }
            }
            return
        }

        if willExpandRows {
            if scrollHUD.isAutoFollowing {
                scrollHUD.rearmBottomEntrySettleIfUntouched(
                    maxDuration: ChatScrollBottomPolicy.expansionSnapWindowDuration
                )
                scrollHUD.bottomPinner?.armImmediateBottomSnapForWindowExpansion(
                    duration: ChatScrollBottomPolicy.expansionSnapWindowDuration
                )
            } else if scrollHUD.entryPhase == .anchoringTarget {
                if let anchor = scrollHUD.pendingAnchor ?? scrollHUD.readingAnchor {
                    scrollHUD.bottomPinner?.armPendingRefillCompensation(for: anchor)
                    focusMessageId = anchor.messageId
                }
                scrollHUD.bottomPinner?.scheduleReadingAlignment()
            } else {
                if scrollHUD.readingAnchor == nil,
                   let bookmark = scrollHUD.peekLiveBookmark(for: visibleRenderedMessages) {
                    scrollHUD.readingAnchor = ChatPendingAnchor(
                        bookmark: bookmark,
                        liveAlignedOffsetY: bookmark.fallbackContentOffsetY
                    )
                }
                if let anchor = scrollHUD.readingAnchor {
                    scrollHUD.bottomPinner?.armPendingRefillCompensation(for: anchor)
                    focusMessageId = anchor.messageId
                }
                scrollHUD.bottomPinner?.scheduleReadingAlignment()
            }
        }

        hasExpandedInitialMessageWindow = true
    }

    /// Refill on idle, retaining the same on-screen row and offset. Never shift
    /// the backing slice during a drag, deceleration or pending navigation.
    private func refillMessageWindowIfNeeded(_ window: ChatMessageWindow) {
        guard !scrollHUD.isAutoFollowing, !scrollHUD.isScrollMoving, !scrollHUD.isUserDragging,
              !preserveScrollOnReturn, let anchor = scrollHUD.readingAnchor,
              let sv = scrollHUD.underlyingScrollView, !sv.isTracking, !sv.isDragging,
              !sv.isDecelerating else { return }
        let nearEnd = sv.contentSize.height - sv.bounds.maxY < sv.bounds.height
        if let center = window.nextCenter(around: anchor.messageId, nearEnd: nearEnd),
           center != focusMessageId {
            // While implicitly anchored at tail (`focusMessageId == nil`), keeping the tail row
            // as center does not shift any rows; `retaining: readingAnchor.messageId` already
            // guards against live appends without forcing an idle body rebuild.
            if !(focusMessageId == nil && window.atEnd && center == window.rows.last?.id) {
                scrollHUD.bottomPinner?.armPendingRefillCompensation(for: anchor)
                focusMessageId = center
                scrollHUD.bottomPinner?.scheduleReadingAlignment()
            }
        }
        if window.atStart && sv.contentOffset.y + sv.adjustedContentInset.top <= 140,
                  viewModel.hasMore, !viewModel.isLoading, !scrollHUD.isRecentlyProgrammaticScrolling {
            triggerAutoLoadOlderMessages()
        }
    }

    private func makeMessagesListView(proxy: ScrollViewProxy, viewportHeight: CGFloat, window: ChatMessageWindow) -> ChatMessagesListView {
        ChatMessagesListView(
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            voiceCall: voiceCall,
            narrationPlayer: narrationPlayer,
            viewportHeight: viewportHeight,
            window: window,
            highlightedTurnMessageId: highlightedTurnMessageId,
            showsCollapsedFloatingActivityPill: showsCollapsedFloatingActivityPill,
            hasInitiallyAligned: hasInitiallyAligned,
            settledMessageIds: settledMessageIds,
            isInputFocused: isInputFocused,
            initialKeyboardLatch: initialKeyboardLatch,
            showSharedBranchContext: $showSharedBranchContext,
            showPromoteSideQuestionDialog: $showPromoteSideQuestionDialog,
            selectedSubagentDetail: $selectedSubagentDetail,
            pendingForkStepIndex: $pendingForkStepIndex,
            btwSheetPresentation: $btwSheetPresentation,
            previewBubbleGallery: $previewBubbleGallery,
            previewVideoItem: $previewVideoItem,
            bubbleShareCardPresentation: $bubbleShareCardPresentation,
            bubbleTextSelectionPresentation: $bubbleTextSelectionPresentation,
            preserveScrollOnReturn: $preserveScrollOnReturn,
            onTriggerAutoLoadOlderMessages: { triggerAutoLoadOlderMessages() },
            onHandlePendingAnchorSpan: { span, msgId in handlePendingAnchorSpan(span, for: msgId) },
            onFollowStreamGrowth: { followStreamGrowth(proxy: proxy) },
            onCancel: { handleCancel() },
            onShareContext: { msg in shareContext(for: msg) },
            onFocusInputAfterQuote: {
                if viewModel.pendingInteraction == nil {
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                        isInputFocused = true
                    }
                }
            },
            onDismissLaunchpadKeyboard: {
                if isInputFocused || initialKeyboardLatch {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            },
            onLaunchpadFillPrompt: { prompt in
                viewModel.inputText = prompt
                if prompt.contains("[") && prompt.contains("]") {
                    viewModel.pendingPlaceholderSearchStartUTF16 = 0
                    viewModel.pendingSelectFirstPlaceholder = true
                }
                hasAutoFocused = true
                isInputFocused = true
            },
            onLaunchpadSelectWorkflowTemplate: { templatePrompt in
                viewModel.applyWorkflowTemplate(templatePrompt)
                hasAutoFocused = true
                isInputFocused = true
            },
            onLaunchpadSelectSlashCommand: { cmd in
                if cmd.name.lowercased() == "workflow" && (cmd.definitionPath ?? "").isEmpty {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    showWorkflowTemplateSheet = true
                } else {
                    viewModel.selectSlashCommand(cmd)
                    hasAutoFocused = true
                    isInputFocused = true
                }
            },
            onLaunchpadSwitchWorkspace: {
                autoFocusTask?.cancel()
                hasAutoFocused = true
                initialKeyboardLatch = false
                isInputFocused = false
                showDraftWorkspaceSwitcher = true
            },
            onLaunchpadTapDirtyFiles: {
                if !viewModel.isDraftConversation {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    viewModel.openGitSheet()
                } else {
                    viewModel.inputText = String(localized: "请先检查当前未提交的改动，指出潜在风险并给出优化建议")
                    hasAutoFocused = true
                    isInputFocused = true
                }
            },
            onLaunchpadDismissKeyboard: {
                autoFocusTask?.cancel()
                hasAutoFocused = true
                initialKeyboardLatch = false
                isInputFocused = false
                UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
            },
            onLaunchpadOpenWorkflowTemplates: {
                autoFocusTask?.cancel()
                hasAutoFocused = true
                initialKeyboardLatch = false
                isInputFocused = false
                showWorkflowTemplateSheet = true
            }
        )
    }

    var shouldShowThinkingBubble: Bool {
        (viewModel.isAwaitingResponse || viewModel.isRunning) && (viewModel.messages.last?.isToolBatch != true)
    }

    private func handlePendingAnchorSpan(_ span: RowVerticalSpan, for messageId: String) {
        if scrollHUD.entryPhase == .anchoringTarget,
           scrollHUD.pendingAnchor?.messageId == messageId,
           !scrollHUD.hasUserManuallyScrolledThisVisit,
           scrollHUD.bottomPinner?.applyPendingAnchorIfReady(using: span) == true {
            syncPostEntryVisualState()
            if entryWait == .anchor { hasRevealedEntry = true }
        }
    }
    
    /// 基于 `ChatScrollContentSpace` 静态行坐标与底层 `UIScrollView` 实时偏移推算当前视口内的可见消息区间，
    /// 完全取代逐行 120Hz `GeometryReader` + `PreferenceKey` 归约。
    func computeVisibleMessageSpans(
        viewportHeight: CGFloat,
        margin: CGFloat = -8
    ) -> (spans: [(id: String, minY: CGFloat, maxY: CGFloat)], effectiveHeight: CGFloat) {
        let effectiveHeight = viewportHeight > 0 ? viewportHeight : (currentViewportHeight > 0 ? currentViewportHeight : 600)
        let visibleTopContentY: CGFloat
        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let originY = scrollHUD.bottomPinner?.contentOriginYInScrollView() ?? 0
            visibleTopContentY = sv.contentOffset.y + sv.adjustedContentInset.top - originY
        } else if let qTop = scrollHUD.lastQuantizedOffsetFromTop {
            visibleTopContentY = max(0, qTop)
        } else {
            visibleTopContentY = 0
        }

        let rendered = messageWindow.rows
        let minVisibleY = -margin
        let maxVisibleY = effectiveHeight + margin
        var result: [(id: String, minY: CGFloat, maxY: CGFloat)] = []
        result.reserveCapacity(min(rendered.count, 16))
        for msg in rendered {
            guard let span = scrollHUD.liveRowSpan(for: msg.id) else { continue }
            let viewMinY = span.minY - visibleTopContentY
            let viewMaxY = span.maxY - visibleTopContentY
            if viewMaxY > minVisibleY && viewMinY < maxVisibleY {
                result.append((id: msg.id, minY: viewMinY, maxY: viewMaxY))
            }
        }
        return (result, effectiveHeight)
    }

    func updateCurrentVisibleTurn(viewportHeight: CGFloat) {
        let (visibleInViewport, effectiveHeight) = computeVisibleMessageSpans(
            viewportHeight: viewportHeight,
            margin: -8
        )
        let anchorY = effectiveHeight * 0.45
        let bestGeo = visibleInViewport.min { a, b in
            let distA: CGFloat = (anchorY >= a.minY && anchorY <= a.maxY) ? 0 : min(abs(a.minY - anchorY), abs(a.maxY - anchorY))
            let distB: CGFloat = (anchorY >= b.minY && anchorY <= b.maxY) ? 0 : min(abs(b.minY - anchorY), abs(b.maxY - anchorY))
            if abs(distA - distB) > 1 {
                return distA < distB
            }
            return a.minY > b.minY
        }

        // Fast path: before initial alignment or while pinned near bottom (without a locked outline turn),
        // avoid eagerly materializing full `ConversationTurn` summaries solely to read the latest turn index.
        if scrollHUD.lockedTurnIndex == nil && (!hasInitiallyAligned || scrollHUD.isNearBottom) {
            let lastIdx = viewModel.turnsCount > 0 ? viewModel.latestTurnIndex : 1
            if scrollHUD.currentVisibleTurnIndex != lastIdx {
                scrollHUD.currentVisibleTurnIndex = lastIdx
            }
            return
        }

        let turns = viewModel.turns
        guard !turns.isEmpty else {
            if scrollHUD.currentVisibleTurnIndex != 1 { scrollHUD.currentVisibleTurnIndex = 1 }
            return
        }
        
        // 1. 若用户刚从大纲导轨手动点选了某一轮，且尚未手动拖动滚动条，保持所选轮次
        if let locked = scrollHUD.lockedTurnIndex, turns.contains(where: { $0.turnIndex == locked }) {
            if scrollHUD.currentVisibleTurnIndex != locked {
                scrollHUD.currentVisibleTurnIndex = locked
            }
            return
        }
        
        // 2. 若初始尚未完成滚动对齐，或当前位于会话底部区域，直接对应最新一轮
        if !hasInitiallyAligned || scrollHUD.isNearBottom {
            let lastIdx = turns.last?.turnIndex ?? 1
            if scrollHUD.currentVisibleTurnIndex != lastIdx {
                scrollHUD.currentVisibleTurnIndex = lastIdx
            }
            return
        }
        
        // 3. 根据当前视口内可见的消息几何位置，计算处于阅读视觉重心处的消息所属轮次
        guard !visibleInViewport.isEmpty else { return }
        
        // 若首条已加载消息已在视口顶部附近，定位到它实际所属的轮次（避免未加载更早历史时误报第 1 轮）
        if let firstMsgId = viewModel.messages.first?.id,
           let firstGeo = visibleInViewport.first(where: { $0.id == firstMsgId }),
           firstGeo.minY >= -24 {
            let firstLoadedIdx = turns.first(where: { $0.messages.contains(where: { $0.id == firstMsgId }) })?.turnIndex
                ?? (viewModel.hasMore ? nil : turns.first?.turnIndex)
            if let resolved = firstLoadedIdx, scrollHUD.currentVisibleTurnIndex != resolved {
                scrollHUD.currentVisibleTurnIndex = resolved
            }
            return
        }
        
        if let targetId = bestGeo?.id,
           let matchedTurn = turns.first(where: { $0.messages.contains(where: { $0.id == targetId }) }) {
            if scrollHUD.currentVisibleTurnIndex != matchedTurn.turnIndex {
                scrollHUD.currentVisibleTurnIndex = matchedTurn.turnIndex
            }
        }
    }
    
    func shareContext(for message: ChatMessage) -> ShareCardContext {
        var question: ChatMessage?
        if let idx = viewModel.messages.firstIndex(where: { $0.id == message.id }) {
            for candidate in viewModel.messages[..<idx].reversed() {
                if case .user = candidate.sender {
                    question = candidate.hasQuestionContent ? candidate : nil
                    break
                }
            }
        }
        let badge = ShareCardContext.resolveModel(
            for: message,
            in: viewModel.messages,
            activeModel: viewModel.activeModel,
            activeModelName: viewModel.activeModelName
        )
        return ShareCardContext(
            sessionTitle: viewModel.currentTitle,
            modelName: badge.name,
            modelIsClaude: badge.isClaude,
            startedAtISO: viewModel.startedAt,
            previousMessage: question
        )
    }
    
    func triggerAutoLoadOlderMessages() {
        guard viewModel.hasMore, !viewModel.isLoadingOlder else { return }
        Task {
            await viewModel.loadOlderMessages(beforeApplyPrepend: {
                guard !scrollHUD.isAutoFollowing, !scrollHUD.isUserDragging, !scrollHUD.isScrollMoving,
                      let bookmark = scrollHUD.peekLiveBookmark(for: visibleRenderedMessages) else { return }
                let anchor = ChatPendingAnchor(
                    bookmark: bookmark,
                    liveAlignedOffsetY: bookmark.fallbackContentOffsetY
                )
                scrollHUD.readingAnchor = anchor
                scrollHUD.bottomPinner?.armPendingRefillCompensation(for: anchor)
                focusMessageId = bookmark.anchorMessageId
            })
        }
    }

    // MARK: - Prompt Jump Stepper Helpers

    /// 判断当前消息列表是否完整容纳于视口内（无纵向溢出可滚动距离）。
    func isScrollContentFitting() -> Bool {
        guard scrollHUD.includesTail else { return false }
        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            return maxY <= minY + 1
        }
        return currentViewportHeight > 0 && scrollHUD.messagesContentHeight <= currentViewportHeight
    }

    /// 从底层 UIScrollView 实时读取精确距底距离（0 表示已贴最底或整屏内容未超视口），避免量化延迟导致底部误弹回底按钮
    func liveDistanceFromBottom() -> CGFloat {
        guard scrollHUD.includesTail else { return .greatestFiniteMagnitude }
        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            if maxY <= minY + 1 {
                return 0
            }
            return max(0, maxY - sv.contentOffset.y)
        }
        return max(0, scrollHUD.lastQuantizedDistanceFromBottom)
    }

    func handleStepperScrollProgress(anchorMaxY: CGFloat, isNear: Bool) {
        if isNear || viewModel.messages.isEmpty || liveDistanceFromBottom() <= ChatScrollBottomPolicy.atBottomThreshold {
            hideStepperImmediately()
            scrollHUD.lastAnchorMaxY = anchorMaxY
            return
        }
        
        if scrollHUD.lastAnchorMaxY == 0 {
            scrollHUD.lastAnchorMaxY = anchorMaxY
            return
        }
        
        let delta = anchorMaxY - scrollHUD.lastAnchorMaxY
        scrollHUD.lastAnchorMaxY = anchorMaxY
        
        // 程序化自动追底或处于自动跟底态时，内容流式增高会导致 anchorMaxY 短暂增大，绝不应误弹回底按钮
        guard !scrollHUD.isRecentlyProgrammaticScrolling,
              scrollHUD.hasUserInteracted else { return }
        
        // 仅在主动拖动或滚动惯性减速期间更新跳轮条显隐，忽略静止态的异步布局收敛
        guard scrollHUD.isUserDragging || scrollHUD.isScrollMoving else { return }
        
        // 极端布局跳变防护（允许快速惯性滑动正常唤醒跳轮条）
        guard abs(delta) < 2000, abs(delta) > 2 else { return }
        
        if delta > 0 {
            // 上滑（翻看旧历史 / 内容向下，anchorMaxY 增加）-> 唤醒完全可见 (1.0)，重置渐隐定时器
            wakeStepper()
        } else {
            // 下滑（滑向底部新消息 / 内容向上，anchorMaxY 减小）-> 渐隐至轻透明（输入态保留可见回底按钮）
            dimStepperOnScrollDown()
        }
    }
    
    func wakeStepper() {
        guard !viewModel.messages.isEmpty,
              !scrollHUD.isNearBottom,
              liveDistanceFromBottom() >= ChatScrollBottomPolicy.stepperWakeThreshold else {
            if scrollHUD.isNearBottom || liveDistanceFromBottom() <= ChatScrollBottomPolicy.atBottomThreshold {
                hideStepperImmediately()
            }
            return
        }
        let targetAlpha: Double = isInputFocused ? 0.92 : 1.0
        let needsReveal = scrollHUD.stepperOpacity < (targetAlpha - 0.02)
        if needsReveal {
            withAnimation(.easeInOut(duration: 0.2)) {
                scrollHUD.stepperOpacity = targetAlpha
            }
        }
        let now = Date()
        if needsReveal || now.timeIntervalSince(scrollHUD.lastStepperScheduleAt) >= 0.35 {
            scrollHUD.lastStepperScheduleAt = now
            scheduleStepperTimers()
        }
    }
    
    func dimStepperOnScrollDown() {
        guard !viewModel.messages.isEmpty,
              !scrollHUD.isNearBottom,
              liveDistanceFromBottom() >= ChatScrollBottomPolicy.stepperWakeThreshold else {
            if scrollHUD.isNearBottom || liveDistanceFromBottom() <= ChatScrollBottomPolicy.atBottomThreshold {
                hideStepperImmediately()
            }
            return
        }
        let dimAlpha: Double = isInputFocused ? 0.58 : 0.3
        let needsDim = scrollHUD.stepperOpacity > dimAlpha
        if needsDim {
            withAnimation(.easeInOut(duration: 0.25)) {
                scrollHUD.stepperOpacity = dimAlpha
            }
        }
        let now = Date()
        guard needsDim || scrollHUD.stepperHideTask == nil || now.timeIntervalSince(scrollHUD.lastStepperScheduleAt) >= 0.35 else {
            return
        }
        scrollHUD.lastStepperScheduleAt = now
        scrollHUD.stepperDimTask?.cancel()
        scrollHUD.stepperHideTask?.cancel()
        guard !isInputFocused else { return }
        scrollHUD.stepperHideTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 10_000_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.35)) {
                scrollHUD.stepperOpacity = 0.0
            }
        }
    }
    
    func scheduleStepperTimers() {
        scrollHUD.stepperDimTask?.cancel()
        scrollHUD.stepperHideTask?.cancel()
        
        let dimAlpha: Double = isInputFocused ? 0.58 : 0.3
        let keepVisibleWhileFocused = isInputFocused
        // 停止滑动 3s 后，柔和渐隐（输入态下保持轻量可见，方便随时一键回底）
        scrollHUD.stepperDimTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 3_000_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.35)) {
                scrollHUD.stepperOpacity = dimAlpha
            }
        }
        if keepVisibleWhileFocused {
            return
        }
        
        // 停止滑动 10s 后，完全隐藏 (0.0)
        scrollHUD.stepperHideTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 10_000_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.35)) {
                scrollHUD.stepperOpacity = 0.0
            }
        }
    }
    
    func hideStepperImmediately() {
        scrollHUD.stepperDimTask?.cancel()
        scrollHUD.stepperHideTask?.cancel()
        if scrollHUD.stepperOpacity > 0 {
            withAnimation(.easeInOut(duration: 0.2)) {
                scrollHUD.stepperOpacity = 0.0
            }
        }
    }
    
    private func renderedRowID(for id: String) -> String {
        guard viewModel.branchOrigin?.isSideQuestion != true else { return id }
        let grouping = viewModel.cachedConsecutiveSubagentGrouping()
        guard grouping.absorbedIds.contains(id),
              let index = viewModel.messages.firstIndex(where: { $0.id == id }) else { return id }
        return viewModel.messages[..<index].last { grouping.groupByHeadId[$0.id] != nil }?.id ?? id
    }

    func jumpToMessage(in turn: ConversationTurn, messageId: String?) {
        guard let messageId, !messageId.isEmpty,
              viewModel.messages.contains(where: { $0.id == messageId }) else {
            jumpToTurn(turn)
            return
        }
        activeTurnJumpTask?.cancel()
        scrollHUD.cancelScrollHealAndJumpTasks()
        scrollHUD.enterUserBrowsing()
        scrollHUD.isNearBottom = false
        activeTurnJumpTask = nil
        jumpTransitionDimmed = false
        jumpingToTurnIndex = nil
        scrollHUD.lockedTurnIndex = turn.turnIndex
        scrollHUD.currentVisibleTurnIndex = turn.turnIndex
        targetScrollTurnId = messageId
    }

    func jumpToTurn(_ turn: ConversationTurn) {
        activeTurnJumpTask?.cancel()
        scrollHUD.cancelScrollHealAndJumpTasks()
        scrollHUD.enterUserBrowsing()
        scrollHUD.isNearBottom = false
        activeTurnJumpTask = nil
        if viewModel.messages.contains(where: { $0.id == turn.firstMessageId }) {
            jumpTransitionDimmed = false
            jumpingToTurnIndex = nil
            scrollHUD.lockedTurnIndex = turn.turnIndex
            scrollHUD.currentVisibleTurnIndex = turn.turnIndex
            targetScrollTurnId = turn.firstMessageId
            return
        }

        activeTurnJumpTask = Task { @MainActor in
            scrollHUD.markProgrammaticScroll(duration: 0.8)
            withAnimation(.easeOut(duration: 0.14)) {
                jumpingToTurnIndex = turn.turnIndex
                jumpTransitionDimmed = true
            }
            _ = await viewModel.loadMessagesThrough(
                targetMessageId: turn.firstMessageId,
                targetOffset: turn.messageOffset
            )
            guard !Task.isCancelled else { return }

            scrollHUD.enterUserBrowsing()
            scrollHUD.isNearBottom = false

            let resolvedId: String? = {
                if viewModel.messages.contains(where: { $0.id == turn.firstMessageId }) {
                    return turn.firstMessageId
                }
                if let startIdx = turn.startStepIndex,
                   let byStep = viewModel.messages.first(where: { $0.effectiveStepIndex == startIdx })?.id {
                    return byStep
                }
                if let matched = viewModel.turns.first(where: { $0.turnIndex == turn.turnIndex })?.messages.first?.id {
                    return matched
                }
                return nil
            }()

            activeTurnJumpTask = nil
            if let targetId = resolvedId {
                scrollHUD.lockedTurnIndex = turn.turnIndex
                scrollHUD.currentVisibleTurnIndex = turn.turnIndex
                targetScrollTurnId = targetId
            } else {
                scrollHUD.lockedTurnIndex = nil
                updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
            }
            withAnimation(.easeOut(duration: 0.22)) {
                jumpTransitionDimmed = false
                jumpingToTurnIndex = nil
            }
        }
    }

    private func jumpToPreviousTurn() {
        let turns = viewModel.turns
        guard !turns.isEmpty else { return }
        let targetIdx = max(1, (jumpingToTurnIndex ?? scrollHUD.currentVisibleTurnIndex) - 1)
        if let match = turns.first(where: { $0.turnIndex == targetIdx }) {
            jumpToTurn(match)
        }
    }
    
    private func jumpToNextTurnOrBottom() {
        let turns = viewModel.turns
        guard !turns.isEmpty else { return }
        let lastIdx = turns.last?.turnIndex ?? 1
        let current = jumpingToTurnIndex ?? scrollHUD.currentVisibleTurnIndex
        if current < lastIdx {
            let targetIdx = current + 1
            if let match = turns.first(where: { $0.turnIndex == targetIdx }) {
                wakeStepper()
                jumpToTurn(match)
            }
        } else {
            forceJumpToBottom()
        }
    }
    
    private func forceJumpToTop() {
        if let firstTurn = viewModel.turns.first {
            wakeStepper()
            jumpToTurn(firstTurn)
        } else if let firstId = viewModel.messages.first?.id {
            scrollHUD.enterUserBrowsing()
            scrollHUD.isNearBottom = false
            targetScrollTurnId = firstId
        }
    }

    func forceJumpToBottom() {
        activeTurnJumpTask?.cancel()
        activeTurnJumpTask = nil
        if jumpTransitionDimmed || jumpingToTurnIndex != nil {
            withAnimation(.easeOut(duration: 0.16)) {
                jumpTransitionDimmed = false
                jumpingToTurnIndex = nil
            }
        }
        scrollHUD.lockedTurnIndex = nil
        scrollHUD.currentVisibleTurnIndex = viewModel.turns.last?.turnIndex ?? 1
        hideStepperImmediately()
        targetScrollTurnId = "BOTTOM_ANCHOR"
    }
}

/// 独立观察 `scrollHUD` 的浮动跳轮条容器，避免 `stepperOpacity` / `currentVisibleTurnIndex` 变化触发整页消息列表重算。
private struct ChatStepperOverlayView: View {
    let scrollHUD: ChatScrollHUDState
    let totalTurns: Int
    let isInputFocused: Bool
    let onJumpPrevious: () -> Void
    let onJumpNextOrBottom: () -> Void
    let onForceJumpBottom: () -> Void
    let onForceJumpTop: () -> Void

    var body: some View {
        let baseOpacity = scrollHUD.stepperOpacity
        let effectiveOpacity = isInputFocused ? max(baseOpacity, 0.58) : baseOpacity
        let currentTurn = scrollHUD.currentVisibleTurnIndex
        if effectiveOpacity > 0.01 && !scrollHUD.isNearBottom {
            PromptJumpStepperView(
                currentTurn: currentTurn,
                totalTurns: totalTurns,
                isAtTop: currentTurn <= 1,
                isAtLastTurn: currentTurn >= totalTurns,
                compactBottomOnly: isInputFocused,
                onJumpPrevious: onJumpPrevious,
                onJumpNextOrBottom: onJumpNextOrBottom,
                onForceJumpBottom: onForceJumpBottom,
                onForceJumpTop: onForceJumpTop
            )
            .opacity(effectiveOpacity)
            .allowsHitTesting(effectiveOpacity > 0.05)
            .animation(.easeInOut(duration: 0.2), value: isInputFocused)
            .transition(.opacity)
        }
    }
}

/// 通过 `Equatable` 隔离每条历史消息行：滚动、输入框打字或顶部状态变更时，内容未变的消息行跳过 body 重建与 Markdown 块求值。
private struct EquatableMessageRow: View, Equatable {
    let message: ChatMessage
    let isActive: Bool
    let isActivePlan: Bool
    let isScheduledTaskPrompt: Bool
    let deliveryStatus: MessageDeliveryStatus?
    let isHighlighted: Bool
    let canRevert: Bool
    let attachedSideQuestions: [SideQuestionCardItem]
    let attachedCIRuns: [CIRunItem]
    let canInsertToParent: Bool
    let canPromoteToStandalone: Bool
    let isPromoteDisabled: Bool
    let isPromotingToStandalone: Bool
    let timeDividerText: String?
    let previousTimestamp: String?
    let scrollHUD: ChatScrollHUDState
    let onFollowStreamGrowth: () -> Void
    let onUndo: (ChatMessage) -> Void
    let onExportMarkdown: (String) -> Void
    let onCompact: () -> Void
    let onStartNewSession: () -> Void
    let onStopWorkflow: () -> Void
    let onSelectSubagent: (SubagentItem) -> Void
    let onFork: (ChatMessage) -> Void
    let onNarrate: (String) -> Void
    let onAskBtw: (Int?, String) -> Void
    let onOpenSideQuestion: (String) -> Void
    let onInsertToParent: (String) -> Void
    let onPromoteToStandalone: () -> Void
    let makeShareContext: () -> ShareCardContext
    let onPreviewGallery: (ImageGalleryData) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onPresentShareCard: (BubbleShareCardPresentation) -> Void
    let onPresentTextSelection: (BubbleTextSelectionPresentation) -> Void
    let onQuoteSelection: (String) -> Void
    let onSideQuestionSelection: (Int?, String) -> Void
    let activeGuestShare: GuestShareState?
    let liveSharePermissionMode: String
    let canShareFromHere: Bool
    let onShareFromHere: (ChatMessage) -> Void
    let onRefreshCIRun: (CIRunItem) async -> Void
    let onToggleCIWatch: (CIRunItem, Bool) async -> Void
    let onToggleCIAutoWatchRepo: (CIRunItem, Bool) async -> Void
    let onHideCIRun: (CIRunItem) -> Void

    static func == (lhs: EquatableMessageRow, rhs: EquatableMessageRow) -> Bool {
        lhs.message == rhs.message
            && lhs.isActive == rhs.isActive
            && lhs.isActivePlan == rhs.isActivePlan
            && lhs.isScheduledTaskPrompt == rhs.isScheduledTaskPrompt
            && lhs.deliveryStatus == rhs.deliveryStatus
            && lhs.isHighlighted == rhs.isHighlighted
            && lhs.canRevert == rhs.canRevert
            && lhs.attachedSideQuestions == rhs.attachedSideQuestions
            && lhs.attachedCIRuns == rhs.attachedCIRuns
            && lhs.canInsertToParent == rhs.canInsertToParent
            && lhs.canPromoteToStandalone == rhs.canPromoteToStandalone
            && lhs.isPromoteDisabled == rhs.isPromoteDisabled
            && lhs.isPromotingToStandalone == rhs.isPromotingToStandalone
            && lhs.timeDividerText == rhs.timeDividerText
            && lhs.previousTimestamp == rhs.previousTimestamp
            && lhs.activeGuestShare == rhs.activeGuestShare
            && lhs.liveSharePermissionMode == rhs.liveSharePermissionMode
            && lhs.canShareFromHere == rhs.canShareFromHere
    }

    var body: some View {
        let bubble: (ChatMessage, Bool) -> MessageBubbleView = { msg, streaming in
            MessageBubbleView(
                message: msg,
                isActiveToolBatch: isActive,
                isActivePlan: isActivePlan,
                isStreaming: streaming,
                isScheduledTaskPrompt: isScheduledTaskPrompt,
                deliveryStatus: deliveryStatus,
                onUndo: canRevert ? onUndo : nil,
                onExportMarkdown: onExportMarkdown,
                onCompact: onCompact,
                onStartNewSession: onStartNewSession,
                onStopWorkflow: onStopWorkflow,
                onSelectSubagent: onSelectSubagent,
                onFork: onFork,
                onNarrate: onNarrate,
                onAskBtw: onAskBtw,
                onInsertToParent: canInsertToParent ? onInsertToParent : nil,
                onPromoteToStandalone: canPromoteToStandalone ? onPromoteToStandalone : nil,
                isPromoteDisabled: isPromoteDisabled,
                isPromotingToStandalone: isPromotingToStandalone,
                makeShareContext: makeShareContext,
                onPreviewGallery: onPreviewGallery,
                onPreviewVideo: onPreviewVideo,
                onPresentShareCard: onPresentShareCard,
                onPresentTextSelection: onPresentTextSelection,
                onQuoteSelection: onQuoteSelection,
                onSideQuestionSelection: onSideQuestionSelection,
                onShareFromHere: canShareFromHere ? onShareFromHere : nil
            )
        }
        let showSwipeRail = (message.isUser || message.isAgent) && message.timestamp != nil
        let railTimeText = showSwipeRail ? MessageTimestampFormatter.railTimeLabel(for: message.timestamp) : nil
        let railDurationText: String? = (showSwipeRail && message.isAgent && !isActive)
            ? MessageTimestampFormatter.durationLabel(
                durationMs: message.durationMs,
                messageTimestamp: message.timestamp,
                previousTimestamp: previousTimestamp
            )
            : nil
        let isCompactToolLine = message.isToolBatch && !isActive && AppSettings.shared.shouldCollapseTools
        let offsetFactor: CGFloat = (message.isAgent || isCompactToolLine)
            ? MessageTimestampRevealState.leftPaddedFactor
            : 1.0
        VStack(alignment: .leading, spacing: 2) {
            if let share = activeGuestShare {
                GuestShareStartDivider(
                    share: share,
                    livePermissionMode: liveSharePermissionMode
                )
            }
            if let divider = timeDividerText, !divider.isEmpty {
                HStack {
                    Spacer(minLength: 0)
                    Text(divider)
                        .font(.system(size: 12, weight: .regular).monospacedDigit())
                        .foregroundColor(.secondary.opacity(0.82))
                    Spacer(minLength: 0)
                }
                .padding(.top, 12)
                .padding(.bottom, 12)
                .accessibilityAddTraits(.isHeader)
            }
            MessageTimestampSwipeRow(
                revealState: scrollHUD.timestampReveal,
                offsetFactor: offsetFactor,
                timeText: railTimeText,
                durationText: railDurationText
            ) {
                if message.isAgent {
                    // 流式文本按稳定速度播放，并在播放过程中由底层 UIScrollView 同步贴底
                    PacedAgentRow(
                        message: message,
                        isActive: isActive,
                        scrollHUD: scrollHUD,
                        onGrow: onFollowStreamGrowth
                    ) { pacedMessage, isStreaming in
                        bubble(pacedMessage, isStreaming)
                    }
                } else {
                    bubble(message, false)
                }
            }
            if !attachedCIRuns.isEmpty {
                VStack(spacing: 10) {
                    ForEach(attachedCIRuns) { ciRun in
                        MessageTimestampSwipeRow(
                            revealState: scrollHUD.timestampReveal,
                            offsetFactor: 1.0,
                            timeText: MessageTimestampFormatter.railTimeLabel(for: ciRun.startedAt ?? ciRun.updatedAt),
                            durationText: nil
                        ) {
                            CIWorkflowCardView(
                                run: ciRun,
                                onRefresh: { await onRefreshCIRun(ciRun) },
                                onToggleWatch: { enabled in await onToggleCIWatch(ciRun, enabled) },
                                onToggleAutoWatchRepo: { autoWatch in await onToggleCIAutoWatchRepo(ciRun, autoWatch) },
                                onHide: { onHideCIRun(ciRun) }
                            )
                            .equatable()
                            .padding(.horizontal, 14)
                        }
                    }
                }
                .padding(.top, 6)
                .padding(.bottom, 2)
            }
            if !attachedSideQuestions.isEmpty {
                MessageTimestampSwipeOffsetContainer(
                    revealState: scrollHUD.timestampReveal,
                    offsetFactor: 1.0,
                    content: SideQuestionInlineCardsSection(
                        items: attachedSideQuestions,
                        onOpen: onOpenSideQuestion
                    )
                )
            }
        }
        .overlay(
            Group {
                if isHighlighted {
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(Color.indigo, lineWidth: 2)
                        .shadow(color: Color.indigo.opacity(0.35), radius: 6)
                        .padding(.horizontal, 2)
                        .transition(.opacity)
                }
            }
        )
    }
}

/// Isolated leaf wrapper subscribing to `MessageTimestampRevealState.dragOffset` so left-swipe
/// timestamp reveal animates smoothly at 120Hz without re-evaluating `ChatView`, `EquatableMessageRow`,
/// or `MessageBubbleView` builders (content is stored by value, not as a re-invoked closure).
/// All stream rows (including Todolist `StepPlanCardView`, tool batches, subagents, workflows, and errors)
/// ride inside this container with iMessage-style differential parallax (`offsetFactor`) so every element
/// moves cohesively and right edges line up cleanly beside the timestamp rail.
private struct MessageTimestampSwipeRow<Content: View>: View {
    let revealState: MessageTimestampRevealState
    let offsetFactor: CGFloat
    let timeText: String?
    let durationText: String?
    let content: Content

    init(
        revealState: MessageTimestampRevealState,
        offsetFactor: CGFloat = 1.0,
        timeText: String?,
        durationText: String?,
        @ViewBuilder content: () -> Content
    ) {
        self.revealState = revealState
        self.offsetFactor = offsetFactor
        self.timeText = timeText
        self.durationText = durationText
        self.content = content()
    }

    var body: some View {
        ZStack(alignment: .bottomTrailing) {
            MessageTimestampSwipeOffsetContainer(
                revealState: revealState,
                offsetFactor: offsetFactor,
                content: content
            )
            if let timeText {
                MessageTimestampSwipeRailOverlay(
                    revealState: revealState,
                    timeText: timeText,
                    durationText: durationText
                )
            }
        }
    }
}

private struct MessageTimestampSwipeOffsetContainer<Content: View>: View {
    let revealState: MessageTimestampRevealState
    let offsetFactor: CGFloat
    let content: Content

    var body: some View {
        content
            .offset(x: -revealState.dragOffset * offsetFactor)
    }
}

/// Always-mounted lightweight overlay so spring snap-back (`dragOffset -> 0`) smoothly fades out
/// along the spring curve instead of unmounting on frame 0.
private struct MessageTimestampSwipeRailOverlay: View {
    let revealState: MessageTimestampRevealState
    let timeText: String
    let durationText: String?

    var body: some View {
        let drag = revealState.dragOffset
        let progress = min(1.0, max(0.0, Double((drag - 8.0) / 40.0)))
        VStack(alignment: .trailing, spacing: 1.5) {
            Text(timeText)
                .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                .foregroundColor(.secondary)
                .lineLimit(1)
                .minimumScaleFactor(0.72)
                .allowsTightening(true)
            if let dur = durationText, !dur.isEmpty {
                Text(dur)
                    .font(.system(size: 9.5).monospacedDigit())
                    .foregroundColor(.secondary.opacity(0.78))
                    .lineLimit(1)
                    .minimumScaleFactor(0.72)
                    .allowsTightening(true)
            }
        }
        .frame(width: 54, alignment: .trailing)
        .padding(.trailing, 10)
        .padding(.bottom, 8)
        .opacity(progress)
        .offset(x: CGFloat(1.0 - progress) * 14.0)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}

private struct ChatScrollPhaseCompatModifier: ViewModifier {
    let onInteracting: () -> Void
    let onTracking: () -> Void
    let onDeceleratingOrAnimating: () -> Void
    let onIdle: () -> Void
    let onUnknown: (Bool) -> Void

    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            content.onScrollPhaseChange { _, newPhase in
                switch newPhase {
                case .interacting:
                    onInteracting()
                case .tracking:
                    onTracking()
                case .decelerating, .animating:
                    onDeceleratingOrAnimating()
                case .idle:
                    onIdle()
                @unknown default:
                    onUnknown(newPhase.isScrolling)
                }
            }
        } else {
            content
        }
    }
}

/// Unbounded vertical stack for non-lazy ScrollView message lists.
/// Unlike SwiftUI's `VStack`, which splits finite placed bounds height via `remaining / k`
/// across vertically flexible rows (truncating tall bubbles with `...` and leaving the
/// unallocated budget as phantom white space below `BOTTOM_ANCHOR`), every subview is
/// measured and placed with `height: nil` so total stack height always equals the exact sum
/// of its placed rows.
private struct UnboundedVerticalStackLayout: Layout {
    let spacing: CGFloat
    let placementNotifier: ChatLayoutPlacementNotifier?

    init(spacing: CGFloat, placementNotifier: ChatLayoutPlacementNotifier? = nil) {
        self.spacing = spacing
        self.placementNotifier = placementNotifier
    }

    struct Cache {
        var measuredWidth: CGFloat? = nil
        var isValid: Bool = false
        var heights: [CGFloat] = []
        var maxWidth: CGFloat = 0
        var totalHeight: CGFloat = 0
    }

    func makeCache(subviews: Subviews) -> Cache {
        Cache()
    }

    func updateCache(_ cache: inout Cache, subviews: Subviews) {
        cache.isValid = false
    }

    private func ensureMeasured(width: CGFloat?, subviews: Subviews, cache: inout Cache) {
        if cache.isValid && cache.heights.count == subviews.count {
            let sameWidth: Bool = {
                switch (cache.measuredWidth, width) {
                case (nil, nil): return true
                case let (a?, b?): return abs(a - b) < 0.25
                default: return false
                }
            }()
            if sameWidth { return }
        }
        var heights: [CGFloat] = []
        heights.reserveCapacity(subviews.count)
        var maxW: CGFloat = 0
        var totalH: CGFloat = 0
        let childProposal = ProposedViewSize(width: width, height: nil)
        for (idx, subview) in subviews.enumerated() {
            let size = subview.sizeThatFits(childProposal)
            let h = size.height.isFinite ? max(0, size.height) : 0
            let w = size.width.isFinite ? max(0, size.width) : 0
            heights.append(h)
            if w > maxW { maxW = w }
            totalH += h
            if idx > 0 {
                totalH += spacing
            }
        }
        cache.measuredWidth = width
        cache.isValid = true
        cache.heights = heights
        cache.maxWidth = maxW
        cache.totalHeight = totalH
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) -> CGSize {
        guard !subviews.isEmpty else { return .zero }
        let width: CGFloat? = {
            if let w = proposal.width, w.isFinite, w > 0 { return w }
            return nil
        }()
        // A web view or image can resize without changing the list or its width.
        // Only reuse the measurement for the matching placement pass.
        cache.isValid = false
        ensureMeasured(width: width, subviews: subviews, cache: &cache)
        return CGSize(width: width ?? cache.maxWidth, height: cache.totalHeight)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout Cache) {
        guard !subviews.isEmpty else { return }
        let width: CGFloat? = bounds.width.isFinite && bounds.width > 0 ? bounds.width : nil
        ensureMeasured(width: width, subviews: subviews, cache: &cache)
        var y = bounds.minY
        let centerX = bounds.midX
        for (idx, subview) in subviews.enumerated() {
            let h = idx < cache.heights.count ? cache.heights[idx] : 0
            subview.place(
                at: CGPoint(x: centerX, y: y),
                anchor: .top,
                proposal: ProposedViewSize(width: width, height: nil)
            )
            y += h + spacing
        }
        placementNotifier?.notifyDidPlaceSubviews()
    }
}

private extension ChatMessageWindow {
    func hasSameLayoutPayload(as other: ChatMessageWindow) -> Bool {
        guard atStart == other.atStart,
              atEnd == other.atEnd,
              thinking == other.thinking,
              rows.count == other.rows.count else {
            return false
        }
        for (lhs, rhs) in zip(rows, other.rows) {
            if lhs != rhs { return false }
        }
        return true
    }
}

// MARK: - Concrete Non-Generic Views & ViewModifiers (Breaks Swift TypeDecoder Recursion Depth)

private struct ChatMessagesScrollContainerView: View {
    let jumpTransitionDimmed: Bool
    let listView: ChatMessagesListView
    let contentDecorations: ChatScrollContentDecorationsModifier
    let coreChrome: ChatScrollCoreChromeModifier
    let gesturesAndLifecycle: ChatScrollGesturesAndLifecycleModifier
    let loadingAndTriggers: ChatScrollLoadingAndTriggersModifier
    let messageAndFocus: ChatScrollMessageAndFocusModifier

    var body: some View {
        ScrollView(.vertical, showsIndicators: true) {
            listView
                .modifier(contentDecorations)
        }
        .modifier(coreChrome)
        .modifier(gesturesAndLifecycle)
        .modifier(loadingAndTriggers)
        .modifier(messageAndFocus)
        .opacity(jumpTransitionDimmed ? 0.35 : 1.0)
        .animation(.easeOut(duration: 0.2), value: jumpTransitionDimmed)
    }
}

private struct ChatMessagesListView: View {
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let voiceCall: VoiceCallManager
    let narrationPlayer: NarrationAudioPlayer
    let viewportHeight: CGFloat
    let window: ChatMessageWindow
    let highlightedTurnMessageId: String?
    let showsCollapsedFloatingActivityPill: Bool
    let hasInitiallyAligned: Bool
    let settledMessageIds: Set<String>?
    let isInputFocused: Bool
    let initialKeyboardLatch: Bool
    @Binding var showSharedBranchContext: Bool
    @Binding var showPromoteSideQuestionDialog: Bool
    @Binding var selectedSubagentDetail: SubagentItem?
    @Binding var pendingForkStepIndex: Int?
    @Binding var btwSheetPresentation: BtwSheetPresentation?
    @Binding var previewBubbleGallery: ImageGalleryData?
    @Binding var previewVideoItem: DraftVideoPreviewItem?
    @Binding var bubbleShareCardPresentation: BubbleShareCardPresentation?
    @Binding var bubbleTextSelectionPresentation: BubbleTextSelectionPresentation?
    @Binding var preserveScrollOnReturn: Bool
    let onTriggerAutoLoadOlderMessages: () -> Void
    let onHandlePendingAnchorSpan: (RowVerticalSpan, String) -> Void
    let onFollowStreamGrowth: () -> Void
    let onCancel: () -> Void
    let onShareContext: (ChatMessage) -> ShareCardContext
    let onFocusInputAfterQuote: () -> Void
    let onDismissLaunchpadKeyboard: () -> Void
    let onLaunchpadFillPrompt: (String) -> Void
    let onLaunchpadSelectWorkflowTemplate: (String) -> Void
    let onLaunchpadSelectSlashCommand: (SlashCommandOption) -> Void
    let onLaunchpadSwitchWorkspace: () -> Void
    let onLaunchpadTapDirtyFiles: () -> Void
    let onLaunchpadDismissKeyboard: () -> Void
    let onLaunchpadOpenWorkflowTemplates: () -> Void

    var body: some View {
        let lastId = viewModel.messages.last?.id
        let isStreamingOrRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        // Default-expand the LAST step_plan card on entry (whether running or completed)
        // unless the user previously explicitly collapsed that plan card.
        let activePlanId: String? = viewModel.messages.last(where: { $0.isStepPlan })?.id
        let firstUserMessageId: String? = (viewModel.isScheduledTask && !viewModel.hasMore && !viewModel.isSubagentSession)
            ? viewModel.messages.first(where: { $0.isUser })?.id
            : nil
        let canRevert = GatewayCompatStore.shared.isAvailable(GatewayFeature.revert)
        let highlightedId = highlightedTurnMessageId
        let branchOrigin = viewModel.branchOrigin
        let sideQuestionsMap = viewModel.cachedSideQuestionsByAnchorMessageId()
        let ciPlacement = viewModel.cachedCIRunsTimelinePlacement()

        // 仅活跃的 /btw 旁路分支按时间顺序折叠共享前文；普通分叉或从旁路提升为独立会话后直接展示完整对话（对齐桌面客户端）。
        let collapsesSharedPrefix = branchOrigin?.isSideQuestion == true && (branchOrigin?.forkStepIndex ?? -1) >= 0
        let (sharedPrefixMessages, branchOnlyMessages): ([ChatMessage], [ChatMessage]) = {
            guard collapsesSharedPrefix, let origin = branchOrigin else {
                return ([], viewModel.messages)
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
                return (Array(viewModel.messages[..<split]), Array(viewModel.messages[split...]))
            }
            if let lastShared = lastSharedIdx {
                let split = lastShared + 1
                return (Array(viewModel.messages[..<split]), Array(viewModel.messages[split...]))
            }
            return ([], viewModel.messages)
        }()

        let liveVoicePending = voiceCall.pendingVoiceBubbleItem(for: viewModel.cascadeId, existingMessages: viewModel.messages)
        let shouldReserveFloatingHubTopClearance = showsCollapsedFloatingActivityPill
        UnboundedVerticalStackLayout(spacing: 8, placementNotifier: scrollHUD.layoutPlacementNotifier) {
            Color.clear
                .frame(maxWidth: .infinity)
                .frame(height: shouldReserveFloatingHubTopClearance ? 40 : 1)
                .id("TOP_ANCHOR")

            if window.atStart, let origin = branchOrigin {
                BranchOriginBannerView(
                    origin: origin,
                    hiddenCount: sharedPrefixMessages.count,
                    isExpanded: showSharedBranchContext,
                    isRunning: viewModel.isRunning || viewModel.isAwaitingResponse,
                    isPromoting: viewModel.isPromotingSideQuestion,
                    onToggleExpand: {
                        withAnimation(.easeInOut(duration: 0.22)) {
                            showSharedBranchContext.toggle()
                        }
                    },
                    onReturnToParent: {
                        NotificationCenter.default.post(
                            name: .openConversationById,
                            object: origin.parentCascadeId
                        )
                    },
                    onPromoteToStandalone: origin.isSideQuestion ? {
                        showPromoteSideQuestionDialog = true
                    } : nil
                )
                .id("BRANCH_ORIGIN_BANNER")
            }

            if let origin = branchOrigin, origin.isSideQuestion {
                if showSharedBranchContext {
                    if window.atStart && viewModel.hasMore && !viewModel.messages.contains(where: { $0.id == "step-0" || $0.effectiveStepIndex == 0 }) {
                        makeLoadOlderButton()
                    }
                    if window.atStart && !ciPlacement.leadingRuns.isEmpty {
                        ChatInlineCIRunsSectionView(runs: ciPlacement.leadingRuns, viewModel: viewModel, scrollHUD: scrollHUD)
                            .id("CI_WORKFLOW_RUNS_LEADING")
                    }
                    let visibleSharedMessages = sharedPrefixMessages.filter { window.contains($0.id) }
                    let sharedTSMap = viewModel.cachedTimestampDecorations(
                        for: sharedPrefixMessages,
                        visibleSlice: visibleSharedMessages[...],
                        sliceKey: "shared"
                    )
                    ForEach(visibleSharedMessages, id: \.stableRenderId) { message in
                        let tsInfo = sharedTSMap[message.id]
                        makeRowView(
                            message: message,
                            isActive: false,
                            isActivePlan: false,
                            isHighlighted: highlightedId == message.id,
                            firstUserMessageId: firstUserMessageId,
                            canRevert: false,
                            attachedSideQuestions: [],
                            attachedCIRuns: ciPlacement.byMessageId[message.id] ?? [],
                            canInsertToParent: false,
                            timeDividerText: tsInfo?.divider,
                            previousTimestamp: tsInfo?.prevTimestamp
                        )
                        .opacity(0.82)
                    }
                    if let last = sharedPrefixMessages.last, window.contains(last.id) {
                        BranchForkDividerView {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                showSharedBranchContext = false
                            }
                        }
                        .id("BRANCH_FORK_DIVIDER")
                    }
                }

                if branchOnlyMessages.isEmpty && !viewModel.isRunning && !viewModel.isAwaitingResponse {
                    makeEmptyStateView()
                }

                let visibleBranchMessages = branchOnlyMessages.filter { window.contains($0.id) }
                let branchTSMap = viewModel.cachedTimestampDecorations(
                    for: branchOnlyMessages,
                    visibleSlice: visibleBranchMessages[...],
                    sliceKey: "branch"
                )
                let lastBranchAgentMessageId: String? = branchOnlyMessages.last(where: { msg in
                    msg.isAgent && !msg.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                })?.id
                let isSidePromoteDisabled = viewModel.isRunning || viewModel.isAwaitingResponse || viewModel.isPromotingSideQuestion
                ForEach(visibleBranchMessages, id: \.stableRenderId) { message in
                    let tsInfo = branchTSMap[message.id]
                    let isLatestPromoteTarget = message.id == lastBranchAgentMessageId
                    makeRowView(
                        message: message,
                        isActive: (message.id == lastId) && isStreamingOrRunning,
                        isActivePlan: message.id == activePlanId,
                        isHighlighted: highlightedId == message.id,
                        firstUserMessageId: firstUserMessageId,
                        canRevert: canRevert,
                        attachedSideQuestions: sideQuestionsMap[message.id] ?? [],
                        attachedCIRuns: ciPlacement.byMessageId[message.id] ?? [],
                        canInsertToParent: message.isAgent && !origin.parentCascadeId.isEmpty,
                        canPromoteToStandalone: isLatestPromoteTarget,
                        isPromoteDisabled: isLatestPromoteTarget && isSidePromoteDisabled,
                        isPromotingToStandalone: isLatestPromoteTarget && viewModel.isPromotingSideQuestion,
                        timeDividerText: tsInfo?.divider,
                        previousTimestamp: tsInfo?.prevTimestamp
                    )
                }
            } else {
                if window.atStart && viewModel.hasMore && !viewModel.messages.contains(where: { $0.id == "step-0" || $0.effectiveStepIndex == 0 }) {
                    makeLoadOlderButton()
                }
                if window.atStart && !ciPlacement.leadingRuns.isEmpty {
                    ChatInlineCIRunsSectionView(runs: ciPlacement.leadingRuns, viewModel: viewModel, scrollHUD: scrollHUD)
                        .id("CI_WORKFLOW_RUNS_LEADING")
                }

                if viewModel.messages.isEmpty && liveVoicePending == nil {
                    let showingLaunchpad = AppSettings.shared.shouldShowNewChatLaunchpad && viewModel.branchOrigin == nil
                    makeEmptyStateView()
                        .frame(
                            minHeight: max(viewportHeight - 16, 140),
                            alignment: showingLaunchpad ? .top : .center
                        )
                        .background {
                            if showingLaunchpad {
                                Color.clear
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        onDismissLaunchpadKeyboard()
                                    }
                            }
                        }
                }

                let subagentGrouping = viewModel.cachedConsecutiveSubagentGrouping()
                let messageTSMap = viewModel.cachedTimestampDecorations(
                    for: viewModel.messages,
                    visibleSlice: window.rows,
                    sliceKey: "main"
                )
                ForEach(window.rows, id: \.stableRenderId) { message in
                    if let groupedSubs = subagentGrouping.groupByHeadId[message.id] {
                        ChatGroupedSubagentRowView(
                            messageId: message.id,
                            groupedSubs: groupedSubs,
                            attachedCIs: ciPlacement.byMessageId[message.id] ?? [],
                            viewModel: viewModel,
                            scrollHUD: scrollHUD,
                            onHandlePendingAnchorSpan: onHandlePendingAnchorSpan
                        )
                    } else {
                        let tsInfo = messageTSMap[message.id]
                        makeRowView(
                            message: message,
                            isActive: (message.id == lastId) && isStreamingOrRunning,
                            isActivePlan: message.id == activePlanId,
                            isHighlighted: highlightedId == message.id,
                            firstUserMessageId: firstUserMessageId,
                            canRevert: canRevert,
                            attachedSideQuestions: sideQuestionsMap[message.id] ?? [],
                            attachedCIRuns: ciPlacement.byMessageId[message.id] ?? [],
                            canInsertToParent: false,
                            timeDividerText: tsInfo?.divider,
                            previousTimestamp: tsInfo?.prevTimestamp
                        )
                    }
                }
            }

            if window.atEnd, let liveVoice = liveVoicePending {
                HStack(alignment: .bottom, spacing: 8) {
                    Spacer(minLength: 40)
                    VoiceInteractionUserBubble(
                        bodyText: "",
                        voiceChat: liveVoice.voiceChat,
                        isLive: liveVoice.isLive,
                        onCopy: {}
                    )
                }
                .padding(.horizontal, 12)
                .id("LIVE_VOICE_CALL_BUBBLE")
            }

            if let thinking = window.thinking {
                MessageTimestampSwipeOffsetContainer(
                    revealState: scrollHUD.timestampReveal,
                    offsetFactor: MessageTimestampRevealState.leftPaddedFactor,
                    content: AgentThinkingBubbleView(
                        focusText: thinking.focus,
                        startedAt: thinking.startedAt
                    )
                )
                .id("THINKING_INDICATOR")
                .transition(.opacity)
            }

            if window.atEnd {
                Color.clear
                    .frame(maxWidth: .infinity)
                    .frame(height: 1)
                    .id("BOTTOM_ANCHOR")
            }
        }
        .padding(.top, 12)
        .padding(.bottom, 4)
        .frame(maxWidth: .infinity)
    }

    private func makeLoadOlderButton() -> ChatLoadOlderMessagesButtonView {
        ChatLoadOlderMessagesButtonView(
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            hasInitiallyAligned: hasInitiallyAligned,
            onTriggerAutoLoadOlderMessages: onTriggerAutoLoadOlderMessages
        )
    }

    private func makeEmptyStateView() -> ChatEmptyStateView {
        ChatEmptyStateView(
            viewModel: viewModel,
            isInputFocused: isInputFocused,
            initialKeyboardLatch: initialKeyboardLatch,
            onFillPrompt: onLaunchpadFillPrompt,
            onSelectWorkflowTemplate: onLaunchpadSelectWorkflowTemplate,
            onSelectSlashCommand: onLaunchpadSelectSlashCommand,
            onSwitchWorkspace: onLaunchpadSwitchWorkspace,
            onTapDirtyFiles: onLaunchpadTapDirtyFiles,
            onDismissKeyboard: onLaunchpadDismissKeyboard,
            onOpenWorkflowTemplates: onLaunchpadOpenWorkflowTemplates
        )
    }

    private func makeRowView(
        message: ChatMessage,
        isActive: Bool,
        isActivePlan: Bool,
        isHighlighted: Bool,
        firstUserMessageId: String?,
        canRevert: Bool,
        attachedSideQuestions: [SideQuestionCardItem],
        attachedCIRuns: [CIRunItem],
        canInsertToParent: Bool,
        canPromoteToStandalone: Bool = false,
        isPromoteDisabled: Bool = false,
        isPromotingToStandalone: Bool = false,
        timeDividerText: String?,
        previousTimestamp: String?
    ) -> ChatMessageRowContainerView {
        ChatMessageRowContainerView(
            message: message,
            isActive: isActive,
            isActivePlan: isActivePlan,
            isHighlighted: isHighlighted,
            firstUserMessageId: firstUserMessageId,
            canRevert: canRevert,
            attachedSideQuestions: attachedSideQuestions,
            attachedCIRuns: attachedCIRuns,
            canInsertToParent: canInsertToParent,
            canPromoteToStandalone: canPromoteToStandalone,
            isPromoteDisabled: isPromoteDisabled,
            isPromotingToStandalone: isPromotingToStandalone,
            timeDividerText: timeDividerText,
            previousTimestamp: previousTimestamp,
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            narrationPlayer: narrationPlayer,
            hasInitiallyAligned: hasInitiallyAligned,
            settledMessageIds: settledMessageIds,
            showPromoteSideQuestionDialog: $showPromoteSideQuestionDialog,
            selectedSubagentDetail: $selectedSubagentDetail,
            pendingForkStepIndex: $pendingForkStepIndex,
            btwSheetPresentation: $btwSheetPresentation,
            previewBubbleGallery: $previewBubbleGallery,
            previewVideoItem: $previewVideoItem,
            bubbleShareCardPresentation: $bubbleShareCardPresentation,
            bubbleTextSelectionPresentation: $bubbleTextSelectionPresentation,
            preserveScrollOnReturn: $preserveScrollOnReturn,
            onFollowStreamGrowth: onFollowStreamGrowth,
            onCancel: onCancel,
            onShareContext: onShareContext,
            onFocusInputAfterQuote: onFocusInputAfterQuote,
            onHandlePendingAnchorSpan: onHandlePendingAnchorSpan
        )
    }
}

private struct ChatInlineCIRunsSectionView: View {
    let runs: [CIRunItem]
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState

    var body: some View {
        VStack(spacing: 10) {
            ForEach(runs) { ciRun in
                MessageTimestampSwipeRow(
                    revealState: scrollHUD.timestampReveal,
                    offsetFactor: 1.0,
                    timeText: MessageTimestampFormatter.railTimeLabel(for: ciRun.startedAt ?? ciRun.updatedAt),
                    durationText: nil
                ) {
                    CIWorkflowCardView(
                        run: ciRun,
                        onRefresh: {
                            await viewModel.refreshCIRun(ciRun)
                        },
                        onToggleWatch: { enabled in
                            await viewModel.toggleCIWatch(ciRun, enabled: enabled)
                        },
                        onToggleAutoWatchRepo: { autoWatch in
                            await viewModel.toggleCIWatch(ciRun, autoWatchRepo: autoWatch)
                        },
                        onHide: {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                viewModel.hideCIRun(ciRun)
                            }
                        }
                    )
                    .equatable()
                    .padding(.horizontal, 14)
                }
            }
        }
        .padding(.top, 6)
        .padding(.bottom, 2)
    }
}

private struct ChatGroupedSubagentRowView: View {
    let messageId: String
    let groupedSubs: [SubagentItem]
    let attachedCIs: [CIRunItem]
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let onHandlePendingAnchorSpan: (RowVerticalSpan, String) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            MessageTimestampSwipeOffsetContainer(
                revealState: scrollHUD.timestampReveal,
                offsetFactor: 1.0,
                content: SubagentGroupInlineCardView(items: groupedSubs)
                    .padding(.horizontal, 12)
            )
            if !attachedCIs.isEmpty {
                ChatInlineCIRunsSectionView(runs: attachedCIs, viewModel: viewModel, scrollHUD: scrollHUD)
            }
        }
        .background(
            ChatRowFrameProbe(messageId: messageId, scrollHUD: scrollHUD) { span in
                onHandlePendingAnchorSpan(span, messageId)
            }
        )
    }
}

private struct ChatMessageRowContainerView: View {
    let message: ChatMessage
    let isActive: Bool
    let isActivePlan: Bool
    let isHighlighted: Bool
    let firstUserMessageId: String?
    let canRevert: Bool
    let attachedSideQuestions: [SideQuestionCardItem]
    let attachedCIRuns: [CIRunItem]
    let canInsertToParent: Bool
    let canPromoteToStandalone: Bool
    let isPromoteDisabled: Bool
    let isPromotingToStandalone: Bool
    let timeDividerText: String?
    let previousTimestamp: String?
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let narrationPlayer: NarrationAudioPlayer
    let hasInitiallyAligned: Bool
    let settledMessageIds: Set<String>?
    @Binding var showPromoteSideQuestionDialog: Bool
    @Binding var selectedSubagentDetail: SubagentItem?
    @Binding var pendingForkStepIndex: Int?
    @Binding var btwSheetPresentation: BtwSheetPresentation?
    @Binding var previewBubbleGallery: ImageGalleryData?
    @Binding var previewVideoItem: DraftVideoPreviewItem?
    @Binding var bubbleShareCardPresentation: BubbleShareCardPresentation?
    @Binding var bubbleTextSelectionPresentation: BubbleTextSelectionPresentation?
    @Binding var preserveScrollOnReturn: Bool
    let onFollowStreamGrowth: () -> Void
    let onCancel: () -> Void
    let onShareContext: (ChatMessage) -> ShareCardContext
    let onFocusInputAfterQuote: () -> Void
    let onHandlePendingAnchorSpan: (RowVerticalSpan, String) -> Void

    var body: some View {
        EquatableMessageRow(
            message: message,
            isActive: isActive,
            isActivePlan: isActivePlan,
            isScheduledTaskPrompt: viewModel.isScheduledTaskPromptMessage(message, firstUserMessageId: firstUserMessageId),
            deliveryStatus: viewModel.deliveryStatus(for: message),
            isHighlighted: isHighlighted,
            canRevert: canRevert,
            attachedSideQuestions: attachedSideQuestions,
            attachedCIRuns: attachedCIRuns,
            canInsertToParent: canInsertToParent,
            canPromoteToStandalone: canPromoteToStandalone,
            isPromoteDisabled: isPromoteDisabled,
            isPromotingToStandalone: isPromotingToStandalone,
            timeDividerText: timeDividerText,
            previousTimestamp: previousTimestamp,
            scrollHUD: scrollHUD,
            onFollowStreamGrowth: onFollowStreamGrowth,
            onUndo: { msg in viewModel.requestUndo(for: msg) },
            onExportMarkdown: { markdown in viewModel.exportMessageMarkdown(markdown) },
            onCompact: {
                Task {
                    _ = await viewModel.sendCompactCommand()
                }
            },
            onStartNewSession: {
                NotificationCenter.default.post(
                    name: .startNewSessionForWorkspace,
                    object: viewModel.workspaceName
                )
            },
            onStopWorkflow: onCancel,
            onSelectSubagent: { sa in
                selectedSubagentDetail = sa
            },
            onFork: { target in
                if let stepIdx = target.effectiveStepIndex {
                    pendingForkStepIndex = stepIdx
                }
            },
            onNarrate: { text in
                narrationPlayer.play(text: text, baseURL: AppSettings.shared.gatewayURL)
            },
            onAskBtw: { stepIdx, preview in
                btwSheetPresentation = BtwSheetPresentation(anchorStepIndex: stepIdx, anchorPreview: preview)
            },
            onOpenSideQuestion: { targetId in
                NotificationCenter.default.post(name: .openConversationById, object: targetId)
            },
            onInsertToParent: { text in
                viewModel.insertConclusionIntoParent(text: text)
            },
            onPromoteToStandalone: {
                showPromoteSideQuestionDialog = true
            },
            makeShareContext: { onShareContext(message) },
            onPreviewGallery: { gallery in
                previewBubbleGallery = gallery
            },
            onPreviewVideo: { videoItem in
                previewVideoItem = videoItem
            },
            onPresentShareCard: { presentation in
                bubbleShareCardPresentation = presentation
            },
            onPresentTextSelection: { presentation in
                preserveScrollOnReturn = true
                bubbleTextSelectionPresentation = presentation
            },
            onQuoteSelection: { snippet in
                preserveScrollOnReturn = true
                viewModel.addQuote(snippet)
                onFocusInputAfterQuote()
            },
            onSideQuestionSelection: { stepIdx, snippet in
                preserveScrollOnReturn = true
                btwSheetPresentation = BtwSheetPresentation(
                    anchorStepIndex: stepIdx,
                    anchorPreview: snippet,
                    selectedQuote: snippet
                )
            },
            activeGuestShare: (message.isUser && viewModel.activeGuestShare?.fromStepIndex == message.effectiveStepIndex)
                ? viewModel.activeGuestShare
                : nil,
            liveSharePermissionMode: viewModel.effectiveConversationPermissionMode,
            canShareFromHere: viewModel.canShareFromMessage,
            onShareFromHere: { msg in viewModel.presentGuestShareCreatePrompt(for: msg) },
            onRefreshCIRun: { ciRun in await viewModel.refreshCIRun(ciRun) },
            onToggleCIWatch: { ciRun, enabled in await viewModel.toggleCIWatch(ciRun, enabled: enabled) },
            onToggleCIAutoWatchRepo: { ciRun, autoWatch in await viewModel.toggleCIWatch(ciRun, autoWatchRepo: autoWatch) },
            onHideCIRun: { ciRun in
                withAnimation(.easeInOut(duration: 0.2)) {
                    viewModel.hideCIRun(ciRun)
                }
            }
        )
        .equatable()
        .environment(\.chatReadingRow, ChatReadingRow(messageId: message.id, hud: scrollHUD))
        .modifier(LiveRowEntranceModifier(
            animate: !message.isUser
                && hasInitiallyAligned
                && scrollHUD.entryPhase == .settled
                && !viewModel.isSyncingLive
                && !viewModel.isLoadingOlder
                && settledMessageIds != nil
                && !(settledMessageIds?.contains(message.id) ?? true)
                && !(settledMessageIds?.contains(message.stableRenderId) ?? true)
        ))
        .background(
            ChatRowFrameProbe(messageId: message.id, scrollHUD: scrollHUD) { span in
                onHandlePendingAnchorSpan(span, message.id)
            }
        )
    }
}

private struct ChatLoadOlderMessagesButtonView: View {
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let hasInitiallyAligned: Bool
    let onTriggerAutoLoadOlderMessages: () -> Void

    var body: some View {
        Group {
            if viewModel.isLoadingOlder {
                HStack(spacing: 8) {
                    ProgressView()
                        .scaleEffect(0.85)
                    Text(String(localized: "正在加载更早的消息…"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 10)
            } else {
                Button(action: {
                    onTriggerAutoLoadOlderMessages()
                }) {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.up.circle.fill")
                            .font(.system(size: 13))
                        Text("查看更早的消息")
                            .font(.system(size: 12.5, weight: .medium))
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 7)
                    .background(Color(uiColor: .secondarySystemBackground).opacity(0.8))
                    .clipShape(Capsule())
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 4)
                }
                .buttonStyle(.plain)
            }
        }
        .onAppear {
            if hasInitiallyAligned && !scrollHUD.isAutoFollowing && viewModel.hasMore && !viewModel.isLoadingOlder && !viewModel.isLoading {
                onTriggerAutoLoadOlderMessages()
            }
        }
    }
}

private struct ChatEmptyStateView: View {
    let viewModel: ChatViewModel
    let isInputFocused: Bool
    let initialKeyboardLatch: Bool
    let onFillPrompt: (String) -> Void
    let onSelectWorkflowTemplate: (String) -> Void
    let onSelectSlashCommand: (SlashCommandOption) -> Void
    let onSwitchWorkspace: () -> Void
    let onTapDirtyFiles: () -> Void
    let onDismissKeyboard: () -> Void
    let onOpenWorkflowTemplates: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var cachedProjects: [ProjectItem] = ProjectCacheManager.shared.loadProjects()
    @State private var isLoadingProjects: Bool = false

    private var canSwitchDraftWorkspace: Bool {
        viewModel.isDraftConversation && viewModel.branchOrigin == nil
    }

    private var activeDraftProject: ProjectItem? {
        viewModel.draftProject ?? viewModel.draftSession?.project
    }

    private var isCurrentCloudChat: Bool {
        activeDraftProject?.isCloud == true
    }

    private var isCurrentPureLocalChat: Bool {
        viewModel.isPureChat && !isCurrentCloudChat
    }

    private var currentPillTitle: String {
        if isCurrentCloudChat {
            return String(localized: "云端对话")
        }
        if viewModel.isPureChat {
            return String(localized: "独立对话")
        }
        if let project = activeDraftProject, !project.isPureChat {
            return project.displayName
        }
        let ws = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        if !ws.isEmpty && ws != "Chat" {
            return ws
        }
        return viewModel.currentTitle
    }

    private var currentPillIcon: String {
        if isCurrentCloudChat {
            return "cloud.fill"
        }
        if viewModel.isPureChat {
            return "bubble.left.and.bubble.right.fill"
        }
        if let project = activeDraftProject {
            if project.isCloud { return "cloud.fill" }
            if project.isVirtual { return "square.stack.fill" }
        }
        return "folder.fill"
    }

    private var currentPillTint: Color {
        isCurrentCloudChat ? .blue : .indigo
    }

    private var emptyStateSubtitle: String {
        if isCurrentCloudChat {
            return String(localized: "在云端环境运行")
        }
        if viewModel.isPureChat || viewModel.currentTitle == String(localized: "新对话") || viewModel.currentTitle == "新对话" {
            return String(localized: "新对话模式，在下方输入指令开启对话")
        }
        return String(localized: "已连接工作区，在下方输入指令开启对话")
    }

    private var selectableWorkspaceProjects: [ProjectItem] {
        var result: [ProjectItem] = []
        var seen = Set<String>()

        func dedupKey(for project: ProjectItem) -> String {
            let uri = project.uri.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if !uri.isEmpty { return "uri:\(uri)" }
            let rawId = (project.rawId ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if !rawId.isEmpty && rawId != "outside-of-project" { return "id:\(rawId)" }
            let name = project.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return "name:\(name)"
        }

        func appendIfEligible(_ project: ProjectItem) {
            guard !project.isPureChat, !project.archived else { return }
            let key = dedupKey(for: project)
            guard !key.isEmpty, seen.insert(key).inserted else { return }
            result.append(project)
        }

        for project in cachedProjects {
            appendIfEligible(project)
        }
        if let current = activeDraftProject, !current.isPureChat {
            appendIfEligible(current)
        }
        return result
    }

    private func isProjectSelected(_ project: ProjectItem) -> Bool {
        guard !viewModel.isPureChat else { return false }
        let curURI = (activeDraftProject?.uri ?? viewModel.workspaceUri ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        let projURI = project.uri.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !curURI.isEmpty && !projURI.isEmpty {
            return curURI == projURI
        }
        let curID = (activeDraftProject?.rawId ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        let projID = (project.rawId ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        if !curID.isEmpty && curID != "outside-of-project" && !projID.isEmpty && projID != "outside-of-project" {
            return curID == projID
        }
        let curName = (activeDraftProject?.name ?? viewModel.workspaceName)
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        return !curName.isEmpty && curName == project.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    private func menuIcon(for project: ProjectItem) -> String {
        if project.isCloud { return "cloud" }
        if project.isVirtual { return "square.stack" }
        return "folder"
    }

    private func selectDraftProject(_ project: ProjectItem) {
        let alreadySelected: Bool = {
            if project.isPureChat {
                return project.isCloud ? isCurrentCloudChat : isCurrentPureLocalChat
            }
            return isProjectSelected(project)
        }()
        guard !alreadySelected else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.snappy(duration: 0.22)) {
            viewModel.switchDraftProject(project)
        }
    }

    private var draftWorkspaceMenuPill: some View {
        let workspaces = selectableWorkspaceProjects
        let showCloudChat = GatewayCompatStore.shared.compat.cloudConversations || isCurrentCloudChat
        return Menu {
            Toggle(isOn: Binding(
                get: { isCurrentPureLocalChat },
                set: { _ in selectDraftProject(.pureChat) }
            )) {
                Label {
                    Text(String(localized: "独立对话"))
                    Text(String(localized: "不关联任何工作区"))
                } icon: {
                    Image(systemName: "bubble.left.and.bubble.right")
                }
            }

            if showCloudChat {
                Toggle(isOn: Binding(
                    get: { isCurrentCloudChat },
                    set: { _ in selectDraftProject(.cloudChat(backend: GatewayCompatStore.shared.compat.cloudBackend)) }
                )) {
                    Label {
                        Text(String(localized: "云端对话"))
                        Text(String(localized: "在云端环境运行"))
                    } icon: {
                        Image(systemName: "cloud")
                    }
                }
            }

            if !workspaces.isEmpty {
                Divider()
                ForEach(workspaces) { project in
                    Toggle(isOn: Binding(
                        get: { isProjectSelected(project) },
                        set: { _ in selectDraftProject(project) }
                    )) {
                        Label {
                            Text(project.displayName)
                            if project.hasCustomAlias {
                                Text(project.name)
                            }
                        } icon: {
                            Image(systemName: menuIcon(for: project))
                        }
                    }
                }
            } else if isLoadingProjects {
                Divider()
                Text(String(localized: "正在拉取工作区列表..."))
            }

            Divider()

            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onSwitchWorkspace()
            } label: {
                Label(String(localized: "全部工作区…"), systemImage: "folder.badge.plus")
            }
        } label: {
            HStack(spacing: 7) {
                Image(systemName: currentPillIcon)
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundColor(currentPillTint)
                    .fixedSize()

                Text(currentPillTitle)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(currentPillTint)
                    .lineLimit(1)
                    .truncationMode(.tail)

                Image(systemName: "chevron.up.chevron.down")
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundColor(currentPillTint.opacity(0.62))
                    .fixedSize()
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 9)
            .background(
                Capsule()
                    .fill(currentPillTint.opacity(colorScheme == .dark ? 0.16 : 0.08))
            )
            .overlay(
                Capsule()
                    .stroke(currentPillTint.opacity(colorScheme == .dark ? 0.34 : 0.22), lineWidth: 1)
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .menuOrder(.fixed)
        .accessibilityIdentifier("chat_empty_workspace_switcher")
    }

    var body: some View {
        if AppSettings.shared.shouldShowNewChatLaunchpad && viewModel.branchOrigin == nil {
            NewChatLaunchpadView(
                viewModel: viewModel,
                isKeyboardFocused: isInputFocused,
                isAwaitingInitialAutoFocus: initialKeyboardLatch && viewModel.pendingInteraction == nil,
                onFillPrompt: onFillPrompt,
                onSelectWorkflowTemplate: onSelectWorkflowTemplate,
                onSelectSlashCommand: onSelectSlashCommand,
                onSwitchWorkspace: onSwitchWorkspace,
                onTapDirtyFiles: onTapDirtyFiles,
                onDismissKeyboard: onDismissKeyboard,
                onOpenWorkflowTemplates: onOpenWorkflowTemplates
            )
        } else {
            VStack(spacing: 0) {
                Spacer(minLength: 24)

                if canSwitchDraftWorkspace {
                    VStack(spacing: 22) {
                        draftWorkspaceMenuPill

                        Text(emptyStateSubtitle)
                            .font(.system(size: 13.5))
                            .foregroundColor(.secondary)
                            .multilineTextAlignment(.center)
                    }
                } else {
                    VStack(spacing: 8) {
                        Text(viewModel.currentTitle)
                            .font(.system(size: 16.5, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)

                        Text(emptyStateSubtitle)
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                            .multilineTextAlignment(.center)
                    }
                }

                Spacer(minLength: 24)
            }
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 32)
            .task(id: viewModel.cascadeId) {
                guard canSwitchDraftWorkspace else { return }
                let loaded = ProjectCacheManager.shared.loadProjects()
                if !loaded.isEmpty {
                    cachedProjects = loaded
                }
                isLoadingProjects = cachedProjects.isEmpty
                try? await Task.sleep(nanoseconds: 250_000_000)
                guard !Task.isCancelled else { return }
                let refreshed = await ProjectCacheManager.shared.fetchAndCacheProjects()
                if !refreshed.isEmpty {
                    cachedProjects = refreshed
                }
                isLoadingProjects = false
            }
            .onChange(of: viewModel.draftProject) { _, _ in
                let latest = ProjectCacheManager.shared.loadProjects()
                if !latest.isEmpty {
                    cachedProjects = latest
                }
            }
        }
    }
}

private struct ChatViewportMetricsModifier: ViewModifier {
    let viewportSize: CGSize
    let onAppearHeight: (CGFloat) -> Void
    let onHeightChange: (CGFloat, CGFloat) -> Void
    let onWidthChange: (CGFloat, CGFloat) -> Void

    func body(content: Content) -> some View {
        content
            .onAppear {
                onAppearHeight(viewportSize.height)
            }
            .onChange(of: viewportSize.height) { oldHeight, newHeight in
                onHeightChange(oldHeight, newHeight)
            }
            .onChange(of: viewportSize.width) { oldWidth, newWidth in
                onWidthChange(oldWidth, newWidth)
            }
    }
}

private struct ChatContentAreaSheetsModifier: ViewModifier {
    @Bindable var viewModel: ChatViewModel
    @Binding var showErrorTroubleshootSheet: Bool
    @Binding var selectedSubagentDetail: SubagentItem?
    @Binding var btwSheetPresentation: BtwSheetPresentation?
    @Binding var showWorkflowTemplateSheet: Bool
    @Binding var workflowSheetStartInEditMode: Bool
    @Binding var showDraftWorkspaceSwitcher: Bool
    let onInsertCommitAndPush: () -> Void
    let onFocusInput: () -> Void

    func body(content: Content) -> some View {
        content
            // 会话切换、Agent 运行状态翻转（跑完了）、提交/改动面板关闭后重新探测 Commit / Changes 是否该显示
            .task(id: "\(viewModel.cascadeId)|\(viewModel.isRunning)|\(viewModel.gitSheet == nil)") {
                if viewModel.isDraftConversation {
                    try? await Task.sleep(nanoseconds: 420_000_000)
                    guard !Task.isCancelled else { return }
                }
                await viewModel.refreshActionAvailability()
            }
            .sheet(isPresented: $showErrorTroubleshootSheet) {
                if let err = viewModel.errorMessage {
                    ErrorTroubleshootSheet(
                        rawError: err,
                        onRetry: {
                            if viewModel.failedDocumentDownload != nil {
                                showErrorTroubleshootSheet = false
                                viewModel.retryFailedDocumentDownload()
                            } else {
                                viewModel.errorMessage = nil
                                Task { await viewModel.loadMessages() }
                            }
                        },
                        onStartNewSession: {
                            viewModel.errorMessage = nil
                            viewModel.failedDocumentDownload = nil
                            NotificationCenter.default.post(
                                name: .startNewSessionForWorkspace,
                                object: viewModel.workspaceName
                            )
                        }
                    )
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
                }
            }
            .sheet(isPresented: $viewModel.showConfirmUndoSheet, onDismiss: {
                viewModel.cancelUndoSheet()
            }) {
                ConfirmUndoSheet(viewModel: viewModel)
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: Binding(
                get: { viewModel.changesSheet != nil },
                set: { if !$0 { viewModel.closeChangesSheet() } }
            )) {
                CascadeChangesSheet(viewModel: viewModel)
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: Binding(
                get: { viewModel.gitSheet != nil },
                set: { if !$0 { viewModel.closeGitSheet() } }
            )) {
                GitCommitSheet(viewModel: viewModel) {
                    viewModel.closeGitSheet()
                    onInsertCommitAndPush()
                }
            }
            .sheet(item: $viewModel.exportedMarkdownFile) { file in
                ShareSheetView(activityItems: [file.url])
                    .presentationDetents([.medium, .large])
            }
            .sheet(item: $selectedSubagentDetail) { sa in
                SubagentDetailSheet(
                    subagent: sa,
                    rootConversationId: viewModel.rootBrowserCascadeId,
                    onStopSubagent: { item in
                        await viewModel.stopSubagent(item)
                    },
                    onAskBtw: { quote in
                        btwSheetPresentation = BtwSheetPresentation(anchorStepIndex: nil, anchorPreview: quote)
                    }
                )
            }
            .sheet(isPresented: $showWorkflowTemplateSheet, onDismiss: {
                workflowSheetStartInEditMode = false
            }) {
                let activeCid = (!viewModel.isDraftConversation && !viewModel.cascadeId.isEmpty) ? viewModel.cascadeId : nil
                let draftProj = (activeCid == nil) ? (viewModel.draftProject ?? viewModel.draftSession?.project) : nil
                let scopedWsUri = (draftProj?.isPureChat == false && !(draftProj?.uri.isEmpty ?? true)) ? draftProj?.uri : nil
                let scopedPid = (draftProj?.isPureChat == false && !(draftProj?.rawId?.isEmpty ?? true)) ? draftProj?.rawId : nil
                WorkflowTemplateSheet(
                    initialEditing: workflowSheetStartInEditMode,
                    slashCommands: viewModel.slashCommands,
                    cascadeId: activeCid,
                    workspaceUri: scopedWsUri,
                    projectId: scopedPid
                ) { templatePrompt in
                    viewModel.applyWorkflowTemplate(templatePrompt)
                    onFocusInput()
                }
                .onAppear {
                    viewModel.ensureSlashCommands()
                }
            }
            .sheet(isPresented: $showDraftWorkspaceSwitcher) {
                NewConversationSheet(onSelectProject: { project in
                    viewModel.switchDraftProject(project)
                    showDraftWorkspaceSwitcher = false
                })
                .presentationDragIndicator(.visible)
            }
    }
}

private struct ChatLiveSyncPillOverlayView: View {
    let viewModel: ChatViewModel
    let isAwaitingEntryReveal: Bool

    var body: some View {
        ZStack {
            if !viewModel.messages.isEmpty && !viewModel.isDraftConversation && !isAwaitingEntryReveal {
                if viewModel.syncFailureWhileCached {
                    HStack(spacing: 7) {
                        Image(systemName: "icloud.and.arrow.down")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "已显示缓存"))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(.primary)
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            Task { await viewModel.retryLiveSync() }
                        } label: {
                            if viewModel.isRetryingSync {
                                ProgressView()
                                    .scaleEffect(0.65)
                                    .frame(width: 14, height: 14)
                            } else {
                                Text(String(localized: "刷新"))
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(Color.accentColor)
                                    .padding(.horizontal, 8)
                                    .padding(.vertical, 3)
                                    .background(Color.accentColor.opacity(0.14), in: Capsule())
                            }
                        }
                        .buttonStyle(.plain)
                        .disabled(viewModel.isRetryingSync)
                    }
                    .padding(.horizontal, 11)
                    .padding(.vertical, 6)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                    )
                    .shadow(color: Color.black.opacity(0.12), radius: 8, x: 0, y: 3)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                } else if ((viewModel.isSyncingLive || viewModel.isShowingCachedMessages) || viewModel.showJustSyncedPill) && !viewModel.hasActiveSendDelivery {
                    let isSyncingNow = viewModel.isSyncingLive || viewModel.isShowingCachedMessages
                    ZStack {
                        if isSyncingNow {
                            ProgressView()
                                .scaleEffect(0.72)
                                .tint(.secondary)
                        } else {
                            Image(systemName: "checkmark.circle.fill")
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundStyle(Color.green)
                        }
                    }
                    .frame(width: 26, height: 26)
                    .background(.ultraThinMaterial, in: Circle())
                    .overlay(
                        Circle()
                            .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                    )
                    .shadow(color: Color.black.opacity(0.10), radius: 5, x: 0, y: 2)
                    .accessibilityLabel(isSyncingNow ? (viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "同步中")) : String(localized: "已同步"))
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
        }
        .padding(.bottom, 10)
        .animation(.snappy(duration: 0.24), value: viewModel.isSyncingLive)
        .animation(.snappy(duration: 0.24), value: viewModel.isShowingCachedMessages)
        .animation(.snappy(duration: 0.24), value: viewModel.syncFailureWhileCached)
        .animation(.snappy(duration: 0.24), value: viewModel.showJustSyncedPill)
        .animation(.snappy(duration: 0.24), value: viewModel.hasActiveSendDelivery)
    }
}

private struct ChatScrollContentDecorationsModifier: ViewModifier {
    let agentMarkdownWidth: CGFloat
    let resolvedListWidth: CGFloat
    let scrollHUD: ChatScrollHUDState
    let isAwaitingEntryReveal: Bool
    let showDelayedCachedDim: Bool
    let canPin: Bool
    let preserveScrollOnReturn: Bool
    let isKeyboardActive: Bool
    let hasScrollableContent: Bool
    let includesTail: Bool
    let onAttachScrollView: () -> Void
    let onUserTouchScrollBegan: () -> Void
    let onUserInterruptFollow: () -> Void
    let onScrollMetricsChange: (ChatScrollMetrics) -> Void
    let onLegacyScrollIdle: () -> Void

    func body(content: Content) -> some View {
        content
            .environment(\.markdownAvailableWidth, agentMarkdownWidth)
            .environment(\.chatGestureFreeze, scrollHUD.gestureFreeze)
            .frame(width: resolvedListWidth)
            .frame(maxWidth: .infinity)
            .opacity(isAwaitingEntryReveal ? 0.0 : (showDelayedCachedDim ? 0.62 : 1.0))
            .animation(.easeInOut(duration: 0.16), value: showDelayedCachedDim)
            .coordinateSpace(name: "ChatScrollContentSpace")
            .background(
                ChatScrollBottomPinner(
                    scrollHUD: scrollHUD,
                    canPin: canPin,
                    preserveScrollOnReturn: preserveScrollOnReturn,
                    isKeyboardActive: isKeyboardActive,
                    hasScrollableContent: hasScrollableContent,
                    includesTail: includesTail,
                    onAttachScrollView: onAttachScrollView,
                    onUserTouchScrollBegan: onUserTouchScrollBegan,
                    onUserInterruptFollow: onUserInterruptFollow,
                    onScrollMetricsChange: onScrollMetricsChange,
                    onLegacyScrollIdle: onLegacyScrollIdle
                )
            )
    }
}

private struct ChatScrollCoreChromeModifier: ViewModifier {
    let viewModel: ChatViewModel
    let stickyCollapseTracker: ChatStickyCollapseTracker
    let initialAnchor: UnitPoint?
    let stickyTopOffset: CGFloat
    let isOverviewHubExpanded: Bool
    let expandedComposerState: ChatExpandedComposerState
    let isAwaitingEntryReveal: Bool
    let onCollapseStickyEntry: (ChatStickyCollapseEntry) -> Void
    let onTurnsCountChange: () -> Void

    func body(content: Content) -> some View {
        content
            .coordinateSpace(name: "ChatScrollViewportSpace")
            .environment(\.chatStickyCollapseTracker, stickyCollapseTracker)
            .mgyDefaultScrollAnchor(initialAnchor, for: .initialOffset)
            .mgyDefaultScrollAnchor(.top, for: .alignment)
            .overlay(alignment: .top) {
                ChatStickyCollapseBarView(
                    tracker: stickyCollapseTracker,
                    topOffset: stickyTopOffset,
                    isSuppressed: isOverviewHubExpanded,
                    suppressingExpandedState: expandedComposerState,
                    onTapCollapse: onCollapseStickyEntry
                )
            }
            .overlay(alignment: .bottom) {
                ChatLiveSyncPillOverlayView(
                    viewModel: viewModel,
                    isAwaitingEntryReveal: isAwaitingEntryReveal
                )
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .onChange(of: viewModel.turnsCount) { _, _ in
                onTurnsCountChange()
            }
    }
}

private struct ChatScrollGesturesAndLifecycleModifier: ViewModifier {
    let onTapBackground: () -> Void
    let onInteracting: () -> Void
    let onTracking: () -> Void
    let onDeceleratingOrAnimating: () -> Void
    let onIdle: () -> Void
    let onUnknown: (Bool) -> Void
    let onRefresh: () async -> Void
    let onAppearAction: () -> Void

    func body(content: Content) -> some View {
        content
            .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
            .background(Color(uiColor: .systemBackground))
            .contentShape(Rectangle())
            .simultaneousGesture(
                TapGesture().onEnded {
                    onTapBackground()
                }
            )
            .modifier(
                ChatScrollPhaseCompatModifier(
                    onInteracting: onInteracting,
                    onTracking: onTracking,
                    onDeceleratingOrAnimating: onDeceleratingOrAnimating,
                    onIdle: onIdle,
                    onUnknown: onUnknown
                )
            )
            .scrollDismissesKeyboard(.interactively)
            .refreshable {
                await onRefresh()
            }
            .onAppear {
                onAppearAction()
            }
    }
}

private struct ChatScrollLoadingAndTriggersModifier: ViewModifier {
    let viewModel: ChatViewModel
    let hasInitiallyAligned: Bool
    let isSyncingCachedAndVisible: Bool
    let entryWait: ChatScrollBottomPolicy.EntryWait?
    let initialLoadCompletedTick: Int
    let onInitiallyAlignedChange: (Bool) -> Void
    let onLoadingOlderChange: (Bool, Bool) -> Void
    let onCachedSyncDimTask: () async -> Void
    let onEntryWaitTask: () async -> Void
    let onLiveSyncCompletedTickChange: () -> Void
    let onInitialLoadCompletedTickChange: () -> Void
    let onIsLoadingChange: (Bool) -> Void
    let onIsSyncingLiveChange: (Bool, Bool) -> Void
    let onScrollToBottomTriggerChange: () -> Void

    func body(content: Content) -> some View {
        content
            .onChange(of: hasInitiallyAligned) { _, aligned in
                onInitiallyAlignedChange(aligned)
            }
            .onChange(of: viewModel.isLoadingOlder) { wasLoading, isLoading in
                onLoadingOlderChange(wasLoading, isLoading)
            }
            .task(id: isSyncingCachedAndVisible) {
                await onCachedSyncDimTask()
            }
            .task(id: entryWait) {
                await onEntryWaitTask()
            }
            .onChange(of: viewModel.liveSyncCompletedTick) { _, _ in
                onLiveSyncCompletedTickChange()
            }
            .onChange(of: initialLoadCompletedTick) { _, _ in
                onInitialLoadCompletedTickChange()
            }
            .onChange(of: viewModel.isLoading) { _, loading in
                onIsLoadingChange(loading)
            }
            .onChange(of: viewModel.isSyncingLive) { wasSyncing, isSyncing in
                onIsSyncingLiveChange(wasSyncing, isSyncing)
            }
            .onChange(of: viewModel.scrollToBottomTrigger) { _, _ in
                onScrollToBottomTriggerChange()
            }
    }
}

private struct ChatScrollMessageAndFocusModifier: ViewModifier {
    let viewModel: ChatViewModel
    let isInputFocused: Bool
    let targetScrollTurnId: String?
    let onLastMessageRenderIdChange: (String?) -> Void
    let onInputFocusedChange: (Bool) -> Void
    let onKeyboardWillChangeFrame: (Notification) -> Void
    let onKeyboardDidShow: () -> Void
    let onKeyboardWillHide: () -> Void
    let onFocusInputTriggerChange: () -> Void
    let onTargetScrollTurnIdChange: (String?) -> Void

    func body(content: Content) -> some View {
        content
            // Match ForEach identity. A server acknowledgement can replace the
            // optimistic step ID without inserting a new row.
            .onChange(of: viewModel.messages.last?.stableRenderId) { _, lastId in
                onLastMessageRenderIdChange(lastId)
            }
            .onChange(of: isInputFocused) { _, focused in
                onInputFocusedChange(focused)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
                onKeyboardWillChangeFrame(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardDidShowNotification)) { _ in
                onKeyboardDidShow()
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
                onKeyboardWillHide()
            }
            .onChange(of: viewModel.focusInputTrigger) {
                onFocusInputTriggerChange()
            }
            .onChange(of: targetScrollTurnId) { _, targetId in
                onTargetScrollTurnIdChange(targetId)
            }
    }
}
