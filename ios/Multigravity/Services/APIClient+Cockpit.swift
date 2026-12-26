import Foundation

extension APIClient {
    // Fetch Cockpit Quotas
    public func fetchCockpitQuotas(baseURL: URL) async throws -> CockpitQuotaResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/quotas")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 10
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(CockpitQuotaResponse.self, from: data)
    }
    
    // Trigger Cockpit Quota Refresh (lazy: respects gateway cooldown; manual: immediate)
    @discardableResult
    public func refreshCockpitQuotas(baseURL: URL, lazy: Bool = false) async throws -> CockpitQuotaResponse? {
        var comps = URLComponents(url: baseURL.appendingPathComponent("api/v1/cockpit/refresh"), resolvingAgainstBaseURL: true)
        comps?.queryItems = [URLQueryItem(name: "mode", value: lazy ? "lazy" : "manual")]
        guard let endpoint = comps?.url else { throw APIError.invalidURL }
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.timeoutInterval = 20
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try? JSONDecoder().decode(CockpitQuotaResponse.self, from: data)
    }

    private static func hasStructuredSwitchJSONError(data: Data) -> Bool {
        guard !data.isEmpty,
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return false
        }
        let code = (obj["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let err = (obj["error"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let msg = (obj["message"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return !code.isEmpty && (!err.isEmpty || !msg.isEmpty)
    }

    private static func formattedCockpitSwitchErrorMessage(
        data: Data,
        headers: [AnyHashable: Any],
        statusCode: Int
    ) -> String {
        let parsed = ErrorDiagnostics.extractBodySummary(
            from: data,
            headers: headers,
            statusCode: statusCode
        )
        let detail = parsed.detail
        if let code = parsed.mgyError, !code.isEmpty {
            if ErrorDiagnostics.isCockpitSwitchErrorCode(code) {
                if !detail.lowercased().contains(code) {
                    return "[\(code)] \(detail)"
                }
                return detail
            }
            if !ErrorDiagnostics.isKnownInfrastructureErrorCode(code),
               (statusCode == 409 || statusCode == 500 || statusCode == 400),
               hasStructuredSwitchJSONError(data: data) {
                return "[cockpit_switch:\(code)] \(detail)"
            }
            if !detail.lowercased().contains(code) {
                return "[\(code)] \(detail)"
            }
        }
        return detail
    }
    
    // Switch Cockpit Active Account
    public func switchCockpitAccount(baseURL: URL, accountId: String) async throws {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/switch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: ["account_id": accountId])
        request.timeoutInterval = 120
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(
                statusCode: httpResp.statusCode,
                headers: httpResp.allHeaderFields,
                data: data
            ) {
                throw upstreamErr
            }
            let msg = Self.formattedCockpitSwitchErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
    }

    // Redeem one banked quota reset for the currently active account
    public func claimBankedQuotaReset(baseURL: URL, resetId: String, requestId: String) async throws -> CockpitQuotaResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/claim-banked-reset")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: [
            "reset_id": resetId,
            "request_id": requestId
        ])
        request.timeoutInterval = 20

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(
                statusCode: httpResp.statusCode,
                headers: httpResp.allHeaderFields,
                data: data
            ) {
                throw upstreamErr
            }
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(CockpitQuotaResponse.self, from: data)
    }

    public func fetchTokenHistory(baseURL: URL, force: Bool = false) async throws -> TokenHistoryResponse {
        var comps = URLComponents(url: baseURL.appendingPathComponent("api/v1/cockpit/tokens/history"), resolvingAgainstBaseURL: true)
        if force {
            comps?.queryItems = [URLQueryItem(name: "force", value: "true")]
        }
        guard let url = comps?.url else { throw APIError.invalidURL }
        var request = URLRequest(url: url)
        request.httpMethod = "GET"
        request.timeoutInterval = 20

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(TokenHistoryResponse.self, from: data)
    }

    public func fetchAutoSwitchConfig(baseURL: URL) async throws -> AutoSwitchResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/auto-switch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 10

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(AutoSwitchResponse.self, from: data)
    }

    public func updateAutoSwitchConfig(baseURL: URL, body: [String: Any]) async throws -> AutoSwitchResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/auto-switch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        request.timeoutInterval = 10

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(AutoSwitchResponse.self, from: data)
    }

    public func fetchQuotaWarmupConfig(baseURL: URL) async throws -> QuotaWarmupResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/quota-warmup")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 10

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(QuotaWarmupResponse.self, from: data)
    }

    public func updateQuotaWarmupConfig(baseURL: URL, body: [String: Any]) async throws -> QuotaWarmupResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/quota-warmup")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        request.timeoutInterval = 10

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(QuotaWarmupResponse.self, from: data)
    }

    public func triggerQuotaWarmupNow(baseURL: URL) async throws -> QuotaWarmupResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/cockpit/quota-warmup/trigger")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data("{}".utf8)
        request.timeoutInterval = 45

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            if let decoded = try? JSONDecoder().decode(QuotaWarmupResponse.self, from: data),
               let errText = decoded.triggerResult?.error ?? decoded.status.lastTriggerError,
               !errText.isEmpty {
                throw APIError.serverError(statusCode: httpResp.statusCode, message: errText)
            }
            let msg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(QuotaWarmupResponse.self, from: data)
    }
    
}
