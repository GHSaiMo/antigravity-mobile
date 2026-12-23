import Foundation
import Observation
import os
import WatchConnectivity

nonisolated public enum WatchCompanionBridgeError: Error, LocalizedError, Sendable {
    case unsupported
    case phoneUnreachable
    case gatewayNotOnPhone
    case phoneUnpaired
    case remoteError(String)
    case invalidReply

    public var errorDescription: String? {
        switch self {
        case .unsupported: return WatchL10n.tr("当前设备不支持 iPhone 伴侣连接")
        case .phoneUnreachable: return WatchL10n.tr("未连接到 iPhone")
        case .gatewayNotOnPhone: return "gateway_not_on_phone"
        case .phoneUnpaired: return WatchL10n.tr("iPhone 尚未配对电脑主机")
        case .remoteError(let msg): return msg
        case .invalidReply: return WatchL10n.tr("无效网络响应")
        }
    }
}

/// watchOS side of `WatchConnectivity`:
/// 1. Receives non-sensitive iPhone companion readiness (`updateApplicationContext`) for zero-pairing default use.
/// 2. Sends compact companion RPCs (`watch_companion_rpc`) and zero-knowledge blind pair proxy requests (`watch_blind_pair_proxy`)
///    to iPhone when reachable (iOS automatically wakes the companion app in the background to reply).
/// 3. Receives iPhone-scanned `mgy pair` QR tickets for independent Watch ECDH P-256 pairing, plus sends `open_cascade` back to iPhone.
@Observable
@MainActor
public final class WatchConnectivityClient: NSObject {
    public static let shared = WatchConnectivityClient()

