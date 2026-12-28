import Foundation
import Observation
import UIKit
import SwiftUI

public enum SendDeliveryOverride: Sendable, Equatable {
    case automatic
    case queue
    case immediate
}

extension ChatViewModel {
    // MARK: - Queued Messages Synchronization
    
    public static func isUserQueuedMessage(_ text: String) -> Bool {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return false }
        if trimmed.hasPrefix("Task id \"") || trimmed.hasPrefix("Task \"") ||
           trimmed.contains("was canceled with result:") || trimmed.contains("completed with result:") ||
           trimmed.contains("Tool execution was canceled") {
            return false
        }
        return true
    }
    
    public static func isUserQueuedItem(_ item: QueuedMessageItem) -> Bool {
        let trimmed = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty && !item.hasAttachments { return false }
        if trimmed.hasPrefix("Task id \"") || trimmed.hasPrefix("Task \"") ||
           trimmed.contains("was canceled with result:") || trimmed.contains("completed with result:") ||
           trimmed.contains("Tool execution was canceled") {
            return false
        }
        return true
    }
    
    public static func normalizeForComparison(_ text: String) -> String {
        let stripped = text.unicodeScalars.filter { scalar in
            !CharacterSet.whitespacesAndNewlines.contains(scalar) &&
            !CharacterSet.controlCharacters.contains(scalar) &&
            scalar.value != 0x200B && // zero-width space
            scalar.value != 0xFEFF && // zero-width no-break space
            scalar.value != 0x3000    // ideographic space
        }
        return String(String.UnicodeScalarView(stripped)).lowercased()
    }
    
    public static func isQueuedItemInMessages(
        text: String,
        media: [String]?,
        imageUrls: [String]?,
        enqueuedAfterMessageId: String? = nil,
        clientMessageId: String? = nil,
        userMessages: [ChatMessage]
    ) -> Bool {
        let cleanClientId = clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !cleanClientId.isEmpty {
            if userMessages.contains(where: { $0.clientMessageId == cleanClientId }) {
                return true
            }
        }
        let parsedQm = AttachmentRules.parseBlock(text)
        let bodyOnly = parsedQm.body.trimmingCharacters(in: .whitespacesAndNewlines)
        let normText = normalizeForComparison(bodyOnly.isEmpty ? text : bodyOnly)
        let hasAttachments = (media != nil && !media!.isEmpty) || (imageUrls != nil && !imageUrls!.isEmpty) || !parsedQm.files.isEmpty
        
        for uMsg in userMessages.reversed() {
            if let afterId = enqueuedAfterMessageId, uMsg.id == afterId {
                break
            }
            
            let trimmedUContent = uMsg.content.trimmingCharacters(in: .whitespacesAndNewlines)
            let isMergedUserTurn = trimmedUContent.hasPrefix("[1] ") && trimmedUContent.contains("\n\n[2] ")
            let uClientId = uMsg.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !cleanClientId.isEmpty && !uClientId.isEmpty && cleanClientId != uClientId && !isMergedUserTurn {
                // Provably distinct non-merged messages: do not hide a still-queued item just because a
                // different immediate/previous turn had identical text.
                continue
            }
            
            let normMsg = normalizeForComparison(uMsg.content)
            let msgHasAttachments = !uMsg.imageDataList.isEmpty || !uMsg.imageUrls.isEmpty
            
            if !normText.isEmpty {
                if normText == normMsg {
                    return true
                }
                if isMergedUserTurn && normText.count >= 4 && normMsg.contains(normText) {
                    return true
                }
                if normText.count >= 6 && normMsg.count >= 6 && (normText.contains(normMsg) || normMsg.contains(normText)) {
                    return true
                }
            } else if hasAttachments && msgHasAttachments {
                return true
            }
        }
        return false
    }
    
    public static func isQueuedItemInMessages(_ item: QueuedMessageItem, userMessages: [ChatMessage]) -> Bool {
        return isQueuedItemInMessages(
            text: item.text,
            media: item.media,
            imageUrls: item.imageUrls,
            enqueuedAfterMessageId: nil,
            clientMessageId: item.clientMessageId,
            userMessages: userMessages
        )
    }
    
    /// 在服务端队列里找到与本地条目对应的那一条：优先按客户端 id（精确），没有 id（旧网关、非本机发出）再按文字。
    public static func findServerQueueItem(in serverQueue: [QueuedMessageItem], for item: QueuedMessageItem, trimmedText: String) -> QueuedMessageItem? {
        if serverQueue.isEmpty { return nil }
        if let cid = item.clientMessageId, !cid.isEmpty {
            if let hit = serverQueue.first(where: { $0.clientMessageId == cid }) { return hit }
            // 网关已支持 id 标注（队列里有带 id 的条目）却找不到：说明服务端还没收到这一条，
            // 此时按文字回退可能误删另一条同文字消息，宁可返回空让调用方稍后重试
            if serverQueue.contains(where: { !($0.clientMessageId ?? "").isEmpty }) { return nil }
        }
        return serverQueue.first(where: { $0.text.trimmingCharacters(in: .whitespacesAndNewlines) == trimmedText })
    }

    public static func isServerQueueItemId(_ id: String?) -> Bool {
        guard let clean = id?.trimmingCharacters(in: .whitespacesAndNewlines), !clean.isEmpty else { return false }
        return !clean.hasPrefix("queue-")
    }

    static func isQueuedItemTombstoned(
        id: String,
        clientMessageId: String?,
        text: String,
        tombstones: [QueuedMessageTombstone]
    ) -> Bool {
        guard !tombstones.isEmpty else { return false }
        let cleanId = id.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanCid = clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let normItem = normalizeForComparison(text)
        let itemHasServerId = isServerQueueItemId(cleanId)

        for tb in tombstones {
            let tbId = tb.id?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !tbId.isEmpty && tbId == cleanId {
                return true
            }
            let tbCid = tb.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !tbCid.isEmpty && !cleanCid.isEmpty {
                if tbCid == cleanCid {
                    return true
                }
                // Provably distinct client submissions: never hide by text equality.
                continue
            }
            if itemHasServerId && isServerQueueItemId(tbId) && tbId != cleanId {
                // Provably distinct server queue entries: never hide by text equality.
                continue
            }
            let normTb = normalizeForComparison(tb.text)
            if !normItem.isEmpty && !normTb.isEmpty && normItem == normTb {
                return true
            }
        }
        return false
    }

    static func disarmMatchingTextTombstones(
        _ tombstones: inout [QueuedMessageTombstone],
        forText text: String
    ) {
        let norm = normalizeForComparison(text)
        guard !norm.isEmpty else { return }
        tombstones = tombstones.compactMap { tb in
            guard normalizeForComparison(tb.text) == norm else { return tb }
            let hasExactIdentity = isServerQueueItemId(tb.id)
                || !(tb.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
            guard hasExactIdentity else { return nil }
            return QueuedMessageTombstone(
                id: tb.id,
                clientMessageId: tb.clientMessageId,
                text: "",
                deletedAt: tb.deletedAt
            )
        }
    }

    public static func mergeEditedQueuedText(existing: String, restored: String) -> String {
        let existingTrimmed = existing.trimmingCharacters(in: .whitespacesAndNewlines)
        let restoredTrimmed = restored.trimmingCharacters(in: .whitespacesAndNewlines)
        if existingTrimmed.isEmpty { return restored }
        if restoredTrimmed.isEmpty { return existing }
        if existingTrimmed == restoredTrimmed { return existing }
        return "\(existing)\n\(restored)"
    }

    func syncQueuedMessages(serverQueue: [QueuedMessageItem]?) {
        let now = Date()
        // 1. Expire stale optimistic items older than 15 seconds
        pendingOptimisticQueueItems.removeAll(where: { now.timeIntervalSince($0.createdAt) > 15.0 })
        
        // 2. Expire stale tombstones older than 10 seconds
        deletedQueueItemTombstones.removeAll(where: { now.timeIntervalSince($0.deletedAt) > 10.0 })
        let activeTombstones = deletedQueueItemTombstones
        
        // 3. Identify user messages in the active conversation
        let userMessages = self.messages.filter { $0.isUser }
        
        // Snapshot optimistic media by clientMessageId before clearing confirmed optimistic items so
        // server-confirmed queue rows don't lose local image thumbnails/payloads when upstream omits inline media.
        var optimisticMediaByClientId: [String: [String]] = [:]
        for opt in pendingOptimisticQueueItems {
            if let cid = opt.clientMessageId, !cid.isEmpty, let m = opt.media, !m.isEmpty {
                optimisticMediaByClientId[cid] = m
            }
        }
        for existing in self.queuedMessages {
            if let cid = existing.clientMessageId, !cid.isEmpty, let m = existing.media, !m.isEmpty, optimisticMediaByClientId[cid] == nil {
                optimisticMediaByClientId[cid] = m
            }
        }

        // 4. Clear optimistic items if server has incorporated them OR if entered chat OR if tombstoned
        pendingOptimisticQueueItems.removeAll { opt in
            let trimmed = opt.text.trimmingCharacters(in: .whitespacesAndNewlines)
            let normOpt = Self.normalizeForComparison(opt.text)
            let inServer = serverQueue?.contains(where: {
                // 网关把客户端 id 写进了消息 tags，服务端队列里能精确认出这一条
                if let cid = opt.clientMessageId, !cid.isEmpty, $0.clientMessageId == cid { return true }
                if let cid = opt.clientMessageId, !cid.isEmpty,
                   let sCid = $0.clientMessageId, !sCid.isEmpty, cid != sCid {
                    return false
                }
                if !normOpt.isEmpty {
                    return Self.normalizeForComparison($0.text) == normOpt
                }
                return $0.id == opt.id
            }) == true
            let inChat = Self.isQueuedItemInMessages(
                text: opt.text,
                media: opt.media,
                imageUrls: opt.imageUrls,
                enqueuedAfterMessageId: opt.enqueuedAfterMessageId,
                clientMessageId: opt.clientMessageId,
                userMessages: userMessages
            )
            let isTombstoned = Self.isQueuedItemTombstoned(
                id: opt.id,
                clientMessageId: opt.clientMessageId,
                text: opt.text,
                tombstones: activeTombstones
            )
            if inServer, let cid = opt.clientMessageId, !cid.isEmpty, self.confirmingQueueClientIds.contains(cid) {
                self.markQueueItemDelivered(clientMessageId: cid)
            }
            if inChat {
                self.deletedQueueItemTombstones.append(
                    QueuedMessageTombstone(
                        id: opt.id,
                        clientMessageId: opt.clientMessageId,
                        text: trimmed,
                        deletedAt: Date()
                    )
                )
            }
            return inServer || inChat || isTombstoned
        }
        
        // 5. Compute base queue from server if provided, otherwise filter existing queue
        var baseQueue: [QueuedMessageItem]
        if let sq = serverQueue {
            let resolveBase = settings.serverURL
            baseQueue = sq.compactMap { rawItem -> QueuedMessageItem? in
                let cleanedURLs: [String]? = {
                    guard let urls = rawItem.imageUrls, !urls.isEmpty else { return nil }
                    let filtered = urls
                        .filter { FileIconResolver.isImage(for: $0) }
                        .map { rawUrl -> String in
                            if let base = resolveBase {
                                return self.apiClient.resolveMediaURL(rawUrl, baseURL: base, cascadeId: self.cascadeId)
                            }
                            return rawUrl
                        }
                    return filtered.isEmpty ? nil : filtered
                }()
                let preservedMedia: [String]? = {
                    if let m = rawItem.media, !m.isEmpty { return m }
                    if let cid = rawItem.clientMessageId, !cid.isEmpty {
                        return optimisticMediaByClientId[cid]
                    }
                    return nil
                }()
                let sItem = QueuedMessageItem(
                    id: rawItem.id,
                    text: rawItem.text,
                    createdAt: rawItem.createdAt,
                    media: preservedMedia,
                    imageUrls: cleanedURLs,
                    clientMessageId: rawItem.clientMessageId
                )
                let trimmed = sItem.text.trimmingCharacters(in: .whitespacesAndNewlines)
                let inChat = Self.isQueuedItemInMessages(
                    text: sItem.text,
                    media: sItem.media,
                    imageUrls: sItem.imageUrls,
                    enqueuedAfterMessageId: nil,
                    clientMessageId: sItem.clientMessageId,
                    userMessages: userMessages
                )
                let isTombstoned = Self.isQueuedItemTombstoned(
                    id: sItem.id,
                    clientMessageId: sItem.clientMessageId,
                    text: sItem.text,
                    tombstones: activeTombstones
                )
                if inChat {
                    self.deletedQueueItemTombstones.append(
                        QueuedMessageTombstone(
                            id: sItem.id,
                            clientMessageId: sItem.clientMessageId,
                            text: Self.isServerQueueItemId(sItem.id) ? "" : trimmed,
                            deletedAt: Date()
                        )
                    )
                }
                return (Self.isUserQueuedItem(sItem) && !inChat && !isTombstoned) ? sItem : nil
            }
        } else {
            baseQueue = self.queuedMessages.filter { qm in
                let trimmed = qm.text.trimmingCharacters(in: .whitespacesAndNewlines)
                let inChat = Self.isQueuedItemInMessages(
                    text: qm.text,
                    media: qm.media,
                    imageUrls: qm.imageUrls,
                    enqueuedAfterMessageId: nil,
                    clientMessageId: qm.clientMessageId,
                    userMessages: userMessages
                )
                let isTombstoned = Self.isQueuedItemTombstoned(
                    id: qm.id,
                    clientMessageId: qm.clientMessageId,
                    text: qm.text,
                    tombstones: activeTombstones
                )
                if inChat {
                    self.deletedQueueItemTombstones.append(
                        QueuedMessageTombstone(
                            id: qm.id,
                            clientMessageId: qm.clientMessageId,
                            text: Self.isServerQueueItemId(qm.id) ? "" : trimmed,
                            deletedAt: Date()
                        )
                    )
                }
                return Self.isUserQueuedItem(qm) && !qm.id.hasPrefix("queue-") && !inChat && !isTombstoned
            }
        }
        
        // 6. Append unconfirmed optimistic items (not yet in server queue, not entered chat, not tombstoned)
        let remainingOptItems = pendingOptimisticQueueItems.compactMap { opt -> QueuedMessageItem? in
            let normOpt = Self.normalizeForComparison(opt.text)
            if Self.isQueuedItemTombstoned(
                id: opt.id,
                clientMessageId: opt.clientMessageId,
                text: opt.text,
                tombstones: activeTombstones
            ) {
                return nil
            }
            if baseQueue.contains(where: {
                if let cid = opt.clientMessageId, !cid.isEmpty, $0.clientMessageId == cid { return true }
                if let cid = opt.clientMessageId, !cid.isEmpty,
                   let bCid = $0.clientMessageId, !bCid.isEmpty, cid != bCid {
                    return false
                }
                if !normOpt.isEmpty {
                    return Self.normalizeForComparison($0.text) == normOpt
                }
                return $0.id == opt.id
            }) {
                return nil
            }
            let inChat = Self.isQueuedItemInMessages(
                text: opt.text,
                media: opt.media,
                imageUrls: opt.imageUrls,
                enqueuedAfterMessageId: opt.enqueuedAfterMessageId,
                clientMessageId: opt.clientMessageId,
                userMessages: userMessages
            )
            if inChat {
                return nil
            }
            return QueuedMessageItem(
                id: opt.id,
                text: opt.text,
                media: opt.media,
                imageUrls: opt.imageUrls,
                clientMessageId: opt.clientMessageId
            )
        }
        
        let newQueue = baseQueue + remainingOptItems
        if newQueue != self.queuedMessages {
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.queuedMessages = newQueue
            }
        }
    }

    
    func updateCascadeConfigRawModel(_ modelEnum: String, modelName: String) {
        guard let raw = cascadeConfigRaw, let data = raw.data(using: .utf8) else { return }
        guard var json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return }
        var plannerConfig = json["plannerConfig"] as? [String: Any] ?? [:]

        let isOrchestrator = ModelDefaultsLogic.providerKind(forID: modelName) == .orchestrator
        var effectiveEnum = modelEnum
        if isOrchestrator {
            // Do not overwrite planModel/requestedModel with a bare Orchestrator anchor enum
            // (e.g. MODEL_PLACEHOLDER_M537); resolve the real planner enum when known or let
            // the gateway populate planModel + planExecuteConfig from the synthetic model ID.
            let bareAnchors: Set<String> = ["MODEL_PLACEHOLDER_M537", "MODEL_PLACEHOLDER_M667", "MODEL_PLACEHOLDER_M681"]
            if let plannerID = ModelDefaultsLogic.resolvedPlannerModelID(forOrchestratorID: modelName),
               let knownPlanner = ModelCatalogStore.shared.modelEnum(forID: plannerID) ?? ModelDefaultsLogic.staticEnumByID[plannerID] {
                effectiveEnum = knownPlanner
                plannerConfig["planModel"] = knownPlanner
                plannerConfig["requestedModel"] = ["model": knownPlanner]
            } else if !modelEnum.isEmpty && !bareAnchors.contains(modelEnum.uppercased()) {
                plannerConfig["planModel"] = modelEnum
                plannerConfig["requestedModel"] = ["model": modelEnum]
            }
            plannerConfig["modelName"] = modelName
        } else {
            plannerConfig["planModel"] = modelEnum
            plannerConfig["requestedModel"] = ["model": modelEnum]
            plannerConfig["modelName"] = modelName
        }
        json["plannerConfig"] = plannerConfig
        
        var checkpointConfig = json["checkpointConfig"] as? [String: Any] ?? [:]
        let isClaude = ModelDefaultsLogic.isClaude(effectiveEnum) || ModelDefaultsLogic.isClaude(modelName)
        
        if isClaude {
            checkpointConfig["maxTokenLimit"] = 160000
            checkpointConfig["tokenThreshold"] = 50000
            checkpointConfig["isSync"] = false
            checkpointConfig["useLastPlannerModel"] = false
        } else {
            if let limit = checkpointConfig["maxTokenLimit"] as? Int, limit <= 160000 {
                checkpointConfig["maxTokenLimit"] = 256000
            }
            if let thresh = checkpointConfig["tokenThreshold"] as? Int, thresh <= 50000 {
                checkpointConfig["tokenThreshold"] = 140000
            }
            checkpointConfig["isSync"] = true
            checkpointConfig["useLastPlannerModel"] = true
        }
        json["checkpointConfig"] = checkpointConfig
        
        if let patchedData = try? JSONSerialization.data(withJSONObject: json),
           let patchedStr = String(data: patchedData, encoding: .utf8) {
            self.cascadeConfigRaw = patchedStr
        }
    }
    
    @MainActor
    public func toggleModel() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        hasUserManuallySelectedModel = true
        // 单击胶囊在「设置 › 常用模型」的两个常用模型之间快速切换（当前非常用模型 1 时回切常用模型 1）
        activeModel = ModelDefaultsLogic.toggleFavoriteTarget(
            current: activeModel,
            favorite1: settings.favoriteModel1,
            favorite2: settings.favoriteModel2
        )
        activeModelName = nil
        updateCascadeConfigRawModel(activeModelEnum, modelName: activeModel)
        // 本地切换即刻生效，不立即发起网络请求，在发送消息时统一提交到桌面网关
    }

    @MainActor
    public func selectModel(_ modelId: String) {
        guard activeModel != modelId else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        hasUserManuallySelectedModel = true
        activeModel = modelId
        activeModelName = nil
        updateCascadeConfigRawModel(activeModelEnum, modelName: activeModel)
        // 本地选择即刻生效，在发送消息时统一提交到桌面网关
    }
    
    /// Clears both in-memory and persisted draft inputs (text, images, files, slash, mentions)
    /// synchronously when submitting the user's draft, preventing sent attachments from being
    /// restored on re-entry or app foregrounding.
    @MainActor
    public func clearCurrentDraftForSubmission() {
        markDraftMutated()
        for task in fileUploadTasks.values {
            task.cancel()
        }
        fileUploadTasks.removeAll()
        let key = draftKey
        if !key.isEmpty {
            DraftFileUploadManager.shared.cancelAll(draftKey: key)
            RoamingDraftSyncManager.shared.noteDraftSubmitting(localKey: key)
        }
        isApplyingRemoteOrRestoringDraft = true
        inputText = ""
        selectedImageData = []
        selectedFiles = []
        selectedSlashCommands = []
        selectedContextItems = []
        suggestedResponses = []
        suggestedResponseSource = ""
        dismissedPredictedSuggestion = nil
        isApplyingRemoteOrRestoringDraft = false
        if !key.isEmpty {
            cacheManager.clearDraft(key: key)
        }
    }

    @MainActor
    private func restoreDraftAfterFailure(
        targetDraftKey: String,
        isCurrentSession: Bool,
        text: String,
        images: [Data],
        files: [DraftFile],
        slashOptions: [SlashCommandOption],
        contextItems: [ContextMentionItem]
    ) {
        if isCurrentSession {
            markDraftMutated()
            if !text.isEmpty {
                let existing = self.inputText.trimmingCharacters(in: .whitespacesAndNewlines)
                self.inputText = existing.isEmpty ? text : "\(self.inputText)\n\(text)"
            }
            if !images.isEmpty {
                var mergedImages = self.selectedImageData
                mergedImages.append(contentsOf: images)
                if mergedImages.count > Self.maxDraftImages {
                    mergedImages = Array(mergedImages.prefix(Self.maxDraftImages))
                }
                self.selectedImageData = mergedImages
            }
            if !files.isEmpty {
                let existingIds = Set(self.selectedFiles.map(\.id))
                let missing = files.filter { !existingIds.contains($0.id) }
                if !missing.isEmpty {
                    self.selectedFiles.append(contentsOf: missing)
                }
                self.persistDraftFiles()
            }
            if !slashOptions.isEmpty {
                for opt in slashOptions where !self.selectedSlashCommands.contains(where: { $0.name == opt.name }) {
                    self.selectedSlashCommands.append(opt)
                }
            }
            if !contextItems.isEmpty {
                for item in contextItems where !self.selectedContextItems.contains(where: { $0.id == item.id && $0.label == item.label }) {
                    self.selectedContextItems.append(item)
                }
            }
            self.saveCurrentDraft(includeImages: true)
            if !self.draftKey.isEmpty {
                if !images.isEmpty {
                    RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: self.draftKey, images: self.selectedImageData)
                }
                if !files.isEmpty {
                    RoamingDraftSyncManager.shared.noteLocalFilesChanged(localKey: self.draftKey)
                } else if !text.isEmpty {
                    RoamingDraftSyncManager.shared.noteLocalTextChanged(localKey: self.draftKey, text: self.inputText)
                }
            }
            if !files.isEmpty {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: self.draftKey)
            }
        } else if !targetDraftKey.isEmpty {
            if !text.isEmpty {
                let saved = self.cacheManager.getDraft(for: targetDraftKey)
                let merged = saved.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? text : "\(saved)\n\(text)"
                self.cacheManager.saveDraft(key: targetDraftKey, text: merged)
            }
            if !images.isEmpty {
                var savedImages = self.cacheManager.getDraftImages(for: targetDraftKey)
                savedImages.append(contentsOf: images)
                if savedImages.count > Self.maxDraftImages {
                    savedImages = Array(savedImages.prefix(Self.maxDraftImages))
                }
                self.cacheManager.saveDraftImages(key: targetDraftKey, images: savedImages)
            }
            if !files.isEmpty {
                let savedFiles = DraftFileStore.shared.load(key: targetDraftKey)
                let existingIds = Set(savedFiles.map(\.id))
                let mergedFiles = savedFiles + files.filter { !existingIds.contains($0.id) }
                DraftFileStore.shared.save(key: targetDraftKey, files: mergedFiles)
                NotificationCenter.default.post(name: .conversationDraftChanged, object: targetDraftKey)
            }
        }
    }

    @discardableResult
    @MainActor
    public func sendCompactCommand() async -> Bool {
        let compactOption = slashCommands.first(where: { $0.name.lowercased() == "compact" })
            ?? SlashCommandOption(
                name: "compact",
                title: "compact",
                description: "",
                icon: "collapse_all",
                kind: "system",
                definitionPath: nil
            )
        return await sendMessage(
            text: "",
            images: [],
            files: [],
            slashCommands: [compactOption.name],
            slashOptions: [compactOption],
            contextItems: [],
            clearsDraft: false
        )
    }

    @discardableResult
    @MainActor
    public func sendMessage(
        text customText: String? = nil,
        images: [Data]? = nil,
        files: [DraftFile]? = nil,
        slashCommands: [String] = [],
        slashOptions: [SlashCommandOption]? = nil,
        contextItems: [ContextMentionItem]? = nil,
        clearsDraft: Bool = false,
        forceImmediate: Bool = false,
        deliveryOverride: SendDeliveryOverride = .automatic
    ) async -> Bool {
        guard !isSending else { return false }
        let isDraftSend = clearsDraft || customText == nil
        let text = (customText ?? inputText).trimmingCharacters(in: .whitespacesAndNewlines)
        let sendImages = images ?? []
        let hasImages = !sendImages.isEmpty
        let sendFiles = files ?? []
        let hasFiles = !sendFiles.isEmpty
        let cleanSlashes = slashCommands
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        let hasSlash = !cleanSlashes.isEmpty
        let resolvedSlashOptions = slashOptions ?? (isDraftSend ? self.selectedSlashCommands : [])
        let currentContextItems = contextItems ?? self.selectedContextItems
        let hasContextItems = !currentContextItems.isEmpty
        guard (!text.isEmpty || hasImages || hasFiles || hasSlash || hasContextItems), let url = settings.serverURL else { return false }
        // Acquire `isSending` BEFORE awaiting attachment resolution so rapid double-taps during
        // in-flight upload wait cannot trigger a duplicate concurrent send!
        isSending = true
        if !cascadeId.isEmpty {
            activityManager.clearDismissedActivityWatermark(for: cascadeId)
        }
        if !isPostSendStopGuarded {
            armPostSendStopGuard(duration: 0.65)
        }
        defer {
            isSending = false
            ChatSessionStore.shared.notifySendFinished(for: self)
        }
        // The gateway appends the attachment block to the text; mirror it locally so optimistic
        // bubbles and queued items match what the server will echo back.
        let bodyText = AttachmentRules.appendBlock(to: text, files: sendFiles)
        // language_server 把斜杠命令的显示文本生成为 "/name1 /name2 内容"，本地气泡与队列条目保持一致
        let displayText = SlashCommandFilter.displayText(commands: cleanSlashes, bodyText: bodyText)
        let originDraftKey = self.draftKey
        let originScopeKey = RoamingDraftSyncManager.scopeKey(forLocalKey: originDraftKey)
        // Snapshot cloud-draft eligibility synchronously BEFORE clearing the local composer so
        // the input bar clears on the exact same MainActor turn while preserving `useCloudDraft`
        // and recording `lastSubmittedSnapshotByScope` exactly once.
        let preSubmitCloudState = isDraftSend
            ? RoamingDraftSyncManager.shared.snapshotPreSubmitCloudState(localKey: originDraftKey)
            : nil
        if isDraftSend {
            clearCurrentDraftForSubmission()
        }
        let resolvedSend = await RoamingDraftSyncManager.shared.resolveSendAttachments(
            localKey: originDraftKey,
            text: text,
            images: sendImages,
            files: sendFiles,
            baseURL: url,
            preSubmitCloudState: preSubmitCloudState
        )
        let rpcImages = resolvedSend.inlineImages
        let hasRPCImages = !rpcImages.isEmpty
        let mediaAttachmentIds = resolvedSend.mediaAttachmentIds
        let hasRPCMediaAttachments = !mediaAttachmentIds.isEmpty
        let attachmentIds = resolvedSend.attachmentIds
        let hasRPCAttachments = !attachmentIds.isEmpty
        let cloudDraftDesc = (isDraftSend && !hasSlash) ? resolvedSend.cloudDraft : nil
        
        hasUserManuallySelectedModel = true
        updateCascadeConfigRawModel(activeModelEnum, modelName: activeModel)
        
        // 发送时将当前选定的模型同步提交到网关（上游 Language Server）；排队分支会在发送成功后再同步，避免与排包竞态
        let cid = self.cascadeId
        let currentModel = self.activeModel
        let capturedConfigRaw = self.cascadeConfigRaw
        let syncUpstreamModelSelection: () -> Void = { [weak self] in
            Task { [weak self] in
                guard let self else { return }
                do {
                    try await self.apiClient.switchModel(to: currentModel, cascadeId: cid.isEmpty ? nil : cid, baseURL: url)
                } catch {
                    print("⚠️ Failed to switch model upstream on send: \(error)")
                }
            }
        }
        
        currentTurnHadRemoteApproval = false
        AppReviewManager.shared.cancelScheduledPrompt()
        
        // Capture whether the conversation was already running or had queued items before sending,
        // so immediate delivery mode explicitly tags NEXT_INVOCATION (1) matching Antigravity Desktop.
        let wasBusyOrQueuedBeforeSend = self.isActivelyRunning || !self.queuedMessages.isEmpty
        let effectiveDeliveryOverride: SendDeliveryOverride = forceImmediate ? .immediate : deliveryOverride
        let shouldEnqueueThisSend: Bool = {
            guard !self.cascadeId.isEmpty else { return false }
            switch effectiveDeliveryOverride {
            case .immediate:
                return false
            case .queue:
                return wasBusyOrQueuedBeforeSend
            case .automatic:
                return self.shouldQueueNewMessage
            }
        }()

        // Queue whenever the agent/background tasks are running OR earlier items are already waiting in queue
        // (or when explicitly forced via long-press/shortcut while busy), preventing unintended jumps.
        if shouldEnqueueThisSend {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            let targetCascadeId = self.cascadeId
            let targetDraftKey = originDraftKey
            let queueDisplayText: String = {
                if !displayText.isEmpty { return displayText }
                if let firstQuote = currentContextItems.first(where: \.isQuote) {
                    return "“\(firstQuote.quoteCompactPreview)”"
                }
                return displayText
            }()
            if !queueDisplayText.isEmpty {
                Self.disarmMatchingTextTombstones(&self.deletedQueueItemTombstones, forText: queueDisplayText)
            }
            let mediaBase64 = sendImages.isEmpty ? nil : sendImages.map { $0.base64EncodedString() }
            // 同一个 uuid 既做本地乐观条目的 id，也随消息发给网关（写进 tags），之后在服务端队列里按它精确对应
            let queueClientMsgId = UUID().uuidString
            let queueItem = QueuedMessageItem(
                id: "queue-\(queueClientMsgId)",
                text: queueDisplayText,
                media: mediaBase64,
                clientMessageId: queueClientMsgId
            )
            let lastUserMsgId = self.messages.last(where: { $0.isUser })?.id
            self.pendingOptimisticQueueItems.append(PendingOptimisticQueueItem(
                id: queueItem.id,
                text: queueDisplayText,
                media: mediaBase64,
                imageUrls: nil,
                createdAt: Date(),
                enqueuedAfterMessageId: lastUserMsgId,
                clientMessageId: queueClientMsgId
            ))
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.queuedMessages.append(queueItem)
            }
            triggerScrollToBottom()
            
            // Persist to local cache immediately
            let persistQueueCache: @MainActor () -> Void = { [weak self] in
                guard let self, self.cascadeId == targetCascadeId else { return }
                let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
                self.cacheManager.saveSession(CachedChatSession(
                    cascadeId: targetCascadeId,
                    status: self.isRunning ? "CASCADE_RUN_STATUS_RUNNING" : "CASCADE_RUN_STATUS_DONE",
                    duration: self.duration,
                    stepCount: self.stepCount,
                    totalTools: self.totalTools,
                    hasMore: self.hasMore,
                    nextOffset: self.nextOffset,
                    messages: toCache,
                    title: self.currentTitle,
                    cascadeConfigRaw: self.cascadeConfigRaw,
                    canProceed: self.canProceed,
                    proceedArtifactUri: self.proceedArtifactUri,
                    pendingInteraction: self.pendingInteraction,
                    queuedMessages: self.queuedMessages,
                    runningTasks: self.runningTasks
                ))
            }
            persistQueueCache()
            
            // Dispatch to server with deliveryStrategy = 2 (WHEN_IDLE).
            // Track by queueClientMsgId so Send Now / Edit / Delete can cancel slow in-flight image uploads
            // (and retries) before they race past promotion and create a duplicate queued copy upstream.
            self.inFlightQueueClientIds.insert(queueClientMsgId)
            let uploadTask = Task { @MainActor [weak self] in
                guard let self else { return }
                defer {
                    self.inFlightQueueUploadTasks.removeValue(forKey: queueClientMsgId)
                    self.inFlightQueueClientIds.remove(queueClientMsgId)
                }
                let isSupersededOrCancelled: () -> Bool = { [weak self] in
                    guard let self else { return true }
                    return Task.isCancelled || self.cancelledQueueClientIds.contains(queueClientMsgId)
                }
                if isSupersededOrCancelled() { return }

                var usedInlineFallback = hasRPCImages
                let attemptSend: () async throws -> Void = {
                    do {
                        try await self.apiClient.sendMessage(
                            cascadeId: targetCascadeId,
                            text: text,
                            model: currentModel,
                            images: hasRPCImages ? rpcImages : nil,
                            deliveryStrategy: 2,
                            cascadeConfigRaw: capturedConfigRaw,
                            clientMessageId: queueClientMsgId,
                            attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                            mediaAttachmentIds: hasRPCMediaAttachments ? mediaAttachmentIds : nil,
                            slashCommands: hasSlash ? cleanSlashes : nil,
                            contextItems: hasContextItems ? currentContextItems : nil,
                            draftScopeKey: isDraftSend ? originScopeKey : nil,
                            useCloudDraft: cloudDraftDesc != nil,
                            draftRev: cloudDraftDesc?.rev,
                            baseURL: url
                        )
                    } catch {
                        guard (hasRPCMediaAttachments || cloudDraftDesc != nil),
                              !sendImages.isEmpty,
                              APIClient.isMissingInboxAttachmentError(error) else {
                            throw error
                        }
                        let staleIds = ImageAttachmentRecoveryPolicy
                            .extractMissingAttachmentIDs(from: error.localizedDescription)
                            .union(mediaAttachmentIds)
                        let localHashes = Set(sendImages.map(RoamingDraftSyncManager.sha256Hex))
                        RoamingDraftSyncManager.shared.evictStaleAttachmentIds(
                            staleIds,
                            localHashes: localHashes,
                            scopeKey: originScopeKey
                        )
                        usedInlineFallback = true
                        try await self.apiClient.sendMessage(
                            cascadeId: targetCascadeId,
                            text: text,
                            model: currentModel,
                            images: sendImages,
                            deliveryStrategy: 2,
                            cascadeConfigRaw: capturedConfigRaw,
                            clientMessageId: queueClientMsgId,
                            attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                            mediaAttachmentIds: nil,
                            slashCommands: hasSlash ? cleanSlashes : nil,
                            contextItems: hasContextItems ? currentContextItems : nil,
                            draftScopeKey: isDraftSend ? originScopeKey : nil,
                            useCloudDraft: false,
                            draftRev: nil,
                            baseURL: url
                        )
                    }
                }

                var finalError: Error? = nil
                do {
                    try await attemptSend()
                } catch {
                    if isSupersededOrCancelled() { return }
                    if Self.isTimeoutOrDispatchedSendError(error) {
                        finalError = error
                    } else {
                        try? await Task.sleep(nanoseconds: 800_000_000)
                        if isSupersededOrCancelled() { return }
                        do {
                            try await attemptSend()
                        } catch {
                            finalError = error
                        }
                    }
                }

                if isSupersededOrCancelled() { return }
                guard let err = finalError else {
                    if isDraftSend {
                        let sendDelete = ChatMessageMergePolicy.shouldSendExplicitDraftDeleteOnSuccess(
                            isDraftSend: isDraftSend,
                            hasInlineFallbackImages: usedInlineFallback,
                            isNewConversationSend: false
                        )
                        RoamingDraftSyncManager.shared.markDraftSent(scopeKey: originScopeKey, sendDeleteRequest: sendDelete)
                    }
                    self.markQueueItemDelivered(clientMessageId: queueClientMsgId)
                    syncUpstreamModelSelection()
                    return
                }

                print("⚠️ Failed to deliver queued message upstream: \(err)")
                if Self.isTimeoutOrDispatchedSendError(err) {
                    self.confirmingQueueClientIds.insert(queueClientMsgId)
                    // Server may have received the queued message; refresh after a short pause without duplicating input.
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                    if isSupersededOrCancelled() { return }
                    if self.cascadeId == targetCascadeId {
                        await self.loadMessages(isBackgroundPoll: true)
                    }
                    return
                }

                // Hard delivery failure: remove phantom optimistic queue item & restore unsent draft safely.
                self.pendingOptimisticQueueItems.removeAll(where: { $0.id == queueItem.id })
                let isSameSession = (self.cascadeId == targetCascadeId)
                if isSameSession {
                    withAnimation(.spring(response: 0.3, dampingFraction: 0.85)) {
                        self.queuedMessages.removeAll(where: { $0.id == queueItem.id })
                    }
                    persistQueueCache()
                }
                if isDraftSend {
                    self.restoreDraftAfterFailure(
                        targetDraftKey: targetDraftKey,
                        isCurrentSession: isSameSession,
                        text: text,
                        images: sendImages,
                        files: sendFiles,
                        slashOptions: resolvedSlashOptions,
                        contextItems: currentContextItems
                    )
                }
                if isSameSession {
                    self.errorMessage = String(localized: "排队消息发送失败，已恢复到输入框")
                    UINotificationFeedbackGenerator().notificationOccurred(.error)
                }
            }
            self.inFlightQueueUploadTasks[queueClientMsgId] = uploadTask
            return true
        }
        syncUpstreamModelSelection()
        
        // Haptic feedback
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        
        // Snapshot known server message IDs and max step before sending (excluding any optimistic items)
        let confirmedMessages = messages.filter { $0.id != pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        self.knownServerMessageIds = Set(confirmedMessages.map(\.id))
        self.preSendMaxStepIndex = confirmedMessages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
        self.lastLocalSendAt = Date()
        self.revertedStepFloor = nil
        self.revertedStepFloorUntil = .distantPast
        if !cascadeId.isEmpty {
            apiClient.invalidateMessagesETagCache(for: cascadeId)
            cacheManager.markConversationAsRead(cascadeId: cascadeId)
            ChatScrollBookmarkStore.shared.clear(for: cascadeId)
        }
        
        // If this was an uninitiated session, clear the flag upon sending first message
        if self.isNewConversation {
            self.isNewConversation = false
        }
        
        // Optimistic update with unique client message id
        let targetDraftKey = originDraftKey
        let clientMessageId = UUID().uuidString
        let optId = "optimistic-\(clientMessageId)"
        let optSlashMentions: [SlashCommandMention]? = {
            guard hasSlash else { return nil }
            return cleanSlashes.map { slash in
                let matched = resolvedSlashOptions.first(where: { $0.name == slash }) ?? self.slashCommands.first(where: { $0.name == slash })
                let kind = matched?.kind ?? (SlashCommandIconCatalog.defaultSystemIcons[slash] != nil ? "system" : "skill")
                let icon = SlashCommandIconCatalog.resolveIcon(name: slash, icon: matched?.icon, kind: kind)
                return SlashCommandMention(name: slash, icon: icon, kind: kind, definitionPath: matched?.definitionPath)
            }
        }()
        let optQuotes: [QuotedTextItem]? = {
            let quoted = currentContextItems.filter(\.isQuote).map { QuotedTextItem(content: $0.quoteText, label: "Quote") }
            return quoted.isEmpty ? nil : quoted
        }()
        let optimisticMsg = ChatMessage(id: optId, sender: .user, content: displayText, imageDataList: sendImages, timestamp: MessageTimestampFormatter.isoNow(), slashCommands: optSlashMentions, quotes: optQuotes, clientMessageId: clientMessageId)
        messages.append(optimisticMsg)
        self.setMessageDeliveryStatus(.sending, forKeys: deliveryKeys(for: optimisticMsg))
        self.isShowingCachedMessages = false
        self.isSyncingLive = false
        self.showJustSyncedPill = false
        triggerScrollToBottom()
        self.pendingOptimisticMessageId = optId
        if !cascadeId.isEmpty {
            PendingOptimisticSendStore.shared.record(
                cascadeId: cascadeId,
                message: optimisticMsg,
                preSendMaxStepIndex: preSendMaxStepIndex,
                knownServerMessageIds: knownServerMessageIds
            )
        }
        self.isAwaitingResponse = true
        self.awaitingResponseSince = Date()
        self.isRunning = true
        self.canProceed = false
        self.hasError = false
        self.trajectoryErrorMessage = nil
        errorMessage = nil
        
        if !cascadeId.isEmpty {
            syncLiveActivity()
            
            // Ensure WebSocket stream is connected for immediate streaming
            connectStream()
            
            // If stream is not actively connected, use fallback polling
            if streamClient.status != .connected {
                startPollingFallback()
            }
        }
        
        do {
            if cascadeId.isEmpty, let project = draftProject ?? draftSession?.project ?? (originDraftId != nil ? ProjectItem.pureChat : nil) {
                let isPure = project.isPureChat
                let pid = isPure ? "outside-of-project" : (project.rawId ?? (project.id != project.uri ? project.id : nil))
                let wsUri = isPure ? "" : project.uri
                let capturedDraftPermMode = self.localDraftPermissionMode
                let needsSeparateSend = hasImages || hasFiles || hasRPCAttachments || hasSlash || hasContextItems || (capturedDraftPermMode != nil)
                let initialPrompt = needsSeparateSend ? "" : text
                let newCascadeId = try await apiClient.createCascade(
                    workspaceUri: wsUri,
                    prompt: initialPrompt,
                    model: activeModel,
                    projectId: pid,
                    cloud: project.isCloud,
                    backend: project.backend,
                    clientMessageId: clientMessageId,
                    baseURL: url
                )

                if let draftPerm = capturedDraftPermMode, !draftPerm.isEmpty {
                    // Fail-closed: if applying a pre-selected per-conversation permission mode fails,
                    // abort sending the first message so it cannot silently execute under the wrong global mode.
                    let updatedPerm = try await apiClient.updateCascadePermissionPreset(
                        cascadeId: newCascadeId,
                        mode: draftPerm,
                        baseURL: url
                    )
                    self.permissionState = updatedPerm
                    self.localDraftPermissionMode = nil
                }
                
                var draftKeysToPurge = Set<String>()
                if let orig = self.originDraftId, !orig.isEmpty {
                    draftKeysToPurge.insert(orig)
                }
                if let dSession = draftSession {
                    draftKeysToPurge.insert(dSession.id)
                }
                draftKeysToPurge.insert("draft_project_\(project.id)")
                
                for key in draftKeysToPurge {
                    self.cacheManager.deleteLocalDraftSession(id: key)
                    self.cacheManager.clearDraft(key: key)
                    self.cacheManager.clearDraftImages(key: key)
                    DraftFileStore.shared.clear(key: key)
                    NotificationCenter.default.post(name: .conversationDraftDeleted, object: key)
                }
                
                self.cacheManager.clearDraft(key: newCascadeId)
                self.cacheManager.clearDraftImages(key: newCascadeId)
                DraftFileStore.shared.clear(key: newCascadeId)
                self.originDraftId = nil
                self.cascadeId = newCascadeId
                PendingOptimisticSendStore.shared.record(
                    cascadeId: newCascadeId,
                    message: optimisticMsg,
                    preSendMaxStepIndex: preSendMaxStepIndex,
                    knownServerMessageIds: knownServerMessageIds
                )
                self.draftSession = nil
                self.draftProject = nil
                self.materializedProject = project
                self.isNewConversation = false
                self.workspaceName = isPure ? "Chat" : project.name
                self.workspaceUri = isPure ? nil : (project.uri.isEmpty ? nil : project.uri)
                
                // Immediately register new conversation item in cache
                let newConv = ConversationItem(
                    id: newCascadeId,
                    title: isPure ? (project.isCloud ? String(localized: "云端对话") : String(localized: "新对话")) : project.name,
                    status: .running,
                    stepCount: 1,
                    workspaceName: isPure ? "Chat" : project.name,
                    isCloud: project.isCloud,
                    lastModified: Date()
                )
                self.cacheManager.upsertConversation(newConv)
                self.cacheManager.markConversationAsRead(cascadeId: newCascadeId)
                if let url = self.settings.serverURL {
                    let api = self.apiClient
                    Task {
                        await api.markConversationAsRead(cascadeId: newCascadeId, baseURL: url)
                    }
                }
                ChatScrollBookmarkStore.shared.clear(for: newCascadeId)
                
                syncLiveActivity()
                
                // Ensure WebSocket stream is connected for immediate streaming
                connectStream()
                
                // If stream is not actively connected, use fallback polling
                if streamClient.status != .connected {
                    startPollingFallback()
                }
                
                if needsSeparateSend {
                    do {
                        try await apiClient.sendMessage(
                            cascadeId: newCascadeId,
                            text: text,
                            model: activeModel,
                            images: hasRPCImages ? rpcImages : nil,
                            cascadeConfigRaw: cascadeConfigRaw,
                            clientMessageId: clientMessageId,
                            attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                            mediaAttachmentIds: hasRPCMediaAttachments ? mediaAttachmentIds : nil,
                            slashCommands: hasSlash ? cleanSlashes : nil,
                            contextItems: hasContextItems ? currentContextItems : nil,
                            draftScopeKey: originScopeKey,
                            useCloudDraft: cloudDraftDesc != nil,
                            draftRev: cloudDraftDesc?.rev,
                            baseURL: url
                        )
                    } catch {
                        guard (hasRPCMediaAttachments || cloudDraftDesc != nil),
                              !sendImages.isEmpty,
                              APIClient.isMissingInboxAttachmentError(error) else {
                            throw error
                        }
                        let staleIds = ImageAttachmentRecoveryPolicy
                            .extractMissingAttachmentIDs(from: error.localizedDescription)
                            .union(mediaAttachmentIds)
                        let localHashes = Set(sendImages.map(RoamingDraftSyncManager.sha256Hex))
                        RoamingDraftSyncManager.shared.evictStaleAttachmentIds(
                            staleIds,
                            localHashes: localHashes,
                            scopeKey: originScopeKey
                        )
                        try await apiClient.sendMessage(
                            cascadeId: newCascadeId,
                            text: text,
                            model: activeModel,
                            images: sendImages,
                            cascadeConfigRaw: cascadeConfigRaw,
                            clientMessageId: clientMessageId,
                            attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                            mediaAttachmentIds: nil,
                            slashCommands: hasSlash ? cleanSlashes : nil,
                            contextItems: hasContextItems ? currentContextItems : nil,
                            draftScopeKey: originScopeKey,
                            useCloudDraft: false,
                            draftRev: nil,
                            baseURL: url
                        )
                    }
                }
                RoamingDraftSyncManager.shared.markDraftSent(scopeKey: originScopeKey, sendDeleteRequest: true)
                PendingOptimisticSendStore.shared.markDispatched(cascadeId: newCascadeId, messageId: optId)
                if self.pendingOptimisticMessageId == optId {
                    self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optimisticMsg))
                }
                
                // RPC is complete: release `isSending` immediately so the input bar / Stop button
                // never stays locked in a spinner if eager post-send polling or title refresh is slow.
                let targetCascadeId = newCascadeId
                self.isSending = false
                self.postSendSyncTask?.cancel()
                self.postSendSyncTask = Task { @MainActor [weak self] in
                    // Allow upstream 250ms to register task and update state before first eager sync
                    try? await Task.sleep(nanoseconds: 250_000_000)
                    guard !Task.isCancelled, let self, self.cascadeId == targetCascadeId else { return }
                    await self.loadMessages(isBackgroundPoll: true)
                    guard !Task.isCancelled, self.cascadeId == targetCascadeId else { return }
                    await self.checkAndRefreshTitle()
                }
            } else {
                let directDeliveryStrategy: Int? = (effectiveDeliveryOverride == .immediate || (self.isImmediateDeliveryStrategy && wasBusyOrQueuedBeforeSend)) ? 1 : nil
                var usedInlineFallback = hasRPCImages
                do {
                    try await apiClient.sendMessage(
                        cascadeId: cascadeId,
                        text: text,
                        model: activeModel,
                        images: hasRPCImages ? rpcImages : nil,
                        deliveryStrategy: directDeliveryStrategy,
                        cascadeConfigRaw: cascadeConfigRaw,
                        clientMessageId: clientMessageId,
                        attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                        mediaAttachmentIds: hasRPCMediaAttachments ? mediaAttachmentIds : nil,
                        slashCommands: hasSlash ? cleanSlashes : nil,
                        contextItems: hasContextItems ? currentContextItems : nil,
                        draftScopeKey: isDraftSend ? originScopeKey : nil,
                        useCloudDraft: cloudDraftDesc != nil,
                        draftRev: cloudDraftDesc?.rev,
                        baseURL: url
                    )
                } catch {
                    guard (hasRPCMediaAttachments || cloudDraftDesc != nil),
                          !sendImages.isEmpty,
                          APIClient.isMissingInboxAttachmentError(error) else {
                        throw error
                    }
                    let staleIds = ImageAttachmentRecoveryPolicy
                        .extractMissingAttachmentIDs(from: error.localizedDescription)
                        .union(mediaAttachmentIds)
                    let localHashes = Set(sendImages.map(RoamingDraftSyncManager.sha256Hex))
                    RoamingDraftSyncManager.shared.evictStaleAttachmentIds(
                        staleIds,
                        localHashes: localHashes,
                        scopeKey: originScopeKey
                    )
                    usedInlineFallback = true
                    try await apiClient.sendMessage(
                        cascadeId: cascadeId,
                        text: text,
                        model: activeModel,
                        images: sendImages,
                        deliveryStrategy: directDeliveryStrategy,
                        cascadeConfigRaw: cascadeConfigRaw,
                        clientMessageId: clientMessageId,
                        attachmentIds: hasRPCAttachments ? attachmentIds : nil,
                        mediaAttachmentIds: nil,
                        slashCommands: hasSlash ? cleanSlashes : nil,
                        contextItems: hasContextItems ? currentContextItems : nil,
                        draftScopeKey: isDraftSend ? originScopeKey : nil,
                        useCloudDraft: false,
                        draftRev: nil,
                        baseURL: url
                    )
                }
                if isDraftSend {
                    let sendDelete = ChatMessageMergePolicy.shouldSendExplicitDraftDeleteOnSuccess(
                        isDraftSend: isDraftSend,
                        hasInlineFallbackImages: usedInlineFallback,
                        isNewConversationSend: false
                    )
                    RoamingDraftSyncManager.shared.markDraftSent(scopeKey: originScopeKey, sendDeleteRequest: sendDelete)
                }
                PendingOptimisticSendStore.shared.markDispatched(cascadeId: cascadeId, messageId: optId)
                if self.pendingOptimisticMessageId == optId {
                    self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optimisticMsg))
                }
                // RPC is complete: release `isSending` immediately so the input bar / Stop button
                // never stays locked in a spinner if eager post-send polling is slow.
                let targetCascadeId = cascadeId
                self.isSending = false
                self.postSendSyncTask?.cancel()
                self.postSendSyncTask = Task { @MainActor [weak self] in
                    // Allow upstream 250ms to register task and update state before first eager sync
                    try? await Task.sleep(nanoseconds: 250_000_000)
                    guard !Task.isCancelled, let self, self.cascadeId == targetCascadeId else { return }
                    await self.loadMessages(isBackgroundPoll: true)
                }
            }
            return true
        } catch {
            print("❌ sendMessage error: \(error)")
            clearPostSendStopGuard()
            let errorDesc = error.localizedDescription
            let isTimeoutOrDispatched = Self.isTimeoutOrDispatchedSendError(error)
            
            if isTimeoutOrDispatched {
                PendingOptimisticSendStore.shared.markConfirming(cascadeId: cascadeId, messageId: optId)
                self.setMessageDeliveryStatus(.confirming, forKeys: deliveryKeys(for: optimisticMsg))
                self.errorMessage = nil
                // Keep the optimistic message in the chat list, stop active loading spinners so user can see it,
                // and keep WS / fallback polling alive so delayed gateway completion (e.g. slow video parsing)
                // still lands promptly without requiring manual refresh.
                self.isAwaitingResponse = false
                self.awaitingResponseSince = nil
                self.isRunning = false
                if !cascadeId.isEmpty {
                    connectStream()
                    if streamClient.status != .connected {
                        startPollingFallback()
                    }
                }
                let confirmingCascadeId = cascadeId
                let confirmingOptId = optId
                Task { @MainActor [weak self] in
                    for delayNs: UInt64 in [2_000_000_000, 6_000_000_000, 14_000_000_000] {
                        try? await Task.sleep(nanoseconds: delayNs)
                        guard let self, self.cascadeId == confirmingCascadeId else { return }
                        guard self.pendingOptimisticMessageId == confirmingOptId else { return }
                        await self.loadMessages(isBackgroundPoll: true)
                    }
                }
            } else {
                if APIClient.isMissingInboxAttachmentError(error) {
                    let staleIds = ImageAttachmentRecoveryPolicy
                        .extractMissingAttachmentIDs(from: errorDesc)
                        .union(mediaAttachmentIds)
                    let localHashes = Set(sendImages.map(RoamingDraftSyncManager.sha256Hex))
                    RoamingDraftSyncManager.shared.evictStaleAttachmentIds(
                        staleIds,
                        localHashes: localHashes,
                        scopeKey: originScopeKey
                    )
                }
                errorMessage = errorDesc
                isRunning = false
                isAwaitingResponse = false
                awaitingResponseSince = nil
                lastLocalSendAt = .distantPast
                self.setMessageDeliveryStatus(nil, forKeys: deliveryKeys(for: optimisticMsg))
                if let optId = pendingOptimisticMessageId {
                    messages.removeAll(where: { $0.id == optId })
                    self.pendingOptimisticMessageId = nil
                    PendingOptimisticSendStore.shared.clear(cascadeId: cascadeId, messageId: optId)
                }
                // If session was not yet created, preserve isNewConversation so the user stays in draft mode
                if cascadeId.isEmpty && (draftProject != nil || draftSession != nil) {
                    isNewConversation = true
                }
                // Restore draft so user does not lose their input/attachments on hard network failure
                if isDraftSend {
                    restoreDraftAfterFailure(
                        targetDraftKey: targetDraftKey,
                        isCurrentSession: true,
                        text: text,
                        images: sendImages,
                        files: sendFiles,
                        slashOptions: resolvedSlashOptions,
                        contextItems: currentContextItems
                    )
                }
                stopPollingFallback()
            }
            return false
        }
    }

    internal static func isTimeoutOrDispatchedSendError(_ err: Error) -> Bool {
        if err is NetworkTransportError { return true }
        if case APIError.serverError(let statusCode, _) = err,
           statusCode == 408 || statusCode == 504 || statusCode == 524 {
            return true
        }
        let desc = err.localizedDescription
        let lower = desc.lowercased()
        return desc.contains("超时")
            || desc.contains("逾時")
            || lower.contains("timed out")
            || desc.contains("タイムアウト")
            || lower.contains("zaman aşımı")
            || lower.contains("hết thời gian")
            || lower.contains("quá thời gian")
            || desc.contains("시간 초과")
            || lower.contains("tempo esgotado")
            || lower.contains("tempo limite")
            || lower.contains("время ожидания")
            || lower.contains("таймаут")
            || lower.contains("agotó el tiempo")
            || lower.contains("tiempo agotado")
            || lower.contains("tiempo de espera")
            || lower.contains("zeitüberschreitung")
            || lower.contains("délai dépassé")
            || lower.contains("a expiré")
            || lower.contains("waktu habis")
            || lower.contains("habis waktu")
            || lower.contains("waktu tunggu")
            || desc.contains("หมดเวลา")
            || lower.contains("tempo scaduto")
            || lower.contains("scadut")
            || lower.contains("przekroczono limit czasu")
            || lower.contains("upłynął limit czasu")
            || desc.contains("انتهت مهلة")
            || desc.contains("انتهاء المهلة")
            || lower.contains("час очікування")
            || desc.contains("פג תוקף הזמן")
            || desc.contains("חרג מהזמן")
            || lower.contains("tamat masa")
            || desc.contains("送达服务器")
            || desc.contains("送達伺服器")
            || desc.contains("サーバーに届き")
            || lower.contains("sunucuya ulaşmış olabilir")
            || lower.contains("đã đến máy chủ")
            || desc.contains("서버에 전달")
            || lower.contains("chegado ao servidor")
            || lower.contains("дошла до сервера")
            || lower.contains("llegó al servidor")
            || lower.contains("server erreicht")
            || lower.contains("a atteint le serveur")
            || lower.contains("tiba di server")
            || desc.contains("ถึงเซิร์ฟเวอร์แล้ว")
            || lower.contains("raggiunto il server")
            || lower.contains("dotarła do serwera")
            || lower.contains("dotarło do serwera")
            || desc.contains("وصلت إلى الخادم")
            || desc.contains("وصل إلى الخادم")
            || lower.contains("дійшло до сервера")
            || lower.contains("доставлено на сервер")
            || desc.contains("הגיע לשרת")
            || desc.contains("הגיעה לשרת")
            || lower.contains("sampai ke pelayan")
            || lower.contains("dihantar ke pelayan")
    }

    @MainActor
    public func ensureCascadeForVoiceCall() async throws -> String {
        if !isDraftConversation && !cascadeId.isEmpty && !cascadeId.hasPrefix("local_draft_") && !cascadeId.hasPrefix("draft_") {
            return cascadeId
        }
        guard let url = settings.serverURL else {
            throw APIError.invalidURL
        }
        let project = draftProject ?? draftSession?.project ?? ProjectItem.pureChat
        let isPure = project.isPureChat
        let pid = isPure ? "outside-of-project" : (project.rawId ?? (project.id != project.uri ? project.id : nil))
        let wsUri = isPure ? "" : project.uri
        let newCascadeId = try await apiClient.createCascade(
            workspaceUri: wsUri,
            prompt: "",
            model: activeModel,
            projectId: pid,
            cloud: project.isCloud,
            backend: project.backend,
            clientMessageId: UUID().uuidString,
            baseURL: url
        )
        bindVoiceCascadeId(newCascadeId, project: project)
        return newCascadeId
    }

    @MainActor
    public func bindVoiceCascadeId(_ newCascadeId: String, project: ProjectItem? = nil) {
        guard !newCascadeId.isEmpty, cascadeId != newCascadeId else { return }
        let resolvedProject = project ?? draftProject ?? draftSession?.project ?? ProjectItem.pureChat
        let isPure = resolvedProject.isPureChat

        var draftKeysToPurge = Set<String>()
        if let orig = self.originDraftId, !orig.isEmpty {
            draftKeysToPurge.insert(orig)
        }
        if let dSession = draftSession {
            draftKeysToPurge.insert(dSession.id)
        }
        draftKeysToPurge.insert("draft_project_\(resolvedProject.id)")

        for key in draftKeysToPurge {
            RoamingDraftSyncManager.shared.markDraftSent(
                scopeKey: RoamingDraftSyncManager.scopeKey(forLocalKey: key),
                sendDeleteRequest: true
            )
            self.cacheManager.deleteLocalDraftSession(id: key)
            self.cacheManager.clearDraft(key: key)
            self.cacheManager.clearDraftImages(key: key)
            DraftFileStore.shared.clear(key: key)
            NotificationCenter.default.post(name: .conversationDraftDeleted, object: key)
        }

        self.originDraftId = nil
        self.cascadeId = newCascadeId
        self.draftSession = nil
        self.draftProject = nil
        self.materializedProject = resolvedProject
        self.isNewConversation = false
        self.workspaceName = isPure ? "Chat" : resolvedProject.name
        self.workspaceUri = isPure ? nil : (resolvedProject.uri.isEmpty ? nil : resolvedProject.uri)

        let newConv = ConversationItem(
            id: newCascadeId,
            title: isPure ? (resolvedProject.isCloud ? String(localized: "云端对话") : String(localized: "新对话")) : resolvedProject.name,
            status: .idle,
            stepCount: 0,
            workspaceName: isPure ? "Chat" : resolvedProject.name,
            isCloud: resolvedProject.isCloud,
            lastModified: Date()
        )
        self.cacheManager.upsertConversation(newConv)
        self.cacheManager.markConversationAsRead(cascadeId: newCascadeId)
        if let url = self.settings.serverURL {
            let api = self.apiClient
            Task {
                await api.markConversationAsRead(cascadeId: newCascadeId, baseURL: url)
            }
        }
        ChatScrollBookmarkStore.shared.clear(for: newCascadeId)
        connectStream()
    }

    /// 挂断实时语音通话后主动刷新消息流并检查 WebSocket 连接健康状态，确保上游 /voice/chats 与执行轨迹及时落地。
    @MainActor
    public func refreshAfterVoiceCall() async {
        guard !isDraftConversation,
              !cascadeId.isEmpty,
              !cascadeId.hasPrefix("local_draft_"),
              !cascadeId.hasPrefix("draft_") else { return }
        connectStream()
        await loadMessages(isBackgroundPoll: true)
        let targetId = cascadeId
        Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard let self, self.cascadeId == targetId else { return }
            await self.loadMessages(isBackgroundPoll: true)
            try? await Task.sleep(nanoseconds: 3_000_000_000)
            guard self.cascadeId == targetId else { return }
            if self.messages.contains(where: { $0.voiceChat?.summaryPending == true }) || VoiceCallManager.shared.lastEndedCascadeId == targetId {
                await self.loadMessages(isBackgroundPoll: true)
            }
        }
    }

}
