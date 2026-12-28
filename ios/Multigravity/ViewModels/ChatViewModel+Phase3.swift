import Foundation
import SwiftUI

extension Notification.Name {
    public static let openConversationById = Notification.Name("multigravity.openConversationById")
    public static let permissionPresetDidChange = Notification.Name("multigravity.permissionPresetDidChange")
    public static let btwInsertedIntoParentDraft = Notification.Name("multigravity.btwInsertedIntoParentDraft")
}

extension ChatViewModel {
    // MARK: - Phase 3: Permissions

    @MainActor
    private var isPermissionDraftSession: Bool {
        isDraftConversation || cascadeId.isEmpty || cascadeId.hasPrefix("local_draft_") || cascadeId.hasPrefix("draft_")
    }

    @MainActor
    public var effectiveConversationPermissionMode: String {
        if isPermissionDraftSession, let draftMode = localDraftPermissionMode, !draftMode.isEmpty {
            return PermissionStateResponse.canonicalMode(from: draftMode)
        }
        return permissionState.effectiveMode
    }

    @MainActor
    public var isConversationPermissionOverridden: Bool {
        if isPermissionDraftSession, let draftMode = localDraftPermissionMode, !draftMode.isEmpty {
            return true
        }
        return permissionState.hasConversationOverride
    }

    @MainActor
    public var conversationPermissionLabel: String {
        PermissionStateResponse.localizedLabel(forMode: effectiveConversationPermissionMode)
    }

    @MainActor
    public var conversationPermissionCompactLabel: String {
        PermissionStateResponse.compactChipLabel(forMode: effectiveConversationPermissionMode)
    }

    @MainActor
    public func refreshPermissionSettings() async {
        guard let url = settings.gatewayURL else { return }
        permissionRequestGen += 1
        let gen = permissionRequestGen
        let queryCid = isPermissionDraftSession ? nil : cascadeId
        if let state = try? await apiClient.fetchPermissionSettings(cascadeId: queryCid, baseURL: url) {
            guard gen == permissionRequestGen else { return }
            lastConfirmedPermissionState = state
            permissionState = state
            settings.cachedPermissionPreset = state.effectiveGlobalMode
        }
    }

