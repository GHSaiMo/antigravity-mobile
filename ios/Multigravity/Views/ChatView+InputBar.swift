import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit
import ImageIO

private final class DraftImageThumbnailCache: @unchecked Sendable {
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
    let isSplitDetail: Bool
    let onPushTransitionComplete: () -> Void
    let onRequestSafePop: () -> Void

    var body: some View {
        SwipeBackEnabler(
            isDisabled: expandedComposerState.isExpanded
                || modelPickerState.isPresented
                || permissionPickerState.isPresented
                || workflowPickerState.isPresented
                || commitPickerState.isPresented,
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
        dismissKeyboardOnSend()
        scrollHUD.enterFollowingBottom(clearEntrySettle: true)
        viewModel.suggestedResponses = []
        viewModel.suggestedResponseSource = ""
        viewModel.dismissedPredictedSuggestion = nil
        Task {
            _ = await viewModel.sendMessage(text: chosen)
        }
    }

    private func handleStartDictation(
        source: DictationTriggerSource = .voiceButton,
        isHoldToTalk: Bool = false
    ) {
        if let gwUrl = AppSettings.shared.gatewayURL {
            dictationManager.start(
                cascadeId: viewModel.cascadeId,
                baseURL: gwUrl,
                initialText: viewModel.inputText,
                triggerSource: source,
                isHoldToTalk: isHoldToTalk,
                onTranscriptUpdate: { fullText in
                    viewModel.inputText = fullText
                },
                onError: { err in
                    viewModel.errorMessage = err
                }
            )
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
                        }
                    )

                    // 2.1 当前对话 Agent 审核模式快捷胶囊（默认关闭，需在「设置 → Agent 权限模式」中开启；轻点单会话循环三种权限，长按上滑快捷直选）
                    if AppSettings.shared.showInputBarPermissionChip {
                        PermissionChipButton(
                            effectiveMode: viewModel.effectiveConversationPermissionMode,
                            compactLabel: viewModel.conversationPermissionCompactLabel,
                            isOverridden: viewModel.isConversationPermissionOverridden,
                            globalMode: viewModel.permissionState.effectiveGlobalMode,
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
                                        let draftImages = viewModel.selectedImageData.compactMap { UIImage(data: $0) }.map { IdentifiableImage(image: $0) }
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

            if dictationManager.isDictating {
                DictationActiveBar(dictationManager: dictationManager)
            }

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
                expandedComposerState: expandedComposerState,
                isInputFocused: $isInputFocused,
                isSlashPickerDismissed: $isSlashPickerDismissed,
                bottomPadding: chatBottomPadding,
                onExpandComposer: presentExpandedComposer,
                onPasteImages: { images in handlePickedImages(images) },
                onSend: handleSend,
                onCancel: handleCancel,
                onStartVoiceCall: handleStartVoiceCall,
                onStartDictation: handleStartDictation
            )
        }
        .readableChatWidth(horizontalSizeClass == .regular)
        .background(Color(uiColor: .systemBackground))
        .overlay(
            Divider(), alignment: .top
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

            if dictationManager.isDictating {
                DictationActiveBar(dictationManager: dictationManager)
            }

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
                                            let draftImages = viewModel.selectedImageData.compactMap { UIImage(data: $0) }.map { IdentifiableImage(image: $0) }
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
                    onPasteImages: { images in handlePickedImages(images) },
                    onStartDictation: handleStartDictation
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
                                }
                            )

                            if AppSettings.shared.showInputBarPermissionChip {
                                PermissionChipButton(
                                    effectiveMode: viewModel.effectiveConversationPermissionMode,
                                    compactLabel: viewModel.conversationPermissionCompactLabel,
                                    isOverridden: viewModel.isConversationPermissionOverridden,
                                    globalMode: viewModel.permissionState.effectiveGlobalMode,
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
                        isInputFocused: isInputFocused,
                        onSend: handleSend,
                        onCancel: handleCancel,
                        onStartVoiceCall: handleStartVoiceCall,
                        onStartDictation: handleStartDictation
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
                let draftImages = viewModel.selectedImageData.compactMap { UIImage(data: $0) }.map { IdentifiableImage(image: $0) }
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
            onCancel: handleCancel,
            onStartVoiceCall: handleStartVoiceCall,
            onStartDictation: handleStartDictation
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

private struct ChatFloatingSlashPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    var expandedComposerState: ChatExpandedComposerState? = nil
    @Binding var isSlashPickerDismissed: Bool
    let currentViewportHeight: CGFloat
    var onSelectWorkflow: (() -> Void)? = nil

    private var activeCursorOffset: Int? {
        guard !viewModel.isInputMarkedTextActive, viewModel.inputSelectionUTF16.length == 0 else {
            return nil
        }
        let len = (viewModel.inputText as NSString).length
        let loc = viewModel.inputSelectionUTF16.location
        guard loc >= 0 && loc <= len else { return len }
        return loc
    }

    var body: some View {
        if !(expandedComposerState?.isExpanded ?? false),
           GatewayCompatStore.shared.isAvailable(GatewayFeature.slash),
           !viewModel.showMentionPicker,
           !isSlashPickerDismissed,
           let cursor = activeCursorOffset,
           let slashMatch = SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: cursor) {
            let maxTotal = currentViewportHeight > 0 ? min(max(currentViewportHeight - 12, 120), 360) : 300
            let maxList = max(maxTotal - 46, 74)
            SlashCommandPickerView(
                commands: SlashCommandFilter.filter(viewModel.slashCommands, query: slashMatch.query),
                selectedNames: Set(viewModel.selectedSlashCommands.map(\.name)),
                isLoading: viewModel.isLoadingSlashCommands,
                maxListHeight: maxList,
                onSelect: { cmd in
                    isSlashPickerDismissed = false
                    if cmd.name.lowercased() == "workflow" {
                        viewModel.stripTrailingSlashQuery(cursorUTF16Offset: cursor)
                        onSelectWorkflow?()
                    } else {
                        viewModel.selectSlashCommand(cmd, cursorUTF16Offset: cursor)
                    }
                },
                onDismiss: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.easeOut(duration: 0.18)) {
                        isSlashPickerDismissed = true
                    }
                }
            )
            .padding(.horizontal, 12)
            .padding(.bottom, 8)
            .zIndex(100)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 6)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
            .onAppear { viewModel.ensureSlashCommands() }
        }
    }
}

private struct ChatComposerActionButton: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let compact: Bool
    let hasSendableDraft: Bool
    let isSendDisabled: Bool
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    var body: some View {
        let diameter: CGFloat = compact ? 36 : 44
        let arrowSize: CGFloat = compact ? 15.5 : 18
        let stopSize: CGFloat = compact ? 13 : 15

        let showVoiceModeButton = (dictationManager.isDictating && dictationManager.triggerSource == .voiceButton)
            || (!voiceCall.isInCall
                && !hasSendableDraft
                && !viewModel.isSending
                && !viewModel.isActivelyRunning
                && AppSettings.shared.enableVoiceMode)

        if showVoiceModeButton {
            // 听写进行中保持同一分支挂载 VoiceModeButton，避免流式回字令 hasSendableDraft 变 true 后
            // 瞬间卸载按钮换上发送键，导致 DragGesture.onEnded 失火、松手后 DictationActiveBar 滞留。
            VoiceModeButton(
                diameter: diameter,
                isDictating: dictationManager.isDictating && dictationManager.triggerSource == .voiceButton,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: { onStartDictation(.voiceButton, true) },
                onStopDictation: {
                    if dictationManager.isDictating {
                        dictationManager.stop()
                    }
                }
            )
            .transition(.scale.combined(with: .opacity))
        } else if voiceCall.isInCall && !hasSendableDraft {
            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                voiceCall.endCall()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color.red)
                        .frame(width: diameter, height: diameter)
                        .shadow(color: Color.red.opacity(0.28), radius: 4, x: 0, y: 2)

                    Image(systemName: "phone.down.fill")
                        .font(.system(size: compact ? 14 : 16, weight: .bold))
                        .foregroundColor(.white)
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel("挂断实时语音通话")
            .transition(.scale.combined(with: .opacity))
        } else if hasSendableDraft {
            Button(action: onSend) {
                ZStack {
                    Circle()
                        .fill(isSendDisabled ? Color(uiColor: .tertiarySystemFill) : Color.indigo)
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(isSendDisabled ? 0.22 : 0), lineWidth: 0.8)
                        )

                    Image(systemName: "arrow.up")
                        .font(.system(size: arrowSize, weight: .semibold))
                        .foregroundColor(isSendDisabled ? Color(uiColor: .tertiaryLabel) : .white)
                }
            }
            .disabled(isSendDisabled)
            .buttonStyle(.plain)
            .keyboardShortcut(.return, modifiers: .command)
            .transition(.scale.combined(with: .opacity))
        } else if viewModel.isSending || (viewModel.isActivelyRunning && viewModel.isPostSendStopGuarded) {
            // 发送后的短暂防误触保护态（0.65s）：吞掉手指连点/二次回弹点击，防止把刚发出的消息误点成停止
            Button(action: {}) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.18), lineWidth: 0.8)
                        )

                    if viewModel.isSending {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.indigo)
                    } else {
                        Image(systemName: "stop.fill")
                            .font(.system(size: stopSize, weight: .bold))
                            .foregroundColor(.secondary.opacity(0.38))
                    }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "消息发送中"))
            .transition(.scale.combined(with: .opacity))
        } else if !viewModel.isActivelyRunning && !AppSettings.shared.enableVoiceMode {
            Button(action: onSend) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .tertiarySystemFill))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.22), lineWidth: 0.8)
                        )

                    Image(systemName: "arrow.up")
                        .font(.system(size: arrowSize, weight: .semibold))
                        .foregroundColor(Color(uiColor: .tertiaryLabel))
                }
            }
            .disabled(true)
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        } else {
            Button(action: onCancel) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.25), lineWidth: 0.8)
                        )

                    Image(systemName: "stop.fill")
                        .font(.system(size: stopSize, weight: .bold))
                        .foregroundColor(.red)
                }
            }
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        }
    }
}

private struct ComposerGlassCardBackground<S: Shape>: View {
    @Environment(\.colorScheme) private var colorScheme
    let shape: S

    var body: some View {
        // 使用纯几何 Shape 填充替代全尺寸实时 .ultraThinMaterial + 复合视图阴影，
        // 消除 120Hz 滚动时的全屏离屏高斯模糊与透明通道阴影重算。
        shape.fill(
            colorScheme == .dark
                ? Color(red: 0.115, green: 0.12, blue: 0.14)
                : Color(uiColor: .secondarySystemGroupedBackground)
        )
    }
}

private struct ComposerGlassCardBorder<S: InsettableShape>: View {
    @Environment(\.colorScheme) private var colorScheme
    let shape: S

    var body: some View {
        shape
            .strokeBorder(
                LinearGradient(
                    colors: colorScheme == .dark
                        ? [Color.white.opacity(0.18), Color.white.opacity(0.07)]
                        : [Color.black.opacity(0.10), Color.black.opacity(0.05)],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                ),
                lineWidth: 0.85
            )
            .allowsHitTesting(false)
    }
}

