import Foundation
import SwiftUI
import UIKit
import PhotosUI
import AVFoundation

private struct ChatFloatingCardsBudget {
    let runningTasksMaxHeight: CGFloat
    let subagentsMaxHeight: CGFloat
    let queuedAvailableHeight: CGFloat
    let interactionAvailableHeight: CGFloat?

    static func compute(
        chatAreaHeight: CGFloat,
        topReserve: CGFloat,
        bottomReserve: CGFloat,
        isCompactContext: Bool,
        showsRunningTasks: Bool,
        showsSubagents: Bool,
        showsQueuedMessages: Bool,
        showsInteraction: Bool,
        showsVoiceCall: Bool,
        showsAudioRecording: Bool
    ) -> ChatFloatingCardsBudget {
        let hasMeasuredChatArea = chatAreaHeight > 0
        let rawHeight = hasMeasuredChatArea ? chatAreaHeight : (isCompactContext ? 280 : 460)
        let fixedReserve: CGFloat = topReserve + bottomReserve
            + (showsVoiceCall ? 78 : 0)
            + (showsAudioRecording ? 112 : 0)
        let usableHeight = max(96, rawHeight - fixedReserve)
        let compact = isCompactContext || usableHeight < 360
        let taskCardCount = (showsRunningTasks ? 1 : 0) + (showsSubagents ? 1 : 0)

        let perTaskCardBudget: CGFloat
        if taskCardCount == 0 {
            perTaskCardBudget = compact ? 150 : 280
        } else if showsInteraction {
            let combinedCap = min(
                compact ? 112 : 220,
                max(96, usableHeight * (taskCardCount == 1 ? 0.28 : 0.36))
            )
            perTaskCardBudget = max(92, (combinedCap / CGFloat(taskCardCount)).rounded(.down))
        } else if showsQueuedMessages {
            let fraction: CGFloat = taskCardCount == 1 ? (compact ? 0.34 : 0.32) : 0.46
            let maxCap: CGFloat = taskCardCount == 1 ? (compact ? 150 : 220) : (compact ? 210 : 320)
            let combinedCap = min(maxCap, max(96, usableHeight * fraction))
            perTaskCardBudget = max(92, (combinedCap / CGFloat(taskCardCount)).rounded(.down))
        } else if taskCardCount == 1 {
            let preferred = compact
                ? min(210, max(104, usableHeight * 0.46))
                : min(320, max(132, usableHeight * 0.46))
            perTaskCardBudget = min(preferred, max(92, usableHeight - 16)).rounded(.down)
        } else {
            let combinedPreferred = compact
                ? min(260, usableHeight * 0.70)
                : min(440, usableHeight * 0.68)
            let combinedCap = min(combinedPreferred, max(184, usableHeight - 16))
            perTaskCardBudget = max(92, (combinedCap / 2).rounded(.down))
        }

        let taskCardsReserved = CGFloat(taskCardCount) * perTaskCardBudget
        let queuedAvail: CGFloat
        if taskCardCount > 0 || showsInteraction {
            let interactionReserveForQueue: CGFloat = showsInteraction ? min(200, usableHeight * 0.40) : 0
            queuedAvail = max(160, (usableHeight - taskCardsReserved - interactionReserveForQueue).rounded(.down))
        } else {
            queuedAvail = hasMeasuredChatArea ? max(160, usableHeight) : 460
        }

        let interactionAvail: CGFloat?
        if hasMeasuredChatArea {
            let otherCardsReserve = taskCardsReserved + (showsQueuedMessages ? (compact ? 110 : 140) : 0)
            let minInteractionFloor = min(usableHeight, max(120, usableHeight * 0.52))
            interactionAvail = max(minInteractionFloor, (usableHeight - otherCardsReserve).rounded(.down))
        } else {
            interactionAvail = nil
        }

        return ChatFloatingCardsBudget(
            runningTasksMaxHeight: perTaskCardBudget,
            subagentsMaxHeight: perTaskCardBudget,
            queuedAvailableHeight: queuedAvail,
            interactionAvailableHeight: interactionAvail
        )
    }
}

