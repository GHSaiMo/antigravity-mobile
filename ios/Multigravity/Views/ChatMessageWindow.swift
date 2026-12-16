/// A bounded slice of actual rows. The count is independent of the number of
/// trajectory steps (several steps can collapse into a single tool batch).
struct ChatMessageWindow {
    static let capacity = 40
    private static let refillMargin = 12
    private static let neighborByteBudget = 64 * 1024

    let rows: ArraySlice<ChatMessage>
    let atStart: Bool
    let atEnd: Bool

    init(_ messages: [ChatMessage], centeredOn id: String?) {
        let center = id.flatMap { id in messages.firstIndex { $0.id == id } } ?? max(0, messages.count - 1)
        var lower = max(0, min(center - Self.capacity / 2, messages.count - Self.capacity))
        var upper = min(lower + Self.capacity, messages.count)
        // Bound rich-text layout on either side of the focus. Include the row
        // crossing each budget so there is always a neighbor to scroll into.
        var bytes = 0
        for index in (lower..<center).reversed() {
            bytes += messages[index].content.utf8.count
            if bytes >= Self.neighborByteBudget {
                lower = index
                break
            }
        }
        bytes = 0
        for index in min(center + 1, upper)..<upper {
            bytes += messages[index].content.utf8.count
            if bytes >= Self.neighborByteBudget {
                upper = index + 1
                break
            }
        }
        rows = messages[lower..<upper]
        atStart = lower == 0
        atEnd = upper == messages.count
    }

    func contains(_ id: String) -> Bool {
        rows.contains { $0.id == id }
    }

    func nextCenter(around id: String, nearEnd: Bool) -> String? {
        guard let index = rows.firstIndex(where: { $0.id == id }) else { return nil }
        if !atStart && index - rows.startIndex < Self.refillMargin { return id }
        if !atEnd && rows.endIndex - index <= Self.refillMargin { return id }
        if !atEnd && nearEnd && index - rows.startIndex >= Self.capacity / 2 {
            // Many compact tool rows may fit at once. Shift by at most the number
            // of rows above the anchor, keeping it in the new window.
            return rows[min(rows.endIndex - 1, index + Self.refillMargin / 2)].id
        }
        // A slice pinned against either boundary can be asymmetric. Keep
        // the reader as its center before a prepend or append moves that edge.
        return atStart || atEnd ? id : nil
    }
}
