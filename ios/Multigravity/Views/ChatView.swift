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
    @State var isInputFocused: Bool = false
    @State var expandedComposerState = ChatExpandedComposerState()
    @State var isEditingInteractionWriteIn: Bool = false
    @State var hasInitiallyAligned = false
    /// 进入子代理等子页面再返回时，保持原滚动位置，不重新对齐到底部。
    @State var preserveScrollOnReturn = false
    @State var scrollHUD: ChatScrollHUDState
    @State var stickyCollapseTracker = ChatStickyCollapseTracker()
    @State var currentViewportHeight: CGFloat = 0
    /// 锁定当前会话列表容器类型（VStack vs LazyVStack），避免流式跨过阈值瞬间整棵子树与 WKWebView 被销毁重建。
    @State var useLazyMessagesStack = false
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
    @State var showNavigatorSheet = false
    @State var isOverviewHubExpanded = false
    @State var showMcpSkillsSheet = false
    @State var mcpSkillsInitialTabOverride: McpSkillsSheet.Tab? = nil
    @State var showSwarmSheet = false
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
    @State var selectedSubagentDetail: SubagentItem? = nil
    @State var btwSheetPresentation: BtwSheetPresentation? = nil
    @State var pendingForkStepIndex: Int? = nil
    @State var showSharedBranchContext: Bool = false
    @State var showPromoteSideQuestionDialog: Bool = false

    private var canPromoteSideQuestionWithWorktree: Bool {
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
    @State var initialLoadCompletedTick: Int = 0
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
        onRequestBack: (() -> Void)? = nil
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
                    for: retained.viewModel.messages,
                    useLazyStack: retained.useLazyMessagesStack
                ) {
                    return live
                }
                if !conversation.isDraft && !conversation.id.isEmpty,
                   let stored = ChatScrollBookmarkStore.shared.bookmark(for: conversation.id) {
                    return stored
                }
                if let pending = retained.scrollHUD.pendingAnchor {
                    return ChatScrollBookmark(
                        anchorMessageId: pending.messageId,
                        offsetFromTop: pending.offsetFromTop
                    )
                }
                if !retained.scrollHUD.isNearBottom,
                   let anchorId = retained.scrollHUD.lastAppliedEntryAnchorId {
                    return ChatScrollBookmark(anchorMessageId: anchorId, offsetFromTop: 8)
                }
                return nil
            }()
            _entryBookmark = State(initialValue: restoredBookmark)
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
            _useLazyMessagesStack = State(initialValue: retained.useLazyMessagesStack)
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
        initialHUD.prepareForFreshVisit(bookmark: resolvedBookmark, preferUnreadReplyStart: resolvedIsUnread)
        _hasMountedScrollSession = State(initialValue: true)
        _scrollHUD = State(initialValue: initialHUD)
        if conversation.isDraft {
            self.shouldAutoFocus = true
            _initialKeyboardLatch = State(initialValue: initialLaunchAction == nil)
            if let draftSession = CacheManager.shared.getLocalDraftSession(id: conversation.id) {
                // 内存图片已由 getLocalDraftSession 同步附带；磁盘草稿图片延后由 restoreDraftsIfNeeded 异步加载，避免推入动画首帧主线程磁盘 I/O
                _viewModel = State(initialValue: ChatViewModel(draftSession: draftSession))
            } else if let project = conversation.draftProject {
                let session = LocalDraftSession(
                    id: conversation.id,
                    project: project,
                    draftText: CacheManager.shared.getDraft(for: conversation.id)
                )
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
                    conversationStatus: conversation.status
                )
                _viewModel = State(initialValue: vm)
                _useLazyMessagesStack = State(initialValue: Self.shouldUseLazyStack(for: vm.messages))
                if resolvedBookmark == nil && !resolvedIsUnread && !vm.messages.isEmpty {
                    initialHUD.entryPhase = .settlingBottom
                }
            }
        } else {
            let isNewOrEmpty = isNewConversation || (conversation.stepCount == 0 && !conversation.isCloud)
            self.shouldAutoFocus = isNewOrEmpty
            _initialKeyboardLatch = State(initialValue: isNewOrEmpty && initialLaunchAction == nil)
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
                initialBranchOrigin: seededBranchOrigin
            )
            _viewModel = State(initialValue: vm)
            _useLazyMessagesStack = State(initialValue: Self.shouldUseLazyStack(for: vm.messages))
            if resolvedBookmark == nil && !resolvedIsUnread && !vm.messages.isEmpty {
                initialHUD.entryPhase = .settlingBottom
            }
        }
    }

    /// 根据实际渲染消息数与正文字符数判定是否启用 LazyVStack：
    /// 折叠态工具批次在 AccordionRevealContainer 下为 O(1) 单行视图，且富文本/表格均已做内存缓存；
    /// 常规尾窗（15–30 条，即便包含单条超长回复）保持确定性零估算误差的 VStack，避免少量消息误入 LazyVStack
    /// 引发按单条巨型气泡外推全表高度（70k–270k pt）及滚回时整表塌陷，仅超长历史或超大文本会话启用 LazyVStack。
    static func shouldUseLazyStack(for messages: [ChatMessage]) -> Bool {
        if messages.count > 60 {
            return true
        }
        guard messages.count > 30 else {
            return false
        }
        var totalChars = 0
        for msg in messages {
            totalChars += msg.content.count
            if totalChars > 150_000 {
                return true
            }
        }
        return false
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
        if let retained = resolvedStore.peek(sessionKey: draftSession.id) {
            self.restoredFromSessionStore = true
            self.shouldAutoFocus = false
            let restoredBookmark: ChatScrollBookmark? = {
                guard retained.scrollHUD.mode == .userBrowsing else { return nil }
                return retained.scrollHUD.peekLiveBookmark(
                    for: retained.viewModel.messages,
                    useLazyStack: retained.useLazyMessagesStack
                )
            }()
            _entryBookmark = State(initialValue: restoredBookmark)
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
            _useLazyMessagesStack = State(initialValue: retained.useLazyMessagesStack)
        } else {
            self.restoredFromSessionStore = false
            self.shouldAutoFocus = true
            _entryBookmark = State(initialValue: nil)
            _initialKeyboardLatch = State(initialValue: true)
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
        self.sessionStore = resolvedStore
        self.sessionKey = ""
        self.restoredFromSessionStore = false
        self.linkMonitor = linkMonitor
        self.initialLaunchAction = nil
        self.onConsumeLaunchAction = nil
        self.onRequestBack = nil
        self.shouldAutoFocus = true
        _initialKeyboardLatch = State(initialValue: true)
        let initialHUD = ChatScrollHUDState()
        initialHUD.prepareForFreshVisit(bookmark: nil, preferUnreadReplyStart: false)
        _hasMountedScrollSession = State(initialValue: true)
        _scrollHUD = State(initialValue: initialHUD)
        _viewModel = State(initialValue: ChatViewModel(
            draftProject: draftProject
        ))
    }
    
    public var body: some View {
        applyPresentationModifiers(
            applyLifecycleModifiers(rootChatLayout)
        )
    }

    var chatBottomPadding: CGFloat {
        ChatBottomBarLayout.bottomPadding(
            outerBottomSafeArea: outerBottomSafeArea,
            isDockedKeyboardVisible: isDockedKeyboardVisible
        )
    }

    var showsCollapsedFloatingActivityPill: Bool {
        AppSettings.shared.taskAssistMode == .floatingPill
            && !(showVoiceTroubleshootBubble && !voiceCall.isInCall)
            && (!viewModel.runningTasks.isEmpty || viewModel.subagents.contains(where: \.isRunning))
    }

    var shouldHideInputBarForInteraction: Bool {
        viewModel.pendingInteraction != nil && isEditingInteractionWriteIn
    }

    var interactionEditingBottomPadding: CGFloat {
        guard shouldHideInputBarForInteraction else { return 0 }
        return isDockedKeyboardVisible ? 4 : max(outerBottomSafeArea, 6)
    }

    var floatingActivityHubTopInset: CGFloat {
        guard let brief = viewModel.swarmBrief, brief.active else { return 0 }
        if swarmBannerHeight > 1 {
            return swarmBannerHeight
        }
        return brief.phase.isEmpty ? 61 : 80
    }

    @ViewBuilder
    private var rootChatLayout: some View {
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
                                if let brief = viewModel.swarmBrief, brief.active {
                                    SwarmBannerView(brief: brief) {
                                        showSwarmSheet = true
                                    }
                                    .padding(.horizontal, 16)
                                    .padding(.vertical, 6)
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
                    .onChange(of: viewModel.swarmBrief?.active == true) { _, isActive in
                        if !isActive && swarmBannerHeight != 0 {
                            swarmBannerHeight = 0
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
                    onFilesPicked: { urls in viewModel.addFiles(from: urls) }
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
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copyToastMessage)
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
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
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
            guard !isPoppingBack, isViewAppeared else { return }
            if isDockedKeyboardVisible {
                DispatchQueue.main.async {
                    guard !isPoppingBack, isViewAppeared else { return }
                    if isDockedKeyboardVisible {
                        isDockedKeyboardVisible = false
                    }
                }
            }
        }
        .onChange(of: modelPickerState.isPresented) { _, presented in
            if presented {
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: permissionPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: workflowPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if commitPickerState.isPresented { commitPickerState.dismiss() }
            }
        }
        .onChange(of: commitPickerState.isPresented) { _, presented in
            if presented {
                if modelPickerState.isPresented { modelPickerState.dismiss() }
                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
            }
        }
        .navigationTitle(viewModel.currentTitle)
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden(true)
        .toolbar {
            chatToolbarContent
        }
    }

    @ToolbarContentBuilder
    private var chatToolbarContent: some ToolbarContent {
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
            Menu {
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
                        Label("请求审批 (沙箱)", systemImage: (hasSessionOverride && normalizedSessionMode == "strict") ? "checkmark" : "lock.shield")
                    }
                    Button {
                        markChatToolsPermissionTipSeen()
                        Task { await viewModel.updateConversationPermissionMode("auto") }
                    } label: {
                        Label("智能自动 (沙箱)", systemImage: (hasSessionOverride && normalizedSessionMode == "auto") ? "checkmark" : "sparkles")
                    }
                    Button {
                        markChatToolsPermissionTipSeen()
                        if hasSessionOverride && normalizedSessionMode == "turbo" {
                            Task { await viewModel.updateConversationPermissionMode("turbo") }
                        } else {
                            showAutoPermissionConfirm = true
                        }
                    } label: {
                        Label("全自动 (无沙箱)", systemImage: (hasSessionOverride && normalizedSessionMode == "turbo") ? "checkmark" : "bolt.shield")
                    }
                }
                Divider()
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
                    let hasLiveHubActivity = totalActiveCount > 0 || viewModel.isSwarmActive
                    let showCompactTopBarBadge = AppSettings.shared.taskAssistMode == .topBar
                        && !isOverviewHubExpanded
                        && totalActiveCount > 0
                    ChatTopBarOverviewLabelView(
                        isExpanded: isOverviewHubExpanded,
                        isTurboPermission: isTurboPermission,
                        hasLiveHubActivity: hasLiveHubActivity,
                        showCompactLiveBadge: showCompactTopBarBadge,
                        activeTasksCount: activeTasksCount,
                        totalActiveCount: totalActiveCount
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
                            return String(localized: "终端 \(taskCount) · 子智能体 \(subCount)，打开会话概览")
                        } else if taskCount > 0 {
                            return String(localized: "终端运行 \(taskCount)，打开会话概览")
                        } else {
                            return String(localized: "子智能体 \(subCount)，打开会话概览")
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

    private func copyCurrentCascadeId() {
        let cid = viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !viewModel.isDraftConversation, !cid.isEmpty else { return }
        UIPasteboard.general.string = cid
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
            copyToastMessage = String(localized: "已复制会话 ID")
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: 1_600_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                    copyToastMessage = nil
                }
            }
        }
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

    private func runInitialChatTask() async {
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
                if !viewModel.isDraftConversation && !viewModel.hasUserManuallySelectedModel && !viewModel.hasResolvedSessionModel,
                   let desktopModel = ModelCatalogStore.shared.catalog?.desktopActiveModel,
                   !desktopModel.isEmpty {
                    viewModel.syncModel(from: desktopModel)
                    if let dName = ModelCatalogStore.shared.catalog?.desktopActiveModelName, !dName.isEmpty {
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

    @ViewBuilder
    private func applyLifecycleModifiers<Content: View>(_ content: Content) -> some View {
        applyDiscoveryTooltipModifiers(
            applyBubblePresentationModifiers(
                applyCoreLifecycleModifiers(content)
            )
        )
    }

    @ViewBuilder
    private func applyCoreLifecycleModifiers<Content: View>(_ content: Content) -> some View {
        content
            .background(
                ChatSwipeBackHost(
                    expandedComposerState: expandedComposerState,
                    modelPickerState: modelPickerState,
                    permissionPickerState: permissionPickerState,
                    workflowPickerState: workflowPickerState,
                    commitPickerState: commitPickerState,
                    isSplitDetail: isSplitDetail,
                    onPushTransitionComplete: {
                        handlePushTransitionComplete()
                    },
                    onRequestSafePop: {
                        handleBackButtonTap(trigger: "swipe")
                    }
                )
            )
            .onChange(of: ShareInbox.shared.deliveryTick) { _, _ in
                consumeSharedFiles()
            }
            .onAppear {
                handleViewAppear()
            }
            .task {
                await runInitialChatTask()
            }
            .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
                if let state = notif.object as? PermissionStateResponse {
                    if viewModel.permissionState.hasConversationOverride {
                        viewModel.permissionState = PermissionStateResponse(
                            ok: state.ok,
                            preset: viewModel.permissionState.preset,
                            mode: viewModel.permissionState.effectiveMode,
                            label: viewModel.permissionState.localizedLabel,
                            isUnlocked: viewModel.permissionState.isUnlocked,
                            globalMode: state.effectiveMode,
                            globalLabel: state.localizedLabel,
                            cascadeId: viewModel.cascadeId,
                            cascadeMode: viewModel.permissionState.cascadeMode ?? viewModel.permissionState.effectiveMode,
                            isCascadeOverride: true,
                            consolidatedPresets: state.consolidatedPresets ?? viewModel.permissionState.consolidatedPresets
                        )
                    } else {
                        viewModel.permissionState = state
                    }
                    viewModel.lastConfirmedPermissionState = viewModel.permissionState
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .btwInsertedIntoParentDraft)) { notif in
                guard let info = notif.userInfo,
                      let targetId = info["cascadeId"] as? String,
                      targetId == viewModel.cascadeId,
                      let merged = info["text"] as? String else { return }
                viewModel.inputText = merged
                viewModel.focusInputTrigger &+= 1
            }
            .onChange(of: viewModel.cascadeId) { oldId, _ in
                showSharedBranchContext = false
                showPromoteSideQuestionDialog = false
                pendingExternalLink = nil
                expandedComposerState.dismiss(animated: false)
                if !oldId.isEmpty {
                    RoamingDraftSyncManager.shared.flushDraftNow(localKey: oldId)
                }
                if isInputFocused {
                    RoamingDraftSyncManager.shared.setFocused(localKey: viewModel.draftKey)
                }
            }
            .onChange(of: isInputFocused) { _, focused in
                if focused {
                    RoamingDraftSyncManager.shared.setFocused(localKey: viewModel.draftKey)
                } else {
                    RoamingDraftSyncManager.shared.clearFocus(localKey: viewModel.draftKey)
                }
            }
            .onChange(of: viewModel.pendingInteraction != nil) { _, hasPending in
                if hasPending {
                    expandedComposerState.dismiss(animated: false)
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            }
            .onChange(of: showVoiceTroubleshootBubble) { _, showing in
                if showing {
                    expandedComposerState.dismiss(animated: false)
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            }
            .onChange(of: audioRecorder.isRecording) { _, recording in
                if recording {
                    expandedComposerState.dismiss(animated: false)
                }
            }
            .onChange(of: scenePhase) { _, newPhase in
                handleScenePhaseChange(newPhase)
            }
            .onChange(of: viewModel.isActivelyRunning) { wasRunning, isRunning in
                if wasRunning && !isRunning && isViewAppeared && scenePhase == .active {
                    syncConversationReadStateUpstream()
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .audioRecordingDidFinishFromLiveActivity)) { notif in
                handleLiveActivityRecordingFinished(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .draftFileUploadDidUpdate)) { notif in
                viewModel.handleBackgroundUploadUpdate(notification: notif)
            }
            .onDisappear {
                handleViewDisappear()
            }
            .onChange(of: voiceCall.callState) { _, newState in
                handleVoiceCallStateChange(newState)
            }
            .onChange(of: voiceCall.isInCall) { wasInCall, inCall in
                if inCall {
                    showVoiceTroubleshootBubble = false
                    expandedComposerState.dismiss(animated: false)
                } else if wasInCall {
                    Task { await viewModel.refreshAfterVoiceCall() }
                }
            }
            .onChange(of: viewModel.activeModel) { _, _ in
                if voiceCall.isInCall {
                    voiceCall.updatePlanModel(viewModel.activeModel)
                }
            }
    }

    @ViewBuilder
    private func applyBubblePresentationModifiers<Content: View>(_ content: Content) -> some View {
        content
            // Keep hoisted bubble modals inside `.environment(\.openURL / \.currentCascadeId)` so
            // presented sheets (e.g. MessageShareCardSheet) inherit both values just as they did inside MessageBubbleView.
            .fullScreenCover(item: $previewBubbleGallery) { gallery in
                ImageViewerSheet(gallery: gallery)
                    .presentationBackground(.clear)
                    .ignoresSafeArea()
            }
            .fullScreenCover(item: $previewVideoItem) { videoItem in
                DraftVideoPreviewSheet(item: videoItem)
            }
            .sheet(item: $bubbleShareCardPresentation, onDismiss: {
                AppReviewManager.shared.flushPendingPromptIfReady(delay: 0.9)
            }) { presentation in
                MessageShareCardSheet(
                    message: presentation.message,
                    context: presentation.context,
                    extraImages: presentation.extraImages
                )
                .environment(\.currentCascadeId, viewModel.cascadeId)
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .fullScreenCover(item: $bubbleTextSelectionPresentation, onDismiss: {
                guard shouldFocusInputAfterTextSelectionDismiss else { return }
                shouldFocusInputAfterTextSelectionDismiss = false
                guard viewModel.pendingInteraction == nil else { return }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                    isInputFocused = true
                }
            }) { presentation in
                TextSelectionSheet(
                    title: presentation.title,
                    content: presentation.content,
                    markdownContent: presentation.markdownContent,
                    onQuote: presentation.canQuote ? { snippet in
                        preserveScrollOnReturn = true
                        viewModel.addQuote(snippet)
                        shouldFocusInputAfterTextSelectionDismiss = true
                    } : nil,
                    onSideQuestion: presentation.canSideQuestion ? { snippet in
                        preserveScrollOnReturn = true
                        let stepIdx = presentation.stepIndex
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                            btwSheetPresentation = BtwSheetPresentation(
                                anchorStepIndex: stepIdx,
                                anchorPreview: snippet,
                                selectedQuote: snippet
                            )
                        }
                    } : nil
                )
            }
            .environment(\.openURL, OpenURLAction { url in
                handleURLTap(url)
            })
            .environment(\.openGitHubPRDetail) { url in
                selectedGitHubPRItem = IdentifiableURL(url: MarkdownContentView.canonicalWebURL(url))
            }
            .environment(\.addQuoteFromEmbed) { snippet in
                viewModel.addQuote(snippet)
            }
            .environment(\.currentCascadeId, viewModel.cascadeId)
    }

    @ViewBuilder
    private var modelChipDiscoveryTooltipOverlay: some View {
        if (showModelLongPressTip || showFavoriteModelsTip),
           !modelPickerState.isPresented,
           modelPickerState.anchorRect.width > 0 {
            let containerW: CGFloat = modelPickerState.containerSize.width > 0 ? modelPickerState.containerSize.width : 390
            let anchor = modelPickerState.anchorRect
            if anchor.minX >= -4 && anchor.maxX <= containerW + 4 {
                let isLongPress = showModelLongPressTip
                let maxBubbleW: CGFloat = min(280, max(180, containerW - 24))
                let maxAnchorX: CGFloat = max(12, containerW - maxBubbleW - 12)
                let anchorX: CGFloat = max(12, min(anchor.minX, maxAnchorX))
                let rawArrowInset: CGFloat = anchor.midX - anchorX - 3.5
                let arrowInset: CGFloat = max(10, min(rawArrowInset, maxBubbleW - 24))
                let bubbleY: CGFloat = max(12, anchor.minY - 38)
                let tipIcon = isLongPress ? "hand.tap.fill" : "slider.horizontal.3"
                let tipText = isLongPress
                    ? String(localized: "长按上滑可切换更多模型")
                    : String(localized: "在设置页可设置常用模型")
                DiscoveryTooltipBubbleView(
                    icon: tipIcon,
                    text: tipText,
                    arrowEdge: .bottom,
                    arrowHorizontalAlignment: .leading,
                    arrowHorizontalInset: arrowInset,
                    maxWidth: maxBubbleW,
                    showTrailingChevron: !isLongPress,
                    onDismiss: {
                        if isLongPress {
                            dismissModelLongPressTip()
                        } else {
                            openSettingsFromFavoriteModelsTip()
                        }
                    }
                )
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .offset(x: anchorX, y: bubbleY)
                .transition(.asymmetric(
                    insertion: .scale(scale: 0.88, anchor: .bottomLeading).combined(with: .opacity),
                    removal: .opacity
                ))
                .zIndex(450)
            }
        }
    }

    @ViewBuilder
    private func applyDiscoveryTooltipModifiers<Content: View>(_ content: Content) -> some View {
        content
            .onChange(of: modelPickerState.isPresented) { _, presented in
                if presented {
                    markModelLongPressTipSeen()
                    dismissFavoriteModelsTip()
                }
            }
            .onChange(of: modelPickerState.anchorRect.width > 0) { _, hasAnchor in
                if hasAnchor {
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                }
            }
            .onChange(of: ModelCatalogStore.shared.catalog?.isLive ?? false) { _, isLive in
                if isLive {
                    scheduleFavoriteModelsTipIfNeeded()
                }
            }
            .onChange(of: viewModel.suggestedResponses) { _, _ in
                if hasVisibleSuggestedResponsesNow {
                    dismissModelLongPressTip()
                    dismissFavoriteModelsTip()
                } else {
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                }
            }
            .onChange(of: viewModel.dismissedPredictedSuggestion) { _, _ in
                if !hasVisibleSuggestedResponsesNow {
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                }
            }
            .onChange(of: viewModel.pendingInteraction == nil) { _, noPending in
                if noPending {
                    if isEditingInteractionWriteIn {
                        isEditingInteractionWriteIn = false
                    }
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                    scheduleToolsPermissionTipIfNeeded()
                } else {
                    dismissModelLongPressTip()
                    dismissFavoriteModelsTip()
                    dismissToolsPermissionTip()
                }
            }
            .onChange(of: showAttachmentSheet) { _, showing in
                if showing { dismissFavoriteModelsTip() }
            }
            .onChange(of: isOverviewHubExpanded) { _, expanded in
                if expanded { dismissFavoriteModelsTip() }
            }
            .onChange(of: showSettingsSheet) { _, showing in
                if showing { dismissFavoriteModelsTip() }
            }
    }

    @ViewBuilder
    private func applyPresentationModifiers<Content: View>(_ content: Content) -> some View {
        applySecondarySheetsAndAlerts(applyPrimarySheets(content))
    }

    @ViewBuilder
    private func applyPrimarySheets<Content: View>(_ content: Content) -> some View {
        let showClassicAttachmentSheet = Binding<Bool>(
            get: { showAttachmentSheet && !AppSettings.shared.useGlassAttachmentPopover },
            set: { newValue in
                if !AppSettings.shared.useGlassAttachmentPopover {
                    showAttachmentSheet = newValue
                }
            }
        )
        content
            .sheet(isPresented: showClassicAttachmentSheet) {
                AttachmentPickerSheet(
                    remainingImageSlots: max(0, ChatViewModel.maxDraftImages - viewModel.selectedImageData.count),
                    remainingFileSlots: max(0, AttachmentRules.maxFilesPerMessage - viewModel.selectedFiles.count),
                    onPhotosPicked: { assets in handlePickedAssets(assets) },
                    onEditedImagesPicked: { images in handlePickedImages(images) },
                    onOpenAudioRecorder: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { handleAudioRecordAction() }
                    },
                    onOpenCamera: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { handleCameraAction() }
                    },
                    onOpenDocumentScanner: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { handleDocumentScannerAction() }
                    },
                    onFilesPicked: { urls in viewModel.addFiles(from: urls) }
                )
            }
            .alert("无法添加文件", isPresented: isAttachmentNoticePresented) {
                Button("好", role: .cancel) {}
            } message: {
                Text(viewModel.attachmentNotice ?? "")
            }
            .confirmationDialog(
                String(localized: "分叉新会话"),
                isPresented: Binding(
                    get: { pendingForkStepIndex != nil },
                    set: { if !$0 { pendingForkStepIndex = nil } }
                ),
                titleVisibility: .visible
            ) {
                Button(String(localized: "在当前文件夹中分叉")) {
                    if let stepIdx = pendingForkStepIndex {
                        pendingForkStepIndex = nil
                        Task { await viewModel.forkConversation(at: stepIdx, createWorktree: false) }
                    }
                }
                Button(String(localized: "在新 Git Worktree 中分叉")) {
                    if let stepIdx = pendingForkStepIndex {
                        pendingForkStepIndex = nil
                        Task { await viewModel.forkConversation(at: stepIdx, createWorktree: true) }
                    }
                }
                Button(String(localized: "取消"), role: .cancel) {
                    pendingForkStepIndex = nil
                }
            } message: {
                Text(String(localized: "选择在当前工作目录分叉，或为 Git 仓库创建独立 Worktree 分叉。"))
            }
            .confirmationDialog(
                String(localized: "转为独立对话"),
                isPresented: $showPromoteSideQuestionDialog,
                titleVisibility: .visible
            ) {
                Button(String(localized: "在当前工作区继续")) {
                    showPromoteSideQuestionDialog = false
                    Task { await viewModel.promoteSideQuestionToStandalone(createWorktree: false) }
                }
                if canPromoteSideQuestionWithWorktree {
                    Button(String(localized: "在新建 Git Worktree 中继续")) {
                        showPromoteSideQuestionDialog = false
                        Task { await viewModel.promoteSideQuestionToStandalone(createWorktree: true) }
                    }
                }
                Button(String(localized: "取消"), role: .cancel) {
                    showPromoteSideQuestionDialog = false
                }
            } message: {
                Text(String(localized: "保留当前旁路上下文与全部回复并创建独立会话，原旁路记录将自动清理。"))
            }
            .alert("视频超过上传上限", isPresented: isOversizedVideoAlertPresented) {
                Button("压缩并上传") {
                    viewModel.confirmCompressOversizedVideos()
                }
                Button("取消", role: .cancel) {
                    viewModel.dismissOversizedVideos()
                }
            } message: {
                Text(oversizedVideoAlertMessage)
            }
            .sheet(item: $viewModel.viewingMarkdownFile, onDismiss: {
                viewModel.closeMarkdownViewer()
            }) { (item: MarkdownFileViewerData) in
                renderMarkdownViewer(data: item)
                    .presentationDragIndicator(.visible)
                    .mgyPresentationSizingPage()
            }
            .sheet(isPresented: isQuickLookPresented) {
                if let qlURL = viewModel.quickLookURL {
                    QuickLookPreviewSheet(url: qlURL, title: viewModel.quickLookTitle) {
                        viewModel.closeQuickLook()
                    }
                    .presentationDragIndicator(.visible)
                }
            }
            .sheet(isPresented: isHtmlPreviewPresented) {
                if let htmlURL = viewModel.htmlPreviewURL {
                    HTMLPreviewSheet(url: htmlURL, title: viewModel.htmlPreviewTitle) {
                        viewModel.closeHTMLPreview()
                    }
                    .presentationDragIndicator(.visible)
                }
            }
            .fullScreenCover(item: $viewModel.weChatArchiveItem) { item in
                WeChatChatArchiveSheet(
                    item: item,
                    apiClient: viewModel.apiClient,
                    baseURL: viewModel.settings.serverURL,
                    cascadeId: viewModel.cascadeId,
                    onFallbackToQuickLook: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                            viewModel.downloadAndPreviewDocument(uri: item.uri, fileName: item.fileName, isHTML: false)
                        }
                    },
                    onDismiss: {
                        viewModel.closeWeChatArchive()
                    }
                )
                .presentationBackground(.clear)
            }
            .sheet(isPresented: $showNavigatorSheet) {
                ConversationNavigatorSheet(
                    turns: viewModel.turns,
                    chapters: viewModel.chapters,
                    currentTurnIndex: scrollHUD.currentVisibleTurnIndex,
                    isLoadingChapterTitles: viewModel.isLoadingChapterTitles,
                    onSelectTurn: { turn in
                        jumpToTurn(turn)
                    },
                    onJumpToTop: {
                        if let firstTurn = viewModel.turns.first {
                            jumpToTurn(firstTurn)
                        } else if let firstId = viewModel.messages.first?.id {
                            scrollHUD.lockedTurnIndex = 1
                            scrollHUD.currentVisibleTurnIndex = 1
                            targetScrollTurnId = firstId
                        }
                    },
                    onJumpToBottom: {
                        let lastTurn = viewModel.turns.last?.turnIndex ?? 1
                        scrollHUD.lockedTurnIndex = nil
                        scrollHUD.currentVisibleTurnIndex = lastTurn
                        targetScrollTurnId = "BOTTOM_ANCHOR"
                    }
                )
                .onAppear {
                    viewModel.refreshChapterTitles()
                }
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
    }

    @ViewBuilder
    private func applySecondarySheetsAndAlerts<Content: View>(_ content: Content) -> some View {
        content
            .sheet(item: inAppBrowserItem) { item in
                SafariWebViewSheet(url: item.url) {
                    viewModel.closeInAppBrowser()
                }
            }
            .sheet(item: $selectedGitHubPRItem) { item in
                GitHubPRDetailSheet(url: item.url) { browserURL in
                    viewModel.openInAppBrowser(url: browserURL)
                }
            }
            .externalLinkActionDialog(pending: $pendingExternalLink) { url in
                openExternalWebURLDirectly(url)
            }
            .sheet(item: $btwSheetPresentation) { ctx in
                BtwSideQuestionSheet(
                    parentCascadeId: viewModel.cascadeId,
                    parentTitle: viewModel.currentTitle,
                    parentModelId: viewModel.activeModel,
                    availableModels: ModelCatalogStore.shared.allOptions,
                    anchorStepIndex: ctx.anchorStepIndex,
                    anchorPreview: ctx.anchorPreview,
                    selectedQuote: ctx.selectedQuote,
                    existingBranches: viewModel.sideQuestions,
                    onOpenBranch: { targetId in
                        NotificationCenter.default.post(
                            name: .openConversationById,
                            object: targetId
                        )
                    },
                    onStartBranch: { question, stepIdx, quote, model in
                        await viewModel.startBtwAndOpen(question: question, stepIndex: stepIdx, quote: quote, model: model)
                    }
                )
            }
            .sheet(isPresented: $showSettingsSheet, onDismiss: {
                if pendingAddGatewayAfterSettings {
                    pendingAddGatewayAfterSettings = false
                    NotificationCenter.default.post(name: .requestAddGatewayFromSettings, object: nil)
                }
            }) {
                SettingsSheet(
                    linkMonitor: linkMonitor,
                    onAddGateway: {
                        pendingAddGatewayAfterSettings = true
                    },
                    onUpstreamLaunched: {
                        viewModel.errorMessage = nil
                        Task { await viewModel.loadMessages() }
                    }
                )
            }
            .sheet(isPresented: $showMcpSkillsSheet, onDismiss: {
                mcpSkillsInitialTabOverride = nil
            }) {
                McpSkillsSheet(
                    initialTab: mcpSkillsInitialTabOverride ?? (viewModel.hasAnyBackgroundTasks ? .tasks : .mcp),
                    currentConversationId: viewModel.cascadeId,
                    hasActiveSwarm: viewModel.isSwarmActive,
                    onSelectConversation: { targetId in
                        NotificationCenter.default.post(
                            name: .openConversationFromTaskCenter,
                            object: targetId
                        )
                    },
                    onTasksChanged: { updated in
                        viewModel.globalBackgroundTasks = updated
                    },
                    onOpenSwarm: {
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                            showSwarmSheet = true
                        }
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: $showSwarmSheet) {
                SwarmSheet(
                    cascadeId: viewModel.cascadeId,
                    onSelectConversation: { targetId in
                        NotificationCenter.default.post(
                            name: .openConversationFromTaskCenter,
                            object: targetId
                        )
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: $showContextAuditSheet) {
                if let meter = viewModel.contextMeter {
                    let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
                    let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
                    ContextAuditSheetView(
                        meter: meter,
                        configuredModelName: viewModel.activeModelName,
                        isRunning: isRunning,
                        hasPendingInteraction: hasPending,
                        canCompact: !viewModel.cascadeId.hasPrefix("local_draft_") && !viewModel.isSubagentSession,
                        onCompact: {
                            Task { _ = await viewModel.sendCompactCommand() }
                        },
                        onStartNewSession: {
                            NotificationCenter.default.post(
                                name: .startNewSessionForWorkspace,
                                object: viewModel.workspaceName
                            )
                        },
                        onJumpToMessage: { msgId in
                            if viewModel.messages.contains(where: { $0.id == msgId }) {
                                targetScrollTurnId = msgId
                            } else if let matchTurn = viewModel.turns.first(where: { $0.firstMessageId == msgId || $0.messages.contains(where: { $0.id == msgId }) }) {
                                jumpToTurn(matchTurn)
                            }
                        }
                    )
                }
            }
            .overlay {
                if viewModel.isDownloadingDocument {
                    ZStack {
                        Color.black.opacity(0.12)
                            .ignoresSafeArea()
                            .onTapGesture {
                                viewModel.cancelDocumentDownload()
                            }

                        VStack(spacing: 12) {
                            Text("正在下载文件")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(.primary)

                            ZStack {
                                if viewModel.downloadBytesTotal > 0 {
                                    ProgressView(value: viewModel.downloadProgress)
                                        .progressViewStyle(.linear)
                                        .tint(.accentColor)
                                        .animation(.easeInOut(duration: 0.15), value: viewModel.downloadProgress)
                                } else {
                                    ProgressView()
                                        .progressViewStyle(.linear)
                                        .tint(.accentColor)
                                }
                            }
                            .frame(width: 150, height: 4)
                        }
                        .padding(.horizontal, 24)
                        .padding(.vertical, 16)
                        .background(.ultraThinMaterial)
                        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                        .shadow(color: .black.opacity(0.12), radius: 12, y: 4)
                    }
                    .transition(.opacity)
                    .animation(.easeInOut(duration: 0.15), value: viewModel.isDownloadingDocument)
                }
            }
            .fullScreenCover(isPresented: $showCameraPicker, onDismiss: {
                handleCaptureOverlayDismissed()
            }) {
                CameraPickerView { capturedImage in
                    handleCapturedImage(capturedImage)
                }
                .ignoresSafeArea()
            }
            .fullScreenCover(isPresented: $showDocumentScanner, onDismiss: {
                handleCaptureOverlayDismissed()
            }) {
                DocumentScannerView(
                    onScanned: { scannedImages in
                        handleScannedImages(scannedImages)
                    },
                    onCancel: {
                        showDocumentScanner = false
                    }
                )
                .ignoresSafeArea()
            }
            .modifier(ChatPermissionAlertsModifier(
                showCameraUnavailableAlert: $showCameraUnavailableAlert,
                showCameraPermissionAlert: $showCameraPermissionAlert,
                showMicrophonePermissionAlert: $showMicrophonePermissionAlert,
                showOtherSessionRecordingAlert: $showOtherSessionRecordingAlert,
                audioRecorder: audioRecorder
            ))
            .alert("后台任务正在执行", isPresented: $showSendQueuedNowConfirmAlert) {
                Button("取消", role: .cancel) {
                    queuedItemToSendNow = nil
                    pendingSendAllMergedConfirm = false
                }
                Button("仍要立即发送", role: .destructive) {
                    if pendingSendAllMergedConfirm {
                        pendingSendAllMergedConfirm = false
                        queuedItemToSendNow = nil
                        Task {
                            await viewModel.sendAllQueuedMergedNow()
                        }
                    } else if let item = queuedItemToSendNow {
                        queuedItemToSendNow = nil
                        Task {
                            await viewModel.sendQueuedMessageNow(item: item)
                        }
                    }
                }
            } message: {
                Text("当前有正在运行的后台命令或子代理。立即发送将提前触发下一轮对话，可能会导致后台任务被中断或产生冲突。确定仍要立即发送吗？")
            }
            .alert("开启全自动 (无沙箱)？", isPresented: $showAutoPermissionConfirm) {
                Button("取消", role: .cancel) {}
                Button("确认开启", role: .destructive) {
                    Task {
                        await viewModel.updateConversationPermissionMode("turbo")
                    }
                }
            } message: {
                Text(String(localized: "开启后当前对话中的 Agent 将自动执行终端命令并访问工作区外文件（仅作用于当前对话，不影响其他会话）。"))
            }
            .alert("停止当前任务？", isPresented: $showStopTaskConfirmAlert) {
                Button("取消", role: .cancel) {}
                Button("确认停止", role: .destructive) {
                    Task {
                        await viewModel.cancelTask()
                    }
                }
            } message: {
                Text("确定要终止当前正在执行的 Agent 任务吗？")
            }
            .onReceive(NotificationCenter.default.publisher(for: .dismissAllPresentedModals)) { _ in
                dismissChatModals()
            }
    }

    private func dismissChatModals() {
        expandedComposerState.dismiss(animated: false)
        showSettingsSheet = false
        showAttachmentSheet = false
        showNavigatorSheet = false
        showMcpSkillsSheet = false
        mcpSkillsInitialTabOverride = nil
        showSwarmSheet = false
        showContextAuditSheet = false
        showWorkflowTemplateSheet = false
        workflowSheetStartInEditMode = false
        showCameraPicker = false
        showDocumentScanner = false
        shouldFocusInputAfterCaptureDismiss = false
        shouldFocusInputAfterTextSelectionDismiss = false
        pendingLaunchActionTask?.cancel()
        pendingLaunchActionTask = nil
        btwSheetPresentation = nil
        selectedSubagentDetail = nil
        selectedGitHubPRItem = nil
        previewDraftGallery = nil
        previewBubbleGallery = nil
        previewVideoItem = nil
        bubbleShareCardPresentation = nil
        bubbleTextSelectionPresentation = nil
        settledMessageIds = nil
        showCameraUnavailableAlert = false
        showCameraPermissionAlert = false
        showMicrophonePermissionAlert = false
        showOtherSessionRecordingAlert = false
        showSendQueuedNowConfirmAlert = false
        queuedItemToSendNow = nil
        pendingSendAllMergedConfirm = false
        showAutoPermissionConfirm = false
        showStopTaskConfirmAlert = false
        if modelPickerState.isPresented { modelPickerState.dismiss() }
        if permissionPickerState.isPresented { permissionPickerState.dismiss() }
        if workflowPickerState.isPresented { workflowPickerState.dismiss() }
        if commitPickerState.isPresented { commitPickerState.dismiss() }

        viewModel.closeMarkdownViewer()
        viewModel.closeQuickLook()
        viewModel.closeHTMLPreview()
        viewModel.closeWeChatArchive()
        viewModel.closeInAppBrowser()
        viewModel.closeChangesSheet()
        viewModel.closeGitSheet()
        viewModel.cancelUndoSheet()
        viewModel.exportedMarkdownFile = nil
    }
    
    private func checkPendingLiveRecording() {
        if let pending = audioRecorder.pendingLiveRecording, pending.cascadeId == viewModel.draftKey {
            audioRecorder.pendingLiveRecording = nil
            viewModel.addFiles(from: [pending.url])
            viewModel.saveCurrentDraft()
            if pending.sendImmediately {
                sendRecordedAudioWhenReady()
            }
        }
    }

    private func handleScenePhaseChange(_ newPhase: ScenePhase) {
        if newPhase == .active {
            if !viewModel.cascadeId.isEmpty {
                PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId, approvalOnly: true)
            }
            if isViewAppeared {
                syncConversationReadStateUpstream()
            }
            viewModel.restoreDraftsIfNeeded()
            Task {
                await viewModel.resumeActiveSession()
            }
        } else if newPhase == .background || newPhase == .inactive {
            viewModel.saveCurrentDraft()
            if newPhase == .background {
                RoamingDraftSyncManager.shared.flushAllDirtyDraftsForBackground()
                viewModel.handleAppBackground()
            }
        }
    }

    private func handleLiveActivityRecordingFinished(_ notif: Notification) {
        guard let userInfo = notif.userInfo,
              let targetCascadeId = userInfo["cascadeId"] as? String,
              targetCascadeId == viewModel.draftKey,
              let fileURL = userInfo["url"] as? URL else { return }
        
        audioRecorder.pendingLiveRecording = nil
        let sendImmediately = userInfo["sendImmediately"] as? Bool ?? false
        viewModel.addFiles(from: [fileURL])
        viewModel.saveCurrentDraft()
        if sendImmediately {
            sendRecordedAudioWhenReady()
        }
    }

    private func sendRecordedAudioWhenReady() {
        Task {
            for _ in 0..<100 {
                if viewModel.selectedFiles.allSatisfy({ $0.isUploaded }) { break }
                try? await Task.sleep(nanoseconds: 100_000_000)
            }
            handleSend()
        }
    }

    private var isAttachmentNoticePresented: Binding<Bool> {
        Binding(
            get: { viewModel.attachmentNotice != nil },
            set: { if !$0 { viewModel.attachmentNotice = nil } }
        )
    }

    private var isOversizedVideoAlertPresented: Binding<Bool> {
        Binding(
            get: { !viewModel.pendingOversizedVideos.isEmpty },
            set: { if !$0 { viewModel.dismissOversizedVideos() } }
        )
    }

    private var oversizedVideoAlertMessage: String {
        guard let first = viewModel.pendingOversizedVideos.first else { return "" }
        let capMB = max(Int64(1), first.maxBytes / 1_048_576)
        let channelHint = first.isRelay
            ? String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高支持 200MB）。", locale: AppUILanguage.westernDigitLocale)
            : String(localized: "当前单文件上限 \(capMB)MB。", locale: AppUILanguage.westernDigitLocale)
        if viewModel.pendingOversizedVideos.count == 1 {
            let sizeStr = formatFileSize(first.sizeBytes)
            return "\(channelHint)\n\n" + String(localized: "「\(first.name)」(\(sizeStr)) 超出上限，是否自动压缩为 MP4 后上传？")
        }
        let count = viewModel.pendingOversizedVideos.count
        return "\(channelHint)\n\n" + String(localized: "已选的 \(count) 个视频超出上限，是否自动压缩为 MP4 后上传？", locale: AppUILanguage.westernDigitLocale)
    }

    private var isQuickLookPresented: Binding<Bool> {
        Binding(
            get: { viewModel.quickLookURL != nil },
            set: { if !$0 { viewModel.closeQuickLook() } }
        )
    }

    private var isHtmlPreviewPresented: Binding<Bool> {
        Binding(
            get: { viewModel.htmlPreviewURL != nil },
            set: { if !$0 { viewModel.closeHTMLPreview() } }
        )
    }

    private var inAppBrowserItem: Binding<IdentifiableURL?> {
        Binding<IdentifiableURL?>(
            get: { viewModel.inAppBrowserURL.map { IdentifiableURL(url: $0) } },
            set: { _ in viewModel.closeInAppBrowser() }
        )
    }

    private func handleViewAppear() {
        DiagnosticLogStore.shared.setCurrentScreen(viewModel.isDraftConversation ? "ChatDraft" : "Chat")
        ensureFreshVisitPrepared()
        sessionStore.markMounted(
            sessionKey: sessionKey,
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            useLazyMessagesStack: useLazyMessagesStack
        )
        scrollHUD.viewLifecycleEpoch &+= 1
        if isPoppingBack { isPoppingBack = false }
        if !isViewAppeared { isViewAppeared = true }
        if scrollHUD.pendingPreserveScrollOnReturn {
            scrollHUD.pendingPreserveScrollOnReturn = false
            if hasStartedInitialTask && !preserveScrollOnReturn { preserveScrollOnReturn = true }
        }
        if !viewModel.cascadeId.isEmpty {
            PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId)
        }
        if preserveScrollOnReturn {
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { preserveScrollOnReturn = false }
        }
        let isFreshEmptyDraft = viewModel.isDraftConversation
            && !restoredFromSessionStore
            && viewModel.inputText.isEmpty
            && viewModel.selectedImageData.isEmpty
            && viewModel.selectedFiles.isEmpty
            && viewModel.selectedSlashCommands.isEmpty
            && viewModel.draftSession.map { Date().timeIntervalSince($0.createdAt) < 2.0 } ?? false
        // Consume any pending ShareInbox delivery BEFORE starting async draft restore or remote scope refresh
        // so share protection is registered before `refreshScopeIfNeeded` can observe a prior server tombstone.
        consumeSharedFiles()
        if !isFreshEmptyDraft {
            viewModel.restoreDraftsIfNeeded()
        }
        let appearDraftKey = viewModel.draftKey
        if !appearDraftKey.isEmpty {
            if isInputFocused {
                RoamingDraftSyncManager.shared.setFocused(localKey: appearDraftKey)
            }
            Task {
                await RoamingDraftSyncManager.shared.refreshScopeIfNeeded(localKey: appearDraftKey)
            }
        }
        checkPendingLiveRecording()
        if let launchAction = initialLaunchAction, !hasConsumedLaunchAction {
            initialKeyboardLatch = false
            scheduleInitialLaunchAction(launchAction)
        } else if shouldAutoFocus && !hasAutoFocused && viewModel.pendingInteraction == nil {
            // 首帧保持 initialKeyboardLatch = true 直接锁定 2×2 速发态（零闪动）；
            // 推入动画期间不抢先 becomeFirstResponder（避免键盘 XPC 阻塞横向推入帧），
            // 在 UINavigationController 横向推入视觉落定（~0.36s 或 transitionCoordinator 完成，取更早者）瞬间拉起键盘。
            autoFocusTask?.cancel()
            autoFocusTask = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 360_000_000)
                guard !Task.isCancelled else { return }
                handlePushTransitionComplete()
            }
        }
        // 仅在从子页面返回当前已启动会话时恢复流与增量同步；首次进入由 `.task { runInitialChatTask() }` 单路径负责，避免并发双拉与强重连。
        if hasStartedInitialTask && !restoredFromSessionStore && !viewModel.messages.isEmpty {
            Task {
                await viewModel.resumeActiveSession()
            }
        }
        scheduleModelLongPressTipIfNeeded()
        scheduleFavoriteModelsTipIfNeeded()
        scheduleToolsPermissionTipIfNeeded()
    }

    /// 仅供事件回调与异步任务调用，禁止在 ChatView.body 中直接读取以免把 inputText 绑定进主视图刷新。
    private var hasVisibleSuggestedResponsesNow: Bool {
        guard !viewModel.suggestedResponses.isEmpty,
              viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              viewModel.selectedFiles.isEmpty,
              viewModel.selectedImageData.isEmpty,
              viewModel.selectedSlashCommands.isEmpty,
              viewModel.selectedContextItems.isEmpty,
              !viewModel.isActivelyRunning,
              viewModel.pendingInteraction == nil,
              !viewModel.canProceed,
              !viewModel.isLatestMessageError,
              !viewModel.showMentionPicker else {
            return false
        }
        return viewModel.suggestedResponses.contains { text in
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                && text != viewModel.dismissedPredictedSuggestion
        }
    }

    func markModelLongPressTipSeen() {
        DiscoveryTooltipStore.shared.markModelLongPressUsed()
        dismissModelLongPressTip()
    }

    func dismissModelLongPressTip() {
        modelLongPressTipTask?.cancel()
        modelLongPressTipTask = nil
        guard showModelLongPressTip else { return }
        withAnimation(.easeOut(duration: 0.18)) {
            showModelLongPressTip = false
        }
    }

    private func scheduleModelLongPressTipIfNeeded() {
        guard !viewModel.isSubagentSession,
              initialConversation?.isSubagent != true,
              !AppSettings.shared.isDemoMode,
              viewModel.pendingInteraction == nil,
              !modelPickerState.isPresented,
              !showModelLongPressTip,
              !DiscoveryTooltipStore.shared.hasSeenModelLongPressTooltip,
              !hasVisibleSuggestedResponsesNow else {
            return
        }
        modelLongPressTipTask?.cancel()
        modelLongPressTipTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 600_000_000)
            let containerW = modelPickerState.containerSize.width > 0 ? modelPickerState.containerSize.width : 390
            let anchor = modelPickerState.anchorRect
            guard !Task.isCancelled,
                  isViewAppeared,
                  !AppSettings.shared.isDemoMode,
                  viewModel.pendingInteraction == nil,
                  !modelPickerState.isPresented,
                  !DiscoveryTooltipStore.shared.hasSeenModelLongPressTooltip,
                  !hasVisibleSuggestedResponsesNow,
                  anchor.width > 0,
                  anchor.minX >= -4,
                  anchor.maxX <= containerW + 4 else {
                return
            }
            shownModelTipThisVisit = true
            DiscoveryTooltipStore.shared.markModelLongPressUsed()
            withAnimation(.spring(response: 0.38, dampingFraction: 0.75)) {
                showModelLongPressTip = true
            }
            try? await Task.sleep(nanoseconds: 5_000_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.18)) {
                showModelLongPressTip = false
            }
        }
    }

    func dismissFavoriteModelsTip() {
        favoriteModelsTipTask?.cancel()
        favoriteModelsTipTask = nil
        guard showFavoriteModelsTip else { return }
        withAnimation(.easeOut(duration: 0.18)) {
            showFavoriteModelsTip = false
        }
    }

    private func openSettingsFromFavoriteModelsTip() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
        dismissFavoriteModelsTip()
        isInputFocused = false
        showSettingsSheet = true
    }

    private func scheduleFavoriteModelsTipIfNeeded() {
        let catalog = ModelCatalogStore.shared.catalog
        let hasLiveCatalog = catalog?.isLive == true
        let isCustomized = catalog?.modelPreferences?.customized == true
        if isCustomized {
            DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
            return
        }
        guard !viewModel.isSubagentSession,
              initialConversation?.isSubagent != true,
              !AppSettings.shared.isDemoMode,
              viewModel.pendingInteraction == nil,
              !modelPickerState.isPresented,
              !showModelLongPressTip,
              !showFavoriteModelsTip,
              !showAttachmentSheet,
              !isOverviewHubExpanded,
              !showMcpSkillsSheet,
              !expandedComposerState.isExpanded,
              !showSettingsSheet,
              !hasVisibleSuggestedResponsesNow,
              DiscoveryTooltipStore.shared.canShowFavoriteModelsTip(
                hasLiveCatalog: hasLiveCatalog,
                isCustomized: isCustomized,
                shownModelTipThisVisit: shownModelTipThisVisit
              ) else {
            return
        }
        favoriteModelsTipTask?.cancel()
        favoriteModelsTipTask = Task { @MainActor in
            // Wait slightly past modelLongPressTip (600ms) and ahead of toolsPermissionTip (950ms) so tips stagger cleanly.
            try? await Task.sleep(nanoseconds: 720_000_000)
            let freshCatalog = ModelCatalogStore.shared.catalog
            let freshLive = freshCatalog?.isLive == true
            let freshCustomized = freshCatalog?.modelPreferences?.customized == true
            if freshCustomized {
                DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
                return
            }
            let containerW = modelPickerState.containerSize.width > 0 ? modelPickerState.containerSize.width : 390
            let anchor = modelPickerState.anchorRect
            guard !Task.isCancelled,
                  isViewAppeared,
                  !AppSettings.shared.isDemoMode,
                  viewModel.pendingInteraction == nil,
                  !modelPickerState.isPresented,
                  !showModelLongPressTip,
                  !showAttachmentSheet,
                  !isOverviewHubExpanded,
                  !showMcpSkillsSheet,
                  !expandedComposerState.isExpanded,
                  !showSettingsSheet,
                  !hasVisibleSuggestedResponsesNow,
                  anchor.width > 0,
                  anchor.minX >= -4,
                  anchor.maxX <= containerW + 4,
                  DiscoveryTooltipStore.shared.canShowFavoriteModelsTip(
                    hasLiveCatalog: freshLive,
                    isCustomized: freshCustomized,
                    shownModelTipThisVisit: shownModelTipThisVisit
                  ) else {
                return
            }
            shownModelTipThisVisit = true
            DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
            DiscoveryTooltipStore.shared.markChatTipShownThisSession()
            withAnimation(.spring(response: 0.38, dampingFraction: 0.75)) {
                showFavoriteModelsTip = true
            }
            try? await Task.sleep(nanoseconds: 5_500_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.18)) {
                showFavoriteModelsTip = false
            }
        }
    }

    func markChatToolsPermissionTipSeen() {
        DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
        dismissToolsPermissionTip()
    }

    private func dismissToolsPermissionTip() {
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = nil
        guard showToolsPermissionTip else { return }
        DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
        withAnimation(.easeOut(duration: 0.18)) {
            showToolsPermissionTip = false
        }
    }

    private func scheduleToolsPermissionTipIfNeeded() {
        guard !viewModel.isSubagentSession,
              initialConversation?.isSubagent != true,
              !AppSettings.shared.isDemoMode,
              viewModel.pendingInteraction == nil else {
            return
        }
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = Task { @MainActor in
            // Wait for push transition and bottom model tooltip check to settle so we never overlap.
            try? await Task.sleep(nanoseconds: 950_000_000)
            guard !Task.isCancelled,
                  isViewAppeared,
                  viewModel.pendingInteraction == nil,
                  DiscoveryTooltipStore.shared.canShowChatToolsPermissionTip(
                    shownModelTipThisVisit: shownModelTipThisVisit
                  ) else {
                return
            }
            DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
            DiscoveryTooltipStore.shared.markChatTipShownThisSession()
            withAnimation(.spring(response: 0.36, dampingFraction: 0.78)) {
                showToolsPermissionTip = true
            }
            try? await Task.sleep(nanoseconds: 5_500_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.18)) {
                showToolsPermissionTip = false
            }
        }
    }

    @MainActor
    private func handlePushTransitionComplete() {
        guard shouldAutoFocus, !hasAutoFocused, isViewAppeared, initialKeyboardLatch,
              viewModel.messages.isEmpty, viewModel.pendingInteraction == nil else {
            return
        }
        hasAutoFocused = true
        autoFocusTask?.cancel()
        isInputFocused = true
        autoFocusTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 700_000_000)
            if !Task.isCancelled {
                initialKeyboardLatch = false
            }
        }
    }

    private func scheduleInitialLaunchAction(_ action: HomeScreenQuickAction.ChatLaunchAction) {
        pendingLaunchActionTask?.cancel()
        pendingLaunchActionTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 220_000_000)
            guard !Task.isCancelled, isViewAppeared, !hasConsumedLaunchAction else { return }
            hasConsumedLaunchAction = true
            onConsumeLaunchAction?()
            switch action {
            case .camera:
                handleCameraAction(focusAfterDismiss: true)
            case .documentScanner:
                handleDocumentScannerAction(focusAfterDismiss: true)
            }
        }
    }

    private func handleCaptureOverlayDismissed() {
        guard shouldFocusInputAfterCaptureDismiss else { return }
        shouldFocusInputAfterCaptureDismiss = false
        shouldFocusInputAfterTextSelectionDismiss = false
        guard viewModel.pendingInteraction == nil else { return }
        hasAutoFocused = false
        scheduleAutoFocus(delay: 0.28)
    }

    private func handleBackButtonTap(trigger: String = "button") {
        guard !isPoppingBack else { return }
        isPoppingBack = true
        autoFocusTask?.cancel()
        pendingLaunchActionTask?.cancel()
        activeTurnJumpTask?.cancel()
        modelLongPressTipTask?.cancel()
        favoriteModelsTipTask?.cancel()
        toolsPermissionTipTask?.cancel()
        scrollHUD.cancelEntryPhaseTask()
        scrollHUD.cancelScrollHealAndJumpTasks()
        if isInputFocused {
            isInputFocused = false
        }
        UIApplication.shared.sendAction(
            #selector(UIResponder.resignFirstResponder),
            to: nil,
            from: nil,
            for: nil
        )
        let activeHUD = scrollHUD
        let popEpoch = activeHUD.viewLifecycleEpoch
        let popAction = onRequestBack
        let splitDetail = isSplitDetail
        if NavigationPopWorkaround.shouldDisableAnimatedPop(usesSplitLayout: splitDetail) {
            DiagnosticLogStore.shared.record(
                tag: "Nav",
                message: "back trigger=\(trigger) route=\(popAction != nil ? "path" : "dismiss") duoGuard=on"
            )
        }
        // Defer the stack pop to the next main RunLoop turn so UIKit responder teardown and
        // SwiftUI's toolbar Button action dispatch never re-enter NavigationStack synchronously.
        DispatchQueue.main.async {
            if let popAction {
                popAction()
            } else {
                NavigationPopWorkaround.performPop(usesSplitLayout: splitDetail) {
                    dismiss()
                }
            }
        }
        // Safety valve: if the pop was unexpectedly blocked/cancelled and this view remained mounted,
        // re-enable the Back button after the standard transition duration.
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.65) {
            guard activeHUD.viewLifecycleEpoch == popEpoch, isPoppingBack else { return }
            isPoppingBack = false
        }
    }

    private func syncConversationReadStateUpstream() {
        let cid = viewModel.cascadeId
        guard !cid.isEmpty,
              !viewModel.isDraftConversation,
              !viewModel.isSubagentSession,
              !viewModel.isActivelyRunning else { return }
        let lastMod = CacheManager.shared.loadConversations().first(where: { $0.id == cid })?.lastModified
            ?? initialConversation?.lastModified
        var effectiveLocal = Date()
        if let mod = lastMod {
            let floor = mod.addingTimeInterval(1.0)
            if floor.timeIntervalSinceReferenceDate > effectiveLocal.timeIntervalSinceReferenceDate {
                effectiveLocal = floor
            }
        }
        CacheManager.shared.markConversationAsRead(cascadeId: cid, at: effectiveLocal)
        if let url = AppSettings.shared.gatewayURL {
            Task {
                await APIClient.shared.markConversationAsRead(
                    cascadeId: cid,
                    lastModified: lastMod,
                    baseURL: url
                )
            }
        }
    }

    private func handleViewDisappear() {
        let isStillActiveHUD = sessionStore.isActiveScrollHUD(scrollHUD, for: sessionKey)
        // 离开前再同步采集一次当前阅读锚点（滚动停稳时已实时更新，此处仅在仍为当前活跃 HUD 且底层 UIScrollView 仍挂载时补采）。
        if isStillActiveHUD {
            captureLiveBookmarkIfNeeded(allowWhenNotSettled: scrollHUD.hasUserManuallyScrolledThisVisit)
        }
        syncConversationReadStateUpstream()
        scrollHUD.cancelEntryPhaseTask()
        scrollHUD.cancelScrollHealAndJumpTasks()
        activeTurnJumpTask?.cancel()
        scrollHUD.stepperDimTask?.cancel()
        scrollHUD.stepperDimTask = nil
        scrollHUD.stepperHideTask?.cancel()
        scrollHUD.stepperHideTask = nil
        autoFocusTask?.cancel()
        pendingLaunchActionTask?.cancel()
        modelLongPressTipTask?.cancel()
        favoriteModelsTipTask?.cancel()
        toolsPermissionTipTask?.cancel()
        let disappearDraftKey = viewModel.draftKey
        if !disappearDraftKey.isEmpty {
            RoamingDraftSyncManager.shared.clearFocus(localKey: disappearDraftKey)
        }
        viewModel.saveCurrentDraft()
        if !disappearDraftKey.isEmpty {
            RoamingDraftSyncManager.shared.flushDraftNow(localKey: disappearDraftKey)
        }

        // Record subpage scroll-preservation in non-observed storage synchronously so rapid subpage
        // round-trips preserve scroll position without mutating SwiftUI `@State` during pop transitions.
        let wasPoppingBack = isPoppingBack
        let keepScrollOnSubpage = hasInitiallyAligned && !isSplitDetail && !wasPoppingBack && isStillActiveHUD
        let activeHUD = scrollHUD
        activeHUD.pendingPreserveScrollOnReturn = keepScrollOnSubpage
        activeHUD.viewLifecycleEpoch &+= 1
        let disappearEpoch = activeHUD.viewLifecycleEpoch

        // Defer @State and toolbar-observed scrollHUD resets past the full ~350ms UIKit pop animation
        // (and skip dead-view @State writes when popping back) so ChatView's `.toolbar` / Liquid Glass
        // `glassEffect()` and NavigationRequestObserver never re-enter mid-transition.
        if !wasPoppingBack {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.42) {
                guard activeHUD.viewLifecycleEpoch == disappearEpoch else { return }
                if pendingExternalLink != nil { pendingExternalLink = nil }
                if isViewAppeared { isViewAppeared = false }
                if keepScrollOnSubpage {
                    if !preserveScrollOnReturn { preserveScrollOnReturn = true }
                } else {
                    if hasInitiallyAligned { hasInitiallyAligned = false }
                    if currentViewportHeight != 0 { currentViewportHeight = 0 }
                }
                if activeHUD.isUserDragging { activeHUD.isUserDragging = false }
                if activeHUD.isScrollMoving { activeHUD.isScrollMoving = false }
                if activeHUD.lastKeyboardOverlapHeight != 0 { activeHUD.lastKeyboardOverlapHeight = 0 }
                if activeTurnJumpTask != nil { activeTurnJumpTask = nil }
                if jumpTransitionDimmed { jumpTransitionDimmed = false }
                if jumpingToTurnIndex != nil { jumpingToTurnIndex = nil }
                if autoFocusTask != nil { autoFocusTask = nil }
                if pendingLaunchActionTask != nil { pendingLaunchActionTask = nil }
                if modelLongPressTipTask != nil { modelLongPressTipTask = nil }
                if showModelLongPressTip { showModelLongPressTip = false }
                if favoriteModelsTipTask != nil { favoriteModelsTipTask = nil }
                if showFavoriteModelsTip { showFavoriteModelsTip = false }
                if toolsPermissionTipTask != nil { toolsPermissionTipTask = nil }
                if showToolsPermissionTip { showToolsPermissionTip = false }
            }
        }

        let activeVM = viewModel
        let voice = voiceCall
        let graceNs: UInt64 = activeVM.hasPendingOrInFlightSend ? 4_000_000_000 : 250_000_000
        sessionStore.markUnmounted(sessionKey: sessionKey, viewModel: activeVM, graceNanoseconds: graceNs) {
            if !keepScrollOnSubpage {
                activeHUD.resetForUnmount()
            }
            if voice.isInCall {
                voice.endCall()
            }
            activeVM.saveCurrentDraft()
            activeVM.disconnectStream()
        }
    }
}

