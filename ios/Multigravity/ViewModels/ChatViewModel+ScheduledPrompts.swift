import Foundation
import os
import SwiftUI

extension ChatViewModel {
    /// Syncs server-provided scheduled prompts into observable state without disturbing unrelated chat error state.
    public func syncScheduledMessages(_ incoming: [ScheduledPromptItem]?) {
        guard let incoming else { return }
        if self.scheduledMessages != incoming {
            withAnimation(.easeInOut(duration: 0.18)) {
                self.scheduledMessages = incoming
            }
        }
    }

    public func refreshScheduledMessages() async {
        let targetCid = cascadeId
        guard !targetCid.isEmpty, !isDraftConversation, let baseURL = settings.serverURL else { return }
        if let resp = try? await apiClient.fetchScheduledPrompts(cascadeId: targetCid, baseURL: baseURL),
           self.cascadeId == targetCid {
            syncScheduledMessages(resp.items)
        }
    }

    /// Resolves the next 5h quota reset timestamp (+60s safety buffer) matching the given model ID.
    public func resolveNextFiveHourReset(forModelID modelID: String) async -> (date: Date, poolLabel: String)? {
        guard let baseURL = settings.serverURL else { return nil }
        guard let resp = try? await apiClient.fetchCockpitQuotas(baseURL: baseURL),
              let account = resp.currentAccount else {
            return nil
        }
        let lower = modelID.lowercased()
        let isClaudeOr3P = lower.contains("claude") || lower.contains("sonnet") || lower.contains("opus") || lower.contains("haiku") || lower.contains("gpt")
        let bucket = isClaudeOr3P ? account.claude5h : account.gemini5h
        let poolLabel = isClaudeOr3P ? "Claude 5h" : "Gemini 5h"
        guard let rawReset = bucket?.resetTime?.trimmingCharacters(in: .whitespacesAndNewlines),
              !rawReset.isEmpty,
              let parsed = Self.parseScheduledISO8601(rawReset) else {
            return nil
        }
        let target = parsed.addingTimeInterval(60)
        guard target.timeIntervalSinceReferenceDate > Date().addingTimeInterval(60).timeIntervalSinceReferenceDate else {
            return nil
        }
        return (target, poolLabel)
    }

    private nonisolated struct ScheduledISOFormatters: @unchecked Sendable {
        let withFrac: ISO8601DateFormatter
        let plain: ISO8601DateFormatter
        init() {
            let f1 = ISO8601DateFormatter()
            f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFrac = f1
            let f2 = ISO8601DateFormatter()
            f2.formatOptions = [.withInternetDateTime]
            self.plain = f2
        }
    }

    private nonisolated static let scheduledISOFormattersLock = OSAllocatedUnfairLock(initialState: ScheduledISOFormatters())

    private static func parseScheduledISO8601(_ raw: String) -> Date? {
        scheduledISOFormattersLock.withLock { fmts in
            fmts.withFrac.date(from: raw) ?? fmts.plain.date(from: raw)
        }
    }

