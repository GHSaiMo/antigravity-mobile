import SwiftUI
import PhotosUI
import AVFoundation
import Photos
import VisionKit

extension ChatView {
    func handleCancel() {
        guard !viewModel.isSending, !viewModel.isPostSendStopGuarded else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        if AppSettings.shared.confirmBeforeStop {
            showStopTaskConfirmAlert = true
            return
        }
        Task {
            await viewModel.cancelTask()
        }
    }
    
    func handleSend() {
        handleSend(deliveryOverride: .automatic)
    }

    func handleAlternateSend() {
        let override: SendDeliveryOverride = viewModel.isImmediateDeliveryStrategy ? .queue : .immediate
        handleSend(deliveryOverride: override)
    }

    func handleSendSlideAction(_ action: SendSlideAction) {
        switch action {
        case .immediate:
            handleSend(deliveryOverride: .immediate)
        case .queue:
            handleSend(deliveryOverride: .queue)
        case .schedule:
            handleOpenSchedulePrompt(editing: nil)
        }
    }

    func handleOpenSchedulePrompt(editing item: ScheduledPromptItem?) {
        guard ScheduledPromptAccessPolicy.canOpenScheduleEditor(
            cascadeId: viewModel.cascadeId,
            isDraftConversation: viewModel.isDraftConversation,
            isSubagentSession: viewModel.isSubagentSession,
            isEditing: item != nil
        ) else {
            copyToastTask?.cancel()
            withAnimation {
                copyToastMessage = String(localized: "请先进入一个已有对话后再设置定时发送")
            }
            copyToastTask = Task {
                try? await Task.sleep(nanoseconds: 2_200_000_000)
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    withAnimation {
                        copyToastMessage = nil
                    }
                }
            }
            return
        }
        isInputFocused = false
        expandedComposerState.dismiss(animated: false)
        showAttachmentSheet = false
        let initialText = item?.text ?? viewModel.inputText
        let initialModelID = item?.targetModel ?? viewModel.activeModel
        let initialModelName = item?.targetModelName ?? viewModel.activeModelDisplayName
        let attCount = item?.totalAttachmentCount ?? (viewModel.selectedImageData.count + viewModel.selectedFiles.count)
        schedulePromptQuotaReset = nil
        schedulePromptEditorTarget = SchedulePromptPresentation(
            editingItem: item,
            initialText: initialText,
            initialModelID: initialModelID,
            initialModelDisplayName: initialModelName,
            attachmentCount: attCount
        )
        let targetModelForQuota = initialModelID
        Task { @MainActor in
            schedulePromptQuotaReset = await viewModel.resolveNextFiveHourReset(forModelID: targetModelForQuota)
        }
    }

    func handleSend(deliveryOverride: SendDeliveryOverride) {
        guard !viewModel.isSending else { return }
        if dictationManager.isDictating || dictationManager.isFinalizing {
            Task { @MainActor in
                let result = await dictationManager.stopAndFlushResult()
                if !result.userEditedManually,
                   !result.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    viewModel.inputText = result.text
                }
                performSendNow(deliveryOverride: deliveryOverride)
            }
            return
        }
        performSendNow(deliveryOverride: deliveryOverride)
    }

    func dismissKeyboardOnSend() {
        // A keyboard slide starts from the old bottom offset. Inserting the outgoing
        // row mid-slide then shifts the entire history back by the row's height.
        // Only submission closes the keyboard without a separate animation.
        isInputFocused = false
        if isDockedKeyboardVisible {
            // The geometry reader can still include the keyboard for one layout pass.
            // Restore the window inset now so the new row lands above the resting bar.
            outerBottomSafeArea = scrollHUD.underlyingScrollView?.window?.safeAreaInsets.bottom
                ?? ChatBottomBarLayout.initialWindowBottomSafeArea()
            isDockedKeyboardVisible = false
        }
        UIView.performWithoutAnimation {
            UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        }
    }

    func performSendNow(deliveryOverride: SendDeliveryOverride = .automatic, skipBackgroundConfirm: Bool = false) {
        guard !viewModel.isSending else { return }
        let text = viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines)
        let images = viewModel.selectedImageData
        let files = viewModel.selectedFiles
        let slashes = viewModel.selectedSlashCommands
        let contextItems = viewModel.selectedContextItems
        let isSlashBtw = slashes.count == 1 && slashes[0].name.lowercased() == "btw"
        let parsedTypedBtw = slashes.isEmpty ? SlashCommandFilter.parseTypedBtw(text) : nil
        if isSlashBtw || parsedTypedBtw != nil {
            // Wait until any attached files have finished uploading before starting /btw.
            guard files.allSatisfy({ $0.isUploaded }) else { return }
            let question = isSlashBtw ? text : (parsedTypedBtw ?? "")
            let hasExtras = !images.isEmpty || !files.isEmpty || !contextItems.isEmpty
            isInputFocused = false
            expandedComposerState.dismiss(animated: false)
            if (!question.isEmpty || hasExtras) && !viewModel.isDraftConversation && !viewModel.cascadeId.isEmpty {
                viewModel.clearCurrentDraftForSubmission()
                Task {
                    let ok = await viewModel.startBtwAndOpen(
                        question: question,
                        images: images,
                        files: files,
                        contextItems: contextItems
                    )
                    if !ok {
                        await MainActor.run {
                            if viewModel.inputText.isEmpty { viewModel.inputText = text }
                            if viewModel.selectedImageData.isEmpty && !images.isEmpty { viewModel.selectedImageData = images }
                            if viewModel.selectedFiles.isEmpty && !files.isEmpty { viewModel.selectedFiles = files }
                            if viewModel.selectedSlashCommands.isEmpty && !slashes.isEmpty { viewModel.selectedSlashCommands = slashes }
                            if viewModel.selectedContextItems.isEmpty && !contextItems.isEmpty { viewModel.selectedContextItems = contextItems }
                        }
                    }
                }
            } else {
                if !hasExtras {
                    viewModel.inputText = ""
                    viewModel.selectedSlashCommands = []
                }
                if viewModel.isDraftConversation || viewModel.cascadeId.isEmpty {
                    viewModel.errorMessage = String(localized: "请先在主会话发送至少一条消息后再发起旁路提问")
                } else {
                    btwSheetPresentation = BtwSheetPresentation()
                }
            }
            return
        }
        guard !text.isEmpty || !images.isEmpty || !files.isEmpty || !slashes.isEmpty || !contextItems.isEmpty else { return }
        // Files are uploaded in the background; wait until they have all reached the gateway.
        guard files.allSatisfy({ $0.isUploaded }) else { return }
        guard viewModel.settings.serverURL != nil else { return }
        let hasActiveBgWork = viewModel.runningTasks.hasBlockingTasks || viewModel.subagents.contains(where: \.isRunning)
        if deliveryOverride == .immediate && !skipBackgroundConfirm && !viewModel.cascadeId.isEmpty && hasActiveBgWork {
            queuedItemToSendNow = nil
            pendingSendAllMergedConfirm = false
            pendingForceImmediateDraftConfirm = true
            showSendQueuedNowConfirmAlert = true
            return
        }
        UIImpactFeedbackGenerator(style: deliveryOverride == .automatic ? .light : .medium).impactOccurred()
        // Keep composer dismissal and the local send in the same main-actor turn.
        Task { @MainActor in
            guard !viewModel.isSending else { return }
            dismissKeyboardOnSend()
            expandedComposerState.dismiss(animated: false)
            scrollHUD.enterFollowingBottom(clearEntrySettle: true)
            viewModel.armPostSendStopGuard(duration: 0.65)
            _ = await viewModel.sendMessage(
                text: text,
                images: images,
                files: files,
                slashCommands: slashes.map(\.name),
                slashOptions: slashes,
                contextItems: contextItems,
                clearsDraft: true,
                deliveryOverride: deliveryOverride
            )
        }
    }
    
    /// Converts the photos and videos picked in the classic "+" drawer and adds them to the draft.
    func handlePickedAssets(_ assets: [PHAsset]) {
        let imageAssets = assets.filter { $0.mediaType != .video }
        let videoAssets = assets.filter { $0.mediaType == .video }
        if !videoAssets.isEmpty {
            viewModel.addVideoAssets(videoAssets)
        }
        if !imageAssets.isEmpty {
            Task {
                let images = await PhotoAssetLoader.loadImages(imageAssets)
                let compressed = images.compactMap { compressAndResizeImage($0) }
                guard !compressed.isEmpty else { return }
                viewModel.appendDraftImages(compressed)
            }
        }
    }

    /// Compresses and adds privacy-picked UIImage items to the current draft.
    func handlePickedImages(_ images: [UIImage]) {
        let compressed = images.compactMap { compressAndResizeImage($0) }
        guard !compressed.isEmpty else { return }
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        viewModel.appendDraftImages(compressed)
    }

    /// Routes privacy-picked video file URLs into the unified attachment + compression pipeline
    /// (64 MB relay / 200 MB direct limit with automatic H.264/AAC compression prompt).
    func handlePickedVideoURLs(_ urls: [URL]) {
        guard !urls.isEmpty else { return }
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        viewModel.addFiles(from: urls) { _ in
            for url in urls {
                let parent = url.deletingLastPathComponent()
                if parent.deletingLastPathComponent().lastPathComponent == "mgy-picked-videos" {
                    try? FileManager.default.removeItem(at: parent)
                } else {
                    try? FileManager.default.removeItem(at: url)
                }
            }
        }
    }
    
    func removeImage(at index: Int) {
        viewModel.removeDraftImage(at: index)
    }
    
    func openPhotoLibraryWithCamera() {
        let maxCount = ChatViewModel.maxDraftImages
        let currentCount = viewModel.selectedImageData.count
        let remaining = max(0, maxCount - currentCount)
        guard remaining > 0 else {
            UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
            return
        }
        
        ZLPhotoPickerBridge.shared.present(maxCount: remaining) { pickedImages in
            var compressedList: [Data] = []
            for img in pickedImages {
                if let data = compressAndResizeImage(img) {
                    compressedList.append(data)
                }
            }
            guard !compressedList.isEmpty else { return }
            viewModel.appendDraftImages(compressedList)
        }
    }
    
    func compressAndResizeImage(_ uiImage: UIImage) -> Data? {
        let maxDim: CGFloat = 2000
        let pixelWidth = max(1, (uiImage.size.width * uiImage.scale).rounded())
        let pixelHeight = max(1, (uiImage.size.height * uiImage.scale).rounded())
        let longest = max(pixelWidth, pixelHeight)
        let ratio = longest > maxDim ? (maxDim / longest) : 1.0
        let newSize = CGSize(
            width: max(1, (pixelWidth * ratio).rounded()),
            height: max(1, (pixelHeight * ratio).rounded())
        )
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1.0
        format.opaque = true
        format.preferredRange = .standard
        let renderer = UIGraphicsImageRenderer(size: newSize, format: format)
        let targetImage = renderer.image { ctx in
            UIColor.white.setFill()
            ctx.fill(CGRect(origin: .zero, size: newSize))
            uiImage.draw(in: CGRect(origin: .zero, size: newSize))
        }
        return targetImage.jpegData(compressionQuality: 0.65)
    }
    
    func handleCapturedImage(_ uiImage: UIImage) {
        if let data = compressAndResizeImage(uiImage) {
            viewModel.appendDraftImages([data])
        }
    }
    
    func handleCameraAction(focusAfterDismiss: Bool = false) {
        guard UIImagePickerController.isSourceTypeAvailable(.camera) else {
            showCameraUnavailableAlert = true
            return
        }
        
        let status = AVCaptureDevice.authorizationStatus(for: .video)
        switch status {
        case .authorized:
            if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
            showCameraPicker = true
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { granted in
                DispatchQueue.main.async {
                    if granted {
                        if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
                        showCameraPicker = true
                    }
                }
            }
        case .denied, .restricted:
            showCameraPermissionAlert = true
        @unknown default:
            if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
            showCameraPicker = true
        }
    }
    
    func handleScannedImages(_ images: [UIImage]) {
        let maxSlots = max(0, ChatViewModel.maxDraftImages - viewModel.selectedImageData.count)
        let toProcess = Array(images.prefix(maxSlots))
        var datas: [Data] = []
        for img in toProcess {
            if let data = compressAndResizeImage(img) {
                datas.append(data)
            }
        }
        if !datas.isEmpty {
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            viewModel.appendDraftImages(datas)
        }
    }
    
    func handleDocumentScannerAction(focusAfterDismiss: Bool = false) {
        guard VNDocumentCameraViewController.isSupported else {
            showCameraUnavailableAlert = true
            return
        }
        
        let status = AVCaptureDevice.authorizationStatus(for: .video)
        switch status {
        case .authorized:
            if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
            showDocumentScanner = true
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { granted in
                DispatchQueue.main.async {
                    if granted {
                        if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
                        showDocumentScanner = true
                    }
                }
            }
        case .denied, .restricted:
            showCameraPermissionAlert = true
        @unknown default:
            if focusAfterDismiss { shouldFocusInputAfterCaptureDismiss = true }
            showDocumentScanner = true
        }
    }
    
    func handleAudioRecordAction() {
        let currentKey = viewModel.draftKey
        if audioRecorder.isRecording && audioRecorder.currentCascadeId != currentKey {
            showOtherSessionRecordingAlert = true
            return
        }
        if voiceCall.isInCall {
            voiceCall.endCall()
        }
        audioRecorder.startRecording(
            cascadeId: currentKey,
            conversationTitle: viewModel.currentTitle
        ) { granted in
            if !granted {
                showMicrophonePermissionAlert = true
            } else {
                viewModel.saveCurrentDraft()
            }
        }
    }

    /// 语音明确进入 failed 后弹出排查气泡（通话此时已被 VoiceCallManager 自动挂断）。
    /// 安装后永久只弹出一次，避免后续偶发断线反复打扰。
    func handleVoiceCallStateChange(_ state: VoiceCallManager.CallState) {
        guard case .failed(let reason) = state else { return }
        // 后端主动禁用实时语音中继（如 agy CLI 返回 404）：直接复用错误横幅告知原因与替代方案，
        // 不弹出面向桌面客户端的排查气泡，也不消耗一次性排查气泡标记。
        if voiceCall.lastFailureReasonCode == VoiceCallManager.failureReasonRelayDisabled {
            viewModel.errorMessage = reason
            return
        }
        // 未配置服务器地址属于本地配置问题，与语音链路无关
        guard reason != "未配置服务器地址", reason != String(localized: "未配置服务器地址") else { return }
        guard !AppSettings.shared.hasShownVoiceTroubleshootBubble else { return }
        AppSettings.shared.hasShownVoiceTroubleshootBubble = true
        expandedComposerState.dismiss(animated: false)
        isInputFocused = false
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        withAnimation { showVoiceTroubleshootBubble = true }
    }

    func handleStartVoiceCall() {
        if AppSettings.shared.isDemoMode {
            viewModel.errorMessage = String(localized: "演示模式暂不支持实时语音通话，请发送文字或体验离线演示对话")
            return
        }
        if !GatewayCompatStore.shared.isAvailable(GatewayFeature.voiceCall) {
            viewModel.errorMessage = String(localized: "当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。")
            return
        }
        if audioRecorder.isRecording {
            audioRecorder.cancelRecording()
        }
        switch AVAudioApplication.shared.recordPermission {
        case .granted:
            beginLiveVoiceCall()
        case .undetermined:
            AVAudioApplication.requestRecordPermission { granted in
                DispatchQueue.main.async {
                    if granted {
                        beginLiveVoiceCall()
                    } else {
                        showMicrophonePermissionAlert = true
                    }
                }
            }
        case .denied:
            showMicrophonePermissionAlert = true
        @unknown default:
            beginLiveVoiceCall()
        }
    }

    private func beginLiveVoiceCall() {
        isInputFocused = false
        Task { @MainActor in
            do {
                let cid = try await viewModel.ensureCascadeForVoiceCall()
                voiceCall.onCascadeBound = { newCascadeId in
                    Task { @MainActor in
                        viewModel.bindVoiceCascadeId(newCascadeId)
                    }
                }
                voiceCall.startCall(
                    cascadeId: cid,
                    modelIdOrEnum: viewModel.activeModel,
                    baseURL: AppSettings.shared.serverURL
                )
            } catch {
                viewModel.errorMessage = String(localized: "无法启动实时语音会话：\(error.localizedDescription)")
            }
        }
    }
    
    func insertCommitAndPush() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let toAppend = "Commit and Push"
        if viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            viewModel.inputText = toAppend
        } else {
            viewModel.inputText += "\n" + toAppend
        }
        scrollHUD.enterFollowingBottom(clearEntrySettle: true)
        isInputFocused = true
    }
    
    func handleContinue() {
        guard !viewModel.isSending && !viewModel.isActivelyRunning else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        let text = viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines)
        let textToSend = text.isEmpty ? "Continue" : "\(text)\nContinue"
        Task { @MainActor in
            guard !viewModel.isSending else { return }
            dismissKeyboardOnSend()
            expandedComposerState.dismiss(animated: false)
            viewModel.inputText = ""
            await viewModel.sendMessage(text: textToSend)
        }
    }
    
    func insertContinue() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let toAppend = "Continue"
        if viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            viewModel.inputText = toAppend
        } else {
            viewModel.inputText += "\n" + toAppend
        }
        isInputFocused = true
    }
    
    func handleProceed() {
        isInputFocused = false
        expandedComposerState.dismiss(animated: false)
        Task {
            await viewModel.proceedArtifact()
        }
    }
    
}
