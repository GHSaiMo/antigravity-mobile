import Foundation
import os

public struct DelegatedPairSessionResponse: Decodable, Sendable, Equatable {
    public let sessionId: String
    public let code: String
    public let uri: String
    public let webURL: String?
    public let hostName: String?
    public let expiresAtRaw: String
    public let ttlSeconds: Int?

    public var expiresAt: Date {
        Self.parseRFC3339(expiresAtRaw) ?? Date().addingTimeInterval(TimeInterval(ttlSeconds ?? 180))
    }

    enum CodingKeys: String, CodingKey {
        case sessionId = "session_id"
        case code
        case uri
        case webURL = "web_url"
        case hostName = "host_name"
        case expiresAtRaw = "expires_at"
        case ttlSeconds = "ttl_seconds"
    }

    private nonisolated struct RFC3339Formatters: @unchecked Sendable {
        let withFrac: ISO8601DateFormatter
        let plain: ISO8601DateFormatter
        init() {
            let f1 = ISO8601DateFormatter()
            f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFrac = f1
            let f2 = ISO8601DateFormatter()
            f2.formatOptions = [.withInternetDateTime]
            self.plain = f2
        }
    }

    private nonisolated static let rfc3339Lock = OSAllocatedUnfairLock(initialState: RFC3339Formatters())

    static func parseRFC3339(_ raw: String) -> Date? {
        rfc3339Lock.withLock { fmts in
            fmts.withFrac.date(from: raw) ?? fmts.plain.date(from: raw)
        }
    }
}

public struct DelegatedPairDeviceSummary: Decodable, Sendable, Equatable {
    public let deviceId: String
    public let deviceName: String
    public let platform: String
    public let pairedAtRaw: String?
    public let e2eeReady: Bool?

    enum CodingKeys: String, CodingKey {
        case deviceId = "device_id"
        case deviceName = "device_name"
        case platform
        case pairedAtRaw = "paired_at"
        case e2eeReady = "e2ee_ready"
    }
}

public struct DelegatedPairSessionOutcome: Decodable, Sendable, Equatable {
    public let sessionId: String
    public let status: String
    public let expiresAtRaw: String?
    public let device: DelegatedPairDeviceSummary?
    public let revoked: Bool?

    enum CodingKeys: String, CodingKey {
        case sessionId = "session_id"
        case status
        case expiresAtRaw = "expires_at"
        case device
        case revoked
    }
}

public enum DelegatedPairError: LocalizedError, Equatable {
    case gatewayUnavailable
    case unsupportedGateway
    case delegationDisabled
    case platformForbidden
    case depthExceeded
    case rateLimited
    case sessionNotFound
    case revokeWindowExpired
    case serverError(String)

    public var errorDescription: String? {
        switch self {
        case .gatewayUnavailable:
            return String(localized: "当前主机未连接，请待连接恢复后再试。")
        case .unsupportedGateway:
            return String(localized: "当前电脑端网关版本暂不支持手机生成配对码，请先在电脑终端运行 mgy update 升级网关。")
        case .delegationDisabled:
            return String(localized: "当前电脑主机已关闭手机端生成配对码功能（MGY_ALLOW_MOBILE_PAIR_DELEGATION=false）。")
        case .platformForbidden:
            return String(localized: "仅已配对的 iOS 或 Android 手机 App 支持生成配对码。")
        case .depthExceeded:
            return String(localized: "仅直接与电脑配对的主手机支持生成配对码。")
        case .rateLimited:
            return String(localized: "生成配对码过于频繁，请 1 分钟后再试。")
        case .sessionNotFound:
            return String(localized: "配对会话已失效或不存在。")
        case .revokeWindowExpired:
            return String(localized: "已超过 10 分钟即时撤销时限，请在电脑终端运行 mgy devices 管理设备。")
        case .serverError(let msg):
            return msg
        }
    }
}

extension APIClient {
    private struct DelegatedErrorPayload: Decodable {
        let code: String?
        let error: String?
        let message: String?
    }

    private func delegatedAuthRequest(
        url: URL,
        method: String,
        timeout: TimeInterval = 15.0,
        context: GatewayRequestContext? = nil
    ) async -> URLRequest {
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.timeoutInterval = timeout
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if method == "POST" {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = "{}".data(using: .utf8)
        }
        let token: String?
        if let ctxTok = context?.deviceToken, !ctxTok.isEmpty {
            token = ctxTok
        } else if let kc = KeychainHelper.shared.read(key: .deviceToken), !kc.isEmpty {
            token = kc
        } else {
            token = await MainActor.run { AppSettings.shared.deviceToken }
        }
        if let token, !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        return req
    }

    private func sendDelegatedRequest(
        _ req: URLRequest,
        context: GatewayRequestContext?
    ) async throws -> (Data, URLResponse) {
        if let context {
            return try await transport.send(request: req, context: context)
        }
        return try await transport.send(request: req)
    }

    private func mapDelegatedError(statusCode: Int, data: Data, isCreate: Bool) -> DelegatedPairError {
        let payload = try? JSONDecoder().decode(DelegatedErrorPayload.self, from: data)
        let code = (payload?.code ?? "").lowercased()
        switch code {
        case "delegation_disabled":
            return .delegationDisabled
        case "delegation_platform_forbidden":
            return .platformForbidden
        case "delegation_depth_exceeded":
            return .depthExceeded
        case "too_many_pairing_sessions":
            return .rateLimited
        case "session_not_found", "session_not_paired":
            return .sessionNotFound
        case "revoke_window_expired":
            return .revokeWindowExpired
        default:
            break
        }
        if statusCode == 404 && isCreate {
            return .unsupportedGateway
        }
        if statusCode == 429 {
            return .rateLimited
        }
        if statusCode == 404 {
            return .sessionNotFound
        }
        let msg = payload?.error ?? payload?.message ?? "HTTP \(statusCode)"
        return .serverError(msg)
    }