/// 仅在存在 Continue / Proceed 或 AI 建议气泡时才挂载在输入框毛玻璃卡片上方，平时高度为 0。
private struct ChatContextualTopStripHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isInputFocused: Bool
    let maxChipWidth: CGFloat
    let onContinue: () -> Void
    let onInsertContinue: () -> Void
    let onProceed: () -> Void
    let onSendSuggestion: (String) -> Void

    private var hasVisibleSuggestions: Bool {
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

    var body: some View {
        if viewModel.isLatestMessageError || viewModel.canProceed || hasVisibleSuggestions {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 8) {
                    if viewModel.isLatestMessageError {
                        Button(action: onContinue) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text(String(localized: "继续"))
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(Capsule())
                            .shadow(color: Color.blue.opacity(0.32), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        .contextMenu {
                            Button {
                                onInsertContinue()
                            } label: {
                                Label("填入输入框", systemImage: "square.and.pencil")
                            }
                        }
                        if AppSettings.shared.useFloatingComposer {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await viewModel.dismissCurrentAttention(kind: "error") }
                            } label: {
                                Text(String(localized: "忽略"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 11)
                                    .frame(height: 32)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule().stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    if viewModel.canProceed {
                        Button(action: onProceed) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text(String(localized: "继续执行"))
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(Capsule())
                            .shadow(color: Color.blue.opacity(0.32), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        if AppSettings.shared.useFloatingComposer {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await viewModel.dismissCurrentAttention(kind: "proceed") }
                            } label: {
                                Text(String(localized: "忽略"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 11)
                                    .frame(height: 32)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule().stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    ChatSuggestedReplyChipsHost(
                        viewModel: viewModel,
                        isInputFocused: $isInputFocused,
                        maxChipWidth: maxChipWidth,
                        onSendSuggestion: onSendSuggestion
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, 2)
            }
            .transition(.opacity.combined(with: .move(edge: .bottom)))
        }
    }
}

private struct ChatComposerBottomTrailingCluster: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let isInputFocused: Bool
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var showInlineMicButton: Bool {
        let isHoldingInputBox = dictationManager.isDictating && dictationManager.triggerSource == .inputBox
        let isHoldingVoiceBtn = dictationManager.isDictating && dictationManager.triggerSource == .voiceButton
        return AppSettings.shared.enableVoiceMode
            && !voiceCall.isInCall
            && !isHoldingInputBox
            && !isHoldingVoiceBtn
            && (hasSendableDraft || isInputFocused || dictationManager.triggerSource == .inlineMic)
    }

    var body: some View {
        HStack(spacing: 8) {
            if showInlineMicButton {
                InlineMicDictationButton(
                    dictationManager: dictationManager,
                    onStartDictation: onStartDictation
                )
            }

            ChatComposerActionButton(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                compact: true,
                hasSendableDraft: hasSendableDraft,
                isSendDisabled: isSendDisabled,
                onSend: onSend,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
        .animation(.easeInOut(duration: 0.18), value: hasSendableDraft)
        .animation(.easeInOut(duration: 0.18), value: isInputFocused)
        .animation(.easeInOut(duration: 0.2), value: viewModel.isActivelyRunning)
        .animation(.easeInOut(duration: 0.2), value: voiceCall.isInCall)
    }
}

private enum ChatComposerTypingDetector {
    @MainActor
    static func handleTextChange(
        oldText: String,
        newText: String,
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Binding<Bool>
    ) {
        let len = (newText as NSString).length
        let cursor = viewModel.inputSelectionUTF16.length == 0
            ? max(0, min(viewModel.inputSelectionUTF16.location, len))
            : len
        let newMatch = SlashCommandFilter.match(in: newText, cursorUTF16Offset: cursor)
        if newMatch == nil {
            isSlashPickerDismissed.wrappedValue = false
        } else if let m = newMatch, m.query.isEmpty, newText.count > oldText.count {
            // Newly typed "/" anywhere (start, middle, or end) always re-opens picker
            isSlashPickerDismissed.wrappedValue = false
        }
        detectAtMentionTyping(oldText: oldText, newText: newText, cursorUTF16Offset: cursor, viewModel: viewModel)
    }

    @MainActor
    static func handleSelectionChange(
        newSelection: NSRange,
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Binding<Bool>
    ) {
        guard !viewModel.isInputMarkedTextActive else { return }
        guard newSelection.length == 0 else {
            isSlashPickerDismissed.wrappedValue = false
            if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
                viewModel.closeMentionPicker(userDismissed: false)
            }
            return
        }
        if SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: newSelection.location) == nil {
            isSlashPickerDismissed.wrappedValue = false
        }
        detectAtMentionTyping(oldText: viewModel.inputText, newText: viewModel.inputText, cursorUTF16Offset: newSelection.location, viewModel: viewModel)
    }

    @MainActor
    static func detectAtMentionTyping(
        oldText: String,
        newText: String,
        cursorUTF16Offset: Int,
        viewModel: ChatViewModel
    ) {
        guard !viewModel.isInputMarkedTextActive else { return }
        if let query = SlashCommandFilter.atMentionQuery(of: newText, cursorUTF16Offset: cursorUTF16Offset) {
            if query.isEmpty && newText.count > oldText.count {
                // 刚敲出新的 "@" 时解除之前针对旧片段的关闭静音
                viewModel.isMentionPickerDismissedForCurrentAt = false
            }
            if viewModel.isMentionPickerDismissedForCurrentAt {
                return
            }
            if !viewModel.showMentionPicker {
                viewModel.openMentionPicker(query: query, manual: false)
            } else if !viewModel.isMentionPickerManual {
                viewModel.scheduleMentionSearch(query: query)
            }
            return
        }
        viewModel.isMentionPickerDismissedForCurrentAt = false
        if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
            viewModel.closeMentionPicker(userDismissed: false)
        }
    }
}

/// 经典底部输入栏的胶囊输入框与右侧 44×44 发送/停止/语音主按钮行。
/// 独立为子 View 以隔离 viewModel.inputText 的 @Observable 订阅，避免打字时重绘整个 ChatView.body。
private struct ChatClassicInputTextAndSendRow: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let expandedComposerState: ChatExpandedComposerState
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let bottomPadding: CGFloat
    let onExpandComposer: () -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var isHoldingInputBoxLocal = false
    @State private var hasAtLeastThreeVisualLines = false

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var hasAtLeastThreeExplicitLines: Bool {
        var newlineCount = 0
        for scalar in viewModel.inputText.unicodeScalars where scalar.value == 10 {
            newlineCount += 1
            if newlineCount >= 2 { return true }
        }
        return false
    }

    /// 仅当输入内容实际达到 3 行及以上（含 ≥2 个换行或自动折满 3 行）时才在输入框右上角露出全屏展开按钮，
    /// 为右下角麦克风按钮留足垂直间距，避免 2 行时上下两按钮贴紧重叠。
    private var shouldShowInlineExpandButton: Bool {
        !viewModel.inputText.isEmpty && (hasAtLeastThreeVisualLines || hasAtLeastThreeExplicitLines)
    }

    private var isHoldVoiceReady: Bool {
        !isInputFocused
            && viewModel.inputText.isEmpty
            && AppSettings.shared.enableVoiceMode
            && !voiceCall.isInCall
            && !dictationManager.isDictating
    }

    private var isHoldingInputBox: Bool {
        isHoldingInputBoxLocal || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
    }

    private var showInlineMicButton: Bool {
        AppSettings.shared.enableVoiceMode
            && !voiceCall.isInCall
            && !isHoldingInputBox
            && (isInputFocused || !viewModel.inputText.isEmpty || dictationManager.triggerSource == .inlineMic)
    }

    private var placeholderText: String {
        if isHoldVoiceReady {
            return String(localized: "可按住 转文字")
        }
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "发送对 Agent 的指令...")
    }

    private var capsuleFillColor: Color {
        if isHoldingInputBox {
            return dictationManager.isCancellingHold
                ? Color.red.opacity(0.12)
                : Color.indigo.opacity(0.11)
        }
        return Color(uiColor: .secondarySystemBackground)
    }

    private var capsuleStrokeColor: Color {
        if isHoldingInputBox {
            return dictationManager.isCancellingHold
                ? Color.red.opacity(0.50)
                : Color.indigo.opacity(0.42)
        }
        return Color.primary.opacity(0.06)
    }

    var body: some View {
        HStack(alignment: .bottom, spacing: 10) {
            ZStack(alignment: .topTrailing) {
                BracketPlaceholderUITextView(
                    text: $viewModel.inputText,
                    placeholder: placeholderText,
                    placeholderAlignment: isHoldVoiceReady ? .center : .natural,
                    isFocused: $isInputFocused,
                    pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                    pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                    selectionUTF16: $viewModel.inputSelectionUTF16,
                    isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                    pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                    isExpanded: false,
                    isActiveHost: !expandedComposerState.isExpandedHostActive,
                    maxCollapsedLines: 5,
                    fontSize: 16,
                    textContainerInset: UIEdgeInsets(
                        top: 11,
                        left: 14,
                        bottom: 11,
                        right: (shouldShowInlineExpandButton || showInlineMicButton) ? 40 : 14
                    ),
                    visualLineThreshold: 3,
                    onVisualLineThresholdChanged: { meets in
                        if hasAtLeastThreeVisualLines != meets {
                            hasAtLeastThreeVisualLines = meets
                        }
                    },
                    onPasteImages: onPasteImages
                )
                .frame(maxWidth: .infinity)
                .overlay {
                    if isHoldVoiceReady || isHoldingInputBox {
                        HoldToDictateInputOverlay(
                            dictationManager: dictationManager,
                            isHoldingLocal: $isHoldingInputBoxLocal,
                            onTapFocus: { isInputFocused = true },
                            onStartDictation: { onStartDictation(.inputBox, true) }
                        )
                    }
                }
                .overlay(alignment: .bottomTrailing) {
                    if showInlineMicButton {
                        InlineMicDictationButton(
                            dictationManager: dictationManager,
                            onStartDictation: onStartDictation
                        )
                        .padding(.bottom, 7)
                        .padding(.trailing, 7)
                        .transition(.opacity.combined(with: .scale(scale: 0.85)))
                    }
                }

                if shouldShowInlineExpandButton {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onExpandComposer()
                    } label: {
                        Image(systemName: "arrow.up.left.and.arrow.down.right")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                            .frame(width: 24, height: 24)
                            .background(Color(uiColor: .tertiarySystemFill).opacity(0.8), in: Circle())
                            .contentShape(Circle())
                    }
                    .buttonStyle(.plain)
                    .padding(.top, 7)
                    .padding(.trailing, 7)
                    .transition(.opacity.combined(with: .scale(scale: 0.85)))
                    .accessibilityLabel(String(localized: "展开全屏编辑"))
                }
            }
            .frame(minHeight: 44)
            .background(capsuleFillColor)
            .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 22, style: .continuous)
                    .stroke(capsuleStrokeColor, lineWidth: isHoldingInputBox ? 1.2 : 0.8)
            )
            .animation(.easeOut(duration: 0.16), value: shouldShowInlineExpandButton)
            .animation(.easeOut(duration: 0.16), value: showInlineMicButton)
            .animation(.easeOut(duration: 0.16), value: isHoldingInputBox)
            .animation(.easeOut(duration: 0.14), value: dictationManager.isCancellingHold)

            ChatComposerActionButton(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                compact: false,
                hasSendableDraft: hasSendableDraft,
                isSendDisabled: isSendDisabled,
                onSend: onSend,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
        .padding(.horizontal, 16)
        .padding(.bottom, bottomPadding)
        .animation(.easeInOut(duration: 0.2), value: viewModel.isActivelyRunning)
        .animation(.easeInOut(duration: 0.2), value: voiceCall.isInCall)
        .animation(.easeInOut(duration: 0.18), value: hasSendableDraft)
        .onChange(of: viewModel.inputText) { oldText, newText in
            if newText.isEmpty && hasAtLeastThreeVisualLines {
                hasAtLeastThreeVisualLines = false
            }
            ChatComposerTypingDetector.handleTextChange(
                oldText: oldText,
                newText: newText,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
        .onChange(of: viewModel.inputSelectionUTF16) { _, newSelection in
            ChatComposerTypingDetector.handleSelectionChange(
                newSelection: newSelection,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
    }
}

/// 悬浮 24pt 圆角输入框内的无边框多行文本区域（发送与语音按钮位于其下方的集成底栏）。
private struct ChatFloatingInputTextRow: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let expandedComposerState: ChatExpandedComposerState
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    var hasTopAttachments: Bool = false
    let onExpandComposer: () -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var isHoldingInputBoxLocal = false

    private var isHoldVoiceReady: Bool {
        !isInputFocused
            && viewModel.inputText.isEmpty
            && AppSettings.shared.enableVoiceMode
            && !voiceCall.isInCall
            && !dictationManager.isDictating
    }

    private var isHoldingInputBox: Bool {
        isHoldingInputBoxLocal || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
    }

    /// 仅当输入内容超过约 4 行（较长多行草稿）时才在文本区右上角露出全屏展开按钮，且置于独立安全内边距中永不裁切。
    private var shouldShowInlineExpandButton: Bool {
        let text = viewModel.inputText
        guard !text.isEmpty else { return false }
        let explicitLines = text.reduce(into: 1) { count, ch in
            if ch == "\n" { count += 1 }
        }
        if explicitLines >= 5 {
            return true
        }
        var visualUnits = 0
        for scalar in text.unicodeScalars {
            if scalar.value == 10 {
                visualUnits = ((visualUnits / 38) + 1) * 38
            } else {
                visualUnits += scalar.value > 0x2E7F ? 2 : 1
            }
        }
        return visualUnits >= 156
    }

    private var placeholderText: String {
        if isHoldVoiceReady {
            return String(localized: "可按住 转文字")
        }
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "发送对 Agent 的指令...")
    }

    var body: some View {
        ZStack(alignment: .topTrailing) {
            BracketPlaceholderUITextView(
                text: $viewModel.inputText,
                placeholder: placeholderText,
                placeholderAlignment: isHoldVoiceReady ? .center : .natural,
                isFocused: $isInputFocused,
                pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                selectionUTF16: $viewModel.inputSelectionUTF16,
                isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                isExpanded: false,
                isActiveHost: !expandedComposerState.isExpandedHostActive,
                maxCollapsedLines: hasTopAttachments ? 4 : 5,
                fontSize: 16,
                textContainerInset: UIEdgeInsets(
                    top: hasTopAttachments ? 8 : 11,
                    left: 14,
                    bottom: 8,
                    right: shouldShowInlineExpandButton ? 42 : 14
                ),
                onPasteImages: onPasteImages
            )
            .frame(maxWidth: .infinity)
            .clipped()
            .overlay {
                if isHoldVoiceReady || isHoldingInputBox {
                    HoldToDictateInputOverlay(
                        dictationManager: dictationManager,
                        isHoldingLocal: $isHoldingInputBoxLocal,
                        onTapFocus: { isInputFocused = true },
                        onStartDictation: { onStartDictation(.inputBox, true) }
                    )
                }
            }

            if shouldShowInlineExpandButton {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onExpandComposer()
                } label: {
                    Image(systemName: "arrow.up.left.and.arrow.down.right")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                        .background(Color.primary.opacity(0.07), in: Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .padding(.top, 8)
                .padding(.trailing, 10)
                .transition(.opacity.combined(with: .scale(scale: 0.86)))
                .accessibilityLabel(String(localized: "展开全屏编辑"))
            }
        }
        .frame(minHeight: 40)
        .background(
            isHoldingInputBox
                ? (dictationManager.isCancellingHold ? Color.red.opacity(0.10) : Color.indigo.opacity(0.08))
                : Color.clear
        )
        .animation(.easeOut(duration: 0.16), value: shouldShowInlineExpandButton)
        .animation(.easeOut(duration: 0.16), value: isHoldingInputBox)
        .animation(.easeOut(duration: 0.14), value: dictationManager.isCancellingHold)
        .onChange(of: viewModel.inputText) { oldText, newText in
            ChatComposerTypingDetector.handleTextChange(
                oldText: oldText,
                newText: newText,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
        .onChange(of: viewModel.inputSelectionUTF16) { _, newSelection in
            ChatComposerTypingDetector.handleSelectionChange(
                newSelection: newSelection,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
    }
}

/// 独立隔离在子视图中的全屏浮层附件栏：只订阅附件数组，不订阅 inputText，打字绝不触发主线程图片解码。
private struct ChatExpandedAttachmentStrip: View {
    @Bindable var viewModel: ChatViewModel
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void

    private var hasAnyAttachment: Bool {
        !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    var body: some View {
        if hasAnyAttachment {
            let videoFiles = viewModel.selectedFiles.filter(\.isVideo)
            let docFiles = viewModel.selectedFiles.filter { !$0.isVideo }
            VStack(alignment: .leading, spacing: 6) {
                if !viewModel.selectedImageData.isEmpty || !videoFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                                if let uiImage = DraftImageThumbnailCache.shared.thumbnail(for: data, maxPixelSize: 162) {
                                    ZStack(alignment: .topTrailing) {
                                        Button {
                                            onPreviewImageAt(index)
                                        } label: {
                                            Image(uiImage: uiImage)
                                                .resizable()
                                                .scaledToFill()
                                                .frame(width: 54, height: 54)
                                                .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                                                        .stroke(Color.primary.opacity(0.16), lineWidth: 0.8)
                                                )
                                        }
                                        .buttonStyle(.plain)

                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            onRemoveImageAt(index)
                                        } label: {
                                            ZStack {
                                                Circle()
                                                    .fill(Color.black.opacity(0.68))
                                                    .frame(width: 19, height: 19)
                                                Image(systemName: "xmark")
                                                    .font(.system(size: 9, weight: .bold))
                                                    .foregroundColor(.white)
                                            }
                                        }
                                        .buttonStyle(.plain)
                                        .padding(3.5)
                                        .accessibilityLabel(String(localized: "移除图片"))
                                    }
                                }
                            }

                            ForEach(videoFiles) { videoFile in
                                DraftVideoThumbnailTile(
                                    file: videoFile,
                                    draftKey: viewModel.draftKey,
                                    size: 54,
                                    cornerRadius: 11,
                                    onPreview: onPreviewVideo,
                                    onRemove: { viewModel.removeFile(videoFile.id) },
                                    onRetry: { viewModel.retryFileUpload(videoFile.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !docFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(docFiles) { file in
                                DraftFileChipView(
                                    file: file,
                                    onRemove: { viewModel.removeFile(file.id) },
                                    onRetry: { viewModel.retryFileUpload(file.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !viewModel.selectedContextItems.isEmpty {
                    ContextMentionsChipBar(
                        items: viewModel.selectedContextItems,
                        horizontalPadding: 16,
                        onRemove: { id in viewModel.removeContextItem(id: id) }
                    )
                    .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.top, 8)
            .padding(.bottom, 6)

            Divider().opacity(0.25)
        }
    }
}

/// 独立宿主视图：只有此处订阅 `expandedState.isMounted`，展开/收起时不触发 `ChatView.body` 重绘。
private struct ChatExpandedComposerOverlayHost: View {
    let expandedState: ChatExpandedComposerState
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let isRegularWidth: Bool
    let bottomPadding: CGFloat
    let chatAreaHeight: CGFloat
    let onSelectWorkflow: () -> Void
    let onOpenAttachmentSheet: () -> Void
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    var body: some View {
        if expandedState.isMounted {
            ChatExpandedComposerOverlay(
                expandedState: expandedState,
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                isInputFocused: $isInputFocused,
                isSlashPickerDismissed: $isSlashPickerDismissed,
                isRegularWidth: isRegularWidth,
                bottomPadding: bottomPadding,
                chatAreaHeight: chatAreaHeight,
                onSelectWorkflow: onSelectWorkflow,
                onOpenAttachmentSheet: onOpenAttachmentSheet,
                onPreviewImageAt: onPreviewImageAt,
                onPreviewVideo: onPreviewVideo,
                onRemoveImageAt: onRemoveImageAt,
                onPasteImages: onPasteImages,
                onSend: onSend,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
    }
}

/// 非破坏性全屏长文编辑浮层（叠加在对话上方，完整保留对话滚动位置、审批卡与所有 Sheet 宿主，支持全屏模型筛选切换）
private struct ChatExpandedComposerOverlay: View {
    @Environment(\.colorScheme) private var colorScheme
    let expandedState: ChatExpandedComposerState
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let isRegularWidth: Bool
    let bottomPadding: CGFloat
    let chatAreaHeight: CGFloat
    let onSelectWorkflow: () -> Void
    let onOpenAttachmentSheet: () -> Void
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var showModelFilterPanel: Bool = false
    @State private var selectedModelProviderFilter: String = "all"
    @State private var modelFilterQuery: String = ""
    @State private var overlayContainerHeight: CGFloat = 0

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var activeCursorUTF16Offset: Int? {
        let len = (viewModel.inputText as NSString).length
        guard viewModel.inputSelectionUTF16.length == 0 else { return nil }
        return max(0, min(viewModel.inputSelectionUTF16.location, len))
    }

    private var expandedPlaceholderText: String {
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "输入较长指令，支持 @ 引用上下文或 / 调用命令...")
    }

    private var hiddenSheetOffsetY: CGFloat {
        if overlayContainerHeight > 1 {
            return overlayContainerHeight
        }
        return max(chatAreaHeight + 120, 520)
    }

    var body: some View {
        let isPresented = expandedState.isVisualPresented
        let sheetShape = UnevenRoundedRectangle(
            topLeadingRadius: 20,
            bottomLeadingRadius: 0,
            bottomTrailingRadius: 0,
            topTrailingRadius: 20,
            style: .continuous
        )

        ZStack(alignment: .bottom) {
            // 纯单层遮罩淡入淡出，避免对整屏 ZStack 施加 .transition(.opacity) 引发离屏 Group Opacity 合成
            Color.black.opacity(isPresented ? 0.32 : 0)
                .ignoresSafeArea()
                .allowsHitTesting(isPresented)
                .onTapGesture {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isInputFocused = false
                    showModelFilterPanel = false
                    expandedState.dismiss(animated: true)
                }

            VStack(spacing: 0) {
                // 顶部极简栏：标题 + 模型筛选胶囊 + 收起按钮
                HStack(spacing: 8) {
                    Text(String(localized: "长文本编辑"))
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.24, dampingFraction: 0.90)) {
                            showModelFilterPanel.toggle()
                        }
                    } label: {
                        let accent = viewModel.activeModelProviderKind.accentColor
                        HStack(spacing: 4) {
                            Text(viewModel.activeModelDisplayName)
                                .font(.system(size: 12, weight: .semibold))
                                .lineLimit(1)
                            Image(systemName: showModelFilterPanel ? "chevron.up" : "chevron.down")
                                .font(.system(size: 9.5, weight: .bold))
                        }
                        .foregroundStyle(accent)
                        .padding(.horizontal, 10)
                        .frame(height: 28)
                        .background(accent.opacity(0.13), in: Capsule())
                        .overlay(
                            Capsule()
                                .stroke(accent.opacity(0.32), lineWidth: 0.8)
                        )
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "切换与筛选模型"))

                    Spacer(minLength: 4)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showModelFilterPanel = false
                        expandedState.dismiss(animated: true)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.down.right.and.arrow.up.left")
                                .font(.system(size: 11, weight: .semibold))
                            Text(String(localized: "收起"))
                                .font(.system(size: 12.5, weight: .semibold))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 10)
                        .frame(height: 28)
                        .background(Color.indigo.opacity(0.12), in: Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "收起全屏编辑"))
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)

                if showModelFilterPanel {
                    expandedModelFilterPanel
                        .transition(.opacity.combined(with: .move(edge: .top)))
                }

                Divider().opacity(0.35)

                DraftConflictBannerHost(viewModel: viewModel)
                    .padding(.top, 6)

                if dictationManager.isDictating {
                    DictationActiveBar(dictationManager: dictationManager)
                        .padding(.top, 6)
                }

                ChatExpandedAttachmentStrip(
                    viewModel: viewModel,
                    onPreviewImageAt: onPreviewImageAt,
                    onPreviewVideo: onPreviewVideo,
                    onRemoveImageAt: onRemoveImageAt
                )

                ZStack(alignment: .bottom) {
                    BracketPlaceholderUITextView(
                        text: $viewModel.inputText,
                        placeholder: expandedPlaceholderText,
                        isFocused: $isInputFocused,
                        pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                        pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                        selectionUTF16: $viewModel.inputSelectionUTF16,
                        isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                        pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                        isExpanded: true,
                        isActiveHost: expandedState.isExpandedHostActive,
                        fontSize: 16.5,
                        textContainerInset: UIEdgeInsets(top: 12, left: 16, bottom: 16, right: 16),
                        onDidBecomeFirstResponder: {
                            expandedState.claimExpandedHostImmediately()
                        },
                        onPasteImages: onPasteImages
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity)

                    VStack(spacing: 0) {
                        ChatFloatingSlashPopupHost(
                            viewModel: viewModel,
                            isSlashPickerDismissed: $isSlashPickerDismissed,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240),
                            onSelectWorkflow: onSelectWorkflow
                        )
                        ChatFloatingMentionPopupHost(
                            viewModel: viewModel,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240)
                        )
                    }
                    .padding(.horizontal, 4)
                    .padding(.bottom, 4)
                }

                Divider().opacity(0.3)

                // 克制的底栏：+ 附件 + @ 引用 + / 命令 + 字数 + 收起键盘 + 发送/停止按钮（375pt 小屏同样从容不挤）
                HStack(spacing: 8) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onOpenAttachmentSheet()
                    } label: {
                        Image(systemName: "plus")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(.primary)
                            .frame(width: 28, height: 28)
                            .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Circle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "添加附件"))

                    quickTriggerButton(symbol: "@", label: String(localized: "引用")) {
                        viewModel.isMentionPickerDismissedForCurrentAt = false
                        insertTriggerAtCursor("@")
                    }
                    quickTriggerButton(symbol: "/", label: String(localized: "命令")) {
                        isSlashPickerDismissed = false
                        insertTriggerAtCursor("/")
                    }

                    Spacer(minLength: 4)

                    if !viewModel.inputText.isEmpty {
                        Text(String(localized: "\(viewModel.inputText.count) 字", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 11.5).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                    }

                    if isInputFocused {
                        Button {
                            isInputFocused = false
                        } label: {
                            Image(systemName: "keyboard.chevron.compact.down")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 28, height: 28)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Circle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "收起键盘"))
                    }

                    if AppSettings.shared.enableVoiceMode && !voiceCall.isInCall && (hasSendableDraft || isInputFocused || dictationManager.triggerSource == .inlineMic) {
                        InlineMicDictationButton(
                            dictationManager: dictationManager,
                            onStartDictation: onStartDictation
                        )
                    }

                    ChatComposerActionButton(
                        viewModel: viewModel,
                        voiceCall: voiceCall,
                        dictationManager: dictationManager,
                        compact: true,
                        hasSendableDraft: hasSendableDraft,
                        isSendDisabled: isSendDisabled,
                        onSend: onSend,
                        onCancel: onCancel,
                        onStartVoiceCall: onStartVoiceCall,
                        onStartDictation: onStartDictation
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, max(bottomPadding, 10))
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .clipShape(sheetShape)
            // 仅对纯几何背景 Shape 投射阴影，彻底避免 CoreAnimation 对含 UITextView 的整屏复合 VStack 做逐帧离屏光栅化阴影计算
            .background {
                sheetShape
                    .fill(Color(uiColor: .systemBackground))
                    .shadow(color: Color.black.opacity(0.18), radius: 14, x: 0, y: -4)
            }
            .overlay {
                sheetShape
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
                    .allowsHitTesting(false)
            }
            .readableChatWidth(isRegularWidth)
            .padding(.top, 12)
            .ignoresSafeArea(.container, edges: .bottom)
            .offset(y: isPresented ? 0 : hiddenSheetOffsetY)
            .allowsHitTesting(isPresented)
        }
        .onGeometryChange(for: CGFloat.self) { proxy in
            proxy.size.height.rounded()
        } action: { newHeight in
            if newHeight > 1, abs(overlayContainerHeight - newHeight) > 1 {
                overlayContainerHeight = newHeight
            }
        }
        .onChange(of: expandedState.isExpandedHostActive) { _, isActive in
            if isActive && !isInputFocused {
                isInputFocused = true
            }
        }
    }

    @ViewBuilder
    private var expandedModelFilterPanel: some View {
        let store = ModelCatalogStore.shared
        let allFamilies = store.modelFamilies
        let hasOrch = allFamilies.contains(where: { $0.provider.lowercased() == "orchestrator" })
        let filterTabs: [(id: String, title: String)] = {
            var tabs: [(String, String)] = [
                ("all", String(localized: "全部")),
                ("gemini", "Gemini"),
                ("claude", "Claude")
            ]
            if hasOrch {
                tabs.append(("orchestrator", "Orch"))
            }
            return tabs
        }()

        let query = modelFilterQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let filteredFamilies = allFamilies.filter { family in
            let providerOK = selectedModelProviderFilter == "all" || family.provider.lowercased() == selectedModelProviderFilter
            guard providerOK else { return false }
            guard !query.isEmpty else { return true }
            if family.name.lowercased().contains(query) { return true }
            return family.variants.contains {
                $0.id.lowercased().contains(query) || $0.rawName.lowercased().contains(query)
            }
        }

        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(filterTabs, id: \.id) { tab in
                            let selected = selectedModelProviderFilter == tab.id
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.snappy(duration: 0.2, extraBounce: 0)) {
                                    selectedModelProviderFilter = tab.id
                                }
                            } label: {
                                Text(tab.title)
                                    .font(.system(size: 11.5, weight: selected ? .semibold : .medium))
                                    .foregroundStyle(selected ? Color.white : Color.primary.opacity(0.78))
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 4.5)
                                    .background(selected ? Color.indigo : Color.primary.opacity(0.07), in: Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                HStack(spacing: 4) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                    TextField(String(localized: "筛选模型"), text: $modelFilterQuery)
                        .font(.system(size: 12))
                        .textFieldStyle(.plain)
                        .autocorrectionDisabled()
                        .textInputAutocapitalization(.never)
                    if !modelFilterQuery.isEmpty {
                        Button {
                            modelFilterQuery = ""
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .font(.system(size: 11))
                                .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 8)
                .frame(width: 122, height: 27)
                .background(Color.primary.opacity(0.06), in: Capsule())
            }
            .padding(.horizontal, 14)

            ScrollView(.vertical, showsIndicators: true) {
                VStack(spacing: 6) {
                    ForEach(filteredFamilies) { family in
                        let isActiveFamily = family.variants.contains(where: { $0.id == viewModel.activeModel })
                        HStack(spacing: 8) {
                            Text(family.name)
                                .font(.system(size: 13, weight: isActiveFamily ? .semibold : .medium))
                                .foregroundStyle(isActiveFamily ? Color.indigo : Color.primary)
                                .lineLimit(1)

                            Spacer(minLength: 4)

                            HStack(spacing: 5) {
                                ForEach(family.variants) { variant in
                                    let isSelected = variant.id == viewModel.activeModel
                                    let pillLabel = Self.localizedVariantShortLabel(variant)
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        withAnimation(.easeInOut(duration: 0.15)) {
                                            viewModel.selectModel(variant.id)
                                            showModelFilterPanel = false
                                        }
                                    } label: {
                                        Text(pillLabel)
                                            .font(.system(size: 11.5, weight: isSelected ? .semibold : .medium))
                                            .foregroundStyle(isSelected ? Color.white : Color.secondary)
                                            .padding(.horizontal, 8.5)
                                            .padding(.vertical, 4)
                                            .background(
                                                isSelected ? Color.indigo : Color.primary.opacity(0.07),
                                                in: Capsule()
                                            )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                        .padding(.horizontal, 11)
                        .padding(.vertical, 7)
                        .background(
                            RoundedRectangle(cornerRadius: 11, style: .continuous)
                                .fill(Color.primary.opacity(isActiveFamily ? 0.07 : 0.035))
                        )
                    }
                }
                .padding(.horizontal, 14)
            }
            .frame(maxHeight: 176)
        }
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemBackground).opacity(0.55))
    }

    private static func localizedVariantShortLabel(_ variant: ModelVariant) -> String {
        let lang = AppUILanguage.current
        if let rank = variant.effortRank {
            if !lang.usesIdeographicComma {
                return rank.shortLabel
            }
            switch rank {
            case .low: return "低"
            case .medium: return "中"
            case .high: return "高"
            case .extra: return lang == .zhHant ? "極高" : (lang == .ja ? "最高" : "极高")
            }
        }
        let raw = variant.label.trimmingCharacters(in: .whitespacesAndNewlines)
        if raw.isEmpty || raw.lowercased() == "default" {
            switch lang {
            case .zhHans: return "选择"
            case .zhHant: return "選擇"
            case .ja: return "選択"
            case .vi: return "Chọn"
            case .ko: return "선택"
            case .ptBR: return "Escolher"
            case .ru: return "Выбрать"
            case .es: return "Elegir"
            case .de: return "Wählen"
            case .fr: return "Choisir"
            case .id: return "Pilih"
            case .th: return "เลือก"
            case .it: return "Scegli"
            case .pl: return "Wybierz"
            case .ar: return "اختيار"
            case .uk: return "Вибрати"
            case .he: return "בחירה"
            case .ms: return "Pilih"
            case .tr: return "Seç"
            case .en: return "Select"
            }
        }
        if raw.lowercased() == "thinking" || raw.lowercased() == "think" {
            switch lang {
            case .zhHans, .zhHant, .ja: return "思考"
            case .vi: return "Suy luận"
            case .ko: return "추론"
            case .ptBR: return "Raciocínio"
            case .ru: return "Думать"
            case .es: return "Pensar"
            case .de: return "Denken"
            case .fr: return "Réflexion"
            case .id: return "Nalar"
            case .th: return "คิด"
            case .it: return "Ragiona"
            case .pl: return "Myśl"
            case .ar: return "تفكير"
            case .uk: return "Думати"
            case .he: return "חשיבה"
            case .ms: return "Fikir"
            case .tr: return "Düşün"
            case .en: return "Think"
            }
        }
        return raw
    }

    private func quickTriggerButton(symbol: String, label: String, action: @escaping () -> Void) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        } label: {
            HStack(spacing: 3) {
                Text(symbol)
                    .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                    .foregroundStyle(.indigo)
                Text(label)
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }
            .padding(.horizontal, 9)
            .frame(height: 28)
            .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Capsule())
        }
        .buttonStyle(.plain)
    }

    private func insertTriggerAtCursor(_ symbol: String) {
        guard !viewModel.isInputMarkedTextActive else { return }
        let current = viewModel.inputText
        let cursorIdx = SlashCommandFilter.resolvedCursorIndex(in: current, utf16Offset: activeCursorUTF16Offset)
        let prefix = String(current[..<cursorIdx])
        let suffix = String(current[cursorIdx...])
        var toInsert = symbol
        if let prev = prefix.last {
            let needsBoundary: Bool
            if symbol == "@" {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "@" || prev == "." || prev == "_" || prev == "-"
            } else {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "/" || prev == ":" || prev == "." || prev == "_" || prev == "-"
            }
            if needsBoundary {
                toInsert = " " + symbol
            }
        }
        let updated = prefix + toInsert + suffix
        let nextOffset = (prefix + toInsert).utf16.count
        viewModel.inputText = updated
        viewModel.inputSelectionUTF16 = NSRange(location: nextOffset, length: 0)
        viewModel.pendingCursorUTF16Offset = nextOffset
        if !isInputFocused {
            isInputFocused = true
        }
    }
}

private struct NarrationPlayerBar: View {
    let player: NarrationAudioPlayer

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "speaker.wave.2.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.indigo)
            Text(player.statusLabel.isEmpty ? String(localized: "正在语音播报...") : player.statusLabel)
                .font(.system(size: 12, weight: .medium))
                .foregroundColor(.primary)
            Spacer()
            Button("停止") {
                player.stop()
            }
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundColor(.red)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(Color.indigo.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .padding(.horizontal, 16)
    }
}

private struct VoiceModeButton: View {
    var diameter: CGFloat = 44
    let isDictating: Bool
    let onStartVoiceCall: () -> Void
    let onStartDictation: () -> Void
    let onStopDictation: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var isPressing = false
    @State private var hasTriggeredDictation = false
    @State private var didStopDictationInCurrentPress = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    private var buttonFillColor: Color {
        if isDictating {
            return Color.indigo
        }
        if isPressing {
            return Color.indigo.opacity(colorScheme == .dark ? 0.32 : 0.22)
        }
        return Color.indigo.opacity(colorScheme == .dark ? 0.20 : 0.12)
    }

    private var buttonBorderColor: Color {
        if isDictating {
            return Color.white.opacity(0.35)
        }
        if isPressing {
            return Color.indigo.opacity(colorScheme == .dark ? 0.45 : 0.30)
        }
        return Color.indigo.opacity(colorScheme == .dark ? 0.30 : 0.18)
    }

    private var iconForegroundColor: Color {
        if isDictating {
            return .white
        }
        if colorScheme == .dark {
            return isPressing
                ? .white
                : Color(red: 165/255.0, green: 166/255.0, blue: 246/255.0)
        }
        return Color.indigo
    }

    var body: some View {
        ZStack {
            Circle()
                .fill(buttonFillColor)
                .frame(width: diameter, height: diameter)
                .overlay(
                    Circle()
                        .stroke(buttonBorderColor, lineWidth: isDictating ? 1.5 : 0.8)
                )
                .shadow(color: isDictating ? Color.indigo.opacity(0.4) : .clear, radius: isDictating ? 6 : 0, x: 0, y: isDictating ? 2 : 0)
                .scaleEffect(isDictating ? 1.08 : (isPressing ? 0.94 : 1.0))
                .animation(.spring(response: 0.25, dampingFraction: 0.7), value: isDictating)
                .animation(.spring(response: 0.2, dampingFraction: 0.7), value: isPressing)

            AntigravityVoiceShape()
                .fill(iconForegroundColor)
                .frame(width: round(diameter * 0.5), height: round(diameter * 0.5))
                .scaleEffect(isDictating ? 1.1 : 1.0)
        }
        .contentShape(Circle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .global)
                .updating($isGestureActive) { _, state, _ in
                    state = true
                }
                .onChanged { _ in
                    if !isPressing {
                        isPressing = true
                        hasTriggeredDictation = false
                        didStopDictationInCurrentPress = false
                        holdTask?.cancel()
                        holdTask = Task { @MainActor in
                            try? await Task.sleep(nanoseconds: 350_000_000)
                            if !Task.isCancelled && isPressing {
                                hasTriggeredDictation = true
                                UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                onStartDictation()
                            }
                        }
                    }
                }
                .onEnded { _ in
                    holdTask?.cancel()
                    holdTask = nil
                    let wasDictating = isDictating || hasTriggeredDictation
                    let alreadyStopped = didStopDictationInCurrentPress
                    isPressing = false
                    hasTriggeredDictation = false
                    didStopDictationInCurrentPress = false

                    if wasDictating {
                        // 按住说话，松手结束
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    } else if !alreadyStopped {
                        // 短按 Tap (<350ms) -> 进入实时语音通话
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStartVoiceCall()
                    }
                }
        )
        .onChange(of: isGestureActive) { wasActive, nowActive in
            // 兜底：若系统/布局中断导致 DragGesture 被取消而未触发 onEnded，
            // @GestureState 仍会重置为 false，确保听写状态不会滞留。
            if wasActive && !nowActive {
                holdTask?.cancel()
                holdTask = nil
                if isPressing {
                    let wasDictating = isDictating || hasTriggeredDictation
                    isPressing = false
                    hasTriggeredDictation = false
                    if wasDictating {
                        didStopDictationInCurrentPress = true
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        onStopDictation()
                    }
                }
            }
        }
        .onDisappear {
            holdTask?.cancel()
            holdTask = nil
            if isPressing && (isDictating || hasTriggeredDictation) {
                onStopDictation()
            }
            isPressing = false
            hasTriggeredDictation = false
            didStopDictationInCurrentPress = false
        }
        .accessibilityLabel(isDictating ? String(localized: "正在流式听写，松开结束") : String(localized: "实时语音对话，按住流式听写"))
        .accessibilityHint("短按开始实时语音对话，按住说话可进行流式听写")
        .accessibilityAction(named: String(localized: "实时语音对话")) {
            onStartVoiceCall()
        }
        .accessibilityAction(named: isDictating ? String(localized: "停止语音听写") : String(localized: "开始语音听写")) {
            if isDictating {
                onStopDictation()
            } else {
                onStartDictation()
            }
        }
    }
}

private struct HoldToDictateInputOverlay: View {
    let dictationManager: AudioDictationManager
    @Binding var isHoldingLocal: Bool
    let onTapFocus: () -> Void
    let onStartDictation: () -> Void

    @State private var isPressing = false
    @State private var hasTriggeredHold = false
    @State private var cancelledBeforeTrigger = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    private let cancelDragThreshold: CGFloat = -44

    var body: some View {
        Color.clear
            .contentShape(Rectangle())
            .highPriorityGesture(
                DragGesture(minimumDistance: 0, coordinateSpace: .global)
                    .updating($isGestureActive) { _, state, _ in
                        state = true
                    }
                    .onChanged { value in
                        if !isPressing {
                            isPressing = true
                            hasTriggeredHold = false
                            cancelledBeforeTrigger = false
                            holdTask?.cancel()
                            holdTask = Task { @MainActor in
                                try? await Task.sleep(nanoseconds: 280_000_000)
                                if !Task.isCancelled && isPressing && !cancelledBeforeTrigger {
                                    hasTriggeredHold = true
                                    isHoldingLocal = true
                                    UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                    onStartDictation()
                                }
                            }
                        } else if !hasTriggeredHold {
                            if hypot(value.translation.width, value.translation.height) > 16 {
                                cancelledBeforeTrigger = true
                                holdTask?.cancel()
                                holdTask = nil
                            }
                        } else {
                            let shouldCancel = value.translation.height < cancelDragThreshold
                            if dictationManager.isCancellingHold != shouldCancel {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                dictationManager.isCancellingHold = shouldCancel
                            }
                        }
                    }
                    .onEnded { _ in
                        holdTask?.cancel()
                        holdTask = nil
                        let wasHold = hasTriggeredHold || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
                        let wasMovedBeforeTrigger = cancelledBeforeTrigger
                        let shouldCancel = dictationManager.isCancellingHold
                        isPressing = false
                        hasTriggeredHold = false
                        cancelledBeforeTrigger = false
                        isHoldingLocal = false

                        if wasHold {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            if shouldCancel {
                                dictationManager.cancel()
                            } else {
                                dictationManager.stop()
                            }
                        } else if !wasMovedBeforeTrigger {
                            onTapFocus()
                        }
                    }
            )
            .onChange(of: isGestureActive) { wasActive, nowActive in
                if wasActive && !nowActive {
                    holdTask?.cancel()
                    holdTask = nil
                    if isPressing {
                        let wasHold = hasTriggeredHold || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
                        let shouldCancel = dictationManager.isCancellingHold
                        isPressing = false
                        hasTriggeredHold = false
                        cancelledBeforeTrigger = false
                        isHoldingLocal = false
                        if wasHold {
                            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                            if shouldCancel {
                                dictationManager.cancel()
                            } else {
                                dictationManager.stop()
                            }
                        }
                    }
                }
            }
            .onDisappear {
                holdTask?.cancel()
                holdTask = nil
                if isPressing && (hasTriggeredHold || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)) {
                    dictationManager.stop()
                }
                isPressing = false
                hasTriggeredHold = false
                cancelledBeforeTrigger = false
                isHoldingLocal = false
            }
            .accessibilityElement()
            .accessibilityLabel(String(localized: "可按住 转文字"))
            .accessibilityHint(String(localized: "正在转文字，松手完成 · 上滑取消"))
            .accessibilityAddTraits(.isButton)
            .accessibilityAction {
                onTapFocus()
            }
    }
}

