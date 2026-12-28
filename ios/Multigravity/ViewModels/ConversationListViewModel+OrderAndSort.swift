import ActivityKit
import Foundation
import Observation
import QuartzCore
import SwiftUI

extension ConversationListViewModel {
    public static let pinnedConversationsSectionID = "pinned:conversations"

    func reorderablePeers(of item: ConversationItem) -> [ConversationItem] {
        Self.groupConversationsWithBranches(visibleConversations).map(\.root).filter {
            !$0.isDraft && !$0.isArchived && $0.isPinned == item.isPinned && (item.isPinned || $0.manualFolderID == item.manualFolderID)
        }
    }

    public func reorderablePeerCount(for item: ConversationItem) -> Int {
        guard !item.isDraft else { return 0 }
        return reorderablePeers(of: item).count
    }

    var profileStorageSuffix: String {
        let profile = GatewayRuntimeState.shared.activeProfileId ?? settings.deviceID ?? "legacy"
        return settings.isDemoMode ? "demo" : profile
    }

    var manualOrderStorageKey: String {
        "antigravity.conversation_manual_order." + profileStorageSuffix
    }

    var collapsedFoldersStorageKey: String {
        "antigravity.collapsed_workspace_folders." + profileStorageSuffix
    }

    var expandedFoldersStorageKey: String {
        "antigravity.expanded_workspace_folders." + profileStorageSuffix
    }

    var nonProjectCollapsedFoldersStorageKey: String {
        "antigravity.non_project_collapsed_groups." + profileStorageSuffix
    }

    var nonProjectExpandedFoldersStorageKey: String {
        "antigravity.non_project_expanded_groups." + profileStorageSuffix
    }

    var pinnedFoldersStorageKey: String {
        "antigravity.pinned_workspace_folders." + profileStorageSuffix
    }

    var customFolderOrderStorageKey: String {
        "antigravity.workspace_folder_order." + profileStorageSuffix
    }

    var folderOrderAnchoredStorageKey: String {
        "antigravity.workspace_folder_anchored." + profileStorageSuffix
    }

    var pinnedConversationOrderStorageKey: String {
        "antigravity.pinned_conversation_order." + profileStorageSuffix
    }

    var expandedOverflowFoldersStorageKey: String {
        "antigravity.expanded_overflow_folders." + profileStorageSuffix
    }

    var manualOrder: [String: [String]] {
        let key = manualOrderStorageKey
        if let cached = cachedManualOrder, cachedManualOrderKey == key {
            return cached
        }
        let loaded = UserDefaults.standard.dictionary(forKey: key) as? [String: [String]] ?? [:]
        cachedManualOrder = loaded
        cachedManualOrderKey = key
        return loaded
    }

    func saveManualOrder(_ ranks: [String: [String]]) {
        let key = manualOrderStorageKey
        cachedManualOrder = ranks
        cachedManualOrderKey = key
        manualOrderRevision &+= 1
        UserDefaults.standard.set(ranks, forKey: key)
    }

    static func isLeakedDemoFolderID(_ folderID: String) -> Bool {
        guard folderID.hasPrefix("folder:") else { return false }
        var path = String(folderID.dropFirst("folder:".count)).trimmingCharacters(in: .whitespacesAndNewlines)
        if path.hasPrefix("file://") {
            path = String(path.dropFirst("file://".count))
        }
        while path.hasSuffix("/") {
            path.removeLast()
        }
        switch path {
        case "/Users/demo/Projects/antigravity-mobile",
             "/Users/demo/Projects/risk-engine",
             "/Users/demo/Projects/data-analytics",
             "/Users/demo/Projects/deploy-scripts",
             "/Users/dev/Projects/edge-auth-proxy",
             "/Users/dev/Projects/realtime-sql-engine",
             "/Users/dev/Projects/multigravity":
            return true
        default:
            return false
        }
    }

    func sanitizeFolderIDsForActiveScope(_ ids: [String]) -> [String] {
        guard !settings.isDemoMode else { return ids }
        return ids.filter { !Self.isLeakedDemoFolderID($0) }
    }