private struct ChatPermissionAlertsModifier: ViewModifier {
    @Binding var showCameraUnavailableAlert: Bool
    @Binding var showCameraPermissionAlert: Bool
    @Binding var showMicrophonePermissionAlert: Bool
    @Binding var showOtherSessionRecordingAlert: Bool
    let audioRecorder: AudioRecorderManager

    func body(content: Content) -> some View {
        content
            .alert("无法使用相机", isPresented: $showCameraUnavailableAlert) {
                Button("好", role: .cancel) {}
            } message: {
                Text("当前设备或模拟器未检测到可用相机。")
            }
            .alert("需要相机权限", isPresented: $showCameraPermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 Multigravity 访问相机以拍照。")
            }
            .alert("需要麦克风权限", isPresented: $showMicrophonePermissionAlert) {
                Button("前往设置") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("请在系统设置中允许 Multigravity 访问麦克风以录制语音。")
            }
            .alert("已有会话正在录音", isPresented: $showOtherSessionRecordingAlert) {
                Button("前往该会话") {
                    let targetId = audioRecorder.currentCascadeId
                    if !targetId.isEmpty, let url = URL(string: "antigravity://cascade/\(targetId)") {
                        UIApplication.shared.open(url)
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("当前已有另一个会话正在使用麦克风录音，请先结束该录音后再开启新录音。")
            }
    }
}


// MARK: - iPad split view support

private struct SplitDetailKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    /// True when the chat is shown in the detail column of the iPad split view.
    var isSplitDetail: Bool {
        get { self[SplitDetailKey.self] }
        set { self[SplitDetailKey.self] = newValue }
    }
}

/// Maximum width of chat content on wide screens (keeps lines readable, like Messages / Notes on iPad).
let chatReadableMaxWidth: CGFloat = 820

extension View {
    /// Caps the content at the readable chat width and centers it (no-op on compact widths).
    @ViewBuilder
    func readableChatWidth(_ enabled: Bool) -> some View {
        if enabled {
            self
                .frame(maxWidth: chatReadableMaxWidth)
                .frame(maxWidth: .infinity)
        } else {
            self
        }
    }
}

private nonisolated struct ChatOuterSafeAreaGeometry: Equatable, Sendable {
    let width: CGFloat
    let height: CGFloat
    let proxyBottomSafeArea: CGFloat
}

/// Shared bottom bar spacing rules aligned with native iOS 27 Messages (~22pt on curved/home-indicator
/// edges when resting, tightening to 12pt above a docked keyboard or on flat zero-safe-area windows).
enum ChatBottomBarLayout {
    static let restingSafeAreaPadding: CGFloat = 22
    static let compactPadding: CGFloat = 12