    /// Creates a scheduled prompt from the full-screen schedule view (supporting both existing conversations
    /// and new/fresh standalone or project-scoped chats, carrying current composer attachments/context).
    public func schedulePrompt(
        text: String,
        deliverAt: Date,
        triggerKind: String,
        modelID: String,
        modelDisplayName: String,
        fromComposerDraft: Bool
    ) async -> String? {
        guard ScheduledPromptAccessPolicy.canCreateScheduledPrompt(isSubagentSession: isSubagentSession) else {
            return String(localized: "请先进入一个已有对话后再设置定时发送")
        }
        guard let baseURL = settings.serverURL else {
            return String(localized: "未连接到网关，请先完成配对")
        }

        let isNewChat = isDraftConversation
        let project = draftProject ?? draftSession?.project ?? ProjectItem.pureChat
        let isPure = project.isPureChat
        let targetProjectId: String? = isNewChat
            ? (isPure ? "outside-of-project" : (project.rawId ?? (project.id != project.uri ? project.id : nil)))
            : nil
        let targetWorkspaceUri: String? = isNewChat ? (isPure ? "" : project.uri) : nil
        let capturedDraftPermMode = isNewChat ? self.localDraftPermissionMode : nil

        let deliverAtMs = Int64(deliverAt.timeIntervalSince1970 * 1000.0)
        let uploadedAttachmentIDs: [String] = fromComposerDraft
            ? selectedFiles.compactMap { $0.attachmentId }
            : []
        let draftImages: [Data] = fromComposerDraft ? selectedImageData : []
        let ctxItems: [ContextMentionItem] = fromComposerDraft ? selectedContextItems : []
        let slashCmds: [SlashCommandOption] = fromComposerDraft ? selectedSlashCommands : []
        let draftScope: String? = fromComposerDraft
            ? (isNewChat ? RoamingDraftSyncManager.scopeKey(forLocalKey: self.draftKey) : "conv:\(cascadeId)")
            : nil

        do {
            let created = try await apiClient.createScheduledPrompt(
                cascadeId: isNewChat ? "" : cascadeId,
                deliverAtMs: deliverAtMs,
                triggerKind: triggerKind,
                text: text,
                model: modelID.isEmpty ? activeModel : modelID,
                targetModelName: modelDisplayName.isEmpty ? activeModelDisplayName : modelDisplayName,
                images: draftImages,
                attachmentIds: uploadedAttachmentIDs,
                contextItems: ctxItems,
                slashCommands: slashCmds,
                draftScopeKey: draftScope,
                createNew: isNewChat,
                workspaceUri: targetWorkspaceUri,
                projectId: targetProjectId,
                cloud: isNewChat ? project.isCloud : false,
                backend: isNewChat ? project.backend : nil,
                baseURL: baseURL
            )

            let materializedCascadeId = created.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
            if isNewChat, !materializedCascadeId.isEmpty {
                if let draftPerm = capturedDraftPermMode, !draftPerm.isEmpty {
                    if let updatedPerm = try? await apiClient.updateCascadePermissionPreset(
                        cascadeId: materializedCascadeId,
                        mode: draftPerm,
                        baseURL: baseURL
                    ) {
                        self.permissionState = updatedPerm
                        self.localDraftPermissionMode = nil
                    }
                }
                if fromComposerDraft {
                    clearCurrentDraftForSubmission()
                }
                bindVoiceCascadeId(materializedCascadeId, project: project)
                let trimmedPreview = text.trimmingCharacters(in: .whitespacesAndNewlines)
                let fallbackTitle: String
                if !trimmedPreview.isEmpty {
                    fallbackTitle = trimmedPreview.count > 48
                        ? String(trimmedPreview.prefix(45)) + "..."
                        : trimmedPreview
                } else {
                    fallbackTitle = isPure
                        ? (project.isCloud ? String(localized: "云端对话") : String(localized: "新对话"))
                        : project.name
                }
                self.currentTitle = fallbackTitle
                let scheduledConv = ConversationItem(
                    id: materializedCascadeId,
                    title: fallbackTitle,
                    status: .idle,
                    stepCount: 0,
                    workspaceName: isPure ? "Chat" : project.name,
                    isCloud: project.isCloud,
                    lastModified: Date(),
                    scheduledCount: 1,
                    scheduledNextAtMs: created.deliverAtMs
                )
                self.cacheManager.upsertConversation(scheduledConv)
            } else if fromComposerDraft {
                clearCurrentDraftForSubmission()
            }

            // Upsert sorted into local list immediately for zero-latency feedback.
            var next = self.scheduledMessages.filter { $0.id != created.id }
            next.append(created)
            next.sort(by: Self.scheduledSortOrder)
            withAnimation(.easeInOut(duration: 0.18)) {
                self.scheduledMessages = next
            }
            return nil
        } catch {
            return error.localizedDescription
        }
    }

