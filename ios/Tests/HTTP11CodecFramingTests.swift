// Run from the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/HTTP11Codec.swift ios/Tests/HTTP11CodecFramingTests.swift -o /tmp/mgy-http11-framing-tests && /tmp/mgy-http11-framing-tests && rm -f /tmp/mgy-http11-framing-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertThrowsURLError(
    _ expectedCode: URLError.Code,
    _ message: String,
    line: UInt = #line,
    _ block: () throws -> Void
) {
    do {
        try block()
        fputs("FAIL (line \(line)): \(message) (expected URLError.\(expectedCode) but succeeded)\n", stderr)
        exit(1)
    } catch let err as URLError {
        if err.code != expectedCode {
            fputs("FAIL (line \(line)): \(message)\n  actual:   URLError.\(err.code)\n  expected: URLError.\(expectedCode)\n", stderr)
            exit(1)
        }
    } catch {
        fputs("FAIL (line \(line)): \(message) (unexpected error: \(error))\n", stderr)
        exit(1)
    }
}

@main
enum HTTP11CodecFramingTests {
    static func main() {
        testChunkedLengthOverflowRejectedWithoutTrap()
        testContentLengthValidation()
        testStrictHexChunkSizeRejectedEverywhere()
        testResponseAccumulatorCumulativeChunkBudget()
        testSafePercentEncodedAndQueryParsingNeverTraps()
        testASCIIControlCharacterDetection()
        print("HTTP11CodecFramingTests passed")
    }

    static func testChunkedLengthOverflowRejectedWithoutTrap() {
        let maxBody = 64 * 1024 * 1024

        // Valid chunks within budget must succeed.
        do {
            try HTTP11Codec.validateNextChunkLength(0, currentTotal: 0, maxBytes: maxBody)
            try HTTP11Codec.validateNextChunkLength(1024, currentTotal: 0, maxBytes: maxBody)
            try HTTP11Codec.validateNextChunkLength(maxBody, currentTotal: 0, maxBytes: maxBody)
            try HTTP11Codec.validateNextChunkLength(100, currentTotal: maxBody - 100, maxBytes: maxBody)
        } catch {
            fputs("FAIL: valid chunk lengths should not throw: \(error)\n", stderr)
            exit(1)
        }

        // Previously `out.count + chunkLen <= maxBytes` trapped with Fatal error: Arithmetic overflow!
        assertThrowsURLError(.dataLengthExceedsMaximum, "Int.max chunk with non-zero currentTotal must throw cleanly without integer overflow") {
            try HTTP11Codec.validateNextChunkLength(Int.max, currentTotal: 16, maxBytes: maxBody)
        }
        assertThrowsURLError(.dataLengthExceedsMaximum, "chunk exceeding remaining budget must throw") {
            try HTTP11Codec.validateNextChunkLength(101, currentTotal: maxBody - 100, maxBytes: maxBody)
        }
        assertThrowsURLError(.cannotParseResponse, "negative chunkLen must throw cannotParseResponse") {
            try HTTP11Codec.validateNextChunkLength(-1, currentTotal: 0, maxBytes: maxBody)
        }
    }

    static func testContentLengthValidation() {
        let maxBody = 64 * 1024 * 1024
        do {
            assertEqual(try HTTP11Codec.validatedContentLength(values: ["0"], maxBytes: maxBody), 0, "zero CL")
            assertEqual(try HTTP11Codec.validatedContentLength(values: ["1024"], maxBytes: maxBody), 1024, "single CL")
            assertEqual(try HTTP11Codec.validatedContentLength(values: ["512", "512"], maxBytes: maxBody), 512, "identical duplicate CL")
            assertEqual(try HTTP11Codec.validatedContentLength(values: ["256, 256"], maxBytes: maxBody), 256, "identical comma-separated CL")
        } catch {
            fputs("FAIL: valid Content-Length threw unexpectedly: \(error)\n", stderr)
            exit(1)
        }

        assertThrowsURLError(.cannotParseResponse, "conflicting duplicate Content-Length must be rejected") {
            _ = try HTTP11Codec.validatedContentLength(values: ["100", "200"], maxBytes: maxBody)
        }
        assertThrowsURLError(.cannotParseResponse, "negative Content-Length must be rejected") {
            _ = try HTTP11Codec.validatedContentLength(values: ["-5"], maxBytes: maxBody)
        }
        assertThrowsURLError(.cannotParseResponse, "signed +10 Content-Length must be rejected") {
            _ = try HTTP11Codec.validatedContentLength(values: ["+10"], maxBytes: maxBody)
        }
        assertThrowsURLError(.cannotParseResponse, "non-numeric Content-Length must be rejected") {
            _ = try HTTP11Codec.validatedContentLength(values: ["12abc"], maxBytes: maxBody)
        }
        assertThrowsURLError(.dataLengthExceedsMaximum, "oversized Content-Length must be rejected") {
            _ = try HTTP11Codec.validatedContentLength(values: ["\(maxBody + 1)"], maxBytes: maxBody)
        }
    }