private struct InlineMicDictationButton: View {
    let dictationManager: AudioDictationManager
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var isPressing = false
    @State private var hasTriggeredHold = false
    @State private var holdTask: Task<Void, Never>? = nil
    @GestureState private var isGestureActive = false

    private let cancelDragThreshold: CGFloat = -44

    private var isActiveHere: Bool {
        dictationManager.isDictating && dictationManager.triggerSource == .inlineMic
    }

    var body: some View {
        let cancelling = isActiveHere && dictationManager.isCancellingHold
        ZStack {
            Circle()
                .fill(
                    cancelling
                        ? Color.red
                        : (isActiveHere ? Color.indigo : (isPressing ? Color.primary.opacity(0.08) : Color.clear))
                )
                .frame(width: 30, height: 30)
                .scaleEffect(isActiveHere ? 1.08 : (isPressing ? 0.92 : 1.0))
                .animation(.spring(response: 0.22, dampingFraction: 0.72), value: isActiveHere)
                .animation(.spring(response: 0.18, dampingFraction: 0.75), value: isPressing)

            Image(systemName: cancelling ? "xmark" : (isActiveHere ? "mic.fill" : "mic"))
                .font(.system(size: isActiveHere ? 14 : 16, weight: .medium))
                .foregroundStyle(isActiveHere ? Color.white : Color.secondary)
        }
        .frame(width: 30, height: 30)
        .contentShape(Circle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .global)
                .updating($isGestureActive) { _, state, _ in
                    state = true
                }
                .onChanged { value in
                    if !isPressing {
                        isPressing = true
                        hasTriggeredHold = false
                        holdTask?.cancel()
                        if !dictationManager.isDictating {
                            holdTask = Task { @MainActor in
                                try? await Task.sleep(nanoseconds: 280_000_000)
                                if !Task.isCancelled && isPressing {
                                    hasTriggeredHold = true
                                    UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
                                    onStartDictation(.inlineMic, true)
                                }
                            }
                        }
                    } else if hasTriggeredHold {
                        let shouldCancel = value.translation.height < cancelDragThreshold
                        if dictationManager.isCancellingHold != shouldCancel {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            dictationManager.isCancellingHold = shouldCancel
                        }
                    }
                }
                .onEnded { _ in
                    holdTask?.cancel()
                    holdTask = nil
                    let wasHold = hasTriggeredHold
                    let shouldCancel = dictationManager.isCancellingHold
                    isPressing = false
                    hasTriggeredHold = false

                    if wasHold {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        if shouldCancel {
                            dictationManager.cancel()
                        } else {
                            dictationManager.stop()
                        }
                    } else {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        if dictationManager.isDictating {
                            dictationManager.stop()
                        } else {
                            onStartDictation(.inlineMic, false)
                        }
                    }
                }
        )
        .onChange(of: isGestureActive) { wasActive, nowActive in
            if wasActive && !nowActive {
                holdTask?.cancel()
                holdTask = nil
                if isPressing {
                    let wasHold = hasTriggeredHold
                    let shouldCancel = dictationManager.isCancellingHold
                    isPressing = false
                    hasTriggeredHold = false
                    if wasHold && dictationManager.isDictating {
                        if shouldCancel {
                            dictationManager.cancel()
                        } else {
                            dictationManager.stop()
                        }
                    }
                }
            }
        }
        .onDisappear {
            holdTask?.cancel()
            holdTask = nil
            if isPressing && hasTriggeredHold && dictationManager.isDictating {
                dictationManager.stop()
            }
            isPressing = false
            hasTriggeredHold = false
        }
        .accessibilityLabel(String(localized: "语音输入"))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction {
            if dictationManager.isDictating {
                dictationManager.stop()
            } else {
                onStartDictation(.inlineMic, false)
            }
        }
    }
}