extension ChatView {
    @ViewBuilder
    var floatingActivityHub: some View {
        let suppressForVoiceTip = showVoiceTroubleshootBubble && !voiceCall.isInCall
        if !suppressForVoiceTip {
            let deliverables = isOverviewHubExpanded ? Self.extractOverviewDeliverables(from: viewModel.messages) : []
            ChatActivityFloatingHubView(
                isExpanded: $isOverviewHubExpanded,
                showCollapsedPill: AppSettings.shared.taskAssistMode == .floatingPill,
                cascadeId: viewModel.cascadeId,
                isDraftConversation: viewModel.isDraftConversation,
                runningTasks: viewModel.runningTasks,
                globalBackgroundTasksCount: viewModel.globalBackgroundTasks.count,
                subagents: viewModel.subagents,
                sideQuestions: viewModel.sideQuestions,
                deliverables: deliverables,
                isSwarmActive: viewModel.isSwarmActive,
                swarmWorkingCount: viewModel.swarmBrief?.workingCount ?? 0,
                swarmTotalCount: viewModel.swarmBrief?.totalMembers ?? 0,
                permissionCompactLabel: viewModel.conversationPermissionCompactLabel,
                effectivePermissionMode: viewModel.effectiveConversationPermissionMode,
                isPermissionOverridden: viewModel.isConversationPermissionOverridden,
                globalPermissionMode: viewModel.permissionState.effectiveGlobalMode,
                cachedChangesData: viewModel.changesSheet?.data,
                messageCount: viewModel.messages.count,
                canStopSubagents: GatewayCompatStore.shared.isAvailable(GatewayFeature.subagents),
                maxAvailableHeight: chatAreaHeight > 0 ? max(240, chatAreaHeight - floatingActivityHubTopInset) : 480,
                onOpenReview: {
                    isOverviewHubExpanded = false
                    viewModel.openChangesSheet(initialTab: .changes)
                },
                onOpenWorkspaceFiles: {
                    isOverviewHubExpanded = false
                    viewModel.openChangesSheet(initialTab: .files)
                },
                onOpenGitCommit: {
                    isOverviewHubExpanded = false
                    viewModel.openGitSheet()
                },
                onOpenPluginsCenter: {
                    isOverviewHubExpanded = false
                    mcpSkillsInitialTabOverride = .mcp
                    showMcpSkillsSheet = true
                },
                onOpenBackgroundTasksCenter: {
                    isOverviewHubExpanded = false
                    mcpSkillsInitialTabOverride = .tasks
                    showMcpSkillsSheet = true
                },
                onOpenSwarm: {
                    isOverviewHubExpanded = false
                    showSwarmSheet = true
                },
                onStartSideQuestion: {
                    isOverviewHubExpanded = false
                    btwSheetPresentation = BtwSheetPresentation()
                },
                onOpenSideQuestion: { targetCascadeId in
                    isOverviewHubExpanded = false
                    NotificationCenter.default.post(
                        name: .openConversationById,
                        object: targetCascadeId
                    )
                },
                onOpenDeliverableURI: { uri in
                    isOverviewHubExpanded = false
                    if let url = URL(string: uri) {
                        _ = handleURLTap(url)
                    }
                },
                onSelectPermissionMode: { mode in
                    markChatToolsPermissionTipSeen()
                    if mode == "turbo" && !(viewModel.isConversationPermissionOverridden && viewModel.effectiveConversationPermissionMode == "turbo") {
                        isOverviewHubExpanded = false
                        showAutoPermissionConfirm = true
                    } else {
                        Task { await viewModel.updateConversationPermissionMode(mode) }
                    }
                },
                onStopTask: { task in
                    Task { await viewModel.stopTask(task) }
                },
                onSendTaskToBackground: { task in
                    Task { await viewModel.sendTaskToBackground(stepIndices: [task.stepIndex]) }
                },
                onStopSubagent: { item in
                    Task { await viewModel.stopSubagent(item) }
                }
            )
        }
    }