    @MainActor
    static func initialWindowBottomSafeArea() -> CGFloat {
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        let keyWindow = windows.first(where: \.isKeyWindow) ?? windows.first
        return (keyWindow?.safeAreaInsets.bottom ?? 0).rounded()
    }

    /// `Color.clear` inside a safe-area-bounded `ZStack` reports `proxy.safeAreaInsets.bottom == 0`
    /// even on Face ID iPhones because it does not overlap the bottom container safe area.
    /// Fall back to the active window's hardware bottom safe area inset so the resting bottom bar
    /// padding stays at `restingSafeAreaPadding` (22pt) instead of dropping to `compactPadding` (12pt).
    static func resolvedOuterBottomSafeArea(
        proxyBottomSafeArea: CGFloat,
        windowBottomSafeArea: CGFloat
    ) -> CGFloat {
        if proxyBottomSafeArea > 0 {
            return proxyBottomSafeArea
        }
        return max(0, windowBottomSafeArea)
    }

    static func bottomPadding(outerBottomSafeArea: CGFloat, isDockedKeyboardVisible: Bool) -> CGFloat {
        if isDockedKeyboardVisible {
            return compactPadding
        }
        return (outerBottomSafeArea > 0 && outerBottomSafeArea < 50)
            ? restingSafeAreaPadding
            : compactPadding
    }

