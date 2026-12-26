/// A bounded slice of actual rows. The count is independent of the number of
/// trajectory steps (several steps can collapse into a single tool batch).
struct ChatMessageWindow {
    static let capacity = 40
    static let bootstrapCapacity = 12
    private static let refillMargin = 12
    static let neighborByteBudget = 64 * 1024
    static let bootstrapNeighborByteBudget = 8 * 1024

    let rows: ArraySlice<ChatMessage>
    let atStart: Bool
    let atEnd: Bool
    let neighborByteBudget: Int
    // The status row also occupies scrollable space. Keep it with the held
    // messages if a stream finishes in the middle of a gesture.
    struct Thinking: Equatable {
        let focus: String?
        let startedAt: String?
    }
    let thinking: Thinking?

    init(
        _ messages: [ChatMessage],
        centeredOn id: String?,
        retaining reader: String? = nil,
        thinking: Thinking? = nil,
        capacity: Int = Self.capacity,
        neighborByteBudget: Int = Self.neighborByteBudget
    ) {
        let center = id.flatMap { id in messages.firstIndex { $0.id == id } } ?? max(0, messages.count - 1)
        var range = Self.range(
            in: messages,
            around: center,
            capacity: capacity,
            neighborByteBudget: neighborByteBudget
        )
        // A previously short neighbor can grow past the byte budget after a
        // refresh. Keep the row being read mounted even in the middle of a slice.
        if let reader, reader != id, !messages[range].contains(where: { $0.id == reader }),
           let index = messages.firstIndex(where: { $0.id == reader }) {
            range = Self.range(
                in: messages,
                around: index,
                capacity: capacity,
                neighborByteBudget: neighborByteBudget
            )
        }
        rows = messages[range]
        atStart = range.lowerBound == 0
        atEnd = range.upperBound == messages.count
        self.neighborByteBudget = max(1, neighborByteBudget)
        self.thinking = atEnd ? thinking : nil
    }

    private static func range(
        in messages: [ChatMessage],
        around center: Int,
        capacity: Int,
        neighborByteBudget: Int
    ) -> Range<Int> {
        let effectiveCapacity = max(1, capacity)
        var lower = max(0, min(center - effectiveCapacity / 2, messages.count - effectiveCapacity))
        var upper = min(lower + effectiveCapacity, messages.count)
        // Bound rich-text layout on either side of the focus. Include the row
        // crossing each budget so there is always a neighbor to scroll into.
        var bytes = 0
        for index in (lower..<center).reversed() {
            bytes += messages[index].windowRenderByteWeight
            if bytes >= neighborByteBudget {
                lower = index
                break
            }
        }
        bytes = 0
        for index in min(center + 1, upper)..<upper {
            bytes += messages[index].windowRenderByteWeight
            if bytes >= neighborByteBudget {
                upper = index + 1
                break
            }
        }
        return lower..<upper
    }

    func contains(_ id: String) -> Bool {
        rows.contains { $0.id == id }
    }

    func nextCenter(around id: String, nearEnd: Bool) -> String? {
        guard let index = rows.firstIndex(where: { $0.id == id }) else { return nil }
        if atStart && atEnd { return nil }

        let aboveCount = index - rows.startIndex
        let belowCount = rows.endIndex - 1 - index
        let effectiveMargin = rows.count >= Self.capacity
            ? Self.refillMargin
            : max(1, rows.count / 4)
        let refillByteMargin = max(1, neighborByteBudget / 3)

        if !atStart && Self.needsRefill(
            count: aboveCount,
            slice: rows[rows.startIndex..<index],
            rowMargin: effectiveMargin,
            byteMargin: refillByteMargin
        ) {
            return id
        }
        if !atEnd && Self.needsRefill(
            count: belowCount,
            slice: rows[(index + 1)..<rows.endIndex],
            rowMargin: effectiveMargin,
            byteMargin: refillByteMargin
        ) {
            return id
        }
        if !atEnd && nearEnd && aboveCount >= max(2, rows.count / 2) {
            // Many compact tool rows may fit at once. Shift by at most the number
            // of rows above the anchor, keeping it in the new window.
            return rows[min(rows.endIndex - 1, index + max(1, effectiveMargin / 2))].id
        }
        // A slice pinned against one boundary can be asymmetric. When the reader is
        // still inside the half-window & byte budget of the clamped boundary, locking
        // onto that boundary retains the reader across future appends/prepends without
        // shifting rows; only re-center on the reader once it moves past that safe half.
        if atEnd {
            let bytesBetween = index + 1 < rows.endIndex - 1
                ? Self.totalUTF8Bytes(in: rows[(index + 1)..<(rows.endIndex - 1)])
                : 0
            let safeAtTail = belowCount < Self.capacity / 2 && bytesBetween < neighborByteBudget
            return safeAtTail ? rows.last?.id : id
        }
        if atStart {
            let bytesBetween = rows.startIndex + 1 < index
                ? Self.totalUTF8Bytes(in: rows[(rows.startIndex + 1)..<index])
                : 0
            let safeAtHead = aboveCount < Self.capacity / 2 && bytesBetween < neighborByteBudget
            return safeAtHead ? rows.first?.id : id
        }
        return nil
    }

    private static func needsRefill(
        count: Int,
        slice: ArraySlice<ChatMessage>,
        rowMargin: Int,
        byteMargin: Int
    ) -> Bool {
        if count == 0 { return true }
        guard count < rowMargin else { return false }
        var bytes = 0
        for message in slice {
            bytes += message.windowRenderByteWeight
            if bytes >= byteMargin { return false }
        }
        return true
    }

    private static func totalUTF8Bytes(in slice: ArraySlice<ChatMessage>) -> Int {
        var bytes = 0
        for message in slice {
            bytes += message.windowRenderByteWeight
        }
        return bytes
    }
}
