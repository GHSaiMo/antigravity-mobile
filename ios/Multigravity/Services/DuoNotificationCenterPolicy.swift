import Foundation

/// Configurable tap destination for system push notifications on iPhone Duo.
public nonisolated enum DuoNotificationTapBehavior: String, CaseIterable, Codable, Sendable {
    case directToSession = "direct_to_session"
    case notificationCenter = "notification_center"

    public static func normalized(_ raw: String?) -> DuoNotificationTapBehavior {
        guard let raw else { return .directToSession }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return DuoNotificationTapBehavior(rawValue: trimmed) ?? .directToSession
    }
}

/// Semantic alert categories surfaced inside the iPhone Duo Notification Center.
public nonisolated enum DuoNotificationCategory: String, CaseIterable, Codable, Sendable {
    case approval
    case completed
    case failed
    case compact
    case quota

    public static func from(wsAlertKind: String, title: String = "", body: String = "") -> DuoNotificationCategory {
        let k = wsAlertKind.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch k {
        case "action", "approval", "question", "proceed":
            return .approval
        case "error", "failed", "stall":
            return .failed
        case "compact", "auto_compact":
            return .compact
        case "quota":
            return .quota
        case "done", "complete", "completed":
            let combined = (title + " " + body).lowercased()
            if combined.contains("compact") || combined.contains("压缩") || combined.contains("壓縮") {
                return .compact
            }
            return .completed
        default:
            return .completed
        }
    }

    public static func from(pushCategory: String) -> DuoNotificationCategory {
        let c = pushCategory.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch c {
        case "antigravity_action", "antigravity_action_high", "antigravity_action_review",
             "antigravity_action_question", "antigravity_proceed":
            return .approval
        case "antigravity_error", "antigravity_stall", "task_stall_alert", "cache_miss_alert":
            return .failed
        case "antigravity_auto_compact":
            return .compact
        case "quota_alert":
            return .quota
        default:
            return .completed
        }
    }
}

/// Quick filter tabs inside the Notification Center sheet.
public nonisolated enum DuoNotificationFilter: String, CaseIterable, Identifiable, Sendable {
    case all
    case unread
    case approvals
    case compact
    case completed
    case failed
    case quota

    public var id: String { rawValue }
}

/// Host filter identity that matches entries by gatewayId when available and falls back cleanly
/// to case-insensitive host label matching for legacy or label-only entries.
public nonisolated struct DuoNotificationHostFilter: Equatable, Hashable, Sendable {
    public let id: String
    public let gatewayId: String?
    public let label: String

    public init(id: String, gatewayId: String?, label: String) {
        self.id = id
        self.gatewayId = gatewayId
        self.label = label
    }
}

/// Aggregated facet option (workspace/project or host) surfaced in Notification Center filters.
public nonisolated struct DuoNotificationFacetOption: Identifiable, Equatable, Hashable, Sendable {
    public let id: String
    public let label: String
    public let gatewayId: String?
    public let count: Int

    public init(id: String, label: String, gatewayId: String? = nil, count: Int) {
        self.id = id
        self.label = label
        self.gatewayId = gatewayId
        self.count = count
    }

    public var hostFilter: DuoNotificationHostFilter {
        DuoNotificationHostFilter(id: id, gatewayId: gatewayId, label: label)
    }
}