    struct KeyboardFrameInfo {
        let overlapHeight: CGFloat
        let isDocked: Bool
        let duration: Double
        let animationOptions: UIView.AnimationOptions
    }

    @MainActor
    static func keyboardFrameInfo(from notification: Notification) -> KeyboardFrameInfo {
        let duration = max(0, (notification.userInfo?[UIResponder.keyboardAnimationDurationUserInfoKey] as? Double) ?? 0.25)
        let rawCurve = (notification.userInfo?[UIResponder.keyboardAnimationCurveUserInfoKey] as? UInt) ?? 7
        let animationOptions = UIView.AnimationOptions(rawValue: rawCurve << 16)
        guard let endFrame = notification.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect,
              endFrame.height > 1 else {
            return KeyboardFrameInfo(
                overlapHeight: 0,
                isDocked: false,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let windows = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
        guard let window = windows.first(where: \.isKeyWindow) ?? windows.first else {
            return KeyboardFrameInfo(
                overlapHeight: endFrame.height,
                isDocked: endFrame.height > 20,
                duration: duration,
                animationOptions: animationOptions
            )
        }
        let frameInWindow = window.convert(endFrame, from: nil)
        let overlap = window.bounds.intersection(frameInWindow)
        let overlapHeight = overlap.isNull ? 0 : max(0, overlap.height)
        let isDocked = overlapHeight > 20
            && abs(overlap.maxY - window.bounds.maxY) < 4
            && overlap.width >= window.bounds.width * 0.5
        return KeyboardFrameInfo(
            overlapHeight: overlapHeight,
            isDocked: isDocked,
            duration: duration,
            animationOptions: animationOptions
        )
    }

    @MainActor
    static func isKeyboardDocked(from notification: Notification) -> Bool {
        keyboardFrameInfo(from: notification).isDocked
    }
}

struct ContextRingCapsuleView: View {
    let meter: ContextMeterItem
    let isRunning: Bool
    var hasPendingInteraction: Bool = false
    let onTap: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.colorScheme) private var colorScheme

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var shouldPulse: Bool {
        !reduceMotion && isRunning && (meter.isOverflow == true || clampedPct >= 90)
    }

    private var ringColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 {
            return colorScheme == .light ? Color(red: 0.78, green: 0.12, blue: 0.12) : .red
        }
        if clampedPct >= 70 || hasCacheWarning {
            return colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
        }
        return colorScheme == .light ? Color(red: 0.08, green: 0.52, blue: 0.22) : .green
    }

