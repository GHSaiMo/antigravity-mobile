import Foundation

@main
struct ConversationBatchReadPolicyTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ msg: String) {
        if actual != expected {
            fputs("FAIL: \(msg)\n  expected: \(expected)\n  actual:   \(actual)\n", stderr)
            exit(1)
        }
    }

    static func main() {
        // 1. Markable unread filter excludes approvals, errors, working, archived, drafts, side questions, and subagents
        assertTrue(
            ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: false,
                isError: false, isUnread: true
            ),
            "Idle unread non-draft conversation must be markable"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: true,
                isError: false, isUnread: true
            ),
            "Pending approval (needsAction) must never be cleared by batch mark-as-read"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: true, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: false,
                isError: false, isUnread: true
            ),
            "Side questions must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: true,
                isArchived: false, isWorking: false, needsAction: false,
                isError: false, isUnread: true
            ),
            "Subagents must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: true, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: false,
                isError: false, isUnread: true
            ),
            "Local drafts must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: true, isWorking: false, needsAction: false,
                isError: false, isUnread: true
            ),
            "Archived conversations must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: true, needsAction: false,
                isError: false, isUnread: true
            ),
            "Running conversations must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: false,
                isError: true, isUnread: true
            ),
            "Error conversations must be excluded"
        )
        assertTrue(
            !ConversationBatchReadPolicy.isMarkableUnread(
                isDraft: false, isSideQuestion: false, isSubagent: false,
                isArchived: false, isWorking: false, needsAction: false,
                isError: false, isUnread: false
            ),
            "Already-read conversations must be excluded"
        )

        // 2. Confirmation threshold guards bulk accidental clears while keeping small clears 1-tap
        assertTrue(!ConversationBatchReadPolicy.requiresConfirmation(count: 0), "0 should not require confirmation")
        assertTrue(!ConversationBatchReadPolicy.requiresConfirmation(count: 4), "4 should not require confirmation")
        assertTrue(ConversationBatchReadPolicy.requiresConfirmation(count: 5), "5 should require confirmation")
        assertTrue(ConversationBatchReadPolicy.requiresConfirmation(count: 25), "25 should require confirmation")

        // 3. Per-item effective view dates and clock-skew isolation
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        let normalMod = now.addingTimeInterval(-30)
        let slightAheadMod = now.addingTimeInterval(10)
        let skewedFutureMod = now.addingTimeInterval(600) // +10 min skewed host clock

        let plan = ConversationBatchReadPolicy.makeBatchPlan(
            items: [
                ("  ", normalMod),
                ("deleted-1", normalMod),
                ("c1", normalMod),
                ("c1", slightAheadMod), // duplicate must be ignored
                ("c2", slightAheadMod),
                ("c-skewed", skewedFutureMod),
                ("c3", nil),
            ],
            now: now,
            chunkSize: 2,
            isDeleted: { $0 == "deleted-1" }
        )

        // Local entries preserve per-item viewDate without letting c-skewed pollute c1/c2/c3
        assertEqual(plan.localEntries.map(\.cascadeId), ["c1", "c2", "c-skewed", "c3"], "Order, dedup, empty & tombstone filtering")
        assertEqual(plan.localEntries[0].viewDate, now, "c1 past lastModified uses now")
        assertEqual(plan.localEntries[1].viewDate, slightAheadMod.addingTimeInterval(1.0), "c2 uses slightAheadMod + 1s")
        assertEqual(plan.localEntries[2].viewDate, skewedFutureMod.addingTimeInterval(1.0), "c-skewed keeps its own future floor")
        assertEqual(plan.localEntries[3].viewDate, now, "c3 nil lastModified uses now")

        // Remote chunks: normal items split by chunkSize=2 ([c1, c2], [c3]), skewed item isolated ([c-skewed])
        assertEqual(plan.remoteChunks.count, 3, "Expected 2 normal chunks + 1 isolated skewed chunk")
        assertEqual(plan.remoteChunks[0].cascadeIds, ["c1", "c2"], "Chunk 0 contains first 2 normal items")
        assertEqual(plan.remoteChunks[0].viewDate, slightAheadMod.addingTimeInterval(1.0), "Chunk 0 max viewDate stays within 60s skew bound")
        assertEqual(plan.remoteChunks[1].cascadeIds, ["c3"], "Chunk 1 contains remaining normal item")
        assertEqual(plan.remoteChunks[1].viewDate, now, "Chunk 1 viewDate unaffected by c2 or c-skewed")
        assertEqual(plan.remoteChunks[2].cascadeIds, ["c-skewed"], "Skewed item isolated into its own RPC")
        assertEqual(plan.remoteChunks[2].viewDate, skewedFutureMod.addingTimeInterval(1.0), "Isolated item keeps its future viewDate")

        print("✅ ConversationBatchReadPolicyTests passed all assertions.")
    }
}
