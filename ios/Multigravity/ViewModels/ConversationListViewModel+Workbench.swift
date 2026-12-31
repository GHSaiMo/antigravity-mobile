import ActivityKit
import Foundation
import Observation
import QuartzCore
import SwiftUI

extension ConversationListViewModel {
    // MARK: - 工作区折叠文件夹分组 (对齐桌面 Web 工作台)

    static let folderPreviewLimit = 5
    static let folderOverflowThreshold = 6

    public struct WorkspaceSection: Identifiable, Sendable {
        public let id: String
        public let title: String
        public let subtitle: String?
        public let workspaceName: String
        public let workspaceURI: String?
        public let projectID: String?
        public let groupBy: AppSettings.ConversationGroupBy
        public let iconName: String
        public let isPureChat: Bool
        public let isScheduledTask: Bool
        public let isPinned: Bool
        public let isPinnedSection: Bool
        public let isCollapsed: Bool
        public let groups: [BranchGroup]
        public let visibleGroups: [BranchGroup]
        public let hiddenGroups: [BranchGroup]
        public let isOverflowExpanded: Bool
        public let hasCustomOrder: Bool

        public var supportsProjectActions: Bool {
            groupBy == .project && !isPinnedSection
        }

        public var totalConversationCount: Int {
            groups.count
        }

        public var hiddenOverflowCount: Int {
            hiddenGroups.count
        }
    }