    private var accentWarningColor: Color {
        colorScheme == .light ? Color(red: 0.76, green: 0.38, blue: 0.0) : .orange
    }

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 4) {
                ZStack {
                    Circle()
                        .stroke(ringColor.opacity(colorScheme == .light ? 0.26 : 0.22), lineWidth: 2)
                    Circle()
                        .trim(from: 0, to: clampedPct / 100.0)
                        .stroke(ringColor, style: StrokeStyle(lineWidth: 2, lineCap: .round))
                        .rotationEffect(.degrees(-90))
                }
                .frame(width: 12, height: 12)

                Text("\(Int(clampedPct))%")
                    .font(.system(size: 10, weight: .bold, design: .monospaced))
                    .monospacedDigit()
                    .foregroundColor(ringColor)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)

                if meter.isCacheMissStreak {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 8.5, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                } else if staleIdleMinutes != nil {
                    Image(systemName: "snowflake")
                        .font(.system(size: 8.5, weight: .semibold))
                        .foregroundColor(accentWarningColor)
                }

                if let tps = meter.tokensPerSecond, tps > 0.1,
                   (isRunning || (meter.streamingDurationSec ?? 0) > 0) {
                    HStack(spacing: 1) {
                        Image(systemName: "bolt.fill")
                            .font(.system(size: 8.5))
                            .foregroundColor(accentWarningColor)
                        Text(String(format: "%.0f t/s", tps))
                            .font(.system(size: 10, weight: .semibold, design: .monospaced))
                            .monospacedDigit()
                            .foregroundColor(colorScheme == .light ? .primary.opacity(0.75) : .secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                }
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 1.5)
            .background(ringColor.opacity(colorScheme == .light ? 0.14 : 0.12))
            .overlay(
                Capsule().stroke(ringColor.opacity(colorScheme == .light ? 0.42 : 0.35), lineWidth: 0.6)
            )
            .clipShape(Capsule())
            .pulsingOpacity(isActive: shouldPulse, minOpacity: 0.55, period: 1.4)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "上下文占用 \(Int(clampedPct))%，点击查看详情与压缩", locale: AppUILanguage.westernDigitLocale))
    }
}