    private static func extractOverviewDeliverables(from messages: [ChatMessage]) -> [ArtifactItem] {
        var seenURIs = Set<String>()
        var items: [ArtifactItem] = []
        for msg in messages.reversed() {
            for art in msg.artifacts {
                let cleanURI = art.uri.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !cleanURI.isEmpty, seenURIs.insert(cleanURI).inserted else { continue }
                items.append(art)
            }
        }
        return items
    }

    @ViewBuilder
    var floatingCards: some View {
        let suppressAuxCardsForVoiceTip = showVoiceTroubleshootBubble && !voiceCall.isInCall
        let runningSubagents = viewModel.subagents.filter(\.isRunning)
        let showsRunningTasksCard = !AppSettings.shared.useFloatingOverviewHub && !viewModel.runningTasks.isEmpty && !suppressAuxCardsForVoiceTip
        let showsSubagentsCard = !AppSettings.shared.useFloatingOverviewHub && !runningSubagents.isEmpty && !suppressAuxCardsForVoiceTip
        let showsQueuedCard = !viewModel.queuedMessages.isEmpty && !suppressAuxCardsForVoiceTip
        let showsVoiceCallCard = voiceCall.isInCall
        let showsAudioRecordingCard = audioRecorder.isRecording && audioRecorder.currentCascadeId == viewModel.draftKey
        let showsInteractionCard = viewModel.pendingInteraction != nil
        let showsErrorBanner = viewModel.errorMessage != nil && (!viewModel.messages.isEmpty || viewModel.isNewConversation)
        let cardBudget = ChatFloatingCardsBudget.compute(
            chatAreaHeight: chatAreaHeight,
            topReserve: floatingActivityHubTopInset + (showsErrorBanner ? 60 : 0),
            bottomReserve: interactionEditingBottomPadding,
            isCompactContext: isDockedKeyboardVisible || isInputFocused,
            showsRunningTasks: showsRunningTasksCard,
            showsSubagents: showsSubagentsCard,
            showsQueuedMessages: showsQueuedCard,
            showsInteraction: showsInteractionCard,
            showsVoiceCall: showsVoiceCallCard,
            showsAudioRecording: showsAudioRecordingCard
        )

        if showsRunningTasksCard {
            RunningTasksCardView(
                cascadeId: viewModel.cascadeId,
                items: viewModel.runningTasks,
                maxAvailableHeight: cardBudget.runningTasksMaxHeight,
                onStop: { task in
                    Task {
                        await viewModel.stopTask(task)
                    }
                },
                onSendToBackground: { task in
                    Task {
                        await viewModel.sendTaskToBackground(stepIndices: [task.stepIndex])
                    }
                },
                onToggleExpand: { isExpanded in
                    handleFloatingCardToggle(isExpanded: isExpanded)
                }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }

        // 底部只放仍在运行的子代理（方便随时关停）；已结束的留在消息流里的内联卡片中，不占底部位置
        if showsSubagentsCard {
            SubagentsCardView(
                items: runningSubagents,
                canStop: GatewayCompatStore.shared.isAvailable(GatewayFeature.subagents),
                maxAvailableHeight: cardBudget.subagentsMaxHeight,
                onStop: { item in
                    Task { await viewModel.stopSubagent(item) }
                },
                onToggleExpand: { isExpanded in
                    handleFloatingCardToggle(isExpanded: isExpanded)
                }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
        if showsQueuedCard {
            let activeSubagents = viewModel.subagents.filter { $0.isRunning }
            let blockingTasks = viewModel.runningTasks.filter { $0.isDaemon != true }
            let effectiveTasks = blockingTasks.isEmpty ? viewModel.runningTasks : blockingTasks
            let hasActiveBgWork = viewModel.isActivelyRunning || !effectiveTasks.isEmpty || !activeSubagents.isEmpty
            let blockingNames: [String] = {
                var names: [String] = []
                for sa in activeSubagents {
                    let label = (sa.role?.isEmpty == false ? sa.role : sa.typeName) ?? ""
                    let clean = label.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !clean.isEmpty { names.append(clean) }
                }
                for task in effectiveTasks {
                    let sanitizedCmd = RunningTaskCommandSanitizer.extractDisplayCommand(task.commandLine)
                    let localizedToolFallback: String? = {
                        switch task.toolName?.lowercased() {
                        case "run_command": return String(localized: "运行命令")
                        case "browser": return String(localized: "浏览器任务")
                        case "research": return String(localized: "代码检索")
                        case "search_web": return String(localized: "网页搜索")
                        default: return task.toolName
                        }
                    }()
                    let raw = (task.toolSummary?.isEmpty == false ? task.toolSummary : nil)
                        ?? sanitizedCmd
                        ?? localizedToolFallback
                        ?? ""
                    let clean = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !clean.isEmpty {
                        names.append(clean.count > 18 ? String(clean.prefix(18)) + "…" : clean)
                    }
                }
                return names
            }()
            let managedQueueOn = viewModel.effectiveManagedQueueEnabled
            QueuedMessagesCardView(
                cascadeId: viewModel.cascadeId,
                items: viewModel.queuedMessages,
                hasActiveBackgroundWork: hasActiveBgWork,
                blockingWorkNames: blockingNames,
                inFlightClientIds: viewModel.inFlightQueueClientIds,
                deliveredClientIds: viewModel.recentlyDeliveredQueueClientIds,
                confirmingClientIds: viewModel.confirmingQueueClientIds,
                queueMode: viewModel.queueDeliveryMode,
                managedQueueEnabled: managedQueueOn,
                maxAvailableHeight: cardBudget.queuedAvailableHeight,
                isInputFocused: isInputFocused,
                onSelectQueueMode: managedQueueOn ? { mode in
                    viewModel.setQueueDeliveryMode(mode)
                } : nil,
                onToggleQueueMode: managedQueueOn ? {
                    viewModel.toggleQueueDeliveryMode()
                } : nil,
                onSendAllMergedNow: managedQueueOn ? {
                    if hasActiveBgWork {
                        queuedItemToSendNow = nil
                        pendingSendAllMergedConfirm = true
                        showSendQueuedNowConfirmAlert = true
                    } else {
                        Task {
                            await viewModel.sendAllQueuedMergedNow()
                        }
                    }
                } : nil,
                onSendNow: { item in
                    if hasActiveBgWork {
                        pendingSendAllMergedConfirm = false
                        queuedItemToSendNow = item
                        showSendQueuedNowConfirmAlert = true
                    } else {
                        Task {
                            await viewModel.sendQueuedMessageNow(item: item)
                        }
                    }
                },
                onEdit: { item in
                    viewModel.editQueuedMessage(item: item)
                    isInputFocused = true
                },
                onDelete: { item in
                    viewModel.deleteQueuedMessage(item: item)
                },
                onToggleExpand: { isExpanded in
                    handleFloatingCardToggle(isExpanded: isExpanded)
                }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
        
        if showVoiceTroubleshootBubble && !voiceCall.isInCall {
            let voiceBannerReserve: CGFloat = floatingActivityHubTopInset
            let availableVoiceBubbleHeight: CGFloat? = chatAreaHeight > 0
                ? max(220, chatAreaHeight - voiceBannerReserve - 12)
                : nil
            VoiceTroubleshootBubbleView(
                maxAvailableHeight: availableVoiceBubbleHeight,
                onRetry: {
                    withAnimation { showVoiceTroubleshootBubble = false }
                },
                onTroubleshoot: {
                    withAnimation { showVoiceTroubleshootBubble = false }
                    Task {
                        await viewModel.sendMessage(text: VoiceCallManager.troubleshootPrompt)
                    }
                }
            )
            .layoutPriority(1)
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }

        if voiceCall.isInCall {
            VoiceCallCardView(
                voiceCall: voiceCall,
                isAgentRunning: viewModel.isActivelyRunning,
                onStopAgentTask: {
                    handleCancel()
                }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }

        if audioRecorder.isRecording && audioRecorder.currentCascadeId == viewModel.draftKey {
            AudioRecordingCardView(
                recorder: audioRecorder,
                onCancel: {
                    audioRecorder.cancelRecording()
                    viewModel.saveCurrentDraft()
                },
                onDone: {
                    if let fileURL = audioRecorder.stopRecording() {
                        viewModel.addFiles(from: [fileURL])
                        viewModel.saveCurrentDraft()
                    }
                },
                onSend: {
                    if let fileURL = audioRecorder.stopRecording() {
                        viewModel.addFiles(from: [fileURL])
                        viewModel.saveCurrentDraft()
                        Task {
                            for _ in 0..<100 {
                                if viewModel.selectedFiles.allSatisfy({ $0.isUploaded }) { break }
                                try? await Task.sleep(nanoseconds: 100_000_000)
                            }
                            handleSend()
                        }
                    }
                }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
        
        if let interaction = viewModel.pendingInteraction {
            InteractionCardView(
                interaction: interaction,
                cascadeId: viewModel.cascadeId,
                isSubmitting: viewModel.isSubmittingInteraction,
                maxAvailableHeight: cardBudget.interactionAvailableHeight,
                onSubmit: { optionId, writeInText, target, questionResponses in
                    Task {
                        await viewModel.submitInteraction(optionId: optionId, writeInText: writeInText, target: target, questionResponses: questionResponses)
                    }
                },
                onSkip: { questionResponses in
                    Task {
                        await viewModel.skipInteraction(questionResponses: questionResponses)
                    }
                },
                onIgnore: AppSettings.shared.useFloatingComposer ? {
                    Task {
                        await viewModel.dismissCurrentAttention(kind: "interaction")
                    }
                } : nil,
                onToggleExpand: { isExpanded in
                    handleFloatingCardToggle(isExpanded: isExpanded)
                },
                onEditingWriteInChange: { isEditing in
                    if isEditingInteractionWriteIn != isEditing {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            isEditingInteractionWriteIn = isEditing
                        }
                    }
                },
                onWillStartDictation: {
                    if dictationManager.isDictating || dictationManager.isFinalizing {
                        dictationManager.stop()
                    }
                    if audioRecorder.isRecording {
                        audioRecorder.cancelRecording()
                    }
                },
                onDictationError: { err in
                    viewModel.errorMessage = err
                },
                onMicrophonePermissionDenied: {
                    showMicrophonePermissionAlert = true
                }
            )
            .id(interaction.id)
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }
    
    @ViewBuilder
    var errorBanner: some View {
        if let err = viewModel.errorMessage, (!viewModel.messages.isEmpty || viewModel.isNewConversation) {
            let guide = ErrorDiagnostics.diagnose(message: err)
            let isActionable = !err.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            HStack(spacing: 8) {
                Button {
                    showErrorTroubleshootSheet = true
                } label: {
                    HStack(spacing: 8) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .foregroundColor(guide.severity == .critical ? .red : .orange)
                            .font(.system(size: 14))
                        VStack(alignment: .leading, spacing: 2) {
                            Text(guide.category == .generic ? err : guide.title)
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundColor(.primary)
                                .lineLimit(2)
                                .multilineTextAlignment(.leading)
                            if guide.category != .generic, let firstCheck = guide.checks.first {
                                Text(firstCheck)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                            }
                        }
                        Spacer(minLength: 4)
                        if isActionable {
                            Text("排查 ›")
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundColor(.indigo)
                                .fixedSize()
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                Button(action: {
                    viewModel.errorMessage = nil
                }) {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundColor(.secondary)
                        .font(.system(size: 14))
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .secondarySystemBackground))
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke((guide.severity == .critical ? Color.red : Color.orange).opacity(0.25), lineWidth: 1)
            )
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .padding(.horizontal, 16)
            .padding(.bottom, 6)
        }
    }
    
    func openExternalWebURLDirectly(_ url: URL) {
        let webURL = MarkdownContentView.canonicalWebURL(url)
        if GitHubPRLinkExtractor.parse(url: webURL) != nil {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            selectedGitHubPRItem = IdentifiableURL(url: webURL)
            return
        }
        // Local/LAN/private/loopback/Tailscale addresses (e.g. http://10.0.0.152) link out directly
        // to the device's default browser so they aren't trapped in out-of-process SFSafariViewController.
        if MarkdownContentView.isLocalNetworkWebURL(webURL) {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            UIApplication.shared.open(webURL, options: [:]) { opened in
                if !opened {
                    Task { @MainActor in
                        viewModel.openInAppBrowser(url: webURL)
                    }
                }
            }
            return
        }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        viewModel.openInAppBrowser(url: webURL)
    }

    func handleURLTap(_ url: URL) -> OpenURLAction.Result {
        // -1. Internal inline code / highlight tap-to-copy links (nonce-verified)
        if let copyEntry = InlineCopyActionRegistry.shared.resolve(url) {
            performInlineCopy(copyEntry)
            return .handled
        }
        if InlineCopyActionRegistry.isInternalCopyURL(url) {
            return .handled
        }

        let clean = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
        let unescaped = clean.removingPercentEncoding ?? clean
        let lower = unescaped.lowercased()
        let pathLower = url.path.lowercased()
        let fileTargetURI: String = {
            if url.scheme?.lowercased() == "file",
               var comps = URLComponents(url: url, resolvingAgainstBaseURL: false) {
                comps.fragment = nil
                comps.query = nil
                if let stripped = comps.url?.absoluteString, !stripped.isEmpty {
                    return stripped
                }
            }
            return unescaped
        }()

        // 0. Native Sidecar UI links (sidecar://<id>/...)
        if url.scheme?.lowercased() == "sidecar" {
            let sidecarId = (url.host ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if ["dashboard", "automations", "sidecars", "schedule", "schedules"].contains(sidecarId.lowercased()) {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                mcpSkillsInitialTabOverride = .automations
                showMcpSkillsSheet = true
                return .handled
            }
            if !sidecarId.isEmpty, let gwURL = AppSettings.shared.gatewayURL {
                let relPath = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                let lowerSidecarId = sidecarId.lowercased()
                if lowerSidecarId == "swarm" || lowerSidecarId == "swarm_board" {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    showSwarmSheet = true
                    return .handled
                }
                let isValidSidecarId = sidecarId != "."
                    && sidecarId != ".."
                    && sidecarId.allSatisfy { ch in
                        ch.isASCII && (ch.isLetter || ch.isNumber || ch == "." || ch == "_" || ch == "-")
                    }
                guard isValidSidecarId else {
                    return .handled
                }
                let relSegments = relPath.isEmpty ? [] : relPath.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
                let hasUnsafeSegment = relSegments.contains { seg in
                    seg.isEmpty || seg == "." || seg == ".." || seg.contains("\\") || seg.contains("\0")
                }
                guard !hasUnsafeSegment else {
                    return .handled
                }
                let baseTarget = gwURL.appendingPathComponent("gateway/sidecar-ui/\(sidecarId)")
                var target = baseTarget
                for seg in relSegments {
                    target = target.appendingPathComponent(seg)
                }
                let baseStdPath = baseTarget.standardized.path
                let targetStdPath = target.standardized.path
                guard targetStdPath == baseStdPath || targetStdPath.hasPrefix(baseStdPath + "/") else {
                    return .handled
                }
                if let srcComps = URLComponents(url: url, resolvingAgainstBaseURL: false),
                   var comps = URLComponents(url: target, resolvingAgainstBaseURL: false) {
                    if let query = srcComps.percentEncodedQuery, !query.isEmpty {
                        comps.percentEncodedQuery = query
                    }
                    if let fragment = srcComps.percentEncodedFragment, !fragment.isEmpty {
                        comps.percentEncodedFragment = fragment
                    }
                    if let full = comps.url { target = full }
                }
                let effectiveLight: Bool = {
                    if let cs = AppSettings.shared.colorScheme {
                        return cs == .light
                    }
                    let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
                    let activeScene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first
                    let windowStyle = (activeScene?.windows.first(where: \.isKeyWindow) ?? activeScene?.windows.first)?.traitCollection.userInterfaceStyle
                    let resolvedStyle = (windowStyle != nil && windowStyle != .unspecified)
                        ? windowStyle!
                        : UITraitCollection.current.userInterfaceStyle
                    return resolvedStyle == .light
                }()
                let mgyTheme = effectiveLight ? "light" : "dark"
                let trimmedCascadeId = viewModel.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
                let mgyCascade: String? = (!viewModel.isDraftConversation && !trimmedCascadeId.isEmpty) ? trimmedCascadeId : nil
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                Task { @MainActor in
                    let ticket = try? await APIClient.shared.fetchWSTicket(baseURL: gwURL)
                    var finalTarget = target
                    if var comps = URLComponents(url: target, resolvingAgainstBaseURL: false) {
                        var items = comps.queryItems ?? []
                        items.removeAll { ["ticket", "mgy_cascade", "mgy_theme"].contains($0.name.lowercased()) }
                        if let mgyCascade {
                            items.append(URLQueryItem(name: "mgy_cascade", value: mgyCascade))
                        }
                        items.append(URLQueryItem(name: "mgy_theme", value: mgyTheme))
                        if let ticket, !ticket.isEmpty {
                            items.append(URLQueryItem(name: "ticket", value: ticket))
                        }
                        comps.queryItems = items
                        if let resolvedURL = comps.url {
                            finalTarget = resolvedURL
                        }
                    }
                    viewModel.openInAppBrowser(url: finalTarget)
                }
                return .handled
            }
        }
        
        // 0.5 External Web URLs: route BEFORE local file/markdown extension checks so web URLs
        // ending in .html / .md / .json / .zip / .png present the Open/Copy action sheet instead of
        // immediately navigating away or hitting the local file downloader.
        let isExternalWeb = MarkdownContentView.isExternalWebURL(url)
        if isExternalWeb {
            let webURL = MarkdownContentView.canonicalWebURL(url)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            let title = InlineCopyActionRegistry.shared.resolveExternalLinkTitle(for: webURL)
            pendingExternalLink = PendingExternalLink(url: webURL, displayTitle: title)
            return .handled
        }

        let uriParam = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "uri" })?.value
        let decodedFileName: String = {
            if let param = uriParam, !param.isEmpty {
                let fn = (param as NSString).lastPathComponent.removingPercentEncoding ?? (param as NSString).lastPathComponent
                if !fn.isEmpty && fn != "raw" { return fn }
            }
            if let last = url.lastPathComponent.removingPercentEncoding, !last.isEmpty, last != "raw" {
                return last
            }
            let fn = (unescaped as NSString).lastPathComponent
            return fn.isEmpty ? String(localized: "文档详情") : fn
        }()
        
        let uriLower = (uriParam ?? "").lowercased()
        let uriPathLower = uriLower.split(separator: "#", maxSplits: 1).first
            .flatMap { $0.split(separator: "?", maxSplits: 1).first }
            .map(String.init) ?? uriLower
        let isZipFile = lower.hasSuffix(".zip") || pathLower.hasSuffix(".zip") || uriLower.hasSuffix(".zip") ||
            lower.contains(".zip?") || lower.contains(".zip#")
        if isZipFile {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            if FileIconResolver.isWeChatChatArchive(decodedFileName) || FileIconResolver.isWeChatChatArchive(fileTargetURI) {
                viewModel.openWeChatArchive(uri: fileTargetURI, fileName: decodedFileName)
            } else {
                viewModel.downloadAndPreviewDocument(uri: fileTargetURI, fileName: decodedFileName, isHTML: false)
            }
            return .handled
        }

        // 1. Images, Presentations, Videos, Audio & Office documents (PNG, JPG, MP4, MOV, M4A, MP3, PPTX, PPT, KEY, DOCX, XLSX, PDF, HTML, etc.)
        let isHTML = lower.hasSuffix(".html") || lower.hasSuffix(".htm") ||
            pathLower.hasSuffix(".html") || pathLower.hasSuffix(".htm") ||
            uriLower.hasSuffix(".html") || uriLower.hasSuffix(".htm") ||
            uriPathLower.hasSuffix(".html") || uriPathLower.hasSuffix(".htm") ||
            lower.contains(".html?") || lower.contains(".htm?") ||
            lower.contains(".html#") || lower.contains(".htm#")
        let documentExtensions = [".pptx", ".ppt", ".key", ".pdf", ".docx", ".doc", ".xlsx", ".xls", ".numbers", ".pages", ".ipynb", ".html", ".htm", ".txt", ".csv", ".json", ".log", ".r"]
        let imageExtensions = [".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif", ".bmp", ".svg", ".ico", ".tiff", ".tif"]
        let videoExtensions = [".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp", ".ts", ".flv"]
        let audioExtensions = [".m4a", ".mp3", ".wav", ".aac", ".caf", ".flac", ".ogg", ".oga", ".opus", ".amr", ".wma"]
        let allPreviewExtensions = documentExtensions + imageExtensions + videoExtensions + audioExtensions
        
        let isPreviewableFile = allPreviewExtensions.contains { ext in
            lower.hasSuffix(ext) || pathLower.hasSuffix(ext) || uriPathLower.hasSuffix(ext) || lower.contains(ext + "?") || lower.contains(ext + "#")
        }
        
        if isPreviewableFile {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            viewModel.downloadAndPreviewDocument(uri: fileTargetURI, fileName: decodedFileName, isHTML: isHTML)
            return .handled
        }
        
        // 2. Markdown, LaTeX & Plan Artifacts
        let markdownExtensions = [".md", ".markdown", ".rmd", ".rmarkdown", ".tex", ".latex"]
        let isMarkdownArtifact = markdownExtensions.contains { ext in
            lower.hasSuffix(ext) || pathLower.hasSuffix(ext) || uriPathLower.hasSuffix(ext) ||
            lower.contains(ext + "#") || lower.contains(ext + "?")
        } || lower.contains("implementation_plan") || lower.contains("walkthrough") ||
            lower.contains("/brain/") || lower.contains("/static/artifacts/")
        if isMarkdownArtifact {
            let docTitle: String = {
                if lower.contains("walkthrough") {
                    return String(localized: "演练总结")
                } else if lower.contains("implementation_plan") {
                    return String(localized: "实施方案")
                }
                return decodedFileName
            }()
            viewModel.openMarkdownViewer(uri: fileTargetURI, title: docTitle)
            return .handled
        }
        
        // 3. GitHub Pull Request links (live status + details before opening Safari)
        if let scheme = url.scheme?.lowercased(), (scheme == "http" || scheme == "https"),
           GitHubPRLinkExtractor.parse(url: url) != nil {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            selectedGitHubPRItem = IdentifiableURL(url: MarkdownContentView.canonicalWebURL(url))
            return .handled
        }

        // 4. External Web links (Open in immersive in-app Safari)
        if let scheme = url.scheme?.lowercased(), (scheme == "http" || scheme == "https") {
            let webURL = MarkdownContentView.canonicalWebURL(url)
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            viewModel.openInAppBrowser(url: webURL)
            return .handled
        }
        
        return .handled
    }
    
    @ViewBuilder
    func renderMarkdownViewer(data: MarkdownFileViewerData) -> some View {
        MarkdownViewerSheet(
            data: data,
            cascadeId: viewModel.cascadeId,
            onDismiss: {
                viewModel.closeMarkdownViewer()
            },
            onProceed: {
                viewModel.proceedFromViewer()
            },
            onRetry: {
                viewModel.openMarkdownViewer(uri: data.uri, title: data.title, forceRefresh: true)
            },
            onRefresh: {
                viewModel.openMarkdownViewer(uri: data.uri, title: data.title, forceRefresh: true)
            }
        )
    }
    
}
