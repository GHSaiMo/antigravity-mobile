import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit
import ImageIO

final class DraftImageThumbnailCache: @unchecked Sendable {
    static let shared = DraftImageThumbnailCache()
    private let cache = NSCache<NSString, UIImage>()

    private init() {
        cache.countLimit = 48
        cache.totalCostLimit = 24 * 1024 * 1024
    }

    private static func fastFingerprint(for data: Data) -> String {
        let count = data.count
        var hasher = SHA256()
        var countLE = UInt64(count).littleEndian
        withUnsafeBytes(of: &countLE) { hasher.update(bufferPointer: $0) }
        if count <= 16_384 {
            hasher.update(data: data)
        } else {
            let chunk = 4_096
            let mid = max(0, (count - chunk) / 2)
            hasher.update(data: data.prefix(chunk))
            hasher.update(data: data.subdata(in: mid..<(mid + chunk)))
            hasher.update(data: data.suffix(chunk))
        }
        return hasher.finalize().prefix(8).map { String(format: "%02x", $0) }.joined()
    }

    func thumbnail(for data: Data, maxPixelSize: Int) -> UIImage? {
        let prefix = Self.fastFingerprint(for: data)
        let key = "\(prefix):\(data.count):\(maxPixelSize)" as NSString
        if let hit = cache.object(forKey: key) {
            return hit
        }
        let decoded: UIImage?
        if let src = CGImageSourceCreateWithData(data as CFData, nil) {
            let options: [CFString: Any] = [
                kCGImageSourceThumbnailMaxPixelSize: maxPixelSize,
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceShouldCacheImmediately: true
            ]
            if let cgImg = CGImageSourceCreateThumbnailAtIndex(src, 0, options as CFDictionary) {
                decoded = UIImage(cgImage: cgImg)
            } else {
                decoded = UIImage(data: data)
            }
        } else {
            decoded = UIImage(data: data)
        }
        if let decoded {
            let cost = Int(decoded.size.width * decoded.size.height * decoded.scale * decoded.scale * 4)
            cache.setObject(decoded, forKey: key, cost: max(1, cost))
        }
        return decoded
    }
}

/// 隔离管理全屏长文编辑浮层的挂载、纯 GPU 进出场动画与焦点切换时序：
/// 避免 `isInputExpanded` 变化触发整个 `ChatView.body` 与消息列表重绘，
/// 并把 `UITextView` First Responder / 第三方输入法 XPC 会话切换延后到滑入动画落位之后，彻底消除展开/收起掉帧。
@MainActor
@Observable
final class ChatExpandedComposerState {
    /// 浮层是否已挂载到视图树（无动画切换，先离屏构建 UITextView，再启动 GPU 位移）
    var isMounted: Bool = false
    /// 驱动遮罩淡入与卡片垂直位移的纯 GPU 动画态
    var isVisualPresented: Bool = false
    /// 是否由全屏编辑器接管 UITextView 活跃宿主与 First Responder
    var isExpandedHostActive: Bool = false

    /// 供滚动守护、右滑返回禁用、底部弹窗抑制等使用的逻辑展开态
    var isExpanded: Bool {
        isMounted && isVisualPresented
    }

    private var transitionGeneration: UInt64 = 0
    private var pendingTask: Task<Void, Never>? = nil

    func present(onWillPresent: (() -> Void)? = nil) {
        guard !isVisualPresented else { return }
        transitionGeneration &+= 1
        let gen = transitionGeneration
        pendingTask?.cancel()
        onWillPresent?()

        let alreadyMounted = isMounted
        if !alreadyMounted {
            isExpandedHostActive = false
            isVisualPresented = false
            isMounted = true
        }

        pendingTask = Task { @MainActor [weak self] in
            if !alreadyMounted {
                // 等待一帧让离屏挂载与 UITextView 首帧构造提交完毕，再发起纯 GPU 120Hz 滑入动画
                try? await Task.sleep(nanoseconds: 16_000_000)
                guard let self, self.transitionGeneration == gen, !Task.isCancelled else { return }
            }
            guard let self, self.transitionGeneration == gen, !Task.isCancelled else { return }
            withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                self.isVisualPresented = true
            }
            try? await Task.sleep(nanoseconds: 230_000_000)
            guard self.transitionGeneration == gen, !Task.isCancelled, self.isVisualPresented else { return }
            self.isExpandedHostActive = true
        }
    }

    /// 用户在滑入动画尚未结束时直接点按全屏文本区，立即接管焦点避免丢点击。
    func claimExpandedHostImmediately() {
        guard isMounted, isVisualPresented, !isExpandedHostActive else { return }
        isExpandedHostActive = true
    }

    func dismiss(animated: Bool = true) {
        guard isMounted || isVisualPresented || isExpandedHostActive else { return }
        transitionGeneration &+= 1
        let gen = transitionGeneration
        pendingTask?.cancel()

        if !animated {
            isExpandedHostActive = false
            isVisualPresented = false
            isMounted = false
            return
        }

        withAnimation(.easeOut(duration: 0.20)) {
            isVisualPresented = false
        }
        pendingTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 205_000_000)
            guard let self, self.transitionGeneration == gen, !Task.isCancelled else { return }
            // 先归还内联 UITextView 宿主权，再延迟一帧卸载全屏视图，避免键盘瞬间回弹闪烁
            self.isExpandedHostActive = false
            try? await Task.sleep(nanoseconds: 35_000_000)
            guard self.transitionGeneration == gen, !Task.isCancelled else { return }
            self.isMounted = false
        }
    }
}

/// 隔离观察全屏编辑展开态以隐藏顶部悬浮组件，避免污染 ChatView.body 依赖。
struct ChatHideWhenComposerExpanded<Content: View>: View {
    let expandedComposerState: ChatExpandedComposerState
    @ViewBuilder let content: () -> Content