/// 客户端风格的上下收缩双箭头图标（一键压缩）
public struct CompactChevronsIcon: View {
    var size: CGFloat = 8
    var weight: Font.Weight = .bold

    public init(size: CGFloat = 8, weight: Font.Weight = .bold) {
        self.size = size
        self.weight = weight
    }

    public var body: some View {
        VStack(spacing: 1.5) {
            Image(systemName: "chevron.down")
                .font(.system(size: size, weight: weight))
            Image(systemName: "chevron.up")
                .font(.system(size: size, weight: weight))
        }
    }
}

struct ContextAuditSheetView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var isBreakdownExpanded: Bool = false
    @State private var collapsedDetentHeight: CGFloat
    @State private var selectedDetent: PresentationDetent
    let meter: ContextMeterItem
    var configuredModelName: String? = nil
    var isRunning: Bool = false
    var hasPendingInteraction: Bool = false
    let canCompact: Bool
    let onCompact: () -> Void
    let onStartNewSession: () -> Void
    var onJumpToMessage: ((String) -> Void)? = nil

    init(
        meter: ContextMeterItem,
        configuredModelName: String? = nil,
        isRunning: Bool = false,
        hasPendingInteraction: Bool = false,
        canCompact: Bool,
        onCompact: @escaping () -> Void,
        onStartNewSession: @escaping () -> Void,
        onJumpToMessage: ((String) -> Void)? = nil
    ) {
        self.meter = meter
        self.configuredModelName = configuredModelName
        self.isRunning = isRunning
        self.hasPendingInteraction = hasPendingInteraction
        self.canCompact = canCompact
        self.onCompact = onCompact
        self.onStartNewSession = onStartNewSession
        self.onJumpToMessage = onJumpToMessage
        let initialHeight = Self.estimatedCollapsedHeight(
            meter: meter,
            configuredModelName: configuredModelName,
            isRunning: isRunning,
            hasPendingInteraction: hasPendingInteraction
        )
        _collapsedDetentHeight = State(initialValue: initialHeight)
        _selectedDetent = State(initialValue: .height(initialHeight))
    }

    private static func hasBreakdownContent(_ breakdown: ContextBreakdownSummary?) -> Bool {
        guard let breakdown else { return false }
        return !(breakdown.categories ?? []).isEmpty || !(breakdown.topConsumers ?? []).isEmpty
    }

    private static func estimatedCollapsedHeight(
        meter: ContextMeterItem,
        configuredModelName: String?,
        isRunning: Bool,
        hasPendingInteraction: Bool
    ) -> CGFloat {
        let hasNotice = meter.hasCacheWarning(
            isRunning: isRunning,
            hasPendingInteraction: hasPendingInteraction
        ) || meter.isNearCompactionCeiling
        var height: CGFloat = 372
        if meter.formattedModelRoute(configuredModelName: configuredModelName) != nil { height += 26 }
        if meter.hasSessionTotals { height += 78 }
        if hasNotice { height += 88 }
        if hasBreakdownContent(meter.breakdown) { height += 68 }
        return height
    }

    private var breakdownExpandedBinding: Binding<Bool> {
        Binding(
            get: { isBreakdownExpanded },
            set: { newValue in
                withAnimation(.easeInOut(duration: 0.28)) {
                    isBreakdownExpanded = newValue
                    if newValue {
                        selectedDetent = .large
                    }
                }
            }
        )
    }

    private var clampedPct: Double {
        min(max(meter.percentage, 0), 100)
    }

    private var staleIdleMinutes: Int? {
        meter.staleIdleMinutes(isRunning: isRunning, hasPendingInteraction: hasPendingInteraction)
    }

    private var hasCacheWarning: Bool {
        meter.isCacheMissStreak || staleIdleMinutes != nil
    }

    private var accentColor: Color {
        if meter.isOverflow == true || clampedPct >= 90 { return .red }
        if clampedPct >= 70 || hasCacheWarning { return .orange }
        return .green
    }

    private var cacheHitDisplay: String {
        let base = AccountQuotaSheet.formatTokensCompact(meter.cacheReadTokens ?? 0)
        guard let rate = meter.effectiveCacheHitRate else { return base }
        return "\(base) (\(Int(rate.rounded()))%)"
    }

    private var sessionCacheHitDisplay: String {
        let base = AccountQuotaSheet.formatTokensCompact(meter.sessionCacheReadTokens ?? 0)
        guard let rate = meter.effectiveSessionCacheHitRate else { return base }
        return "\(base) (\(Int(rate.rounded()))%)"
    }

    private var sessionHeaderTitle: String {
        if let steps = meter.sessionSteps, steps > 0 {
            return String(localized: "本会话累计 · \(steps) 步", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "本会话累计")
    }

    private var sessionCostBadge: String? {
        guard let cost = meter.sessionCostUsd, cost >= 0.01 else { return nil }
        return String(format: "≈ $%.2f", cost)
    }

    private var cacheHitValueColor: Color {
        if meter.isCacheMissStreak {
            return .orange
        }
        if let rate = meter.effectiveCacheHitRate, meter.usedTokens >= 24_000, rate < 20 {
            return .orange
        }
        return .primary
    }

    private static func formatIdleDuration(_ minutes: Int) -> String {
        if minutes < 60 {
            return String(localized: "\(minutes) 分钟", locale: AppUILanguage.westernDigitLocale)
        }
        let hours = minutes / 60
        let rem = minutes % 60
        if rem == 0 {
            return String(localized: "\(hours) 小时", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "\(hours) 小时 \(rem) 分钟", locale: AppUILanguage.westernDigitLocale)
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 6) {
                            Text("实时上下文")
                                .font(.system(size: 17, weight: .bold))
                            if meter.compacted == true {
                                Text("已压缩")
                                    .font(.system(size: 10.5, weight: .semibold))
                                    .foregroundColor(.green)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.green.opacity(0.14))
                                    .clipShape(Capsule())
                            }
                        }
                        Text("\(AccountQuotaSheet.formatTokensCompact(meter.usedTokens)) / \(AccountQuotaSheet.formatTokensCompact(meter.maxTokens)) Tokens")
                            .font(.system(size: 12, design: .monospaced))
                            .monospacedDigit()
                            .foregroundColor(.secondary)
                        if let route = meter.formattedModelRoute(configuredModelName: configuredModelName) {
                            HStack(spacing: 4) {
                                Image(systemName: route.isRouted ? "arrow.triangle.branch" : "cpu")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(route.text)
                                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .foregroundColor(route.isRouted ? .indigo : .secondary)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(route.isRouted ? Color.indigo.opacity(0.12) : Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                            .padding(.top, 2)
                        }
                    }
                    Spacer()
                    Text(String(format: "%.1f%%", clampedPct))
                        .font(.system(size: 14, weight: .bold, design: .monospaced))
                        .monospacedDigit()
                        .foregroundColor(accentColor)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 4)
                        .background(accentColor.opacity(0.14))
                        .clipShape(Capsule())
                }

                ProgressView(value: clampedPct, total: 100)
                    .tint(accentColor)

                let secUnit = (AppUILanguage.current == .ru || AppUILanguage.current == .uk) ? " с" : "s"
                HStack(spacing: 8) {
                    auditTile(title: String(localized: "输出速度"), value: (meter.tokensPerSecond ?? 0) > 0 ? String(format: "%.1f t/s", meter.tokensPerSecond ?? 0) : "--")
                    auditTile(title: String(localized: "首字延迟 (TTFT)"), value: (meter.timeToFirstTokenSec ?? 0) > 0 ? String(format: "%.2f%@", meter.timeToFirstTokenSec ?? 0, secUnit) : "--")
                    auditTile(title: String(localized: "流式耗时"), value: (meter.streamingDurationSec ?? 0) > 0 ? String(format: "%.1f%@", meter.streamingDurationSec ?? 0, secUnit) : "--")
                }

                VStack(alignment: .leading, spacing: 8) {
                    Text("最近一步 Token 构成")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(.secondary)
                    HStack {
                        auditCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(meter.inputTokens ?? 0))
                        Spacer()
                        auditCell(String(localized: "Cache Hit"), cacheHitDisplay, valueColor: cacheHitValueColor)
                        Spacer()
                        auditCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(meter.outputTokens ?? 0))
                        Spacer()
                        auditCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(meter.thinkingTokens ?? 0))
                    }

                    if meter.hasSessionTotals {
                        Divider()
                            .padding(.vertical, 2)
                        HStack(spacing: 6) {
                            Text(sessionHeaderTitle)
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                            Spacer(minLength: 4)
                            if let costText = sessionCostBadge {
                                Text(costText)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                            }
                        }
                        HStack {
                            auditCell(String(localized: "Input"), AccountQuotaSheet.formatTokensCompact(meter.sessionInputTokens ?? 0))
                            Spacer()
                            auditCell(String(localized: "Cache Hit"), sessionCacheHitDisplay)
                            Spacer()
                            auditCell(String(localized: "Output"), AccountQuotaSheet.formatTokensCompact(meter.sessionOutputTokens ?? 0))
                            Spacer()
                            auditCell(String(localized: "Thinking"), AccountQuotaSheet.formatTokensCompact(meter.sessionThinkingTokens ?? 0))
                        }
                        if (meter.subagentCount ?? 0) > 0 || (meter.subagentTotalTokens ?? 0) > 0 {
                            let subCnt = max(1, meter.subagentCount ?? 1)
                            let subTok = meter.subagentTotalTokens ?? 0
                            let mainTok = meter.mainSessionTotalTokens ?? max(0, (meter.sessionTotalTokens ?? 0) - subTok)
                            let mainSteps = meter.mainSessionSteps ?? 0
                            let subSteps = meter.subagentSteps ?? 0
                            VStack(spacing: 4) {
                                Divider()
                                    .padding(.vertical, 2)
                                HStack {
                                    Text(mainSteps > 0 ? String(localized: "主对话（\(mainSteps) 步）", locale: AppUILanguage.westernDigitLocale) : String(localized: "主对话"))
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Text(AccountQuotaSheet.formatTokensCompact(mainTok))
                                        .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
                                        .monospacedDigit()
                                }
                                HStack {
                                    Text(subSteps > 0 ? String(localized: "子智能体 ×\(subCnt)（\(subSteps) 步）", locale: AppUILanguage.westernDigitLocale) : String(localized: "子智能体 ×\(subCnt)", locale: AppUILanguage.westernDigitLocale))
                                        .font(.system(size: 11.5))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    Text(AccountQuotaSheet.formatTokensCompact(subTok))
                                        .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
                                        .monospacedDigit()
                                }
                            }
                        }
                    }
                }
                .padding(14)
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 12))

                if meter.isCacheMissStreak {
                    let streak = max(meter.cacheMissStreak ?? 2, 2)
                    let uncached = AccountQuotaSheet.formatTokensCompact(meter.cacheMissTokens ?? (meter.inputTokens ?? 0))
                    cacheNoticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        text: String(localized: "近 \(streak) 步均未命中缓存（累计重算 \(uncached)），可能正在加速消耗周额度，建议压缩或开启新会话。", locale: AppUILanguage.westernDigitLocale)
                    )
                } else if let idleMins = staleIdleMinutes {
                    let idleText = Self.formatIdleDuration(idleMins)
                    let usedText = AccountQuotaSheet.formatTokensCompact(meter.usedTokens)
                    cacheNoticeBanner(
                        icon: "snowflake",
                        text: String(localized: "已闲置 \(idleText)，约 \(usedText) 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。")
                    )
                } else if meter.isOverflow == true || clampedPct >= 95 {
                    let pctInt = Int(clampedPct.rounded())
                    cacheNoticeBanner(
                        icon: "exclamationmark.circle.fill",
                        text: String(localized: "上下文窗口已接近上限（\(pctInt)%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。", locale: AppUILanguage.westernDigitLocale)
                    )
                } else if clampedPct >= 75 {
                    let pctInt = Int(clampedPct.rounded())
                    cacheNoticeBanner(
                        icon: "arrow.down.right.and.arrow.up.left",
                        text: String(localized: "上下文已用 \(pctInt)%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。", locale: AppUILanguage.westernDigitLocale)
                    )
                }

                HStack(spacing: 10) {
                    if canCompact {
                        Button(action: {
                            dismiss()
                            onCompact()
                        }) {
                            HStack(spacing: 6) {
                                CompactChevronsIcon(size: 8, weight: .bold)
                                Text("一键压缩")
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.8)
                            }
                            .font(.system(size: 13, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.orange)
                    }
                    Button(action: {
                        dismiss()
                        onStartNewSession()
                    }) {
                        Label("开启新会话", systemImage: "plus.circle")
                            .font(.system(size: 13, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.8)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                    }
                    .buttonStyle(.bordered)
                }

                if let breakdown = meter.breakdown,
                   Self.hasBreakdownContent(breakdown) {
                    DisclosureGroup(isExpanded: breakdownExpandedBinding) {
                        VStack(alignment: .leading, spacing: 10) {
                            if let cats = breakdown.categories, !cats.isEmpty {
                                GeometryReader { geo in
                                    let gap: CGFloat = 2
                                    let usable = max(1, geo.size.width - gap * CGFloat(max(0, cats.count - 1)))
                                    HStack(spacing: gap) {
                                        ForEach(cats) { cat in
                                            RoundedRectangle(cornerRadius: 3, style: .continuous)
                                                .fill(Self.breakdownColor(for: cat.key))
                                                .frame(width: max(4, usable * CGFloat(cat.percent / 100.0)), height: 8)
                                        }
                                    }
                                }
                                .frame(height: 8)
                                .clipShape(Capsule())

                                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 6) {
                                    ForEach(cats) { cat in
                                        HStack(spacing: 5) {
                                            Circle()
                                                .fill(Self.breakdownColor(for: cat.key))
                                                .frame(width: 6, height: 6)
                                            Text(Self.breakdownLabel(for: cat.key))
                                                .font(.system(size: 11))
                                                .foregroundColor(.secondary)
                                            Spacer(minLength: 2)
                                            Text("\(AccountQuotaSheet.formatTokensCompact(cat.tokens)) (\(Int(cat.percent.rounded()))%)")
                                                .font(.system(size: 10.5, design: .monospaced))
                                                .monospacedDigit()
                                                .foregroundColor(.primary)
                                        }
                                    }
                                }
                            }

                            if let top = breakdown.topConsumers, !top.isEmpty {
                                Divider()
                                Text("占用最高步骤（前 \(top.count) 项）")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.secondary)
                                ForEach(top) { item in
                                    Button(action: {
                                        guard let msgId = item.messageId, !msgId.isEmpty else { return }
                                        dismiss()
                                        onJumpToMessage?(msgId)
                                    }) {
                                        HStack(spacing: 8) {
                                            Text("S\(item.stepIndex)")
                                                .font(.system(size: 10, weight: .semibold, design: .monospaced))
                                                .foregroundColor(.secondary)
                                                .padding(.horizontal, 5)
                                                .padding(.vertical, 2)
                                                .background(Color.primary.opacity(0.06))
                                                .clipShape(RoundedRectangle(cornerRadius: 4))
                                            Text(item.label)
                                                .font(.system(size: 12))
                                                .foregroundColor(.primary)
                                                .lineLimit(1)
                                                .truncationMode(.tail)
                                            Spacer(minLength: 4)
                                            Text("~\(AccountQuotaSheet.formatTokensCompact(item.tokens))")
                                                .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                                .monospacedDigit()
                                                .foregroundColor(.orange)
                                            if item.messageId != nil {
                                                Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                                    .font(.system(size: 10, weight: .semibold))
                                                    .foregroundColor(.secondary.opacity(0.6))
                                            }
                                        }
                                        .padding(.vertical, 3)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                        .padding(.top, 8)
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "chart.bar.xaxis")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundColor(.secondary)
                            Text("上下文占用分布")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundColor(.primary)
                            Spacer(minLength: 0)
                        }
                        .contentShape(Rectangle())
                    }
                    .padding(14)
                    .background(Color(uiColor: .secondarySystemGroupedBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 12))
                }
            }
            .padding(.horizontal, 20)
            .padding(.top, 52)
            .padding(.bottom, 28)
            .onGeometryChange(for: CGFloat.self) { proxy in
                ceil(proxy.size.height)
            } action: { newHeight in
                guard !isBreakdownExpanded, selectedDetent != .large, newHeight > 100 else { return }
                let target = max(newHeight, 280)
                guard abs(target - collapsedDetentHeight) >= 2 else { return }
                DispatchQueue.main.async {
                    guard !isBreakdownExpanded, selectedDetent != .large else { return }
                    if abs(target - collapsedDetentHeight) >= 2 {
                        collapsedDetentHeight = target
                        selectedDetent = .height(target)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(Color(uiColor: .systemGroupedBackground))
        .presentationDetents([.height(collapsedDetentHeight), .large], selection: $selectedDetent)
        .presentationDragIndicator(.visible)
    }

    private static func breakdownColor(for key: String) -> Color {
        switch key {
        case "tools": return .orange
        case "conversation": return .blue
        case "thinking": return .indigo
        default: return .secondary
        }
    }

    private static func breakdownLabel(for key: String) -> String {
        switch key {
        case "tools": return String(localized: "工具返回")
        case "conversation": return String(localized: "对话正文")
        case "thinking": return String(localized: "深度思考")
        default: return String(localized: "系统与附件")
        }
    }

    private func cacheNoticeBanner(icon: String, text: String) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.orange)
                .padding(.top, 1)
            Text(text)
                .font(.system(size: 12))
                .foregroundColor(.primary.opacity(0.88))
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Color.orange.opacity(0.11))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.orange.opacity(0.28), lineWidth: 0.7)
        )
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private func auditTile(title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title).font(.system(size: 10)).foregroundColor(.secondary).lineLimit(1)
            Text(value).font(.system(size: 14, weight: .bold, design: .monospaced)).lineLimit(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 10))
    }

    private func auditCell(_ label: String, _ value: String, valueColor: Color = .primary) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.system(size: 10)).foregroundColor(.secondary)
            Text(value)
                .font(.system(size: 13, weight: .semibold, design: .monospaced))
                .foregroundColor(valueColor)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
        }
    }
}

