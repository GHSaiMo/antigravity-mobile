// Run from the repo root:
// swiftc -parse-as-library ios/MultigravityWatch/Core/WatchE2EECrypto.swift ios/Tests/WatchE2EESecurityTests.swift -o /tmp/mgy-watch-e2ee-tests && /tmp/mgy-watch-e2ee-tests && rm -f /tmp/mgy-watch-e2ee-tests

import Compression
import CryptoKit
import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func deflateRaw(_ input: Data) -> Data {
    if input.isEmpty { return Data() }
    let chunkSize = 16_384
    var outBuf = [UInt8](repeating: 0, count: chunkSize)
    var output = Data()

    let dummy = UnsafeMutablePointer<UInt8>.allocate(capacity: 1)
    defer { dummy.deallocate() }
    var stream = compression_stream(
        dst_ptr: dummy,
        dst_size: 0,
        src_ptr: UnsafePointer(dummy),
        src_size: 0,
        state: nil
    )
    let initStatus = compression_stream_init(&stream, COMPRESSION_STREAM_ENCODE, COMPRESSION_ZLIB)
    assertEqual(initStatus, COMPRESSION_STATUS_OK, "compression_stream_init(ENCODE) failed")
    defer { compression_stream_destroy(&stream) }

    input.withUnsafeBytes { rawBuf in
        let srcBase = rawBuf.bindMemory(to: UInt8.self).baseAddress!
        stream.src_ptr = srcBase
        stream.src_size = input.count
        while true {
            let status: compression_status = outBuf.withUnsafeMutableBufferPointer { dstBuf in
                stream.dst_ptr = dstBuf.baseAddress!
                stream.dst_size = dstBuf.count
                return compression_stream_process(&stream, Int32(COMPRESSION_STREAM_FINALIZE.rawValue))
            }
            let produced = chunkSize - stream.dst_size
            if produced > 0 {
                output.append(outBuf, count: produced)
            }
            if status == COMPRESSION_STATUS_END {
                break
            }
            assertEqual(status, COMPRESSION_STATUS_OK, "compression_stream_process(ENCODE) failed")
        }
    }
    return output
}

private func buildBinaryV2Frame(status: Int, body: Data, compressed: Bool) -> Data {
    let meta = Data("{\"s\":\(status)}".utf8)
    var inner = Data(capacity: 4 + meta.count + body.count)
    let metaLen = UInt32(meta.count)
    inner.append(UInt8((metaLen >> 24) & 0xFF))
    inner.append(UInt8((metaLen >> 16) & 0xFF))
    inner.append(UInt8((metaLen >> 8) & 0xFF))
    inner.append(UInt8(metaLen & 0xFF))
    inner.append(meta)
    inner.append(body)

    var payload = Data()
    if compressed {
        payload.append(0x02)
        payload.append(deflateRaw(inner))
    } else {
        payload.append(0x01)
        payload.append(inner)
    }
    return payload
}

@main
enum WatchE2EESecurityTests {
    static func main() {
        testCompressedAndUncompressedBinaryRPCResponse()
        testDecompressionBombRejectedSafely()
        testInvalidBase64JSONResponseThrowsInvalidEnvelope()
        testDeviceIDTrimmingAndSealRoundTrip()
        testPairEnvelopeEncryptAndDecryptRoundTrip()
        testPrivateHostClassificationRejectsSpoofedPublicDomainsAndSupportsIPv6()
        testRedirectGuardEnforcesExactSameOrigin()
        testPinnedGatewayPublicKeyVerification()
        print("WatchE2EESecurityTests passed")
    }

