import Foundation
import WatchConnectivity

/// watchOS side of `WatchConnectivity`: receives iPhone-scanned `mgy pair` QR tickets
/// and triggers independent Watch ECDH P-256 pairing, plus sends `open_cascade` back to iPhone.
@MainActor
public final class WatchConnectivityClient: NSObject {
    public static let shared = WatchConnectivityClient()

    private var didActivate = false

    private override init() {
        super.init()
    }

    public func activate() {
        guard WCSession.isSupported() else { return }
        let session = WCSession.default
        session.delegate = self
        if !didActivate || session.activationState == .notActivated {
            didActivate = true
            session.activate()
        }
    }

    public func requestOpenOnPhone(cascadeId: String, gatewayId: String?) {
        guard WCSession.isSupported() else { return }
        activate()
        var payload: [String: Any] = [
            "type": "open_cascade",
            "cascadeId": cascadeId
        ]
        if let gatewayId, !gatewayId.isEmpty {
            payload["gatewayId"] = gatewayId
        }
        let session = WCSession.default
        if session.isReachable {
            session.sendMessage(payload, replyHandler: nil, errorHandler: { _ in
                session.transferUserInfo(payload)
            })
        } else {
            session.transferUserInfo(payload)
        }
    }

    private func sendPairAck(ok: Bool, deviceId: String?, hostName: String?, error: String?, code: String?) {
        guard WCSession.isSupported() else { return }
        var ack: [String: Any] = [
            "type": "watch_pair_ack",
            "status": ok ? "ok" : "error"
        ]
        if let deviceId { ack["deviceId"] = deviceId }
        if let hostName { ack["gatewayName"] = hostName }
        if let error { ack["error"] = error }
        if let code, !code.isEmpty { ack["code"] = code }
        let session = WCSession.default
        if session.isReachable {
            session.sendMessage(ack, replyHandler: nil, errorHandler: { _ in
                session.transferUserInfo(ack)
            })
        } else {
            session.transferUserInfo(ack)
        }
    }

    private func handleIncomingPayload(_ payload: [String: Any], replyHandler: (([String: Any]) -> Void)? = nil) {
        guard (payload["type"] as? String) == "watch_pair_handoff",
              let ticket = WatchPairingTicket.from(dictionary: payload) else {
            replyHandler?(["status": "ignored"])
            return
        }
        Task { @MainActor in
            let res = await WatchAppModel.shared.handleIncomingPairingTicket(ticket)
            var reply: [String: Any] = [
                "status": res.ok ? "ok" : "error",
                "code": ticket.code
            ]
            if let devId = res.deviceId { reply["deviceId"] = devId }
            if let host = res.hostName { reply["gatewayName"] = host }
            if let err = res.error { reply["error"] = err }
            if let replyHandler {
                replyHandler(reply)
            } else {
                self.sendPairAck(
                    ok: res.ok,
                    deviceId: res.deviceId,
                    hostName: res.hostName,
                    error: res.error,
                    code: ticket.code
                )
            }
        }
    }
}

extension WatchConnectivityClient: WCSessionDelegate {
    nonisolated public func session(
        _ session: WCSession,
        activationDidCompleteWith activationState: WCSessionActivationState,
        error: Error?
    ) {}

    nonisolated public func session(_ session: WCSession, didReceiveMessage message: [String: Any]) {
        nonisolated(unsafe) let copy = message
        Task { @MainActor in
            self.handleIncomingPayload(copy)
        }
    }

    nonisolated public func session(
        _ session: WCSession,
        didReceiveMessage message: [String: Any],
        replyHandler: @escaping ([String: Any]) -> Void
    ) {
        nonisolated(unsafe) let copy = message
        nonisolated(unsafe) let reply = replyHandler
        Task { @MainActor in
            self.handleIncomingPayload(copy, replyHandler: reply)
        }
    }

    nonisolated public func session(_ session: WCSession, didReceiveUserInfo userInfo: [String: Any] = [:]) {
        nonisolated(unsafe) let copy = userInfo
        Task { @MainActor in
            self.handleIncomingPayload(copy)
        }
    }
}
