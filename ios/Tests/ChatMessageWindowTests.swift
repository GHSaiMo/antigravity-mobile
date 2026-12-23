// From the repo root:
// swiftc ios/Multigravity/Views/ChatMessageWindow.swift ios/Tests/ChatMessageWindowTests.swift -o /tmp/chat-window-tests && /tmp/chat-window-tests

// Standalone fixture for the layout policy, with no UIKit or simulator dependency.
struct ChatMessage {
    let id: String
    let content: String
}

@main
enum ChatMessageWindowTests {
    static func main() {
        let rows = (0..<1200).map { ChatMessage(id: "step-\($0)", content: "hello") }
        let empty = ChatMessageWindow([], centeredOn: nil)
        precondition(empty.atStart && empty.atEnd && empty.rows.isEmpty)
        for count in [1, 15, 39, 40, 41, 370, 1200] {
            let messages = Array(rows.prefix(count))
            let tail = ChatMessageWindow(messages, centeredOn: nil)
            precondition(tail.atEnd && tail.rows.last?.id == messages.last?.id)
            precondition(tail.rows.count == min(count, ChatMessageWindow.capacity))
            precondition(ChatMessageWindow(messages, centeredOn: "gone").atEnd)
            for message in messages {
                let window = ChatMessageWindow(messages, centeredOn: message.id)
                precondition(window.contains(message.id))
                precondition(window.atStart == (window.rows.first?.id == messages.first?.id))
                precondition(window.atEnd == (window.rows.last?.id == messages.last?.id))
            }
            traverse(messages)
        }

        let large = String(repeating: "高度变化", count: 10_000)
        let heavy = rows.map { ChatMessage(id: $0.id, content: large) }
        let thinking = ChatMessageWindow.Thinking(focus: "working", startedAt: nil)
        let held = ChatMessageWindow(rows, centeredOn: nil, thinking: thinking)
        precondition(held.thinking?.focus == "working")
        precondition(ChatMessageWindow(rows, centeredOn: "step-598", thinking: thinking).thinking == nil)
        precondition(ChatMessageWindow(rows, centeredOn: nil).thinking == nil)
        precondition(ChatMessageWindow(heavy, centeredOn: "step-600").rows.count == 3)
        traverse(heavy)
        let mixed = rows.enumerated().map { $0.offset.isMultiple(of: 17) ? heavy[$0.offset] : $0.element }
        traverse(mixed)
        // The current reader and the previous chapter target often differ by
        // a few rows. Either side can grow past the budget during live sync.
        for direction in [-1, 1] {
            var updated = rows
            let id = rows[598 + direction * 6].id
            updated[598 + direction * 3] = heavy[598 + direction * 3]
            let previous = ChatMessageWindow(updated, centeredOn: "step-598")
            precondition(!previous.contains(id))
            let current = ChatMessageWindow(updated, centeredOn: "step-598", retaining: id)
            precondition(current.contains(id) && current.rows.count <= ChatMessageWindow.capacity)
            let missing = ChatMessageWindow(updated, centeredOn: "step-598", retaining: "deleted")
            precondition(missing.rows.indices == previous.rows.indices)
        }
        let original = ChatMessageWindow(rows, centeredOn: "step-600")
        let prepended = ChatMessageWindow([ChatMessage(id: "older", content: "")] + rows, centeredOn: "step-600")
        precondition(original.rows.map(\.id) == prepended.rows.map(\.id))
        // While reading a slice clamped to the start or end of history, the
        // opposite edge must not evict the reader as more messages arrive.
        for atEnd in [true, false] {
            let initial = Array(atEnd ? rows.prefix(80) : rows.suffix(80))
            let slice = ChatMessageWindow(initial, centeredOn: atEnd ? nil : initial.first?.id)
            for row in slice.rows {
                let center = slice.nextCenter(around: row.id, nearEnd: false)
                let expanded = ChatMessageWindow(rows, centeredOn: center)
                precondition(expanded.contains(row.id))
            }
        }
        // Bootstrap entry budget: keep frame 0 compact on long or heavy conversations
        // while preserving tail, bookmark, and unread-reply focus anchors.
        let bootstrapShort = ChatMessageWindow(
            rows,
            centeredOn: nil,
            capacity: ChatMessageWindow.bootstrapCapacity,
            neighborByteBudget: ChatMessageWindow.bootstrapNeighborByteBudget
        )
        precondition(bootstrapShort.atEnd && !bootstrapShort.atStart)
        precondition(bootstrapShort.rows.count == ChatMessageWindow.bootstrapCapacity)
        precondition(bootstrapShort.rows.last?.id == rows.last?.id)

        let mediumHeavy = rows.map { ChatMessage(id: $0.id, content: String(repeating: "a", count: 5_000)) }
        let bootstrapHeavyTail = ChatMessageWindow(
            mediumHeavy,
            centeredOn: nil,
            capacity: ChatMessageWindow.bootstrapCapacity,
            neighborByteBudget: ChatMessageWindow.bootstrapNeighborByteBudget
        )
        // Center row + 2 preceding 5KB rows (= 10KB >= 8KB budget) -> 3 rows instead of 12/40.
        precondition(bootstrapHeavyTail.atEnd && bootstrapHeavyTail.rows.count == 3)
        let bootstrapHeavyMid = ChatMessageWindow(
            mediumHeavy,
            centeredOn: "step-600",
            capacity: ChatMessageWindow.bootstrapCapacity,
            neighborByteBudget: ChatMessageWindow.bootstrapNeighborByteBudget
        )
        precondition(bootstrapHeavyMid.contains("step-600"))
        precondition(bootstrapHeavyMid.rows.count == 5)
        precondition(!bootstrapHeavyMid.atStart && !bootstrapHeavyMid.atEnd)

        let smallConv = Array(rows.prefix(6))
        let bootstrapSmall = ChatMessageWindow(
            smallConv,
            centeredOn: nil,
            capacity: ChatMessageWindow.bootstrapCapacity,
            neighborByteBudget: ChatMessageWindow.bootstrapNeighborByteBudget
        )
        precondition(bootstrapSmall.atStart && bootstrapSmall.atEnd && bootstrapSmall.rows.count == 6)

        print("ChatMessageWindowTests passed")
    }

    // Simulate large flings all the way back and forward. A refill may not
    // discard the reader, get stuck, skip any range or mistake an edge for EOF.
    static func traverse(_ messages: [ChatMessage]) {
        var window = ChatMessageWindow(messages, centeredOn: nil)
        while !window.atStart {
            let id = window.rows.first!.id
            let next = ChatMessageWindow(messages, centeredOn: window.nextCenter(around: id, nearEnd: false))
            precondition(next.contains(id) && next.rows.startIndex < window.rows.startIndex)
            window = next
        }
        while !window.atEnd {
            let id = window.rows.last!.id
            let next = ChatMessageWindow(messages, centeredOn: window.nextCenter(around: id, nearEnd: true))
            precondition(next.contains(id) && next.rows.endIndex > window.rows.endIndex)
            window = next
        }
    }
}
