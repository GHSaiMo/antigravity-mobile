import Foundation
import SwiftUI
import UIKit
import PhotosUI
import AVFoundation

public struct ChatView: View {
    @Environment(\.dismiss) var dismiss
    @Environment(\.scenePhase) var scenePhase
    @State var viewModel: ChatViewModel
    @Environment(\.isSplitDetail) var isSplitDetail
    @Environment(\.horizontalSizeClass) var horizontalSizeClass
    @Environment(\.chatOuterRailLayout) var outerRailLayout
    @State var isInputFocused: Bool = false
    @State var expandedComposerState = ChatExpandedComposerState()
    @State var isEditingInteractionWriteIn: Bool = false
    @State var hasInitiallyAligned = false
    /// 进入子代理等子页面再返回时，保持原滚动位置，不重新对齐到底部。
    @State var preserveScrollOnReturn = false
    @State var scrollHUD: ChatScrollHUDState
    @State var stickyCollapseTracker = ChatStickyCollapseTracker()
    @State var currentViewportHeight: CGFloat = 0
    /// Message at the center of the rendered history. nil follows the latest slice.
    @State var focusMessageId: String? = nil
    /// Bumped only on scroll idle when live updates were suppressed during a frozen gesture.
    @State var gestureReleaseTick: UInt64 = 0
    /// Two-phase entry window: push frame 0 renders a compact bootstrap slice around the entry anchor
    /// so NavigationStack starts sliding immediately, then expands to the full ChatMessageWindow once settled.
    @State var hasExpandedInitialMessageWindow: Bool
    @State var initialWindowExpandTask: Task<Void, Never>? = nil
    /// 区分首进 `.task` 与子页面返回触发的 `.onAppear`，避免首进时与 `resumeActiveSession()` 重复拉取和重连流。
    @State var hasStartedInitialTask = false
    @State var showCameraPicker = false
    @State var showDocumentScanner = false
    @State var showCameraUnavailableAlert = false
    @State var showCameraPermissionAlert = false
    @State var showMicrophonePermissionAlert = false
    @State var showOtherSessionRecordingAlert = false
    @State var showSendQueuedNowConfirmAlert = false
    @State var queuedItemToSendNow: QueuedMessageItem? = nil
    @State var pendingSendAllMergedConfirm = false
    @State var pendingForceImmediateDraftConfirm = false
    let audioRecorder = AudioRecorderManager.shared
    let voiceCall = VoiceCallManager.shared
    @State var dictationManager = AudioDictationManager()
    @State var narrationPlayer = NarrationAudioPlayer()
    @State var showVoiceTroubleshootBubble = false
    @State var previewDraftGallery: ImageGalleryData? = nil
    @State var previewBubbleGallery: ImageGalleryData? = nil
    @State var previewVideoItem: DraftVideoPreviewItem? = nil
    @State var bubbleShareCardPresentation: BubbleShareCardPresentation? = nil
    @State var bubbleTextSelectionPresentation: BubbleTextSelectionPresentation? = nil
    @State var settledMessageIds: Set<String>? = nil
    @State var showAttachmentSheet = false
    @State var schedulePromptEditorTarget: SchedulePromptPresentation? = nil
    @State var schedulePromptQuotaReset: (date: Date, poolLabel: String)? = nil
    @State var scheduledItemToSendNow: ScheduledPromptItem? = nil
    @State var showSendScheduledNowConfirmAlert = false
    @State var showNavigatorSheet = false
    @State var isOverviewHubExpanded = false
    @State var showMcpSkillsSheet = false
    @State var mcpSkillsInitialTabOverride: McpSkillsSheet.Tab? = nil
    @State var showSwarmSheet = false
    @State var swarmBannerVisibilityVersion: Int = 0
    @State var activeSidecarLaunch: SidecarPanelLaunch? = nil
    @State var activeDevPreviewLaunch: DevPreviewLaunch? = nil
    @State var hostBrowserTakeoverURL: IdentifiableURL? = nil
    @State var showContextAuditSheet = false
    @State var showErrorTroubleshootSheet = false
    @State var showWorkflowTemplateSheet = false
    @State var showDraftWorkspaceSwitcher = false
    @State var showSettingsSheet = false
    @State var pendingAddGatewayAfterSettings = false
    @State var showAutoPermissionConfirm = false
    @State var showStopTaskConfirmAlert = false
    @State var workflowSheetStartInEditMode = false
    @State var modelPickerState = ModelSlidePickerState()
    @State var permissionPickerState = PermissionSlidePickerState()
    @State var workflowPickerState = WorkflowSlidePickerState()
    @State var commitPickerState = CommitSlidePickerState()
    @State var sendPickerState = SendSlidePickerState()
    @State var selectedSubagentDetail: SubagentItem? = nil
    @State var btwSheetPresentation: BtwSheetPresentation? = nil
    @State var pendingForkStepIndex: Int? = nil
    @State var showSharedBranchContext: Bool = false
    @State var showPromoteSideQuestionDialog: Bool = false