    static func testCompressedAndUncompressedBinaryRPCResponse() {
        let key = Data(repeating: 0x42, count: 32)
        let deviceID = "watch-dev-1"
        let aad = Data("mgy-e2ee-v1:\(deviceID):s2c".utf8)
        let body = Data(String(repeating: "{\"hello\":\"world\",\"idx\":12345}", count: 40).utf8)

        // 0x02 compressed binary frame exercises inflateRaw() directly.
        let compressedPlain = buildBinaryV2Frame(status: 200, body: body, compressed: true)
        guard let compressedCipher = try? WatchE2EECrypto.encrypt(key: key, plaintext: compressedPlain, aad: aad),
              let openedCompressed = try? WatchE2EECrypto.shared.openRPCResponse(
                encData: compressedCipher,
                deviceID: "  \(deviceID)\n",
                key: key
              ) else {
            fputs("FAIL: failed to open compressed 0x02 RPC response\n", stderr)
            exit(1)
        }
        assertEqual(openedCompressed.status, 200, "compressed status mismatch")
        assertEqual(openedCompressed.body, body, "compressed inflated body mismatch")

        // 0x01 uncompressed binary frame.
        let rawPlain = buildBinaryV2Frame(status: 201, body: body, compressed: false)
        guard let rawCipher = try? WatchE2EECrypto.encrypt(key: key, plaintext: rawPlain, aad: aad),
              let openedRaw = try? WatchE2EECrypto.shared.openRPCResponse(
                encData: rawCipher,
                deviceID: deviceID,
                key: key
              ) else {
            fputs("FAIL: failed to open uncompressed 0x01 RPC response\n", stderr)
            exit(1)
        }
        assertEqual(openedRaw.status, 201, "raw status mismatch")
        assertEqual(openedRaw.body, body, "raw body mismatch")
    }

    static func testDecompressionBombRejectedSafely() {
        let key = Data(repeating: 0x44, count: 32)
        let deviceID = "watch-dev-bomb"
        let aad = Data("mgy-e2ee-v1:\(deviceID):s2c".utf8)
        // > 2 MiB uncompressed payload compresses to a few KiB and must be rejected by inflateRaw().
        let oversizedBody = Data(repeating: 0x41, count: (2 * 1024 * 1024) + 65_536)
        let bombPlain = buildBinaryV2Frame(status: 200, body: oversizedBody, compressed: true)
        guard let bombCipher = try? WatchE2EECrypto.encrypt(key: key, plaintext: bombPlain, aad: aad) else {
            fputs("FAIL: encrypt bomb failed\n", stderr)
            exit(1)
        }
        do {
            _ = try WatchE2EECrypto.shared.openRPCResponse(encData: bombCipher, deviceID: deviceID, key: key)
            fputs("FAIL: oversized compressed payload should throw WatchE2EEError.invalidEnvelope\n", stderr)
            exit(1)
        } catch WatchE2EEError.invalidEnvelope {
            // expected
        } catch {
            fputs("FAIL: unexpected error for decompression bomb: \(error)\n", stderr)
            exit(1)
        }
    }

    static func testInvalidBase64JSONResponseThrowsInvalidEnvelope() {
        let key = Data(repeating: 0x33, count: 32)
        let deviceID = "watch-dev-2"
        let aad = Data("mgy-e2ee-v1:\(deviceID):s2c".utf8)

        let badJSON = Data("{\"s\":200,\"b\":\"%%%not-valid-base64%%%\"}".utf8)
        guard let cipher = try? WatchE2EECrypto.encrypt(key: key, plaintext: badJSON, aad: aad) else {
            fputs("FAIL: encrypt badJSON failed\n", stderr)
            exit(1)
        }
        do {
            _ = try WatchE2EECrypto.shared.openRPCResponse(encData: cipher, deviceID: deviceID, key: key)
            fputs("FAIL: corrupt base64 body should throw WatchE2EEError.invalidEnvelope\n", stderr)
            exit(1)
        } catch WatchE2EEError.invalidEnvelope {
            // expected
        } catch {
            fputs("FAIL: unexpected error for corrupt base64: \(error)\n", stderr)
            exit(1)
        }

        // Empty body string is still valid and returns empty Data().
        let emptyBodyJSON = Data("{\"s\":204,\"b\":\"\"}".utf8)
        guard let emptyCipher = try? WatchE2EECrypto.encrypt(key: key, plaintext: emptyBodyJSON, aad: aad),
              let openedEmpty = try? WatchE2EECrypto.shared.openRPCResponse(encData: emptyCipher, deviceID: deviceID, key: key) else {
            fputs("FAIL: empty JSON body should decode cleanly\n", stderr)
            exit(1)
        }
        assertEqual(openedEmpty.status, 204, "empty body status mismatch")
        assertEqual(openedEmpty.body, Data(), "empty body should decode as empty Data")
    }