    /// 切换当前单个对话的 Agent 审核模式（"inherit" 跟随全局，或 "strict" | "default" | "auto" | "turbo" 仅对当前会话生效）。
    @MainActor
    public func updateConversationPermissionMode(_ mode: String, triggerHaptic: Bool = true, bypassShareRiskConfirm: Bool = false) async {
        let norm = mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if triggerHaptic {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }

        // In active share mode, elevating to Auto or Turbo (including via "inherit" when global is Auto/Turbo)
        // MUST pass a dedicated risk confirmation modal warning about trusting the link recipient and monitoring.
        if !bypassShareRiskConfirm,
           let share = activeGuestShare,
           share.isActive && !share.isEffectivelyExpired(at: Date()) {
            let globalM = (lastConfirmedPermissionState ?? permissionState).effectiveGlobalMode
            let isInherit = norm == "inherit" || norm == "global" || norm.isEmpty
            let effectiveTarget = isInherit ? globalM : PermissionStateResponse.canonicalMode(from: norm)
            if effectiveTarget == "auto" || effectiveTarget == "turbo" {
                guestShareRiskPrompt = GuestShareElevatedRiskPrompt(
                    targetMode: effectiveTarget,
                    rawRequestMode: norm,
                    isReenablingCollaborate: false,
                    shareId: share.shareId
                )
                return
            }
        }

        if isPermissionDraftSession {
            if norm == "inherit" || norm == "global" || norm.isEmpty {
                localDraftPermissionMode = nil
            } else {
                localDraftPermissionMode = PermissionStateResponse.canonicalMode(from: norm)
            }
            return
        }

        guard let url = settings.gatewayURL else { return }
        let rollbackState = lastConfirmedPermissionState ?? permissionState
        let previousDraftMode = localDraftPermissionMode
        let globalM = rollbackState.effectiveGlobalMode
        let globalL = PermissionStateResponse.localizedLabel(forMode: globalM)
        let isInherit = norm == "inherit" || norm == "global" || norm.isEmpty
        let targetMode = isInherit ? globalM : PermissionStateResponse.canonicalMode(from: norm)
        let targetLabel = PermissionStateResponse.localizedLabel(forMode: targetMode)
        let optimisticState = PermissionStateResponse(
            ok: true,
            preset: targetMode == "strict" ? "strict" : (targetMode == "default" ? "sandbox" : "auto"),
            mode: targetMode,
            label: targetLabel,
            isUnlocked: targetMode != "strict",
            globalMode: globalM,
            globalLabel: globalL,
            cascadeId: cascadeId,
            cascadeMode: isInherit ? nil : targetMode,
            isCascadeOverride: !isInherit,
            consolidatedPresets: rollbackState.consolidatedPresets
        )

        permissionRequestGen += 1
        let gen = permissionRequestGen
        localDraftPermissionMode = nil
        permissionState = optimisticState

        do {
            let state = try await apiClient.updateCascadePermissionPreset(
                cascadeId: cascadeId,
                mode: norm,
                baseURL: url
            )
            guard gen == permissionRequestGen else { return }
            lastConfirmedPermissionState = state
            localDraftPermissionMode = nil
            permissionState = state
            settings.cachedPermissionPreset = state.effectiveGlobalMode
            if let share = activeGuestShare {
                activeGuestShare = share.withUpdatedPermissionMode(state.effectiveMode)
            }
        } catch {
            guard gen == permissionRequestGen else { return }
            permissionState = rollbackState
            localDraftPermissionMode = previousDraftMode
            errorMessage = String(localized: "单对话审核模式切换失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func updatePermissionPreset(_ preset: String) async {
        guard let url = settings.gatewayURL else { return }
        do {
            let state = try await apiClient.updatePermissionPreset(preset: preset, baseURL: url)
            if permissionState.hasConversationOverride {
                // Keep this conversation's explicit override while updating globalMode metadata
                permissionState = PermissionStateResponse(
                    ok: state.ok,
                    preset: permissionState.preset,
                    mode: permissionState.effectiveMode,
                    label: permissionState.localizedLabel,
                    isUnlocked: permissionState.isUnlocked,
                    globalMode: state.effectiveMode,
                    globalLabel: state.localizedLabel,
                    cascadeId: cascadeId,
                    cascadeMode: permissionState.cascadeMode ?? permissionState.effectiveMode,
                    isCascadeOverride: true,
                    consolidatedPresets: state.consolidatedPresets ?? permissionState.consolidatedPresets
                )
            } else {
                permissionState = state
            }
            lastConfirmedPermissionState = permissionState
            settings.cachedPermissionPreset = state.effectiveMode
            NotificationCenter.default.post(name: .permissionPresetDidChange, object: state)
        } catch {
            errorMessage = String(localized: "权限模式切换失败: \(error.localizedDescription)")
        }
    }

    // MARK: - Phase 3: @ Context Mentions

    @MainActor
    public var effectiveWorkspaceUri: String? {
        if let workspaceUri, !workspaceUri.isEmpty { return workspaceUri }
        if let uri = draftProject?.uri, !uri.isEmpty { return uri }
        if let uri = draftSession?.project.uri, !uri.isEmpty { return uri }
        return nil
    }

    @MainActor
    public func openMentionPicker(query: String = "", manual: Bool = false) {
        isMentionPickerManual = manual
        isMentionPickerDismissedForCurrentAt = false
        mentionHighlightedIndex = nil
        showMentionPicker = true
        mentionQuery = query
        scheduleMentionSearch(query: query)
    }

    @MainActor
    public func closeMentionPicker(userDismissed: Bool = false) {
        showMentionPicker = false
        isMentionPickerManual = false
        mentionHighlightedIndex = nil
        if userDismissed {
            isMentionPickerDismissedForCurrentAt = true
        }
        mentionSearchTask?.cancel()
        mentionSearchTask = nil
    }

    @MainActor
    public func scheduleMentionSearch(query: String) {
        mentionQuery = query
        mentionSearchTask?.cancel()
        mentionSearchTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 150_000_000)
            guard let self, !Task.isCancelled else { return }
            await self.fetchMentionCandidates(query: query)
        }
    }

