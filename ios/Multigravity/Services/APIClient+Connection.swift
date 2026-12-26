import Foundation

extension APIClient {
    public struct WSTicketResponse: Codable, Sendable {
        public let ticket: String
        public let expiresIn: Int?
        
        enum CodingKeys: String, CodingKey {
            case ticket
            case expiresIn = "expires_in"
        }
    }
    
    /// Requests a short-lived (30s) one-time WebSocket ticket via POST /api/v1/auth/ws-ticket.
    public func fetchWSTicket(baseURL: URL) async throws -> String {
        let endpoint = baseURL.appendingPathComponent("api/v1/auth/ws-ticket")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        let fallbackDeviceToken: String?
        if let keychainToken = KeychainHelper.shared.read(key: .deviceToken) {
            fallbackDeviceToken = keychainToken
        } else {
            fallbackDeviceToken = await MainActor.run { AppSettings.shared.deviceToken }
        }
        if let token = fallbackDeviceToken, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            request.setValue(token, forHTTPHeaderField: "x-device-token")
        }
        request.httpBody = "{}".data(using: .utf8)
        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse, (200...299).contains(httpResp.statusCode) else {
            let code = (response as? HTTPURLResponse)?.statusCode ?? 500
            throw APIError.serverError(statusCode: code, message: "Failed to obtain ws-ticket")
        }
        let ticketResp = try JSONDecoder().decode(WSTicketResponse.self, from: data)
        return ticketResp.ticket
    }
    

    // Test gateway connection
    public func testConnection(baseURL: URL) async throws -> GatewayStatusResponse {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let reqProfileId = GatewayRuntimeState.shared.activeProfileId
        let endpoint = baseURL.appendingPathComponent("gateway/status")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "GET"
        request.timeoutInterval = 5.0
        
        do {
            let (data, response) = try await transport.send(request: request)
            guard let httpResp = response as? HTTPURLResponse else {
                throw APIError.networkError("Invalid response type")
            }
            
            guard httpResp.statusCode == 200 else {
                throw APIError.networkError(String(localized: "网关未返回 200 (HTTP \(httpResp.statusCode))", locale: AppUILanguage.westernDigitLocale))
            }
            
            var decoded = try JSONDecoder().decode(GatewayStatusResponse.self, from: data)
            await MainActor.run {
                guard GatewayRuntimeState.shared.epoch == reqEpoch,
                      GatewayRuntimeState.shared.activeProfileId == reqProfileId else {
                    return
                }
                if let decodedGwId = decoded.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !decodedGwId.isEmpty,
                   GatewayRuntimeState.shared.isGatewayIdOwnedByInactiveProfile(decodedGwId) {
                    return
                }
                let resolvedPlat = ConnectionRoutePolicy.resolvedGatewayPlatform(
                    os: decoded.os,
                    platform: decoded.platform
                )
                AppSettings.shared.updateGatewayPlatformIfChanged(resolvedPlat)
                GatewayVersionGuard.shared.observeGatewayStatus(
                    decoded,
                    expectedEpoch: reqEpoch,
                    expectedProfileId: reqProfileId
                )
            }
            let ifaceHeader = (httpResp.allHeaderFields["X-Antigravity-Interface"] as? String) ??
                              (httpResp.allHeaderFields["x-antigravity-interface"] as? String)
            let isCellular: Bool
            if let iface = ifaceHeader {
                isCellular = (iface == "cellular")
            } else {
                isCellular = NetworkTransport.shared.isCellular && !NetworkTransport.shared.isWifi
            }
            decoded.usedInterface = isCellular ? "cellular" : "wifi"
            decoded.connectionDescription = await MainActor.run {
                AppSettings.describeEndpoint(url: baseURL, isCellular: isCellular)
            }
            return decoded
        } catch {
            let desc = error.localizedDescription
            if desc.contains("SSL") || desc.contains("certificate") || desc.contains("TLS") || desc.contains("secure connection") {
                throw APIError.networkError(String(localized: "SSL握手失败。网关默认运行在 HTTP 协议，请检查地址是否误填了 https://"))
            }
            throw error
        }
    }

    /// Triggers POST /gateway/upstream/launch to wake Antigravity Desktop (or managed CLI) on the host.
    public func launchUpstream(baseURL: URL) async throws -> UpstreamLaunchResponse {
        let endpoint = baseURL.appendingPathComponent("gateway/upstream/launch")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.timeoutInterval = 12.0
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = "{}".data(using: .utf8)

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        if let decoded = try? JSONDecoder().decode(UpstreamLaunchResponse.self, from: data) {
            return decoded
        }
        if (200...299).contains(httpResp.statusCode) {
            return UpstreamLaunchResponse(
                ok: true,
                status: "launching",
                target: nil,
                code: nil,
                error: nil,
                message: nil,
                cooldownRemainingSec: nil
            )
        }
        let rawMsg = String(data: data.prefix(256), encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
        throw APIError.serverError(statusCode: httpResp.statusCode, message: rawMsg)
    }

    /// Triggers POST /gateway/upstream/stop to gracefully quit Antigravity Desktop (or pause managed CLI) on the host.
    public func stopUpstream(baseURL: URL) async throws -> UpstreamStopResponse {
        let endpoint = baseURL.appendingPathComponent("gateway/upstream/stop")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.timeoutInterval = 18.0
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = "{}".data(using: .utf8)

        let (data, response) = try await transport.send(request: request)
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        if let decoded = try? JSONDecoder().decode(UpstreamStopResponse.self, from: data) {
            return decoded
        }
        if (200...299).contains(httpResp.statusCode) {
            return UpstreamStopResponse(
                ok: true,
                status: "stopped",
                target: nil,
                code: nil,
                error: nil,
                message: nil,
                activeTaskCount: nil
            )
        }
        let rawMsg = String(data: data.prefix(256), encoding: .utf8) ?? "HTTP \(httpResp.statusCode)"
        throw APIError.serverError(statusCode: httpResp.statusCode, message: rawMsg)
    }
    
}