    static func testStrictHexChunkSizeRejectedEverywhere() {
        assertEqual(HTTP11Codec.parseStrictHexChunkSize("0"), 0, "zero hex")
        assertEqual(HTTP11Codec.parseStrictHexChunkSize("1aF"), 0x1AF, "mixed-case hex")
        assertEqual(HTTP11Codec.parseStrictHexChunkSize("+4"), nil, "signed +4 must be rejected")
        assertEqual(HTTP11Codec.parseStrictHexChunkSize("-1"), nil, "signed -1 must be rejected")
        assertEqual(HTTP11Codec.parseStrictHexChunkSize("0x10"), nil, "0x prefix must be rejected")
        assertEqual(HTTP11Codec.parseStrictHexChunkSize(""), nil, "empty must be rejected")

        let signedBody = Data("+4\r\nTEST\r\n0\r\n\r\n".utf8)
        assertThrowsURLError(.cannotParseResponse, "decodeChunkedBody must reject signed hex chunk size") {
            _ = try HTTP11Codec.decodeChunkedBody(signedBody)
        }

        var streamDecoder = HTTP11Codec.ChunkedStreamDecoder()
        assertThrowsURLError(.cannotParseResponse, "ChunkedStreamDecoder must reject signed hex chunk size") {
            try streamDecoder.feed(signedBody) { _ in }
        }

        var acc = HTTP11Codec.ResponseAccumulator()
        let rawResp = Data("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n+4\r\nTEST\r\n0\r\n\r\n".utf8)
        let done = acc.append(rawResp)
        assertEqual(done, true, "ResponseAccumulator must terminate on malformed signed chunk size")
        assertEqual(acc.hasMalformedHeader, true, "ResponseAccumulator must flag signed chunk size as malformed")
    }

    static func testResponseAccumulatorCumulativeChunkBudget() {
        // Two 33 MiB chunk declarations exceed 64 MiB cumulative maxBodyBytes even though each < 64 MiB.
        let halfPlusHex = String(33 * 1024 * 1024, radix: 16)
        let payload = Data(repeating: 0x41, count: 33 * 1024 * 1024)
        var acc = HTTP11Codec.ResponseAccumulator()
        var headAndFirst = Data("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n\(halfPlusHex)\r\n".utf8)
        headAndFirst.append(payload)
        headAndFirst.append(Data("\r\n\(halfPlusHex)\r\n".utf8))
        let done = acc.append(headAndFirst)
        assertEqual(done, true, "ResponseAccumulator must stop when cumulative chunk bytes exceed maxBodyBytes")
        assertEqual(acc.hasMalformedHeader, true, "ResponseAccumulator must flag cumulative chunk overflow as malformed")
    }

    static func testSafePercentEncodedAndQueryParsingNeverTraps() {
        assertEqual(HTTP11Codec.isValidPercentEncoded("a=1&b=hello%20world", allowed: .urlQueryAllowed), true, "valid encoded query")
        assertEqual(HTTP11Codec.isValidPercentEncoded("a=%ZZ", allowed: .urlQueryAllowed), false, "invalid %ZZ escape")
        assertEqual(HTTP11Codec.isValidPercentEncoded("a=%2", allowed: .urlQueryAllowed), false, "truncated %2 escape")
        assertEqual(HTTP11Codec.isValidPercentEncoded("q=中文", allowed: .urlQueryAllowed), false, "unencoded unicode")
        assertEqual(HTTP11Codec.isValidPercentEncoded("a=[1 2]", allowed: .urlQueryAllowed), false, "unencoded brackets/spaces")

        // Valid percent-encoded query
        let valid = HTTP11Codec.safeParseQueryParams("s=abc123&target=%2Fgateway%2Fsidecar-ui%2Fdemo%2F%3Fx%3D1")
        assertEqual(valid["s"], "abc123", "valid s param")
        assertEqual(valid["target"], "/gateway/sidecar-ui/demo/?x=1", "valid decoded target param")

        // Previously fatalError-inducing malformed queries must parse cleanly without trapping.
        let malformed = HTTP11Codec.safeParseQueryParams("s=abc123&bad=%ZZ&trunc=%2&uni=中文&raw=[1 2]")
        assertEqual(malformed["s"], "abc123", "malformed fallback preserves valid key")
        assertEqual(malformed["bad"], "%ZZ", "malformed fallback preserves invalid escape safely")
        assertEqual(malformed["trunc"], "%2", "malformed fallback preserves truncated escape safely")
        assertEqual(malformed["uni"], "中文", "malformed fallback preserves unicode safely")
        assertEqual(malformed["raw"], "[1 2]", "malformed fallback preserves raw brackets safely")
    }

    static func testASCIIControlCharacterDetection() {
        assertEqual(HTTP11Codec.containsASCIIControlCharacter("/normal/path?a=1&q=中文"), false, "normal path has no control chars")
        assertEqual(HTTP11Codec.containsASCIIControlCharacter("/bad\0path"), true, "NUL must be flagged")
        assertEqual(HTTP11Codec.containsASCIIControlCharacter("/bad\r\nX-Injected: 1"), true, "CRLF must be flagged")
        assertEqual(HTTP11Codec.containsASCIIControlCharacter("/bad\u{0B}tab"), true, "VT control char must be flagged")
        assertEqual(HTTP11Codec.containsASCIIControlCharacter("/bad\u{7F}del"), true, "DEL must be flagged")
    }
}
