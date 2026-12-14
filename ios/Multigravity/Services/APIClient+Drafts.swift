import Foundation

extension APIClient {
    // MARK: - Roaming Drafts API (/gateway/drafts)

    /// Fetches active roaming drafts (full snapshot when `sinceRev == nil`, or incremental delta including tombstones when `sinceRev != nil`).
    public func fetchRoamingDrafts(
        sinceRev: UInt64? = nil,
        includeDeleted: Bool = false,
        baseURL: URL
    ) async throws -> DraftListResponse {
        var components = URLComponents(
            url: baseURL.appendingPathComponent("gateway/drafts"),
            resolvingAgainstBaseURL: false
        )
        var queryItems: [URLQueryItem] = []
        if let sinceRev {
            queryItems.append(URLQueryItem(name: "sinceRev", value: String(sinceRev)))
        }
        if includeDeleted {
            queryItems.append(URLQueryItem(name: "includeDeleted", value: "1"))
        }
        if !queryItems.isEmpty {
            components?.queryItems = queryItems
        }
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 12.0
        request.cachePolicy = .reloadIgnoringLocalCacheData

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }

        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: http)
            }
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(http.statusCode)"
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        do {
            return try Self.sharedDecoder.decode(DraftListResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// Fetches a single roaming draft by `scopeKey` (`GET /gateway/drafts?scopeKey=...`).
    public func fetchRoamingDraft(
        scopeKey: String,
        baseURL: URL
    ) async throws -> DraftSingleResponse {
        var components = URLComponents(
            url: baseURL.appendingPathComponent("gateway/drafts"),
            resolvingAgainstBaseURL: false
        )
        components?.queryItems = [URLQueryItem(name: "scopeKey", value: scopeKey)]
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 12.0
        request.cachePolicy = .reloadIgnoringLocalCacheData

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }

        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: http)
            }
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(http.statusCode)"
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        do {
            return try Self.sharedDecoder.decode(DraftSingleResponse.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// Upserts a roaming draft (`PUT /gateway/drafts`).
    /// Returns decoded `DraftPutResponse` for both `200 OK` (`ok`, `merged`, `superseded_by_sent`) and `409 Conflict` (`serverDraft` + `mergedAttachments`).
    public func putRoamingDraft(
        _ req: DraftPutRequest,
        baseURL: URL
    ) async throws -> DraftPutResponse {
        let endpoint = baseURL.appendingPathComponent("gateway/drafts")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "PUT"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.timeoutInterval = 15.0
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.httpBody = try Self.sharedEncoder.encode(req)

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }

        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) || http.statusCode == 409 else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: http)
            }
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(http.statusCode)"
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        do {
            var decoded = try Self.sharedDecoder.decode(DraftPutResponse.self, from: data)
            decoded.httpStatusCode = http.statusCode
            return decoded
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// Deletes or tombstones a roaming draft (`DELETE /gateway/drafts`).
    @discardableResult
    public func deleteRoamingDraft(
        scopeKey: String,
        baseRev: UInt64? = nil,
        reason: String = "cleared",
        deviceId: String,
        deviceLabel: String? = nil,
        force: Bool = false,
        baseURL: URL
    ) async throws -> DraftPutResponse {
        var components = URLComponents(
            url: baseURL.appendingPathComponent("gateway/drafts"),
            resolvingAgainstBaseURL: false
        )
        var queryItems: [URLQueryItem] = [
            URLQueryItem(name: "scopeKey", value: scopeKey),
            URLQueryItem(name: "reason", value: reason),
            URLQueryItem(name: "deviceId", value: deviceId)
        ]
        if let baseRev {
            queryItems.append(URLQueryItem(name: "baseRev", value: String(baseRev)))
        }
        if let label = deviceLabel, !label.isEmpty {
            queryItems.append(URLQueryItem(name: "deviceLabel", value: label))
        }
        if force {
            queryItems.append(URLQueryItem(name: "force", value: "1"))
        }
        components?.queryItems = queryItems
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "DELETE"
        request.timeoutInterval = 12.0
        request.cachePolicy = .reloadIgnoringLocalCacheData

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }

        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) || http.statusCode == 409 else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: http)
            }
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(http.statusCode)"
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        do {
            var decoded = try Self.sharedDecoder.decode(DraftPutResponse.self, from: data)
            decoded.httpStatusCode = http.statusCode
            return decoded
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }

    /// Fetches uploaded attachment bytes or an image preview thumbnail (`GET /api/v1/attachments/{id}?preview=thumb`).
    /// Authenticated automatically via `NetworkTransport` (Bearer token, E2EE, Tailscale ATS bypass, Cloudflare Anycast).
    public func fetchAttachmentData(
        id: String,
        preview: String? = nil,
        baseURL: URL
    ) async throws -> Data {
        let cleanId = id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !cleanId.isEmpty else {
            throw APIError.invalidURL
        }
        var components = URLComponents(
            url: baseURL
                .appendingPathComponent("api/v1/attachments")
                .appendingPathComponent(cleanId),
            resolvingAgainstBaseURL: false
        )
        if let preview = preview?.trimmingCharacters(in: .whitespacesAndNewlines), !preview.isEmpty {
            components?.queryItems = [URLQueryItem(name: "preview", value: preview)]
        }
        guard let endpoint = components?.url else {
            throw APIError.invalidURL
        }

        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 30.0
        let resolvedToken: String?
        if let keychainToken = KeychainHelper.shared.read(key: .deviceToken) {
            resolvedToken = keychainToken
        } else {
            resolvedToken = await MainActor.run { AppSettings.shared.deviceToken }
        }
        if let token = resolvedToken, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            throw APIError.networkError(error.localizedDescription)
        }

        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: http)
            }
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(http.statusCode)"
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return data
    }
}