    func loadWorkspaceFolderPreferences() {
        pendingOrderSyncTask?.cancel()
        pendingOrderSyncTask = nil
        let defaults = UserDefaults.standard
        let orderKey = manualOrderStorageKey
        let rawManual = defaults.dictionary(forKey: orderKey) as? [String: [String]] ?? [:]
        let cleanedManual = settings.isDemoMode
            ? rawManual
            : rawManual.filter { !Self.isLeakedDemoFolderID($0.key) }
        cachedManualOrder = cleanedManual
        cachedManualOrderKey = orderKey
        manualOrderRevision &+= 1
        expandedFolderIDs = Set(sanitizeFolderIDsForActiveScope(defaults.stringArray(forKey: expandedFoldersStorageKey) ?? []))
        collapsedFolderIDs = Set(sanitizeFolderIDsForActiveScope(defaults.stringArray(forKey: collapsedFoldersStorageKey) ?? []))
        nonProjectExpandedFolderIDs = Set(defaults.stringArray(forKey: nonProjectExpandedFoldersStorageKey) ?? [])
        nonProjectCollapsedFolderIDs = Set(defaults.stringArray(forKey: nonProjectCollapsedFoldersStorageKey) ?? [])
        pinnedFolderIDs = Set(sanitizeFolderIDsForActiveScope(defaults.stringArray(forKey: pinnedFoldersStorageKey) ?? []))
        let rawCustomOrder = defaults.stringArray(forKey: customFolderOrderStorageKey) ?? []
        let sanitizedCustomOrder = sanitizeFolderIDsForActiveScope(rawCustomOrder)
        customFolderOrder = sanitizedCustomOrder
        pinnedConversationOrder = defaults.stringArray(forKey: pinnedConversationOrderStorageKey) ?? []
        let savedAnchored = defaults.bool(forKey: folderOrderAnchoredStorageKey)
        folderOrderAnchored = savedAnchored && !sanitizedCustomOrder.isEmpty
        if !settings.isDemoMode && sanitizedCustomOrder.count != rawCustomOrder.count {
            defaults.set(sanitizedCustomOrder, forKey: customFolderOrderStorageKey)
            defaults.set(folderOrderAnchored, forKey: folderOrderAnchoredStorageKey)
        }
        lastRemoteOrderUpdatedAtMs = 0
        conversationOrderRev = 0
        dirtyOrderSyncFields = []
        inFlightOrderSyncFields = []
        searchCollapsedFolderIDs.removeAll()
        expandedOverflowFolderIDs = Set(defaults.stringArray(forKey: expandedOverflowFoldersStorageKey) ?? [])
    }

    func clearWorkspaceFolderPreferencesInMemory() {
        pendingOrderSyncTask?.cancel()
        pendingOrderSyncTask = nil
        cachedManualOrder = nil
        cachedManualOrderKey = ""
        manualOrderRevision &+= 1
        expandedFolderIDs = []
        collapsedFolderIDs = []
        nonProjectExpandedFolderIDs = []
        nonProjectCollapsedFolderIDs = []
        pinnedFolderIDs = []
        customFolderOrder = []
        pinnedConversationOrder = []
        folderOrderAnchored = false
        lastRemoteOrderUpdatedAtMs = 0
        conversationOrderRev = 0
        dirtyOrderSyncFields = []
        inFlightOrderSyncFields = []
        searchCollapsedFolderIDs.removeAll()
        expandedOverflowFolderIDs = []
    }

    func saveExpandedOverflowFolders() {
        UserDefaults.standard.set(Array(expandedOverflowFolderIDs).sorted(), forKey: expandedOverflowFoldersStorageKey)
    }

