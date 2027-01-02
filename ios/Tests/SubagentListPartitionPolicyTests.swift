// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/SubagentListPartitionPolicy.swift ios/Tests/SubagentListPartitionPolicyTests.swift -o /tmp/subagent-list-partition-policy-tests && /tmp/subagent-list-partition-policy-tests

import Foundation

@main
enum SubagentListPartitionPolicyTests {
    static func main() {
        // 1. 220-item long-running task: separates running vs finished, sorts newest-first,
        //    and prioritizes waiting running agents at the top.
        var entries: [SubagentListPartitionPolicy.Entry] = []
        for i in 0..<220 {
            let isRunning = (i == 5 || i == 150 || i == 219)
            let isWaiting = (i == 5)
            entries.append(
                SubagentListPartitionPolicy.Entry(
                    id: "sa-\(i)",
                    isRunning: isRunning,
                    isWaiting: isWaiting,
                    stepIndex: i * 10,
                    originalIndex: i
                )
            )
        }
        let part = SubagentListPartitionPolicy.partition(entries)
        precondition(part.runningIndices == [5, 219, 150], "expected waiting(5) first then newest running(219, 150), got \(part.runningIndices)")
        precondition(part.finishedIndices.count == 217, "expected 217 finished, got \(part.finishedIndices.count)")
        precondition(part.finishedIndices.first == 218, "expected newest finished(218) first, got \(String(describing: part.finishedIndices.first))")
        precondition(part.finishedIndices.last == 0, "expected oldest finished(0) last, got \(String(describing: part.finishedIndices.last))")
        precondition(part.defaultCategory == .running)

        // 2. Fallback to reverse originalIndex when stepIndex is nil.
        let noStep = [
            SubagentListPartitionPolicy.Entry(id: "old", isRunning: false, stepIndex: nil, originalIndex: 0),
            SubagentListPartitionPolicy.Entry(id: "mid", isRunning: false, stepIndex: nil, originalIndex: 1),
            SubagentListPartitionPolicy.Entry(id: "new", isRunning: false, stepIndex: nil, originalIndex: 2),
        ]
        let noStepPart = SubagentListPartitionPolicy.partition(noStep)
        precondition(noStepPart.finishedIndices == [2, 1, 0])
        precondition(noStepPart.defaultCategory == .finished)

        // 3. Category resolution respects manual selection unless bucket empties while the other has items.
        precondition(SubagentListPartitionPolicy.resolveCategory(current: .running, userSelected: false, runningCount: 0, finishedCount: 5) == .finished)
        precondition(SubagentListPartitionPolicy.resolveCategory(current: .finished, userSelected: false, runningCount: 2, finishedCount: 5) == .running)
        precondition(SubagentListPartitionPolicy.resolveCategory(current: .finished, userSelected: true, runningCount: 2, finishedCount: 5) == .finished)
        precondition(SubagentListPartitionPolicy.resolveCategory(current: .running, userSelected: true, runningCount: 0, finishedCount: 5) == .finished)
        precondition(SubagentListPartitionPolicy.resolveCategory(current: .finished, userSelected: true, runningCount: 2, finishedCount: 0) == .running)

        // 4. Pagination helpers bound initial render & expand cleanly for 200+ items.
        precondition(SubagentListPartitionPolicy.visibleCount(total: 217, limit: 20) == 20)
        precondition(SubagentListPartitionPolicy.remainingCount(total: 217, limit: 20) == 197)
        precondition(SubagentListPartitionPolicy.nextLimit(current: 20, total: 217) == 50)
        precondition(SubagentListPartitionPolicy.nextLimit(current: 200, total: 217) == 217)
        precondition(SubagentListPartitionPolicy.remainingCount(total: 12, limit: 20) == 0)

        print("SubagentListPartitionPolicyTests passed")
    }
}
