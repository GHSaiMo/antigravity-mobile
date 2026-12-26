import Foundation
import Observation
#if canImport(WatchConnectivity)
import WatchConnectivity
#endif

/// Bridges Apple Watch independent pairing handoff and Watch -> iPhone review deep links
/// via WatchConnectivity without ever consuming the desktop pairing code on the iPhone.
@Observable
@MainActor
public final class WatchPairingBridge: NSObject {
    public static let shared = WatchPairingBridge()

    public enum TransferState: Equatable, Sendable {
        case idle
        case sending
        case queuedForWatch(hostLabel: String)
        case pairedOnWatch(hostLabel: String, deviceId: String)
        case failed(String)
    }

    public private(set) var isSupported: Bool = false
    public private(set) var isWatchPaired: Bool = false
    public private(set) var isWatchAppInstalled: Bool = false
    public private(set) var isReachable: Bool = false
    public private(set) var transferState: TransferState = .idle
    public private(set) var lastWatchDeviceId: String? = nil
    public private(set) var lastWatchHostName: String? = nil
    public var watchLanguagePreference: String = "follow_iphone"

    private static let lastWatchDeviceIdKey = "mgy.watch.last_standalone_device_id"
    private static let lastWatchHostNameKey = "mgy.watch.last_standalone_host_name"

    private var didActivate = false
    private var activePairingCode: String? = nil
    private var lastPairedCode: String? = nil

    public var isCompanionModeAvailable: Bool {
        isWatchPaired && isWatchAppInstalled && AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode
    }

    private override init() {
        super.init()
        let savedDevId = UserDefaults.standard.string(forKey: Self.lastWatchDeviceIdKey)?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if let savedDevId, !savedDevId.isEmpty {
            self.lastWatchDeviceId = savedDevId
        }
        let savedHost = UserDefaults.standard.string(forKey: Self.lastWatchHostNameKey)?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if let savedHost, !savedHost.isEmpty {
            self.lastWatchHostName = savedHost
        }
        self.watchLanguagePreference = WatchCompanionProxy.loadWatchLanguagePreference().preference
        #if canImport(WatchConnectivity) && os(iOS)
        self.isSupported = WCSession.isSupported()
        #endif
    }

    public func setWatchLanguagePreference(_ preference: String) {
        let clean = preference.trimmingCharacters(in: .whitespacesAndNewlines)
        let effective = clean.isEmpty ? "follow_iphone" : clean
        self.watchLanguagePreference = effective
        WatchCompanionProxy.saveWatchLanguagePreference(effective)
        syncCompanionContext()
    }

    public func activate() {
        #if canImport(WatchConnectivity) && os(iOS)
        guard WCSession.isSupported() else { return }
        self.isSupported = true
        let session = WCSession.default
        session.delegate = self
        if !didActivate || session.activationState == .notActivated {
            didActivate = true
            session.activate()
        }
        refreshSessionState(session)
        syncCompanionContext()
        #endif
    }

    /// Pushes non-sensitive companion readiness & host names to Apple Watch via `updateApplicationContext`
    /// so Watch works out-of-the-box whenever iPhone is paired (zero credentials or keys transferred).
    public func syncCompanionContext() {
        #if canImport(WatchConnectivity) && os(iOS)
        guard WCSession.isSupported() else { return }
        let session = WCSession.default
        guard session.activationState == .activated,
              session.isPaired,
              session.isWatchAppInstalled else {
            return
        }
        let ctx = WatchCompanionProxy.shared.buildCompanionContextPayload()
        try? session.updateApplicationContext(ctx)
        #endif
    }

