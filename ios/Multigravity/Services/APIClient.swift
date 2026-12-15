import Foundation

public nonisolated final class APIClient: Sendable {
    public static let shared = APIClient()
    
    let transport: NetworkTransport
    
    public init(transport: NetworkTransport = .shared) {
        self.transport = transport
    }
    
    /// True when `candidate` matches the exact `(scheme, host, port)` origin of `gateway`.
    public static func isSameGatewayHost(_ candidate: URL, gateway: URL) -> Bool {
        func normalizedHost(_ url: URL) -> String {
            (url.host ?? "")
                .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
                .lowercased()
        }
        let remoteScheme = candidate.scheme?.lowercased() ?? ""
        let localScheme = gateway.scheme?.lowercased() ?? ""
        guard !remoteScheme.isEmpty, remoteScheme == localScheme else { return false }
        let remote = normalizedHost(candidate)
        let local = normalizedHost(gateway)
        guard !remote.isEmpty, remote == local else { return false }
        let remotePort = candidate.port ?? (remoteScheme == "https" ? 443 : 80)
        let localPort = gateway.port ?? (localScheme == "https" ? 443 : 80)
        return remotePort == localPort
    }
    
    public static let sharedDecoder = JSONDecoder()
    public static let sharedEncoder = JSONEncoder()

    internal static func formattedServerErrorMessage(
        data: Data,
        headers: [AnyHashable: Any],
        statusCode: Int
    ) -> String {
        let parsed = ErrorDiagnostics.extractBodySummary(
            from: data,
            headers: headers,
            statusCode: statusCode
        )
        if let mgy = parsed.mgyError, !mgy.isEmpty, !parsed.detail.lowercased().contains(mgy) {
            return "[\(mgy)] \(parsed.detail)"
        }
        return parsed.detail
    }

    internal func postTokenRevokedIfCurrentEpoch(
        _ reqEpoch: UInt64,
        url: URL? = nil,
        data: Data? = nil,
        response: HTTPURLResponse? = nil
    ) {
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return }
        if let response, CloudflareAccessAuth.isCloudflareAccessRejection(response: response, data: data) {
            // Never unpair the gateway when Cloudflare Access edge rejects or redirects a request.
            return
        }
        if CloudflareAccessAuth.isCloudflareAccessRejectionBody(data) {
            return
        }
        if let url {
            // Never unpair the active gateway because of a 401 from a stale/non-active origin.
            guard NetworkTransport.isConfiguredGatewayOrigin(url),
                  !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
                return
            }
        }
        if let data,
           E2EECrypto.parseClockSkewServerTimestamp(statusCode: 401, data: data) != nil {
            // Transient E2EE replay clock-skew rejection is NOT a revoked device token.
            return
        }
        DiagnosticLogStore.shared.record(tag: "Auth", message: "Device token revoked (401) on \(url?.host ?? "active")", level: "ERROR")
        NotificationCenter.default.post(name: .deviceTokenRevoked, object: nil, userInfo: ["epoch": reqEpoch])
    }

    public static let defaultRPCTimeout: TimeInterval = 15.0
    public static let largePayloadRPCTimeout: TimeInterval = 180.0
    public static let largePayloadByteThreshold: Int = 256 * 1024

    internal static func resolvedRPCTimeout(
        explicitTimeout: TimeInterval?,
        bodyByteCount: Int
    ) -> TimeInterval {
        let candidate = explicitTimeout ?? defaultRPCTimeout
        let base = candidate > 0 ? candidate : defaultRPCTimeout
        if bodyByteCount >= largePayloadByteThreshold {
            return max(base, largePayloadRPCTimeout)
        }
        return base
    }

    // Core ConnectRPC POST request
    @concurrent
    public func rpc<Req: Encodable & Sendable, Resp: Decodable & Sendable>(
        method: String,
        body: Req,
        baseURL: URL,
        additionalHeaders: [String: String]? = nil,
        timeoutInterval: TimeInterval? = nil
    ) async throws -> Resp {
        let endpoint = baseURL.appendingPathComponent("api/exa.language_server_pb.LanguageServerService/\(method)")
        var request = URLRequest(url: endpoint)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("1", forHTTPHeaderField: "Connect-Protocol-Version")
        if let headers = additionalHeaders {
            for (k, v) in headers {
                request.setValue(v, forHTTPHeaderField: k)
            }
        }
        let encodedBody = try Self.sharedEncoder.encode(body)
        request.httpBody = encodedBody
        request.timeoutInterval = Self.resolvedRPCTimeout(
            explicitTimeout: timeoutInterval,
            bodyByteCount: encodedBody.count
        )
        
        let reqEpoch = GatewayRuntimeState.shared.epoch
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await transport.send(request: request)
        } catch {
            DiagnosticLogStore.shared.recordError(tag: "RPC", message: "\(method) transport failed", error: error)
            throw APIError.networkError(error.localizedDescription)
        }
        
        guard let httpResp = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        
        guard (200...299).contains(httpResp.statusCode) else {
            if httpResp.statusCode == 401 {
                postTokenRevokedIfCurrentEpoch(reqEpoch, url: endpoint, data: data, response: httpResp)
            }
            if let upstreamErr = APIError.upstreamUnavailableIfMatched(
                statusCode: httpResp.statusCode,
                headers: httpResp.allHeaderFields,
                data: data
            ) {
                DiagnosticLogStore.shared.record(tag: "RPC", message: "\(method) HTTP \(httpResp.statusCode) upstream_not_connected", level: "WARN")
                throw upstreamErr
            }
            let combinedMsg = Self.formattedServerErrorMessage(
                data: data,
                headers: httpResp.allHeaderFields,
                statusCode: httpResp.statusCode
            )
            DiagnosticLogStore.shared.record(tag: "RPC", message: "\(method) HTTP \(httpResp.statusCode): \(combinedMsg)", level: "ERROR")
            throw APIError.serverError(statusCode: httpResp.statusCode, message: combinedMsg)
        }
        
        // Handle void/empty responses safely (ConnectRPC void methods like SendUserCascadeMessage)
        if Resp.self == EmptyResponse.self {
            return EmptyResponse() as! Resp
        }
        if data.isEmpty {
            if let empty = EmptyResponse() as? Resp {
                return empty
            }
        }
        
        do {
            return try Self.sharedDecoder.decode(Resp.self, from: data)
        } catch {
            throw APIError.decodingError(error.localizedDescription)
        }
    }
}
