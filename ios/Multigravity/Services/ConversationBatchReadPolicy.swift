import Foundation

/// Pure, UI-independent rules for batch "Mark All Read" on the pending (`needsAction`) filter.
public nonisolated enum ConversationBatchReadPolicy {
    public static let maxBatchChunkSize = 100
    public static let confirmationThreshold = 5
    /// Upper bound for coalescing a conversation's future-skewed `lastModified + 1s` timestamp
    /// into a shared batch RPC. Items whose server timestamp is further ahead of the local clock
    /// are sent individually so one skewed host clock never masks new messages on sibling sessions.
    public static let maxSharedBatchClockSkew: TimeInterval = 60.0

    public struct LocalReadEntry: Equatable, Sendable {
        public let cascadeId: String
        public let viewDate: Date

        public init(cascadeId: String, viewDate: Date) {
            self.cascadeId = cascadeId
            self.viewDate = viewDate
        }
    }

    public struct RemoteReadChunk: Equatable, Sendable {
        public let cascadeIds: [String]
        public let viewDate: Date

        public init(cascadeIds: [String], viewDate: Date) {
            self.cascadeIds = cascadeIds
            self.viewDate = viewDate
        }
    }

    public struct BatchPlan: Equatable, Sendable {
        public let localEntries: [LocalReadEntry]
        public let remoteChunks: [RemoteReadChunk]

        public init(localEntries: [LocalReadEntry], remoteChunks: [RemoteReadChunk]) {
            self.localEntries = localEntries
            self.remoteChunks = remoteChunks
        }
    }

    /// True when an item in the "待处理" (needsAction) bucket is a plain idle unread session
    /// that can be cleared via mark-as-read without touching approvals, errors, drafts, or active runs.
    public static func isMarkableUnread(
        isDraft: Bool,
        isSideQuestion: Bool,
        isSubagent: Bool,
        isArchived: Bool,
        isWorking: Bool,
        needsAction: Bool,
        isError: Bool,
        isUnread: Bool
    ) -> Bool {
        !isDraft
            && !isSideQuestion
            && !isSubagent
            && !isArchived
            && !isWorking
            && !needsAction
            && !isError
            && isUnread
    }

    public static func requiresConfirmation(count: Int) -> Bool {
        count >= confirmationThreshold
    }

    /// Computes a per-conversation read timestamp >= both `now` and `lastModified + 1s`.
    /// Uses `timeIntervalSinceReferenceDate` comparison to avoid Xcode 27.2 SDK's back-deployed `Date.>=` stub.
    public static func effectiveViewDate(forLastModified lastModified: Date?, now: Date = Date()) -> Date {
        guard let mod = lastModified else { return now }
        let floor = mod.addingTimeInterval(1.0)
        if floor.timeIntervalSinceReferenceDate > now.timeIntervalSinceReferenceDate {
            return floor
        }
        return now
    }

    /// Deduplicates items, filters empty / deleted tombstones, preserves per-item local view dates,
    /// and chunks upstream requests into bounded batches while isolating clock-skewed future entries.
    public static func makeBatchPlan(
        items: [(cascadeId: String, lastModified: Date?)],
        now: Date = Date(),
        chunkSize: Int = maxBatchChunkSize,
        isDeleted: (String) -> Bool = { _ in false }
    ) -> BatchPlan {
        let effectiveChunkSize = max(1, chunkSize)
        var seen = Set<String>()
        var localEntries: [LocalReadEntry] = []
        localEntries.reserveCapacity(items.count)

        var normalEntries: [LocalReadEntry] = []
        var isolatedEntries: [LocalReadEntry] = []
        let nowRef = now.timeIntervalSinceReferenceDate

        for entry in items {
            let cid = entry.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !cid.isEmpty, seen.insert(cid).inserted else { continue }
            guard !isDeleted(cid) else { continue }

            let viewDate = effectiveViewDate(forLastModified: entry.lastModified, now: now)
            let local = LocalReadEntry(cascadeId: cid, viewDate: viewDate)
            localEntries.append(local)

            if viewDate.timeIntervalSinceReferenceDate - nowRef > maxSharedBatchClockSkew {
                isolatedEntries.append(local)
            } else {
                normalEntries.append(local)
            }
        }

        var remoteChunks: [RemoteReadChunk] = []
        var start = 0
        while start < normalEntries.count {
            let end = min(start + effectiveChunkSize, normalEntries.count)
            let slice = normalEntries[start..<end]
            var chunkMaxDate = now
            var ids: [String] = []
            ids.reserveCapacity(slice.count)
            for item in slice {
                ids.append(item.cascadeId)
                if item.viewDate.timeIntervalSinceReferenceDate > chunkMaxDate.timeIntervalSinceReferenceDate {
                    chunkMaxDate = item.viewDate
                }
            }
            remoteChunks.append(RemoteReadChunk(cascadeIds: ids, viewDate: chunkMaxDate))
            start = end
        }
        for isolated in isolatedEntries {
            remoteChunks.append(RemoteReadChunk(cascadeIds: [isolated.cascadeId], viewDate: isolated.viewDate))
        }

        return BatchPlan(localEntries: localEntries, remoteChunks: remoteChunks)
    }
}