    var body: some View {
        let hidden = expandedComposerState.isExpanded
        content()
            .opacity(hidden ? 0 : 1)
            .allowsHitTesting(!hidden)
    }
}

/// 隔离观察全屏编辑器与各长按滑选浮层状态以控制右滑返回，避免这些状态变化触发 ChatView.body 全页重绘。
struct ChatSwipeBackHost: View {
    let expandedComposerState: ChatExpandedComposerState
    let modelPickerState: ModelSlidePickerState
    let permissionPickerState: PermissionSlidePickerState
    let workflowPickerState: WorkflowSlidePickerState
    let commitPickerState: CommitSlidePickerState
    let sendPickerState: SendSlidePickerState
    let isSplitDetail: Bool
    let onPushTransitionComplete: () -> Void
    let onRequestSafePop: () -> Void

    var body: some View {
        SwipeBackEnabler(
            isDisabled: expandedComposerState.isExpanded
                || modelPickerState.isPresented
                || permissionPickerState.isPresented
                || workflowPickerState.isPresented
                || commitPickerState.isPresented
                || sendPickerState.isPresented,
            isSplitDetail: isSplitDetail,
            onPushTransitionComplete: onPushTransitionComplete,
            onRequestSafePop: onRequestSafePop
        )
    }
}

extension ChatView {
    /// 悬浮在输入栏顶部横线上方、覆盖在会话界面底部的斜杠命令/技能选择气泡弹窗
    /// 独立为子 View 以隔离 viewModel.inputText 的 @Observable 订阅，避免每次按键重绘整个 ChatView.body 与历史消息列表
    @ViewBuilder
    var floatingSlashCommandPopup: some View {
        ChatFloatingSlashPopupHost(
            viewModel: viewModel,
            expandedComposerState: expandedComposerState,
            isSlashPickerDismissed: $isSlashPickerDismissed,
            currentViewportHeight: currentViewportHeight,
            onSelectWorkflow: {
                showWorkflowTemplateSheet = true
            }
        )
    }

    /// 悬浮在输入栏上方、覆盖在会话气泡底部的 @ 上下文引用选择浮窗
    @ViewBuilder
    var floatingMentionPopup: some View {
        ChatFloatingMentionPopupHost(
            viewModel: viewModel,
            expandedComposerState: expandedComposerState,
            currentViewportHeight: currentViewportHeight
        )
    }

    func presentExpandedComposer() {
        expandedComposerState.present {
            if isOverviewHubExpanded {
                isOverviewHubExpanded = false
            }
            dismissFavoriteModelsTip()
        }
    }

    var inputBar: some View {
        Group {
            if AppSettings.shared.useFloatingComposer {
                floatingInputBar
            } else {
                classicInputBar
            }
        }
        .transaction(value: viewModel.isSending) { transaction in
            // Don't leave the old multi-line editor over the controls as the draft clears.
            if viewModel.isSending {
                transaction.animation = nil
                transaction.disablesAnimations = true
            }
        }
        .fullScreenCover(item: $previewDraftGallery) { gallery in
            DraftImageGalleryCover(
                gallery: gallery,
                onReplaceImage: { index, editedImage in
                    if let data = compressAndResizeImage(editedImage) {
                        viewModel.replaceDraftImage(at: index, with: data)
                    }
                }
            )
            .presentationBackground(.clear)
        }
    }

    private func handleSendSuggestedReply(_ chosen: String) {
        guard !viewModel.isSending else { return }
        guard viewModel.settings.serverURL != nil else { return }
        Task { @MainActor in
            guard !viewModel.isSending else { return }
            dismissKeyboardOnSend()
            scrollHUD.enterFollowingBottom(clearEntrySettle: true)
            viewModel.suggestedResponses = []
            viewModel.suggestedResponseSource = ""
            viewModel.dismissedPredictedSuggestion = nil
            _ = await viewModel.sendMessage(text: chosen)
        }
    }

    func handleStartDictation(
        source: DictationTriggerSource = .voiceButton,
        isHoldToTalk: Bool = false,
        startLocked: Bool = false
    ) {
        if AppSettings.shared.isDemoMode {
            viewModel.errorMessage = String(localized: "演示模式暂不支持语音转文字，配对网关后即可使用")
            return
        }
        guard let gwUrl = AppSettings.shared.gatewayURL else {
            viewModel.errorMessage = String(localized: "无法构建语音识别连接")
            return
        }
        let beginCapture = {
            dictationManager.start(
                cascadeId: viewModel.cascadeId,
                baseURL: gwUrl,
                initialText: viewModel.inputText,
                triggerSource: source,
                isHoldToTalk: isHoldToTalk,
                startLocked: startLocked,
                readCurrentText: { viewModel.inputText },
                onTranscriptUpdate: { fullText in
                    viewModel.inputText = fullText
                },
                onError: { err in
                    viewModel.errorMessage = err
                }
            )
        }
        switch AVAudioApplication.shared.recordPermission {
        case .granted:
            beginCapture()
        case .undetermined:
            AVAudioApplication.requestRecordPermission { granted in
                DispatchQueue.main.async {
                    if granted {
                        if startLocked {
                            beginCapture()
                        }
                    } else {
                        showMicrophonePermissionAlert = true
                    }
                }
            }
        case .denied:
            showMicrophonePermissionAlert = true
        @unknown default:
            beginCapture()
        }
    }

    func handleFinishAlwaysMicAutoSend() {
        guard dictationManager.isDictating || dictationManager.isFinalizing else { return }
        dictationManager.isAutoSendingHoldResult = true
        Task { @MainActor in
            let result = await dictationManager.stopAndFlushResult(timeoutSeconds: 15.0)
            dictationManager.isAutoSendingHoldResult = false
            let trimmed = result.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if result.canAutoSend {
                viewModel.inputText = trimmed
                performSendNow()
            } else if !trimmed.isEmpty {
                viewModel.inputText = trimmed
                isInputFocused = true
            }
        }
    }

