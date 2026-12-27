import Foundation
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
        guard !cascadeId.isEmpty, !isDraftConversation, let baseURL = settings.serverURL else { return }
        if let resp = try? await apiClient.fetchScheduledPrompts(cascadeId: cascadeId, baseURL: baseURL) {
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

    private static func parseScheduledISO8601(_ raw: String) -> Date? {
        let f1 = ISO8601DateFormatter()
        f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = f1.date(from: raw) { return d }
        let f2 = ISO8601DateFormatter()
        f2.formatOptions = [.withInternetDateTime]
        return f2.date(from: raw)
    }

    /// Creates a scheduled prompt from the full-screen schedule view (carrying current composer attachments/context).
    public func schedulePrompt(
        text: String,
        deliverAt: Date,
        triggerKind: String,
        modelID: String,
        modelDisplayName: String,
        fromComposerDraft: Bool
    ) async -> String? {
        guard !cascadeId.isEmpty, !isDraftConversation else {
            return String(localized: "请先进入一个已有对话后再设置定时发送")
        }
        guard let baseURL = settings.serverURL else {
            return String(localized: "未连接到网关，请先完成配对")
        }

        let deliverAtMs = Int64(deliverAt.timeIntervalSince1970 * 1000.0)
        let uploadedAttachmentIDs: [String] = fromComposerDraft
            ? selectedFiles.compactMap { $0.attachmentId }
            : []
        let draftImages: [Data] = fromComposerDraft ? selectedImageData : []
        let ctxItems: [ContextMentionItem] = fromComposerDraft ? selectedContextItems : []
        let slashCmds: [SlashCommandOption] = fromComposerDraft ? selectedSlashCommands : []
        let draftScope: String? = fromComposerDraft ? "conv:\(cascadeId)" : nil

        do {
            let created = try await apiClient.createScheduledPrompt(
                cascadeId: cascadeId,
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
                baseURL: baseURL
            )

            // Upsert sorted into local list immediately for zero-latency feedback.
            var next = self.scheduledMessages.filter { $0.id != created.id }
            next.append(created)
            next.sort(by: Self.scheduledSortOrder)
            withAnimation(.easeInOut(duration: 0.18)) {
                self.scheduledMessages = next
            }

            if fromComposerDraft {
                clearCurrentDraftForSubmission()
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
        guard !cascadeId.isEmpty, let baseURL = settings.serverURL else {
            return String(localized: "未连接到网关，请先完成配对")
        }
        let deliverAtMs = Int64(deliverAt.timeIntervalSince1970 * 1000.0)
        do {
            let updated = try await apiClient.updateScheduledPrompt(
                id: id,
                cascadeId: cascadeId,
                text: text,
                deliverAtMs: deliverAtMs,
                triggerKind: triggerKind,
                model: modelID,
                targetModelName: modelDisplayName,
                baseURL: baseURL
            )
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
        guard !cascadeId.isEmpty, let baseURL = settings.serverURL else { return }
        let backup = self.scheduledMessages
        withAnimation(.easeInOut(duration: 0.18)) {
            self.scheduledMessages.removeAll { $0.id == item.id }
        }
        do {
            try await apiClient.sendScheduledPromptNow(id: item.id, cascadeId: cascadeId, baseURL: baseURL)
            await loadMessages(isBackgroundPoll: true)
        } catch {
            self.scheduledMessages = backup
            self.errorMessage = error.localizedDescription
            await refreshScheduledMessages()
        }
    }

    /// Cancels and deletes a scheduled item.
    public func deleteScheduledPrompt(_ item: ScheduledPromptItem) async {
        guard !cascadeId.isEmpty, let baseURL = settings.serverURL else { return }
        let backup = self.scheduledMessages
        withAnimation(.easeInOut(duration: 0.18)) {
            self.scheduledMessages.removeAll { $0.id == item.id }
        }
        do {
            try await apiClient.deleteScheduledPrompt(id: item.id, cascadeId: cascadeId, baseURL: baseURL)
        } catch {
            self.scheduledMessages = backup
            self.errorMessage = error.localizedDescription
        }
    }

    private static func scheduledSortOrder(_ a: ScheduledPromptItem, _ b: ScheduledPromptItem) -> Bool {
        if a.isError != b.isError { return a.isError }
        if a.deliverAtMs != b.deliverAtMs { return a.deliverAtMs < b.deliverAtMs }
        return a.createdAtMs < b.createdAtMs
    }
}