    /// Creates a short-lived (180s) one-time delegated pairing session on the target gateway.
    public func createDelegatedPairSession(
        baseURL: URL,
        context: GatewayRequestContext? = nil
    ) async throws -> DelegatedPairSessionResponse {
        let endpoint = baseURL.appendingPathComponent("api/v1/auth/device-pair-session")
        let req = await delegatedAuthRequest(url: endpoint, method: "POST", timeout: 15.0, context: context)
        let (data, response) = try await sendDelegatedRequest(req, context: context)
        guard let httpResp = response as? HTTPURLResponse else {
            throw DelegatedPairError.gatewayUnavailable
        }
        guard (200...299).contains(httpResp.statusCode) else {
            throw mapDelegatedError(statusCode: httpResp.statusCode, data: data, isCreate: true)
        }
        return try JSONDecoder().decode(DelegatedPairSessionResponse.self, from: data)
    }

    /// Tries candidate base URLs in order for the target host and returns both the created session
    /// and the exact reachable endpoint URL so subsequent poll/cancel/revoke stay pinned to it.
    public func createDelegatedPairSession(
        candidates: [URL],
        context: GatewayRequestContext? = nil
    ) async throws -> (session: DelegatedPairSessionResponse, baseURL: URL) {
        guard !candidates.isEmpty else {
            throw DelegatedPairError.gatewayUnavailable
        }
        var lastError: Error = DelegatedPairError.gatewayUnavailable
        for candidate in candidates {
            do {
                let session = try await createDelegatedPairSession(baseURL: candidate, context: context)
                return (session, candidate)
            } catch let err as DelegatedPairError {
                // Definitive policy/application rejections from the target host should not fall through.
                switch err {
                case .delegationDisabled, .platformForbidden, .depthExceeded, .rateLimited, .unsupportedGateway:
                    throw err
                default:
                    lastError = err
                }
            } catch {
                lastError = error
            }
        }
        throw lastError
    }

    private static func validatedDelegatedSessionURL(
        baseURL: URL,
        sessionId: String,
        trailingSegment: String? = nil
    ) throws -> URL {
        let cleanId = sessionId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanId.isEmpty,
              cleanId != ".",
              cleanId != "..",
              cleanId.utf8.count <= 128,
              !cleanId.contains("/"),
              !cleanId.contains("\\"),
              !cleanId.contains("?"),
              !cleanId.contains("#"),
              !cleanId.contains("%"),
              cleanId.unicodeScalars.allSatisfy({ $0.value >= 0x21 && $0.value != 0x7F }) else {
            throw DelegatedPairError.sessionNotFound
        }
        var url = baseURL
            .appendingPathComponent("api/v1/auth/device-pair-session")
            .appendingPathComponent(cleanId)
        if let trailingSegment, !trailingSegment.isEmpty {
            url = url.appendingPathComponent(trailingSegment)
        }
        return url
    }

    /// Polls the current state of a delegated pairing session owned by this device.
    public func pollDelegatedPairSession(
        baseURL: URL,
        sessionId: String,
        context: GatewayRequestContext? = nil
    ) async throws -> DelegatedPairSessionOutcome {
        let endpoint = try Self.validatedDelegatedSessionURL(baseURL: baseURL, sessionId: sessionId)
        let req = await delegatedAuthRequest(url: endpoint, method: "GET", timeout: 12.0, context: context)
        let (data, response) = try await sendDelegatedRequest(req, context: context)
        guard let httpResp = response as? HTTPURLResponse else {
            throw DelegatedPairError.gatewayUnavailable
        }
        guard (200...299).contains(httpResp.statusCode) else {
            throw mapDelegatedError(statusCode: httpResp.statusCode, data: data, isCreate: false)
        }
        return try JSONDecoder().decode(DelegatedPairSessionOutcome.self, from: data)
    }

    /// Best-effort cancellation of an unconsumed delegated pairing session when the sheet closes.
    public func cancelDelegatedPairSession(
        baseURL: URL,
        sessionId: String,
        context: GatewayRequestContext? = nil
    ) async {
        guard let endpoint = try? Self.validatedDelegatedSessionURL(baseURL: baseURL, sessionId: sessionId) else {
            return
        }
        let req = await delegatedAuthRequest(url: endpoint, method: "DELETE", timeout: 8.0, context: context)
        _ = try? await sendDelegatedRequest(req, context: context)
    }

    /// Targeted revocation of the single device newly paired through this session (within the 10-minute window).
    public func revokeDelegatedPairedDevice(
        baseURL: URL,
        sessionId: String,
        context: GatewayRequestContext? = nil
    ) async throws {
        let endpoint = try Self.validatedDelegatedSessionURL(
            baseURL: baseURL,
            sessionId: sessionId,
            trailingSegment: "revoke-device"
        )
        let req = await delegatedAuthRequest(url: endpoint, method: "POST", timeout: 12.0, context: context)
        let (data, response) = try await sendDelegatedRequest(req, context: context)
        guard let httpResp = response as? HTTPURLResponse else {
            throw DelegatedPairError.gatewayUnavailable
        }
        guard (200...299).contains(httpResp.statusCode) else {
            throw mapDelegatedError(statusCode: httpResp.statusCode, data: data, isCreate: false)
        }
    }
}
