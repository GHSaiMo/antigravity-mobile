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
