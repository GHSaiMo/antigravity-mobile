import ActivityKit
import Foundation
import Observation
import QuartzCore
import SwiftUI

extension ConversationListViewModel {
    @MainActor
    public func upsertConversation(_ item: ConversationItem) {
        guard !item.isSubagent && !item.isDraft && !pendingDeleteCascadeIDs.contains(item.id) && recentlyDeletedIDs[item.id] == nil else { return }
        var resolved = item.withPinned(cacheManager.isPinned(cascadeId: item.id))
        if let pending = pendingArchiveStates[resolved.id], resolved.isArchived != pending.archived {
            resolved = resolved.withArchived(pending.archived)
        }
        var updated = conversations
        if let idx = updated.firstIndex(where: { $0.id == resolved.id }) {
            updated[idx] = resolved
        } else {
            updated.append(resolved)
        }
        let sorted = sortItems(updated)
        markReorderedNow()
        updateConversationsWithAnimation(sorted)
    }
    
    func applyPinOverrides(_ items: [ConversationItem]) -> [ConversationItem] {
        guard !pendingPinStates.isEmpty else { return items }
        let now = Date()
        pendingPinStates = pendingPinStates.filter { $0.value.expiresAt > now }
        guard !pendingPinStates.isEmpty else { return items }
        return items.map { item in
            if let override = pendingPinStates[item.id] {
                if item.isPinned == override.pinned {
                    return item
                }
                cacheManager.setPinned(cascadeId: item.id, pinned: override.pinned)
                return item.withPinned(override.pinned)
            }
            return item
        }
    }

    @MainActor
    public func togglePin(item: ConversationItem) {
        guard !item.isSideQuestion else { return }
        let newPinned = cacheManager.togglePin(cascadeId: item.id)
        pendingPinStates[item.id] = (pinned: newPinned, expiresAt: Date().addingTimeInterval(4.0))
        pinnedConversationOrder.removeAll { $0 == item.id }
        if newPinned {
            pinnedConversationOrder.insert(item.id, at: 0)
        }
        savePinnedConversationOrder(syncRemote: true)
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withPinned(newPinned)
            let sorted = sortItems(updated)
            markReorderedNow()
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }
        
