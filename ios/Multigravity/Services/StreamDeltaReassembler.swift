import Foundation

/// Rebuilds complete message windows from the gateway's `delta=1` and `delta=2` stream frames.
///
/// A delta frame carries only new/changed messages plus `messageIds`, the full ordered ID list of
/// the current window. Under `delta=2`, changed items may carry append-only suffixes (`textAppend` +
/// `textBaseLen` / `thinkingAppend` + `thinkingBaseLen`) resolved via `merge`; any UTF-16 base length
/// mismatch returns `.resync` so the client drops and reconnects cleanly.
nonisolated struct StreamDeltaReassembler<Item: Sendable>: Sendable {
    enum Outcome: Sendable {
        /// Use these messages for the payload (nil leaves the payload's messages untouched).
        case messages([Item]?)
        /// The delta does not line up with the baseline; drop the connection and reconnect.
        case resync
    }

    private let idOf: @Sendable (Item) -> String
    private let merge: (@Sendable (Item?, Item) -> Item?)?
    private var baseline: [Item] = []

    init(
        idOf: @escaping @Sendable (Item) -> String,
        merge: (@Sendable (Item?, Item) -> Item?)? = nil
    ) {
        self.idOf = idOf
        self.merge = merge
    }

    mutating func reset() {
        baseline = []
    }

    mutating func apply(
        frameType: String = "",
        isDelta: Bool,
        messageIds: [String]?,
        messages: [Item]?
    ) -> Outcome {
        if frameType == "retry" {
            // Non-destructive transient retry frame: preserve existing baseline untouched.
            return .messages(nil)
        }
        guard isDelta, let ids = messageIds else {
            baseline = messages ?? []
            return .messages(messages)
        }

        var byId: [String: Item] = [:]
        byId.reserveCapacity(baseline.count + (messages?.count ?? 0))
        for item in baseline { byId[idOf(item)] = item }
        for incoming in messages ?? [] {
            let itemId = idOf(incoming)
            if let merge {
                guard let resolved = merge(byId[itemId], incoming) else {
                    return .resync
                }
                byId[itemId] = resolved
            } else {
                byId[itemId] = incoming
            }
        }

        var rebuilt: [Item] = []
        rebuilt.reserveCapacity(ids.count)
        for id in ids {
            guard let item = byId[id] else { return .resync }
            rebuilt.append(item)
        }
        baseline = rebuilt
        return .messages(rebuilt)
    }
}