    func saveCollapsedFolders(syncRemote: Bool = true) {
        UserDefaults.standard.set(Array(expandedFolderIDs).sorted(), forKey: expandedFoldersStorageKey)
        UserDefaults.standard.set(Array(collapsedFolderIDs).sorted(), forKey: collapsedFoldersStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.folderCollapse])
        }
    }

    func saveNonProjectCollapsedFolders() {
        UserDefaults.standard.set(Array(nonProjectExpandedFolderIDs).sorted(), forKey: nonProjectExpandedFoldersStorageKey)
        UserDefaults.standard.set(Array(nonProjectCollapsedFolderIDs).sorted(), forKey: nonProjectCollapsedFoldersStorageKey)
    }

    static func isNonProjectGroupID(_ folderID: String) -> Bool {
        folderID == pinnedConversationsSectionID
            || folderID.hasPrefix("status:")
            || folderID.hasPrefix("env:")
            || folderID.hasPrefix("repo:")
    }

    func orderedPinnedFolderIDs() -> [String] {
        let rankByID = Dictionary(
            customFolderOrder.enumerated().map { ($0.element, $0.offset) },
            uniquingKeysWith: { first, _ in first }
        )
        return Array(pinnedFolderIDs).sorted { a, b in
            let ra = rankByID[a] ?? -1
            let rb = rankByID[b] ?? -1
            if ra != rb { return ra < rb }
            return a < b
        }
    }

    func savePinnedFolders(syncRemote: Bool = true) {
        UserDefaults.standard.set(orderedPinnedFolderIDs(), forKey: pinnedFoldersStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.pinnedFolderIds])
        }
    }

    func savePinnedConversationOrder(syncRemote: Bool = true) {
        manualOrderRevision &+= 1
        UserDefaults.standard.set(pinnedConversationOrder, forKey: pinnedConversationOrderStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.pinnedConversationOrder])
        }
    }

    func saveCustomFolderOrder(syncRemote: Bool = true) {
        UserDefaults.standard.set(customFolderOrder, forKey: customFolderOrderStorageKey)
        UserDefaults.standard.set(folderOrderAnchored, forKey: folderOrderAnchoredStorageKey)
        if syncRemote {
            schedulePushConversationOrderPrefsToGateway(fields: [.customFolderOrder, .folderOrderAnchored])
        }
    }

    public func handleLocalOrderModeChanged() {
        guard !isApplyingRemoteOrderPrefs else { return }
        schedulePushConversationOrderPrefsToGateway(fields: [.orderMode])
    }

    func buildOrderSyncPatch(
        for fields: OrderSyncField,
        ifUnsetOnly: Bool,
        baseRev: Int64?
    ) -> APIClient.ConversationOrderSyncPatch {
        var patch = APIClient.ConversationOrderSyncPatch(
            baseRev: (!ifUnsetOnly && (baseRev ?? 0) > 0) ? baseRev : nil,
            ifUnsetOnly: ifUnsetOnly ? true : nil
        )
        if fields.contains(.orderMode) {
            switch settings.conversationListOrder {
            case .creationTime: patch.orderMode = "creation"
            case .lastPrompt: patch.orderMode = "last_prompt"
            case .recentActivity: patch.orderMode = "activity"
            }
        }
        if fields.contains(.folderOrderAnchored) {
            patch.folderOrderAnchored = folderOrderAnchored
        }
        if fields.contains(.pinnedFolderIds) {
            patch.pinnedFolderIds = orderedPinnedFolderIDs()
        }
        if fields.contains(.folderCollapse) {
            patch.expandedFolderIds = Array(expandedFolderIDs).sorted()
            patch.collapsedFolderIds = Array(collapsedFolderIDs).sorted()
        }
        if fields.contains(.customFolderOrder) {
            patch.customFolderOrder = sanitizeFolderIDsForActiveScope(customFolderOrder)
        }
        if fields.contains(.customConversationOrder) {
            var convoRanks = manualOrder
            convoRanks.removeValue(forKey: "__flat__")
            if !settings.isDemoMode {
                convoRanks = convoRanks.filter { !Self.isLeakedDemoFolderID($0.key) }
            }
            patch.customConversationOrder = convoRanks
        }
        if fields.contains(.pinnedConversationOrder) {
            patch.pinnedConversationOrder = pinnedConversationOrder
        }
        return patch
    }

    func schedulePushConversationOrderPrefsToGateway(fields: OrderSyncField, ifUnsetOnly: Bool = false) {
        guard !isApplyingRemoteOrderPrefs, !settings.isDemoMode, settings.isPaired, let baseURL = settings.serverURL else {
            return
        }
        dirtyOrderSyncFields.formUnion(fields)
        pendingOrderSyncTask?.cancel()
        let startEpoch = GatewayRuntimeState.shared.epoch
        pendingOrderSyncTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 120_000_000)
            guard !Task.isCancelled, let self, GatewayRuntimeState.shared.epoch == startEpoch else { return }
            let fieldsToSend = self.dirtyOrderSyncFields
            guard !fieldsToSend.isEmpty else { return }
            self.dirtyOrderSyncFields = []
            self.inFlightOrderSyncFields.formUnion(fieldsToSend)
            defer {
                self.inFlightOrderSyncFields.subtract(fieldsToSend)
            }

            let currentBaseRev: Int64? = (!ifUnsetOnly && self.conversationOrderRev > 0) ? self.conversationOrderRev : nil
            let patch = self.buildOrderSyncPatch(for: fieldsToSend, ifUnsetOnly: ifUnsetOnly, baseRev: currentBaseRev)
            do {
                let resp = try await self.apiClient.updateConversationOrderPrefs(patch, baseURL: baseURL)
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if let rev = resp.rev, rev > self.conversationOrderRev {
                    self.conversationOrderRev = rev
                }
                if let ts = resp.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                    self.lastRemoteOrderUpdatedAtMs = ts
                }
                // Reconcile against returned server snapshot when seeding with ifUnsetOnly
                // so losing a first-seed race converges immediately instead of dropping server state.
                if ifUnsetOnly {
                    self.applyRemoteConversationOrderPrefs(resp, excluding: self.dirtyOrderSyncFields)
                }
            } catch let APIError.serverError(statusCode, _) where statusCode == 409 && !ifUnsetOnly {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                guard !Task.isCancelled else {
                    self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                    return
                }
                guard let latest = try? await self.apiClient.fetchConversationOrderPrefs(baseURL: baseURL),
                      !Task.isCancelled,
                      GatewayRuntimeState.shared.epoch == startEpoch else {
                    if GatewayRuntimeState.shared.epoch == startEpoch {
                        self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                    }
                    return
                }
                if let rev = latest.rev, rev > self.conversationOrderRev {
                    self.conversationOrderRev = rev
                }
                if let ts = latest.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                    self.lastRemoteOrderUpdatedAtMs = ts
                }
                let combinedDirty = fieldsToSend.union(self.dirtyOrderSyncFields)
                self.applyRemoteConversationOrderPrefs(latest, excluding: combinedDirty)
                self.dirtyOrderSyncFields = []
                self.inFlightOrderSyncFields.formUnion(combinedDirty)
                defer {
                    self.inFlightOrderSyncFields.subtract(combinedDirty)
                }

                let retryBaseRev: Int64? = self.conversationOrderRev > 0 ? self.conversationOrderRev : nil
                let retryPatch = self.buildOrderSyncPatch(for: combinedDirty, ifUnsetOnly: false, baseRev: retryBaseRev)
                do {
                    let retryResp = try await self.apiClient.updateConversationOrderPrefs(retryPatch, baseURL: baseURL)
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    if let rev = retryResp.rev, rev > self.conversationOrderRev {
                        self.conversationOrderRev = rev
                    }
                    if let ts = retryResp.updatedAtMs, ts > self.lastRemoteOrderUpdatedAtMs {
                        self.lastRemoteOrderUpdatedAtMs = ts
                    }
                } catch {
                    if GatewayRuntimeState.shared.epoch == startEpoch {
                        self.dirtyOrderSyncFields.formUnion(combinedDirty)
                    }
                }
            } catch {
                // Preserve dirty fields across cancellation or transient errors so subsequent edits/reconnects flush them.
                if GatewayRuntimeState.shared.epoch == startEpoch {
                    self.dirtyOrderSyncFields.formUnion(fieldsToSend)
                }
            }
        }
    }

    @MainActor
    public func syncConversationOrderPrefsFromGateway(baseURL: URL) async {
        guard !settings.isDemoMode, settings.isPaired else { return }
        await settings.syncUIPreferencesFromGateway(baseURL: baseURL)
        let startEpoch = GatewayRuntimeState.shared.epoch
        guard let remote = try? await apiClient.fetchConversationOrderPrefs(baseURL: baseURL),
              GatewayRuntimeState.shared.epoch == startEpoch else {
            return
        }
        let remoteRev = remote.rev ?? 0
        let remoteUpdated = remote.updatedAtMs ?? 0
        if remoteRev == 0 && remoteUpdated == 0 {
            // Gateway has never persisted unified order yet; if iOS has custom preferences, seed gateway once
            let localRanks = manualOrder.filter { $0.key != "__flat__" && !$0.value.isEmpty }
            if settings.conversationListOrder != .recentActivity || folderOrderAnchored || !pinnedFolderIDs.isEmpty || !customFolderOrder.isEmpty || !pinnedConversationOrder.isEmpty || !localRanks.isEmpty {
                schedulePushConversationOrderPrefsToGateway(fields: .all, ifUnsetOnly: true)
            }
            return
        }
        let revAdvanced = remoteRev > 0 && remoteRev > conversationOrderRev
        let tsAdvanced = remoteUpdated > lastRemoteOrderUpdatedAtMs
        guard revAdvanced || tsAdvanced else { return }
        if remoteRev > conversationOrderRev {
            conversationOrderRev = remoteRev
        }
        if remoteUpdated > lastRemoteOrderUpdatedAtMs {
            lastRemoteOrderUpdatedAtMs = remoteUpdated
        }
        applyRemoteConversationOrderPrefs(remote, excluding: dirtyOrderSyncFields.union(inFlightOrderSyncFields))
    }

    @MainActor
    func applyRemoteConversationOrderPrefs(
        _ remote: APIClient.ConversationOrderSyncStatus,
        excluding: OrderSyncField = []
    ) {
        isApplyingRemoteOrderPrefs = true
        defer { isApplyingRemoteOrderPrefs = false }

        var anyChanged = false
        if !excluding.contains(.orderMode) {
            let normalizedMode = remote.orderMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let targetOrder: AppSettings.ConversationListOrder
            switch normalizedMode {
            case "creation", "manual", "created", "creation_time", "custom":
                targetOrder = .creationTime
            case "last_prompt", "last_user_prompt", "lastprompt", "prompt":
                targetOrder = .lastPrompt
            default:
                targetOrder = .recentActivity
            }
            if settings.conversationListOrder != targetOrder {
                settings.conversationListOrder = targetOrder
                anyChanged = true
            }
        }
        if !excluding.contains(.pinnedFolderIds) {
            let remotePinned = Set(remote.pinnedFolderIds ?? [])
            if pinnedFolderIDs != remotePinned {
                pinnedFolderIDs = remotePinned
                savePinnedFolders(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.folderCollapse),
           remote.expandedFolderIds != nil || remote.collapsedFolderIds != nil {
            let remoteExpanded = Set(remote.expandedFolderIds ?? [])
            let remoteCollapsed = Set(remote.collapsedFolderIds ?? [])
            if expandedFolderIDs != remoteExpanded || collapsedFolderIDs != remoteCollapsed {
                expandedFolderIDs = remoteExpanded
                collapsedFolderIDs = remoteCollapsed
                saveCollapsedFolders(syncRemote: false)
                anyChanged = true
            }
        }
        let applyFolderOrder = !excluding.contains(.customFolderOrder)
        let applyFolderAnchored = !excluding.contains(.folderOrderAnchored)
        if applyFolderOrder || applyFolderAnchored {
            let remoteFolders = applyFolderOrder
                ? sanitizeFolderIDsForActiveScope(remote.customFolderOrder ?? [])
                : customFolderOrder
            let remoteAnchored = (applyFolderAnchored ? (remote.folderOrderAnchored ?? false) : folderOrderAnchored)
                && !remoteFolders.isEmpty
            if customFolderOrder != remoteFolders || folderOrderAnchored != remoteAnchored {
                customFolderOrder = remoteFolders
                folderOrderAnchored = remoteAnchored
                saveCustomFolderOrder(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.pinnedConversationOrder) {
            let remotePinnedConvos = remote.pinnedConversationOrder ?? []
            if pinnedConversationOrder != remotePinnedConvos {
                pinnedConversationOrder = remotePinnedConvos
                savePinnedConversationOrder(syncRemote: false)
                anyChanged = true
            }
        }
        if !excluding.contains(.customConversationOrder) {
            let remoteConvoRanks = remote.customConversationOrder ?? [:]
            if manualOrder != remoteConvoRanks {
                saveManualOrder(remoteConvoRanks)
                anyChanged = true
            }
        }
        if anyChanged && !conversations.isEmpty {
            markReorderedNow()
            // Avoid splitting animated + non-animated transactions in the same frame after mutating
            // order/folder `@Observable` properties above.
            let sorted = sortItems(conversations)
            if conversations != sorted {
                conversations = sorted
            }
        }
    }

    public func canMoveConversation(_ item: ConversationItem, down: Bool) -> Bool {
        guard canReorderConversation(item), !item.isDraft else { return false }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return false }
        return peers.indices.contains(index + (down ? 1 : -1))
    }

    public func canMoveConversationToTop(_ item: ConversationItem) -> Bool {
        guard canReorderConversation(item), !item.isDraft else { return false }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return false }
        return index > 0
    }

    func moveConversation(_ item: ConversationItem, down: Bool) {
        guard canReorderConversation(item) else { return }
        let peers = reorderablePeers(of: item)
        guard let index = peers.firstIndex(where: { $0.id == item.id }) else { return }
        let neighbor = index + (down ? 1 : -1)
        guard peers.indices.contains(neighbor) else { return }
        moveConversation(item.id, relativeTo: peers[neighbor], after: down, gatewayEpoch: GatewayRuntimeState.shared.epoch)
    }

    public func moveConversationToTop(_ item: ConversationItem) {
        guard canReorderConversation(item), !item.isDraft else { return }
        let peers = reorderablePeers(of: item)
        guard let first = peers.first, first.id != item.id else { return }
        moveConversation(item.id, relativeTo: first, after: false, gatewayEpoch: GatewayRuntimeState.shared.epoch)
    }

    public func hasCustomConversationOrder(forFolderID folderID: String, sample: ConversationItem?) -> Bool {
        ConversationManualOrder.hasSavedOrder(for: folderID, sample: sample, in: manualOrder)
    }

    public func resetManualOrder(forFolderID folderID: String) {
        var ranks = manualOrder
        ConversationManualOrder.removingOrder(for: folderID, items: conversations, from: &ranks)
        ranks.removeValue(forKey: "__flat__")
        saveManualOrder(ranks)
        schedulePushConversationOrderPrefsToGateway(fields: [.customConversationOrder])
        withAnimation(.snappy) { refreshConversationOrder() }
    }

    @discardableResult
    func moveConversation(_ sourceID: String, relativeTo target: ConversationItem, after: Bool, gatewayEpoch: UInt64, animated: Bool = true) -> Bool {
        guard canDragReorderConversations, GatewayRuntimeState.shared.epoch == gatewayEpoch, sourceID != target.id else { return false }
        let original = reorderablePeers(of: target).map(\.id)
        guard let from = original.firstIndex(of: sourceID), let anchor = original.firstIndex(of: target.id) else { return false }
        var order = original
        order.move(fromOffsets: IndexSet(integer: from), toOffset: anchor + (after ? 1 : 0))
        guard order != original else { return false }

        var changedFields: OrderSyncField = []
        if target.isPinned {
            pinnedConversationOrder = ConversationManualOrder.merging(order, into: pinnedConversationOrder)
            savePinnedConversationOrder(syncRemote: false)
            changedFields.insert(.pinnedConversationOrder)
            if animated {
                withAnimation(.snappy) { refreshConversationOrder() }
            } else {
                refreshConversationOrder()
            }
        } else {
            var ranks = manualOrder
            ranks[target.manualFolderID] = ConversationManualOrder.merging(
                order, into: ConversationManualOrder.savedOrder(for: target, in: ranks)
            )
            saveManualOrder(ranks)
            changedFields.insert(.customConversationOrder)
            if settings.conversationListOrder != .creationTime {
                settings.conversationListOrder = .creationTime
                changedFields.insert(.orderMode)
            } else if animated {
                withAnimation(.snappy) { refreshConversationOrder() }
            } else {
                refreshConversationOrder()
            }
        }
        schedulePushConversationOrderPrefsToGateway(fields: changedFields)
        return true
    }

    func sortItems(_ items: [ConversationItem]) -> [ConversationItem] {
        let order = settings.conversationListOrder
        return Self.sortItems(
            items,
            order: order,
            manualRanks: order == .creationTime ? manualOrder : [:],
            pinnedOrder: pinnedConversationOrder
        )
    }

    public static func sortItems(
        _ items: [ConversationItem],
        sortOrder: AppSettings.ConversationSortOrder
    ) -> [ConversationItem] {
        let mapped: AppSettings.ConversationListOrder
        switch sortOrder {
        case .created: mapped = .creationTime
        case .lastPrompt: mapped = .lastPrompt
        case .recent: mapped = .recentActivity
        }
        return sortItems(items, order: mapped, manualRanks: [:], pinnedOrder: [])
    }

    static func isActivelyWorking(_ item: ConversationItem) -> Bool {
        !item.status.needsAction && !item.status.isError && item.isWorking
    }

    static func groupForSorting(_ items: [ConversationItem]) -> [BranchGroup] {
        guard !items.isEmpty else { return [] }
        var byId: [String: ConversationItem] = [:]
        byId.reserveCapacity(items.count)
        var uniqueItems: [ConversationItem] = []
        uniqueItems.reserveCapacity(items.count)
        for item in items where !item.id.isEmpty {
            if byId[item.id] == nil {
                byId[item.id] = item
                uniqueItems.append(item)
            }
        }
        guard !uniqueItems.isEmpty else { return [] }

        var branchesByRoot: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []
        roots.reserveCapacity(uniqueItems.count)

        func resolveSortingRootId(for item: ConversationItem) -> String? {
            guard item.isSideQuestion else { return nil }
            var currentParentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            var highestVisibleAncestor: String? = nil
            var visited: Set<String> = [item.id]
            while let pid = currentParentId, !pid.isEmpty, visited.insert(pid).inserted {
                guard let parent = byId[pid] else { break }
                // Do not attach a non-archived side branch onto an archived parent during global sort.
                if !item.isArchived && parent.isArchived { break }
                highestVisibleAncestor = parent.id
                if !parent.isSideQuestion {
                    break
                }
                currentParentId = parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            return highestVisibleAncestor
        }

        for item in uniqueItems {
            if let rootId = resolveSortingRootId(for: item) {
                branchesByRoot[rootId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }

        var groups = roots.map { root in
            BranchGroup(root: root, branches: branchesByRoot[root.id] ?? [])
        }
        var emitted = Set<String>()
        emitted.reserveCapacity(uniqueItems.count)
        for group in groups {
            emitted.insert(group.root.id)
            for b in group.branches { emitted.insert(b.id) }
        }
        if emitted.count < uniqueItems.count {
            for item in uniqueItems where emitted.insert(item.id).inserted {
                groups.append(BranchGroup(root: item, branches: []))
            }
        }
        return groups
    }

    public static func sortItems(
        _ items: [ConversationItem],
        order: AppSettings.ConversationListOrder = .recentActivity,
        manualRanks: [String: [String]] = [:],
        pinnedOrder: [String] = []
    ) -> [ConversationItem] {
        guard items.count > 1 else { return items }
        let groups = groupForSorting(items)
        let pinnedRank = Dictionary(pinnedOrder.enumerated().map { ($0.element, $0.offset) }, uniquingKeysWith: { first, _ in first })
        let isCreation = order == .creationTime
        let isLastPrompt = order == .lastPrompt
        func activityDate(for item: ConversationItem) -> Date {
            isLastPrompt ? item.serverLastUserInputAt : item.serverLastModified
        }

        struct SortableGroup {
            let root: ConversationItem
            let branches: [ConversationItem]
            let hasAction: Bool
            let isWorking: Bool
            let latestActivityAt: Date
        }

        let sortableGroups: [SortableGroup] = groups.map { group in
            let sortedBranches: [ConversationItem]
            if group.branches.count > 1 {
                sortedBranches = group.branches.sorted { a, b in
                    if isCreation {
                        let aCreated = a.serverCreatedAt
                        let bCreated = b.serverCreatedAt
                        if aCreated != bCreated { return aCreated > bCreated }
                        let aMod = a.serverLastModified
                        let bMod = b.serverLastModified
                        return aMod == bMod ? a.id < b.id : aMod > bMod
                    }
                    if a.status.needsAction != b.status.needsAction { return a.status.needsAction }
                    let aWorking = isActivelyWorking(a)
                    let bWorking = isActivelyWorking(b)
                    if aWorking != bWorking { return aWorking }
                    let aTime = activityDate(for: a)
                    let bTime = activityDate(for: b)
                    if aTime != bTime { return aTime > bTime }
                    let aMod = a.serverLastModified
                    let bMod = b.serverLastModified
                    return aMod == bMod ? a.id < b.id : aMod > bMod
                }
            } else {
                sortedBranches = group.branches
            }

            let hasAction = group.root.status.needsAction || sortedBranches.contains(where: { $0.status.needsAction })
            let isWorking = isActivelyWorking(group.root) || sortedBranches.contains(where: { isActivelyWorking($0) })
            let latestActivityAt = sortedBranches.reduce(activityDate(for: group.root)) { max($0, activityDate(for: $1)) }
            return SortableGroup(
                root: group.root,
                branches: sortedBranches,
                hasAction: hasAction,
                isWorking: isWorking,
                latestActivityAt: latestActivityAt
            )
        }

        let orderedGroups: [SortableGroup]
        if isCreation {
            let base = sortableGroups.sorted { a, b in
                if a.root.isPinned != b.root.isPinned { return a.root.isPinned }
                if a.root.isPinned && b.root.isPinned && !pinnedRank.isEmpty {
                    let ra = pinnedRank[a.root.id] ?? -1
                    let rb = pinnedRank[b.root.id] ?? -1
                    if ra != rb { return ra < rb }
                }
                if a.root.isDraft != b.root.isDraft { return a.root.isDraft }
                let aCreated = a.root.serverCreatedAt
                let bCreated = b.root.serverCreatedAt
                return aCreated == bCreated ? a.root.id < b.root.id : aCreated > bCreated
            }
            if !manualRanks.isEmpty {
                let byRootId = Dictionary(base.map { ($0.root.id, $0) }, uniquingKeysWith: { first, _ in first })
                let orderedRoots = ConversationManualOrder.applying(manualRanks, to: base.map(\.root))
                orderedGroups = orderedRoots.compactMap { byRootId[$0.id] }
            } else {
                orderedGroups = base
            }
        } else {
            orderedGroups = sortableGroups.sorted { a, b in
                if a.root.isPinned != b.root.isPinned { return a.root.isPinned }
                if a.root.isPinned && b.root.isPinned && !pinnedRank.isEmpty {
                    let ra = pinnedRank[a.root.id] ?? -1
                    let rb = pinnedRank[b.root.id] ?? -1
                    if ra != rb { return ra < rb }
                }
                if a.hasAction != b.hasAction { return a.hasAction }
                if a.isWorking != b.isWorking { return a.isWorking }
                if a.root.isDraft != b.root.isDraft { return a.root.isDraft }
                return a.latestActivityAt == b.latestActivityAt ? a.root.id < b.root.id : a.latestActivityAt > b.latestActivityAt
            }
        }

        var result: [ConversationItem] = []
        result.reserveCapacity(items.count)
        for group in orderedGroups {
            result.append(group.root)
            result.append(contentsOf: group.branches)
        }
        return result
    }

    /// 将旁路快问分支稳定挂载到其父会话正下方（保持父子视觉层级与树状缩进），
    /// 若父会话不在当前筛选集合内，分支会话仍作为独立行保留（不丢失）。
    public static func arrangeBranchTree(_ items: [ConversationItem]) -> [ConversationItem] {
        let allIDs = Set(items.map(\.id))
        var childrenByParent: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []

        for item in items {
            if item.isSideQuestion,
               let parentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines),
               !parentId.isEmpty,
               parentId != item.id,
               allIDs.contains(parentId) {
                childrenByParent[parentId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }
        guard !childrenByParent.isEmpty else { return items }

        var result: [ConversationItem] = []
        result.reserveCapacity(items.count)
        var emitted = Set<String>()

        func appendWithChildren(_ node: ConversationItem) {
            guard emitted.insert(node.id).inserted else { return }
            result.append(node)
            if let children = childrenByParent[node.id] {
                for child in children {
                    appendWithChildren(child)
                }
            }
        }

        for root in roots {
            appendWithChildren(root)
        }
        // 防御性兜底：极端环引用情况下不丢失任何会话
        if result.count < items.count {
            for item in items where !emitted.contains(item.id) {
                result.append(item)
            }
        }
        return result
    }

    public struct BranchGroup: Sendable {
        public let root: ConversationItem
        public let branches: [ConversationItem]
    }

    /// 将有序会话列表归组为顶层节点及其拍平后的附属旁路列表（支持多层旁路拍平，避免套娃折叠）。
    public static func groupConversationsWithBranches(_ items: [ConversationItem]) -> [BranchGroup] {
        guard !items.isEmpty else { return [] }
        let byId = Dictionary(items.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var branchesByRoot: [String: [ConversationItem]] = [:]
        var roots: [ConversationItem] = []
        roots.reserveCapacity(items.count)

        func resolveVisibleRootId(for item: ConversationItem) -> String? {
            guard item.isSideQuestion else { return nil }
            var currentParentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            var highestVisibleAncestor: String? = nil
            var visited: Set<String> = [item.id]
            while let pid = currentParentId, !pid.isEmpty, visited.insert(pid).inserted {
                guard let parent = byId[pid] else { break }
                highestVisibleAncestor = parent.id
                if !parent.isSideQuestion {
                    break
                }
                currentParentId = parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            return highestVisibleAncestor
        }

        for item in items {
            if let rootId = resolveVisibleRootId(for: item) {
                branchesByRoot[rootId, default: []].append(item)
            } else {
                roots.append(item)
            }
        }

        var groups = roots.map { root in
            BranchGroup(root: root, branches: branchesByRoot[root.id] ?? [])
        }
        // 防御性兜底：极端环引用情况下不丢失任何会话
        var emitted = Set<String>()
        emitted.reserveCapacity(items.count)
        for group in groups {
            emitted.insert(group.root.id)
            for b in group.branches { emitted.insert(b.id) }
        }
        if emitted.count < items.count {
            for item in items where emitted.insert(item.id).inserted {
                groups.append(BranchGroup(root: item, branches: []))
            }
        }
        return groups
    }

    public func isBranchGroupExpanded(parentId: String, hasAction: Bool) -> Bool {
        let isSearchingOrFiltered = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        if isSearchingOrFiltered {
            return !searchCollapsedBranchParentIDs.contains(parentId)
        }
        if hasAction {
            return !manuallyCollapsedActionBranchParentIDs.contains(parentId)
        }
        return expandedBranchParentIDs.contains(parentId)
    }

    public func toggleBranchGroup(parentId: String, hasAction: Bool) {
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        if isSearching {
            if searchCollapsedBranchParentIDs.contains(parentId) {
                searchCollapsedBranchParentIDs.remove(parentId)
            } else {
                searchCollapsedBranchParentIDs.insert(parentId)
            }
            return
        }
        let currentlyExpanded = isBranchGroupExpanded(parentId: parentId, hasAction: hasAction)
        if currentlyExpanded {
            expandedBranchParentIDs.remove(parentId)
            if hasAction {
                manuallyCollapsedActionBranchParentIDs.insert(parentId)
            }
        } else {
            manuallyCollapsedActionBranchParentIDs.remove(parentId)
            expandedBranchParentIDs.insert(parentId)
        }
    }

    public func resetBranchExpansionState() {
        expandedBranchParentIDs.removeAll()
        searchCollapsedBranchParentIDs.removeAll()
        manuallyCollapsedActionBranchParentIDs.removeAll()
        searchCollapsedFolderIDs.removeAll()
    }

}