struct DictationActiveBar: View {
    let dictationManager: AudioDictationManager
    var horizontalInset: CGFloat = 16

    var body: some View {
        let isCancelling = dictationManager.isCancellingHold
        let isHold = dictationManager.isHoldToTalkActive
        let levels = dictationManager.soundLevels

        HStack(spacing: 10) {
            if isCancelling {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundColor(.red)
                Text(String(localized: "松手取消本次语音"))
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.red)
                    .lineLimit(1)
                Spacer(minLength: 0)
            } else if isHold {
                waveformBars(levels: Array(levels.suffix(10)), barWidth: 2.5, spacing: 2, maxHeight: 18)
                Text(String(localized: "正在转文字，松手完成 · 上滑取消"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.78)
                Spacer(minLength: 0)
            } else {
                Text(String(localized: "语音输入"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.secondary)
                    .lineLimit(1)
                waveformBars(levels: levels, barWidth: 3, spacing: 2.5, maxHeight: 19)
                    .frame(maxWidth: .infinity)
            }
        }
        .frame(height: 20)
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
        .background(isCancelling ? Color.red.opacity(0.14) : Color.indigo.opacity(0.09))
        .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 11, style: .continuous)
                .stroke(
                    isCancelling ? Color.red.opacity(0.30) : Color.indigo.opacity(0.20),
                    lineWidth: 0.75
                )
        )
        .padding(.horizontal, horizontalInset)
        .animation(.easeOut(duration: 0.14), value: isCancelling)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(
            isCancelling
                ? String(localized: "松手取消本次语音")
                : (isHold
                    ? String(localized: "正在转文字，松手完成 · 上滑取消")
                    : String(localized: "语音输入"))
        )
    }

    private func waveformBars(
        levels: [CGFloat],
        barWidth: CGFloat,
        spacing: CGFloat,
        maxHeight: CGFloat
    ) -> some View {
        let minHeight: CGFloat = 3.5
        return HStack(spacing: spacing) {
            ForEach(0..<levels.count, id: \.self) { index in
                let level = min(1.0, max(0.0, levels[index]))
                let barHeight = minHeight + level * (maxHeight - minHeight)
                RoundedRectangle(cornerRadius: barWidth / 2, style: .continuous)
                    .fill(Color.indigo)
                    .frame(width: barWidth, height: barHeight)
                    .animation(.easeOut(duration: 0.065), value: level)
            }
        }
        .frame(height: maxHeight)
    }
}

