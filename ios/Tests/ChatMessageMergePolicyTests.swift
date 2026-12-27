// Run with:
// swiftc -parse-as-library ios/Multigravity/Services/ChatMessageMergePolicy.swift ios/Tests/ChatMessageMergePolicyTests.swift -o /tmp/chat-message-merge-policy-tests && /tmp/chat-message-merge-policy-tests && rm -f /tmp/chat-message-merge-policy-tests

import Foundation

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private typealias Desc = ChatMessageMergePolicy.MessageDescriptor

private func userMsg(_ step: Int, content: String = "u") -> Desc {
    Desc(id: "step-\(step)", stepIndex: step, kind: .user, userContent: content)
}

private func agentMsg(_ step: Int) -> Desc {
    Desc(id: "step-\(step)", stepIndex: step, kind: .agent)
}

private func toolsMsg(_ idx: Int, floorStep: Int? = nil) -> Desc {
    Desc(id: "tools-\(idx)", stepIndex: nil, floorStepIndex: floorStep, kind: .toolBatch)
}

private func stepPlanMsg(_ anchor: Int) -> Desc {
    // Deliberately pass `stepIndex: anchor` in some tests to verify ChatMessageMergePolicy
    // itself enforces non-monotonic treatment for `.stepPlan` even if a caller passes anchor.
    Desc(id: "step-plan-\(anchor)", stepIndex: anchor, kind: .stepPlan)
}

@main
enum ChatMessageMergePolicyTests {
    static func main() {
        testDisjointNewerTailNeverConcatenatesWithGap()
        testOverlappingTailSplicesCleanly()
        testTrailingStaleToolAndPlanStagesTrimmedWhenReplaced()
        testEarlierTurnStagesArePreserved()
        testPositionalToolsIdDoesNotCollideAcrossDisjointTurns()
        testTrailingUnsteppedToolsOverlapMergesWhenPromptRolledOffWindow()
        testPrependStrictlyEarlierPageStillWorks()
        testStepPlanAnchorNeverTrimsEarlierAgentMessagesDuringMerge()
        testMovedStepPlanNeverDropsIntermediateAgentMessages()
        testTrailingStepPlanAnchorSplicesWhenNoSteppedOverlap()
        testInversionRotationPolicyGuardsAgainstMidListAnomalies()
        testCorruptedCacheDetectionAndHealthyGuards()
        testClearHasMoreRequiresConsistentTotalWhenKnown()
        testDraftSubmissionGuards()
        print("ChatMessageMergePolicyTests passed")
    }

    static func testDisjointNewerTailNeverConcatenatesWithGap() {
        // Repro of Telegram mgyapp:307:
        // Local disk cache holds 20 messages [step-0..step-38], server advanced to 50 messages and
        // sends latest 15-message tail [step-100..step-128]. Zero overlap -> must replace cleanly,
        // NEVER concatenate into a gapped [0..38, 100..128] array!
        let base: [Desc] = (0..<20).map { i in
            i % 2 == 0 ? userMsg(i * 2) : agentMsg(i * 2)
        }
        let incoming: [Desc] = (0..<15).map { i in
            let step = 100 + i * 2
            return i % 2 == 0 ? userMsg(step) : agentMsg(step)
        }

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(
            resolution,
            .replaceWithIncoming(disjointGapDetected: true),
            "disjoint newer tail must trigger clean snapshot replacement, never blind base+incoming concatenation"
        )
    }

    static func testOverlappingTailSplicesCleanly() {
        let base: [Desc] = [userMsg(0), agentMsg(2), userMsg(4), agentMsg(6), userMsg(8), agentMsg(10)]
        let incoming: [Desc] = [userMsg(8), agentMsg(10), userMsg(12), agentMsg(14)]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(resolution, .splice(keptBasePrefixCount: 4), "should splice cleanly at step-8")
    }

    static func testTrailingStaleToolAndPlanStagesTrimmedWhenReplaced() {
        // Turn 2 previously cached an old tools-3 and step-plan-3 before step-6(agent).
        // Server updated the turn with step-plan-4 and shifted tools-4 before step-6(agent).
        // Merging on anchor step-6 must drop stale [step-plan-3, tools-3] rather than leaving old stages!
        let base: [Desc] = [
            userMsg(0),
            agentMsg(1),
            userMsg(2),
            stepPlanMsg(3),
            toolsMsg(3),
            agentMsg(6)
        ]
        let incoming: [Desc] = [
            stepPlanMsg(4),
            toolsMsg(4),
            agentMsg(6),
            userMsg(7),
            agentMsg(8)
        ]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(
            resolution,
            .splice(keptBasePrefixCount: 3),
            "stale same-turn step-plan-3 and tools-3 must be trimmed before splicing authoritative incoming stages"
        )
    }