/// 顶栏右侧「概览」按钮视图：
/// 在 `TaskAssistMode.topBar` 下存在活跃终端/子智能体且未展开面板时，原地平滑切换为紧凑实心感计数徽标；
/// 空闲、已展开或 `floatingPill` 模式下维持原图标（+ 绿点）形态。
private struct ChatTopBarOverviewLabelView: View {
    let isExpanded: Bool
    let isTurboPermission: Bool
    let hasLiveHubActivity: Bool
    let showCompactLiveBadge: Bool
    let activeTasksCount: Int
    let totalActiveCount: Int

    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if showCompactLiveBadge {
            let tint: Color = isTurboPermission ? .orange : .green
            let contentColor: Color = isTurboPermission ? .orange : .primary
            HStack(spacing: 4) {
                Circle()
                    .fill(Color.green)
                    .frame(width: 6.5, height: 6.5)
                    .pulsingOpacity(isActive: !reduceMotion, minOpacity: 0.42, period: 1.8)
                Image(systemName: activeTasksCount > 0 ? "terminal" : "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(contentColor)
                Text("\(totalActiveCount)")
                    .font(.system(size: 11.5, weight: .bold).monospacedDigit())
                    .foregroundColor(contentColor)
                    .lineLimit(1)
            }
            .padding(.horizontal, 8)
            .frame(height: 28)
            .background(
                Capsule().fill(tint.opacity(colorScheme == .light ? 0.14 : 0.16))
            )
            .overlay(
                Capsule().strokeBorder(
                    tint.opacity(colorScheme == .light ? (isTurboPermission ? 0.46 : 0.40) : (isTurboPermission ? 0.42 : 0.36)),
                    lineWidth: 0.8
                )
            )
            .fixedSize()
        } else {
            ZStack(alignment: .topTrailing) {
                Image(systemName: isExpanded ? "sidebar.trailing" : (isTurboPermission ? "bolt.shield.fill" : "sidebar.trailing"))
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(isExpanded ? .accentColor : (isTurboPermission ? .orange : .primary))
                    .frame(width: 28, height: 28)
                if hasLiveHubActivity && !isExpanded {
                    Circle()
                        .fill(Color.green)
                        .frame(width: 7, height: 7)
                        .overlay(
                            Circle().stroke(Color(uiColor: .systemBackground), lineWidth: 1.4)
                        )
                        .offset(x: 1, y: 2)
                }
            }
        }
    }
}