    public func isFolderCollapsed(_ folderID: String) -> Bool {
        if isFolderReorderCollapseActive {
            return true
        }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            return searchCollapsedFolderIDs.contains(folderID)
        }
        if Self.isNonProjectGroupID(folderID) {
            if nonProjectCollapsedFolderIDs.contains(folderID) {
                return true
            }
            if nonProjectExpandedFolderIDs.contains(folderID) {
                return false
            }
            // Pinned conversations, status, and environment buckets default open unless explicitly
            // collapsed locally. Repo folders default collapsed.
            if folderID == Self.pinnedConversationsSectionID || folderID.hasPrefix("status:") || folderID.hasPrefix("env:") {
                return false
            }
            return true
        }
        if collapsedFolderIDs.contains(folderID) {
            return true
        }
        if expandedFolderIDs.contains(folderID) {
            return false
        }
        if pinnedFolderIDs.contains(folderID) {
            return false
        }
        // Default all non-pinned project folders collapsed until explicitly expanded (roamed across devices).
        return true
    }

    public func expandFolderIfCollapsed(_ folderID: String) {
        guard !isFolderReorderCollapseActive else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            searchCollapsedFolderIDs.remove(folderID)
        } else if isFolderCollapsed(folderID) {
            if Self.isNonProjectGroupID(folderID) {
                nonProjectCollapsedFolderIDs.remove(folderID)
                nonProjectExpandedFolderIDs.insert(folderID)
                saveNonProjectCollapsedFolders()
            } else {
                collapsedFolderIDs.remove(folderID)
                expandedFolderIDs.insert(folderID)
                saveCollapsedFolders()
            }
        }
    }

    public func toggleFolderCollapse(_ folderID: String) {
        guard !isFolderReorderCollapseActive else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if isSearching {
            if searchCollapsedFolderIDs.contains(folderID) {
                searchCollapsedFolderIDs.remove(folderID)
            } else {
                searchCollapsedFolderIDs.insert(folderID)
            }
            return
        }
        let currentlyCollapsed = isFolderCollapsed(folderID)
        if Self.isNonProjectGroupID(folderID) {
            if currentlyCollapsed {
                nonProjectCollapsedFolderIDs.remove(folderID)
                nonProjectExpandedFolderIDs.insert(folderID)
            } else {
                nonProjectExpandedFolderIDs.remove(folderID)
                nonProjectCollapsedFolderIDs.insert(folderID)
                expandedOverflowFolderIDs.remove(overflowFolderKey(folderID))
                saveExpandedOverflowFolders()
            }
            saveNonProjectCollapsedFolders()
            return
        }
        if currentlyCollapsed {
            collapsedFolderIDs.remove(folderID)
            expandedFolderIDs.insert(folderID)
        } else {
            expandedFolderIDs.remove(folderID)
            collapsedFolderIDs.insert(folderID)
            expandedOverflowFolderIDs.remove(overflowFolderKey(folderID))
            saveExpandedOverflowFolders()
        }
        saveCollapsedFolders()
    }

    public func areAllFoldersCollapsed(in sections: [WorkspaceSection]) -> Bool {
        guard !sections.isEmpty else { return false }
        return sections.allSatisfy(\.isCollapsed)
    }

    public func toggleAllFoldersCollapse(in sections: [WorkspaceSection]) {
        guard !isFolderReorderCollapseActive else { return }
        guard !sections.isEmpty else { return }
        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let allCollapsed = areAllFoldersCollapsed(in: sections)
        let ids = Set(sections.map(\.id))
        if isSearching {
            if allCollapsed {
                searchCollapsedFolderIDs.subtract(ids)
            } else {
                searchCollapsedFolderIDs.formUnion(ids)
            }
            return
        }
        let nonProjectIDs = ids.filter { Self.isNonProjectGroupID($0) }
        let projectIDs = ids.subtracting(nonProjectIDs)

        if !nonProjectIDs.isEmpty {
            if allCollapsed {
                nonProjectCollapsedFolderIDs.subtract(nonProjectIDs)
                nonProjectExpandedFolderIDs.formUnion(nonProjectIDs)
            } else {
                nonProjectExpandedFolderIDs.subtract(nonProjectIDs)
                nonProjectCollapsedFolderIDs.formUnion(nonProjectIDs)
                for id in nonProjectIDs {
                    expandedOverflowFolderIDs.remove(overflowFolderKey(id))
                }
                saveExpandedOverflowFolders()
            }
            saveNonProjectCollapsedFolders()
        }

        if !projectIDs.isEmpty {
            if allCollapsed {
                collapsedFolderIDs.subtract(projectIDs)
                expandedFolderIDs.formUnion(projectIDs)
            } else {
                expandedFolderIDs.subtract(projectIDs)
                collapsedFolderIDs.formUnion(projectIDs.union(pinnedFolderIDs))
                for id in projectIDs {
                    expandedOverflowFolderIDs.remove(overflowFolderKey(id))
                }
                saveExpandedOverflowFolders()
            }
            saveCollapsedFolders()
        }
    }

    func overflowFolderKey(_ folderID: String) -> String {
        selectedWorkspaceFilter == .archived ? "archived:\(folderID)" : folderID
    }

    public func toggleFolderOverflow(_ folderID: String) {
        let key = overflowFolderKey(folderID)
        if expandedOverflowFolderIDs.contains(key) {
            expandedOverflowFolderIDs.remove(key)
        } else {
            expandedOverflowFolderIDs.insert(key)
        }
        saveExpandedOverflowFolders()
    }

    public func togglePinFolder(_ folderID: String) {
        if pinnedFolderIDs.contains(folderID) {
            pinnedFolderIDs.remove(folderID)
        } else {
            pinnedFolderIDs.insert(folderID)
        }
        savePinnedFolders()
    }

    public var hasCustomFolderOrder: Bool {
        !customFolderOrder.isEmpty
    }

    public func resetCustomFolderOrder() {
        var earliestByFolder: [String: Date] = [:]
        var titleByFolder: [String: String] = [:]
        for item in conversations where !item.isSubagent && !item.isSideQuestion && !item.isArchived {
            let fid = item.manualFolderID
            guard fid != ConversationItem.manualChatFolderID && !item.isPureChat else { continue }
            let created = item.serverCreatedAt
            if let prev = earliestByFolder[fid] {
                if created < prev { earliestByFolder[fid] = created }
            } else {
                earliestByFolder[fid] = created
                titleByFolder[fid] = item.workspaceName
            }
        }
        customFolderOrder = earliestByFolder.keys.sorted { a, b in
            let ta = earliestByFolder[a] ?? .distantPast
            let tb = earliestByFolder[b] ?? .distantPast
            if ta != tb { return ta > tb }
            let cmp = (titleByFolder[a] ?? "").localizedCaseInsensitiveCompare(titleByFolder[b] ?? "")
            if cmp != .orderedSame { return cmp == .orderedAscending }
            return a < b
        }
        folderOrderAnchored = true
        if settings.sortProjectFoldersByRecentActivity {
            settings.sortProjectFoldersByRecentActivity = false
        }
        saveCustomFolderOrder()
    }

    @discardableResult
    func anchorAndRegisterVisibleFolders(from items: [ConversationItem]) -> Bool {
        // Never anchor Demo Mode workspaces or auto-re-anchor when custom folder order is off;
        // otherwise switching Desktop/Web back to automatic sort would get reverted on the next poll.
        guard !settings.isDemoMode, folderOrderAnchored, !items.isEmpty else { return false }
        var earliestByFolder: [String: Date] = [:]
        var seenOrder: [String] = []
        for item in items where !item.isSubagent && !item.isSideQuestion && !item.isArchived {
            let fid = item.manualFolderID
            guard fid != ConversationItem.manualChatFolderID && !item.isPureChat else { continue }
            guard !Self.isLeakedDemoFolderID(fid) else { continue }
            let created = item.serverCreatedAt
            if let prev = earliestByFolder[fid] {
                if created < prev { earliestByFolder[fid] = created }
            } else {
                earliestByFolder[fid] = created
                seenOrder.append(fid)
            }
        }
        guard !seenOrder.isEmpty else { return false }

        let savedSet = Set(customFolderOrder)
        let brandNew = seenOrder
            .filter { !savedSet.contains($0) }
            .sorted { (earliestByFolder[$0] ?? .distantPast) > (earliestByFolder[$1] ?? .distantPast) }
        if !brandNew.isEmpty {
            customFolderOrder = brandNew + customFolderOrder
            saveCustomFolderOrder()
            return true
        }
        return false
    }

    public func reorderableFolderPeerCount(for folderID: String, in sections: [WorkspaceSection]) -> Int {
        guard let target = sections.first(where: { $0.id == folderID }), target.supportsProjectActions else { return 0 }
        return sections.filter { $0.supportsProjectActions && $0.isPinned == target.isPinned }.count
    }

    public func canMoveFolder(_ folderID: String, down: Bool, in sections: [WorkspaceSection]) -> Bool {
        guard let target = sections.first(where: { $0.id == folderID }), target.supportsProjectActions else { return false }
        let peers = sections.filter { $0.supportsProjectActions && $0.isPinned == target.isPinned }
        guard let idx = peers.firstIndex(where: { $0.id == folderID }) else { return false }
        return peers.indices.contains(idx + (down ? 1 : -1))
    }

    func commitReorderedProjectPeers(
        _ reordered: [String],
        movedIsPinned: Bool,
        in sections: [WorkspaceSection]
    ) {
        var nextOrder = customFolderOrder
        if !folderOrderAnchored || (settings.conversationListOrder != .creationTime && settings.sortProjectFoldersByRecentActivity) {
            let existingOrderSet = Set(nextOrder)
            let oppositePeers = sections
                .filter { section in
                    section.supportsProjectActions
                        && section.isPinned != movedIsPinned
                        && !(section.isPureChat && !existingOrderSet.contains(section.id))
                }
                .map(\.id)
            if oppositePeers.count >= 2 {
                nextOrder = ConversationManualOrder.merging(oppositePeers, into: nextOrder)
            }
        }
        customFolderOrder = ConversationManualOrder.merging(reordered, into: nextOrder)
        folderOrderAnchored = !customFolderOrder.isEmpty
        if settings.sortProjectFoldersByRecentActivity {
            settings.sortProjectFoldersByRecentActivity = false
        }
        saveCustomFolderOrder()
    }

    public func moveFolder(_ folderID: String, down: Bool, in sections: [WorkspaceSection]) {
        guard let target = sections.first(where: { $0.id == folderID }), target.supportsProjectActions else { return }
        let peers = sections.filter { $0.supportsProjectActions && $0.isPinned == target.isPinned }.map(\.id)
        guard let from = peers.firstIndex(of: folderID) else { return }
        let neighbor = from + (down ? 1 : -1)
        guard peers.indices.contains(neighbor) else { return }
        var reordered = peers
        reordered.move(fromOffsets: IndexSet(integer: from), toOffset: neighbor + (down ? 1 : 0))
        guard reordered != peers else { return }
        commitReorderedProjectPeers(reordered, movedIsPinned: target.isPinned, in: sections)
    }

    @discardableResult
    public func moveFolder(
        _ sourceFolderID: String,
        relativeTo targetFolderID: String,
        after: Bool,
        in sections: [WorkspaceSection],
        gatewayEpoch: UInt64
    ) -> Bool {
        guard canDragReorderFolders,
              GatewayRuntimeState.shared.epoch == gatewayEpoch,
              sourceFolderID != targetFolderID,
              let source = sections.first(where: { $0.id == sourceFolderID }),
              let target = sections.first(where: { $0.id == targetFolderID }),
              source.supportsProjectActions,
              target.supportsProjectActions,
              source.isPinned == target.isPinned else {
            return false
        }
        let peers = sections.filter { $0.supportsProjectActions && $0.isPinned == target.isPinned }.map(\.id)
        guard let from = peers.firstIndex(of: sourceFolderID),
              let anchor = peers.firstIndex(of: targetFolderID) else {
            return false
        }
        var reordered = peers
        reordered.move(fromOffsets: IndexSet(integer: from), toOffset: anchor + (after ? 1 : 0))
        guard reordered != peers else { return false }
        commitReorderedProjectPeers(reordered, movedIsPinned: target.isPinned, in: sections)
        return true
    }

    static func shortenedFolderPath(_ uri: String?, fallbackID: String) -> String? {
        if let uri, !uri.isEmpty {
            let rawPath = URL(string: uri)?.path(percentEncoded: false)
                ?? uri.replacingOccurrences(of: "file://", with: "")
            let components = rawPath.split(separator: "/").map(String.init)
            if components.count >= 2 {
                return components.suffix(2).joined(separator: "/")
            }
            if !rawPath.isEmpty {
                return rawPath
            }
        }
        if let suffix = fallbackID.split(separator: ":").last, !suffix.isEmpty {
            return String(suffix.prefix(8))
        }
        return nil
    }

    public func makeWorkspaceSections(from items: [ConversationItem]) -> [WorkspaceSection] {
        makeWorkspaceSections(from: items, groupBy: settings.conversationGroupBy)
    }

    public func makeWorkspaceSections(
        from items: [ConversationItem],
        groupBy: AppSettings.ConversationGroupBy
    ) -> [WorkspaceSection] {
        guard groupBy != .none else { return [] }
        let allGroups = Self.groupConversationsWithBranches(items)
        guard !allGroups.isEmpty else { return [] }

        // In Project grouping (outside Archived scope), aggregate all pinned root conversations
        // into a dedicated top "Pinned" section matching Desktop Antigravity & Desktop Web,
        // without duplicating them inside their originating project folders below.
        let extractPinnedSection = groupBy == .project && selectedWorkspaceFilter != .archived
        let pinnedGroupsRaw: [BranchGroup]
        let bucketInputGroups: [BranchGroup]
        if extractPinnedSection {
            var pinned: [BranchGroup] = []
            var regular: [BranchGroup] = []
            regular.reserveCapacity(allGroups.count)
            for group in allGroups {
                if group.root.isPinned && !group.root.isDraft && !group.root.isArchived {
                    pinned.append(group)
                } else {
                    regular.append(group)
                }
            }
            pinnedGroupsRaw = pinned
            bucketInputGroups = regular
        } else {
            pinnedGroupsRaw = []
            bucketInputGroups = allGroups
        }

        struct RawBucket {
            let id: String
            let title: String
            let workspaceName: String
            var workspaceURI: String?
            var projectID: String?
            let iconName: String
            let sortRank: Int
            let isPureChat: Bool
            var isScheduledTask: Bool
            var firstGroupIndex: Int
            var latestActivityAt: Date
            var earliestCreatedAt: Date
            var hasNeedsAction: Bool
            var groups: [BranchGroup]
        }

        var bucketOrder: [String] = []
        var buckets: [String: RawBucket] = [:]

        let orderMode = settings.conversationListOrder
        let isLastPrompt = orderMode == .lastPrompt
        for (idx, group) in bucketInputGroups.enumerated() {
            let root = group.root
            let rootTime = isLastPrompt ? root.serverLastUserInputAt : root.serverLastModified
            let activity = group.branches.reduce(rootTime) { max($0, isLastPrompt ? $1.serverLastUserInputAt : $1.serverLastModified) }
            let created = root.serverCreatedAt
            let groupNeedsAction = root.status.needsAction || group.branches.contains(where: { $0.status.needsAction })

            let bucketID: String
            let resolvedTitle: String
            let resolvedWorkspaceName: String
            let iconName: String
            let sortRank: Int
            let isChat: Bool

            switch groupBy {
            case .project:
                bucketID = root.manualFolderID
                isChat = bucketID == ConversationItem.manualChatFolderID || root.isPureChat
                resolvedTitle = isChat
                    ? String(localized: "独立对话")
                    : (root.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        ? String(localized: "工作区")
                        : root.workspaceName)
                resolvedWorkspaceName = isChat ? "Chat" : root.workspaceName
                iconName = isChat ? "bubble.left" : (root.isScheduledTask ? "clock.arrow.circlepath" : "folder")
                sortRank = isChat ? 1 : 0
            case .repo:
                let b = root.resolvedRepoBucket
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = b.id == "repo:__none__"
            case .environment:
                let b = root.resolvedEnvironmentBucket
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = false
            case .status:
                let b: ConversationItem.GroupingBucket
                if groupNeedsAction {
                    b = ConversationItem.GroupingBucket(
                        id: "status:action",
                        title: String(localized: "待处理"),
                        iconName: "hand.raised.fill",
                        sortRank: 0
                    )
                } else {
                    b = root.resolvedStatusBucket
                }
                bucketID = b.id
                resolvedTitle = b.title
                resolvedWorkspaceName = b.title
                iconName = b.iconName
                sortRank = b.sortRank
                isChat = false
            case .none:
                continue
            }

            if var existing = buckets[bucketID] {
                if existing.workspaceURI == nil, let uri = root.workspaceURI, !uri.isEmpty {
                    existing.workspaceURI = uri
                }
                if existing.projectID == nil, let pid = root.projectID, !pid.isEmpty {
                    existing.projectID = pid
                }
                if groupBy == .project && !existing.isPureChat && root.isScheduledTask {
                    existing.isScheduledTask = true
                }
                if activity > existing.latestActivityAt {
                    existing.latestActivityAt = activity
                }
                if created < existing.earliestCreatedAt {
                    existing.earliestCreatedAt = created
                }
                if groupNeedsAction {
                    existing.hasNeedsAction = true
                }
                existing.groups.append(group)
                buckets[bucketID] = existing
            } else {
                bucketOrder.append(bucketID)
                buckets[bucketID] = RawBucket(
                    id: bucketID,
                    title: resolvedTitle,
                    workspaceName: resolvedWorkspaceName,
                    workspaceURI: root.workspaceURI,
                    projectID: root.projectID,
                    iconName: iconName,
                    sortRank: sortRank,
                    isPureChat: isChat,
                    isScheduledTask: groupBy == .project && !isChat && root.isScheduledTask,
                    firstGroupIndex: idx,
                    latestActivityAt: activity,
                    earliestCreatedAt: created,
                    hasNeedsAction: groupNeedsAction,
                    groups: [group]
                )
            }
        }

        let rawList = bucketOrder.compactMap { buckets[$0] }
        var titleCounts: [String: Int] = [:]
        for b in rawList {
            titleCounts[b.title, default: 0] += 1
        }

        let pinnedSet = groupBy == .project ? pinnedFolderIDs : []
        let applyCustomProjectOrder = groupBy == .project
            && !(orderMode != .creationTime && settings.sortProjectFoldersByRecentActivity)
        let savedFolderOrder = applyCustomProjectOrder ? customFolderOrder : []
        let savedFolderSet = Set(savedFolderOrder)

        let orderedBuckets: [RawBucket]
        if groupBy == .project {
            func sortBaseline(_ list: [RawBucket], byCreation: Bool) -> [RawBucket] {
                list.sorted { a, b in
                    // Keep standalone chat below project workspaces unless user explicitly custom-ordered or pinned it (matches Desktop/Web)
                    let aBottomChat = a.isPureChat && !pinnedSet.contains(a.id) && !savedFolderSet.contains(a.id)
                    let bBottomChat = b.isPureChat && !pinnedSet.contains(b.id) && !savedFolderSet.contains(b.id)
                    if aBottomChat != bBottomChat {
                        return !aBottomChat
                    }
                    let aTime = byCreation ? a.earliestCreatedAt : a.latestActivityAt
                    let bTime = byCreation ? b.earliestCreatedAt : b.latestActivityAt
                    if aTime != bTime {
                        return aTime > bTime
                    }
                    let cmp = a.title.localizedCaseInsensitiveCompare(b.title)
                    if cmp != .orderedSame {
                        return cmp == .orderedAscending
                    }
                    return a.id < b.id
                }
            }

            let pinnedBuckets: [RawBucket] = {
                let base = rawList.filter { pinnedSet.contains($0.id) }
                let baseline = sortBaseline(base, byCreation: orderMode == .creationTime)
                return ConversationManualOrder.applyingOrderedIDs(savedFolderOrder, to: baseline, id: \.id)
            }()

            let unpinnedBuckets: [RawBucket] = {
                let base = rawList.filter { !pinnedSet.contains($0.id) }
                let baseline = sortBaseline(base, byCreation: orderMode == .creationTime)
                let chatAtBottom = baseline.filter { $0.isPureChat && !savedFolderSet.contains($0.id) }
                let regular = baseline.filter { !($0.isPureChat && !savedFolderSet.contains($0.id)) }
                return ConversationManualOrder.applyingOrderedIDs(savedFolderOrder, to: regular, id: \.id) + chatAtBottom
            }()

            orderedBuckets = pinnedBuckets + unpinnedBuckets
        } else {
            let byCreation = orderMode == .creationTime
            orderedBuckets = rawList.sorted { a, b in
                if a.sortRank != b.sortRank {
                    return a.sortRank < b.sortRank
                }
                let aTime = byCreation ? a.earliestCreatedAt : a.latestActivityAt
                let bTime = byCreation ? b.earliestCreatedAt : b.latestActivityAt
                if aTime != bTime {
                    return aTime > bTime
                }
                let cmp = a.title.localizedCaseInsensitiveCompare(b.title)
                if cmp != .orderedSame {
                    return cmp == .orderedAscending
                }
                return a.id < b.id
            }
        }

        let isSearching = !searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || selectedStatusFilter != .all
        let ranks = manualOrder

        var resultSections: [WorkspaceSection] = []
        resultSections.reserveCapacity(orderedBuckets.count + (pinnedGroupsRaw.isEmpty ? 0 : 1))

        if !pinnedGroupsRaw.isEmpty {
            let orderedPinned = ConversationManualOrder.applyingOrderedIDs(
                pinnedConversationOrder,
                to: pinnedGroupsRaw,
                id: \.root.id
            )
            let pinnedID = Self.pinnedConversationsSectionID
            let collapsed = selectedStatusFilter != .all ? false : isFolderCollapsed(pinnedID)
            let isOverflowExpanded = expandedOverflowFolderIDs.contains(overflowFolderKey(pinnedID))
            let shouldTruncate = !isSearching
                && !isOverflowExpanded
                && orderedPinned.count >= Self.folderOverflowThreshold
            let visible = shouldTruncate ? Array(orderedPinned.prefix(Self.folderPreviewLimit)) : orderedPinned
            let hidden = shouldTruncate ? Array(orderedPinned.dropFirst(Self.folderPreviewLimit)) : []
            let pinnedTitle = String(localized: "已固定")
            resultSections.append(WorkspaceSection(
                id: pinnedID,
                title: pinnedTitle,
                subtitle: nil,
                workspaceName: pinnedTitle,
                workspaceURI: nil,
                projectID: nil,
                groupBy: groupBy,
                iconName: "pin.fill",
                isPureChat: false,
                isScheduledTask: false,
                isPinned: false,
                isPinnedSection: true,
                isCollapsed: collapsed,
                groups: orderedPinned,
                visibleGroups: visible,
                hiddenGroups: hidden,
                isOverflowExpanded: isOverflowExpanded && orderedPinned.count >= Self.folderOverflowThreshold,
                hasCustomOrder: false
            ))
        }

        resultSections.append(contentsOf: orderedBuckets.map { bucket in
            let collapsed = selectedStatusFilter != .all ? false : isFolderCollapsed(bucket.id)
            let isOverflowExpanded = expandedOverflowFolderIDs.contains(overflowFolderKey(bucket.id))
            let shouldTruncate = !isSearching
                && !isOverflowExpanded
                && bucket.groups.count >= Self.folderOverflowThreshold
            let visible = shouldTruncate ? Array(bucket.groups.prefix(Self.folderPreviewLimit)) : bucket.groups
            let hidden = shouldTruncate ? Array(bucket.groups.dropFirst(Self.folderPreviewLimit)) : []
            let subtitle: String?
            if groupBy == .project && (titleCounts[bucket.title] ?? 0) > 1 {
                subtitle = Self.shortenedFolderPath(bucket.workspaceURI, fallbackID: bucket.id)
            } else {
                subtitle = nil
            }
            let hasCustom = groupBy == .project && ConversationManualOrder.hasSavedOrder(
                for: bucket.id,
                sample: bucket.groups.first?.root,
                in: ranks
            )
            return WorkspaceSection(
                id: bucket.id,
                title: bucket.title,
                subtitle: subtitle,
                workspaceName: bucket.workspaceName,
                workspaceURI: groupBy == .project ? bucket.workspaceURI : nil,
                projectID: groupBy == .project ? bucket.projectID : nil,
                groupBy: groupBy,
                iconName: bucket.iconName,
                isPureChat: bucket.isPureChat,
                isScheduledTask: bucket.isScheduledTask,
                isPinned: pinnedSet.contains(bucket.id),
                isPinnedSection: false,
                isCollapsed: collapsed,
                groups: bucket.groups,
                visibleGroups: visible,
                hiddenGroups: hidden,
                isOverflowExpanded: isOverflowExpanded && bucket.groups.count >= Self.folderOverflowThreshold,
                hasCustomOrder: hasCustom
            )
        })
        return resultSections
    }

    public struct StatusFilterCounts: Equatable, Sendable {
        public var all: Int = 0
        public var running: Int = 0
        public var needsAction: Int = 0
        public var error: Int = 0
        public var completed: Int = 0

        public func count(for filter: StatusQuickFilter) -> Int {
            switch filter {
            case .all: return all
            case .running: return running
            case .needsAction: return needsAction
            case .error: return error
            case .completed: return completed
            }
        }
    }

    public enum BranchAggregateStatus: Equatable, Sendable {
        case action
        case error
        case working
        case draft
        case unread
        case none
    }

    public enum ListDisplayRow: Identifiable, Sendable {
        case workspaceHeader(WorkspaceSection, isFirstSection: Bool)
        case workspaceOverflow(WorkspaceSection)
        case conversation(
            ConversationItem,
            hasAttachedBranches: Bool,
            isInWorkspaceFolder: Bool,
            overflowFolderID: String?,
            peerIndex: Int,
            peerCount: Int
        )
        case branchDrawer(
            parentId: String,
            branches: [ConversationItem],
            isExpanded: Bool,
            aggregateStatus: BranchAggregateStatus
        )

        public var id: String {
            switch self {
            case .workspaceHeader(let section, _):
                return "ws-header-\(section.id)"
            case .workspaceOverflow(let section):
                return "ws-overflow-\(section.id)"
            case .conversation(let item, _, _, _, _, _):
                return item.id
            case .branchDrawer(let parentId, _, _, _):
                return "btw-drawer-\(parentId)"
            }
        }
    }

    public struct DerivedListSnapshot: Sendable {
        public let visible: [ConversationItem]
        public let workspaceFiltered: [ConversationItem]
        public let activeDraftIDs: Set<String>
        public let statusCounts: StatusFilterCounts
        public let isQueryEmpty: Bool
        public let filtered: [ConversationItem]
        public let allUnfilteredSections: [WorkspaceSection]
        public let workspaceSections: [WorkspaceSection]
        public let headerSections: [WorkspaceSection]
        public let displayRows: [ListDisplayRow]
        public let firstConversationId: String?
        public let overflowExpandedFolderIDs: Set<String>
    }

    struct FilteredCacheKey: Equatable {
        let conversationsRevision: UInt64
        let archivedItemsRevision: UInt64
        let serverArchivedCount: Int?
        let archivedLoadedQuery: String
        let archivedCompletedQuery: String
        let deleteTombstoneRevision: UInt64
        let deletedTombstonesRevision: UInt64
        let selectedWorkspaceFilter: WorkspaceFilter?
        let selectedStatusFilter: StatusQuickFilter
        let searchQuery: String
    }

    struct DerivedListSnapshotKey: Equatable {
        let filteredKey: FilteredCacheKey
        let draftsVersion: Int
        let groupBy: AppSettings.ConversationGroupBy
        let listOrder: AppSettings.ConversationListOrder
        let sortProjectFoldersByRecentActivity: Bool
        let profileStorageSuffix: String
        let manualOrderRevision: UInt64
        let isFolderReorderCollapseActive: Bool
        let folderStateRevision: UInt64
        let branchExpansionRevision: UInt64
    }

    public static func computeStatusFilterCounts(from base: [ConversationItem]) -> StatusFilterCounts {
        var counts = StatusFilterCounts()
        counts.all = base.count
        for item in base {
            if item.status.needsAction {
                counts.needsAction += 1
            } else if item.isWorking {
                counts.running += 1
            } else if item.status.isError {
                counts.error += 1
            } else if item.isUnread {
                counts.needsAction += 1
            } else {
                counts.completed += 1
            }
        }
        return counts
    }

    public func computeStatusFilterCounts(activeDraftIDs: Set<String>? = nil) -> StatusFilterCounts {
        Self.computeStatusFilterCounts(from: workspaceFilteredConversations)
    }

    public static func aggregateBranchStatus(for branches: [ConversationItem], activeDraftIDs: Set<String>) -> BranchAggregateStatus {
        if branches.contains(where: { $0.status.needsAction }) { return .action }
        if branches.contains(where: { $0.status.isError }) { return .error }
        if branches.contains(where: { $0.isWorking }) { return .working }
        if branches.contains(where: { $0.isDraft || activeDraftIDs.contains($0.id) }) { return .draft }
        if branches.contains(where: { $0.isUnread }) { return .unread }
        return .none
    }

    func appendDisplayGroupRows(
        _ groups: [BranchGroup],
        allFolderGroups: [BranchGroup],
        isInWorkspaceFolder: Bool,
        overflowFolderID: String? = nil,
        activeDraftIDs: Set<String>,
        into rows: inout [ListDisplayRow]
    ) {
        var peerBucketIDs: [Bool: [String]] = [true: [], false: []]
        for g in allFolderGroups where !g.root.isDraft {
            peerBucketIDs[g.root.isPinned, default: []].append(g.root.id)
        }
        var peerIndexByID: [String: (index: Int, count: Int)] = [:]
        for (_, ids) in peerBucketIDs {
            let cnt = ids.count
            for (i, id) in ids.enumerated() {
                peerIndexByID[id] = (i, cnt)
            }
        }

        for group in groups {
            let hasBranches = !group.branches.isEmpty
            let meta = peerIndexByID[group.root.id] ?? (0, 0)
            rows.append(.conversation(
                group.root,
                hasAttachedBranches: hasBranches,
                isInWorkspaceFolder: isInWorkspaceFolder,
                overflowFolderID: overflowFolderID,
                peerIndex: meta.index,
                peerCount: meta.count
            ))
            if hasBranches {
                let agg = Self.aggregateBranchStatus(for: group.branches, activeDraftIDs: activeDraftIDs)
                let isExpanded = isBranchGroupExpanded(
                    parentId: group.root.id,
                    hasAction: agg == .action
                )
                rows.append(.branchDrawer(
                    parentId: group.root.id,
                    branches: group.branches,
                    isExpanded: isExpanded,
                    aggregateStatus: agg
                ))
            }
        }
    }

    func buildDisplayRows(
        isGrouped: Bool,
        sections: [WorkspaceSection],
        filteredConversations: [ConversationItem],
        activeDraftIDs: Set<String>
    ) -> [ListDisplayRow] {
        if isGrouped {
            var rows: [ListDisplayRow] = []
            rows.reserveCapacity(sections.count * 4)
            for (idx, section) in sections.enumerated() {
                rows.append(.workspaceHeader(section, isFirstSection: idx == 0))
                if !section.isCollapsed {
                    appendDisplayGroupRows(
                        section.visibleGroups,
                        allFolderGroups: section.groups,
                        isInWorkspaceFolder: !section.isPinnedSection,
                        overflowFolderID: section.isOverflowExpanded ? section.id : nil,
                        activeDraftIDs: activeDraftIDs,
                        into: &rows
                    )
                    if section.hiddenOverflowCount > 0 || section.isOverflowExpanded {
                        if !section.isOverflowExpanded,
                           case .conversation(let lastItem, false, let inFolder, let overflowID, let peerIdx, let peerCnt) = rows.last {
                            rows[rows.count - 1] = .conversation(
                                lastItem,
                                hasAttachedBranches: true,
                                isInWorkspaceFolder: inFolder,
                                overflowFolderID: overflowID,
                                peerIndex: peerIdx,
                                peerCount: peerCnt
                            )
                        }
                        rows.append(.workspaceOverflow(section))
                    }
                }
            }
            return rows
        }

        let groups = Self.groupConversationsWithBranches(filteredConversations)
        var rows: [ListDisplayRow] = []
        rows.reserveCapacity(groups.count * 2)
        var byFolder: [String: [BranchGroup]] = [:]
        var pinnedFlatGroups: [BranchGroup] = []
        for g in groups {
            if g.root.isPinned {
                pinnedFlatGroups.append(g)
            } else {
                byFolder[g.root.manualFolderID, default: []].append(g)
            }
        }
        var peerIndexByID: [String: (index: Int, count: Int)] = [:]
        let pinnedIDs = pinnedFlatGroups.filter { !$0.root.isDraft }.map(\.root.id)
        for (i, id) in pinnedIDs.enumerated() {
            peerIndexByID[id] = (i, pinnedIDs.count)
        }
        for (_, folderGroups) in byFolder {
            let ids = folderGroups.filter { !$0.root.isDraft }.map(\.root.id)
            for (i, id) in ids.enumerated() {
                peerIndexByID[id] = (i, ids.count)
            }
        }
        for group in groups {
            let hasBranches = !group.branches.isEmpty
            let meta = peerIndexByID[group.root.id] ?? (0, 0)
            rows.append(.conversation(
                group.root,
                hasAttachedBranches: hasBranches,
                isInWorkspaceFolder: false,
                overflowFolderID: nil,
                peerIndex: meta.index,
                peerCount: meta.count
            ))
            if hasBranches {
                let agg = Self.aggregateBranchStatus(for: group.branches, activeDraftIDs: activeDraftIDs)
                let isExpanded = isBranchGroupExpanded(
                    parentId: group.root.id,
                    hasAction: agg == .action
                )
                rows.append(.branchDrawer(
                    parentId: group.root.id,
                    branches: group.branches,
                    isExpanded: isExpanded,
                    aggregateStatus: agg
                ))
            }
        }
        return rows
    }

    func makeCurrentFilteredCacheKey() -> FilteredCacheKey {
        // Touch observed properties so SwiftUI Observation registers dependencies even on cache hit.
        let _ = conversations.count
        let _ = archivedPageItems.count
        let _ = pendingDeleteCascadeIDs.count
        let _ = recentlyDeletedIDs.count
        return FilteredCacheKey(
            conversationsRevision: conversationsRevision,
            archivedItemsRevision: archivedItemsRevision,
            serverArchivedCount: serverArchivedCount,
            archivedLoadedQuery: archivedLoadedQuery,
            archivedCompletedQuery: archivedCompletedQuery,
            deleteTombstoneRevision: deleteTombstoneRevision,
            deletedTombstonesRevision: cacheManager.deletedTombstonesRevision,
            selectedWorkspaceFilter: selectedWorkspaceFilter,
            selectedStatusFilter: selectedStatusFilter,
            searchQuery: searchQuery
        )
    }

    func computeFilteredConversations(
        baseScoped: [ConversationItem],
        activeDraftIDs: Set<String>?
    ) -> [ConversationItem] {
        let q = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let baseById = Dictionary(baseScoped.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let allById = Dictionary(conversations.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })

        func includeParentAncestors(for matched: [ConversationItem], pool: [ConversationItem], poolById: [String: ConversationItem]) -> [ConversationItem] {
            var includedIds = Set(matched.map(\.id))
            var extraAncestors: [ConversationItem] = []
            for item in matched where item.isSideQuestion {
                var parentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines)
                var visited: Set<String> = [item.id]
                while let pid = parentId, !pid.isEmpty, visited.insert(pid).inserted {
                    if let parent = poolById[pid] {
                        includedIds.insert(parent.id)
                        parentId = parent.isSideQuestion ? parent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines) : nil
                    } else if let globalParent = allById[pid], !globalParent.isArchived {
                        if includedIds.insert(globalParent.id).inserted {
                            extraAncestors.append(globalParent)
                        }
                        parentId = globalParent.isSideQuestion ? globalParent.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines) : nil
                    } else {
                        break
                    }
                }
            }
            let ordered = pool.filter { includedIds.contains($0.id) }
            return extraAncestors.isEmpty ? ordered : (ordered + extraAncestors)
        }

        let statusScoped: [ConversationItem]
        if selectedStatusFilter == .all {
            statusScoped = baseScoped
        } else {
            let filter = selectedStatusFilter
            let draftKeys = activeDraftIDs ?? cacheManager.activeDraftKeys()
            let directMatched = baseScoped.filter { item in
                let hasLocalDraft = item.isDraft || draftKeys.contains(item.id)
                return filter.matches(item, hasLocalDraft: hasLocalDraft)
            }
            statusScoped = includeParentAncestors(for: directMatched, pool: baseScoped, poolById: baseById)
        }
        if q.isEmpty { return Self.arrangeBranchTree(statusScoped) }
        // Server-side paginated archive search already matched title/summary/workspace/id on the gateway.
        if selectedWorkspaceFilter == .archived && serverArchivedCount != nil && archivedLoadedQuery.lowercased() == q {
            return Self.arrangeBranchTree(statusScoped)
        }
        let statusById = Dictionary(statusScoped.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        let matched = statusScoped.filter {
            $0.title.lowercased().contains(q) ||
            $0.workspaceName.lowercased().contains(q) ||
            ($0.branchParentTitle?.lowercased().contains(q) ?? false) ||
            $0.id.lowercased().contains(q)
        }
        let withParents = includeParentAncestors(for: matched, pool: statusScoped, poolById: statusById)
        return Self.arrangeBranchTree(withParents)
    }

    public func derivedListSnapshot(draftsVersion: Int) -> DerivedListSnapshot {
        let filteredKey = makeCurrentFilteredCacheKey()
        // Touch remaining observed folder/branch/settings properties so SwiftUI Observation tracks them on cache hit.
        let _ = expandedFolderIDs.count
        let _ = collapsedFolderIDs.count
        let _ = nonProjectExpandedFolderIDs.count
        let _ = nonProjectCollapsedFolderIDs.count
        let _ = searchCollapsedFolderIDs.count
        let _ = pinnedFolderIDs.count
        let _ = customFolderOrder.count
        let _ = expandedOverflowFolderIDs.count
        let _ = expandedBranchParentIDs.count
        let _ = searchCollapsedBranchParentIDs.count
        let _ = manuallyCollapsedActionBranchParentIDs.count
        let groupBy = settings.conversationGroupBy
        let listOrder = settings.conversationListOrder
        let sortProjectFoldersByActivity = settings.sortProjectFoldersByRecentActivity
        let key = DerivedListSnapshotKey(
            filteredKey: filteredKey,
            draftsVersion: draftsVersion,
            groupBy: groupBy,
            listOrder: listOrder,
            sortProjectFoldersByRecentActivity: sortProjectFoldersByActivity,
            profileStorageSuffix: profileStorageSuffix,
            manualOrderRevision: manualOrderRevision,
            isFolderReorderCollapseActive: isFolderReorderCollapseActive,
            folderStateRevision: folderStateRevision,
            branchExpansionRevision: branchExpansionRevision
        )
        if let cached = _cachedDerivedListSnapshot, cached.key == key {
            return cached.snapshot
        }

        let base = resolvedBaseVisibility()
        let visible = base.visible
        let workspaceFiltered: [ConversationItem]
        if let filter = selectedWorkspaceFilter {
            if filter.isArchived {
                workspaceFiltered = base.archived
            } else {
                workspaceFiltered = visible.filter { filter.matches($0) }
            }
        } else {
            workspaceFiltered = visible
        }

        var activeDraftIDs = cacheManager.activeDraftKeys()
        for item in visible where item.isDraft {
            activeDraftIDs.insert(item.id)
        }
        let statusCounts = Self.computeStatusFilterCounts(from: workspaceFiltered)
        let isQueryEmpty = searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty

        let filtered: [ConversationItem]
        if let cachedFiltered = _cachedFilteredConversations, cachedFiltered.key == filteredKey {
            filtered = cachedFiltered.items
        } else {
            let computed = computeFilteredConversations(baseScoped: workspaceFiltered, activeDraftIDs: activeDraftIDs)
            _cachedFilteredConversations = (filteredKey, computed)
            filtered = computed
        }

        let isGrouped = (selectedWorkspaceFilter == nil || selectedWorkspaceFilter == .archived) && groupBy != .none
        let allUnfilteredSections = (isGrouped && selectedStatusFilter != .all)
            ? makeWorkspaceSections(from: workspaceFiltered, groupBy: groupBy)
            : []
        let workspaceSections = isGrouped
            ? makeWorkspaceSections(from: filtered, groupBy: groupBy)
            : []
        let headerSections = allUnfilteredSections.isEmpty ? workspaceSections : allUnfilteredSections
        let displayRows = buildDisplayRows(
            isGrouped: isGrouped,
            sections: workspaceSections,
            filteredConversations: filtered,
            activeDraftIDs: activeDraftIDs
        )
        let firstConversationId = displayRows.lazy.compactMap { row -> String? in
            if case .conversation(let item, _, _, _, _, _) = row { return item.id }
            return nil
        }.first
        let overflowExpandedFolderIDs = Set(workspaceSections.filter { !$0.isCollapsed && $0.isOverflowExpanded }.map(\.id))

        let snapshot = DerivedListSnapshot(
            visible: visible,
            workspaceFiltered: workspaceFiltered,
            activeDraftIDs: activeDraftIDs,
            statusCounts: statusCounts,
            isQueryEmpty: isQueryEmpty,
            filtered: filtered,
            allUnfilteredSections: allUnfilteredSections,
            workspaceSections: workspaceSections,
            headerSections: headerSections,
            displayRows: displayRows,
            firstConversationId: firstConversationId,
            overflowExpandedFolderIDs: overflowExpandedFolderIDs
        )
        _cachedDerivedListSnapshot = (key, snapshot)
        return snapshot
    }

    @MainActor
    public func setConversationUnread(for item: ConversationItem, unread: Bool) async {
        guard !item.isDraft, !item.isSideQuestion, !item.isArchived, let url = settings.serverURL else { return }
        if let idx = conversations.firstIndex(where: { $0.id == item.id }) {
            conversations[idx] = conversations[idx].withUnread(unread)
        }
        if unread {
            cacheManager.markConversationAsUnread(cascadeId: item.id)
        } else {
            cacheManager.markConversationAsRead(cascadeId: item.id)
        }
        do {
            try await apiClient.setConversationUnread(cascadeId: item.id, unread: unread, baseURL: url)
        } catch {
            // Best-effort refresh on next poll
        }
    }

    /// Unread items inside the "待处理" (needsAction) bucket that can be cleared via mark-as-read
    /// without touching genuine approval/interaction-required sessions.
    public func unreadMarkableItems(in items: [ConversationItem]) -> [ConversationItem] {
        items.filter { item in
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: item.isDraft,
                isSideQuestion: item.isSideQuestion,
                isSubagent: item.isSubagent,
                isArchived: item.isArchived,
                isWorking: item.isWorking,
                needsAction: item.status.needsAction,
                isError: item.status.isError,
                isUnread: item.isUnread
            )
        }
    }

    @MainActor
    @discardableResult
    public func markAllUnreadAsRead(in items: [ConversationItem]) async -> Int {
        guard !isMarkingAllRead else { return 0 }
        let targets = unreadMarkableItems(in: items)
        guard !targets.isEmpty else { return 0 }

        let startEpoch = GatewayRuntimeState.shared.epoch
        isMarkingAllRead = true
        defer {
            if GatewayRuntimeState.shared.epoch == startEpoch {
                isMarkingAllRead = false
            }
        }

        let plan = ConversationBatchReadPolicy.makeBatchPlan(
            items: targets.map { ($0.id, $0.lastModified) },
            isDeleted: { cacheManager.isDeletedConversation(cascadeId: $0) }
        )
        guard !plan.localEntries.isEmpty else { return 0 }
        let targetIdSet = Set(plan.localEntries.map(\.cascadeId))

        // Batch optimistic update in a single write so SwiftUI refreshes once.
        var updated = conversations
        var changed = false
        for idx in updated.indices where targetIdSet.contains(updated[idx].id) && updated[idx].isUnread {
            updated[idx] = updated[idx].withUnread(false)
            changed = true
        }
        if changed {
            conversations = updated
        }
        cacheManager.markConversationsAsRead(plan.localEntries)
        for entry in plan.localEntries {
            ActivityManager.shared.dismissCompletedActivityIfRead(for: entry.cascadeId)
        }

        guard settings.isPaired, let url = settings.serverURL else {
            return 0
        }
        let failedCount = await apiClient.markConversationsAsRead(
            items: targets.map { ($0.id, $0.lastModified) },
            baseURL: url
        )
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return 0 }
        conversationsListETag = nil
        return failedCount
    }

    public var filteredConversations: [ConversationItem] {
        let key = makeCurrentFilteredCacheKey()
        if let cached = _cachedFilteredConversations, cached.key == key {
            return cached.items
        }
        let computed = computeFilteredConversations(baseScoped: workspaceFilteredConversations, activeDraftIDs: nil)
        _cachedFilteredConversations = (key, computed)
        return computed
    }
    
    public func reloadFromCache(onlyIfNoNewerFetchSince: CFTimeInterval? = nil) {
        if let since = onlyIfNoNewerFetchSince, lastNetworkFetchCommitAt >= since {
            return
        }
        let drafts = cacheManager.loadLocalDraftConversations()
        let cached = cacheManager.loadConversations().filter { !$0.isSubagent && !$0.isDraft }
        let draftIds = Set(drafts.map(\.id))
        let nonDraftCached = cached.filter { !draftIds.contains($0.id) }
        if !nonDraftCached.isEmpty || !drafts.isEmpty {
            let pinnedIds = cacheManager.getPinnedConversationIDs()
            let all = applyArchiveOverrides(
                (drafts + nonDraftCached).map { $0.withPinned(pinnedIds.contains($0.id)) },
                fetchedAt: .distantFuture
            )
            let sorted = sortItems(all)
            if self.conversations != sorted {
                self.conversations = sorted
                self.markReorderedNow()
            }
        } else if self.conversations.contains(where: \.isDraft) {
            self.conversations.removeAll(where: \.isDraft)
        }
    }
    
    @MainActor
    public func resumeActive() async {
        let now = Date()
        guard now.timeIntervalSince(lastResumeTime) > 1.0 else { return }
        lastResumeTime = now

        ConnectionManager.shared.ensureStarted()
        ConnectionManager.shared.noteForegroundResume()
        reloadFromCache()

        if settings.isPaired && !settings.isDemoMode {
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(timeout: 0.65)
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            } else {
                // Don't trust an old green dot after the app was suspended: reconnect when the heartbeat went stale.
                eventsClient.reconnectIfStale()
                let probeStale = ConnectionManager.shared.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
                let needsVpnLanCheck: Bool = {
                    guard ConnectionManager.shared.isVpnActive, !ConnectionManager.shared.isDirectWifi else {
                        return false
                    }
                    let hasDirectCandidate = (NetworkStatus.normalizedEndpointKey(settings.lanServerURL) != nil)
                        || (settings.customServerURL.map { NetworkTransport.isLocalOrPrivateHost($0) } ?? false)
                    guard hasDirectCandidate else {
                        return false
                    }
                    let activeIsPrivateDirect = settings.activeServerURL.map { NetworkTransport.isLocalOrPrivateHost($0) } ?? false
                    return !activeIsPrivateDirect
                }()
                if probeStale || needsVpnLanCheck || !eventsClient.isConnected || quotaResponse?.hasDisplayableCurrentAccountQuota != true {
                    Task {
                        await ConnectionManager.shared.probeEndpoints()
                    }
                }
            }
        } else {
            eventsClient.reconnectIfStale()
        }

        await fetchConversations(
            isBackgroundPoll: !conversations.isEmpty,
            bypassETag: syncWarningMessage != nil
        )
        Task {
            await RoamingDraftSyncManager.shared.pullIncrementalIfPaired()
        }
    }

    @MainActor
    public func pullToRefresh() async {
        guard settings.isPaired else { return }
        ConnectionManager.shared.ensureStarted()
        if !settings.isDemoMode {
            let isLinkUnhealthy = !eventsClient.isConnected
                || eventsClient.linkState() != .connected
                || syncWarningMessage != nil
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(
                force: isLinkUnhealthy,
                timeout: 0.65
            )
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            } else if isLinkUnhealthy {
                let before = normalizedCurrentRouteURL()
                _ = await ConnectionManager.shared.probeEndpoints()
                let after = normalizedCurrentRouteURL()
                if after != before {
                    lastNotifiedRouteURL = after
                    eventsClient.reconnect(onlyIfStarted: true)
                } else {
                    eventsClient.reconnectIfStale()
                }
            } else {
                eventsClient.reconnectIfStale()
            }
        }
        // Manual pull-to-refresh always bypasses ETag so the user gets a guaranteed fresh snapshot.
        conversationsListETag = nil
        await fetchConversationsInternal(
            isBackgroundPoll: false,
            bypassETag: true,
            isUserInitiated: true,
            retryToken: nil
        )
        Task {
            await RoamingDraftSyncManager.shared.pullIncrementalIfPaired(force: true)
        }
    }
    
}