    static func testDeviceIDTrimmingAndSealRoundTrip() {
        let key = Data(repeating: 0x55, count: 32)
        guard let sealed = try? WatchE2EECrypto.shared.sealRPC(
            method: "GET",
            pathWithQuery: "/gateway/cascade/messages?cascadeId=abc",
            headers: ["Authorization": "Bearer test"],
            body: nil,
            host: "r-deadbeef.hk3.multigravity.app",
            deviceID: " watch-trim-id \n",
            key: key
        ) else {
            fputs("FAIL: sealRPC failed\n", stderr)
            exit(1)
        }
        let expectedAAD = Data("mgy-e2ee-v1:watch-trim-id:c2s".utf8)
        guard let decrypted = try? WatchE2EECrypto.decrypt(key: key, frame: sealed, aad: expectedAAD),
              let json = try? JSONSerialization.jsonObject(with: decrypted) as? [String: Any] else {
            fputs("FAIL: sealRPC AAD should use trimmed deviceID\n", stderr)
            exit(1)
        }
        assertEqual(json["m"] as? String, "GET", "sealed method mismatch")
        assertEqual(json["p"] as? String, "/gateway/cascade/messages?cascadeId=abc", "sealed path mismatch")
    }

    static func testPairEnvelopeEncryptAndDecryptRoundTrip() {
        let (gwPriv, gwPubB64) = WatchE2EECrypto.generateEphemeralKeyPair()
        let pairBody = Data("{\"pairing_code\":\"123456\"}".utf8)
        guard let enc = try? WatchE2EECrypto.shared.encryptPairRequest(pairBody: pairBody, gatewayPubB64: gwPubB64) else {
            fputs("FAIL: encryptPairRequest failed\n", stderr)
            exit(1)
        }

        // Simulate gateway decrypting request and encrypting pair response with shared pair key.
        guard let reqEnv = try? JSONSerialization.jsonObject(with: enc.envelopeBody) as? [String: String],
              let reqCipherB64 = reqEnv["ciphertext"],
              let reqCipher = WatchE2EECrypto.decodeBase64Flexible(reqCipherB64),
              let shared = try? WatchE2EECrypto.sharedSecret(privateKey: gwPriv, peerPubB64: enc.clientPubB64) else {
            fputs("FAIL: gateway parse pair request envelope failed\n", stderr)
            exit(1)
        }
        assertEqual(reqEnv["client_pub"], enc.clientPubB64, "pair request client_pub mismatch")
        let pairKey = WatchE2EECrypto.derivePairKey(
            sharedSecret: shared,
            clientPubB64: enc.clientPubB64,
            gatewayPubB64: gwPubB64
        )
        guard let gwPlain = try? WatchE2EECrypto.decrypt(
            key: pairKey,
            frame: reqCipher,
            aad: Data("mgy-e2ee-pair-v1:\(enc.clientPubB64):c2s".utf8)
        ) else {
            fputs("FAIL: gateway decrypt pair request failed\n", stderr)
            exit(1)
        }
        assertEqual(gwPlain, pairBody, "gateway decrypted pair body mismatch")

        let respInner = Data("{\"status\":200,\"body\":{\"device_id\":\"d1\"}}".utf8)
        guard let respCipher = try? WatchE2EECrypto.encrypt(
            key: pairKey,
            plaintext: respInner,
            aad: Data("mgy-e2ee-pair-v1:\(enc.clientPubB64):s2c".utf8)
        ) else {
            fputs("FAIL: gateway encrypt pair response failed\n", stderr)
            exit(1)
        }
        let outerJSON = Data("{\"ciphertext\":\"\(respCipher.base64EncodedString())\"}".utf8)
        guard let opened = try? WatchE2EECrypto.shared.decryptPairResponse(
            outerData: outerJSON,
            privateKey: enc.privateKey,
            clientPubB64: enc.clientPubB64,
            gatewayPubB64: gwPubB64
        ) else {
            fputs("FAIL: decryptPairResponse failed\n", stderr)
            exit(1)
        }
        assertEqual(opened.status, 200, "pair response status mismatch")
        let decodedBody = try? JSONSerialization.jsonObject(with: opened.body) as? [String: String]
        assertEqual(decodedBody?["device_id"], "d1", "pair response body device_id mismatch")
    }