/// 在 ScrollView(.horizontal) 传入 unspecified 宽度时，将建议气泡最大宽度封顶为 maxWidth：
/// 短内容按实际宽度贴合，超长内容先占满首行 maxWidth，再原地向下折成多行完整展示。
private struct ConstrainedMaxWidthLayout: Layout {
    let maxWidth: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else { return .zero }
        let safeMax = max(120, maxWidth)
        let limit = proposal.width.map { min($0, safeMax) } ?? safeMax
        let ideal = child.sizeThatFits(.unspecified)
        if ideal.width <= limit {
            return ideal
        }
        return child.sizeThatFits(ProposedViewSize(width: limit, height: nil))
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: bounds.origin,
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: bounds.height)
        )
    }
}

/// 独立子 View 隔离 viewModel.inputText 观察，避免打字时触发 ChatView.body 整页重绘
private struct ChatSuggestedReplyChipsHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isInputFocused: Bool
    let maxChipWidth: CGFloat
    let onSendSuggestion: (String) -> Void

    private var visibleSuggestions: [String] {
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
            return []
        }
        return viewModel.suggestedResponses.filter { text in
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                && text != viewModel.dismissedPredictedSuggestion
        }
    }

    var body: some View {
        ForEach(visibleSuggestions, id: \.self) { text in
            ConstrainedMaxWidthLayout(maxWidth: maxChipWidth) {
                SuggestedReplyChipView(
                    text: text,
                    isPredicted: viewModel.isPredictedSuggestion,
                    onTapFill: {
                        viewModel.dismissedPredictedSuggestion = text
                        viewModel.inputText = text
                        isInputFocused = true
                    },
                    onHoldSend: {
                        onSendSuggestion(text)
                    },
                    onDismiss: {
                        withAnimation(.easeInOut(duration: 0.15)) {
                            viewModel.dismissedPredictedSuggestion = text
                            if viewModel.suggestedResponses.count > 1 {
                                viewModel.suggestedResponses.removeAll { $0 == text }
                            }
                        }
                    }
                )
            }
            .transition(.scale(scale: 0.9).combined(with: .opacity))
        }
    }
}

/// 建议回复气泡按钮：优先沿首行向右延伸（可把模型胶囊挤出可视区），占满整行后再折成多行完整展示，右上角带小叉；
/// 短按填入输入框，长按 1.2 秒配合实时进度条防呆确认后直接发送，提前松手自动取消。
private struct SuggestedReplyChipView: View {
    let text: String
    let isPredicted: Bool
    let onTapFill: () -> Void
    let onHoldSend: () -> Void
    let onDismiss: () -> Void

    @State private var isPressing = false
    @State private var holdEngaged = false
    @State private var didTriggerHoldSend = false
    @State private var holdProgress: CGFloat = 0
    @State private var holdGraceTask: Task<Void, Never>? = nil

    private static let totalHoldDuration: Double = 1.2
    private static let visualGraceDelay: Double = 0.18
    private static let fillAnimationDuration: Double = 1.02 // 0.18 + 1.02 = 1.20s

    private func resetHoldVisuals(animated: Bool) {
        holdGraceTask?.cancel()
        holdGraceTask = nil
        isPressing = false
        if animated {
            withAnimation(.easeOut(duration: 0.18)) {
                holdProgress = 0
            }
        } else {
            holdProgress = 0
        }
    }

    var body: some View {
        HStack(alignment: .top, spacing: 5) {
            if isPredicted {
                Image(systemName: "sparkles")
                    .font(.system(size: 11.5, weight: .semibold))
                    .opacity(0.95)
                    .padding(.top, 2.5)
                    .fixedSize()
            }
            Text(text)
                .font(.system(size: 13, weight: .medium))
                .lineSpacing(2)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
        }
        .foregroundColor(.indigo)
        .padding(.leading, 11)
        .padding(.trailing, 14)
        .padding(.vertical, 7)
        .frame(minHeight: 32, alignment: .leading)
        .background {
            ZStack(alignment: .leading) {
                Color.indigo.opacity(0.12)
                GeometryReader { geo in
                    let fillWidth = max(0, geo.size.width * holdProgress)
                    ZStack(alignment: .bottomLeading) {
                        Color.indigo.opacity(0.22)
                            .frame(width: fillWidth, height: geo.size.height)
                        Rectangle()
                            .fill(Color.indigo)
                            .frame(width: fillWidth, height: 2.5)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                }
                .allowsHitTesting(false)
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(
                    Color.indigo.opacity(holdEngaged ? 0.78 : 0.35),
                    lineWidth: holdEngaged ? 1.25 : 1
                )
        )
        .scaleEffect(holdEngaged ? 0.98 : 1.0)
        .animation(.easeOut(duration: 0.14), value: holdEngaged)
        .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .onTapGesture {
            guard !didTriggerHoldSend && !holdEngaged else { return }
            resetHoldVisuals(animated: false)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            onTapFill()
        }
        .onLongPressGesture(minimumDuration: Self.totalHoldDuration, maximumDistance: 12) {
            holdGraceTask?.cancel()
            holdGraceTask = nil
            didTriggerHoldSend = true
            isPressing = false
            holdEngaged = false
            holdProgress = 1.0
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onHoldSend()
        } onPressingChanged: { pressing in
            if pressing {
                didTriggerHoldSend = false
                holdEngaged = false
                isPressing = true
                holdProgress = 0
                holdGraceTask?.cancel()
                holdGraceTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: UInt64(Self.visualGraceDelay * 1_000_000_000))
                    guard !Task.isCancelled, isPressing, !didTriggerHoldSend else { return }
                    holdEngaged = true
                    UIImpactFeedbackGenerator(style: .soft).impactOccurred(intensity: 0.65)
                    withAnimation(.linear(duration: Self.fillAnimationDuration)) {
                        holdProgress = 1.0
                    }
                }
            } else {
                let wasCompleted = didTriggerHoldSend
                let wasEngaged = holdEngaged
                resetHoldVisuals(animated: !wasCompleted)
                if wasCompleted {
                    holdEngaged = false
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 120_000_000)
                        didTriggerHoldSend = false
                    }
                } else if wasEngaged {
                    // 提前松手取消发送：短暂保留标记拦截随后的 onTapGesture，避免误填入输入框
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 80_000_000)
                        if !isPressing {
                            holdEngaged = false
                        }
                    }
                }
            }
        }
        .onDisappear {
            holdGraceTask?.cancel()
            holdGraceTask = nil
            isPressing = false
            holdEngaged = false
            didTriggerHoldSend = false
            holdProgress = 0
        }
        .accessibilityElement(children: .ignore)
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(text)
        .accessibilityHint(String(localized: "轻点填入输入框，长按 1.2 秒直接发送"))
        .accessibilityAction(named: String(localized: "填入输入框")) {
            onTapFill()
        }
        .accessibilityAction(named: String(localized: "直接发送")) {
            onHoldSend()
        }
        .overlay(alignment: .topTrailing) {
            Button {
                resetHoldVisuals(animated: false)
                holdEngaged = false
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onDismiss()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .systemBackground))
                        .frame(width: 16, height: 16)
                    Image(systemName: "xmark.circle.fill")
                        .font(.system(size: 14))
                        .foregroundStyle(.white, Color.indigo.opacity(0.85))
                }
                .frame(width: 24, height: 24)
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .offset(x: 9, y: -9)
            .accessibilityLabel("关闭建议")
        }
        .padding(.trailing, 4)
    }
}

private struct ContextMentionsChipBar: View {
    let items: [ContextMentionItem]
    var horizontalPadding: CGFloat = 12
    let onRemove: (String) -> Void
    @State private var expandedQuoteItem: ContextMentionItem? = nil

    private var quoteItems: [ContextMentionItem] {
        items.filter(\.isQuote)
    }

