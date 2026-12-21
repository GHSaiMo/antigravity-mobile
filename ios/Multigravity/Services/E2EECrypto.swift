import Compression
import CryptoKit
import Foundation
import os
import Security

public enum E2EEError: Error, LocalizedError, Sendable {
    case missingCredentials
    case invalidKey
    case invalidPublicKey
    case encryptionFailed
    case decryptionFailed
    case invalidEnvelope

    public var errorDescription: String? {
        switch self {
        case .missingCredentials: return "E2EE credentials missing"
        case .invalidKey: return "Invalid E2EE AES-256 key"
        case .invalidPublicKey: return "Invalid peer P-256 public key"
        case .encryptionFailed: return "E2EE encryption failed"
        case .decryptionFailed: return "E2EE decryption failed"
        case .invalidEnvelope: return "Invalid E2EE response envelope"
        }
    }
}

/// Zero-knowledge end-to-end encryption (mgy-e2ee-v1) matching Go `internal/e2ee`:
/// ECDH P-256 (65B uncompressed SEC1) + single-block RFC 5869 HKDF-SHA256 + AES-256-GCM.
public nonisolated final class E2EECrypto: Sendable {
    public static let shared = E2EECrypto()

    public static let deviceHeader = "X-Mgy-E2EE-Device"
    public static let acceptEncHeader = "X-Mgy-E2EE-Enc"
    public static let capsHeader = "X-Mgy-E2EE-Caps"
    public static let binaryRequestCap = "req-bin2"
    public static let replayV1Cap = "replay-v1"
    public static let wsSeq1Cap = "ws-seq1"
    public static let supportedEncValue = "bin2,flate"
    private static let pairSalt = Data("mgy-e2ee-pair-v1".utf8)

    private let e2eeRequiredHostsLock = OSAllocatedUnfairLock(initialState: Set<String>())
    private let binaryRequestHostsLock = OSAllocatedUnfairLock(initialState: Set<String>())
    private let wsSeqHostsLock = OSAllocatedUnfairLock(initialState: Set<String>())
    private let clockOffsetsLock = OSAllocatedUnfairLock(initialState: [String: Int64]())
    private let decryptRateLimitUntilLock = OSAllocatedUnfairLock(initialState: [String: Date]())
    private let upgradeInFlightLock = OSAllocatedUnfairLock(initialState: false)
    private let lastUpgradeAttemptLock = OSAllocatedUnfairLock(initialState: Date.distantPast)

    private init() {}

    // MARK: - Keychain State

    public var currentDeviceID: String? {
        guard let id = KeychainHelper.shared.read(key: .deviceID)?.trimmingCharacters(in: .whitespacesAndNewlines),
              !id.isEmpty else {
            return nil
        }
        return id
    }

    public var currentDeviceKeyB64: String? {
        guard let b64 = KeychainHelper.shared.read(key: .e2eeKey)?.trimmingCharacters(in: .whitespacesAndNewlines),
              !b64.isEmpty else {
            return nil
        }
        return b64
    }

    public var currentDeviceKey: Data? {
        guard let b64 = currentDeviceKeyB64,
              let raw = Self.decodeBase64Flexible(b64),
              raw.count == 32 else {
            return nil
        }
        return raw
    }

    public var isReady: Bool {
        currentDeviceID != nil && currentDeviceKey != nil
    }

    public func saveDeviceKey(_ key: Data, profileId: String? = nil) {
        guard key.count == 32 else { return }
        let encoded = Self.base64URLEncode(key)
        if let profileId, !profileId.isEmpty {
            KeychainHelper.shared.save(key: .e2eeKey, value: encoded, profileId: profileId)
        } else {
            KeychainHelper.shared.save(key: .e2eeKey, value: encoded)
        }
        clearDecryptRateLimits()
    }

    public func markHostRequiresE2EE(_ host: String) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return }
        e2eeRequiredHostsLock.withLock { _ = $0.insert(clean) }
    }

    public func snapshotRequiredHosts() -> [String] {
        e2eeRequiredHostsLock.withLock { Array($0).sorted() }
    }

    /// Resets per-gateway host capability caches when switching active gateway profiles.
    public func resetForGatewaySwitch(requiredHosts: [String]) {
        let cleaned = Set(requiredHosts.map { NetworkTransport.extractHost(from: $0) }.filter { !$0.isEmpty })
        e2eeRequiredHostsLock.withLock { $0 = cleaned }
        binaryRequestHostsLock.withLock { $0.removeAll() }
        wsSeqHostsLock.withLock { $0.removeAll() }
        clockOffsetsLock.withLock { $0.removeAll() }
        decryptRateLimitUntilLock.withLock { $0.removeAll() }
        lastUpgradeAttemptLock.withLock { $0 = .distantPast }
    }

    public func markHostSupportsBinaryRequest(_ host: String) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return }
        binaryRequestHostsLock.withLock { _ = $0.insert(clean) }
    }

    public func clearHostBinaryRequestSupport(_ host: String) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return }
        binaryRequestHostsLock.withLock { _ = $0.remove(clean) }
    }

    public func supportsBinaryRequest(host: String) -> Bool {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return false }
        return binaryRequestHostsLock.withLock { $0.contains(clean) }
    }

    public func markHostSupportsWSSeq(_ host: String) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return }
        wsSeqHostsLock.withLock { _ = $0.insert(clean) }
    }

    public func clearHostWSSeqSupport(_ host: String) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return }
        wsSeqHostsLock.withLock { _ = $0.remove(clean) }
    }

    public func supportsWSSeq(host: String) -> Bool {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return false }
        return wsSeqHostsLock.withLock { $0.contains(clean) }
    }

    /// Passively discovers optional gateway E2EE capabilities (e.g. `req-bin2`, `ws-seq1`) from outer HTTP responses.
    public func observeServerCapabilities(from response: HTTPURLResponse, url: URL?) {
        guard let rawCaps = response.value(forHTTPHeaderField: Self.capsHeader), !rawCaps.isEmpty else {
            return
        }
        guard let host = (url ?? response.url)?.host, !host.isEmpty else {
            return
        }
        let tokens = rawCaps.split(separator: ",").map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
        if tokens.contains(Self.binaryRequestCap) {
            markHostSupportsBinaryRequest(host)
        }
        if tokens.contains(Self.wsSeq1Cap) {
            markHostSupportsWSSeq(host)
        }
    }

    public func adjustedTimestampMs(forHost host: String) -> Int64 {
        let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty else { return nowMs }
        let offset = clockOffsetsLock.withLock { $0[clean] ?? 0 }
        return nowMs + offset
    }

    public func recordClockSkew(host: String, serverTsMs: Int64) {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty, serverTsMs > 0 else { return }
        let localMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        clockOffsetsLock.withLock { $0[clean] = serverTsMs - localMs }
    }

    public static func generateRequestID() -> String {
        var bytes = [UInt8](repeating: 0, count: 16)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        if status == errSecSuccess {
            return bytes.map { String(format: "%02x", $0) }.joined()
        }
        return UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    }

    public static func parseClockSkewServerTimestamp(statusCode: Int, data: Data) -> Int64? {
        guard statusCode == 401,
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let errCode = obj["error"] as? String,
              errCode == "e2ee_replay_clock_skew" else {
            return nil
        }
        if let ts = obj["server_ts_ms"] as? Int64 { return ts }
        if let ts = obj["server_ts_ms"] as? Int { return Int64(ts) }
        if let ts = obj["server_ts_ms"] as? Double { return Int64(ts) }
        return nil
    }

    public static func isReplayDetectedError(statusCode: Int, data: Data) -> Bool {
        guard statusCode == 409,
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let errCode = obj["error"] as? String else {
            return false
        }
        return errCode == "e2ee_replay_detected"
    }

    private static let wsE2EEAuthCloseReasons: Set<String> = [
        "e2ee_open_decrypt_failed",
        "e2ee_decrypt_failed",
        "device_revoked",
        "devices_cleared",
        "invalid_auth",
        "missing_auth"
    ]

    public static func isWebSocketE2EEAuthClose(closeCode: Int, reason: String?) -> Bool {
        if closeCode == 4001 || closeCode == 4003 {
            return true
        }
        guard closeCode == 1008, let reason else {
            return false
        }
        let normalized = reason.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return !normalized.isEmpty && wsE2EEAuthCloseReasons.contains(normalized)
    }

    public static func parseRetryAfterSeconds(from response: HTTPURLResponse?, defaultSeconds: Int = 60) -> Int {
        let raw = response?.value(forHTTPHeaderField: "Retry-After")?.trimmingCharacters(in: .whitespacesAndNewlines)
        let parsed = raw.flatMap { Int($0) }
        let effective = (parsed != nil && parsed! > 0) ? parsed! : defaultSeconds
        return min(max(effective, 1), 120)
    }

    public static func isDecryptRateLimitedResponse(
        statusCode: Int,
        response: HTTPURLResponse?,
        data: Data?
    ) -> Bool {
        guard statusCode == 429 else { return false }
        if let hdr = response?.value(forHTTPHeaderField: "X-Mgy-Error")?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
           hdr == "e2ee_decrypt_rate_limited" {
            return true
        }
        if let data, !data.isEmpty,
           let snippet = String(data: data.prefix(512), encoding: .utf8)?.lowercased(),
           snippet.contains("e2ee_decrypt_rate_limited") {
            return true
        }
        return false
    }

    private static func decryptRateLimitKey(host: String, deviceID: String) -> String {
        let cleanHost = NetworkTransport.extractHost(from: host)
        let cleanDev = deviceID.trimmingCharacters(in: .whitespacesAndNewlines)
        return "\(cleanHost)|\(cleanDev)"
    }

    @discardableResult
    public func recordDecryptRateLimit(
        host: String,
        deviceID: String,
        retryAfterSeconds: Int,
        now: Date = Date()
    ) -> Int {
        let clamped = min(max(retryAfterSeconds, 1), 120)
        let key = Self.decryptRateLimitKey(host: host, deviceID: deviceID)
        guard key != "|" else { return clamped }
        let until = now.addingTimeInterval(TimeInterval(clamped))
        decryptRateLimitUntilLock.withLock { map in
            if let existing = map[key], existing > until {
                return
            }
            map[key] = until
        }
        return clamped
    }

    public func remainingDecryptRateLimit(
        host: String,
        deviceID: String,
        now: Date = Date()
    ) -> TimeInterval {
        let key = Self.decryptRateLimitKey(host: host, deviceID: deviceID)
        return decryptRateLimitUntilLock.withLock { map in
            guard let until = map[key] else { return 0 }
            let rem = until.timeIntervalSince(now)
            if rem <= 0 {
                map.removeValue(forKey: key)
                return 0
            }
            return rem
        }
    }

    public func clearDecryptRateLimits() {
        decryptRateLimitUntilLock.withLock { $0.removeAll() }
    }

    public func makeSyntheticDecryptRateLimitResponse(url: URL, remainingSeconds: TimeInterval) -> (Data, HTTPURLResponse) {
        let retryAfter = min(max(Int(ceil(remainingSeconds)), 1), 120)
        let data = Data("{\"error\":\"e2ee_decrypt_rate_limited\"}".utf8)
        let headers: [String: String] = [
            "Content-Type": "application/json; charset=utf-8",
            "Cache-Control": "no-store",
            "X-Mgy-Error": "e2ee_decrypt_rate_limited",
            "Retry-After": "\(retryAfter)"
        ]
        let resp = HTTPURLResponse(
            url: url,
            statusCode: 429,
            httpVersion: "HTTP/1.1",
            headerFields: headers
        ) ?? HTTPURLResponse(url: url, statusCode: 429, httpVersion: nil, headerFields: nil)!
        return (data, resp)
    }

    public func isRelayHost(_ host: String) -> Bool {
        let clean = NetworkTransport.extractHost(from: host)
        guard !clean.isEmpty, !NetworkTransport.isLocalOrPrivateHost(clean) else {
            return false
        }
        if clean.hasPrefix("r-") {
            return true
        }
        return e2eeRequiredHostsLock.withLock { $0.contains(clean) }
    }

    /// Returns true if an outgoing request to `url` targets a relay / E2EE-enforced host on a
    /// non-exempt path, independent of whether local E2EE credentials are currently readable.
    /// Callers must fail closed when `requiresEncryption(url:)` is true and `isReady` is false.
    public func requiresEncryption(url: URL?) -> Bool {
        guard let url,
              let scheme = url.scheme?.lowercased(),
              (scheme == "https" || scheme == "wss"),
              let host = url.host,
              !host.isEmpty else {
            return false
        }
        let rawPath = url.path
        let stdPath = url.standardized.path
        let encodedPath = URLComponents(url: url, resolvingAgainstBaseURL: true)?.percentEncodedPath.lowercased() ?? ""
        let hasTraversal = rawPath.split(separator: "/").contains("..")
            || rawPath.split(separator: "/").contains(".")
            || encodedPath.contains("%2e")
            || encodedPath.contains("%2f")
            || encodedPath.contains("%5c")
        if !hasTraversal && (stdPath == "/healthz" || stdPath == "/readyz" || stdPath.hasPrefix("/api/v1/e2ee/")) {
            return false
        }
        return isRelayHost(host)
    }

    /// Returns true if an outgoing request to `url` should be wrapped inside the E2EE transport channel.
    public func shouldEncrypt(url: URL?) -> Bool {
        isReady && requiresEncryption(url: url)
    }

    // MARK: - Cryptographic Primitives (Byte-for-Byte Identical to Go internal/e2ee)

    public static func base64URLEncode(_ data: Data) -> String {
        data.base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    public static func decodeBase64Flexible(_ raw: String) -> Data? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        guard !s.isEmpty else { return nil }
        let rem = s.count % 4
        if rem > 0 {
            s += String(repeating: "=", count: 4 - rem)
        }
        return Data(base64Encoded: s)
    }

    public static func generateEphemeralKeyPair() -> (privateKey: P256.KeyAgreement.PrivateKey, publicKeyB64: String) {
        let priv = P256.KeyAgreement.PrivateKey()
        let rawPub = priv.publicKey.x963Representation // 65-byte uncompressed SEC1 (0x04 || X || Y)
        return (priv, base64URLEncode(rawPub))
    }

    public static func sharedSecret(privateKey: P256.KeyAgreement.PrivateKey, peerPubB64: String) throws -> Data {
        guard let rawPeer = decodeBase64Flexible(peerPubB64), rawPeer.count == 65 else {
            throw E2EEError.invalidPublicKey
        }
        let peerPub = try P256.KeyAgreement.PublicKey(x963Representation: rawPeer)
        let secret = try privateKey.sharedSecretFromKeyAgreement(with: peerPub)
        return secret.withUnsafeBytes { Data($0) }
    }

    /// Single-block (32-byte) RFC 5869 HKDF-SHA256: HMAC(HMAC(salt, ikm), info || 0x01).
    public static func hkdfSHA256(ikm: Data, salt: Data, info: Data) -> Data {
        let effectiveSalt = salt.isEmpty ? Data(repeating: 0, count: 32) : salt
        let prk = HMAC<SHA256>.authenticationCode(for: ikm, using: SymmetricKey(data: effectiveSalt))
        var expandInput = info
        expandInput.append(0x01)
        let okm = HMAC<SHA256>.authenticationCode(for: expandInput, using: SymmetricKey(data: Data(prk)))
        return Data(okm)
    }

    public static func derivePairKey(sharedSecret: Data, clientPubB64: String, gatewayPubB64: String) -> Data {
        let info = Data("pair:\(clientPubB64.trimmingCharacters(in: .whitespacesAndNewlines)):\(gatewayPubB64.trimmingCharacters(in: .whitespacesAndNewlines))".utf8)
        return hkdfSHA256(ikm: sharedSecret, salt: pairSalt, info: info)
    }

    public static func deriveDeviceKey(sharedSecret: Data, salt: Data, deviceID: String) -> Data {
        let info = Data("mgy-e2ee-device-v1:\(deviceID.trimmingCharacters(in: .whitespacesAndNewlines))".utf8)
        return hkdfSHA256(ikm: sharedSecret, salt: salt, info: info)
    }

    public static func frameAAD(deviceID: String, direction: String) -> Data {
        Data("mgy-e2ee-v1:\(deviceID.trimmingCharacters(in: .whitespacesAndNewlines)):\(direction)".utf8)
    }

    public static func frameSeqAAD(deviceID: String, direction: String, seq: UInt64) -> Data {
        Data("mgy-e2ee-v1:\(deviceID.trimmingCharacters(in: .whitespacesAndNewlines)):\(direction):\(seq)".utf8)
    }

    public static func pairFrameAAD(clientPubB64: String, direction: String) -> Data {
        Data("mgy-e2ee-pair-v1:\(clientPubB64.trimmingCharacters(in: .whitespacesAndNewlines)):\(direction)".utf8)
    }

    public static func encrypt(key: Data, plaintext: Data, aad: Data) throws -> Data {
        guard key.count == 32 else { throw E2EEError.invalidKey }
        let symKey = SymmetricKey(data: key)
        let sealed = try AES.GCM.seal(plaintext, using: symKey, authenticating: aad)
        guard let combined = sealed.combined else {
            throw E2EEError.encryptionFailed
        }
        return combined // nonce(12B) || ciphertext || tag(16B)
    }

    public static func decrypt(key: Data, frame: Data, aad: Data) throws -> Data {
        guard key.count == 32 else { throw E2EEError.invalidKey }
        guard frame.count >= 12 + 16 else { throw E2EEError.decryptionFailed }
        let box = try AES.GCM.SealedBox(combined: frame)
        return try AES.GCM.open(box, using: SymmetricKey(data: key), authenticating: aad)
    }

    // MARK: - HTTP RPC Envelope

    private struct InnerHTTPRequest: Encodable {
        let m: String
        let p: String
        let h: [String: String]?
        let b: String?
        let ts: Int64
        let id: String
    }

    private struct InnerHTTPReqMeta: Encodable {
        let m: String
        let p: String
        let h: [String: String]?
        let ts: Int64
        let id: String
    }

    private struct InnerHTTPResponse: Decodable {
        let s: Int
        let h: [String: String]?
        let b: String?
    }

    public struct WrappedHTTPRequest: Sendable {
        public let outerRequest: URLRequest
        public let deviceID: String
        public let key: Data
        public let usedBinaryFrame: Bool
    }

    private func buildEncryptedRequestFrame(
        _ request: URLRequest,
        bodyData: Data?,
        forceLegacyJSON: Bool,
        explicitDeviceID: String? = nil,
        explicitKey: Data? = nil,
        explicitDeviceToken: String? = nil
    ) throws -> (outerRequest: URLRequest, cipherFrame: Data, deviceID: String, key: Data, usedBinaryFrame: Bool) {
        let resolvedDeviceID = explicitDeviceID ?? currentDeviceID
        let resolvedKey = explicitKey ?? currentDeviceKey
        guard let url = request.url,
              let scheme = url.scheme,
              let host = url.host,
              let deviceID = resolvedDeviceID,
              let key = resolvedKey else {
            throw E2EEError.missingCredentials
        }

        let urlComps = URLComponents(url: url, resolvingAgainstBaseURL: true)
        let encodedPath = urlComps?.percentEncodedPath ?? ""
        var pathWithQuery = encodedPath.isEmpty ? "/" : (encodedPath.hasPrefix("/") ? encodedPath : "/" + encodedPath)
        if let encodedQuery = urlComps?.percentEncodedQuery, !encodedQuery.isEmpty {
            pathWithQuery += "?\(encodedQuery)"
        }

        var headers = request.allHTTPHeaderFields ?? [:]
        headers.removeValue(forKey: "Accept-Encoding")
        headers.removeValue(forKey: "accept-encoding")
        for key in Array(headers.keys) {
            let lower = key.lowercased()
            if lower == "cf-access-client-id" || lower == "cf-access-client-secret" {
                headers.removeValue(forKey: key)
            }
        }
        let resolvedToken = explicitDeviceToken ?? KeychainHelper.shared.read(key: .deviceToken)
        if let token = resolvedToken, !token.isEmpty,
           headers["Authorization"] == nil && headers["authorization"] == nil {
            headers["Authorization"] = "Bearer \(token)"
        }

        let method = (request.httpMethod ?? "GET").uppercased()
        let nonEmptyBody = (bodyData?.isEmpty == false) ? bodyData : nil
        let useBinary = !forceLegacyJSON && nonEmptyBody != nil && supportsBinaryRequest(host: host)
        let tsMs = adjustedTimestampMs(forHost: host)
        let reqID = Self.generateRequestID()

        let plainBytes: Data
        if useBinary, let rawBody = nonEmptyBody {
            let meta = InnerHTTPReqMeta(
                m: method,
                p: pathWithQuery,
                h: headers.isEmpty ? nil : headers,
                ts: tsMs,
                id: reqID
            )
            let metaData = try JSONEncoder().encode(meta)
            var frame = Data(capacity: 1 + 4 + metaData.count + rawBody.count)
            frame.append(0x01) // FrameTypeBinRaw: [0x01][u32 BE metaLen][metaJSON][rawBody]
            var metaLenBE = UInt32(metaData.count).bigEndian
            withUnsafeBytes(of: &metaLenBE) { frame.append(contentsOf: $0) }
            frame.append(metaData)
            frame.append(rawBody)
            plainBytes = frame
        } else {
            let bodyB64: String? = nonEmptyBody?.base64EncodedString()
            let inner = InnerHTTPRequest(
                m: method,
                p: pathWithQuery,
                h: headers.isEmpty ? nil : headers,
                b: bodyB64,
                ts: tsMs,
                id: reqID
            )
            plainBytes = try JSONEncoder().encode(inner)
        }
        let cipherFrame = try Self.encrypt(key: key, plaintext: plainBytes, aad: Self.frameAAD(deviceID: deviceID, direction: "c2s"))

        var outerComps = URLComponents()
        outerComps.scheme = scheme
        outerComps.host = host
        outerComps.port = url.port
        outerComps.path = "/api/v1/e2ee/rpc"
        guard let outerURL = outerComps.url else {
            throw URLError(.badURL)
        }

        var outerReq = URLRequest(url: outerURL)
        outerReq.httpMethod = "POST"
        outerReq.timeoutInterval = request.timeoutInterval
        outerReq.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
        outerReq.setValue(deviceID, forHTTPHeaderField: Self.deviceHeader)
        outerReq.setValue(Self.supportedEncValue, forHTTPHeaderField: Self.acceptEncHeader)
        return (outerReq, cipherFrame, deviceID, key, useBinary)
    }

    public func wrapHTTPRequestDetailed(
        _ request: URLRequest,
        forceLegacyJSON: Bool = false
    ) throws -> WrappedHTTPRequest {
        var (outerReq, cipherFrame, deviceID, key, usedBinary) = try buildEncryptedRequestFrame(
            request,
            bodyData: request.httpBody,
            forceLegacyJSON: forceLegacyJSON
        )
        outerReq.httpBody = cipherFrame
        return WrappedHTTPRequest(
            outerRequest: outerReq,
            deviceID: deviceID,
            key: key,
            usedBinaryFrame: usedBinary
        )
    }

    /// Encrypts an HTTP request using an explicit `GatewayRequestContext` (for background probes or
    /// lock-screen actions targeting an inactive gateway without mutating global active credentials).
    public func wrapHTTPRequestDetailed(
        _ request: URLRequest,
        context: GatewayRequestContext,
        forceLegacyJSON: Bool = false
    ) throws -> WrappedHTTPRequest {
        var (outerReq, cipherFrame, deviceID, key, usedBinary) = try buildEncryptedRequestFrame(
            request,
            bodyData: request.httpBody,
            forceLegacyJSON: forceLegacyJSON,
            explicitDeviceID: context.deviceID,
            explicitKey: context.e2eeKey,
            explicitDeviceToken: context.deviceToken
        )
        outerReq.httpBody = cipherFrame
        return WrappedHTTPRequest(
            outerRequest: outerReq,
            deviceID: deviceID,
            key: key,
            usedBinaryFrame: usedBinary
        )
    }

    public func wrapHTTPRequest(_ request: URLRequest) throws -> (outerRequest: URLRequest, deviceID: String, key: Data) {
        let wrapped = try wrapHTTPRequestDetailed(request)
        return (wrapped.outerRequest, wrapped.deviceID, wrapped.key)
    }

    /// Encrypts a local file into a temporary E2EE RPC envelope file ready for chunked streaming upload,
    /// releasing raw and encrypted buffers from memory before network transmission starts.
    public func wrapFileUploadToTempFile(
        _ request: URLRequest,
        fileURL: URL,
        forceLegacyJSON: Bool = false
    ) throws -> (outerRequest: URLRequest, tempFileURL: URL, deviceID: String, key: Data, usedBinaryFrame: Bool) {
        let tempURL = FileManager.default.temporaryDirectory
            .appendingPathComponent("mgy-e2ee-up-\(UUID().uuidString).bin")
        var result: (URLRequest, String, Data, Bool)?
        try autoreleasepool {
            let fileData = try Data(contentsOf: fileURL)
            let built = try buildEncryptedRequestFrame(
                request,
                bodyData: fileData,
                forceLegacyJSON: forceLegacyJSON
            )
            try built.cipherFrame.write(to: tempURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            result = (built.outerRequest, built.deviceID, built.key, built.usedBinaryFrame)
        }
        guard let built = result else {
            try? FileManager.default.removeItem(at: tempURL)
            throw E2EEError.encryptionFailed
        }
        return (built.0, tempURL, built.1, built.2, built.3)
    }

    /// Decompresses RFC 1951 raw deflate data with a strict output cap to prevent deflate-bomb OOMs.
    public static func inflateRaw(_ data: Data, maxBytes: Int = 65 * 1024 * 1024) throws -> Data {
        guard !data.isEmpty else { return Data() }
        guard maxBytes > 0 else { throw E2EEError.invalidEnvelope }

        let dummy = UnsafeMutablePointer<UInt8>.allocate(capacity: 1)
        dummy.initialize(to: 0)
        defer { dummy.deallocate() }
        var stream = compression_stream(
            dst_ptr: dummy,
            dst_size: 0,
            src_ptr: UnsafePointer(dummy),
            src_size: 0,
            state: nil
        )
        guard compression_stream_init(&stream, COMPRESSION_STREAM_DECODE, COMPRESSION_ZLIB) == COMPRESSION_STATUS_OK else {
            throw E2EEError.invalidEnvelope
        }
        defer { compression_stream_destroy(&stream) }

        let chunkSize = 64 * 1024
        var dstBuffer = [UInt8](repeating: 0, count: chunkSize)
        var output = Data()
        output.reserveCapacity(min(data.count * 2, min(maxBytes, 256 * 1024)))

        let ok: Bool = data.withUnsafeBytes { rawSrc in
            guard let srcBase = rawSrc.bindMemory(to: UInt8.self).baseAddress else { return false }
            stream.src_ptr = srcBase
            stream.src_size = rawSrc.count

            while true {
                let status: compression_status = dstBuffer.withUnsafeMutableBufferPointer { dstBuf in
                    stream.dst_ptr = dstBuf.baseAddress!
                    stream.dst_size = dstBuf.count
                    return compression_stream_process(&stream, Int32(COMPRESSION_STREAM_FINALIZE.rawValue))
                }
                let produced = chunkSize - stream.dst_size
                if produced > 0 {
                    if output.count + produced > maxBytes {
                        return false
                    }
                    output.append(dstBuffer, count: produced)
                }
                switch status {
                case COMPRESSION_STATUS_END:
                    return true
                case COMPRESSION_STATUS_OK:
                    if produced == 0 && stream.src_size == 0 {
                        return false
                    }
                default:
                    return false
                }
            }
        }
        guard ok else {
            throw E2EEError.invalidEnvelope
        }
        return output
    }

    private struct InnerHTTPMeta: Decodable {
        let s: Int
        let h: [String: String]?
    }

    public func unwrapHTTPResponse(
        encData: Data,
        originalURL: URL,
        deviceID: String,
        key: Data
    ) throws -> (Data, HTTPURLResponse) {
        let plain = try Self.decrypt(key: key, frame: encData, aad: Self.frameAAD(deviceID: deviceID, direction: "s2c"))
        guard let firstByte = plain.first else {
            throw E2EEError.invalidEnvelope
        }

        let statusCode: Int
        let headerFields: [String: String]?
        let bodyData: Data

        if firstByte == 0x01 || firstByte == 0x02 {
            // Binary v2 envelope: [0x01|0x02][optional raw-deflate([u32 BE metaLen][metaJSON][rawBody])]
            let unpacked: Data
            if firstByte == 0x02 {
                unpacked = try Self.inflateRaw(Data(plain.dropFirst()))
            } else {
                unpacked = Data(plain.dropFirst())
            }
            guard unpacked.count >= 4 else {
                throw E2EEError.invalidEnvelope
            }
            let b = [UInt8](unpacked.prefix(4))
            let metaLen = (Int(b[0]) << 24) | (Int(b[1]) << 16) | (Int(b[2]) << 8) | Int(b[3])
            guard metaLen >= 2, 4 + metaLen <= unpacked.count else {
                throw E2EEError.invalidEnvelope
            }
            let metaSlice = unpacked.subdata(in: 4..<(4 + metaLen))
            let meta = try JSONDecoder().decode(InnerHTTPMeta.self, from: metaSlice)
            statusCode = meta.s
            headerFields = meta.h
            bodyData = unpacked.subdata(in: (4 + metaLen)..<unpacked.count)
        } else {
            // Legacy JSON v1 envelope: {"s":200,"h":{...},"b":"<base64>"}
            let decoded = try JSONDecoder().decode(InnerHTTPResponse.self, from: plain)
            statusCode = decoded.s
            headerFields = decoded.h
            if let b64 = decoded.b, !b64.isEmpty {
                guard let decodedBody = Data(base64Encoded: b64) else {
                    throw E2EEError.invalidEnvelope
                }
                bodyData = decodedBody
            } else {
                bodyData = Data()
            }
        }

        let sanitizedHeaders: [String: String]? = headerFields.map { rawHeaders in
            var clean: [String: String] = [:]
            clean.reserveCapacity(rawHeaders.count)
            for (rawName, rawValue) in rawHeaders {
                guard Self.isValidHTTPHeaderToken(rawName) else { continue }
                clean[rawName] = Self.stripHeaderControlChars(rawValue)
            }
            return clean
        }

        guard let httpResp = HTTPURLResponse(
            url: originalURL,
            statusCode: statusCode,
            httpVersion: "HTTP/1.1",
            headerFields: sanitizedHeaders
        ) else {
            throw E2EEError.invalidEnvelope
        }
        return (bodyData, httpResp)
    }

    private static func isValidHTTPHeaderToken(_ name: String) -> Bool {
        guard !name.isEmpty else { return false }
        for scalar in name.unicodeScalars {
            guard scalar.isASCII else { return false }
            let c = scalar.value
            if (c >= 0x30 && c <= 0x39) || (c >= 0x41 && c <= 0x5A) || (c >= 0x61 && c <= 0x7A) {
                continue
            }
            switch c {
            case 0x21, 0x23, 0x24, 0x25, 0x26, 0x27, 0x2A, 0x2B, 0x2D, 0x2E,
                 0x5E, 0x5F, 0x60, 0x7C, 0x7E:
                continue
            default:
                return false
            }
        }
        return true
    }

    private static func stripHeaderControlChars(_ value: String) -> String {
        guard value.unicodeScalars.contains(where: { ($0.value < 0x20 && $0.value != 0x09) || $0.value == 0x7F }) else {
            return value
        }
        var out = String.UnicodeScalarView()
        out.reserveCapacity(value.unicodeScalars.count)
        for scalar in value.unicodeScalars {
            let v = scalar.value
            if (v < 0x20 && v != 0x09) || v == 0x7F {
                continue
            }
            out.append(scalar)
        }
        return String(out)
    }

    // MARK: - Encrypted Pairing Helpers

    public func encryptPairRequest(
        pairBody: Data,
        gatewayPubB64: String
    ) throws -> (privateKey: P256.KeyAgreement.PrivateKey, clientPubB64: String, envelopeBody: Data) {
        let (priv, clientPubB64) = Self.generateEphemeralKeyPair()
        let shared = try Self.sharedSecret(privateKey: priv, peerPubB64: gatewayPubB64)
        let pairKey = Self.derivePairKey(sharedSecret: shared, clientPubB64: clientPubB64, gatewayPubB64: gatewayPubB64)
        let cipher = try Self.encrypt(key: pairKey, plaintext: pairBody, aad: Self.pairFrameAAD(clientPubB64: clientPubB64, direction: "c2s"))
        let env: [String: String] = [
            "client_pub": clientPubB64,
            "ciphertext": cipher.base64EncodedString()
        ]
        let envData = try JSONSerialization.data(withJSONObject: env)
        return (priv, clientPubB64, envData)
    }

    public func decryptPairResponse(
        outerData: Data,
        privateKey: P256.KeyAgreement.PrivateKey,
        clientPubB64: String,
        gatewayPubB64: String
    ) throws -> (status: Int, body: Data) {
        guard let outerObj = try JSONSerialization.jsonObject(with: outerData) as? [String: Any],
              let cipherB64 = outerObj["ciphertext"] as? String,
              let cipherBytes = Self.decodeBase64Flexible(cipherB64) else {
            throw E2EEError.invalidEnvelope
        }
        let shared = try Self.sharedSecret(privateKey: privateKey, peerPubB64: gatewayPubB64)
        let pairKey = Self.derivePairKey(sharedSecret: shared, clientPubB64: clientPubB64, gatewayPubB64: gatewayPubB64)
        let plain = try Self.decrypt(key: pairKey, frame: cipherBytes, aad: Self.pairFrameAAD(clientPubB64: clientPubB64, direction: "s2c"))
        guard let wrapped = try JSONSerialization.jsonObject(with: plain) as? [String: Any],
              let status = wrapped["status"] as? Int,
              let bodyObj = wrapped["body"],
              JSONSerialization.isValidJSONObject(bodyObj) else {
            throw E2EEError.invalidEnvelope
        }
        let bodyData = try JSONSerialization.data(withJSONObject: bodyObj)
        return (status, bodyData)
    }

    @discardableResult
    public func deriveAndSaveDeviceKey(
        privateKey: P256.KeyAgreement.PrivateKey,
        gatewayPubB64: String,
        saltB64: String,
        deviceID: String,
        profileId: String? = nil
    ) throws -> Data {
        guard let salt = Self.decodeBase64Flexible(saltB64), !salt.isEmpty else {
            throw E2EEError.invalidEnvelope
        }
        let shared = try Self.sharedSecret(privateKey: privateKey, peerPubB64: gatewayPubB64)
        let devKey = Self.deriveDeviceKey(sharedSecret: shared, salt: salt, deviceID: deviceID)
        saveDeviceKey(devKey, profileId: profileId)
        return devKey
    }

    // MARK: - Silent Legacy-to-E2EE Upgrade

    /// Silently negotiates an E2EE device key for previously paired devices upgrading to v1.2.5+
    /// over LAN or legacy Cloudflare Tunnel, without requiring a QR re-scan.
    @concurrent
    public func silentUpgradeIfNeeded(reachableBaseURL: String, expectedEpoch: UInt64? = nil) async {
        let reqEpoch = expectedEpoch ?? GatewayRuntimeState.shared.epoch
        let startProfileId = KeychainHelper.shared.activeProfileId
        guard !isReady, GatewayRuntimeState.shared.epoch == reqEpoch else { return }
        let token: String? = {
            if let pid = startProfileId, !pid.isEmpty {
                return KeychainHelper.shared.read(key: .deviceToken, profileId: pid)
            }
            return KeychainHelper.shared.read(key: .deviceToken)
        }()
        guard let token, !token.isEmpty else {
            return
        }
        let now = Date()
        let shouldAttempt = upgradeInFlightLock.withLock { inFlight -> Bool in
            if inFlight { return false }
            let last = lastUpgradeAttemptLock.withLock { $0 }
            if now.timeIntervalSince(last) < 60 { return false }
            inFlight = true
            lastUpgradeAttemptLock.withLock { $0 = now }
            return true
        }
        guard shouldAttempt else { return }
        defer { upgradeInFlightLock.withLock { $0 = false } }

        let cleanBase = reachableBaseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard let url = URL(string: "\(cleanBase)/api/v1/auth/e2ee/upgrade") else { return }

        let (ephemPriv, clientPubB64) = Self.generateEphemeralKeyPair()
        guard let body = try? JSONSerialization.data(withJSONObject: ["client_pub": clientPubB64]) else { return }

        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.timeoutInterval = 6.0
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        req.httpBody = body

        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            guard GatewayRuntimeState.shared.epoch == reqEpoch,
                  KeychainHelper.shared.activeProfileId == startProfileId else { return }
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else { return }
            struct UpgradeResp: Decodable {
                let device_id: String
                let gateway_pub: String
                let e2ee_salt: String
                let cloud_url: String?
            }
            let decoded = try JSONDecoder().decode(UpgradeResp.self, from: data)
            let trimmedDeviceID = decoded.device_id.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmedDeviceID.isEmpty else { return }
            guard let salt = Self.decodeBase64Flexible(decoded.e2ee_salt), !salt.isEmpty else { return }
            let shared = try Self.sharedSecret(privateKey: ephemPriv, peerPubB64: decoded.gateway_pub)
            let devKey = Self.deriveDeviceKey(sharedSecret: shared, salt: salt, deviceID: trimmedDeviceID)
            guard GatewayRuntimeState.shared.epoch == reqEpoch,
                  KeychainHelper.shared.activeProfileId == startProfileId else { return }
            // Derive and persist the key BEFORE publishing deviceID so a derivation failure never leaves a half-upgraded profile.
            saveDeviceKey(devKey, profileId: startProfileId)
            if let pid = startProfileId, !pid.isEmpty {
                KeychainHelper.shared.save(key: .deviceID, value: trimmedDeviceID, profileId: pid)
            } else {
                KeychainHelper.shared.save(key: .deviceID, value: trimmedDeviceID)
            }
            if let rawCloud = decoded.cloud_url?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawCloud.isEmpty {
                let cleanCloud = rawCloud.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                if let host = URL(string: cleanCloud)?.host, host.lowercased().hasPrefix("r-") {
                    markHostRequiresE2EE(host)
                }
                if NetworkTransport.isValidAdvertisedCloudURL(cleanCloud, trustedByE2EE: true) {
                    await MainActor.run {
                        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
                        AppSettings.shared.applyAdvertisedCloudURL(cleanCloud, syncWidget: false, trustedByE2EE: true)
                        AppSettings.shared.syncWidgetConfiguration(reloadWidget: false)
                    }
                } else {
                    await MainActor.run {
                        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
                        AppSettings.shared.syncWidgetConfiguration(reloadWidget: false)
                    }
                }
            } else {
                await MainActor.run {
                    guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
                    AppSettings.shared.syncWidgetConfiguration(reloadWidget: false)
                }
            }
        } catch {
            // Gateway may still be pre-1.2.5; quietly retry later when gateway updates.
        }
    }
}
