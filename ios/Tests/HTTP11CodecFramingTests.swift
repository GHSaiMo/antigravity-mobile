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
}