    var canPromoteSideQuestionWithWorktree: Bool {
        if let uri = viewModel.workspaceUri?.trimmingCharacters(in: .whitespacesAndNewlines), !uri.isEmpty {
            return true
        }
        if let branch = viewModel.gitBranch?.trimmingCharacters(in: .whitespacesAndNewlines), !branch.isEmpty {
            return true
        }
        let name = viewModel.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        return !name.isEmpty && name != "Chat"
    }
    @State var selectedGitHubPRItem: IdentifiableURL? = nil
    @State var pendingExternalLink: PendingExternalLink? = nil
    @State var isSlashPickerDismissed: Bool = false
    @State var highlightedTurnMessageId: String? = nil
    @State var targetScrollTurnId: String? = nil
    @State var jumpingToTurnIndex: Int? = nil
    @State var jumpTransitionDimmed: Bool = false
    @State var activeTurnJumpTask: Task<Void, Never>? = nil
    @State var chatAreaHeight: CGFloat = 0
    @State var swarmBannerHeight: CGFloat = 0
    @State var inputBarRowWidth: CGFloat = 0
    @State var toolbarContainerWidth: CGFloat = 0
    @State var outerBottomSafeArea: CGFloat = ChatBottomBarLayout.initialWindowBottomSafeArea()
    @State var isDockedKeyboardVisible: Bool = false
    let shouldAutoFocus: Bool
    let initialConversation: ConversationItem?
    let initialStatus: ConversationItem.ConversationStatus?
    /// 进入会话瞬间锁存的内存级阅读位置书签（用 @State 锁定本次挂载周期，防止父视图重绘覆盖）。
    @State var entryBookmark: ChatScrollBookmark?
    /// 进入会话瞬间锁存的未读标记（仅首次点进非运行中的未读对话时为 true，避免 markConversationAsRead 后丢失）。
    @State var entryIsUnread: Bool
    /// 区分真正的新挂载与父视图重绘/子页面返回（防止在 ChatView.init 中误重置正在活跃的 scrollHUD）。
    @State var hasMountedScrollSession: Bool
    let sessionStore: ChatSessionStore
    let sessionKey: String
    let restoredFromSessionStore: Bool
    let linkMonitor: ConversationEventsClient?
    let initialLaunchAction: HomeScreenQuickAction.ChatLaunchAction?
    let onConsumeLaunchAction: (() -> Void)?
    let onRequestBack: (() -> Void)?
    let onStartNewConversationInCurrentWorkspace: ((ProjectItem?) -> Void)?
    @State var initialLoadCompletedTick: Int = 0
    /// One-way latch for this visit. Loading, cache hydration and live data can
    /// each mount the message list for the first time.
    @State var hasRevealedEntry = false
    @State var keepEntryLoader = false
    /// Delayed dim state for cached messages during slow live sync (>280ms); avoids fast-sync 0.62 opacity flashes.
    @State var showDelayedCachedDim: Bool = false
    @State var hasAutoFocused = false
    @State var initialKeyboardLatch: Bool
    @State var hasConsumedLaunchAction = false
    @State var shouldFocusInputAfterCaptureDismiss = false
    @State var shouldFocusInputAfterTextSelectionDismiss = false
    @State var isViewAppeared = false
    @State var isPoppingBack = false
    @State var autoFocusTask: Task<Void, Never>? = nil
    @State var pendingLaunchActionTask: Task<Void, Never>? = nil
    @State var shownModelTipThisVisit = false
    @State var showModelLongPressTip = false
    @State var modelDiscoveryTooltipAnchor: CGRect = .zero
    @State var modelLongPressTipTask: Task<Void, Never>? = nil
    @State var showFavoriteModelsTip = false
    @State var favoriteModelsTipTask: Task<Void, Never>? = nil
    @State var showToolsPermissionTip = false
    @State var toolsPermissionTipTask: Task<Void, Never>? = nil
    @State var copyToastMessage: String? = nil
    @State var copyToastTask: Task<Void, Never>? = nil
    
    var hasPendingInitialLaunchAction: Bool {
        initialLaunchAction != nil && !hasConsumedLaunchAction
    }
    
    public init(
        conversation: ConversationItem,
        isNewConversation: Bool = false,
        sessionStore: ChatSessionStore? = nil,
        linkMonitor: ConversationEventsClient? = nil,
        initialLaunchAction: HomeScreenQuickAction.ChatLaunchAction? = nil,
        onConsumeLaunchAction: (() -> Void)? = nil,
        onRequestBack: (() -> Void)? = nil,
        onStartNewConversationInCurrentWorkspace: ((ProjectItem?) -> Void)? = nil
    ) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = conversation
        self.initialStatus = conversation.status
        self.sessionStore = resolvedStore
        self.sessionKey = conversation.id
        self.linkMonitor = linkMonitor
        self.initialLaunchAction = initialLaunchAction
        self.onConsumeLaunchAction = onConsumeLaunchAction
        self.onRequestBack = onRequestBack
        self.onStartNewConversationInCurrentWorkspace = onStartNewConversationInCurrentWorkspace

        if let retained = resolvedStore.peek(sessionKey: conversation.id) {
            // 纯只读 peek：严禁在 ChatView.init 中修改 retained.scrollHUD，
            // 同时为新挂载的 ChatView 分配隔离的 ChatScrollHUDState，避免容器切换（如 iPhone Duo 折叠/展开/旋转）
            // 时旧视图的 onDisappear / row.onDisappear / dismantleUIView 破坏新视图的滚动状态。
            self.restoredFromSessionStore = true
            self.shouldAutoFocus = false
            _entryIsUnread = State(initialValue: false)
            let restoredBookmark: ChatScrollBookmark? = {
                guard retained.scrollHUD.mode == .userBrowsing else { return nil }
                if let live = retained.scrollHUD.peekLiveBookmark(
                    for: retained.viewModel.messages
                ) {
                    return live
                }
                if !conversation.isDraft && !conversation.id.isEmpty,
                   let stored = ChatScrollBookmarkStore.shared.bookmark(for: conversation.id) {
                    return stored
                }
                if let pending = retained.scrollHUD.pendingAnchor {
                    return pending.bookmark
                }
                if !retained.scrollHUD.isNearBottom,
                   let anchorId = retained.scrollHUD.lastAppliedEntryAnchorId {
                    return ChatScrollBookmark(anchorMessageId: anchorId, offsetFromTop: 8)
                }
                return nil
            }()
            _entryBookmark = State(initialValue: restoredBookmark)
            _focusMessageId = State(initialValue: restoredBookmark?.anchorMessageId)
            _hasExpandedInitialMessageWindow = State(initialValue: retained.viewModel.messages.isEmpty)
            _initialKeyboardLatch = State(initialValue: false)
            let freshHUD = ChatScrollHUDState()
            freshHUD.prepareForFreshVisit(
                bookmark: restoredBookmark,
                preferUnreadReplyStart: false,
                hasInitialMessages: !retained.viewModel.messages.isEmpty
            )
            _hasMountedScrollSession = State(initialValue: true)
            _viewModel = State(initialValue: retained.viewModel)
            _scrollHUD = State(initialValue: freshHUD)
            _hasInitiallyAligned = State(initialValue: false)
            return
        }