        guard let url = settings.serverURL, settings.isPaired else { return }
        Task {
            try? await apiClient.setConversationPinned(cascadeId: item.id, pinned: newPinned, baseURL: url)
        }
    }

    func applyMuteOverrides(_ items: [ConversationItem]) -> [ConversationItem] {
        guard !pendingMuteStates.isEmpty else { return items }
        let now = Date()
        pendingMuteStates = pendingMuteStates.filter { $0.value.expiresAt > now }
        guard !pendingMuteStates.isEmpty else { return items }
        return items.map { item in
            if let override = pendingMuteStates[item.id] {
                if item.isMuted == override.muted {
                    return item
                }
                return item.withMuted(override.muted)
            }
            return item
        }
    }

    @MainActor
    public func toggleMute(item: ConversationItem) {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let newMuted = !item.isMuted
        let token = UUID()
        pendingMuteStates[item.id] = (muted: newMuted, token: token, expiresAt: Date().addingTimeInterval(4.0))
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withMuted(newMuted)
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = updated
            }
            cacheManager.saveConversations(updated.filter { !$0.isDraft && !$0.isSubagent })
        }
        guard !settings.isDemoMode, let url = settings.serverURL, settings.isPaired else {
            pendingMuteStates.removeValue(forKey: item.id)
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        Task {
            do {
                try await apiClient.setConversationMuted(cascadeId: item.id, muted: newMuted, baseURL: url)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingMuteStates[item.id]?.token == token {
                    self.pendingMuteStates[item.id] = (muted: newMuted, token: token, expiresAt: Date().addingTimeInterval(2.0))
                }
            } catch {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingMuteStates[item.id]?.token == token {
                    self.pendingMuteStates.removeValue(forKey: item.id)
                    if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
                        var reverted = self.conversations
                        reverted[idx] = reverted[idx].withMuted(!newMuted)
                        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                            self.conversations = reverted
                        }
                        self.cacheManager.saveConversations(reverted.filter { !$0.isDraft && !$0.isSubagent })
                    }
                }
            }
        }
    }

    @MainActor
    public func toggleStar(item: ConversationItem) {
        guard !item.isDraft else { return }
        let newStarred = !item.isStarred
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            updated[idx] = updated[idx].withStarred(newStarred)
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = updated
            }
            cacheManager.saveConversations(updated.filter { !$0.isDraft && !$0.isSubagent })
        }
        guard let url = settings.gatewayURL ?? settings.serverURL, settings.isPaired else { return }
        Task {
            try? await apiClient.setConversationStarred(cascadeId: item.id, starred: newStarred, baseURL: url)
        }
    }

    @MainActor
    public func loadArchivedProjects() async {
        guard let url = settings.serverURL, settings.isPaired else { return }
        isLoadingArchivedProjects = true
        defer { isLoadingArchivedProjects = false }
        if let fetched = try? await apiClient.fetchArchivedProjects(baseURL: url) {
            self.archivedProjects = fetched
        }
    }

    @MainActor
    public func setProjectArchived(projectId: String, archived: Bool) async -> Bool {
        let cleanId = projectId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanId.isEmpty, cleanId != "outside-of-project" else { return false }
        guard let url = settings.serverURL, settings.isPaired else { return false }
        do {
            try await apiClient.setProjectArchived(projectId: cleanId, archived: archived, baseURL: url)
            if archived {
                await loadArchivedProjects()
            } else {
                archivedProjects.removeAll { $0.rawId == cleanId || $0.id == cleanId }
            }
            _ = await ProjectCacheManager.shared.fetchAndCacheProjects()
            await fetchConversations(isBackgroundPoll: false)
            return true
        } catch {
            return false
        }
    }

    @MainActor
    public func moveConversationToProject(item: ConversationItem, targetProjectId: String) async -> Bool {
        guard !item.isDraft && !item.isSideQuestion else { return false }
        guard let url = settings.serverURL, settings.isPaired else { return false }
        do {
            try await apiClient.moveConversationToProject(cascadeId: item.id, projectId: targetProjectId, baseURL: url)
            await fetchConversations(isBackgroundPoll: false)
            return true
        } catch {
            return false
        }
    }

    @MainActor
    public func toggleArchive(item: ConversationItem) {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let willArchive = !item.isArchived
        if willArchive {
            ActivityManager.shared.endActivity(for: item.id, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
            PushNotificationManager.shared.clearDeliveredNotifications(for: item.id, approvalOnly: false)
        }
        let token = UUID()
        pendingArchiveStates[item.id] = (archived: willArchive, token: token)
        recentlyArchivedStates.removeValue(forKey: item.id)

        // Snapshot full state before optimistic mutations so rollback on remote failure restores cleanly.
        let prevConversations = self.conversations
        let prevArchivedPageItems = self.archivedPageItems
        let prevServerArchivedCount = self.serverArchivedCount

        // Update paginated archived store + server count optimistically when active/archive separation is enabled.
        if let currentServerCount = serverArchivedCount {
            serverArchivedCount = max(0, currentServerCount + (willArchive ? 1 : -1))
        }
        if willArchive {
            archivedPageItems.removeAll(where: { $0.id == item.id })
            if serverArchivedCount != nil {
                archivedPageItems.insert(item.withArchived(true), at: 0)
            }
        } else {
            archivedPageItems.removeAll(where: { $0.id == item.id })
        }

        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            var updated = conversations
            if serverArchivedCount != nil && willArchive {
                updated.remove(at: idx)
            } else {
                updated[idx] = updated[idx].withArchived(willArchive)
            }
            let sorted = sortItems(updated)
            markReorderedNow()

            let archiveDeletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
            let remainingArchived = (serverArchivedCount != nil)
                ? !archivedPageItems.isEmpty
                : sorted.contains(where: {
                    !$0.isSubagent &&
                    $0.isArchived &&
                    !self.pendingDeleteCascadeIDs.contains($0.id) &&
                    self.recentlyDeletedIDs[$0.id] == nil &&
                    !archiveDeletedIDs.contains($0.id)
                })
            let shouldAutoExitArchive = !willArchive
                && self.selectedWorkspaceFilter == .archived
                && !remainingArchived
                && (serverArchivedCount ?? 0) == 0

            cancelArchiveAutoExit()
            if shouldAutoExitArchive {
                self.isAutoExitingArchive = true
            }

            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }

            if shouldAutoExitArchive {
                archiveAutoExitTask = Task { @MainActor [weak self] in
                    try? await Task.sleep(for: .milliseconds(320))
                    guard let self, !Task.isCancelled else { return }
                    guard self.selectedWorkspaceFilter == .archived && self.archivedConversations.isEmpty else {
                        self.cancelArchiveAutoExit()
                        return
                    }
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.isAutoExitingArchive = false
                        self.selectedWorkspaceFilter = nil
                    }
                }
            }

            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        } else if !willArchive {
            // Unarchived from paginated archive view (not yet present in active `conversations`).
            var updated = conversations
            updated.append(item.withArchived(false))
            let sorted = sortItems(updated)
            markReorderedNow()
            let shouldAutoExitArchive = self.selectedWorkspaceFilter == .archived
                && self.archivedConversations.isEmpty
                && (serverArchivedCount ?? 0) == 0
            cancelArchiveAutoExit()
            if shouldAutoExitArchive {
                self.isAutoExitingArchive = true
            }
            withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                self.conversations = sorted
            }
            if shouldAutoExitArchive {
                archiveAutoExitTask = Task { @MainActor [weak self] in
                    try? await Task.sleep(for: .milliseconds(320))
                    guard let self, !Task.isCancelled else { return }
                    guard self.selectedWorkspaceFilter == .archived && self.archivedConversations.isEmpty else {
                        self.cancelArchiveAutoExit()
                        return
                    }
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.isAutoExitingArchive = false
                        self.selectedWorkspaceFilter = nil
                    }
                }
            }
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }

        guard let url = settings.serverURL, settings.isPaired else {
            pendingArchiveStates.removeValue(forKey: item.id)
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        Task {
            do {
                try await apiClient.setConversationArchived(cascadeId: item.id, archived: willArchive, baseURL: url)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingArchiveStates[item.id]?.token == token {
                    self.pendingArchiveStates.removeValue(forKey: item.id)
                    self.recentlyArchivedStates[item.id] = (archived: willArchive, settledAt: Date())
                }
            } catch {
                // Revert optimistic state if remote update fails (only if still on the same gateway)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if self.pendingArchiveStates[item.id]?.token == token {
                    self.pendingArchiveStates.removeValue(forKey: item.id)
                    self.recentlyArchivedStates.removeValue(forKey: item.id)
                    self.cancelArchiveAutoExit()
                    self.archivedPageItems = prevArchivedPageItems
                    self.serverArchivedCount = prevServerArchivedCount
                    self.markReorderedNow()
                    withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
                        self.conversations = prevConversations
                    }
                    self.cacheManager.saveConversations(prevConversations.filter { !$0.isDraft && !$0.isSubagent })
                }
            }
        }
    }
    
    @MainActor
    public func deleteCascadeImpact(for item: ConversationItem) -> ConversationDeleteCascadeImpact {
        guard !item.isDraft else { return .none }
        let nodes = self.conversations.map {
            ConversationDeleteCascadeNode(
                id: $0.id,
                isSideQuestion: $0.isSideQuestion,
                branchParentId: $0.branchParentId,
                isWorking: $0.isWorking
            )
        }
        return ConversationDeleteCascadePolicy.impact(for: item.id, in: nodes)
    }

    @MainActor
    public func deleteConversation(item: ConversationItem) async {
        if item.isDraft {
            RoamingDraftSyncManager.shared.deleteRemoteDraft(localKey: item.id, reason: "deleted")
            cacheManager.deleteLocalDraftSession(id: item.id)
            cacheManager.clearDraft(key: item.id)
            self.conversations.removeAll(where: { $0.id == item.id })
            NotificationCenter.default.post(name: .conversationDraftDeleted, object: item.id)
            return
        }
        let descendantIds = deleteCascadeImpact(for: item).descendantIds
        let removedIDs = [item.id] + descendantIds
        let removedSet = Set(removedIDs)
        let hadConversationDraftByID = Dictionary(
            uniqueKeysWithValues: removedIDs.map { ($0, cacheManager.hasDraft(for: $0)) }
        )
        
        guard let url = settings.serverURL else {
            self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            return
        }
        
        // Immediately record tombstones for the target and its cascade-deleted /btw side branches
        // to prevent polling/concurrent responses from reviving them during the RPC.
        let now = Date()
        let prevRecentlyDeleted = Dictionary(
            uniqueKeysWithValues: removedIDs.compactMap { id in
                recentlyDeletedIDs[id].map { (id, $0) }
            }
        )
        for id in removedIDs {
            pendingDeleteCascadeIDs.insert(id)
            recentlyDeletedIDs[id] = now
        }
        
        let originalConversations = self.conversations
        let originalArchivedPageItems = self.archivedPageItems
        let originalServerArchivedCount = self.serverArchivedCount
        // Optimistic UI removal
        self.conversations.removeAll(where: { removedSet.contains($0.id) })
        if item.isArchived {
            self.archivedPageItems.removeAll(where: { removedSet.contains($0.id) })
            if let cnt = self.serverArchivedCount {
                self.serverArchivedCount = max(0, cnt - 1)
            }
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            try await apiClient.deleteConversation(cascadeId: item.id, baseURL: url)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Succeeded: commit local tombstone/cache cleanup only after remote deletion succeeds
            // so failed deletes don't hide the conversation for deletedTombstoneTTL or wipe local draft/pin.
            for id in removedIDs {
                self.pendingDeleteCascadeIDs.remove(id)
                self.cacheManager.deleteConversation(cascadeId: id)
                if ActivityManager.shared.hasActiveActivity(for: id) {
                    ActivityManager.shared.endActivity(for: id, finalStatus: "CANCELLED")
                }
                if hadConversationDraftByID[id] == true {
                    RoamingDraftSyncManager.shared.deleteRemoteDraft(localKey: id, reason: "deleted")
                }
            }
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Revert on failure
            for id in removedIDs {
                self.pendingDeleteCascadeIDs.remove(id)
                if let prev = prevRecentlyDeleted[id] {
                    self.recentlyDeletedIDs[id] = prev
                } else {
                    self.recentlyDeletedIDs.removeValue(forKey: id)
                }
            }
            let restored = sortItems(originalConversations)
            self.conversations = restored
            self.archivedPageItems = originalArchivedPageItems
            self.serverArchivedCount = originalServerArchivedCount
            self.cacheManager.saveConversations(restored)
            self.errorMessage = String(localized: "删除会话失败: \(error.localizedDescription)")
        }
    }
    
    @MainActor
    public func renameConversation(item: ConversationItem, newTitle: String) async {
        guard !item.isDraft && !item.isSideQuestion else { return }
        let trimmed = newTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        guard trimmed != item.title else { return }
        
        guard let url = settings.serverURL else {
            self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            return
        }
        
        let originalTitle = item.title
        // Optimistic UI update
        if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
            self.conversations[idx] = self.conversations[idx].withTitle(trimmed)
        }
        self.cacheManager.updateConversationTitle(cascadeId: item.id, newTitle: trimmed)
        ActivityManager.shared.updateTitle(cascadeId: item.id, newTitle: trimmed)
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        do {
            try await apiClient.renameConversation(cascadeId: item.id, newTitle: trimmed, baseURL: url)
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            // Revert on failure
            ActivityManager.shared.updateTitle(cascadeId: item.id, newTitle: originalTitle)
            if let idx = self.conversations.firstIndex(where: { $0.id == item.id }) {
                self.conversations[idx] = self.conversations[idx].withTitle(originalTitle)
            }
            self.cacheManager.updateConversationTitle(cascadeId: item.id, newTitle: originalTitle)
            self.errorMessage = String(localized: "重命名会话失败: \(error.localizedDescription)")
        }
    }
}
