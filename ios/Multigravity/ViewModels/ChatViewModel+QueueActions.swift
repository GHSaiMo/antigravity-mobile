import Foundation
import Observation
import UIKit
import SwiftUI

extension ChatViewModel {
    // MARK: - Queued Messages Actions
    
    @MainActor
    public func sendQueuedMessageNow(item: QueuedMessageItem) async {
        guard let url = settings.serverURL, !cascadeId.isEmpty else { return }
        // Guard per-item instead of blocking on global `isSending` so rapid sequential taps
        // are never silently swallowed while an earlier upstream RPC is waiting for a turn to yield.
        guard inFlightSendingQueueIds.insert(item.id).inserted else { return }
        defer { inFlightSendingQueueIds.remove(item.id) }
        
        let targetCascadeId = self.cascadeId
        // Cancel any still-uploading/retrying WHEN_IDLE task for this item immediately so a slow
        // image upload cannot finish after Send Now and leave a duplicate queued copy upstream.
        cancelInFlightQueueUpload(clientMessageId: item.clientMessageId)
        
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        
        // Save original states for rollback on failure
        let originalQueued = self.queuedMessages
        let originalPending = self.pendingOptimisticQueueItems
        let originalIsRunning = self.isRunning
        let originalIsAwaiting = self.isAwaitingResponse
        let trimmedText = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
        let sentTombstone = QueuedMessageTombstone(
            id: item.id,
            clientMessageId: item.clientMessageId,
            text: Self.isServerQueueItemId(item.id) ? "" : trimmedText,
            deletedAt: Date()
        )
        self.deletedQueueItemTombstones.append(sentTombstone)
        
        // Remove from optimistic queue list
        self.pendingOptimisticQueueItems.removeAll(where: { Self.matchesOptimisticQueueItem($0, target: item, trimmedText: trimmedText) })
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.queuedMessages.removeAll(where: { $0.id == item.id })
        }
        
        // Snapshot known server message IDs and max step before sending (excluding any optimistic items)
        let confirmedMessages = messages.filter { $0.id != pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        self.knownServerMessageIds = Set(confirmedMessages.map(\.id))
        self.preSendMaxStepIndex = confirmedMessages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
        self.lastLocalSendAt = Date()
        apiClient.invalidateMessagesETagCache(for: targetCascadeId)
        
        let imgDataList = (item.media ?? []).compactMap { raw -> Data? in
            let cleaned: String
            if let commaIndex = raw.firstIndex(of: ",") {
                cleaned = String(raw[raw.index(after: commaIndex)...])
            } else {
                cleaned = raw
            }
            return Data(base64Encoded: cleaned)
        }
        let cleanImageUrls = item.filteredImageUrls
        
        // Optimistic user chat bubble (preserve per-item image URLs too; never leak another item's image!)
        let clientMessageId = UUID().uuidString
        let optId = "optimistic-\(clientMessageId)"
        let optMsg = ChatMessage(
            id: optId,
            sender: .user,
            content: item.text,
            imageDataList: imgDataList,
            imageUrls: cleanImageUrls,
            clientMessageId: clientMessageId
        )
        registerUserSendEntrance(for: optMsg)
        self.messages.append(optMsg)
        self.setMessageDeliveryStatus(.sending, forKeys: deliveryKeys(for: optMsg))
        triggerScrollToBottom()
        self.pendingOptimisticMessageId = optId
        self.isAwaitingResponse = true
        self.awaitingResponseSince = Date()
        self.isRunning = true
        self.canProceed = false
        self.hasError = false
        self.trajectoryErrorMessage = nil
        self.errorMessage = nil
        
        // Persist to local cache immediately
        let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        cacheManager.saveSession(CachedChatSession(
            cascadeId: targetCascadeId,
            status: "CASCADE_RUN_STATUS_RUNNING",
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
        
        // Ensure stream is actively connected
        connectStream()
        if streamClient.status != .connected {
            startPollingFallback()
        }
        
        let knownServerMsgId = item.id.hasPrefix("queue-") ? nil : item.id
        do {
            // Fast path: dispatch directly from gateway's managed queue when managed merge queue is enabled.
            if self.effectiveManagedQueueEnabled,
               let dispatchRes = try await apiClient.dispatchManagedQueue(
                cascadeId: targetCascadeId,
                scope: "item",
                itemId: knownServerMsgId,
                clientMessageId: item.clientMessageId,
                dispatchClientMessageId: clientMessageId,
                baseURL: url
            ), dispatchRes.ok == true {
                self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optMsg), autoClearAfter: 3.0)
                try? await Task.sleep(nanoseconds: 250_000_000)
                await self.loadMessages(isBackgroundPoll: true)
                return
            }

            // Fallback for legacy / upstream-native queued items not stored in gateway managedQueues.
            let split = SlashCommandFilter.splitLeadingCommands(item.text, commands: slashCommands)
            try await apiClient.sendMessage(
                cascadeId: targetCascadeId,
                text: split.rest,
                model: activeModel,
                images: imgDataList.isEmpty ? nil : imgDataList,
                deliveryStrategy: 1,
                cascadeConfigRaw: cascadeConfigRaw,
                clientMessageId: clientMessageId,
                supersedesClientMessageId: item.clientMessageId,
                supersedesMessageId: knownServerMsgId,
                slashCommands: split.commands.isEmpty ? nil : split.commands.map(\.name),
                baseURL: url
            )
            self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optMsg), autoClearAfter: 3.0)
            
            // Backward-compatibility cleanup for older gateways that do not yet process
            // X-Supersedes-* headers (harmless no-op on updated gateways).
            Task { [weak self] in
                guard let self else { return }
                var targetMsgId: String? = knownServerMsgId
                if targetMsgId == nil {
                    let probeDelays: [UInt64] = [350_000_000, 1_000_000_000]
                    for delayNs in probeDelays {
                        try? await Task.sleep(nanoseconds: delayNs)
                        if let currentMsgs = try? await self.apiClient.fetchMessages(cascadeId: targetCascadeId, limit: 15, offset: nil, baseURL: url),
                           let match = Self.findServerQueueItem(in: currentMsgs.queuedMessages, for: item, trimmedText: trimmedText) {
                            targetMsgId = match.id
                            break
                        }
                    }
                }
                if let msgId = targetMsgId, !msgId.hasPrefix("queue-") {
                    for attempt in 0..<2 {
                        do {
                            try await self.apiClient.deleteAgentMessage(
                                messageId: msgId,
                                cascadeId: targetCascadeId,
                                supersedesClientMessageId: item.clientMessageId,
                                baseURL: url
                            )
                            break
                        } catch {
                            if attempt == 0 {
                                try? await Task.sleep(nanoseconds: 500_000_000)
                            }
                        }
                    }
                }
            }
            