    private var mentionItems: [ContextMentionItem] {
        items.filter { !$0.isQuote }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if !quoteItems.isEmpty {
                VStack(alignment: .leading, spacing: 5) {
                    ForEach(quoteItems) { item in
                        ComposerQuoteStripCard(
                            item: item,
                            onTap: { expandedQuoteItem = item },
                            onRemove: {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onRemove(item.id)
                            }
                        )
                    }
                }
                .padding(.horizontal, horizontalPadding)
            }

            if !mentionItems.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(mentionItems) { item in
                            HStack(spacing: 4) {
                                Image(systemName: item.type == "directory" ? "folder.fill" : (item.type == "conversation" ? "bubble.left.fill" : "doc.text.fill"))
                                    .font(.system(size: 10))
                                    .foregroundColor(.indigo)
                                Text("@\(item.label)")
                                    .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                Button {
                                    onRemove(item.id)
                                } label: {
                                    Image(systemName: "xmark.circle.fill")
                                        .font(.system(size: 11))
                                        .foregroundColor(.secondary)
                                }
                                .buttonStyle(.plain)
                            }
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Color.indigo.opacity(0.1))
                            .clipShape(Capsule())
                        }
                    }
                    .padding(.horizontal, horizontalPadding)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .sheet(item: $expandedQuoteItem) { quoteItem in
            NavigationStack {
                ScrollView {
                    Text(quoteItem.quoteText)
                        .font(.system(size: 15))
                        .foregroundColor(.primary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .textSelection(.enabled)
                        .padding(16)
                }
                .navigationTitle(String(localized: "引用内容"))
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button(String(localized: "移除"), role: .destructive) {
                            onRemove(quoteItem.id)
                            expandedQuoteItem = nil
                        }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(String(localized: "关闭")) {
                            expandedQuoteItem = nil
                        }
                    }
                }
            }
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
    }
}

/// Style A compact left-accent quote bar rendered above the composer input area.
/// Uses an overlay accent bar + vertical fixedSize so it never asks for infinite height in classicInputBar.
private struct ComposerQuoteStripCard: View {
    let item: ContextMentionItem
    let onTap: () -> Void
    let onRemove: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 8) {
            Button(action: onTap) {
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "quote.opening")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.top, 2.5)
                    Text(item.quoteCompactPreview)
                        .font(.system(size: 12.5))
                        .foregroundColor(.primary.opacity(0.88))
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Button(action: onRemove) {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(.secondary.opacity(0.78))
                    .padding(2)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "移除引用"))
        }
        .padding(.leading, 17)
        .padding(.trailing, 8)
        .padding(.vertical, 7)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.indigo.opacity(0.09))
        .overlay(alignment: .leading) {
            Capsule(style: .continuous)
                .fill(Color.indigo)
                .frame(width: 3)
                .padding(.leading, 8)
                .padding(.vertical, 6)
        }
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Color.indigo.opacity(0.24), lineWidth: 0.75)
        )
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .fixedSize(horizontal: false, vertical: true)
    }
}

private struct ChatFloatingMentionPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    var expandedComposerState: ChatExpandedComposerState? = nil
    let currentViewportHeight: CGFloat

    var body: some View {
        if !(expandedComposerState?.isExpanded ?? false), viewModel.showMentionPicker {
            let maxTotal: CGFloat = currentViewportHeight > 0
                ? min(max(currentViewportHeight - 12, 168), 500)
                : 380
            let maxList = max(maxTotal - 96, 72)
            MentionPickerView(
                viewModel: viewModel,
                maxListHeight: maxList
            )
            .padding(.horizontal, 10)
            .padding(.bottom, 8)
            .zIndex(101)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 8)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
        }
    }
}

private struct MentionPickerView: View {
    @Bindable var viewModel: ChatViewModel
    var maxListHeight: CGFloat = 320

    @State private var contentHeight: CGFloat = 0

    private var effectiveListHeight: CGFloat {
        let clampedMax = max(maxListHeight, 72)
        let minComfortable = min(160, clampedMax)
        let fallback = CGFloat(max(viewModel.mentionCandidates.count, 1)) * 68
        let measured = contentHeight > 0 ? contentHeight : fallback
        return min(max(measured, minComfortable), clampedMax)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // 顶部标题栏 + 数量徽标 + 关闭按钮
            HStack(spacing: 8) {
                Image(systemName: "at.circle.fill")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundColor(.indigo)

                Text("引用文件或关联会话")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.primary)

                if !viewModel.mentionCandidates.isEmpty {
                    Text("\(viewModel.mentionCandidates.count)")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(Color.indigo.opacity(0.14))
                        .clipShape(Capsule())
                }

                Spacer(minLength: 8)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.closeMentionPicker(userDismissed: true)
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 11.5, weight: .bold))
                        .foregroundColor(.secondary)
                        .frame(width: 26, height: 26)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关闭引用选择浮窗")
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            // 搜索输入框
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundColor(.secondary)
                TextField("搜索文件、目录或关联会话...", text: Binding(
                    get: { viewModel.mentionQuery },
                    set: { viewModel.scheduleMentionSearch(query: $0) }
                ))
                .font(.system(size: 14))
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                if viewModel.isLoadingMentions {
                    ProgressView().scaleEffect(0.8)
                } else if !viewModel.mentionQuery.isEmpty {
                    Button {
                        viewModel.scheduleMentionSearch(query: "")
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 14))
                            .foregroundColor(.secondary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .tertiarySystemBackground))
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .padding(.horizontal, 12)
            .padding(.bottom, 10)

            Divider()
                .opacity(0.6)

            if viewModel.mentionCandidates.isEmpty {
                VStack(spacing: 10) {
                    if viewModel.isLoadingMentions {
                        ProgressView()
                            .scaleEffect(0.95)
                    } else {
                        Image(systemName: "doc.text.magnifyingglass")
                            .font(.system(size: 24))
                            .foregroundColor(.secondary.opacity(0.7))
                    }
                    Text(viewModel.isLoadingMentions ? String(localized: "正在检索工作区上下文...") : String(localized: "暂无匹配的文件、目录或关联会话"))
                        .font(.system(size: 13.5))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity)
                .frame(height: min(200, max(maxListHeight, 72)))
            } else {
                ScrollView(.vertical, showsIndicators: true) {
                    LazyVStack(spacing: 0) {
                        ForEach(Array(viewModel.mentionCandidates.enumerated()), id: \.element.id) { index, item in
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                viewModel.selectMentionItem(item)
                            } label: {
                                mentionRow(item)
                            }
                            .buttonStyle(.plain)

                            if index < viewModel.mentionCandidates.count - 1 {
                                Divider()
                                    .padding(.leading, 60)
                                    .opacity(0.45)
                            }
                        }
                    }
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.height.rounded()
                    } action: { newHeight in
                        guard newHeight > 0, abs(contentHeight - newHeight) > 1 else { return }
                        DispatchQueue.main.async {
                            if abs(contentHeight - newHeight) > 1 {
                                contentHeight = newHeight
                            }
                        }
                    }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: effectiveListHeight)
            }
        }
        .background(
            ZStack {
                Color(uiColor: .secondarySystemGroupedBackground)
                Rectangle().fill(.regularMaterial).opacity(0.55)
            }
        )
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Color.primary.opacity(0.14), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.32), radius: 18, x: 0, y: 6)
    }

    private func mentionRow(_ item: ContextMentionItem) -> some View {
        let style = mentionStyle(for: item.type)
        let isAlreadySelected = viewModel.selectedContextItems.contains(where: { $0.id == item.id && $0.label == item.label })

        return HStack(alignment: .top, spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .fill(style.color.opacity(0.13))
                    .frame(width: 34, height: 34)
                Image(systemName: style.icon)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundColor(style.color)
            }
            .padding(.top, 1)

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(item.label)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)

                    Text(style.tag)
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundColor(style.color)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1.5)
                        .background(style.color.opacity(0.12))
                        .clipShape(Capsule())
                }

                if let detail = item.detail ?? item.path, !detail.isEmpty {
                    Text(detail)
                        .font(.system(size: 12, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(2)
                        .truncationMode(.middle)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }

            Spacer(minLength: 4)

            if isAlreadySelected {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 16))
                    .foregroundColor(.indigo)
                    .padding(.top, 2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .contentShape(Rectangle())
    }

    private func mentionStyle(for type: String) -> (icon: String, color: Color, tag: String) {
        switch type {
        case "directory":
            return ("folder.fill", .blue, String(localized: "目录"))
        case "conversation":
            return ("bubble.left.and.bubble.right.fill", .teal, String(localized: "会话"))
        default:
            return ("doc.text.fill", .indigo, String(localized: "file.singular", defaultValue: "文件"))
        }
    }
}

/// 1:1 对齐 Antigravity 桌面端（main.js tuc() 组件）的 3 波形条 + 4 芒星矢量图标
struct AntigravityVoiceShape: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        let w = rect.width
        let h = rect.height
        let ox = rect.minX
        let oy = rect.minY
        
        // Bar 1: x: 167.8, y: -575.2, width: 82, height: 350, rx: 41
        let bar1 = CGRect(x: ox + w * 0.21021, y: oy + h * 0.35083, width: w * 0.08542, height: h * 0.36458)
        let r1 = w * 0.04271
        path.addRoundedRect(in: bar1, cornerSize: CGSize(width: r1, height: r1))
        
        // Bar 2: x: 359.8, y: -662.7, width: 82, height: 525, rx: 41
        let bar2 = CGRect(x: ox + w * 0.41021, y: oy + h * 0.25969, width: w * 0.08542, height: h * 0.54688)
        let r2 = w * 0.04271
        path.addRoundedRect(in: bar2, cornerSize: CGSize(width: r2, height: r2))
        
        // Bar 3: x: 551.8, y: -512.7, width: 82, height: 225, rx: 41
        let bar3 = CGRect(x: ox + w * 0.61021, y: oy + h * 0.41594, width: w * 0.08542, height: h * 0.23438)
        let r3 = w * 0.04271
        path.addRoundedRect(in: bar3, cornerSize: CGSize(width: r3, height: r3))
        
        // Sparkle 4-point star (upper-right)
        path.move(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.36800), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.37400))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.26750), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.30969))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.21008), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.22531))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20208), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.20808))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.62366, y: oy + h * 0.19408), control: CGPoint(x: ox + w * 0.61766, y: oy + h * 0.19508))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.72416, y: oy + h * 0.13666), control: CGPoint(x: ox + w * 0.68197, y: oy + h * 0.17885))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78158, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.76635, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.03016), control: CGPoint(x: ox + w * 0.78358, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.03616), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.03016))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85538, y: oy + h * 0.13669), control: CGPoint(x: ox + w * 0.81343, y: oy + h * 0.09447))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.19409), control: CGPoint(x: ox + w * 0.89733, y: oy + h * 0.17891))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20209), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.19509))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.95550, y: oy + h * 0.21009), control: CGPoint(x: ox + w * 0.96150, y: oy + h * 0.20809))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.85500, y: oy + h * 0.26751), control: CGPoint(x: ox + w * 0.89719, y: oy + h * 0.22532))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.79758, y: oy + h * 0.36801), control: CGPoint(x: ox + w * 0.81281, y: oy + h * 0.30970))
        path.addQuadCurve(to: CGPoint(x: ox + w * 0.78958, y: oy + h * 0.37401), control: CGPoint(x: ox + w * 0.79658, y: oy + h * 0.37401))
        path.closeSubpath()
        
        return path
    }
}

private final class DraftAwareUITextView: UITextView {
    private let backingTextStorage: NSTextStorage
    var pendingInitialBottomScroll: Bool = false
    var isExpandedMode: Bool = false
    let placeholderLabel = UILabel()
    private var hasFlashedInitialScroll = false
    private var isTextLayoutDirty: Bool = true
    private var lastEnsuredLayoutBounds: CGSize = .zero
    private var lastEnsuredTextLength: Int = -1
    private var isZeroOffsetResetScheduled: Bool = false
    var visualLineThresholdForCallback: Int = 0
    var onVisualLineThresholdChanged: ((Bool) -> Void)? = nil
    private var lastReportedMeetsLineThreshold: Bool = false
    var onPasteImages: (([UIImage]) -> Void)? = nil

    func markTextLayoutDirty() {
        isTextLayoutDirty = true
    }

    /// 精确统计真实视觉行数（含自动折行与末尾换行空行），达到阈值立即提前终止，超长草稿亦仅 O(minLines)。
    func hasAtLeastVisualLines(_ minLines: Int) -> Bool {
        guard minLines > 0 else { return true }
        let currentText = text ?? ""
        guard !currentText.isEmpty else { return false }
        var newlineCount = 0
        for scalar in currentText.unicodeScalars where scalar.value == 10 {
            newlineCount += 1
            if newlineCount >= minLines - 1 {
                return true
            }
        }
        guard bounds.width > 1 else { return false }
        let currentLen = textStorage.length
        if isTextLayoutDirty
            || currentLen != lastEnsuredTextLength
            || abs(bounds.width - lastEnsuredLayoutBounds.width) > 0.5 {
            layoutManager.ensureLayout(for: textContainer)
            isTextLayoutDirty = false
            lastEnsuredTextLength = currentLen
            lastEnsuredLayoutBounds = bounds.size
        }
        let glyphRange = layoutManager.glyphRange(for: textContainer)
        var lineCount = 0
        layoutManager.enumerateLineFragments(forGlyphRange: glyphRange) { _, _, _, _, stop in
            lineCount += 1
            if lineCount >= minLines {
                stop.pointee = true
            }
        }
        if lineCount < minLines && layoutManager.extraLineFragmentRect.height > 0.5 {
            lineCount += 1
        }
        return lineCount >= minLines
    }

    func reportVisualLineThresholdIfNeeded() {
        guard visualLineThresholdForCallback > 0, let callback = onVisualLineThresholdChanged else { return }
        let meets = hasAtLeastVisualLines(visualLineThresholdForCallback)
        if meets != lastReportedMeetsLineThreshold {
            lastReportedMeetsLineThreshold = meets
            DispatchQueue.main.async {
                callback(meets)
            }
        }
    }

