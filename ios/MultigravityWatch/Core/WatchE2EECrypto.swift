import Compression
import CryptoKit
import Darwin
import Foundation
import os
import Security

nonisolated public enum WatchE2EEError: Error, LocalizedError, Sendable {
    case invalidKey
    case invalidPublicKey
    case encryptionFailed
    case decryptionFailed
    case invalidEnvelope

    public var errorDescription: String? {
        switch self {
        case .invalidKey: return "Invalid E2EE key"
        case .invalidPublicKey: return "Invalid gateway P-256 public key"
        case .encryptionFailed: return "E2EE encryption failed"
        case .decryptionFailed: return "E2EE decryption failed"
        case .invalidEnvelope: return "Invalid E2EE envelope"
        }
    }
}

/// Zero-knowledge end-to-end encryption (`mgy-e2ee-v1`) matching Go `internal/e2ee` byte-for-byte
/// with zero UIKit dependency, enabling standalone Apple Watch 5G/Wi-Fi direct relay transport.
nonisolated public final class WatchE2EECrypto: Sendable {
    public static let shared = WatchE2EECrypto()

    public static let deviceHeader = "X-Mgy-E2EE-Device"
    public static let acceptEncHeader = "X-Mgy-E2EE-Enc"
    public static let supportedEncValue = "bin2,flate"
    private static let pairSalt = Data("mgy-e2ee-pair-v1".utf8)
    private static let maxInflatedBytes = 2 * 1024 * 1024

    private let clockOffsetsLock = OSAllocatedUnfairLock(initialState: [String: Int64]())

    private init() {}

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
        if rem > 0 { s += String(repeating: "=", count: 4 - rem) }
        return Data(base64Encoded: s)
    }

    public static func generateEphemeralKeyPair() -> (privateKey: P256.KeyAgreement.PrivateKey, publicKeyB64: String) {
        let priv = P256.KeyAgreement.PrivateKey()
        return (priv, base64URLEncode(priv.publicKey.x963Representation))
    }

    public static func sharedSecret(privateKey: P256.KeyAgreement.PrivateKey, peerPubB64: String) throws -> Data {
        guard let rawPeer = decodeBase64Flexible(peerPubB64), rawPeer.count == 65 else {
            throw WatchE2EEError.invalidPublicKey
        }
        let peerPub = try P256.KeyAgreement.PublicKey(x963Representation: rawPeer)
        let secret = try privateKey.sharedSecretFromKeyAgreement(with: peerPub)
        return secret.withUnsafeBytes { Data($0) }
    }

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

    public static func encrypt(key: Data, plaintext: Data, aad: Data) throws -> Data {
        guard key.count == 32 else { throw WatchE2EEError.invalidKey }
        let sealed = try AES.GCM.seal(plaintext, using: SymmetricKey(data: key), authenticating: aad)
        guard let combined = sealed.combined else { throw WatchE2EEError.encryptionFailed }
        return combined
    }

    public static func decrypt(key: Data, frame: Data, aad: Data) throws -> Data {
        guard key.count == 32 else { throw WatchE2EEError.invalidKey }
        guard frame.count >= 28 else { throw WatchE2EEError.decryptionFailed }
        let box = try AES.GCM.SealedBox(combined: frame)
        return try AES.GCM.open(box, using: SymmetricKey(data: key), authenticating: aad)
    }

    public static func generateRequestID() -> String {
        var bytes = [UInt8](repeating: 0, count: 16)
        if SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess {
            return bytes.map { String(format: "%02x", $0) }.joined()
        }
        return UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    }

    public func adjustedTimestampMs(forHost host: String) -> Int64 {
        let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        let offset = clockOffsetsLock.withLock { $0[host.lowercased()] ?? 0 }
        return nowMs + offset
    }

    public func recordClockSkew(host: String, serverTsMs: Int64) {
        guard serverTsMs > 0 else { return }
        let localMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
        clockOffsetsLock.withLock { $0[host.lowercased()] = serverTsMs - localMs }
    }

    public static func parseClockSkewServerTsMs(statusCode: Int, data: Data) -> Int64? {
        guard statusCode == 401,
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              (obj["error"] as? String) == "e2ee_replay_clock_skew" else {
            return nil
        }
        if let ts = obj["server_ts_ms"] as? Int64 { return ts }
        if let ts = obj["server_ts_ms"] as? Int { return Int64(ts) }
        if let ts = obj["server_ts_ms"] as? Double { return Int64(ts) }
        return nil
    }

    // MARK: - Encrypted Pair Handshake

    public func encryptPairRequest(
        pairBody: Data,
        gatewayPubB64: String
    ) throws -> (privateKey: P256.KeyAgreement.PrivateKey, clientPubB64: String, envelopeBody: Data) {
        let (priv, clientPubB64) = Self.generateEphemeralKeyPair()
        let shared = try Self.sharedSecret(privateKey: priv, peerPubB64: gatewayPubB64)
        let pairKey = Self.derivePairKey(sharedSecret: shared, clientPubB64: clientPubB64, gatewayPubB64: gatewayPubB64)
        let aad = Data("mgy-e2ee-pair-v1:\(clientPubB64):c2s".utf8)
        let cipher = try Self.encrypt(key: pairKey, plaintext: pairBody, aad: aad)
        let env: [String: String] = [
            "client_pub": clientPubB64,
            "ciphertext": cipher.base64EncodedString()
        ]
        return (priv, clientPubB64, try JSONSerialization.data(withJSONObject: env))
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
            throw WatchE2EEError.invalidEnvelope
        }
        let shared = try Self.sharedSecret(privateKey: privateKey, peerPubB64: gatewayPubB64)
        let pairKey = Self.derivePairKey(sharedSecret: shared, clientPubB64: clientPubB64, gatewayPubB64: gatewayPubB64)
        let aad = Data("mgy-e2ee-pair-v1:\(clientPubB64):s2c".utf8)
        let plain = try Self.decrypt(key: pairKey, frame: cipherBytes, aad: aad)
        guard let wrapped = try JSONSerialization.jsonObject(with: plain) as? [String: Any],
              let status = wrapped["status"] as? Int,
              let bodyObj = wrapped["body"],
              JSONSerialization.isValidJSONObject(bodyObj) else {
            throw WatchE2EEError.invalidEnvelope
        }
        return (status, try JSONSerialization.data(withJSONObject: bodyObj))
    }

    // MARK: - RPC Envelope (bin2/flate + legacy JSON)

    private struct InnerReq: Encodable {
        let m: String
        let p: String
        let h: [String: String]?
        let b: String?
        let ts: Int64
        let id: String
    }

    private struct InnerResp: Decodable {
        let s: Int
        let b: String?
    }

    public func sealRPC(
        method: String,
        pathWithQuery: String,
        headers: [String: String],
        body: Data?,
        host: String,
        deviceID: String,
        key: Data
    ) throws -> Data {
        let normalizedPath = pathWithQuery.hasPrefix("/") ? pathWithQuery : "/\(pathWithQuery)"
        let inner = InnerReq(
            m: method,
            p: normalizedPath,
            h: headers.isEmpty ? nil : headers,
            b: body.flatMap { $0.isEmpty ? nil : $0.base64EncodedString() },
            ts: adjustedTimestampMs(forHost: host),
            id: Self.generateRequestID()
        )
        let plain = try JSONEncoder().encode(inner)
        let cleanDeviceID = deviceID.trimmingCharacters(in: .whitespacesAndNewlines)
        let aad = Data("mgy-e2ee-v1:\(cleanDeviceID):c2s".utf8)
        return try Self.encrypt(key: key, plaintext: plain, aad: aad)
    }

    public func openRPCResponse(encData: Data, deviceID: String, key: Data) throws -> (status: Int, body: Data) {
        let cleanDeviceID = deviceID.trimmingCharacters(in: .whitespacesAndNewlines)
        let aad = Data("mgy-e2ee-v1:\(cleanDeviceID):s2c".utf8)
        let plain = try Self.decrypt(key: key, frame: encData, aad: aad)
        guard let firstByte = plain.first else { throw WatchE2EEError.invalidEnvelope }

        if firstByte == 0x01 || firstByte == 0x02 {
            let unpacked: Data = firstByte == 0x02
                ? try Self.inflateRaw(Data(plain.dropFirst()))
                : Data(plain.dropFirst())
            guard unpacked.count >= 4 else { throw WatchE2EEError.invalidEnvelope }
            let b = [UInt8](unpacked.prefix(4))
            let metaLen = (Int(b[0]) << 24) | (Int(b[1]) << 16) | (Int(b[2]) << 8) | Int(b[3])
            guard metaLen >= 2, 4 + metaLen <= unpacked.count else { throw WatchE2EEError.invalidEnvelope }
            let meta = try JSONDecoder().decode(InnerResp.self, from: unpacked.subdata(in: 4..<(4 + metaLen)))
            return (meta.s, unpacked.subdata(in: (4 + metaLen)..<unpacked.count))
        }

        let decoded = try JSONDecoder().decode(InnerResp.self, from: plain)
        let bodyData: Data
        if let rawBody = decoded.b, !rawBody.isEmpty {
            guard let parsed = Data(base64Encoded: rawBody) else {
                throw WatchE2EEError.invalidEnvelope
            }
            bodyData = parsed
        } else {
            bodyData = Data()
        }
        return (decoded.s, bodyData)
    }

    private static func inflateRaw(_ compressed: Data) throws -> Data {
        if compressed.isEmpty { return Data() }
        var output = Data()
        let chunkSize = 16_384
        var outBuf = [UInt8](repeating: 0, count: chunkSize)

        let dummy = UnsafeMutablePointer<UInt8>.allocate(capacity: 1)
        defer { dummy.deallocate() }
        var stream = compression_stream(
            dst_ptr: dummy,
            dst_size: 0,
            src_ptr: UnsafePointer(dummy),
            src_size: 0,
            state: nil
        )

        guard compression_stream_init(&stream, COMPRESSION_STREAM_DECODE, COMPRESSION_ZLIB) == COMPRESSION_STATUS_OK else {
            throw WatchE2EEError.invalidEnvelope
        }
        defer { compression_stream_destroy(&stream) }

        let ok: Bool = compressed.withUnsafeBytes { rawBuf in
            guard let srcBase = rawBuf.bindMemory(to: UInt8.self).baseAddress else { return false }
            stream.src_ptr = srcBase
            stream.src_size = compressed.count
            while true {
                let status: compression_status = outBuf.withUnsafeMutableBufferPointer { dstBuf in
                    stream.dst_ptr = dstBuf.baseAddress!
                    stream.dst_size = dstBuf.count
                    return compression_stream_process(&stream, Int32(COMPRESSION_STREAM_FINALIZE.rawValue))
                }
                let produced = chunkSize - stream.dst_size
                if produced > 0 {
                    if output.count + produced > maxInflatedBytes { return false }
                    output.append(outBuf, count: produced)
                }
                switch status {
                case COMPRESSION_STATUS_END: return true
                case COMPRESSION_STATUS_OK:
                    if produced == 0 && stream.src_size == 0 { return false }
                default: return false
                }
            }
        }
        guard ok else { throw WatchE2EEError.invalidEnvelope }
        return output
    }
}