    /// Updates/reschedules an existing scheduled/missed/failed prompt.
    public func updateScheduledPrompt(
        id: String,
        text: String,
        deliverAt: Date,
        triggerKind: String,
        modelID: String,
        modelDisplayName: String
    ) async -> String? {
        let targetCid = cascadeId
        guard !targetCid.isEmpty, let baseURL = settings.serverURL else {
            return String(localized: "未连接到网关，请先完成配对")
        }
        let deliverAtMs = Int64(deliverAt.timeIntervalSince1970 * 1000.0)
        do {
            let updated = try await apiClient.updateScheduledPrompt(
                id: id,
                cascadeId: targetCid,
                text: text,
                deliverAtMs: deliverAtMs,
                triggerKind: triggerKind,
                model: modelID,
                targetModelName: modelDisplayName,
                baseURL: baseURL
            )
            guard self.cascadeId == targetCid else { return nil }
            var next = self.scheduledMessages.filter { $0.id != updated.id }
            next.append(updated)
            next.sort(by: Self.scheduledSortOrder)
            withAnimation(.easeInOut(duration: 0.18)) {
                self.scheduledMessages = next
            }
            return nil
        } catch {
            return error.localizedDescription
        }
    }

    /// Sends a scheduled/missed/failed item immediately.
    public func sendScheduledPromptNow(_ item: ScheduledPromptItem) async {
        let targetCid = cascadeId
        guard !targetCid.isEmpty, let baseURL = settings.serverURL else { return }
        withAnimation(.easeInOut(duration: 0.18)) {
            self.scheduledMessages.removeAll { $0.id == item.id }
        }
        do {
            let resolvedCid = try await apiClient.sendScheduledPromptNow(id: item.id, cascadeId: targetCid, baseURL: baseURL)
            guard self.cascadeId == targetCid else { return }
            if let nextCid = resolvedCid?.trimmingCharacters(in: .whitespacesAndNewlines),
               !nextCid.isEmpty,
               nextCid != self.cascadeId {
                self.cascadeId = nextCid
                connectStream()
            }
            await loadMessages(isBackgroundPoll: true)
        } catch {
            guard self.cascadeId == targetCid else { return }
            if !self.scheduledMessages.contains(where: { $0.id == item.id }) {
                var restored = self.scheduledMessages
                restored.append(item)
                restored.sort(by: Self.scheduledSortOrder)
                withAnimation(.easeInOut(duration: 0.18)) {
                    self.scheduledMessages = restored
                }
            }
            self.errorMessage = error.localizedDescription
            await refreshScheduledMessages()
        }
    }

    /// Cancels and deletes a scheduled item.
    public func deleteScheduledPrompt(_ item: ScheduledPromptItem) async {
        let targetCid = cascadeId
        guard !targetCid.isEmpty, let baseURL = settings.serverURL else { return }
        withAnimation(.easeInOut(duration: 0.18)) {
            self.scheduledMessages.removeAll { $0.id == item.id }
        }
        do {
            try await apiClient.deleteScheduledPrompt(id: item.id, cascadeId: targetCid, baseURL: baseURL)
        } catch {
            guard self.cascadeId == targetCid else { return }
            if !self.scheduledMessages.contains(where: { $0.id == item.id }) {
                var restored = self.scheduledMessages
                restored.append(item)
                restored.sort(by: Self.scheduledSortOrder)
                withAnimation(.easeInOut(duration: 0.18)) {
                    self.scheduledMessages = restored
                }
            }
            self.errorMessage = error.localizedDescription
        }
    }

    private static func scheduledSortOrder(_ a: ScheduledPromptItem, _ b: ScheduledPromptItem) -> Bool {
        if a.isError != b.isError { return a.isError }
        if a.deliverAtMs != b.deliverAtMs { return a.deliverAtMs < b.deliverAtMs }
        return a.createdAtMs < b.createdAtMs
    }
}