    private func scheduleZeroOffsetResetIfNeeded() {
        guard !isZeroOffsetResetScheduled else { return }
        isZeroOffsetResetScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.isZeroOffsetResetScheduled = false
            guard !self.alwaysBounceVertical,
                  abs(self.contentOffset.y) > 0.5,
                  !self.isTracking,
                  !self.isDragging,
                  !self.isDecelerating else {
                return
            }
            self.setContentOffset(.zero, animated: false)
        }
    }

    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        if action == #selector(UIResponderStandardEditActions.paste(_:)),
           onPasteImages != nil,
           UIPasteboard.general.hasImages {
            return true
        }
        return super.canPerformAction(action, withSender: sender)
    }

    override func paste(_ sender: Any?) {
        if let onPasteImages,
           UIPasteboard.general.hasImages,
           !UIPasteboard.general.hasStrings {
            if let imgs = UIPasteboard.general.images, !imgs.isEmpty {
                onPasteImages(imgs)
                return
            }
            if let img = UIPasteboard.general.image {
                onPasteImages([img])
                return
            }
        }
        super.paste(sender)
    }

    init() {
        let storage = NSTextStorage()
        let layoutMgr = NSLayoutManager()
        storage.addLayoutManager(layoutMgr)
        let container = NSTextContainer(size: CGSize(width: 0, height: CGFloat.greatestFiniteMagnitude))
        container.widthTracksTextView = true
        container.heightTracksTextView = false
        layoutMgr.addTextContainer(container)
        self.backingTextStorage = storage
        super.init(frame: .zero, textContainer: container)

        isScrollEnabled = true
        contentInsetAdjustmentBehavior = .never
        delaysContentTouches = false
        canCancelContentTouches = true
        placeholderLabel.textColor = .placeholderText
        placeholderLabel.numberOfLines = 1
        placeholderLabel.lineBreakMode = .byTruncatingTail
        placeholderLabel.isUserInteractionEnabled = false
        addSubview(placeholderLabel)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    var maxCollapsedLines: Int = 5

    override var intrinsicContentSize: CGSize {
        let refWidth = bounds.width > 40 ? bounds.width : 280
        let natural = measuredTotalHeight(forWidth: refWidth)
        if isExpandedMode {
            return CGSize(width: UIView.noIntrinsicMetric, height: natural)
        }
        let lineH = max(font?.lineHeight ?? 20, 20.5)
        let vInset = textContainerInset.top + textContainerInset.bottom
        let minH = max(44, ceil(lineH) + vInset)
        let maxH = ceil(lineH * CGFloat(max(1, maxCollapsedLines))) + vInset
        return CGSize(width: UIView.noIntrinsicMetric, height: min(max(minH, natural), maxH))
    }

    override func layoutSubviews() {
        if !isScrollEnabled {
            isScrollEnabled = true
        }
        super.layoutSubviews()
        let x = textContainerInset.left + 1
        let y = textContainerInset.top
        let maxW = max(0, bounds.width - textContainerInset.left - textContainerInset.right - 2)
        let lineH = ceil(placeholderLabel.font?.lineHeight ?? 20)
        let wantLines = isExpandedMode ? 0 : 1
        if placeholderLabel.numberOfLines != wantLines {
            placeholderLabel.numberOfLines = wantLines
            placeholderLabel.lineBreakMode = isExpandedMode ? .byWordWrapping : .byTruncatingTail
        }
        let placeholderH: CGFloat
        if isExpandedMode && maxW > 0 {
            let maxH = max(lineH, bounds.height - y - textContainerInset.bottom)
            let fit = placeholderLabel.sizeThatFits(CGSize(width: maxW, height: maxH))
            placeholderH = min(maxH, max(lineH, ceil(fit.height)))
        } else {
            placeholderH = lineH
        }
        let targetFrame = CGRect(x: x, y: y, width: maxW, height: placeholderH)
        if placeholderLabel.frame != targetFrame {
            placeholderLabel.frame = targetFrame
        }
        let currentText = text ?? ""
        let shouldHidePlaceholder = !currentText.isEmpty
        if placeholderLabel.isHidden != shouldHidePlaceholder {
            placeholderLabel.isHidden = shouldHidePlaceholder
        }

        if bounds.width > 1 && bounds.height > 1 {
            let overflows: Bool
            if isExpandedMode {
                // 全屏模式始终允许滚动且按需由 TextKit 惰性排版可视区，避免首帧全量 ensureLayout 阻塞滑入动画。
                overflows = true
            } else if currentText.isEmpty {
                isTextLayoutDirty = false
                lastEnsuredTextLength = 0
                lastEnsuredLayoutBounds = bounds.size
                overflows = false
            } else {
                let currentLen = textStorage.length
                let needsEnsureLayout = isTextLayoutDirty
                    || markedTextRange != nil
                    || currentLen != lastEnsuredTextLength
                    || abs(bounds.width - lastEnsuredLayoutBounds.width) > 0.5
                if needsEnsureLayout {
                    layoutManager.ensureLayout(for: textContainer)
                    isTextLayoutDirty = false
                    lastEnsuredTextLength = currentLen
                    lastEnsuredLayoutBounds = bounds.size
                }
                overflows = contentSize.height > bounds.height + 1.5
            }
            let allowBounce = isExpandedMode || overflows
            if alwaysBounceVertical != allowBounce {
                alwaysBounceVertical = allowBounce
            }
            if showsVerticalScrollIndicator != allowBounce {
                showsVerticalScrollIndicator = allowBounce
            }
            if !allowBounce && abs(contentOffset.y) > 0.5 && !isTracking && !isDragging && !isDecelerating {
                // Never synchronously mutate contentOffset inside layoutSubviews (prevents UIKit/SwiftUI layout re-entrancy on iOS 26).
                scheduleZeroOffsetResetIfNeeded()
            }
            if !isExpandedMode {
                reportVisualLineThresholdIfNeeded()
            }
        }

        scrollToDraftBottomIfNeeded()
    }

    func updatePlaceholder(text placeholder: String, fontSize: CGFloat, alignment: NSTextAlignment = .natural) {
        var needsLayout = false
        if placeholderLabel.text != placeholder {
            placeholderLabel.text = placeholder
            needsLayout = true
        }
        if placeholderLabel.font?.pointSize != fontSize {
            placeholderLabel.font = .systemFont(ofSize: fontSize)
            needsLayout = true
        }
        if placeholderLabel.textAlignment != alignment {
            placeholderLabel.textAlignment = alignment
            needsLayout = true
        }
        let shouldHide = !((self.text ?? "").isEmpty)
        if placeholderLabel.isHidden != shouldHide {
            placeholderLabel.isHidden = shouldHide
            needsLayout = true
        }
        if needsLayout {
            setNeedsLayout()
        }
    }

    /// 计算给定有限宽度下的真实排版总高度（绝不接受 infinity，亦不修改任何滚动状态）
    func measuredTotalHeight(forWidth width: CGFloat) -> CGFloat {
        let safeWidth = (width.isFinite && width > 40) ? width : (bounds.width > 40 ? bounds.width : 280)
        let currentStr = text ?? ""
        if currentStr.isEmpty {
            let lineH = ceil(font?.lineHeight ?? 20.5)
            return lineH + textContainerInset.top + textContainerInset.bottom
        }
        let fit = sizeThatFits(CGSize(width: safeWidth, height: .greatestFiniteMagnitude))
        return ceil(fit.height)
    }

    /// 确保当前光标（含底部内边距和末尾空行）完整滚动进可视区，不会卡在圆角底边之上
    func scrollSelectionToVisibleWithPadding(animated: Bool = false) {
        guard bounds.width > 1, bounds.height > 1 else { return }
        let currentStr = text ?? ""
        if currentStr.isEmpty {
            if !alwaysBounceVertical && abs(contentOffset.y) > 0.5 && !isTracking && !isDragging && !isDecelerating {
                setContentOffset(.zero, animated: false)
            }
            return
        }
        layoutManager.ensureLayout(for: textContainer)
        isTextLayoutDirty = false
        lastEnsuredTextLength = textStorage.length
        lastEnsuredLayoutBounds = bounds.size
        guard contentSize.height > bounds.height + 1 else { return }
        let nsLen = (currentStr as NSString).length
        if selectedRange.location >= nsLen && selectedRange.length == 0 {
            let maxOffsetY = max(0, contentSize.height - bounds.height)
            if maxOffsetY > 0.5 && contentOffset.y < maxOffsetY - 1 {
                setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: animated)
            }
            return
        }
        if let endPos = selectedTextRange?.end {
            let caret = caretRect(for: endPos)
            if !caret.isNull && !caret.isInfinite {
                let padded = caret.insetBy(dx: 0, dy: -max(8, textContainerInset.bottom))
                scrollRectToVisible(padded, animated: animated)
                return
            }
        }
        scrollRangeToVisible(selectedRange)
    }

    func scrollToDraftBottomIfNeeded() {
        guard pendingInitialBottomScroll,
              bounds.width > 1,
              bounds.height > 1 else {
            return
        }
        layoutManager.ensureLayout(for: textContainer)
        let nsLen = ((text ?? "") as NSString).length
        let endRange = NSRange(location: nsLen, length: 0)
        if !isFirstResponder && nsLen > 0 {
            selectedRange = endRange
        }
        let maxOffsetY = max(0, contentSize.height - bounds.height)
        if maxOffsetY > 0.5 {
            setContentOffset(CGPoint(x: 0, y: maxOffsetY), animated: false)
            pendingInitialBottomScroll = false
            if !hasFlashedInitialScroll {
                hasFlashedInitialScroll = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) { [weak self] in
                    self?.flashScrollIndicators()
                }
            }
        } else {
            pendingInitialBottomScroll = false
        }
    }
}

private struct BracketPlaceholderUITextView: UIViewRepresentable {
    @Binding var text: String
    let placeholder: String
    var placeholderAlignment: NSTextAlignment = .natural
    @Binding var isFocused: Bool
    @Binding var pendingSelectFirstPlaceholder: Bool
    @Binding var pendingPlaceholderSearchStartUTF16: Int
    @Binding var selectionUTF16: NSRange
    @Binding var isMarkedTextActive: Bool
    @Binding var pendingCursorUTF16Offset: Int?
    var isExpanded: Bool = false
    var isActiveHost: Bool = true
    var maxCollapsedLines: Int = 5
    var fontSize: CGFloat = 16
    var textContainerInset: UIEdgeInsets = UIEdgeInsets(top: 11, left: 14, bottom: 11, right: 14)
    var visualLineThreshold: Int = 0
    var onVisualLineThresholdChanged: ((Bool) -> Void)? = nil
    var onDidBecomeFirstResponder: (() -> Void)? = nil
    var onPasteImages: (([UIImage]) -> Void)? = nil

    private static let placeholderRegex = try? NSRegularExpression(pattern: "\\[[^\\[\\]\\n]+\\]")

    static func bracketPlaceholderRanges(in text: String) -> [NSRange] {
        guard let regex = placeholderRegex, !text.isEmpty else { return [] }
        let fullRange = NSRange(location: 0, length: (text as NSString).length)
        return regex.matches(in: text, options: [], range: fullRange).map(\.range)
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> DraftAwareUITextView {
        let textView = DraftAwareUITextView()
        textView.delegate = context.coordinator
        textView.font = .systemFont(ofSize: fontSize)
        textView.textColor = .label
        textView.backgroundColor = .clear
        textView.textContainerInset = textContainerInset
        textView.textContainer.lineFragmentPadding = 0
        textView.isExpandedMode = isExpanded
        textView.maxCollapsedLines = maxCollapsedLines
        textView.isScrollEnabled = true
        textView.alwaysBounceVertical = isExpanded
        textView.showsVerticalScrollIndicator = isExpanded
        textView.showsHorizontalScrollIndicator = false
        textView.isDirectionalLockEnabled = false
        textView.clipsToBounds = true
        textView.visualLineThresholdForCallback = visualLineThreshold
        textView.onVisualLineThresholdChanged = onVisualLineThresholdChanged
        textView.onPasteImages = onPasteImages
        textView.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        textView.setContentCompressionResistancePriority(.defaultLow, for: .vertical)
        textView.setContentHuggingPriority(.defaultLow, for: .vertical)
        textView.updatePlaceholder(text: placeholder, fontSize: fontSize, alignment: placeholderAlignment)

        if !text.isEmpty {
            textView.text = text
            let nsLen = (text as NSString).length
            let initialLoc = selectionUTF16.length == 0
                ? min(max(0, selectionUTF16.location), nsLen)
                : nsLen
            let targetRange = NSRange(location: initialLoc, length: 0)
            textView.selectedRange = targetRange
            textView.pendingInitialBottomScroll = !isExpanded && initialLoc >= nsLen
            DispatchQueue.main.async {
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
            }
        }

        if isActiveHost && isFocused {
            context.coordinator.lastParentFocused = true
            DispatchQueue.main.async {
                if self.isActiveHost && self.isFocused && !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                    textView.scrollSelectionToVisibleWithPadding()
                }
            }
        }

        let tapGesture = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tapGesture.numberOfTapsRequired = 1
        tapGesture.cancelsTouchesInView = false
        tapGesture.delegate = context.coordinator
        tapGesture.require(toFail: textView.panGestureRecognizer)
        textView.addGestureRecognizer(tapGesture)
        return textView
    }