    static func testEarlierTurnStagesArePreserved() {
        // Turn 1 has [user(0), tools-1, agent(2)]. Turn 2 starts at user(3).
        // Incoming starts at user(3) -> must preserve Turn 1's tools-1 untouched.
        let base: [Desc] = [userMsg(0), toolsMsg(1, floorStep: 1), agentMsg(2), userMsg(3), agentMsg(4)]
        let incoming: [Desc] = [userMsg(3), agentMsg(4), userMsg(5)]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(resolution, .splice(keptBasePrefixCount: 3), "earlier turn messages and tools must stay intact")
    }

    static func testPositionalToolsIdDoesNotCollideAcrossDisjointTurns() {
        // Corrupted/shifted cache has tools-15 inside an older turn (followed by stepped messages),
        // while incoming is a much newer turn whose positional ID also happens to be tools-15.
        let base: [Desc] = [userMsg(0), toolsMsg(15, floorStep: 5), agentMsg(10), userMsg(20), agentMsg(25)]
        let incoming: [Desc] = [toolsMsg(15, floorStep: 90), agentMsg(95), userMsg(100)]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(
            resolution,
            .replaceWithIncoming(disjointGapDetected: true),
            "positional tools-15 must never match across stepped turn boundaries"
        )
    }

    static func testTrailingUnsteppedToolsOverlapMergesWhenPromptRolledOffWindow() {
        // Live turn where the user prompt just rolled off the 15-message WS tail window:
        // base ends with trailing unstepped tools-19 and incoming starts with the same tools-19.
        let base: [Desc] = [userMsg(0), agentMsg(2), userMsg(40), toolsMsg(19, floorStep: 41)]
        let incoming: [Desc] = [toolsMsg(19, floorStep: 41), agentMsg(45), userMsg(46)]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(resolution, .splice(keptBasePrefixCount: 3), "trailing same-turn unstepped tools batch should merge cleanly")
    }

    static func testPrependStrictlyEarlierPageStillWorks() {
        let base: [Desc] = [userMsg(20), agentMsg(22)]
        let incoming: [Desc] = [userMsg(0), agentMsg(2)]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(resolution, .prependIncoming, "strictly earlier page should prepend cleanly")
    }

