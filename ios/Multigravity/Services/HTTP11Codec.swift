import Foundation
import Compression

/// Minimal HTTP/1.1 request encoding and response decoding for the raw `NWConnection` paths in
/// `NetworkTransport` (Cloudflare Anycast pinning and cleartext relays), which bypass URLSession and
/// therefore get none of its framing, keep-alive or content decoding for free.
/// Pure Foundation so it can be compiled and tested on its own.
nonisolated enum HTTP11Codec {
    private static func stripHeaderControlChars(_ raw: String) -> String {
        String(raw.unicodeScalars.filter { scalar in
            let v = scalar.value
            return (v >= 0x20 && v != 0x7F) || v == 0x09
        })
    }

    private static func sanitizeBareHost(_ raw: String) -> String {
        String(raw.unicodeScalars.filter { scalar in
            let v = scalar.value
            guard v > 0x20 && v < 0x7F else { return false }
            switch v {
            case 0x2F, 0x40, 0x3F, 0x23, 0x5C: // '/', '@', '?', '#', '\'
                return false
            default:
                return true
            }
        })
    }

    private static func isValidHTTPToken(_ raw: String) -> Bool {
        guard !raw.isEmpty else { return false }
        for b in raw.utf8 {
            // RFC 7230 tchar: visible ASCII excluding delimiters and control chars
            if b <= 0x20 || b >= 0x7F { return false }
            switch b {
            case UInt8(ascii: "("), UInt8(ascii: ")"), UInt8(ascii: "<"), UInt8(ascii: ">"),
                 UInt8(ascii: "@"), UInt8(ascii: ","), UInt8(ascii: ";"), UInt8(ascii: ":"),
                 UInt8(ascii: "\\"), UInt8(ascii: "\""), UInt8(ascii: "/"), UInt8(ascii: "["),
                 UInt8(ascii: "]"), UInt8(ascii: "?"), UInt8(ascii: "="), UInt8(ascii: "{"),
                 UInt8(ascii: "}"):
                return false
            default:
                continue
            }
        }
        return true
    }

    static func buildRequestHead(_ request: URLRequest, url: URL, bareHost: String, keepAlive: Bool, contentLength: Int64) -> Data {
        let urlComps = URLComponents(url: url, resolvingAgainstBaseURL: true)
        let encodedPath = urlComps?.percentEncodedPath ?? ""
        var path = encodedPath.isEmpty ? "/" : (encodedPath.hasPrefix("/") ? encodedPath : "/" + encodedPath)
        if let encodedQuery = urlComps?.percentEncodedQuery, !encodedQuery.isEmpty {
            path += "?" + encodedQuery
        }
        path = stripHeaderControlChars(path)
            .replacingOccurrences(of: " ", with: "%20")
            .replacingOccurrences(of: "\t", with: "%09")
        let rawMethod = stripHeaderControlChars(request.httpMethod ?? "GET")
        let method = isValidHTTPToken(rawMethod) ? rawMethod : "GET"
        let cleanBareHost = sanitizeBareHost(bareHost)
        let defaultPort = (url.scheme?.lowercased() == "https") ? 443 : 80
        let port = url.port ?? defaultPort
        let hostHeader: String
        if cleanBareHost.contains(":") {
            hostHeader = "[\(cleanBareHost)]:\(port)"
        } else if port == defaultPort {
            hostHeader = cleanBareHost
        } else {
            hostHeader = "\(cleanBareHost):\(port)"
        }

        var lines: [String] = [
            "\(method) \(path) HTTP/1.1",
            "Host: \(hostHeader)",
            keepAlive ? "Connection: keep-alive" : "Connection: close"
        ]
        var hasAcceptEncoding = false
        var hasUserAgent = false
        if let headers = request.allHTTPHeaderFields {
            for (key, value) in headers {
                guard isValidHTTPToken(key) else { continue }
                let lower = key.lowercased()
                if lower == "host" || lower == "connection" || lower == "content-length" || lower == "transfer-encoding" {
                    continue
                }
                if lower == "accept-encoding" { hasAcceptEncoding = true }
                if lower == "user-agent" { hasUserAgent = true }
                lines.append("\(key): \(stripHeaderControlChars(value))")
            }
        }
        if !hasUserAgent {
            let appVer = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.3.4"
            let buildVer = (Bundle.main.infoDictionary?["CFBundleVersion"] as? String) ?? "0"
            lines.append("User-Agent: Multigravity/\(appVer) (iOS; build \(buildVer))")
        }
        // URLSession adds this implicitly; without it the gateway (and Cloudflare) reply uncompressed.
        if !hasAcceptEncoding {
            lines.append("Accept-Encoding: gzip")
        }
        lines.append("Content-Length: \(max(0, contentLength))")
        var data = Data(lines.joined(separator: "\r\n").utf8)
        data.append(Data("\r\n\r\n".utf8))
        return data
    }

    static func buildRequest(_ request: URLRequest, url: URL, bareHost: String, keepAlive: Bool) -> Data {
        let body = request.httpBody ?? Data()
        var data = buildRequestHead(request, url: url, bareHost: bareHost, keepAlive: keepAlive, contentLength: Int64(body.count))
        data.append(body)
        return data
    }

    static let maxBodyBytes = 64 * 1024 * 1024
    static let maxHeaderBytes = 64 * 1024

    /// Collects bytes read from a connection and reports when one complete response has arrived.
    /// The header is parsed once; afterwards only newly received bytes are inspected, so large
    /// responses are not re-copied and re-scanned on every chunk.
    struct ResponseAccumulator {
        private enum Framing {
            case length(Int)
            case chunked
            case untilClose
        }

        private enum ChunkPhase: Equatable {
            case readingSize
            case readingData(remaining: Int)
            case readingTrailers
            case done
        }

        private let expectNoBody: Bool
        private(set) var buffer = Data()
        private var bodyStart: Int?
        private var framing: Framing?
        private var chunkCursor = 0
        private var chunkPhase: ChunkPhase = .readingSize
        private var accumulatedChunkBytes = 0
        private var skippedInterimCount = 0
        private static let maxInterimResponses = 8
        private(set) var hasMalformedHeader = false
        private(set) var mustCloseConnection = false

        init(expectNoBody: Bool = false) {
            self.expectNoBody = expectNoBody
        }

        private static let headerTerminator = Data("\r\n\r\n".utf8)
        private static let crlf = Data("\r\n".utf8)

        var isUntilClose: Bool {
            if case .untilClose = framing { return true }
            return false
        }

        var hasTrailingBytes: Bool {
            guard let start = bodyStart, let framing else { return false }
            switch framing {
            case .length(let n):
                return buffer.count - start > max(0, n)
            case .chunked:
                return chunkPhase == .done && chunkCursor < buffer.count
            case .untilClose:
                return false
            }
        }

        /// Appends a received chunk and returns true once the response is complete (or malformed).
        mutating func append(_ chunk: Data) -> Bool {
            buffer.append(chunk)
            while bodyStart == nil {
                guard let end = buffer.range(of: Self.headerTerminator, in: 0..<buffer.count) else {
                    if buffer.count > HTTP11Codec.maxHeaderBytes {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        return true
                    }
                    return false
                }
                if end.lowerBound > HTTP11Codec.maxHeaderBytes {
                    hasMalformedHeader = true
                    mustCloseConnection = true
                    return true
                }
                guard let parsedHeader = try? HTTP11Codec.parseResponseHeader(
                    buffer.subdata(in: 0..<end.lowerBound),
                    expectNoBody: expectNoBody
                ) else {
                    hasMalformedHeader = true
                    mustCloseConnection = true
                    return true
                }
                // RFC 9110 §15.2: Skip interim 1xx responses (e.g. 100 Continue, 103 Early Hints),
                // except 101 Switching Protocols, so the final response header is framed properly.
                if (100...199).contains(parsedHeader.statusCode) && parsedHeader.statusCode != 101 {
                    skippedInterimCount += 1
                    if skippedInterimCount > Self.maxInterimResponses {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        return true
                    }
                    buffer.removeSubrange(0..<end.upperBound)
                    continue
                }
                bodyStart = end.upperBound
                mustCloseConnection = parsedHeader.mustClose
                switch parsedHeader.framing {
                case .length(let len):
                    if len < 0 || len > Int64(HTTP11Codec.maxBodyBytes) {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        return true
                    }
                    framing = .length(Int(len))
                case .chunked:
                    framing = .chunked
                case .untilClose:
                    framing = .untilClose
                    mustCloseConnection = true
                }
                chunkCursor = end.upperBound
                chunkPhase = .readingSize
                accumulatedChunkBytes = 0
            }
            guard let start = bodyStart, let framing else { return false }
            switch framing {
            case .length(let n):
                return buffer.count - start >= max(0, n)
            case .untilClose:
                return false
            case .chunked:
                return advanceChunkedParser()
            }
        }

        private mutating func advanceChunkedParser() -> Bool {
            while true {
                switch chunkPhase {
                case .done:
                    return true
                case .readingSize:
                    guard chunkCursor < buffer.count,
                          let lineEnd = buffer.range(of: Self.crlf, options: [], in: chunkCursor..<buffer.count) else {
                        if buffer.count - chunkCursor > 4096 {
                            hasMalformedHeader = true
                            mustCloseConnection = true
                            chunkPhase = .done
                            return true
                        }
                        return false
                    }
                    let lineData = buffer.subdata(in: chunkCursor..<lineEnd.lowerBound)
                    chunkCursor = lineEnd.upperBound
                    guard let lineStr = String(data: lineData, encoding: .ascii) else {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        chunkPhase = .done
                        return true
                    }
                    let hexPart = lineStr.split(separator: ";", maxSplits: 1, omittingEmptySubsequences: false)
                        .first
                        .map { $0.trimmingCharacters(in: .whitespaces) } ?? ""
                    guard let chunkSize = HTTP11Codec.parseStrictHexChunkSize(hexPart) else {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        chunkPhase = .done
                        return true
                    }
                    if chunkSize == 0 {
                        chunkPhase = .readingTrailers
                    } else {
                        do {
                            try HTTP11Codec.validateNextChunkLength(
                                chunkSize,
                                currentTotal: accumulatedChunkBytes,
                                maxBytes: HTTP11Codec.maxBodyBytes
                            )
                        } catch {
                            hasMalformedHeader = true
                            mustCloseConnection = true
                            chunkPhase = .done
                            return true
                        }
                        accumulatedChunkBytes += chunkSize
                        chunkPhase = .readingData(remaining: chunkSize)
                    }
                case .readingData(let remaining):
                    let (needed, overflow) = remaining.addingReportingOverflow(2)
                    if overflow || remaining > HTTP11Codec.maxBodyBytes {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        chunkPhase = .done
                        return true
                    }
                    guard buffer.count - chunkCursor >= needed else {
                        return false
                    }
                    let crlfStart = chunkCursor + remaining
                    guard buffer.subdata(in: crlfStart..<(crlfStart + 2)) == Self.crlf else {
                        hasMalformedHeader = true
                        mustCloseConnection = true
                        chunkPhase = .done
                        return true
                    }
                    chunkCursor = crlfStart + 2
                    chunkPhase = .readingSize
                case .readingTrailers:
                    guard buffer.count - chunkCursor >= 2 else {
                        return false
                    }
                    if buffer.subdata(in: chunkCursor..<(chunkCursor + 2)) == Self.crlf {
                        chunkCursor += 2
                        chunkPhase = .done
                        return true
                    }
                    guard let trailerEnd = buffer.range(of: Self.headerTerminator, options: [], in: chunkCursor..<buffer.count) else {
                        if buffer.count - chunkCursor > HTTP11Codec.maxHeaderBytes {
                            hasMalformedHeader = true
                            mustCloseConnection = true
                            chunkPhase = .done
                            return true
                        }
                        return false
                    }
                    chunkCursor = trailerEnd.upperBound
                    chunkPhase = .done
                    return true
                }
            }
        }
    }

    /// Splits a complete raw response into its (de-chunked, decompressed) body and an HTTPURLResponse.
    static func parseResponse(_ data: Data, url: URL, expectNoBody: Bool = false) throws -> (Data, URLResponse) {
        let separator = Data("\r\n\r\n".utf8)
        var cursor = data.startIndex
        var skippedInterim = 0
        var finalParsed: ParsedResponseHeader?
        var bodyOffset = data.endIndex
        while true {
            guard let headerEnd = data.range(of: separator, in: cursor..<data.endIndex),
                  headerEnd.lowerBound - cursor <= maxHeaderBytes else {
                throw URLError(.cannotParseResponse)
            }
            let parsed = try parseResponseHeader(
                data.subdata(in: cursor..<headerEnd.lowerBound),
                expectNoBody: expectNoBody
            )
            if (100...199).contains(parsed.statusCode) && parsed.statusCode != 101 {
                skippedInterim += 1
                if skippedInterim > 8 {
                    throw URLError(.cannotParseResponse)
                }
                cursor = headerEnd.upperBound
                continue
            }
            finalParsed = parsed
            bodyOffset = headerEnd.upperBound
            break
        }
        guard let parsed = finalParsed else {
            throw URLError(.cannotParseResponse)
        }
        var fields = parsed.fields
        func fieldKey(_ name: String) -> String? {
            fields.keys.first { $0.lowercased() == name }
        }

        var body = data.subdata(in: bodyOffset..<data.endIndex)
        if case .chunked = parsed.framing {
            body = try decodeChunkedBody(body)
            if let te = fieldKey("transfer-encoding") { fields.removeValue(forKey: te) }
        } else if case .length(let len) = parsed.framing {
            guard len >= 0 else {
                throw URLError(.cannotParseResponse)
            }
            if Int64(body.count) < len {
                throw URLError(.networkConnectionLost)
            }
            if Int64(body.count) > len {
                body = body.prefix(Int(len))
            }
        }
        if parsed.isGzip && !expectNoBody && !body.isEmpty {
            guard let inflated = gunzip(body) else {
                throw URLError(.cannotDecodeContentData)
            }
            body = inflated
            // Describe the body callers actually receive, as URLSession does after decoding.
            if let ce = fieldKey("content-encoding") { fields.removeValue(forKey: ce) }
        }
        if !expectNoBody, let cl = fieldKey("content-length") {
            fields[cl] = String(body.count)
        }
        let response = HTTPURLResponse(url: url, statusCode: parsed.statusCode, httpVersion: "HTTP/1.1", headerFields: fields)
            ?? URLResponse(url: url, mimeType: nil, expectedContentLength: body.count, textEncodingName: nil)
        return (body, response)
    }

    enum BodyFraming {
        case length(Int64)
        case chunked
        case untilClose
    }

    struct ParsedResponseHeader {
        let statusCode: Int
        let fields: [String: String]
        let framing: BodyFraming
        let isGzip: Bool
        let mustClose: Bool
    }

    static func parseResponseHeader(_ headerData: Data, expectNoBody: Bool = false) throws -> ParsedResponseHeader {
        guard headerData.count <= maxHeaderBytes,
              let headerText = String(data: headerData, encoding: .isoLatin1) else {
            throw URLError(.cannotParseResponse)
        }
        var lines = headerText.split(separator: "\r\n", omittingEmptySubsequences: false).map(String.init)
        guard let statusLine = lines.first else {
            throw URLError(.cannotParseResponse)
        }
        lines.removeFirst()
        let statusParts = statusLine.split(separator: " ")
        guard statusParts.count >= 2,
              statusParts[0].uppercased().hasPrefix("HTTP/"),
              statusParts[1].count == 3,
              let code = Int(statusParts[1]),
              (100...599).contains(code) else {
            throw URLError(.cannotParseResponse)
        }

        var fields: [String: String] = [:]
        var canonicalKeys: [String: String] = [:]
        var transferEncodings: [String] = []
        var sawTransferEncoding = false
        var contentLength: Int64?
        var isGzip = false
        var connectionClose = false

        for line in lines {
            guard let colon = line.firstIndex(of: ":") else {
                if !line.trimmingCharacters(in: .whitespaces).isEmpty {
                    throw URLError(.cannotParseResponse)
                }
                continue
            }
            let rawKey = String(line[..<colon]).trimmingCharacters(in: .whitespaces)
            guard !rawKey.isEmpty else { continue }
            let value = line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces)
            let lowerKey = rawKey.lowercased()
            let lowerVal = value.lowercased()

            if let existingKey = canonicalKeys[lowerKey], let existingVal = fields[existingKey] {
                if lowerKey == "set-cookie" {
                    fields[existingKey] = existingVal + ", " + value
                } else {
                    fields[existingKey] = existingVal + ", " + value
                }
            } else {
                canonicalKeys[lowerKey] = rawKey
                fields[rawKey] = value
            }

            if lowerKey == "transfer-encoding" {
                sawTransferEncoding = true
                let tokens = lowerVal
                    .split(separator: ",")
                    .map { $0.trimmingCharacters(in: .whitespaces) }
                    .filter { !$0.isEmpty }
                transferEncodings.append(contentsOf: tokens)
            } else if lowerKey == "content-length" {
                let parts = lowerVal.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
                guard !parts.isEmpty else {
                    throw URLError(.cannotParseResponse)
                }
                for part in parts {
                    guard !part.isEmpty,
                          part.allSatisfy({ $0.isASCII && $0.isNumber }),
                          let n = Int64(part), n >= 0 else {
                        throw URLError(.cannotParseResponse)
                    }
                    if let existing = contentLength, existing != n {
                        throw URLError(.cannotParseResponse)
                    }
                    contentLength = n
                }
            } else if lowerKey == "content-encoding" {
                let tokens = lowerVal.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
                if tokens.contains("gzip") {
                    isGzip = true
                }
            } else if lowerKey == "connection" {
                let tokens = lowerVal.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
                if tokens.contains("close") {
                    connectionClose = true
                }
            }
        }

        // RFC 9112 §6.3: chunked framing applies ONLY when "chunked" is the final transfer coding.
        // If Transfer-Encoding is present without chunked as the final coding, read until close
        // (never fall back to Content-Length) and never reuse the connection.
        let isChunked = (transferEncodings.last == "chunked")
        var mustClose = connectionClose || (sawTransferEncoding && contentLength != nil)
        let framing: BodyFraming
        if expectNoBody || code == 204 || code == 304 || (100..<200).contains(code) {
            framing = .length(0)
        } else if sawTransferEncoding {
            if isChunked {
                framing = .chunked
            } else {
                framing = .untilClose
                mustClose = true
            }
        } else if let contentLength {
            framing = .length(contentLength)
        } else {
            framing = .untilClose
            mustClose = true
        }

        return ParsedResponseHeader(
            statusCode: code,
            fields: fields,
            framing: framing,
            isGzip: isGzip,
            mustClose: mustClose
        )
    }

    static func makeHTTPResponse(url: URL, header: ParsedResponseHeader, decodedContentLength: Int64?) -> HTTPURLResponse? {
        var fields = header.fields
        func fieldKey(_ name: String) -> String? {
            fields.keys.first { $0.lowercased() == name }
        }
        if case .chunked = header.framing, let te = fieldKey("transfer-encoding") {
            fields.removeValue(forKey: te)
        }
        if header.isGzip, let ce = fieldKey("content-encoding") {
            fields.removeValue(forKey: ce)
        }
        if let decodedContentLength {
            if let cl = fieldKey("content-length") {
                fields[cl] = String(decodedContentLength)
            } else {
                fields["Content-Length"] = String(decodedContentLength)
            }
        }
        return HTTPURLResponse(url: url, statusCode: header.statusCode, httpVersion: "HTTP/1.1", headerFields: fields)
    }

    /// Incremental HTTP/1.1 chunked transfer-encoding decoder for streaming file downloads to disk
    /// without buffering the entire payload in memory.
    struct ChunkedStreamDecoder {
        private enum Phase {
            case readingSize
            case readingData(remaining: Int)
            case readingDataCRLF
            case readingTrailers
            case done
        }

        private var phase: Phase = .readingSize
        private var pending = Data()
        private static let crlf = Data("\r\n".utf8)
        private static let headerTerminator = Data("\r\n\r\n".utf8)

        var isDone: Bool {
            if case .done = phase { return true }
            return false
        }

        mutating func feed(_ bytes: Data, write: (Data) throws -> Void) throws {
            if !bytes.isEmpty {
                pending.append(bytes)
            }
            while true {
                switch phase {
                case .done:
                    return
                case .readingSize:
                    guard let lineEnd = pending.range(of: Self.crlf) else {
                        if pending.count > 4096 {
                            throw URLError(.cannotParseResponse)
                        }
                        return
                    }
                    let lineData = pending.subdata(in: pending.startIndex..<lineEnd.lowerBound)
                    pending = Data(pending[lineEnd.upperBound...])
                    guard let lineStr = String(data: lineData, encoding: .ascii) else {
                        throw URLError(.cannotParseResponse)
                    }
                    let hexPart = lineStr.split(separator: ";", maxSplits: 1, omittingEmptySubsequences: false)
                        .first
                        .map { $0.trimmingCharacters(in: .whitespaces) } ?? ""
                    guard let chunkSize = HTTP11Codec.parseStrictHexChunkSize(hexPart) else {
                        throw URLError(.cannotParseResponse)
                    }
                    if chunkSize == 0 {
                        phase = .readingTrailers
                    } else {
                        phase = .readingData(remaining: chunkSize)
                    }
                case .readingData(let remaining):
                    guard !pending.isEmpty else { return }
                    let take = min(remaining, pending.count)
                    try write(Data(pending.prefix(take)))
                    pending = Data(pending.dropFirst(take))
                    let left = remaining - take
                    phase = (left == 0) ? .readingDataCRLF : .readingData(remaining: left)
                case .readingDataCRLF:
                    guard pending.count >= 2 else { return }
                    guard pending.prefix(2) == Self.crlf else {
                        throw URLError(.cannotParseResponse)
                    }
                    pending = Data(pending.dropFirst(2))
                    phase = .readingSize
                case .readingTrailers:
                    guard pending.count >= 2 else { return }
                    if pending.prefix(2) == Self.crlf {
                        pending = Data(pending.dropFirst(2))
                        phase = .done
                        return
                    }
                    guard let trailerEnd = pending.range(of: Self.headerTerminator) else {
                        if pending.count > 65_536 {
                            throw URLError(.cannotParseResponse)
                        }
                        return
                    }
                    pending = Data(pending[trailerEnd.upperBound...])
                    phase = .done
                    return
                }
            }
        }
    }

    static func decodeChunkedBody(_ data: Data) throws -> Data {
        var unchunked = Data()
        var offset = data.startIndex
        let crlf = Data("\r\n".utf8)
        let headerTerminator = Data("\r\n\r\n".utf8)
        var sawTerminator = false

        while offset < data.endIndex {
            guard let range = data.range(of: crlf, options: [], in: offset..<data.endIndex) else {
                throw URLError(.cannotParseResponse)
            }
            let sizeData = data.subdata(in: offset..<range.lowerBound)
            guard let sizeStr = String(data: sizeData, encoding: .ascii)?.trimmingCharacters(in: .whitespaces) else {
                throw URLError(.cannotParseResponse)
            }
            if sizeStr.isEmpty {
                throw URLError(.cannotParseResponse)
            }
            let hexStr = (sizeStr.split(separator: ";").first.map(String.init) ?? sizeStr)
                .trimmingCharacters(in: .whitespaces)
            guard let chunkSize = parseStrictHexChunkSize(hexStr) else {
                throw URLError(.cannotParseResponse)
            }
            if chunkSize == 0 {
                let trailerStart = range.upperBound
                guard trailerStart + 2 <= data.endIndex else {
                    throw URLError(.networkConnectionLost)
                }
                if data.subdata(in: trailerStart..<(trailerStart + 2)) != crlf {
                    guard data.range(of: headerTerminator, options: [], in: trailerStart..<data.endIndex) != nil else {
                        throw URLError(.networkConnectionLost)
                    }
                }
                sawTerminator = true
                break
            }
            let chunkStart = range.upperBound
            let (chunkEnd, overflow) = chunkStart.addingReportingOverflow(chunkSize)
            guard !overflow, chunkSize <= maxBodyBytes, unchunked.count + chunkSize <= maxBodyBytes, chunkEnd + 2 <= data.endIndex else {
                throw URLError(.cannotParseResponse)
            }
            guard data.subdata(in: chunkEnd..<(chunkEnd + 2)) == crlf else {
                throw URLError(.cannotParseResponse)
            }
            unchunked.append(data.subdata(in: chunkStart..<chunkEnd))
            offset = chunkEnd + 2
        }
        guard sawTerminator else {
            throw URLError(.networkConnectionLost)
        }
        return unchunked
    }

    /// Decodes a gzip (RFC 1952) member with bounded streaming decompression to prevent gzip-bomb OOMs.
    /// Foundation's `COMPRESSION_ZLIB` algorithm is raw DEFLATE, so the gzip header and trailer are handled here.
    static func gunzip(_ data: Data) -> Data? {
        let bytes = [UInt8](data)
        guard bytes.count >= 18, bytes[0] == 0x1f, bytes[1] == 0x8b, bytes[2] == 8 else { return nil }
        let n = bytes.count
        let expectedSize = UInt32(bytes[n - 4]) | UInt32(bytes[n - 3]) << 8 | UInt32(bytes[n - 2]) << 16 | UInt32(bytes[n - 1]) << 24
        guard Int(expectedSize) <= maxBodyBytes else { return nil }
        let flags = bytes[3]
        var pos = 10
        if flags & 0x04 != 0 { // FEXTRA
            guard pos + 2 <= n - 8 else { return nil }
            let extraLen = Int(bytes[pos]) + (Int(bytes[pos + 1]) << 8)
            pos += 2 + extraLen
        }
        if flags & 0x08 != 0 { // FNAME
            while pos < n - 8 && bytes[pos] != 0 { pos += 1 }
            guard pos < n - 8 else { return nil }
            pos += 1
        }
        if flags & 0x10 != 0 { // FCOMMENT
            while pos < n - 8 && bytes[pos] != 0 { pos += 1 }
            guard pos < n - 8 else { return nil }
            pos += 1
        }
        if flags & 0x02 != 0 { // FHCRC
            pos += 2
        }
        guard pos >= 10, pos <= n - 8 else { return nil }

        let compSlice = Array(bytes[pos..<(n - 8)])
        if compSlice.isEmpty {
            return expectedSize == 0 ? Data() : nil
        }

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
            return nil
        }
        defer { compression_stream_destroy(&stream) }

        let chunkSize = 64 * 1024
        var dstBuffer = [UInt8](repeating: 0, count: chunkSize)
        var output = Data()
        output.reserveCapacity(min(Int(expectedSize), 256 * 1024))

        let decodeOK: Bool = compSlice.withUnsafeBufferPointer { srcBuf in
            guard let srcBase = srcBuf.baseAddress else { return false }
            stream.src_ptr = srcBase
            stream.src_size = srcBuf.count

            while true {
                let status: compression_status = dstBuffer.withUnsafeMutableBufferPointer { dstBuf in
                    stream.dst_ptr = dstBuf.baseAddress!
                    stream.dst_size = dstBuf.count
                    return compression_stream_process(&stream, Int32(COMPRESSION_STREAM_FINALIZE.rawValue))
                }
                let produced = chunkSize - stream.dst_size
                if produced > 0 {
                    if output.count + produced > maxBodyBytes {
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

        guard decodeOK, UInt32(truncatingIfNeeded: output.count) == expectedSize else {
            return nil
        }
        return output
    }

    /// Validates one or more HTTP/1.1 `Content-Length` header values (rejecting negatives, non-digits,
    /// conflicting values, or sizes exceeding `maxBytes`).
    static func validatedContentLength(values: [String], maxBytes: Int) throws -> Int {
        var resolved: Int?
        for rawVal in values {
            for part in rawVal.split(separator: ",", omittingEmptySubsequences: false) {
                let trimmed = part.trimmingCharacters(in: .whitespaces)
                guard !trimmed.isEmpty,
                      trimmed.unicodeScalars.allSatisfy({ $0.value >= 0x30 && $0.value <= 0x39 }),
                      let parsed = Int(trimmed),
                      parsed >= 0 else {
                    throw URLError(.cannotParseResponse)
                }
                guard parsed <= maxBytes else {
                    throw URLError(.dataLengthExceedsMaximum)
                }
                if let prev = resolved, prev != parsed {
                    throw URLError(.cannotParseResponse)
                }
                resolved = parsed
            }
        }
        guard let resolved else {
            throw URLError(.cannotParseResponse)
        }
        return resolved
    }

    /// Overflow-safe bound check for an incoming HTTP/1.1 chunked transfer-encoding chunk size.
    static func validateNextChunkLength(_ chunkLen: Int, currentTotal: Int, maxBytes: Int) throws {
        guard chunkLen >= 0, currentTotal >= 0, maxBytes >= 0 else {
            throw URLError(.cannotParseResponse)
        }
        guard chunkLen <= maxBytes, currentTotal <= maxBytes - chunkLen else {
            throw URLError(.dataLengthExceedsMaximum)
        }
    }

    /// Strict RFC 9112 §7.1 chunk-size parser (`1*HEXDIG`): rejects leading signs (`+`/`-`) and non-hex characters.
    static func parseStrictHexChunkSize(_ raw: String) -> Int? {
        guard !raw.isEmpty,
              raw.unicodeScalars.allSatisfy({
                  ($0.value >= 0x30 && $0.value <= 0x39)
                      || ($0.value >= 0x41 && $0.value <= 0x46)
                      || ($0.value >= 0x61 && $0.value <= 0x66)
              }),
              let parsed = Int(raw, radix: 16),
              parsed >= 0 else {
            return nil
        }
        return parsed
    }

    /// Returns true if `raw` contains any ASCII C0 control character (`0x00...0x1F`) or DEL (`0x7F`).
    static func containsASCIIControlCharacter(_ raw: String) -> Bool {
        raw.unicodeScalars.contains { scalar in
            let v = scalar.value
            return v < 0x20 || v == 0x7F
        }
    }

    /// Validates that `raw` contains only ASCII characters allowed by `allowed` and well-formed `%XX` escapes
    /// so assigning `URLComponents.percentEncodedQuery` or `percentEncodedFragment` cannot trigger a Foundation `fatalError`.
    static func isValidPercentEncoded(_ raw: String, allowed: CharacterSet) -> Bool {
        let bytes = Array(raw.utf8)
        var i = 0
        while i < bytes.count {
            let b = bytes[i]
            if b == 0x25 { // '%'
                guard i + 2 < bytes.count else { return false }
                let h1 = bytes[i + 1]
                let h2 = bytes[i + 2]
                let isHex: (UInt8) -> Bool = {
                    ($0 >= 0x30 && $0 <= 0x39)
                        || ($0 >= 0x41 && $0 <= 0x46)
                        || ($0 >= 0x61 && $0 <= 0x66)
                }
                guard isHex(h1), isHex(h2) else { return false }
                i += 3
                continue
            }
            guard b < 0x80,
                  let scalar = UnicodeScalar(Int(b)),
                  allowed.contains(scalar) else {
                return false
            }
            i += 1
        }
        return true
    }

    /// Parses a raw HTTP query string into key/value pairs without ever crashing on malformed percent-escapes
    /// or non-ASCII/unencoded characters (where `URLComponents.percentEncodedQuery = raw` would `fatalError`).
    static func safeParseQueryParams(_ rawQuery: String?) -> [String: String] {
        guard let rawQuery, !rawQuery.isEmpty else { return [:] }
        if isValidPercentEncoded(rawQuery, allowed: .urlQueryAllowed) {
            var comps = URLComponents()
            comps.percentEncodedQuery = rawQuery
            var out: [String: String] = [:]
            for item in comps.queryItems ?? [] {
                out[item.name] = item.value ?? ""
            }
            return out
        }
        var out: [String: String] = [:]
        for pair in rawQuery.split(separator: "&", omittingEmptySubsequences: true) {
            let rawName: Substring
            let rawValue: Substring
            if let eq = pair.firstIndex(of: "=") {
                rawName = pair[..<eq]
                rawValue = pair[pair.index(after: eq)...]
            } else {
                rawName = pair
                rawValue = ""
            }
            let decodeComponent: (Substring) -> String = { sub in
                let s = String(sub)
                return s.removingPercentEncoding ?? s
            }
            let name = decodeComponent(rawName)
            if !name.isEmpty {
                out[name] = decodeComponent(rawValue)
            }
        }
        return out
    }
}