    func updateUIView(_ uiView: DraftAwareUITextView, context: Context) {
        context.coordinator.parent = self
        uiView.isExpandedMode = isExpanded
        uiView.visualLineThresholdForCallback = visualLineThreshold
        uiView.onVisualLineThresholdChanged = onVisualLineThresholdChanged
        uiView.onPasteImages = onPasteImages
        if !uiView.isScrollEnabled {
            uiView.isScrollEnabled = true
        }
        if uiView.font?.pointSize != fontSize {
            uiView.font = .systemFont(ofSize: fontSize)
            uiView.markTextLayoutDirty()
            uiView.setNeedsLayout()
        }
        if uiView.textContainerInset != textContainerInset {
            uiView.textContainerInset = textContainerInset
            uiView.markTextLayoutDirty()
            uiView.setNeedsLayout()
        }
        uiView.updatePlaceholder(text: placeholder, fontSize: fontSize, alignment: placeholderAlignment)

        let wasExpanded = context.coordinator.lastExpandedState
        context.coordinator.lastExpandedState = isExpanded

        let parentFocused = isFocused
        let wasActiveHost = context.coordinator.lastIsActiveHost
        context.coordinator.lastIsActiveHost = isActiveHost
        let focusChangedFromParent = (parentFocused != context.coordinator.lastParentFocused) || (!wasActiveHost && isActiveHost)
        context.coordinator.lastParentFocused = parentFocused

        if !isActiveHost {
            // 非活跃宿主处于遮挡态或动画过渡态时跳过同步，避免全屏输入时后台内联 UITextView 重复排版与高度抖动；
            // 待重新接管 isActiveHost 时会自动同步最新文本、光标与行数状态。
            return
        }

        if uiView.markedTextRange == nil && uiView.text != text {
            let requestedOffset = pendingCursorUTF16Offset
            let shouldScrollEnd = requestedOffset == nil && (!uiView.isFirstResponder || !context.coordinator.hasObservedUserTyping)
            uiView.text = text
            uiView.markTextLayoutDirty()
            uiView.placeholderLabel.isHidden = !text.isEmpty
            let nsLen = (text as NSString).length
            if let req = requestedOffset {
                let clamped = min(max(0, req), nsLen)
                let targetRange = NSRange(location: clamped, length: 0)
                uiView.selectedRange = targetRange
                DispatchQueue.main.async {
                    self.pendingCursorUTF16Offset = nil
                    if self.selectionUTF16 != targetRange {
                        self.selectionUTF16 = targetRange
                    }
                }
            } else if !wasActiveHost && isActiveHost {
                let clampedLoc = min(max(0, selectionUTF16.location), nsLen)
                let clampedLen = min(max(0, selectionUTF16.length), nsLen - clampedLoc)
                uiView.selectedRange = NSRange(location: clampedLoc, length: clampedLen)
            } else if !text.isEmpty && shouldScrollEnd {
                uiView.selectedRange = NSRange(location: nsLen, length: 0)
                uiView.pendingInitialBottomScroll = true
            } else {
                let currentSel = uiView.selectedRange
                if currentSel.location > nsLen || currentSel.location + currentSel.length > nsLen {
                    uiView.selectedRange = NSRange(location: nsLen, length: 0)
                }
            }
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            if !text.isEmpty || abs(uiView.contentOffset.y) > 0.5 {
                DispatchQueue.main.async {
                    if uiView.pendingInitialBottomScroll {
                        uiView.scrollToDraftBottomIfNeeded()
                    } else {
                        uiView.scrollSelectionToVisibleWithPadding()
                    }
                }
            }
        } else if !wasActiveHost && isActiveHost && uiView.markedTextRange == nil {
            let nsLen = ((uiView.text ?? "") as NSString).length
            let clampedLoc = min(max(0, selectionUTF16.location), nsLen)
            let clampedLen = min(max(0, selectionUTF16.length), nsLen - clampedLoc)
            let targetRange = NSRange(location: clampedLoc, length: clampedLen)
            if uiView.selectedRange != targetRange {
                uiView.selectedRange = targetRange
            }
        } else if let req = pendingCursorUTF16Offset, uiView.markedTextRange == nil {
            let nsLen = ((uiView.text ?? "") as NSString).length
            let clamped = min(max(0, req), nsLen)
            let targetRange = NSRange(location: clamped, length: 0)
            if uiView.selectedRange != targetRange {
                uiView.selectedRange = targetRange
            }
            DispatchQueue.main.async {
                self.pendingCursorUTF16Offset = nil
                if self.selectionUTF16 != targetRange {
                    self.selectionUTF16 = targetRange
                }
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if wasExpanded != isExpanded {
            uiView.markTextLayoutDirty()
            uiView.invalidateIntrinsicContentSize()
            uiView.setNeedsLayout()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) {
                uiView.scrollSelectionToVisibleWithPadding()
            }
        }

        if pendingSelectFirstPlaceholder {
            let currentText = uiView.text ?? text
            let searchStart = max(0, min(pendingPlaceholderSearchStartUTF16, (currentText as NSString).length))
            let firstRange = Self.bracketPlaceholderRanges(in: currentText).first { $0.location >= searchStart }
            DispatchQueue.main.async {
                self.pendingSelectFirstPlaceholder = false
                self.pendingPlaceholderSearchStartUTF16 = 0
            }
            if let firstRange {
                uiView.pendingInitialBottomScroll = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
                    if !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                    }
                    uiView.selectedRange = firstRange
                    uiView.scrollRangeToVisible(firstRange)
                }
                return
            }
        }

        if focusChangedFromParent {
            if parentFocused && !uiView.isFirstResponder {
                let preserveCursor = isExpanded || (!wasActiveHost && isActiveHost)
                DispatchQueue.main.async {
                    if self.isActiveHost && self.isFocused && !uiView.isFirstResponder {
                        uiView.becomeFirstResponder()
                        if !preserveCursor, !context.coordinator.hasObservedUserTyping, let current = uiView.text, !current.isEmpty {
                            let endRange = NSRange(location: (current as NSString).length, length: 0)
                            uiView.selectedRange = endRange
                        }
                        uiView.scrollSelectionToVisibleWithPadding()
                    }
                }
            } else if !parentFocused && uiView.isFirstResponder {
                DispatchQueue.main.async {
                    if self.isActiveHost && !self.isFocused && uiView.isFirstResponder {
                        uiView.resignFirstResponder()
                    }
                }
            }
        }
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: DraftAwareUITextView, context: Context) -> CGSize? {
        let fallbackWidth = uiView.bounds.width > 40 ? uiView.bounds.width : 280
        let targetWidth: CGFloat
        if let w = proposal.width, w.isFinite, w > 40 {
            targetWidth = w
        } else {
            targetWidth = fallbackWidth
        }

        if isExpanded {
            let proposedH = proposal.height
            let targetHeight: CGFloat
            if let h = proposedH, h.isFinite, h > 0 {
                targetHeight = max(44, h)
            } else {
                targetHeight = 200
            }
            return CGSize(width: targetWidth, height: targetHeight)
        }

        uiView.maxCollapsedLines = maxCollapsedLines
        let lineHeight = max(uiView.font?.lineHeight ?? 20, 20.5)
        let verticalInset = uiView.textContainerInset.top + uiView.textContainerInset.bottom
        let minHeight = max(44, ceil(lineHeight) + verticalInset)
        let maxHeight = ceil(lineHeight * CGFloat(maxCollapsedLines)) + verticalInset
        let naturalHeight = uiView.measuredTotalHeight(forWidth: targetWidth)
        var clampedHeight = min(max(minHeight, naturalHeight), maxHeight)
        if let proposedH = proposal.height, proposedH.isFinite, proposedH > 0 {
            clampedHeight = min(clampedHeight, max(minHeight, proposedH))
        }
        return CGSize(width: targetWidth, height: clampedHeight)
    }

    final class Coordinator: NSObject, UITextViewDelegate, UIGestureRecognizerDelegate {
        var parent: BracketPlaceholderUITextView
        var lastParentFocused: Bool = false
        var lastExpandedState: Bool = false
        var lastIsActiveHost: Bool = true
        var hasObservedUserTyping: Bool = false

        init(parent: BracketPlaceholderUITextView) {
            self.parent = parent
        }

        func textViewDidChange(_ textView: UITextView) {
            hasObservedUserTyping = true
            if let draftView = textView as? DraftAwareUITextView {
                draftView.pendingInitialBottomScroll = false
                draftView.markTextLayoutDirty()
                let shouldHide = !((textView.text ?? "").isEmpty)
                if draftView.placeholderLabel.isHidden != shouldHide {
                    draftView.placeholderLabel.isHidden = shouldHide
                }
            }
            let newText = textView.text ?? ""
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            if parent.isMarkedTextActive != marked {
                parent.isMarkedTextActive = marked
            }
            if parent.selectionUTF16 != sel {
                parent.selectionUTF16 = sel
            }
            if parent.text != newText {
                parent.text = newText
            }
            textView.invalidateIntrinsicContentSize()
            if let draftView = textView as? DraftAwareUITextView {
                draftView.reportVisualLineThresholdIfNeeded()
                if draftView.isScrollEnabled {
                    DispatchQueue.main.async {
                        draftView.scrollSelectionToVisibleWithPadding()
                    }
                }
            }
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                guard self.parent.isActiveHost else { return }
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
            }
        }

        func textViewDidBeginEditing(_ textView: UITextView) {
            let marked = textView.markedTextRange != nil
            let sel = textView.selectedRange
            DispatchQueue.main.async {
                if !self.parent.isActiveHost {
                    guard let claim = self.parent.onDidBecomeFirstResponder else { return }
                    claim()
                }
                self.lastParentFocused = true
                if self.parent.isMarkedTextActive != marked {
                    self.parent.isMarkedTextActive = marked
                }
                if self.parent.selectionUTF16 != sel {
                    self.parent.selectionUTF16 = sel
                }
                if !self.parent.isFocused {
                    self.parent.isFocused = true
                }
            }
        }

        func textViewDidEndEditing(_ textView: UITextView) {
            DispatchQueue.main.async {
                self.lastParentFocused = false
                if self.parent.isActiveHost && self.parent.isFocused {
                    self.parent.isFocused = false
                }
            }
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            true
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            guard let textView = recognizer.view as? UITextView,
                  let text = textView.text, !text.isEmpty else { return }
            let ranges = BracketPlaceholderUITextView.bracketPlaceholderRanges(in: text)
            guard !ranges.isEmpty else { return }

            var location = recognizer.location(in: textView)
            location.x -= textView.textContainerInset.left
            location.y -= textView.textContainerInset.top

            let layoutManager = textView.layoutManager
            let textContainer = textView.textContainer
            var fraction: CGFloat = 0
            let charIndex = layoutManager.characterIndex(
                for: location,
                in: textContainer,
                fractionOfDistanceBetweenInsertionPoints: &fraction
            )

            let matchedRange = ranges.first { range in
                if NSLocationInRange(charIndex, range) {
                    return true
                }
                if charIndex > 0 && fraction < 0.2 && NSLocationInRange(charIndex - 1, range) {
                    return true
                }
                return false
            }
            guard let targetRange = matchedRange else { return }

            let glyphRange = layoutManager.glyphRange(forCharacterRange: targetRange, actualCharacterRange: nil)
            var boundingRect = layoutManager.boundingRect(forGlyphRange: glyphRange, in: textContainer)
            boundingRect = boundingRect.insetBy(dx: -6, dy: -6)
            guard boundingRect.contains(location) else { return }

            DispatchQueue.main.async {
                if !textView.isFirstResponder {
                    textView.becomeFirstResponder()
                }
                textView.selectedRange = targetRange
            }
        }
    }
}

/// Non-blocking native frosted-glass conflict banner displayed above the composer whenever a concurrent
/// cross-device draft edit collides with an actively focused dirty composer or returns HTTP 409 Conflict.
private struct DraftConflictBannerHost: View {
    @Environment(\.colorScheme) private var colorScheme
    let viewModel: ChatViewModel
    @ObservedObject private var syncManager = RoamingDraftSyncManager.shared

    private var activeConflict: DraftConflictState? {
        syncManager.conflict(forLocalKey: viewModel.draftKey)
    }

    private func remotePreviewSummary(for conflict: DraftConflictState) -> String? {
        if conflict.remoteDraft.deleted {
            return nil
        }
        let trimmed = conflict.remoteDraft.text
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "\n", with: " ")
        let attCount = conflict.remoteDraft.attachments.count
        if !trimmed.isEmpty && attCount > 0 {
            return String(localized: "\(trimmed) · \(attCount) 项附件", locale: AppUILanguage.westernDigitLocale)
        }
        if !trimmed.isEmpty {
            return trimmed
        }
        if attCount > 0 {
            return String(localized: "包含 \(attCount) 项附件", locale: AppUILanguage.westernDigitLocale)
        }
        return nil
    }

    var body: some View {
        Group {
            if let conflict = activeConflict {
                let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .center, spacing: 7) {
                        Image(systemName: "arrow.triangle.2.circlepath.circle.fill")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(.orange)

                        VStack(alignment: .leading, spacing: 1.5) {
                            Text(
                                conflict.remoteDraft.deleted
                                    ? String(localized: "\(conflict.remoteDeviceLabel) 已清空草稿")
                                    : String(localized: "检测到来自 \(conflict.remoteDeviceLabel) 的草稿更新")
                            )
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                                .truncationMode(.tail)

                            if let summary = remotePreviewSummary(for: conflict) {
                                Text(summary)
                                    .font(.system(size: 11.5))
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                        }

                        Spacer(minLength: 0)
                    }

                    HStack(spacing: 6) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                syncManager.resolveConflictUseRemote(scopeKey: conflict.scopeKey)
                            }
                        } label: {
                            Text(String(localized: "使用远端版本"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundStyle(.white)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .padding(.horizontal, 10)
                                .frame(height: 27)
                                .background(Color.indigo, in: Capsule())
                        }
                        .buttonStyle(.plain)

                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                syncManager.resolveConflictKeepLocal(scopeKey: conflict.scopeKey)
                            }
                        } label: {
                            Text(String(localized: "保留当前并覆盖"))
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                                .padding(.horizontal, 10)
                                .frame(height: 27)
                                .background(Color.primary.opacity(0.08), in: Capsule())
                                .overlay(
                                    Capsule()
                                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.7)
                                )
                        }
                        .buttonStyle(.plain)

                        if !conflict.remoteDraft.deleted {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.spring(response: 0.25, dampingFraction: 0.88)) {
                                    syncManager.resolveConflictMerge(scopeKey: conflict.scopeKey)
                                }
                            } label: {
                                Text(String(localized: "合并两版"))
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundStyle(.orange)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.85)
                                    .padding(.horizontal, 10)
                                    .frame(height: 27)
                                    .background(Color.orange.opacity(0.14), in: Capsule())
                                    .overlay(
                                        Capsule()
                                            .stroke(Color.orange.opacity(0.32), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }

                        Spacer(minLength: 0)
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .background {
                    ZStack {
                        shape.fill(.ultraThinMaterial)
                        shape.fill(
                            colorScheme == .dark
                                ? Color(red: 0.14, green: 0.13, blue: 0.11).opacity(0.74)
                                : Color.white.opacity(0.86)
                        )
                    }
                }
                .clipShape(shape)
                .overlay {
                    shape.strokeBorder(Color.orange.opacity(colorScheme == .dark ? 0.34 : 0.28), lineWidth: 0.85)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 8, x: 0, y: 3)
                .padding(.horizontal, 12)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.86), value: activeConflict?.id)
    }
}