    static func testPrivateHostClassificationRejectsSpoofedPublicDomainsAndSupportsIPv6() {
        // Public domains/IPs that previously matched weak prefix checks MUST return false.
        let publicHosts = [
            "10.attacker.com",
            "192.168.evil.com",
            "172.16.evil.com",
            "100.attacker.com",
            "100.1.2.3",          // Public IP outside CGNAT 100.64.0.0/10
            "100.128.0.1",        // Above CGNAT 100.127.255.255
            "172.15.0.1",
            "172.32.0.1",
            "8.8.8.8",
            "r-deadbeef.hk3.multigravity.app",
            "2606:4700:4700::1111",
            "::ffff:8.8.8.8",
            "",
        ]
        for host in publicHosts {
            assertTrue(
                !WatchNetworkSecurityPolicy.isLocalOrPrivateHost(host),
                "public host '\(host)' must NOT be classified as local/private"
            )
        }

        // Genuine local/private IPv4, IPv6, Tailscale, and mDNS hosts MUST return true.
        let privateHosts = [
            "localhost",
            "LOCALHOST.",
            "127.0.0.1",
            "10.0.0.1",
            "192.168.50.9",
            "172.16.0.1",
            "172.31.255.254",
            "100.64.0.1",
            "100.127.255.254",
            "169.254.1.1",
            "::1",
            "[::1]",
            "fd7a:115c:a1e0::1",
            "[fd7a:115c:a1e0::1]",
            "fc00::1",
            "fe80::1",
            "febf::1",
            "::ffff:127.0.0.1",
            "::ffff:10.0.0.5",
            "macbook.local",
            "dev.tail1234.ts.net",
            "service.internal",
        ]
        for host in privateHosts {
            assertTrue(
                WatchNetworkSecurityPolicy.isLocalOrPrivateHost(host),
                "private host '\(host)' must be classified as local/private"
            )
        }
    }

    static func testRedirectGuardEnforcesExactSameOrigin() {
        let baseHTTPS = URL(string: "https://gw.example.com/api/v1/cockpit/quotas")!
        assertTrue(
            WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "https://gw.example.com/api/v1/cockpit/quotas/")!
            ),
            "same-origin HTTPS redirect should be allowed"
        )
        assertTrue(
            WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "https://gw.example.com:443/v2/quotas")!
            ),
            "explicit default port 443 matching implicit 443 should be allowed"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "http://gw.example.com/api/v1/cockpit/quotas")!
            ),
            "HTTPS->HTTP downgrade redirect must be blocked"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "https://evil.example.com/steal")!
            ),
            "cross-origin redirect must be blocked"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "https://gw.example.com:8443/api")!
            ),
            "cross-port redirect must be blocked"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "https://user:pass@gw.example.com/api")!
            ),
            "redirect with userinfo must be blocked"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.shouldAllowRedirect(
                originalURL: baseHTTPS,
                nextURL: URL(string: "http://127.0.0.1:58900/api")!
            ),
            "public->loopback SSRF redirect must be blocked"
        )
    }

    static func testPinnedGatewayPublicKeyVerification() {
        let (_, gwPub1) = WatchE2EECrypto.generateEphemeralKeyPair()
        let (_, gwPub2) = WatchE2EECrypto.generateEphemeralKeyPair()

        // No pinned key (manual URL pairing without QR pk) allows unpinned response.
        assertTrue(
            WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: nil, responsePubKeyB64: nil),
            "nil pinned key should pass"
        )
        assertTrue(
            WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: "   ", responsePubKeyB64: gwPub1),
            "empty pinned key should pass"
        )
        // Exact match (including base64url vs standard base64 encoding of identical 65 bytes).
        assertTrue(
            WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: gwPub1, responsePubKeyB64: gwPub1),
            "matching pinned key must pass"
        )
        // Mismatched attacker key (e.g. LAN MITM substitution) MUST fail.
        assertTrue(
            !WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: gwPub1, responsePubKeyB64: gwPub2),
            "mismatched response key must fail"
        )
        // Stripped/nil response key when pinned key is present (LAN MITM downgrade) MUST fail.
        assertTrue(
            !WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: gwPub1, responsePubKeyB64: nil),
            "missing response key when pinned key exists must fail"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: gwPub1, responsePubKeyB64: ""),
            "empty response key when pinned key exists must fail"
        )
        assertTrue(
            !WatchNetworkSecurityPolicy.verifyPinnedGatewayPublicKey(pinnedPubKeyB64: gwPub1, responsePubKeyB64: "bm90LTY1LWJ5dGVz"),
            "invalid-length response key must fail"
        )
    }
}
