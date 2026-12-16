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
        precondition(ChatMessageWindow(heavy, centeredOn: "step-600").rows.count == 3)
        traverse(heavy)
        let mixed = rows.enumerated().map { $0.offset.isMultiple(of: 17) ? heavy[$0.offset] : $0.element }
        traverse(mixed)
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
