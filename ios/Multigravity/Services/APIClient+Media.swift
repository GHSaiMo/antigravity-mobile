import Foundation

public enum GatewayImagePreviewMode: String {
    /// Chat bubble tier (~40-90KB, <=720px normal / <=480px short-side tall).
    case thumb = "thumb"
    /// Fullscreen & share preview tier (~150-450KB, <=1600px normal / <=1080px short-side tall).
    case full = "1"
}

extension APIClient {
    /// Returns a gateway preview URL for `/api/v1/files/raw` endpoints; non-gateway URLs pass through unchanged.
    public func previewMediaURL(_ url: URL, mode: GatewayImagePreviewMode) -> URL {
        guard !url.isFileURL,
              let scheme = url.scheme?.lowercased(), (scheme == "http" || scheme == "https"),
              var comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
              comps.path.hasSuffix("/api/v1/files/raw") else {
            return url
        }
        var items = (comps.queryItems ?? []).filter { $0.name.lowercased() != "preview" }
        items.append(URLQueryItem(name: "preview", value: mode.rawValue))
        comps.queryItems = items
        return comps.url ?? url
    }

    /// Strips any `preview` query parameter from a `/api/v1/files/raw` URL so original file downloads stay untouched.
    public func originalMediaURL(_ url: URL) -> URL {
        guard !url.isFileURL,
              var comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
              comps.path.hasSuffix("/api/v1/files/raw"),
              let items = comps.queryItems,
              items.contains(where: { $0.name.lowercased() == "preview" }) else {
            return url
        }
        let filtered = items.filter { $0.name.lowercased() != "preview" }
        comps.queryItems = filtered.isEmpty ? nil : filtered
        return comps.url ?? url
    }

