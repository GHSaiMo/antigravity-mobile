import Foundation

@main
struct ConversationDeleteCascadePolicyTests {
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
        // 1. Standalone conversations with no side branches return .none
        let nodesNoSide = [
            ConversationDeleteCascadeNode(id: "parent-1", isSideQuestion: false, branchParentId: nil, isWorking: false),
            ConversationDeleteCascadeNode(id: "fork-1", isSideQuestion: false, branchParentId: "parent-1", isWorking: true),
        ]
        let impactStandaloneFork = ConversationDeleteCascadePolicy.impact(for: "parent-1", in: nodesNoSide)
        assertEqual(impactStandaloneFork, .none, "Promoted standalone fork (isSideQuestion=false) must NOT be counted as cascade-deleted side branch")

        // 2. Direct + nested /btw side branches are counted accurately with runningCount
        let nodesNested = [
            ConversationDeleteCascadeNode(id: "parent-1", isSideQuestion: false, branchParentId: nil, isWorking: false),
            ConversationDeleteCascadeNode(id: "side-1", isSideQuestion: true, branchParentId: "parent-1", isWorking: true),
            ConversationDeleteCascadeNode(id: "side-2", isSideQuestion: true, branchParentId: "parent-1", isWorking: false),
            ConversationDeleteCascadeNode(id: "nested-side-3", isSideQuestion: true, branchParentId: "side-1", isWorking: true),
            ConversationDeleteCascadeNode(id: "other-side", isSideQuestion: true, branchParentId: "parent-2", isWorking: true),
            ConversationDeleteCascadeNode(id: "promoted-fork", isSideQuestion: false, branchParentId: "parent-1", isWorking: true),
        ]
        let impactNested = ConversationDeleteCascadePolicy.impact(for: "parent-1", in: nodesNested)
        assertEqual(impactNested.totalCount, 3, "Should include 2 direct + 1 nested side branches")
        assertEqual(impactNested.runningCount, 2, "Should count 2 running side branches")
        assertEqual(impactNested.descendantIds, ["side-1", "side-2", "nested-side-3"], "BFS order should collect direct then nested descendants")
        assertTrue(impactNested.hasSideBranches, "hasSideBranches should be true")

        // 3. Deleting a leaf side question reports .none; deleting side-1 reports nested-side-3
        assertEqual(ConversationDeleteCascadePolicy.impact(for: "side-2", in: nodesNested), .none, "Leaf side branch has no descendants")
        let impactSide1 = ConversationDeleteCascadePolicy.impact(for: "side-1", in: nodesNested)
        assertEqual(impactSide1.descendantIds, ["nested-side-3"], "Deleting side-1 cascades to nested-side-3")
        assertEqual(impactSide1.runningCount, 1, "nested-side-3 is running")

        // 4. Cycles and duplicate node entries terminate safely without double counting
        let nodesCyclic = [
            ConversationDeleteCascadeNode(id: "a", isSideQuestion: true, branchParentId: "b", isWorking: true),
            ConversationDeleteCascadeNode(id: "b", isSideQuestion: true, branchParentId: "a", isWorking: false),
            ConversationDeleteCascadeNode(id: "b", isSideQuestion: true, branchParentId: "a", isWorking: true),
        ]
        let impactCyclic = ConversationDeleteCascadePolicy.impact(for: "a", in: nodesCyclic)
        assertEqual(impactCyclic.descendantIds, ["b"], "Cycle + duplicate should visit b once and terminate")
        assertEqual(impactCyclic.runningCount, 0, "First occurrence of b wins without double counting")

        // 5. Empty/whitespace IDs return .none
        assertEqual(ConversationDeleteCascadePolicy.impact(for: "   ", in: nodesNested), .none, "Whitespace target returns .none")

        print("✅ ConversationDeleteCascadePolicyTests passed all assertions.")
    }
}
