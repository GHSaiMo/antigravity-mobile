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
            Group {
                if viewModel.isLoading && viewModel.messages.isEmpty && !viewModel.isNewConversation {
                    loadingStateView
                } else if let err = viewModel.errorMessage, viewModel.messages.isEmpty && !viewModel.isNewConversation {
                    errorStateView(err: err)
                } else {
                GeometryReader { geometry in
                    ScrollViewReader { proxy in
                        ZStack(alignment: .bottomTrailing) {
                            messagesScrollView(proxy: proxy, viewportWidth: geometry.size.width, viewportHeight: geometry.size.height)
                                .opacity(jumpTransitionDimmed ? 0.35 : 1.0)
                                .animation(.easeOut(duration: 0.2), value: jumpTransitionDimmed)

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
                        .onAppear {
                            currentViewportHeight = geometry.size.height
                        }
                        .onChange(of: geometry.size.height) { oldHeight, newHeight in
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
                        }
                        .onChange(of: geometry.size.width) { oldWidth, newWidth in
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
                    }
                }
            }
        }
        }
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
                        viewModel.errorMessage = nil
                        Task { await viewModel.loadMessages() }
                    },
                    onStartNewSession: {
                        viewModel.errorMessage = nil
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
                insertCommitAndPush()
            }
        }
        .sheet(item: $viewModel.exportedMarkdownFile) { file in
            ShareSheetView(activityItems: [file.url])
                .presentationDetents([.medium, .large])
        }
        .sheet(item: $selectedSubagentDetail) { sa in
            SubagentDetailSheet(
                subagent: sa,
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
            WorkflowTemplateSheet(
                initialEditing: workflowSheetStartInEditMode,
                slashCommands: viewModel.slashCommands
            ) { templatePrompt in
                viewModel.applyWorkflowTemplate(templatePrompt)
                isInputFocused = true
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
    var chatLiveSyncPill: some View {
        if !viewModel.messages.isEmpty && !viewModel.isDraftConversation {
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
    
    func messagesScrollView(proxy: ScrollViewProxy, viewportWidth: CGFloat, viewportHeight: CGFloat) -> some View {
        let step1 = messagesScrollCore(proxy: proxy, viewportWidth: viewportWidth, viewportHeight: viewportHeight)
        let step2 = applyScrollGesturesAndLifecycle(step1, proxy: proxy)
        let step3 = applyScrollLoadingAndTriggerHandlers(step2, proxy: proxy)
        return applyScrollMessageAndFocusHandlers(step3, proxy: proxy)
    }

    private func messagesScrollCore(proxy: ScrollViewProxy, viewportWidth: CGFloat, viewportHeight: CGFloat) -> some View {
        let resolvedListWidth = horizontalSizeClass == .regular ? min(viewportWidth, chatReadableMaxWidth) : viewportWidth
        let agentMarkdownWidth = max(resolvedListWidth - 88, 200)
        let isSyncingCachedChat = !viewModel.messages.isEmpty
            && !viewModel.isDraftConversation
            && viewModel.isShowingCachedMessages
            && viewModel.isSyncingLive
            && !viewModel.syncFailureWhileCached
            && !viewModel.hasActiveSendDelivery
        return ScrollView(.vertical, showsIndicators: true) {
            messagesList(proxy: proxy, viewportHeight: viewportHeight)
                .environment(\.markdownAvailableWidth, agentMarkdownWidth)
                .frame(width: resolvedListWidth)
                .frame(maxWidth: .infinity)
                .opacity(isSyncingCachedChat ? 0.62 : 1.0)
                .animation(.easeOut(duration: 0.22), value: isSyncingCachedChat)
                .coordinateSpace(name: "ChatScrollContentSpace")
                .background(
                    ChatScrollBottomPinner(
                        scrollHUD: scrollHUD,
                        canPin: hasInitiallyAligned && !preserveScrollOnReturn,
                        preserveScrollOnReturn: preserveScrollOnReturn,
                        isKeyboardActive: isInputFocused || isDockedKeyboardVisible,
                        hasScrollableContent: !viewModel.messages.isEmpty || shouldShowThinkingBubble,
                        useLazyStack: useLazyMessagesStack,
                        lastMessageId: viewModel.messages.last?.id,
                        onAttachScrollView: {
                            ensureFreshVisitPrepared()
                        },
                        onUserTouchScrollBegan: {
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
                            if liveDistanceFromBottom() >= 72 {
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
                        onNeedLazyBottomSync: {
                            scrollToBottom(proxy: proxy, animated: !scrollHUD.isSettlingInitialEntry)
                        },
                        onScrollMetricsChange: { metrics in
                            handleScrollMetricsChange(metrics, proxy: proxy)
                        },
                        onLegacyScrollIdle: {
                            handleScrollIdleSettled(proxy: proxy)
                        }
                    )
                )
        }
        .coordinateSpace(name: "ChatScrollViewportSpace")
        .environment(\.chatStickyCollapseTracker, stickyCollapseTracker)
        // 仅当进场目标为「最底边」时首帧使用 .bottom 初始锚点；
        // 存在历史书签或需直达新未读 Agent 回复开头时，取消底部初始锚点，避免 SwiftUI 贴底与单一控制器锚点对齐互相拉扯。
        .mgyDefaultScrollAnchor((entryBookmark == nil && !entryIsUnread) ? .bottom : nil, for: .initialOffset)
        .mgyDefaultScrollAnchor(.top, for: .alignment)
        .overlay(alignment: .top) {
            ChatStickyCollapseBarView(
                tracker: stickyCollapseTracker,
                topOffset: showsCollapsedFloatingActivityPill ? 38 : 0,
                isSuppressed: isOverviewHubExpanded,
                suppressingExpandedState: expandedComposerState
            ) { entry in
                stickyCollapseTracker.remove(id: entry.id)
                entry.onCollapse()
                if let anchorID = entry.scrollAnchorID {
                    DispatchQueue.main.async {
                        scrollHUD.markProgrammaticScroll()
                        withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                            proxy.scrollTo(anchorID, anchor: .top)
                        }
                    }
                }
            }
        }
        .overlay(alignment: .bottom) {
            ZStack {
                chatLiveSyncPill
            }
            .padding(.bottom, 10)
            .animation(.snappy(duration: 0.24), value: viewModel.isSyncingLive)
            .animation(.snappy(duration: 0.24), value: viewModel.isShowingCachedMessages)
            .animation(.snappy(duration: 0.24), value: viewModel.syncFailureWhileCached)
            .animation(.snappy(duration: 0.24), value: viewModel.showJustSyncedPill)
            .animation(.snappy(duration: 0.24), value: viewModel.hasActiveSendDelivery)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onChange(of: viewModel.turnsCount) { _, _ in
            // Defer turn-index HUD sync past the active SwiftUI frame so mutating
            // `scrollHUD.currentVisibleTurnIndex` (observed by `ChatToolbarPrincipalView`)
            // never re-enters `.toolbar` / `NavigationRequestObserver` in the same frame.
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.032) {
                updateCurrentVisibleTurn(viewportHeight: currentViewportHeight > 0 ? currentViewportHeight : viewportHeight)
            }
        }
    }

    private func applyScrollGesturesAndLifecycle<Content: View>(_ content: Content, proxy: ScrollViewProxy) -> some View {
        content
            .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
            .background(Color(uiColor: .systemBackground))
            .contentShape(Rectangle())
            .simultaneousGesture(
                TapGesture().onEnded {
                    let showingLaunchpad = viewModel.messages.isEmpty
                        && AppSettings.shared.shouldShowNewChatLaunchpad
                        && viewModel.branchOrigin == nil
                    if isInputFocused && !showingLaunchpad {
                        isInputFocused = false
                    }
                }
            )
            .modifier(
                ChatScrollPhaseCompatModifier(
                    onInteracting: {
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
                        scrollHUD.bottomPinner?.stopAllAnimations()
                        scrollHUD.isUserDragging = true
                        scrollHUD.cancelScrollHealAndJumpTasks()
                    },
                    onDeceleratingOrAnimating: {
                        scrollHUD.isUserDragging = false
                        scrollHUD.isScrollMoving = true
                    },
                    onIdle: {
                        handleScrollIdleSettled(proxy: proxy)
                    },
                    onUnknown: { isScrolling in
                        scrollHUD.isUserDragging = false
                        scrollHUD.isScrollMoving = isScrolling
                    }
                )
            )
            .scrollDismissesKeyboard(.interactively)
            .refreshable {
                await viewModel.loadMessages()
            }
            .onAppear {
                ensureFreshVisitPrepared()
                if !viewModel.messages.isEmpty {
                    DispatchQueue.main.async {
                        commitEntryAlignmentIfNeeded(proxy: proxy)
                    }
                }
            }
    }

    private func handleScrollIdleSettled(proxy: ScrollViewProxy) {
        scrollHUD.isUserDragging = false
        scrollHUD.isScrollMoving = false
        let settledDist = liveDistanceFromBottom()
        let isContentFittingIdle = isScrollContentFitting()
        let isLastRowReadyIdle = scrollHUD.isBottomAnchorMaterialized
            || scrollHUD.isLastRowMaterialized(
                lastMessageId: viewModel.messages.last?.id,
                useLazyStack: useLazyMessagesStack
            )
        // 严禁在此处仅因 settledDist > 48 就伪造“用户手动打断”：
        // 若仍处于自动跟底态且未被用户触屏，任何偏离都只能是异步排版/LazyVStack/网络刷新导致，绝不应写成幽灵书签。
        if settledDist <= 64 && (isContentFittingIdle || isLastRowReadyIdle) {
            if scrollHUD.entryPhase != .anchoringTarget
                && (isContentFittingIdle
                    || (scrollHUD.hasUserManuallyScrolledThisVisit
                        && scrollHUD.wasScrollingDownward
                        && settledDist <= 24)) {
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
            captureLiveBookmarkIfNeeded()
        }
        scheduleMidScrollBlankHealIfNeeded(proxy: proxy, viewportHeight: currentViewportHeight)
        if scrollHUD.isAutoFollowing, scrollHUD.lastQuantizedDistanceFromBottom < -64 {
            scheduleOvershootHeal(overshoot: -scrollHUD.lastQuantizedDistanceFromBottom, proxy: proxy)
        }
    }

    /// Driven directly from `ChatScrollBottomPinner`'s UIKit `UIScrollView` KVO (instead of SwiftUI's
    /// `.onScrollGeometryChange`, which emits `<OnScrollGeometryChange Modifier> tried to update multiple times per frame`
    /// whenever `LazyVStack` resolves estimated row heights within a single layout pass).
    private func handleScrollMetricsChange(_ metrics: ChatScrollMetrics, proxy: ScrollViewProxy) {
        if metrics.contentHeight > 0 && abs(scrollHUD.messagesContentHeight - metrics.contentHeight) > 1 {
            scrollHUD.messagesContentHeight = metrics.contentHeight
        }
        var shouldWakeStepper = false
        let prevOffsetY = scrollHUD.lastQuantizedOffsetY
        let prevContentH = scrollHUD.lastKnownContentHeight
        if prevOffsetY >= 0 && !scrollHUD.isRecentlyProgrammaticScrolling {
            let offsetDelta = metrics.quantizedOffsetY - prevOffsetY
            let isUserDrivenMotion = scrollHUD.isUserDragging
                || (scrollHUD.isScrollMoving && scrollHUD.hasUserManuallyScrolledThisVisit)
            // 仅识别真实状态栏点击回顶（内容总高未变，偏移从深处直接回到顶边）
            let isStatusBarScrollToTop = scrollHUD.entryPhase == .settled
                && metrics.quantizedOffsetY <= 8
                && prevOffsetY > 120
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
        scrollHUD.lastQuantizedOffsetY = metrics.quantizedOffsetY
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

            // Reverse infinite scroll: automatically load earlier messages when user scrolls near the top
            // while locking UIScrollView contentSize KVO compensation so viewport never jumps.
            if hasInitiallyAligned,
               viewModel.hasMore,
               !viewModel.isLoadingOlder,
               !viewModel.isLoading,
               !scrollHUD.isAutoFollowing,
               latest.quantizedOffsetY <= 140 {
                triggerAutoLoadOlderMessages()
            }
            let effectiveVH = currentViewportHeight > 0 ? currentViewportHeight : latest.viewportHeight
            let anchorMaxY = effectiveVH + latest.quantizedDistanceFromBottom
            let isContentFitting = latest.contentHeight <= effectiveVH
            // 必须确认最后一行或底部锚点已实际挂载，排除 LazyVStack 卸载超长行引起的负值假贴底；
            // 同时纳入 BOTTOM_ANCHOR 挂载态，避免末尾为合并子代理卡片或思考气泡时误判未贴底。
            let isLastRowReady = scrollHUD.isBottomAnchorMaterialized
                || scrollHUD.isLastRowMaterialized(
                    lastMessageId: viewModel.messages.last?.id,
                    useLazyStack: useLazyMessagesStack
                )
            let isAtTrueBottom = isContentFitting || (
                isLastRowReady
                && latest.quantizedDistanceFromBottom >= -32
                && latest.quantizedDistanceFromBottom <= 24
            )
            // 视觉「已在底部」阈值（<= 64pt，含底端橡皮筋回弹负值）：
            // 无论是否曾中断自动跟底，只要处于最底部区间就绝不显示回底按钮
            let isVisuallyAtBottom = isContentFitting || (
                isLastRowReady
                && latest.quantizedDistanceFromBottom <= 64
            )
            // 仅当用户主动手动向下滑回真正最底端（<= 24pt）时，才恢复自动跟底；绝不在上滑/停驻时误重置
            if isAtTrueBottom
                && !isContentFitting
                && scrollHUD.hasUserInteracted
                && scrollHUD.hasUserManuallyScrolledThisVisit
                && scrollHUD.wasScrollingDownward
                && !scrollHUD.isRecentlyProgrammaticScrolling
                && (scrollHUD.isUserDragging || scrollHUD.isScrollMoving) {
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
            if scrollHUD.midScrollBlankHealTask != nil
                && (scrollHUD.isAutoFollowing ? isLastRowReady : !scrollHUD.materializedMessageIds.isEmpty) {
                scrollHUD.midScrollBlankHealTask?.cancel()
                scrollHUD.midScrollBlankHealTask = nil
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

    private func applyScrollLoadingAndTriggerHandlers<Content: View>(_ content: Content, proxy: ScrollViewProxy) -> some View {
        content
            .onChange(of: hasInitiallyAligned) { _, aligned in
                if aligned && settledMessageIds == nil {
                    markCurrentMessagesSettled()
                }
            }
            .onChange(of: viewModel.isLoadingOlder) { wasLoading, isLoading in
                if wasLoading && !isLoading {
                    markCurrentMessagesSettled()
                }
            }
            .onChange(of: initialLoadCompletedTick) { _, _ in
                guard !viewModel.messages.isEmpty else { return }
                markCurrentMessagesSettled()
                DispatchQueue.main.async {
                    commitEntryAlignmentIfNeeded(proxy: proxy, isPostNetworkRefresh: true)
                }
            }
            .onChange(of: viewModel.isLoading) { _, loading in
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
            }
            .onChange(of: viewModel.isLoadingOlder) { _, loadingOlder in
                // Do NOT flip VStack -> LazyVStack mid-prepend (swapping container destroys scroll anchor and jumps to top).
                if !loadingOlder {
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        scrollHUD.endPrependAnchorLock()
                    }
                }
            }
            .onChange(of: viewModel.isSyncingLive) { wasSyncing, isSyncing in
                if !wasSyncing && isSyncing {
                    // 缓存态发起实时同步期间延长原进场稳定窗上限，避免慢网/中继 RTT 超过 0.65s 提前过期为 .settled。
                    if scrollHUD.entryPhase == .settlingBottom && !scrollHUD.hasUserManuallyScrolledThisVisit {
                        scrollHUD.beginBottomEntrySettle(maxDuration: 1.8)
                    }
                    return
                }
                guard wasSyncing && !isSyncing,
                      !viewModel.syncFailureWhileCached,
                      !viewModel.messages.isEmpty else {
                    return
                }
                markCurrentMessagesSettled()
                // 同步续期原进场稳定窗（仅修改 @ObservationIgnored 字段，零重入开销），
                // 确保同帧随后到达的 messages.last?.id 与 contentSize KVO 均走无动画原子贴底而非触发动画扫屏。
                if entryBookmark == nil && (!entryIsUnread || (hasInitiallyAligned && scrollHUD.isAutoFollowing)) {
                    scrollHUD.rearmBottomEntrySettleIfUntouched(maxDuration: 0.45)
                }
                // 统一收敛回单一进场对齐控制器（无动画原子贴底 + 续期稳定窗，绝不提前结束 settlingBottom 或启动多拍动画抢滚）。
                DispatchQueue.main.async {
                    commitEntryAlignmentIfNeeded(proxy: proxy, isPostNetworkRefresh: true)
                }
            }
            .onChange(of: viewModel.scrollToBottomTrigger) { _, _ in
                scrollHUD.enterFollowingBottom(clearEntrySettle: true)
                scrollHUD.lockedTurnIndex = nil
                ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
                scheduleCoalescedScrollToBottom(proxy: proxy, animated: true, refreshHUD: true)
            }
    }

    private func applyScrollMessageAndFocusHandlers<Content: View>(_ content: Content, proxy: ScrollViewProxy) -> some View {
        content
            .onChange(of: viewModel.messages.last?.id) { _, lastId in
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
                // 入口稳定期内由 ChatScrollBottomPinner.contentSizeObservation 同帧原子锁底；
                // 正常会话中新消息到达时，VStack 由唯一控制器 smooth 追底，LazyVStack 仅在未挂载时补锚点。
                if scrollHUD.isSettlingInitialEntry || viewModel.isSyncingLive {
                    if useLazyMessagesStack {
                        DispatchQueue.main.async {
                            scrollToBottom(proxy: proxy, animated: false)
                        }
                    }
                    return
                }
                if !useLazyMessagesStack, scrollHUD.bottomPinner != nil {
                    scheduleCoalescedScrollToBottom(proxy: proxy, animated: true)
                } else {
                    let isStreamingAgent = viewModel.messages.last?.isAgent == true && viewModel.isActivelyRunning
                    scheduleCoalescedScrollToBottom(proxy: proxy, animated: !isStreamingAgent)
                }
            }
            .onChange(of: isInputFocused) { _, focused in
                if focused {
                    initialKeyboardLatch = false
                    if !scrollHUD.isNearBottom && liveDistanceFromBottom() >= 68 && !viewModel.messages.isEmpty {
                        wakeStepper()
                    }
                    armKeyboardBottomPinIfNearBottom(proxy: proxy, settleDelay: 0.35)
                } else {
                    scrollHUD.cancelKeyboardBottomPin()
                    if !scrollHUD.isNearBottom && liveDistanceFromBottom() >= 68 && !viewModel.messages.isEmpty {
                        wakeStepper()
                    }
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
                handleKeyboardWillChangeFrame(notif, proxy: proxy)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardDidShowNotification)) { _ in
                handleKeyboardDidShow(proxy: proxy)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
                scrollHUD.lastKeyboardOverlapHeight = 0
                scrollHUD.cancelKeyboardBottomPin()
            }
            .onChange(of: viewModel.focusInputTrigger) {
                Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 100_000_000)
                    isInputFocused = true
                }
            }
            .onChange(of: targetScrollTurnId) { _, targetId in
                guard let targetId = targetId else { return }
                scrollHUD.cancelScrollHealAndJumpTasks()
                if targetId == "BOTTOM_ANCHOR" {
                    scrollHUD.hasUserManuallyScrolledThisVisit = true
                    scrollHUD.enterFollowingBottom(clearEntrySettle: true)
                    scrollHUD.isNearBottom = true
                    scrollHUD.markProgrammaticScroll()
                    scrollHUD.lastKnownVisibleMessageId = viewModel.messages.last?.id
                    ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
                    withAnimation(.easeOut(duration: 0.2)) {
                        proxy.scrollTo("BOTTOM_ANCHOR", anchor: .bottom)
                    }
                    scrollHUD.turnJumpTask = Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 240_000_000)
                        guard !Task.isCancelled, !scrollHUD.isUserDragging, scrollHUD.isAutoFollowing else { return }
                        scrollHUD.markProgrammaticScroll()
                        if useLazyMessagesStack,
                           let lastId = viewModel.messages.last?.id,
                           !scrollHUD.isLastRowMaterialized(lastMessageId: lastId, useLazyStack: true) {
                            proxy.scrollTo(lastId, anchor: .bottom)
                            proxy.scrollTo("BOTTOM_ANCHOR", anchor: .bottom)
                        } else {
                            scrollHUD.bottomPinner?.nudgeToBottomSmoothly()
                        }
                        if liveDistanceFromBottom() <= 72 {
                            scrollHUD.isNearBottom = true
                            hideStepperImmediately()
                        }
                    }
                } else {
                    scrollHUD.enterUserBrowsing()
                    scrollHUD.isNearBottom = false
                    scrollHUD.lastKnownVisibleMessageId = targetId

                    // 1. 若目标为首条消息或首轮，先对齐顶部锚点唤醒顶部区域渲染
                    if targetId == viewModel.messages.first?.id || targetId == "TOP_ANCHOR" {
                        scrollHUD.markProgrammaticScroll()
                        proxy.scrollTo("TOP_ANCHOR", anchor: .top)
                    }

                    // 2. 立即跳转至目标消息行
                    scrollHUD.markProgrammaticScroll()
                    proxy.scrollTo(targetId, anchor: .top)

                    // 3. 在 Sheet 转场关闭及 Lazy 视图实例化/前置加载重排阶段做可取消的多级微调校准（用户一旦触摸拖动立即中止）
                    scrollHUD.turnJumpTask = Task { @MainActor in
                        for delayNs: UInt64 in [50_000_000, 110_000_000, 180_000_000, 260_000_000] {
                            try? await Task.sleep(nanoseconds: delayNs)
                            guard !Task.isCancelled, !scrollHUD.isUserDragging else { return }
                            scrollHUD.markProgrammaticScroll()
                            proxy.scrollTo(targetId, anchor: .top)
                        }
                    }
                }
                highlightedTurnMessageId = targetId
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.72) {
                    if targetScrollTurnId == targetId {
                        targetScrollTurnId = nil
                    }
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
                    if highlightedTurnMessageId == targetId {
                        withAnimation(.easeOut(duration: 0.3)) {
                            highlightedTurnMessageId = nil
                        }
                    }
                }
            }
    }
    
    var canScheduleAutoFocus: Bool {
        guard !hasAutoFocused, autoFocusTask == nil, !hasPendingInitialLaunchAction else { return false }
        return shouldAutoFocus && viewModel.messages.isEmpty
    }
    
    /// 消息极少且内容轻量时用确定性无压缩纵向布局（不挂 scrollTargetLayout，避免流式增长时与底部贴合争抢锚点，
    /// 也避免 SwiftUI `VStack` 在有限放置高度下用 `remaining / k` 挤压含弹性文本的长气泡并把余量留成底部大白区）；
    /// 超长会话使用带 `.scrollTargetLayout()` 锚点保护的 LazyVStack，
    /// 使上方未渲染超长气泡在向上回滚实例化时保持当前阅读行视觉位置稳定不乱跳。
    /// 通过锁存的 `useLazyMessagesStack` 控制容器身份，绝不在流式输出跨过阈值瞬间切换容器。
    @ViewBuilder
    func messagesStack<C: View>(@ViewBuilder _ content: () -> C) -> some View {
        if !useLazyMessagesStack {
            UnboundedVerticalStackLayout(spacing: 8) { content() }
        } else {
            // 运行流式期间关闭 scrollTargetLayout，避免顶部锚点锁定与平滑跟底争抢方向盘；
            // 静态超长历史回看时启用锚点保护（不切换容器身份，绝不销毁子树）。
            LazyVStack(spacing: 8) { content() }
                .scrollTargetLayout(isEnabled: !viewModel.isActivelyRunning)
        }
    }

    @ViewBuilder
    func messagesList(proxy: ScrollViewProxy, viewportHeight: CGFloat) -> some View {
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
        messagesStack {
            Color.clear
                .frame(maxWidth: .infinity)
                .frame(height: shouldReserveFloatingHubTopClearance ? 40 : 1)
                .id("TOP_ANCHOR")

            if let origin = branchOrigin {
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
                    if viewModel.hasMore && !viewModel.messages.contains(where: { $0.id == "step-0" || $0.effectiveStepIndex == 0 }) {
                        loadOlderMessagesButton(proxy: proxy)
                    }
                    let sharedTSMap = viewModel.cachedTimestampDecorations(for: sharedPrefixMessages, sliceKey: "shared")
                    ForEach(sharedPrefixMessages, id: \.stableRenderId) { message in
                        let tsInfo = sharedTSMap[message.id]
                        messageRow(
                            message: message,
                            isLast: false,
                            isActive: false,
                            isActivePlan: false,
                            isHighlighted: highlightedId == message.id,
                            firstUserMessageId: firstUserMessageId,
                            canRevert: false,
                            attachedSideQuestions: [],
                            canInsertToParent: false,
                            timeDividerText: tsInfo?.divider,
                            previousTimestamp: tsInfo?.prevTimestamp,
                            proxy: proxy
                        )
                        .opacity(0.82)
                    }
                    BranchForkDividerView {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            showSharedBranchContext = false
                        }
                    }
                    .id("BRANCH_FORK_DIVIDER")
                }

                if branchOnlyMessages.isEmpty && !viewModel.isRunning && !viewModel.isAwaitingResponse {
                    emptyStateView
                }

                let branchTSMap = viewModel.cachedTimestampDecorations(for: branchOnlyMessages, sliceKey: "branch")
                ForEach(branchOnlyMessages, id: \.stableRenderId) { message in
                    let tsInfo = branchTSMap[message.id]
                    messageRow(
                        message: message,
                        isLast: message.id == lastId,
                        isActive: (message.id == lastId) && isStreamingOrRunning,
                        isActivePlan: message.id == activePlanId,
                        isHighlighted: highlightedId == message.id,
                        firstUserMessageId: firstUserMessageId,
                        canRevert: canRevert,
                        attachedSideQuestions: sideQuestionsMap[message.id] ?? [],
                        canInsertToParent: message.isAgent && !origin.parentCascadeId.isEmpty,
                        timeDividerText: tsInfo?.divider,
                        previousTimestamp: tsInfo?.prevTimestamp,
                        proxy: proxy
                    )
                }
            } else {
                if viewModel.hasMore && !viewModel.messages.contains(where: { $0.id == "step-0" || $0.effectiveStepIndex == 0 }) {
                    loadOlderMessagesButton(proxy: proxy)
                }
                
                if viewModel.messages.isEmpty && liveVoicePending == nil {
                    let showingLaunchpad = AppSettings.shared.shouldShowNewChatLaunchpad && viewModel.branchOrigin == nil
                    emptyStateView
                        .frame(
                            minHeight: max(viewportHeight - 16, 140),
                            alignment: showingLaunchpad ? .top : .center
                        )
                        .background {
                            if showingLaunchpad {
                                Color.clear
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        if isInputFocused || initialKeyboardLatch {
                                            autoFocusTask?.cancel()
                                            hasAutoFocused = true
                                            initialKeyboardLatch = false
                                            isInputFocused = false
                                            UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                                        }
                                    }
                            }
                        }
                }

                let subagentGrouping = viewModel.cachedConsecutiveSubagentGrouping()
                let messageTSMap = viewModel.cachedTimestampDecorations(for: viewModel.messages, sliceKey: "main")
                ForEach(viewModel.messages, id: \.stableRenderId) { message in
                    if subagentGrouping.absorbedIds.contains(message.id) {
                        EmptyView()
                    } else if let groupedSubs = subagentGrouping.groupByHeadId[message.id] {
                        MessageTimestampSwipeOffsetContainer(
                            revealState: scrollHUD.timestampReveal,
                            offsetFactor: 1.0,
                            content: SubagentGroupInlineCardView(items: groupedSubs)
                                .padding(.horizontal, 12)
                        )
                            .id(message.id)
                            .background(
                                ChatRowFrameProbe(messageId: message.id, scrollHUD: scrollHUD) { span in
                                    handlePendingAnchorSpan(span, for: message.id)
                                }
                            )
                            .onAppear {
                                scrollHUD.materializedMessageIds.insert(message.id)
                            }
                            .onDisappear {
                                scrollHUD.materializedMessageIds.remove(message.id)
                                if useLazyMessagesStack {
                                    scrollHUD.rowFramesInContent.removeValue(forKey: message.id)
                                    scrollHUD.rowProbeViews.removeValue(forKey: message.id)
                                }
                            }
                    } else {
                        let tsInfo = messageTSMap[message.id]
                        messageRow(
                            message: message,
                            isLast: message.id == lastId,
                            isActive: (message.id == lastId) && isStreamingOrRunning,
                            isActivePlan: message.id == activePlanId,
                            isHighlighted: highlightedId == message.id,
                            firstUserMessageId: firstUserMessageId,
                            canRevert: canRevert,
                            attachedSideQuestions: sideQuestionsMap[message.id] ?? [],
                            canInsertToParent: false,
                            timeDividerText: tsInfo?.divider,
                            previousTimestamp: tsInfo?.prevTimestamp,
                            proxy: proxy
                        )
                    }
                }
            }

            if let liveVoice = liveVoicePending {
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
            
            if shouldShowThinkingBubble {
                MessageTimestampSwipeOffsetContainer(
                    revealState: scrollHUD.timestampReveal,
                    offsetFactor: MessageTimestampRevealState.leftPaddedFactor,
                    content: AgentThinkingBubbleView(
                        focusText: viewModel.activeFocus,
                        startedAt: viewModel.activeFocusStartedAt
                    )
                )
                    .id("THINKING_INDICATOR")
                    .transition(.opacity)
            }
            
            Color.clear
                .frame(maxWidth: .infinity)
                .frame(height: 1)
                .id("BOTTOM_ANCHOR")
                .onAppear {
                    scrollHUD.isBottomAnchorMaterialized = true
                    if liveDistanceFromBottom() <= 72 {
                        DispatchQueue.main.async {
                            if scrollHUD.isBottomAnchorMaterialized && liveDistanceFromBottom() <= 72 {
                                if !scrollHUD.isNearBottom {
                                    scrollHUD.isNearBottom = true
                                }
                                hideStepperImmediately()
                            }
                        }
                    }
                }
                .onDisappear {
                    scrollHUD.isBottomAnchorMaterialized = false
                }
        }
        .padding(.top, 12)
        .padding(.bottom, 4)
        .frame(maxWidth: .infinity)
    }

    var shouldShowThinkingBubble: Bool {
        (viewModel.isAwaitingResponse || viewModel.isRunning) && (viewModel.messages.last?.isToolBatch != true)
    }

    @ViewBuilder
    func messageRow(
        message: ChatMessage,
        isLast: Bool,
        isActive: Bool,
        isActivePlan: Bool,
        isHighlighted: Bool,
        firstUserMessageId: String?,
        canRevert: Bool,
        attachedSideQuestions: [SideQuestionCardItem],
        canInsertToParent: Bool,
        timeDividerText: String?,
        previousTimestamp: String?,
        proxy: ScrollViewProxy
    ) -> some View {
        EquatableMessageRow(
            message: message,
            isActive: isActive,
            isActivePlan: isActivePlan,
            isScheduledTaskPrompt: viewModel.isScheduledTaskPromptMessage(message, firstUserMessageId: firstUserMessageId),
            deliveryStatus: viewModel.deliveryStatus(for: message),
            isHighlighted: isHighlighted,
            canRevert: canRevert,
            attachedSideQuestions: attachedSideQuestions,
            canInsertToParent: canInsertToParent,
            timeDividerText: timeDividerText,
            previousTimestamp: previousTimestamp,
            scrollHUD: scrollHUD,
            onFollowStreamGrowth: { followStreamGrowth(proxy: proxy) },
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
            onStopWorkflow: {
                handleCancel()
            },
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
            makeShareContext: { shareContext(for: message) },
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
            }
        )
        .equatable()
        .modifier(LiveRowEntranceModifier(
            animate: !message.isUser
                && hasInitiallyAligned
                && scrollHUD.entryPhase == .settled
                && !viewModel.isSyncingLive
                && !scrollHUD.isPrependAnchorActive
                && !viewModel.isLoadingOlder
                && settledMessageIds != nil
                && !(settledMessageIds?.contains(message.id) ?? true)
                && !(settledMessageIds?.contains(message.stableRenderId) ?? true)
        ))
        .background(
            ChatRowFrameProbe(messageId: message.id, scrollHUD: scrollHUD) { span in
                handlePendingAnchorSpan(span, for: message.id)
            }
            .id(message.id)
        )
        .onAppear {
            scrollHUD.materializedMessageIds.insert(message.id)
            if isLast {
                scrollHUD.lastRowMaterialized = true
                let dist = scrollHUD.lastQuantizedDistanceFromBottom
                if scrollHUD.hasUserInteracted
                    && scrollHUD.hasUserManuallyScrolledThisVisit
                    && scrollHUD.wasScrollingDownward
                    && !scrollHUD.isRecentlyProgrammaticScrolling
                    && (scrollHUD.isUserDragging || scrollHUD.isScrollMoving)
                    && dist >= -32 && dist <= 24 {
                    scrollHUD.enterFollowingBottom()
                    ChatScrollBookmarkStore.shared.clear(for: viewModel.cascadeId)
                    DispatchQueue.main.async {
                        if !scrollHUD.isNearBottom {
                            scrollHUD.isNearBottom = true
                            updateCurrentVisibleTurn(viewportHeight: currentViewportHeight)
                        }
                        hideStepperImmediately()
                    }
                }
            }
        }
        .onDisappear {
            scrollHUD.materializedMessageIds.remove(message.id)
            if useLazyMessagesStack {
                scrollHUD.rowFramesInContent.removeValue(forKey: message.id)
                scrollHUD.rowProbeViews.removeValue(forKey: message.id)
            }
            scrollHUD.lastRowMaterialized = scrollHUD.isLastRowMaterialized(
                lastMessageId: viewModel.messages.last?.id,
                useLazyStack: useLazyMessagesStack
            )
        }
    }

    private func handlePendingAnchorSpan(_ span: RowVerticalSpan, for messageId: String) {
        if scrollHUD.entryPhase == .anchoringTarget,
           scrollHUD.pendingAnchor?.messageId == messageId,
           !scrollHUD.hasUserManuallyScrolledThisVisit,
           scrollHUD.bottomPinner?.applyPendingAnchorIfReady(using: span) == true {
            syncPostEntryVisualState()
        }
    }
    
    /// 基于 `ChatScrollContentSpace` 静态行坐标与底层 `UIScrollView` 实时偏移推算当前视口内的可见消息区间，
    /// 完全取代逐行 120Hz `GeometryReader` + `PreferenceKey` 归约。
    func computeVisibleMessageSpans(
        viewportHeight: CGFloat,
        margin: CGFloat = -8,
        onlyMaterialized: Bool = false
    ) -> (spans: [(id: String, minY: CGFloat, maxY: CGFloat)], effectiveHeight: CGFloat) {
        let effectiveHeight = viewportHeight > 0 ? viewportHeight : (currentViewportHeight > 0 ? currentViewportHeight : 600)
        let visibleTopContentY: CGFloat
        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let originY = scrollHUD.bottomPinner?.contentOriginYInScrollView() ?? 0
            visibleTopContentY = sv.contentOffset.y + sv.adjustedContentInset.top - originY
        } else if scrollHUD.lastQuantizedOffsetY >= 0 {
            visibleTopContentY = scrollHUD.lastQuantizedOffsetY
        } else {
            visibleTopContentY = 0
        }

        let rendered = visibleRenderedMessages
        let minVisibleY = -margin
        let maxVisibleY = effectiveHeight + margin
        var result: [(id: String, minY: CGFloat, maxY: CGFloat)] = []
        result.reserveCapacity(min(rendered.count, 16))
        for msg in rendered {
            if onlyMaterialized && !scrollHUD.materializedMessageIds.contains(msg.id) {
                continue
            }
            guard let span = scrollHUD.liveRowSpan(for: msg.id) else { continue }
            let viewMinY = span.minY - visibleTopContentY
            let viewMaxY = span.maxY - visibleTopContentY
            if viewMaxY > minVisibleY && viewMinY < maxVisibleY {
                result.append((id: msg.id, minY: viewMinY, maxY: viewMaxY))
            }
        }
        return (result, effectiveHeight)
    }

    func hasAnyMaterializedMessageInViewport(viewportHeight: CGFloat, margin: CGFloat = 80) -> Bool {
        guard !scrollHUD.materializedMessageIds.isEmpty else { return false }
        let (spans, _) = computeVisibleMessageSpans(
            viewportHeight: viewportHeight,
            margin: margin,
            onlyMaterialized: true
        )
        if !spans.isEmpty {
            return true
        }
        // 刚挂载尚未回报静态几何坐标的行视为有效，避免首帧误触发空白自愈
        let hasRecordedAnyMaterialized = scrollHUD.materializedMessageIds.contains {
            scrollHUD.liveRowSpan(for: $0) != nil
        }
        return !hasRecordedAnyMaterialized
    }

    func updateCurrentVisibleTurn(viewportHeight: CGFloat) {
        let (visibleInViewport, effectiveHeight) = computeVisibleMessageSpans(
            viewportHeight: viewportHeight,
            margin: -8,
            onlyMaterialized: false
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
        if let bestId = bestGeo?.id {
            scrollHUD.lastKnownVisibleMessageId = bestId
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
                preparePrependAnchorLock()
            })
        }
    }

    private func preparePrependAnchorLock() {
        guard let sv = scrollHUD.underlyingScrollView,
              sv.window != nil,
              sv.bounds.height > 1 else {
            scrollHUD.beginPrependAnchorLock(duration: 0.45)
            return
        }
        let originY = scrollHUD.bottomPinner?.contentOriginYInScrollView() ?? 0
        let visibleTopContentY = sv.contentOffset.y + sv.adjustedContentInset.top - originY
        let rendered = visibleRenderedMessages

        var chosen: (id: String, span: RowVerticalSpan)? = nil
        for msg in rendered {
            if useLazyMessagesStack && !scrollHUD.materializedMessageIds.contains(msg.id) {
                continue
            }
            guard let span = scrollHUD.liveRowSpan(for: msg.id) else { continue }
            if span.maxY > visibleTopContentY + 4 {
                if let existing = chosen {
                    if span.minY < existing.span.minY {
                        chosen = (msg.id, span)
                    }
                } else {
                    chosen = (msg.id, span)
                }
            }
        }
        if let anchor = chosen {
            let targetScreenY = anchor.span.minY - visibleTopContentY
            scrollHUD.beginPrependAnchorLock(
                anchorMessageId: anchor.id,
                anchorMinYBefore: anchor.span.minY,
                targetScreenY: targetScreenY,
                offsetYBefore: sv.contentOffset.y,
                duration: 0.45
            )
        } else {
            scrollHUD.beginPrependAnchorLock(offsetYBefore: sv.contentOffset.y, duration: 0.45)
        }
    }

    @ViewBuilder
    func loadOlderMessagesButton(proxy: ScrollViewProxy) -> some View {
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
                    triggerAutoLoadOlderMessages()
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
                triggerAutoLoadOlderMessages()
            }
        }
    }
    

    @ViewBuilder
    var emptyStateView: some View {
        if AppSettings.shared.shouldShowNewChatLaunchpad && viewModel.branchOrigin == nil {
            NewChatLaunchpadView(
                viewModel: viewModel,
                isKeyboardFocused: isInputFocused,
                isAwaitingInitialAutoFocus: initialKeyboardLatch && viewModel.pendingInteraction == nil,
                onFillPrompt: { prompt in
                    viewModel.inputText = prompt
                    if prompt.contains("[") && prompt.contains("]") {
                        viewModel.pendingPlaceholderSearchStartUTF16 = 0
                        viewModel.pendingSelectFirstPlaceholder = true
                    }
                    hasAutoFocused = true
                    isInputFocused = true
                },
                onSelectWorkflowTemplate: { templatePrompt in
                    viewModel.applyWorkflowTemplate(templatePrompt)
                    hasAutoFocused = true
                    isInputFocused = true
                },
                onSelectSlashCommand: { cmd in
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
                onSwitchWorkspace: {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    showDraftWorkspaceSwitcher = true
                },
                onTapDirtyFiles: {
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
                onDismissKeyboard: {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                },
                onOpenWorkflowTemplates: {
                    autoFocusTask?.cancel()
                    hasAutoFocused = true
                    initialKeyboardLatch = false
                    isInputFocused = false
                    showWorkflowTemplateSheet = true
                }
            )
        } else {
            VStack(spacing: 16) {
                Spacer(minLength: 60)
                
                ZStack {
                    Circle()
                        .fill(Color.accentColor.opacity(0.12))
                        .frame(width: 58, height: 58)
                    Image(systemName: "sparkles")
                        .font(.system(size: 24, weight: .medium))
                        .foregroundColor(.accentColor)
                }
                
                VStack(spacing: 6) {
                    Text(viewModel.currentTitle)
                        .font(.system(size: 16.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    
                    Text((viewModel.isPureChat || viewModel.currentTitle == String(localized: "新对话") || viewModel.currentTitle == "新对话") ? String(localized: "新对话模式，在下方输入指令开启对话") : String(localized: "已连接工作区，在下方输入指令开启对话"))
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                
                Spacer(minLength: 60)
            }
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 32)
        }
    }
    
    // MARK: - Prompt Jump Stepper Helpers

    /// 判断当前消息列表是否完整容纳于视口内（无纵向溢出可滚动距离）。
    func isScrollContentFitting() -> Bool {
        if let sv = scrollHUD.underlyingScrollView, sv.bounds.height > 1 {
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom)
            return maxY <= minY + 1
        }
        return currentViewportHeight > 0 && scrollHUD.messagesContentHeight <= currentViewportHeight
    }

    /// 从底层 UIScrollView 实时读取精确距底距离（0 表示已贴最底或整屏内容未超视口），避免量化延迟导致底部误弹回底按钮
    func liveDistanceFromBottom() -> CGFloat {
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
        if isNear || viewModel.messages.isEmpty || liveDistanceFromBottom() < 64 {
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
              liveDistanceFromBottom() >= 68 else {
            if scrollHUD.isNearBottom || liveDistanceFromBottom() < 64 {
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
              liveDistanceFromBottom() >= 68 else {
            if scrollHUD.isNearBottom || liveDistanceFromBottom() < 64 {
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
    
    func jumpToTurn(_ turn: ConversationTurn) {
        activeTurnJumpTask?.cancel()
        scrollHUD.cancelScrollHealAndJumpTasks()
        scrollHUD.enterUserBrowsing()
        scrollHUD.isNearBottom = false
        scrollHUD.lockedTurnIndex = turn.turnIndex
        scrollHUD.currentVisibleTurnIndex = turn.turnIndex

        if viewModel.messages.contains(where: { $0.id == turn.firstMessageId }) {
            if jumpTransitionDimmed || jumpingToTurnIndex != nil {
                withAnimation(.easeOut(duration: 0.16)) {
                    jumpTransitionDimmed = false
                    jumpingToTurnIndex = nil
                }
            }
            if targetScrollTurnId == turn.firstMessageId {
                targetScrollTurnId = nil
                DispatchQueue.main.async {
                    targetScrollTurnId = turn.firstMessageId
                }
            } else {
                targetScrollTurnId = turn.firstMessageId
            }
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

            if !useLazyMessagesStack && ChatView.shouldUseLazyStack(for: viewModel.messages) {
                useLazyMessagesStack = true
                sessionStore.updateUseLazyMessagesStack(true, for: sessionKey)
                try? await Task.sleep(nanoseconds: 55_000_000)
                guard !Task.isCancelled else { return }
            } else {
                // Allow SwiftUI to mount newly prepended rows before issuing scrollTo.
                try? await Task.sleep(nanoseconds: 40_000_000)
                guard !Task.isCancelled else { return }
            }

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
                return viewModel.messages.first?.id
            }()

            if let targetId = resolvedId {
                if targetScrollTurnId == targetId {
                    targetScrollTurnId = nil
                    try? await Task.sleep(nanoseconds: 16_000_000)
                    guard !Task.isCancelled else { return }
                }
                targetScrollTurnId = targetId
            }

            try? await Task.sleep(nanoseconds: 140_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.22)) {
                jumpTransitionDimmed = false
                jumpingToTurnIndex = nil
            }
        }
    }

    private func jumpToPreviousTurn() {
        let turns = viewModel.turns
        guard !turns.isEmpty else { return }
        let targetIdx = max(1, scrollHUD.currentVisibleTurnIndex - 1)
        if let match = turns.first(where: { $0.turnIndex == targetIdx }) {
            jumpToTurn(match)
        }
    }
    
    private func jumpToNextTurnOrBottom() {
        let turns = viewModel.turns
        guard !turns.isEmpty else { return }
        let lastIdx = turns.last?.turnIndex ?? 1
        if scrollHUD.currentVisibleTurnIndex < lastIdx {
            let targetIdx = scrollHUD.currentVisibleTurnIndex + 1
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

    private func forceJumpToBottom() {
        activeTurnJumpTask?.cancel()
        activeTurnJumpTask = nil
        if jumpTransitionDimmed || jumpingToTurnIndex != nil {
            withAnimation(.easeOut(duration: 0.16)) {
                jumpTransitionDimmed = false
                jumpingToTurnIndex = nil
            }
        }
        scrollHUD.lockedTurnIndex = nil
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
    let canInsertToParent: Bool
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
    let makeShareContext: () -> ShareCardContext
    let onPreviewGallery: (ImageGalleryData) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onPresentShareCard: (BubbleShareCardPresentation) -> Void
    let onPresentTextSelection: (BubbleTextSelectionPresentation) -> Void

    static func == (lhs: EquatableMessageRow, rhs: EquatableMessageRow) -> Bool {
        lhs.message == rhs.message
            && lhs.isActive == rhs.isActive
            && lhs.isActivePlan == rhs.isActivePlan
            && lhs.isScheduledTaskPrompt == rhs.isScheduledTaskPrompt
            && lhs.deliveryStatus == rhs.deliveryStatus
            && lhs.isHighlighted == rhs.isHighlighted
            && lhs.canRevert == rhs.canRevert
            && lhs.attachedSideQuestions == rhs.attachedSideQuestions
            && lhs.canInsertToParent == rhs.canInsertToParent
            && lhs.timeDividerText == rhs.timeDividerText
            && lhs.previousTimestamp == rhs.previousTimestamp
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
                makeShareContext: makeShareContext,
                onPreviewGallery: onPreviewGallery,
                onPreviewVideo: onPreviewVideo,
                onPresentShareCard: onPresentShareCard,
                onPresentTextSelection: onPresentTextSelection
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
    }
}
