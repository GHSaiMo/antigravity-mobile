import Foundation

/// Subagent status bucket for long-running sessions with dozens or hundreds of subagent invocations.
public enum SubagentListCategory: String, Sendable, Equatable, CaseIterable {
    case running
    case finished
}

/// Pure, UI-independent partitioning, newest-first ordering, and pagination helper for subagent lists.
public enum SubagentListPartitionPolicy {
    public static let initialPageSize = 20
    public static let pageStep = 30

    public struct Entry: Sendable, Equatable {
        public let id: String
        public let isRunning: Bool
        public let isWaiting: Bool
        public let stepIndex: Int?
        public let originalIndex: Int

        public init(
            id: String,
            isRunning: Bool,
            isWaiting: Bool = false,
            stepIndex: Int? = nil,
            originalIndex: Int
        ) {
            self.id = id
            self.isRunning = isRunning
            self.isWaiting = isWaiting
            self.stepIndex = stepIndex
            self.originalIndex = originalIndex
        }
    }

    public struct PartitionResult: Sendable, Equatable {
        public let runningIndices: [Int]
        public let finishedIndices: [Int]

        public var defaultCategory: SubagentListCategory {
            runningIndices.isEmpty ? .finished : .running
        }

        public func indices(for category: SubagentListCategory) -> [Int] {
            switch category {
            case .running: return runningIndices
            case .finished: return finishedIndices
            }
        }
    }

    /// Splits entries into `running` and `finished`, ordered newest-first (with waiting running
    /// subagents surfaced first) using a strict total order on `(stepIndex ?? Int.min, originalIndex)`.
    public static func partition(_ entries: [Entry]) -> PartitionResult {
        var running: [Entry] = []
        var finished: [Entry] = []
        running.reserveCapacity(min(entries.count, 16))
        finished.reserveCapacity(entries.count)

        for entry in entries {
            if entry.isRunning {
                running.append(entry)
            } else {
                finished.append(entry)
            }
        }

        running.sort { lhs, rhs in
            if lhs.isWaiting != rhs.isWaiting {
                return lhs.isWaiting && !rhs.isWaiting
            }
            return isNewer(lhs, than: rhs)
        }
        finished.sort(by: isNewer)

        return PartitionResult(
            runningIndices: running.map(\.originalIndex),
            finishedIndices: finished.map(\.originalIndex)
        )
    }

    private static func isNewer(_ lhs: Entry, than rhs: Entry) -> Bool {
        let lhsStep = lhs.stepIndex ?? Int.min
        let rhsStep = rhs.stepIndex ?? Int.min
        if lhsStep != rhsStep {
            return lhsStep > rhsStep
        }
        return lhs.originalIndex > rhs.originalIndex
    }

    /// Resolves the active category when live counts change:
    /// - Before manual selection, always tracks `running` if any are active else `finished`.
    /// - After manual selection, preserves user choice unless that bucket became empty while the
    ///   other bucket still has items (prevents staring at an empty list after the last agent finishes).
    public static func resolveCategory(
        current: SubagentListCategory,
        userSelected: Bool,
        runningCount: Int,
        finishedCount: Int
    ) -> SubagentListCategory {
        if !userSelected {
            return runningCount > 0 ? .running : .finished
        }
        switch current {
        case .running:
            if runningCount == 0 && finishedCount > 0 {
                return .finished
            }
            return .running
        case .finished:
            if finishedCount == 0 && runningCount > 0 {
                return .running
            }
            return .finished
        }
    }

    public static func visibleCount(total: Int, limit: Int) -> Int {
        guard total > 0 else { return 0 }
        let safeLimit = max(1, limit)
        return min(total, safeLimit)
    }

    public static func remainingCount(total: Int, limit: Int) -> Int {
        max(0, total - visibleCount(total: total, limit: limit))
    }

    public static func nextLimit(current: Int, total: Int) -> Int {
        min(total, max(initialPageSize, current) + pageStep)
    }
}
