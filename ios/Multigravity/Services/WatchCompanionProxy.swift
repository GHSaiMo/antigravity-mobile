import Foundation

// MARK: - Compact Wire DTOs (Shared JSON contract with watchOS WatchSharedModels; strictly < 65 KB WCSession budget)

nonisolated public struct WatchCompanionHostInfoDTO: Codable, Equatable, Sendable {
    public let id: String
    public let gatewayId: String?
    public let name: String

    public init(id: String, gatewayId: String?, name: String) {
        self.id = id
        self.gatewayId = gatewayId
        self.name = name
    }
}

nonisolated struct WatchCompanionQuotaBucketDTO: Codable, Sendable {
    let remainingPercent: Double
    let resetText: String
    let pacePosition: Double
}

nonisolated struct WatchCompanionConversationSummaryDTO: Codable, Sendable {
    let id: String
    let title: String
    let status: String
    let stepCount: Int
    let hasPendingAction: Bool
    let isHighRisk: Bool
    let pendingSummary: String?
    let pendingCommand: String?
    let pendingStepIndex: Int?
    let pendingActionKind: String?
    let runningTaskCount: Int
    let activeTaskCommand: String?
    let lastUpdated: Date
}

nonisolated struct WatchCompanionDashboardSnapshotDTO: Codable, Sendable {
    let hostName: String
    let connectionLabel: String
    let latencyMs: Int?
    let isOnline: Bool
    let geminiShort: WatchCompanionQuotaBucketDTO
    let geminiWeeklyPercent: Int
    let claudeShort: WatchCompanionQuotaBucketDTO
    let claudeWeeklyPercent: Int
    let conversations: [WatchCompanionConversationSummaryDTO]
    let syncedAt: Date
}

nonisolated struct WatchCompanionWorkspaceDTO: Codable, Sendable {
    let id: String
    let name: String
    let uri: String
    let hostName: String
}

nonisolated struct WatchCompanionInteractionOptionDTO: Codable, Sendable {
    let id: String
    let label: String
    let scope: Int?
    let isDeny: Bool?
}

nonisolated struct WatchCompanionPendingInteractionDTO: Codable, Sendable {
    let trajectoryId: String
    let stepIndex: Int
    let type: String
    let title: String
    let commandOrTarget: String
    let riskLevel: String?
    let defaultOptionId: String?
    let options: [WatchCompanionInteractionOptionDTO]
    let target: String?
    let isSingleQuestion: Bool
}

nonisolated struct WatchCompanionStepItemDTO: Codable, Sendable {
    let id: String
    let kind: String
    let text: String
}

nonisolated struct WatchCompanionConversationDetailDTO: Codable, Sendable {
    let cascadeId: String
    let title: String
    let status: String
    let stepCount: Int
    let elapsedText: String
    let latestAgentText: String
    let pendingInteraction: WatchCompanionPendingInteractionDTO?
    let canProceed: Bool
    let proceedArtifactUri: String?
    let activeModel: String?
    let cascadeConfigRaw: String?
    let recentSteps: [WatchCompanionStepItemDTO]
}

