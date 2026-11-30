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
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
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
        request.timeoutInterval = 14
        
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(httpResp.statusCode) else {
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try? JSONDecoder().decode(CockpitQuotaResponse.self, from: data)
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
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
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
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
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
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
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
            let msg = String(data: data, encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
            throw APIError.serverError(statusCode: httpResp.statusCode, message: msg)
        }
        return try JSONDecoder().decode(AutoSwitchResponse.self, from: data)
    }
    
}