    @MainActor
    public func fetchMentionCandidates(query: String) async {
        guard let url = settings.gatewayURL else { return }
        isLoadingMentions = true
        defer { isLoadingMentions = false }
        do {
            let items = try await apiClient.fetchContextMentions(
                query: query,
                cascadeId: cascadeId,
                workspaceUri: effectiveWorkspaceUri,
                baseURL: url
            )
            mentionCandidates = items
            mentionHighlightedIndex = PickerKeyboardNavigator.clampAfterListChange(
                current: mentionHighlightedIndex,
                itemCount: items.count
            )
        } catch {
            mentionCandidates = []
            mentionHighlightedIndex = nil
        }
    }

    @MainActor
    public func selectMentionItem(_ item: ContextMentionItem) {
        markDraftMutated()
        mentionHighlightedIndex = nil
        if !selectedContextItems.contains(where: { $0.id == item.id && $0.label == item.label }) {
            selectedContextItems.append(item)
        }
        let cursor = inputSelectionUTF16.length == 0 ? inputSelectionUTF16.location : nil
        let stripped = SlashCommandFilter.stripActiveAtMention(from: inputText, cursorUTF16Offset: cursor)
        if stripped.text != inputText {
            inputText = stripped.text
            inputSelectionUTF16 = NSRange(location: stripped.newCursorUTF16Offset, length: 0)
            pendingCursorUTF16Offset = stripped.newCursorUTF16Offset
        }
        let key = draftKey
        if !key.isEmpty && !selectedContextItems.isEmpty {
            RoamingDraftSyncManager.shared.noteLocalComposerTokensChanged(localKey: key)
        }
        isMentionPickerDismissedForCurrentAt = false
        closeMentionPicker(userDismissed: false)
    }

    @MainActor
    public func removeContextItem(id: String) {
        selectedContextItems.removeAll(where: { $0.id == id })
    }

    @MainActor
    public func addQuote(_ rawText: String) {
        let normalized = rawText
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !normalized.isEmpty else { return }
        markDraftMutated()
        if !selectedContextItems.contains(where: { $0.isQuote && $0.quoteText == normalized }) {
            selectedContextItems.append(ContextMentionItem.quote(normalized))
        }
        let key = draftKey
        if !key.isEmpty && !selectedContextItems.isEmpty {
            RoamingDraftSyncManager.shared.noteLocalComposerTokensChanged(localKey: key)
        }
    }

    // MARK: - Phase 3: Fork Conversation & Background Tasks