/// Composite query combining quick-filter pill, free-text search, workspace facet, and host facet.
public nonisolated struct DuoNotificationQuery: Equatable, Sendable {
    public var filter: DuoNotificationFilter
    public var searchText: String
    public var workspaceName: String?
    public var hostFilter: DuoNotificationHostFilter?

    public init(
        filter: DuoNotificationFilter = .all,
        searchText: String = "",
        workspaceName: String? = nil,
        hostFilter: DuoNotificationHostFilter? = nil
    ) {
        self.filter = filter
        self.searchText = searchText
        self.workspaceName = workspaceName
        self.hostFilter = hostFilter
    }

    public var trimmedSearchText: String {
        searchText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public var hasScopedFacet: Bool {
        let hasWs = !(workspaceName?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
        return hasWs || hostFilter != nil
    }

    public var hasActiveRefinements: Bool {
        !trimmedSearchText.isEmpty || hasScopedFacet
    }
}

/// Per-host unread/approval counter bucket used to mirror non-secret counts to the ControlWidget.
public nonisolated struct DuoNotificationHostCountBucket: Equatable, Sendable {
    public let gatewayId: String
    public let hostLabel: String
    public let unreadCount: Int
    public let activeApprovalCount: Int

    public init(gatewayId: String, hostLabel: String, unreadCount: Int, activeApprovalCount: Int) {
        self.gatewayId = gatewayId
        self.hostLabel = hostLabel
        self.unreadCount = unreadCount
        self.activeApprovalCount = activeApprovalCount
    }
}

/// Origin of a lightweight notification entry.
public nonisolated enum DuoNotificationSource: String, Codable, Sendable {
    case conversationState
    case wsAlert
    case osPush
    case demo
}

/// One chronological entry in the iPhone Duo Notification Center.
public nonisolated struct DuoNotificationEntry: Identifiable, Equatable, Codable, Sendable {
    public let id: String
    public var cascadeId: String?
    public var gatewayId: String?
    public var hostLabel: String
    public var workspaceName: String
    public var category: DuoNotificationCategory
    public var title: String
    public var contextSummary: String
    public var timestamp: Date
    public var isRead: Bool
    public var isActionStillActive: Bool
    public var source: DuoNotificationSource

    public init(
        id: String,
        cascadeId: String?,
        gatewayId: String?,
        hostLabel: String,
        workspaceName: String,
        category: DuoNotificationCategory,
        title: String,
        contextSummary: String,
        timestamp: Date,
        isRead: Bool,
        isActionStillActive: Bool,
        source: DuoNotificationSource
    ) {
        self.id = id
        self.cascadeId = cascadeId
        self.gatewayId = gatewayId
        self.hostLabel = hostLabel
        self.workspaceName = workspaceName
        self.category = category
        self.title = title
        self.contextSummary = contextSummary
        self.timestamp = timestamp
        self.isRead = isRead
        self.isActionStillActive = isActionStillActive
        self.source = source
    }
}

/// Pure snapshot of a conversation used by `DuoNotificationFeedEngine` without UIKit/SwiftUI coupling.
public nonisolated struct DuoConversationSnapshot: Equatable, Sendable {
    public let id: String
    public let title: String
    public let workspaceName: String
    public let needsAction: Bool
    public let isError: Bool
    public let isWorking: Bool
    public let isUnread: Bool
    public let isArchived: Bool
    public let isSubagent: Bool
    public let isSideQuestion: Bool
    public let isDraft: Bool
    public let lastModified: Date
    public let lastUserViewDate: Date?
    public let stepCount: Int
    public let statusDetail: String

    public init(
        id: String,
        title: String,
        workspaceName: String,
        needsAction: Bool,
        isError: Bool,
        isWorking: Bool,
        isUnread: Bool,
        isArchived: Bool,
        isSubagent: Bool,
        isSideQuestion: Bool,
        isDraft: Bool,
        lastModified: Date,
        lastUserViewDate: Date?,
        stepCount: Int,
        statusDetail: String = ""
    ) {
        self.id = id
        self.title = title
        self.workspaceName = workspaceName
        self.needsAction = needsAction
        self.isError = isError
        self.isWorking = isWorking
        self.isUnread = isUnread
        self.isArchived = isArchived
        self.isSubagent = isSubagent
        self.isSideQuestion = isSideQuestion
        self.isDraft = isDraft
        self.lastModified = lastModified
        self.lastUserViewDate = lastUserViewDate
        self.stepCount = stepCount
        self.statusDetail = statusDetail
    }
}

/// Serializable state persisted on device for the lightweight Duo Notification Center.
public nonisolated struct DuoNotificationFeedState: Equatable, Codable, Sendable {
    public var entries: [DuoNotificationEntry]
    /// Key -> Unix timestamp when dismissed, preventing older conversation snapshots from resurrecting it.
    public var dismissedAtByKey: [String: TimeInterval]
    /// Cascade key -> Unix timestamp of local/remote read watermark for non-active items.
    public var readAtByCascadeKey: [String: TimeInterval]

    public init(
        entries: [DuoNotificationEntry] = [],
        dismissedAtByKey: [String: TimeInterval] = [:],
        readAtByCascadeKey: [String: TimeInterval] = [:]
    ) {
        self.entries = entries
        self.dismissedAtByKey = dismissedAtByKey
        self.readAtByCascadeKey = readAtByCascadeKey
    }
}

/// Pure, deterministic reducer and routing policy for the lightweight iPhone Duo Notification Center.
public enum DuoNotificationFeedEngine {
    public static let maxEntries: Int = 100
    public static let ttlSeconds: TimeInterval = 7 * 24 * 3600
    public static let readSyncClockSkewTolerance: TimeInterval = 2.0

    /// Determines whether tapping a standard OS push notification should open the Duo Notification Center
    /// instead of jumping directly into a single session.
    public static func shouldRoutePushTapToNotificationCenter(
        isPhoneDuoHardware: Bool,
        hasVerticalEdge: Bool,
        tapBehavior: DuoNotificationTapBehavior,
        isQuickAction: Bool
    ) -> Bool {
        guard !isQuickAction else { return false }
        guard isPhoneDuoHardware || hasVerticalEdge else { return false }
        return tapBehavior == .notificationCenter
    }

    /// Formats the numeric badge string for the Duo vertical toolbar icon.
    public static func badgeText(for unreadCount: Int) -> String? {
        guard unreadCount > 0 else { return nil }
        return unreadCount > 99 ? "99+" : "\(unreadCount)"
    }

    public static func entryKey(gatewayId: String?, cascadeId: String?, category: DuoNotificationCategory) -> String {
        let gw = normalizeOptional(gatewayId) ?? "default"
        if let cid = normalizeOptional(cascadeId) {
            return "c:\(gw):\(cid):\(category.rawValue)"
        }
        return "g:\(gw):\(category.rawValue)"
    }

    public static func cascadeScopeKey(gatewayId: String?, cascadeId: String) -> String {
        let gw = normalizeOptional(gatewayId) ?? "default"
        return "\(gw)::\(cascadeId.trimmingCharacters(in: .whitespacesAndNewlines))"
    }

    /// Filters entries according to the active quick-filter pill.
    public static func filtered(_ entries: [DuoNotificationEntry], by filter: DuoNotificationFilter) -> [DuoNotificationEntry] {
        switch filter {
        case .all:
            return entries
        case .unread:
            return entries.filter { !$0.isRead }
        case .approvals:
            return entries.filter { $0.category == .approval }
        case .compact:
            return entries.filter { $0.category == .compact }
        case .completed:
            return entries.filter { $0.category == .completed }
        case .failed:
            return entries.filter { $0.category == .failed }
        case .quota:
            return entries.filter { $0.category == .quota }
        }
    }

    /// Evaluates whether an entry matches the selected host facet.
    public static func matchesHost(_ entry: DuoNotificationEntry, filter: DuoNotificationHostFilter) -> Bool {
        let entryGw = normalizeOptional(entry.gatewayId)
        let filterGw = normalizeOptional(filter.gatewayId)
        if let entryGw, let filterGw {
            return entryGw == filterGw
        }
        let entryLabel = normalizeOptional(entry.hostLabel)
        let filterLabel = normalizeOptional(filter.label)
        if let entryLabel, let filterLabel,
           entryLabel.compare(filterLabel, options: [.caseInsensitive, .diacriticInsensitive]) == .orderedSame {
            // Only fall back to label matching when at least one side lacks a gatewayId,
            // avoiding cross-host collisions if two distinct gateways happen to share a label.
            if entryGw == nil || filterGw == nil {
                return true
            }
        }
        if let filterGw, entryGw == nil, let entryLabel, entryLabel == filterGw {
            return true
        }
        return false
    }

    /// Evaluates whether an entry matches the selected workspace/project facet.
    public static func matchesWorkspace(_ entry: DuoNotificationEntry, workspaceName: String?) -> Bool {
        guard let target = normalizeOptional(workspaceName) else { return true }
        guard let actual = normalizeOptional(entry.workspaceName) else { return false }
        return actual.compare(target, options: [.caseInsensitive, .diacriticInsensitive]) == .orderedSame
    }

    /// Evaluates whether an entry matches a multi-token case/diacritic-insensitive search query across
    /// title, summary, workspace, host label, and semantic category aliases (EN / DE / ZH).
    public static func matchesSearch(_ entry: DuoNotificationEntry, searchText: String) -> Bool {
        let tokens = searchText
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .split(whereSeparator: { $0.isWhitespace })
            .map { String($0) }
        guard !tokens.isEmpty else { return true }

        let haystack = [
            entry.title,
            entry.contextSummary,
            entry.workspaceName,
            entry.hostLabel,
            categorySearchKeywords(for: entry.category)
        ].joined(separator: " ")

        return tokens.allSatisfy { token in
            haystack.range(of: token, options: [.caseInsensitive, .diacriticInsensitive]) != nil
        }
    }

    /// Applies host, workspace, search, and quick-filter criteria in one deterministic pass.
    public static func filtered(_ entries: [DuoNotificationEntry], query: DuoNotificationQuery) -> [DuoNotificationEntry] {
        let scoped = entriesScopedForPillCounts(entries, query: query)
        return filtered(scoped, by: query.filter)
    }

    /// Applies host, workspace, and search criteria (excluding the quick-filter pill) so pill counts
    /// reflect the user's active search / project / host slice.
    public static func entriesScopedForPillCounts(_ entries: [DuoNotificationEntry], query: DuoNotificationQuery) -> [DuoNotificationEntry] {
        entries.filter { entry in
            if let hostFilter = query.hostFilter, !matchesHost(entry, filter: hostFilter) {
                return false
            }
            if !matchesWorkspace(entry, workspaceName: query.workspaceName) {
                return false
            }
            if !matchesSearch(entry, searchText: query.searchText) {
                return false
            }
            return true
        }
    }

    /// Builds deduplicated host filter options sorted by frequency descending, then label ascending.
    /// Merges label-only entries (no gatewayId) into an existing gateway bucket that has the same display label.
    public static func availableHosts(from entries: [DuoNotificationEntry]) -> [DuoNotificationFacetOption] {
        var gwByLowerLabel: [String: String] = [:]
        for entry in entries {
            if let gw = normalizeOptional(entry.gatewayId),
               let label = normalizeOptional(entry.hostLabel) {
                let lower = label.lowercased()
                if gwByLowerLabel[lower] == nil {
                    gwByLowerLabel[lower] = gw
                }
            }
        }

        struct Bucket {
            let id: String
            let gatewayId: String?
            var label: String
            var count: Int
        }

        var buckets: [String: Bucket] = [:]
        for entry in entries {
            let rawGw = normalizeOptional(entry.gatewayId)
            let rawLabel = normalizeOptional(entry.hostLabel)
            let resolvedGw = rawGw ?? (rawLabel.flatMap { gwByLowerLabel[$0.lowercased()] })
            let bucketKey: String
            if let resolvedGw {
                bucketKey = "gw:\(resolvedGw)"
            } else if let rawLabel {
                bucketKey = "label:\(rawLabel.lowercased())"
            } else {
                continue
            }

            if var existing = buckets[bucketKey] {
                existing.count += 1
                if existing.label == existing.gatewayId, let rawLabel, !rawLabel.isEmpty {
                    existing.label = rawLabel
                }
                buckets[bucketKey] = existing
            } else {
                let displayLabel = rawLabel ?? resolvedGw ?? ""
                guard !displayLabel.isEmpty else { continue }
                buckets[bucketKey] = Bucket(
                    id: bucketKey,
                    gatewayId: resolvedGw,
                    label: displayLabel,
                    count: 1
                )
            }
        }

        return buckets.values
            .map { DuoNotificationFacetOption(id: $0.id, label: $0.label, gatewayId: $0.gatewayId, count: $0.count) }
            .sorted { lhs, rhs in
                if lhs.count != rhs.count { return lhs.count > rhs.count }
                let cmp = lhs.label.localizedCaseInsensitiveCompare(rhs.label)
                if cmp != .orderedSame { return cmp == .orderedAscending }
                return lhs.id < rhs.id
            }
    }

    /// Builds deduplicated workspace/project filter options (optionally scoped to the selected host).
    public static func availableWorkspaces(
        from entries: [DuoNotificationEntry],
        hostFilter: DuoNotificationHostFilter? = nil
    ) -> [DuoNotificationFacetOption] {
        struct Bucket {
            let key: String
            let label: String
            var count: Int
        }

        var buckets: [String: Bucket] = [:]
        for entry in entries {
            if let hostFilter, !matchesHost(entry, filter: hostFilter) {
                continue
            }
            guard let label = normalizeOptional(entry.workspaceName) else { continue }
            let key = label.lowercased()
            if var existing = buckets[key] {
                existing.count += 1
                buckets[key] = existing
            } else {
                buckets[key] = Bucket(key: key, label: label, count: 1)
            }
        }

        return buckets.values
            .map { DuoNotificationFacetOption(id: "ws:\($0.key)", label: $0.label, gatewayId: nil, count: $0.count) }
            .sorted { lhs, rhs in
                if lhs.count != rhs.count { return lhs.count > rhs.count }
                let cmp = lhs.label.localizedCaseInsensitiveCompare(rhs.label)
                if cmp != .orderedSame { return cmp == .orderedAscending }
                return lhs.id < rhs.id
            }
    }

    /// Resolves a `DuoNotificationHostFilter` for an incoming `?gw=<gatewayId>` deep link.
    public static func hostFilter(
        matchingGatewayId gatewayId: String?,
        fallbackLabel: String? = nil,
        in entries: [DuoNotificationEntry]
    ) -> DuoNotificationHostFilter? {
        guard let cleanGw = normalizeOptional(gatewayId) else { return nil }
        if let matched = availableHosts(from: entries).first(where: { $0.gatewayId == cleanGw }) {
            return matched.hostFilter
        }
        let label = normalizeOptional(fallbackLabel) ?? cleanGw
        return DuoNotificationHostFilter(id: "gw:\(cleanGw)", gatewayId: cleanGw, label: label)
    }

    /// Aggregates per-host unread and active approval counts for non-secret App Group widget summaries.
    public static func widgetHostCountBuckets(from entries: [DuoNotificationEntry]) -> [DuoNotificationHostCountBucket] {
        struct Acc {
            let gatewayId: String
            var hostLabel: String
            var unreadCount: Int
            var activeApprovalCount: Int
        }
        var byKey: [String: Acc] = [:]
        for entry in entries {
            let gw = normalizeOptional(entry.gatewayId) ?? ""
            let label = normalizeOptional(entry.hostLabel) ?? ""
            guard !gw.isEmpty || !label.isEmpty else { continue }
            let key = !gw.isEmpty ? "gw:\(gw)" : "label:\(label.lowercased())"
            let unreadDelta = entry.isRead ? 0 : 1
            let approvalDelta = (entry.category == .approval && entry.isActionStillActive) ? 1 : 0
            if var existing = byKey[key] {
                existing.unreadCount += unreadDelta
                existing.activeApprovalCount += approvalDelta
                if existing.hostLabel.isEmpty && !label.isEmpty {
                    existing.hostLabel = label
                }
                byKey[key] = existing
            } else {
                byKey[key] = Acc(
                    gatewayId: gw,
                    hostLabel: label,
                    unreadCount: unreadDelta,
                    activeApprovalCount: approvalDelta
                )
            }
        }
        return byKey.values
            .map {
                DuoNotificationHostCountBucket(
                    gatewayId: $0.gatewayId,
                    hostLabel: $0.hostLabel,
                    unreadCount: $0.unreadCount,
                    activeApprovalCount: $0.activeApprovalCount
                )
            }
            .sorted { lhs, rhs in
                if lhs.gatewayId != rhs.gatewayId { return lhs.gatewayId < rhs.gatewayId }
                return lhs.hostLabel < rhs.hostLabel
            }
    }

    private static func categorySearchKeywords(for category: DuoNotificationCategory) -> String {
        switch category {
        case .approval:
            return "approval approvals question freigabe freigaben 审批 提问 待审批"
        case .completed:
            return "completed complete done finished fertig erledigt 完成 已完成"
        case .failed:
            return "error failed failure stall fehler 异常 失败 错误"
        case .compact:
            return "compact compaction compress komprimierung 压缩 上下文压缩"
        case .quota:
            return "quota usage limit kontingent 额度 预警"
        }
    }

    /// Ingests a real-time WebSocket `alert` frame or delivered OS push payload into `state`.
    @discardableResult
    public static func ingestAlert(
        into state: inout DuoNotificationFeedState,
        category: DuoNotificationCategory,
        cascadeId: String?,
        gatewayId: String?,
        hostLabel: String,
        workspaceName: String,
        title: String,
        contextSummary: String,
        timestamp: Date,
        isRead: Bool = false,
        source: DuoNotificationSource,
        now: Date = Date()
    ) -> DuoNotificationEntry {
        let cleanCid = normalizeOptional(cascadeId)
        let cleanGw = normalizeOptional(gatewayId)
        let cleanHost = hostLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanWs = workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanSummary = contextSummary.trimmingCharacters(in: .whitespacesAndNewlines)
        let id = cleanCid != nil
            ? entryKey(gatewayId: cleanGw, cascadeId: cleanCid, category: category)
            : "g:\(cleanGw ?? "default"):\(category.rawValue):\(Int(timestamp.timeIntervalSince1970))"

        // If this exact entry was dismissed at or after this alert's timestamp, ignore replay.
        if let dismissedAt = state.dismissedAtByKey[id],
           timestamp.timeIntervalSince1970 <= dismissedAt + 1.0 {
            if let existing = state.entries.first(where: { $0.id == id }) {
                return existing
            }
            return DuoNotificationEntry(
                id: id,
                cascadeId: cleanCid,
                gatewayId: cleanGw,
                hostLabel: cleanHost,
                workspaceName: cleanWs,
                category: category,
                title: cleanTitle,
                contextSummary: cleanSummary,
                timestamp: timestamp,
                isRead: true,
                isActionStillActive: false,
                source: source
            )
        }

        // Newer event supersedes stale dismissal.
        state.dismissedAtByKey.removeValue(forKey: id)

        var effectiveRead = isRead
        if !effectiveRead, let cleanCid {
            let scopeKey = cascadeScopeKey(gatewayId: cleanGw, cascadeId: cleanCid)
            if let readAt = state.readAtByCascadeKey[scopeKey],
               timestamp.timeIntervalSince1970 <= readAt + readSyncClockSkewTolerance {
                effectiveRead = true
            }
        }

        let entry: DuoNotificationEntry
        if let idx = state.entries.firstIndex(where: { $0.id == id }) {
            var cur = state.entries[idx]
            let isNewer = timestamp.timeIntervalSince1970 > cur.timestamp.timeIntervalSince1970 + 1.0
            if !cleanHost.isEmpty { cur.hostLabel = cleanHost }
            if !cleanWs.isEmpty { cur.workspaceName = cleanWs }
            if !cleanTitle.isEmpty { cur.title = cleanTitle }
            if !cleanSummary.isEmpty { cur.contextSummary = cleanSummary }
            if timestamp.timeIntervalSinceReferenceDate > cur.timestamp.timeIntervalSinceReferenceDate { cur.timestamp = timestamp }
            if isNewer {
                cur.isRead = effectiveRead
            } else if effectiveRead {
                cur.isRead = true
            }
            if category == .approval {
                cur.isActionStillActive = true
            }
            if source == .osPush || source == .wsAlert {
                cur.source = source
            }
            state.entries[idx] = cur
            entry = cur
        } else {
            let created = DuoNotificationEntry(
                id: id,
                cascadeId: cleanCid,
                gatewayId: cleanGw,
                hostLabel: cleanHost,
                workspaceName: cleanWs,
                category: category,
                title: cleanTitle,
                contextSummary: cleanSummary,
                timestamp: timestamp,
                isRead: effectiveRead,
                isActionStillActive: category == .approval,
                source: source
            )
            state.entries.append(created)
            entry = created
        }

        pruneAndSort(&state, now: now)
        return entry
    }

    /// Reconciles active gateway conversation snapshots into the lightweight notification feed:
    /// - Surfaces active approvals, errors, and unread completed sessions.
    /// - Automatically marks existing notifications read when the conversation was opened/read on any device.
    /// - Clears notifications for archived or deleted conversations on the active gateway.
    public static func reconcileConversations(
        into state: inout DuoNotificationFeedState,
        snapshots: [DuoConversationSnapshot],
        activeGatewayId: String?,
        activeHostLabel: String,
        fallbackApprovalSummary: String,
        fallbackErrorSummary: String,
        fallbackCompletedSummary: (Int) -> String,
        now: Date = Date()
    ) {
        let normActiveGw = normalizeOptional(activeGatewayId)
        let cleanHost = activeHostLabel.trimmingCharacters(in: .whitespacesAndNewlines)

        var snapshotById: [String: DuoConversationSnapshot] = [:]
        snapshotById.reserveCapacity(snapshots.count)
        for snap in snapshots where !snap.isDraft && !snap.isSubagent && !snap.isSideQuestion {
            snapshotById[snap.id] = snap
        }

        // 1. Reconcile existing entries owned by the active gateway (cross-device read sync & archive cleanup).
        var kept: [DuoNotificationEntry] = []
        kept.reserveCapacity(state.entries.count)
        for var entry in state.entries {
            guard entry.source != .demo else { continue }
            let belongsToActiveGateway = (normalizeOptional(entry.gatewayId) == normActiveGw)
                || (entry.gatewayId == nil && normActiveGw != nil)

            if belongsToActiveGateway, let cid = entry.cascadeId {
                if let snap = snapshotById[cid] {
                    if snap.isArchived {
                        continue
                    }
                    if !snap.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        entry.title = snap.title
                    }
                    if !snap.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        entry.workspaceName = snap.workspaceName
                    }
                    if !cleanHost.isEmpty {
                        entry.hostLabel = cleanHost
                    }
                    if entry.category == .approval {
                        entry.isActionStillActive = snap.needsAction
                        if !snap.needsAction {
                            entry.isRead = true
                        }
                    }
                    // Cross-device read sync: if conversation is no longer unread/action/error,
                    // or its server lastUserViewDate is at/after the notification timestamp, mark read.
                    if !snap.needsAction && !snap.isError && !snap.isUnread && !snap.isWorking {
                        entry.isRead = true
                    } else if let viewDate = snap.lastUserViewDate,
                              viewDate.timeIntervalSince1970 >= entry.timestamp.timeIntervalSince1970 - readSyncClockSkewTolerance,
                              !snap.needsAction {
                        entry.isRead = true
                    }
                } else if entry.source == .conversationState {
                    // Conversation disappeared from active list (deleted/archived).
                    continue
                }
            }
            kept.append(entry)
        }
        state.entries = kept

        // 2. Upsert active attention items from live conversation snapshots.
        let cutoffRef = now.timeIntervalSinceReferenceDate - ttlSeconds
        for snap in snapshotById.values {
            guard !snap.isArchived else { continue }
            guard snap.lastModified.timeIntervalSinceReferenceDate >= cutoffRef || snap.needsAction else { continue }

            let derivedCategory: DuoNotificationCategory?
            let defaultSummary: String
            if snap.needsAction {
                derivedCategory = .approval
                defaultSummary = snap.statusDetail.isEmpty ? fallbackApprovalSummary : snap.statusDetail
            } else if snap.isError && !snap.isWorking {
                derivedCategory = .failed
                defaultSummary = snap.statusDetail.isEmpty ? fallbackErrorSummary : snap.statusDetail
            } else if !snap.isWorking && snap.isUnread {
                derivedCategory = .completed
                defaultSummary = snap.statusDetail.isEmpty ? fallbackCompletedSummary(snap.stepCount) : snap.statusDetail
            } else {
                derivedCategory = nil
                defaultSummary = ""
            }

            guard let category = derivedCategory else { continue }
            let id = entryKey(gatewayId: normActiveGw, cascadeId: snap.id, category: category)

            // Respect user dismissal unless a strictly newer modification happened.
            if let dismissedAt = state.dismissedAtByKey[id],
               snap.lastModified.timeIntervalSince1970 <= dismissedAt + 1.0 {
                continue
            }

            let scopeKey = cascadeScopeKey(gatewayId: normActiveGw, cascadeId: snap.id)
            let localReadWatermark = state.readAtByCascadeKey[scopeKey]
            let alreadyLocallyRead: Bool = {
                guard let localReadWatermark else { return false }
                return snap.lastModified.timeIntervalSince1970 <= localReadWatermark + readSyncClockSkewTolerance
            }()

            if let idx = state.entries.firstIndex(where: { $0.id == id }) {
                var cur = state.entries[idx]
                let hasNewerActivity = snap.lastModified.timeIntervalSince1970 > cur.timestamp.timeIntervalSince1970 + 1.0
                if !snap.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    cur.title = snap.title
                }
                if !snap.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    cur.workspaceName = snap.workspaceName
                }
                if !cleanHost.isEmpty {
                    cur.hostLabel = cleanHost
                }
                if cur.contextSummary.isEmpty || (cur.source == .conversationState && !defaultSummary.isEmpty) {
                    cur.contextSummary = defaultSummary
                }
                if snap.lastModified.timeIntervalSinceReferenceDate > cur.timestamp.timeIntervalSinceReferenceDate {
                    cur.timestamp = snap.lastModified
                }
                cur.isActionStillActive = (category == .approval && snap.needsAction)
                if hasNewerActivity && !alreadyLocallyRead {
                    cur.isRead = false
                } else if category == .completed && snap.isUnread && !alreadyLocallyRead {
                    cur.isRead = false
                }
                state.entries[idx] = cur
            } else {
                state.entries.append(
                    DuoNotificationEntry(
                        id: id,
                        cascadeId: snap.id,
                        gatewayId: normActiveGw,
                        hostLabel: cleanHost,
                        workspaceName: snap.workspaceName,
                        category: category,
                        title: snap.title,
                        contextSummary: defaultSummary,
                        timestamp: snap.lastModified,
                        isRead: alreadyLocallyRead,
                        isActionStillActive: category == .approval && snap.needsAction,
                        source: .conversationState
                    )
                )
            }
        }

        pruneAndSort(&state, now: now)
    }

    /// Marks all notifications associated with `cascadeId` as read (triggered when opening a chat).
    public static func markCascadeRead(
        in state: inout DuoNotificationFeedState,
        cascadeId: String,
        gatewayId: String?,
        at readAt: Date = Date()
    ) {
        let cleanCid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanCid.isEmpty else { return }
        let normGw = normalizeOptional(gatewayId)
        let scopeKey = cascadeScopeKey(gatewayId: normGw, cascadeId: cleanCid)
        state.readAtByCascadeKey[scopeKey] = max(state.readAtByCascadeKey[scopeKey] ?? 0, readAt.timeIntervalSince1970)

        for idx in state.entries.indices {
            guard state.entries[idx].cascadeId == cleanCid else { continue }
            if normGw == nil || state.entries[idx].gatewayId == nil || normalizeOptional(state.entries[idx].gatewayId) == normGw {
                state.entries[idx].isRead = true
            }
        }
    }

    /// Marks a single entry read.
    public static func markRead(in state: inout DuoNotificationFeedState, id: String, now: Date = Date()) {
        guard let idx = state.entries.firstIndex(where: { $0.id == id }) else { return }
        state.entries[idx].isRead = true
        if let cid = state.entries[idx].cascadeId {
            let scopeKey = cascadeScopeKey(gatewayId: state.entries[idx].gatewayId, cascadeId: cid)
            state.readAtByCascadeKey[scopeKey] = max(
                state.readAtByCascadeKey[scopeKey] ?? 0,
                max(now.timeIntervalSince1970, state.entries[idx].timestamp.timeIntervalSince1970)
            )
        }
    }

    /// Toggles read/unread on a single entry. Returns the updated entry if found.
    @discardableResult
    public static func toggleRead(in state: inout DuoNotificationFeedState, id: String, now: Date = Date()) -> DuoNotificationEntry? {
        guard let idx = state.entries.firstIndex(where: { $0.id == id }) else { return nil }
        state.entries[idx].isRead.toggle()
        if let cid = state.entries[idx].cascadeId {
            let scopeKey = cascadeScopeKey(gatewayId: state.entries[idx].gatewayId, cascadeId: cid)
            if state.entries[idx].isRead {
                state.readAtByCascadeKey[scopeKey] = max(
                    state.readAtByCascadeKey[scopeKey] ?? 0,
                    max(now.timeIntervalSince1970, state.entries[idx].timestamp.timeIntervalSince1970)
                )
            } else {
                state.readAtByCascadeKey.removeValue(forKey: scopeKey)
            }
        }
        return state.entries[idx]
    }

    /// Marks all entries in the feed as read (preserving `isActionStillActive` so pending approvals stay highlighted).
    /// Returns deduplicated `(cascadeId, gatewayId)` targets for idle unread conversations that callers
    /// can optionally sync back to the gateway via `markConversationAsRead`.
    @discardableResult
    public static func markAllRead(
        in state: inout DuoNotificationFeedState,
        now: Date = Date()
    ) -> [(cascadeId: String, gatewayId: String?)] {
        var syncTargets: [(cascadeId: String, gatewayId: String?)] = []
        var seen = Set<String>()
        for idx in state.entries.indices {
            let entry = state.entries[idx]
            if !entry.isRead {
                state.entries[idx].isRead = true
                if let cid = entry.cascadeId {
                    let scopeKey = cascadeScopeKey(gatewayId: entry.gatewayId, cascadeId: cid)
                    state.readAtByCascadeKey[scopeKey] = max(
                        state.readAtByCascadeKey[scopeKey] ?? 0,
                        max(now.timeIntervalSince1970, entry.timestamp.timeIntervalSince1970)
                    )
                    // Never mark still-active approval conversations read upstream via Read All.
                    if !entry.isActionStillActive && seen.insert(scopeKey).inserted {
                        syncTargets.append((cascadeId: cid, gatewayId: entry.gatewayId))
                    }
                }
            }
        }
        return syncTargets
    }

    /// Dismisses a single entry and records its dismissal timestamp watermark.
    public static func dismiss(in state: inout DuoNotificationFeedState, id: String, now: Date = Date()) {
        if let idx = state.entries.firstIndex(where: { $0.id == id }) {
            let entry = state.entries.remove(at: idx)
            let watermark = max(now.timeIntervalSince1970, entry.timestamp.timeIntervalSince1970)
            state.dismissedAtByKey[id] = max(state.dismissedAtByKey[id] ?? 0, watermark)
        } else {
            state.dismissedAtByKey[id] = max(state.dismissedAtByKey[id] ?? 0, now.timeIntervalSince1970)
        }
    }

    /// Enforces TTL expiration, bounded entry count, and reverse-chronological sort order.
    public static func pruneAndSort(_ state: inout DuoNotificationFeedState, now: Date = Date()) {
        let cutoffTs = now.timeIntervalSince1970 - ttlSeconds
        state.entries.removeAll { entry in
            !entry.isActionStillActive && entry.timestamp.timeIntervalSince1970 < cutoffTs
        }
        state.entries.sort { lhs, rhs in
            let lTs = lhs.timestamp.timeIntervalSinceReferenceDate
            let rTs = rhs.timestamp.timeIntervalSinceReferenceDate
            if lTs != rTs {
                return lTs > rTs
            }
            if lhs.isRead != rhs.isRead {
                return !lhs.isRead
            }
            return lhs.id < rhs.id
        }
        if state.entries.count > maxEntries {
            state.entries = Array(state.entries.prefix(maxEntries))
        }
        // Bound tombstone/read-watermark maps so disk usage stays tiny.
        state.dismissedAtByKey = state.dismissedAtByKey.filter { $0.value >= cutoffTs }
        state.readAtByCascadeKey = state.readAtByCascadeKey.filter { $0.value >= cutoffTs }
    }

    private static func normalizeOptional(_ value: String?) -> String? {
        guard let value else { return nil }
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}