            // Allow upstream 250ms to register task and update state before first eager sync
            try? await Task.sleep(nanoseconds: 250_000_000)
            await self.loadMessages(isBackgroundPoll: true)
        } catch {
            print("❌ sendQueuedMessageNow error: \(error)")
            if let cid = item.clientMessageId, !cid.isEmpty {
                self.cancelledQueueClientIds.remove(cid)
            }
            self.lastLocalSendAt = .distantPast
            self.deletedQueueItemTombstones.removeAll(where: { $0 == sentTombstone })
            self.setMessageDeliveryStatus(nil, forKeys: deliveryKeys(for: optMsg))
            self.isRunning = originalIsRunning
            self.isAwaitingResponse = originalIsAwaiting
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.queuedMessages = originalQueued
                self.pendingOptimisticQueueItems = originalPending
                self.messages.removeAll(where: { $0.id == optId })
                if self.pendingOptimisticMessageId == optId {
                    self.pendingOptimisticMessageId = nil
                }
            }
            self.errorMessage = String(localized: "发送失败: \(error.localizedDescription)")
        }
    }

    /// Merges all queued messages into ONE combined message (with exact 1-based per-message image
    /// correspondence `[1] ...（对应附图：图1）`) and dispatches immediately in Merge Mode.
    @MainActor
    public func sendAllQueuedMergedNow() async {
        guard let url = settings.serverURL, !cascadeId.isEmpty else { return }
        let itemsToMerge = self.queuedMessages
        guard !itemsToMerge.isEmpty else { return }
        if itemsToMerge.count == 1, let single = itemsToMerge.first {
            await sendQueuedMessageNow(item: single)
            return
        }
        guard !isDispatchingMergedQueue else { return }
        isDispatchingMergedQueue = true
        defer { isDispatchingMergedQueue = false }

        let targetCascadeId = self.cascadeId
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()

        let originalQueued = self.queuedMessages
        let originalPending = self.pendingOptimisticQueueItems
        let originalIsRunning = self.isRunning
        let originalIsAwaiting = self.isAwaitingResponse
        let now = Date()
        var addedTombstones: [QueuedMessageTombstone] = []
        for it in itemsToMerge {
            cancelInFlightQueueUpload(clientMessageId: it.clientMessageId)
            let trimmed = it.text.trimmingCharacters(in: .whitespacesAndNewlines)
            let tb = QueuedMessageTombstone(
                id: it.id,
                clientMessageId: it.clientMessageId,
                text: Self.isServerQueueItemId(it.id) ? "" : trimmed,
                deletedAt: now
            )
            addedTombstones.append(tb)
            self.deletedQueueItemTombstones.append(tb)
        }
        self.pendingOptimisticQueueItems.removeAll()
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.queuedMessages.removeAll()
        }

        // Build exact numbered preview matching gateway `buildMergedDispatchPayload`
        // (inline per-item image/video/document attribution + ONE consolidated attachment block at the bottom).
        var combinedImages: [Data] = []
        var combinedImageUrls: [String] = []
        var consolidatedFileLines: [String] = []
        var seenFilePaths = Set<String>()
        var nextImgIndex = 1
        var nextVidIndex = 1
        var nextAudIndex = 1
        var nextDocIndex = 1
        var lines: [String] = []

        for (idx, it) in itemsToMerge.enumerated() {
            let parsed = AttachmentRules.parseBlock(it.text)
            let cleanBody = parsed.body.trimmingCharacters(in: .whitespacesAndNewlines)
            let itemImgs: [Data] = (it.media ?? []).compactMap { raw in
                let cleaned = raw.firstIndex(of: ",").map { String(raw[raw.index(after: $0)...]) } ?? raw
                return Data(base64Encoded: cleaned)
            }
            let itemUrls = itemImgs.isEmpty ? it.filteredImageUrls : []
            let imgCount = itemImgs.count + itemUrls.count
            combinedImages.append(contentsOf: itemImgs)
            combinedImageUrls.append(contentsOf: itemUrls)

            let lang = AppUILanguage.current
            let tagLabels: (img: String, vid: String, aud: String, doc: String, joiner: String, spaceBeforeNum: Bool) = {
                switch lang {
                case .zhHans: return ("图片", "视频", "音频", "文档", "、", false)
                case .zhHant: return ("圖片", "影片", "音訊", "文件", "、", false)
                case .ja: return ("画像", "動画", "音声", "ドキュメント", "、", false)
                case .vi: return ("Ảnh", "Video", "Âm thanh", "Tài liệu", ", ", true)
                case .ko: return ("이미지", "동영상", "오디오", "문서", ", ", false)
                case .ptBR: return ("Imagem", "Vídeo", "Áudio", "Documento", ", ", true)
                case .ru: return ("Изображение", "Видео", "Аудио", "Документ", ", ", true)
                case .es: return ("Imagen", "Video", "Audio", "Documento", ", ", true)
                case .de: return ("Bild", "Video", "Audio", "Dokument", ", ", true)
                case .fr: return ("Image", "Vidéo", "Audio", "Document", ", ", true)
                case .id: return ("Gambar", "Video", "Audio", "Dokumen", ", ", true)
                case .th: return ("รูปภาพ", "วิดีโอ", "เสียง", "เอกสาร", ", ", true)
                case .it: return ("Immagine", "Video", "Audio", "Documento", ", ", true)
                case .pl: return ("Obraz", "Wideo", "Audio", "Dokument", ", ", true)
                case .ar: return ("صورة", "فيديو", "صوت", "مستند", "، ", true)
                case .uk: return ("Зображення", "Відео", "Аудіо", "Документ", ", ", true)
                case .he: return ("תמונה", "וידאו", "שמע", "מסמך", ", ", true)
                case .ms: return ("Imej", "Video", "Audio", "Dokumen", ", ", true)
                case .tr: return ("Görsel", "Video", "Ses", "Belge", ", ", true)
                case .en: return ("Image", "Video", "Audio", "Document", ", ", true)
                }
            }()
            let sp = tagLabels.spaceBeforeNum ? " " : ""

            var badgeParts: [String] = []
            if imgCount > 0 {
                let s = nextImgIndex
                let e = nextImgIndex + imgCount - 1
                nextImgIndex += imgCount
                if imgCount == 1 {
                    badgeParts.append("\(tagLabels.img)\(sp)\(s)")
                } else if imgCount == 2 {
                    badgeParts.append("\(tagLabels.img)\(sp)\(s)\(tagLabels.joiner)\(tagLabels.img)\(sp)\(e)")
                } else {
                    badgeParts.append("\(tagLabels.img)\(sp)\(s)-\(e)")
                }
            }

            for f in parsed.files {
                let key = f.path.isEmpty ? f.name : f.path
                if seenFilePaths.insert(key).inserted {
                    consolidatedFileLines.append("- \(f.path) (\(f.ext), \(f.sizeLabel))")
                }
                let ext = (f.name as NSString).pathExtension.lowercased()
                if AttachmentRules.isVideoName(f.name) {
                    badgeParts.append("\(tagLabels.vid)\(sp)\(nextVidIndex): \(f.name)")
                    nextVidIndex += 1
                } else if ["mp3", "m4a", "wav", "aac", "flac", "ogg", "opus", "caf"].contains(ext) {
                    badgeParts.append("\(tagLabels.aud)\(sp)\(nextAudIndex): \(f.name)")
                    nextAudIndex += 1
                } else {
                    badgeParts.append("\(tagLabels.doc)\(sp)\(nextDocIndex): \(f.name)")
                    nextDocIndex += 1
                }
            }

            let assetTag = badgeParts.isEmpty ? "" : "(\(badgeParts.joined(separator: tagLabels.joiner)))"
            let line: String
            if !assetTag.isEmpty && !cleanBody.isEmpty {
                line = "[\(idx + 1)] \(assetTag) \(cleanBody)"
            } else if !assetTag.isEmpty {
                line = "[\(idx + 1)] \(assetTag)"
            } else {
                line = "[\(idx + 1)] \(cleanBody)"
            }
            lines.append(line.trimmingCharacters(in: .whitespaces))
        }
        let bodyJoined = lines.joined(separator: "\n\n")
        let mergedPreviewText: String
        if consolidatedFileLines.isEmpty {
            mergedPreviewText = bodyJoined
        } else {
            let block = AttachmentRules.localizedBlockHeader + "\n" + consolidatedFileLines.joined(separator: "\n")
            mergedPreviewText = bodyJoined.isEmpty ? block : bodyJoined + "\n\n" + block
        }

        let confirmedMessages = messages.filter { $0.id != pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        self.knownServerMessageIds = Set(confirmedMessages.map(\.id))
        self.preSendMaxStepIndex = confirmedMessages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
        self.lastLocalSendAt = Date()
        apiClient.invalidateMessagesETagCache(for: targetCascadeId)

        let clientMessageId = UUID().uuidString
        let optId = "optimistic-\(clientMessageId)"
        let optMsg = ChatMessage(
            id: optId,
            sender: .user,
            content: mergedPreviewText,
            imageDataList: combinedImages,
            imageUrls: combinedImageUrls,
            clientMessageId: clientMessageId
        )
        registerUserSendEntrance(for: optMsg)
        self.messages.append(optMsg)
        self.setMessageDeliveryStatus(.sending, forKeys: deliveryKeys(for: optMsg))
        triggerScrollToBottom()
        self.pendingOptimisticMessageId = optId
        self.isAwaitingResponse = true
        self.awaitingResponseSince = Date()
        self.isRunning = true
        self.canProceed = false
        self.hasError = false
        self.trajectoryErrorMessage = nil
        self.errorMessage = nil

        connectStream()
        if streamClient.status != .connected {
            startPollingFallback()
        }

        do {
            if self.effectiveManagedQueueEnabled,
               let dispatchRes = try await apiClient.dispatchManagedQueue(
                cascadeId: targetCascadeId,
                scope: "all",
                dispatchClientMessageId: clientMessageId,
                baseURL: url
            ), dispatchRes.ok == true {
                self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optMsg), autoClearAfter: 3.0)
                try? await Task.sleep(nanoseconds: 250_000_000)
                await self.loadMessages(isBackgroundPoll: true)
                return
            }

            // Fallback if queued items lived only in upstream native queue
            try await apiClient.sendMessage(
                cascadeId: targetCascadeId,
                text: mergedPreviewText,
                model: activeModel,
                images: combinedImages.isEmpty ? nil : combinedImages,
                deliveryStrategy: 1,
                cascadeConfigRaw: cascadeConfigRaw,
                clientMessageId: clientMessageId,
                baseURL: url
            )
            self.setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: optMsg), autoClearAfter: 3.0)
            // Clean up upstream-native copies best-effort
            for it in itemsToMerge where !it.id.hasPrefix("queue-") {
                _ = try? await apiClient.deleteAgentMessage(
                    messageId: it.id,
                    cascadeId: targetCascadeId,
                    supersedesClientMessageId: it.clientMessageId,
                    baseURL: url
                )
            }
            try? await Task.sleep(nanoseconds: 250_000_000)
            await self.loadMessages(isBackgroundPoll: true)
        } catch {
            self.lastLocalSendAt = .distantPast
            for it in itemsToMerge {
                if let cid = it.clientMessageId, !cid.isEmpty {
                    self.cancelledQueueClientIds.remove(cid)
                }
            }
            self.deletedQueueItemTombstones.removeAll(where: { addedTombstones.contains($0) })
            self.setMessageDeliveryStatus(nil, forKeys: deliveryKeys(for: optMsg))
            self.isRunning = originalIsRunning
            self.isAwaitingResponse = originalIsAwaiting
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.queuedMessages = originalQueued
                self.pendingOptimisticQueueItems = originalPending
                self.messages.removeAll(where: { $0.id == optId })
                if self.pendingOptimisticMessageId == optId {
                    self.pendingOptimisticMessageId = nil
                }
            }
            self.errorMessage = String(localized: "发送失败: \(error.localizedDescription)")
        }
    }
    
    private static func matchesOptimisticQueueItem(
        _ opt: PendingOptimisticQueueItem,
        target: QueuedMessageItem,
        trimmedText: String
    ) -> Bool {
        if opt.id == target.id { return true }
        let optCid = opt.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let targetCid = target.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !optCid.isEmpty && !targetCid.isEmpty {
            return optCid == targetCid
        }
        return !trimmedText.isEmpty && Self.normalizeForComparison(opt.text) == Self.normalizeForComparison(trimmedText)
    }

    private static func extractGatewayAttachmentId(from rawURL: String) -> String? {
        let trimmed = rawURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let range = trimmed.range(of: "/api/v1/attachments/", options: .caseInsensitive) else { return nil }
        let suffix = trimmed[range.upperBound...]
        let end = suffix.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? suffix.endIndex
        let id = String(suffix[..<end]).removingPercentEncoding ?? String(suffix[..<end])
        let clean = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return clean.isEmpty ? nil : clean
    }

    @MainActor
    public func editQueuedMessage(item: QueuedMessageItem) {
        guard !inFlightDeletingQueueIds.contains(item.id) else { return }
        inFlightDeletingQueueIds.insert(item.id)
        cancelInFlightQueueUpload(clientMessageId: item.clientMessageId)
        
        let targetCascadeId = self.cascadeId
        let activeDraftKey = self.draftKey
        UIImpactFeedbackGenerator(style: .light).impactOccurred()

        // 1. Arm draft tombstone protection & cancel any in-flight local draft restore BEFORE mutating
        //    the composer or issuing remote delete, so a queued-send "sent" tombstone (with matching
        //    sentTextHash) or stale disk restore can never wipe the freshly backfilled input.
        self.markDraftMutated()
        if !activeDraftKey.isEmpty {
            RoamingDraftSyncManager.shared.markRestoredFromUndo(localKey: activeDraftKey)
        }

        let trimmedText = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
        self.deletedQueueItemTombstones.append(
            QueuedMessageTombstone(
                id: item.id,
                clientMessageId: item.clientMessageId,
                text: Self.isServerQueueItemId(item.id) ? "" : trimmedText,
                deletedAt: Date()
            )
        )
        self.pendingOptimisticQueueItems.removeAll(where: { Self.matchesOptimisticQueueItem($0, target: item, trimmedText: trimmedText) })
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.queuedMessages.removeAll(where: { $0.id == item.id })
        }

        // 2. Non-destructively backfill text, slash commands, and inline images into the composer
        //    (merging with any pre-existing unsent draft content instead of clobbering it).
        let split = SlashCommandFilter.splitLeadingCommands(item.text, commands: slashCommands)
        let mergedText = Self.mergeEditedQueuedText(existing: self.inputText, restored: split.rest)
        if mergedText != self.inputText {
            self.inputText = mergedText
        }
        if !split.commands.isEmpty {
            var mergedCommands = self.selectedSlashCommands
            for cmd in split.commands where !mergedCommands.contains(where: { $0.name.lowercased() == cmd.name.lowercased() }) {
                mergedCommands.append(cmd)
            }
            self.selectedSlashCommands = mergedCommands
            if !activeDraftKey.isEmpty {
                RoamingDraftSyncManager.shared.noteLocalComposerTokensChanged(localKey: activeDraftKey)
            }
        }
        var restoredInlineImages: [Data] = []
        if let media = item.media, !media.isEmpty {
            restoredInlineImages = media.compactMap { raw -> Data? in
                let cleaned: String
                if let commaIndex = raw.firstIndex(of: ",") {
                    cleaned = String(raw[raw.index(after: commaIndex)...])
                } else {
                    cleaned = raw
                }
                return Data(base64Encoded: cleaned)
            }
            if !restoredInlineImages.isEmpty {
                var mergedImages = self.selectedImageData
                var seenHashes = Set(mergedImages.map { RoamingDraftSyncManager.sha256Hex($0) })
                for img in restoredInlineImages {
                    let h = RoamingDraftSyncManager.sha256Hex(img)
                    if seenHashes.insert(h).inserted {
                        mergedImages.append(img)
                    }
                }
                if mergedImages.count > Self.maxDraftImages {
                    mergedImages = Array(mergedImages.prefix(Self.maxDraftImages))
                }
                self.selectedImageData = mergedImages
            }
        }

        // 3. Persist local draft immediately & authoritatively force-push to Gateway so any prior
        //    "sent" tombstone on this scope is overwritten with the live restored draft.
        self.saveCurrentDraft(includeImages: true)
        if !activeDraftKey.isEmpty {
            if !restoredInlineImages.isEmpty {
                RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: activeDraftKey, images: self.selectedImageData)
            }
            let hasSyncedContent = !self.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                || !self.selectedImageData.isEmpty
                || !self.selectedFiles.isEmpty
            if hasSyncedContent {
                RoamingDraftSyncManager.shared.forcePushRestoredDraft(localKey: activeDraftKey)
            }
        }

        // 4. Fallback image hydration when gateway stripped inline base64 and only exposed /api/v1/attachments/<id>.
        let attachmentIdsToHydrate: [String] = restoredInlineImages.isEmpty
            ? item.filteredImageUrls.compactMap { Self.extractGatewayAttachmentId(from: $0) }
            : []
        if !attachmentIdsToHydrate.isEmpty, let url = settings.serverURL, !activeDraftKey.isEmpty {
            let capturedDraftKey = activeDraftKey
            Task { @MainActor [weak self] in
                guard let self else { return }
                var fetched: [Data] = []
                for attId in attachmentIdsToHydrate {
                    if let data = try? await self.apiClient.fetchAttachmentData(id: attId, preview: nil, baseURL: url),
                       !data.isEmpty {
                        fetched.append(data)
                    }
                }
                guard !fetched.isEmpty,
                      !self.isSending,
                      self.cascadeId == targetCascadeId,
                      self.draftKey == capturedDraftKey else { return }
                self.markDraftMutated()
                RoamingDraftSyncManager.shared.markRestoredFromUndo(localKey: capturedDraftKey)
                var mergedImages = self.selectedImageData
                var seenHashes = Set(mergedImages.map { RoamingDraftSyncManager.sha256Hex($0) })
                for img in fetched {
                    let h = RoamingDraftSyncManager.sha256Hex(img)
                    if seenHashes.insert(h).inserted {
                        mergedImages.append(img)
                    }
                }
                if mergedImages.count > Self.maxDraftImages {
                    mergedImages = Array(mergedImages.prefix(Self.maxDraftImages))
                }
                self.selectedImageData = mergedImages
                self.saveCurrentDraft(includeImages: true)
                RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: capturedDraftKey, images: mergedImages)
                RoamingDraftSyncManager.shared.forcePushRestoredDraft(localKey: capturedDraftKey)
            }
        }
        
        // 5. Persist updated queue cache immediately
        let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        cacheManager.saveSession(CachedChatSession(
            cascadeId: targetCascadeId,
            status: isRunning ? "CASCADE_RUN_STATUS_RUNNING" : "CASCADE_RUN_STATUS_DONE",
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
        
        if let url = settings.serverURL, !targetCascadeId.isEmpty {
            Task { @MainActor [weak self] in
                defer {
                    self?.inFlightDeletingQueueIds.remove(item.id)
                }
                guard let self else { return }
                let knownMsgId: String? = item.id.hasPrefix("queue-") ? nil : item.id
                if let msgId = knownMsgId {
                    _ = try? await self.apiClient.deleteAgentMessage(
                        messageId: msgId,
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: item.clientMessageId,
                        baseURL: url
                    )
                    return
                }
                // Notify updated gateway immediately to suppress/resolve by clientMessageId.
                if let cid = item.clientMessageId, !cid.isEmpty {
                    if (try? await self.apiClient.deleteAgentMessage(
                        messageId: "",
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: cid,
                        baseURL: url
                    )) != nil {
                        return
                    }
                }
                // Legacy gateway fallback: poll fetchMessages for server id.
                try? await Task.sleep(nanoseconds: 350_000_000)
                if let currentMsgs = try? await self.apiClient.fetchMessages(cascadeId: targetCascadeId, limit: 15, offset: nil, baseURL: url),
                   let match = Self.findServerQueueItem(in: currentMsgs.queuedMessages, for: item, trimmedText: trimmedText),
                   !match.id.hasPrefix("queue-") {
                    if self.cascadeId == targetCascadeId {
                        self.deletedQueueItemTombstones.append(
                            QueuedMessageTombstone(
                                id: match.id,
                                clientMessageId: match.clientMessageId ?? item.clientMessageId,
                                text: "",
                                deletedAt: Date()
                            )
                        )
                    }
                    self.inFlightDeletingQueueIds.insert(match.id)
                    _ = try? await self.apiClient.deleteAgentMessage(
                        messageId: match.id,
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: item.clientMessageId,
                        baseURL: url
                    )
                    self.inFlightDeletingQueueIds.remove(match.id)
                }
            }
        } else {
            inFlightDeletingQueueIds.remove(item.id)
        }
    }
    
    @MainActor
    public func deleteQueuedMessage(item: QueuedMessageItem) {
        guard !inFlightDeletingQueueIds.contains(item.id) else { return }
        inFlightDeletingQueueIds.insert(item.id)
        cancelInFlightQueueUpload(clientMessageId: item.clientMessageId)
        
        let targetCascadeId = self.cascadeId
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let trimmedText = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
        self.deletedQueueItemTombstones.append(
            QueuedMessageTombstone(
                id: item.id,
                clientMessageId: item.clientMessageId,
                text: Self.isServerQueueItemId(item.id) ? "" : trimmedText,
                deletedAt: Date()
            )
        )
        self.pendingOptimisticQueueItems.removeAll(where: { Self.matchesOptimisticQueueItem($0, target: item, trimmedText: trimmedText) })
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.queuedMessages.removeAll(where: { $0.id == item.id })
        }
        
        // Persist to local cache immediately
        let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        cacheManager.saveSession(CachedChatSession(
            cascadeId: targetCascadeId,
            status: isRunning ? "CASCADE_RUN_STATUS_RUNNING" : "CASCADE_RUN_STATUS_DONE",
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
        
        if let url = settings.serverURL, !targetCascadeId.isEmpty {
            Task { @MainActor [weak self] in
                defer {
                    self?.inFlightDeletingQueueIds.remove(item.id)
                }
                guard let self else { return }
                let knownMsgId: String? = item.id.hasPrefix("queue-") ? nil : item.id
                if let msgId = knownMsgId {
                    _ = try? await self.apiClient.deleteAgentMessage(
                        messageId: msgId,
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: item.clientMessageId,
                        baseURL: url
                    )
                    return
                }
                if let cid = item.clientMessageId, !cid.isEmpty {
                    if (try? await self.apiClient.deleteAgentMessage(
                        messageId: "",
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: cid,
                        baseURL: url
                    )) != nil {
                        return
                    }
                }
                try? await Task.sleep(nanoseconds: 350_000_000)
                if let currentMsgs = try? await self.apiClient.fetchMessages(cascadeId: targetCascadeId, limit: 15, offset: nil, baseURL: url),
                   let match = Self.findServerQueueItem(in: currentMsgs.queuedMessages, for: item, trimmedText: trimmedText),
                   !match.id.hasPrefix("queue-") {
                    if self.cascadeId == targetCascadeId {
                        self.deletedQueueItemTombstones.append(
                            QueuedMessageTombstone(
                                id: match.id,
                                clientMessageId: match.clientMessageId ?? item.clientMessageId,
                                text: "",
                                deletedAt: Date()
                            )
                        )
                    }
                    self.inFlightDeletingQueueIds.insert(match.id)
                    _ = try? await self.apiClient.deleteAgentMessage(
                        messageId: match.id,
                        cascadeId: targetCascadeId,
                        supersedesClientMessageId: item.clientMessageId,
                        baseURL: url
                    )
                    self.inFlightDeletingQueueIds.remove(match.id)
                }
            }
        } else {
            inFlightDeletingQueueIds.remove(item.id)
        }
    }
    
    @MainActor
    public func stopTask(_ task: RunningTaskItem) async {
        guard let url = settings.serverURL, !self.cascadeId.isEmpty else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.runningTasks.removeAll(where: { $0.id == task.id && $0.stepIndex == task.stepIndex })
        }
        syncLiveActivity()
        
        do {
            try await apiClient.stopTask(
                cascadeId: self.cascadeId,
                stepIndex: task.stepIndex,
                taskId: task.id,
                baseURL: url
            )
        } catch {
            print("[ChatViewModel] stopTask failed: \(error)")
        }
    }
    
    /// 关停一个子代理。先乐观地标成「已结束」，失败时恢复并提示；成功后以网关随后推送的状态为准。
    @MainActor
    public func stopSubagent(_ item: SubagentItem) async {
        guard let url = settings.serverURL, item.isRunning else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()

        let previous = self.subagents
        self.subagents = self.subagents.map { sa in
            sa.conversationId == item.conversationId
                ? SubagentItem(conversationId: sa.conversationId, typeName: sa.typeName, role: sa.role, prompt: sa.prompt,
                               modelTier: sa.modelTier, runtimeModel: sa.runtimeModel, stepIndex: sa.stepIndex, status: "done", stepCount: sa.stepCount, title: sa.title)
                : sa
        }
        do {
            try await apiClient.stopSubagent(conversationId: item.conversationId, baseURL: url)
        } catch {
            print("[ChatViewModel] stopSubagent failed: \(error)")
            self.subagents = previous
            self.attachmentNotice = String(localized: "关停子代理失败，请稍后重试")
        }
    }

    @MainActor
    public func proceedArtifact() async {
        guard canProceed, let artifactUri = proceedArtifactUri, let url = settings.serverURL else { return }
        
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        
        canProceed = false
        proceedDismissed = false
        proceedArtifactUri = nil
        activityManager.clearProceedDismissed(cascadeId: cascadeId)
        hasUserManuallySelectedModel = true
        updateCascadeConfigRawModel(activeModelEnum, modelName: activeModel)
        self.isAwaitingResponse = true
        self.awaitingResponseSince = Date()
        self.isRunning = true
        errorMessage = nil
        cacheManager.updateConversationStatus(cascadeId: cascadeId, status: .running)
        
        syncLiveActivity()
        
        connectStream()
        if streamClient.status != .connected {
            startPollingFallback()
        }
        
        do {
            try await apiClient.proceedArtifact(
                cascadeId: cascadeId,
                artifactUri: artifactUri,
                model: activeModel,
                cascadeConfigRaw: cascadeConfigRaw,
                baseURL: url
            )
            PushNotificationManager.shared.clearDeliveredNotifications(for: cascadeId, approvalOnly: true)
            self.currentTurnHadRemoteApproval = true
            AppReviewManager.shared.recordInAppApprovalSucceeded(cascadeId: cascadeId)
            try? await Task.sleep(nanoseconds: 250_000_000)
            await self.loadMessages(isBackgroundPoll: true)
        } catch {
            print("❌ proceedArtifact error: \(error)")
            errorMessage = String(localized: "确认方案失败: \(error.localizedDescription)")
            AppReviewManager.shared.recordFriction()
            isRunning = false
            isAwaitingResponse = false
            awaitingResponseSince = nil
            self.canProceed = true
            self.proceedArtifactUri = artifactUri
            stopPollingFallback()
        }
    }
    
    private func strippingLocalURIFragment(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmed.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") || lower.hasPrefix("ui://") {
            return trimmed
        }
        let stripped = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(trimmed)
        if lower.hasPrefix("file://") {
            return stripped.replacingOccurrences(of: "#", with: "%23")
        }
        return stripped
    }

    @MainActor
    public func openMarkdownViewer(uri: String, title: String? = nil, forceRefresh: Bool = false) {
        let cleanURI = strippingLocalURIFragment(uri)
        guard !cleanURI.isEmpty else { return }
        
        let unescapedURI = cleanURI.removingPercentEncoding ?? cleanURI
        let pathOnlyURI = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(unescapedURI)
        let rawFileName = (pathOnlyURI as NSString).lastPathComponent
        var fileName = rawFileName.removingPercentEncoding ?? rawFileName
        if fileName.isEmpty || fileName == "/" {
            fileName = "document.md"
        } else {
            let fileExt = (fileName as NSString).pathExtension.lowercased()
            if !fileExt.contains("md") && fileExt != "tex" && fileExt != "latex" {
                fileName = "\(fileName).md"
            }
        }
        
        let isWalkthrough = unescapedURI.lowercased().contains("walkthrough") ||
                            (title?.lowercased().contains("walkthrough") == true)
        let isPlan = !isWalkthrough && (
            unescapedURI.lowercased().contains("implementation_plan") ||
            (title?.lowercased().contains("implementation_plan") == true)
        )
        
        let resolvedTitle: String = {
            if let t = title?.removingPercentEncoding ?? title, !t.isEmpty { return t }
            if isWalkthrough { return "Walkthrough" }
            if isPlan { return "Implementation Plan" }
            if !fileName.isEmpty && fileName != "/" { return fileName }
            return String(localized: "文档详情")
        }()
        
        let isProceedActive = self.canProceed && isPlan
        
        // Prefer proceedArtifactUri only if it's an implementation_plan
        let targetURI: String = {
            if isPlan, let pUri = self.proceedArtifactUri, !pUri.isEmpty {
                return pUri
            }
            return cleanURI
        }()
        
        // Fast-path: Check persistent local disk cache first (unless force refresh requested)
        let cached = (!forceRefresh) ? DocumentCacheManager.shared.getCachedMarkdown(
            for: targetURI,
            fileName: fileName,
            cascadeId: self.cascadeId
        ) : nil
        
        let hasCache = cached != nil
        let initialContent = cached?.response.content ?? ""
        let initialSummary = cached?.response.summary
        let initialProceed = isProceedActive || (cached?.response.requestFeedback == true && self.canProceed)
        let initialFileURL = cached?.fileURL
        let initialTitle: String = {
            if !isWalkthrough && !isPlan, let fn = cached?.response.filename, !fn.isEmpty {
                return fn
            }
            return resolvedTitle
        }()
        
        let viewerId = targetURI + "_\(Date().timeIntervalSince1970)"
        let viewer = MarkdownFileViewerData(
            id: viewerId,
            title: initialTitle,
            uri: targetURI,
            content: initialContent,
            summary: initialSummary,
            isLoading: !hasCache,
            isRefreshing: hasCache,
            errorMessage: nil,
            canProceed: initialProceed,
            cachedFileURL: initialFileURL,
            isCached: hasCache
        )
        self.viewingMarkdownFile = viewer
        
        Task { [weak self] in
            guard let self else { return }
            guard let url = settings.serverURL else {
                if self.viewingMarkdownFile?.id == viewerId {
                    self.viewingMarkdownFile?.isRefreshing = false
                    if !hasCache {
                        self.viewingMarkdownFile?.isLoading = false
                        self.viewingMarkdownFile?.errorMessage = String(localized: "未连接到网关服务器")
                    }
                }
                return
            }
            do {
                let resp = try await apiClient.fetchFileContent(
                    uri: targetURI,
                    cascadeId: self.cascadeId,
                    baseURL: url
                )
                
                // Save persistently to local cache on phone
                let (savedURL, _) = (try? DocumentCacheManager.shared.saveMarkdownToCache(
                    response: resp,
                    for: targetURI,
                    fileName: fileName,
                    cascadeId: self.cascadeId
                )) ?? (initialFileURL ?? DocumentCacheManager.shared.cacheFileURL(for: targetURI, fileName: fileName, cascadeId: self.cascadeId), resp)
                
                if self.viewingMarkdownFile?.id == viewerId {
                    self.viewingMarkdownFile?.content = resp.content
                    self.viewingMarkdownFile?.summary = resp.summary
                    self.viewingMarkdownFile?.isLoading = false
                    self.viewingMarkdownFile?.isRefreshing = false
                    self.viewingMarkdownFile?.isCached = true
                    self.viewingMarkdownFile?.cachedFileURL = savedURL
                    self.viewingMarkdownFile?.errorMessage = nil
                    if !isWalkthrough && !isPlan && !resp.filename.isEmpty {
                        self.viewingMarkdownFile?.title = resp.filename
                    }
                    if resp.requestFeedback == true && self.canProceed {
                        self.viewingMarkdownFile?.canProceed = true
                    }
                }
            } catch {
                if self.viewingMarkdownFile?.id == viewerId {
                    let isBinaryNotPreviewable: Bool = {
                        if case APIError.serverError(let statusCode, let msg) = error {
                            return statusCode == 415 || msg.lowercased().contains("binary_file_not_previewable")
                        }
                        return false
                    }()
                    if isBinaryNotPreviewable,
                       let fallbackURL = URL(string: targetURI),
                       LocalFileLinkRouter.route(url: fallbackURL) != .blockedOrIgnored {
                        let fallbackName = (rawFileName.removingPercentEncoding ?? rawFileName).isEmpty
                            ? resolvedTitle
                            : (rawFileName.removingPercentEncoding ?? rawFileName)
                        self.viewingMarkdownFile = nil
                        self.downloadAndPreviewDocument(uri: targetURI, fileName: fallbackName, isHTML: false)
                        return
                    }
                    self.viewingMarkdownFile?.isRefreshing = false
                    if !hasCache {
                        self.viewingMarkdownFile?.isLoading = false
                        self.viewingMarkdownFile?.errorMessage = String(localized: "加载文档失败: \(error.localizedDescription)")
                    }
                }
            }
        }
    }
    
    @MainActor
    public func prefetchMarkdownArtifact(uri: String) {
        let cleanURI = strippingLocalURIFragment(uri)
        guard !cleanURI.isEmpty, let url = settings.serverURL else { return }
        
        let unescapedURI = cleanURI.removingPercentEncoding ?? cleanURI
        let pathOnlyURI = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(unescapedURI)
        let rawFileName = (pathOnlyURI as NSString).lastPathComponent
        var fileName = rawFileName.removingPercentEncoding ?? rawFileName
        if fileName.isEmpty || fileName == "/" {
            fileName = "document.md"
        } else {
            let fileExt = (fileName as NSString).pathExtension.lowercased()
            if !fileExt.contains("md") && fileExt != "tex" && fileExt != "latex" {
                fileName = "\(fileName).md"
            }
        }
        
        Task { [weak self] in
            guard let self else { return }
            do {
                let resp = try await apiClient.fetchFileContent(
                    uri: cleanURI,
                    cascadeId: self.cascadeId,
                    baseURL: url
                )
                _ = try? DocumentCacheManager.shared.saveMarkdownToCache(
                    response: resp,
                    for: cleanURI,
                    fileName: fileName,
                    cascadeId: self.cascadeId
                )
            } catch {
                // Background prefetch error is non-fatal
            }
        }
    }
    
    @MainActor
    func updateProceedState(canProceed: Bool, artifactUri: String?) {
        let changed = (self.canProceed != canProceed) || (self.proceedArtifactUri != artifactUri)
        if self.canProceed != canProceed {
            self.canProceed = canProceed
        }
        if self.proceedArtifactUri != artifactUri {
            self.proceedArtifactUri = artifactUri
        }
        if changed, canProceed, let uri = artifactUri, !uri.isEmpty {
            self.prefetchMarkdownArtifact(uri: uri)
        }
    }
    
    @MainActor
    public func closeMarkdownViewer() {
        self.viewingMarkdownFile = nil
    }
    
    @MainActor
    public func proceedFromViewer() {
        self.viewingMarkdownFile = nil
        Task { [weak self] in
            await self?.proceedArtifact()
        }
    }
    
    /// Validates that a local path refers to an existing regular file strictly contained within
    /// app-owned preview/staging directories (`antigravity_documents`, `pending_share`, `draft_files`,
    /// or `tmp`). Prevents untrusted Markdown links from previewing arbitrary sandbox or system files.
    private static func validatedSafeLocalPreviewURL(for rawPath: String) -> URL? {
        let trimmed = rawPath.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed.hasPrefix("/") else { return nil }
        let fm = FileManager.default
        let candidate = URL(fileURLWithPath: trimmed).resolvingSymlinksInPath().standardizedFileURL
        var isDir: ObjCBool = false
        guard fm.fileExists(atPath: candidate.path, isDirectory: &isDir), !isDir.boolValue else {
            return nil
        }
        guard (try? candidate.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile) == true else {
            return nil
        }

        var allowedRoots: [URL] = [fm.temporaryDirectory]
        if let caches = fm.urls(for: .cachesDirectory, in: .userDomainMask).first {
            allowedRoots.append(caches.appendingPathComponent("antigravity_documents", isDirectory: true))
            allowedRoots.append(caches.appendingPathComponent("pending_share", isDirectory: true))
        }
        if let appSupport = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first {
            allowedRoots.append(appSupport.appendingPathComponent("draft_files", isDirectory: true))
        }

        let candidatePath = candidate.path
        for root in allowedRoots {
            let resolvedRoot = root.resolvingSymlinksInPath().standardizedFileURL.path
            let prefix = resolvedRoot.hasSuffix("/") ? resolvedRoot : resolvedRoot + "/"
            if candidatePath.hasPrefix(prefix) {
                return candidate
            }
        }
        return nil
    }

    @MainActor
    public func downloadAndPreviewDocument(uri: String, fileName: String, isHTML: Bool) {
        documentDownloadTask?.cancel()
        documentDownloadTask = nil
        activeDocumentDownloadID = nil
        if failedDocumentDownload != nil {
            failedDocumentDownload = nil
            errorMessage = nil
        }
        
        // 0. Fast-path: Only open a local file directly if it is a regular file strictly contained
        // inside trusted app-owned preview/staging directories (prevents untrusted chat links from
        // reading arbitrary local sandbox/system files or intercepting remote host paths like /etc/...).
        let localPath: String = {
            if uri.hasPrefix("file://") {
                return (URL(string: uri)?.path ?? String(uri.dropFirst(7)))
            }
            return uri
        }()
        if let safeLocalURL = Self.validatedSafeLocalPreviewURL(for: localPath) {
            self.isDownloadingDocument = false
            if isHTML {
                self.htmlPreviewTitle = fileName
                self.htmlPreviewURL = safeLocalURL
            } else {
                self.quickLookTitle = fileName
                self.quickLookURL = safeLocalURL
            }
            return
        }
        
        // 1. Check persistent local cache (used for conditional ETag revalidation & offline fallback)
        let cachedEntry = DocumentCacheManager.shared.getCachedDocument(
            for: uri,
            fileName: fileName,
            cascadeId: self.cascadeId
        )

        guard let url = self.settings.serverURL else {
            self.isDownloadingDocument = false
            if let cachedEntry {
                if isHTML {
                    self.htmlPreviewTitle = cachedEntry.fileName ?? fileName
                    self.htmlPreviewURL = cachedEntry.url
                } else {
                    self.quickLookTitle = cachedEntry.fileName ?? fileName
                    self.quickLookURL = cachedEntry.url
                }
            } else {
                self.errorMessage = String(localized: "未连接到网关服务器")
            }
            return
        }

        let downloadID = UUID()
        self.activeDocumentDownloadID = downloadID
        self.downloadingDocumentName = fileName
        self.downloadProgress = 0.0
        self.downloadBytesWritten = 0
        self.downloadBytesTotal = 0
        // Cold cache shows the download sheet immediately; warm cache delays it briefly so fast 304
        // revalidation opens directly without flashing a progress overlay.
        self.isDownloadingDocument = (cachedEntry == nil)
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        let targetCascadeId = self.cascadeId
        let client = self.apiClient
        let revealOverlayTask: Task<Void, Never>? = cachedEntry == nil ? nil : Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 250_000_000)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == startEpoch,
                  let self,
                  self.activeDocumentDownloadID == downloadID else { return }
            if !self.isDownloadingDocument {
                self.isDownloadingDocument = true
            }
        }

        documentDownloadTask = Task { [weak self] in
            defer {
                revealOverlayTask?.cancel()
                if let self, self.activeDocumentDownloadID == downloadID {
                    self.activeDocumentDownloadID = nil
                    self.documentDownloadTask = nil
                    self.isDownloadingDocument = false
                }
            }

            do {
                let (localURL, resolvedName) = try await client.downloadFile(
                    uri: uri,
                    cascadeId: targetCascadeId,
                    baseURL: url,
                    revalidateCache: true
                ) { [weak self] progress, written, total in
                    Task { @MainActor [weak self] in
                        guard GatewayRuntimeState.shared.epoch == startEpoch,
                              let self,
                              self.activeDocumentDownloadID == downloadID else { return }
                        if !self.isDownloadingDocument && written > 0 {
                            self.isDownloadingDocument = true
                        }
                        guard self.isDownloadingDocument else { return }
                        // 单调递增保护：防止 Task 在 MainActor 调度乱序时出现进度倒退跳变
                        guard written >= self.downloadBytesWritten || total != self.downloadBytesTotal else { return }
                        self.downloadProgress = max(self.downloadProgress, progress)
                        self.downloadBytesWritten = written
                        self.downloadBytesTotal = total
                    }
                }
                
                guard !Task.isCancelled,
                      GatewayRuntimeState.shared.epoch == startEpoch,
                      let self,
                      self.activeDocumentDownloadID == downloadID else { return }
                self.activeDocumentDownloadID = nil
                self.documentDownloadTask = nil
                self.failedDocumentDownload = nil
                revealOverlayTask?.cancel()
                
                withAnimation(.easeInOut(duration: 0.15)) {
                    self.isDownloadingDocument = false
                }
                
                if isHTML {
                    self.htmlPreviewTitle = resolvedName
                    self.htmlPreviewURL = localURL
                } else {
                    self.quickLookTitle = resolvedName
                    self.quickLookURL = localURL
                }
            } catch {
                guard !Task.isCancelled,
                      GatewayRuntimeState.shared.epoch == startEpoch,
                      let self,
                      self.activeDocumentDownloadID == downloadID else { return }
                self.activeDocumentDownloadID = nil
                self.documentDownloadTask = nil
                revealOverlayTask?.cancel()
                self.isDownloadingDocument = false
                self.failedDocumentDownload = FailedDocumentDownload(uri: uri, fileName: fileName, isHTML: isHTML)
                self.errorMessage = String(localized: "下载文档失败: \(error.localizedDescription)")
            }
        }
    }
    
    @MainActor
    public func cancelDocumentDownload() {
        activeDocumentDownloadID = nil
        documentDownloadTask?.cancel()
        documentDownloadTask = nil
        failedDocumentDownload = nil
        withAnimation(.easeInOut(duration: 0.15)) {
            self.isDownloadingDocument = false
        }
    }

    @MainActor
    public func retryFailedDocumentDownload() {
        guard let failed = failedDocumentDownload else { return }
        failedDocumentDownload = nil
        errorMessage = nil
        downloadAndPreviewDocument(uri: failed.uri, fileName: failed.fileName, isHTML: failed.isHTML)
    }
    
    @MainActor
    public func closeQuickLook() {
        self.quickLookURL = nil
    }
    
    @MainActor
    public func closeHTMLPreview() {
        self.htmlPreviewURL = nil
    }

    @MainActor
    public func openWeChatArchive(uri: String, fileName: String) {
        self.weChatArchiveItem = WeChatArchiveSessionItem(uri: uri, fileName: fileName)
    }

    @MainActor
    public func closeWeChatArchive() {
        self.weChatArchiveItem = nil
    }


    
    @MainActor
    public func checkAndRefreshTitle() async {
        let targetCascadeId = self.cascadeId
        guard !targetCascadeId.isEmpty, let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            if let title = try await apiClient.fetchConversationTitle(cascadeId: targetCascadeId, baseURL: url),
               GatewayRuntimeState.shared.epoch == startEpoch,
               self.cascadeId == targetCascadeId,
               !title.isEmpty, title != "未命名会话", title != self.currentTitle {
                withAnimation(.easeInOut(duration: 0.25)) {
                    self.currentTitle = title
                }
                self.cacheManager.updateConversationTitle(cascadeId: targetCascadeId, newTitle: title)
                self.syncLiveActivity()
            }
        } catch {
            // Background title poll failure can be silently ignored
        }
    }
    
    @MainActor
    public func cancelTask() async {
        guard !cascadeId.isEmpty, let url = settings.serverURL else { return }
        
        UIImpactFeedbackGenerator(style: .heavy).impactOccurred()
        lastUserCancelledAt = Date()
        currentTurnHadRemoteApproval = false
        AppReviewManager.shared.recordFriction()
        isAwaitingResponse = false
        awaitingResponseSince = nil
        isRunning = false
        canProceed = false
        // If an optimistic send is still displaying a `.sending` spinner when the user stops the turn,
        // transition its receipt to `.confirming` so the UI never leaves a stuck spinner next to an idle bar.
        if let optId = self.pendingOptimisticMessageId {
            let optMsg = self.messages.first(where: { $0.id == optId })
                ?? PendingOptimisticSendStore.shared.activeRecord(for: cascadeId)?.message
            let currentStatus = optMsg.flatMap { self.deliveryStatus(for: $0) }
            if currentStatus == .sending {
                PendingOptimisticSendStore.shared.markConfirming(cascadeId: cascadeId, messageId: optId)
                if let optMsg {
                    self.setMessageDeliveryStatus(.confirming, forKeys: self.deliveryKeys(for: optMsg))
                } else {
                    self.setMessageDeliveryStatus(.confirming, forKeys: [optId])
                }
            }
        }
        // Only stop turn-blocking tasks; standing daemons (IsDaemon=true) stay alive and remain in the overlay.
        let hasDaemon = self.runningTasks.contains(where: { $0.isDaemon == true })
        let tasksToStop = self.runningTasks.blockingTasks
        withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
            self.runningTasks = self.runningTasks.filter { !$0.blocksTurn }
        }
        stopPollingFallback()
        
        do {
            try await apiClient.cancelTask(cascadeId: cascadeId, killBackgroundTasks: !hasDaemon, baseURL: url)
            for task in tasksToStop {
                try? await apiClient.stopTask(cascadeId: cascadeId, stepIndex: task.stepIndex, taskId: task.id, baseURL: url)
            }
            if settings.enableLiveActivities {
                activityManager.endActivity(for: cascadeId, finalStatus: "CANCELLED")
            }
            await loadMessages(isBackgroundPoll: true)
        } catch {
            errorMessage = String(localized: "取消任务失败: \(error.localizedDescription)")
        }
    }
    
}
