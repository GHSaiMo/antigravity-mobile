import Foundation

enum ConversationManualOrder {
    private struct Bucket: Hashable {
        let folderID: String
        let isPinned: Bool
        let isArchived: Bool
        let isDraft: Bool
    }

    static func applying(_ ranks: [String: [String]], to creationOrder: [ConversationItem]) -> [ConversationItem] {
        guard !ranks.isEmpty else { return creationOrder }
        let slotsByBucket = Dictionary(grouping: creationOrder.indices) { index in
            let item = creationOrder[index]
            return Bucket(
                folderID: item.manualFolderID,
                isPinned: item.isPinned,
                isArchived: item.isArchived,
                isDraft: item.isDraft
            )
        }
        var result = creationOrder
        for (bucket, slots) in slotsByBucket where !bucket.isDraft && !bucket.isPinned && slots.count > 1 {
            let savedOrder = savedOrder(for: creationOrder[slots[0]], in: ranks)
            guard !savedOrder.isEmpty else { continue }
            let byID = Dictionary(savedOrder.enumerated().map { ($0.element, $0.offset) },
                                  uniquingKeysWith: { first, _ in first })
            let order = slots.sorted { lhs, rhs in
                let leftRank = byID[creationOrder[lhs].id] ?? -1
                let rightRank = byID[creationOrder[rhs].id] ?? -1
                return leftRank == rightRank ? lhs < rhs : leftRank < rightRank
            }
            // Keep other folders in their own slots, and leave new rows ahead of saved ranks.
            for (destination, source) in zip(slots, order) {
                result[destination] = creationOrder[source]
            }
        }
        return result
    }

    static func savedOrder(for item: ConversationItem, in ranks: [String: [String]]) -> [String] {
        ranks[item.manualFolderID]
            ?? item.workspaceURI.flatMap { ranks["folder:\($0)"] }
            ?? ranks["name:\(item.workspaceName)"]
            ?? ranks["__flat__"]
            ?? []
    }

    static func hasSavedOrder(for folderID: String, sample: ConversationItem?, in ranks: [String: [String]]) -> Bool {
        if let direct = ranks[folderID], !direct.isEmpty {
            return true
        }
        guard let sample else { return false }
        let directSample = ranks[sample.manualFolderID]
            ?? sample.workspaceURI.flatMap { ranks["folder:\($0)"] }
            ?? ranks["name:\(sample.workspaceName)"]
        return !(directSample ?? []).isEmpty
    }

    static func removingOrder(for folderID: String, items: [ConversationItem], from ranks: inout [String: [String]]) {
        ranks.removeValue(forKey: folderID)
        for item in items where item.manualFolderID == folderID {
            if let uri = item.workspaceURI, !uri.isEmpty {
                ranks.removeValue(forKey: "folder:\(uri)")
            }
            if !item.isPureChat && !item.workspaceName.isEmpty {
                ranks.removeValue(forKey: "name:\(item.workspaceName)")
            }
        }
    }

    static func merging(_ visibleOrder: [String], into savedOrder: [String]) -> [String] {
        let visible = Set(visibleOrder)
        var pending = visibleOrder.makeIterator()
        let preserved = savedOrder.compactMap { id in
            visible.contains(id) ? pending.next() : id
        }
        // Keep positions for archived or temporarily unavailable conversations.
        return preserved + Array(IteratorSequence(pending))
    }

    /// Applies saved custom ID ordering while keeping newly added (unranked) elements at the front
    /// in their incoming order, matching Desktop & Mobile Web folder/conversation ordering semantics.
    static func applyingOrderedIDs<Element>(
        _ savedIDs: [String],
        to elements: [Element],
        id: KeyPath<Element, String>
    ) -> [Element] {
        guard !savedIDs.isEmpty, elements.count > 1 else { return elements }
        let rankByID = Dictionary(
            savedIDs.enumerated().map { ($0.element, $0.offset) },
            uniquingKeysWith: { first, _ in first }
        )
        return elements.enumerated().sorted { lhs, rhs in
            let leftRank = rankByID[lhs.element[keyPath: id]] ?? -1
            let rightRank = rankByID[rhs.element[keyPath: id]] ?? -1
            if leftRank != rightRank {
                return leftRank < rightRank
            }
            return lhs.offset < rhs.offset
        }.map(\.element)
    }
}