    /// Resolves a raw media/image URI into a loadable HTTP URL for the mobile client.
    /// Authentication is injected via HTTP `Authorization: Bearer` header in `NetworkTransport` (never in query URLs).
    public nonisolated func resolveMediaURL(_ raw: String, baseURL: URL, cascadeId: String? = nil) -> String {
        var clean = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if clean.hasPrefix("MEDIA:") {
            clean = String(clean.dropFirst(6)).trimmingCharacters(in: .whitespaces)
        }
        clean = clean.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
        if clean.hasPrefix("data:image/") { return clean }

        let cleanCascadeId: String? = {
            let trimmed = (cascadeId ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty,
                  !trimmed.hasPrefix("local_draft_"),
                  !trimmed.hasPrefix("draft_") else {
                return nil
            }
            return trimmed
        }()
        
        if clean.hasPrefix("http://") || clean.hasPrefix("https://") {
            if var comps = URLComponents(string: clean) {
                var items = comps.queryItems ?? []
                let origCount = items.count
                items = items.filter { item in
                    let n = item.name.lowercased()
                    return n != "auth_token" && n != "device_token"
                }
                var changed = (items.count != origCount)
                if let cid = cleanCascadeId,
                   comps.path.hasSuffix("/api/v1/files/raw"),
                   comps.host?.lowercased() == baseURL.host?.lowercased(),
                   !items.contains(where: { $0.name.lowercased() == "cascade_id" && !($0.value ?? "").isEmpty }) {
                    items.append(URLQueryItem(name: "cascade_id", value: cid))
                    changed = true
                }
                if changed {
                    comps.queryItems = items.isEmpty ? nil : items
                    return comps.url?.absoluteString ?? clean
                }
            }
            return clean
        }
        
        if clean.hasPrefix("/static/") {
            let base = baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            return "\(base)\(clean)"
        }

        if clean.hasPrefix("/api/v1/files/raw") {
            let base = baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            let combined = "\(base)\(clean)"
            if let cid = cleanCascadeId, var comps = URLComponents(string: combined) {
                var items = comps.queryItems ?? []
                if !items.contains(where: { $0.name.lowercased() == "cascade_id" && !($0.value ?? "").isEmpty }) {
                    items.append(URLQueryItem(name: "cascade_id", value: cid))
                    comps.queryItems = items
                    return comps.url?.absoluteString ?? combined
                }
            }
            return combined
        }
        
        clean = stripFileSchemeForGateway(clean)
        
        var comps = URLComponents(url: baseURL.appendingPathComponent("api/v1/files/raw"), resolvingAgainstBaseURL: false)
        var queryItems = [URLQueryItem(name: "uri", value: clean)]
        if let cid = cleanCascadeId {
            queryItems.append(URLQueryItem(name: "cascade_id", value: cid))
        }
        comps?.queryItems = queryItems
        return comps?.url?.absoluteString ?? clean
    }

    private nonisolated static let imageExtractRegexes: [NSRegularExpression] = [
        #"\[!\[.*?\]\((?:[^\s\)]+)\)\]\((https?://[^\s\)]+|/static/[^\s\)]+|file://[^\s\)]+|/[^\s\)]+)\)"#,
        #"!\[.*?\]\((https?://[^\s\)]+|/static/[^\s\)]+|file://[^\s\)]+|/[^\s\)]+)\)"#,
        #"(?:^|\s)MEDIA:([^\s\)\<\>\"\'\`]+)"#,
        #"\[.*?\]\((https?://[^\s\)]+\.(?:png|jpg|jpeg|webp|gif|svg|bmp|heic|ico)|file://[^\s\)]+\.(?:png|jpg|jpeg|webp|gif|svg|bmp|heic|ico)|/[^\s\)]+\.(?:png|jpg|jpeg|webp|gif|svg|bmp|heic|ico))\)"#
    ].compactMap { try? NSRegularExpression(pattern: $0, options: [.caseInsensitive]) }

    /// Extracts potential image URLs or media paths from text if not already populated.
    public func extractImageURLs(from text: String) -> [String] {
        guard !text.isEmpty else { return [] }
        var urls: [String] = []
        let nsRange = NSRange(text.startIndex..<text.endIndex, in: text)

        for regex in Self.imageExtractRegexes {
            let matches = regex.matches(in: text, range: nsRange)
            for match in matches {
                if match.numberOfRanges > 1, let range = Range(match.range(at: 1), in: text) {
                    let candidate = String(text[range])
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                        .trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
                    if !candidate.isEmpty && !urls.contains(candidate) {
                        urls.append(candidate)
                    }
                }
            }
        }
        return urls
    }

    // Fetch file or artifact content from Gateway
    public func fetchFileContent(uri: String, cascadeId: String? = nil, baseURL: URL) async throws -> FileContentResponse {
        var components = URLComponents(url: baseURL.appendingPathComponent("api/v1/files/content"), resolvingAgainstBaseURL: false)
        var queryItems: [URLQueryItem] = [URLQueryItem(name: "uri", value: uri)]
        if let cascadeId = cascadeId, !cascadeId.isEmpty {
            queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
        }
        components?.queryItems = queryItems
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 15.0

        let fileLabel = Self.diagnosticFileLabel(from: uri)
        let routeHost = baseURL.host ?? "unknown"
        let viaE2EE = E2EECrypto.shared.shouldEncrypt(url: endpoint)
        let startedAt = CFAbsoluteTimeGetCurrent()
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            let ms = Int((CFAbsoluteTimeGetCurrent() - startedAt) * 1000)
            if !(error is CancellationError) && (error as? URLError)?.code != .cancelled {
                DiagnosticLogStore.shared.recordError(
                    tag: "File",
                    message: "fetchFileContent failed file=\(fileLabel) host=\(routeHost) e2ee=\(viaE2EE) ms=\(ms)",
                    error: error
                )
            }
            throw error
        }
        let ms = Int((CFAbsoluteTimeGetCurrent() - startedAt) * 1000)
        guard let httpResp = response as? HTTPURLResponse else {
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "fetchFileContent invalid response file=\(fileLabel) host=\(routeHost) ms=\(ms)",
                level: "ERROR"
            )
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
            }
            let msg = Self.formattedServerErrorMessage(data: data, headers: httpResp.allHeaderFields, statusCode: httpResp.statusCode)
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "fetchFileContent HTTP \(httpResp.statusCode) file=\(fileLabel) host=\(routeHost) e2ee=\(viaE2EE) ms=\(ms): \(msg)",
                level: "ERROR"
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        if ms >= 2000 {
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "fetchFileContent slow file=\(fileLabel) bytes=\(data.count) host=\(routeHost) e2ee=\(viaE2EE) ms=\(ms)",
                level: "WARN"
            )
        }
        do {
            return try JSONDecoder().decode(FileContentResponse.self, from: data)
        } catch {
            DiagnosticLogStore.shared.recordError(
                tag: "File",
                message: "fetchFileContent decode failed file=\(fileLabel) bytes=\(data.count) ms=\(ms)",
                error: error
            )
            throw APIError.decodingError(error.localizedDescription)
        }
    }
    
    // Download raw file or document (e.g. PPTX, PDF, DOCX, HTML, PNG, JPG) from Gateway with ETag revalidation, progress reporting, and local caching
    public func downloadFile(
        uri: String,
        cascadeId: String? = nil,
        baseURL: URL,
        revalidateCache: Bool = true,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)? = nil
    ) async throws -> (localURL: URL, fileName: String) {
        // Demo mode: serve files from the built-in demo gateway (background sessions bypass URLProtocol).
        if DemoGateway.isEnabled {
            var path = uri
            if let comps = URLComponents(string: uri),
               let p = comps.queryItems?.first(where: { $0.name == "uri" || $0.name == "path" })?.value {
                path = p
            }
            guard let file = DemoGateway.shared.fileData(forPath: path) else {
                throw APIError.serverError(statusCode: 404, message: "file not found")
            }
            let tmp = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            try file.data.write(to: tmp)
            onProgress?(1, Int64(file.data.count), Int64(file.data.count))
            let cached = try DocumentCacheManager.shared.saveToCache(
                from: tmp,
                for: uri,
                fileName: file.name,
                cascadeId: cascadeId
            )
            return (cached, file.name)
        }
        
        let initialFileName: String = {
            let stripSuffix: (String) -> String = { s in
                let noHash = s.split(separator: "#", maxSplits: 1).first.map(String.init) ?? s
                return noHash.split(separator: "?", maxSplits: 1).first.map(String.init) ?? noHash
            }
            if let comps = URLComponents(string: uri),
               let paramUri = comps.queryItems?.first(where: { $0.name == "uri" })?.value, !paramUri.isEmpty {
                let cleanParam = stripSuffix(paramUri)
                let fn = (cleanParam as NSString).lastPathComponent.removingPercentEncoding ?? (cleanParam as NSString).lastPathComponent
                if !fn.isEmpty && fn != "raw" { return fn }
            }
            let cleanUri = stripSuffix(uri)
            let last = (cleanUri as NSString).lastPathComponent.removingPercentEncoding ?? (cleanUri as NSString).lastPathComponent
            return (last.isEmpty || last == "raw") ? "document" : last
        }()
        
        let cachedEntry: DocumentCacheManager.CachedDocumentEntry? = {
            guard !initialFileName.isEmpty else { return nil }
            return DocumentCacheManager.shared.getCachedDocument(
                for: uri,
                fileName: initialFileName,
                cascadeId: cascadeId
            )
        }()
        
        if !revalidateCache, let cachedEntry {
            return (cachedEntry.url, cachedEntry.fileName ?? initialFileName)
        }
        
        let endpoint: URL
        let isDirectHttp = uri.hasPrefix("http://") || uri.hasPrefix("https://")
        if isDirectHttp, let directURL = URL(string: uri) {
            // Document/image download sheets (QuickLookPreviewSheet) must always fetch the original untouched file.
            var resolvedDirect = originalMediaURL(directURL)
            if let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty,
               Self.isSameGatewayHost(resolvedDirect, gateway: baseURL),
               var comps = URLComponents(url: resolvedDirect, resolvingAgainstBaseURL: false),
               comps.path.hasSuffix("/api/v1/files/raw") {
                var items = comps.queryItems ?? []
                let hasCascade = items.contains { $0.name.lowercased() == "cascade_id" && !($0.value ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                if !hasCascade {
                    items.append(URLQueryItem(name: "cascade_id", value: cid))
                    comps.queryItems = items
                    if let updated = comps.url {
                        resolvedDirect = updated
                    }
                }
            }
            endpoint = resolvedDirect
        } else {
            var cleanPath = uri.trimmingCharacters(in: .whitespacesAndNewlines)
            if cleanPath.hasPrefix("MEDIA:") {
                cleanPath = String(cleanPath.dropFirst(6)).trimmingCharacters(in: .whitespaces)
            }
            cleanPath = stripFileSchemeForGateway(cleanPath)
            cleanPath = cleanPath.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
            
            var components = URLComponents(url: baseURL.appendingPathComponent("api/v1/files/raw"), resolvingAgainstBaseURL: false)
            var queryItems: [URLQueryItem] = [URLQueryItem(name: "uri", value: cleanPath)]
            if let cascadeId = cascadeId, !cascadeId.isEmpty {
                queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
            }
            components?.queryItems = queryItems
            guard let builtUrl = components?.url else {
                throw APIError.invalidURL
            }
            endpoint = builtUrl
        }
        
        let attachCredentials = !isDirectHttp || Self.isSameGatewayHost(endpoint, gateway: baseURL)

        func performDownload(ifNoneMatch: String?) async throws -> (URL, HTTPURLResponse) {
            var request = URLRequest(url: endpoint)
            request.httpMethod = "GET"
            request.timeoutInterval = 60.0
            request.cachePolicy = .reloadIgnoringLocalCacheData
            if let etag = ifNoneMatch, !etag.isEmpty {
                request.setValue(etag, forHTTPHeaderField: "If-None-Match")
            }
            if attachCredentials,
               let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty {
                request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
            return try await transport.download(
                request: request,
                allowE2EE: attachCredentials || NetworkTransport.isConfiguredGatewayOrigin(endpoint),
                onProgress: onProgress
            )
        }

        let cachedFallback: (localURL: URL, fileName: String)? = {
            guard let cachedEntry,
                  FileManager.default.fileExists(atPath: cachedEntry.url.path) else { return nil }
            let size = ((try? FileManager.default.attributesOfItem(atPath: cachedEntry.url.path))?[.size] as? Int64) ?? 0
            guard size > 0 else { return nil }
            return (cachedEntry.url, cachedEntry.fileName ?? initialFileName)
        }()

        let dlStartedAt = CFAbsoluteTimeGetCurrent()
        let dlHost = endpoint.host ?? baseURL.host ?? "unknown"
        let dlE2EE = (attachCredentials || NetworkTransport.isConfiguredGatewayOrigin(endpoint)) && E2EECrypto.shared.shouldEncrypt(url: endpoint)
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var tempDownloadedURL: URL
        var httpResp: HTTPURLResponse
        do {
            (tempDownloadedURL, httpResp) = try await performDownload(ifNoneMatch: cachedEntry?.etag)
        } catch {
            if error is CancellationError || (error as? URLError)?.code == .cancelled {
                throw error
            }
            let ms = Int((CFAbsoluteTimeGetCurrent() - dlStartedAt) * 1000)
            DiagnosticLogStore.shared.recordError(
                tag: "File",
                message: "downloadFile failed file=\(initialFileName) host=\(dlHost) e2ee=\(dlE2EE) ms=\(ms) fallbackCache=\(cachedFallback != nil)",
                error: error
            )
            if let cachedFallback {
                return cachedFallback
            }
            throw error
        }

        if httpResp.statusCode == 304 {
            try? FileManager.default.removeItem(at: tempDownloadedURL)
            if let cachedFallback {
                let refreshedETag = httpResp.value(forHTTPHeaderField: "ETag")?.trimmingCharacters(in: .whitespacesAndNewlines)
                if let refreshedETag, !refreshedETag.isEmpty {
                    DocumentCacheManager.shared.updateCachedMetadata(
                        for: cachedFallback.localURL,
                        etag: refreshedETag,
                        fileName: cachedFallback.fileName
                    )
                }
                return cachedFallback
            }
            // Cached file was evicted mid-flight; re-download unconditionally once.
            (tempDownloadedURL, httpResp) = try await performDownload(ifNoneMatch: nil)
        }

        if (502...504).contains(httpResp.statusCode), let cachedFallback {
            try? FileManager.default.removeItem(at: tempDownloadedURL)
            return cachedFallback
        }
        
        guard (200...299).contains(httpResp.statusCode) else {
            let errData = NetworkTransport.readBoundedFilePrefix(at: tempDownloadedURL, maxBytes: 8192) ?? Data()
            try? FileManager.default.removeItem(at: tempDownloadedURL)
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: errData, response: httpResp)
            }
            let msg = Self.formattedServerErrorMessage(data: errData, headers: httpResp.allHeaderFields, statusCode: httpResp.statusCode)
            let ms = Int((CFAbsoluteTimeGetCurrent() - dlStartedAt) * 1000)
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "downloadFile HTTP \(httpResp.statusCode) file=\(initialFileName) host=\(dlHost) e2ee=\(dlE2EE) ms=\(ms): \(msg)",
                level: "ERROR"
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        
        // Extract filename from Content-Disposition header if available
        var filename: String? = nil
        if let disp = httpResp.value(forHTTPHeaderField: "Content-Disposition") {
            let extractParamValue: (String.Index) -> String = { startIdx in
                let remainder = String(disp[startIdx...])
                let firstPart = remainder.split(separator: ";", maxSplits: 1, omittingEmptySubsequences: false).first.map(String.init) ?? remainder
                return firstPart.trimmingCharacters(in: CharacterSet(charactersIn: "\"' \t\r\n"))
            }
            if let idx = disp.range(of: "filename*=UTF-8''", options: .caseInsensitive) {
                let encoded = extractParamValue(idx.upperBound)
                filename = encoded.removingPercentEncoding ?? encoded
            } else if let idx = disp.range(of: "filename=", options: .caseInsensitive) {
                let raw = extractParamValue(idx.upperBound)
                filename = raw.removingPercentEncoding ?? raw
            }
        }
        if let rawName = filename {
            let sanitized = (rawName.replacingOccurrences(of: "\\", with: "/") as NSString)
                .lastPathComponent
                .trimmingCharacters(in: .whitespacesAndNewlines)
            filename = (sanitized.isEmpty || sanitized == "." || sanitized == "..") ? nil : sanitized
        }
        if filename == nil || filename?.isEmpty == true {
            filename = initialFileName
        }
        let resolvedFileName = filename?.isEmpty == false ? filename! : "document"
        let responseETag = httpResp.value(forHTTPHeaderField: "ETag")?.trimmingCharacters(in: .whitespacesAndNewlines)

        // Validate non-empty downloaded body BEFORE persisting to DocumentCacheManager so a 0-byte
        // truncated/broken response never overwrites or poisons a valid cached document.
        let tempAttrs = try? FileManager.default.attributesOfItem(atPath: tempDownloadedURL.path)
        let fileSize = (tempAttrs?[.size] as? Int64) ?? 0
        let dlMs = Int((CFAbsoluteTimeGetCurrent() - dlStartedAt) * 1000)
        if fileSize == 0 {
            try? FileManager.default.removeItem(at: tempDownloadedURL)
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "downloadFile empty body file=\(resolvedFileName) host=\(dlHost) ms=\(dlMs)",
                level: "ERROR"
            )
            throw APIError.serverError(statusCode: 500, message: String(localized: "下载的文件为空"))
        }

        // Save persistently to DocumentCacheManager along with ETag metadata
        let cachedURL = try DocumentCacheManager.shared.saveToCache(
            from: tempDownloadedURL,
            for: uri,
            fileName: resolvedFileName,
            cascadeId: cascadeId,
            etag: responseETag
        )
        if dlMs >= 3000 {
            DiagnosticLogStore.shared.record(
                tag: "File",
                message: "downloadFile slow file=\(resolvedFileName) bytes=\(fileSize) host=\(dlHost) e2ee=\(dlE2EE) ms=\(dlMs)",
                level: "WARN"
            )
        }
        
        return (cachedURL, resolvedFileName)
    }

    public func fetchWeChatChatArchive(uri: String, cascadeId: String? = nil, baseURL: URL) async throws -> WeChatChatArchive {
        var components = URLComponents(url: baseURL.appendingPathComponent("api/v1/files/wechat-chat"), resolvingAgainstBaseURL: false)
        var queryItems: [URLQueryItem] = [URLQueryItem(name: "uri", value: normalizeFileURIForGateway(uri))]
        if let cascadeId = cascadeId, !cascadeId.isEmpty {
            queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
        }
        components?.queryItems = queryItems
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 30.0

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
            }
            let msg = Self.formattedServerErrorMessage(data: data, headers: httpResp.allHeaderFields, statusCode: httpResp.statusCode)
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        do {
            return try JSONDecoder().decode(WeChatChatArchive.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    public func zipEntryURL(uri: String, entry: String, cascadeId: String? = nil, baseURL: URL, thumb: Bool = false) -> URL? {
        var components = URLComponents(url: baseURL.appendingPathComponent("api/v1/files/zip-entry"), resolvingAgainstBaseURL: false)
        var queryItems: [URLQueryItem] = [
            URLQueryItem(name: "uri", value: normalizeFileURIForGateway(uri)),
            URLQueryItem(name: "entry", value: entry)
        ]
        if let cascadeId = cascadeId, !cascadeId.isEmpty {
            queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
        }
        if thumb {
            queryItems.append(URLQueryItem(name: "thumb", value: "1"))
        }
        components?.queryItems = queryItems
        return components?.url
    }

    public func fetchZipEntryData(
        uri: String,
        entry: String,
        cascadeId: String? = nil,
        baseURL: URL,
        thumb: Bool = false
    ) async throws -> Data {
        guard let endpoint = zipEntryURL(
            uri: uri,
            entry: entry,
            cascadeId: cascadeId,
            baseURL: baseURL,
            thumb: thumb
        ) else {
            throw APIError.invalidURL
        }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 25.0

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
            }
            let msg = Self.formattedServerErrorMessage(data: data, headers: httpResp.allHeaderFields, statusCode: httpResp.statusCode)
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return data
    }

    private nonisolated func stripFileSchemeForGateway(_ raw: String) -> String {
        guard raw.count >= 7, raw.prefix(7).lowercased() == "file://" else { return raw }
        var dropped = String(raw.dropFirst(7))
        // Per RFC 8089, strip optional "localhost" authority when followed by a path separator.
        if dropped.count > 9, dropped.prefix(9).lowercased() == "localhost" {
            let nextChar = dropped[dropped.index(dropped.startIndex, offsetBy: 9)]
            if nextChar == "/" || nextChar == "\\" {
                dropped = String(dropped.dropFirst(9))
            }
        }
        // Preserve Windows drive paths cleanly: "file:///D:/a.png" -> "D:/a.png" (avoid leading "/D:/a.png").
        let utf8 = Array(dropped.utf8)
        if utf8.count >= 3,
           (utf8[0] == UInt8(ascii: "/") || utf8[0] == UInt8(ascii: "\\")),
           ((utf8[1] >= UInt8(ascii: "A") && utf8[1] <= UInt8(ascii: "Z")) || (utf8[1] >= UInt8(ascii: "a") && utf8[1] <= UInt8(ascii: "z"))),
           (utf8[2] == UInt8(ascii: ":") ||
            (utf8.count >= 5 && utf8[2] == UInt8(ascii: "%") && utf8[3] == UInt8(ascii: "3") && (utf8[4] == UInt8(ascii: "A") || utf8[4] == UInt8(ascii: "a")))) {
            return String(dropped.dropFirst())
        }
        return dropped
    }

    private static func diagnosticFileLabel(from uri: String) -> String {
        let stripped = uri.split(separator: "#", maxSplits: 1).first
            .flatMap { $0.split(separator: "?", maxSplits: 1).first }
            .map(String.init) ?? uri
        let unescaped = stripped.removingPercentEncoding ?? stripped
        let base = (unescaped as NSString).lastPathComponent
        let clean = base.isEmpty || base == "/" ? unescaped : base
        return String(DiagnosticLogStore.sanitize(clean).prefix(80))
    }

    private func normalizeFileURIForGateway(_ uri: String) -> String {
        var cleanPath = uri.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleanPath.hasPrefix("MEDIA:") {
            cleanPath = String(cleanPath.dropFirst(6)).trimmingCharacters(in: .whitespaces)
        }
        cleanPath = stripFileSchemeForGateway(cleanPath)
        return cleanPath.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
    }
    
}