    public private(set) var isPhoneReachable: Bool = false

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
        isPhoneReachable = session.isReachable
        if let state = WatchCompanionState.from(context: session.receivedApplicationContext) {
            WatchAppModel.shared.applyCompanionState(state, triggerRefresh: false)
        }
    }

    public func requestCompanionSyncFromPhone() {
        guard WCSession.isSupported() else { return }
        let session = WCSession.default
        guard session.activationState == .activated, session.isReachable else { return }
        session.sendMessage(["type": "watch_companion_sync_request"], replyHandler: { reply in
            nonisolated(unsafe) let copy = reply
            Task { @MainActor in
                if let state = WatchCompanionState.from(context: copy) {
                    WatchAppModel.shared.applyCompanionState(state, triggerRefresh: true)
                }
            }
        }, errorHandler: nil)
    }

    public func notifyStandaloneUnpaired() {
        guard WCSession.isSupported() else { return }
        activate()
        let payload: [String: Any] = ["type": "watch_standalone_unpaired"]
        let session = WCSession.default
        if session.isReachable {
            session.sendMessage(payload, replyHandler: nil, errorHandler: { _ in
                session.transferUserInfo(payload)
            })
        } else {
            session.transferUserInfo(payload)
        }
    }

    public func notifyLanguageChanged(preference: String, updatedAtMs: Int64) {
        guard WCSession.isSupported() else { return }
        activate()
        let payload: [String: Any] = [
            "type": "watch_language_changed",
            "preference": preference,
            "updatedAtMs": updatedAtMs
        ]
        let session = WCSession.default
        if session.isReachable {
            session.sendMessage(payload, replyHandler: nil, errorHandler: { _ in
                session.transferUserInfo(payload)
            })
        } else {
            session.transferUserInfo(payload)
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

    // MARK: - Watch -> iPhone Companion RPC & Blind Ciphertext Pair Proxy

    private final class PendingMessageBox: @unchecked Sendable {
        private struct State {
            var continuation: CheckedContinuation<[String: Any], Error>?
            var earlyResult: Result<[String: Any], Error>?
            var timeoutItem: DispatchWorkItem?
            var finished = false
        }

        private let lock = OSAllocatedUnfairLock(initialState: State())

        func attach(_ continuation: CheckedContinuation<[String: Any], Error>) -> Bool {
            let immediate: Result<[String: Any], Error>? = lock.withLock { st in
                if st.finished {
                    return st.earlyResult ?? .failure(CancellationError())
                }
                st.continuation = continuation
                return nil
            }
            if let immediate {
                continuation.resume(with: immediate)
                return false
            }
            return true
        }

        func setTimeoutItem(_ item: DispatchWorkItem) -> Bool {
            let shouldSchedule = lock.withLock { st -> Bool in
                if st.finished { return false }
                st.timeoutItem = item
                return true
            }
            if !shouldSchedule {
                item.cancel()
            }
            return shouldSchedule
        }

        func finish(_ result: Result<[String: Any], Error>) {
            let (cont, timer): (CheckedContinuation<[String: Any], Error>?, DispatchWorkItem?) = lock.withLock { st in
                if st.finished { return (nil, nil) }
                st.finished = true
                let c = st.continuation
                let t = st.timeoutItem
                st.continuation = nil
                st.timeoutItem = nil
                if c == nil {
                    st.earlyResult = result
                }
                return (c, t)
            }
            timer?.cancel()
            cont?.resume(with: result)
        }
    }

    private nonisolated static func sendRawMessage(
        _ payload: [String: Any],
        timeoutSeconds: TimeInterval = 20.0
    ) async throws -> [String: Any] {
        guard WCSession.isSupported() else {
            throw WatchCompanionBridgeError.unsupported
        }
        let session = WCSession.default
        guard session.activationState == .activated, session.isReachable else {
            throw WatchCompanionBridgeError.phoneUnreachable
        }
        nonisolated(unsafe) let sendPayload = payload
        let box = PendingMessageBox()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                guard box.attach(continuation) else { return }
                let timeoutWork = DispatchWorkItem {
                    box.finish(.failure(URLError(.timedOut)))
                }
                guard box.setTimeoutItem(timeoutWork) else { return }
                DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + timeoutSeconds, execute: timeoutWork)
                session.sendMessage(sendPayload, replyHandler: { reply in
                    nonisolated(unsafe) let copy = reply
                    box.finish(.success(copy))
                }, errorHandler: { error in
                    box.finish(.failure(error))
                })
            }
        } onCancel: {
            box.finish(.failure(CancellationError()))
        }
    }

    public nonisolated func sendCompanionRPC(
        action: String,
        params: [String: Any] = [:]
    ) async throws -> [String: Any] {
        var payload = params
        payload["type"] = "watch_companion_rpc"
        payload["action"] = action
        let reply = try await Self.sendRawMessage(payload)
        let status = (reply["status"] as? String) ?? ""
        guard status == "ok" else {
            let code = (reply["code"] as? String) ?? ""
            if code == "gateway_not_on_phone" {
                throw WatchCompanionBridgeError.gatewayNotOnPhone
            }
            if code == "phone_unpaired" {
                Task { @MainActor in
                    WatchAppModel.shared.applyCompanionState(.unavailable, triggerRefresh: false)
                }
                throw WatchCompanionBridgeError.phoneUnpaired
            }
            let errMsg = (reply["error"] as? String) ?? WatchL10n.tr("iPhone 请求失败")
            throw WatchCompanionBridgeError.remoteError(errMsg)
        }
        return reply
    }

    public nonisolated func sendBlindPairProxy(
        candidateURLs: [String],
        e2eePubKey: String,
        envelopeData: Data,
        cfAccessOrigin: String? = nil,
        cfAccessClientId: String?,
        cfAccessClientSecret: String?
    ) async throws -> (httpStatus: Int, usedURL: String, responseData: Data) {
        var payload: [String: Any] = [
            "type": "watch_blind_pair_proxy",
            "candidateURLs": candidateURLs,
            "e2eePubKey": e2eePubKey,
            "envelopeData": envelopeData
        ]
        if let cfOrigin = cfAccessOrigin, !cfOrigin.isEmpty,
           let cfId = cfAccessClientId, !cfId.isEmpty,
           let cfSec = cfAccessClientSecret, !cfSec.isEmpty {
            payload["cfAccessOrigin"] = cfOrigin
            payload["cfAccessClientId"] = cfId
            payload["cfAccessClientSecret"] = cfSec
        }

        let reply = try await Self.sendRawMessage(payload, timeoutSeconds: 25.0)
        let status = (reply["status"] as? String) ?? ""
        guard status == "ok",
              let httpStatus = (reply["httpStatus"] as? Int) ?? (reply["httpStatus"] as? NSNumber)?.intValue,
              let usedURL = reply["usedURL"] as? String,
              let responseData = reply["responseData"] as? Data else {
            if (reply["isGatewayOffline"] as? Bool) == true {
                throw WatchGatewayError.gatewayOffline
            }
            let msg = (reply["error"] as? String) ?? WatchL10n.tr("无法连接主机完成握手")
            throw WatchGatewayError.pairingFailed(msg)
        }
        return (httpStatus, usedURL, responseData)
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
    ) {
        let reachable = session.isReachable
        nonisolated(unsafe) let receivedCtx = session.receivedApplicationContext
        Task { @MainActor in
            self.isPhoneReachable = reachable
            if let state = WatchCompanionState.from(context: receivedCtx) {
                WatchAppModel.shared.applyCompanionState(state, triggerRefresh: true)
            } else if reachable {
                self.requestCompanionSyncFromPhone()
            }
        }
    }

    nonisolated public func sessionReachabilityDidChange(_ session: WCSession) {
        let reachable = session.isReachable
        Task { @MainActor in
            self.isPhoneReachable = reachable
            WatchAppModel.shared.onPhoneReachabilityChanged(reachable)
        }
    }

    nonisolated public func session(_ session: WCSession, didReceiveApplicationContext applicationContext: [String: Any]) {
        nonisolated(unsafe) let copy = applicationContext
        Task { @MainActor in
            if let state = WatchCompanionState.from(context: copy) {
                WatchAppModel.shared.applyCompanionState(state, triggerRefresh: true)
            }
        }
    }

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