/// Clamps the principal toolbar item's measured & placed width to `maxWidth` even when UIKit
/// re-measures `UIKitBarItemHost` with an `.unspecified` (`nil`) or `.infinity` width proposal
/// (e.g. after a cancelled interactive swipe-back, foreground resume, or dynamic title/subtitle
/// intrinsic-size invalidation on iOS 26/27). Prevents long single-line titles from reporting an
/// unclamped `idealWidth` that overflows behind the trailing bar button and off the screen edge,
/// while still filling finite bar-slot proposals so short titles stay centered.
private struct ClampedPrincipalLayout: Layout {
    let maxWidth: CGFloat

    private func clampedCap(for proposal: ProposedViewSize) -> CGFloat {
        let hardMax = (maxWidth.isFinite && maxWidth > 0) ? maxWidth : 240
        if let proposed = proposal.width, proposed.isFinite {
            return max(0, min(proposed, hardMax))
        }
        return hardMax
    }

    func sizeThatFits(
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) -> CGSize {
        let cap = clampedCap(for: proposal)
        guard let child = subviews.first else {
            return CGSize(width: cap, height: proposal.height ?? 0)
        }
        let childSize = child.sizeThatFits(ProposedViewSize(width: cap, height: proposal.height))
        let width: CGFloat
        if proposal.width == nil {
            width = min(childSize.width, cap)
        } else {
            width = cap
        }
        return CGSize(width: width, height: childSize.height)
    }

    func placeSubviews(
        in bounds: CGRect,
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) {
        guard let child = subviews.first else { return }
        let hardMax = (maxWidth.isFinite && maxWidth > 0) ? maxWidth : 240
        let cap = max(0, min(bounds.width, hardMax))
        child.place(
            at: CGPoint(x: bounds.midX, y: bounds.midY),
            anchor: .center,
            proposal: ProposedViewSize(width: cap, height: bounds.height)
        )
    }
}

/// 独立观察 `scrollHUD.currentVisibleTurnIndex` 的顶部导航栏标题组件，
/// 避免滚动切换可见轮次时触发 `ChatView.body` 与整条消息列表重新求值。
private struct ChatToolbarPrincipalView: View {
    let viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let containerWidth: CGFloat
    let isOverviewHubExpanded: Bool
    let onOpenNavigator: () -> Void
    let onOpenContextAudit: () -> Void
    @State private var settings = AppSettings.shared

    private var hasCompactTrailingBadge: Bool {
        settings.useFloatingOverviewHub
            && settings.taskAssistMode == .topBar
            && !isOverviewHubExpanded
            && (!viewModel.runningTasks.isEmpty || viewModel.subagents.contains(where: \.isRunning))
    }

    private var maxPrincipalWidth: CGFloat {
        let baseWidth = containerWidth > 0 ? containerWidth : Self.initialFallbackContainerWidth()
        // Reserve room for leading back/sidebar (~72pt) and trailing button (~72pt normal,
        // ~104pt when compact live task badge pill is shown) so unclamped UIKit `.principal`
        // re-measurement on iOS 26/27 can never run under the trailing control.
        let horizontalReserve: CGFloat = hasCompactTrailingBadge ? 176 : 144
        return max(120, floor(baseWidth - horizontalReserve))
    }

    @MainActor
    private static func initialFallbackContainerWidth() -> CGFloat {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let window = scenes
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)
            ?? scenes.flatMap(\.windows).first(where: \.isKeyWindow)
        guard let window else { return 390 }
        let usable = window.bounds.width - window.safeAreaInsets.left - window.safeAreaInsets.right
        return usable > 0 ? usable.rounded() : 390
    }

    var body: some View {
        // Bound both `idealWidth` (`.unspecified`) and `maxWidth` to the actual available slot
        // between leading/trailing bar items: on iOS 26/27, UIKit can re-measure `UIKitBarItemHost`
        // at its `idealWidth` without clamping (after cancelled swipe-back, foreground resume, or
        // dynamic title/subtitle updates), causing long unwrapped single-line titles to overflow
        // behind the trailing button and push the centered subtitle off-center.
        ClampedPrincipalLayout(maxWidth: maxPrincipalWidth) {
            principalContent
        }
        .clipped()
    }

    @ViewBuilder
    private var principalContent: some View {
        let isRunning = viewModel.isRunning || viewModel.isAwaitingResponse
        let hasPending = viewModel.pendingInteraction != nil || viewModel.canProceed
        if let origin = viewModel.branchOrigin, origin.isSideQuestion {
            VStack(spacing: 2) {
                Text(viewModel.currentTitle)
                    .font(.system(size: 14.5, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                HStack(spacing: 8) {
                    Button {
                        if !origin.parentCascadeId.isEmpty {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            NotificationCenter.default.post(name: .openConversationById, object: origin.parentCascadeId)
                        }
                    } label: {
                        let parentLabel: String = {
                            if let pTitle = origin.parentTitle?.trimmingCharacters(in: .whitespacesAndNewlines), !pTitle.isEmpty {
                                return String(localized: "主对话 · \(pTitle)")
                            }
                            return String(localized: "旁路提问 · 回主会话")
                        }()
                        HStack(spacing: 3) {
                            Image(systemName: "arrow.uturn.backward")
                                .font(.system(size: 9, weight: .semibold))
                            Text(parentLabel)
                                .font(.system(size: 10, weight: .semibold))
                                .lineLimit(1)
                                .truncationMode(.tail)
                                .minimumScaleFactor(0.85)
                        }
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.11))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)

                    if let meter = viewModel.contextMeter,
                       settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                        ContextRingCapsuleView(
                            meter: meter,
                            isRunning: isRunning,
                            hasPendingInteraction: hasPending
                        ) {
                            onOpenContextAudit()
                        }
                        .layoutPriority(1)
                    }
                }
            }
        } else if viewModel.turnsCount >= 2 {
            VStack(spacing: 2) {
                Button(action: onOpenNavigator) {
                    Text(viewModel.currentTitle)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                }
                .buttonStyle(.plain)

                HStack(spacing: 10) {
                    Button(action: onOpenNavigator) {
                        HStack(spacing: 3) {
                            Text("第 \(scrollHUD.currentVisibleTurnIndex)/\(viewModel.turnsCount) 轮")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundColor(.indigo)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 7.5, weight: .bold))
                                .foregroundColor(.indigo.opacity(0.8))
                        }
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.09))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("当前第 \(scrollHUD.currentVisibleTurnIndex) 轮，共 \(viewModel.turnsCount) 轮，点击打开步骤大纲")

                    if let meter = viewModel.contextMeter,
                       settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                        ContextRingCapsuleView(
                            meter: meter,
                            isRunning: isRunning,
                            hasPendingInteraction: hasPending
                        ) {
                            onOpenContextAudit()
                        }
                    }
                }
            }
        } else {
            VStack(spacing: 2) {
                Text(viewModel.currentTitle)
                    .font(.system(size: 15.5, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                if let meter = viewModel.contextMeter,
                   settings.shouldShowContextMeter(meter, isRunning: isRunning, hasPendingInteraction: hasPending) {
                    ContextRingCapsuleView(
                        meter: meter,
                        isRunning: isRunning,
                        hasPendingInteraction: hasPending
                    ) {
                        onOpenContextAudit()
                    }
                }
            }
        }
    }
}