/// iPhone-side companion execution engine for Apple Watch:
/// 1. Publishes non-sensitive companion readiness (`companionReady`, host display names) to Watch via `updateApplicationContext`
///    (zero tokens, zero E2EE keys ever leave the iPhone Keychain).
/// 2. Handles compact Watch -> iPhone RPC actions (`dashboard`, `detail`, `approval`, `reply`, `create_cascade`, `cancel`, `switch_host`)
///    over `WCSession.sendMessage`, inheriting iPhone's full network stack (VPN, Tailscale, LAN, E2EE, RelayPool).
/// 3. Provides a zero-knowledge blind ciphertext proxy (`watch_blind_pair_proxy`) for `/api/v1/e2ee/pair` so standalone Watch
///    pairing succeeds even when Watch cannot directly reach the relay without iPhone's VPN.
public nonisolated final class WatchCompanionProxy: Sendable {
    public static let shared = WatchCompanionProxy()

    private static let maxConversationsPerSnapshot = 12
    private static let maxWorkspacesPerSnapshot = 12
    private static let isoFormatterLock = NSLock()
    private nonisolated(unsafe) static let isoFractionalFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()
    private nonisolated(unsafe) static let isoBasicFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let queryValueAllowedCharacters: CharacterSet = {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "&=+#")
        return allowed
    }()

    private static func encodeQueryValue(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: queryValueAllowedCharacters) ?? value
    }

    private static func parseISODate(_ raw: String) -> Date? {
        guard !raw.isEmpty else { return nil }
        isoFormatterLock.lock()
        defer { isoFormatterLock.unlock() }
        return isoFractionalFormatter.date(from: raw) ?? isoBasicFormatter.date(from: raw)
    }

    private static let maxHostsInContext = 12
    private static let maxTitleChars = 80
    private static let maxCommandChars = 120
    private static let maxAgentTextChars = 600
    private static let maxCascadeConfigBytes = 4096

    private init() {}

    public static func makeWireEncoder() -> JSONEncoder {
        let enc = JSONEncoder()
        enc.dateEncodingStrategy = .millisecondsSince1970
        return enc
    }

    public static func makeWireDecoder() -> JSONDecoder {
        let dec = JSONDecoder()
        dec.dateDecodingStrategy = .millisecondsSince1970
        return dec
    }

    // MARK: - Non-Sensitive Companion Context (iPhone -> Watch `updateApplicationContext`)

    @MainActor
    public func buildCompanionContextPayload() -> [String: Any] {
        let settings = AppSettings.shared
        let isReady = settings.isPaired && !settings.isDemoMode
        let store = GatewayProfileStore.shared

        guard isReady else {
            return [
                "type": "companion_state",
                "version": 1,
                "companionReady": false,
                "activeProfileId": "",
                "activeGatewayId": "",
                "activeHostName": "",
                "hosts": [[String: String]](),
                "updatedAtMs": Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
            ]
        }

        var hostEntries: [[String: String]] = store.profiles.prefix(Self.maxHostsInContext).map { p in
            [
                "id": p.id,
                "gatewayId": p.gatewayId ?? "",
                "name": String(p.resolvedDisplayName.prefix(40))
            ]
        }
        let activeProfile = store.activeProfile
        let activeProfileId = activeProfile?.id ?? "legacy-active"
        let activeGatewayId = activeProfile?.gatewayId ?? ""
        let activeHostName = String((activeProfile?.resolvedDisplayName ?? settings.gatewayPlatformDisplayName).prefix(40))

        if hostEntries.isEmpty {
            hostEntries = [[
                "id": activeProfileId,
                "gatewayId": activeGatewayId,
                "name": activeHostName
            ]]
        }

        return [
            "type": "companion_state",
            "version": 1,
            "companionReady": true,
            "activeProfileId": activeProfileId,
            "activeGatewayId": activeGatewayId,
            "activeHostName": activeHostName,
            "hosts": hostEntries,
            "updatedAtMs": Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        ]
    }

    // MARK: - Context Resolution (Strictly Side-Effect Free)

    private struct ResolvedCompanionTarget: Sendable {
        let context: GatewayRequestContext?
        let activeProfileId: String
        let activeGatewayId: String
        let hostName: String
        let hosts: [WatchCompanionHostInfoDTO]
        let isCompanionReady: Bool
        let notFoundOnPhone: Bool
    }

    @MainActor
    private func resolveTarget(
        requestedGatewayId: String?,
        requestedProfileId: String?,
        requireMatch: Bool
    ) -> ResolvedCompanionTarget {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else {
            return ResolvedCompanionTarget(
                context: nil,
                activeProfileId: "",
                activeGatewayId: "",
                hostName: "",
                hosts: [],
                isCompanionReady: false,
                notFoundOnPhone: false
            )
        }

        let store = GatewayProfileStore.shared
        let hosts = store.profiles.prefix(Self.maxHostsInContext).map {
            WatchCompanionHostInfoDTO(id: $0.id, gatewayId: $0.gatewayId, name: String($0.resolvedDisplayName.prefix(40)))
        }

        let reqGw = requestedGatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let reqPid = requestedProfileId?.trimmingCharacters(in: .whitespacesAndNewlines)

        var targetProfile: GatewayProfile? = nil
        if let reqPid, !reqPid.isEmpty {
            targetProfile = store.profile(for: reqPid)
        }
        if targetProfile == nil, let reqGw, !reqGw.isEmpty {
            targetProfile = store.profiles.first(where: { $0.gatewayId == reqGw || $0.id == reqGw })
        }

        if requireMatch && ((reqGw?.isEmpty == false) || (reqPid?.isEmpty == false)) && targetProfile == nil {
            let active = store.activeProfile
            return ResolvedCompanionTarget(
                context: nil,
                activeProfileId: active?.id ?? "",
                activeGatewayId: active?.gatewayId ?? "",
                hostName: active?.resolvedDisplayName ?? settings.gatewayPlatformDisplayName,
                hosts: hosts,
                isCompanionReady: true,
                notFoundOnPhone: true
            )
        }

        let effectiveProfile = targetProfile ?? store.activeProfile
        if let profile = effectiveProfile, let ctx = store.requestContext(for: profile.id) {
            return ResolvedCompanionTarget(
                context: ctx,
                activeProfileId: profile.id,
                activeGatewayId: profile.gatewayId ?? "",
                hostName: profile.resolvedDisplayName,
                hosts: hosts,
                isCompanionReady: true,
                notFoundOnPhone: false
            )
        }

        // Legacy single-host fallback (when AppSettings is paired without a GatewayProfileStore entry).
        let token = KeychainHelper.shared.read(key: .deviceToken)
        let devId = KeychainHelper.shared.read(key: .deviceID)
        let e2eeKey = E2EECrypto.shared.currentDeviceKey
        let cfOrigin = CloudflareAccessAuth.activeProfileOriginAndCredentials()?.origin
        let cfCreds = CloudflareAccessAuth.activeProfileOriginAndCredentials()?.credentials
        let legacyCtx = GatewayRequestContext(
            profileId: "legacy-active",
            gatewayId: nil,
            displayName: settings.gatewayPlatformDisplayName,
            deviceID: devId,
            deviceToken: token,
            e2eeKey: e2eeKey,
            e2eeRequiredHosts: Set(E2EECrypto.shared.snapshotRequiredHosts()),
            lanURL: settings.lanServerURL.flatMap { AppSettings.normalize(raw: $0) },
            customURL: settings.customServerURL.flatMap { AppSettings.normalize(raw: $0) },
            cloudURL: (settings.primaryCloudURL ?? settings.relayServerURL).flatMap { AppSettings.normalize(raw: $0) },
            activeURL: settings.serverURL,
            cfAccessOrigin: cfOrigin,
            cfAccessClientId: cfCreds?.clientId,
            cfAccessClientSecret: cfCreds?.clientSecret
        )
        let fallbackHosts = hosts.isEmpty
            ? [WatchCompanionHostInfoDTO(id: "legacy-active", gatewayId: nil, name: settings.gatewayPlatformDisplayName)]
            : hosts
        return ResolvedCompanionTarget(
            context: legacyCtx,
            activeProfileId: "legacy-active",
            activeGatewayId: "",
            hostName: settings.gatewayPlatformDisplayName,
            hosts: fallbackHosts,
            isCompanionReady: true,
            notFoundOnPhone: false
        )
    }

    // MARK: - Companion RPC Dispatcher (Watch -> iPhone `sendMessage`)

    public func handleCompanionRPC(_ payload: [String: Any]) async -> [String: Any] {
        let action = ((payload["action"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let requestedGatewayId = payload["gatewayId"] as? String
        let requestedProfileId = payload["profileId"] as? String
        let requireMatch = (payload["requireGatewayMatch"] as? Bool) ?? false

        if action == "switch_host" {
            guard let pid = requestedProfileId?.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty else {
                return ["status": "error", "error": "Missing profileId"]
            }
            let switched: (ok: Bool, hostName: String, activeId: String, hostsData: Data?) = await MainActor.run {
                let ok = GatewaySwitcher.shared.switchTo(profileId: pid, showToast: false)
                WatchPairingBridge.shared.syncCompanionContext()
                let store = GatewayProfileStore.shared
                let active = store.activeProfile
                let hosts = store.profiles.prefix(Self.maxHostsInContext).map {
                    WatchCompanionHostInfoDTO(id: $0.id, gatewayId: $0.gatewayId, name: String($0.resolvedDisplayName.prefix(40)))
                }
                let encoded = try? Self.makeWireEncoder().encode(hosts)
                return (ok || active?.id == pid, active?.resolvedDisplayName ?? "", active?.id ?? pid, encoded)
            }
            guard switched.ok else {
                return ["status": "error", "error": "Host not found"]
            }
            var reply: [String: Any] = [
                "status": "ok",
                "activeProfileId": switched.activeId,
                "hostName": switched.hostName
            ]
            if let hostsData = switched.hostsData { reply["hostsData"] = hostsData }
            return reply
        }

        let target = await resolveTarget(
            requestedGatewayId: requestedGatewayId,
            requestedProfileId: requestedProfileId,
            requireMatch: requireMatch
        )
        guard target.isCompanionReady else {
            return ["status": "error", "code": "phone_unpaired", "error": String(localized: "iPhone 尚未配对电脑主机")]
        }
        if target.notFoundOnPhone {
            return ["status": "error", "code": "gateway_not_on_phone", "error": "gateway_not_on_phone"]
        }
        guard let ctx = target.context else {
            return ["status": "error", "code": "no_context", "error": String(localized: "无可用主机连接地址")]
        }

        do {
            switch action {
            case "dashboard":
                return try await handleDashboard(target: target, ctx: ctx)
            case "detail":
                let cid = ((payload["cascadeId"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !cid.isEmpty else { return ["status": "error", "error": "Missing cascadeId"] }
                return try await handleDetail(cascadeId: cid, ctx: ctx)
            case "approval":
                let cid = ((payload["cascadeId"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let allow = (payload["allow"] as? Bool) ?? false
                let expectedStep = (payload["expectedStepIndex"] as? Int) ?? (payload["expectedStepIndex"] as? NSNumber)?.intValue
                let rejectHighRisk = (payload["rejectHighRisk"] as? Bool)
                    ?? (payload["rejectHighRisk"] as? NSNumber)?.boolValue
                    ?? false
                guard !cid.isEmpty else { return ["status": "error", "error": "Missing cascadeId"] }
                try await handleApproval(
                    cascadeId: cid,
                    allow: allow,
                    expectedStepIndex: expectedStep,
                    rejectHighRisk: rejectHighRisk,
                    ctx: ctx
                )
                return ["status": "ok"]
            case "reply":
                let cid = ((payload["cascadeId"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let text = ((payload["text"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !cid.isEmpty, !text.isEmpty else { return ["status": "error", "error": "Missing reply parameters"] }
                try await handleReply(cascadeId: cid, text: text, ctx: ctx)
                return ["status": "ok"]
            case "create_cascade":
                let wsUri = ((payload["workspaceUri"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let prompt = ((payload["prompt"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !wsUri.isEmpty, !prompt.isEmpty else { return ["status": "error", "error": "Missing workspace or prompt"] }
                let cid = try await handleCreateCascade(workspaceUri: wsUri, prompt: prompt, ctx: ctx)
                return ["status": "ok", "cascadeId": cid]
            case "cancel":
                let cid = ((payload["cascadeId"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !cid.isEmpty else { return ["status": "error", "error": "Missing cascadeId"] }
                try await handleCancel(cascadeId: cid, ctx: ctx)
                return ["status": "ok"]
            default:
                return ["status": "error", "error": "Unsupported action: \(action)"]
            }
        } catch {
            return ["status": "error", "error": error.localizedDescription]
        }
    }

    // MARK: - Zero-Knowledge Blind Ciphertext Pair Proxy (`POST /api/v1/e2ee/pair`)

    /// Forwards an already-encrypted Watch `mgy-e2ee-pair-v1` envelope over iPhone's network stack
    /// (inheriting iPhone VPN, Tailscale, LAN, and official RelayPool failover) and returns the
    /// raw encrypted response bytes verbatim so iPhone never sees Watch's token or derived E2EE key.
    public func handleBlindPairProxy(_ payload: [String: Any]) async -> [String: Any] {
        guard let candidateURLs = payload["candidateURLs"] as? [String], !candidateURLs.isEmpty,
              let envelopeData = payload["envelopeData"] as? Data, !envelopeData.isEmpty else {
            return ["status": "error", "error": "Invalid blind pair proxy request"]
        }
        let e2eePubKey = (payload["e2eePubKey"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
        let cfId = CloudflareAccessAuth.sanitizeHeaderValue(payload["cfAccessClientId"] as? String)
        let cfSec = CloudflareAccessAuth.sanitizeHeaderValue(payload["cfAccessClientSecret"] as? String)
        let allowedCFOrigin: String? = {
            guard cfId != nil, cfSec != nil else { return nil }
            if let explicit = CloudflareAccessAuth.normalizedCustomOrigin(from: payload["cfAccessOrigin"] as? String) {
                return explicit
            }
            // Backward compatibility for older Watch builds without `cfAccessOrigin`:
            // only bind CF-Access headers if candidateURLs contains a single unique custom HTTPS origin.
            var customOrigins = Set<String>()
            for cand in candidateURLs {
                if let url = URL(string: cand.trimmingCharacters(in: CharacterSet(charactersIn: " /"))),
                   let origin = CloudflareAccessAuth.normalizedCustomOrigin(url: url) {
                    customOrigins.insert(origin)
                }
            }
            return customOrigins.count == 1 ? customOrigins.first : nil
        }()

        func forwardEncryptedPair(to baseURLStr: String) async throws -> (httpStatus: Int, body: Data, usedURL: String) {
            let cleanBase = baseURLStr.trimmingCharacters(in: CharacterSet(charactersIn: " /"))
            guard let baseURL = URL(string: cleanBase),
                  baseURL.user == nil,
                  baseURL.password == nil,
                  baseURL.query == nil,
                  baseURL.fragment == nil,
                  let scheme = baseURL.scheme?.lowercased(),
                  (scheme == "https" || scheme == "http"),
                  let host = baseURL.host,
                  !host.isEmpty else {
                throw URLError(.badURL)
            }
            let isPrivate = NetworkTransport.isLocalOrPrivateHost(host)
            if scheme == "http" && !isPrivate {
                throw URLError(.appTransportSecurityRequiresSecureConnection)
            }
            var endpointComps = URLComponents(url: baseURL, resolvingAgainstBaseURL: false)
            let normalizedBasePath = (endpointComps?.path ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            endpointComps?.path = normalizedBasePath.isEmpty ? "/api/v1/e2ee/pair" : "/\(normalizedBasePath)/api/v1/e2ee/pair"
            guard let endpointURL = endpointComps?.url else {
                throw URLError(.badURL)
            }

            var req = URLRequest(url: endpointURL)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.timeoutInterval = isPrivate ? 2.5 : 8.5
            req.httpBody = envelopeData
            if let cfId, let cfSec, let allowedCFOrigin {
                CloudflareAccessAuth.applyHeaders(to: &req, origin: allowedCFOrigin, clientId: cfId, clientSecret: cfSec)
            }

            let (rawData, resp) = try await NetworkTransport.shared.send(request: req)
            guard let http = resp as? HTTPURLResponse else {
                throw URLError(.badServerResponse)
            }
            return (http.statusCode, rawData, cleanBase)
        }

        var tried = Set<String>()
        var attemptedPeerDiscovery = false
        var sawGatewayOffline = false
        var lastPublicError: Error? = nil
        var lastLanError: Error? = nil

        func recordError(_ err: Error, for urlStr: String) {
            let host = URL(string: urlStr)?.host ?? ""
            if NetworkTransport.isLocalOrPrivateHost(host) {
                lastLanError = err
            } else {
                lastPublicError = err
            }
        }

        for cand in candidateURLs {
            let key = cand.trimmingCharacters(in: CharacterSet(charactersIn: " /")).lowercased()
            guard !key.isEmpty, tried.insert(key).inserted else { continue }

            do {
                let res = try await forwardEncryptedPair(to: cand)
                if res.httpStatus == 200 {
                    return [
                        "status": "ok",
                        "httpStatus": res.httpStatus,
                        "usedURL": res.usedURL,
                        "responseData": res.body
                    ]
                }
                let relayCheck = PairingService.classifyRelayLayerPairingFailure(outerStatus: res.httpStatus, rawData: res.body)
                if relayCheck.isRelayLayer {
                    if relayCheck.isGatewayOffline { sawGatewayOffline = true }
                    recordError(
                        relayCheck.isGatewayOffline ? PairingError.gatewayOffline : PairingError.serverRejected("HTTP \(res.httpStatus)"),
                        for: cand
                    )
                    if !attemptedPeerDiscovery && RelayPoolResolver.shared.isOfficialOrPoolHost(cand) {
                        attemptedPeerDiscovery = true
                        if let peerURL = await RelayPoolResolver.shared.discoverPeerRelayForPairing(
                            failedURLString: cand,
                            e2eePubKey: e2eePubKey
                        ) {
                            let peerKey = peerURL.trimmingCharacters(in: CharacterSet(charactersIn: " /")).lowercased()
                            if tried.insert(peerKey).inserted {
                                do {
                                    let peerRes = try await forwardEncryptedPair(to: peerURL)
                                    if peerRes.httpStatus == 200 {
                                        return [
                                            "status": "ok",
                                            "httpStatus": peerRes.httpStatus,
                                            "usedURL": peerRes.usedURL,
                                            "responseData": peerRes.body
                                        ]
                                    }
                                    let peerRelayCheck = PairingService.classifyRelayLayerPairingFailure(
                                        outerStatus: peerRes.httpStatus,
                                        rawData: peerRes.body
                                    )
                                    if peerRelayCheck.isRelayLayer {
                                        if peerRelayCheck.isGatewayOffline { sawGatewayOffline = true }
                                        recordError(
                                            peerRelayCheck.isGatewayOffline ? PairingError.gatewayOffline : PairingError.serverRejected("HTTP \(peerRes.httpStatus)"),
                                            for: peerURL
                                        )
                                    } else {
                                        return [
                                            "status": "ok",
                                            "httpStatus": peerRes.httpStatus,
                                            "usedURL": peerRes.usedURL,
                                            "responseData": peerRes.body
                                        ]
                                    }
                                } catch {
                                    recordError(error, for: peerURL)
                                }
                            }
                        }
                    }
                    continue
                }
                // Return non-relay outer response (e.g. 400/401/429) straight to Watch so it reports the real error.
                return [
                    "status": "ok",
                    "httpStatus": res.httpStatus,
                    "usedURL": res.usedURL,
                    "responseData": res.body
                ]
            } catch {
                recordError(error, for: cand)
                if !attemptedPeerDiscovery && RelayPoolResolver.shared.isOfficialOrPoolHost(cand) {
                    attemptedPeerDiscovery = true
                    if let peerURL = await RelayPoolResolver.shared.discoverPeerRelayForPairing(
                        failedURLString: cand,
                        e2eePubKey: e2eePubKey
                    ) {
                        let peerKey = peerURL.trimmingCharacters(in: CharacterSet(charactersIn: " /")).lowercased()
                        if tried.insert(peerKey).inserted {
                            do {
                                let peerRes = try await forwardEncryptedPair(to: peerURL)
                                if peerRes.httpStatus == 200 {
                                    return [
                                        "status": "ok",
                                        "httpStatus": peerRes.httpStatus,
                                        "usedURL": peerRes.usedURL,
                                        "responseData": peerRes.body
                                    ]
                                }
                                let peerRelayCheck = PairingService.classifyRelayLayerPairingFailure(
                                    outerStatus: peerRes.httpStatus,
                                    rawData: peerRes.body
                                )
                                if peerRelayCheck.isRelayLayer {
                                    if peerRelayCheck.isGatewayOffline { sawGatewayOffline = true }
                                    recordError(
                                        peerRelayCheck.isGatewayOffline ? PairingError.gatewayOffline : PairingError.serverRejected("HTTP \(peerRes.httpStatus)"),
                                        for: peerURL
                                    )
                                } else {
                                    return [
                                        "status": "ok",
                                        "httpStatus": peerRes.httpStatus,
                                        "usedURL": peerRes.usedURL,
                                        "responseData": peerRes.body
                                    ]
                                }
                            } catch {
                                recordError(error, for: peerURL)
                            }
                        }
                    }
                }
            }
        }

        if sawGatewayOffline {
            return ["status": "error", "isGatewayOffline": true, "error": PairingError.gatewayOffline.localizedDescription]
        }
        let bestErr = lastPublicError ?? lastLanError
        return ["status": "error", "error": bestErr?.localizedDescription ?? String(localized: "无法连接主机完成握手")]
    }

    // MARK: - Gateway Request Helpers (Reusing iPhone NetworkTransport + GatewayRequestContext)

    private func sendToGateway(
        context: GatewayRequestContext,
        method: String,
        pathWithQuery: String,
        extraHeaders: [String: String] = [:],
        body: Data? = nil,
        timeout: TimeInterval = 8.0
    ) async throws -> (data: Data, latencyMs: Int) {
        let candidates = context.candidateURLs(
            isCellular: !NetworkStatus.shared.isDirectWifi,
            allowVpnLan: NetworkStatus.shared.isVpnActive
        )
        guard !candidates.isEmpty else {
            throw APIError.networkError(String(localized: "无可用主机连接地址"))
        }

        var lastError: Error = APIError.networkError(String(localized: "无可用主机连接地址"))
        let cleanPath = pathWithQuery.hasPrefix("/") ? String(pathWithQuery.dropFirst()) : pathWithQuery

        for baseURL in candidates {
            guard let fullURL = URL(string: cleanPath, relativeTo: baseURL) else { continue }
            var req = URLRequest(url: fullURL)
            req.httpMethod = method
            req.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? min(timeout, 2.5) : timeout
            for (k, v) in extraHeaders {
                req.setValue(v, forHTTPHeaderField: k)
            }
            req.httpBody = body

            let start = Date()
            do {
                let (data, resp) = try await NetworkTransport.shared.send(request: req, context: context)
                guard let http = resp as? HTTPURLResponse else { continue }
                guard (200...299).contains(http.statusCode) else {
                    let msg = APIClient.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
                    lastError = APIError.serverError(statusCode: http.statusCode, message: msg)
                    if (400...499).contains(http.statusCode) && http.statusCode != 408 && http.statusCode != 429 {
                        throw lastError
                    }
                    continue
                }
                let ms = max(1, Int(Date().timeIntervalSince(start) * 1000))
                return (data, ms)
            } catch let apiErr as APIError {
                if case .serverError(let code, _) = apiErr, (400...499).contains(code), code != 408, code != 429 {
                    throw apiErr
                }
                lastError = apiErr
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    // MARK: - Action Implementations

    private func handleDashboard(target: ResolvedCompanionTarget, ctx: GatewayRequestContext) async throws -> [String: Any] {
        async let convTask = sendToGateway(
            context: ctx,
            method: "POST",
            pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
            extraHeaders: [
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1",
                "X-Exclude-Archived": "1"
            ],
            body: Data("{}".utf8),
            timeout: 8.0
        )
        async let quotaTask = try? sendToGateway(
            context: ctx,
            method: "GET",
            pathWithQuery: "/api/v1/cockpit/quotas",
            timeout: 6.0
        )
        async let projectsTask = try? sendToGateway(
            context: ctx,
            method: "GET",
            pathWithQuery: "/gateway/projects",
            timeout: 6.0
        )

        let (convData, latencyMs) = try await convTask
        let quotaData = await quotaTask?.data
        let projectsData = await projectsTask?.data

        let conversations = Self.decodeCompactConversations(from: convData)
        let quota = quotaData.flatMap { Self.decodeCompactQuota(from: $0) }
        let workspaces = projectsData.map { Self.decodeCompactWorkspaces(from: $0, hostName: target.hostName) } ?? []

        let snapshot = WatchCompanionDashboardSnapshotDTO(
            hostName: String(target.hostName.prefix(40)),
            connectionLabel: "iPhone",
            latencyMs: latencyMs,
            isOnline: true,
            geminiShort: quota?.geminiShort ?? WatchCompanionQuotaBucketDTO(remainingPercent: 100, resetText: "--", pacePosition: 0.5),
            geminiWeeklyPercent: quota?.geminiWeekly ?? 100,
            claudeShort: quota?.claudeShort ?? WatchCompanionQuotaBucketDTO(remainingPercent: 100, resetText: "--", pacePosition: 0.5),
            claudeWeeklyPercent: quota?.claudeWeekly ?? 100,
            conversations: conversations,
            syncedAt: Date()
        )

        let enc = Self.makeWireEncoder()
        let snapshotData = try enc.encode(snapshot)
        let workspacesData = try enc.encode(workspaces)
        let hostsData = try enc.encode(target.hosts)

        return [
            "status": "ok",
            "snapshotData": snapshotData,
            "workspacesData": workspacesData,
            "hostsData": hostsData,
            "activeProfileId": target.activeProfileId,
            "activeGatewayId": target.activeGatewayId,
            "hostName": target.hostName,
            "latencyMs": latencyMs
        ]
    }

    private func handleDetail(cascadeId: String, ctx: GatewayRequestContext) async throws -> [String: Any] {
        let encodedId = Self.encodeQueryValue(cascadeId)
        let (data, _) = try await sendToGateway(
            context: ctx,
            method: "GET",
            pathWithQuery: "/gateway/cascade/messages?cascadeId=\(encodedId)&limit=8",
            timeout: 8.0
        )
        let detail = Self.decodeCompactDetail(cascadeId: cascadeId, from: data)
        let detailData = try Self.makeWireEncoder().encode(detail)
        return [
            "status": "ok",
            "detailData": detailData
        ]
    }

    private func handleApproval(
        cascadeId: String,
        allow: Bool,
        expectedStepIndex: Int?,
        rejectHighRisk: Bool = false,
        ctx: GatewayRequestContext
    ) async throws {
        let encodedId = Self.encodeQueryValue(cascadeId)
        let (data, _) = try await sendToGateway(
            context: ctx,
            method: "GET",
            pathWithQuery: "/gateway/cascade/messages?cascadeId=\(encodedId)&limit=8",
            timeout: 8.0
        )
        let latest = Self.decodeCompactDetail(cascadeId: cascadeId, from: data)
        if let interaction = latest.pendingInteraction {
            if let expectedStepIndex, interaction.stepIndex != expectedStepIndex {
                throw APIError.serverError(statusCode: 409, message: String(localized: "审批步骤已更新，请重新确认"))
            }
            if rejectHighRisk && allow {
                let kindLower = interaction.type.lowercased()
                let isHighRisk = interaction.riskLevel?.lowercased() == "high"
                if isHighRisk
                    || kindLower == "ask_question"
                    || kindLower == "workflow_approval"
                    || kindLower == "elicitation" {
                    throw APIError.serverError(statusCode: 409, message: String(localized: "审批步骤已更新，请重新确认"))
                }
            }
            let chosenOpt: WatchCompanionInteractionOptionDTO?
            if allow {
                chosenOpt = interaction.options.first(where: { $0.isDeny != true && $0.id != "5" && $0.id != "__write_in__" }) ?? interaction.options.first
            } else {
                chosenOpt = interaction.options.first(where: { $0.isDeny == true || $0.id == "5" })
            }
            var payload: [String: Any] = [
                "cascadeId": cascadeId,
                "trajectoryId": interaction.trajectoryId,
                "stepIndex": interaction.stepIndex,
                "expectedStepIndex": interaction.stepIndex,
                "type": interaction.type,
                "optionId": chosenOpt?.id ?? (allow ? (interaction.defaultOptionId ?? "1") : ""),
                "scope": chosenOpt?.scope ?? 1,
                "allow": allow,
                "writeInResponse": "",
                "skipped": !allow && chosenOpt == nil
            ]
            if let target = interaction.target { payload["target"] = target }
            let body = try JSONSerialization.data(withJSONObject: payload)
            _ = try await sendToGateway(
                context: ctx,
                method: "POST",
                pathWithQuery: "/gateway/cascade/interaction",
                extraHeaders: [
                    "Content-Type": "application/json",
                    "X-Mgy-Interaction-Source": allow ? "watchos_approve" : "watchos_reject"
                ],
                body: body,
                timeout: 10.0
            )
        } else if latest.canProceed && allow {
            if expectedStepIndex != nil {
                throw APIError.serverError(statusCode: 409, message: String(localized: "审批步骤已更新，请重新确认"))
            }
            var payload: [String: Any] = [
                "cascadeId": cascadeId,
                "artifactUri": (latest.proceedArtifactUri?.isEmpty == false) ? latest.proceedArtifactUri! : "implementation_plan.md"
            ]
            if let model = latest.activeModel, !model.isEmpty { payload["model"] = model }
            let body = try JSONSerialization.data(withJSONObject: payload)
            _ = try await sendToGateway(
                context: ctx,
                method: "POST",
                pathWithQuery: "/gateway/cascade/proceed",
                extraHeaders: ["Content-Type": "application/json"],
                body: body,
                timeout: 10.0
            )
        } else {
            throw APIError.serverError(statusCode: 409, message: String(localized: "审批步骤已更新，请重新确认"))
        }
    }

    private func handleReply(cascadeId: String, text: String, ctx: GatewayRequestContext) async throws {
        let encodedId = Self.encodeQueryValue(cascadeId)
        let (data, _) = try await sendToGateway(
            context: ctx,
            method: "GET",
            pathWithQuery: "/gateway/cascade/messages?cascadeId=\(encodedId)&limit=8",
            timeout: 8.0
        )
        let latest = Self.decodeCompactDetail(cascadeId: cascadeId, from: data)
        if let pi = latest.pendingInteraction, pi.isSingleQuestion {
            var payload: [String: Any] = [
                "cascadeId": cascadeId,
                "trajectoryId": pi.trajectoryId,
                "stepIndex": pi.stepIndex,
                "expectedStepIndex": pi.stepIndex,
                "type": pi.type,
                "optionId": "__write_in__",
                "scope": 1,
                "allow": true,
                "writeInResponse": text,
                "skipped": false,
                "questionResponses": [[
                    "questionIndex": 0,
                    "selectedOptionIds": [] as [String],
                    "writeInResponse": text,
                    "skipped": false
                ]]
            ]
            if let target = pi.target { payload["target"] = target }
            let body = try JSONSerialization.data(withJSONObject: payload)
            _ = try await sendToGateway(
                context: ctx,
                method: "POST",
                pathWithQuery: "/gateway/cascade/interaction",
                extraHeaders: [
                    "Content-Type": "application/json",
                    "X-Mgy-Interaction-Source": "watchos_approve"
                ],
                body: body,
                timeout: 10.0
            )
        } else {
            var payload: [String: Any] = [
                "cascadeId": cascadeId,
                "text": text
            ]
            if let model = latest.activeModel, !model.isEmpty { payload["model"] = model }
            if let cfg = latest.cascadeConfigRaw, !cfg.isEmpty { payload["cascadeConfigRaw"] = cfg }
            let body = try JSONSerialization.data(withJSONObject: payload)
            var hdrs: [String: String] = [
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1",
                "X-Client-Message-Id": "watch-\(UUID().uuidString.lowercased())"
            ]
            if let model = latest.activeModel, !model.isEmpty { hdrs["X-Antigravity-Model"] = model }
            _ = try await sendToGateway(
                context: ctx,
                method: "POST",
                pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
                extraHeaders: hdrs,
                body: body,
                timeout: 12.0
            )
        }
    }

    private func handleCreateCascade(workspaceUri: String, prompt: String, ctx: GatewayRequestContext) async throws -> String {
        let body = try JSONSerialization.data(withJSONObject: [
            "workspaceUri": workspaceUri,
            "prompt": prompt
        ])
        let (data, _) = try await sendToGateway(
            context: ctx,
            method: "POST",
            pathWithQuery: "/gateway/cascade/new",
            extraHeaders: [
                "Content-Type": "application/json",
                "X-Client-Message-Id": "watch-\(UUID().uuidString.lowercased())"
            ],
            body: body,
            timeout: 12.0
        )
        let obj = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        guard let cid = obj["cascadeId"] as? String, !cid.isEmpty else {
            throw APIError.serverError(statusCode: 500, message: (obj["error"] as? String) ?? "Failed to create session")
        }
        return cid
    }

    private func handleCancel(cascadeId: String, ctx: GatewayRequestContext) async throws {
        let body = try JSONSerialization.data(withJSONObject: [
            "cascadeId": cascadeId,
            "killBackgroundTasks": true
        ])
        _ = try await sendToGateway(
            context: ctx,
            method: "POST",
            pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/CancelCascadeInvocation",
            extraHeaders: [
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1"
            ],
            body: body,
            timeout: 8.0
        )
    }

    // MARK: - Compact Decoders (Bounded for 65 KB WCSession Limit)

    private struct CompactQuota {
        let geminiShort: WatchCompanionQuotaBucketDTO
        let geminiWeekly: Int
        let claudeShort: WatchCompanionQuotaBucketDTO
        let claudeWeekly: Int
    }

    private static func decodeCompactQuota(from data: Data) -> CompactQuota? {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return nil }
        let accounts = (root["accounts"] as? [[String: Any]]) ?? []
        let active = accounts.first(where: { ($0["is_current"] as? Bool) == true }) ?? accounts.first ?? root
        let models = (active["models"] as? [[String: Any]]) ?? (root["models"] as? [[String: Any]]) ?? []

        func extractBucket(isClaude: Bool) -> (WatchCompanionQuotaBucketDTO, Int) {
            var shortPct: Double = 100
            var shortReset = "--"
            var weeklyPct: Double = 100
            var foundShort = false
            var foundWeekly = false

            for m in models {
                let name = ((m["model_name"] as? String) ?? (m["name"] as? String) ?? "").lowercased()
                let matches = isClaude ? name.contains("claude") : (name.contains("gemini") || !name.contains("claude"))
                guard matches else { continue }
                let pct = (m["remaining_percent"] as? Double)
                    ?? (m["remainingPercent"] as? Double)
                    ?? (m["percentage"] as? Double)
                    ?? 100.0
                let window = ((m["window"] as? String) ?? (m["quota_window"] as? String) ?? "").lowercased()
                let resetStr = (m["reset_time_friendly"] as? String)
                    ?? (m["resetFriendly"] as? String)
                    ?? (m["reset_in"] as? String)
                    ?? "--"
                if window.contains("week") || window.contains("7d") {
                    if !foundWeekly || pct < weeklyPct { weeklyPct = pct; foundWeekly = true }
                } else {
                    if !foundShort || pct < shortPct { shortPct = pct; shortReset = String(resetStr.prefix(16)); foundShort = true }
                }
            }
            if !foundWeekly { weeklyPct = shortPct }
            return (
                WatchCompanionQuotaBucketDTO(remainingPercent: max(0, min(100, shortPct)), resetText: shortReset, pacePosition: 0.78),
                Int(max(0, min(100, weeklyPct)).rounded())
            )
        }

        let (gShort, gWeek) = extractBucket(isClaude: false)
        let (cShort, cWeek) = extractBucket(isClaude: true)
        return CompactQuota(geminiShort: gShort, geminiWeekly: gWeek, claudeShort: cShort, claudeWeekly: cWeek)
    }

    static func decodeCompactConversations(from data: Data) -> [WatchCompanionConversationSummaryDTO] {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let summaries = root["trajectorySummaries"] as? [String: [String: Any]] else {
            return []
        }

        var out: [WatchCompanionConversationSummaryDTO] = []
        for (id, s) in summaries {
            if (s["isSubagent"] as? Bool) == true { continue }
            let ann = s["annotations"] as? [String: Any]
            let rawTitle = ((ann?["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).watchNonEmpty)
                ?? ((s["summary"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).watchNonEmpty)
                ?? String(localized: "未命名对话")
            let rawStatus = ((s["status"] as? String) ?? "").uppercased()
            let stepCount = (s["stepCount"] as? Int) ?? (s["totalSteps"] as? Int) ?? 0
            let pendingCount = (s["pendingInteractionCount"] as? Int) ?? 0
            let needsAction = rawStatus.contains("WAITING") || rawStatus.contains("ACTION") || pendingCount > 0 || (s["canProceed"] as? Bool) == true
            let isRunning = rawStatus.contains("RUNNING") || rawStatus.contains("WORKING")
            let isFailed = rawStatus.contains("ERROR") || rawStatus.contains("FAIL")
            let isCancelled = rawStatus.contains("CANCEL")
            let status: String = needsAction ? "WAITING_APPROVAL" : (isRunning ? "RUNNING" : (isFailed ? "FAILED" : (isCancelled ? "CANCELLED" : "COMPLETED")))
            let runningTaskCount = (s["runningTaskCount"] as? Int) ?? 0
            let activeCmd = (s["activeTaskCommand"] as? String).map { String($0.prefix(maxCommandChars)) }
            let risk = ((s["pendingRiskLevel"] as? String) ?? "").lowercased() == "high"
            let pendingSummary = (s["pendingSummary"] as? String).map { String($0.prefix(maxTitleChars)) }
            let pendingCmd = (s["pendingCommand"] as? String).map { String($0.prefix(maxCommandChars)) }
            let dateStr = (s["lastModifiedTime"] as? String) ?? (s["createdTime"] as? String) ?? ""
            let updated = parseISODate(dateStr) ?? Date.distantPast

            out.append(WatchCompanionConversationSummaryDTO(
                id: id,
                title: String(rawTitle.prefix(maxTitleChars)),
                status: status,
                stepCount: stepCount,
                hasPendingAction: needsAction,
                isHighRisk: risk,
                pendingSummary: pendingSummary,
                pendingCommand: pendingCmd,
                pendingStepIndex: nil,
                pendingActionKind: nil,
                runningTaskCount: runningTaskCount,
                activeTaskCommand: activeCmd,
                lastUpdated: updated
            ))
        }
        return Array(out.sorted { a, b in
            if a.hasPendingAction != b.hasPendingAction { return a.hasPendingAction }
            let aRun = (a.status == "RUNNING" || a.runningTaskCount > 0)
            let bRun = (b.status == "RUNNING" || b.runningTaskCount > 0)
            if aRun != bRun { return aRun }
            return a.lastUpdated > b.lastUpdated
        }.prefix(maxConversationsPerSnapshot))
    }

    static func decodeCompactWorkspaces(from data: Data, hostName: String) -> [WatchCompanionWorkspaceDTO] {
        guard let arr = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else { return [] }
        return Array(arr.compactMap { item in
            let uri = (item["uri"] as? String) ?? (item["path"] as? String) ?? ""
            guard !uri.isEmpty else { return nil }
            let rawName = (item["name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let fallbackName = URL(string: uri)?.lastPathComponent ?? uri
            let name = (rawName?.isEmpty == false) ? rawName! : fallbackName
            return WatchCompanionWorkspaceDTO(
                id: uri,
                name: String(name.prefix(48)),
                uri: uri,
                hostName: String(hostName.prefix(40))
            )
        }.prefix(maxWorkspacesPerSnapshot))
    }

    static func decodeCompactDetail(cascadeId: String, from data: Data) -> WatchCompanionConversationDetailDTO {
        let root = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        let title = ((root["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).watchNonEmpty) ?? String(localized: "当前对话")
        let rawStatus = ((root["status"] as? String) ?? "COMPLETED").uppercased()
        let totalSteps = (root["totalSteps"] as? Int) ?? 0
        let durationStr = (root["duration"] as? String) ?? "00:00"
        let canProceed = (root["canProceed"] as? Bool) ?? false
        let proceedUri = root["proceedArtifactUri"] as? String
        let activeModel = root["activeModel"] as? String
        let rawCfg = root["cascadeConfigRaw"] as? String
        let cascadeConfigRaw = (rawCfg?.utf8.count ?? 0) <= maxCascadeConfigBytes ? rawCfg : nil

        var pending: WatchCompanionPendingInteractionDTO? = nil
        if let pi = root["pendingInteraction"] as? [String: Any] {
            let preview = pi["approvalPreview"] as? [String: Any]
            let rawOpts = (pi["options"] as? [[String: Any]]) ?? []
            let opts: [WatchCompanionInteractionOptionDTO] = rawOpts.compactMap { o in
                guard let oid = o["id"] as? String else { return nil }
                return WatchCompanionInteractionOptionDTO(
                    id: oid,
                    label: String(((o["label"] as? String) ?? oid).prefix(48)),
                    scope: o["scope"] as? Int,
                    isDeny: o["isDeny"] as? Bool
                )
            }
            let questions = (pi["questions"] as? [[String: Any]]) ?? []
            let kind = (pi["type"] as? String) ?? "permission"
            let cmdOrTarget = ((preview?["command"] as? String)?.watchNonEmpty)
                ?? ((pi["target"] as? String)?.watchNonEmpty)
                ?? ((pi["description"] as? String)?.watchNonEmpty)
                ?? ((pi["title"] as? String)?.watchNonEmpty)
                ?? ""
            pending = WatchCompanionPendingInteractionDTO(
                trajectoryId: (pi["trajectoryId"] as? String) ?? "",
                stepIndex: (pi["stepIndex"] as? Int) ?? 0,
                type: kind,
                title: String((((pi["title"] as? String)?.watchNonEmpty) ?? String(localized: "需要确认")).prefix(80)),
                commandOrTarget: String(cmdOrTarget.prefix(240)),
                riskLevel: (preview?["riskLevel"] as? String) ?? (pi["riskLevel"] as? String),
                defaultOptionId: pi["defaultOptionId"] as? String,
                options: opts,
                target: (pi["target"] as? String).map { String($0.prefix(160)) },
                isSingleQuestion: kind.lowercased() == "ask_question" && questions.count <= 1
            )
        }

        let msgs = (root["messages"] as? [[String: Any]]) ?? []
        let latestAgentRaw = msgs.last(where: { (($0["type"] as? String) ?? "").lowercased() != "user" })
            .flatMap { ($0["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) } ?? ""
        let latestAgentText = String(latestAgentRaw.prefix(maxAgentTextChars))

        var steps: [WatchCompanionStepItemDTO] = []
        if let runningTasks = root["runningTasks"] as? [[String: Any]] {
            for (idx, t) in runningTasks.prefix(3).enumerated() {
                let cmd = ((t["command"] as? String)?.watchNonEmpty) ?? ((t["title"] as? String)?.watchNonEmpty) ?? String(localized: "后台任务")
                let isWaiting = (t["isWaiting"] as? Bool) ?? false
                steps.append(WatchCompanionStepItemDTO(id: "task-\(idx)", kind: isWaiting ? "queued" : "running", text: String(cmd.prefix(64))))
            }
        }
        if steps.isEmpty {
            let tail = Array(msgs.suffix(3))
            for (idx, m) in tail.enumerated() {
                let txt = ((m["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).watchNonEmpty)
                    ?? ((m["toolNames"] as? [String])?.first)
                    ?? String(localized: "执行步骤")
                steps.append(WatchCompanionStepItemDTO(
                    id: "msg-\(idx)",
                    kind: idx == tail.count - 1 && rawStatus.contains("RUNNING") ? "running" : "done",
                    text: String(txt.prefix(48))
                ))
            }
        }

        let normStatus: String = pending != nil ? "WAITING_APPROVAL" : (rawStatus.contains("RUNNING") ? "RUNNING" : "COMPLETED")
        return WatchCompanionConversationDetailDTO(
            cascadeId: cascadeId,
            title: String(title.prefix(maxTitleChars)),
            status: normStatus,
            stepCount: totalSteps,
            elapsedText: durationStr,
            latestAgentText: latestAgentText,
            pendingInteraction: pending,
            canProceed: canProceed,
            proceedArtifactUri: proceedUri,
            activeModel: activeModel,
            cascadeConfigRaw: cascadeConfigRaw,
            recentSteps: steps
        )
    }
}

private extension String {
    nonisolated var watchNonEmpty: String? {
        let t = trimmingCharacters(in: .whitespacesAndNewlines)
        return t.isEmpty ? nil : t
    }
}
