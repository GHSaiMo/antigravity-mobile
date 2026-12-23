import CryptoKit
import Foundation
import Network
import os
import WatchConnectivity
import WatchKit

nonisolated public enum WatchGatewayError: Error, LocalizedError, Sendable {
    case notPaired
    case invalidEndpoint
    case serverError(Int, String)
    case pairingFailed(String)
    case pairingRejected(String)
    case gatewayOffline

    public var errorDescription: String? {
        switch self {
        case .notPaired: return String(localized: "尚未配对电脑主机")
        case .invalidEndpoint: return String(localized: "无可用主机连接地址")
        case .serverError(let code, let msg): return msg.isEmpty ? "HTTP \(code)" : msg
        case .pairingFailed(let msg): return msg
        case .pairingRejected(let msg): return msg
        case .gatewayOffline: return String(localized: "电脑端网关暂未连接至中继节点，请确认电脑上 mgy 在线后重新扫码")
        }
    }
}

/// Standalone Apple Watch networking client supporting direct 5G Cellular, Wi-Fi, and LAN
/// communication with the host gateway via zero-knowledge `mgy-e2ee-v1`.
nonisolated public final class WatchGatewayClient: Sendable {
    public static let shared = WatchGatewayClient()

    private static let officialRelayPoolURLs: [URL] = [
        URL(string: "https://dispatcher.multigravity.app/api/relay/pool")!,
        URL(string: "https://dispatcher.jiuge.space/api/relay/pool")!,
    ]

    private let session: URLSession

    private init() {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 10.0
        cfg.timeoutIntervalForResource = 20.0
        cfg.waitsForConnectivity = false
        self.session = URLSession(configuration: cfg)
    }

    public static func isLocalOrPrivateHost(_ host: String) -> Bool {
        let h = host.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if h == "localhost" || h == "127.0.0.1" || h == "::1" || h.hasSuffix(".local") {
            return true
        }
        if h.hasPrefix("10.") || h.hasPrefix("192.168.") || h.hasPrefix("100.") {
            return true
        }
        if h.hasPrefix("172.") {
            let parts = h.split(separator: ".")
            if parts.count >= 2, let second = Int(parts[1]), (16...31).contains(second) {
                return true
            }
        }
        return false
    }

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

    static func encodeQueryValue(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: queryValueAllowedCharacters) ?? value
    }

    static func sanitizeCFHeaderValue(_ raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty,
              !trimmed.contains("\r"),
              !trimmed.contains("\n"),
              !trimmed.contains("\0") else {
            return nil
        }
        return trimmed
    }

    /// Returns canonical `"https://host:port"` ONLY for a non-private, non-official-relay,
    /// non-trycloudflare custom HTTPS origin suitable for Cloudflare Access service-token headers.
    static func normalizedCustomCFOrigin(for url: URL) -> String? {
        guard url.scheme?.lowercased() == "https",
              url.user == nil,
              url.password == nil,
              let rawHost = url.host else {
            return nil
        }
        let host = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !host.isEmpty,
              !isLocalOrPrivateHost(host),
              !isOfficialRelayHost(host),
              !host.hasSuffix(".trycloudflare.com") else {
            return nil
        }
        let port = url.port ?? 443
        let formattedHost = host.contains(":") ? "[\(host)]" : host
        return "https://\(formattedHost):\(port)"
    }

    static func shouldAttachCFAccess(to url: URL, allowedOrigin: String?) -> Bool {
        guard let allowed = allowedOrigin?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
              !allowed.isEmpty,
              let targetOrigin = normalizedCustomCFOrigin(for: url) else {
            return false
        }
        return targetOrigin == allowed
    }

    private static func isOfficialRelayHost(_ host: String) -> Bool {
        let h = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        return h.hasSuffix(".multigravity.app") || h == "multigravity.app"
            || h.hasSuffix(".jiuge.space") || h == "jiuge.space"
    }

    private static func extractSID(from urlString: String) -> String? {
        guard let host = URL(string: urlString)?.host?.lowercased(),
              let firstLabel = host.split(separator: ".").first.map(String.init) else {
            return nil
        }
        let candidate = firstLabel.hasPrefix("r-") ? String(firstLabel.dropFirst(2)) : firstLabel
        guard candidate.count >= 6, candidate.count <= 16,
              candidate.allSatisfy({ $0.isHexDigit }) else {
            return nil
        }
        return candidate
    }

    private static func isTrustedAdvertisedEndpoint(_ urlString: String, ticket: WatchPairingTicket, usedBase: String) -> Bool {
        guard let url = URL(string: urlString),
              let scheme = url.scheme?.lowercased(),
              url.user == nil,
              url.password == nil,
              let rawHost = url.host else {
            return false
        }
        let h = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !h.isEmpty else { return false }
        let isPrivate = isLocalOrPrivateHost(h)
        if scheme == "http" {
            return isPrivate
        }
        guard scheme == "https" else { return false }
        if isPrivate || isOfficialRelayHost(h) || h.hasSuffix(".trycloudflare.com") {
            return true
        }
        var allowed: [String] = [ticket.host.lowercased()]
        if let lan = ticket.lanHost?.lowercased() { allowed.append(lan) }
        if let ddns = ticket.ddnsHost?.lowercased() { allowed.append(ddns) }
        if let relay = ticket.relayHost?.lowercased() { allowed.append(relay) }
        if let usedHost = URL(string: usedBase)?.host?.lowercased() { allowed.append(usedHost) }
        return allowed.contains(h)
    }

    private static func classifyOuterRelayFailure(statusCode: Int, data: Data) -> (isRelayLayer: Bool, isGatewayOffline: Bool) {
        let snippet = String(data: data.prefix(320), encoding: .utf8)?.lowercased() ?? ""
        switch statusCode {
        case 503:
            if snippet.contains("upstream_not_connected")
                || snippet.contains("antigravity upstream not connected")
                || snippet.contains("language_server") {
                return (false, false)
            }
            return (true, snippet.contains("gateway_offline"))
        case 530:
            return (true, true)
        case 502, 520, 521, 522, 523, 524:
            return (true, false)
        case 429:
            return (snippet.contains("tunnel_busy"), false)
        default:
            return (false, false)
        }
    }

    /// Probes sibling official relay pool nodes when the QR's relay node is unreachable or `gateway_offline`,
    /// returning the first reachable peer whose `/healthz` reports the exact pinned gateway `e2ee_pub`.
    private func discoverPeerRelayForPairing(failedBaseURL: String, expectedPubKeyB64: String?) async -> String? {
        guard let expectedPub = expectedPubKeyB64?.trimmingCharacters(in: .whitespacesAndNewlines),
              let expectedPubBytes = WatchE2EECrypto.decodeBase64Flexible(expectedPub),
              expectedPubBytes.count == 65,
              let failedHost = URL(string: failedBaseURL)?.host?.lowercased(),
              Self.isOfficialRelayHost(failedHost),
              let sid = Self.extractSID(from: failedBaseURL) else {
            return nil
        }

        struct PoolNode: Decodable {
            let host_template: String
        }
        struct PoolManifest: Decodable {
            let nodes: [PoolNode]?
        }

        var templates: [String] = []
        for poolURL in Self.officialRelayPoolURLs {
            var req = URLRequest(url: poolURL)
            req.httpMethod = "GET"
            req.timeoutInterval = 4.0
            do {
                let (data, resp) = try await session.data(for: req)
                guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else { continue }
                let manifest = try JSONDecoder().decode(PoolManifest.self, from: data)
                let parsed = (manifest.nodes ?? []).map(\.host_template).filter { $0.contains("{sid}") }
                if !parsed.isEmpty {
                    templates = parsed
                    break
                }
            } catch {
                continue
            }
        }
        guard !templates.isEmpty else { return nil }

        let peerCandidates: [String] = templates.compactMap { tpl in
            let candidateHost = tpl
                .replacingOccurrences(of: "{sid}", with: sid)
                .trimmingCharacters(in: .whitespacesAndNewlines)
                .lowercased()
            guard !candidateHost.isEmpty,
                  candidateHost != failedHost,
                  Self.isOfficialRelayHost(candidateHost) else {
                return nil
            }
            return "https://\(candidateHost)"
        }
        guard !peerCandidates.isEmpty else { return nil }

        return await withTaskGroup(of: String?.self) { group in
            for base in peerCandidates {
                group.addTask {
                    guard let healthURL = URL(string: "\(base)/healthz") else { return nil }
                    var req = URLRequest(url: healthURL)
                    req.httpMethod = "GET"
                    req.timeoutInterval = 3.5
                    do {
                        let (data, resp) = try await self.session.data(for: req)
                        guard let http = resp as? HTTPURLResponse, http.statusCode == 200,
                              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                              (obj["status"] as? String)?.lowercased() == "ok",
                              let remotePub = obj["e2ee_pub"] as? String,
                              let remoteBytes = WatchE2EECrypto.decodeBase64Flexible(remotePub),
                              remoteBytes == expectedPubBytes else {
                            return nil
                        }
                        return base
                    } catch {
                        return nil
                    }
                }
            }
            for await found in group {
                if let found {
                    group.cancelAll()
                    return found
                }
            }
            return nil
        }
    }

    // MARK: - Independent Watch ECDH P-256 Pairing

    public func pairIndependently(ticket: WatchPairingTicket) async throws -> WatchGatewayProfile {
        let candidates = ticket.candidateBaseURLs
        guard !candidates.isEmpty else {
            throw WatchGatewayError.invalidEndpoint
        }

        let cleanTicketCFId = Self.sanitizeCFHeaderValue(ticket.cfAccessClientId)
        let cleanTicketCFSec = Self.sanitizeCFHeaderValue(ticket.cfAccessClientSecret)
        let ticketCFOrigin: String? = {
            guard cleanTicketCFId != nil, cleanTicketCFSec != nil else { return nil }
            let primaryStr = WatchPairingTicket.formatURL(host: ticket.host, port: ticket.port, ssl: ticket.ssl)
            return URL(string: primaryStr).flatMap { Self.normalizedCustomCFOrigin(for: $0) }
        }()

        let watchName = await MainActor.run { WKInterfaceDevice.current().name }
        let deviceKey = "watch-\(UUID().uuidString.prefix(12).lowercased())"

        struct PairReqBody: Encodable {
            let pairing_code: String
            let device_name: String
            let platform: String
            let device_key: String
            let e2ee_pub: String
        }

        struct PairEndpointResp: Decodable {
            let type: String
            let url: String
        }

        struct PairRespBody: Decodable {
            let device_id: String
            let device_token: String
            let endpoints: [PairEndpointResp]?
            let gateway_id: String?
            let gateway_name: String?
            let platform: String?
            let os: String?
            let e2ee_gateway_pub: String?
            let e2ee_salt: String?
            let relay_cloud_url: String?
        }

        struct OuterRelayError: Error {
            let isGatewayOffline: Bool
            let message: String
        }

        func finalizePairedResponse(
            cand: String,
            useEncryptedPair: Bool,
            activePriv: P256.KeyAgreement.PrivateKey,
            activeClientPub: String,
            httpStatus: Int,
            rawData: Data
        ) throws -> WatchGatewayProfile {
            guard let baseURL = URL(string: cand), let host = baseURL.host else {
                throw WatchGatewayError.invalidEndpoint
            }
            let isPrivate = Self.isLocalOrPrivateHost(host)
            let effectiveStatus: Int
            let payloadData: Data
            if useEncryptedPair, httpStatus == 200, let gwPub = ticket.e2eePubKey {
                let dec = try WatchE2EECrypto.shared.decryptPairResponse(
                    outerData: rawData,
                    privateKey: activePriv,
                    clientPubB64: activeClientPub,
                    gatewayPubB64: gwPub
                )
                effectiveStatus = dec.status
                payloadData = dec.body
            } else {
                if httpStatus != 200 {
                    let relayCheck = Self.classifyOuterRelayFailure(statusCode: httpStatus, data: rawData)
                    if relayCheck.isRelayLayer {
                        let parsedErr = (try? JSONSerialization.jsonObject(with: rawData) as? [String: Any])?["error"] as? String
                        throw OuterRelayError(
                            isGatewayOffline: relayCheck.isGatewayOffline,
                            message: parsedErr ?? "HTTP \(httpStatus)"
                        )
                    }
                }
                effectiveStatus = httpStatus
                payloadData = rawData
            }

            guard effectiveStatus == 200 else {
                let msg = (try? JSONSerialization.jsonObject(with: payloadData) as? [String: Any])?["error"] as? String
                    ?? "HTTP \(effectiveStatus)"
                if effectiveStatus == 400 || effectiveStatus == 401 || effectiveStatus == 403 || effectiveStatus == 429 {
                    // Explicit gateway rejection (invalid/expired code, rate limit, bad request):
                    // stop looping immediately so a subsequent unreachable LAN timeout never masks it.
                    throw WatchGatewayError.pairingRejected(msg)
                }
                throw WatchGatewayError.pairingFailed(msg)
            }

            let decoded = try JSONDecoder().decode(PairRespBody.self, from: payloadData)
            var derivedKeyB64: String? = nil
            if let gwPub = decoded.e2ee_gateway_pub, !gwPub.isEmpty,
               let saltB64 = decoded.e2ee_salt, !saltB64.isEmpty,
               let salt = WatchE2EECrypto.decodeBase64Flexible(saltB64), !salt.isEmpty {
                if useEncryptedPair,
                   let pinnedPub = ticket.e2eePubKey?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !pinnedPub.isEmpty,
                   let pinnedBytes = WatchE2EECrypto.decodeBase64Flexible(pinnedPub),
                   let respBytes = WatchE2EECrypto.decodeBase64Flexible(gwPub),
                   pinnedBytes != respBytes {
                    throw WatchGatewayError.pairingRejected(String(localized: "端到端加密网关公钥不匹配"))
                }
                let shared = try WatchE2EECrypto.sharedSecret(privateKey: activePriv, peerPubB64: gwPub)
                let devKey = WatchE2EECrypto.deriveDeviceKey(sharedSecret: shared, salt: salt, deviceID: decoded.device_id)
                derivedKeyB64 = WatchE2EECrypto.base64URLEncode(devKey)
            }
            if useEncryptedPair && derivedKeyB64 == nil {
                throw WatchGatewayError.pairingRejected(String(localized: "端到端加密密钥派生失败"))
            }

            let candClean = cand.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            var relayClean = ticket.relayHost.map { $0.contains("://") ? $0 : "https://\($0)" }
            var lanClean = ticket.lanHost.map { WatchPairingTicket.formatURL(host: $0, port: ticket.lanPort ?? 58900, ssl: false) }
            var ddnsClean = ticket.ddnsHost.map { $0.contains("://") ? $0 : "https://\($0)" }
            var requiredHosts: [String] = []
            func trackE2EEHostIfNeeded(_ urlStr: String?) {
                guard let h = urlStr.flatMap({ URL(string: $0)?.host?.lowercased() }),
                      !h.isEmpty, !Self.isLocalOrPrivateHost(h),
                      !requiredHosts.contains(h) else { return }
                requiredHosts.append(h)
            }

            if !isPrivate && host.lowercased().hasPrefix("r-") {
                relayClean = candClean
                trackE2EEHostIfNeeded(candClean)
            } else if isPrivate && lanClean == nil {
                lanClean = candClean
            }
            if let r = relayClean { trackE2EEHostIfNeeded(r) }

            if let eps = decoded.endpoints {
                for ep in eps {
                    let cleanEpURL = ep.url.trimmingCharacters(in: CharacterSet(charactersIn: " /"))
                    guard !cleanEpURL.isEmpty,
                          Self.isTrustedAdvertisedEndpoint(cleanEpURL, ticket: ticket, usedBase: candClean) else {
                        continue
                    }
                    switch ep.type.lowercased() {
                    case "lan":
                        lanClean = cleanEpURL
                    case "relay":
                        relayClean = cleanEpURL
                        trackE2EEHostIfNeeded(cleanEpURL)
                    case "ddns":
                        if ddnsClean == nil && cleanEpURL.lowercased().hasPrefix("https://") {
                            ddnsClean = cleanEpURL
                        }
                    case "cloudflare":
                        if relayClean == nil && cleanEpURL.lowercased().hasPrefix("https://") {
                            relayClean = cleanEpURL
                        }
                    case "primary":
                        if let epHost = URL(string: cleanEpURL)?.host {
                            if Self.isLocalOrPrivateHost(epHost) {
                                if lanClean == nil { lanClean = cleanEpURL }
                            } else if epHost.lowercased().hasPrefix("r-") {
                                if relayClean == nil { relayClean = cleanEpURL }
                                trackE2EEHostIfNeeded(cleanEpURL)
                            }
                        }
                    default:
                        break
                    }
                }
            }

            if let dualRelay = decoded.relay_cloud_url?.trimmingCharacters(in: CharacterSet(charactersIn: " /")),
               !dualRelay.isEmpty,
               derivedKeyB64 != nil,
               Self.isTrustedAdvertisedEndpoint(dualRelay, ticket: ticket, usedBase: candClean) {
                relayClean = dualRelay
                trackE2EEHostIfNeeded(dualRelay)
            }

            let profileId = decoded.gateway_id?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
                ? decoded.gateway_id!
                : UUID().uuidString
            let resolvedName = decoded.gateway_name?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
                ? decoded.gateway_name!
                : ticket.hostDisplayName
            let cfOrigin: String? = (cleanTicketCFId != nil && cleanTicketCFSec != nil)
                ? ticketCFOrigin
                : nil

            let profile = WatchGatewayProfile(
                id: profileId,
                gatewayId: decoded.gateway_id,
                displayName: resolvedName,
                deviceId: decoded.device_id,
                primaryURL: candClean,
                lanURL: lanClean,
                relayURL: relayClean,
                ddnsURL: ddnsClean,
                e2eeRequiredHosts: requiredHosts,
                cfAccessOrigin: cfOrigin,
                pairedAt: Date()
            )

            let store = WatchSharedStore.shared
            _ = store.saveSecret(decoded.device_token, key: .deviceToken, profileId: profile.id)
            if let keyB64 = derivedKeyB64 {
                _ = store.saveSecret(keyB64, key: .e2eeKey, profileId: profile.id)
            }
            if cfOrigin != nil, let cfId = cleanTicketCFId, let cfSec = cleanTicketCFSec {
                _ = store.saveSecret(cfId, key: .cfAccessClientId, profileId: profile.id)
                _ = store.saveSecret(cfSec, key: .cfAccessClientSecret, profileId: profile.id)
            }

            var (_, existing) = store.loadProfiles()
            existing.removeAll { $0.id == profile.id }
            existing.insert(profile, at: 0)
            store.saveProfiles(activeId: profile.id, profiles: existing)
            store.saveDemoModeEnabled(false)
            return profile
        }

        func attemptPair(at cand: String) async throws -> WatchGatewayProfile {
            let cleanCand = cand.trimmingCharacters(in: CharacterSet(charactersIn: " /"))
            guard let baseURL = URL(string: cleanCand),
                  baseURL.user == nil,
                  baseURL.password == nil,
                  baseURL.query == nil,
                  baseURL.fragment == nil,
                  let scheme = baseURL.scheme?.lowercased(),
                  (scheme == "https" || scheme == "http"),
                  let host = baseURL.host,
                  !host.isEmpty else {
                throw WatchGatewayError.invalidEndpoint
            }
            let isPrivate = Self.isLocalOrPrivateHost(host)
            if scheme == "http" && !isPrivate {
                throw WatchGatewayError.invalidEndpoint
            }
            let hasE2EEPub = ticket.e2eePubKey?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
            if !isPrivate && (Self.isOfficialRelayHost(host) || host.lowercased().hasPrefix("r-")) && !hasE2EEPub {
                throw WatchGatewayError.pairingRejected(String(localized: "中继配对缺少端到端加密公钥，请刷新二维码重试"))
            }
            let useEncryptedPair = !isPrivate && hasE2EEPub
            let pairPath = useEncryptedPair ? "/api/v1/e2ee/pair" : "/api/v1/auth/pair"
            guard let endpointURL = URL(string: "\(cleanCand)\(pairPath)") else {
                throw WatchGatewayError.invalidEndpoint
            }

            let (ephemPriv, clientPubB64) = WatchE2EECrypto.generateEphemeralKeyPair()
            let reqPayload = PairReqBody(
                pairing_code: ticket.code,
                device_name: watchName.isEmpty ? "Apple Watch" : watchName,
                platform: "watchos",
                device_key: deviceKey,
                e2ee_pub: clientPubB64
            )
            let rawReqBody = try JSONEncoder().encode(reqPayload)

            var req = URLRequest(url: endpointURL)
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.timeoutInterval = isPrivate ? 3.0 : 9.0
            if let cfId = cleanTicketCFId,
               let cfSec = cleanTicketCFSec,
               Self.shouldAttachCFAccess(to: endpointURL, allowedOrigin: ticketCFOrigin) {
                req.setValue(cfId, forHTTPHeaderField: "CF-Access-Client-Id")
                req.setValue(cfSec, forHTTPHeaderField: "CF-Access-Client-Secret")
            }

            var activePriv = ephemPriv
            var activeClientPub = clientPubB64
            if useEncryptedPair, let gwPub = ticket.e2eePubKey {
                let enc = try WatchE2EECrypto.shared.encryptPairRequest(pairBody: rawReqBody, gatewayPubB64: gwPub)
                activePriv = enc.privateKey
                activeClientPub = enc.clientPubB64
                req.httpBody = enc.envelopeBody
            } else {
                req.httpBody = rawReqBody
            }

            let (rawData, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse else {
                throw WatchGatewayError.pairingFailed(String(localized: "无效网络响应"))
            }

            return try finalizePairedResponse(
                cand: cand,
                useEncryptedPair: useEncryptedPair,
                activePriv: activePriv,
                activeClientPub: activeClientPub,
                httpStatus: http.statusCode,
                rawData: rawData
            )
        }

        var lastPublicError: Error? = nil
        var lastLanError: Error? = nil
        var sawGatewayOffline = false
        var attemptedPeerDiscovery = false
        var triedURLs = Set<String>()

        func recordError(_ err: Error, for cand: String) {
            let host = URL(string: cand)?.host ?? ""
            if Self.isLocalOrPrivateHost(host) {
                lastLanError = err
            } else {
                lastPublicError = err
            }
        }

        for cand in candidates {
            let cleanCand = cand.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            guard triedURLs.insert(cleanCand).inserted else { continue }
            let candHost = URL(string: cand)?.host ?? ""

            do {
                return try await attemptPair(at: cand)
            } catch let err as WatchGatewayError {
                if case .pairingRejected = err {
                    throw err
                }
                recordError(err, for: cand)
            } catch let relayErr as OuterRelayError {
                if relayErr.isGatewayOffline {
                    sawGatewayOffline = true
                }
                recordError(
                    relayErr.isGatewayOffline ? WatchGatewayError.gatewayOffline : WatchGatewayError.pairingFailed(relayErr.message),
                    for: cand
                )
                if !attemptedPeerDiscovery && Self.isOfficialRelayHost(candHost) {
                    attemptedPeerDiscovery = true
                    if let peerURL = await discoverPeerRelayForPairing(failedBaseURL: cand, expectedPubKeyB64: ticket.e2eePubKey) {
                        let cleanPeer = peerURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
                        if triedURLs.insert(cleanPeer).inserted {
                            do {
                                return try await attemptPair(at: peerURL)
                            } catch let peerErr as WatchGatewayError {
                                if case .pairingRejected = peerErr { throw peerErr }
                                recordError(peerErr, for: peerURL)
                            } catch let peerRelayErr as OuterRelayError {
                                if peerRelayErr.isGatewayOffline { sawGatewayOffline = true }
                                recordError(
                                    peerRelayErr.isGatewayOffline ? WatchGatewayError.gatewayOffline : WatchGatewayError.pairingFailed(peerRelayErr.message),
                                    for: peerURL
                                )
                            } catch {
                                recordError(error, for: peerURL)
                            }
                        }
                    }
                }
            } catch {
                recordError(error, for: cand)
                if !attemptedPeerDiscovery && Self.isOfficialRelayHost(candHost) {
                    attemptedPeerDiscovery = true
                    if let peerURL = await discoverPeerRelayForPairing(failedBaseURL: cand, expectedPubKeyB64: ticket.e2eePubKey) {
                        let cleanPeer = peerURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
                        if triedURLs.insert(cleanPeer).inserted {
                            do {
                                return try await attemptPair(at: peerURL)
                            } catch let peerErr as WatchGatewayError {
                                if case .pairingRejected = peerErr { throw peerErr }
                                recordError(peerErr, for: peerURL)
                            } catch let peerRelayErr as OuterRelayError {
                                if peerRelayErr.isGatewayOffline { sawGatewayOffline = true }
                                recordError(
                                    peerRelayErr.isGatewayOffline ? WatchGatewayError.gatewayOffline : WatchGatewayError.pairingFailed(peerRelayErr.message),
                                    for: peerURL
                                )
                            } catch {
                                recordError(error, for: peerURL)
                            }
                        }
                    }
                }
            }
        }

        // Zero-knowledge blind ciphertext proxy fallback via paired iPhone:
        // If Watch direct networking timed out / failed (e.g. relay unreachable without iPhone's VPN),
        // encrypt the `/api/v1/e2ee/pair` envelope locally on Watch with Watch's ephemeral P-256 keypair,
        // ask iPhone to forward the opaque ciphertext over iPhone's network stack, and decrypt locally on Watch.
        // iPhone never sees Watch's ephemeral private key, decrypted device_token, or derived E2EE key.
        if let gwPub = ticket.e2eePubKey?.trimmingCharacters(in: .whitespacesAndNewlines),
           !gwPub.isEmpty,
           WCSession.isSupported(),
           WCSession.default.activationState == .activated,
           WCSession.default.isReachable {
            do {
                let (_, innerPubB64) = WatchE2EECrypto.generateEphemeralKeyPair()
                let reqPayload = PairReqBody(
                    pairing_code: ticket.code,
                    device_name: watchName.isEmpty ? "Apple Watch" : watchName,
                    platform: "watchos",
                    device_key: deviceKey,
                    e2ee_pub: innerPubB64
                )
                let rawReqBody = try JSONEncoder().encode(reqPayload)
                let enc = try WatchE2EECrypto.shared.encryptPairRequest(pairBody: rawReqBody, gatewayPubB64: gwPub)
                let proxyRes = try await WatchConnectivityClient.shared.sendBlindPairProxy(
                    candidateURLs: candidates,
                    e2eePubKey: gwPub,
                    envelopeData: enc.envelopeBody,
                    cfAccessOrigin: ticketCFOrigin,
                    cfAccessClientId: cleanTicketCFId,
                    cfAccessClientSecret: cleanTicketCFSec
                )
                return try finalizePairedResponse(
                    cand: proxyRes.usedURL,
                    useEncryptedPair: true,
                    activePriv: enc.privateKey,
                    activeClientPub: enc.clientPubB64,
                    httpStatus: proxyRes.httpStatus,
                    rawData: proxyRes.responseData
                )
            } catch let err as WatchGatewayError {
                if case .pairingRejected = err {
                    throw err
                }
                if case .gatewayOffline = err {
                    sawGatewayOffline = true
                }
            } catch {
                // Keep direct error below if blind proxy also failed.
            }
        }

        if sawGatewayOffline {
            throw WatchGatewayError.gatewayOffline
        }
        if let err = lastPublicError ?? lastLanError {
            throw err
        }
        throw WatchGatewayError.pairingFailed(String(localized: "无法连接主机完成握手"))
    }

    // MARK: - Authenticated E2EE / Direct Transport

    private func send(
        profile: WatchGatewayProfile,
        method: String,
        pathWithQuery: String,
        extraHeaders: [String: String] = [:],
        body: Data? = nil,
        timeout: TimeInterval = 8.0
    ) async throws -> (data: Data, latencyMs: Int, usedURL: URL) {
        let store = WatchSharedStore.shared
        let token = store.readSecret(key: .deviceToken, profileId: profile.id)
        let e2eeKey = store.readSecret(key: .e2eeKey, profileId: profile.id)
            .flatMap { WatchE2EECrypto.decodeBase64Flexible($0) }
            .flatMap { $0.count == 32 ? $0 : nil }
        let cfId = store.readSecret(key: .cfAccessClientId, profileId: profile.id)
        let cfSec = store.readSecret(key: .cfAccessClientSecret, profileId: profile.id)

        let candidates = profile.candidateURLs(preferCellular: true)
        guard !candidates.isEmpty else { throw WatchGatewayError.invalidEndpoint }

        var headers = extraHeaders
        if let token, !token.isEmpty {
            headers["Authorization"] = "Bearer \(token)"
            headers["x-device-token"] = token
        }

        var lastError: Error = WatchGatewayError.invalidEndpoint

        for baseURL in candidates {
            guard baseURL.user == nil,
                  baseURL.password == nil,
                  let scheme = baseURL.scheme?.lowercased(),
                  (scheme == "https" || scheme == "http"),
                  let host = baseURL.host,
                  !host.isEmpty else { continue }
            let isPrivate = Self.isLocalOrPrivateHost(host)
            if scheme == "http" && !isPrivate {
                lastError = WatchGatewayError.invalidEndpoint
                continue
            }
            let requiresE2EE = (scheme == "https") && !isPrivate &&
                (host.lowercased().hasPrefix("r-") || profile.e2eeRequiredHosts.contains(host.lowercased()))
            let start = Date()

            do {
                if requiresE2EE {
                    guard let key = e2eeKey else {
                        lastError = WatchE2EEError.invalidKey
                        continue
                    }
                    let rpcURL = baseURL.appendingPathComponent("api/v1/e2ee/rpc")
                    for attempt in 0..<2 {
                        let sealed = try WatchE2EECrypto.shared.sealRPC(
                            method: method,
                            pathWithQuery: pathWithQuery,
                            headers: headers,
                            body: body,
                            host: host,
                            deviceID: profile.deviceId,
                            key: key
                        )
                        var req = URLRequest(url: rpcURL)
                        req.httpMethod = "POST"
                        req.timeoutInterval = timeout
                        req.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
                        req.setValue(profile.deviceId, forHTTPHeaderField: WatchE2EECrypto.deviceHeader)
                        req.setValue(WatchE2EECrypto.supportedEncValue, forHTTPHeaderField: WatchE2EECrypto.acceptEncHeader)
                        if let cleanCfId = Self.sanitizeCFHeaderValue(cfId),
                           let cleanCfSec = Self.sanitizeCFHeaderValue(cfSec),
                           Self.shouldAttachCFAccess(to: rpcURL, allowedOrigin: profile.cfAccessOrigin) {
                            req.setValue(cleanCfId, forHTTPHeaderField: "CF-Access-Client-Id")
                            req.setValue(cleanCfSec, forHTTPHeaderField: "CF-Access-Client-Secret")
                        }
                        req.httpBody = sealed

                        let (respData, resp) = try await session.data(for: req)
                        guard let http = resp as? HTTPURLResponse else { continue }
                        if attempt == 0, let serverTs = WatchE2EECrypto.parseClockSkewServerTsMs(statusCode: http.statusCode, data: respData) {
                            WatchE2EECrypto.shared.recordClockSkew(host: host, serverTsMs: serverTs)
                            continue
                        }
                        guard http.statusCode == 200 else {
                            throw WatchGatewayError.serverError(http.statusCode, String(data: respData, encoding: .utf8) ?? "")
                        }
                        let opened = try WatchE2EECrypto.shared.openRPCResponse(encData: respData, deviceID: profile.deviceId, key: key)
                        guard (200...299).contains(opened.status) else {
                            throw WatchGatewayError.serverError(opened.status, String(data: opened.body, encoding: .utf8) ?? "")
                        }
                        let ms = max(1, Int(Date().timeIntervalSince(start) * 1000))
                        return (opened.body, ms, baseURL)
                    }
                } else {
                    let cleanPath = pathWithQuery.hasPrefix("/") ? String(pathWithQuery.dropFirst()) : pathWithQuery
                    guard let fullURL = URL(string: cleanPath, relativeTo: baseURL) else { continue }
                    var req = URLRequest(url: fullURL)
                    req.httpMethod = method
                    req.timeoutInterval = isPrivate ? min(timeout, 3.0) : timeout
                    for (k, v) in headers { req.setValue(v, forHTTPHeaderField: k) }
                    if let cleanCfId = Self.sanitizeCFHeaderValue(cfId),
                       let cleanCfSec = Self.sanitizeCFHeaderValue(cfSec),
                       Self.shouldAttachCFAccess(to: fullURL, allowedOrigin: profile.cfAccessOrigin) {
                        req.setValue(cleanCfId, forHTTPHeaderField: "CF-Access-Client-Id")
                        req.setValue(cleanCfSec, forHTTPHeaderField: "CF-Access-Client-Secret")
                    }
                    req.httpBody = body

                    let (respData, resp) = try await session.data(for: req)
                    guard let http = resp as? HTTPURLResponse else { continue }
                    guard (200...299).contains(http.statusCode) else {
                        throw WatchGatewayError.serverError(http.statusCode, String(data: respData, encoding: .utf8) ?? "")
                    }
                    let ms = max(1, Int(Date().timeIntervalSince(start) * 1000))
                    return (respData, ms, baseURL)
                }
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    // MARK: - High-Level Gateway Operations

    public func fetchDashboard(profile: WatchGatewayProfile, connectionLabel: String) async throws -> WatchDashboardSnapshot {
        async let convTask = fetchConversations(profile: profile)
        async let quotaTask = fetchQuotaSummary(profile: profile)

        let (conversations, latencyMs) = try await convTask
        let quota = try? await quotaTask

        let snapshot = WatchDashboardSnapshot(
            hostName: profile.displayName,
            connectionLabel: connectionLabel,
            latencyMs: latencyMs,
            isOnline: true,
            geminiShort: quota?.geminiShort ?? WatchQuotaBucket(remainingPercent: 100, resetText: "--", pacePosition: 0.5),
            geminiWeeklyPercent: quota?.geminiWeekly ?? 100,
            claudeShort: quota?.claudeShort ?? WatchQuotaBucket(remainingPercent: 100, resetText: "--", pacePosition: 0.5),
            claudeWeeklyPercent: quota?.claudeWeekly ?? 100,
            conversations: conversations,
            syncedAt: Date()
        )
        WatchSharedStore.shared.saveSnapshot(snapshot, reloadWidgets: true)
        return snapshot
    }

    public func fetchConversations(profile: WatchGatewayProfile) async throws -> ([WatchConversationSummary], Int) {
        let (data, latencyMs, _) = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
            extraHeaders: [
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1",
                "X-Exclude-Archived": "1"
            ],
            body: Data("{}".utf8)
        )
        let parsed = Self.decodeConversationList(from: data)
        return (parsed, latencyMs)
    }

    public func fetchConversationDetail(profile: WatchGatewayProfile, cascadeId: String) async throws -> WatchConversationDetail {
        let encodedId = Self.encodeQueryValue(cascadeId)
        let (data, _, _) = try await send(
            profile: profile,
            method: "GET",
            pathWithQuery: "/gateway/cascade/messages?cascadeId=\(encodedId)&limit=8"
        )
        return Self.decodeConversationDetail(cascadeId: cascadeId, from: data)
    }

    public func submitInteraction(
        profile: WatchGatewayProfile,
        cascadeId: String,
        interaction: WatchPendingInteraction,
        allow: Bool,
        writeInResponse: String = ""
    ) async throws {
        let chosenOpt: WatchInteractionOption?
        if !writeInResponse.isEmpty {
            chosenOpt = nil
        } else if allow {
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
            "optionId": !writeInResponse.isEmpty ? "__write_in__" : (chosenOpt?.id ?? (allow ? (interaction.defaultOptionId ?? "1") : "")),
            "scope": chosenOpt?.scope ?? 1,
            "allow": allow,
            "writeInResponse": writeInResponse,
            "skipped": !allow && chosenOpt == nil && writeInResponse.isEmpty
        ]
        if let target = interaction.target { payload["target"] = target }
        if !writeInResponse.isEmpty && interaction.isSingleQuestion {
            payload["questionResponses"] = [[
                "questionIndex": 0,
                "selectedOptionIds": [] as [String],
                "writeInResponse": writeInResponse,
                "skipped": false
            ]]
        }

        let body = try JSONSerialization.data(withJSONObject: payload)
        _ = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/gateway/cascade/interaction",
            extraHeaders: [
                "Content-Type": "application/json",
                "X-Mgy-Interaction-Source": allow ? "watchos_approve" : "watchos_reject"
            ],
            body: body
        )
    }

    public func proceedArtifact(profile: WatchGatewayProfile, cascadeId: String, artifactUri: String?, model: String?) async throws {
        var payload: [String: Any] = [
            "cascadeId": cascadeId,
            "artifactUri": (artifactUri?.isEmpty == false) ? artifactUri! : "implementation_plan.md"
        ]
        if let model, !model.isEmpty { payload["model"] = model }
        let body = try JSONSerialization.data(withJSONObject: payload)
        _ = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/gateway/cascade/proceed",
            extraHeaders: ["Content-Type": "application/json"],
            body: body
        )
    }

    public func cancelTask(profile: WatchGatewayProfile, cascadeId: String) async throws {
        let body = try JSONSerialization.data(withJSONObject: [
            "cascadeId": cascadeId,
            "killBackgroundTasks": true
        ])
        _ = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/CancelCascadeInvocation",
            extraHeaders: [
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1"
            ],
            body: body
        )
    }

    public func sendMessage(
        profile: WatchGatewayProfile,
        cascadeId: String,
        text: String,
        model: String? = nil,
        cascadeConfigRaw: String? = nil
    ) async throws {
        var payload: [String: Any] = [
            "cascadeId": cascadeId,
            "text": text
        ]
        if let model, !model.isEmpty { payload["model"] = model }
        if let cfg = cascadeConfigRaw, !cfg.isEmpty { payload["cascadeConfigRaw"] = cfg }
        let body = try JSONSerialization.data(withJSONObject: payload)
        var hdrs: [String: String] = [
            "Content-Type": "application/json",
            "Connect-Protocol-Version": "1",
            "X-Client-Message-Id": "watch-\(UUID().uuidString.lowercased())"
        ]
        if let model, !model.isEmpty { hdrs["X-Antigravity-Model"] = model }
        _ = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
            extraHeaders: hdrs,
            body: body,
            timeout: 15.0
        )
    }

    public func createCascade(profile: WatchGatewayProfile, workspaceUri: String, prompt: String) async throws -> String {
        let body = try JSONSerialization.data(withJSONObject: [
            "workspaceUri": workspaceUri,
            "prompt": prompt
        ])
        let (data, _, _) = try await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/gateway/cascade/new",
            extraHeaders: [
                "Content-Type": "application/json",
                "X-Client-Message-Id": "watch-\(UUID().uuidString.lowercased())"
            ],
            body: body,
            timeout: 15.0
        )
        let obj = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        guard let cid = obj["cascadeId"] as? String, !cid.isEmpty else {
            throw WatchGatewayError.serverError(500, (obj["error"] as? String) ?? "Failed to create session")
        }
        return cid
    }

    public func fetchWorkspaces(profile: WatchGatewayProfile) async throws -> [WatchWorkspaceItem] {
        let (data, _, _) = try await send(
            profile: profile,
            method: "GET",
            pathWithQuery: "/gateway/projects"
        )
        guard let arr = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else { return [] }
        return arr.compactMap { item in
            let uri = (item["uri"] as? String) ?? (item["path"] as? String) ?? ""
            guard !uri.isEmpty else { return nil }
            let rawName = (item["name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            let fallbackName = URL(string: uri)?.lastPathComponent ?? uri
            return WatchWorkspaceItem(
                id: uri,
                name: (rawName?.isEmpty == false) ? rawName! : fallbackName,
                uri: uri,
                hostName: profile.displayName
            )
        }
    }

    public func registerWatchAPNsToken(
        profile: WatchGatewayProfile,
        tokenHex: String,
        apnsEnv: String,
        notificationsEnabled: Bool
    ) async {
        let payload: [String: Any] = [
            "platform": "watchos",
            "token_type": "alert",
            "token": tokenHex,
            "apns_env": apnsEnv,
            "device_id": profile.deviceId,
            "notifications_enabled": notificationsEnabled,
            "live_activities_enabled": false,
            "lang": Locale.preferredLanguages.first ?? "zh-Hans",
            "gateway_label": profile.displayName
        ]
        guard let body = try? JSONSerialization.data(withJSONObject: payload) else { return }
        _ = try? await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/api/v1/device/push-token",
            extraHeaders: ["Content-Type": "application/json"],
            body: body,
            timeout: 6.0
        )
    }

    public func unpair(profile: WatchGatewayProfile) async {
        let body = (try? JSONSerialization.data(withJSONObject: ["device_id": profile.deviceId])) ?? Data("{}".utf8)
        let encodedDeviceId = Self.encodeQueryValue(profile.deviceId)
        _ = try? await send(
            profile: profile,
            method: "DELETE",
            pathWithQuery: "/api/v1/device/push-token?device_id=\(encodedDeviceId)",
            timeout: 4.0
        )
        _ = try? await send(
            profile: profile,
            method: "POST",
            pathWithQuery: "/api/v1/auth/unpair",
            extraHeaders: ["Content-Type": "application/json"],
            body: body,
            timeout: 4.0
        )
        WatchSharedStore.shared.clearSecrets(profileId: profile.id)
    }

    // MARK: - Quota & Response Decoders

    private struct QuotaSummary {
        let geminiShort: WatchQuotaBucket
        let geminiWeekly: Int
        let claudeShort: WatchQuotaBucket
        let claudeWeekly: Int
    }

    private func fetchQuotaSummary(profile: WatchGatewayProfile) async throws -> QuotaSummary {
        let (data, _, _) = try await send(
            profile: profile,
            method: "GET",
            pathWithQuery: "/api/v1/cockpit/quotas"
        )
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw WatchGatewayError.serverError(500, "Invalid quota payload")
        }

        let accounts = (root["accounts"] as? [[String: Any]]) ?? []
        let active = accounts.first(where: { ($0["is_current"] as? Bool) == true }) ?? accounts.first ?? root
        let models = (active["models"] as? [[String: Any]]) ?? (root["models"] as? [[String: Any]]) ?? []

        func extractBucket(isClaude: Bool) -> (WatchQuotaBucket, Int) {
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
                    if !foundShort || pct < shortPct { shortPct = pct; shortReset = resetStr; foundShort = true }
                }
            }
            if !foundWeekly { weeklyPct = shortPct }
            return (WatchQuotaBucket(remainingPercent: shortPct, resetText: shortReset, pacePosition: 0.78), Int(weeklyPct.rounded()))
        }

        let (gShort, gWeek) = extractBucket(isClaude: false)
        let (cShort, cWeek) = extractBucket(isClaude: true)
        return QuotaSummary(geminiShort: gShort, geminiWeekly: gWeek, claudeShort: cShort, claudeWeekly: cWeek)
    }

    private static func parseISODate(_ raw: String) -> Date? {
        guard !raw.isEmpty else { return nil }
        isoFormatterLock.lock()
        defer { isoFormatterLock.unlock() }
        return isoFractionalFormatter.date(from: raw) ?? isoBasicFormatter.date(from: raw)
    }

    private static func decodeConversationList(from data: Data) -> [WatchConversationSummary] {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let summaries = root["trajectorySummaries"] as? [String: [String: Any]] else {
            return []
        }

        var out: [WatchConversationSummary] = []
        for (id, s) in summaries {
            if (s["isSubagent"] as? Bool) == true { continue }
            let ann = s["annotations"] as? [String: Any]
            let title = ((ann?["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).nonEmpty)
                ?? ((s["summary"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).nonEmpty)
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
            let activeCmd = s["activeTaskCommand"] as? String
            let risk = ((s["pendingRiskLevel"] as? String) ?? "").lowercased() == "high"
            let pendingSummary = s["pendingSummary"] as? String
            let pendingCmd = s["pendingCommand"] as? String

            let dateStr = (s["lastModifiedTime"] as? String) ?? (s["createdTime"] as? String) ?? ""
            let updated = parseISODate(dateStr) ?? Date.distantPast

            out.append(WatchConversationSummary(
                id: id,
                title: title,
                status: status,
                stepCount: stepCount,
                hasPendingAction: needsAction,
                isHighRisk: risk,
                pendingSummary: pendingSummary,
                pendingCommand: pendingCmd,
                runningTaskCount: runningTaskCount,
                activeTaskCommand: activeCmd,
                lastUpdated: updated
            ))
        }
        return out.sorted { a, b in
            if a.hasPendingAction != b.hasPendingAction { return a.hasPendingAction }
            if a.isRunning != b.isRunning { return a.isRunning }
            return a.lastUpdated > b.lastUpdated
        }
    }

    private static func decodeConversationDetail(cascadeId: String, from data: Data) -> WatchConversationDetail {
        let root = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        let title = ((root["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).nonEmpty) ?? String(localized: "当前对话")
        let rawStatus = ((root["status"] as? String) ?? "COMPLETED").uppercased()
        let totalSteps = (root["totalSteps"] as? Int) ?? 0
        let durationStr = (root["duration"] as? String) ?? "00:00"
        let canProceed = (root["canProceed"] as? Bool) ?? false
        let proceedUri = root["proceedArtifactUri"] as? String
        let activeModel = root["activeModel"] as? String
        let cascadeConfigRaw = root["cascadeConfigRaw"] as? String

        var pending: WatchPendingInteraction? = nil
        if let pi = root["pendingInteraction"] as? [String: Any] {
            let preview = pi["approvalPreview"] as? [String: Any]
            let rawOpts = (pi["options"] as? [[String: Any]]) ?? []
            let opts: [WatchInteractionOption] = rawOpts.compactMap { o in
                guard let oid = o["id"] as? String else { return nil }
                return WatchInteractionOption(
                    id: oid,
                    label: (o["label"] as? String) ?? oid,
                    scope: o["scope"] as? Int,
                    isDeny: o["isDeny"] as? Bool
                )
            }
            let questions = (pi["questions"] as? [[String: Any]]) ?? []
            let kind = (pi["type"] as? String) ?? "permission"
            let cmdOrTarget = ((preview?["command"] as? String)?.nonEmpty)
                ?? ((pi["target"] as? String)?.nonEmpty)
                ?? ((pi["description"] as? String)?.nonEmpty)
                ?? ((pi["title"] as? String)?.nonEmpty)
                ?? ""
            pending = WatchPendingInteraction(
                trajectoryId: (pi["trajectoryId"] as? String) ?? "",
                stepIndex: (pi["stepIndex"] as? Int) ?? 0,
                type: kind,
                title: ((pi["title"] as? String)?.nonEmpty) ?? String(localized: "需要确认"),
                commandOrTarget: cmdOrTarget,
                riskLevel: (preview?["riskLevel"] as? String) ?? (pi["riskLevel"] as? String),
                defaultOptionId: pi["defaultOptionId"] as? String,
                options: opts,
                target: pi["target"] as? String,
                isSingleQuestion: kind.lowercased() == "ask_question" && questions.count <= 1
            )
        }

        let msgs = (root["messages"] as? [[String: Any]]) ?? []
        let latestAgentText = msgs.last(where: { (($0["type"] as? String) ?? "").lowercased() != "user" })
            .flatMap { ($0["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) } ?? ""

        var steps: [WatchStepItem] = []
        if let runningTasks = root["runningTasks"] as? [[String: Any]] {
            for (idx, t) in runningTasks.prefix(3).enumerated() {
                let cmd = ((t["command"] as? String)?.nonEmpty) ?? ((t["title"] as? String)?.nonEmpty) ?? String(localized: "后台任务")
                let isWaiting = (t["isWaiting"] as? Bool) ?? false
                steps.append(WatchStepItem(id: "task-\(idx)", kind: isWaiting ? "queued" : "running", text: cmd))
            }
        }
        if steps.isEmpty {
            let tail = Array(msgs.suffix(3))
            for (idx, m) in tail.enumerated() {
                let txt = ((m["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines).nonEmpty)
                    ?? ((m["toolNames"] as? [String])?.first)
                    ?? String(localized: "执行步骤")
                steps.append(WatchStepItem(id: "msg-\(idx)", kind: idx == tail.count - 1 && rawStatus.contains("RUNNING") ? "running" : "done", text: String(txt.prefix(48))))
            }
        }

        let normStatus: String = pending != nil ? "WAITING_APPROVAL" : (rawStatus.contains("RUNNING") ? "RUNNING" : "COMPLETED")
        return WatchConversationDetail(
            cascadeId: cascadeId,
            title: title,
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
    nonisolated var nonEmpty: String? {
        let t = trimmingCharacters(in: .whitespacesAndNewlines)
        return t.isEmpty ? nil : t
    }
}