    /// Hands off a desktop `mgy pair` QR payload to the paired Apple Watch WITHOUT consuming
    /// the one-time code on iPhone. The Watch independently generates its own ECDH P-256 keypair
    /// and completes `POST /api/v1/e2ee/pair` (`platform="watchos"`).
    public func handoffPairingToWatch(_ info: PairingInfo) {
        #if canImport(WatchConnectivity) && os(iOS)
        guard WCSession.isSupported() else {
            transferState = .failed(String(localized: "当前设备不支持 Apple Watch 连接"))
            return
        }
        activate()
        let session = WCSession.default
        refreshSessionState(session)

        guard session.isPaired else {
            transferState = .failed(String(localized: "未检测到已配对的 Apple Watch"))
            return
        }

        var payload: [String: Any] = [
            "type": "watch_pair_handoff",
            "host": info.host,
            "port": info.port,
            "code": info.code,
            "ssl": info.ssl,
            "sentAtMs": Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        ]
        if let lanHost = info.lanHost, !lanHost.isEmpty { payload["lanHost"] = lanHost }
        if let lanPort = info.lanPort { payload["lanPort"] = lanPort }
        if let ddnsHost = info.ddnsHost, !ddnsHost.isEmpty { payload["ddnsHost"] = ddnsHost }
        if let relayHost = info.relayHost, !relayHost.isEmpty { payload["relayHost"] = relayHost }
        if let os = info.os, !os.isEmpty { payload["os"] = os }
        if let platform = info.platform, !platform.isEmpty { payload["platform"] = platform }
        if let pk = info.e2eePubKey, !pk.isEmpty { payload["e2eePubKey"] = pk }
        if let cfId = info.cfAccessClientId, !cfId.isEmpty { payload["cfAccessClientId"] = cfId }
        if let cfSecret = info.cfAccessClientSecret, !cfSecret.isEmpty { payload["cfAccessClientSecret"] = cfSecret }

        let normalizedCode = info.code.trimmingCharacters(in: .whitespacesAndNewlines)
        let hostLabel = info.gatewayDisplayName
        activePairingCode = normalizedCode
        transferState = .sending

        if session.isReachable {
            // Send exclusively via live `sendMessage` when reachable to avoid dual-delivering
            // the same one-time pairing code with `transferUserInfo` (which races and triggers 401).
            session.sendMessage(payload, replyHandler: { reply in
                let status = (reply["status"] as? String) ?? ""
                let devId = (reply["deviceId"] as? String) ?? ""
                let gwName = (reply["gatewayName"] as? String) ?? hostLabel
                let errMsg = (reply["error"] as? String) ?? ""
                Task { @MainActor in
                    if status == "ok" && !devId.isEmpty {
                        self.lastPairedCode = normalizedCode
                        self.recordStandalonePaired(deviceId: devId, hostName: gwName)
                        self.transferState = .pairedOnWatch(hostLabel: gwName, deviceId: devId)
                    } else if status == "error" && !errMsg.isEmpty {
                        if self.lastPairedCode != normalizedCode {
                            self.transferState = .failed(errMsg)
                        }
                    } else if self.lastPairedCode != normalizedCode {
                        self.transferState = .queuedForWatch(hostLabel: hostLabel)
                    }
                }
            }, errorHandler: { _ in
                // Fall back to reliable background delivery ONLY if live `sendMessage` failed.
                session.transferUserInfo(payload)
                Task { @MainActor in
                    if self.lastPairedCode != normalizedCode {
                        self.transferState = .queuedForWatch(hostLabel: hostLabel)
                    }
                }
            })
        } else {
            session.transferUserInfo(payload)
            transferState = .queuedForWatch(hostLabel: hostLabel)
        }
        #else
        transferState = .failed(String(localized: "当前设备不支持 Apple Watch 连接"))
        #endif
    }

    public func resetTransferState() {
        transferState = .idle
    }

    private func recordStandalonePaired(deviceId: String, hostName: String) {
        self.lastWatchDeviceId = deviceId
        self.lastWatchHostName = hostName
        UserDefaults.standard.set(deviceId, forKey: Self.lastWatchDeviceIdKey)
        UserDefaults.standard.set(hostName, forKey: Self.lastWatchHostNameKey)
    }

    private func clearStandalonePairedRecord() {
        self.lastWatchDeviceId = nil
        self.lastWatchHostName = nil
        UserDefaults.standard.removeObject(forKey: Self.lastWatchDeviceIdKey)
        UserDefaults.standard.removeObject(forKey: Self.lastWatchHostNameKey)
    }

    #if canImport(WatchConnectivity) && os(iOS)
    private func refreshSessionState(_ session: WCSession) {
        self.isWatchPaired = session.isPaired
        self.isWatchAppInstalled = session.isWatchAppInstalled
        self.isReachable = session.isReachable
    }