        let resolvedBookmark: ChatScrollBookmark? = (!conversation.isDraft && !conversation.id.isEmpty)
            ? ChatScrollBookmarkStore.shared.bookmark(for: conversation.id)
            : nil
        let resolvedIsUnread: Bool = !conversation.isDraft
            && !isNewConversation
            && conversation.status != .running
            && conversation.isUnread
        _entryBookmark = State(initialValue: resolvedBookmark)
        _entryIsUnread = State(initialValue: resolvedIsUnread)
        self.restoredFromSessionStore = false
        let initialHUD = ChatScrollHUDState()
        _hasMountedScrollSession = State(initialValue: true)
        if conversation.isDraft {
            initialHUD.prepareForFreshVisit(bookmark: resolvedBookmark, preferUnreadReplyStart: resolvedIsUnread)
            _scrollHUD = State(initialValue: initialHUD)
            self.shouldAutoFocus = true
            _focusMessageId = State(initialValue: resolvedBookmark?.anchorMessageId)
            _initialKeyboardLatch = State(initialValue: initialLaunchAction == nil && !(AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive))
            if let draftSession = CacheManager.shared.getLocalDraftSession(id: conversation.id) {
                // 内存图片已由 getLocalDraftSession 同步附带；磁盘草稿图片延后由 restoreDraftsIfNeeded 异步加载，避免推入动画首帧主线程磁盘 I/O
                _hasExpandedInitialMessageWindow = State(initialValue: true)
                _viewModel = State(initialValue: ChatViewModel(draftSession: draftSession))
            } else if let project = conversation.draftProject {
                let session = LocalDraftSession(
                    id: conversation.id,
                    project: project,
                    draftText: CacheManager.shared.getDraft(for: conversation.id)
                )
                _hasExpandedInitialMessageWindow = State(initialValue: true)
                _viewModel = State(initialValue: ChatViewModel(draftSession: session))
            } else {
                let isNewOrEmpty = isNewConversation || (conversation.stepCount == 0 && !conversation.isCloud)
                let vm = ChatViewModel(
                    cascadeId: conversation.id,
                    initialTitle: conversation.title,
                    workspaceName: conversation.workspaceName,
                    isScheduledTask: conversation.isScheduledTask,
                    isNewConversation: isNewOrEmpty,
                    isUnread: conversation.isUnread,
                    conversationStatus: conversation.status,
                    expectedStepCount: conversation.stepCount
                )
                _hasExpandedInitialMessageWindow = State(initialValue: isNewOrEmpty)
                _viewModel = State(initialValue: vm)
                if resolvedBookmark == nil && !resolvedIsUnread && !vm.messages.isEmpty {
                    initialHUD.entryPhase = .settlingBottom
                }
            }
        } else {
            let isNewOrEmpty = isNewConversation || (conversation.stepCount == 0 && !conversation.isCloud)
            self.shouldAutoFocus = isNewOrEmpty
            _initialKeyboardLatch = State(initialValue: isNewOrEmpty && initialLaunchAction == nil && !(AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive))
            let seededBranchOrigin: SideQuestionOrigin? = {
                guard let parentId = conversation.branchParentId, !parentId.isEmpty else { return nil }
                return SideQuestionOrigin(
                    parentCascadeId: parentId,
                    parentTitle: conversation.branchParentTitle,
                    forkStepIndex: conversation.forkStepIndex ?? (conversation.isSideQuestion ? 0 : -1),
                    forkTurnNumber: nil,
                    isSideQuestion: conversation.isSideQuestion
                )
            }()
            let vm = ChatViewModel(
                cascadeId: conversation.id,
                initialTitle: conversation.title,
                workspaceName: conversation.workspaceName,
                isScheduledTask: conversation.isScheduledTask,
                isNewConversation: isNewOrEmpty,
                isUnread: conversation.isUnread,
                conversationStatus: conversation.status,
                expectedStepCount: conversation.stepCount,
                initialBranchOrigin: seededBranchOrigin
            )
            let staleOnEntry = vm.isEntryCacheKnownStale && !vm.messages.isEmpty
            let initialUnreadId: String? = (!staleOnEntry && resolvedIsUnread && !vm.messages.isEmpty)
                ? vm.latestAgentMessageId
                : nil
            initialHUD.prepareForFreshVisit(
                bookmark: resolvedBookmark,
                preferUnreadReplyStart: resolvedIsUnread,
                hasInitialMessages: !staleOnEntry && !vm.messages.isEmpty,
                initialUnreadAgentId: initialUnreadId
            )
            _scrollHUD = State(initialValue: initialHUD)
            let initialFocusId: String? = staleOnEntry
                ? nil
                : (initialUnreadId ?? resolvedBookmark?.anchorMessageId)
            _focusMessageId = State(initialValue: initialFocusId)
            _hasExpandedInitialMessageWindow = State(initialValue: isNewOrEmpty)
            _viewModel = State(initialValue: vm)
        }
    }

    public init(draftSession: LocalDraftSession, sessionStore: ChatSessionStore? = nil, linkMonitor: ConversationEventsClient? = nil) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = nil
        self.initialStatus = nil
        _entryIsUnread = State(initialValue: false)
        self.sessionStore = resolvedStore
        self.sessionKey = draftSession.id
        self.linkMonitor = linkMonitor
        self.initialLaunchAction = nil
        self.onConsumeLaunchAction = nil
        self.onRequestBack = nil
        self.onStartNewConversationInCurrentWorkspace = nil
        if let retained = resolvedStore.peek(sessionKey: draftSession.id) {
            self.restoredFromSessionStore = true
            self.shouldAutoFocus = false
            let restoredBookmark: ChatScrollBookmark? = {
                guard retained.scrollHUD.mode == .userBrowsing else { return nil }
                return retained.scrollHUD.peekLiveBookmark(
                    for: retained.viewModel.messages
                )
            }()
            _entryBookmark = State(initialValue: restoredBookmark)
            _focusMessageId = State(initialValue: restoredBookmark?.anchorMessageId)
            _hasExpandedInitialMessageWindow = State(initialValue: retained.viewModel.messages.isEmpty)
            _initialKeyboardLatch = State(initialValue: false)
            let freshHUD = ChatScrollHUDState()
            freshHUD.prepareForFreshVisit(
                bookmark: restoredBookmark,
                preferUnreadReplyStart: false,
                hasInitialMessages: !retained.viewModel.messages.isEmpty
            )
            _hasMountedScrollSession = State(initialValue: true)
            _viewModel = State(initialValue: retained.viewModel)
            _scrollHUD = State(initialValue: freshHUD)
            _hasInitiallyAligned = State(initialValue: false)
        } else {
            self.restoredFromSessionStore = false
            self.shouldAutoFocus = true
            _entryBookmark = State(initialValue: nil)
            _hasExpandedInitialMessageWindow = State(initialValue: true)
            _initialKeyboardLatch = State(initialValue: !(AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive))
            let initialHUD = ChatScrollHUDState()
            initialHUD.prepareForFreshVisit(bookmark: nil, preferUnreadReplyStart: false)
            _hasMountedScrollSession = State(initialValue: true)
            _scrollHUD = State(initialValue: initialHUD)
            _viewModel = State(initialValue: ChatViewModel(
                draftSession: draftSession
            ))
        }
    }
    
    public init(draftProject: ProjectItem, sessionStore: ChatSessionStore? = nil, linkMonitor: ConversationEventsClient? = nil) {
        let resolvedStore = sessionStore ?? ChatSessionStore.shared
        self.initialConversation = nil
        self.initialStatus = nil
        _entryBookmark = State(initialValue: nil)
        _entryIsUnread = State(initialValue: false)
        _hasExpandedInitialMessageWindow = State(initialValue: true)
        self.sessionStore = resolvedStore
        self.sessionKey = ""
        self.restoredFromSessionStore = false
        self.linkMonitor = linkMonitor
        self.initialLaunchAction = nil
        self.onConsumeLaunchAction = nil
        self.onRequestBack = nil
        self.onStartNewConversationInCurrentWorkspace = nil
        self.shouldAutoFocus = true
        _initialKeyboardLatch = State(initialValue: !(AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive))
        let initialHUD = ChatScrollHUDState()
        initialHUD.prepareForFreshVisit(bookmark: nil, preferUnreadReplyStart: false)
        _hasMountedScrollSession = State(initialValue: true)
        _scrollHUD = State(initialValue: initialHUD)
        _viewModel = State(initialValue: ChatViewModel(
            draftProject: draftProject
        ))
    }
    
    public var body: some View {
        rootChatLayout
            .modifier(makeCoreLifecycleModifier())
            .modifier(makeBubblePresentationModifier())
            .modifier(makeDiscoveryTooltipModifier())
            .modifier(makePrimarySheetsModifier())
            .modifier(makeSecondarySheetsModifier())
            .modifier(makeCaptureAndConfirmAlertsModifier())
    }

    var chatBottomPadding: CGFloat {
        ChatBottomBarLayout.bottomPadding(
            outerBottomSafeArea: outerBottomSafeArea,
            isDockedKeyboardVisible: isDockedKeyboardVisible
        )
    }

    var isSwarmBannerHidden: Bool {
        _ = swarmBannerVisibilityVersion
        guard let brief = viewModel.swarmBrief, brief.active else { return false }
        return SwarmBannerVisibilityStore.shared.peekHidden(cascadeId: viewModel.cascadeId, brief: brief)
    }

    var isShowingSwarmBanner: Bool {
        guard let brief = viewModel.swarmBrief, brief.active else { return false }
        return !isSwarmBannerHidden
    }

    var showsCollapsedFloatingActivityPill: Bool {
        let hasHiddenLiveSwarm = isSwarmBannerHidden && (viewModel.swarmBrief?.isLive == true)
        return AppSettings.shared.taskAssistMode == .floatingPill
            && !(showVoiceTroubleshootBubble && !voiceCall.isInCall)
            && (!viewModel.runningTasks.isEmpty || viewModel.subagents.contains(where: \.isRunning) || hasHiddenLiveSwarm)
    }

    var shouldHideInputBarForInteraction: Bool {
        viewModel.pendingInteraction != nil && isEditingInteractionWriteIn
    }

    var interactionEditingBottomPadding: CGFloat {
        guard shouldHideInputBarForInteraction else { return 0 }
        return isDockedKeyboardVisible ? 4 : max(outerBottomSafeArea, 6)
    }

    var floatingActivityHubTopInset: CGFloat {
        guard isShowingSwarmBanner, let brief = viewModel.swarmBrief else { return 0 }
        if swarmBannerHeight > 1 {
            return swarmBannerHeight
        }
        return (brief.phase.isEmpty || brief.isIdle) ? 61 : 80
    }

    @ViewBuilder
    var rootChatLayout: some View {
        ZStack(alignment: .top) {
            Color.clear
                .allowsHitTesting(false)
                .ignoresSafeArea(.keyboard)
                .onGeometryChange(for: ChatOuterSafeAreaGeometry.self) { proxy in
                    ChatOuterSafeAreaGeometry(
                        width: proxy.size.width.rounded(),
                        height: proxy.size.height.rounded(),
                        proxyBottomSafeArea: proxy.safeAreaInsets.bottom.rounded()
                    )
                } action: { geo in
                    guard !isPoppingBack else { return }
                    let resolved = ChatBottomBarLayout.resolvedOuterBottomSafeArea(
                        proxyBottomSafeArea: geo.proxyBottomSafeArea,
                        windowBottomSafeArea: ChatBottomBarLayout.initialWindowBottomSafeArea()
                    )
                    if abs(outerBottomSafeArea - resolved) > 0.5 {
                        DispatchQueue.main.async {
                            guard !isPoppingBack else { return }
                            let liveResolved = ChatBottomBarLayout.resolvedOuterBottomSafeArea(
                                proxyBottomSafeArea: geo.proxyBottomSafeArea,
                                windowBottomSafeArea: ChatBottomBarLayout.initialWindowBottomSafeArea()
                            )
                            if abs(outerBottomSafeArea - liveResolved) > 0.5 {
                                outerBottomSafeArea = liveResolved
                            }
                        }
                    }
                }

            VStack(spacing: 0) {
                Color.clear
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .overlay(alignment: .bottom) {
                        ZStack(alignment: .bottom) {
                            VStack(spacing: 0) {
                                if let share = viewModel.activeGuestShare {
                                    GuestShareControlBar(
                                        share: share,
                                        livePermissionMode: viewModel.effectiveConversationPermissionMode,
                                        effectiveGlobalPermissionMode: viewModel.permissionState.effectiveGlobalMode,
                                        isPermissionOverridden: viewModel.isConversationPermissionOverridden,
                                        showSandboxLabels: viewModel.permissionState.showSandboxLabels,
                                        isTurnRunning: viewModel.isRunning,
                                        isBusy: viewModel.isGuestShareBusy,
                                        onSelectCollaborate: {
                                            Task { await viewModel.switchGuestShareMode("collaborate") }
                                        },
                                        onSelectReadOnly: {
                                            Task { await viewModel.switchGuestShareMode("readonly") }
                                        },
                                        onSelectPermissionMode: { mode in
                                            markChatToolsPermissionTipSeen()
                                            Task { await viewModel.updateConversationPermissionMode(mode) }
                                        },
                                        onCopyLink: {
                                            viewModel.copyActiveGuestShareURL()
                                        },
                                        onRenew: {
                                            Task { await viewModel.renewGuestShare() }
                                        },
                                        onRevoke: {
                                            Task { await viewModel.revokeGuestShare() }
                                        }
                                    )
                                    .padding(.horizontal, CGFloat(outerRailLayout.floatingInputHorizontalPadding))
                                    .padding(.top, 4)
                                    .padding(.bottom, 4)
                                    .zIndex(3)
                                }
                                if isShowingSwarmBanner, let brief = viewModel.swarmBrief {
                                    SwarmBannerView(
                                        brief: brief,
                                        onTap: {
                                            showSwarmSheet = true
                                        },
                                        onDismiss: {
                                            toggleSwarmBannerVisibility(brief: brief, showToastOnHide: true)
                                        }
                                    )
                                    .padding(.horizontal, CGFloat(outerRailLayout.bannerHorizontalPadding))
                                    .padding(.vertical, 6)
                                    .transition(.move(edge: .top).combined(with: .opacity))
                                    .onGeometryChange(for: CGFloat.self) { proxy in
                                        proxy.size.height.rounded()
                                    } action: { newHeight in
                                        guard !isPoppingBack else { return }
                                        if newHeight > 0, abs(swarmBannerHeight - newHeight) > 0.5 {
                                            DispatchQueue.main.async {
                                                guard !isPoppingBack else { return }
                                                if abs(swarmBannerHeight - newHeight) > 0.5 {
                                                    swarmBannerHeight = newHeight
                                                }
                                            }
                                        }
                                    }
                                    .zIndex(2)
                                }
                                contentArea
                                    .environment(\.stepPlanCascadeId, viewModel.cascadeId)
                                    .clipped()
                                errorBanner
                                floatingCards
                                    .readableChatWidth(horizontalSizeClass == .regular)
                                    .padding(.bottom, interactionEditingBottomPadding)
                                    .layoutPriority((showVoiceTroubleshootBubble && !voiceCall.isInCall) || shouldHideInputBarForInteraction ? 1 : 0)
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)

                            floatingSlashCommandPopup
                                .readableChatWidth(horizontalSizeClass == .regular)

                            floatingMentionPopup
                                .readableChatWidth(horizontalSizeClass == .regular)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                    }
                    .overlay(alignment: .topTrailing) {
                        if AppSettings.shared.useFloatingOverviewHub {
                            ChatHideWhenComposerExpanded(expandedComposerState: expandedComposerState) {
                                floatingActivityHub
                                    .padding(.top, floatingActivityHubTopInset)
                            }
                            .zIndex(isOverviewHubExpanded ? 60 : 45)
                        }
                    }
                    .clipped()
                    .onChange(of: isShowingSwarmBanner) { _, isVisible in
                        if !isVisible && swarmBannerHeight != 0 {
                            swarmBannerHeight = 0
                        }
                    }
                    .onChange(of: viewModel.swarmBrief) { _, newBrief in
                        if SwarmBannerVisibilityStore.shared.clearIfAutoWoken(
                            cascadeId: viewModel.cascadeId,
                            brief: newBrief
                        ) {
                            swarmBannerVisibilityVersion &+= 1
                        }
                    }
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.height.rounded()
                    } action: { newHeight in
                        guard !isPoppingBack else { return }
                        if newHeight > 0, abs(chatAreaHeight - newHeight) > 1 {
                            DispatchQueue.main.async {
                                guard !isPoppingBack else { return }
                                if abs(chatAreaHeight - newHeight) > 1 {
                                    chatAreaHeight = newHeight
                                }
                            }
                        }
                    }
                if viewModel.isSubagentSession || initialConversation?.isSubagent == true {
                    SubagentReadOnlyBar(
                        role: viewModel.subagentRole,
                        modelName: viewModel.effectiveSubagentModel,
                        isRunning: viewModel.isRunning,
                        canStop: GatewayCompatStore.shared.isAvailable(GatewayFeature.subagents),
                        bottomPadding: chatBottomPadding,
                        onStop: {
                            let me = SubagentItem(conversationId: viewModel.cascadeId, status: "running")
                            Task { await viewModel.stopSubagent(me) }
                        }
                    )
                } else if !shouldHideInputBarForInteraction {
                    inputBar
                        .layoutPriority(1)
                        .zIndex(20)
                }
            }
            .clipped()
            .ignoresSafeArea(.container, edges: .bottom)
            .coordinateSpace(name: "chatRoot")
            .onGeometryChange(for: CGSize.self) { proxy in
                CGSize(width: proxy.size.width.rounded(), height: proxy.size.height.rounded())
            } action: { newSize in
                guard !isPoppingBack else { return }
                DispatchQueue.main.async {
                    guard !isPoppingBack else { return }
                    if modelPickerState.containerSize != newSize {
                        modelPickerState.containerSize = newSize
                    }
                    if permissionPickerState.containerSize != newSize {
                        permissionPickerState.containerSize = newSize
                    }
                    if workflowPickerState.containerSize != newSize {
                        workflowPickerState.containerSize = newSize
                    }
                    if commitPickerState.containerSize != newSize {
                        commitPickerState.containerSize = newSize
                    }
                    if newSize.width > 0, abs(toolbarContainerWidth - newSize.width) >= 1 {
                        toolbarContainerWidth = newSize.width
                    }
                }
            }
            .overlay {
                CoordinateSpaceAnchorView { view in
                    modelPickerState.rootCoordinateView = view
                    permissionPickerState.rootCoordinateView = view
                    workflowPickerState.rootCoordinateView = view
                    commitPickerState.rootCoordinateView = view
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .allowsHitTesting(false)

                ModelSlidePickerOverlay(state: modelPickerState, isRunning: viewModel.isRunning) { modelId in
                    withAnimation(.easeInOut(duration: 0.15)) {
                        viewModel.selectModel(modelId)
                    }
                }
                PermissionSlidePickerOverlay(state: permissionPickerState, isRunning: viewModel.isRunning) { chosen in
                    markChatToolsPermissionTipSeen()
                    Task {
                        await viewModel.updateConversationPermissionMode(chosen, triggerHaptic: false)
                    }
                }
                WorkflowSlidePickerOverlay(
                    state: workflowPickerState,
                    onSelectTemplate: { templatePrompt in
                        viewModel.applyWorkflowTemplate(templatePrompt)
                        isInputFocused = true
                    },
                    onOpenSetup: {
                        isInputFocused = false
                        workflowSheetStartInEditMode = true
                        showWorkflowTemplateSheet = true
                    }
                )
                CommitSlidePickerOverlay(
                    state: commitPickerState,
                    onSelect: { action in
                        viewModel.inputText = action
                        isInputFocused = true
                    }
                )
                modelChipDiscoveryTooltipOverlay
                if let createPrompt = viewModel.guestShareCreatePrompt {
                    GuestShareCreateModal(
                        prompt: createPrompt,
                        isSubmitting: viewModel.isGuestShareBusy,
                        onCancel: {
                            viewModel.guestShareCreatePrompt = nil
                        },
                        onConfirm: { ttl in
                            Task { await viewModel.createGuestShare(ttlSeconds: ttl) }
                        }
                    )
                    .zIndex(500)
                }
                if let riskPrompt = viewModel.guestShareRiskPrompt {
                    GuestShareRiskConfirmModal(
                        prompt: riskPrompt,
                        onCancelOrStrict: {
                            Task { await viewModel.cancelOrFallbackGuestShareElevatedRisk() }
                        },
                        onConfirmElevated: {
                            Task { await viewModel.confirmGuestShareElevatedRisk() }
                        }
                    )
                    .zIndex(510)
                }
            }
            .overlay(alignment: .topTrailing) {
                if showToolsPermissionTip {
                    let tipMaxW = modelPickerState.containerSize.width > 0
                        ? min(280, max(180, modelPickerState.containerSize.width - 28))
                        : 280
                    DiscoveryTooltipBubbleView(
                        icon: "hand.tap.fill",
                        text: String(localized: "长按可快切 Agent 权限"),
                        arrowEdge: .top,
                        arrowHorizontalAlignment: .trailing,
                        arrowHorizontalInset: 14,
                        maxWidth: tipMaxW,
                        onDismiss: dismissToolsPermissionTip
                    )
                    .padding(.top, 4)
                    .padding(.trailing, 14)
                    .transition(.asymmetric(
                        insertion: .scale(scale: 0.88, anchor: .topTrailing).combined(with: .opacity),
                        removal: .opacity
                    ))
                    .zIndex(450)
                }
            }

            expandedComposerOverlayHost
                .zIndex(420)

            SendSlidePickerOverlay(
                state: sendPickerState,
                onSelect: handleSendSlideAction
            )

            if showAttachmentSheet && AppSettings.shared.useGlassAttachmentPopover {
                let attachmentPopoverBottomOffset: CGFloat = {
                    if expandedComposerState.isExpanded {
                        return max(chatBottomPadding + 56, 72)
                    }
                    if AppSettings.shared.useFloatingComposer {
                        return max(chatBottomPadding + 58, 66)
                    }
                    let safeInset = isDockedKeyboardVisible ? 0 : outerBottomSafeArea
                    return max((chatBottomPadding + 96) - safeInset + 4, 84)
                }()
                ChatAttachmentGlassPopover(
                    isPresented: $showAttachmentSheet,
                    bottomOffset: attachmentPopoverBottomOffset,
                    remainingImageSlots: max(0, ChatViewModel.maxDraftImages - viewModel.selectedImageData.count),
                    remainingFileSlots: max(0, AttachmentRules.maxFilesPerMessage - viewModel.selectedFiles.count),
                    onPhotosPicked: { images in handlePickedImages(images) },
                    onVideosPicked: { urls in handlePickedVideoURLs(urls) },
                    onOpenAudioRecorder: {
                        isInputFocused = false
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) { handleAudioRecordAction() }
                    },
                    onOpenCamera: {
                        isInputFocused = false
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.16) { handleCameraAction() }
                    },
                    onOpenDocumentScanner: {
                        isInputFocused = false
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.16) { handleDocumentScannerAction() }
                    },
                    onOpenContextMention: {
                        viewModel.openMentionPicker(manual: true)
                    },
                    onFilesPicked: { urls in viewModel.addFiles(from: urls) },
                    canScheduleSend: ScheduledPromptAccessPolicy.canCreateScheduledPrompt(
                        isSubagentSession: viewModel.isSubagentSession
                    ),
                    scheduledCount: viewModel.scheduledMessages.count,
                    onOpenScheduleSend: {
                        handleOpenSchedulePrompt(editing: nil)
                    }
                )
                .transition(
                    .asymmetric(
                        insertion: .scale(scale: 0.86, anchor: .bottomLeading).combined(with: .opacity),
                        removal: .scale(scale: 0.90, anchor: .bottomLeading).combined(with: .opacity)
                    )
                )
                .zIndex(480)
            }

            if let toastText = copyToastMessage {
                HStack(spacing: 6) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(.green)
                    Text(toastText)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .background(.ultraThinMaterial, in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                )
                .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
                .padding(.top, 10)
                .allowsHitTesting(false)
                .transition(.move(edge: .top).combined(with: .opacity))
                .zIndex(600)
            }
        }
        .modifier(
            ChatRootPickersAndKeyboardModifier(
                copyToastMessage: copyToastMessage,
                modelPickerState: modelPickerState,
                permissionPickerState: permissionPickerState,
                workflowPickerState: workflowPickerState,
                commitPickerState: commitPickerState,
                sendPickerState: sendPickerState,
                onKeyboardWillChangeFrame: { notif in
                    guard !isPoppingBack, isViewAppeared else { return }
                    let docked = ChatBottomBarLayout.isKeyboardDocked(from: notif)
                    if isDockedKeyboardVisible != docked {
                        DispatchQueue.main.async {
                            guard !isPoppingBack, isViewAppeared else { return }
                            if isDockedKeyboardVisible != docked {
                                isDockedKeyboardVisible = docked
                            }
                        }
                    }
                },
                onKeyboardWillHide: {
                    guard !isPoppingBack, isViewAppeared else { return }
                    if isDockedKeyboardVisible {
                        DispatchQueue.main.async {
                            guard !isPoppingBack, isViewAppeared else { return }
                            if isDockedKeyboardVisible {
                                isDockedKeyboardVisible = false
                            }
                        }
                    }
                },
                onSendPickerPresented: {
                    if showAttachmentSheet { showAttachmentSheet = false }
                }
            )
        )
        .navigationTitle(viewModel.currentTitle)
        .navigationBarTitleDisplayMode(.inline)
        .modifier(CenterToolbarTitleIfAvailable())
        .navigationBarBackButtonHidden(true)
        .toolbar {
            chatToolbarContent
        }
    }

    @ToolbarContentBuilder
    var chatToolbarContent: some ToolbarContent {
        // In the iPad split view the detail column has no back navigation.
        if !isSplitDetail {
            ToolbarItem(placement: .topBarLeading) {
                Button(action: { handleBackButtonTap(trigger: "button") }) {
                    Image(systemName: "chevron.left").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 16, weight: .semibold))
                }
            }
        }

        ToolbarItem(placement: .principal) {
            ChatToolbarPrincipalView(
                viewModel: viewModel,
                scrollHUD: scrollHUD,
                containerWidth: toolbarContainerWidth,
                isOverviewHubExpanded: isOverviewHubExpanded,
                isSwarmBannerHidden: isSwarmBannerHidden,
                onOpenNavigator: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showNavigatorSheet = true
                },
                onOpenContextAudit: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showContextAuditSheet = true
                }
            )
        }

        ToolbarItem(placement: .topBarTrailing) {
            let curSessionMode = viewModel.effectiveConversationPermissionMode
            let normalizedSessionMode = curSessionMode == "default" ? "strict" : curSessionMode
            let hasSessionOverride = viewModel.isConversationPermissionOverridden
            let isTurboPermission = normalizedSessionMode == "turbo"
            let runningPermSuffix = viewModel.isRunning ? String(localized: " · 下轮生效") : ""
            let globalCompact = PermissionStateResponse.compactChipLabel(forMode: viewModel.permissionState.effectiveGlobalMode)
            let showSandbox = viewModel.permissionState.showSandboxLabels
            Menu {
                if let brief = viewModel.swarmBrief, brief.active {
                    let swarmSubmenuTitle: String = {
                        if brief.attentionCount > 0 {
                            return "\(String(localized: "蜂群协作")) · !\(brief.attentionCount)"
                        }
                        if brief.workingCount > 0 {
                            return "\(String(localized: "蜂群协作")) · \(brief.workingCount)/\(brief.totalMembers)"
                        }
                        return "\(String(localized: "蜂群协作")) · \(String(localized: "已静默"))"
                    }()
                    Menu {
                        Button {
                            markChatToolsPermissionTipSeen()
                            showSwarmSheet = true
                        } label: {
                            Label("打开蜂群看板", systemImage: "hexagon.fill")
                        }
                        Button {
                            markChatToolsPermissionTipSeen()
                            toggleSwarmBannerVisibility(brief: brief, showToastOnHide: false)
                        } label: {
                            Label(
                                isShowingSwarmBanner ? String(localized: "隐藏顶部蜂群横幅") : String(localized: "显示顶部蜂群横幅"),
                                systemImage: isShowingSwarmBanner ? "eye.slash" : "eye"
                            )
                        }
                    } label: {
                        Label(swarmSubmenuTitle, systemImage: "hexagon.fill")
                    }
                    Divider()
                }
                Section(String(localized: "当前对话审核模式 (\(viewModel.conversationPermissionCompactLabel))\(runningPermSuffix)")) {
                    Button {
                        markChatToolsPermissionTipSeen()
                        Task { await viewModel.updateConversationPermissionMode("inherit") }
                    } label: {
                        Label(
                            String(localized: "跟随全局默认 (\(globalCompact))"),
                            systemImage: !hasSessionOverride ? "checkmark" : "arrow.triangle.branch"
                        )
                    }
                    Button {
                        markChatToolsPermissionTipSeen()
                        Task { await viewModel.updateConversationPermissionMode("strict") }
                    } label: {
                        Label(
                            PermissionStateResponse.localizedLabel(forMode: "strict", showSandbox: showSandbox),
                            systemImage: (hasSessionOverride && normalizedSessionMode == "strict") ? "checkmark" : "lock.shield"
                        )
                    }
                    Button {
                        markChatToolsPermissionTipSeen()
                        Task { await viewModel.updateConversationPermissionMode("auto") }
                    } label: {
                        Label(
                            PermissionStateResponse.localizedLabel(forMode: "auto", showSandbox: showSandbox),
                            systemImage: (hasSessionOverride && normalizedSessionMode == "auto") ? "checkmark" : "sparkles"
                        )
                    }
                    Button {
                        markChatToolsPermissionTipSeen()
                        if viewModel.activeGuestShare?.isActive == true {
                            Task { await viewModel.updateConversationPermissionMode("turbo") }
                        } else if hasSessionOverride && normalizedSessionMode == "turbo" {
                            Task { await viewModel.updateConversationPermissionMode("turbo") }
                        } else {
                            showAutoPermissionConfirm = true
                        }
                    } label: {
                        Label(
                            PermissionStateResponse.localizedLabel(forMode: "turbo", showSandbox: showSandbox),
                            systemImage: (hasSessionOverride && normalizedSessionMode == "turbo") ? "checkmark" : "bolt.shield"
                        )
                    }
                }
                Divider()
                if let onStartNew = onStartNewConversationInCurrentWorkspace,
                   !viewModel.isSubagentSession,
                   !(viewModel.isDraftConversation && viewModel.messages.isEmpty) {
                    Button {
                        markChatToolsPermissionTipSeen()
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if !isSplitDetail && onRequestBack == nil {
                            dismiss()
                        }
                        onStartNew(viewModel.activeWorkspaceProject)
                    } label: {
                        Label("在此工作区新开会话", systemImage: "plus.bubble")
                    }
                }
                if viewModel.isSideQuestionSession {
                    let promoteDisabled = viewModel.isRunning || viewModel.isAwaitingResponse || viewModel.isPromotingSideQuestion
                    Button {
                        markChatToolsPermissionTipSeen()
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        showPromoteSideQuestionDialog = true
                    } label: {
                        Label(
                            viewModel.isPromotingSideQuestion ? String(localized: "转换中…") : String(localized: "转为独立对话"),
                            systemImage: "arrow.up.forward.square"
                        )
                    }
                    .disabled(promoteDisabled)
                }
                Button {
                    markChatToolsPermissionTipSeen()
                    btwSheetPresentation = BtwSheetPresentation()
                } label: {
                    Label("旁路提问", systemImage: "questionmark.bubble")
                }
                if !viewModel.isDraftConversation && !viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Button {
                        markChatToolsPermissionTipSeen()
                        copyCurrentCascadeId()
                    } label: {
                        Label("复制会话 ID", systemImage: "doc.on.doc")
                    }
                }
                Button {
                    markChatToolsPermissionTipSeen()
                    showMcpSkillsSheet = true
                } label: {
                    Label("打开插件与任务中心", systemImage: "puzzlepiece.extension")
                }
            } label: {
                if AppSettings.shared.useFloatingOverviewHub {
                    let activeTasksCount = viewModel.runningTasks.count
                    let activeSubagentsCount = viewModel.subagents.filter(\.isRunning).count
                    let totalActiveCount = activeTasksCount + activeSubagentsCount
                    let swarmLiveCount = viewModel.swarmBrief?.workingCount ?? 0
                    let swarmTotal = viewModel.swarmBrief?.totalMembers ?? 0
                    let swarmAttn = viewModel.swarmBrief?.attentionCount ?? 0
                    let hasLiveSwarm = viewModel.swarmBrief?.isLive == true
                    let hasLiveHubActivity = totalActiveCount > 0 || hasLiveSwarm
                    let showCompactTopBarBadge = AppSettings.shared.taskAssistMode == .topBar
                        && !isOverviewHubExpanded
                        && totalActiveCount > 0
                    let showCompactSwarmBadge = AppSettings.shared.taskAssistMode == .topBar
                        && !isOverviewHubExpanded
                        && hasLiveSwarm
                        && isSwarmBannerHidden
                    ChatTopBarOverviewLabelView(
                        isExpanded: isOverviewHubExpanded,
                        isTurboPermission: isTurboPermission,
                        hasLiveHubActivity: hasLiveHubActivity,
                        showCompactLiveBadge: showCompactTopBarBadge,
                        activeTasksCount: activeTasksCount,
                        totalActiveCount: totalActiveCount,
                        showCompactSwarmBadge: showCompactSwarmBadge,
                        swarmWorkingCount: swarmLiveCount,
                        swarmTotalCount: swarmTotal,
                        swarmAttentionCount: swarmAttn
                    )
                } else {
                    let iconName: String = {
                        if viewModel.hasAnyBackgroundTasks { return "terminal" }
                        return isTurboPermission ? "bolt.shield.fill" : "wrench.and.screwdriver"
                    }()
                    Image(systemName: iconName)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundColor(isTurboPermission ? .orange : .indigo)
                }
            } primaryAction: {
                dismissToolsPermissionTip()
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if AppSettings.shared.useFloatingOverviewHub {
                    if isInputFocused {
                        isInputFocused = false
                        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                    }
                    withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                        isOverviewHubExpanded.toggle()
                    }
                } else {
                    showMcpSkillsSheet = true
                }
            }
            .accessibilityLabel({
                if AppSettings.shared.useFloatingOverviewHub {
                    let taskCount = viewModel.runningTasks.count
                    let subCount = viewModel.subagents.filter(\.isRunning).count
                    if AppSettings.shared.taskAssistMode == .topBar && !isOverviewHubExpanded && (taskCount > 0 || subCount > 0) {
                        if taskCount > 0 && subCount > 0 {
                            return String(localized: "终端 \(taskCount) · 子智能体 \(subCount)，打开会话概览", locale: AppUILanguage.westernDigitLocale)
                        } else if taskCount > 0 {
                            return String(localized: "终端运行 \(taskCount)，打开会话概览", locale: AppUILanguage.westernDigitLocale)
                        } else {
                            return String(localized: "子智能体 \(subCount)，打开会话概览", locale: AppUILanguage.westernDigitLocale)
                        }
                    }
                    return String(localized: "打开会话概览")
                }
                return viewModel.hasAnyBackgroundTasks
                    ? String(localized: "打开后台任务与工具看板")
                    : String(localized: "打开已连接工具与技能看板")
            }())
            .accessibilityValue(viewModel.conversationPermissionLabel)
            .accessibilityHint(AppSettings.shared.useFloatingOverviewHub
                               ? String(localized: "轻点展开或收起会话概览浮窗，长按快捷切换审核模式")
                               : String(localized: "短按打开工具与任务看板，长按切换当前对话审核模式"))
        }
    }

    func toggleSwarmBannerVisibility(brief: SwarmBrief, showToastOnHide: Bool) {
        let shouldShow = !isShowingSwarmBanner
        withAnimation(.spring(response: 0.28, dampingFraction: 0.88)) {
            if shouldShow {
                SwarmBannerVisibilityStore.shared.show(cascadeId: viewModel.cascadeId)
            } else {
                SwarmBannerVisibilityStore.shared.hide(cascadeId: viewModel.cascadeId, brief: brief)
                swarmBannerHeight = 0
            }
            swarmBannerVisibilityVersion &+= 1
        }
        if !shouldShow && showToastOnHide {
            showTransientToast(String(localized: "已隐藏蜂群横幅 · 可在右上角重新打开"), durationNanoseconds: 2_200_000_000)
        }
    }

    func showTransientToast(_ message: String, durationNanoseconds: UInt64 = 1_600_000_000) {
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
            copyToastMessage = message
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: durationNanoseconds)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                    copyToastMessage = nil
                }
            }
        }
    }

    func copyCurrentCascadeId() {
        let cid = viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !viewModel.isDraftConversation, !cid.isEmpty else { return }
        UIPasteboard.general.string = cid
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        showTransientToast(String(localized: "已复制会话 ID"))
    }

    func ensureFreshVisitPrepared() {
        if !hasMountedScrollSession {
            hasMountedScrollSession = true
            scrollHUD.prepareForFreshVisit(
                bookmark: entryBookmark,
                preferUnreadReplyStart: entryIsUnread,
                hasInitialMessages: !viewModel.messages.isEmpty
            )
        }
        if entryBookmark == nil
            && !entryIsUnread
            && !viewModel.messages.isEmpty
            && !scrollHUD.hasUserManuallyScrolledThisVisit
            && scrollHUD.mode == .followingBottom
            && (scrollHUD.entryPhase == .waitingData || (scrollHUD.entryPhase == .settlingBottom && scrollHUD.entrySettleTask == nil)) {
            scrollHUD.beginBottomEntrySettle(maxDuration: 0.65)
        }
    }

    func runInitialChatTask() async {
        ensureFreshVisitPrepared()
        hasStartedInitialTask = true
        viewModel.lastResumeTime = Date()
        ChatViewModel.activeCascadeId = viewModel.cascadeId
        if restoredFromSessionStore && (!viewModel.messages.isEmpty || viewModel.isDraftConversation) {
            // Re-attached after a live container resize or quick re-entry:
            // keep live stream intact and let unified one-shot alignment commit once for the new ScrollView.
            if !viewModel.isDraftConversation && !viewModel.messages.isEmpty {
                initialLoadCompletedTick &+= 1
            } else {
                scrollHUD.finishEntryPhase()
            }
            viewModel.connectStream()
            Task { await viewModel.refreshPermissionSettings() }
            return
        }
        // 新建本地草稿页：让路给 350ms 导航横向推入动画，落定后再并发拉取模型/模板/权限/信任状态，避免推入中途主线程布局抖动。
        if viewModel.isDraftConversation {
            try? await Task.sleep(nanoseconds: 420_000_000)
            guard !Task.isCancelled else { return }
        }
        if let url = AppSettings.shared.serverURL {
            Task { @MainActor in
                await ModelCatalogStore.shared.refreshIfNeeded(settings: AppSettings.shared, baseURL: url)
                viewModel.revalidateActiveModelAgainstCatalog()
                if !viewModel.isDraftConversation && !viewModel.hasUserManuallySelectedModel && !viewModel.hasResolvedSessionModel,
                   let desktopModel = ModelCatalogStore.shared.catalog?.desktopActiveModel,
                   !desktopModel.isEmpty {
                    viewModel.syncModel(from: desktopModel)
                    if let dName = ModelCatalogStore.shared.catalog?.desktopActiveModelName,
                       !dName.isEmpty,
                       viewModel.activeModel.caseInsensitiveCompare(desktopModel) == .orderedSame {
                        viewModel.activeModelName = dName
                    }
                }
            }
            Task {
                await WorkflowTemplateStore.shared.refresh()
            }
        }
        Task {
            await viewModel.refreshPermissionSettings()
            await viewModel.refreshProjectTrust()
        }
        // Connect WS stream BEFORE/IN PARALLEL with HTTP loadMessages so real-time `progress`
        // frames drive the entry progress bar immediately and WS `init` paints as soon as ready.
        if !viewModel.isDraftConversation {
            viewModel.connectStream()
        }
        await viewModel.loadMessages()
        if !viewModel.isDraftConversation && !viewModel.messages.isEmpty {
            initialLoadCompletedTick &+= 1
        } else {
            scrollHUD.finishEntryPhase()
        }
        viewModel.connectStream()
    }

}