/// Pure Foundation + Darwin security policy helpers shared by `WatchGatewayClient` and standalone unit tests.
nonisolated public enum WatchNetworkSecurityPolicy {
    /// Allows HTTP redirects strictly within the exact same `(scheme, host, port)` origin with no userinfo,
    /// blocking cross-origin credential leakage (`x-device-token`, `CF-Access-*`, `X-Mgy-E2EE-Device`),
    /// HTTPS->HTTP downgrades, and public->private SSRF redirects.
    public static func shouldAllowRedirect(originalURL: URL?, nextURL: URL?) -> Bool {
        guard let origURL = originalURL,
              let nextURL = nextURL,
              let s1 = origURL.scheme?.lowercased(),
              let s2 = nextURL.scheme?.lowercased(),
              (s1 == "https" || s1 == "http"),
              s1 == s2,
              let rawH1 = origURL.host,
              let rawH2 = nextURL.host,
              nextURL.user == nil,
              nextURL.password == nil else {
            return false
        }
        let h1 = rawH1.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        let h2 = rawH2.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !h1.isEmpty, h1 == h2 else { return false }
        let defaultPort = (s1 == "https") ? 443 : 80
        return (origURL.port ?? defaultPort) == (nextURL.port ?? defaultPort)
    }

    private static func isPrivateIPv4(_ addr: in_addr) -> Bool {
        let ip = UInt32(bigEndian: addr.s_addr)
        let a = (ip >> 24) & 0xFF
        let b = (ip >> 16) & 0xFF
        if a == 10 || a == 127 || a == 0 { return true }
        if a == 192 && b == 168 { return true }
        if a == 172 && (16...31).contains(b) { return true }
        if a == 169 && b == 254 { return true }
        if a == 100 && (64...127).contains(b) { return true }
        return false
    }

    public static func isLocalOrPrivateHost(_ host: String) -> Bool {
        var h = host
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .lowercased()
        while h.hasSuffix(".") { h.removeLast() }
        guard !h.isEmpty else { return false }
        if h == "localhost"
            || h.hasSuffix(".local")
            || h.hasSuffix(".internal")
            || h.hasSuffix(".ts.net") {
            return true
        }

        var v4 = in_addr()
        if h.withCString({ inet_pton(AF_INET, $0, &v4) }) == 1 {
            return isPrivateIPv4(v4)
        }

        var v6 = in6_addr()
        if h.withCString({ inet_pton(AF_INET6, $0, &v6) }) == 1 {
            return withUnsafeBytes(of: &v6) { raw -> Bool in
                guard raw.count == 16 else { return false }
                let bytes = Array(raw)
                // ::1 (loopback) or :: (unspecified)
                if bytes[0..<15].allSatisfy({ $0 == 0 }) && (bytes[15] == 0 || bytes[15] == 1) {
                    return true
                }
                // fc00::/7 (ULA, including Tailscale fd7a:115c:a1e0::/48)
                if (bytes[0] & 0xFE) == 0xFC { return true }
                // fe80::/10 (link-local)
                if bytes[0] == 0xFE && (bytes[1] & 0xC0) == 0x80 { return true }
                // ::ffff:0:0/96 (IPv4-mapped IPv6)
                if bytes[0..<10].allSatisfy({ $0 == 0 }) && bytes[10] == 0xFF && bytes[11] == 0xFF {
                    var mapped = in_addr()
                    let rawIP = (UInt32(bytes[12]) << 24)
                        | (UInt32(bytes[13]) << 16)
                        | (UInt32(bytes[14]) << 8)
                        | UInt32(bytes[15])
                    mapped.s_addr = rawIP.bigEndian
                    return isPrivateIPv4(mapped)
                }
                return false
            }
        }
        return false
    }

    /// Verifies that a pairing response's `e2ee_gateway_pub` matches the pinned QR `e2eePubKey`
    /// whenever a pinned key is present (covering both encrypted relay pairing and cleartext LAN pairing).
    public static func verifyPinnedGatewayPublicKey(pinnedPubKeyB64: String?, responsePubKeyB64: String?) -> Bool {
        guard let pinnedRaw = pinnedPubKeyB64?.trimmingCharacters(in: .whitespacesAndNewlines),
              !pinnedRaw.isEmpty else {
            return true
        }
        guard let pinnedBytes = WatchE2EECrypto.decodeBase64Flexible(pinnedRaw),
              pinnedBytes.count == 65,
              let respRaw = responsePubKeyB64?.trimmingCharacters(in: .whitespacesAndNewlines),
              !respRaw.isEmpty,
              let respBytes = WatchE2EECrypto.decodeBase64Flexible(respRaw),
              respBytes.count == 65 else {
            return false
        }
        return pinnedBytes == respBytes
    }
}