    static func testStepPlanAnchorNeverTrimsEarlierAgentMessagesDuringMerge() {
        // Real regression from conversation 67c4c165 (Build 153):
        // Turn 4 created step-plan-262 early, emitted intermediate agent replies 268..299,
        // and gateway placed step-plan-262 at the end of Turn 4 (after step-299, before step-305).
        // When merging the 15-message tail [tools-28, step-287 .. step-299, step-plan-262, tools-37, step-305, step-306, tools-41, step-309]
        // onto cached full history, step-plan-262's early anchor (262) must NEVER drag incomingMinFloorStep
        // back to 262 or trim real historical agent messages step-268..step-285!
        let base: [Desc] = [
            userMsg(230),
            toolsMsg(16, floorStep: 233),
            agentMsg(268),
            toolsMsg(18, floorStep: 271),
            agentMsg(272),
            agentMsg(285),
            toolsMsg(28, floorStep: 286),
            agentMsg(287),
            toolsMsg(30, floorStep: 289),
            agentMsg(291),
            agentMsg(299),
            stepPlanMsg(262),
            toolsMsg(37, floorStep: 302),
            agentMsg(305)
        ]
        let incoming: [Desc] = [
            toolsMsg(28, floorStep: 286),
            agentMsg(287),
            toolsMsg(30, floorStep: 289),
            agentMsg(291),
            agentMsg(299),
            stepPlanMsg(262),
            toolsMsg(37, floorStep: 302),
            agentMsg(305),
            userMsg(306),
            toolsMsg(41, floorStep: 308),
            agentMsg(309)
        ]

        let resolution = ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming)
        assertEqual(
            resolution,
            .splice(keptBasePrefixCount: 6),
            "must keep [user-230, tools-16, agent-268, tools-18, agent-272, agent-285] intact and only trim tools-28 before splicing"
        )
    }

    static func testMovedStepPlanNeverDropsIntermediateAgentMessages() {
        // Long turn where step-plan-262 was previously cached after step-287, then moved forward
        // after step-299 as more intermediate replies arrived.
        // Case 1: Stepped overlap exists at step-295 -> Pass 1 must anchor on step-295, NOT step-plan-262,
        // preserving step-291 in base[0..<kept].
        let base: [Desc] = [
            agentMsg(287),
            stepPlanMsg(262),
            agentMsg(291),
            agentMsg(295),
            agentMsg(299)
        ]
        let incomingWithOverlap: [Desc] = [
            agentMsg(295),
            agentMsg(299),
            stepPlanMsg(262),
            toolsMsg(37, floorStep: 302),
            agentMsg(305)
        ]
        assertEqual(
            ChatMessageMergePolicy.resolveMerge(base: base, incoming: incomingWithOverlap),
            .splice(keptBasePrefixCount: 3),
            "must anchor on monotonic step-295 so step-291 is preserved"
        )

        // Case 2: No stepped overlap (incoming starts at moved step-plan-262 followed by step-305).
        // Pass 2 must reject matching base's old step-plan-262 across stepped replies 291..299
        // and trigger a clean tail reset instead of silently erasing 291..299.
        let incomingWithoutSteppedOverlap: [Desc] = [
            stepPlanMsg(262),
            toolsMsg(37, floorStep: 302),
            agentMsg(305)
        ]
        assertEqual(
            ChatMessageMergePolicy.resolveMerge(base: base, incoming: incomingWithoutSteppedOverlap),
            .replaceWithIncoming(disjointGapDetected: true),
            "moved step-plan across stepped boundaries must not match in Pass 2 and erase intermediate replies"
        )
    }

    static func testTrailingStepPlanAnchorSplicesWhenNoSteppedOverlap() {
        // Active turn whose last stepped message rolled off incoming, leaving step-plan-262
        // at the trailing unstepped tail of base and leading unstepped head of incoming.
        let base: [Desc] = [agentMsg(299), stepPlanMsg(262), toolsMsg(37, floorStep: 302)]
        let incoming: [Desc] = [stepPlanMsg(262), toolsMsg(37, floorStep: 302), agentMsg(305)]
        assertEqual(
            ChatMessageMergePolicy.resolveMerge(base: base, incoming: incoming),
            .splice(keptBasePrefixCount: 1),
            "trailing same-turn step-plan anchor should splice cleanly"
        )
    }

    static func testInversionRotationPolicyGuardsAgainstMidListAnomalies() {
        // 1. Healthy 15-message tail from real conversation 67c4c165 (step-plan-262 has nil monotonic step).
        let healthyTailSteps: [Int?] = [nil, 287, nil, 291, nil, 295, 297, nil, 299, nil, nil, 305, 306, nil, 309]
        assertEqual(
            ChatMessageMergePolicy.findInversionRotationIndex(stepIndices: healthyTailSteps),
            nil,
            "healthy tail with non-monotonic step-plan excluded must never rotate"
        )

        // 2. Defense-in-depth: even if a single rogue non-monotonic step (262) appeared between 299 and 305,
        // tail max (309) is NOT < head min (287), so it must NEVER rotate the whole conversation!
        let rogueMidDropSteps: [Int?] = [nil, 287, nil, 291, nil, 295, 297, nil, 299, 262, nil, 305, 306, nil, 309]
        assertEqual(
            ChatMessageMergePolicy.findInversionRotationIndex(stepIndices: rogueMidDropSteps),
            nil,
            "single mid-list backwards step must never trigger tail+head rotation"
        )

        // 3. Genuine whole-segment cyclic inversion: [20, 25, 0, 5, 10] -> drop at index 2.
        let trueInversion: [Int?] = [20, nil, 25, 0, nil, 5, 10]
        assertEqual(
            ChatMessageMergePolicy.findInversionRotationIndex(stepIndices: trueInversion),
            3,
            "genuine whole-segment inversion must rotate at index 3"
        )

        // 4. Self-heal already-corrupted Build 153 disk cache:
        // [step-plan-262(nil), tools-37(nil), 305, 306, nil, 309, tools-28(nil), 287, nil, 291, nil, 295, 297, nil, 299]
        // head steps = [305, 306, 309] (min 305), tail steps = [287, 291, 295, 297, 299] (max 299 < 305) -> heals!
        let corruptedBuild153Cache: [Int?] = [nil, nil, 305, 306, nil, 309, nil, 287, nil, 291, nil, 295, 297, nil, 299]
        assertEqual(
            ChatMessageMergePolicy.findInversionRotationIndex(stepIndices: corruptedBuild153Cache),
            7,
            "corrupted Build 153 rotated cache must self-heal back to chronological order"
        )

        // 5. Non-monotonic tail (multiple drops) must not arbitrarily rotate.
        let scrambledTail: [Int?] = [20, 25, 10, 5, 12]
        assertEqual(
            ChatMessageMergePolicy.findInversionRotationIndex(stepIndices: scrambledTail),
            nil,
            "non-monotonic tail must not trigger blind single-point rotation"
        )
    }

    static func testCorruptedCacheDetectionAndHealthyGuards() {
        // 1. Gapped beta.6 cache: hasMore=false, 35 cached messages, server has 50 -> must self-heal.
        assertTrue(
            ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 35,
                hasMore: false,
                nextOffset: 0,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "gapped cache with hasMore=false must trigger self-heal"
        )

        // 2. Stale extra local stages: confirmedCount > serverTotalMessages -> always heal.
        assertTrue(
            ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 22,
                hasMore: false,
                nextOffset: 0,
                serverTotalMessages: 20,
                errorMessageCount: 2,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "more local confirmed messages than server total must trigger self-heal"
        )

        // 3. Drifted hasMore window: nextOffset + confirmedCount != serverTotal -> heal when idle.
        assertTrue(
            ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 15,
                hasMore: true,
                nextOffset: 20,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "drifted hasMore window (20+15 < 50) must trigger self-heal"
        )

        // 4. Healthy full history -> never reset.
        assertTrue(
            !ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 50,
                hasMore: false,
                nextOffset: 0,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "healthy full cache must not reset"
        )

        // 5. Healthy paginated tail (35 + 15 == 50) -> never reset.
        assertTrue(
            !ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 15,
                hasMore: true,
                nextOffset: 35,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "healthy paginated tail must not reset"
        )

        // 6. Active revert floor / pending optimistic / loading older guards suppress false resets.
        assertTrue(
            !ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 35,
                hasMore: false,
                nextOffset: 0,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: true,
                hasPendingOptimistic: false,
                isLoadingOlder: false
            ),
            "active revert floor must suppress cache reset"
        )
        assertTrue(
            !ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 35,
                hasMore: false,
                nextOffset: 0,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: true,
                isLoadingOlder: false
            ),
            "pending optimistic send must suppress cache reset"
        )
        assertTrue(
            !ChatMessageMergePolicy.shouldResetCorruptedCache(
                confirmedCount: 15,
                hasMore: true,
                nextOffset: 20,
                serverTotalMessages: 50,
                errorMessageCount: 0,
                hasActiveRevertFloor: false,
                hasPendingOptimistic: false,
                isLoadingOlder: true
            ),
            "in-flight loadOlderMessages must suppress hasMore window reset"
        )
    }

    static func testClearHasMoreRequiresConsistentTotalWhenKnown() {
        assertTrue(
            !ChatMessageMergePolicy.shouldClearHasMoreForEarliestStep(
                containsStepZero: true,
                confirmedCount: 35,
                serverTotalMessages: 50
            ),
            "presence of step-0 alone must NOT clear hasMore when confirmedCount < serverTotalMessages"
        )
        assertTrue(
            ChatMessageMergePolicy.shouldClearHasMoreForEarliestStep(
                containsStepZero: true,
                confirmedCount: 50,
                serverTotalMessages: 50
            ),
            "presence of step-0 with full serverTotalMessages should clear hasMore"
        )
        assertTrue(
            ChatMessageMergePolicy.shouldClearHasMoreForEarliestStep(
                containsStepZero: true,
                confirmedCount: 12,
                serverTotalMessages: nil
            ),
            "legacy gateway without serverTotalMessages keeps step-0 behavior"
        )
    }

    static func testDraftSubmissionGuards() {
        let now = Date()
        assertTrue(
            ChatMessageMergePolicy.shouldPreserveSubmittedSnapshotOnEmptyResubmit(
                existingSubmittedAt: now.addingTimeInterval(-0.2),
                now: now
            ),
            "second empty noteDraftSubmitting within 5s must preserve lastSubmittedSnapshot"
        )
        assertTrue(
            !ChatMessageMergePolicy.shouldPreserveSubmittedSnapshotOnEmptyResubmit(
                existingSubmittedAt: now.addingTimeInterval(-10.0),
                now: now
            ),
            "stale snapshot beyond 5s window should be cleared on empty submit"
        )
        assertTrue(
            ChatMessageMergePolicy.shouldSendExplicitDraftDeleteOnSuccess(
                isDraftSend: true,
                hasInlineFallbackImages: true,
                isNewConversationSend: false
            ),
            "inline fallback image draft send must send explicit DELETE ?reason=sent"
        )
        assertTrue(
            !ChatMessageMergePolicy.shouldSendExplicitDraftDeleteOnSuccess(
                isDraftSend: true,
                hasInlineFallbackImages: false,
                isNewConversationSend: false
            ),
            "regular text/attachmentId draft send relies on gateway atomic tombstone"
        )
        assertTrue(
            ChatMessageMergePolicy.shouldSendExplicitDraftDeleteOnSuccess(
                isDraftSend: false,
                hasInlineFallbackImages: false,
                isNewConversationSend: true
            ),
            "new conversation send always clears origin draft scope explicitly"
        )
    }
}