    private func handleIncomingWatchPayload(_ payload: [String: Any]) {
        guard let type = payload["type"] as? String else { return }
        switch type {
        case "watch_pair_ack":
            let status = (payload["status"] as? String) ?? ""
            let devId = (payload["deviceId"] as? String) ?? ""
            let hostName = (payload["gatewayName"] as? String) ?? String(localized: "开发主机")
            let errMsg = (payload["error"] as? String) ?? ""
            let ackCode = (payload["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            if status == "ok" && !devId.isEmpty {
                if let ackCode, !ackCode.isEmpty {
                    self.lastPairedCode = ackCode
                } else if let active = self.activePairingCode, !active.isEmpty {
                    self.lastPairedCode = active
                }
                self.recordStandalonePaired(deviceId: devId, hostName: hostName)
                self.transferState = .pairedOnWatch(hostLabel: hostName, deviceId: devId)
            } else if !errMsg.isEmpty {
                // Never let a stale or duplicate failure ack overwrite an already-succeeded pairing.
                if let ackCode, !ackCode.isEmpty {
                    if ackCode == self.lastPairedCode { return }
                    if let active = self.activePairingCode, !active.isEmpty, ackCode != active { return }
                } else if case .pairedOnWatch = self.transferState {
                    return
                }
                self.transferState = .failed(errMsg)
            }
        case "watch_standalone_unpaired":
            self.clearStandalonePairedRecord()
            if case .pairedOnWatch = self.transferState {
                self.transferState = .idle
            }
        case "watch_language_changed":
            if let pref = (payload["preference"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
               !pref.isEmpty {
                let remoteTs = (payload["updatedAtMs"] as? Int64)
                    ?? (payload["updatedAtMs"] as? NSNumber)?.int64Value
                    ?? Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
                let local = WatchCompanionProxy.loadWatchLanguagePreference()
                if remoteTs >= local.updatedAtMs {
                    self.watchLanguagePreference = pref
                    WatchCompanionProxy.saveWatchLanguagePreference(pref, updatedAtMs: remoteTs)
                }
            }
        case "open_cascade":
            if let cid = (payload["cascadeId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
               CacheManager.isValidCascadeId(cid) {
                let gwId = (payload["gatewayId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
                PushNotificationManager.shared.route(.cascade(cascadeId: cid, gatewayId: gwId?.isEmpty == true ? nil : gwId))
            }
        default:
            break
        }
    }
    #endif
}

#if canImport(WatchConnectivity) && os(iOS)
extension WatchPairingBridge: WCSessionDelegate {
    nonisolated public func session(
        _ session: WCSession,
        activationDidCompleteWith activationState: WCSessionActivationState,
        error: Error?
    ) {
        let paired = session.isPaired
        let installed = session.isWatchAppInstalled
        let reachable = session.isReachable
        Task { @MainActor in
            self.isWatchPaired = paired
            self.isWatchAppInstalled = installed
            self.isReachable = reachable
            self.syncCompanionContext()
        }
    }

    nonisolated public func sessionDidBecomeInactive(_ session: WCSession) {}

    nonisolated public func sessionDidDeactivate(_ session: WCSession) {
        session.activate()
    }

    nonisolated public func sessionWatchStateDidChange(_ session: WCSession) {
        let paired = session.isPaired
        let installed = session.isWatchAppInstalled
        let reachable = session.isReachable
        Task { @MainActor in
            self.isWatchPaired = paired
            self.isWatchAppInstalled = installed
            self.isReachable = reachable
            self.syncCompanionContext()
        }
    }

    nonisolated public func sessionReachabilityDidChange(_ session: WCSession) {
        let reachable = session.isReachable
        Task { @MainActor in
            self.isReachable = reachable
        }
    }

    nonisolated public func session(_ session: WCSession, didReceiveMessage message: [String: Any]) {
        nonisolated(unsafe) let copy = message
        Task { @MainActor in
            self.handleIncomingWatchPayload(copy)
        }
    }

    nonisolated public func session(
        _ session: WCSession,
        didReceiveMessage message: [String: Any],
        replyHandler: @escaping ([String: Any]) -> Void
    ) {
        nonisolated(unsafe) let copy = message
        nonisolated(unsafe) let reply = replyHandler
        let msgType = (copy["type"] as? String) ?? ""
        if msgType == "watch_companion_rpc" {
            Task {
                let res = await WatchCompanionProxy.shared.handleCompanionRPC(copy)
                reply(res)
            }
            return
        }
        if msgType == "watch_blind_pair_proxy" {
            Task {
                let res = await WatchCompanionProxy.shared.handleBlindPairProxy(copy)
                reply(res)
            }
            return
        }
        if msgType == "watch_companion_sync_request" {
            Task { @MainActor in
                let ctx = WatchCompanionProxy.shared.buildCompanionContextPayload()
                try? session.updateApplicationContext(ctx)
                reply(ctx)
            }
            return
        }
        Task { @MainActor in
            self.handleIncomingWatchPayload(copy)
        }
        reply(["status": "ok"])
    }

    nonisolated public func session(_ session: WCSession, didReceiveUserInfo userInfo: [String: Any] = [:]) {
        nonisolated(unsafe) let copy = userInfo
        Task { @MainActor in
            self.handleIncomingWatchPayload(copy)
        }
    }
}
#endif
