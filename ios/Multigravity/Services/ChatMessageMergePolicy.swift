import Foundation

/// Pure, testable policy governing how cached iOS chat history merges with incoming
/// gateway HTTP/WebSocket message windows, detects stale/gapped local caches, and
/// guards draft submission cleanup against duplicate or inline-media fallbacks.
public nonisolated enum ChatMessageMergePolicy {
    public nonisolated enum MessageKind: Hashable, Sendable {
        case user
        case agent
        case toolBatch
        case stepPlan
        case error
        case other
    }

    public nonisolated struct MessageDescriptor: Equatable, Sendable {
        public let id: String
        public let stepIndex: Int?
        public let floorStepIndex: Int?
        public let kind: MessageKind
        public let userContent: String

        public init(
            id: String,
            stepIndex: Int?,
            floorStepIndex: Int? = nil,
            kind: MessageKind,
            userContent: String = ""
        ) {
            self.id = id
            self.stepIndex = stepIndex
            self.floorStepIndex = floorStepIndex ?? stepIndex
            self.kind = kind
            self.userContent = userContent
        }

        public var isPositionalToolId: Bool {
            id.hasPrefix("tools-")
        }

        public var isStageCard: Bool {
            kind == .toolBatch || kind == .stepPlan
        }

        public var isTurnBoundary: Bool {
            kind == .user || kind == .agent
        }
    }

    public nonisolated enum MergeResolution: Equatable, Sendable {
        /// Splice `base[0..<keptBasePrefixCount] + incoming`.
        case splice(keptBasePrefixCount: Int)
        /// Prepend strictly earlier `incoming` ahead of `base`.
        case prependIncoming
        /// Replace `base` with authoritative `incoming` (e.g. disjoint tail gap or full reset).
        case replaceWithIncoming(disjointGapDetected: Bool)
    }

    private struct StepKindKey: Hashable {
        let step: Int
        let kind: MessageKind
    }

    /// Resolves how `incoming` should combine with `base` (excluding local optimistic messages).
    ///
    /// Key invariants:
    /// 1. Prefer immutable stepped anchors (`stepIndex != nil`) over positional `tools-<idx>` IDs
    ///    so shifted/reindexed tool batches cannot collide across turns.
    /// 2. Trim obsolete trailing stage cards (`toolBatch` / `stepPlan`) from `base[0..<bIdx]` when
    ///    `incoming[0..<iIdx]` supplies the authoritative stage cards for that same turn.
    /// 3. Never blindly concatenate disjoint windows (`base + incoming`) when there is zero overlap
    ///    and `incoming` is a newer tail snapshot — return `.replaceWithIncoming(disjointGapDetected: true)`
    ///    so the caller resets to the clean tail with accurate `hasMore` / `nextOffset` instead of
    ///    persisting a permanent hole in the middle of the conversation.
    public static func resolveMerge(
        base: [MessageDescriptor],
        incoming: [MessageDescriptor]
    ) -> MergeResolution {
        guard !incoming.isEmpty else {
            return .replaceWithIncoming(disjointGapDetected: false)
        }
        guard !base.isEmpty else {
            return .replaceWithIncoming(disjointGapDetected: false)
        }

        // Pass 1: Match on immutable stepped messages first (immune to positional tools-<idx> drift).
        var incomingSteppedById: [String: Int] = [:]
        incomingSteppedById.reserveCapacity(incoming.count)
        var incomingByStepKind: [StepKindKey: Int] = [:]
        incomingByStepKind.reserveCapacity(incoming.count)

        for (incIdx, inc) in incoming.enumerated() {
            if let step = inc.stepIndex {
                if !inc.isPositionalToolId && incomingSteppedById[inc.id] == nil {
                    incomingSteppedById[inc.id] = incIdx
                }
                let key = StepKindKey(step: step, kind: inc.kind)
                if incomingByStepKind[key] == nil {
                    incomingByStepKind[key] = incIdx
                }
            }
        }

        var firstBaseMatchIdx: Int? = nil
        var incomingMatchIdx: Int? = nil

        for (baseIdx, baseMsg) in base.enumerated() {
            guard let bs = baseMsg.stepIndex else { continue }
            var bestIncIdx: Int? = baseMsg.isPositionalToolId ? nil : incomingSteppedById[baseMsg.id]
            if let stepMatch = incomingByStepKind[StepKindKey(step: bs, kind: baseMsg.kind)] {
                bestIncIdx = bestIncIdx.map { min($0, stepMatch) } ?? stepMatch
            }
            if let incIdx = bestIncIdx {
                firstBaseMatchIdx = baseIdx
                incomingMatchIdx = incIdx
                break
            }
        }

        // Pass 2: Fall back to unstepped anchors only when no stepped anchor overlapped.
        if firstBaseMatchIdx == nil {
            let lastBaseSteppedIdx = base.lastIndex(where: { $0.stepIndex != nil })
            let firstIncomingSteppedIdx = incoming.firstIndex(where: { $0.stepIndex != nil })

            var incomingUnsteppedById: [String: Int] = [:]
            var incomingByUnsteppedUserContent: [String: Int] = [:]
            for (incIdx, inc) in incoming.enumerated() {
                if incomingUnsteppedById[inc.id] == nil {
                    incomingUnsteppedById[inc.id] = incIdx
                }
                if inc.stepIndex == nil && inc.kind == .user && !inc.userContent.isEmpty {
                    if incomingByUnsteppedUserContent[inc.userContent] == nil {
                        incomingByUnsteppedUserContent[inc.userContent] = incIdx
                    }
                }
            }

            for (baseIdx, baseMsg) in base.enumerated() {
                var bestIncIdx: Int? = incomingUnsteppedById[baseMsg.id]
                if baseMsg.stepIndex == nil && baseMsg.kind == .user && !baseMsg.userContent.isEmpty,
                   let contentMatch = incomingByUnsteppedUserContent[baseMsg.userContent] {
                    bestIncIdx = bestIncIdx.map { min($0, contentMatch) } ?? contentMatch
                }
                guard let incIdx = bestIncIdx else { continue }

                // Positional `tools-<idx>` fallback is only safe when it sits in the trailing
                // unstepped tail of `base` and the leading unstepped head of `incoming` (e.g. an
                // active turn whose prompt just rolled off the 15-message WS tail window). Never
                // match an older turn's `tools-<idx>` across stepped boundaries.
                if baseMsg.isPositionalToolId {
                    let isAfterLastBaseStep = lastBaseSteppedIdx.map { baseIdx > $0 } ?? true
                    let isBeforeFirstIncomingStep = firstIncomingSteppedIdx.map { incIdx < $0 } ?? true
                    if !isAfterLastBaseStep || !isBeforeFirstIncomingStep {
                        continue
                    }
                    if let bFloor = baseMsg.floorStepIndex,
                       let iFloor = incoming[incIdx].floorStepIndex,
                       bFloor != iFloor {
                        continue
                    }
                }

                firstBaseMatchIdx = baseIdx
                incomingMatchIdx = incIdx
                break
            }
        }

        if let bIdx = firstBaseMatchIdx, let iIdx = incomingMatchIdx {
            let keptPrefix = trimSupersededTrailingStages(
                base: base,
                prefixEnd: bIdx,
                incoming: incoming,
                incomingMatchIdx: iIdx
            )
            return .splice(keptBasePrefixCount: keptPrefix)
        }

        // Zero overlap between `base` and `incoming`.
        let baseHasStart = base.contains(where: { $0.stepIndex == 0 })
        let incomingHasStart = incoming.contains(where: { $0.stepIndex == 0 })
        if baseHasStart && incomingHasStart {
            return .replaceWithIncoming(disjointGapDetected: false)
        }

        let baseFirstStep = base.compactMap(\.stepIndex).first
        let incomingFirstStep = incoming.compactMap(\.stepIndex).first
        let incomingMaxStep = incoming.compactMap(\.stepIndex).max()

        // Allow prepend only when `incoming` is strictly earlier than `base`.
        if let bFirst = baseFirstStep, let iMax = incomingMaxStep, iMax < bFirst {
            return .prependIncoming
        }
        if let bFirst = baseFirstStep, let iFirst = incomingFirstStep, iFirst < bFirst, incomingMaxStep == nil {
            return .prependIncoming
        }

        // Disjoint newer tail (or unstepped mismatch): never blindly concatenate `base + incoming`
        // (which creates a silent missing-message hole in the middle and poisons local disk cache).
        return .replaceWithIncoming(disjointGapDetected: true)
    }

    private static func trimSupersededTrailingStages(
        base: [MessageDescriptor],
        prefixEnd: Int,
        incoming: [MessageDescriptor],
        incomingMatchIdx: Int
    ) -> Int {
        var kept = prefixEnd
        guard kept > 0 else { return 0 }

        let incomingPrefix = incoming[0..<incomingMatchIdx]
        let incomingMinFloorStep = incoming.compactMap(\.floorStepIndex).min()
        let incomingPrefixHasStageCards = incomingPrefix.contains(where: \.isStageCard)
        let incomingPrefixHasTurnBoundary = incomingPrefix.contains(where: \.isTurnBoundary)

        while kept > 0 {
            let tail = base[kept - 1]
            if let minStep = incomingMinFloorStep,
               let tailStep = tail.floorStepIndex,
               tailStep >= minStep {
                kept -= 1
                continue
            }
            if tail.isStageCard && incomingPrefixHasStageCards && !incomingPrefixHasTurnBoundary {
                kept -= 1
                continue
            }
            break
        }
        return kept
    }

    /// Detects whether the local confirmed message list is structurally inconsistent with the
    /// server's authoritative `totalMessages` count (e.g. a previously persisted beta.6 cache
    /// containing a middle gap or lingering stale stages).
    public static func shouldResetCorruptedCache(
        confirmedCount: Int,
        hasMore: Bool,
        nextOffset: Int,
        serverTotalMessages: Int,
        errorMessageCount: Int,
        hasActiveRevertFloor: Bool,
        hasPendingOptimistic: Bool,
        isLoadingOlder: Bool
    ) -> Bool {
        guard serverTotalMessages > 0, !hasActiveRevertFloor, !hasPendingOptimistic else {
            return false
        }
        // More confirmed messages locally than exist on the server is always stale/duplicate corruption.
        if confirmedCount > serverTotalMessages {
            return true
        }
        // Small downward slack only when error cards exist (in case client-side attempt collapsing
        // merged an extra consecutive error beyond server grouping). Zero slack when no errors exist.
        let errorSlack = max(0, errorMessageCount) * 2
        if !hasMore {
            return (confirmedCount + errorSlack) < serverTotalMessages
        }
        if !isLoadingOlder && nextOffset >= 0 {
            let covered = nextOffset + confirmedCount
            if covered > serverTotalMessages {
                return true
            }
            if (covered + errorSlack) < serverTotalMessages {
                return true
            }
        }
        return false
    }

    /// Only allow clearing `hasMore` when `step-0` is present AND (when `serverTotalMessages` is
    /// known) the confirmed local count covers the full history without a middle gap.
    public static func shouldClearHasMoreForEarliestStep(
        containsStepZero: Bool,
        confirmedCount: Int,
        serverTotalMessages: Int?,
        errorMessageCount: Int = 0
    ) -> Bool {
        guard containsStepZero else { return false }
        if let total = serverTotalMessages, total > 0 {
            let errorSlack = max(0, errorMessageCount) * 2
            return (confirmedCount + errorSlack) >= total && confirmedCount <= total
        }
        return true
    }

    /// Guards `noteDraftSubmitting` against an idempotent second call after the composer was already
    /// cleared in the same submission turn, preserving the recorded `lastSubmittedSnapshotByScope`.
    public static func shouldPreserveSubmittedSnapshotOnEmptyResubmit(
        existingSubmittedAt: Date?,
        now: Date,
        preserveWindowSeconds: TimeInterval = 5.0
    ) -> Bool {
        guard let existingSubmittedAt else { return false }
        let elapsed = now.timeIntervalSince(existingSubmittedAt)
        return elapsed >= 0 && elapsed <= preserveWindowSeconds
    }

    /// Determines whether iOS should follow a successful draft send with an explicit
    /// `DELETE /gateway/drafts?reason=sent` request. Always true for new-conversation draft scopes
    /// and whenever images fell back to inline `media[]` (so older gateways without inline-media
    /// SHA-256 matching still clear already-sent screenshots immediately).
    public static func shouldSendExplicitDraftDeleteOnSuccess(
        isDraftSend: Bool,
        hasInlineFallbackImages: Bool,
        isNewConversationSend: Bool
    ) -> Bool {
        if isNewConversationSend { return true }
        return isDraftSend && hasInlineFallbackImages
    }
}
