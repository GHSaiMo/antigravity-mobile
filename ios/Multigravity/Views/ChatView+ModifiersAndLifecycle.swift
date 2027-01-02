import Foundation
import SwiftUI
import UIKit
import PhotosUI
import AVFoundation

extension ChatView {
    func makeCoreLifecycleModifier() -> ChatCoreLifecycleModifier {
        ChatCoreLifecycleModifier(
            viewModel: viewModel,
            expandedComposerState: expandedComposerState,
            modelPickerState: modelPickerState,
            permissionPickerState: permissionPickerState,
            workflowPickerState: workflowPickerState,
            commitPickerState: commitPickerState,
            sendPickerState: sendPickerState,
            audioRecorder: audioRecorder,
            voiceCall: voiceCall,
            isSplitDetail: isSplitDetail,
            isInputFocused: isInputFocused,
            showVoiceTroubleshootBubble: showVoiceTroubleshootBubble,
            onPushTransitionComplete: { handlePushTransitionComplete() },
            onRequestSafePop: { handleBackButtonTap(trigger: "swipe") },
            onConsumeSharedFiles: { consumeSharedFiles() },
            onAppearAction: { handleViewAppear() },
            onInitialTask: { await runInitialChatTask() },
            onPermissionPresetDidChange: { notif in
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
            },
            onBtwInsertedIntoParentDraft: { notif in
                guard let info = notif.userInfo,
                      let targetId = info["cascadeId"] as? String,
                      targetId == viewModel.cascadeId,
                      let merged = info["text"] as? String else { return }
                viewModel.inputText = merged
                viewModel.focusInputTrigger &+= 1
            },
            onCascadeIdChange: { oldId, newId in
                showSharedBranchContext = false
                showPromoteSideQuestionDialog = false
                pendingExternalLink = nil
                expandedComposerState.dismiss(animated: false)
                if isViewAppeared && !viewModel.isSideQuestionSession {
                    ActivityManager.shared.setViewedConversation(sessionKey: sessionKey, cascadeId: newId)
                }
                if !oldId.isEmpty {
                    RoamingDraftSyncManager.shared.flushDraftNow(localKey: oldId)
                }
                if isInputFocused {
                    RoamingDraftSyncManager.shared.setFocused(localKey: viewModel.draftKey)
                }
            },
            onInputFocusedChange: { focused in
                if focused {
                    RoamingDraftSyncManager.shared.setFocused(localKey: viewModel.draftKey)
                } else {
                    RoamingDraftSyncManager.shared.clearFocus(localKey: viewModel.draftKey)
                }
            },
            onPendingInteractionChange: { hasPending in
                if hasPending {
                    expandedComposerState.dismiss(animated: false)
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            },
            onShowVoiceTroubleshootBubbleChange: { showing in
                if showing {
                    expandedComposerState.dismiss(animated: false)
                    isInputFocused = false
                    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                }
            },
            onAudioRecordingChange: { recording in
                if recording {
                    expandedComposerState.dismiss(animated: false)
                }
            },
            onScenePhaseChange: { newPhase in
                handleScenePhaseChange(newPhase)
            },
            onActivelyRunningChange: { wasRunning, isRunning in
                if wasRunning && !isRunning && isViewAppeared && scenePhase == .active {
                    syncConversationReadStateUpstream()
                }
            },
            onLiveActivityRecordingFinished: { notif in
                handleLiveActivityRecordingFinished(notif)
            },
            onDraftFileUploadDidUpdate: { notif in
                viewModel.handleBackgroundUploadUpdate(notification: notif)
            },
            onDisappearAction: {
                handleViewDisappear()
            },
            onVoiceCallStateChange: { newState in
                handleVoiceCallStateChange(newState)
            },
            onVoiceCallInCallChange: { wasInCall, inCall in
                if inCall {
                    showVoiceTroubleshootBubble = false
                    expandedComposerState.dismiss(animated: false)
                } else if wasInCall {
                    Task { await viewModel.refreshAfterVoiceCall() }
                }
            },
            onActiveModelChange: {
                if voiceCall.isInCall {
                    voiceCall.updatePlanModel(viewModel.activeModel)
                }
            }
        )
    }

    func makeBubblePresentationModifier() -> ChatBubblePresentationModifier {
        ChatBubblePresentationModifier(
            viewModel: viewModel,
            previewBubbleGallery: $previewBubbleGallery,
            previewVideoItem: $previewVideoItem,
            bubbleShareCardPresentation: $bubbleShareCardPresentation,
            bubbleTextSelectionPresentation: $bubbleTextSelectionPresentation,
            selectedGitHubPRItem: $selectedGitHubPRItem,
            onDismissTextSelection: {
                guard shouldFocusInputAfterTextSelectionDismiss else { return }
                shouldFocusInputAfterTextSelectionDismiss = false
                guard viewModel.pendingInteraction == nil else { return }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                    isInputFocused = true
                }
            },
            onQuoteFromTextSelection: { snippet in
                preserveScrollOnReturn = true
                viewModel.addQuote(snippet)
                shouldFocusInputAfterTextSelectionDismiss = true
            },
            onSideQuestionFromTextSelection: { stepIdx, snippet in
                preserveScrollOnReturn = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                    btwSheetPresentation = BtwSheetPresentation(
                        anchorStepIndex: stepIdx,
                        anchorPreview: snippet,
                        selectedQuote: snippet
                    )
                }
            },
            onOpenURL: { url in
                handleURLTap(url)
            }
        )
    }

    @ViewBuilder
    var modelChipDiscoveryTooltipOverlay: some View {
        if (showModelLongPressTip || showFavoriteModelsTip),
           !modelPickerState.isPresented,
           modelDiscoveryTooltipAnchor.width > 0 {
            let containerW: CGFloat = modelPickerState.containerSize.width > 0 ? modelPickerState.containerSize.width : 390
            let anchor = modelDiscoveryTooltipAnchor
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
                .environment(\.layoutDirection, AppSettings.shared.isRTLLanguage ? .rightToLeft : .leftToRight)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .offset(x: anchorX, y: bubbleY)
                .environment(\.layoutDirection, .leftToRight)
                .transition(.asymmetric(
                    insertion: .scale(scale: 0.88, anchor: .bottomLeading).combined(with: .opacity),
                    removal: .opacity
                ))
                .zIndex(450)
            }
        }
    }

    func makeDiscoveryTooltipModifier() -> ChatDiscoveryTooltipModifier {
        ChatDiscoveryTooltipModifier(
            viewModel: viewModel,
            modelPickerState: modelPickerState,
            showAttachmentSheet: showAttachmentSheet,
            isOverviewHubExpanded: isOverviewHubExpanded,
            showSettingsSheet: showSettingsSheet,
            onModelPickerPresentedChange: { presented in
                if presented {
                    markModelLongPressTipSeen()
                    dismissFavoriteModelsTip()
                }
            },
            onCatalogLiveChange: { isLive in
                if isLive {
                    scheduleFavoriteModelsTipIfNeeded()
                }
            },
            onCatalogChange: {
                viewModel.revalidateActiveModelAgainstCatalog()
            },
            onSuggestedResponsesChange: {
                if hasVisibleSuggestedResponsesNow {
                    dismissModelLongPressTip()
                    dismissFavoriteModelsTip()
                } else {
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                }
            },
            onDismissedPredictedSuggestionChange: {
                if !hasVisibleSuggestedResponsesNow {
                    scheduleModelLongPressTipIfNeeded()
                    scheduleFavoriteModelsTipIfNeeded()
                }
            },
            onNoPendingInteractionChange: { noPending in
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
            },
            onDismissFavoriteModelsTip: {
                dismissFavoriteModelsTip()
            }
        )
    }

    func makePrimarySheetsModifier() -> ChatPrimarySheetsModifier {
        let showClassicAttachmentSheet = Binding<Bool>(
            get: { showAttachmentSheet && !AppSettings.shared.useGlassAttachmentPopover },
            set: { newValue in
                if !AppSettings.shared.useGlassAttachmentPopover {
                    showAttachmentSheet = newValue
                }
            }
        )
        return ChatPrimarySheetsModifier(
            viewModel: viewModel,
            scrollHUD: scrollHUD,
            showClassicAttachmentSheet: showClassicAttachmentSheet,
            schedulePromptEditorTarget: $schedulePromptEditorTarget,
            schedulePromptQuotaReset: schedulePromptQuotaReset,
            showSendScheduledNowConfirmAlert: $showSendScheduledNowConfirmAlert,
            scheduledItemToSendNow: $scheduledItemToSendNow,
            isAttachmentNoticePresented: isAttachmentNoticePresented,
            pendingForkStepIndex: $pendingForkStepIndex,
            showPromoteSideQuestionDialog: $showPromoteSideQuestionDialog,
            canPromoteSideQuestionWithWorktree: canPromoteSideQuestionWithWorktree,
            isOversizedVideoAlertPresented: isOversizedVideoAlertPresented,
            oversizedVideoAlertMessage: oversizedVideoAlertMessage,
            isQuickLookPresented: isQuickLookPresented,
            isHtmlPreviewPresented: isHtmlPreviewPresented,
            showNavigatorSheet: $showNavigatorSheet,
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
            onOpenScheduleSend: {
                handleOpenSchedulePrompt(editing: nil)
            },
            onSelectTurn: { turn in
                jumpToTurn(turn)
            },
            onSelectMessage: { turn, messageId in
                jumpToMessage(in: turn, messageId: messageId)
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
                forceJumpToBottom()
            }
        )
    }

    func makeSecondarySheetsModifier() -> ChatSecondarySheetsModifier {
        ChatSecondarySheetsModifier(
            viewModel: viewModel,
            linkMonitor: linkMonitor,
            inAppBrowserItem: inAppBrowserItem,
            selectedGitHubPRItem: $selectedGitHubPRItem,
            pendingExternalLink: $pendingExternalLink,
            btwSheetPresentation: $btwSheetPresentation,
            showSettingsSheet: $showSettingsSheet,
            pendingAddGatewayAfterSettings: $pendingAddGatewayAfterSettings,
            showMcpSkillsSheet: $showMcpSkillsSheet,
            mcpSkillsInitialTabOverride: $mcpSkillsInitialTabOverride,
            showSwarmSheet: $showSwarmSheet,
            isSwarmBannerVisible: isShowingSwarmBanner,
            onToggleSwarmBanner: {
                if let brief = viewModel.swarmBrief {
                    toggleSwarmBannerVisibility(brief: brief, showToastOnHide: false)
                }
            },
            activeSidecarLaunch: $activeSidecarLaunch,
            activeDevPreviewLaunch: $activeDevPreviewLaunch,
            hostBrowserTakeoverURL: $hostBrowserTakeoverURL,
            showContextAuditSheet: $showContextAuditSheet,
            onOpenInDefaultBrowser: { url in
                openExternalWebURLInDefaultBrowser(url)
            },
            onPreviewInApp: { url in
                if let launch = DevPreviewURLBuilder.buildLaunch(from: url) {
                    activeDevPreviewLaunch = launch
                } else {
                    openExternalWebURLDirectly(url)
                }
            },
            onAddElementQuote: { snippet, focusDelay in
                preserveScrollOnReturn = true
                viewModel.addQuote(snippet)
                DispatchQueue.main.asyncAfter(deadline: .now() + focusDelay) {
                    viewModel.focusInputTrigger &+= 1
                }
                CopiedHUD.show(String(localized: "已添加网页元素到对话"))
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

    func makeCaptureAndConfirmAlertsModifier() -> ChatCaptureAndConfirmAlertsModifier {
        ChatCaptureAndConfirmAlertsModifier(
            viewModel: viewModel,
            audioRecorder: audioRecorder,
            showCameraPicker: $showCameraPicker,
            showDocumentScanner: $showDocumentScanner,
            showCameraUnavailableAlert: $showCameraUnavailableAlert,
            showCameraPermissionAlert: $showCameraPermissionAlert,
            showMicrophonePermissionAlert: $showMicrophonePermissionAlert,
            showOtherSessionRecordingAlert: $showOtherSessionRecordingAlert,
            showSendQueuedNowConfirmAlert: $showSendQueuedNowConfirmAlert,
            queuedItemToSendNow: $queuedItemToSendNow,
            pendingSendAllMergedConfirm: $pendingSendAllMergedConfirm,
            pendingForceImmediateDraftConfirm: $pendingForceImmediateDraftConfirm,
            showAutoPermissionConfirm: $showAutoPermissionConfirm,
            showStopTaskConfirmAlert: $showStopTaskConfirmAlert,
            onCaptureOverlayDismissed: { handleCaptureOverlayDismissed() },
            onCapturedImage: { img in handleCapturedImage(img) },
            onScannedImages: { imgs in handleScannedImages(imgs) },
            onPerformForceImmediateSend: {
                performSendNow(deliveryOverride: .immediate, skipBackgroundConfirm: true)
            },
            onDismissChatModals: { dismissChatModals() }
        )
    }

    func dismissChatModals() {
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
    
    func checkPendingLiveRecording() {
        if let pending = audioRecorder.pendingLiveRecording, pending.cascadeId == viewModel.draftKey {
            audioRecorder.pendingLiveRecording = nil
            viewModel.addFiles(from: [pending.url]) { didAdd in
                viewModel.saveCurrentDraft()
                if pending.sendImmediately && didAdd {
                    sendRecordedAudioWhenReady()
                }
            }
        }
    }

    func handleScenePhaseChange(_ newPhase: ScenePhase) {
        if newPhase == .active {
            if !viewModel.cascadeId.isEmpty {
                PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId, approvalOnly: true)
            }
            if isViewAppeared {
                if !viewModel.isSideQuestionSession {
                    ActivityManager.shared.setViewedConversation(sessionKey: sessionKey, cascadeId: viewModel.cascadeId)
                }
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

    func handleLiveActivityRecordingFinished(_ notif: Notification) {
        guard let userInfo = notif.userInfo,
              let targetCascadeId = userInfo["cascadeId"] as? String,
              targetCascadeId == viewModel.draftKey,
              let fileURL = userInfo["url"] as? URL else { return }
        
        audioRecorder.pendingLiveRecording = nil
        let sendImmediately = userInfo["sendImmediately"] as? Bool ?? false
        viewModel.addFiles(from: [fileURL]) { didAdd in
            viewModel.saveCurrentDraft()
            if sendImmediately && didAdd {
                sendRecordedAudioWhenReady()
            }
        }
    }

    func sendRecordedAudioWhenReady() {
        Task {
            for _ in 0..<100 {
                if viewModel.selectedFiles.allSatisfy({ $0.isUploaded }) { break }
                try? await Task.sleep(nanoseconds: 100_000_000)
            }
            handleSend()
        }
    }

    var isAttachmentNoticePresented: Binding<Bool> {
        Binding(
            get: { viewModel.attachmentNotice != nil },
            set: { if !$0 { viewModel.attachmentNotice = nil } }
        )
    }

    var isOversizedVideoAlertPresented: Binding<Bool> {
        Binding(
            get: { !viewModel.pendingOversizedVideos.isEmpty },
            set: { if !$0 { viewModel.dismissOversizedVideos() } }
        )
    }

    var oversizedVideoAlertMessage: String {
        guard let first = viewModel.pendingOversizedVideos.first else { return "" }
        let capMB = max(Int64(1), first.maxBytes / 1_048_576)
        let directMB = AttachmentRules.configuredMaxUploadMB
        let channelHint = (first.isRelay && directMB > Int(capMB))
            ? String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高支持 \(directMB)MB）。", locale: AppUILanguage.westernDigitLocale)
            : String(localized: "当前单文件上限 \(capMB)MB。", locale: AppUILanguage.westernDigitLocale)
        if viewModel.pendingOversizedVideos.count == 1 {
            let sizeStr = formatFileSize(first.sizeBytes)
            return "\(channelHint)\n\n" + String(localized: "「\(first.name)」(\(sizeStr)) 超出上限，是否自动压缩为 MP4 后上传？")
        }
        let count = viewModel.pendingOversizedVideos.count
        return "\(channelHint)\n\n" + String(localized: "已选的 \(count) 个视频超出上限，是否自动压缩为 MP4 后上传？", locale: AppUILanguage.westernDigitLocale)
    }

    var isQuickLookPresented: Binding<Bool> {
        Binding(
            get: { viewModel.quickLookURL != nil },
            set: { if !$0 { viewModel.closeQuickLook() } }
        )
    }

    var isHtmlPreviewPresented: Binding<Bool> {
        Binding(
            get: { viewModel.htmlPreviewURL != nil },
            set: { if !$0 { viewModel.closeHTMLPreview() } }
        )
    }

    var inAppBrowserItem: Binding<IdentifiableURL?> {
        Binding<IdentifiableURL?>(
            get: { viewModel.inAppBrowserURL.map { IdentifiableURL(url: $0) } },
            set: { _ in viewModel.closeInAppBrowser() }
        )
    }

    func handleViewAppear() {
        DiagnosticLogStore.shared.setCurrentScreen(viewModel.isDraftConversation ? "ChatDraft" : "Chat")
        ensureFreshVisitPrepared()
        sessionStore.markMounted(
            sessionKey: sessionKey,
            viewModel: viewModel,
            scrollHUD: scrollHUD
        )
        scrollHUD.viewLifecycleEpoch &+= 1
        scrollHUD.viewAppearTimestamp = CACurrentMediaTime()
        if isPoppingBack { isPoppingBack = false }
        scrollHUD.isPoppingBack = false
        if !isViewAppeared { isViewAppeared = true }
        if scrollHUD.pendingPreserveScrollOnReturn {
            scrollHUD.pendingPreserveScrollOnReturn = false
            if hasStartedInitialTask && !preserveScrollOnReturn { preserveScrollOnReturn = true }
        }
        if !viewModel.cascadeId.isEmpty {
            PushNotificationManager.shared.clearDeliveredNotifications(for: viewModel.cascadeId)
            if !viewModel.isSideQuestionSession {
                ActivityManager.shared.setViewedConversation(sessionKey: sessionKey, cascadeId: viewModel.cascadeId)
            }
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
            if AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive && viewModel.inputText.isEmpty {
                initialKeyboardLatch = false
            } else {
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
        }
        if !hasExpandedInitialMessageWindow && initialWindowExpandTask == nil {
            initialWindowExpandTask = Task { @MainActor in
                try? await Task.sleep(nanoseconds: 450_000_000)
                guard !Task.isCancelled else { return }
                expandInitialMessageWindowIfNeeded()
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
    var hasVisibleSuggestedResponsesNow: Bool {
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

    func scheduleModelLongPressTipIfNeeded() {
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
            let anchor = modelPickerState.currentAnchorRectInRoot()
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
            modelDiscoveryTooltipAnchor = anchor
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

    func openSettingsFromFavoriteModelsTip() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        DiscoveryTooltipStore.shared.markFavoriteModelsSettingUsed()
        dismissFavoriteModelsTip()
        isInputFocused = false
        showSettingsSheet = true
    }

    func scheduleFavoriteModelsTipIfNeeded() {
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
            let anchor = modelPickerState.currentAnchorRectInRoot()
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
            modelDiscoveryTooltipAnchor = anchor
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

    func dismissToolsPermissionTip() {
        toolsPermissionTipTask?.cancel()
        toolsPermissionTipTask = nil
        guard showToolsPermissionTip else { return }
        DiscoveryTooltipStore.shared.markChatToolsPermissionUsed()
        withAnimation(.easeOut(duration: 0.18)) {
            showToolsPermissionTip = false
        }
    }

    func scheduleToolsPermissionTipIfNeeded() {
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
    func handlePushTransitionComplete() {
        expandInitialMessageWindowIfNeeded(deferOneFrameForSplit: isSplitDetail)
        guard shouldAutoFocus, !hasAutoFocused, isViewAppeared, initialKeyboardLatch,
              viewModel.messages.isEmpty, viewModel.pendingInteraction == nil,
              !(AppSettings.shared.isWeChatHoldToTalkEnabled && AppSettings.shared.wechatVoiceBarActive && viewModel.inputText.isEmpty) else {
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

    func scheduleInitialLaunchAction(_ action: HomeScreenQuickAction.ChatLaunchAction) {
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
            case .dictate:
                isInputFocused = false
                handleStartDictation(source: .alwaysMic, isHoldToTalk: false, startLocked: true)
            }
        }
    }

    func handleCaptureOverlayDismissed() {
        guard shouldFocusInputAfterCaptureDismiss else { return }
        shouldFocusInputAfterCaptureDismiss = false
        shouldFocusInputAfterTextSelectionDismiss = false
        guard viewModel.pendingInteraction == nil else { return }
        hasAutoFocused = false
        scheduleAutoFocus(delay: 0.28)
    }

    func handleBackButtonTap(trigger: String = "button") {
        guard !isPoppingBack else { return }
        isPoppingBack = true
        scrollHUD.isPoppingBack = true
        scrollHUD.bottomPinner?.clearImmediateBottomSnap()
        scrollHUD.bottomPinner?.stopAllAnimations()
        autoFocusTask?.cancel()
        initialWindowExpandTask?.cancel()
        initialWindowExpandTask = nil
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
        let duoGuardOn = NavigationPopWorkaround.shouldDisableAnimatedPop(usesSplitLayout: splitDetail)
        DiagnosticLogStore.shared.record(
            tag: "Nav",
            message: "back trigger=\(trigger) route=\(popAction != nil ? "path" : "dismiss") duoGuard=\(duoGuardOn ? "on" : "off")"
        )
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
            scrollHUD.isPoppingBack = false
        }
    }

    func syncConversationReadStateUpstream() {
        let cid = viewModel.cascadeId
        guard !cid.isEmpty,
              !viewModel.isDraftConversation,
              !viewModel.isSubagentSession,
              !viewModel.isSideQuestionSession,
              !(initialConversation?.id == cid && initialConversation?.isSideQuestion == true),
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

    func handleViewDisappear() {
        ActivityManager.shared.clearViewedConversation(sessionKey: sessionKey)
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
        initialWindowExpandTask?.cancel()
        initialWindowExpandTask = nil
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
                _ = activeHUD.endGestureFreeze()
                activeHUD.pendingRefillCompensation = nil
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
        if wasPoppingBack && activeVM.messages.isEmpty && !activeVM.hasPendingOrInFlightSend {
            activeVM.cancelActiveLoadMessages()
        }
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

// MARK: - Concrete Non-Generic ViewModifiers for ChatView (Breaks Swift TypeDecoder Recursion Depth)

struct ChatRootPickersAndKeyboardModifier: ViewModifier {
    let copyToastMessage: String?
    let modelPickerState: ModelSlidePickerState
    let permissionPickerState: PermissionSlidePickerState
    let workflowPickerState: WorkflowSlidePickerState
    let commitPickerState: CommitSlidePickerState
    let sendPickerState: SendSlidePickerState
    let onKeyboardWillChangeFrame: (Notification) -> Void
    let onKeyboardWillHide: () -> Void
    let onSendPickerPresented: () -> Void

    func body(content: Content) -> some View {
        content
            .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copyToastMessage)
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
                onKeyboardWillChangeFrame(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
                onKeyboardWillHide()
            }
            .onChange(of: modelPickerState.isPresented) { _, presented in
                if presented {
                    if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                    if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                    if commitPickerState.isPresented { commitPickerState.dismiss() }
                    if sendPickerState.isPresented { sendPickerState.dismiss() }
                }
            }
            .onChange(of: permissionPickerState.isPresented) { _, presented in
                if presented {
                    if modelPickerState.isPresented { modelPickerState.dismiss() }
                    if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                    if commitPickerState.isPresented { commitPickerState.dismiss() }
                    if sendPickerState.isPresented { sendPickerState.dismiss() }
                }
            }
            .onChange(of: workflowPickerState.isPresented) { _, presented in
                if presented {
                    if modelPickerState.isPresented { modelPickerState.dismiss() }
                    if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                    if commitPickerState.isPresented { commitPickerState.dismiss() }
                    if sendPickerState.isPresented { sendPickerState.dismiss() }
                }
            }
            .onChange(of: commitPickerState.isPresented) { _, presented in
                if presented {
                    if modelPickerState.isPresented { modelPickerState.dismiss() }
                    if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                    if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                    if sendPickerState.isPresented { sendPickerState.dismiss() }
                }
            }
            .onChange(of: sendPickerState.isPresented) { _, presented in
                if presented {
                    if modelPickerState.isPresented { modelPickerState.dismiss() }
                    if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                    if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                    if commitPickerState.isPresented { commitPickerState.dismiss() }
                    onSendPickerPresented()
                }
            }
    }
}

struct ChatCoreLifecycleModifier: ViewModifier {
    @Environment(\.scenePhase) private var scenePhase
    let viewModel: ChatViewModel
    let expandedComposerState: ChatExpandedComposerState
    let modelPickerState: ModelSlidePickerState
    let permissionPickerState: PermissionSlidePickerState
    let workflowPickerState: WorkflowSlidePickerState
    let commitPickerState: CommitSlidePickerState
    let sendPickerState: SendSlidePickerState
    let audioRecorder: AudioRecorderManager
    let voiceCall: VoiceCallManager
    let isSplitDetail: Bool
    let isInputFocused: Bool
    let showVoiceTroubleshootBubble: Bool
    let onPushTransitionComplete: () -> Void
    let onRequestSafePop: () -> Void
    let onConsumeSharedFiles: () -> Void
    let onAppearAction: () -> Void
    let onInitialTask: () async -> Void
    let onPermissionPresetDidChange: (Notification) -> Void
    let onBtwInsertedIntoParentDraft: (Notification) -> Void
    let onCascadeIdChange: (String, String) -> Void
    let onInputFocusedChange: (Bool) -> Void
    let onPendingInteractionChange: (Bool) -> Void
    let onShowVoiceTroubleshootBubbleChange: (Bool) -> Void
    let onAudioRecordingChange: (Bool) -> Void
    let onScenePhaseChange: (ScenePhase) -> Void
    let onActivelyRunningChange: (Bool, Bool) -> Void
    let onLiveActivityRecordingFinished: (Notification) -> Void
    let onDraftFileUploadDidUpdate: (Notification) -> Void
    let onDisappearAction: () -> Void
    let onVoiceCallStateChange: (VoiceCallManager.CallState) -> Void
    let onVoiceCallInCallChange: (Bool, Bool) -> Void
    let onActiveModelChange: () -> Void

    func body(content: Content) -> some View {
        content
            .background(
                ChatSwipeBackHost(
                    expandedComposerState: expandedComposerState,
                    modelPickerState: modelPickerState,
                    permissionPickerState: permissionPickerState,
                    workflowPickerState: workflowPickerState,
                    commitPickerState: commitPickerState,
                    sendPickerState: sendPickerState,
                    isSplitDetail: isSplitDetail,
                    onPushTransitionComplete: onPushTransitionComplete,
                    onRequestSafePop: onRequestSafePop
                )
            )
            .onChange(of: ShareInbox.shared.deliveryTick) { _, _ in
                onConsumeSharedFiles()
            }
            .onAppear {
                onAppearAction()
            }
            .task {
                await onInitialTask()
            }
            .onReceive(NotificationCenter.default.publisher(for: .permissionPresetDidChange)) { notif in
                onPermissionPresetDidChange(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .btwInsertedIntoParentDraft)) { notif in
                onBtwInsertedIntoParentDraft(notif)
            }
            .onChange(of: viewModel.cascadeId) { oldId, newId in
                onCascadeIdChange(oldId, newId)
            }
            .onChange(of: isInputFocused) { _, focused in
                onInputFocusedChange(focused)
            }
            .onChange(of: viewModel.pendingInteraction != nil) { _, hasPending in
                onPendingInteractionChange(hasPending)
            }
            .onChange(of: showVoiceTroubleshootBubble) { _, showing in
                onShowVoiceTroubleshootBubbleChange(showing)
            }
            .onChange(of: audioRecorder.isRecording) { _, recording in
                onAudioRecordingChange(recording)
            }
            .onChange(of: scenePhase) { _, newPhase in
                onScenePhaseChange(newPhase)
            }
            .onChange(of: viewModel.isActivelyRunning) { wasRunning, isRunning in
                onActivelyRunningChange(wasRunning, isRunning)
            }
            .onReceive(NotificationCenter.default.publisher(for: .audioRecordingDidFinishFromLiveActivity)) { notif in
                onLiveActivityRecordingFinished(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .draftFileUploadDidUpdate)) { notif in
                onDraftFileUploadDidUpdate(notif)
            }
            .onDisappear {
                onDisappearAction()
            }
            .onChange(of: voiceCall.callState) { _, newState in
                onVoiceCallStateChange(newState)
            }
            .onChange(of: voiceCall.isInCall) { wasInCall, inCall in
                onVoiceCallInCallChange(wasInCall, inCall)
            }
            .onChange(of: viewModel.activeModel) { _, _ in
                onActiveModelChange()
            }
    }
}

struct ChatBubblePresentationModifier: ViewModifier {
    let viewModel: ChatViewModel
    @Binding var previewBubbleGallery: ImageGalleryData?
    @Binding var previewVideoItem: DraftVideoPreviewItem?
    @Binding var bubbleShareCardPresentation: BubbleShareCardPresentation?
    @Binding var bubbleTextSelectionPresentation: BubbleTextSelectionPresentation?
    @Binding var selectedGitHubPRItem: IdentifiableURL?
    let onDismissTextSelection: () -> Void
    let onQuoteFromTextSelection: (String) -> Void
    let onSideQuestionFromTextSelection: (Int?, String) -> Void
    let onOpenURL: (URL) -> OpenURLAction.Result

    func body(content: Content) -> some View {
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
                .environment(\.rootBrowserCascadeId, viewModel.rootBrowserCascadeId)
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .fullScreenCover(item: $bubbleTextSelectionPresentation, onDismiss: {
                onDismissTextSelection()
            }) { presentation in
                TextSelectionSheet(
                    title: presentation.title,
                    content: presentation.content,
                    markdownContent: presentation.markdownContent,
                    onQuote: presentation.canQuote ? { snippet in
                        onQuoteFromTextSelection(snippet)
                    } : nil,
                    onSideQuestion: presentation.canSideQuestion ? { snippet in
                        onSideQuestionFromTextSelection(presentation.stepIndex, snippet)
                    } : nil
                )
            }
            .environment(\.openURL, OpenURLAction { url in
                onOpenURL(url)
            })
            .environment(\.openGitHubPRDetail) { url in
                selectedGitHubPRItem = IdentifiableURL(url: MarkdownContentView.canonicalWebURL(url))
            }
            .environment(\.addQuoteFromEmbed) { snippet in
                viewModel.addQuote(snippet)
            }
            .environment(\.currentCascadeId, viewModel.cascadeId)
            .environment(\.rootBrowserCascadeId, viewModel.rootBrowserCascadeId)
    }
}

struct ChatDiscoveryTooltipModifier: ViewModifier {
    let viewModel: ChatViewModel
    let modelPickerState: ModelSlidePickerState
    let showAttachmentSheet: Bool
    let isOverviewHubExpanded: Bool
    let showSettingsSheet: Bool
    let onModelPickerPresentedChange: (Bool) -> Void
    let onCatalogLiveChange: (Bool) -> Void
    let onCatalogChange: () -> Void
    let onSuggestedResponsesChange: () -> Void
    let onDismissedPredictedSuggestionChange: () -> Void
    let onNoPendingInteractionChange: (Bool) -> Void
    let onDismissFavoriteModelsTip: () -> Void

    func body(content: Content) -> some View {
        content
            .onChange(of: modelPickerState.isPresented) { _, presented in
                onModelPickerPresentedChange(presented)
            }
            .onChange(of: ModelCatalogStore.shared.catalog?.isLive ?? false) { _, isLive in
                onCatalogLiveChange(isLive)
            }
            .onChange(of: ModelCatalogStore.shared.catalog) { _, _ in
                onCatalogChange()
            }
            .onChange(of: viewModel.suggestedResponses) { _, _ in
                onSuggestedResponsesChange()
            }
            .onChange(of: viewModel.dismissedPredictedSuggestion) { _, _ in
                onDismissedPredictedSuggestionChange()
            }
            .onChange(of: viewModel.pendingInteraction == nil) { _, noPending in
                onNoPendingInteractionChange(noPending)
            }
            .onChange(of: showAttachmentSheet) { _, showing in
                if showing { onDismissFavoriteModelsTip() }
            }
            .onChange(of: isOverviewHubExpanded) { _, expanded in
                if expanded { onDismissFavoriteModelsTip() }
            }
            .onChange(of: showSettingsSheet) { _, showing in
                if showing { onDismissFavoriteModelsTip() }
            }
    }
}

struct ChatPrimarySheetsModifier: ViewModifier {
    @Bindable var viewModel: ChatViewModel
    let scrollHUD: ChatScrollHUDState
    let showClassicAttachmentSheet: Binding<Bool>
    @Binding var schedulePromptEditorTarget: SchedulePromptPresentation?
    let schedulePromptQuotaReset: (date: Date, poolLabel: String)?
    @Binding var showSendScheduledNowConfirmAlert: Bool
    @Binding var scheduledItemToSendNow: ScheduledPromptItem?
    let isAttachmentNoticePresented: Binding<Bool>
    @Binding var pendingForkStepIndex: Int?
    @Binding var showPromoteSideQuestionDialog: Bool
    let canPromoteSideQuestionWithWorktree: Bool
    let isOversizedVideoAlertPresented: Binding<Bool>
    let oversizedVideoAlertMessage: String
    let isQuickLookPresented: Binding<Bool>
    let isHtmlPreviewPresented: Binding<Bool>
    @Binding var showNavigatorSheet: Bool
    let onPhotosPicked: ([PHAsset]) -> Void
    let onEditedImagesPicked: ([UIImage]) -> Void
    let onOpenAudioRecorder: () -> Void
    let onOpenCamera: () -> Void
    let onOpenDocumentScanner: () -> Void
    let onOpenScheduleSend: () -> Void
    let onSelectTurn: (ConversationTurn) -> Void
    let onSelectMessage: (ConversationTurn, String?) -> Void
    let onJumpToTop: () -> Void
    let onJumpToBottom: () -> Void

    func body(content: Content) -> some View {
        content
            .sheet(isPresented: showClassicAttachmentSheet) {
                AttachmentPickerSheet(
                    remainingImageSlots: max(0, ChatViewModel.maxDraftImages - viewModel.selectedImageData.count),
                    remainingFileSlots: max(0, AttachmentRules.maxFilesPerMessage - viewModel.selectedFiles.count),
                    onPhotosPicked: onPhotosPicked,
                    onEditedImagesPicked: onEditedImagesPicked,
                    onOpenAudioRecorder: onOpenAudioRecorder,
                    onOpenCamera: onOpenCamera,
                    onOpenDocumentScanner: onOpenDocumentScanner,
                    onFilesPicked: { urls in viewModel.addFiles(from: urls) },
                    canScheduleSend: ScheduledPromptAccessPolicy.canCreateScheduledPrompt(
                        isSubagentSession: viewModel.isSubagentSession
                    ),
                    onOpenScheduleSend: onOpenScheduleSend
                )
            }
            .fullScreenCover(item: $schedulePromptEditorTarget) { target in
                SchedulePromptFullScreenView(
                    presentation: target,
                    existingItems: viewModel.scheduledMessages,
                    quotaResetInfo: schedulePromptQuotaReset,
                    onConfirm: { text, deliverDate, triggerKind, modelID, modelName in
                        if let editing = target.editingItem {
                            return await viewModel.updateScheduledPrompt(
                                id: editing.id,
                                text: text,
                                deliverAt: deliverDate,
                                triggerKind: triggerKind,
                                modelID: modelID,
                                modelDisplayName: modelName
                            )
                        } else {
                            return await viewModel.schedulePrompt(
                                text: text,
                                deliverAt: deliverDate,
                                triggerKind: triggerKind,
                                modelID: modelID,
                                modelDisplayName: modelName,
                                fromComposerDraft: true
                            )
                        }
                    }
                )
            }
            .alert(String(localized: "立即发送定时指令？"), isPresented: $showSendScheduledNowConfirmAlert) {
                Button(String(localized: "取消"), role: .cancel) {
                    scheduledItemToSendNow = nil
                }
                Button(String(localized: "立即发送")) {
                    if let item = scheduledItemToSendNow {
                        scheduledItemToSendNow = nil
                        Task { await viewModel.sendScheduledPromptNow(item) }
                    }
                }
            } message: {
                Text(String(localized: "当前对话仍有任务运行中，立即发送将直接投递该定时指令。"))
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
                MarkdownViewerSheet(
                    data: item,
                    cascadeId: viewModel.cascadeId,
                    onDismiss: {
                        viewModel.closeMarkdownViewer()
                    },
                    onProceed: {
                        viewModel.proceedFromViewer()
                    },
                    onRetry: {
                        viewModel.openMarkdownViewer(uri: item.uri, title: item.title, forceRefresh: true)
                    },
                    onRefresh: {
                        viewModel.openMarkdownViewer(uri: item.uri, title: item.title, forceRefresh: true)
                    }
                )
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
                    onSelectTurn: onSelectTurn,
                    onSelectMessage: onSelectMessage,
                    onJumpToTop: onJumpToTop,
                    onJumpToBottom: onJumpToBottom
                )
                .onAppear {
                    viewModel.refreshChapterTitles()
                }
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
    }
}

struct ChatSecondarySheetsModifier: ViewModifier {
    let viewModel: ChatViewModel
    let linkMonitor: ConversationEventsClient?
    let inAppBrowserItem: Binding<IdentifiableURL?>
    @Binding var selectedGitHubPRItem: IdentifiableURL?
    @Binding var pendingExternalLink: PendingExternalLink?
    @Binding var btwSheetPresentation: BtwSheetPresentation?
    @Binding var showSettingsSheet: Bool
    @Binding var pendingAddGatewayAfterSettings: Bool
    @Binding var showMcpSkillsSheet: Bool
    @Binding var mcpSkillsInitialTabOverride: McpSkillsSheet.Tab?
    @Binding var showSwarmSheet: Bool
    let isSwarmBannerVisible: Bool
    let onToggleSwarmBanner: () -> Void
    @Binding var activeSidecarLaunch: SidecarPanelLaunch?
    @Binding var activeDevPreviewLaunch: DevPreviewLaunch?
    @Binding var hostBrowserTakeoverURL: IdentifiableURL?
    @Binding var showContextAuditSheet: Bool
    let onOpenInDefaultBrowser: (URL) -> Void
    let onPreviewInApp: (URL) -> Void
    let onAddElementQuote: (String, TimeInterval) -> Void
    let onJumpToMessage: (String) -> Void

    func body(content: Content) -> some View {
        content
            .fullScreenCover(item: inAppBrowserItem) { item in
                SafariWebViewSheet(url: item.url) {
                    viewModel.closeInAppBrowser()
                }
            }
            .sheet(item: $selectedGitHubPRItem) { item in
                GitHubPRDetailSheet(url: item.url) { browserURL in
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.32) {
                        viewModel.openInAppBrowser(url: browserURL)
                    }
                }
            }
            .externalLinkActionDialog(
                pending: $pendingExternalLink,
                onOpenInDefaultBrowser: onOpenInDefaultBrowser,
                onPreviewInApp: onPreviewInApp,
                onTakeoverInHostBrowser: { url in
                    hostBrowserTakeoverURL = IdentifiableURL(url: url)
                }
            )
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
                    browserConversationId: viewModel.rootBrowserCascadeId,
                    hasActiveSwarm: viewModel.isSwarmActive,
                    swarmBrief: viewModel.swarmBrief,
                    isSwarmBannerVisible: isSwarmBannerVisible,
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
                    },
                    onToggleSwarmBanner: onToggleSwarmBanner,
                    onAddElementQuote: { snippet in
                        onAddElementQuote(snippet, 0.28)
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
            .mgyPresentPluginBoard(item: $activeSidecarLaunch) { launch in
                SidecarBrowserSheet(launch: launch)
            }
            .sheet(item: $activeDevPreviewLaunch) { launch in
                DevPreviewSheet(
                    launch: launch,
                    onAddElementQuote: { snippet in
                        onAddElementQuote(snippet, 0.25)
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .sheet(item: $hostBrowserTakeoverURL) { item in
                BrowserViewerSheet(
                    cascadeId: viewModel.rootBrowserCascadeId,
                    initialNavigateURL: item.url.absoluteString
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
                        onJumpToMessage: onJumpToMessage
                    )
                }
            }
    }
}

struct ChatCaptureAndConfirmAlertsModifier: ViewModifier {
    let viewModel: ChatViewModel
    let audioRecorder: AudioRecorderManager
    @Binding var showCameraPicker: Bool
    @Binding var showDocumentScanner: Bool
    @Binding var showCameraUnavailableAlert: Bool
    @Binding var showCameraPermissionAlert: Bool
    @Binding var showMicrophonePermissionAlert: Bool
    @Binding var showOtherSessionRecordingAlert: Bool
    @Binding var showSendQueuedNowConfirmAlert: Bool
    @Binding var queuedItemToSendNow: QueuedMessageItem?
    @Binding var pendingSendAllMergedConfirm: Bool
    @Binding var pendingForceImmediateDraftConfirm: Bool
    @Binding var showAutoPermissionConfirm: Bool
    @Binding var showStopTaskConfirmAlert: Bool
    let onCaptureOverlayDismissed: () -> Void
    let onCapturedImage: (UIImage) -> Void
    let onScannedImages: ([UIImage]) -> Void
    let onPerformForceImmediateSend: () -> Void
    let onDismissChatModals: () -> Void

    func body(content: Content) -> some View {
        content
            .overlay {
                if viewModel.isDownloadingDocument {
                    ZStack {
                        Color.black.opacity(0.12)
                            .ignoresSafeArea()
                            .onTapGesture {
                                viewModel.cancelDocumentDownload()
                            }

                        VStack(spacing: 10) {
                            Text("正在下载文件")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(.primary)

                            if !viewModel.downloadingDocumentName.isEmpty {
                                Text(viewModel.downloadingDocumentName)
                                    .font(.system(size: 12))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                                    .frame(maxWidth: 200)
                            }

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
                            .frame(width: 170, height: 4)
                            .padding(.top, 2)

                            Button {
                                viewModel.cancelDocumentDownload()
                            } label: {
                                Text("取消")
                                    .font(.system(size: 13.5, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 5)
                            }
                            .buttonStyle(.plain)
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
                onCaptureOverlayDismissed()
            }) {
                CameraPickerView { capturedImage in
                    onCapturedImage(capturedImage)
                }
                .ignoresSafeArea()
            }
            .fullScreenCover(isPresented: $showDocumentScanner, onDismiss: {
                onCaptureOverlayDismissed()
            }) {
                DocumentScannerView(
                    onScanned: { scannedImages in
                        onScannedImages(scannedImages)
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
                    pendingForceImmediateDraftConfirm = false
                }
                Button("仍要立即发送", role: .destructive) {
                    if pendingForceImmediateDraftConfirm {
                        pendingForceImmediateDraftConfirm = false
                        queuedItemToSendNow = nil
                        pendingSendAllMergedConfirm = false
                        onPerformForceImmediateSend()
                    } else if pendingSendAllMergedConfirm {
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
                onDismissChatModals()
            }
    }
}
