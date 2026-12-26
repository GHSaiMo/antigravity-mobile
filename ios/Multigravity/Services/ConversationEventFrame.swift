import Foundation

public struct SummariesDeltaEvent: Equatable, Sendable {
    public let baseRev: Int64
    public let upsertedRaw: [String: Data]
    public let removed: [String]
    public let archivedCount: Int?
}

public struct AccountSwitchEvent: Equatable, Sendable {
    public let email: String?
    public let epoch: Int64
    public let reason: String?
}

/// Real-time task alert pushed by `/gateway/events` (`type == "alert"`).
public struct GatewayAlertEvent: Equatable, Sendable {
    public let kind: String
    public let cascadeId: String?
    public let title: String
    public let body: String
    public let conversationTitle: String
    public let workspaceName: String
    public let summary: String
    public let stepCount: Int
    public let ts: Int64?
}

/// One frame of the gateway's `/gateway/events` channel.
struct ConversationEventFrame: Equatable {
    let type: String
    let rev: Int64
    /// Server unix milliseconds (`hello` / `beat` on gateways that support heartbeats).
    var ts: Int64? = nil
    /// Desktop language_server state reported by the gateway: `ok`, `down` or `unknown`.
    var desktop: String? = nil
    /// Set on `hello` when `?sinceRev=` matches the gateway's current revision (skip full list refetch).
    var unchanged: Bool = false
    /// Present when `type == "drafts_changed"`.
    var draft: DraftChangeEvent? = nil
    /// Present when `type == "summaries_delta"`.
    var summariesDelta: SummariesDeltaEvent? = nil
    /// Present when `type == "account_switched"` or `type == "quota_changed"`.
    var account: AccountSwitchEvent? = nil
    /// Present when `type == "alert"`.
    var alert: GatewayAlertEvent? = nil
    /// Optional roaming state watermarks emitted on `hello` frames.
    var orderRev: Int64? = nil
    var uiPrefsRev: Int64? = nil
    var draftsRev: Int64? = nil
    var accountEpoch: Int64? = nil

    /// True for frames that prove the gateway is alive (every frame type does).
    var isHeartbeat: Bool {
        type == "hello" || type == "beat" || type == "changed" || type == "summaries_delta"
            || type == "drafts_changed" || type == "ui_preferences_changed"
            || type == "conversation_order_changed" || type == "account_switched"
            || type == "quota_changed" || type == "alert"
    }

    /// `changed` and `hello` (when not `unchanged`) mean "refetch the conversation list".
    var requestsRefresh: Bool { type == "changed" || (type == "hello" && !unchanged) }

    /// Returns nil for malformed JSON or frames without a `type`; unknown extra fields are ignored.
    static func parse(_ data: Data) -> ConversationEventFrame? {
        guard let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
              let type = obj["type"] as? String else { return nil }
        let rev = (obj["rev"] as? NSNumber)?.int64Value ?? 0
        let ts = (obj["ts"] as? NSNumber)?.int64Value
        let desktop = obj["desktop"] as? String
        let unchanged = (obj["unchanged"] as? Bool) ?? false
        var draftEvent: DraftChangeEvent? = nil
        if let draftDict = obj["draft"] as? [String: Any],
           let draftData = try? JSONSerialization.data(withJSONObject: draftDict) {
            draftEvent = try? JSONDecoder().decode(DraftChangeEvent.self, from: draftData)
        }
        var deltaEvent: SummariesDeltaEvent? = nil
        if let deltaDict = obj["summariesDelta"] as? [String: Any] {
            let baseRev = (deltaDict["baseRev"] as? NSNumber)?.int64Value ?? 0
            let removed = (deltaDict["removed"] as? [String]) ?? []
            var upsertedRaw: [String: Data] = [:]
            if let upDict = deltaDict["upserted"] as? [String: Any] {
                for (cid, rawVal) in upDict {
                    guard JSONSerialization.isValidJSONObject(rawVal) else { continue }
                    if let rawItemData = try? JSONSerialization.data(withJSONObject: rawVal) {
                        upsertedRaw[cid] = rawItemData
                    }
                }
            }
            let archivedCount = (deltaDict["archivedCount"] as? NSNumber)?.intValue
            deltaEvent = SummariesDeltaEvent(baseRev: baseRev, upsertedRaw: upsertedRaw, removed: removed, archivedCount: archivedCount)
        }
        var accountEvent: AccountSwitchEvent? = nil
        if let accDict = obj["account"] as? [String: Any] {
            let email = accDict["email"] as? String
            let epoch = (accDict["epoch"] as? NSNumber)?.int64Value ?? 0
            let reason = accDict["reason"] as? String
            accountEvent = AccountSwitchEvent(email: email, epoch: epoch, reason: reason)
        }
        var alertEvent: GatewayAlertEvent? = nil
        if let alertDict = obj["alert"] as? [String: Any],
           let kind = alertDict["kind"] as? String, !kind.isEmpty {
            let cid = (alertDict["cascadeId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            alertEvent = GatewayAlertEvent(
                kind: kind,
                cascadeId: (cid?.isEmpty == false) ? cid : nil,
                title: (alertDict["title"] as? String) ?? "",
                body: (alertDict["body"] as? String) ?? "",
                conversationTitle: (alertDict["conversationTitle"] as? String) ?? "",
                workspaceName: (alertDict["workspaceName"] as? String) ?? "",
                summary: (alertDict["summary"] as? String) ?? "",
                stepCount: (alertDict["stepCount"] as? NSNumber)?.intValue ?? 0,
                ts: ts
            )
        }
        let orderRev = (obj["orderRev"] as? NSNumber)?.int64Value
        let uiPrefsRev = (obj["uiPrefsRev"] as? NSNumber)?.int64Value
        let draftsRev = (obj["draftsRev"] as? NSNumber)?.int64Value
        let accountEpoch = (obj["accountEpoch"] as? NSNumber)?.int64Value
        return ConversationEventFrame(
            type: type,
            rev: rev,
            ts: ts,
            desktop: desktop,
            unchanged: unchanged,
            draft: draftEvent,
            summariesDelta: deltaEvent,
            account: accountEvent,
            alert: alertEvent,
            orderRev: orderRev,
            uiPrefsRev: uiPrefsRev,
            draftsRev: draftsRev,
            accountEpoch: accountEpoch
        )
    }
}