    @MainActor
    public func forkConversation(at stepIndex: Int, createWorktree: Bool = false) async {
        guard let url = settings.gatewayURL, !cascadeId.isEmpty, !isForkingConversation else { return }
        isForkingConversation = true
        defer { isForkingConversation = false }
        do {
            let resp = try await apiClient.forkConversation(
                cascadeId: cascadeId,
                stepIndex: stepIndex,
                createWorktree: createWorktree,
                baseURL: url
            )
            if let newId = resp.cascadeId, !newId.isEmpty {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                NotificationCenter.default.post(name: .openConversationById, object: newId)
            } else {
                errorMessage = resp.error ?? String(localized: "分叉会话失败")
            }
        } catch {
            errorMessage = String(localized: "分叉会话失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func sendTaskToBackground(stepIndices: [Int]) async {
        guard let url = settings.gatewayURL, !cascadeId.isEmpty else { return }
        do {
            _ = try await apiClient.sendStepsToBackground(cascadeId: cascadeId, stepIndices: stepIndices, baseURL: url)
            await loadMessages(isBackgroundPoll: true)
        } catch {
            errorMessage = String(localized: "转入后台失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func refreshTerminals() async {
        guard let url = settings.gatewayURL else { return }
        if let list = try? await apiClient.listTerminals(baseURL: url) {
            activeTerminals = list
        }
    }

    @MainActor
    public func refreshProjectTrust() async {
        guard let url = settings.gatewayURL, !isDraftConversation, !cascadeId.isEmpty else { return }
        if let res = try? await apiClient.fetchProjectTrustStatus(cascadeId: cascadeId, baseURL: url) {
            trustStatus = res
        }
    }

    @MainActor
    public func trustCurrentProject() async {
        guard let url = settings.gatewayURL, !isUpdatingTrust else { return }
        isUpdatingTrust = true
        defer { isUpdatingTrust = false }
        do {
            trustStatus = try await apiClient.setWorkspaceTrust(
                cascadeId: cascadeId.isEmpty ? nil : cascadeId,
                projectId: trustStatus?.projectId,
                trusted: true,
                baseURL: url
            )
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        } catch {
            errorMessage = String(localized: "工作区信任授权失败: \(error.localizedDescription)")
        }
    }

    @MainActor
    public func refreshBtwList() async {
        guard let url = settings.gatewayURL, !isDraftConversation, !cascadeId.isEmpty else { return }
        if let list = try? await apiClient.listBtwSideQuestions(cascadeId: cascadeId, baseURL: url) {
            btwEntries = list
        }
    }

    /// 发起旁路提问分支（可选 stepIndex 精准继承至该条消息及之前上下文、可选 model 仅作用于本条旁路不改主会话模型），支持附带图片、文件与 @ 上下文，创建后立即进入完整分支会话。
    @MainActor
    public func startBtwAndOpen(
        question: String,
        stepIndex: Int? = nil,
        quote: String? = nil,
        model: String? = nil,
        images: [Data] = [],
        files: [DraftFile] = [],
        contextItems: [ContextMentionItem] = []
    ) async -> Bool {
        let trimmedQ = question.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedQuote = quote?.trimmingCharacters(in: .whitespacesAndNewlines)
        let attachmentIds = files.compactMap(\.attachmentId)
        let hasExtras = !images.isEmpty || !attachmentIds.isEmpty || !contextItems.isEmpty
        guard !trimmedQ.isEmpty || !(trimmedQuote ?? "").isEmpty || hasExtras else { return false }
        guard let url = settings.gatewayURL, !isDraftConversation, !cascadeId.isEmpty else {
            errorMessage = String(localized: "请先在主会话发送至少一条消息后再发起旁路提问")
            return false
        }
        guard !isStartingBtw else { return false }
        isStartingBtw = true
        defer { isStartingBtw = false }

        do {
            let resolvedSend = await RoamingDraftSyncManager.shared.resolveSendAttachments(
                localKey: self.draftKey,
                text: trimmedQ,
                images: images,
                files: files,
                baseURL: url,
                forBtw: true
            )
            let rpcImages = resolvedSend.inlineImages
            let mediaAttachmentIds = resolvedSend.mediaAttachmentIds
            let resolvedAttachmentIds = resolvedSend.attachmentIds.isEmpty ? attachmentIds : resolvedSend.attachmentIds
            let explicitModel = model?.trimmingCharacters(in: .whitespacesAndNewlines)
            let requestedModel = (explicitModel?.isEmpty == false)
                ? explicitModel!
                : (activeModel.isEmpty ? activeModelEnum : activeModel)
            let res: BtwStartResponse
            do {
                res = try await apiClient.startBtwSideQuestion(
                    parentCascadeId: cascadeId,
                    question: trimmedQ,
                    quote: (trimmedQuote?.isEmpty == false) ? trimmedQuote : nil,
                    stepIndex: stepIndex,
                    model: requestedModel,
                    images: rpcImages.isEmpty ? nil : rpcImages,
                    attachmentIds: resolvedAttachmentIds.isEmpty ? nil : resolvedAttachmentIds,
                    mediaAttachmentIds: mediaAttachmentIds.isEmpty ? nil : mediaAttachmentIds,
                    contextItems: contextItems.isEmpty ? nil : contextItems,
                    baseURL: url
                )
            } catch {
                guard !mediaAttachmentIds.isEmpty,
                      !images.isEmpty,
                      APIClient.isMissingInboxAttachmentError(error) else {
                    throw error
                }
                let staleIds = ImageAttachmentRecoveryPolicy
                    .extractMissingAttachmentIDs(from: error.localizedDescription)
                    .union(mediaAttachmentIds)
                let localHashes = Set(images.map(RoamingDraftSyncManager.sha256Hex))
                RoamingDraftSyncManager.shared.evictStaleAttachmentIds(
                    staleIds,
                    localHashes: localHashes,
                    scopeKey: RoamingDraftSyncManager.scopeKey(forLocalKey: self.draftKey)
                )
                res = try await apiClient.startBtwSideQuestion(
                    parentCascadeId: cascadeId,
                    question: trimmedQ,
                    quote: (trimmedQuote?.isEmpty == false) ? trimmedQuote : nil,
                    stepIndex: stepIndex,
                    model: requestedModel,
                    images: images,
                    attachmentIds: resolvedAttachmentIds.isEmpty ? nil : resolvedAttachmentIds,
                    mediaAttachmentIds: nil,
                    contextItems: contextItems.isEmpty ? nil : contextItems,
                    baseURL: url
                )
            }
            let fallbackBaseTitle: String = {
                if !trimmedQ.isEmpty { return trimmedQ }
                if let q = trimmedQuote, !q.isEmpty { return q }
                if let firstCtx = contextItems.first, !firstCtx.label.isEmpty { return "@\(firstCtx.label)" }
                return String(localized: "旁路提问")
            }()
            let resolvedTitle = (res.title?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
                ? res.title!
                : ConversationItem.sanitizeTitle(fallbackBaseTitle)
            let effectiveForkStep = res.forkStepIndex ?? stepIndex ?? max(0, stepCount - 1)
            let newItem = ConversationItem(
                id: res.cascadeId,
                title: resolvedTitle,
                status: .running,
                stepCount: 1,
                workspaceName: workspaceName,
                lastModified: Date(),
                isSubagent: false,
                isUnread: false,
                isSideQuestion: true,
                branchParentId: cascadeId,
                branchParentTitle: currentTitle,
                forkStepIndex: effectiveForkStep
            )
            cacheManager.upsertConversation(newItem)
            NotificationCenter.default.post(name: .conversationUpserted, object: newItem)

            let anchorId: String? = {
                if let si = res.forkStepIndex ?? stepIndex {
                    if let match = messages.last(where: { msg in
                        guard let msgStep = msg.effectiveStepIndex else { return false }
                        return msgStep <= si && (msg.isAgent || msg.isUser)
                    }) ?? messages.last(where: { msg in
                        guard let msgStep = msg.effectiveStepIndex else { return false }
                        return msgStep <= si
                    }) {
                        return match.id
                    }
                }
                return messages.last(where: { $0.isAgent || $0.isUser })?.id ?? messages.last?.id
            }()
            let optimisticCard = SideQuestionCardItem(
                cascadeId: res.cascadeId,
                parentCascadeId: cascadeId,
                title: resolvedTitle,
                question: trimmedQ,
                answerPreview: nil,
                status: "CASCADE_RUN_STATUS_RUNNING",
                forkStepIndex: effectiveForkStep,
                anchorMessageId: anchorId,
                turnCount: 1,
                createdAt: res.createdAt
            )
            if !sideQuestions.contains(where: { $0.cascadeId == res.cascadeId }) {
                sideQuestions.append(optimisticCard)
            }
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            NotificationCenter.default.post(name: .openConversationById, object: res.cascadeId)
            return true
        } catch {
            errorMessage = String(localized: "发起旁路提问失败: \(error.localizedDescription)")
            return false
        }
    }

    /// 合并已有父会话草稿与旁路回复结论（保留完整内容，不做字数截断）。
    public nonisolated static func mergeConclusionIntoParentDraft(existing: String, conclusion: String) -> String? {
        let trimmed = conclusion.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let existingTrimmed = existing.trimmingCharacters(in: .whitespacesAndNewlines)
        return existingTrimmed.isEmpty ? trimmed : (existingTrimmed + "\n\n" + trimmed)
    }

    /// 在旁路分支内一键将回复结论插入父会话草稿，并切回父会话聚焦输入栏。
    @MainActor
    public func insertConclusionIntoParent(text: String) {
        guard let parentId = branchOrigin?.parentCascadeId.trimmingCharacters(in: .whitespacesAndNewlines),
              !parentId.isEmpty else { return }
        let existing = cacheManager.getDraft(for: parentId)
        guard let merged = Self.mergeConclusionIntoParentDraft(existing: existing, conclusion: text) else { return }
        cacheManager.saveDraft(key: parentId, text: merged)
        cacheManager.recordDraftDate(key: parentId)
        RoamingDraftSyncManager.shared.noteLocalTextChanged(localKey: parentId, text: merged)
        NotificationCenter.default.post(name: .conversationDraftChanged, object: nil)
        NotificationCenter.default.post(
            name: .btwInsertedIntoParentDraft,
            object: nil,
            userInfo: ["cascadeId": parentId, "text": merged]
        )
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        NotificationCenter.default.post(name: .openConversationById, object: parentId)
    }

    /// 将当前 `/btw` 旁路会话升级为独立会话并清理原旁路记录（对齐 Antigravity 2.39+ 桌面端 Promote 流程）。
    @MainActor
    public func promoteSideQuestionToStandalone(createWorktree: Bool = false) async {
        guard let url = settings.gatewayURL,
              !cascadeId.isEmpty,
              !isPromotingSideQuestion,
              !isRunning,
              !isAwaitingResponse else { return }
        let oldSideId = cascadeId
        let parentId = branchOrigin?.parentCascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        isPromotingSideQuestion = true
        defer { isPromotingSideQuestion = false }
        do {
            let resp = try await apiClient.promoteBtwSideQuestion(
                cascadeId: oldSideId,
                parentCascadeId: (parentId?.isEmpty == false) ? parentId : nil,
                createWorktree: createWorktree,
                baseURL: url
            )
            guard resp.ok != false,
                  let newId = resp.cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !newId.isEmpty else {
                errorMessage = resp.error ?? String(localized: "转为独立对话失败")
                return
            }

            let resolvedTitle: String = {
                if let t = resp.title?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty {
                    return t
                }
                let cur = currentTitle.trimmingCharacters(in: .whitespacesAndNewlines)
                return cur.isEmpty ? String(localized: "会话详情") : cur
            }()
            let resolvedParentId = resp.parentCascadeId?.trimmingCharacters(in: .whitespacesAndNewlines)
            let resolvedParentTitle = resp.parentTitle?.trimmingCharacters(in: .whitespacesAndNewlines)
            let promotedItem = ConversationItem(
                id: newId,
                title: resolvedTitle,
                status: .idle,
                stepCount: max(1, messages.count),
                workspaceName: workspaceName,
                lastModified: Date(),
                isSubagent: false,
                isUnread: false,
                isSideQuestion: false,
                branchParentId: (resolvedParentId?.isEmpty == false) ? resolvedParentId : nil,
                branchParentTitle: (resolvedParentTitle?.isEmpty == false) ? resolvedParentTitle : nil,
                forkStepIndex: -1
            )
            cacheManager.upsertConversation(promotedItem)
            NotificationCenter.default.post(name: .conversationUpserted, object: promotedItem)

            cacheManager.deleteConversation(cascadeId: oldSideId)
            ChatSessionStore.shared.pruneSideQuestion(cascadeId: oldSideId)
            NotificationCenter.default.post(name: .conversationDeleted, object: oldSideId)

            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            NotificationCenter.default.post(name: .openConversationById, object: newId)
        } catch {
            errorMessage = String(localized: "转为独立对话失败: \(error.localizedDescription)")
        }
    }
}