    func handleShortTapAlwaysMicHint() {
        copyToastTask?.cancel()
        withAnimation {
            copyToastMessage = String(localized: "按住麦克风开始说话")
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation {
                    copyToastMessage = nil
                }
            }
        }
    }

    func handleStopLockedDictationToEdit() {
        dictationManager.isHoldLocked = false
        dictationManager.stop()
        isInputFocused = true
    }

    func handleSendLockedDictation() {
        guard !viewModel.isSending else { return }
        dictationManager.isAutoSendingHoldResult = true
        Task { @MainActor in
            let result = await dictationManager.stopAndFlushResult(timeoutSeconds: 15.0)
            dictationManager.isAutoSendingHoldResult = false
            if !result.userEditedManually,
               !result.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                viewModel.inputText = result.text
            }
            performSendNow()
        }
    }

    /// 经典底部输入栏（关闭「底部悬浮输入框」时使用）：
    /// 顶部横向操作区（+ 附件按钮、Continue/Proceed、AI 建议回复、模型/权限/斜杠/Workflow/Commit/Changes 胶囊）
    /// 位于胶囊文本输入框与右侧 44×44 发送/停止/语音主按钮上方。
    private var classicInputBar: some View {
        let draftVideoFiles = viewModel.selectedFiles.filter(\.isVideo)
        let draftDocumentFiles = viewModel.selectedFiles.filter { !$0.isVideo }
        let hasUnifiedMedia = !viewModel.selectedImageData.isEmpty || !draftVideoFiles.isEmpty

        return VStack(alignment: .leading, spacing: 8) {
            // Quick action chips at top of input box (100% full width)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 8) {
                    // 1. Add ➕ Button (opens the attachment panel: camera, recent photos, add file; long-press opens @ mentions)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if AppSettings.shared.useGlassAttachmentPopover {
                            withAnimation(.spring(response: 0.24, dampingFraction: 0.86)) {
                                showAttachmentSheet.toggle()
                            }
                        } else {
                            isInputFocused = false
                            showAttachmentSheet = true
                        }
                    } label: {
                        Image(systemName: (showAttachmentSheet && AppSettings.shared.useGlassAttachmentPopover) ? "xmark" : "plus")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.indigo)
                            .frame(width: 34, height: 32)
                            .background(Color(uiColor: .secondarySystemBackground))
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 10, style: .continuous)
                                    .stroke(Color.secondary.opacity(0.25), lineWidth: 1)
                            )
                    }
                    .buttonStyle(.plain)
                    .simultaneousGesture(
                        LongPressGesture(minimumDuration: 0.45).onEnded { _ in
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            showAttachmentSheet = false
                            viewModel.openMentionPicker(manual: true)
                        }
                    )
                    .accessibilityLabel("添加附件")
                    .accessibilityHint("轻点选择照片、文件、录音或拍照；长按打开 @ 上下文引用")
                    .accessibilityAction(named: String(localized: "打开 @ 上下文引用")) {
                        viewModel.openMentionPicker(manual: true)
                    }

                    // 1a. Continue & Proceed primary CTAs immediately after ➕ (Suggested replies auto-hide while active)
                    if viewModel.isLatestMessageError {
                        Button(action: handleContinue) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text("Continue")
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            .shadow(color: Color.blue.opacity(0.35), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        .transition(.scale(scale: 0.9).combined(with: .opacity))
                        .contextMenu {
                            Button {
                                insertContinue()
                            } label: {
                                Label("填入输入框", systemImage: "square.and.pencil")
                            }
                        }
                    }

                    if viewModel.canProceed {
                        Button(action: handleProceed) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text("Proceed")
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            .shadow(color: Color.blue.opacity(0.35), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        .transition(.scale(scale: 0.9).combined(with: .opacity))
                    }

                    // 1b. 建议回复气泡（短按填入输入框，长按 1.2 秒带进度条防呆直发；优先单行向右延伸挤出模型胶囊，占满可视宽度后再折行）
                    ChatSuggestedReplyChipsHost(
                        viewModel: viewModel,
                        isInputFocused: $isInputFocused,
                        maxChipWidth: suggestedChipMaxWidth,
                        onSendSuggestion: handleSendSuggestedReply
                    )

                    // 2. Model Switch Button (Tap to cycle Gemini/Claude/Orchestrator, Long-press + slide up/right for custom menu)
                    ModelSwitchChipButton(
                        displayName: viewModel.activeModelDisplayName,
                        foregroundColor: modelChipForegroundColor,
                        backgroundColor: modelChipBackgroundColor,
                        borderColor: modelChipBorderColor,
                        providerKind: viewModel.activeModelProviderKind,
                        activeModelID: viewModel.activeModel,
                        isAnimating: viewModel.isActivelyRunning || viewModel.isAwaitingResponse,
                        pickerState: modelPickerState,
                        onToggle: {
                            withAnimation(.easeInOut(duration: 0.15)) {
                                viewModel.toggleModel()
                            }
                        },
                        onSelectModel: { modelId in
                            withAnimation(.easeInOut(duration: 0.15)) {
                                viewModel.selectModel(modelId)
                            }
                        },
                        onChipInteracted: {
                            dismissModelLongPressTip()
                            dismissFavoriteModelsTip()
                        },
                        onLongPressUsed: {
                            markModelLongPressTipSeen()
                        },
                        onAnchorMounted: {
                            scheduleModelLongPressTipIfNeeded()
                            scheduleFavoriteModelsTipIfNeeded()
                        }
                    )

                    // 2.1 当前对话 Agent 审核模式快捷胶囊（默认关闭，需在「设置 → Agent 权限模式」中开启；轻点单会话循环三种权限，长按上滑快捷直选）
                    if AppSettings.shared.showInputBarPermissionChip {
                        PermissionChipButton(
                            effectiveMode: viewModel.effectiveConversationPermissionMode,
                            compactLabel: viewModel.conversationPermissionCompactLabel,
                            isOverridden: viewModel.isConversationPermissionOverridden,
                            globalMode: viewModel.permissionState.effectiveGlobalMode,
                            showSandbox: viewModel.permissionState.showSandboxLabels,
                            pickerState: permissionPickerState,
                            onCycleMode: {
                                markChatToolsPermissionTipSeen()
                                if modelPickerState.isPresented { modelPickerState.dismiss() }
                                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                                if commitPickerState.isPresented { commitPickerState.dismiss() }
                                let nextMode = PermissionSlidePickerState.nextMode(after: viewModel.effectiveConversationPermissionMode)
                                Task {
                                    await viewModel.updateConversationPermissionMode(nextMode, triggerHaptic: false)
                                }
                            },
                            onSelectMode: { chosen in
                                markChatToolsPermissionTipSeen()
                                Task {
                                    await viewModel.updateConversationPermissionMode(chosen, triggerHaptic: false)
                                }
                            },
                            onWillOpen: {
                                if modelPickerState.isPresented { modelPickerState.dismiss() }
                                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                                if commitPickerState.isPresented { commitPickerState.dismiss() }
                            }
                        )
                    }

                    // 2a. 已选中的斜杠命令胶囊（按选择顺序排在模型与 Workflow 之间，样式同高对齐，右上角带小叉，轻点移除单个）
                    ForEach(viewModel.selectedSlashCommands) { command in
                        SlashCommandChipView(command: command) {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.easeInOut(duration: 0.15)) {
                                viewModel.removeSlashCommand(command)
                            }
                        }
                        .transition(.scale(scale: 0.9).combined(with: .opacity))
                    }

                    // 2b. Workflow: 单击打开满屏模板页，长按上滑快捷输入（纯文字无 logo，视觉与 Commit/Changes 对齐）
                    WorkflowChipButton(
                        pickerState: workflowPickerState,
                        onOpenSheet: {
                            isInputFocused = false
                            workflowSheetStartInEditMode = false
                            showWorkflowTemplateSheet = true
                        },
                        onSelectTemplate: { templatePrompt in
                            viewModel.applyWorkflowTemplate(templatePrompt)
                            isInputFocused = true
                        },
                        onOpenSetup: {
                            isInputFocused = false
                            workflowSheetStartInEditMode = true
                            showWorkflowTemplateSheet = true
                        },
                        onWillOpen: {
                            viewModel.ensureSlashCommands()
                            if modelPickerState.isPresented {
                                modelPickerState.dismiss()
                            }
                            if permissionPickerState.isPresented {
                                permissionPickerState.dismiss()
                            }
                        }
                    )

                    // 3. Commit：打开 Git 提交浮窗（长按上滑快捷填充 Commit 命令，仅在有工作区变动时可上滑）
                    if viewModel.hasGitChanges {
                        CommitChipButton(
                            label: viewModel.gitChipLabel,
                            canCommit: viewModel.hasUncommittedFiles,
                            pickerState: commitPickerState,
                            onTap: {
                                isInputFocused = false
                                viewModel.openGitSheet()
                            },
                            onSelectAction: { action in
                                viewModel.inputText = action
                                isInputFocused = true
                            },
                            onWillOpen: {
                                if modelPickerState.isPresented { modelPickerState.dismiss() }
                                if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                                if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                            }
                        )
                    }

                    // 3b. Changes：本会话累计改动的 diff（当前 Antigravity 缺少所需接口时隐藏）
                    if viewModel.hasSessionChanges {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            isInputFocused = false
                            viewModel.openChangesSheet()
                        } label: {
                            Text("Changes")
                                .font(.system(size: 13, weight: .medium))
                                .foregroundColor(.primary)
                                .padding(.horizontal, 14)
                                .frame(height: 32)
                                .background(Color(uiColor: .secondarySystemBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .stroke(Color.secondary.opacity(0.25), lineWidth: 1)
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 16)
                // The chips' 1pt borders and the slash chip's top-right badge need vertical breathing
                // room inside the ScrollView so they are never clipped and never stick to the top divider.
                .padding(.top, 10)
                .padding(.bottom, 2)
            }
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.width.rounded()
            } action: { newWidth in
                guard !isPoppingBack else { return }
                if newWidth > 0, abs(inputBarRowWidth - newWidth) > 0.5 {
                    DispatchQueue.main.async {
                        guard !isPoppingBack else { return }
                        if abs(inputBarRowWidth - newWidth) > 0.5 {
                            inputBarRowWidth = newWidth
                        }
                    }
                }
            }
            .animation(.easeInOut(duration: 0.2), value: viewModel.isLatestMessageError)
            .animation(.easeInOut(duration: 0.2), value: viewModel.canProceed)
            .animation(.easeInOut(duration: 0.15), value: viewModel.selectedSlashCommands)
            .animation(.easeInOut(duration: 0.15), value: viewModel.suggestedResponses)
            .animation(.easeInOut(duration: 0.15), value: viewModel.dismissedPredictedSuggestion)

            // Image & Video thumbnails strip (kept outside ChatClassicInputTextAndSendRow so typing never re-decodes JPEGs)
            if hasUnifiedMedia {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 10) {
                        ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                            if let uiImage = DraftImageThumbnailCache.shared.thumbnail(for: data, maxPixelSize: 156) {
                                ZStack(alignment: .topTrailing) {
                                    Button {
                                        isInputFocused = false
                                        let draftImages = viewModel.selectedImageData.map { IdentifiableImage(imageData: $0) }
                                        previewDraftGallery = ImageGalleryData(items: draftImages, initialIndex: index)
                                    } label: {
                                        Image(uiImage: uiImage)
                                            .resizable()
                                            .scaledToFill()
                                            .frame(width: 52, height: 52)
                                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                                            .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 10, style: .continuous)
                                                    .stroke(Color.secondary.opacity(0.25), lineWidth: 1)
                                            )
                                    }
                                    .buttonStyle(.plain)

                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        removeImage(at: index)
                                    } label: {
                                        Image(systemName: "xmark.circle.fill")
                                            .font(.system(size: 16))
                                            .foregroundColor(.white)
                                            .background(Circle().fill(Color.black.opacity(0.65)))
                                    }
                                    .buttonStyle(.plain)
                                    .offset(x: 4, y: -4)
                                    .accessibilityLabel(String(localized: "移除图片"))
                                }
                                .padding(.top, 4)
                                .padding(.trailing, 4)
                            }
                        }

                        ForEach(draftVideoFiles) { videoFile in
                            DraftVideoThumbnailTile(
                                file: videoFile,
                                draftKey: viewModel.draftKey,
                                size: 52,
                                cornerRadius: 10,
                                onPreview: { item in
                                    isInputFocused = false
                                    previewVideoItem = item
                                },
                                onRemove: { viewModel.removeFile(videoFile.id) },
                                onRetry: { viewModel.retryFileUpload(videoFile.id) }
                            )
                            .padding(.top, 4)
                            .padding(.trailing, 4)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 2)
                }
                .transition(.opacity.combined(with: .move(edge: .bottom)))
            }

            // File chips strip (documents / archives / source files)
            if !draftDocumentFiles.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(draftDocumentFiles) { file in
                            DraftFileChipView(
                                file: file,
                                onRemove: { viewModel.removeFile(file.id) },
                                onRetry: { viewModel.retryFileUpload(file.id) }
                            )
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 2)
                }
                .transition(.opacity.combined(with: .move(edge: .bottom)))
            }

            if narrationPlayer.isPlaying {
                NarrationPlayerBar(player: narrationPlayer)
            }

            DictationActiveBarHost(dictationManager: dictationManager)

            DraftConflictBannerHost(viewModel: viewModel)

            if !viewModel.selectedContextItems.isEmpty {
                ContextMentionsChipBar(
                    items: viewModel.selectedContextItems,
                    horizontalPadding: 16,
                    onRemove: { id in viewModel.removeContextItem(id: id) }
                )
                .fixedSize(horizontal: false, vertical: true)
            }

            // Input field and send/stop button (isolated into child View so typing never invalidates ChatView.body)
            ChatClassicInputTextAndSendRow(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                sendPickerState: sendPickerState,
                expandedComposerState: expandedComposerState,
                isInputFocused: $isInputFocused,
                isSlashPickerDismissed: $isSlashPickerDismissed,
                bottomPadding: chatBottomPadding,
                onExpandComposer: presentExpandedComposer,
                onSelectWorkflow: { showWorkflowTemplateSheet = true },
                onPasteImages: { images in handlePickedImages(images) },
                onSend: handleSend,
                onAlternateSend: handleAlternateSend,
                onSelectSlideAction: handleSendSlideAction,
                onCancel: handleCancel,
                onStartVoiceCall: handleStartVoiceCall,
                onStartDictation: { source, isHold in
                    handleStartDictation(source: source, isHoldToTalk: isHold)
                },
                onFinishAlwaysMicAutoSend: handleFinishAlwaysMicAutoSend,
                onCancelAlwaysMic: { dictationManager.cancel() },
                onShortTapAlwaysMicHint: handleShortTapAlwaysMicHint,
                onStartLockedAlwaysMic: {
                    isInputFocused = false
                    handleStartDictation(source: .alwaysMic, isHoldToTalk: false, startLocked: true)
                }
            )
        }
        .opacity(dictationManager.isAlwaysMicCardActive ? 0 : 1)
        .allowsHitTesting(!dictationManager.isHoldLocked && !dictationManager.isAutoSendingHoldResult)
        .overlay(alignment: .bottom) {
            if dictationManager.isAlwaysMicCardActive {
                AlwaysVisibleMicGestureCard(
                    dictationManager: dictationManager,
                    isWidePad: horizontalSizeClass == .regular,
                    onDelete: { dictationManager.cancel() },
                    onStopToEdit: handleStopLockedDictationToEdit,
                    onSend: handleSendLockedDictation
                )
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, 12)
                .padding(.top, 8)
                .padding(.bottom, max(8, chatBottomPadding))
                .allowsHitTesting(dictationManager.isHoldLocked)
                .transition(.opacity.combined(with: .scale(scale: 0.98, anchor: .bottom)))
            }
        }
        .readableChatWidth(horizontalSizeClass == .regular)
        .background(Color(uiColor: .systemBackground))
        .overlay(
            Divider().opacity(dictationManager.isAlwaysMicCardActive ? 0 : 1),
            alignment: .top
        )
    }

    /// 悬浮 24pt 圆角输入框（仅在手动开启「工作台模式 → 底部悬浮输入框」时启用）：
    /// 卡片上方承接 Continue/Proceed/AI 建议条，卡片内为媒体预览 → 多行文本区 → 底部控制栏（+、胶囊、语音/发送）。
    private var floatingInputBar: some View {
        let composerShape = RoundedRectangle(cornerRadius: 24, style: .continuous)

        return VStack(alignment: .leading, spacing: 6) {
            if narrationPlayer.isPlaying {
                NarrationPlayerBar(player: narrationPlayer)
            }

            DictationActiveBarHost(dictationManager: dictationManager)

            // Non-blocking cross-device roaming draft conflict banner (isolated child view for zero typing re-render overhead)
            DraftConflictBannerHost(viewModel: viewModel)

            // Contextual CTAs (Continue / Proceed) & AI Suggested Reply Chips above the glass card (0pt height when idle)
            ChatContextualTopStripHost(
                viewModel: viewModel,
                isInputFocused: $isInputFocused,
                maxChipWidth: suggestedChipMaxWidth,
                onContinue: handleContinue,
                onInsertContinue: insertContinue,
                onProceed: handleProceed,
                onSendSuggestion: handleSendSuggestedReply
            )

            // Unified Frosted-Glass Composer Card (blurs live chat behind images, text, and bottom controls)
            VStack(alignment: .leading, spacing: 0) {
                // 1. Top Unified Media Preview Area (images + videos share the exact same 68×68 thumbnail component)
                let draftVideoFiles = viewModel.selectedFiles.filter(\.isVideo)
                let draftDocumentFiles = viewModel.selectedFiles.filter { !$0.isVideo }
                let hasUnifiedMedia = !viewModel.selectedImageData.isEmpty || !draftVideoFiles.isEmpty

                if hasUnifiedMedia {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 10) {
                            ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                                if let uiImage = DraftImageThumbnailCache.shared.thumbnail(for: data, maxPixelSize: 204) {
                                    ZStack(alignment: .topTrailing) {
                                        Button {
                                            isInputFocused = false
                                            let draftImages = viewModel.selectedImageData.map { IdentifiableImage(imageData: $0) }
                                            previewDraftGallery = ImageGalleryData(items: draftImages, initialIndex: index)
                                        } label: {
                                            Image(uiImage: uiImage)
                                                .resizable()
                                                .scaledToFill()
                                                .frame(width: 68, height: 68)
                                                .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
                                                .contentShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 13, style: .continuous)
                                                        .stroke(Color.white.opacity(0.16), lineWidth: 0.8)
                                                )
                                        }
                                        .buttonStyle(.plain)

                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            removeImage(at: index)
                                        } label: {
                                            ZStack {
                                                Circle()
                                                    .fill(Color.black.opacity(0.68))
                                                    .frame(width: 21, height: 21)
                                                Image(systemName: "xmark")
                                                    .font(.system(size: 9.5, weight: .bold))
                                                    .foregroundColor(.white)
                                            }
                                        }
                                        .buttonStyle(.plain)
                                        .padding(4.5)
                                        .accessibilityLabel(String(localized: "移除图片"))
                                    }
                                }
                            }

                            ForEach(draftVideoFiles) { videoFile in
                                DraftVideoThumbnailTile(
                                    file: videoFile,
                                    draftKey: viewModel.draftKey,
                                    size: 68,
                                    cornerRadius: 13,
                                    onPreview: { item in
                                        isInputFocused = false
                                        previewVideoItem = item
                                    },
                                    onRemove: { viewModel.removeFile(videoFile.id) },
                                    onRetry: { viewModel.retryFileUpload(videoFile.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 12)
                        .padding(.top, 11)
                        .padding(.bottom, 4)
                    }
                    .frame(height: 83)
                    .fixedSize(horizontal: false, vertical: true)
                    .clipped()
                    .zIndex(2)
                    .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .bottomLeading)))
                }

                if !draftDocumentFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(draftDocumentFiles) { file in
                                DraftFileChipView(
                                    file: file,
                                    onRemove: { viewModel.removeFile(file.id) },
                                    onRetry: { viewModel.retryFileUpload(file.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 12)
                        .padding(.top, hasUnifiedMedia ? 4 : 10)
                        .padding(.bottom, 2)
                    }
                    .fixedSize(horizontal: false, vertical: true)
                    .clipped()
                    .zIndex(2)
                    .transition(.opacity)
                }

                if !viewModel.selectedContextItems.isEmpty {
                    ContextMentionsChipBar(
                        items: viewModel.selectedContextItems,
                        horizontalPadding: 12,
                        onRemove: { id in viewModel.removeContextItem(id: id) }
                    )
                    .padding(.top, (viewModel.selectedImageData.isEmpty && viewModel.selectedFiles.isEmpty) ? 10 : 4)
                    .padding(.bottom, 2)
                    .fixedSize(horizontal: false, vertical: true)
                    .zIndex(2)
                }

                // 2. Multiline Text Area + Unclipped Conditional Fullscreen Button (全屏在字多才出现)
                ChatFloatingInputTextRow(
                    viewModel: viewModel,
                    voiceCall: voiceCall,
                    dictationManager: dictationManager,
                    expandedComposerState: expandedComposerState,
                    isInputFocused: $isInputFocused,
                    isSlashPickerDismissed: $isSlashPickerDismissed,
                    hasTopAttachments: !viewModel.selectedImageData.isEmpty || !viewModel.selectedFiles.isEmpty || !viewModel.selectedContextItems.isEmpty,
                    onExpandComposer: presentExpandedComposer,
                    onSelectWorkflow: { showWorkflowTemplateSheet = true },
                    onPasteImages: { images in handlePickedImages(images) },
                    onSend: handleSend,
                    onAlternateSend: handleAlternateSend,
                    onStartDictation: { source, isHold in
                        handleStartDictation(source: source, isHoldToTalk: isHold)
                    }
                )
                .clipped()
                .zIndex(1)

                // 3. Integrated Bottom Control Bar (+, Model · 高, Quick Chips, Voice & Send/Stop)
                HStack(alignment: .center, spacing: 8) {
                    let isGlassPopoverActive = AppSettings.shared.useGlassAttachmentPopover && showAttachmentSheet
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if AppSettings.shared.useGlassAttachmentPopover {
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                showAttachmentSheet.toggle()
                            }
                        } else {
                            isInputFocused = false
                            showAttachmentSheet = true
                        }
                    } label: {
                        ZStack {
                            Circle()
                                .fill(Color.primary.opacity(isGlassPopoverActive ? 0.14 : 0.07))
                                .frame(width: 32, height: 32)
                            Image(systemName: "plus")
                                .font(.system(size: 16, weight: .medium))
                                .foregroundStyle(.primary)
                                .rotationEffect(.degrees(isGlassPopoverActive ? 45 : 0))
                        }
                        .contentShape(Circle())
                    }
                    .buttonStyle(.plain)
                    .simultaneousGesture(
                        LongPressGesture(minimumDuration: 0.45).onEnded { _ in
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            showAttachmentSheet = false
                            viewModel.openMentionPicker(manual: true)
                        }
                    )
                    .accessibilityLabel("添加附件")
                    .accessibilityHint("轻点打开附件浮窗；长按打开 @ 上下文引用")
                    .accessibilityAction(named: String(localized: "打开 @ 上下文引用")) {
                        viewModel.openMentionPicker(manual: true)
                    }

                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(alignment: .center, spacing: 6) {
                            ModelSwitchChipButton(
                                displayName: viewModel.activeModelDisplayName,
                                foregroundColor: modelChipForegroundColor,
                                backgroundColor: modelChipBackgroundColor,
                                borderColor: modelChipBorderColor,
                                providerKind: viewModel.activeModelProviderKind,
                                activeModelID: viewModel.activeModel,
                                isAnimating: viewModel.isActivelyRunning || viewModel.isAwaitingResponse,
                                pickerState: modelPickerState,
                                onToggle: {
                                    withAnimation(.easeInOut(duration: 0.15)) {
                                        viewModel.toggleModel()
                                    }
                                },
                                onSelectModel: { modelId in
                                    withAnimation(.easeInOut(duration: 0.15)) {
                                        viewModel.selectModel(modelId)
                                    }
                                },
                                onChipInteracted: {
                                    dismissModelLongPressTip()
                                    dismissFavoriteModelsTip()
                                },
                                onLongPressUsed: {
                                    markModelLongPressTipSeen()
                                },
                                onAnchorMounted: {
                                    scheduleModelLongPressTipIfNeeded()
                                    scheduleFavoriteModelsTipIfNeeded()
                                }
                            )

                            if AppSettings.shared.showInputBarPermissionChip {
                                PermissionChipButton(
                                    effectiveMode: viewModel.effectiveConversationPermissionMode,
                                    compactLabel: viewModel.conversationPermissionCompactLabel,
                                    isOverridden: viewModel.isConversationPermissionOverridden,
                                    globalMode: viewModel.permissionState.effectiveGlobalMode,
                                    showSandbox: viewModel.permissionState.showSandboxLabels,
                                    pickerState: permissionPickerState,
                                    onCycleMode: {
                                        markChatToolsPermissionTipSeen()
                                        if modelPickerState.isPresented { modelPickerState.dismiss() }
                                        if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                                        if commitPickerState.isPresented { commitPickerState.dismiss() }
                                        let nextMode = PermissionSlidePickerState.nextMode(after: viewModel.effectiveConversationPermissionMode)
                                        Task {
                                            await viewModel.updateConversationPermissionMode(nextMode, triggerHaptic: false)
                                        }
                                    },
                                    onSelectMode: { chosen in
                                        markChatToolsPermissionTipSeen()
                                        Task {
                                            await viewModel.updateConversationPermissionMode(chosen, triggerHaptic: false)
                                        }
                                    },
                                    onWillOpen: {
                                        if modelPickerState.isPresented { modelPickerState.dismiss() }
                                        if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                                        if commitPickerState.isPresented { commitPickerState.dismiss() }
                                    }
                                )
                            }

                            ForEach(viewModel.selectedSlashCommands) { command in
                                SlashCommandChipView(command: command) {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.easeInOut(duration: 0.15)) {
                                        viewModel.removeSlashCommand(command)
                                    }
                                }
                                .transition(.scale(scale: 0.9).combined(with: .opacity))
                            }

                            WorkflowChipButton(
                                pickerState: workflowPickerState,
                                onOpenSheet: {
                                    isInputFocused = false
                                    workflowSheetStartInEditMode = false
                                    showWorkflowTemplateSheet = true
                                },
                                onSelectTemplate: { templatePrompt in
                                    viewModel.applyWorkflowTemplate(templatePrompt)
                                    isInputFocused = true
                                },
                                onOpenSetup: {
                                    isInputFocused = false
                                    workflowSheetStartInEditMode = true
                                    showWorkflowTemplateSheet = true
                                },
                                onWillOpen: {
                                    viewModel.ensureSlashCommands()
                                    if modelPickerState.isPresented {
                                        modelPickerState.dismiss()
                                    }
                                    if permissionPickerState.isPresented {
                                        permissionPickerState.dismiss()
                                    }
                                }
                            )

                            if viewModel.hasGitChanges {
                                CommitChipButton(
                                    label: viewModel.gitChipLabel,
                                    canCommit: viewModel.hasUncommittedFiles,
                                    pickerState: commitPickerState,
                                    onTap: {
                                        isInputFocused = false
                                        viewModel.openGitSheet()
                                    },
                                    onSelectAction: { action in
                                        viewModel.inputText = action
                                        isInputFocused = true
                                    },
                                    onWillOpen: {
                                        if modelPickerState.isPresented { modelPickerState.dismiss() }
                                        if permissionPickerState.isPresented { permissionPickerState.dismiss() }
                                        if workflowPickerState.isPresented { workflowPickerState.dismiss() }
                                    }
                                )
                            }

                            if viewModel.hasSessionChanges {
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    isInputFocused = false
                                    viewModel.openChangesSheet()
                                } label: {
                                    Text(String(localized: "变更"))
                                        .font(.system(size: 12.5, weight: .medium))
                                        .foregroundColor(.primary.opacity(0.88))
                                        .padding(.horizontal, 12)
                                        .frame(height: 30)
                                        .background(Color.primary.opacity(0.07))
                                        .clipShape(Capsule())
                                        .overlay(
                                            Capsule()
                                                .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 2)
                        .padding(.vertical, 2)
                    }
                    .frame(height: 36)
                    .fixedSize(horizontal: false, vertical: true)

                    ChatComposerBottomTrailingCluster(
                        viewModel: viewModel,
                        voiceCall: voiceCall,
                        dictationManager: dictationManager,
                        sendPickerState: sendPickerState,
                        expandedComposerState: expandedComposerState,
                        isInputFocused: isInputFocused,
                        onSend: handleSend,
                        onAlternateSend: handleAlternateSend,
                        onSelectSlideAction: handleSendSlideAction,
                        onCancel: handleCancel,
                        onStartVoiceCall: handleStartVoiceCall,
                        onStartDictation: { source, isHold in
                            handleStartDictation(source: source, isHoldToTalk: isHold)
                        },
                        onFinishAlwaysMicAutoSend: handleFinishAlwaysMicAutoSend,
                        onCancelAlwaysMic: { dictationManager.cancel() },
                        onShortTapAlwaysMicHint: handleShortTapAlwaysMicHint,
                        onStartLockedAlwaysMic: {
                            isInputFocused = false
                            handleStartDictation(source: .alwaysMic, isHoldToTalk: false, startLocked: true)
                        }
                    )
                }
                .padding(.horizontal, 10)
                .padding(.top, 4)
                .padding(.bottom, 9)
                .fixedSize(horizontal: false, vertical: true)
                .zIndex(2)
            }
            .clipShape(composerShape)
            .background {
                ComposerGlassCardBackground(shape: composerShape)
                    .shadow(color: Color.black.opacity(0.22), radius: 16, x: 0, y: 5)
            }
            .overlay(alignment: .top) {
                ComposerGlassCardBorder(shape: composerShape)
            }
            .padding(.horizontal, 12)
            .padding(.bottom, chatBottomPadding)
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.width.rounded()
            } action: { newWidth in
                guard !isPoppingBack else { return }
                if newWidth > 0, abs(inputBarRowWidth - newWidth) > 0.5 {
                    DispatchQueue.main.async {
                        guard !isPoppingBack else { return }
                        if abs(inputBarRowWidth - newWidth) > 0.5 {
                            inputBarRowWidth = newWidth
                        }
                    }
                }
            }
            .animation(.easeInOut(duration: 0.15), value: viewModel.selectedSlashCommands)
        }
        .opacity(dictationManager.isAlwaysMicCardActive ? 0 : 1)
        .allowsHitTesting(!dictationManager.isHoldLocked && !dictationManager.isAutoSendingHoldResult)
        .overlay(alignment: .bottom) {
            if dictationManager.isAlwaysMicCardActive {
                AlwaysVisibleMicGestureCard(
                    dictationManager: dictationManager,
                    isWidePad: horizontalSizeClass == .regular,
                    onDelete: { dictationManager.cancel() },
                    onStopToEdit: handleStopLockedDictationToEdit,
                    onSend: handleSendLockedDictation
                )
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, 12)
                .padding(.top, 8)
                .padding(.bottom, max(8, chatBottomPadding))
                .allowsHitTesting(dictationManager.isHoldLocked)
                .transition(.opacity.combined(with: .scale(scale: 0.98, anchor: .bottom)))
            }
        }
        .padding(.top, 4)
        .readableChatWidth(horizontalSizeClass == .regular)
    }

    /// 非破坏性全屏长文编辑浮层宿主（独立观察 expandedComposerState，展开/收起零 ChatView.body 重绘）
    @ViewBuilder
    var expandedComposerOverlayHost: some View {
        ChatExpandedComposerOverlayHost(
            expandedState: expandedComposerState,
            viewModel: viewModel,
            voiceCall: voiceCall,
            dictationManager: dictationManager,
            sendPickerState: sendPickerState,
            isInputFocused: $isInputFocused,
            isSlashPickerDismissed: $isSlashPickerDismissed,
            isRegularWidth: horizontalSizeClass == .regular,
            bottomPadding: chatBottomPadding,
            chatAreaHeight: chatAreaHeight,
            onSelectWorkflow: {
                expandedComposerState.dismiss(animated: false)
                showWorkflowTemplateSheet = true
            },
            onOpenAttachmentSheet: {
                if AppSettings.shared.useGlassAttachmentPopover {
                    withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                        showAttachmentSheet.toggle()
                    }
                } else {
                    isInputFocused = false
                    showAttachmentSheet = true
                }
            },
            onPreviewImageAt: { index in
                isInputFocused = false
                let draftImages = viewModel.selectedImageData.map { IdentifiableImage(imageData: $0) }
                previewDraftGallery = ImageGalleryData(items: draftImages, initialIndex: index)
            },
            onPreviewVideo: { videoItem in
                isInputFocused = false
                previewVideoItem = videoItem
            },
            onRemoveImageAt: { index in
                removeImage(at: index)
            },
            onPasteImages: { images in
                handlePickedImages(images)
            },
            onSend: handleSend,
            onAlternateSend: handleAlternateSend,
            onSelectSlideAction: handleSendSlideAction,
            onCancel: handleCancel,
            onStartVoiceCall: handleStartVoiceCall,
            onStartDictation: { source, isHold in
                handleStartDictation(source: source, isHoldToTalk: isHold)
            }
        )
    }
    // hasSendableDraft / isSendDisabled 仅在 ChatClassicInputTextAndSendRow / ChatComposerBottomTrailingCluster 内部计算：
    // 不要在 ChatView 上重新声明并在 body 中读取，否则会把 inputText 订阅带回 ChatView.body，打字时整页重绘。

    private var modelChipForegroundColor: Color {
        viewModel.activeModelProviderKind.accentColor
    }

    private var modelChipBackgroundColor: Color {
        modelChipForegroundColor.opacity(0.12)
    }

    private var modelChipBorderColor: Color {
        modelChipForegroundColor.opacity(0.35)
    }

    /// 建议气泡的最大宽度：优先沿首行向右延伸（顺势将模型胶囊挤出可视区），
    /// 直至占满 `+` 右侧整行可视宽度仍放不下时，再原地折成多行完整展示。
    private var suggestedChipMaxWidth: CGFloat {
        guard inputBarRowWidth > 0 else { return 300 }
        // 16pt 左侧外边距 + 34pt (+) + 8pt 间距 + 16pt 右侧可视留白 = 74pt
        let available = inputBarRowWidth - 74
        return max(180, available)
    }
}

